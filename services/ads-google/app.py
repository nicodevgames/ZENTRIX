"""ads-google: conector con Google Ads API (campañas Demand Gen con video en YouTube).

Flujo de publicación:
  1. Sube cada video a YouTube como "no listado" (Google Ads solo acepta videos alojados en YouTube).
  2. Crea los assets (video, logo), el presupuesto y la campaña Demand Gen.
  3. Crea el grupo de anuncios con segmentación por país, idioma y edad
     (excluye 18-24 si la edad mínima es > 18, y siempre excluye edad desconocida).
  4. Crea un anuncio de video responsivo por variante.

La cuenta del operador debe tener la certificación de juegos de azar de Google
para cada país. Todo se crea en PAUSA salvo `activate=true`.
"""

from __future__ import annotations

import hashlib
import io
import json
import logging
import os
import time
import urllib.request
import uuid
from pathlib import Path

from fastapi import FastAPI, HTTPException
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from google.ads.googleads.client import GoogleAdsClient
from google.ads.googleads.errors import GoogleAdsException
from google.api_core import protobuf_helpers
from google.auth.exceptions import RefreshError
from google.oauth2.credentials import Credentials as OAuthCredentials
from googleapiclient.discovery import build
from PIL import Image, ImageStat
from googleapiclient.errors import HttpError
from googleapiclient.http import MediaFileUpload
from pydantic import BaseModel

log = logging.getLogger("ads-google")
logging.basicConfig(level=logging.INFO)

API_VERSION = os.getenv("GOOGLE_ADS_API_VERSION", "v26")
DEMAND_GEN_MIN_USD = int(os.getenv("DEMAND_GEN_MIN_USD", "5"))
MEDIA_DIR = Path(os.getenv("MEDIA_DIR", "/data")).resolve()
VIDEO_PREFERENCE = ["16x9", "9x16", "1x1"]  # YouTube: horizontal primero, luego Shorts
LANGUAGE_CONSTANTS = {"es": "1003", "en": "1000", "pt": "1014", "fr": "1002", "it": "1004", "de": "1001"}

app = FastAPI(title="ZENTRIX ads-google")


@app.exception_handler(RequestValidationError)
async def _invalid(_req, exc: RequestValidationError):
    """Errores de validación sin repetir los datos recibidos (pueden contener tokens)."""
    return JSONResponse(status_code=422, content={"detail": [{"loc": e.get("loc"), "msg": e.get("msg")} for e in exc.errors()]})


@app.exception_handler(Exception)
async def _unexpected(_req, exc: Exception):
    """Cualquier error no previsto (red, credenciales, datos) vuelve con un mensaje legible."""
    log.exception("error no controlado")
    msg = str(exc) or type(exc).__name__
    if "ConnectionError" in type(exc).__name__ or "Max retries" in msg or "NameResolution" in msg:
        msg = "no se pudo conectar con Google Ads; revisa la conexión a internet del servidor"
    return JSONResponse(status_code=502, content={"detail": f"Google Ads: {msg[:500]}"})


# ---------- contratos ----------


class Credentials(BaseModel):
    # Desde sept. 2026 Google retiró el developer token: el acceso va por el proyecto de Cloud
    # del Client ID. Se acepta vacío; si llega, Google lo ignora.
    developer_token: str = ""
    client_id: str
    client_secret: str
    refresh_token: str            # con scopes adwords + youtube.upload
    login_customer_id: str | None = None  # MCC, si aplica


class Account(BaseModel):
    external_id: str              # customer id, con o sin guiones
    config: dict = {}             # business_name, logo_path, bidding, geo_target_constants


class VideoFile(BaseModel):
    path: str
    thumbnail: str
    duration_s: float = 0
    width: int = 0
    height: int = 0


class PublishCreative(BaseModel):
    creative_id: str
    headline: str
    primary_text: str
    description: str = ""
    cta: str = ""
    videos: dict[str, VideoFile]


