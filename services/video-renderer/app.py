"""video-renderer: convierte un guion en videos publicitarios listos para Meta y Google.

- Renderiza los formatos 9x16 (Reels/Stories/Shorts), 1x1 (feed) y 16x9 (YouTube in-stream).
- Fondos: assets de la marca (imágenes o clips) o degradados animados con los colores de la marca.
- Voz en off opcional con TTS (ElevenLabs) y música de fondo opcional.
- El aviso de edad y de juego responsable queda grabado en el video durante toda la duración.
"""

from __future__ import annotations

import logging
import os
import re
import shutil
import subprocess
import tempfile
import textwrap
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


class Scene(BaseModel):
    text: str
    visual: str = ""
    duration_s: float = 3.0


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


def _tts(text: str, out: Path) -> Path | None:
    if TTS_PROVIDER != "elevenlabs" or not text.strip():
        return None
    key = os.getenv("ELEVENLABS_API_KEY")
    if not key or not ELEVENLABS_VOICE:
        log.warning("TTS elevenlabs sin ELEVENLABS_API_KEY / ELEVENLABS_VOICE_ID; se omite la voz")
        return None
    r = httpx.post(
        f"https://api.elevenlabs.io/v1/text-to-speech/{ELEVENLABS_VOICE}",
        headers={"xi-api-key": key, "accept": "audio/mpeg"},
        json={"text": text, "model_id": ELEVENLABS_MODEL},
        timeout=120,
    )
    if r.status_code != 200:
        log.error("TTS falló %s: %s", r.status_code, r.text[:300])
        return None
    out.write_bytes(r.content)
    return out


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
        if backgrounds:
            bg = backgrounds[i % len(backgrounds)]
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
            f"[{i}:v]scale={W}:{H}:force_original_aspect_ratio=increase,crop={W}:{H},setsar=1,{motion}fps={FPS},format=yuv420p,"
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
        voice = _tts(req.script.voiceover, tmp / "voice.mp3")
        videos = {fmt: _render_format(req, fmt, out_dir, tmp, voice) for fmt in req.formats}
    log.info("renderizado %s: %s", req.job_id, list(videos))
    return {"videos": videos}
