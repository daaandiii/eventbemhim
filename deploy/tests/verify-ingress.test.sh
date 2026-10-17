#!/usr/bin/env bash
# Uji deploy/verify-ingress.sh dengan docker, compose, dan curl tiruan (tanpa Docker sungguhan).
#   bash deploy/tests/verify-ingress.test.sh
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
SCRIPT="$HERE/../verify-ingress.sh"
T="$(mktemp -d "${TMPDIR:-/tmp}/verify-ingress.XXXXXX")"
trap 'rm -rf "$T"' EXIT
FAILED=0

cat >"$T/compose" <<'EOF'
#!/usr/bin/env bash
case "$1" in
  ps) case " $FAKE_RUNNING " in *" $3 "*) echo "id-$3" ;; esac ;;
  logs) f="$FAKE_DIR/log-${!#}"; [ -f "$f" ] && cat "$f" ;;
  exec)
    case "${!#}" in
      http://api:8081/metrics) [ "${FAKE_INTERNAL_METRICS:-1}" = 1 ] && echo 'go_goroutines 12' || exit 1 ;;
      http://api:8080/metrics) [ "${FAKE_PUBLIC_METRICS:-0}" = 1 ] && echo 'go_goroutines 12' || exit 1 ;;
      *) exit 1 ;;
    esac
    ;;
esac
exit 0
EOF
cat >"$T/docker" <<'EOF'
#!/usr/bin/env bash
if [ "$1" = network ]; then
  f="$FAKE_DIR/net-${!#}"
  [ -f "$f" ] || exit 1
  cat "$f"
  exit 0
fi
if [ "$1" = inspect ]; then
  case "$3" in
    *NetworkSettings*) [ "$4" = id-gateway ] && printf '%s' "$FAKE_GW_UP_IP" ;;
    *'"EDGE_SUBNET"'*)
      case "$4" in
        id-api) printf '%s' "$FAKE_EDGE_API" ;;
        id-absensi) printf '%s' "$FAKE_EDGE_ABSENSI" ;;
      esac
      ;;
    *'"GW_TRUSTED_PROXY"'*) [ "$4" = id-gateway ] && printf '%s' "$FAKE_GW_TRUSTED" ;;
  esac
  exit 0
fi
exit 1
EOF
cat >"$T/curl" <<'EOF'
#!/usr/bin/env bash
# URL di luar FAKE_EXPECT_BASE (port gateway yang diharapkan) = tidak terjangkau.
case "${!#}" in "${FAKE_EXPECT_BASE:-http://127.0.0.1:3017}"/*) ;; *) printf '000'; exit 0 ;; esac
case "${!#}" in
  */gw-healthz) printf '200' ;;
  */metrics) printf '%s' "${FAKE_METRICS_CODE:-404}" ;;
  *) printf '000' ;;
esac
EOF
chmod +x "$T/compose" "$T/docker" "$T/curl"

# run NAMA HARAP_EXIT POLA... : jalankan skrip dengan state di $T/<nama>, cek exit dan pola keluaran.
run() {
  local name="$1" want="$2" out code p
  shift 2
  # ENV_FILE tiruan per skenario: uji tidak pernah membaca .env repo yang sebenarnya.
  out="$(env -u PROJECT -u BASE_URL -u COMPOSE_PROJECT_NAME -u GATEWAY_PORT ENV_FILE="$T/$name/env" \
    FAKE_DIR="$T/$name" COMPOSE="$T/compose" DOCKER="$T/docker" CURL="$T/curl" bash "$SCRIPT" 2>&1)"
  code=$?
  if [ "$code" != "$want" ]; then
    echo "GAGAL $name: exit $code, harap $want"
    echo "$out" | sed 's/^/    /'
    FAILED=$((FAILED + 1))
    return
  fi
  for p in "$@"; do
    if ! printf '%s\n' "$out" | grep -qF -- "$p"; then
      echo "GAGAL $name: keluaran tidak memuat: $p"
      echo "$out" | sed 's/^/    /'
      FAILED=$((FAILED + 1))
      return
    fi
  done
  echo "LULUS $name"
}

gwline() { printf '{"ts":"t","request_id":"r","client":"%s","method":"GET","uri":"/","status":200,"bytes":1,"request_time":0.001,"upstream":"","upstream_time":"","proto":"%s"}\n' "$1" "$2"; }

# ---- skenario sehat
mkdir -p "$T/sehat"
printf 'eventbemhim-gateway-1 172.30.17.3/24\nnginx-proxy 172.30.17.6/24\n' >"$T/sehat/net-eventbemhim_edge"
printf 'eventbemhim-gateway-1 172.30.18.2/24\neventbemhim-api-1 172.30.18.129/24\neventbemhim-web-1 172.30.18.130/24\neventbemhim-absensi-1 172.30.18.131/24\n' >"$T/sehat/net-eventbemhim_upstream"
echo '{"level":"INFO","msg":"proxy tepercaya X-Forwarded-For","edge_subnet":"172.30.18.2/32"}' >"$T/sehat/log-api"
{
  gwline 172.30.17.0/24 http
  gwline 36.68.12.0/24 http
  gwline 2001:448a:1020::/48 http
  gwline 162.158.88.0/24 http
} >"$T/sehat/log-gateway"
FAKE_RUNNING="gateway api absensi web" FAKE_GW_UP_IP=172.30.18.2 FAKE_GW_TRUSTED=172.30.17.1 \
  FAKE_EDGE_API=172.30.18.2/32 FAKE_EDGE_ABSENSI=172.30.18.2/32 \
  run sehat 0 "jaringan ingress hanya berisi gateway" "proxy depan/terhubung manual: nginx-proxy" \
  "api: proxy tepercaya = IP gateway (172.30.18.2/32)" "absensi: proxy tepercaya = IP gateway" \
  "GET /metrics lewat gateway = 404" "metrik api ada di listener internal :8081" \
  "IP asli sampai: 2 dari 4 permintaan (privat/smoke: 1, Cloudflare: 1)" "Ringkasan: 0 cek gagal"

