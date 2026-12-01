"""creative-ai: genera guiones de video y copies de anuncios con Claude.

Cada variante trae un ángulo creativo distinto (para pruebas A/B), escenas con
duración, voz en off, CTA y el aviso legal obligatorio de cada jurisdicción.
"""

from __future__ import annotations

import json
import logging
import os

import anthropic
from fastapi import FastAPI, HTTPException
from pydantic import BaseModel, Field

log = logging.getLogger("creative-ai")
logging.basicConfig(level=logging.INFO)

MODEL = os.getenv("CLAUDE_MODEL", "claude-opus-5-5")
EFFORT = os.getenv("CLAUDE_EFFORT", "high")
OFFLINE = os.getenv("CREATIVE_AI_OFFLINE") == "1"  # forzar guiones de plantilla (desarrollo)
ENV_KEY = os.getenv("ANTHROPIC_API_KEY", "").strip()

app = FastAPI(title="ZENTRIX creative-ai")


# ---------- modelos (coinciden con el contrato del orquestador) ----------


class Scene(BaseModel):
    text: str = Field(description="Texto corto en pantalla (máx. ~7 palabras)")
    visual: str = Field(description="Descripción del fondo/plano: colores, objetos, movimiento")
    stock_query: str = Field(description="2 a 4 palabras clave EN INGLÉS para buscar un clip de video de stock que ilustre la escena, "
                             "p. ej. 'roulette wheel closeup', 'business team laptop', 'phone payment'. Sin marcas ni personas famosas.")
    duration_s: float = Field(description="Duración de la escena en segundos (2 a 5)")


class Script(BaseModel):
    angle: str = Field(description="Ángulo creativo de esta variante, p. ej. 'emoción en vivo', 'bono de bienvenida'")
    headline: str = Field(description="Titular del anuncio (máx. 40 caracteres)")
    primary_text: str = Field(description="Texto principal del anuncio (máx. 125 caracteres)")
    description: str = Field(description="Descripción corta (máx. 30 caracteres)")
    voiceover: str = Field(description="Locución completa del video")
    cta: str = Field(description="Llamado a la acción corto")
    disclaimer: str = Field(description="Aviso legal: edad mínima y mensaje de juego responsable obligatorio")
    scenes: list[Scene]
    hashtags: list[str]


class ScriptSet(BaseModel):
    variants: list[Script]


class ScriptsRequest(BaseModel):
    kind: str = "operator"  # operator (casino B2C) | b2b (herramientas para casinos)
    brand: dict = {}
    brief: dict | str
    language: str = "es"
    countries: list[str]
    variants: int = 3
    age_min: int = 18
    required_disclaimers: dict[str, list[str]] = {}
    landing_url: str = ""
    anthropic_api_key: str = ""  # la que el usuario guardó en el panel
    goal: str = "clicks"  # clicks | leads | registrations | purchases
    insights: dict | None = None  # ganadores/perdedores de campañas anteriores


GOALS = {
    "clicks": "llevar tráfico a la web",
    "leads": "conseguir contactos / solicitudes de demo (el CTA debe invitar a pedir información o una demo)",
    "registrations": "conseguir registros (el CTA debe invitar a registrarse)",
    "purchases": "conseguir compras o depósitos (el CTA debe invitar a empezar ahora; sin prometer ganancias)",
}


def _pct(x: float) -> str:
    return f"{x * 100:.2f}".replace(".", ",") + " %"


