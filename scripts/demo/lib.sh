#!/usr/bin/env bash
# lib.sh: helper bersama skrip demo (di-source, bukan dijalankan).
# Tidak pernah mencetak isi .env atau nilai rahasia.

DEMO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
BASE_URL="${BASE_URL:-http://127.0.0.1:3017}"
API="$BASE_URL/api/v1"
COMPOSE="${COMPOSE:-docker compose}"
EXPECTED_PROJECT="eventbemhim"

# env_get KEY: nilai dari .env (tanpa kutip); hanya untuk dipakai internal, jangan di-echo.
env_get() {
  grep -E "^$1=" "$DEMO_ROOT/.env" 2>/dev/null | head -1 | cut -d= -f2- \
    | sed -e 's/^"//' -e 's/"$//' -e "s/^'//" -e "s/'\$//"
}

# Akun demo (sinkron dengan backend/cmd/seed/main.go demoUsers).
DEMO_ACCOUNTS=(
  "panitia.bem@example.com|Panitia BEM UNIPI"
  "panitia.hima@example.com|Panitia HIMA TI"
  "peserta@example.com|Peserta (punya sertifikat Event D)"
  "peserta2@example.com|Peserta dua (tiket Event B belum tersinkron)"
)

DEMO_TMP="$(mktemp -d)"
trap 'rm -rf "$DEMO_TMP"' EXIT
BODY="$DEMO_TMP/body.json"
CODE=""

# req METHOD URL [TOKEN] [JSON] -> $CODE, body di $BODY
req() {
  local method="$1" url="$2" token="${3:-}" data="${4:-}"
  local args=(-sS -o "$BODY" -w '%{http_code}' --max-time 15 -X "$method" "$url" -H 'Accept: application/json')
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$data" ] && args+=(-H 'Content-Type: application/json' --data "$data")
  CODE="$(curl "${args[@]}" 2>/dev/null)" || CODE="000"
}
jb() { jq -r "$1" "$BODY" 2>/dev/null; }

# login EMAIL -> echo access token (sandi DEMO_PASSWORD dibaca dari .env, tidak dicetak).
# Dipanggil lewat $(...) sehingga berjalan di subshell: kode HTTP terakhir ditulis ke
# $DEMO_TMP/login_code untuk pesan galat di skrip induk. Mencoba ulang selama api/gateway
# belum siap (mis. sesaat setelah api di-restart, resolver gateway masih memakai IP lama).
login() {
  local pw i
  pw="$(env_get DEMO_PASSWORD)"
  for i in $(seq 1 15); do
    req POST "$API/auth/login" "" "$(jq -nc --arg e "$1" --arg p "$pw" '{email:$e,password:$p}')"
    case "$CODE" in
      000|502|503|504) sleep 2 ;;
      *) break ;;
    esac
  done
  echo "$CODE" > "$DEMO_TMP/login_code"
  [ "$CODE" = "200" ] && jb '.access_token'
}

# check_project: tolak bila nama project compose bukan eventbemhim.
check_project() {
  if [ -n "${COMPOSE_PROJECT_NAME:-}" ] && [ "$COMPOSE_PROJECT_NAME" != "$EXPECTED_PROJECT" ]; then
    echo "ditolak: COMPOSE_PROJECT_NAME=$COMPOSE_PROJECT_NAME (harus $EXPECTED_PROJECT)"; return 1
  fi
  if ! grep -qE "^name: ${EXPECTED_PROJECT}\$" "$DEMO_ROOT/docker-compose.yml"; then
    echo "ditolak: docker-compose.yml tidak bernama project $EXPECTED_PROJECT"; return 1
  fi
  local proj
  proj="$(cd "$DEMO_ROOT" && $COMPOSE ps --format '{{.Project}}' 2>/dev/null | sort -u | head -1)"
  if [ -n "$proj" ] && [ "$proj" != "$EXPECTED_PROJECT" ]; then
    echo "ditolak: project compose aktif = $proj (harus $EXPECTED_PROJECT)"; return 1
  fi
  return 0
}

# wait_healthy SERVICE... : tunggu sampai semua service healthy (maks ~180 dtk)
wait_healthy() {
  local svc state i
  for svc in "$@"; do
    for i in $(seq 1 90); do
      state="$(cd "$DEMO_ROOT" && $COMPOSE ps --format '{{.Service}}|{{.Health}}' 2>/dev/null | grep -E "^${svc}\|" | cut -d'|' -f2)"
      [ "$state" = "healthy" ] && break
      sleep 2
    done
    [ "$state" = "healthy" ] || { echo "service $svc tidak healthy (status: ${state:-tidak-ada})"; return 1; }
  done
}