# ---- skenario rusak: api di ingress, kepercayaan terlalu luas, /metrics terbuka, IP asli hilang
mkdir -p "$T/rusak"
printf 'eventbemhim-gateway-1 172.30.17.3/24\neventbemhim-api-1 172.30.17.5/24\nnginx-proxy 172.30.17.6/24\n' >"$T/rusak/net-eventbemhim_edge"
printf 'eventbemhim-gateway-1 172.30.18.2/24\neventbemhim-api-1 172.30.18.129/24\nalat-lain 172.30.18.140/24\n' >"$T/rusak/net-eventbemhim_upstream"
echo '{"level":"WARN","msg":"EDGE_SUBNET kosong: X-Forwarded-For diabaikan"}' >"$T/rusak/log-api"
{
  gwline 172.30.17.0/24 http
  gwline 162.158.88.0/24 http
  gwline 203.0.113.77 http
  echo '{"ts":"t","remote_addr":"203.0.113.77","proto":"http"}'
} >"$T/rusak/log-gateway"
FAKE_RUNNING="gateway api absensi" FAKE_GW_UP_IP=172.30.18.2 FAKE_GW_TRUSTED=172.30.17.1 \
  FAKE_EDGE_API=172.30.17.0/24 FAKE_EDGE_ABSENSI="" FAKE_METRICS_CODE=200 FAKE_PUBLIC_METRICS=1 FAKE_INTERNAL_METRICS=0 \
  run rusak 1 "service proyek masih di jaringan ingress eventbemhim-api-1" "kontainer asing di jaringan upstream: alat-lain" \
  "api: EDGE_SUBNET='172.30.17.0/24', harus '172.30.18.2/32'" "absensi: EDGE_SUBNET=''" \
  "log api: proxy tepercaya kosong/terlalu luas" "GET /metrics lewat gateway = 200, harus 404" \
  "metrik api tidak terbaca" "api masih menyajikan /metrics di port 8080" \
  "log gateway masih memuat remote_addr penuh" "1 baris log gateway memuat IP yang tidak terpotong" \
  "Ringkasan: 9 cek gagal"

# ---- skenario IP asli hilang (semua dari proxy/Cloudflare), sisanya sehat
mkdir -p "$T/tanpa-ip"
cp "$T/sehat/net-"* "$T/sehat/log-api" "$T/tanpa-ip/"
{
  gwline 172.30.17.0/24 http
  gwline 2606:4700:10::/48 http
} >"$T/tanpa-ip/log-gateway"
FAKE_RUNNING="gateway api absensi web" FAKE_GW_UP_IP=172.30.18.2 FAKE_GW_TRUSTED=172.30.17.1 \
  FAKE_EDGE_API=172.30.18.2/32 FAKE_EDGE_ABSENSI=172.30.18.2/32 \
  run tanpa-ip 1 "2 permintaan tanpa IP pengunjung asli (privat: 1, Cloudflare: 1)" "Ringkasan: 1 cek gagal"

# ---- skenario stack demo terpisah (BL-38): project dan port dari .env checkout demo, plus
# klien rentang uji beban 198.18.0.0/15 yang tidak dihitung sebagai pengunjung.
mkdir -p "$T/demo"
printf 'COMPOSE_PROJECT_NAME=eventbemhim-demo\nGATEWAY_PORT=3018\n' >"$T/demo/env"
printf 'eventbemhim-demo-gateway-1 172.30.27.3/24\n' >"$T/demo/net-eventbemhim-demo_edge"
printf 'eventbemhim-demo-gateway-1 172.30.28.2/24\neventbemhim-demo-api-1 172.30.28.129/24\neventbemhim-demo-web-1 172.30.28.130/24\neventbemhim-demo-absensi-1 172.30.28.131/24\n' >"$T/demo/net-eventbemhim-demo_upstream"
cp "$T/sehat/log-api" "$T/demo/"
{
  gwline 172.30.27.0/24 http
  gwline 198.18.7.0/24 http
  gwline 36.68.12.0/24 http
} >"$T/demo/log-gateway"
FAKE_EXPECT_BASE=http://127.0.0.1:3018 FAKE_RUNNING="gateway api absensi web" FAKE_GW_UP_IP=172.30.28.2 \
  FAKE_GW_TRUSTED=172.30.27.0/24 FAKE_EDGE_API=172.30.28.2/32 FAKE_EDGE_ABSENSI=172.30.28.2/32 \
  run demo 0 "Cek ingress eventbemhim-demo lewat http://127.0.0.1:3018" "edge: eventbemhim-demo-gateway-1" \
  "upstream: gateway 172.30.28.2 + web/api/absensi saja" "GET /gw-healthz = 200" \
  "1 permintaan dari rentang uji beban 198.18.0.0/15" "IP asli sampai: 1 dari 3 permintaan (privat/smoke: 1, Cloudflare: 0)" \
  "Ringkasan: 0 cek gagal"

# ---- skenario stack tidak berjalan
mkdir -p "$T/mati"
FAKE_RUNNING="" FAKE_GW_UP_IP="" FAKE_GW_TRUSTED="" FAKE_EDGE_API="" FAKE_EDGE_ABSENSI="" \
  run mati 2 "kontainer gateway/api tidak berjalan"

echo "verify-ingress.test: $FAILED skenario gagal"
[ "$FAILED" -eq 0 ]