class PublishCampaign(BaseModel):
    name: str
    countries: list[str]
    age_min: int
    daily_budget_cents: int
    currency: str
    landing_url: str
    language: str = "es"
    activate: bool = False
    goal: str = "clicks"


class PublishRequest(BaseModel):
    credentials: Credentials
    account: Account
    campaign: PublishCampaign
    creatives: list[PublishCreative]


class AdRef(BaseModel):
    creative_id: str
    external_ids: dict[str, str]


class InsightsRequest(BaseModel):
    credentials: Credentials
    account: Account
    ads: list[AdRef]
    date_preset: str = "last_7d"


class StatusRequest(BaseModel):
    credentials: Credentials
    account: Account
    ads: list[AdRef]
    status: str


# ---------- helpers ----------


def _client(c: Credentials) -> GoogleAdsClient:
    cfg = {
        "developer_token": c.developer_token,
        "client_id": c.client_id,
        "client_secret": c.client_secret,
        "refresh_token": c.refresh_token,
        "use_proto_plus": True,
    }
    if c.login_customer_id:
        cfg["login_customer_id"] = c.login_customer_id.replace("-", "")
    try:
        return GoogleAdsClient.load_from_dict(cfg, version=API_VERSION)
    except RefreshError as e:
        raise HTTPException(401, f"credenciales de Google inválidas o revocadas: {e}")


def _cid(external_id: str) -> str:
    return external_id.replace("-", "")


def _fx_rate(src: str, dst: str) -> float:
    """Tipo de cambio src→dst (API pública sin clave). Falla con un error claro si no responde."""
    url = os.getenv("FX_API_URL", "https://open.er-api.com/v6/latest/{src}").format(src=src)
    try:
        with urllib.request.urlopen(url, timeout=10) as r:
            rate = json.load(r)["rates"][dst]
        return float(rate)
    except Exception as e:  # noqa: BLE001
        raise HTTPException(502, f"la cuenta de Google está en {dst} y la campaña en {src}; no pude obtener el tipo de cambio ({e}). Crea la campaña en {dst}.")


def _budget_micros(client: GoogleAdsClient, cid: str, cents: int, currency: str, warnings: list[str]) -> int:
    """Convierte el presupuesto de la campaña a la moneda de la cuenta de Google si son distintas."""
    src = (currency or "").upper()
    rows = client.get_service("GoogleAdsService").search(customer_id=cid, query="SELECT customer.currency_code FROM customer LIMIT 1")
    dst = next(iter(rows)).customer.currency_code.upper()
    if not src or src == dst:
        micros = cents * 10_000
    else:
        units = max(1, round(cents / 100 * _fx_rate(src, dst)))  # unidades enteras: válidas para cualquier moneda
        warnings.append(f"presupuesto convertido: {cents / 100:.2f} {src} ≈ {units:,} {dst} al día (la cuenta de Google está en {dst})")
        micros = units * 1_000_000
    # Demand Gen exige al menos 5 USD/día (o su equivalente). Mejor avisar antes de crear nada.
    min_micros = DEMAND_GEN_MIN_USD * 1_000_000 if dst == "USD" else round(DEMAND_GEN_MIN_USD * _fx_rate("USD", dst)) * 1_000_000
    if micros < min_micros:
        raise HTTPException(400, f"Google exige un presupuesto mínimo de {DEMAND_GEN_MIN_USD} USD al día (o su equivalente en {dst}) para campañas de video Demand Gen: sube el presupuesto diario")
    return micros


AGE_BUCKETS = [18, 25, 35, 45, 55, 65]


def _age_audience(client: GoogleAdsClient, cid: str, age_min: int, name: str) -> str:
    """Crea una audiencia solo de edad (desde el tramo de Google que cubre age_min, sin edad desconocida)."""
    lo = next((b for b in AGE_BUCKETS if b >= age_min), 65)
    op = client.get_type("AudienceOperation")
    a = op.create
    a.name = f"{name} {lo}+"[:255]
    dim = client.get_type("AudienceDimension")
    seg = client.get_type("AgeSegment")
    seg.min_age = lo  # sin max_age = hasta 65+
    dim.age.age_ranges.append(seg)
    dim.age.include_undetermined = False
    a.dimensions.append(dim)
    return client.get_service("AudienceService").mutate_audiences(customer_id=cid, operations=[op]).results[0].resource_name


