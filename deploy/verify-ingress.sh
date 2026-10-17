#!/usr/bin/env bash
# verify-ingress.sh: cek pascadeploy isolasi jaringan masuk dan IP asli klien (BL-77, BL-78).
# Jalankan di server dari root repo setelah setiap deploy (`docker compose up -d` atau
# scripts/ops/deploy.sh), lalu sekali lagi setelah ada trafik nyata (buka situs dari HP).
#
#   deploy/verify-ingress.sh             cek penuh, log gateway 30 menit terakhir
#   SINCE=2h deploy/verify-ingress.sh    jendela log lain
#
# Hanya membaca: docker network/inspect, log gateway dan api, HTTP ke gateway di 127.0.0.1, dan
# wget dari dalam kontainer gateway. Tidak pernah mencetak isi .env atau nilai rahasia
# (env kontainer dipilih per kunci di template docker, bukan dicetak utuh; dari .env repo hanya
# COMPOSE_PROJECT_NAME dan GATEWAY_PORT yang dibaca). COMPOSE_FILE di .env dihormati, jadi
# skrip yang sama berlaku untuk stack demo terpisah (deploy/demo, BL-38) dari checkout demo.
# Kompatibel bash 3.2 (macOS) dan bash 5.
#
# Exit: 0 = semua cek lulus (PERINGATAN boleh ada), 1 = ada cek GAGAL, 2 = prasyarat tidak ada.
set -uo pipefail

# Perintah bisa diganti untuk uji (deploy/tests/verify-ingress.test.sh).
COMPOSE="${COMPOSE:-docker compose}"
DOCKER="${DOCKER:-docker}"
CURL="${CURL:-curl}"
SINCE="${SINCE:-30m}"

cd "$(dirname "${BASH_SOURCE[0]}")/.." || exit 2

# env_file_get KEY: nilai terakhir KEY di .env repo (seperti compose), tanpa kutip.
ENV_FILE="${ENV_FILE:-.env}"
env_file_get() {
  [ -r "$ENV_FILE" ] || return 0
  { grep -E "^$1=" "$ENV_FILE" 2>/dev/null || true; } | tail -n 1 | cut -d= -f2- | tr -d '\r' |
    sed -e 's/^"//' -e 's/"$//' -e "s/^'//" -e "s/'\$//"
}
# Project dan port mengikuti compose: lingkungan shell, lalu .env, lalu bawaan produksi.
if [ -z "${PROJECT:-}" ]; then
  PROJECT="${COMPOSE_PROJECT_NAME:-$(env_file_get COMPOSE_PROJECT_NAME)}"
  PROJECT="${PROJECT:-eventbemhim}"
fi
if [ -z "${BASE_URL:-}" ]; then
  gw_port="${GATEWAY_PORT:-$(env_file_get GATEWAY_PORT)}"
  BASE_URL="http://127.0.0.1:${gw_port:-3017}"
fi

FAILS=0
ok() { printf 'OK         %s\n' "$*"; }
info() { printf 'INFO       %s\n' "$*"; }
warn() { printf 'PERINGATAN %s\n' "$*"; }
fail() {
  printf 'GAGAL      %s\n' "$*"
  FAILS=$((FAILS + 1))
}

# $COMPOSE/$DOCKER/$CURL sengaja tidak dikutip: nilainya bisa dua kata ("docker compose").
# shellcheck disable=SC2086
dc() { $COMPOSE "$@"; }
# shellcheck disable=SC2086
dk() { $DOCKER "$@"; }
# shellcheck disable=SC2086
http_code() { $CURL -s -o /dev/null -m 5 -w '%{http_code}' "$BASE_URL$1" 2>/dev/null || true; }

# cid SERVICE: ID kontainer service (kosong bila tidak berjalan).
cid() { dc ps -q "$1" 2>/dev/null | head -n 1; }

# env_of ID KEY: nilai satu variabel env kontainer. Template memilih KEY di dalam docker,
# sehingga variabel lain (rahasia) tidak pernah keluar dari docker inspect.
env_of() {
  dk inspect -f '{{range .Config.Env}}{{$kv := split . "="}}{{if eq (index $kv 0) "'"$2"'"}}{{index $kv 1}}{{end}}{{end}}' "$1" 2>/dev/null
}

# members NETWORK: "nama ip/prefix" per baris.
members() {
  dk network inspect -f '{{range .Containers}}{{.Name}} {{.IPv4Address}}{{"\n"}}{{end}}' "$1" 2>/dev/null | sed '/^[[:space:]]*$/d'
}

# between N LO HI: 0 bila LO <= N <= HI (bilangan bulat).
between() { [ "$1" -ge "$2" ] 2>/dev/null && [ "$1" -le "$3" ] 2>/dev/null; }

