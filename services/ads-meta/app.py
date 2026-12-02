"""ads-meta: conector con la Marketing API de Meta (Facebook / Instagram).

Cada operador usa SU cuenta publicitaria (que debe tener la autorización escrita
de Meta para anuncios de juego con dinero real). Las credenciales llegan por
request desde el orquestador y nunca se guardan aquí.

Todo se crea en PAUSA salvo que la campaña pida `activate=true`.
"""

from __future__ import annotations

import logging
import os
from pathlib import Path

from facebook_business.adobjects.ad import Ad
from facebook_business.adobjects.adaccount import AdAccount
from facebook_business.adobjects.adimage import AdImage
from facebook_business.adobjects.adset import AdSet
from facebook_business.adobjects.advideo import AdVideo
from facebook_business.adobjects.campaign import Campaign
from facebook_business.api import FacebookAdsApi
from facebook_business.exceptions import FacebookRequestError
from facebook_business.session import FacebookSession
from fastapi import FastAPI, HTTPException
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from pydantic import BaseModel

log = logging.getLogger("ads-meta")
logging.basicConfig(level=logging.INFO)

MEDIA_DIR = Path(os.getenv("MEDIA_DIR", "/data")).resolve()
API_VERSION = os.getenv("META_API_VERSION") or None
# Orden de preferencia de formato de video para Reels/Stories/Feed.
VIDEO_PREFERENCE = ["9x16", "1x1", "16x9"]
DEFAULT_CONVERSIONS = [
    "offsite_conversion.fb_pixel_complete_registration", "complete_registration",
    "offsite_conversion.fb_pixel_purchase", "purchase",
    "offsite_conversion.fb_pixel_lead", "lead",
]

# Objetivo de ZENTRIX → (objetivo de campaña de Meta, evento del píxel que se optimiza)
GOALS = {
    "leads": ("OUTCOME_LEADS", "LEAD"),
    "registrations": ("OUTCOME_LEADS", "COMPLETE_REGISTRATION"),
    "purchases": ("OUTCOME_SALES", "PURCHASE"),
}


def _optimization(goal: str, cfg: dict, warnings: list[str]) -> tuple[str, dict]:
    """Devuelve (objetivo de campaña, campos del conjunto de anuncios) según el objetivo pedido."""
    if goal in GOALS:
        pixel = str(cfg.get("pixel_id") or "").strip()
        if pixel:
            objective, event = GOALS[goal]
            return objective, {"optimization_goal": "OFFSITE_CONVERSIONS",
                               "promoted_object": {"pixel_id": pixel, "custom_event_type": event}}
        warnings.append("sin píxel de Meta configurado: se optimiza por clics en lugar de conversiones")
    return "OUTCOME_TRAFFIC", {"optimization_goal": "LINK_CLICKS"}

app = FastAPI(title="ZENTRIX ads-meta")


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
        msg = "no se pudo conectar con Meta; revisa la conexión a internet del servidor"
    return JSONResponse(status_code=502, content={"detail": f"Meta: {msg[:500]}"})


# ---------- contratos ----------


class Credentials(BaseModel):
    access_token: str
    app_id: str | None = None
    app_secret: str | None = None


class Account(BaseModel):
    external_id: str           # act_1234567890
    config: dict = {}          # page_id, instagram_user_id, region_keys, cta_type, conversion_action_types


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


def _api(c: Credentials) -> FacebookAdsApi:
    # Una instancia por request: varios operadores pueden publicar en paralelo sin compartir token.
    return FacebookAdsApi(FacebookSession(c.app_id, c.app_secret, c.access_token), api_version=API_VERSION)


def _act(external_id: str) -> str:
    return external_id if external_id.startswith("act_") else f"act_{external_id}"


def _media(path: str) -> str:
    p = Path(path).resolve()
    if not str(p).startswith(str(MEDIA_DIR)) or not p.is_file():
        raise HTTPException(400, f"archivo fuera de MEDIA_DIR o inexistente: {path}")
    return str(p)


def _geo(countries: list[str], cfg: dict) -> dict:
    """Países ISO-2 directos; jurisdicciones sub-nacionales ("CA-ON") requieren el key de región de Meta."""
    geo: dict = {"countries": [], "regions": []}
    region_keys = cfg.get("region_keys", {})
    for c in countries:
        if "-" in c:
            key = region_keys.get(c)
            if not key:
                raise HTTPException(400, f"falta config.region_keys['{c}'] (key de región de Meta) para segmentar {c}")
            geo["regions"].append({"key": str(key)})
        else:
            geo["countries"].append(c)
    return {k: v for k, v in geo.items() if v}