def _insights_text(ins: dict | None) -> str:
    """Convierte las métricas reales del cliente en instrucciones para la IA."""
    if not ins:
        return ""
    lines = []
    for w in ins.get("winners") or []:
        lines.append(f"- GANADOR · ángulo «{w['angle']}» (titular: «{w.get('headline', '')}») · CTR {_pct(w.get('ctr', 0))} · "
                     f"{w.get('conversions', 0):.0f} conversiones en {w.get('impressions', 0)} impresiones")
    for l in ins.get("losers") or []:
        lines.append(f"- PERDEDOR · ángulo «{l['angle']}» · CTR {_pct(l.get('ctr', 0))} · {l.get('conversions', 0):.0f} conversiones")
    tested = ins.get("tested") or []
    if not lines and not tested:
        return ""
    out = "\n\nAprendizajes reales de las campañas anteriores de esta marca:\n" + ("\n".join(lines) if lines else "- Aún sin ganadores claros.")
    if tested:
        out += "\nÁngulos ya probados: " + ", ".join(f"«{t}»" for t in tested[:30])
    out += ("\n\nCómo usarlos: aproximadamente la mitad de las variantes deben ser EVOLUCIONES de los ganadores "
            "(mismo ángulo, nuevo gancho, nuevo titular, nueva primera escena). No repitas los perdedores. "
            "El resto, ángulos nuevos que todavía no se hayan probado. Indica en `angle` el nombre del ángulo; "
            "para una evolución usa exactamente el mismo nombre del ganador.")
    return out


class Violation(BaseModel):
    code: str
    severity: str = "block"
    field: str = ""
    message: str


class ReviseRequest(BaseModel):
    script: Script
    violations: list[Violation]
    language: str = "es"
    age_min: int = 18
    required_disclaimers: dict[str, list[str]] = {}
    anthropic_api_key: str = ""


# ---------- prompts ----------

SYSTEM = """Eres el director creativo de una agencia especializada en publicidad para operadores de casino y apuestas con licencia.
Escribes guiones para anuncios de video cortos (Reels, Shorts, Stories, YouTube) y sus textos para Meta Ads y Google Ads.

Reglas que SIEMPRE cumples (son requisitos legales y de las plataformas, no sugerencias):
- Nunca prometas ganancias, ni seguras ni probables. Nada de "gana seguro", "sin riesgo", "dinero fácil", "garantizado".
- Nunca presentes el juego como solución a problemas económicos, alternativa al trabajo, ni forma de recuperar pérdidas.
- Nunca asocies el juego con éxito social, sexual o profesional.
- Nada que atraiga a menores: ni personajes infantiles, ni escuelas, ni estética de dibujos animados, ni la palabra niños/kids.
- Sin presión ni urgencia engañosa ("no lo pienses", "ahora o nunca").
- Siempre incluye en `disclaimer` la edad mínima con el formato exacto "{age}+" y al menos uno de los avisos obligatorios por país.
- Muestra el aviso de edad también en la última escena.

Sí puedes vender: entretenimiento, emoción, variedad de juegos, mesas en vivo, experiencia de usuario, rapidez de pagos,
seguridad y licencia, atención 24/7 y bonos (siempre "aplican términos y condiciones").

Estilo de video: ritmo rápido, 15 a 25 segundos en total, 4 a 7 escenas, texto en pantalla muy corto y legible,
la primera escena engancha en menos de 2 segundos. Cada variante usa un ángulo creativo claramente distinto."""


SYSTEM_B2B = """Eres el director creativo de una agencia B2B que vende software, plataformas, servicios y herramientas
a operadores de casino y apuestas (dueños, directores de marketing, de producto y de operaciones).
Escribes guiones para anuncios de video cortos (Reels, Shorts, Stories, YouTube) y sus textos para Meta Ads y Google Ads.

El público son empresas, no jugadores: habla de resultados de negocio (más registros, retención, ingresos, ahorro de costos,
automatización, cumplimiento normativo, tiempo de integración, soporte, casos de éxito). Nunca invites al público a apostar.
Las afirmaciones deben ser defendibles: sin cifras inventadas; si das un número, preséntalo como ejemplo o "hasta".
`disclaimer` debe ser una línea corta como "Solo para empresas del sector" o "Aplican términos".

Estilo de video: ritmo rápido, 15 a 25 segundos, 4 a 7 escenas, texto en pantalla muy corto y legible,
gancho en menos de 2 segundos. Cada variante usa un ángulo claramente distinto."""


