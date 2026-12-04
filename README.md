# ZENTRIX

Plataforma de microservicios que automatiza la publicidad de **operadores de casino con licencia**.
A partir de un brief, ZENTRIX hace lo siguiente:

1. **Escribe** guiones y copies con IA (Claude), con varias variantes y ángulos creativos para A/B testing.
2. **Valida** cada variante contra las reglas de juego responsable y de las plataformas. Si una falla, la IA la **corrige sola**.
3. **Renderiza los videos** en 9:16 (Reels/Stories/Shorts), 1:1 (feed) y 16:9 (YouTube), con el sello de edad y el aviso legal grabados.
4. **Publica** en **Meta Ads** y **Google Ads** (Demand Gen + YouTube) usando las cuentas de cada operador.
5. **Optimiza**: lee métricas, pausa las variantes perdedoras y concentra el presupuesto en las ganadoras.

> ZENTRIX es una herramienta. **No da licencias ni certificaciones**: cada operador debe tener licencia vigente en
> cada país y la autorización de juego de Meta y la certificación de Google en su propia cuenta publicitaria.
> La plataforma lo verifica y **bloquea** la publicación si falta algo.

## Arquitectura

```
                 ┌──────────────────────────── orchestrator (Go) ────────────────────────────┐
  API REST ────▶ │ tenants · licencias · cuentas · campañas · pipeline · optimizador · Postgres│
                 └──┬───────────────┬────────────────┬──────────────────┬───────────────┬────┘
                    ▼               ▼                ▼                  ▼               ▼
             compliance (Go)  creative-ai (Py)  video-renderer (Py)  ads-meta (Py)  ads-google (Py)
             reglas por país  Claude: guiones   FFmpeg + TTS         Marketing API  Google Ads API
             frases vetadas   y auto-corrección 3 formatos           FB / IG        + YouTube upload
```

| Servicio | Lenguaje | Por qué |
|---|---|---|
| `orchestrator` | Go | Concurrencia, workers sobre Postgres (`FOR UPDATE SKIP LOCKED`, escala horizontal), binario de ~10 MB |
| `compliance` | Go | Motor de reglas rápido y sin dependencias; reglas en `rules.json` editables |
| `creative-ai` | Python | SDK oficial de Anthropic con salida estructurada (Pydantic) |
| `video-renderer` | Python + FFmpeg | FFmpeg hace el trabajo pesado (C) |
| `ads-meta` / `ads-google` | Python | Los SDK oficiales más completos (Google Ads no tiene SDK oficial en Go) |
| `ads-sandbox` | Python | Mismo contrato que los conectores reales: desarrollo y demos sin gastar dinero |

### Estados de una campaña

`queued → generating → rendering → review → approved → publishing → live`
(o `rejected` / `failed`). Con `auto_publish: true` se salta `review`.

Seguridad por defecto:
- Todo se publica **en pausa**. Para activarlo: `POST /v1/campaigns/{id}/activate`, o `activate_on_publish: true` al crear la campaña.
- Antes de publicar se **revalida** el compliance, porque una licencia pudo vencer mientras tanto.
- La edad de segmentación sube sola al mínimo legal del país más estricto (por ejemplo, 21+ en US-NJ).
- En Google se excluyen siempre las personas de edad desconocida, y también el rango 18-24 si la edad mínima es mayor que 18.
- Las credenciales de Meta y Google se guardan cifradas con AES-256-GCM.
- Si el orquestador se reinicia a mitad de una publicación, la campaña pasa a `failed` en vez de reintentar, para no duplicar anuncios pagados.

## Panel web

Al levantar la plataforma, el panel queda en `http://localhost:8080`. Se entra con `ADMIN_API_KEY`. Desde el panel:

- **Ajustes**: pegar la clave de Claude. Se verifica antes de guardarse y queda cifrada.
- **Clientes**: crear clientes **B2B** (proveedores de herramientas para casinos: sin licencias ni avisos de juego) o **Casino** (B2C: exige licencia y certificación de Meta/Google). Ahí se configura la marca (logo, colores, fondos, música), se conectan Meta y Google y se cargan las licencias.
- **Campañas**: crear una campaña en modo revisión, en pausa o automático; ver los videos en los tres formatos, aprobar, activar o pausar, y seguir métricas y actividad.
- **Piloto automático**: por cliente. Cada N días crea una campaña nueva con ángulos no usados, la publica, la activa, optimiza las variantes y retira la anterior.

### Varias cuentas publicitarias por cliente

Cada cliente puede tener **varias cuentas de Meta y de Google Ads** (por país, por marca o de respaldo). Una de ellas es la **principal**, y cada campaña puede elegir otra explícitamente.

