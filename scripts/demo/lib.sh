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
  env_all "$1" | sed -n '1p'
}

# env_all KEY: semua nilai KEY di .env, satu per baris (kunci ganda ikut diperiksa pagar).
# Selalu berstatus 0 (aman di bawah set -e/pipefail) walau kunci tidak ada.
env_all() {
  { grep -E "^$1=" "$DEMO_ROOT/.env" 2>/dev/null || true; } | cut -d= -f2- | tr -d '\r' \
    | sed -e 's/^"//' -e 's/"$//' -e "s/^'//" -e "s/'\$//"
}

# ---------------------------------------------------------------------------
# Pagar instans demo (BL-13). Seed dan demo-reset hanya boleh berjalan bila
# DEMO_MODE di .env bernilai true DAN host demo terverifikasi: PUBLIC_BASE_URL
# di .env menunjuk localhost/127.0.0.1/::1, atau berkas penanda .demo-host di
# root repo (di-gitignore) berisi nama host mesin ini (`hostname > .demo-host`).
# Bila lolos lewat penanda, DEMO_HOST_VERIFIED=1 diteruskan ke kontainer seed.
# Pesan tolak tidak pernah mencetak isi .env selain host PUBLIC_BASE_URL.
# ---------------------------------------------------------------------------

# is_true NILAI: benar menurut strconv.ParseBool (sama dengan api dan seed).
is_true() {
  case "$1" in
    1 | t | T | true | TRUE | True) return 0 ;;
  esac
  return 1
}

# url_host URL: host URL dalam huruf kecil (tanpa skema, userinfo, port, path, kurung IPv6).
url_host() {
  local h="$1"
  case "$h" in *://*) h="${h#*://}" ;; *) printf ''; return 0 ;; esac
  h="${h%%/*}"
  h="${h%%\?*}"
  h="${h%%#*}"
  h="${h##*@}"
  case "$h" in
    \[*) h="${h#\[}"; h="${h%%\]*}" ;;
    *) h="${h%%:*}" ;;
  esac
  printf '%s' "$h" | tr '[:upper:]' '[:lower:]'
}

# machine_names: nama host mesin ini, lengkap dan pendek (satu per baris).
machine_names() {
  local full
  full="$(hostname 2>/dev/null || uname -n)"
  printf '%s\n%s\n' "$full" "${full%%.*}"
}

# is_this_host NAMA: 0 bila NAMA sama persis dengan nama host mesin ini (lengkap/pendek).
is_this_host() {
  local n
  [ -n "$1" ] || return 1
  while IFS= read -r n; do
    [ -n "$n" ] && [ "$n" = "$1" ] && return 0
  done <<<"$(machine_names)"
  return 1
}

DEMO_HOST_VERIFIED=0

# local_demo_hint: langkah untuk stack demo lokal (PUBLIC_BASE_URL localhost), mis. klon baru
# yang menyalin .env.example apa adanya. Hanya dicetak untuk host lokal: host lain (produksi)
# tidak pernah disarankan menyalakan DEMO_MODE.
local_demo_hint() {
  echo "         Demo lokal (PUBLIC_BASE_URL localhost): ubah DEMO_MODE=true di .env, buat ulang api dan"
  echo "         worker agar akun demo bisa masuk (docker compose up -d api worker), lalu ulangi perintah ini."
}

# demo_guard: 0 bila instans ini instans demo; selain itu cetak alasan dan 1.
demo_guard() {
  local vals v pubs host marker want all_local=1
  pubs="$(env_all PUBLIC_BASE_URL)"
  if [ -z "$pubs" ]; then
    all_local=0
    host=""
  else
    while IFS= read -r v; do
      host="$(url_host "$(printf '%s' "$v" | tr -d '[:space:]')")"
      case "$host" in
        localhost | 127.0.0.1 | ::1) ;;
        *) all_local=0; break ;;
      esac
    done <<<"$pubs"
  fi

  vals="$(env_all DEMO_MODE)"
  if [ -z "$vals" ]; then
    echo "ditolak: DEMO_MODE tidak ada di .env; seed dan demo-reset hanya untuk instans demo"
    if [ "$all_local" = 1 ]; then local_demo_hint; fi
    return 1
  fi
  while IFS= read -r v; do
    v="$(printf '%s' "$v" | tr -d '[:space:]')"
    if ! is_true "$v"; then
      echo "ditolak: DEMO_MODE di .env bukan true; instans ini bukan instans demo"
      if [ "$all_local" = 1 ]; then local_demo_hint; fi
      return 1
    fi
  done <<<"$vals"

  [ "$all_local" = 1 ] && return 0

  marker="$DEMO_ROOT/.demo-host"
  if [ -f "$marker" ]; then
    want="$(head -n 1 "$marker" | tr -d '[:space:]')"
    if is_this_host "$want"; then
      DEMO_HOST_VERIFIED=1
      return 0
    fi
    echo "ditolak: isi .demo-host bukan nama host mesin ini; buat ulang dengan 'hostname > .demo-host' hanya di mesin demo"
    return 1
  fi
  echo "ditolak: PUBLIC_BASE_URL di .env (host: ${host:-kosong}) bukan localhost/127.0.0.1 dan penanda .demo-host tidak ada"
  echo "         Seed dan demo-reset hanya untuk mesin demo, bukan instans dengan peserta nyata."
  return 1
}

# seed_env_args: argumen -e untuk kontainer seed (dipanggil SETELAH demo_guard lolos).
# Mengisi array SEED_ENV tanpa mencetak nilainya.
seed_env_args() {
  local pub
  SEED_ENV=(-e "DEMO_EVENT_HOURS=${DEMO_EVENT_HOURS:-8}" -e "DEMO_MODE=$(env_get DEMO_MODE | tr -d '[:space:]')")
  pub="$(env_get PUBLIC_BASE_URL | tr -d '[:space:]')"
  [ -n "$pub" ] && SEED_ENV+=(-e "PUBLIC_BASE_URL=$pub")
  [ "$DEMO_HOST_VERIFIED" = 1 ] && SEED_ENV+=(-e "DEMO_HOST_VERIFIED=1")
  return 0
}

# api_demo_mode: demo_mode menurut GET $API/auth/config dari api yang sedang berjalan ("true" atau
# "false"); kosong bila api tidak terjangkau atau versi lama tanpa field itu (pemeriksaan dilewati).
# Selalu berstatus 0 (aman di bawah set -e/pipefail). Tanpa jq.
api_demo_mode() {
  local out
  out="$(curl -sS --max-time 5 -H 'Accept: application/json' "$API/auth/config" 2>/dev/null)" || return 0
  printf '%s' "$out" | tr -d '[:space:]' | grep -oE '"demo_mode":(true|false)' | head -n 1 | cut -d: -f2 || true
  return 0
}

# Akun demo (sinkron dengan backend/cmd/seed/main.go demoUsers).
DEMO_ACCOUNTS=(
  "panitia.bem@example.com|Panitia BEM UNIPI (ketua)"
  "panitia.hima@example.com|Panitia HIMA TI (ketua)"
  "bendahara@example.com|Bendahara BEM UNIPI"
  "sekretaris@example.com|Sekretaris BEM UNIPI"
  "gerbang@example.com|Petugas gerbang BEM UNIPI"
  "anggota@example.com|Anggota BEM UNIPI (hanya lihat)"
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