def _brief_text(req: ScriptsRequest) -> str:
    disclaimers = "\n".join(f"- {c}: uno de {', '.join(repr(d) for d in ds)}" for c, ds in req.required_disclaimers.items())
    return f"""Genera {req.variants} variantes de anuncio de video.

Idioma: {req.language}
Países / jurisdicciones: {', '.join(req.countries)}
Edad mínima: {req.age_min}+
Avisos obligatorios por jurisdicción (incluye al menos uno de cada lista en el disclaimer):
{disclaimers or '- (ninguno adicional)'}
URL de destino: {req.landing_url}
Objetivo de la campaña: {GOALS.get(req.goal, GOALS["clicks"])}

Marca:
{json.dumps(req.brand, ensure_ascii=False, indent=2)}

Brief del cliente:
{req.brief if isinstance(req.brief, str) else json.dumps(req.brief, ensure_ascii=False, indent=2)}{_insights_text(req.insights)}"""


def _key(req_key: str) -> str:
    """Clave del panel > clave del .env > '' (modo plantilla)."""
    if OFFLINE:
        return ""
    return (req_key or "").strip() or ENV_KEY


def _call(user: str, key: str, system: str = SYSTEM) -> BaseModel:
    try:
        return _call_api(user, anthropic.Anthropic(api_key=key), system)
    except anthropic.AuthenticationError:
        raise HTTPException(502, "Claude: la clave de API es inválida o fue revocada (cámbiala en Ajustes)")
    except anthropic.PermissionDeniedError as e:
        raise HTTPException(502, f"Claude: permiso denegado: {e.message}")
    except anthropic.RateLimitError:
        raise HTTPException(503, "Claude: límite de uso alcanzado, reintenta en unos minutos")
    except anthropic.APIStatusError as e:
        log.error("Claude API %s: %s", e.status_code, e.message)
        raise HTTPException(502, f"Claude API {e.status_code}: {e.message}")
    except anthropic.APIConnectionError as e:
        raise HTTPException(502, f"Claude: no se pudo conectar: {e}")


def _call_api(user: str, client: anthropic.Anthropic, system: str) -> BaseModel:
    resp = client.beta.messages.parse(
        model=MODEL,
        max_tokens=16000,
        system=system,
        thinking={"type": "adaptive"},
        output_config={"effort": EFFORT},
        betas=["server-side-fallback-2026-07-01"],
        fallbacks="default",
        messages=[{"role": "user", "content": user}],
        output_format=ScriptSet,
    )
    if resp.stop_reason == "refusal":
        raise HTTPException(422, "el modelo rechazó el brief; revísalo")
    if resp.stop_reason == "max_tokens" or resp.parsed_output is None:
        raise HTTPException(502, f"respuesta incompleta del modelo (stop_reason={resp.stop_reason})")
    log.info("tokens in=%s out=%s", resp.usage.input_tokens, resp.usage.output_tokens)
    return resp.parsed_output


# ---------- modo offline (desarrollo) ----------