El estado de cada cuenta se revisa cada 30 minutos (`ACCOUNT_CHECK_MIN`): activa, deshabilitada (con su motivo), pago pendiente, en revisión, cerrada o sin acceso. Las alertas aparecen en el resumen.

Reglas de seguridad:
- No se publica en cuentas deshabilitadas, cerradas o con pago pendiente.
- ZENTRIX **nunca** pasa sola los anuncios a otra cuenta tras una sanción. Meta y Google lo consideran evasión y pueden cerrar todo el portafolio.
- El piloto automático omite las plataformas sin una cuenta sana.
- El panel avisa si la misma cuenta está conectada a más de un cliente, porque una sanción afectaría a todos.

Lo que protege de verdad es el **aislamiento**: cada empresa con su propio portafolio comercial, página, tarjeta y token.

### Estratega de mercado

En **Clientes → Estrategia**. Cada 6 horas (`STRATEGY_INTERVAL_MIN`) revisa las campañas publicadas en Meta:

- **Mide** el rendimiento por país, edad y ubicación (Reels, Feed, Stories…) y lo muestra con el mejor y el peor de cada uno.
- **Concentra** el gasto: quita de la campaña los países que ya gastaron lo suficiente sin resultados, o que cuestan más del doble que el mejor. Nunca deja la campaña sin países y cambia como mucho cada 3 días.
- **Escala** (opcional, con costo objetivo y tope): sube un 20 % el presupuesto si el costo por resultado está dentro del objetivo y lo baja un 20 % si se pasa.
- **Remarketing**: a los pocos días crea públicos de quienes vieron el 50 % de los videos, interactuaron con la página o el Instagram, o visitaron la web (con píxel), y una campaña aparte para ellos con mensajes de cierre. Se pausa sola si la campaña de origen se pausa.
- **Investiga la competencia** con Claude y búsqueda web: competidores, ofertas, debilidades, ángulos y mercados recomendados. Las campañas siguientes del cliente usan esa investigación como inspiración, sin copiar a nadie.

Todas las decisiones quedan registradas en la pestaña y en cada campaña.

### Biblioteca de video

En **Clientes → Biblioteca de video** se suben los videos propios del cliente (MP4, MOV, M4V, WEBM o MKV; hasta 4 GB cada uno). La plataforma:
- los corta en clips siguiendo los cambios de plano (`video-renderer`);
- describe y etiqueta cada clip con la IA, mirando un fotograma de cada uno (`creative-ai`).

Cada clip se puede activar o desactivar. Al crear una campaña se elige cómo se hacen los videos:
- **La IA crea el video**: stock y texto animado.
- **Combinado**: la IA elige un clip propio para cada escena y usa stock solo si ninguno encaja.
- **Mis videos tal cual**: un anuncio por video. La IA solo escribe los textos. El video se adapta a 9:16, 1:1 y 16:9 sin recortar (con fondo desenfocado cuando la proporción no coincide) y conserva el audio original.

Con "Revisar antes de publicar", cada variante se puede excluir antes de aprobar.

### Redes sociales (publicación orgánica)

En **Redes sociales**, por cliente: ZENTRIX publica solo los videos 9:16 aprobados, hasta 2 al día en los horarios elegidos, con texto, enlace con UTM y hashtags. Cuando se acaban, crea una tanda nueva.

| Red | Estado | Qué necesita |
|---|---|---|
| YouTube Shorts | ✅ | Cuenta de Google conectada (scope `youtube.upload`) |
| Instagram Reels | ✅ | Cuenta de Meta con `instagram_user_id` (Instagram profesional vinculado a la página) y permiso `instagram_content_publish` |
| Facebook Reels | ✅ | Cuenta de Meta con `page_id` y permisos `pages_manage_posts` + `pages_read_engagement` |
| TikTok | ⏳ | Que TikTok apruebe la app (Content Posting API) |
| LinkedIn | ⏳ | Que LinkedIn apruebe el acceso a páginas de empresa |

Si la cuenta de Meta se conectó antes de esta versión, hay que **volver a conectarla** con «Conectar con Facebook» para aceptar los permisos de publicar. Para usarla con cuentas que no son administradoras o probadoras de la app de Meta, esos permisos deben pasar la revisión de apps de Meta (Advanced Access).

### Abrirlo desde el navegador con HTTPS

Con los puertos 80 y 443 libres en el servidor, pon en `.env` `DOMAIN=<tu dominio>`. Sin dominio propio sirve `<ip-con-guiones>.sslip.io`, por ejemplo `162-243-162-154.sslip.io`. Después:

```bash
docker compose --profile https up -d
```

## Arranque rápido

```bash
cp .env.example .env
```

Completa en `.env`: `ADMIN_API_KEY`, `MASTER_KEY` y `ANTHROPIC_API_KEY`. Genera `MASTER_KEY` con:

```bash
openssl rand -base64 32
```

```bash
docker compose up --build
```

```bash
ADMIN_API_KEY=tu-clave ./scripts/demo.sh
```

Por defecto los anuncios van al **sandbox**. Para publicar de verdad, en `.env`:

```
ADS_META_URL=http://ads-meta:8000
ADS_GOOGLE_URL=http://ads-google:8000
```

Los assets de marca (logo, fondos, música) van en el volumen `media`, bajo `/data/assets/`.

## API (header `X-API-Key`)

| Método | Ruta | |
|---|---|---|
| POST | `/v1/tenants` | `{name, brand:{name, primary_color, secondary_color, logo_path, backgrounds[], music_path, tone}}` |
| GET | `/v1/tenants/{id}` | operador con sus licencias y cuentas |
| POST | `/v1/tenants/{id}/licenses` | `{jurisdiction, regulator, license_number, expires_at}` |
| PUT | `/v1/tenants/{id}/ad-accounts/{meta\|google}` | `{external_id, config, credentials, certified_countries[]}` |
| POST | `/v1/campaigns` | `{tenant_id, name, brief, countries[], platforms[], language, landing_url, daily_budget, currency, variants, age_min, auto_publish, activate_on_publish}` |
| GET | `/v1/campaigns?tenant_id=` · `/v1/campaigns/{id}` | detalle con creativos, videos, publicaciones, métricas y eventos |
| POST | `/v1/campaigns/{id}/approve` | aprobación humana (estado `review`) |
| POST | `/v1/campaigns/{id}/activate` · `/pause` | activa o pausa todos los anuncios en todas las plataformas |
| GET | `/media/videos/{campaign}/v{n}/{9x16\|1x1\|16x9}.mp4?key=` | previsualización |

### Credenciales por plataforma

**Meta**
- `credentials`: `{access_token, app_id?, app_secret?}`. Se recomienda el token de un *system user*.
- `config`: `{page_id, instagram_user_id?, region_keys?: {"CA-ON": "<key>"}, cta_type?, conversion_action_types?}`.

**Google**
- `credentials`: `{client_id, client_secret, refresh_token, login_customer_id?, developer_token?}` (el developer token es opcional: Google lo retiró en 2026 y el acceso depende del nivel del proyecto de Cloud). El refresh token necesita los scopes `adwords` y `youtube.upload`.
- `config`: `{business_name, logo_path, bidding?: "maximize_clicks"|"maximize_conversions", geo_target_constants?: {"CA-ON": "<id>"}}`.

## Compliance

Las reglas están en `services/compliance/rules.json`: edad mínima y avisos obligatorios por jurisdicción, y patrones
vetados en español, inglés y portugués (ganancias garantizadas, "sin riesgo", dinero fácil, recuperar pérdidas,
apelar a menores, éxito social, urgencia engañosa). El archivo se puede reemplazar con `RULES_FILE`.

**El catálogo base es un punto de partida, no asesoría legal**: cada operador debe verificar la regulación vigente.

## Desarrollo

```bash
cd services/compliance && go test ./...
```

```bash
cd services/orchestrator && go test ./...
```

Para trabajar sin gastar tokens de Claude, pon `CREATIVE_AI_OFFLINE=1`: genera guiones de plantilla.

## Estado y siguientes pasos

Funciona y está probado de punta a punta con Postgres, los servicios reales y el sandbox de anuncios:
generación → compliance → render → publicación → activación → optimización.

**Pendiente de validar con cuentas reales**: los conectores `ads-meta` y `ads-google` están escritos contra los SDK
oficiales (`facebook-business` 23+, `google-ads` 35 / API v26), pero aún no se ejecutaron contra cuentas de Meta o Google.

Siguientes pasos:
- Flujos OAuth para que cada operador conecte sus cuentas desde un panel web, en vez de pegar tokens.
- Panel web (revisión de videos, aprobación, métricas).
- Almacenamiento S3/MinIO en lugar del volumen compartido.
- Cola de eventos (NATS JetStream) si el volumen lo pide.
- Proveedor de video generativo opcional para piezas premium.
- Placement asset customization en Meta (9:16 para Reels/Stories y 1:1 para feed dentro del mismo anuncio).
- API keys por tenant y rate limiting.