# is_internal CLIENT: 0 bila jaringan klien (format log gateway, mis. 203.0.113.0/24) privat/lokal.
is_internal() {
  case "$1" in
    10.* | 127.* | 192.168.* | 169.254.* | ::/* | f[cd]*:* | fe80:* | - | "") return 0 ;;
    172.*)
      local second="${1#172.}"
      between "${second%%.*}" 16 31
      return
      ;;
  esac
  return 1
}

# is_loadtest CLIENT: 0 bila jaringan klien dari rentang benchmark 198.18.0.0/15 (RFC 2544) yang
# dipakai uji beban scripts/loadtest lewat X-Real-IP; bukan pengunjung sungguhan.
is_loadtest() {
  case "$1" in
    198.18.* | 198.19.*) return 0 ;;
  esac
  return 1
}

# is_cloudflare CLIENT: 0 bila jaringan klien milik edge Cloudflare (cloudflare.com/ips),
# artinya proxy depan meneruskan IP Cloudflare, bukan CF-Connecting-IP pengunjung.
is_cloudflare() {
  case "$1" in
    2400:cb00:* | 2606:4700:* | 2803:f800:* | 2405:b500:* | 2405:8100:* | 2a06:98c[0-7]:* | 2c0f:f248:*) return 0 ;;
    *:*) return 1 ;;
  esac
  local a b c rest
  IFS=. read -r a b c rest <<EOF
$1
EOF
  case "$a.$b" in
    173.245) between "$c" 48 63 ;;
    103.21) between "$c" 244 247 ;;
    103.22) between "$c" 200 203 ;;
    103.31) between "$c" 4 7 ;;
    141.101) between "$c" 64 127 ;;
    108.162) between "$c" 192 255 ;;
    190.93) between "$c" 240 255 ;;
    188.114) between "$c" 96 111 ;;
    197.234) between "$c" 240 243 ;;
    198.41) between "$c" 128 255 ;;
    131.0) between "$c" 72 75 ;;
    162.158 | 162.159) return 0 ;;
    104.*) between "$b" 16 27 ;;
    172.*) between "$b" 64 71 ;;
    *) return 1 ;;
  esac
}

echo "== Cek ingress $PROJECT lewat $BASE_URL ($(date -u +%Y-%m-%dT%H:%M:%SZ), log $SINCE terakhir)"

GW="$(cid gateway)"
API="$(cid api)"
ABS="$(cid absensi)"
if [ -z "$GW" ] || [ -z "$API" ]; then
  fail "kontainer gateway/api tidak berjalan (docker compose ps)"
  echo "Ringkasan: $FAILS cek gagal"
  exit 2
fi

# ---- 1. Jaringan ingress (edge): hanya gateway dari proyek ini, plus proxy depan.
EDGE_NET="${PROJECT}_edge"
edge="$(members "$EDGE_NET")"
if [ -z "$edge" ]; then
  fail "jaringan $EDGE_NET tidak ditemukan"
else
  bad=""
  while read -r name addr; do
    case "$name" in
      "${PROJECT}-gateway-"*) ok "edge: $name $addr" ;;
      "${PROJECT}-"*) bad="$bad $name" ;;
      *) info "edge: proxy depan/terhubung manual: $name $addr" ;;
    esac
  done <<EOF
$edge
EOF
  if [ -n "$bad" ]; then
    fail "service proyek masih di jaringan ingress$bad (harus hanya gateway; jalankan docker compose up -d)"
  else
    ok "jaringan ingress hanya berisi gateway dari proyek ini"
  fi
fi

# ---- 2. Jaringan upstream: gateway (IP tetap) + web/api/absensi, tanpa kontainer asing.
UP_NET="${PROJECT}_upstream"
up="$(members "$UP_NET")"
GW_UP_IP="$(dk inspect -f '{{with index .NetworkSettings.Networks "'"$UP_NET"'"}}{{.IPAddress}}{{end}}' "$GW" 2>/dev/null)"
if [ -z "$up" ] || [ -z "$GW_UP_IP" ]; then
  fail "jaringan $UP_NET tidak ada atau gateway tidak terhubung ke sana"
else
  foreign=""
  while read -r name _; do
    case "$name" in
      "${PROJECT}-gateway-"* | "${PROJECT}-web-"* | "${PROJECT}-api-"* | "${PROJECT}-absensi-"*) ;;
      *) foreign="$foreign $name" ;;
    esac
  done <<EOF
$up
EOF
  if [ -n "$foreign" ]; then
    fail "kontainer asing di jaringan upstream:$foreign"
  else
    ok "upstream: gateway $GW_UP_IP + web/api/absensi saja"
  fi
fi

# ---- 3. Proxy tepercaya: gateway eksplisit, api/absensi = IP gateway saja.
gw_trust="$(env_of "$GW" GW_TRUSTED_PROXY)"
if [ -n "$gw_trust" ]; then
  info "gateway GW_TRUSTED_PROXY=$gw_trust"
else
  fail "GW_TRUSTED_PROXY kosong di kontainer gateway"
fi
for pair in "api:$API" "absensi:$ABS"; do
  svc="${pair%%:*}"
  id="${pair#*:}"
  if [ -z "$id" ]; then
    fail "$svc: kontainer tidak berjalan"
    continue
  fi
  trust="$(env_of "$id" EDGE_SUBNET)"
  if [ -n "$GW_UP_IP" ] && [ "$trust" = "$GW_UP_IP/32" ]; then
    ok "$svc: proxy tepercaya = IP gateway ($trust)"
  else
    fail "$svc: EDGE_SUBNET='${trust}', harus '${GW_UP_IP:-?}/32' (hanya IP gateway)"
  fi
done
api_line="$(dc logs --no-log-prefix --since 72h api 2>/dev/null | grep -m 1 -E 'proxy tepercaya|EDGE_SUBNET kosong' || true)"
case "$api_line" in
  *"EDGE_SUBNET kosong"* | *"lebih luas"*) fail "log api: proxy tepercaya kosong/terlalu luas" ;;
  *"proxy tepercaya"*) ok "log api mencatat proxy tepercaya saat start" ;;
  *) info "baris 'proxy tepercaya' tidak ada di log api 72 jam terakhir (versi lama atau log terpotong)" ;;
esac

# ---- 4. Endpoint: /metrics tertutup dari luar, ada di listener internal api.
code="$(http_code /gw-healthz)"
[ "$code" = "200" ] && ok "GET /gw-healthz = 200" || fail "GET /gw-healthz = ${code:-000}, harus 200"
code="$(http_code /metrics)"
[ "$code" = "404" ] && ok "GET /metrics lewat gateway = 404" || fail "GET /metrics lewat gateway = ${code:-000}, harus 404"
internal="$(dc exec -T gateway wget -q -T 5 -O - http://api:8081/metrics 2>/dev/null | grep -c '^go_goroutines' || true)"
[ "${internal:-0}" -ge 1 ] 2>/dev/null && ok "metrik api ada di listener internal :8081" || fail "metrik api tidak terbaca di http://api:8081/metrics"
if dc exec -T gateway wget -q -T 5 -O /dev/null http://api:8080/metrics >/dev/null 2>&1; then
  fail "api masih menyajikan /metrics di port 8080"
else
  ok "api tidak menyajikan /metrics di port 8080"
fi

# ---- 5. Log gateway: IP terpotong, IP asli sampai, proto.
logs="$(dc logs --no-log-prefix --since "$SINCE" gateway 2>/dev/null || true)"
if printf '%s\n' "$logs" | grep -q '"remote_addr":"'; then
  warn "log gateway masih memuat remote_addr penuh (image gateway lama di jendela ini)"
fi
clients="$(printf '%s\n' "$logs" | sed -n 's/.*"client":"\([^"]*\)".*/\1/p')"
total=0
real=0
internal_n=0
loadtest=0
cf=0
untruncated=0
while read -r c; do
  [ -n "$c" ] || continue
  total=$((total + 1))
  case "$c" in
    */24 | */48 | -) ;;
    *) untruncated=$((untruncated + 1)) ;;
  esac
  if is_internal "$c"; then
    internal_n=$((internal_n + 1))
  elif is_loadtest "$c"; then
    loadtest=$((loadtest + 1))
  elif is_cloudflare "$c"; then
    cf=$((cf + 1))
  else
    real=$((real + 1))
  fi