def _cta(text: str, cfg: dict) -> str:
    if cfg.get("cta_type"):
        return cfg["cta_type"]
    t = text.lower()
    if any(w in t for w in ("regist", "sign up", "cadastr", "únete", "unete")):
        return "SIGN_UP"
    return "LEARN_MORE"


def _fb_error(e: FacebookRequestError) -> HTTPException:
    msg = e.api_error_message() or str(e)
    log.error("Meta API: %s (code=%s subcode=%s)", msg, e.api_error_code(), e.api_error_subcode())
    return HTTPException(502, f"Meta API: {msg} (code={e.api_error_code()}, subcode={e.api_error_subcode()})")


# ---------- endpoints ----------


@app.get("/healthz")
def healthz():
    return "ok"


@app.post("/v1/publish")
def publish(req: PublishRequest):
    cfg = req.account.config
    page_id = cfg.get("page_id")
    if not page_id:
        raise HTTPException(400, "config.page_id es obligatorio para Meta")
    api = _api(req.credentials)
    act_id = _act(req.account.external_id)
    account = AdAccount(act_id, api=api)
    status = "ACTIVE" if req.campaign.activate else "PAUSED"
    warnings: list[str] = []

    objective, opt = _optimization(req.campaign.goal, cfg, warnings)
    try:
        campaign = account.create_campaign(params={
            "name": req.campaign.name,
            "objective": objective,
            "status": status,
            "special_ad_categories": [],
            "is_adset_budget_sharing_enabled": False,
        })
        targeting = {
            "geo_locations": _geo(req.campaign.countries, cfg),
            "age_min": req.campaign.age_min,
            "age_max": 65,
        }
        adset = account.create_ad_set(params={
            "name": f"{req.campaign.name} · {'/'.join(req.campaign.countries)} · {req.campaign.age_min}+",
            "campaign_id": campaign["id"],
            # La Marketing API usa la unidad mínima de la moneda de la cuenta (centavos).
            "daily_budget": req.campaign.daily_budget_cents,
            "billing_event": "IMPRESSIONS",
            **opt,
            "bid_strategy": "LOWEST_COST_WITHOUT_CAP",
            "destination_type": "WEBSITE",
            "targeting": targeting,
            "status": status,
        })

        ads = []
        for cr in req.creatives:
            fmt = next((f for f in VIDEO_PREFERENCE if f in cr.videos), None)
            if not fmt:
                warnings.append(f"{cr.creative_id}: sin video")
                continue
            vf = cr.videos[fmt]
            video = AdVideo(parent_id=act_id, api=api)
            video[AdVideo.Field.filepath] = _media(vf.path)
            video[AdVideo.Field.name] = f"{req.campaign.name} {cr.creative_id[:8]} {fmt}"
            video.remote_create()
            video.waitUntilEncodingReady(interval=10, timeout=900)

            image = AdImage(parent_id=act_id, api=api)
            image[AdImage.Field.filename] = _media(vf.thumbnail)
            image.remote_create()

            story = {
                "page_id": page_id,
                "video_data": {
                    "video_id": video["id"],
                    "image_hash": image[AdImage.Field.hash],
                    "title": cr.headline,
                    "message": cr.primary_text,
                    "link_description": cr.description,
                    "call_to_action": {"type": _cta(cr.cta, cfg), "value": {"link": req.campaign.landing_url}},
                },
            }
            if cfg.get("instagram_user_id"):
                story["instagram_user_id"] = cfg["instagram_user_id"]
            creative = account.create_ad_creative(params={"name": f"{req.campaign.name} {cr.creative_id[:8]}", "object_story_spec": story})
            ad = account.create_ad(params={
                "name": f"{req.campaign.name} · {cr.creative_id[:8]}",
                "adset_id": adset["id"],
                "creative": {"creative_id": creative["id"]},
                "status": status,
            })
            ads.append({
                "creative_id": cr.creative_id,
                "external_ids": {"ad_id": ad["id"], "creative_id": creative["id"], "video_id": video["id"],
                                 "adset_id": adset["id"], "campaign_id": campaign["id"]},
                "status": status,
            })
    except FacebookRequestError as e:
        raise _fb_error(e)

    return {"campaign_external_ids": {"campaign_id": campaign["id"], "adset_id": adset["id"]}, "ads": ads, "warnings": warnings}


