/* ZENTRIX · panel web (sin dependencias) */
"use strict";

// ───────────────────────── utilidades ─────────────────────────
const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
const store = {
  get(k) { try { return localStorage.getItem(k); } catch { return null; } },
  set(k, v) { try { localStorage.setItem(k, v); } catch {} },
  del(k) { try { localStorage.removeItem(k); } catch {} },
};

class Raw { constructor(s) { this.s = s; } toString() { return this.s; } }
const raw = (s) => new Raw(s);
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const out = (v) => (v instanceof Raw ? v.s : Array.isArray(v) ? v.map(out).join("") : v === false || v == null ? "" : esc(v));
function html(strings, ...vals) {
  let r = "";
  strings.forEach((s, i) => { r += s; if (i < vals.length) r += out(vals[i]); });
  return raw(r);
}

const nf = new Intl.NumberFormat("es");
const num = (n) => nf.format(Math.round(n || 0));
const compact = (n) => new Intl.NumberFormat("es", { notation: "compact", maximumFractionDigits: 1 }).format(n || 0);
const pct = (a, b) => (b ? ((a / b) * 100).toFixed(2).replace(".", ",") + " %" : "—");
const money = (cents, cur) => {
  try { return new Intl.NumberFormat("es", { style: "currency", currency: cur || "USD", maximumFractionDigits: 2 }).format((cents || 0) / 100); }
  catch { return `${((cents || 0) / 100).toFixed(2)} ${cur}`; }
};
function ago(d) {
  const s = (Date.now() - new Date(d).getTime()) / 1000;
  if (s < 45) return "hace un momento";
  if (s < 3600) return `hace ${Math.round(s / 60)} min`;
  if (s < 86400) return `hace ${Math.round(s / 3600)} h`;
  if (s < 86400 * 30) return `hace ${Math.round(s / 86400)} d`;
  return new Date(d).toLocaleDateString("es", { day: "numeric", month: "short", year: "numeric" });
}
const fullDate = (d) => new Date(d).toLocaleString("es", { dateStyle: "medium", timeStyle: "short" });
const initials = (n) => (n || "?").split(/\s+/).filter(Boolean).slice(0, 2).map((w) => w[0]).join("").toUpperCase();
const mediaURL = (p, frag = "") => (p ? "/media/" + p.replace(/^.*?\/(videos|assets|library)\//, "$1/") + "?key=" + encodeURIComponent(S.key) + frag : "");
const mmss = (s) => `${Math.floor((s || 0) / 60)}:${String(Math.round((s || 0) % 60)).padStart(2, "0")}`;
const gb = (b) => (b / 1073741824).toFixed(1).replace(".", ",") + " GB";
const mb = (b) => (b / 1048576 >= 1024 ? gb(b) : Math.round(b / 1048576) + " MB");
const assetURL = (u) => (u ? u + (u.includes("?") ? "&" : "?") + "key=" + encodeURIComponent(S.key) : "");

// ───────────────────────── iconos ─────────────────────────
const P = {
  dash: '<rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/>',
  mega: '<path d="m3 11 18-5v12L3 14v-3z"/><path d="M11.6 16.8a3 3 0 1 1-5.8-1.6"/>',
  building: '<path d="M6 22V4a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v18Z"/><path d="M6 12H4a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2h2"/><path d="M18 9h2a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-2"/><path d="M10 6h4M10 10h4M10 14h4M10 18h4"/>',
  zap: '<path d="M13 2 3 14h9l-1 8 10-12h-9l1-8z"/>',
  gear: '<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  check: '<path d="M20 6 9 17l-5-5"/>',
  x: '<path d="M18 6 6 18M6 6l12 12"/>',
  alert: '<circle cx="12" cy="12" r="10"/><path d="M12 8v4M12 16h.01"/>',
  info: '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>',
  eye: '<path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/>',
  click: '<path d="m9 9 5 12 1.8-5.2L21 14Z"/><path d="M7.2 2.2 8 5.1M5.1 8l-2.9-.8M14 4.1 12 6M6 12l-1.9 2"/>',
  dollar: '<path d="M12 2v20M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"/>',
  percent: '<path d="M19 5 5 19"/><circle cx="6.5" cy="6.5" r="2.5"/><circle cx="17.5" cy="17.5" r="2.5"/>',
  play: '<polygon points="7 4 20 12 7 20 7 4"/>',
  pause: '<rect x="6" y="4" width="4" height="16" rx="1"/><rect x="14" y="4" width="4" height="16" rx="1"/>',
  refresh: '<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>',
  spark: '<path d="M12 3l1.9 5.8L20 11l-6.1 2.1L12 19l-1.9-5.9L4 11l6.1-2.2Z"/><path d="M19 3v4M21 5h-4"/>',
  shield: '<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="m9 12 2 2 4-4"/>',
  film: '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M7 3v18M3 7.5h4M3 12h18M3 16.5h4M17 3v18M17 7.5h4M17 16.5h4"/>',
  share: '<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><path d="m8.6 13.5 6.8 4M15.4 6.5l-6.8 4"/>',
  send: '<path d="m22 2-7 20-4-9-9-4Z"/><path d="M22 2 11 13"/>',
  globe: '<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>',
  target: '<circle cx="12" cy="12" r="10"/><circle cx="12" cy="12" r="6"/><circle cx="12" cy="12" r="2"/>',
  search: '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>',
  users: '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75"/>',
  trend: '<path d="M22 7 13.5 15.5 8.5 10.5 2 17"/><path d="M16 7h6v6"/>',
  key: '<circle cx="7.5" cy="15.5" r="5.5"/><path d="m21 2-9.6 9.6M15.5 7.5l3 3L22 7l-3-3"/>',
  upload: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m17 8-5-5-5 5"/><path d="M12 3v12"/>',
  download: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>',
  logout: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5"/><path d="M21 12H9"/>',
  moon: '<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2m-7.07-14.07 1.41 1.41m11.32 11.32 1.41 1.41M2 12h2m16 0h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>',
  right: '<path d="M5 12h14M12 5l7 7-7 7"/>',
  chev: '<path d="m9 18 6-6-6-6"/>',
  trash: '<path d="M3 6h18M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>',
  brief: '<rect width="20" height="14" x="2" y="7" rx="2"/><path d="M16 21V5a2 2 0 0 0-2-2h-4a2 2 0 0 0-2 2v16"/>',
  dice: '<rect width="18" height="18" x="3" y="3" rx="3"/><circle cx="8" cy="8" r="1.3" fill="currentColor"/><circle cx="16" cy="16" r="1.3" fill="currentColor"/><circle cx="12" cy="12" r="1.3" fill="currentColor"/><circle cx="16" cy="8" r="1.3" fill="currentColor"/><circle cx="8" cy="16" r="1.3" fill="currentColor"/>',
  link: '<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>',
  palette: '<circle cx="13.5" cy="6.5" r=".8" fill="currentColor"/><circle cx="17.5" cy="10.5" r=".8" fill="currentColor"/><circle cx="8.5" cy="7.5" r=".8" fill="currentColor"/><circle cx="6.5" cy="12.5" r=".8" fill="currentColor"/><path d="M12 2C6.5 2 2 6.5 2 12s4.5 10 10 10c.93 0 1.65-.75 1.65-1.69 0-.44-.18-.84-.44-1.13-.29-.29-.44-.65-.44-1.13a1.64 1.64 0 0 1 1.67-1.67h2c3.05 0 5.55-2.5 5.55-5.55C21.97 6.01 17.46 2 12 2z"/>',
  license: '<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="m9 15 2 2 4-4"/>',
  clock: '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>',
  image: '<rect width="18" height="18" x="3" y="3" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.1-3.1a2 2 0 0 0-2.8 0L6 21"/>',
  music: '<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>',
  ext: '<path d="M15 3h6v6M10 14 21 3M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>',
  book: '<path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H20v20H6.5a2.5 2.5 0 0 1 0-5H20"/><path d="M8 7h8M8 11h6"/>',
  help: '<circle cx="12" cy="12" r="10"/><path d="M9.1 9a3 3 0 0 1 5.8 1c0 2-3 3-3 3M12 17h.01"/>',
  wand: '<path d="m21.64 3.64-1.28-1.28a1.21 1.21 0 0 0-1.72 0L2.36 18.64a1.21 1.21 0 0 0 0 1.72l1.28 1.28a1.2 1.2 0 0 0 1.72 0L21.64 5.36a1.2 1.2 0 0 0 0-1.72Z"/><path d="m14 7 3 3M5 6v4M19 14v4M10 2v2M7 8H3M21 16h-4M11 3H9"/>',
  meta: '<path d="M6.5 7C4 7 2 9.6 2 12.4 2 15 3.6 17 5.9 17c2 0 3.4-1.6 5.4-5 1.9-3.2 3.3-5 5.6-5C19.6 7 22 9.6 22 12.4 22 15 20.4 17 18.1 17c-2 0-3.4-1.6-5.4-5C10.8 8.8 9 7 6.5 7Z"/>',
};
const ic = (name, cls = "") => raw(`<svg class="${cls}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${P[name] || ""}</svg>`);
const googleG = raw('<svg viewBox="0 0 24 24" aria-hidden="true"><path fill="#4285F4" d="M22.6 12.2c0-.8-.1-1.5-.2-2.2H12v4.2h5.9a5 5 0 0 1-2.2 3.3v2.7h3.6c2.1-1.9 3.3-4.8 3.3-8Z"/><path fill="#34A853" d="M12 23c3 0 5.5-1 7.3-2.7l-3.6-2.8c-1 .7-2.2 1.1-3.7 1.1-2.9 0-5.3-1.9-6.2-4.5H2.1v2.9A11 11 0 0 0 12 23Z"/><path fill="#FBBC05" d="M5.8 14.1a6.6 6.6 0 0 1 0-4.2V7H2.1a11 11 0 0 0 0 10l3.7-2.9Z"/><path fill="#EA4335" d="M12 5.4c1.6 0 3.1.6 4.2 1.7l3.2-3.2A11 11 0 0 0 2.1 7l3.7 2.9C6.7 7.3 9.1 5.4 12 5.4Z"/></svg>');

// ───────────────────────── estado y API ─────────────────────────
const S = { key: store.get("zx-key") || "", timer: null, me: null, tenants: null };

async function api(method, path, body) {
  const isForm = body instanceof FormData;
  const res = await fetch(path, {
    method,
    headers: { "X-API-Key": S.key, ...(body && !isForm ? { "Content-Type": "application/json" } : {}) },
    body: isForm ? body : body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (res.status === 401 && path !== "/v1/overview") { logout(); throw new Error("La sesión expiró"); }
  const txt = await res.text();
  let data = null;
  try { data = txt ? JSON.parse(txt) : null; } catch { data = txt; }
  if (!res.ok) throw new Error((data && data.error) || `Error ${res.status}`);
  return data;
}
const GET = (p) => api("GET", p);

function toast(msg, kind = "ok") {
  const el = document.createElement("div");
  el.className = `toast ${kind}`;
  el.innerHTML = out(html`${ic(kind === "ok" ? "check" : kind === "bad" ? "alert" : "info")}<div>${msg}</div>`);
  const box = $("#toasts");
  while (box.children.length >= 3) box.firstElementChild.remove();
  box.appendChild(el);
  setTimeout(() => { el.classList.add("out"); setTimeout(() => el.remove(), 250); }, kind === "bad" ? 6500 : 3500);
}

async function busy(btn, fn) {
  if (!btn) return fn();
  const prev = btn.innerHTML;
  btn.disabled = true;
  btn.innerHTML = '<span class="spin"></span>' + (btn.dataset.busy ? esc(btn.dataset.busy) : "");
  try { return await fn(); } finally { if (btn.isConnected) { btn.disabled = false; btn.innerHTML = prev; } }
}

// ───────────────────────── catálogos ─────────────────────────
const COUNTRIES = { MX: "México", CO: "Colombia", PE: "Perú", AR: "Argentina", BR: "Brasil", CL: "Chile", EC: "Ecuador", ES: "España", GB: "Reino Unido", US: "Estados Unidos", "CA-ON": "Ontario", "US-NJ": "New Jersey" };
const CURRENCIES = ["USD", "MXN", "COP", "PEN", "ARS", "BRL", "CLP", "EUR", "GBP"];
const LANGS = { es: "Español", en: "Inglés", pt: "Portugués" };
const GOALS = {
  clicks: ["Visitas a la web", "Más gente entra a tu página. Lo más barato para empezar."],
  leads: ["Contactos / demos", "Personas que dejan sus datos o piden una demo. Requiere píxel de Meta."],
  registrations: ["Registros", "Personas que crean una cuenta. Requiere píxel de Meta."],
  purchases: ["Compras / depósitos", "Personas que pagan o depositan. Requiere píxel de Meta."],
};
const goalSelect = (cur = "clicks") => html`<select class="input" name="goal">${Object.entries(GOALS).map(([k, [l]]) => html`<option value="${k}" ${k === cur ? "selected" : ""}>${l}</option>`)}</select>`;
const STATUS = {
  queued: ["En cola", "", "Esperando turno"],
  generating: ["Escribiendo guiones", "info", "La IA está creando las variantes"],
  rendering: ["Creando videos", "info", "Renderizando 9:16, 1:1 y 16:9"],
  review: ["Esperando revisión", "warn", "Revisa los videos y aprueba"],
  approved: ["Aprobada", "info", "En cola para publicar"],
  publishing: ["Publicando", "info", "Subiendo a Meta y Google"],
  live: ["Publicada", "ok", "Anuncios creados en las plataformas"],
  rejected: ["Bloqueada", "bad", "No pasó la revisión"],
  failed: ["Error", "bad", "Algo falló"],
  ready: ["Lista para redes", "ok", "Videos listos para publicar en redes sociales"],
};
const IN_PROGRESS = new Set(["queued", "generating", "rendering", "approved", "publishing"]);
const pill = (status) => {
  const [l, c] = STATUS[status] || [status, ""];
  return html`<span class="pill ${c} ${IN_PROGRESS.has(status) || status === "live" ? "live" : ""}"><span class="dot"></span>${l}</span>`;
};
const kindPill = (k) => (k === "b2b" ? html`<span class="pill violet">${ic("brief")} B2B</span>` : html`<span class="pill gold">${ic("dice")} Casino</span>`);
const platTags = (ps) => html`${(ps || []).map((p) => html`<span class="tag">${p === "meta" ? "Meta" : "Google"}</span> `)}`;
const avatar = (t, cls = "") => {
  const b = t.brand || {};
  if (b.logo_url) return html`<div class="avatar ${cls}" style="background:var(--panel-3)"><img src="${assetURL(b.logo_url)}" alt=""></div>`;
  const c1 = /^#[0-9a-f]{6}$/i.test(b.primary_color || "") ? b.primary_color : "#3b2a6b";
  const c2 = /^#[0-9a-f]{6}$/i.test(b.secondary_color || "") ? b.secondary_color : "#e3b341";
  return html`<div class="avatar ${cls}" style="background:linear-gradient(135deg, ${c1}, ${c2})">${initials(t.name)}</div>`;
};

// ───────────────────────── tema ─────────────────────────
function applyTheme(t) {
  if (t === "dark" || t === "light") document.documentElement.dataset.theme = t;
  else delete document.documentElement.dataset.theme;
}
applyTheme(store.get("zx-theme"));

// ───────────────────────── login ─────────────────────────
function viewLogin(err) {
  stopPoll();
  $("#root").className = "";
  $("#root").innerHTML = out(html`
  <div class="login">
    <div class="login-art">
      <div class="brand" style="padding:0">
        <div class="brand-mark">${ic("zap")}</div>
        <div><div class="brand-name">ZENTRIX</div><div class="brand-sub" style="color:#9a9ab2">Ads Automation</div></div>
      </div>
      <div>
        <h1>Campañas de video que se <em>crean, publican y optimizan</em> solas.</h1>
        <p>Guiones con IA, videos en todos los formatos y publicación directa en Meta y Google Ads, para casinos y proveedores del sector.</p>
      </div>
      <div class="login-feats">
        <div><b>${ic("spark")} Guiones con IA</b>Variantes listas para A/B testing.</div>
        <div><b>${ic("film")} Videos automáticos</b>9:16, 1:1 y 16:9 en minutos.</div>
        <div><b>${ic("send")} Meta + Google</b>Publicación directa en tus cuentas.</div>
        <div><b>${ic("zap")} Piloto automático</b>Renueva y optimiza sin que hagas nada.</div>
      </div>
    </div>
    <div class="login-form">
      <form class="login-card stack" data-form="login" autocomplete="on">
        <div>
          <h2>Bienvenido</h2>
          <p class="muted" style="margin:0">Entra con tu clave de acceso.</p>
        </div>
        ${err ? html`<div class="banner bad">${ic("alert")}<div class="grow">${err}</div></div>` : ""}
        <div class="field">
          <label for="k">Clave de acceso</label>
          <input class="input" id="k" name="key" type="password" autocomplete="current-password" placeholder="••••••••••••••••" required autofocus>
          <span class="hint">Es el valor de <span class="mono">ADMIN_API_KEY</span> en el archivo <span class="mono">.env</span> del servidor.</span>
        </div>
        <button class="btn primary block" type="submit" data-busy=" Entrando…">Entrar ${ic("right")}</button>
      </form>
    </div>
  </div>`);
  setTimeout(() => $("#k")?.focus(), 30);
}

function logout() {
  S.key = "";
  store.del("zx-key");
  viewLogin();
}

// ───────────────────────── shell ─────────────────────────
const NAV = [
  ["#/", "dash", "Resumen"],
  ["#/campanas", "mega", "Campañas"],
  ["#/clientes", "building", "Clientes"],
  ["#/piloto", "zap", "Piloto automático"],
  ["#/redes", "share", "Redes sociales"],
  ["#/ajustes", "gear", "Ajustes"],
  ["#/guia", "book", "Guía"],
];

function renderShell() {
  $("#root").className = "";
  $("#root").innerHTML = out(html`
  <div class="shell">
    <aside class="sidebar">
      <div class="brand">
        <div class="brand-mark">${ic("zap")}</div>
        <div><div class="brand-name">ZENTRIX</div><div class="brand-sub">Ads Automation</div></div>
      </div>
      <button class="btn primary" data-act="new-campaign" style="margin-bottom:10px">${ic("plus")} Nueva campaña</button>
      <nav class="nav" id="nav">
        ${NAV.map(([h, i, l]) => html`<a href="${h}" data-nav="${h}">${ic(i)}<span>${l}</span><span class="count hide-empty" data-count="${h}"></span></a>`)}
      </nav>
      <div class="sidebar-foot">
        <button class="btn ghost sm" data-act="theme">${ic("moon")} <span id="theme-label">Tema</span></button>
        <button class="btn ghost sm" data-act="logout">${ic("logout")} Salir</button>
      </div>
    </aside>
    <div class="main">
      <header class="topbar" id="topbar">
        <div style="min-width:0">
          <div class="crumbs" id="crumbs"></div>
          <h1 id="title"></h1>
        </div>
        <div class="spacer"></div>
        <div class="row" id="actions"></div>
        <a class="btn ghost icon hide-m" href="#/guia" title="Guía de uso">${ic("help")}</a>
      </header>
      <main class="content" id="content"></main>
    </div>
    <nav class="mobile-nav">
      ${NAV.map(([h, i, l]) => html`<a href="${h}" data-nav="${h}">${ic(i)}<span>${l.split(" ")[0]}</span></a>`)}
    </nav>
  </div>`);
  updateThemeLabel();
  window.addEventListener("scroll", () => $("#topbar")?.classList.toggle("scrolled", window.scrollY > 4), { passive: true });
}

function updateThemeLabel() {
  const t = store.get("zx-theme") || "auto";
  const el = $("#theme-label");
  if (el) el.textContent = { auto: "Tema: automático", dark: "Tema: oscuro", light: "Tema: claro" }[t];
}

function setPage({ title, crumbs = [], actions = "" }) {
  document.title = title ? `${title} · ZENTRIX` : "ZENTRIX";
  $("#title").textContent = title || "";
  $("#crumbs").innerHTML = out(html`${crumbs.map(([h, l], i) => html`${i ? ic("chev") : ""}<a href="${h}">${l}</a>`)}`);
  $("#crumbs").style.display = crumbs.length ? "" : "none";
  $("#actions").innerHTML = out(actions);
}

function setContent(v) { $("#content").innerHTML = out(v); }

function skeleton() {
  return html`<div class="grid g4" style="margin-top:8px">${[1, 2, 3, 4].map(() => html`<div class="card kpi"><div class="skeleton" style="height:14px;width:50%"></div><div class="skeleton" style="height:30px;width:70%"></div></div>`)}</div>
  <div class="card" style="margin-top:18px;padding:22px"><div class="skeleton" style="height:16px;width:30%;margin-bottom:16px"></div>${[1, 2, 3].map(() => html`<div class="skeleton" style="height:44px;margin-bottom:10px"></div>`)}</div>`;
}

function errorBox(e, retry = true) {
  return html`<div class="card"><div class="empty"><div class="e-ic" style="color:var(--bad)">${ic("alert")}</div><h3>No se pudo cargar</h3><p>${e.message || e}</p>${retry ? html`<button class="btn" data-act="reload">${ic("refresh")} Reintentar</button>` : ""}</div></div>`;
}

function stopPoll() { if (S.timer) { clearInterval(S.timer); S.timer = null; } }
function poll(fn, ms = 4000) { stopPoll(); S.timer = setInterval(() => { if (!document.hidden) fn(); }, ms); }

// ───────────────────────── router ─────────────────────────
const ROUTES = [
  [/^#?\/?$/, viewDashboard],
  [/^#\/campanas$/, viewCampaigns],
  [/^#\/campanas\/([\w-]+)$/, viewCampaign],
  [/^#\/clientes$/, viewClients],
  [/^#\/clientes\/([\w-]+)(?:\/(\w+))?$/, viewClient],
  [/^#\/piloto$/, viewAutopilot],
  [/^#\/redes$/, viewSocial],
  [/^#\/redes\/([\w-]+)$/, viewSocialClient],
  [/^#\/ajustes$/, viewSettings],
  [/^#\/guia$/, viewGuide],
];

async function route() {
  if (!S.key) return viewLogin();
  if (!$(".shell")) renderShell();
  stopPoll();
  closeOverlay();
  const h = (location.hash || "#/").split("?")[0];
  const base = "#/" + (h.split("/")[1] || "");
  $$("[data-nav]").forEach((a) => a.classList.toggle("active", a.dataset.nav === (base === "#/" ? "#/" : base)));
  for (const [re, fn] of ROUTES) {
    const m = h.match(re);
    if (m) {
      window.scrollTo(0, 0);
      try { await fn(...m.slice(1)); } catch (e) { console.error(e); setContent(errorBox(e)); }
      return;
    }
  }
  location.hash = "#/";
}

async function loadTenants(force) {
  if (!S.tenants || force) S.tenants = await GET("/v1/tenants");
  return S.tenants;
}

// ───────────────────────── vista: resumen ─────────────────────────
async function viewDashboard() {
  setPage({ title: "Resumen", actions: html`<button class="btn primary hide-m" data-act="new-campaign">${ic("plus")} Nueva campaña</button>` });
  setContent(skeleton());
  const [ov, tenants, camps] = await Promise.all([GET("/v1/overview"), loadTenants(true), GET("/v1/campaigns")]);
  const o = ov.overview;
  const anyAccount = tenants.some((t) => t.ad_accounts > 0);
  const anyAuto = tenants.some((t) => t.autopilot);
  const steps = [
    [ov.claude_configured, "Conecta la IA (Claude)", "Pega tu clave de API para que la IA escriba los guiones.", "#/ajustes", "Ir a Ajustes"],
    [tenants.length > 0, "Crea tu primer cliente", "Un casino o una empresa B2B a la que le harás publicidad.", "#/clientes?nuevo", "Crear cliente"],
    [anyAccount, "Conecta Meta o Google Ads", "Las cuentas publicitarias donde se publicarán los anuncios.", tenants[0] ? `#/clientes/${tenants[0].id}/cuentas` : "#/clientes", "Conectar"],
    [o.campaigns > 0, "Lanza tu primera campaña", "Escribe el brief y la plataforma hace el resto.", "new-campaign", "Nueva campaña"],
    [anyAuto, "Activa el piloto automático", "Campañas nuevas y optimización sin intervención.", "#/piloto", "Activar"],
  ];
  const done = steps.filter((s) => s[0]).length;
  const ctr = o.impressions ? o.clicks / o.impressions : 0;
  const order = ["live", "ready", "review", "generating", "rendering", "queued", "approved", "publishing", "rejected", "failed"];
  const colors = { ready: "var(--violet)", live: "var(--ok)", review: "var(--warn)", generating: "var(--info)", rendering: "var(--violet)", queued: "var(--muted)", approved: "var(--info)", publishing: "var(--gold)", rejected: "var(--bad)", failed: "#be123c" };
  const total = Object.values(o.by_status).reduce((a, b) => a + b, 0);

  setContent(html`
    ${(ov.account_alerts || []).length ? html`<div class="banner bad" style="margin-bottom:18px">${ic("alert")}<div class="grow"><b>${ov.account_alerts.length === 1 ? "Una cuenta publicitaria tiene problemas" : `${ov.account_alerts.length} cuentas publicitarias tienen problemas`}</b>
      ${ov.account_alerts.slice(0, 5).map((x) => html`<div class="small" style="margin-top:4px"><a href="#/clientes/${x.tenant_id}/cuentas" style="text-decoration:underline">${x.tenant_name}</a> · ${x.platform === "meta" ? "Meta" : "Google Ads"} ${x.label || x.external_id}: <b style="display:inline">${(HEALTH[x.health] || HEALTH.unknown)[0]}</b>${x.detail ? " — " + x.detail : ""}</div>`)}
      <div class="small muted" style="margin-top:6px">Las campañas no se publican en cuentas deshabilitadas. Resuelve el problema con la plataforma (o solicita revisión) antes de volver a usarlas.</div></div></div>` : ""}
    ${ov.ads_mode === "sandbox" ? html`<div class="banner info" style="margin-bottom:18px">${ic("info")}<div class="grow"><b>Modo prueba activo</b>Los anuncios no se envían a Meta ni a Google. Cámbialo a modo real en Ajustes cuando quieras publicar.</div><a class="btn sm" href="#/ajustes">Cambiar</a></div>` : ""}
    ${!ov.claude_configured ? html`<div class="banner warn" style="margin-bottom:18px">${ic("alert")}<div class="grow"><b>La IA no está conectada</b>Mientras tanto, los guiones se generan con plantillas básicas. Conecta Claude para obtener creativos de verdad.</div><a class="btn sm" href="#/ajustes">Conectar</a></div>` : ""}
    ${done < steps.length ? html`
    <div class="card" style="margin-bottom:18px">
      <div class="card-head">
        <div><h3>Primeros pasos</h3><p>${done} de ${steps.length} completados</p></div>
        <div class="spacer"></div>
        <div style="width:160px" class="hide-m"><div class="progress"><span style="width:${(done / steps.length) * 100}%"></span></div></div>
      </div>
      <div class="card-body" style="padding-top:4px;padding-bottom:4px">
        <div class="steps">
          ${steps.map(([ok, t, d, href, cta], i) => html`
          <div class="step ${ok ? "done" : ""}">
            <div class="n">${ok ? ic("check") : i + 1}</div>
            <div class="t"><b>${t}</b><span>${d}</span></div>
            ${ok ? "" : href === "new-campaign" ? html`<button class="btn sm" data-act="new-campaign">${cta}</button>` : html`<a class="btn sm" href="${href}">${cta}</a>`}
          </div>`)}
        </div>
      </div>
    </div>` : ""}

    <div class="grid g4">
      ${kpi("eye", "Impresiones", compact(o.impressions), "últimos 7 días", true)}
      ${kpi("click", "Clics", compact(o.clicks), "últimos 7 días")}
      ${kpi("percent", "CTR", o.impressions ? (ctr * 100).toFixed(2).replace(".", ",") + " %" : "—", "clics / impresiones")}
      ${kpi("dollar", "Inversión", o.spend_micros ? compact(o.spend_micros / 1e6) : "0", "en la moneda de cada cuenta")}
    </div>

    <div class="grid g3" style="margin-top:18px">
      <div class="card span2">
        <div class="card-head"><div><h3>Campañas recientes</h3><p>${o.campaigns} en total</p></div><div class="spacer"></div><a class="btn ghost sm" href="#/campanas">Ver todas ${ic("right")}</a></div>
        ${camps.length ? html`<div>${camps.slice(0, 6).map((c) => html`
          <a class="list-item" href="#/campanas/${c.id}">
            <div class="avatar" style="width:36px;height:36px;background:var(--panel-3);color:var(--gold)">${ic(c.status === "live" ? "trend" : "mega")}</div>
            <div style="flex:1;min-width:0"><div style="font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${c.name}</div><div class="small muted">${c.tenant_name} · ${ago(c.created_at)}</div></div>
            ${pill(c.status)}
          </a>`)}</div>` : html`<div class="empty"><div class="e-ic">${ic("mega")}</div><h3>Todavía no hay campañas</h3><p>Crea la primera y en minutos tendrás guiones y videos listos.</p><button class="btn primary" data-act="new-campaign">${ic("plus")} Nueva campaña</button></div>`}
      </div>
      <div class="stack">
        <div class="card card-pad">
          <div class="label" style="margin-bottom:14px">Estado de las campañas</div>
          ${total ? html`
            <div class="bar" style="margin-bottom:14px">${order.filter((s) => o.by_status[s]).map((s) => html`<span style="width:${(o.by_status[s] / total) * 100}%;background:${colors[s]}" title="${STATUS[s][0]}"></span>`)}</div>
            <div class="legend">${order.filter((s) => o.by_status[s]).map((s) => html`<span><i style="background:${colors[s]}"></i>${STATUS[s][0]} · <b>${o.by_status[s]}</b></span>`)}</div>`
          : html`<p class="muted small" style="margin:0">Sin datos todavía.</p>`}
        </div>
        <div class="grid g2" style="gap:12px">
          ${kpi("play", "Anuncios activos", num(o.active_ads), "")}
          ${kpi("film", "Variantes", num(o.creatives), "aprobadas")}
        </div>
        <a class="card card-pad" href="#/piloto" style="display:flex;gap:14px;align-items:center">
          <div class="avatar" style="background:${anyAuto ? "var(--ok-bg)" : "rgba(139,92,246,.15)"};color:${anyAuto ? "var(--ok)" : "#a78bfa"}">${ic("zap")}</div>
          <div style="flex:1"><b>Piloto automático</b><div class="small muted">${anyAuto ? `Activo en ${tenants.filter((t) => t.autopilot).length} cliente(s)` : "Desactivado"}</div></div>
          ${ic("chev")}
        </a>
      </div>
    </div>`);
  if (camps.some((c) => IN_PROGRESS.has(c.status))) poll(() => location.hash.match(/^#?\/?$/) && viewDashboardQuiet(), 6000);
}
async function viewDashboardQuiet() { const y = window.scrollY; await viewDashboard(); window.scrollTo(0, y); }

function kpi(i, label, value, sub, accent) {
  return html`<div class="card kpi ${accent ? "accent" : ""}"><div class="k-label">${ic(i)}${label}</div><div class="k-value">${value}</div>${sub ? html`<div class="k-sub">${sub}</div>` : ""}</div>`;
}

// ───────────────────────── vista: campañas ─────────────────────────
const FILTERS = [["all", "Todas"], ["progress", "En curso"], ["review", "Revisión"], ["live", "Publicadas"], ["problem", "Con problemas"]];
async function viewCampaigns() {
  const q = new URLSearchParams(location.hash.split("?")[1] || "");
  setPage({ title: "Campañas", actions: html`<button class="btn primary" data-act="new-campaign">${ic("plus")} <span class="hide-m">Nueva campaña</span></button>` });
  setContent(skeleton());
  const [camps, tenants] = await Promise.all([GET("/v1/campaigns"), loadTenants()]);
  S.campFilter = S.campFilter || "all";
  S.campTenant = q.get("cliente") || S.campTenant || "";
  const render = (list) => {
    const f = S.campFilter;
    const rows = list.filter((c) => (!S.campTenant || c.tenant_id === S.campTenant) && (f === "all" || (f === "progress" && IN_PROGRESS.has(c.status)) || (f === "review" && c.status === "review") || (f === "live" && c.status === "live") || (f === "problem" && (c.status === "failed" || c.status === "rejected"))));
    setContent(html`
      <div class="row" style="margin-bottom:16px;justify-content:space-between">
        <div class="seg">${FILTERS.map(([k, l]) => html`<button class="${f === k ? "on" : ""}" data-act="camp-filter" data-v="${k}">${l}</button>`)}</div>
        <select class="input" style="width:auto;min-width:200px" data-change="camp-tenant">
          <option value="">Todos los clientes</option>
          ${tenants.map((t) => html`<option value="${t.id}" ${t.id === S.campTenant ? "selected" : ""}>${t.name}</option>`)}
        </select>
      </div>
      <div class="card" style="overflow:hidden">
        ${rows.length ? html`
        <table class="table">
          <thead><tr><th>Campaña</th><th>Estado</th><th class="hide-m">Plataformas</th><th>Países</th><th class="num">Presupuesto / día</th><th>Creada</th></tr></thead>
          <tbody>${rows.map((c) => html`
            <tr data-href="#/campanas/${c.id}">
              <td><div class="t-main">${c.name}</div><div class="t-sub">${c.tenant_name}</div></td>
              <td>${pill(c.status)}</td>
              <td class="hide-m">${platTags(c.platforms)}</td>
              <td>${c.countries.join(", ")}</td>
              <td class="num">${money(c.daily_budget_cents, c.currency)}</td>
              <td class="muted small">${ago(c.created_at)}</td>
            </tr>`)}</tbody>
        </table>` : html`<div class="empty"><div class="e-ic">${ic("mega")}</div><h3>${list.length ? "Nada con este filtro" : "Todavía no hay campañas"}</h3><p>${list.length ? "Prueba con otro filtro o cliente." : "Crea la primera: escribe qué quieres comunicar y la IA hace guiones y videos."}</p>${list.length ? "" : html`<button class="btn primary" data-act="new-campaign">${ic("plus")} Nueva campaña</button>`}</div>`}
      </div>`);
  };
  S.renderCampaigns = () => render(camps);
  render(camps);
  if (camps.some((c) => IN_PROGRESS.has(c.status))) poll(async () => { if (location.hash.startsWith("#/campanas") && !location.hash.match(/campanas\/./)) { const fresh = await GET("/v1/campaigns"); camps.splice(0, camps.length, ...fresh); render(camps); } }, 5000);
}

// ───────────────────────── vista: detalle de campaña ─────────────────────────
const EVENTS = {
  started: ["Proceso iniciado", "spark", ""],
  scripts_generated: ["Guiones generados", "spark", "gold", (d) => `${d.variants} variantes`],
  revising_variant: ["Corrección automática", "wand", "", (d) => `Variante ${d.variant + 1}: ${(d.violations || []).map((v) => v.message).join("; ")}`],
  age_min_raised: ["Edad mínima ajustada", "shield", "", (d) => `${d.from}+ → ${d.to}+ por la jurisdicción más estricta`],
  videos_rendered: ["Videos listos", "film", "gold", (d) => `${d.variants} variantes × 3 formatos`],
  published: ["Publicada", "send", "ok", (d) => `${d.platform === "meta" ? "Meta" : "Google"}${d.account ? " · cuenta " + d.account : ""} · ${d.ads} anuncios${(d.warnings || []).length ? " · " + d.warnings.join("; ") : ""}`],
  rejected: ["Bloqueada por la revisión", "alert", "bad", (d) => (d.violations || []).filter((v) => v.severity === "block").map((v) => v.message).join("; ")],
  failed: ["Error", "alert", "bad", (d) => d.error],
  approved_by_human: ["Aprobada manualmente", "check", "ok"],
  status_active: ["Anuncios activados", "play", "ok", (d) => Object.entries(d || {}).map(([k, v]) => `${k}: ${v}`).join(" · ")],
  status_paused: ["Anuncios pausados", "pause", "", (d) => Object.entries(d || {}).map(([k, v]) => `${k}: ${v}`).join(" · ")],
  optimizer_paused: ["Optimizador: variante pausada", "trend", "gold", (d) => `${d.platform === "meta" ? "Meta" : "Google"}: ${(d.creatives || []).length} variante(s) con bajo rendimiento`],
  autopilot_created: ["Creada por el piloto automático", "zap", "gold", (d) => (d.avoid_angles ? `Evitando ${d.avoid_angles} ángulos ya usados` : "")],
  autopilot_retired: ["Retirada por el piloto automático", "zap", "", () => "Reemplazada por una campaña más nueva"],
  retried: ["Reintentada", "refresh", ""],
  social_batch: ["Tanda para redes sociales", "share", "gold", (d) => `${d.variants} videos nuevos para publicar en redes${d.manual ? " (pedida a mano)" : ""}`],
  learning_applied: ["La IA usó lo aprendido", "trend", "gold", (d) => `${d.winners} ángulos ganadores a evolucionar · ${d.losers} perdedores descartados`],
  autopilot_fatigue: ["Creativos agotados", "refresh", "gold", () => "El piloto lanzará creativos nuevos antes de lo previsto"],
  library_used: ["Usó tu biblioteca de video", "film", "gold", (d) => `${d.clips} clips tuyos disponibles para las escenas`],
  strategist_markets: ["Estratega: países ajustados", "target", "gold", (d) => `Quitó ${(d.removed || []).join(", ")} · sigue en ${(d.kept || []).join(", ")}${d.reasons ? " · " + Object.entries(d.reasons).map(([k, v]) => `${k}: ${v}`).join("; ") : ""}`],
  strategist_budget: ["Estratega: presupuesto ajustado", "dollar", "gold", (d) => `${d.from} → ${d.to} ${d.currency || ""} al día · ${d.reason || ""}`],
  remarketing_created: ["Remarketing creado", "users", "ok", (d) => d.parent ? `Para quien ya vio «${d.parent}» · públicos: ${(d.audiences || []).join(", ")}` : `Públicos: ${(d.audiences || []).join(", ")} · ${d.daily_budget} al día${(d.warnings || []).length ? " · " + d.warnings.join("; ") : ""}`],
  remarketing_failed: ["Remarketing pendiente", "users", "", (d) => `No se pudieron crear los públicos: ${(d.detail || []).join("; ")}. Se reintenta en 24 h.`],
  remarketing_paused: ["Remarketing pausado", "pause", "", (d) => d.motivo || ""],
  library_empty: ["Biblioteca vacía", "film", "", () => "No había clips listos: se usó la IA con stock"],
};

const PIPE = [["Guiones", "spark"], ["Videos", "film"], ["Revisión", "eye"], ["Publicación", "send"], ["En vivo", "trend"]];
function stage(c, events) {
  const has = (k) => events.some((e) => e.kind === k);
  const reached = has("published") ? 4 : has("videos_rendered") ? 2 : has("scripts_generated") ? 1 : 0;
  switch (c.status) {
    case "queued": case "generating": return { cur: 0 };
    case "rendering": return { cur: 1 };
    case "review": return { cur: 2 };
    case "approved": case "publishing": return { cur: 3 };
    case "live": return { cur: 5 };
    case "ready": return { cur: 2 };
    default: return { cur: reached, fail: true };
  }
}

async function viewCampaign(id, quiet) {
  if (!quiet) { setPage({ title: "Campaña", crumbs: [["#/campanas", "Campañas"]] }); setContent(skeleton()); }
  const d = await GET(`/v1/campaigns/${id}`);
  const c = d.campaign;
  const t = d.tenant || {};
  const st = stage(c, d.events);
  const pubs = d.publications.filter((p) => p.creative_id);
  const activeAds = pubs.filter((p) => p.status === "active").length;
  const hasPubs = d.publications.length > 0;

  const actions = [];
  const included = d.creatives.filter((x) => x.approved && !x.excluded).length;
  if (c.status === "review") actions.push(html`<button class="btn primary" data-act="approve" data-id="${c.id}" data-busy=" Aprobando…" ${included ? "" : "disabled"}>${ic("check")} Aprobar y publicar ${included ? `(${included})` : ""}</button>`);
  if (c.status === "live" && pubs.length) {
    if (activeAds < pubs.length) actions.push(html`<button class="btn primary" data-act="activate" data-id="${c.id}" data-busy=" Activando…">${ic("play")} Activar anuncios</button>`);
    if (activeAds > 0) actions.push(html`<button class="btn" data-act="pause" data-id="${c.id}" data-busy=" Pausando…">${ic("pause")} Pausar</button>`);
  }
  if (!["generating", "rendering", "publishing"].includes(c.status) && activeAds === 0) actions.push(html`<button class="btn ghost icon danger" data-act="rm-campaign" data-id="${c.id}" title="Eliminar campaña">${ic("trash")}</button>`);
  if ((c.status === "failed" || c.status === "rejected") && !hasPubs) actions.push(html`<button class="btn" data-act="retry" data-id="${c.id}" data-busy=" …">${ic("refresh")} Reintentar</button>`);
  const livePill = c.status === "live" && pubs.length ? (activeAds ? html`<span class="pill ok live"><span class="dot"></span>En vivo · ${activeAds} anuncios</span>` : html`<span class="pill"><span class="dot"></span>Publicada · en pausa</span>`) : pill(c.status);
  setPage({ title: c.name, crumbs: [["#/campanas", "Campañas"], [`#/clientes/${c.tenant_id}`, t.name || "Cliente"]], actions: html`${livePill}${actions}` });

  // métricas por creativo
  const mByCreative = {};
  pubs.forEach((p) => {
    const m = mByCreative[p.creative_id] || (mByCreative[p.creative_id] = { impressions: 0, clicks: 0, conversions: 0, status: [] });
    m.impressions += p.metrics.impressions || 0;
    m.clicks += p.metrics.clicks || 0;
    m.conversions += p.metrics.conversions || 0;
    m.status.push([p.platform, p.status]);
  });

  const brief = typeof c.brief === "string" ? c.brief : c.brief?.brief && typeof c.brief.brief === "string" ? c.brief.brief : JSON.stringify(c.brief, null, 2);
  const mode = c.auto_publish ? (c.activate_on_publish ? "Automático: publica y activa" : "Publica en pausa") : "Revisión manual antes de publicar";

  setContent(html`
    <div class="card" style="margin-bottom:18px">
      <div class="stepper">
        ${PIPE.map(([l, i], idx) => {
          const cls = st.fail && idx === st.cur ? "fail" : idx < st.cur ? "done" : idx === st.cur && !st.fail ? "cur" : "";
          return html`<div class="s ${cls}"><div class="c">${cls === "done" ? ic("check") : cls === "fail" ? ic("x") : cls === "cur" && IN_PROGRESS.has(c.status) ? raw('<span class="spin"></span>') : ic(i)}</div><b>${l}</b><div class="ln"></div></div>`;
        })}
      </div>
    </div>

    ${c.status === "rejected" ? html`<div class="banner bad" style="margin-bottom:18px">${ic("shield")}<div class="grow"><b>La campaña fue bloqueada antes de publicar</b>${c.error}${t.kind !== "b2b" ? html`<div class="small" style="margin-top:6px">Revisa las <a href="#/clientes/${c.tenant_id}/licencias" style="text-decoration:underline">licencias</a> y las <a href="#/clientes/${c.tenant_id}/cuentas" style="text-decoration:underline">cuentas certificadas</a> del cliente, o si es un proveedor de herramientas, cámbialo a tipo B2B.</div>` : ""}</div></div>` : ""}
    ${c.status === "failed" ? html`<div class="banner bad" style="margin-bottom:18px">${ic("alert")}<div class="grow"><b>Algo falló</b>${c.error}</div>${c.error.includes("clave") || c.error.includes("Claude") ? html`<a class="btn sm" href="#/ajustes">Revisar clave</a>` : ""}</div>` : ""}
    ${c.status === "ready" ? html`<div class="banner info" style="margin-bottom:18px">${ic("share")}<div class="grow"><b>Videos para redes sociales</b>Esta tanda no es un anuncio: ZENTRIX publica estos videos solo en tus redes, en los horarios de <a href="#/redes/${c.tenant_id}" style="text-decoration:underline">Redes sociales</a>.</div></div>` : ""}
    ${c.status === "live" && c.error ? html`<div class="banner warn" style="margin-bottom:18px">${ic("alert")}<div class="grow"><b>Publicada con avisos</b>${c.error}</div></div>` : ""}
    ${c.status === "review" ? html`<div class="banner info" style="margin-bottom:18px">${ic("eye")}<div class="grow"><b>Lista para revisar</b>Mira los videos de cada variante. Si te gustan, apruébala y se publicará en ${c.platforms.map((p) => (p === "meta" ? "Meta" : "Google")).join(" y ")}.</div></div>` : ""}
    ${c.status === "live" && pubs.length && activeAds === 0 ? html`<div class="banner info" style="margin-bottom:18px">${ic("pause")}<div class="grow"><b>Los anuncios están en pausa</b>Ya están creados en las plataformas. Actívalos cuando quieras empezar a invertir.</div></div>` : ""}
    ${IN_PROGRESS.has(c.status) ? html`<div class="banner info" style="margin-bottom:18px">${raw('<span class="spin" style="width:16px;height:16px;border:2px solid var(--info);border-right-color:transparent;border-radius:50%;animation:spin .8s linear infinite;flex:none;margin-top:2px"></span>')}<div class="grow"><b>${STATUS[c.status][0]}…</b>${STATUS[c.status][2]}. Esta página se actualiza sola.</div></div>` : ""}

    <div class="row" style="margin:8px 0 14px;justify-content:space-between">
      <h3 style="margin:0;font-size:16px">Variantes ${d.creatives.length ? html`<span class="muted" style="font-weight:500">· ${d.creatives.filter((x) => x.approved).length} aprobadas</span>` : ""}</h3>
    </div>
    ${d.creatives.length ? html`<div class="variants">${d.creatives.map((cr) => variantCard(cr, mByCreative[cr.id], c))}</div>`
      : html`<div class="card"><div class="empty"><div class="e-ic">${ic("spark")}</div><h3>${IN_PROGRESS.has(c.status) ? "La IA está trabajando" : "Sin variantes"}</h3><p>${IN_PROGRESS.has(c.status) ? "Los guiones y videos aparecerán aquí en unos minutos." : "Esta campaña no generó variantes."}</p></div></div>`}

    <div class="grid g3" style="margin-top:22px">
      <div class="card span2">
        <div class="card-head"><h3>Detalles</h3></div>
        <div class="card-body">
          <dl class="kv">
            <dt>Cliente</dt><dd><a href="#/clientes/${c.tenant_id}" style="font-weight:600">${t.name}</a> ${kindPill(t.kind)}</dd>
            <dt>Origen</dt><dd>${d.source === "autopilot" ? html`<span class="pill gold">${ic("zap")} Piloto automático</span>` : d.source === "social" ? html`<span class="pill violet">${ic("share")} Redes sociales</span>` : "Manual"}</dd>
            <dt>Modo</dt><dd>${mode}</dd>
            <dt>Objetivo</dt><dd>${(GOALS[c.goal] || GOALS.clicks)[0]}</dd>
            <dt>Plataformas</dt><dd>${platTags(c.platforms)}</dd>
            <dt>Países</dt><dd>${c.countries.map((x) => COUNTRIES[x] ? `${COUNTRIES[x]} (${x})` : x).join(", ")}</dd>
            <dt>Presupuesto diario</dt><dd class="tnum">${money(c.daily_budget_cents, c.currency)}</dd>
            <dt>Idioma</dt><dd>${LANGS[c.language] || c.language}</dd>
            <dt>Edad mínima</dt><dd>${c.age_min}+</dd>
            <dt>Destino</dt><dd><a href="${c.landing_url}" target="_blank" rel="noopener noreferrer" style="color:var(--info)">${c.landing_url} ${ic("ext")}</a></dd>
            <dt>Brief</dt><dd style="white-space:pre-wrap;color:var(--text-2)">${brief}</dd>
          </dl>
        </div>
      </div>
      <div class="card">
        <div class="card-head"><h3>Actividad</h3></div>
        <div class="card-body" style="padding-top:12px">
          <div class="timeline">${d.events.slice().reverse().map((e) => {
            const [l, i, cls, f] = EVENTS[e.kind] || [e.kind, "info", ""];
            let det = "";
            try { det = f ? f(e.data || {}) : ""; } catch {}
            return html`<div class="tl"><div class="ic ${cls}">${ic(i)}</div><div style="min-width:0"><b>${l}</b><div class="when">${fullDate(e.created_at)}</div>${det ? html`<div class="detail">${det}</div>` : ""}</div></div>`;
          })}</div>
          ${d.events.length ? "" : html`<p class="muted small">Sin actividad todavía.</p>`}
        </div>
      </div>
    </div>`);

  if (IN_PROGRESS.has(c.status) || c.status === "live") {
    poll(async () => {
      if (location.hash !== `#/campanas/${id}`) return stopPoll();
      if ($("video") && $$("video").some((v) => !v.paused)) return; // no interrumpir reproducción
      const y = window.scrollY; await viewCampaign(id, true); window.scrollTo(0, y);
    }, IN_PROGRESS.has(c.status) ? 4000 : 30000);
  }
}

const FMTS = [["9x16", "9:16"], ["1x1", "1:1"], ["16x9", "16:9"]];
function variantCard(cr, m, camp = {}) {
  const s = cr.script || {};
  const src = s.source_asset ? html`<span class="pill violet">${ic("film")} Tu video</span>` : (s.scenes || []).some((x) => x.clip_id) ? html`<span class="pill violet">${ic("film")} Tus clips + IA</span>` : "";
  const canExclude = camp.status === "review" && cr.approved;
  const vids = cr.videos || {};
  const first = FMTS.find(([f]) => vids[f]);
  const comp = cr.compliance || {};
  const viol = (comp.violations || []);
  return html`
  <div class="card variant ${cr.excluded ? "excluded" : ""}">
    <div class="v-media ${first ? "f" + first[0] : ""}" data-variant="${cr.id}">
      ${first ? html`
        <video src="${mediaURL(vids[first[0]].path)}" poster="${mediaURL(vids[first[0]].thumbnail)}" controls playsinline preload="none"></video>
        <div class="v-formats">${FMTS.filter(([f]) => vids[f]).map(([f, l]) => html`<button class="${f === first[0] ? "on" : ""}" data-act="fmt" data-f="${f}" data-src="${mediaURL(vids[f].path)}" data-poster="${mediaURL(vids[f].thumbnail)}">${l}</button>`)}</div>
        <a class="v-dl" href="${mediaURL(vids[first[0]].path)}" download title="Descargar">${ic("download")}</a>`
      : html`<div class="ph">${cr.approved ? html`${raw('<span class="spin" style="width:26px;height:26px;border:2.5px solid var(--muted);border-right-color:transparent;border-radius:50%;animation:spin .8s linear infinite"></span>')}<span>Creando video…</span>` : html`${ic("shield")}<span>No pasó la revisión</span>`}</div>`}
    </div>
    <div class="v-body">
      <div class="row" style="justify-content:space-between"><div class="v-angle">${s.angle || `Variante ${cr.variant + 1}`}</div><div class="row" style="gap:6px">${src}${cr.excluded ? html`<span class="pill">Excluida</span>` : cr.approved ? html`<span class="pill ok">${ic("check")} Aprobada</span>` : html`<span class="pill bad">${ic("x")} Rechazada</span>`}</div></div>
      <div class="v-head">${s.headline}</div>
      <div class="v-copy">${s.primary_text}</div>
      ${s.cta ? html`<span class="tag v-cta">${s.cta}</span>` : ""}
      ${s.disclaimer ? html`<div class="v-disc">${s.disclaimer}</div>` : ""}
      ${viol.length ? html`<div class="viol">${viol.map((v) => html`<div class="${v.severity === "warn" ? "warn" : ""}"><code>${v.code}</code>${v.message}</div>`)}</div>` : ""}
      ${m ? html`
        <div class="v-metrics">
          <div><b>${compact(m.impressions)}</b><span>Impresiones</span></div>
          <div><b>${compact(m.clicks)}</b><span>Clics</span></div>
          <div><b>${pct(m.clicks, m.impressions)}</b><span>CTR</span></div>
          ${m.conversions ? html`<div><b>${num(m.conversions)}</b><span>Conversiones</span></div>` : ""}
        </div>
        <div class="row">${m.status.map(([p, st]) => html`<span class="pill ${st === "active" ? "ok" : ""}">${p === "meta" ? "Meta" : "Google"} · ${st === "active" ? "activo" : "en pausa"}</span>`)}</div>` : ""}
      ${canExclude ? html`<button class="btn sm ${cr.excluded ? "primary" : "danger"}" style="align-self:flex-start" data-act="exclude" data-camp="${camp.id}" data-id="${cr.id}" data-v="${cr.excluded ? "0" : "1"}">${cr.excluded ? html`${ic("check")} Incluir de nuevo` : html`${ic("x")} No publicar esta variante`}</button>` : ""}
    </div>
  </div>`;
}

// ───────────────────────── vista: clientes ─────────────────────────
async function viewClients() {
  setPage({ title: "Clientes", actions: html`<button class="btn primary" data-act="new-client">${ic("plus")} <span class="hide-m">Nuevo cliente</span></button>` });
  setContent(skeleton());
  const tenants = await loadTenants(true);
  setContent(html`
    <div class="page-head"><div><p>Cada cliente es un casino o una empresa B2B. Aquí configuras su marca, sus cuentas de Meta y Google y su piloto automático.</p></div></div>
    <div class="card" style="overflow:hidden">
      ${tenants.length ? tenants.map((t) => html`
        <a class="list-item" href="#/clientes/${t.id}">
          ${avatar(t)}
          <div style="flex:1;min-width:0">
            <div class="row" style="gap:8px"><b>${t.name}</b>${kindPill(t.kind)}${t.autopilot ? html`<span class="pill ok live"><span class="dot"></span>Piloto activo</span>` : ""}</div>
            <div class="small muted">${t.campaigns} campañas · ${t.ad_accounts} cuentas conectadas${t.kind !== "b2b" ? ` · ${t.licenses} licencias` : ""}</div>
          </div>
          ${ic("chev")}
        </a>`) : html`<div class="empty"><div class="e-ic">${ic("building")}</div><h3>Agrega tu primer cliente</h3><p>Puede ser un casino que busca jugadores o una empresa que vende herramientas para casinos (B2B).</p><button class="btn primary" data-act="new-client">${ic("plus")} Nuevo cliente</button></div>`}
    </div>`);
  if (location.hash.includes("?nuevo")) openNewClient();
}

const CLIENT_TABS = [["marca", "palette", "Marca"], ["biblioteca", "film", "Biblioteca de video"], ["cuentas", "link", "Cuentas"], ["licencias", "license", "Licencias"], ["piloto", "zap", "Piloto automático"], ["estrategia", "target", "Estrategia"], ["rendimiento", "trend", "Rendimiento"], ["campanas", "mega", "Campañas"]];
async function viewClient(id, tab = "marca") {
  setPage({ title: "Cliente", crumbs: [["#/clientes", "Clientes"]] });
  setContent(skeleton());
  const d = await GET(`/v1/tenants/${id}`);
  const t = d.tenant;
  t.brand = t.brand || {};
  S.client = d;
  const tabs = CLIENT_TABS.filter(([k]) => !(k === "licencias" && t.kind === "b2b"));
  if (!tabs.some(([k]) => k === tab)) tab = "marca";
  setPage({ title: t.name, crumbs: [["#/clientes", "Clientes"]], actions: html`<button class="btn primary" data-act="new-campaign" data-tenant="${t.id}">${ic("plus")} <span class="hide-m">Nueva campaña</span></button>` });
  let body;
  if (tab === "marca") body = clientBrand(d);
  else if (tab === "cuentas") { d.integ = await GET("/v1/integrations").catch(() => null); body = clientAccounts(d); }
  else if (tab === "licencias") body = clientLicenses(d);
  else if (tab === "piloto") body = clientAutopilot(d);
  else if (tab === "rendimiento") body = await clientPerformance(d);
  else if (tab === "estrategia") body = await clientStrategy(d);
  else if (tab === "biblioteca") body = await clientLibrary(d);
  else body = await clientCampaigns(d);
  setContent(html`
    <div class="client-hero" style="margin:4px 0 22px">
      ${avatar(t, "lg")}
      <div><div class="row" style="gap:8px"><h2 style="margin:0;font-size:22px">${t.name}</h2>${kindPill(t.kind)}</div>
      <div class="muted small">Cliente desde ${new Date(t.created_at).toLocaleDateString("es", { dateStyle: "long" })}</div></div>
    </div>
    <div class="tabs">${tabs.map(([k, i, l]) => html`<a href="#/clientes/${t.id}/${k}" class="${k === tab ? "on" : ""}">${ic(i)}${l}</a>`)}</div>
    ${body}`);
  const q = new URLSearchParams(location.hash.split("?")[1] || "");
  if (q.get("oauth_error") || q.get("oauth")) history.replaceState(null, "", `${location.pathname}#/clientes/${t.id}/${tab}`);
  if (q.get("oauth_error")) toast(q.get("oauth_error"), "bad");
  if (q.get("oauth")) openPending(q.get("oauth"), d);
}

function kindChoice(name, cur) {
  return html`<div class="choice-grid">
    <label class="choice ${cur === "b2b" ? "on" : ""}"><input type="radio" name="${name}" value="b2b" ${cur === "b2b" ? "checked" : ""}><div class="ic">${ic("brief")}</div><div><b>Proveedor B2B</b><span>Software, plataformas o servicios para casinos. Sin licencias ni avisos de juego.</span></div></label>
    <label class="choice ${cur !== "b2b" ? "on" : ""}"><input type="radio" name="${name}" value="operator" ${cur !== "b2b" ? "checked" : ""}><div class="ic">${ic("dice")}</div><div><b>Casino</b><span>Busca jugadores con dinero real. Meta y Google exigen licencia y su certificación.</span></div></label>
  </div>`;
}

function clientBrand(d) {
  const t = d.tenant, b = t.brand;
  const bgs = (b.background_urls || []).map((u, i) => [u, (b.backgrounds || [])[i]]);
  return html`
  <form class="grid g3" data-form="brand" data-id="${t.id}">
    <div class="card span2">
      <div class="card-head"><div><h3>Identidad</h3><p>La IA y los videos usan estos datos.</p></div></div>
      <div class="card-body stack">
        <div class="grid g2">
          <div class="field"><label>Nombre</label><input class="input" name="name" value="${t.name}" required></div>
          <div class="field"><label>Nombre comercial en anuncios</label><input class="input" name="brand_name" value="${b.name || t.name}"></div>
        </div>
        <div class="field"><label>Tipo de cliente</label>${kindChoice("kind", t.kind)}</div>
        <div class="grid g2">
          <div class="field"><label>Color principal</label><div class="color-input"><input type="color" name="primary_color" value="${b.primary_color || "#1a0033"}"><span class="mono muted">${b.primary_color || "#1a0033"}</span></div></div>
          <div class="field"><label>Color secundario</label><div class="color-input"><input type="color" name="secondary_color" value="${b.secondary_color || "#d4af37"}"><span class="mono muted">${b.secondary_color || "#d4af37"}</span></div></div>
        </div>
        <div class="field"><label>Tono de comunicación</label><input class="input" name="tone" value="${b.tone || ""}" placeholder="Ej.: elegante, emocionante, cercano"><span class="hint">Cómo quieres que suene la marca en los guiones.</span></div>
        <div class="field"><label>Sobre la marca</label><textarea class="input" name="about" placeholder="Qué ofrece, qué la hace diferente, a quién se dirige…">${b.about || ""}</textarea></div>
      </div>
      <div class="d-foot" style="border-radius:0 0 var(--r) var(--r)"><button class="btn primary" type="submit" data-busy=" Guardando…">${ic("check")} Guardar cambios</button></div>
    </div>
    <div class="stack">
      <div class="card card-pad stack">
        <div class="label">Logo</div>
        <label class="drop" data-drop="logo">
          <div class="prev">${b.logo_url ? html`<img src="${assetURL(b.logo_url)}" alt="">` : ic("image")}</div>
          <div><b>${b.logo_url ? "Cambiar logo" : "Subir logo"}</b><div class="small muted">PNG cuadrado, fondo transparente</div></div>
          <input type="file" accept="image/png,image/jpeg,image/webp" hidden data-upload="logo" data-id="${t.id}">
        </label>
      </div>
      <div class="card card-pad stack">
        <div><div class="label">Fondos para los videos</div><div class="small muted">Fotos o clips de tu casino o producto. Si no subes nada se usan degradados con tus colores.</div></div>
        ${bgs.length ? html`<div class="assets">${bgs.map(([u, p], i) => html`<div class="asset">${/\.(mp4|mov)/i.test(u) ? html`<video src="${assetURL(u)}" muted></video>` : html`<img src="${assetURL(u)}" alt="">`}<button type="button" data-act="rm-bg" data-i="${i}" data-id="${t.id}" title="Quitar">${ic("x")}</button></div>`)}</div>` : ""}
        <label class="btn sm" style="align-self:flex-start">${ic("upload")} Agregar fondos<input type="file" accept="image/*,video/mp4,video/quicktime" multiple hidden data-upload="background" data-id="${t.id}"></label>
      </div>
      <div class="card card-pad stack">
        <div><div class="label">Música</div><div class="small muted">Se mezcla de fondo bajo la voz.</div></div>
        ${b.music_url ? html`<audio src="${assetURL(b.music_url)}" controls style="width:100%"></audio><button type="button" class="btn sm danger" data-act="rm-music" data-id="${t.id}" style="align-self:flex-start">${ic("trash")} Quitar</button>` : ""}
        <label class="btn sm" style="align-self:flex-start">${ic("music")} ${b.music_url ? "Cambiar" : "Subir"} música<input type="file" accept="audio/*" hidden data-upload="music" data-id="${t.id}"></label>
      </div>
      <div class="card card-pad stack" style="border-color:rgba(244,63,94,.35)">
        <div><div class="label">Eliminar cliente</div><div class="small muted">Borra el cliente, sus campañas, videos y credenciales de ZENTRIX. Lo publicado en Meta y Google no se toca.</div></div>
        <button type="button" class="btn sm danger" data-act="rm-client" data-id="${t.id}" data-name="${t.name}" style="align-self:flex-start">${ic("trash")} Eliminar cliente</button>
      </div>
    </div>
  </form>`;
}

function chips(name, values = [], suggestions = COUNTRIES) {
  return html`<div class="stack" style="gap:8px">
    <div class="chips" data-chips="${name}">
      ${values.map((v) => chip(v))}
      <input placeholder="${values.length ? "" : "Escribe un código y Enter (MX, CO, CA-ON…)"}" data-chip-input>
      <input type="hidden" name="${name}" value="${values.join(",")}">
    </div>
    <div class="suggest">${Object.entries(suggestions).map(([k, l]) => html`<button type="button" data-act="chip-add" data-v="${k}" title="${l}">+ ${k}</button>`)}</div>
  </div>`;
}
const chip = (v) => html`<span class="chip" data-v="${v}">${v}<button type="button" data-act="chip-rm" aria-label="Quitar">${ic("x")}</button></span>`;

const HEALTH = {
  active: ["Activa", "ok"], disabled: ["Deshabilitada", "bad"], payment: ["Pago pendiente", "warn"], review: ["En revisión", "warn"],
  closed: ["Cerrada", "bad"], error: ["Sin acceso", "bad"], unknown: ["Sin verificar", ""],
};
const healthPill = (h) => { const [l, c] = HEALTH[h] || HEALTH.unknown; return html`<span class="pill ${c}"><span class="dot"></span>${l}</span>`; };
const acctName = (a) => a.label || (a.config && a.config.account_name) || a.external_id;

function clientAccounts(d) {
  const t = d.tenant;
  const b2b = t.kind === "b2b";
  const integ = d.integ || {};
  const ready = { meta: !!integ.meta?.ready, google: !!integ.google?.ready };
  const row = (a) => {
    const c = a.config || {};
    const isMeta = a.platform === "meta";
    return html`<div class="acct ${["disabled", "closed", "error"].includes(a.health) ? "acct-bad" : ""}">
      <div class="acct-main">
        <div class="row" style="gap:8px">
          <b>${acctName(a)}</b>${a.is_default ? html`<span class="pill gold">${ic("check")} Principal</span>` : ""}${healthPill(a.health)}
        </div>
        <div class="small muted">${a.external_id}${c.page_name ? ` · Página: ${c.page_name}` : c.page_id ? ` · Página ${c.page_id}` : ""}${!b2b && a.certified_countries.length ? ` · Autorizada en ${a.certified_countries.join(", ")}` : ""}${a.health_checked_at ? ` · verificada ${ago(a.health_checked_at)}` : ""}</div>
        ${a.health_detail && a.health !== "active" ? html`<div class="small" style="color:${a.health === "payment" || a.health === "review" ? "var(--warn)" : "var(--bad)"};margin-top:2px">${a.health_detail}</div>` : ""}
        ${a.shared_with ? html`<div class="small" style="color:var(--warn);margin-top:2px">${ic("alert")} Esta cuenta también está conectada a ${a.shared_with} cliente(s) más. Si Meta o Google la sancionan, afecta a todos ellos.</div>` : ""}
        ${isMeta ? html`<div class="small muted" style="margin-top:4px">${ic("trend")} Píxel: ${c.pixel_id ? `${c.pixel_name || ""} (${c.pixel_id})` : "sin píxel (solo optimiza por visitas)"}</div>` : ""}
      </div>
      <div class="acct-actions">
        ${a.is_default ? "" : html`<button class="btn sm" data-act="default-account" data-id="${t.id}" data-aid="${a.id}">Hacer principal</button>`}
        <button class="btn sm" data-act="check-account" data-id="${t.id}" data-aid="${a.id}" data-busy=" Verificando…">${ic("refresh")} Verificar</button>
        ${isMeta ? html`<button class="btn sm" data-act="pick-pixel" data-id="${t.id}" data-aid="${a.id}">${c.pixel_id ? "Cambiar píxel" : "Elegir píxel"}</button>` : ""}
        <button class="btn sm ghost" data-act="edit-account" data-aid="${a.id}">Editar</button>
        <button class="btn sm ghost danger icon" data-act="rm-account" data-id="${t.id}" data-aid="${a.id}" data-name="${acctName(a)}" title="Desconectar">${ic("trash")}</button>
      </div>
    </div>`;
  };
  const block = (p) => {
    const isMeta = p === "meta";
    const list = d.ad_accounts.filter((a) => a.platform === p);
    return html`<div class="card">
      <div class="card-head">
        <div class="platform"><div class="logo ${p}">${isMeta ? ic("meta") : googleG}</div><div><h3>${isMeta ? "Meta Ads" : "Google Ads"}</h3><p>${list.length ? `${list.length} cuenta${list.length > 1 ? "s" : ""} conectada${list.length > 1 ? "s" : ""}` : isMeta ? "Facebook e Instagram" : "YouTube, Discover y Gmail"}</p></div></div>
        <div class="spacer"></div>
        <div class="row">
          ${ready[p] ? html`<button class="btn sm primary" data-act="oauth" data-platform="${p}" data-id="${t.id}" data-busy=" Abriendo…">${isMeta ? ic("meta") : googleG} ${isMeta ? "Conectar con Facebook" : "Conectar con Google"}</button>` : ""}
          <button class="btn sm ${ready[p] ? "" : "primary"}" data-act="add-account" data-platform="${p}">${ic("plus")} Agregar cuenta</button>
        </div>
      </div>
      ${list.length ? html`<div>${list.map(row)}</div>` : html`<div class="card-body"><p class="muted" style="margin:0">Aún no hay cuentas de ${isMeta ? "Meta" : "Google Ads"}. ${ready[p] ? "Conéctala con un clic o agrégala manualmente." : "Agrégala con sus IDs y token."}</p></div>`}
    </div>`;
  };
  return html`
  ${b2b ? html`<div class="banner info" style="margin-bottom:14px">${ic("info")}<div class="grow"><b>Cliente B2B</b>Sus anuncios van dirigidos a empresas del sector, así que no necesitan certificación de juegos de azar.</div></div>` : ""}
  <div class="banner ok" style="margin-bottom:18px">${ic("shield")}<div class="grow"><b>Protege tus cuentas: aíslalas</b>Cada empresa debe tener su <strong>propio</strong> portafolio comercial, página, tarjeta y token. Así, si Meta o Google sancionan una cuenta, no arrastra a las demás. Puedes conectar varias cuentas por cliente (por país o marca) y elegir cuál usa cada campaña. ZENTRIX <strong>nunca</strong> mueve solo los anuncios a otra cuenta tras una sanción: eso se considera evasión y pone en riesgo todo el portafolio.</div></div>
  <div class="stack" style="gap:18px">${block("meta")}${block("google")}</div>
  <p class="muted small" style="margin-top:14px">${ic("shield")} Las credenciales se guardan cifradas (AES-256) y nunca se muestran de nuevo. El estado de cada cuenta se revisa automáticamente cada 30 minutos.</p>`;
}

function openAccountForm(platform, acct) {
  const t = S.client.tenant;
  const isMeta = platform === "meta";
  const b2b = t.kind === "b2b";
  const c = (acct && acct.config) || {};
  const saved = "•••••• guardado (déjalo vacío para conservarlo)";
  const req = acct ? "" : "required";
  openOverlay(html`<form class="drawer" data-form="account" data-platform="${platform}" data-id="${t.id}" data-aid="${acct ? acct.id : ""}">
    <div class="d-head"><div class="platform"><div class="logo ${platform}">${isMeta ? ic("meta") : googleG}</div><div><h2>${acct ? "Editar cuenta" : "Agregar cuenta"} de ${isMeta ? "Meta" : "Google Ads"}</h2><p>${t.name}</p></div></div><div class="spacer"></div><button type="button" class="btn ghost icon" data-act="close">${ic("x")}</button></div>
    <div class="d-body">
      <div class="field"><label>Nombre para reconocerla</label><input class="input" name="label" value="${acct ? acct.label : ""}" placeholder="Ej.: Colombia, Marca principal, Respaldo…"></div>
      ${isMeta ? html`
        <div class="grid g2">
          <div class="field"><label>ID de la cuenta publicitaria</label><input class="input" name="external_id" value="${acct ? acct.external_id : ""}" placeholder="act_1234567890" required></div>
          <div class="field"><label>ID de la página de Facebook</label><input class="input" name="page_id" value="${c.page_id || ""}" placeholder="1234567890" required></div>
        </div>
        <div class="field"><label>Token de acceso</label><input class="input" name="access_token" type="password" autocomplete="off" placeholder="${acct ? saved : "Token de un usuario del sistema"}" ${req}><span class="hint">Usa el token del portafolio de <strong>esta</strong> empresa, no uno compartido entre clientes.</span></div>
        <div class="field"><label>ID de Instagram <span class="muted">(opcional)</span></label><input class="input" name="instagram_user_id" value="${c.instagram_user_id || ""}"></div>`
      : html`
        <div class="grid g2">
          <div class="field"><label>ID de cliente (Customer ID)</label><input class="input" name="external_id" value="${acct ? acct.external_id : ""}" placeholder="123-456-7890" required></div>
          <div class="field"><label>ID de MCC <span class="muted">(opcional)</span></label><input class="input" name="login_customer_id" placeholder="${acct ? saved : "Si gestionas desde un MCC"}"></div>
        </div>
        <div class="grid g2">
          <div class="field"><label>Developer token <span class="muted">(opcional, Google lo retiró)</span></label><input class="input" name="developer_token" type="password" autocomplete="off" placeholder="${acct ? saved : "Déjalo vacío"}"></div>
          <div class="field"><label>Client ID (OAuth)</label><input class="input" name="client_id" autocomplete="off" placeholder="${acct ? saved : "…apps.googleusercontent.com"}" ${req}></div>
          <div class="field"><label>Client secret</label><input class="input" name="client_secret" type="password" autocomplete="off" placeholder="${acct ? saved : ""}" ${req}></div>
          <div class="field"><label>Refresh token</label><input class="input" name="refresh_token" type="password" autocomplete="off" placeholder="${acct ? saved : "Con permisos adwords + youtube.upload"}" ${req}></div>
        </div>
        <div class="field"><label>Nombre comercial</label><input class="input" name="business_name" maxlength="25" value="${c.business_name || t.brand.name || t.name}" required></div>
        ${t.brand.logo_path ? "" : html`<div class="banner warn">${ic("image")}<div class="grow">Google exige un logo cuadrado. Súbelo en la pestaña Marca antes de publicar.</div></div>`}`}
      ${b2b ? "" : html`<div class="field"><label>Países donde la cuenta está autorizada para anuncios de juego</label>${chips("certified_countries", (acct && acct.certified_countries) || [])}<span class="hint">${isMeta ? "Donde Meta te dio la autorización escrita para juego." : "Donde Google te dio la certificación de juegos de azar."}</span></div>`}
    </div>
    <div class="d-foot"><button type="button" class="btn" data-act="close">Cancelar</button><button class="btn primary" type="submit" data-busy=" Guardando…">${ic("link")} ${acct ? "Guardar" : "Conectar cuenta"}</button></div>
  </form>`);
}

function clientLicenses(d) {
  const t = d.tenant;
  const today = new Date();
  return html`
  <div class="grid g3">
    <div class="card span2" style="overflow:hidden">
      <div class="card-head"><div><h3>Licencias de juego</h3><p>Meta y Google solo aceptan anuncios de casino en los países con licencia vigente.</p></div></div>
      ${d.licenses.length ? html`<table class="table"><thead><tr><th>Jurisdicción</th><th>Número</th><th class="hide-m">Regulador</th><th>Vence</th><th></th></tr></thead><tbody>
        ${d.licenses.map((l) => {
          const exp = l.expires_at ? new Date(l.expires_at) : null;
          const expired = exp && exp < today;
          const soon = exp && !expired && exp - today < 30 * 86400e3;
          return html`<tr style="cursor:default"><td><b>${COUNTRIES[l.jurisdiction] || l.jurisdiction}</b> <span class="muted small">${l.jurisdiction}</span></td><td class="mono">${l.license_number}</td><td class="hide-m">${l.regulator || "—"}</td>
            <td>${exp ? html`<span class="pill ${expired ? "bad" : soon ? "warn" : "ok"}">${expired ? "Vencida" : exp.toLocaleDateString("es")}</span>` : html`<span class="muted">Sin vencimiento</span>`}</td>
            <td class="num"><button class="btn ghost sm icon danger" data-act="rm-license" data-id="${t.id}" data-lid="${l.id}" title="Eliminar">${ic("trash")}</button></td></tr>`;
        })}</tbody></table>`
      : html`<div class="empty"><div class="e-ic">${ic("license")}</div><h3>Sin licencias</h3><p>Agrega al menos una para poder publicar anuncios de casino en ese país.</p></div>`}
    </div>
    <form class="card" data-form="license" data-id="${t.id}">
      <div class="card-head"><h3>Agregar licencia</h3></div>
      <div class="card-body stack">
        <div class="field"><label>Jurisdicción</label>
          <input class="input" name="jurisdiction" list="jur" placeholder="MX, CO, CA-ON…" required>
          <datalist id="jur">${Object.entries(COUNTRIES).map(([k, l]) => html`<option value="${k}">${l}</option>`)}</datalist>
        </div>
        <div class="field"><label>Número de licencia</label><input class="input" name="license_number" required></div>
        <div class="field"><label>Regulador</label><input class="input" name="regulator" placeholder="SEGOB, Coljuegos, DGOJ…"></div>
        <div class="field"><label>Vencimiento</label><input class="input" name="expires_at" type="date"></div>
        <button class="btn primary" type="submit" data-busy=" Guardando…">${ic("plus")} Agregar</button>
      </div>
    </form>
  </div>`;
}

function clientAutopilot(d) {
  const t = d.tenant;
  const a = Object.assign({ enabled: false, brief: "", countries: [], platforms: ["meta", "google"], language: "es", landing_url: "", daily_budget: 20, currency: "USD", variants: 3, every_days: 7, activate: true }, d.autopilot || {});
  const connected = d.ad_accounts.map((x) => x.platform);
  return html`
  <form data-form="autopilot" data-id="${t.id}" class="stack" style="gap:18px">
    <div class="auto-hero ${a.enabled ? "on" : ""}">
      <div class="row" style="justify-content:space-between;align-items:flex-start;gap:20px">
        <div><h2>${a.enabled ? "El piloto automático está activo" : "Piloto automático"}</h2>
        <p>${a.enabled ? `Cada ${a.every_days} días crea una campaña nueva con ángulos frescos, la publica${a.activate ? " y la activa" : " en pausa"}, optimiza las variantes y retira la anterior.` : "Actívalo y la plataforma se encarga de todo: crea campañas nuevas, hace los videos, publica, optimiza y renueva los creativos sola."}</p></div>
        <label class="switch" title="Activar o desactivar"><input type="checkbox" name="enabled" ${a.enabled ? "checked" : ""}><span></span></label>
      </div>
      <div class="flow">
        <div><b>${ic("spark")} Crea</b>Guiones nuevos sin repetir ángulos</div>
        <div><b>${ic("film")} Produce</b>Videos en 3 formatos</div>
        <div><b>${ic("send")} Publica</b>${connected.length ? connected.map((p) => (p === "meta" ? "Meta" : "Google")).join(" + ") : "Meta + Google"}</div>
        <div><b>${ic("trend")} Optimiza</b>Pausa lo que no rinde</div>
        <div><b>${ic("refresh")} Renueva</b>Cada ${a.every_days} días</div>
      </div>
    </div>
    ${connected.length ? "" : html`<div class="banner warn">${ic("link")}<div class="grow"><b>Conecta al menos una cuenta</b>El piloto necesita Meta o Google conectados para publicar.</div><a class="btn sm" href="#/clientes/${t.id}/cuentas">Conectar</a></div>`}
    <div class="grid g3">
      <div class="card span2"><div class="card-head"><div><h3>Qué comunicar</h3><p>La IA usa esto como base y busca ángulos distintos cada vez.</p></div></div>
        <div class="card-body stack">
          <div class="field"><label>Brief</label><textarea class="input" name="brief" rows="5" placeholder="${t.kind === "b2b" ? "Ej.: Plataforma de CRM para casinos online. Integración en 7 días, reduce el churn, soporte 24/7. Queremos demos agendadas." : "Ej.: Casino online con ruleta y blackjack en vivo, pagos en 24 h, bono de bienvenida (aplican TyC). Objetivo: registros."}">${a.brief}</textarea></div>
          <div class="field"><label>Países</label>${chips("countries", a.countries)}</div>
          <div class="field"><label>URL de destino</label><input class="input" name="landing_url" type="url" value="${a.landing_url}" placeholder="https://…"></div>
          <div class="field"><label>¿Qué resultado quieres?</label>${goalSelect(a.goal || "clicks")}<span class="hint" data-goal-hint>${(GOALS[a.goal] || GOALS.clicks)[1]}</span></div>
        </div>
      </div>
      <div class="card"><div class="card-head"><h3>Presupuesto y ritmo</h3></div>
        <div class="card-body stack">
          <div class="field"><label>Presupuesto diario</label><div class="input-group"><input class="input" name="daily_budget" type="number" min="1" step="0.01" value="${a.daily_budget}"><select class="input" name="currency" style="max-width:96px">${CURRENCIES.map((c) => html`<option ${c === a.currency ? "selected" : ""}>${c}</option>`)}</select></div><span class="hint">Por plataforma y por campaña activa.</span></div>
          <div class="field"><label>Renovar creativos cada</label><select class="input" name="every_days">${[3, 7, 14, 30].map((n) => html`<option value="${n}" ${n === a.every_days ? "selected" : ""}>${n} días</option>`)}</select></div>
          <div class="field"><label>Videos</label><select class="input" name="video_mode"><option value="ai" ${a.video_mode !== "mix" ? "selected" : ""}>La IA crea los videos</option><option value="mix" ${a.video_mode === "mix" ? "selected" : ""}>Combinar con mi biblioteca de video</option></select><span class="hint">"Combinar" usa tus clips de la Biblioteca en cada escena.</span></div>
          <div class="field"><label>Variantes por campaña</label><select class="input" name="variants">${[2, 3, 4, 5, 6].map((n) => html`<option value="${n}" ${n === a.variants ? "selected" : ""}>${n} variantes</option>`)}</select></div>
          <div class="field"><label>Idioma</label><select class="input" name="language">${Object.entries(LANGS).map(([k, l]) => html`<option value="${k}" ${k === a.language ? "selected" : ""}>${l}</option>`)}</select></div>
          <div class="field"><label>Plataformas</label><div class="row">${["meta", "google"].map((p) => html`<label class="row" style="gap:8px;cursor:pointer"><input type="checkbox" name="platforms" value="${p}" ${a.platforms.includes(p) ? "checked" : ""} style="accent-color:var(--gold);width:16px;height:16px">${p === "meta" ? "Meta" : "Google"}</label>`)}</div></div>
          <label class="row" style="justify-content:space-between;cursor:pointer"><span><b style="font-size:13px">Activar al publicar</b><div class="small muted">Si lo apagas, se publican en pausa.</div></span><span class="switch"><input type="checkbox" name="activate" ${a.activate ? "checked" : ""}><span></span></span></label>
        </div>
      </div>
    </div>
    <div class="row end"><button class="btn primary" type="submit" data-busy=" Guardando…">${ic("check")} Guardar piloto automático</button></div>
  </form>`;
}

// ───────────────────────── cliente: estrategia ─────────────────────────
const DIM_LABEL = { country: ["Países", "globe", "País"], age: ["Edades", "users", "Edad"], placement: ["Ubicaciones", "eye", "Ubicación"] };
const PRIORITY = { alta: "ok", media: "gold", baja: "" };
const prettyPlacement = (k) => k.split(" · ").map((x) => ({ facebook: "Facebook", instagram: "Instagram", audience_network: "Audience Network", messenger: "Messenger", threads: "Threads", feed: "Feed", instagram_reels: "Reels", facebook_reels: "Reels", reels: "Reels", instagram_stories: "Stories", facebook_stories: "Stories", story: "Stories", video_feeds: "Videos", instream_video: "In-stream", marketplace: "Marketplace", instagram_explore: "Explorar", search: "Búsqueda", an_classic: "Clásico", classic: "Clásico", rewarded_video: "Video con recompensa" }[x] || x.replace(/_/g, " "))).join(" · ");

function marketTable(dim, list, kind) {
  if (!list || !list.length) return "";
  const withRes = list.filter((r) => r.results > 0 && r.spend >= 1);
  const best = withRes.length ? withRes.reduce((a, b) => (b.cpr < a.cpr ? b : a)) : null;
  const worst = list.filter((r) => r.spend >= 5).reduce((a, b) => (!a || (b.results === 0 ? Infinity : b.cpr) > (a.results === 0 ? Infinity : a.cpr) ? b : a), null);
  const [title, icon, one] = DIM_LABEL[dim] || [dim, "eye", dim];
  const label = (k) => (dim === "placement" ? prettyPlacement(k) : k);
  return html`<div class="card" style="overflow:hidden"><div class="card-head"><div><h3>${ic(icon)} ${title}</h3><p>Últimos 7 días · costo por ${kind === "conversiones" ? "conversión" : "clic"}</p></div></div>
    <table class="table"><thead><tr><th>${one}</th><th class="num">Gasto</th><th class="num">${kind === "conversiones" ? "Conv." : "Clics"}</th><th class="num">Costo/res.</th><th class="num hide-m">CTR</th></tr></thead><tbody>
    ${list.slice(0, 12).map((r) => html`<tr style="cursor:default"><td class="t-main">${label(r.key)} ${best && r.key === best.key ? html`<span class="pill ok">Mejor</span>` : worst && r.key === worst.key && list.length > 1 ? html`<span class="pill bad">Peor</span>` : ""}</td>
      <td class="num">${r.spend.toFixed(2)}</td><td class="num">${num(r.results)}</td><td class="num">${r.results ? r.cpr.toFixed(2) : "—"}</td><td class="num hide-m">${pct(r.clicks, r.impressions)}</td></tr>`)}
    </tbody></table></div>`;
}

function researchView(res) {
  if (!res || !res.result) return "";
  const r = res.result;
  return html`
    <div class="banner info">${ic("search")}<div class="grow"><b>Resumen</b>${r.summary}<div class="small muted" style="margin-top:6px">Investigación del ${new Date(res.created_at).toLocaleString("es")}. La IA usa estos ángulos como inspiración en las próximas campañas de este cliente.</div></div></div>
    ${(r.angles || []).length ? html`<div><h3 style="margin:6px 0 10px">${ic("spark")} Ángulos recomendados</h3><div class="grid g3">${r.angles.map((a) => html`<div class="card"><div class="card-body stack" style="gap:6px">
      <b>${a.angle}</b><div class="small"><span class="muted">Gancho:</span> «${a.hook}»</div><div class="small"><span class="muted">Titular:</span> ${a.headline}</div><div class="small muted">${a.why}</div></div></div>`)}</div></div>` : ""}
    ${(r.competitors || []).length ? html`<div class="card" style="overflow:hidden"><div class="card-head"><div><h3>${ic("building")} Competencia</h3><p>Lo que hacen y dónde fallan: ahí entra tu marca.</p></div></div>
      <table class="table"><thead><tr><th>Empresa</th><th class="hide-m">Posicionamiento y ofertas</th><th>Debilidades</th></tr></thead><tbody>
      ${r.competitors.map((c) => html`<tr style="cursor:default"><td><div class="t-main">${c.name}</div>${c.url ? html`<a class="t-sub" href="${c.url}" target="_blank" rel="noopener">${c.url.replace(/^https?:\/\//, "").slice(0, 40)}</a>` : ""}</td>
        <td class="hide-m small">${c.positioning}${(c.offers || []).length ? html`<div class="muted">${c.offers.join(" · ")}</div>` : ""}</td><td class="small">${(c.weaknesses || []).join(" · ")}</td></tr>`)}
      </tbody></table></div>` : ""}
    <div class="grid g2">
      ${(r.markets || []).length ? html`<div class="card"><div class="card-head"><h3>${ic("globe")} Mercados recomendados</h3></div><div class="card-body stack" style="gap:10px">
        ${r.markets.map((m) => html`<div class="row" style="gap:10px;align-items:flex-start"><span class="pill ${PRIORITY[m.priority] || ""}" style="min-width:64px;justify-content:center">${m.country}</span><div class="small grow"><b style="display:inline">${m.priority}</b> · ${m.reason}</div></div>`)}</div></div>` : ""}
      <div class="card"><div class="card-head"><h3>${ic("users")} Cliente ideal</h3></div><div class="card-body stack" style="gap:8px">
        ${(r.audience || []).map((a) => html`<div class="small">• ${a}</div>`)}
        ${(r.avoid || []).length ? html`<div class="small" style="margin-top:8px"><b>Evitar:</b> ${r.avoid.join(" · ")}</div>` : ""}</div></div>
    </div>
    ${(r.sources || []).length ? html`<details class="small muted"><summary style="cursor:pointer">Fuentes consultadas (${r.sources.length})</summary><div class="stack" style="gap:4px;margin-top:8px">${r.sources.slice(0, 30).map((u) => html`<a href="${u}" target="_blank" rel="noopener" style="word-break:break-all">${u}</a>`)}</div></details>` : ""}`;
}

async function clientStrategy(d) {
  const t = d.tenant;
  const r = await GET(`/v1/tenants/${t.id}/strategy`);
  const c = r.config;
  const res = r.research;
  const running = res && res.status === "running";
  const shown = res && res.status === "ready" ? res : r.research_ready;
  const dims = (r.market && r.market.by_dimension) || {};
  const hasMarket = Object.keys(dims).length > 0;
  const decisions = r.decisions || [];
  if (running) poll(() => { if (location.hash.includes("/estrategia")) route(); }, 20000);
  return html`
  <div class="auto-hero on" style="margin-bottom:18px">
    <h2>Estratega de mercado</h2>
    <p>Cada 6 horas revisa tus campañas publicadas en Meta: mide qué países, edades y ubicaciones traen resultados, quita los mercados que gastan sin rendir, ajusta el presupuesto según tu objetivo y lanza remarketing a quien ya vio tus videos. Además investiga a la competencia para que la IA escriba mejores anuncios.</p>
    <div class="flow">
      <div><b>${ic("search")} Investiga</b>Competencia y mercados</div>
      <div><b>${ic("target")} Mide</b>País, edad y ubicación</div>
      <div><b>${ic("globe")} Concentra</b>Quita lo que pierde</div>
      <div><b>${ic("dollar")} Escala</b>Más a lo que gana</div>
      <div><b>${ic("users")} Remarketing</b>Cierra a los interesados</div>
    </div>
  </div>

  <div class="stack" style="gap:18px">
    <div class="card"><div class="card-head"><div><h3>${ic("search")} Investigación de competencia</h3><p>La IA busca en internet a tu competencia, sus ofertas y debilidades, y te propone ángulos y mercados. Tarda entre 3 y 8 minutos.</p></div></div>
      <div class="card-body">
        <form data-form="research" data-id="${t.id}" class="stack">
          <div class="field"><label>Competidores que conoces (opcional, uno por línea: nombre o web)</label><textarea class="input" name="competitors" rows="3" placeholder="Ej.:\nhttps://competidor1.com\nCompetidor 2">${(c.competitors || []).join("\n")}</textarea><span class="hint">Si lo dejas vacío, la IA los encuentra sola.</span></div>
          <div class="row" style="gap:10px">${running ? html`<span class="pill gold live"><span class="dot"></span>Investigando… ${ago(res.created_at)}</span>` : html`<button class="btn primary" type="submit" data-busy=" Iniciando…">${ic("search")} ${shown ? "Investigar de nuevo" : "Investigar ahora"}</button>`}
            ${res && res.status === "failed" ? html`<span class="small" style="color:var(--bad)">La última investigación falló: ${res.error}</span>` : ""}</div>
        </form>
      </div>
    </div>
    ${shown ? researchView(shown) : ""}

    <div class="row" style="justify-content:space-between;align-items:flex-end;margin-top:6px"><div><h3 style="margin:0">${ic("target")} Rendimiento por mercado</h3><div class="small muted">Suma de las campañas de los últimos 30 días.</div></div>
      <button class="btn sm" data-act="strategy-run" data-id="${t.id}" data-busy=" Revisando…">${ic("refresh")} Revisar ahora</button></div>
    ${hasMarket ? html`<div class="grid g2">${marketTable("country", dims.country, r.market.result_kind)}${marketTable("age", dims.age, r.market.result_kind)}</div>${marketTable("placement", dims.placement, r.market.result_kind)}` :
      html`<div class="card"><div class="empty"><div class="e-ic">${ic("target")}</div><h3>Todavía no hay datos de mercado</h3><p>Aparecen cuando una campaña de Meta lleva unas horas publicada y activa. Pulsa «Revisar ahora» para traerlos sin esperar.</p></div></div>`}

    <form data-form="strategy" data-id="${t.id}" class="card">
      <div class="card-head"><div><h3>${ic("zap")} Qué puede hacer solo</h3><p>Tú decides hasta dónde llega. Todo queda registrado abajo y en cada campaña.</p></div></div>
      <div class="card-body stack" style="gap:16px">
        <label class="row" style="justify-content:space-between;cursor:pointer;gap:16px;flex-wrap:nowrap"><span style="flex:1"><b style="font-size:13px">Quitar países que no rinden</b><div class="small muted">Si un país ya gastó lo suficiente y no trae resultados, o cuesta más del doble que el mejor, lo saca de la campaña. Nunca deja la campaña sin países.</div></span><span class="switch"><input type="checkbox" name="auto_markets" ${c.auto_markets ? "checked" : ""}><span></span></span></label>
        <label class="row" style="justify-content:space-between;cursor:pointer;gap:16px;flex-wrap:nowrap"><span style="flex:1"><b style="font-size:13px">Remarketing automático</b><div class="small muted">A los pocos días de publicar, crea una campaña aparte solo para quien vio el 50 % de tus videos o interactuó con tu página o Instagram (y visitó la web, si hay píxel), con mensajes de cierre.</div></span><span class="switch"><input type="checkbox" name="remarketing" ${c.remarketing ? "checked" : ""}><span></span></span></label>
        <div class="grid g2">
          <div class="field"><label>Presupuesto del remarketing</label><select class="input" name="remarketing_pct">${[10, 15, 20, 30, 40, 50].map((n) => html`<option value="${n}" ${n === c.remarketing_pct ? "selected" : ""}>${n} % del presupuesto de la campaña</option>`)}</select></div>
          <div class="field"><label>Crear el remarketing después de</label><select class="input" name="remarketing_after_days">${[2, 3, 5, 7].map((n) => html`<option value="${n}" ${n === c.remarketing_after_days ? "selected" : ""}>${n} días</option>`)}</select></div>
        </div>
        <label class="row" style="justify-content:space-between;cursor:pointer;gap:16px;flex-wrap:nowrap"><span style="flex:1"><b style="font-size:13px">Presupuesto automático</b><div class="small muted">Sube un 20 % el presupuesto si el costo por resultado está dentro de tu objetivo y lo baja un 20 % si se pasa. Cambia como mucho cada 3 días y nunca supera tu tope.</div></span><span class="switch"><input type="checkbox" name="auto_budget" ${c.auto_budget ? "checked" : ""}><span></span></span></label>
        <div class="grid g2">
          <div class="field"><label>Costo objetivo por resultado</label><input class="input" name="target_cpr" type="number" min="0" step="0.01" value="${c.target_cpr || ""}" placeholder="Ej.: 0.50 por clic o 15 por contacto"><span class="hint">En la moneda de la campaña.</span></div>
          <div class="field"><label>Presupuesto diario máximo por campaña</label><input class="input" name="max_daily_budget" type="number" min="0" step="0.01" value="${c.max_daily_budget || ""}" placeholder="Ej.: 50"></div>
        </div>
        <div class="field"><label>Repetir la investigación de competencia</label><select class="input" name="auto_research_days">${[[0, "Solo cuando la pida"], [7, "Cada semana"], [14, "Cada 2 semanas"], [30, "Cada mes"]].map(([v, l]) => html`<option value="${v}" ${v === c.auto_research_days ? "selected" : ""}>${l}</option>`)}</select></div>
        <div class="row end"><button class="btn primary" type="submit" data-busy=" Guardando…">${ic("check")} Guardar</button></div>
      </div>
    </form>

    <div class="card"><div class="card-head"><div><h3>${ic("clock")} Decisiones tomadas</h3><p>Lo que el Estratega, el optimizador y el piloto hicieron solos en las campañas de este cliente.</p></div></div>
      ${decisions.length ? html`<div class="card-body stack" style="gap:12px">${decisions.map((e) => { const [l, i, tone, fmt] = EVENTS[e.kind] || [e.kind, "info", ""]; let detail = ""; try { detail = fmt ? fmt(e.data || {}) : ""; } catch {} return html`<div class="row" style="gap:12px;align-items:flex-start"><span class="pill ${tone}" style="flex:none">${ic(i)}</span><div class="grow"><b style="font-size:13px">${l}</b> · <a href="#/campanas/${e.campaign_id}" class="small" style="text-decoration:underline">${e.campaign_name}</a><div class="small muted">${detail}</div></div><span class="small muted" style="flex:none">${ago(e.created_at)}</span></div>`; })}</div>` :
        html`<div class="card-body"><p class="muted" style="margin:0">Aún no hay decisiones. Aparecerán cuando haya campañas publicadas con datos.</p></div>`}
    </div>
  </div>`;
}

async function clientCampaigns(d) {
  const camps = await GET(`/v1/campaigns?tenant_id=${d.tenant.id}`);
  return html`<div class="card" style="overflow:hidden">${camps.length ? html`
    <table class="table"><thead><tr><th>Campaña</th><th>Estado</th><th class="hide-m">Plataformas</th><th>Países</th><th>Creada</th></tr></thead><tbody>
    ${camps.map((c) => html`<tr data-href="#/campanas/${c.id}"><td class="t-main">${c.name}</td><td>${pill(c.status)}</td><td class="hide-m">${platTags(c.platforms)}</td><td>${c.countries.join(", ")}</td><td class="muted small">${ago(c.created_at)}</td></tr>`)}
    </tbody></table>` : html`<div class="empty"><div class="e-ic">${ic("mega")}</div><h3>Sin campañas</h3><p>Crea la primera para este cliente.</p><button class="btn primary" data-act="new-campaign" data-tenant="${d.tenant.id}">${ic("plus")} Nueva campaña</button></div>`}</div>`;
}

async function clientPerformance(d) {
  const r = await GET(`/v1/tenants/${d.tenant.id}/insights`);
  const rows = r.angles;
  const best = Math.max(...rows.map((a) => a.ctr), 0) || 1;
  const verdict = { winner: html`<span class="pill ok">${ic("trend")} Ganador</span>`, loser: html`<span class="pill bad">Perdedor</span>`, testing: html`<span class="pill">Probando</span>` };
  const winners = rows.filter((a) => a.verdict === "winner").length;
  return html`
    <div class="banner info" style="margin-bottom:18px">${ic("spark")}<div class="grow"><b>Así aprende la IA</b>Cada campaña nueva de este cliente evoluciona los ángulos ganadores, descarta los perdedores y prueba ideas nuevas.${r.sandbox_data ? " Estás en modo prueba: estos datos son simulados." : ""}</div></div>
    <div class="grid g4" style="margin-bottom:18px">
      ${kpi("spark", "Ángulos probados", num(rows.length), "")}
      ${kpi("trend", "Ganadores", num(winners), "se repiten y mejoran")}
      ${kpi("eye", "Impresiones", compact(rows.reduce((s, a) => s + a.impressions, 0)), "")}
      ${kpi("click", "Conversiones", num(rows.reduce((s, a) => s + a.conversions, 0)), "")}
    </div>
    <div class="card" style="overflow:hidden">
      <div class="card-head"><div><h3>Rendimiento por ángulo creativo</h3><p>Ordenado por volumen. Se necesitan al menos 1.000 impresiones para declarar un ganador.</p></div></div>
      ${rows.length ? html`<table class="table"><thead><tr><th>Ángulo</th><th>Resultado</th><th class="num">Impresiones</th><th class="num">CTR</th><th class="num hide-m">Conversiones</th></tr></thead><tbody>
        ${rows.map((a) => html`<tr style="cursor:default"><td><div class="t-main">${a.angle}</div><div class="t-sub">${a.headline}</div>
          <div class="bar" style="height:5px;margin-top:6px;max-width:220px"><span style="width:${(a.ctr / best) * 100}%;background:${a.verdict === "winner" ? "var(--ok)" : a.verdict === "loser" ? "var(--bad)" : "var(--muted)"}"></span></div></td>
          <td>${verdict[a.verdict]}</td><td class="num">${num(a.impressions)}</td><td class="num">${pct(a.clicks, a.impressions)}</td><td class="num hide-m">${num(a.conversions)}</td></tr>`)}
      </tbody></table>` : html`<div class="empty"><div class="e-ic">${ic("trend")}</div><h3>Todavía no hay datos</h3><p>Cuando las campañas de este cliente acumulen impresiones, aquí verás qué ideas funcionan y cuáles no.</p></div>`}
    </div>`;
}

// ───────────────────────── vista: piloto automático ─────────────────────────
async function viewAutopilot() {
  setPage({ title: "Piloto automático" });
  setContent(skeleton());
  const tenants = await loadTenants(true);
  const on = tenants.filter((t) => t.autopilot);
  setContent(html`
    <div class="auto-hero ${on.length ? "on" : ""}" style="margin-bottom:22px">
      <h2>${on.length ? `Trabajando para ${on.length} cliente${on.length > 1 ? "s" : ""}` : "Deja que la plataforma trabaje sola"}</h2>
      <p>Con el piloto activo, ZENTRIX crea campañas nuevas cada cierto tiempo con ángulos que todavía no ha usado, produce los videos, los publica en Meta y Google, pausa las variantes que rinden peor y retira la campaña anterior para no duplicar gasto.</p>
      <div class="flow">
        <div><b>${ic("spark")} Crea</b>La IA propone ángulos nuevos</div>
        <div><b>${ic("shield")} Revisa</b>Valida contenido y permisos</div>
        <div><b>${ic("film")} Produce</b>9:16, 1:1 y 16:9</div>
        <div><b>${ic("send")} Publica</b>Directo a tus cuentas</div>
        <div><b>${ic("trend")} Optimiza</b>Concentra en lo que funciona</div>
      </div>
    </div>
    <div class="card" style="overflow:hidden">
      <div class="card-head"><h3>Clientes</h3></div>
      ${tenants.length ? tenants.map((t) => html`
        <a class="list-item" href="#/clientes/${t.id}/piloto">
          ${avatar(t)}
          <div style="flex:1;min-width:0"><div class="row" style="gap:8px"><b>${t.name}</b>${kindPill(t.kind)}</div><div class="small muted">${t.ad_accounts ? `${t.ad_accounts} cuenta(s) conectada(s)` : "Sin cuentas conectadas"}</div></div>
          ${t.autopilot ? html`<span class="pill ok live"><span class="dot"></span>Activo</span>` : html`<span class="pill">Apagado</span>`}
          ${ic("chev")}
        </a>`) : html`<div class="empty"><div class="e-ic">${ic("zap")}</div><h3>Primero crea un cliente</h3><p>El piloto automático se configura por cliente.</p><button class="btn primary" data-act="new-client">${ic("plus")} Nuevo cliente</button></div>`}
    </div>`);
}

// ───────────────────────── vista: redes sociales ─────────────────────────
const NET_IC = { youtube: "play", instagram: "image", facebook: "users", tiktok: "music", linkedin: "brief" };
const TIMEZONES = [["America/Bogota", "Colombia / Perú / Ecuador"], ["America/Mexico_City", "México"], ["America/Lima", "Lima"], ["America/Santiago", "Chile"], ["America/Argentina/Buenos_Aires", "Argentina"], ["America/New_York", "Nueva York"], ["Europe/Madrid", "España"]];
const whenFmt = (d) => new Date(d).toLocaleString("es", { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
const POST_ST = { published: ["Publicado", "ok"], publishing: ["Publicando…", "info"], failed: ["Error", "bad"] };

async function viewSocial() {
  setPage({ title: "Redes sociales" });
  setContent(skeleton());
  const { tenants } = await GET("/v1/social");
  if (tenants.length === 1) { history.replaceState(null, "", `#/redes/${tenants[0].id}`); return viewSocialClient(tenants[0].id); }
  setContent(html`
    <div class="auto-hero" style="margin-bottom:22px">
      <h2>Tus redes, en automático</h2>
      <p>ZENTRIX publica solo los videos verticales de tus campañas en las redes de cada cliente, como máximo 2 al día, y crea videos nuevos cuando se acaban.</p>
    </div>
    <div class="card" style="overflow:hidden">
      <div class="card-head"><h3>Clientes</h3></div>
      ${tenants.length ? tenants.map((t) => html`
        <a class="list-item" href="#/redes/${t.id}">
          ${avatar(t)}
          <div style="flex:1;min-width:0"><div class="row" style="gap:8px"><b>${t.name}</b>${kindPill(t.kind)}</div><div class="small muted">${t.published} publicado(s)${t.last_published_at ? ` · último ${ago(t.last_published_at)}` : ""}</div></div>
          ${t.enabled ? html`<span class="pill ok live"><span class="dot"></span>Automático</span>` : html`<span class="pill">Apagado</span>`}
          ${ic("chev")}
        </a>`) : html`<div class="empty"><div class="e-ic">${ic("share")}</div><h3>Primero crea un cliente</h3><button class="btn primary" data-act="new-client">${ic("plus")} Nuevo cliente</button></div>`}
    </div>`);
}

async function viewSocialClient(id, quiet) {
  if (!quiet) { setPage({ title: "Redes sociales", crumbs: [["#/redes", "Redes sociales"]] }); setContent(skeleton()); }
  const d = await GET(`/v1/tenants/${id}/social`);
  const t = d.tenant, c = d.config;
  const tzName = (TIMEZONES.find(([z]) => z === c.timezone) || [c.timezone, c.timezone])[1];
  const readyNets = d.networks.filter((n) => n.ready && n.enabled);
  const published = d.posts.filter((p) => p.status === "published").length;
  const publishing = d.posts.some((p) => p.status === "publishing");
  const tags = c.hashtags || (t.kind === "b2b" ? "#iGaming #casino #casinoonline #emprendimiento" : "#casino #casinoonline");
  setPage({
    title: `Redes sociales · ${t.name}`, crumbs: [["#/redes", "Redes sociales"]],
    actions: html`<button class="btn hide-m" data-act="social-generate" data-id="${id}" data-busy=" Creando…">${ic("spark")} Crear videos nuevos</button>
      <button class="btn primary" data-act="social-publish" data-id="${id}" data-nets="${readyNets.filter((n) => n.connected).map((n) => n.id).join(",")}" data-busy=" Publicando…" ${d.queue.length && d.today < d.max_per_day && readyNets.some((n) => n.connected) ? "" : "disabled"}>${ic("send")} Publicar uno ahora</button>`,
  });
  setContent(html`
  <form data-form="social" data-id="${id}" class="stack" style="gap:18px">
    <div class="auto-hero ${c.enabled ? "on" : ""}">
      <div class="row" style="justify-content:space-between;align-items:flex-start;gap:20px">
        <div><h2>${c.enabled ? "Publicando en automático" : "Publicación automática en redes"}</h2>
        <p>${c.enabled ? `Publica ${c.slots.length === 1 ? "1 video al día" : `hasta ${c.slots.length} videos al día`} (${c.slots.join(" y ")}, hora ${tzName}) en ${readyNets.map((n) => n.name).join(", ") || "—"}. Cada video se publica una sola vez.` : "Enciéndelo y ZENTRIX publica solo los videos verticales de tus campañas en tus redes, máximo 2 al día, con su texto y hashtags."}</p></div>
        <label class="switch" title="Activar o desactivar"><input type="checkbox" name="enabled" ${c.enabled ? "checked" : ""}><span></span></label>
      </div>
      <div class="flow">
        <div><b>${ic("film")} Toma</b>Los videos 9:16 aprobados</div>
        <div><b>${ic("wand")} Escribe</b>Título, texto, enlace y hashtags</div>
        <div><b>${ic("clock")} Programa</b>Mañana y tarde</div>
        <div><b>${ic("send")} Publica</b>Directo en tus redes</div>
        <div><b>${ic("spark")} Renueva</b>Crea más cuando se acaban</div>
      </div>
    </div>

    <div class="grid g4">
      <div class="card kpi"><div class="k-label">Hoy</div><div class="k-value">${d.today} / ${d.max_per_day}</div></div>
      <div class="card kpi"><div class="k-label">Videos en cola</div><div class="k-value">${d.queue.length}${d.queue.length >= 12 ? "+" : ""}</div></div>
      <div class="card kpi"><div class="k-label">Publicados</div><div class="k-value">${published}</div></div>
      <div class="card kpi"><div class="k-label">Próxima</div><div class="k-value" style="font-size:18px">${d.queue[0]?.scheduled_for && c.enabled ? whenFmt(d.queue[0].scheduled_for) : "—"}</div></div>
    </div>

    ${d.generating ? html`<div class="banner info">${raw('<span class="spin" style="width:16px;height:16px;border:2px solid var(--info);border-right-color:transparent;border-radius:50%;animation:spin .8s linear infinite;flex:none;margin-top:2px"></span>')}<div class="grow"><b>Creando videos nuevos para redes…</b>Tarda unos 15 a 25 minutos. Esta página se actualiza sola.</div></div>`
      : !d.queue.length ? html`<div class="banner warn">${ic("film")}<div class="grow"><b>No hay videos pendientes</b>${d.generate_blocked || (c.auto_generate ? "ZENTRIX creará una tanda nueva en los próximos minutos." : "Pulsa «Crear videos nuevos» o activa «Crear videos cuando se acaben».")}</div></div>` : ""}

    <div class="grid g3">
      <div class="card span2"><div class="card-head"><div><h3>Redes</h3><p>Marca dónde publicar. Las que dicen «Próximamente» se activan cuando la red apruebe el acceso.</p></div></div>
        <div class="card-body stack" style="gap:10px">
          ${d.networks.map((n) => html`
          <label class="row" style="gap:12px;padding:10px 12px;border:1px solid var(--line);border-radius:10px;cursor:${n.ready ? "pointer" : "default"};opacity:${n.ready ? 1 : 0.6}">
            <input type="checkbox" name="networks" value="${n.id}" ${n.enabled && n.ready ? "checked" : ""} ${n.ready ? "" : "disabled"} style="accent-color:var(--gold);width:16px;height:16px">
            <span style="color:var(--gold)">${ic(NET_IC[n.id] || "share")}</span>
            <div style="flex:1;min-width:0"><b style="font-size:13px">${n.name}</b><div class="small muted">${n.ready ? (n.connected ? `Conectada con ${n.account}` : n.note) : n.note}</div></div>
            ${n.ready ? (n.connected ? html`<span class="pill ok">${ic("check")} Lista</span>` : html`<span class="pill warn">Falta conectar</span>`) : html`<span class="pill">Próximamente</span>`}
          </label>`)}
        </div>
      </div>
      <div class="card"><div class="card-head"><h3>Horario y texto</h3></div>
        <div class="card-body stack">
          <div class="field"><label>Mañana</label><input class="input" type="time" name="slot1" value="${c.slots[0] || "09:00"}"></div>
          <div class="field"><label>Tarde</label><input class="input" type="time" name="slot2" value="${c.slots[1] || ""}"><span class="hint">Déjalo vacío para publicar solo 1 al día. Máximo 2.</span></div>
          <div class="field"><label>Zona horaria</label><select class="input" name="timezone">${TIMEZONES.map(([z, l]) => html`<option value="${z}" ${z === c.timezone ? "selected" : ""}>${l}</option>`)}</select></div>
          <div class="field"><label>Hashtags</label><input class="input" name="hashtags" value="${tags}"><span class="hint">Se suman a los que propone la IA (máx. 8).</span></div>
          <label class="row" style="justify-content:space-between;cursor:pointer"><span><b style="font-size:13px">Crear videos cuando se acaben</b><div class="small muted">La IA hace una tanda de 4 videos nuevos.</div></span><span class="switch"><input type="checkbox" name="auto_generate" ${c.auto_generate ? "checked" : ""}><span></span></span></label>
        </div>
      </div>
    </div>
    <div class="row end"><button class="btn primary" type="submit" data-busy=" Guardando…">${ic("check")} Guardar</button></div>
  </form>

  <div class="card" style="overflow:hidden;margin-top:18px">
    <div class="card-head"><div><h3>${ic("clock")} Próximas publicaciones</h3><p>En este orden. Pulsa «No publicar» para saltar un video.</p></div></div>
    ${d.queue.length ? d.queue.map((q) => html`
      <div class="list-item">
        ${q.thumbnail ? html`<img src="${mediaURL(q.thumbnail)}" alt="" style="width:40px;height:70px;object-fit:cover;border-radius:8px;flex:none;background:var(--panel-3)">` : html`<div class="avatar">${ic("film")}</div>`}
        <div style="flex:1;min-width:0"><b>${q.headline || "Video"}</b><div class="small muted">${q.campaign_name}${q.duration_s ? ` · ${Math.round(q.duration_s)} s` : ""}</div></div>
        <span class="small muted hide-m">${q.scheduled_for && c.enabled ? whenFmt(q.scheduled_for) : "Sin programar"}</span>
        <a class="btn sm ghost" href="${mediaURL(q.video)}" target="_blank" rel="noopener" title="Ver video">${ic("play")}</a>
        <button class="btn sm ghost danger" data-act="social-skip" data-id="${id}" data-crid="${q.creative_id}" data-busy=" …">No publicar</button>
      </div>`) : html`<div class="empty" style="padding:32px"><p>No hay videos en cola.</p></div>`}
  </div>

  <div class="card" style="overflow:hidden;margin-top:18px">
    <div class="card-head"><h3>${ic("send")} Historial</h3></div>
    ${d.posts.length ? d.posts.map((p) => { const [l, k] = POST_ST[p.status] || [p.status, ""]; return html`
      <div class="list-item">
        ${p.thumbnail ? html`<img src="${mediaURL(p.thumbnail)}" alt="" style="width:40px;height:70px;object-fit:cover;border-radius:8px;flex:none;background:var(--panel-3)">` : html`<div class="avatar">${ic(NET_IC[p.network] || "share")}</div>`}
        <div style="flex:1;min-width:0"><b>${p.title}</b>
          <div class="small muted">${(d.networks.find((n) => n.id === p.network) || {}).name || p.network} · ${whenFmt(p.published_at || p.created_at)}${p.slot.startsWith("manual") ? " · a mano" : ""}</div>
          ${p.error ? html`<div class="small" style="color:var(--bad);margin-top:2px">${p.error}</div>` : ""}</div>
        <span class="pill ${k} ${p.status === "publishing" ? "live" : ""}"><span class="dot"></span>${l}</span>
        ${p.url ? html`<a class="btn sm ghost" href="${p.url}" target="_blank" rel="noopener">${ic("ext")} Ver</a>` : ""}
      </div>`; }) : html`<div class="empty" style="padding:32px"><p>Todavía no se ha publicado nada.</p></div>`}
  </div>`);
  if (publishing || d.generating) poll(() => { if (location.hash === `#/redes/${id}`) viewSocialClient(id, true); }, 15000);
}

// ───────────────────────── vista: ajustes ─────────────────────────
async function viewSettings() {
  setPage({ title: "Ajustes" });
  setContent(skeleton());
  const [s, integ] = await Promise.all([GET("/v1/settings"), GET("/v1/integrations")]);
  const k = s.anthropic_api_key;
  const theme = store.get("zx-theme") || "auto";
  setContent(html`
  <div class="grid g3" style="grid-auto-flow:dense">
    <div class="card span2">
      <div class="card-head"><div class="platform"><div class="logo" style="background:linear-gradient(135deg,#d97757,#c15f3c)">${ic("spark")}</div><div><h3>Inteligencia artificial · Claude</h3><p>Escribe los guiones, los textos y corrige lo que no pasa la revisión.</p></div></div><div class="spacer"></div>${k.configured ? html`<span class="pill ok">${ic("check")} Conectada</span>` : html`<span class="pill warn">No conectada</span>`}</div>
      <div class="card-body stack">
        ${k.configured ? html`
          <div class="row" style="justify-content:space-between;padding:12px 14px;border-radius:10px;background:var(--panel-2);border:1px solid var(--line)">
            <div><div class="mono">${k.hint}</div><div class="small muted">Actualizada ${ago(k.updated_at)}</div></div>
            <div class="row"><button class="btn sm" data-act="verify-key" data-busy=" Probando…">${ic("check")} Probar</button><button class="btn sm ghost danger" data-act="rm-key">${ic("trash")} Quitar</button></div>
          </div>` : html`<div class="banner info">${ic("info")}<div class="grow">Sin clave, los guiones se generan con plantillas básicas. Para creativos de verdad, crea una clave en <a href="https://platform.claude.com/settings/keys" target="_blank" rel="noopener noreferrer" style="text-decoration:underline">platform.claude.com → API Keys</a> (necesita saldo en Billing).</div></div>`}
        <form class="stack" data-form="claude-key">
          <div class="field"><label>${k.configured ? "Reemplazar clave" : "Clave de API"}</label>
            <div class="input-group"><input class="input" name="key" type="password" autocomplete="off" placeholder="sk-ant-api03-…" required><button class="btn primary" type="submit" data-busy=" Verificando…">${ic("key")} Guardar</button></div>
            <span class="hint">Se verifica antes de guardarse y queda cifrada en la base de datos. Empieza por <span class="mono">sk-ant-api03-</span>.</span>
          </div>
        </form>
      </div>
    </div>
    <div class="card span2">
      <div class="card-head"><div class="platform"><div class="logo" style="background:linear-gradient(135deg,#22c55e,#0ea5e9)">${ic("send")}</div><div><h3>Modo de publicación</h3><p>Dónde se publican las campañas nuevas.</p></div></div><div class="spacer"></div>${s.ads_mode === "live" ? html`<span class="pill ok live"><span class="dot"></span>Real</span>` : html`<span class="pill info">Prueba</span>`}</div>
      <div class="card-body">
        <div class="choice-grid">
          <label class="choice ${s.ads_mode === "live" ? "on" : ""}"><input type="radio" name="ads_mode" value="live" data-change="ads-mode" ${s.ads_mode === "live" ? "checked" : ""}><div class="ic">${ic("send")}</div><div><b>Real</b><span>Publica de verdad en las cuentas de Meta y Google que conectes. Los anuncios activos consumen presupuesto.</span></div></label>
          <label class="choice ${s.ads_mode === "sandbox" ? "on" : ""}"><input type="radio" name="ads_mode" value="sandbox" data-change="ads-mode" ${s.ads_mode === "sandbox" ? "checked" : ""}><div class="ic">${ic("shield")}</div><div><b>Prueba</b><span>Simula la publicación con métricas ficticias. No toca ninguna cuenta ni gasta dinero.</span></div></label>
        </div>
      </div>
    </div>
    ${integrationsCard(integ)}
    <div class="stack">
      <div class="card card-pad stack">
        <div class="label">Apariencia</div>
        <div class="seg">${[["auto", "Automático"], ["dark", "Oscuro"], ["light", "Claro"]].map(([v, l]) => html`<button class="${theme === v ? "on" : ""}" data-act="set-theme" data-v="${v}">${l}</button>`)}</div>
      </div>
      <div class="card card-pad stack">
        <div class="label">Sesión</div>
        <p class="small muted" style="margin:0">Tu clave de acceso se guarda solo en este navegador.</p>
        <button class="btn" data-act="logout">${ic("logout")} Cerrar sesión</button>
      </div>
    </div>
  </div>`);
}

// ───────────────────────── vista: guía ─────────────────────────
const GUIDE = [
  ["g-login", "Entra al panel", "Abre la dirección del panel y escribe tu clave de acceso. Queda guardada en tu navegador para la próxima vez.", null],
  ["g-dashboard", "Sigue los «Primeros pasos»", "En Resumen verás una lista con lo que falta. Cada paso tiene un botón que te lleva directo. Cuando están todos en verde, ya está todo listo.", "#/"],
  ["g-settings", "Conecta la inteligencia artificial", "En Ajustes pega tu clave de Claude (empieza por sk-ant-api03-). El panel la prueba antes de guardarla. Aquí también eliges el modo Real o Prueba.", "#/ajustes"],
  ["g-client", "Crea un cliente", "Pulsa «Nuevo cliente», escribe el nombre y elige el tipo: B2B si vendes herramientas a casinos, o Casino si busca jugadores.", "#/clientes"],
  ["g-brand", "Sube la marca", "Logo, colores, fondos (fotos o videos) y música. Todo eso se usa para fabricar los videos. Arrastra los archivos y listo.", null],
  ["g-connect", "Conecta Facebook y Google", "En la pestaña Cuentas pulsa «Conectar con Facebook» o «Conectar con Google», inicia sesión y elige la cuenta. Sin copiar códigos.", null],
  ["g-select", "Elige la cuenta y la página", "Al volver de Facebook o Google te mostramos tus cuentas publicitarias y páginas. Marca la que quieras usar y pulsa «Usar esta cuenta».", null],
  ["g-new", "Crea una campaña", "«Nueva campaña»: escribe en tus palabras qué quieres anunciar, los países, la web de destino y el presupuesto. Elige el modo y pulsa «Crear».", null],
  ["g-campaign", "Mira los videos y publica", "En unos minutos aparecen las variantes con sus videos en 3 formatos. Míralos, apruébalos y se publican. Puedes pausar o activar cuando quieras.", "#/campanas"],
  ["g-autopilot", "Activa el piloto automático", "En la pestaña Piloto automático del cliente, enciende el interruptor, escribe el brief y guarda. Desde ahí la plataforma trabaja sola.", "#/piloto"],
];

async function viewGuide() {
  setPage({ title: "Guía de uso" });
  const step = (g, i) => html`
    <div class="guide-step" id="paso-${i + 1}">
      <div class="guide-text">
        <div class="guide-n">${i + 1}</div>
        <h3>${g[1]}</h3>
        <p>${g[2]}</p>
        ${g[3] ? html`<a class="btn sm" href="${g[3]}">Ir ahí ${ic("right")}</a>` : ""}
      </div>
      <button class="guide-img" data-act="zoom" data-src="/app/guide/${g[0]}.jpg" aria-label="Ampliar captura"><img src="/app/guide/${g[0]}.jpg" alt="${g[1]}" loading="lazy"></button>
    </div>`;
  const li = (items) => html`<ul class="check-list">${items.map((x) => html`<li>${ic("check")}<span>${x}</span></li>`)}</ul>`;
  setContent(html`
    <div class="guide-hero">
      <div>
        <div class="pill gold" style="margin-bottom:12px">${ic("book")} Guía rápida</div>
        <h2>Tu primera campaña en 10 pasos</h2>
        <p>No necesitas saber de publicidad ni de programación. Sigue los pasos en orden: cada uno tiene una captura de cómo se ve.</p>
      </div>
      <div class="guide-toc">${GUIDE.map((g, i) => html`<a href="#/guia" data-act="goto" data-id="paso-${i + 1}"><span>${i + 1}</span>${g[1]}</a>`)}</div>
    </div>

    <div class="guide-steps">${GUIDE.map(step)}</div>

    <div class="grid g2" style="margin-top:28px">
      <div class="card card-pad stack"><h3 style="margin:0">${ic("check")} Lo que necesitas tener</h3>
        <div class="label">Para Facebook / Instagram</div>
        ${li(["Una cuenta de Facebook con acceso al Business Manager del cliente", "Una cuenta publicitaria con método de pago", "Una página de Facebook de la marca"])}
        <div class="label">Para Google / YouTube</div>
        ${li(["Una cuenta de Google Ads con facturación activa"])}
        <div class="label">Para la inteligencia artificial</div>
        ${li(["Una clave de API de Claude con saldo (platform.claude.com)"])}
        <div class="label">Solo si el cliente es un casino (B2C)</div>
        ${li(["Licencia de juego vigente en cada país", "Autorización de Meta y certificación de Google para anuncios de juego"])}
      </div>
      <div class="card card-pad stack"><h3 style="margin:0">${ic("help")} Preguntas frecuentes</h3>
        ${[
          ["¿Cuánto tarda una campaña?", "Entre 2 y 5 minutos desde que la creas hasta tener los videos."],
          ["¿Gasta dinero sola?", "Solo si eliges «Automático» o activas los anuncios. «Revisar antes» y «Publicar en pausa» no gastan nada."],
          ["¿Qué es el modo Prueba?", "Simula todo sin tocar Facebook ni Google. Sirve para practicar. Se cambia en Ajustes."],
          ["¿Mejora con el tiempo?", "Sí. Cada campaña mide qué ideas consiguen más clics y resultados. Las siguientes evolucionan las ganadoras y descartan las perdedoras. Lo ves en Clientes → Rendimiento."],
          ["¿Cómo consigo registros o depósitos y no solo clics?", "Instala el píxel de Meta en tu web, elígelo en Clientes → Cuentas y crea la campaña con el resultado «Registros», «Contactos» o «Compras»."],
          ["¿Qué hace el piloto automático?", "Cada cierto tiempo crea una campaña nueva con ideas distintas, la publica, apaga las variantes que no funcionan y retira la anterior."],
          ["Mi campaña dice «Bloqueada»", "Si el cliente es Casino, falta una licencia o un permiso del país. Si en realidad vendes herramientas, cambia el cliente a tipo B2B en Marca."],
        ].map(([q, a]) => html`<details class="faq"><summary>${q}</summary><p>${a}</p></details>`)}
      </div>
    </div>

    <div class="card" style="margin-top:28px" id="integraciones">
      <div class="card-head"><div><h3>Para el administrador: activar los botones «Conectar con…» (una sola vez)</h3><p>Se hace una vez para toda la plataforma. Después cualquier cliente conecta sus cuentas con un clic.</p></div></div>
      <div class="card-body grid g2">
        <div class="stack">
          <div class="row"><div class="logo meta" style="width:30px;height:30px;border-radius:8px;display:grid;place-items:center;color:#fff">${ic("meta")}</div><b>App de Meta</b></div>
          <ol class="num-list">
            <li>Entra a <b>developers.facebook.com</b> → <b>Mis apps</b> → <b>Crear app</b> → tipo <b>Empresa</b>.</li>
            <li>Agrega los productos <b>Inicio de sesión con Facebook para empresas</b> y <b>Marketing API</b>.</li>
            <li>En la configuración del inicio de sesión, pega la <b>URL de redirección</b> que ves en Ajustes → Integraciones.</li>
            <li>En <b>Configuración → Básica</b> copia el <b>App ID</b> y el <b>App Secret</b> y pégalos en Ajustes.</li>
            <li>Para conectar cuentas de otras empresas, solicita en <b>Revisión de la app</b> el acceso avanzado a <span class="mono">ads_management</span> y <span class="mono">pages_show_list</span>.</li>
          </ol>
        </div>
        <div class="stack">
          <div class="row"><div class="logo google" style="width:30px;height:30px;border-radius:8px;display:grid;place-items:center">${googleG}</div><b>Google</b></div>
          <ol class="num-list">
            <li>Entra a <b>console.cloud.google.com</b> y crea un proyecto.</li>
            <li>En <b>APIs y servicios</b> habilita <b>Google Ads API</b> y <b>YouTube Data API v3</b>.</li>
            <li>Configura la <b>Pantalla de consentimiento</b> (tipo Externo) y publícala.</li>
            <li>En <b>Credenciales → Crear → ID de cliente de OAuth → Aplicación web</b>, pega la <b>URL de redirección</b> de Ajustes. Copia el Client ID y el Client secret.</li>
            <li>En Google Cloud, en tu proyecto: <b>APIs y servicios → Google Ads API → Niveles de acceso</b>. Con el nivel <b>Explorador</b> ya puedes publicar; para más volumen solicita el <b>Básico</b>. (Google retiró el developer token en 2026: ya no hace falta).</li>
          </ol>
        </div>
      </div>
      <div class="card-body" style="padding-top:0">
        <div class="banner info">${ic("info")}<div class="grow"><b>Importante: dominio con HTTPS</b>Meta y Google solo permiten estos botones si el panel se abre con un dominio seguro (por ejemplo <span class="mono">https://zentrix.tudominio.com</span>), no con una IP. Apunta un subdominio a tu servidor y configura HTTPS; mientras tanto puedes conectar las cuentas en modo manual.</div></div>
      </div>
    </div>`);
  const id = (location.hash.split("#")[2] || "");
  if (id) setTimeout(() => document.getElementById(id)?.scrollIntoView({ behavior: "smooth" }), 50);
}

// ───────────────────────── overlays ─────────────────────────
function openOverlay(content, center) {
  closeOverlay();
  const el = document.createElement("div");
  el.className = "overlay" + (center ? " center" : "");
  el.id = "overlay";
  el.innerHTML = out(content);
  el.addEventListener("mousedown", (e) => { if (e.target === el) closeOverlay(); });
  document.body.appendChild(el);
  document.body.style.overflow = "hidden";
  setTimeout(() => $("input:not([type=hidden]),textarea,select", el)?.focus(), 60);
  return el;
}
function closeOverlay() { $("#overlay")?.remove(); document.body.style.overflow = ""; }
document.addEventListener("keydown", (e) => { if (e.key === "Escape") closeOverlay(); });

function confirmBox(title, msg, okLabel = "Confirmar", danger = true) {
  return new Promise((resolve) => {
    const el = openOverlay(html`<div class="modal"><div class="d-head"><div><h2>${title}</h2></div></div><div class="d-body"><p style="margin:0;color:var(--text-2)">${msg}</p></div>
      <div class="d-foot"><button class="btn" data-x="0">Cancelar</button><button class="btn ${danger ? "danger" : "primary"}" data-x="1">${okLabel}</button></div></div>`, true);
    el.addEventListener("click", (e) => { const b = e.target.closest("[data-x]"); if (b) { closeOverlay(); resolve(b.dataset.x === "1"); } });
  });
}

function openNewClient() {
  openOverlay(html`<form class="modal" data-form="new-client">
    <div class="d-head"><div><h2>Nuevo cliente</h2><p>Podrás completar la marca y las cuentas después.</p></div><div class="spacer"></div><button type="button" class="btn ghost icon" data-act="close">${ic("x")}</button></div>
    <div class="d-body">
      <div class="field"><label>Nombre</label><input class="input" name="name" placeholder="Ej.: Royal Casino, CasinoTech Solutions" required></div>
      <div class="field"><label>Tipo</label>${kindChoice("kind", "b2b")}</div>
    </div>
    <div class="d-foot"><button type="button" class="btn" data-act="close">Cancelar</button><button class="btn primary" type="submit" data-busy=" Creando…">Crear cliente</button></div>
  </form>`, true);
}

async function openNewCampaign(tenantId) {
  const tenants = await loadTenants(true);
  if (!tenants.length) {
    toast("Primero crea un cliente", "info");
    location.hash = "#/clientes?nuevo";
    return;
  }
  const sel = tenantId || S.lastTenant || tenants[0].id;
  openOverlay(html`<form class="drawer" data-form="new-campaign">
    <div class="d-head"><div><h2>Nueva campaña</h2><p>Escribe qué quieres comunicar; la IA hace guiones, videos y textos.</p></div><div class="spacer"></div><button type="button" class="btn ghost icon" data-act="close">${ic("x")}</button></div>
    <div class="d-body">
      <div class="grid g2">
        <div class="field"><label>Cliente</label><select class="input" name="tenant_id" required>${tenants.map((t) => html`<option value="${t.id}" ${t.id === sel ? "selected" : ""}>${t.name}${t.kind === "b2b" ? " · B2B" : ""}</option>`)}</select></div>
        <div class="field"><label>Nombre de la campaña</label><input class="input" name="name" placeholder="Ej.: Lanzamiento diciembre" required></div>
      </div>
      <div class="field"><label>Brief</label><textarea class="input" name="brief" rows="5" required placeholder="Qué vendes, a quién, qué lo hace especial y qué quieres lograr (registros, demos, visitas…)."></textarea><span class="hint">Cuanto más concreto, mejores guiones.</span></div>
      <div class="field"><label>¿Cómo se hacen los videos?</label><div data-vsrc><div class="skeleton" style="height:84px"></div></div></div>
      <div class="field"><label>¿Qué resultado quieres?</label>${goalSelect("clicks")}<span class="hint" data-goal-hint>${GOALS.clicks[1]}</span></div>
      <div class="field"><label>Países</label>${chips("countries", ["MX"])}</div>
      <div class="field"><label>URL de destino</label><input class="input" name="landing_url" type="url" placeholder="https://…" required></div>
      <div class="grid g2">
        <div class="field"><label>Presupuesto diario</label><div class="input-group"><input class="input" name="daily_budget" type="number" min="1" step="0.01" value="20" required><select class="input" name="currency" style="max-width:96px">${CURRENCIES.map((c) => html`<option>${c}</option>`)}</select></div></div>
        <div class="field"><label>Idioma</label><select class="input" name="language">${Object.entries(LANGS).map(([k, l]) => html`<option value="${k}">${l}</option>`)}</select></div>
      </div>
      <div class="grid g2">
        <div class="field"><label>Plataformas</label><div class="row" style="height:40px">${["meta", "google"].map((p) => html`<label class="row" style="gap:8px;cursor:pointer"><input type="checkbox" name="platforms" value="${p}" checked style="accent-color:var(--gold);width:16px;height:16px">${p === "meta" ? "Meta" : "Google"}</label>`)}</div></div>
        <div class="field" data-variants-field><label>Variantes: <b data-out="variants">3</b></label><input type="range" name="variants" min="1" max="6" value="3" data-range="variants"></div>
      </div>
      <div data-acct-pick></div>
      <div class="field"><label>Antes de publicar</label>
        <div class="stack" style="gap:10px">
          <label class="choice on"><input type="radio" name="mode" value="review" checked><div class="ic">${ic("eye")}</div><div><b>Revisar antes de publicar</b><span>Te avisa cuando los videos estén listos y publicas con un clic.</span></div></label>
          <label class="choice"><input type="radio" name="mode" value="paused"><div class="ic">${ic("pause")}</div><div><b>Publicar en pausa</b><span>Crea todo en Meta y Google, pero no gasta hasta que lo actives.</span></div></label>
          <label class="choice"><input type="radio" name="mode" value="auto"><div class="ic">${ic("zap")}</div><div><b>Automático</b><span>Publica y activa los anuncios en cuanto estén listos. Empieza a invertir.</span></div></label>
        </div>
      </div>
    </div>
    <div class="d-foot"><button type="button" class="btn" data-act="close">Cancelar</button><button class="btn primary" type="submit" data-busy=" Creando…">${ic("spark")} Crear campaña</button></div>
  </form>`);
  renderVideoSource($("form[data-form=new-campaign]"), sel);
  renderAccountPick($("form[data-form=new-campaign]"), sel);
}

// Selector de cuenta por plataforma (solo si el cliente tiene más de una).
async function renderAccountPick(form, tenantId) {
  const box = form && $("[data-acct-pick]", form);
  if (!box) return;
  let d = { ad_accounts: [] };
  try { d = await GET(`/v1/tenants/${tenantId}`); } catch {}
  if (!box.isConnected) return;
  const fields = ["meta", "google"].map((p) => {
    const list = d.ad_accounts.filter((a) => a.platform === p);
    if (list.length < 2) return "";
    return html`<div class="field"><label>Cuenta de ${p === "meta" ? "Meta" : "Google Ads"}</label><select class="input" name="acct_${p}">${list.map((a) => html`<option value="${a.id}" ${a.is_default ? "selected" : ""} ${["disabled", "closed", "payment"].includes(a.health) ? "disabled" : ""}>${acctName(a)} · ${(HEALTH[a.health] || HEALTH.unknown)[0]}${a.is_default ? " · principal" : ""}</option>`)}</select></div>`;
  }).filter(Boolean);
  box.innerHTML = out(fields.length ? html`<div class="grid g2">${fields}</div>` : "");
}

// ───────────────────────── origen de los videos ─────────────────────────
async function renderVideoSource(form, tenantId) {
  const box = form && $("[data-vsrc]", form);
  if (!box) return;
  let lib = { assets: [] };
  try { lib = await GET(`/v1/tenants/${tenantId}/library`); } catch {}
  if (!box.isConnected) return;
  const ready = lib.assets.filter((a) => a.status === "ready");
  const clips = ready.reduce((n, a) => n + a.clips.filter((c) => c.enabled).length, 0);
  const has = ready.length > 0;
  const def = has ? "mix" : "ai";
  const choice = (v, icon, title, sub, disabled) => html`<label class="choice ${v === def ? "on" : ""} ${disabled ? "disabled" : ""}"><input type="radio" name="video_mode" value="${v}" ${v === def ? "checked" : ""} ${disabled ? "disabled" : ""}><div class="ic">${ic(icon)}</div><div><b>${title}</b><span>${sub}</span></div></label>`;
  box.innerHTML = out(html`
    <div class="choice-grid three">
      ${choice("ai", "spark", "La IA crea el video", "Guion, clips de stock, texto animado y voz.", false)}
      ${choice("mix", "film", "Combinado", has ? `La IA arma los anuncios con tus ${clips} clips.` : "Sube videos a tu Biblioteca para usarlo.", !has)}
      ${choice("own", "play", "Mis videos tal cual", has ? "Publica tus videos; la IA solo escribe los textos." : "Sube videos a tu Biblioteca para usarlo.", !has)}
    </div>
    ${has ? "" : html`<div class="hint" style="margin-top:8px">${ic("info")} Sube tus videos en <a href="#/clientes/${tenantId}/biblioteca" style="text-decoration:underline">Clientes → Biblioteca de video</a>.</div>`}
    <div data-own-picker hidden style="margin-top:12px">
      <div class="label" style="margin-bottom:8px">Elige los videos (uno por anuncio)</div>
      <div class="own-grid">${ready.map((a) => html`<label class="own-pick"><input type="checkbox" name="own_assets" value="${a.id}"><img src="${mediaURL(a.thumbnail)}" alt=""><div><b>${a.filename}</b><span>${mmss(a.duration_s)} · ${a.width}×${a.height}</span></div></label>`)}</div>
    </div>`);
  syncVideoMode(form);
}

function syncVideoMode(form) {
  const m = $("input[name=video_mode]:checked", form)?.value || "ai";
  const picker = $("[data-own-picker]", form);
  if (picker) picker.hidden = m !== "own";
  const vf = $("[data-variants-field]", form);
  if (vf) vf.style.visibility = m === "own" ? "hidden" : "";
}

// ───────────────────────── biblioteca de video ─────────────────────────
async function clientLibrary(d) {
  const t = d.tenant;
  const lib = await GET(`/v1/tenants/${t.id}/library`);
  const assets = lib.assets;
  if (assets.some((a) => a.status === "processing")) {
    poll(async () => {
      if (!location.hash.includes("/biblioteca")) return stopPoll();
      if ($("#overlay") || $(".upload-row")) return; // no interrumpir subidas ni previsualizaciones
      const y = window.scrollY; await route(); window.scrollTo(0, y);
    }, 5000);
  }
  const statusPill = (a) => a.status === "ready" ? html`<span class="pill ok">${ic("check")} Lista · ${a.clips.length} ${a.clips.length === 1 ? "clip" : "clips"}</span>`
    : a.status === "failed" ? html`<span class="pill bad">${ic("alert")} Error</span>`
    : html`<span class="pill info live"><span class="dot"></span>Analizando…</span>`;
  return html`
    <div class="banner info" style="margin-bottom:18px">${ic("film")}<div class="grow"><b>Tu material, tu calidad</b>Sube tus videos de alta gama. La plataforma los corta en clips, la IA mira cada uno y los etiqueta. Luego, al crear una campaña, eliges: <strong>la IA crea el video</strong>, <strong>combinado</strong> (la IA arma los anuncios con tus clips) o <strong>tus videos tal cual</strong>.</div></div>
    <label class="drop lib-drop" data-drop="library">
      <div class="prev">${ic("upload")}</div>
      <div style="flex:1"><b>Sube tus videos</b><div class="small muted">Arrástralos aquí o haz clic. MP4, MOV, M4V, WEBM o MKV · hasta 4 GB cada uno · puedes subir varios a la vez.</div></div>
      <div class="small muted hide-m">Espacio libre en el servidor: <b>${gb(lib.free_bytes)}</b></div>
      <input type="file" accept="video/*,.mkv" multiple hidden data-library-upload data-id="${t.id}">
    </label>
    <div data-uploads class="stack" style="gap:8px;margin:12px 0"></div>
    ${assets.length ? html`<div class="stack" style="gap:16px">${assets.map((a) => html`
      <div class="card lib-asset">
        <div class="lib-head">
          <button class="lib-thumb" data-act="play-asset" data-src="${mediaURL(a.path)}" ${a.status === "ready" ? "" : "disabled"} title="Ver video">${a.thumbnail ? html`<img src="${mediaURL(a.thumbnail)}" alt="">` : ic("film")}<span class="lib-play">${ic("play")}</span></button>
          <div style="flex:1;min-width:0">
            <div class="row" style="gap:8px"><b style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${a.filename}</b>${statusPill(a)}</div>
            <div class="small muted">${a.duration_s ? `${mmss(a.duration_s)} · ${a.width}×${a.height} · ` : ""}${mb(a.size_bytes)} · subido ${ago(a.created_at)}</div>
            ${a.summary && a.summary !== a.filename ? html`<div class="small" style="margin-top:4px;color:var(--text-2)">${a.summary}</div>` : ""}
            ${a.status === "failed" ? html`<div class="small" style="color:var(--bad);margin-top:4px">${a.error}</div>` : ""}
          </div>
          <button class="btn ghost sm icon danger" data-act="rm-asset" data-id="${t.id}" data-aid="${a.id}" data-name="${a.filename}" title="Eliminar">${ic("trash")}</button>
        </div>
        ${a.clips.length ? html`<div class="clip-grid">${a.clips.map((c) => html`
          <div class="clip ${c.enabled ? "" : "off"}">
            <button class="clip-thumb" data-act="play-asset" data-src="${mediaURL(a.path, `#t=${c.start_s.toFixed(2)},${(c.start_s + c.duration_s).toFixed(2)}`)}" title="Ver clip"><img src="${mediaURL(c.thumbnail)}" alt="" loading="lazy"><span class="clip-time">${mmss(c.start_s)} · ${c.duration_s.toFixed(1)}s</span></button>
            <div class="clip-body">
              <div class="small">${c.description || html`<span class="muted">Sin descripción (conecta Claude en Ajustes)</span>`}</div>
              ${c.tags && c.tags.length ? html`<div class="clip-tags">${c.tags.map((x) => html`<span>${x}</span>`)}</div>` : ""}
              <label class="row small" style="gap:8px;cursor:pointer;margin-top:auto"><span class="switch sm"><input type="checkbox" data-clip-toggle data-id="${t.id}" data-cid="${c.id}" ${c.enabled ? "checked" : ""}><span></span></span>${c.enabled ? "Se usa en anuncios" : "No usar"}</label>
            </div>
          </div>`)}</div>` : ""}
      </div>`)}</div>`
    : html`<div class="card"><div class="empty"><div class="e-ic">${ic("film")}</div><h3>Tu biblioteca está vacía</h3><p>Sube tus mejores videos: tomas del producto, del casino, del equipo, testimonios… Cuantos más subas, más variados serán los anuncios.</p></div></div>`}`;
}

function uploadWithProgress(url, file, onProgress) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", url);
    xhr.setRequestHeader("X-API-Key", S.key);
    xhr.upload.onprogress = (e) => e.lengthComputable && onProgress(e.loaded / e.total);
    xhr.onload = () => {
      let data = null;
      try { data = JSON.parse(xhr.responseText); } catch {}
      if (xhr.status >= 200 && xhr.status < 300) resolve(data);
      else reject(new Error((data && data.error) || `Error ${xhr.status}`));
    };
    xhr.onerror = () => reject(new Error("Se cortó la conexión durante la subida"));
    const body = new FormData();
    body.append("file", file);
    xhr.send(body);
  });
}

async function uploadLibraryFiles(input) {
  const files = [...input.files];
  const box = $("[data-uploads]");
  if (!files.length || !box) return;
  for (const file of files) {
    const row = document.createElement("div");
    row.className = "upload-row";
    row.innerHTML = out(html`<div class="row" style="justify-content:space-between"><b class="small">${file.name}</b><span class="small muted" data-p>0 %</span></div><div class="progress"><span style="width:0%"></span></div>`);
    box.appendChild(row);
    try {
      await uploadWithProgress(`/v1/tenants/${input.dataset.id}/library`, file, (p) => {
        $("[data-p]", row).textContent = `${Math.round(p * 100)} % de ${mb(file.size)}`;
        $(".progress span", row).style.width = `${p * 100}%`;
      });
      $("[data-p]", row).textContent = "Subido. Analizando…";
    } catch (err) {
      $("[data-p]", row).textContent = err.message;
      row.classList.add("failed");
      toast(`${file.name}: ${err.message}`, "bad");
    }
  }
  toast(files.length > 1 ? "Videos subidos. La IA los está analizando." : "Video subido. La IA lo está analizando.");
  setTimeout(() => route(), 800);
}

// ───────────────────────── conexión con un clic ─────────────────────────
async function openPending(pid, d) {
  let p;
  try { p = await GET(`/v1/oauth/pending/${pid}`); } catch (e) { return toast(e.message, "bad"); }
  const isMeta = p.platform === "meta";
  const b2b = d.tenant.kind === "b2b";
  const opt = (name, o, i, sub) => html`<label class="opt ${i === 0 ? "on" : ""}"><input type="radio" name="${name}" value="${o.id}" ${i === 0 ? "checked" : ""}><span class="opt-dot"></span><div><b>${o.name || o.id}</b><div class="small muted">${sub}</div></div></label>`;
  openOverlay(html`<form class="modal" style="width:min(560px,100%)" data-form="oauth-select" data-pid="${pid}" data-platform="${p.platform}">
    <div class="d-head"><div class="platform"><div class="logo ${p.platform}">${isMeta ? ic("meta") : googleG}</div><div><h2>¡Conectado con ${isMeta ? "Facebook" : "Google"}!</h2><p>Último paso: elige qué usar para ${d.tenant.name}.</p></div></div></div>
    <div class="d-body">
      <div class="field"><label>Cuenta publicitaria</label><div class="opt-list">${p.accounts.map((a, i) => opt("account_id", a, i, html`${a.id}${a.currency ? ` · ${a.currency}` : ""}${a.extra === "manager" ? " · cuenta de administrador (MCC)" : ""}`))}</div></div>
      ${isMeta ? html`<div class="field"><label>Página de Facebook que firmará los anuncios</label>${p.pages && p.pages.length ? html`<div class="opt-list">${p.pages.map((pg, i) => opt("page_id", pg, i, pg.extra ? "Con Instagram conectado" : "Sin Instagram"))}</div>` : html`<div class="banner warn">${ic("alert")}<div class="grow">No encontramos páginas. Crea una página de Facebook para la marca y vuelve a conectar.</div></div>`}</div>`
        : html`<div class="field"><label>Nombre comercial en los anuncios</label><input class="input" name="business_name" maxlength="25" value="${(d.tenant.brand && d.tenant.brand.name) || d.tenant.name}"></div>`}
      ${b2b ? "" : html`<div class="field"><label>Países donde la cuenta tiene permiso para anuncios de casino</label>${chips("certified_countries", [])}<span class="hint">${isMeta ? "Donde Meta te dio la autorización escrita para juego." : "Donde Google te dio la certificación de juegos de azar."}</span></div>`}
    </div>
    <div class="d-foot"><button type="button" class="btn" data-act="close">Cancelar</button><button class="btn primary" type="submit" data-busy=" Guardando…">${ic("check")} Usar esta cuenta</button></div>
  </form>`, true);
}

function integrationsCard(integ) {
  const warn = !integ.https || integ.ip_host;
  const uri = (u) => html`<div class="copy-row"><span class="mono">${u}</span><button type="button" class="btn sm" data-act="copy" data-v="${u}">Copiar</button></div>`;
  return html`<form class="card span2" data-form="integrations">
    <div class="card-head"><div class="platform"><div class="logo" style="background:linear-gradient(135deg,#6366f1,#a855f7)">${ic("link")}</div><div><h3>Integraciones · se configuran una sola vez</h3><p>Activan los botones "Conectar con Facebook" y "Conectar con Google" para todos tus clientes.</p></div></div></div>
    <div class="card-body stack">
      ${warn ? html`<div class="banner warn">${ic("alert")}<div class="grow"><b>Necesitas un dominio con HTTPS</b>Meta y Google solo aceptan los botones de conexión en direcciones tipo <span class="mono">https://zentrix.tudominio.com</span>. Ahora entras por <span class="mono">${integ.public_url}</span>. Mientras tanto, conecta las cuentas en modo manual. <a href="#/guia" style="text-decoration:underline">Ver la guía</a></div></div>` : ""}
      <div class="grid g2">
        <div class="stack">
          <div class="row"><div class="logo meta" style="width:28px;height:28px;border-radius:8px;display:grid;place-items:center;color:#fff">${ic("meta")}</div><b>App de Meta</b>${integ.meta.ready ? html`<span class="pill ok">${ic("check")} Lista</span>` : ""}</div>
          <div class="field"><label>App ID</label><input class="input" name="meta_app_id" value="${integ.meta.app_id}" placeholder="1234567890"></div>
          <div class="field"><label>App Secret</label><input class="input" name="meta_app_secret" type="password" autocomplete="off" placeholder="${integ.meta.app_secret ? integ.meta.app_secret + " (guardado)" : ""}"></div>
          <div class="field"><label>URL de redirección <span class="muted">(pégala en tu app de Meta)</span></label>${uri(integ.meta.redirect_uri)}</div>
        </div>
        <div class="stack">
          <div class="row"><div class="logo google" style="width:28px;height:28px;border-radius:8px;display:grid;place-items:center">${googleG}</div><b>Google</b>${integ.google.ready ? html`<span class="pill ok">${ic("check")} Listo</span>` : ""}</div>
          <div class="field"><label>Client ID</label><input class="input" name="google_client_id" value="${integ.google.client_id}" placeholder="…apps.googleusercontent.com"></div>
          <div class="field"><label>Client secret</label><input class="input" name="google_client_secret" type="password" autocomplete="off" placeholder="${integ.google.client_secret ? integ.google.client_secret + " (guardado)" : ""}"></div>
          <div class="field"><label>Developer token de Google Ads <span class="muted">(opcional, Google lo retiró)</span></label><input class="input" name="google_developer_token" type="password" autocomplete="off" placeholder="${integ.google.developer_token ? integ.google.developer_token + " (guardado)" : ""}"></div>
          <div class="field"><label>URL de redirección <span class="muted">(pégala en Google Cloud)</span></label>${uri(integ.google.redirect_uri)}</div>
        </div>
      </div>
      <hr class="sep">
      <div class="row"><div class="logo" style="width:28px;height:28px;border-radius:8px;display:grid;place-items:center;background:linear-gradient(135deg,#f59e0b,#ef4444);color:#fff">${ic("film")}</div><b>Calidad de video</b><span class="muted small">Opcional, pero es lo que más sube el rendimiento</span></div>
      <div class="grid g2">
        <div class="stack">
          <div class="field"><label>Clips de stock · clave de Pixabay ${integ.video.stock_ready ? html`<span class="pill ok">${ic("check")} Activo</span>` : ""}</label><input class="input" name="pixabay_api_key" type="password" autocomplete="off" placeholder="${integ.video.pixabay_api_key ? integ.video.pixabay_api_key + " (guardada)" : "Gratis en pixabay.com/api/docs"}"><span class="hint">Cada escena usa un clip real (ruletas, oficinas, pagos…) en vez de un fondo de color.</span></div>
          <div class="field"><label>o clave de Pexels <span class="muted">(si ya tienes una)</span></label><input class="input" name="pexels_api_key" type="password" autocomplete="off" placeholder="${integ.video.pexels_api_key ? integ.video.pexels_api_key + " (guardada)" : "Opcional"}"></div>
        </div>
        <div class="stack">
          <div class="field"><label>Voz en off · clave de ElevenLabs ${integ.video.tts_ready ? html`<span class="pill ok">${ic("check")} Activa</span>` : ""}</label><input class="input" name="elevenlabs_api_key" type="password" autocomplete="off" placeholder="${integ.video.elevenlabs_api_key ? integ.video.elevenlabs_api_key + " (guardada)" : "elevenlabs.io → Profile → API key"}"></div>
          <div class="field"><label>ID de la voz <span class="muted">(opcional)</span></label><input class="input" name="elevenlabs_voice_id" value="${integ.video.elevenlabs_voice_id}" placeholder="Por defecto: voz multilingüe estándar"></div>
        </div>
      </div>
    </div>
    <div class="d-foot" style="border-radius:0 0 var(--r) var(--r)"><a class="btn ghost" href="#/guia#integraciones">${ic("info")} ¿Cómo obtengo esto?</a><div style="flex:1"></div><button class="btn primary" type="submit" data-busy=" Guardando…">${ic("check")} Guardar integraciones</button></div>
  </form>`;
}

// ───────────────────────── chips ─────────────────────────
function chipsSync(box) {
  const vals = $$(".chip", box).map((c) => c.dataset.v);
  $("input[type=hidden]", box).value = vals.join(",");
  const inp = $("[data-chip-input]", box);
  inp.placeholder = vals.length ? "" : "Escribe un código y Enter (MX, CO, CA-ON…)";
}
function chipsAdd(box, v) {
  v = String(v || "").trim().toUpperCase();
  if (!v || !/^[A-Z]{2}(-[A-Z0-9]{1,3})?$/.test(v)) { if (v) toast(`"${v}" no es un código válido (ej.: MX, CA-ON)`, "bad"); return; }
  if ($$(".chip", box).some((c) => c.dataset.v === v)) return;
  $("[data-chip-input]", box).insertAdjacentHTML("beforebegin", out(chip(v)));
  chipsSync(box);
}

// ───────────────────────── acciones ─────────────────────────
const NET_NAME = { youtube: "YouTube", instagram: "Instagram", facebook: "Facebook", tiktok: "TikTok", linkedin: "LinkedIn" };
const ACT = {
  "logout": () => logout(),
  "reload": () => route(),
  "social-publish": (el) => busy(el, async () => {
    const nets = (el.dataset.nets || "youtube").split(",").filter(Boolean);
    const ok = [], errs = [];
    for (const n of nets) {
      try { await api("POST", `/v1/tenants/${el.dataset.id}/social/publish`, { network: n }); ok.push(NET_NAME[n] || n); }
      catch (e) { errs.push(`${NET_NAME[n] || n}: ${e.message}`); }
    }
    if (!ok.length) throw new Error(errs.join(" · "));
    toast(`Publicando en ${ok.join(", ")}: tarda unos minutos${errs.length ? ` (no se pudo en ${errs.join(" · ")})` : ""}`);
    route();
  }),
  "social-generate": (el) => busy(el, async () => { await api("POST", `/v1/tenants/${el.dataset.id}/social/generate`); toast("Creando 4 videos nuevos para redes: tarda unos 15 a 25 minutos"); route(); }),
  "social-skip": (el) => busy(el, async () => { await api("POST", `/v1/tenants/${el.dataset.id}/social/skip/${el.dataset.crid}`, { skip: true }); toast("Ese video no se publicará en redes"); const y = window.scrollY; await route(); window.scrollTo(0, y); }),
  "close": () => closeOverlay(),
  "new-campaign": (el) => openNewCampaign(el.dataset.tenant),
  "new-client": () => openNewClient(),
  "theme": () => {
    const order = ["auto", "dark", "light"];
    const next = order[(order.indexOf(store.get("zx-theme") || "auto") + 1) % 3];
    store.set("zx-theme", next); applyTheme(next); updateThemeLabel();
  },
  "set-theme": (el) => { store.set("zx-theme", el.dataset.v); applyTheme(el.dataset.v); updateThemeLabel(); $$("[data-act=set-theme]").forEach((b) => b.classList.toggle("on", b === el)); },
  "camp-filter": (el) => { S.campFilter = el.dataset.v; S.renderCampaigns?.(); },
  "chip-add": (el) => chipsAdd(el.closest(".stack").querySelector("[data-chips]"), el.dataset.v),
  "chip-rm": (el) => { const box = el.closest("[data-chips]"); el.closest(".chip").remove(); chipsSync(box); },
  "fmt": (el) => {
    const media = el.closest(".v-media");
    const v = $("video", media);
    v.pause(); v.src = el.dataset.src; v.poster = el.dataset.poster;
    media.className = "v-media f" + el.dataset.f;
    $(".v-dl", media).href = el.dataset.src;
    $$("button", el.parentElement).forEach((b) => b.classList.toggle("on", b === el));
  },
  "approve": (el) => busy(el, async () => { await api("POST", `/v1/campaigns/${el.dataset.id}/approve`); toast("Aprobada. Publicando…"); route(); }),
  "retry": (el) => busy(el, async () => { await api("POST", `/v1/campaigns/${el.dataset.id}/retry`); toast("Campaña reenviada"); route(); }),
  "activate": async (el) => {
    if (!(await confirmBox("¿Activar los anuncios?", "Empezarán a mostrarse y a consumir el presupuesto diario en las plataformas.", "Activar", false))) return;
    busy(el, async () => { const r = await api("POST", `/v1/campaigns/${el.dataset.id}/activate`); reportPlatforms(r, "activados"); route(); });
  },
  "pause": (el) => busy(el, async () => { const r = await api("POST", `/v1/campaigns/${el.dataset.id}/pause`); reportPlatforms(r, "pausados"); route(); }),
  "verify-key": (el) => busy(el, async () => { await api("POST", "/v1/settings/verify"); toast("La clave funciona correctamente"); }),
  "rm-campaign": async (el) => {
    if (!(await confirmBox("¿Eliminar campaña?", "Se borran sus variantes, videos y métricas de ZENTRIX. Si se publicó, los anuncios en Meta/Google quedan como están (en pausa).", "Eliminar"))) return;
    await api("DELETE", `/v1/campaigns/${el.dataset.id}`); toast("Campaña eliminada"); location.hash = "#/campanas";
  },
  "rm-client": async (el) => {
    if (!(await confirmBox(`¿Eliminar ${el.dataset.name}?`, "Se borran sus campañas, videos, licencias y credenciales de ZENTRIX. No se puede deshacer.", "Eliminar cliente"))) return;
    await api("DELETE", `/v1/tenants/${el.dataset.id}`); S.tenants = null; toast("Cliente eliminado"); location.hash = "#/clientes";
  },
  "oauth": (el) => busy(el, async () => {
    const r = await api("POST", `/v1/oauth/${el.dataset.platform}/start`, { tenant_id: el.dataset.id });
    location.href = r.url;
  }),
  "goto": (el) => document.getElementById(el.dataset.id)?.scrollIntoView({ behavior: "smooth", block: "start" }),
  "zoom": (el) => openOverlay(html`<div class="zoom" data-act="close"><img src="${el.dataset.src}" alt=""></div>`, true),
  "copy": (el) => {
    const v = el.dataset.v;
    const done = () => toast("Copiado");
    if (navigator.clipboard && window.isSecureContext) return navigator.clipboard.writeText(v).then(done);
    const ta = document.createElement("textarea");
    ta.value = v; ta.style.position = "fixed"; ta.style.opacity = "0";
    document.body.appendChild(ta); ta.select();
    try { document.execCommand("copy"); done(); } finally { ta.remove(); }
  },
  "pick-pixel": (el) => busy(el, async () => {
    let r = await GET(`/v1/tenants/${el.dataset.id}/ad-accounts/${el.dataset.aid}/pixels`);
    if (!(r.pixels || []).length) {
      // La cuenta no tiene píxel: ZENTRIX lo crea solo.
      r = await GET(`/v1/tenants/${el.dataset.id}/ad-accounts/${el.dataset.aid}/pixels?create=1`);
      if ((r.pixels || []).length) toast(`Píxel creado: ${r.pixels[0].id}. Pásale este ID al encargado de la web.`);
    }
    const px = r.pixels || [];
    if (!px.length) return toast("No se pudo crear el píxel. Créalo en el Administrador de eventos de Meta.", "bad");
    openOverlay(html`<form class="modal" data-form="pixel" data-id="${el.dataset.id}" data-aid="${el.dataset.aid}">
      <div class="d-head"><div><h2>Elige el píxel</h2><p>Con él, Meta optimiza los anuncios para conseguir registros, leads o compras reales.</p></div></div>
      <div class="d-body"><div class="opt-list">${px.map((p, i) => html`<label class="opt ${i === 0 ? "on" : ""}"><input type="radio" name="pixel" value="${p.id}|${p.name}" ${i === 0 ? "checked" : ""}><span class="opt-dot"></span><div><b>${p.name || p.id}</b><div class="small muted">ID ${p.id}${p.last_fired_time ? " · última señal " + ago(p.last_fired_time) : " · sin señales todavía"}</div></div></label>`)}</div></div>
      <div class="d-foot"><button type="button" class="btn" data-act="close">Cancelar</button><button class="btn primary" type="submit">${ic("check")} Usar este píxel</button></div>
    </form>`, true);
  }),
  "exclude": (el) => busy(el, async () => {
    await api("POST", `/v1/campaigns/${el.dataset.camp}/creatives/${el.dataset.id}/exclude`, { excluded: el.dataset.v === "1" });
    const y = window.scrollY; await route(); window.scrollTo(0, y);
  }),
  "play-asset": (el) => openOverlay(html`<div class="zoom"><video src="${el.dataset.src}" controls autoplay playsinline style="max-width:92vw;max-height:86vh;border-radius:12px;background:#000"></video><div class="row end" style="margin-top:10px"><button class="btn" data-act="close">${ic("x")} Cerrar</button></div></div>`, true),
  "rm-asset": async (el) => {
    if (!(await confirmBox(`¿Eliminar «${el.dataset.name}»?`, "Se borra el video y sus clips de la biblioteca. Los anuncios ya creados no cambian.", "Eliminar"))) return;
    await api("DELETE", `/v1/tenants/${el.dataset.id}/library/${el.dataset.aid}`); toast("Video eliminado"); route();
  },
  "rm-key": async () => {
    if (!(await confirmBox("¿Quitar la clave de Claude?", "Los guiones se generarán con plantillas hasta que agregues otra.", "Quitar"))) return;
    await api("DELETE", "/v1/settings/anthropic_api_key"); toast("Clave eliminada"); route();
  },
  "rm-license": async (el) => {
    if (!(await confirmBox("¿Eliminar licencia?", "Las campañas en esa jurisdicción quedarán bloqueadas.", "Eliminar"))) return;
    await api("DELETE", `/v1/tenants/${el.dataset.id}/licenses/${el.dataset.lid}`); toast("Licencia eliminada"); route();
  },
  "rm-account": async (el) => {
    if (!(await confirmBox(`¿Desconectar «${el.dataset.name}»?`, "Se borran las credenciales guardadas de esta cuenta. Los anuncios ya publicados en ella no se tocan, pero ZENTRIX dejará de poder pausarlos u optimizarlos.", "Desconectar"))) return;
    await api("DELETE", `/v1/tenants/${el.dataset.id}/ad-accounts/${el.dataset.aid}`); toast("Cuenta desconectada"); S.tenants = null; route();
  },
  "add-account": (el) => openAccountForm(el.dataset.platform, null),
  "edit-account": (el) => { const a = S.client.ad_accounts.find((x) => x.id === el.dataset.aid); if (a) openAccountForm(a.platform, a); },
  "default-account": (el) => busy(el, async () => { await api("POST", `/v1/tenants/${el.dataset.id}/ad-accounts/${el.dataset.aid}/default`); toast("Cuenta principal actualizada"); route(); }),
  "strategy-run": (el) => busy(el, async () => {
    const r = await api("POST", `/v1/tenants/${el.dataset.id}/strategy/run`);
    toast(r.problems.length ? `Revisión hecha con avisos: ${r.problems.join("; ")}` : "Revisión hecha: datos de mercado actualizados", r.problems.length ? "bad" : "ok");
    const y = window.scrollY; await route(); window.scrollTo(0, y);
  }),
  "check-account": (el) => busy(el, async () => {
    const r = await api("POST", `/v1/tenants/${el.dataset.id}/ad-accounts/${el.dataset.aid}/check`);
    const [l] = HEALTH[r.health] || HEALTH.unknown;
    toast(`Estado: ${l}${r.detail ? " · " + r.detail : ""}`, r.health === "active" ? "ok" : "bad");
    const y = window.scrollY; await route(); window.scrollTo(0, y);
  }),
  "rm-bg": async (el) => {
    const b = S.client.tenant.brand;
    const i = +el.dataset.i;
    b.backgrounds = (b.backgrounds || []).filter((_, j) => j !== i);
    b.background_urls = (b.background_urls || []).filter((_, j) => j !== i);
    await saveBrand(el.dataset.id); route();
  },
  "rm-music": async (el) => { const b = S.client.tenant.brand; delete b.music_path; delete b.music_url; await saveBrand(el.dataset.id); route(); },
};

function reportPlatforms(r, verb) {
  const errs = Object.entries(r || {}).filter(([, v]) => String(v).startsWith("error"));
  if (errs.length) toast(errs.map(([k, v]) => `${k}: ${v}`).join(" · "), "bad");
  else toast(`Anuncios ${verb}`);
}

async function saveBrand(id) {
  const t = S.client.tenant;
  await api("PATCH", `/v1/tenants/${id}`, { name: t.name, kind: t.kind, brand: t.brand });
  S.tenants = null;
}

// ───────────────────────── formularios ─────────────────────────
const fd = (form) => new FormData(form);
const FORMS = {
  async login(form) {
    const key = fd(form).get("key").trim();
    S.key = key;
    const res = await fetch("/v1/overview", { headers: { "X-API-Key": key } });
    if (res.status === 401) { S.key = ""; return viewLogin("Clave incorrecta"); }
    if (!res.ok) { S.key = ""; return viewLogin(`El servidor respondió ${res.status}`); }
    store.set("zx-key", key);
    renderShell();
    route();
  },
  async "new-client"(form) {
    const f = fd(form);
    const t = await api("POST", "/v1/tenants", { name: f.get("name"), kind: f.get("kind"), brand: { name: f.get("name") } });
    S.tenants = null;
    closeOverlay();
    toast("Cliente creado");
    location.hash = `#/clientes/${t.id}/marca`;
  },
  async brand(form) {
    const f = fd(form);
    const t = S.client.tenant;
    t.name = f.get("name");
    t.kind = f.get("kind");
    Object.assign(t.brand, { name: f.get("brand_name") || t.name, primary_color: f.get("primary_color"), secondary_color: f.get("secondary_color"), tone: f.get("tone"), about: f.get("about") });
    await saveBrand(form.dataset.id);
    toast("Marca guardada");
    route();
  },
  async account(form) {
    const f = fd(form);
    const p = form.dataset.platform;
    const id = form.dataset.id;
    const certified = (f.get("certified_countries") || "").split(",").filter(Boolean);
    const aid = form.dataset.aid;
    const prev = aid ? S.client.ad_accounts.find((a) => a.id === aid) : null;
    let body;
    if (p === "meta") {
      const token = f.get("access_token").trim();
      body = { external_id: f.get("external_id").trim(), config: { ...((prev && prev.config) || {}), page_id: f.get("page_id").trim(), instagram_user_id: f.get("instagram_user_id").trim() || undefined }, certified_countries: certified };
      if (token) body.credentials = { access_token: token };
    } else {
      const t = S.client.tenant;
      const creds = ["client_id", "client_secret", "refresh_token"].map((k) => [k, f.get(k).trim()]);
      const filled = creds.filter(([, v]) => v).length;
      if (filled && filled < 3) throw new Error("Completa Client ID, Client secret y Refresh token (o déjalos vacíos para conservar los guardados)");
      if (f.get("developer_token").trim()) creds.push(["developer_token", f.get("developer_token").trim()]);
      body = {
        external_id: f.get("external_id").trim(),
        config: { ...((prev && prev.config) || {}), business_name: f.get("business_name").trim(), ...(t.brand.logo_path ? { logo_path: "/data/assets/" + t.brand.logo_path } : {}) },
        certified_countries: certified,
      };
      if (filled === 3) {
        body.credentials = Object.fromEntries(creds);
        const mcc = f.get("login_customer_id").trim();
        if (mcc) body.credentials.login_customer_id = mcc;
      }
    }
    body.id = aid || "";
    body.label = (f.get("label") || "").trim();
    await api("PUT", `/v1/tenants/${id}/ad-accounts/${p}`, body);
    closeOverlay();
    toast(aid ? "Cuenta actualizada" : `Cuenta de ${p === "meta" ? "Meta" : "Google Ads"} conectada. Verificando su estado…`);
    S.tenants = null;
    route();
  },
  async license(form) {
    const f = fd(form);
    const exp = f.get("expires_at");
    await api("POST", `/v1/tenants/${form.dataset.id}/licenses`, {
      jurisdiction: f.get("jurisdiction"), license_number: f.get("license_number"), regulator: f.get("regulator"),
      expires_at: exp ? new Date(exp + "T23:59:59Z").toISOString() : null,
    });
    toast("Licencia agregada");
    route();
  },
  async strategy(form) {
    const f = fd(form);
    const cur = (await GET(`/v1/tenants/${form.dataset.id}/strategy`)).config;
    const cfg = {
      ...cur, auto_markets: f.get("auto_markets") === "on", remarketing: f.get("remarketing") === "on", auto_budget: f.get("auto_budget") === "on",
      remarketing_pct: +f.get("remarketing_pct"), remarketing_after_days: +f.get("remarketing_after_days"),
      target_cpr: parseFloat(f.get("target_cpr")) || 0, max_daily_budget: parseFloat(f.get("max_daily_budget")) || 0, auto_research_days: +f.get("auto_research_days"),
    };
    await api("PUT", `/v1/tenants/${form.dataset.id}/strategy`, cfg);
    toast("Estrategia guardada");
    const y = window.scrollY; await route(); window.scrollTo(0, y);
  },
  async research(form) {
    const competitors = (fd(form).get("competitors") || "").split("\n").map((x) => x.trim()).filter(Boolean);
    await api("POST", `/v1/tenants/${form.dataset.id}/research`, { competitors });
    toast("Investigación iniciada: tarda unos minutos, puedes seguir usando el panel");
    const y = window.scrollY; await route(); window.scrollTo(0, y);
  },
  async social(form) {
    const f = fd(form);
    const cfg = {
      enabled: f.get("enabled") === "on", networks: f.getAll("networks"), slots: [f.get("slot1"), f.get("slot2")].filter(Boolean),
      timezone: f.get("timezone"), hashtags: (f.get("hashtags") || "").trim(), auto_generate: f.get("auto_generate") === "on",
    };
    if (cfg.enabled && !cfg.networks.length) throw new Error("Elige al menos una red lista para publicar");
    if (!cfg.slots.length) throw new Error("Elige al menos un horario");
    await api("PUT", `/v1/tenants/${form.dataset.id}/social`, cfg);
    toast(cfg.enabled ? "Publicación automática activada" : "Guardado");
    const y = window.scrollY; await route(); window.scrollTo(0, y);
  },
  async autopilot(form) {
    const f = fd(form);
    const cfg = {
      enabled: f.get("enabled") === "on", brief: f.get("brief").trim(),
      countries: (f.get("countries") || "").split(",").filter(Boolean), platforms: f.getAll("platforms"),
      language: f.get("language"), landing_url: f.get("landing_url").trim(), daily_budget: parseFloat(f.get("daily_budget")) || 0,
      currency: f.get("currency"), variants: +f.get("variants"), every_days: +f.get("every_days"), activate: f.get("activate") === "on",
      goal: f.get("goal"), video_mode: f.get("video_mode"),
    };
    if (cfg.enabled && !cfg.platforms.length) throw new Error("Elige al menos una plataforma");
    await api("PUT", `/v1/tenants/${form.dataset.id}/autopilot`, cfg);
    S.tenants = null;
    toast(cfg.enabled ? "Piloto automático activado: la primera campaña empezará en unos minutos" : "Piloto automático guardado");
    route();
  },
  async "oauth-select"(form) {
    const f = fd(form);
    const body = { account_id: f.get("account_id"), page_id: f.get("page_id") || "", business_name: f.get("business_name") || "", certified_countries: (f.get("certified_countries") || "").split(",").filter(Boolean) };
    if (!body.account_id) throw new Error("Elige una cuenta publicitaria");
    if (form.dataset.platform === "meta" && !body.page_id) throw new Error("Elige una página de Facebook");
    await api("POST", `/v1/oauth/pending/${form.dataset.pid}/select`, body);
    closeOverlay();
    S.tenants = null;
    toast(`${form.dataset.platform === "meta" ? "Meta" : "Google"} conectado`);
    route();
  },
  async pixel(form) {
    const [id, name] = fd(form).get("pixel").split("|");
    const acc = S.client.ad_accounts.find((a) => a.id === form.dataset.aid);
    await api("PUT", `/v1/tenants/${form.dataset.id}/ad-accounts/meta`, { id: acc.id, label: acc.label, external_id: acc.external_id, config: { ...(acc.config || {}), pixel_id: id, pixel_name: name }, certified_countries: acc.certified_countries });
    closeOverlay();
    toast("Píxel conectado: ya puedes optimizar por resultados");
    route();
  },
  async integrations(form) {
    const f = fd(form);
    const body = {};
    for (const k of ["meta_app_id", "meta_app_secret", "google_client_id", "google_client_secret", "google_developer_token", "elevenlabs_api_key", "elevenlabs_voice_id", "pexels_api_key", "pixabay_api_key"]) body[k] = (f.get(k) || "").trim();
    await api("PUT", "/v1/integrations", body);
    toast("Integraciones guardadas");
    route();
  },
  async "claude-key"(form) {
    await api("PUT", "/v1/settings", { anthropic_api_key: fd(form).get("key").trim() });
    toast("Clave verificada y guardada");
    route();
  },
  async "new-campaign"(form) {
    const f = fd(form);
    const mode = f.get("mode");
    if (f.get("video_mode") === "own" && !f.getAll("own_assets").length) throw new Error("Elige al menos uno de tus videos");
    const countries = (f.get("countries") || "").split(",").filter(Boolean);
    if (!countries.length) throw new Error("Agrega al menos un país");
    const platforms = f.getAll("platforms");
    if (!platforms.length) throw new Error("Elige al menos una plataforma");
    const c = await api("POST", "/v1/campaigns", {
      tenant_id: f.get("tenant_id"), name: f.get("name").trim(), brief: f.get("brief").trim(), countries, platforms,
      language: f.get("language"), landing_url: f.get("landing_url").trim(), daily_budget: parseFloat(f.get("daily_budget")),
      currency: f.get("currency"), variants: +f.get("variants"), auto_publish: mode !== "review", activate_on_publish: mode === "auto",
      goal: f.get("goal"), creative_mode: f.get("video_mode") || "ai", own_assets: f.getAll("own_assets"),
      ad_accounts: Object.fromEntries(["meta", "google"].map((p) => [p, f.get(`acct_${p}`) || ""]).filter(([, v]) => v)),
    });
    S.lastTenant = f.get("tenant_id");
    closeOverlay();
    toast("Campaña creada. La IA ya está trabajando.");
    location.hash = `#/campanas/${c.id}`;
  },
};

// ───────────────────────── eventos globales ─────────────────────────
document.addEventListener("click", (e) => {
  const a = e.target.closest("[data-act]");
  if (a && ACT[a.dataset.act]) {
    e.preventDefault();
    Promise.resolve(ACT[a.dataset.act](a, e)).catch((err) => toast(err.message, "bad"));
    return;
  }
  const row = e.target.closest("tr[data-href]");
  if (row && !e.target.closest("button,a")) location.hash = row.dataset.href;
  const box = e.target.closest(".chips");
  if (box && e.target === box) $("[data-chip-input]", box).focus();
});

document.addEventListener("submit", (e) => {
  const form = e.target.closest("form[data-form]");
  if (!form || !FORMS[form.dataset.form]) return;
  e.preventDefault();
  // un chip a medio escribir también cuenta
  $$("[data-chip-input]", form).forEach((inp) => { if (inp.value.trim()) { chipsAdd(inp.closest("[data-chips]"), inp.value); inp.value = ""; } });
  const btn = e.submitter || $("button[type=submit]", form);
  busy(btn, () => FORMS[form.dataset.form](form)).catch((err) => toast(err.message, "bad"));
});

document.addEventListener("keydown", (e) => {
  const inp = e.target.closest?.("[data-chip-input]");
  if (!inp) return;
  if (e.key === "Enter" || e.key === "," || e.key === " ") {
    e.preventDefault();
    chipsAdd(inp.closest("[data-chips]"), inp.value);
    inp.value = "";
  } else if (e.key === "Backspace" && !inp.value) {
    const last = $$(".chip", inp.closest("[data-chips]")).pop();
    if (last) { last.remove(); chipsSync(inp.closest("[data-chips]")); }
  }
});

document.addEventListener("change", async (e) => {
  const t = e.target;
  if (t.matches(".opt input[type=radio]")) {
    $$(`input[name="${t.name}"]`, t.form || document).forEach((r) => r.closest(".opt").classList.toggle("on", r.checked));
  }
  if (t.matches(".choice input[type=radio]")) {
    $$(`input[name="${t.name}"]`, t.form || document).forEach((r) => r.closest(".choice").classList.toggle("on", r.checked));
  }
  if (t.matches("input[type=color]")) t.nextElementSibling.textContent = t.value;
  if (t.matches("[data-library-upload]")) return uploadLibraryFiles(t);
  if (t.matches("[data-clip-toggle]")) {
    try {
      await api("PATCH", `/v1/tenants/${t.dataset.id}/clips/${t.dataset.cid}`, { enabled: t.checked });
      t.closest(".clip").classList.toggle("off", !t.checked);
      t.closest("label").lastChild.textContent = t.checked ? "Se usa en anuncios" : "No usar";
    } catch (err) { t.checked = !t.checked; toast(err.message, "bad"); }
    return;
  }
  if (t.matches("input[name=video_mode]")) syncVideoMode(t.form);
  if (t.matches("form[data-form=new-campaign] select[name=tenant_id]")) { renderVideoSource(t.form, t.value); renderAccountPick(t.form, t.value); }
  if (t.matches("select[name=goal]")) {
    const h = t.closest(".field")?.querySelector("[data-goal-hint]");
    if (h) h.textContent = (GOALS[t.value] || GOALS.clicks)[1];
  }
  if (t.matches("[data-change=camp-tenant]")) { S.campTenant = t.value; S.renderCampaigns?.(); }
  if (t.matches("[data-change=ads-mode]")) {
    try {
      await api("PUT", "/v1/settings", { ads_mode: t.value });
      toast(t.value === "live" ? "Modo real: las campañas nuevas se publican en Meta y Google" : "Modo prueba: nada se publicará de verdad");
      route();
    } catch (err) { toast(err.message, "bad"); }
  }
  if (t.matches("[data-upload]")) {
    const files = [...t.files];
    if (!files.length) return;
    const id = t.dataset.id;
    const kind = t.dataset.upload;
    const b = S.client.tenant.brand;
    try {
      toast(files.length > 1 ? `Subiendo ${files.length} archivos…` : "Subiendo…", "info");
      for (const file of files) {
        const form = new FormData();
        form.append("file", file);
        const r = await api("POST", `/v1/tenants/${id}/assets`, form);
        if (kind === "logo") { b.logo_path = r.relative; b.logo_url = r.url; }
        else if (kind === "music") { b.music_path = r.relative; b.music_url = r.url; }
        else { (b.backgrounds ||= []).push(r.relative); (b.background_urls ||= []).push(r.url); }
      }
      await saveBrand(id);
      // Google Demand Gen usa el logo de la marca: mantenerlo sincronizado.
      if (kind === "logo") for (const g of S.client.ad_accounts.filter((a) => a.platform === "google")) {
        await api("PUT", `/v1/tenants/${id}/ad-accounts/google`, { id: g.id, label: g.label, external_id: g.external_id, config: { ...(g.config || {}), logo_path: "/data/assets/" + b.logo_path }, certified_countries: g.certified_countries });
      }
      toast("Archivo guardado");
      route();
    } catch (err) { toast(err.message, "bad"); }
  }
});

document.addEventListener("input", (e) => {
  const r = e.target.closest?.("[data-range]");
  if (r) $(`[data-out="${r.dataset.range}"]`).textContent = r.value;
});

document.addEventListener("dragover", (e) => { const d = e.target.closest?.(".drop"); if (d) { e.preventDefault(); d.classList.add("over"); } });
document.addEventListener("dragleave", (e) => e.target.closest?.(".drop")?.classList.remove("over"));
document.addEventListener("drop", (e) => {
  const d = e.target.closest?.(".drop");
  if (!d) return;
  e.preventDefault();
  d.classList.remove("over");
  const inp = $("input[type=file]", d);
  inp.files = e.dataTransfer.files;
  inp.dispatchEvent(new Event("change", { bubbles: true }));
});

window.addEventListener("hashchange", route);
route();
