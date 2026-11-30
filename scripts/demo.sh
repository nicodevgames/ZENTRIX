#!/usr/bin/env bash
# Demo de punta a punta: crea un operador, registra su licencia y cuentas,
# lanza una campaña y espera a que quede publicada (en sandbox por defecto).
set -euo pipefail

API=${API:-http://localhost:8080}
KEY=${ADMIN_API_KEY:?exporta ADMIN_API_KEY}
H=(-H "X-API-Key: $KEY" -H "Content-Type: application/json")
j() { python3 -c "import sys,json; d=json.load(sys.stdin); print(eval(sys.argv[1], {'d': d}))" "$1"; }

echo "1) Operador (tenant)"
TENANT=$(curl -fsS "${H[@]}" -X POST "$API/v1/tenants" -d '{
  "name": "Casino Demo",
  "brand": {"name": "Casino Demo", "primary_color": "#1a0033", "secondary_color": "#d4af37", "tone": "elegante, emocionante"}
}' | j "d['id']")
echo "   tenant=$TENANT"

echo "2) Licencia MX"
curl -fsS "${H[@]}" -X POST "$API/v1/tenants/$TENANT/licenses" -d '{
  "jurisdiction": "MX", "regulator": "SEGOB", "license_number": "DGJS/DEMO/001", "expires_at": "2030-01-01T00:00:00Z"
}' >/dev/null

echo "3) Cuentas publicitarias (certificadas para MX)"
curl -fsS "${H[@]}" -X PUT "$API/v1/tenants/$TENANT/ad-accounts/meta" -d '{
  "external_id": "act_000", "config": {"page_id": "000"}, "credentials": {"access_token": "sandbox"}, "certified_countries": ["MX"]
}' >/dev/null
curl -fsS "${H[@]}" -X PUT "$API/v1/tenants/$TENANT/ad-accounts/google" -d '{
  "external_id": "000-000-0000", "config": {"business_name": "Casino Demo", "logo_path": "/data/assets/logo.png"},
  "credentials": {"developer_token": "x", "client_id": "x", "client_secret": "x", "refresh_token": "x"},
  "certified_countries": ["MX"]
}' >/dev/null

echo "4) Campaña (auto_publish=true)"
CAMP=$(curl -fsS "${H[@]}" -X POST "$API/v1/campaigns" -d "{
  \"tenant_id\": \"$TENANT\",
  \"name\": \"Lanzamiento casino en vivo\",
  \"brief\": {\"objetivo\": \"registros\", \"producto\": \"mesas de ruleta y blackjack en vivo\", \"oferta\": \"bono de bienvenida, aplican TyC\"},
  \"countries\": [\"MX\"], \"platforms\": [\"meta\", \"google\"], \"language\": \"es\",
  \"landing_url\": \"https://example.com/registro\", \"daily_budget\": 50, \"currency\": \"MXN\",
  \"variants\": 3, \"auto_publish\": true
}" | j "d['id']")
echo "   campaign=$CAMP"

echo "5) Esperando el pipeline (guiones -> compliance -> videos -> publicación)…"
for _ in $(seq 1 120); do
  STATUS=$(curl -fsS "${H[@]}" "$API/v1/campaigns/$CAMP" | j "d['campaign']['status']")
  printf "\r   estado: %-12s" "$STATUS"
  case "$STATUS" in live|review|rejected|failed) break ;; esac
  sleep 3
done
echo
REPORT=$(cat <<'PY'
import sys, json
d = json.load(sys.stdin)
c = d["campaign"]
print("   estado final:", c["status"], c["error"])
for cr in d["creatives"]:
    s = cr["script"]
    tag = "OK" if cr["approved"] else "RECHAZADA"
    print(f"   variante {cr['variant']} [{tag}] {s['angle']}: {s['headline']}")
    for fmt, v in (cr["videos"] or {}).items():
        print(f"      {fmt}: {v['path']}")
for p in d["publications"]:
    print(f"   {p['platform']:7} {p['status']:9} {p['external_ids']}")
PY
)
curl -fsS "${H[@]}" "$API/v1/campaigns/$CAMP" | python3 -c "$REPORT"
echo "   Ver un video: $API/media/videos/$CAMP/v0/9x16.mp4?key=\$ADMIN_API_KEY"
