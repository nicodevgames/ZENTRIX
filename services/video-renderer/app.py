"""video-renderer: convierte un guion en videos publicitarios listos para Meta y Google.

- Renderiza los formatos 9x16 (Reels/Stories/Shorts), 1x1 (feed) y 16x9 (YouTube in-stream).
- Fondos: assets de la marca (imágenes o clips) o degradados animados con los colores de la marca.
- Voz en off opcional con TTS (ElevenLabs) y música de fondo opcional.
- El aviso de edad y de juego responsable queda grabado en el video durante toda la duración.
"""

from __future__ import annotations

import hashlib
import json
import logging
import os
import re
import shutil
import subprocess
import tempfile
import textwrap
import time
from pathlib import Path

import httpx
from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

log = logging.getLogger("video-renderer")
logging.basicConfig(level=logging.INFO)

MEDIA_DIR = Path(os.getenv("MEDIA_DIR", "/data"))
FONT = os.getenv("FONT_FILE", "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf")
FONT_REGULAR = os.getenv("FONT_FILE_REGULAR", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf")
TTS_PROVIDER = os.getenv("TTS_PROVIDER", "none")  # none | elevenlabs
ELEVENLABS_VOICE = os.getenv("ELEVENLABS_VOICE_ID", "")
ELEVENLABS_MODEL = os.getenv("ELEVENLABS_MODEL", "eleven_multilingual_v2")
FPS = 30

FORMATS = {"9x16": (1080, 1920), "1x1": (1080, 1080), "16x9": (1920, 1080)}
IMAGE_EXT = {".png", ".jpg", ".jpeg", ".webp"}

app = FastAPI(title="ZENTRIX video-renderer")


class ClipRef(BaseModel):
    path: str
    start_s: float = 0
    duration_s: float = 0


class Scene(BaseModel):
    text: str
    visual: str = ""
    stock_query: str = ""
    duration_s: float = 3.0
    clip: ClipRef | None = None  # tramo de un video propio del cliente (biblioteca)


class Script(BaseModel):
    headline: str = ""
    voiceover: str = ""
    cta: str = ""
    disclaimer: str = ""
    scenes: list[Scene]


class RenderRequest(BaseModel):
    job_id: str
    script: Script
    brand: dict = {}
    formats: list[str] = ["9x16", "1x1", "16x9"]
    age_badge: str = "18+"
    disclaimer: str = ""
    language: str = "es"
    tts: dict | None = None        # {"provider": "elevenlabs", "api_key": "...", "voice_id": "..."}
    pexels_api_key: str = ""       # clips de stock por escena (Pexels)
    pixabay_api_key: str = ""      # alternativa gratuita (Pixabay)


# ---------- utilidades ----------


def _safe_job_dir(job_id: str) -> Path:
    clean = re.sub(r"[^A-Za-z0-9_\-/]", "", job_id).strip("/")
    if not clean or ".." in clean:
        raise HTTPException(400, "job_id inválido")
    out = (MEDIA_DIR / "videos" / clean).resolve()
    if not str(out).startswith(str((MEDIA_DIR / "videos").resolve())):
        raise HTTPException(400, "job_id inválido")
    out.mkdir(parents=True, exist_ok=True)
    return out


def _asset(path: str | None) -> Path | None:
    """Solo se aceptan assets dentro de MEDIA_DIR/assets."""
    if not path:
        return None
    root = (MEDIA_DIR / "assets").resolve()
    p = (root / path).resolve() if not os.path.isabs(path) else Path(path).resolve()
    if not str(p).startswith(str(root)) or not p.is_file():
        log.warning("asset ignorado (no existe o fuera de %s): %s", root, path)
        return None
    return p


def _color(value: str | None, default: str) -> str:
    v = (value or default).lstrip("#")
    return "0x" + v if re.fullmatch(r"[0-9a-fA-F]{6}", v) else "0x" + default.lstrip("#")


def _run(cmd: list[str]) -> None:
    proc = subprocess.run(cmd, capture_output=True, text=True)
    if proc.returncode != 0:
        log.error("ffmpeg falló: %s", proc.stderr[-3000:])
        raise HTTPException(500, f"ffmpeg falló: {proc.stderr[-800:]}")


def _duration(path: Path) -> float:
    out = subprocess.run(
        ["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", str(path)],
        capture_output=True, text=True,
    )
    try:
        return float(out.stdout.strip())
    except ValueError:
        return 0.0


def _wrap(text: str, width_px: int, font_px: int) -> str:
    chars = max(8, int(width_px * 0.85 / (font_px * 0.58)))
    return "\n".join(textwrap.wrap(text, chars)) or " "


DEFAULT_VOICE = "21m00Tcm4TlvDq8ikWAM"  # voz multilingüe de la biblioteca de ElevenLabs
ELEVENLABS_URL = os.getenv("ELEVENLABS_URL", "https://api.elevenlabs.io")
PEXELS_URL = os.getenv("PEXELS_URL", "https://api.pexels.com")
PIXABAY_URL = os.getenv("PIXABAY_URL", "https://pixabay.com")


def _tts(text: str, out: Path, cfg: dict | None = None) -> Path | None:
    """Voz en off. La clave llega desde el panel (Integraciones); el .env queda como respaldo."""
    cfg = cfg or {}
    key = cfg.get("api_key") or (os.getenv("ELEVENLABS_API_KEY") if TTS_PROVIDER == "elevenlabs" else "")
    voice = cfg.get("voice_id") or ELEVENLABS_VOICE or DEFAULT_VOICE
    if not key or not text.strip():
        return None
    try:
        r = httpx.post(
            f"{ELEVENLABS_URL}/v1/text-to-speech/{voice}",
            headers={"xi-api-key": key, "accept": "audio/mpeg"},
            json={"text": text, "model_id": ELEVENLABS_MODEL},
            timeout=120,
        )
    except httpx.HTTPError as e:
        log.error("TTS sin conexión: %s", e)
        return None
    if r.status_code != 200:
        log.error("TTS falló %s: %s", r.status_code, r.text[:300])
        return None
    out.write_bytes(r.content)
    return out


ORIENTATION = {"9x16": "portrait", "16x9": "landscape", "1x1": "square"}


def _pexels_search(query: str, orient: str, key: str, cache: Path) -> list[dict]:
    """Resultados de búsqueda en caché 7 días: Pexels limita ~200 búsquedas por hora."""
    idx = cache / f"q-{hashlib.sha1(f'{query}|{orient}'.encode()).hexdigest()[:16]}.json"
    if idx.exists() and time.time() - idx.stat().st_mtime < 7 * 86400:
        try:
            return json.loads(idx.read_text())
        except ValueError:
            pass
    r = httpx.get(f"{PEXELS_URL}/videos/search", params={"query": query, "orientation": orient, "size": "medium", "per_page": 8},
                  headers={"Authorization": key}, timeout=30)
    if r.status_code != 200:
        log.warning("Pexels %s: %s", r.status_code, r.text[:200])
        return []
    videos = []
    for v in r.json().get("videos", []):
        files = [f for f in v.get("video_files", []) if f.get("file_type") == "video/mp4" and f.get("link")]
        if files:
            files.sort(key=lambda f: (min(f.get("width") or 0, f.get("height") or 0) < 540,
                                      abs(min(f.get("width") or 0, f.get("height") or 0) - 1080)))
            videos.append({"id": v.get("id"), "duration": v.get("duration", 0), "link": files[0]["link"]})
    idx.write_text(json.dumps(videos))
    return videos


def _pixabay_search(query: str, key: str, cache: Path) -> list[dict]:
    """Búsqueda de videos en Pixabay (sin filtro de orientación: se recorta al formato)."""
    idx = cache / f"px-{hashlib.sha1(query.encode()).hexdigest()[:16]}.json"
    if idx.exists() and time.time() - idx.stat().st_mtime < 7 * 86400:
        try:
            return json.loads(idx.read_text())
        except ValueError:
            pass
    r = httpx.get(f"{PIXABAY_URL}/api/videos/", params={"key": key, "q": query, "per_page": 10, "safesearch": "true"}, timeout=30)
    if r.status_code != 200:
        log.warning("Pixabay %s: %s", r.status_code, r.text[:200])
        return []
    videos = []
    for h in r.json().get("hits", []):
        sizes = h.get("videos", {})
        f = next((sizes[k] for k in ("large", "medium", "small") if sizes.get(k, {}).get("url")), None)
        if f:
            videos.append({"id": f"pb{h.get('id')}", "duration": h.get("duration", 0), "link": f["url"]})
    idx.write_text(json.dumps(videos))
    return videos


def _stock_clip(query: str, fmt: str, key: str, seed: str, min_dur: float, pixabay_key: str = "") -> Path | None:
    """Clip de Pexels para la escena. Búsquedas y descargas quedan en MEDIA_DIR/cache/stock."""
    query = (query or "").strip().lower()
    if not (key or pixabay_key) or not query:
        return None
    orient = ORIENTATION.get(fmt, "landscape")
    cache = MEDIA_DIR / "cache" / "stock"
    cache.mkdir(parents=True, exist_ok=True)
    try:
        videos = _pexels_search(query, orient, key, cache) if key else _pixabay_search(query, pixabay_key, cache)
        long_enough = [v for v in videos if v["duration"] >= min_dur] or videos
        if not long_enough:
            return None
        # variantes distintas → clips distintos para la misma búsqueda
        v = long_enough[int(hashlib.sha1(seed.encode()).hexdigest(), 16) % len(long_enough)]
        dst = cache / f"v-{v['id']}-{orient}.mp4"
        if dst.exists() and dst.stat().st_size > 10_000:
            return dst
        tmp = dst.with_suffix(".part")
        with httpx.stream("GET", v["link"], timeout=120, follow_redirects=True) as resp:
            resp.raise_for_status()
            size = 0
            with open(tmp, "wb") as fh:
                for chunk in resp.iter_bytes():
                    size += len(chunk)
                    if size > 80 << 20:
                        raise ValueError("clip demasiado grande")
                    fh.write(chunk)
        tmp.rename(dst)
        return dst
    except (httpx.HTTPError, ValueError, KeyError, OSError) as e:
        log.warning("clip de stock no disponible (%s): %s", query, e)
        return None


# ---------- render ----------


def _render_format(req: RenderRequest, fmt: str, out_dir: Path, tmp: Path, voice: Path | None) -> dict:
    W, H = FORMATS[fmt]
    brand = req.brand or {}
    c0 = _color(brand.get("primary_color"), "1a0033")
    c1 = _color(brand.get("secondary_color"), "d4af37")
    backgrounds = [p for p in (_asset(a) for a in brand.get("backgrounds", [])) if p]
    logo = _asset(brand.get("logo_path"))
    music = _asset(brand.get("music_path"))

    scenes = req.script.scenes or [Scene(text=req.script.headline or " ", duration_s=4)]
    durations = [min(max(s.duration_s, 1.5), 8.0) for s in scenes]
    total = sum(durations)
    if voice:
        vd = _duration(voice) + 0.6
        if vd > total:  # estirar escenas para que quepa la locución
            durations = [d * vd / total for d in durations]
            total = vd

    base = min(W, H)
    title_px = int(base * 0.085)
    small_px = max(22, int(base * 0.026))
    badge_px = int(base * 0.045)

    inputs: list[str] = []
    filters: list[str] = []
    for i, (scene, d) in enumerate(zip(scenes, durations)):
        # Prioridad del fondo: clip propio de la biblioteca > material de la marca > stock > degradado.
        pad = ""
        own = _library_path(scene.clip.path) if scene.clip else None
        bg = None
        if own:
            clip_len = max(0.5, scene.clip.duration_s or d)
            inputs += ["-ss", f"{max(0.0, scene.clip.start_s):.3f}", "-t", f"{min(clip_len, d):.3f}", "-i", str(own)]
            motion = ""
            pad = f"tpad=stop_mode=clone:stop_duration={d:.3f},"  # si el clip es más corto, congela el último cuadro
        else:
            bg = backgrounds[i % len(backgrounds)] if backgrounds else _stock_clip(scene.stock_query, fmt, req.pexels_api_key, f"{req.job_id}|{i}", d, req.pixabay_api_key)
        if own:
            pass
        elif bg:
            if bg.suffix.lower() in IMAGE_EXT:
                inputs += ["-loop", "1", "-t", f"{d:.3f}", "-i", str(bg)]
                # zoom lento tipo Ken Burns
                motion = f"zoompan=z='min(zoom+0.0008,1.12)':d={int(d * FPS) + 1}:s={W}x{H}:fps={FPS},"
            else:
                inputs += ["-stream_loop", "-1", "-t", f"{d:.3f}", "-i", str(bg)]
                motion = ""
        else:
            a, b = (c0, c1) if i % 2 == 0 else (c1, c0)
            inputs += ["-f", "lavfi", "-t", f"{d:.3f}", "-i",
                       f"gradients=s={W}x{H}:c0={a}:c1={b}:n=2:speed=0.015:rate={FPS}"]
            motion = ""
        txt = tmp / f"{fmt}_scene{i}.txt"
        txt.write_text(_wrap(scene.text, W, title_px), encoding="utf-8")
        filters.append(
            f"[{i}:v]scale={W}:{H}:force_original_aspect_ratio=increase,crop={W}:{H},setsar=1,{motion}fps={FPS},{pad}format=yuv420p,"
            f"drawbox=x=0:y=0:w=iw:h=ih:color=black@0.30:t=fill,"
            f"drawtext=fontfile={FONT}:textfile={txt}:fontsize={title_px}:fontcolor=white:line_spacing={title_px // 4}:"
            f"borderw=4:bordercolor=black@0.7:x=(w-text_w)/2:y=(h-text_h)/2:alpha='min(1,t/0.35)',"
            f"trim=duration={d:.3f},setpts=PTS-STARTPTS[v{i}]"
        )
    n = len(scenes)
    filters.append("".join(f"[v{i}]" for i in range(n)) + f"concat=n={n}:v=1:a=0[body]")

    # Aviso legal fijo durante todo el video + sello de edad.
    disc = tmp / f"{fmt}_disclaimer.txt"
    disc.write_text(_wrap(req.disclaimer or req.script.disclaimer, W, small_px), encoding="utf-8")
    badge = tmp / f"{fmt}_badge.txt"
    badge.write_text(req.age_badge, encoding="utf-8")
    bar_h = int(H * 0.085)
    overlay = []
    if (req.disclaimer or req.script.disclaimer).strip():
        overlay.append(
            f"drawbox=x=0:y=ih-{bar_h}:w=iw:h={bar_h}:color=black@0.65:t=fill,"
            f"drawtext=fontfile={FONT_REGULAR}:textfile={disc}:fontsize={small_px}:fontcolor=white:"
            f"x=(w-text_w)/2:y=h-{bar_h}+({bar_h}-text_h)/2"
        )
    if req.age_badge.strip():
        overlay.append(
            f"drawtext=fontfile={FONT}:textfile={badge}:fontsize={badge_px}:fontcolor=white:box=1:boxcolor=0xC62828:"
            f"boxborderw={badge_px // 3}:x=w-text_w-{int(base * 0.05)}:y={int(base * 0.05)}"
        )
    filters.append(f"[body]{','.join(overlay) or 'null'}[vd]")
    last = "vd"
    idx = n
    if logo:
        inputs += ["-i", str(logo)]
        filters.append(f"[{idx}:v]scale={int(base * 0.22)}:-1[lg];[{last}][lg]overlay=x={int(base * 0.05)}:y={int(base * 0.05)}[vl]")
        last = "vl"
        idx += 1

    # Audio: voz + música (música baja), o silencio.
    audio_labels = []
    if voice:
        inputs += ["-i", str(voice)]
        audio_labels.append(f"[{idx}:a]aresample=48000,apad[va]")
        idx += 1
    if music:
        inputs += ["-stream_loop", "-1", "-i", str(music)]
        vol = "0.18" if voice else "0.8"
        audio_labels.append(f"[{idx}:a]aresample=48000,volume={vol}[ma]")
        idx += 1
    if not audio_labels:
        inputs += ["-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo"]
        filters.append(f"[{idx}:a]anull[aout]")
    elif len(audio_labels) == 1:
        filters.append(audio_labels[0].rsplit("[", 1)[0] + "[aout]")
    else:
        filters += audio_labels
        filters.append("[va][ma]amix=inputs=2:duration=longest:normalize=0[aout]")
    filters.append(f"[aout]atrim=duration={total:.3f},afade=t=out:st={max(total - 0.8, 0):.3f}:d=0.8[afinal]")

    out = out_dir / f"{fmt}.mp4"
    _run([
        "ffmpeg", "-y", "-hide_banner", "-loglevel", "error", *inputs,
        "-filter_complex", ";".join(filters),
        "-map", f"[{last}]", "-map", "[afinal]",
        "-c:v", "libx264", "-preset", os.getenv("X264_PRESET", "veryfast"), "-crf", "21", "-pix_fmt", "yuv420p",
        "-c:a", "aac", "-b:a", "160k", "-movflags", "+faststart", "-t", f"{total:.3f}", str(out),
    ])
    thumb = out_dir / f"{fmt}.jpg"
    _run(["ffmpeg", "-y", "-hide_banner", "-loglevel", "error", "-ss", f"{min(1.5, total / 2):.2f}", "-i", str(out),
          "-frames:v", "1", "-q:v", "3", str(thumb)])
    return {"path": str(out), "thumbnail": str(thumb), "duration_s": round(_duration(out), 2), "width": W, "height": H}


@app.get("/healthz")
def healthz():
    return "ok"


@app.post("/v1/render")
def render(req: RenderRequest):
    unknown = [f for f in req.formats if f not in FORMATS]
    if unknown:
        raise HTTPException(400, f"formatos no soportados: {unknown}; usa {list(FORMATS)}")
    if not shutil.which("ffmpeg"):
        raise HTTPException(500, "ffmpeg no está instalado")
    out_dir = _safe_job_dir(req.job_id)
    with tempfile.TemporaryDirectory() as t:
        tmp = Path(t)
        voice = _tts(req.script.voiceover, tmp / "voice.mp3", req.tts)
        videos = {fmt: _render_format(req, fmt, out_dir, tmp, voice) for fmt in req.formats}
    log.info("renderizado %s: %s", req.job_id, list(videos))
    return {"videos": videos}


# ---------- biblioteca de video del cliente ----------

LIBRARY_DIR = MEDIA_DIR / "library"
MAX_CLIPS = 60


def _library_path(path: str | None) -> Path | None:
    """Solo se aceptan videos dentro de MEDIA_DIR/library."""
    if not path:
        return None
    p = Path(path).resolve()
    if not str(p).startswith(str(LIBRARY_DIR.resolve())) or not p.is_file():
        log.warning("video de biblioteca ignorado: %s", path)
        return None
    return p


def _probe(path: Path) -> dict:
    out = subprocess.run(["ffprobe", "-v", "error", "-show_entries",
                          "stream=codec_type,width,height:stream_tags=rotate:stream_side_data=rotation:format=duration",
                          "-of", "json", str(path)], capture_output=True, text=True)
    try:
        info = json.loads(out.stdout or "{}")
    except ValueError:
        info = {}
    v = next((s for s in info.get("streams", []) if s.get("codec_type") == "video"), None)
    if not v:
        raise HTTPException(400, "el archivo no contiene video")
    w, h = int(v.get("width") or 0), int(v.get("height") or 0)
    rot = 0
    try:
        rot = int(float((v.get("tags") or {}).get("rotate") or 0))
    except ValueError:
        pass
    for sd in v.get("side_data_list") or []:
        if "rotation" in sd:
            rot = int(float(sd["rotation"]))
    if abs(rot) % 180 == 90:  # videos de celular grabados en vertical
        w, h = h, w
    has_audio = any(s.get("codec_type") == "audio" for s in info.get("streams", []))
    return {"width": w, "height": h, "duration": float((info.get("format") or {}).get("duration") or 0), "audio": has_audio}


def _scene_cuts(path: Path) -> list[float]:
    """Detecta cambios de plano (reduciendo la resolución para que sea rápido)."""
    proc = subprocess.run(["ffmpeg", "-hide_banner", "-nostats", "-threads", "2", "-i", str(path), "-an",
                           "-vf", "fps=6,scale=320:-2,select='gt(scene,0.30)',showinfo", "-f", "null", "-"],
                          capture_output=True, text=True)
    cuts = []
    for line in proc.stderr.splitlines():
        if "showinfo" in line and "pts_time:" in line:
            try:
                cuts.append(float(line.split("pts_time:")[1].split()[0]))
            except (IndexError, ValueError):
                pass
    return sorted(set(round(c, 2) for c in cuts))


def segment_bounds(duration: float, cuts: list[float], min_len=1.2, max_len=6.0, target=4.0) -> list[tuple[float, float]]:
    """Convierte cortes de escena en clips de entre ~1,2 y 6 segundos."""
    pts = [0.0] + [c for c in cuts if 0.3 < c < duration - 0.3] + [duration]
    segs: list[list[float]] = []
    for a, b in zip(pts, pts[1:]):
        if segs and b - a < min_len:
            segs[-1][1] = b  # plano muy corto: se une al anterior
        else:
            segs.append([a, b])
    if len(segs) > 1 and segs[0][1] - segs[0][0] < min_len:
        segs[1][0] = segs[0][0]
        segs.pop(0)
    out: list[tuple[float, float]] = []
    for a, b in segs:
        length = b - a
        if length > max_len:  # plano largo: se divide en partes iguales
            parts = max(2, round(length / target))
            step = length / parts
            out += [(a + k * step, step) for k in range(parts)]
        elif length >= 0.8:
            out.append((a, length))
    if len(out) > MAX_CLIPS:  # videos muy largos: se toman clips repartidos
        stride = len(out) / MAX_CLIPS
        out = [out[int(k * stride)] for k in range(MAX_CLIPS)]
    return [(round(a, 3), round(d, 3)) for a, d in out]


class SegmentRequest(BaseModel):
    asset_id: str
    tenant_id: str
    path: str


@app.post("/v1/library/segment")
def library_segment(req: SegmentRequest):
    src = _library_path(req.path)
    if not src:
        raise HTTPException(400, "video no encontrado en la biblioteca")
    if not re.fullmatch(r"[0-9a-f-]{36}", req.asset_id) or not re.fullmatch(r"[0-9a-f-]{36}", req.tenant_id):
        raise HTTPException(400, "identificadores inválidos")
    info = _probe(src)
    if info["duration"] < 1:
        raise HTTPException(400, "el video es demasiado corto")
    bounds = segment_bounds(info["duration"], _scene_cuts(src))
    out_dir = LIBRARY_DIR / req.tenant_id / req.asset_id
    out_dir.mkdir(parents=True, exist_ok=True)
    clips = []
    for i, (start, dur) in enumerate(bounds):
        thumb = out_dir / f"c{i}.jpg"
        _run(["ffmpeg", "-y", "-hide_banner", "-loglevel", "error", "-ss", f"{start + dur / 2:.3f}", "-i", str(src),
              "-frames:v", "1", "-vf", "scale='min(640,iw)':-2", "-q:v", "4", str(thumb)])
        clips.append({"start_s": start, "duration_s": dur, "thumbnail": str(thumb)})
    log.info("biblioteca %s: %d clips de %.1fs", req.asset_id, len(clips), info["duration"])
    return {"duration_s": round(info["duration"], 2), "width": info["width"], "height": info["height"],
            "thumbnail": clips[0]["thumbnail"] if clips else "", "clips": clips}


class RenderOwnRequest(BaseModel):
    job_id: str
    path: str
    formats: list[str] = ["9x16", "1x1", "16x9"]
    age_badge: str = ""
    disclaimer: str = ""


MAX_OWN_SECONDS = 180


@app.post("/v1/render-own")
def render_own(req: RenderOwnRequest):
    """Publica un video propio tal cual: lo adapta a cada formato sin recortar lo importante
    (fondo desenfocado cuando la proporción no coincide) y conserva el audio original."""
    src = _library_path(req.path)
    if not src:
        raise HTTPException(400, "video no encontrado en la biblioteca")
    unknown = [f for f in req.formats if f not in FORMATS]
    if unknown:
        raise HTTPException(400, f"formatos no soportados: {unknown}")
    info = _probe(src)
    total = min(info["duration"], MAX_OWN_SECONDS)
    out_dir = _safe_job_dir(req.job_id)
    videos = {}
    with tempfile.TemporaryDirectory() as t:
        tmp = Path(t)
        for fmt in req.formats:
            W, H = FORMATS[fmt]
            base = min(W, H)
            src_ar = (info["width"] / info["height"]) if info["height"] else W / H
            if abs(src_ar - W / H) / (W / H) < 0.06:
                vf = f"[0:v]scale={W}:{H}:force_original_aspect_ratio=increase,crop={W}:{H},setsar=1"
            else:
                vf = (f"[0:v]split[a][b];[a]scale={W}:{H}:force_original_aspect_ratio=increase,crop={W}:{H},"
                      f"boxblur=30:5,eq=brightness=-0.08[bg];[b]scale={W}:{H}:force_original_aspect_ratio=decrease[fg];"
                      f"[bg][fg]overlay=(W-w)/2:(H-h)/2,setsar=1")
            over = []
            small_px, badge_px, bar_h = max(22, int(base * 0.026)), int(base * 0.045), int(H * 0.07)
            if req.disclaimer.strip():
                disc = tmp / f"{fmt}_d.txt"
                disc.write_text(_wrap(req.disclaimer, W, small_px), encoding="utf-8")
                over.append(f"drawbox=x=0:y=ih-{bar_h}:w=iw:h={bar_h}:color=black@0.6:t=fill,"
                            f"drawtext=fontfile={FONT_REGULAR}:textfile={disc}:fontsize={small_px}:fontcolor=white:"
                            f"x=(w-text_w)/2:y=h-{bar_h}+({bar_h}-text_h)/2")
            if req.age_badge.strip():
                badge = tmp / f"{fmt}_b.txt"
                badge.write_text(req.age_badge, encoding="utf-8")
                over.append(f"drawtext=fontfile={FONT}:textfile={badge}:fontsize={badge_px}:fontcolor=white:box=1:"
                            f"boxcolor=0xC62828:boxborderw={badge_px // 3}:x=w-text_w-{int(base * 0.05)}:y={int(base * 0.05)}")
            vf += f",fps={FPS},format=yuv420p" + ("," + ",".join(over) if over else "") + "[v]"
            audio = ["-map", "0:a:0"] if info["audio"] else ["-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-map", "1:a"]
            out = out_dir / f"{fmt}.mp4"
            cmd = ["ffmpeg", "-y", "-hide_banner", "-loglevel", "error", "-i", str(src)]
            if not info["audio"]:
                cmd += audio[:4]
                amap = audio[4:]
            else:
                amap = audio
            _run(cmd + ["-filter_complex", vf, "-map", "[v]", *amap,
                        "-c:v", "libx264", "-preset", os.getenv("X264_PRESET_OWN", "medium"), "-crf", "19", "-pix_fmt", "yuv420p",
                        "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart", "-t", f"{total:.3f}", str(out)])
            thumb = out_dir / f"{fmt}.jpg"
            _run(["ffmpeg", "-y", "-hide_banner", "-loglevel", "error", "-ss", f"{min(1.5, total / 2):.2f}", "-i", str(out),
                  "-frames:v", "1", "-q:v", "3", str(thumb)])
            videos[fmt] = {"path": str(out), "thumbnail": str(thumb), "duration_s": round(_duration(out), 2), "width": W, "height": H}
    log.info("video propio adaptado %s: %s", req.job_id, list(videos))
    return {"videos": videos}