done <<EOF
$clients
EOF
[ "$untruncated" -eq 0 ] || fail "$untruncated baris log gateway memuat IP yang tidak terpotong"
[ "$loadtest" -eq 0 ] || info "$loadtest permintaan dari rentang uji beban 198.18.0.0/15 (scripts/loadtest), tidak dihitung sebagai pengunjung"
if [ "$total" -eq 0 ]; then
  warn "belum ada permintaan berformat baru di log gateway $SINCE terakhir; buka situs lalu ulangi"
elif [ "$real" -eq 0 ]; then
  fail "$total permintaan tanpa IP pengunjung asli (privat: $internal_n, Cloudflare: $cf); cek X-Real-IP di proxy depan (CF-Connecting-IP) dan GW_TRUSTED_PROXY"
else
  ok "IP asli sampai: $real dari $total permintaan (privat/smoke: $internal_n, Cloudflare: $cf)"
  [ "$cf" -eq 0 ] || warn "$cf permintaan tercatat dengan IP Cloudflare; pastikan proxy depan memakai CF-Connecting-IP"
fi
https="$(printf '%s\n' "$logs" | grep -c '"proto":"https"' || true)"
http="$(printf '%s\n' "$logs" | grep -c '"proto":"http"' || true)"
info "proto: http=$http https=$https (Cloudflare SSL Flexible = http, wajar)"

echo "Ringkasan: $FAILS cek gagal"
[ "$FAILS" -eq 0 ]