@app.post("/v1/insights")
def insights(req: InsightsRequest):
    api = _api(req.credentials)
    conv_types = set(req.account.config.get("conversion_action_types", DEFAULT_CONVERSIONS))
    out = {}
    try:
        for ref in req.ads:
            ad_id = ref.external_ids.get("ad_id")
            if not ad_id:
                continue
            rows = Ad(ad_id, api=api).get_insights(
                fields=["impressions", "clicks", "spend", "actions"],
                params={"date_preset": req.date_preset},
            )
            m = {"impressions": 0, "clicks": 0, "spend_micros": 0, "conversions": 0.0, "video_views": 0}
            for r in rows:
                m["impressions"] += int(r.get("impressions", 0))
                m["clicks"] += int(r.get("clicks", 0))
                m["spend_micros"] += int(float(r.get("spend", 0)) * 1_000_000)
                for a in r.get("actions", []) or []:
                    if a.get("action_type") in conv_types:
                        m["conversions"] += float(a.get("value", 0))
                    if a.get("action_type") == "video_view":
                        m["video_views"] += int(float(a.get("value", 0)))
            out[ref.creative_id] = m
    except FacebookRequestError as e:
        raise _fb_error(e)
    return {"metrics": out}


@app.post("/v1/status")
def set_status(req: StatusRequest):
    if req.status not in ("ACTIVE", "PAUSED"):
        raise HTTPException(400, "status debe ser ACTIVE o PAUSED")
    api = _api(req.credentials)
    try:
        if req.status == "ACTIVE":
            # Para que un anuncio entregue, su campaña y su conjunto también deben estar activos.
            for cid in {r.external_ids.get("campaign_id") for r in req.ads} - {None}:
                Campaign(cid, api=api).api_update(params={"status": "ACTIVE"})
            for sid in {r.external_ids.get("adset_id") for r in req.ads} - {None}:
                AdSet(sid, api=api).api_update(params={"status": "ACTIVE"})
        for r in req.ads:
            if r.external_ids.get("ad_id"):
                Ad(r.external_ids["ad_id"], api=api).api_update(params={"status": req.status})
    except FacebookRequestError as e:
        raise _fb_error(e)
    return {"status": req.status}


class PixelsRequest(BaseModel):
    credentials: Credentials
    account: Account


@app.post("/v1/pixels")
def pixels(req: PixelsRequest):
    """Píxeles de la cuenta publicitaria (para optimizar por conversiones)."""
    api = _api(req.credentials)
    try:
        rows = AdAccount(_act(req.account.external_id), api=api).get_ads_pixels(fields=["id", "name", "last_fired_time"])
        return {"pixels": [{"id": p["id"], "name": p.get("name", ""), "last_fired_time": p.get("last_fired_time", "")} for p in rows]}
    except FacebookRequestError as e:
        raise _fb_error(e)


# account_status de la Marketing API → estado de ZENTRIX
ACCOUNT_STATUS = {1: "active", 201: "active", 2: "disabled", 3: "payment", 8: "payment", 9: "payment",
                  7: "review", 100: "closed", 101: "closed", 202: "closed"}
DISABLE_REASON = {
    0: "", 1: "incumplimiento de las políticas de publicidad", 2: "revisión de propiedad intelectual",
    3: "riesgo en el método de pago", 4: "cuenta cerrada por inactividad o integridad", 5: "revisión de cumplimiento",
    6: "revisión de integridad del negocio", 7: "cierre permanente", 8: "cuenta de revendedor sin uso", 9: "cuenta sin uso",
}


@app.post("/v1/account-status")
def account_status(req: PixelsRequest):
    """Estado de la cuenta publicitaria: activa, deshabilitada (y por qué), pago pendiente, etc."""
    api = _api(req.credentials)
    try:
        acc = AdAccount(_act(req.account.external_id), api=api).api_get(fields=["name", "account_status", "disable_reason"])
    except FacebookRequestError as e:
        code = e.api_error_code()
        if code in (190, 102):
            return {"status": "error", "detail": "el token caducó o fue revocado: vuelve a conectar la cuenta", "name": ""}
        if code in (10, 200, 270, 294):
            return {"status": "error", "detail": "el token no tiene permiso sobre esta cuenta publicitaria", "name": ""}
        return {"status": "error", "detail": f"Meta: {e.api_error_message()}", "name": ""}
    st = int(acc.get("account_status", 0) or 0)
    reason = DISABLE_REASON.get(int(acc.get("disable_reason", 0) or 0), "")
    status = ACCOUNT_STATUS.get(st, "unknown")
    detail = {"active": "", "disabled": reason or "deshabilitada por Meta", "payment": "hay un saldo sin pagar o un problema con el método de pago",
              "review": "Meta está revisando la cuenta", "closed": "cuenta cerrada"}.get(status, f"estado {st}")
    return {"status": status, "detail": detail, "name": acc.get("name", "")}
