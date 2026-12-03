"""ads-sandbox: conector falso con el mismo contrato que ads-meta / ads-google.

Sirve para desarrollo y demos: no gasta dinero ni toca cuentas reales. Genera IDs
ficticios y métricas sintéticas (deterministas por anuncio) para probar el optimizador.
"""

from __future__ import annotations

import hashlib
import os
import uuid
from pathlib import Path

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

PLATFORM = os.getenv("SANDBOX_PLATFORM", "sandbox")
MEDIA_DIR = Path(os.getenv("MEDIA_DIR", "/data")).resolve()
app = FastAPI(title=f"ZENTRIX ads-sandbox ({PLATFORM})")
STATE: dict[str, str] = {}  # ad_id -> status


class AdRef(BaseModel):
    creative_id: str
    external_ids: dict[str, str]


@app.get("/healthz")
def healthz():
    return "ok"


@app.post("/v1/publish")
def publish(req: dict):
    status = "ACTIVE" if req["campaign"].get("activate") else "PAUSED"
    camp = f"{PLATFORM}-camp-{uuid.uuid4().hex[:8]}"
    adset = f"{PLATFORM}-adset-{uuid.uuid4().hex[:8]}"
    ads = []
    for cr in req["creatives"]:
        for v in cr["videos"].values():
            if not Path(v["path"]).resolve().is_file():
                raise HTTPException(400, f"video inexistente: {v['path']}")
        ad_id = f"{PLATFORM}-ad-{uuid.uuid4().hex[:8]}"
        STATE[ad_id] = status
        ads.append({"creative_id": cr["creative_id"], "external_ids": {"ad_id": ad_id, "campaign_id": camp, "adset_id": adset,
                                                                    "video_id": f"{PLATFORM}-video-{uuid.uuid4().hex[:8]}"}, "status": status})
    return {"campaign_external_ids": {"campaign_id": camp, "adset_id": adset}, "ads": ads, "warnings": ["sandbox: nada se publicó de verdad"]}


@app.post("/v1/insights")
def insights(req: dict):
    out = {}
    for ref in req["ads"]:
        ad_id = ref["external_ids"].get("ad_id", "")
        h = int(hashlib.sha256(ad_id.encode()).hexdigest(), 16)
        impressions = 5000 + h % 20000
        ctr = 0.003 + (h >> 20) % 30 / 1000  # 0.3% – 3.2%
        out[ref["creative_id"]] = {
            "impressions": impressions, "clicks": int(impressions * ctr),
            "spend_micros": impressions * 4000, "conversions": 0.0, "video_views": impressions // 3,
        }
    return {"metrics": out}


@app.post("/v1/status")
def status(req: dict):
    for ref in req["ads"]:
        STATE[ref["external_ids"].get("ad_id", "")] = req["status"]
    return {"status": req["status"]}


@app.post("/v1/pixels")
def pixels(req: dict):
    return {"pixels": [{"id": "1234567890", "name": "Píxel de prueba", "last_fired_time": ""}]}


@app.post("/v1/account-status")
def account_status(req: dict):
    """Simulación: una cuenta cuyo ID contiene "disabled" o "payment" aparece con ese problema."""
    ext = str(req.get("account", {}).get("external_id", ""))
    if "disabled" in ext:
        return {"status": "disabled", "detail": "incumplimiento de las políticas de publicidad (simulado)", "name": ext}
    if "payment" in ext:
        return {"status": "payment", "detail": "saldo sin pagar (simulado)", "name": ext}
    return {"status": "active", "detail": "", "name": ext}


def _h(*parts: str) -> int:
    return int(hashlib.sha256("|".join(parts).encode()).hexdigest(), 16)


@app.post("/v1/breakdown")
def breakdown(req: dict):
    """Desglose sintético por país, edad y ubicación (determinista por conjunto)."""
    countries = req.get("countries") or ["MX", "CO", "PE"]
    keys = {
        "country": countries,
        "age": ["18-24", "25-34", "35-44", "45-54", "55-64", "65+"],
        "placement": ["facebook · feed", "instagram · reels", "instagram · story", "facebook · video_feeds", "audience_network · classic"],
    }
    rows = []
    for sid in req.get("adset_ids", []):
        for dim, ks in keys.items():
            for k in ks:
                h = _h(sid, dim, k)
                impressions = 800 + h % 9000
                ctr = 0.002 + (h >> 16) % 25 / 1000
                rows.append({"dimension": dim, "key": k, "impressions": impressions, "clicks": int(impressions * ctr),
                             "spend_micros": impressions * (2000 + (h >> 8) % 5000), "conversions": 0.0})
    return {"rows": rows}


@app.post("/v1/adset/update")
def adset_update(req: dict):
    return {"updated": sorted(k for k in ("countries", "daily_budget_cents") if req.get(k) is not None)}


@app.post("/v1/audiences")
def audiences(req: dict):
    out = [{"id": f"{PLATFORM}-aud-{uuid.uuid4().hex[:8]}", "kind": "vieron el video"}]
    if (req.get("account") or {}).get("config", {}).get("page_id"):
        out.append({"id": f"{PLATFORM}-aud-{uuid.uuid4().hex[:8]}", "kind": "interactuaron con la página"})
    return {"audiences": out, "warnings": ["sandbox: públicos simulados"]}