def _offline_variants(req: ScriptsRequest) -> ScriptSet:
    disclaimer_parts = [f"{req.age_min}+"]
    for ds in req.required_disclaimers.values():
        if ds and ds[0] not in disclaimer_parts:
            disclaimer_parts.append(ds[0].capitalize())
    disclaimer = ". ".join(disclaimer_parts) + "."
    name = req.brand.get("name", "Tu casino")
    angles = ["Mesas en vivo", "Variedad de juegos", "Pagos rápidos", "Atención 24/7", "Bono de bienvenida"]
    if req.kind == "b2b":
        disclaimer = "Solo para empresas del sector."
        angles = ["Integración en días", "Más registros", "Automatiza tu marketing", "Soporte 24/7", "Cumplimiento normativo"]
    out = []
    for i in range(req.variants):
        angle = angles[i % len(angles)]
        out.append(Script(
            angle=angle,
            headline=f"{name}: {angle}",
            primary_text=(f"{angle} para tu casino con {name}. Agenda una demo." if req.kind == "b2b"
                          else f"Descubre {angle.lower()} en {name}. Entretenimiento con licencia."),
            description="Agenda una demo" if req.kind == "b2b" else "Juega con licencia",
            voiceover=(f"{name}. {angle}. La tecnología que tu casino necesita." if req.kind == "b2b"
                       else f"{name}. {angle}. Entretenimiento responsable para adultos."),
            cta="Conoce más",
            disclaimer=disclaimer,
            scenes=[
                Scene(text=name, visual="logo sobre fondo con luces", duration_s=2.5,
                      stock_query="business team office" if req.kind == "b2b" else "casino lights"),
                Scene(text=angle, visual="mesa de juego con luces de neón", duration_s=3.5,
                      stock_query="data dashboard laptop" if req.kind == "b2b" else "roulette wheel"),
                Scene(text="Resultados medibles" if req.kind == "b2b" else "Con licencia y seguro", visual="gráficas y escudo", duration_s=3,
                      stock_query="growth chart screen" if req.kind == "b2b" else "phone payment"),
                Scene(text=f"Conoce más · {disclaimer}", visual="logo y botón", duration_s=3, stock_query="city night lights"),
            ],
            hashtags=["casino", "entretenimiento"],
        ))
    return ScriptSet(variants=out)


# ---------- endpoints ----------


@app.get("/healthz")
def healthz():
    return "ok"


@app.post("/v1/scripts", response_model=ScriptSet)
def scripts(req: ScriptsRequest):
    req.variants = max(1, min(req.variants, 10))
    key = _key(req.anthropic_api_key)
    if not key:
        return _offline_variants(req)
    result = _call(_brief_text(req), key, SYSTEM_B2B if req.kind == "b2b" else SYSTEM)
    return ScriptSet(variants=result.variants[: req.variants])


@app.post("/v1/scripts/revise", response_model=Script)
def revise(req: ReviseRequest):
    key = _key(req.anthropic_api_key)
    if not key:
        fixed = req.script.model_copy()
        fixed.disclaimer = f"{req.age_min}+. " + ". ".join(ds[0].capitalize() for ds in req.required_disclaimers.values() if ds) + "."
        return fixed
    problems = "\n".join(f"- [{v.code}] campo `{v.field}`: {v.message}" for v in req.violations)
    disclaimers = "\n".join(f"- {c}: uno de {ds}" for c, ds in req.required_disclaimers.items())
    user = f"""El revisor de cumplimiento rechazó este guion. Corrígelo cambiando lo mínimo necesario y conservando el ángulo creativo.
Devuelve exactamente 1 variante.

Problemas detectados:
{problems}

Edad mínima: {req.age_min}+
Avisos obligatorios:
{disclaimers or '- (ninguno adicional)'}
Idioma: {req.language}

Guion original:
{req.script.model_dump_json(indent=2)}"""
    result = _call(user, key)
    if not result.variants:
        raise HTTPException(502, "el modelo no devolvió la variante corregida")
    return result.variants[0]


class VerifyRequest(BaseModel):
    anthropic_api_key: str


@app.post("/v1/verify-key")
def verify_key(req: VerifyRequest):
    """Valida una clave sin gastar tokens (lista modelos)."""
    try:
        anthropic.Anthropic(api_key=req.anthropic_api_key.strip()).models.retrieve(MODEL)
    except anthropic.AuthenticationError:
        raise HTTPException(400, "clave inválida o revocada")
    except anthropic.NotFoundError:
        raise HTTPException(400, f"la clave funciona pero no tiene acceso al modelo {MODEL}")
    except anthropic.APIStatusError as e:
        raise HTTPException(502, f"Claude API {e.status_code}: {e.message}")
    except anthropic.APIConnectionError as e:
        raise HTTPException(502, f"no se pudo conectar con Claude: {e}")
    return {"ok": True, "model": MODEL}