def _register_video(client: GoogleAdsClient, asset_svc, cid: str, vop) -> str:
    """Registra el video en Google Ads; YouTube a veces tarda unos minutos más en exponerlo."""
    for attempt in range(16):
        try:
            return asset_svc.mutate_assets(customer_id=cid, operations=[vop]).results[0].resource_name
        except GoogleAdsException as e:
            if "VIDEO_NOT_FOUND" not in str(e) or attempt == 15:
                raise
            time.sleep(30)
    raise RuntimeError("unreachable")


def _square_logo(path: Path) -> bytes:
    """Demand Gen exige logo 1:1 (mín. 128 px). Centra el logo de la marca en un lienzo cuadrado
    de 1200 px con un fondo que contraste (oscuro si el logo es claro y viceversa)."""
    try:
        im = Image.open(path)
        im.load()
    except Exception as e:  # noqa: BLE001
        raise HTTPException(400, f"el logo de la marca no es una imagen válida ({e}); súbelo de nuevo en PNG o JPG")
    im = im.convert("RGBA")
    bbox = im.getchannel("A").getbbox()
    if bbox:
        im = im.crop(bbox)
    lum = ImageStat.Stat(im.convert("L"), mask=im.getchannel("A")).mean[0] if bbox else 0
    bg = (10, 10, 18, 255) if lum > 140 else (255, 255, 255, 255)
    side = 1200
    inner = int(side * 0.8)
    im.thumbnail((inner, inner), Image.LANCZOS)
    if max(im.size) < inner:  # logos pequeños: escalar hacia arriba
        k = inner / max(im.size)
        im = im.resize((max(1, int(im.width * k)), max(1, int(im.height * k))), Image.LANCZOS)
    canvas = Image.new("RGBA", (side, side), bg)
    canvas.paste(im, ((side - im.width) // 2, (side - im.height) // 2), im)
    buf = io.BytesIO()
    canvas.convert("RGB").save(buf, "PNG", optimize=True)
    return buf.getvalue()


def _media(path: str) -> Path:
    p = Path(path).resolve()
    if not str(p).startswith(str(MEDIA_DIR)) or not p.is_file():
        raise HTTPException(400, f"archivo fuera de MEDIA_DIR o inexistente: {path}")
    return p


def _ads_error(e: GoogleAdsException) -> HTTPException:
    msgs = [f"{err.error_code}: {err.message}" for err in e.failure.errors]
    log.error("Google Ads API request_id=%s %s", e.request_id, msgs)
    return HTTPException(502, f"Google Ads API (request_id={e.request_id}): {'; '.join(msgs)}")


def _youtube(creds: Credentials):
    oauth = OAuthCredentials(
        None, refresh_token=creds.refresh_token, client_id=creds.client_id,
        client_secret=creds.client_secret, token_uri="https://oauth2.googleapis.com/token",
    )
    return build("youtube", "v3", credentials=oauth, cache_discovery=False)


YT_CACHE = MEDIA_DIR / "youtube_uploads.json"


def _yt_cache_key(creds: Credentials, path: Path) -> str:
    st = path.stat()
    owner = hashlib.sha256(f"{creds.client_id}|{creds.refresh_token}".encode()).hexdigest()[:16]
    return f"{owner}|{path}|{st.st_size}|{int(st.st_mtime)}"


def _upload_youtube(yt, creds: Credentials, path: Path, title: str, description: str = "",
                    tags: list[str] | None = None, privacy: str = "unlisted") -> str:
    """Sube el video (por defecto "no listado", para anuncios). Si ese mismo archivo ya se subió con esta
    cuenta y la misma privacidad, lo reutiliza (así un reintento no duplica videos en el canal)."""
    try:
        cache = json.loads(YT_CACHE.read_text()) if YT_CACHE.is_file() else {}
    except (OSError, ValueError):
        cache = {}
    key = _yt_cache_key(creds, path) + ("" if privacy == "unlisted" else f"|{privacy}")
    if key in cache:
        return cache[key]
    snippet = {"title": title[:100], "description": description[:4900], "categoryId": "22"}
    if tags:
        snippet["tags"] = [t[:30] for t in tags][:15]
    body = {
        "snippet": snippet,
        "status": {"privacyStatus": privacy, "selfDeclaredMadeForKids": False},
    }
    media = MediaFileUpload(str(path), mimetype="video/mp4", chunksize=-1, resumable=True)
    vid = yt.videos().insert(part="snippet,status", body=body, media_body=media).execute()["id"]
    cache[key] = vid
    try:
        YT_CACHE.write_text(json.dumps(cache))
    except OSError as e:
        log.warning("no pude guardar la caché de YouTube: %s", e)
    return vid


def _wait_youtube(yt, ids: list[str], timeout: int = 900) -> None:
    """Google Ads solo acepta el video cuando YouTube terminó de procesarlo."""
    pending, deadline = set(ids), time.monotonic() + timeout
    while pending:
        try:
            items = yt.videos().list(part="status", id=",".join(sorted(pending))).execute().get("items", [])
        except HttpError as e:
            if e.resp.status != 403:
                raise
            # El refresh token solo tiene el permiso youtube.upload (no puede consultar el estado):
            # esperamos un rato fijo y el registro en Google Ads reintenta si aún no está listo.
            log.warning("sin permiso para consultar el estado en YouTube; espera fija de 120 s")
            time.sleep(120)
            return
        for it in items:
            st = it.get("status", {})
            state = st.get("uploadStatus")
            if state == "processed":
                pending.discard(it["id"])
            elif state in ("failed", "rejected", "deleted"):
                why = st.get("failureReason") or st.get("rejectionReason") or ""
                raise HTTPException(502, f"YouTube no aceptó el video {it['id']} ({state} {why}). Revisa el canal en studio.youtube.com")
        if not pending:
            return
        if time.monotonic() > deadline:
            raise HTTPException(504, "YouTube sigue procesando los videos; reintenta en unos minutos (no se duplicarán)")
        time.sleep(15)


def _geo_targets(client: GoogleAdsClient, customer_id: str, countries: list[str], cfg: dict) -> list[str]:
    manual = cfg.get("geo_target_constants", {})
    out, lookup = [], []
    for c in countries:
        if c in manual:
            out.append(f"geoTargetConstants/{manual[c]}")
        elif "-" in c:
            raise HTTPException(400, f"falta config.geo_target_constants['{c}'] (ID de geo target de Google) para {c}")
        else:
            lookup.append(c)
    if lookup:
        ga = client.get_service("GoogleAdsService")
        codes = ",".join(f"'{c}'" for c in lookup if c.isalpha() and len(c) == 2)
        query = (
            "SELECT geo_target_constant.resource_name, geo_target_constant.country_code "
            "FROM geo_target_constant "
            f"WHERE geo_target_constant.country_code IN ({codes}) "
            "AND geo_target_constant.target_type = 'Country' AND geo_target_constant.status = 'ENABLED'"
        )
        found = {}
        for row in ga.search(customer_id=customer_id, query=query):
            found[row.geo_target_constant.country_code] = row.geo_target_constant.resource_name
        missing = [c for c in lookup if c not in found]
        if missing:
            raise HTTPException(400, f"países no reconocidos por Google Ads: {missing}")
        out += [found[c] for c in lookup]
    return out


def _text(client: GoogleAdsClient, text: str, limit: int):
    a = client.get_type("AdTextAsset")
    a.text = text[:limit]
    return a


# ---------- endpoints ----------


class YouTubePostRequest(BaseModel):
    credentials: Credentials
    path: str
    title: str
    description: str = ""
    tags: list[str] = []
    privacy: str = "public"


@app.post("/v1/youtube/post")
def youtube_post(req: YouTubePostRequest):
    """Publicación orgánica (YouTube Shorts): sube el video vertical al canal."""
    if req.privacy not in ("public", "unlisted", "private"):
        raise HTTPException(400, "privacy debe ser public, unlisted o private")
    try:
        yt = _youtube(req.credentials)
        vid = _upload_youtube(yt, req.credentials, _media(req.path), req.title, req.description, req.tags, req.privacy)
    except HttpError as e:
        detail = e.reason if hasattr(e, "reason") else str(e)
        if e.resp.status == 403 and "quota" in str(e).lower():
            detail = "se agotó la cuota diaria de la API de YouTube; se reintentará en el siguiente horario"
        raise HTTPException(502, f"YouTube: {detail}")
    return {"id": vid, "url": f"https://www.youtube.com/shorts/{vid}"}


@app.get("/healthz")
def healthz():
    return "ok"


@app.post("/v1/publish")
def publish(req: PublishRequest):
    cfg = req.account.config
    business_name = cfg.get("business_name")
    logo_path = cfg.get("logo_path")
    if not business_name or not logo_path:
        raise HTTPException(400, "config.business_name y config.logo_path (logo cuadrado en MEDIA_DIR) son obligatorios para Demand Gen")

    client = _client(req.credentials)
    cid = _cid(req.account.external_id)
    enums = client.enums
    status = enums.CampaignStatusEnum.ENABLED if req.campaign.activate else enums.CampaignStatusEnum.PAUSED
    suffix = uuid.uuid4().hex[:6]
    warnings: list[str] = []

    try:
        budget_micros = _budget_micros(client, cid, req.campaign.daily_budget_cents, req.campaign.currency, warnings)

        # Videos primero: se suben a YouTube y se espera a que terminen de procesarse antes de crear
        # la campaña, para no dejar campañas a medias si YouTube falla o tarda.
        yt = _youtube(req.credentials)
        yt_ids: dict[str, str] = {}
        for cr in req.creatives:
            fmt = next((f for f in VIDEO_PREFERENCE if f in cr.videos), None)
            if fmt:
                yt_ids[cr.creative_id] = _upload_youtube(yt, req.credentials, _media(cr.videos[fmt].path), f"{req.campaign.name} {cr.headline}")
        _wait_youtube(yt, list(set(yt_ids.values())))
        # Assets comunes: logo.
        asset_svc = client.get_service("AssetService")
        op = client.get_type("AssetOperation")
        op.create.name = f"{req.campaign.name} logo {suffix}"
        op.create.type_ = enums.AssetTypeEnum.IMAGE
        op.create.image_asset.data = _square_logo(_media(logo_path))
        logo_rn = asset_svc.mutate_assets(customer_id=cid, operations=[op]).results[0].resource_name

        # Presupuesto diario (micros = centavos × 10.000).
        budget_op = client.get_type("CampaignBudgetOperation")
        b = budget_op.create
        b.name = f"{req.campaign.name} budget {suffix}"
        b.amount_micros = budget_micros
        b.delivery_method = enums.BudgetDeliveryMethodEnum.STANDARD
        b.explicitly_shared = False
        budget_rn = client.get_service("CampaignBudgetService").mutate_campaign_budgets(
            customer_id=cid, operations=[budget_op]).results[0].resource_name

        # Campaña Demand Gen.
        camp_op = client.get_type("CampaignOperation")
        c = camp_op.create
        c.name = f"{req.campaign.name} {suffix}"
        c.advertising_channel_type = enums.AdvertisingChannelTypeEnum.DEMAND_GEN
        c.status = status
        c.campaign_budget = budget_rn
        c.contains_eu_political_advertising = enums.EuPoliticalAdvertisingStatusEnum.DOES_NOT_CONTAIN_EU_POLITICAL_ADVERTISING
        if cfg.get("bidding") == "maximize_conversions" or (req.campaign.goal != "clicks" and cfg.get("bidding") != "maximize_clicks"):
            # Requiere acciones de conversión configuradas en la cuenta de Google Ads.
            warnings.append("optimizando por conversiones: la cuenta debe tener acciones de conversión activas")
            client.copy_from(c.maximize_conversions, client.get_type("MaximizeConversions"))
        else:
            client.copy_from(c.target_spend, client.get_type("TargetSpend"))  # = Maximizar clics
        camp_rn = client.get_service("CampaignService").mutate_campaigns(
            customer_id=cid, operations=[camp_op]).results[0].resource_name

        # Grupo de anuncios.
        ag_op = client.get_type("AdGroupOperation")
        ag = ag_op.create
        ag.name = f"{'/'.join(req.campaign.countries)} {req.campaign.age_min}+"
        ag.campaign = camp_rn
        ag.status = enums.AdGroupStatusEnum.ENABLED if req.campaign.activate else enums.AdGroupStatusEnum.PAUSED
        ag_rn = client.get_service("AdGroupService").mutate_ad_groups(
            customer_id=cid, operations=[ag_op]).results[0].resource_name

        # Segmentación: países, idioma y exclusiones de edad.
        crit_ops = []
        for geo in _geo_targets(client, cid, req.campaign.countries, cfg):
            o = client.get_type("AdGroupCriterionOperation")
            o.create.ad_group = ag_rn
            o.create.location.geo_target_constant = geo
            crit_ops.append(o)
        lang = LANGUAGE_CONSTANTS.get(req.campaign.language)
        if lang:
            o = client.get_type("AdGroupCriterionOperation")
            o.create.ad_group = ag_rn
            o.create.language.language_constant = f"languageConstants/{lang}"
            crit_ops.append(o)
        else:
            warnings.append(f"idioma {req.campaign.language} sin mapeo; sin segmentación por idioma")
        # Edad: Demand Gen agrupa las audiencias, así que la edad va en un recurso Audience
        # (no como criterios age_range sueltos, que la API rechaza). Edad desconocida excluida.
        o = client.get_type("AdGroupCriterionOperation")
        o.create.ad_group = ag_rn
        o.create.audience.audience = _age_audience(client, cid, req.campaign.age_min, f"{req.campaign.name} {suffix}")
        crit_ops.append(o)
        client.get_service("AdGroupCriterionService").mutate_ad_group_criteria(customer_id=cid, operations=crit_ops)

        # Un anuncio de video responsivo por variante.
        ads = []
        ad_svc = client.get_service("AdGroupAdService")
        for cr in req.creatives:
            yt_id = yt_ids.get(cr.creative_id)
            if not yt_id:
                warnings.append(f"{cr.creative_id}: sin video")
                continue

            vop = client.get_type("AssetOperation")
            vop.create.name = f"{req.campaign.name} {cr.creative_id[:8]} {suffix}"
            vop.create.type_ = enums.AssetTypeEnum.YOUTUBE_VIDEO
            vop.create.youtube_video_asset.youtube_video_id = yt_id
            video_rn = _register_video(client, asset_svc, cid, vop)

            aop = client.get_type("AdGroupAdOperation")
            aga = aop.create
            aga.ad_group = ag_rn
            aga.status = enums.AdGroupAdStatusEnum.ENABLED if req.campaign.activate else enums.AdGroupAdStatusEnum.PAUSED
            ad = aga.ad
            ad.name = f"{req.campaign.name} · {cr.creative_id[:8]}"
            ad.final_urls.append(req.campaign.landing_url)
            info = ad.demand_gen_video_responsive_ad
            info.headlines.append(_text(client, cr.headline, 40))
            info.long_headlines.append(_text(client, cr.primary_text, 90))
            info.descriptions.append(_text(client, cr.description or cr.primary_text, 90))
            info.business_name.text = business_name[:25]
            v = client.get_type("AdVideoAsset")
            v.asset = video_rn
            info.videos.append(v)
            lg = client.get_type("AdImageAsset")
            lg.asset = logo_rn
            info.logo_images.append(lg)
            ad_rn = ad_svc.mutate_ad_group_ads(customer_id=cid, operations=[aop]).results[0].resource_name
            ads.append({
                "creative_id": cr.creative_id,
                "external_ids": {"ad_group_ad": ad_rn, "ad_group": ag_rn, "campaign": camp_rn, "youtube_video_id": yt_id},
                "status": "ACTIVE" if req.campaign.activate else "PAUSED",
            })
    except GoogleAdsException as e:
        _remove_partial(client, cid, locals().get("camp_rn"))
        raise _ads_error(e)
    except HttpError as e:
        _remove_partial(client, cid, locals().get("camp_rn"))
        raise HTTPException(502, f"YouTube upload: {e}")

    return {"campaign_external_ids": {"campaign": camp_rn, "ad_group": ag_rn, "budget": budget_rn}, "ads": ads, "warnings": warnings}


def _remove_partial(client: GoogleAdsClient, cid: str, camp_rn: str | None) -> None:
    """Si la publicación falla a medias, borra la campaña creada para no dejar restos en la cuenta."""
    if not camp_rn:
        return
    try:
        op = client.get_type("CampaignOperation")
        op.remove = camp_rn
        client.get_service("CampaignService").mutate_campaigns(customer_id=cid, operations=[op])
    except Exception as e:  # noqa: BLE001
        log.warning("no pude borrar la campaña parcial %s: %s", camp_rn, e)


DATE_RANGES = {"last_7d": "LAST_7_DAYS", "last_14d": "LAST_14_DAYS", "last_30d": "LAST_30_DAYS", "today": "TODAY", "yesterday": "YESTERDAY"}


@app.post("/v1/insights")
def insights(req: InsightsRequest):
    client = _client(req.credentials)
    cid = _cid(req.account.external_id)
    by_rn = {r.external_ids["ad_group_ad"]: r.creative_id for r in req.ads if r.external_ids.get("ad_group_ad")}
    if not by_rn:
        return {"metrics": {}}
    rns = ",".join(f"'{rn}'" for rn in by_rn)
    query = (
        "SELECT ad_group_ad.resource_name, metrics.impressions, metrics.clicks, metrics.cost_micros, "
        "metrics.conversions, metrics.video_trueview_views FROM ad_group_ad "
        f"WHERE ad_group_ad.resource_name IN ({rns}) "
        f"AND segments.date DURING {DATE_RANGES.get(req.date_preset, 'LAST_7_DAYS')}"
    )
    out: dict[str, dict] = {}
    try:
        for row in client.get_service("GoogleAdsService").search(customer_id=cid, query=query):
            creative = by_rn.get(row.ad_group_ad.resource_name)
            m = out.setdefault(creative, {"impressions": 0, "clicks": 0, "spend_micros": 0, "conversions": 0.0, "video_views": 0})
            m["impressions"] += row.metrics.impressions
            m["clicks"] += row.metrics.clicks
            m["spend_micros"] += row.metrics.cost_micros
            m["conversions"] += row.metrics.conversions
            m["video_views"] += row.metrics.video_trueview_views
    except GoogleAdsException as e:
        raise _ads_error(e)
    return {"metrics": out}


@app.post("/v1/status")
def set_status(req: StatusRequest):
    if req.status not in ("ACTIVE", "PAUSED"):
        raise HTTPException(400, "status debe ser ACTIVE o PAUSED")
    client = _client(req.credentials)
    cid = _cid(req.account.external_id)
    enums = client.enums
    try:
        if req.status == "ACTIVE":
            camps = {r.external_ids.get("campaign") for r in req.ads} - {None}
            ops = []
            for rn in camps:
                o = client.get_type("CampaignOperation")
                o.update.resource_name = rn
                o.update.status = enums.CampaignStatusEnum.ENABLED
                client.copy_from(o.update_mask, protobuf_helpers.field_mask(None, o.update._pb))
                ops.append(o)
            if ops:
                client.get_service("CampaignService").mutate_campaigns(customer_id=cid, operations=ops)
            ops = []
            for rn in {r.external_ids.get("ad_group") for r in req.ads} - {None}:
                o = client.get_type("AdGroupOperation")
                o.update.resource_name = rn
                o.update.status = enums.AdGroupStatusEnum.ENABLED
                client.copy_from(o.update_mask, protobuf_helpers.field_mask(None, o.update._pb))
                ops.append(o)
            if ops:
                client.get_service("AdGroupService").mutate_ad_groups(customer_id=cid, operations=ops)
        ops = []
        target = enums.AdGroupAdStatusEnum.ENABLED if req.status == "ACTIVE" else enums.AdGroupAdStatusEnum.PAUSED
        for r in req.ads:
            rn = r.external_ids.get("ad_group_ad")
            if not rn:
                continue
            o = client.get_type("AdGroupAdOperation")
            o.update.resource_name = rn
            o.update.status = target
            client.copy_from(o.update_mask, protobuf_helpers.field_mask(None, o.update._pb))
            ops.append(o)
        if ops:
            client.get_service("AdGroupAdService").mutate_ad_group_ads(customer_id=cid, operations=ops)
    except GoogleAdsException as e:
        raise _ads_error(e)
    return {"status": req.status}


class AccountsRequest(BaseModel):
    credentials: Credentials


@app.post("/v1/accounts")
def accounts(req: AccountsRequest):
    """Cuentas de Google Ads a las que tiene acceso el usuario que inició sesión."""
    client = _client(req.credentials)
    out = []
    try:
        names = client.get_service("CustomerService").list_accessible_customers().resource_names
        ga = client.get_service("GoogleAdsService")
        for rn in names[:50]:
            cid = rn.split("/")[-1]
            item = {"id": cid, "name": cid, "currency": "", "manager": False}
            try:
                q = "SELECT customer.id, customer.descriptive_name, customer.currency_code, customer.manager FROM customer LIMIT 1"
                for row in ga.search(customer_id=cid, query=q):
                    item.update(name=row.customer.descriptive_name or cid, currency=row.customer.currency_code, manager=row.customer.manager)
            except GoogleAdsException:
                pass  # sin permiso directo (p. ej. solo vía MCC): se lista igual con su ID
            out.append(item)
    except GoogleAdsException as e:
        raise _ads_error(e)
    return {"accounts": out}


class AccountStatusRequest(BaseModel):
    credentials: Credentials
    account: Account


@app.post("/v1/account-status")
def account_status(req: AccountStatusRequest):
    """Estado de la cuenta de Google Ads: ENABLED, SUSPENDED, CANCELED, CLOSED."""
    try:
        client = _client(req.credentials)
    except HTTPException as e:
        return {"status": "error", "detail": str(e.detail), "name": ""}
    try:
        rows = client.get_service("GoogleAdsService").search(
            customer_id=_cid(req.account.external_id),
            query="SELECT customer.status, customer.descriptive_name FROM customer LIMIT 1")
        for row in rows:
            st = row.customer.status.name
            status = {"ENABLED": "active", "SUSPENDED": "disabled", "CANCELED": "closed", "CLOSED": "closed"}.get(st, "unknown")
            detail = {"disabled": "Google suspendió la cuenta (revisa los avisos de políticas o de facturación)",
                      "closed": "cuenta cancelada o cerrada"}.get(status, "")
            return {"status": status, "detail": detail, "name": row.customer.descriptive_name}
    except GoogleAdsException as e:
        msg = "; ".join(err.message for err in e.failure.errors)[:300]
        if "DEVELOPER_TOKEN" in str(e.failure) or "developer token" in msg.lower():
            return {"status": "error", "detail": f"developer token sin acceso a producción todavía: {msg}", "name": ""}
        return {"status": "error", "detail": f"Google Ads: {msg}", "name": ""}
    return {"status": "unknown", "detail": "", "name": ""}
