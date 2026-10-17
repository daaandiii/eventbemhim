#!/usr/bin/env bash
# Uji deploy/demo/stack.sh + pagar.sh (BL-38) dengan docker dan compose tiruan, tanpa Docker
# sungguhan. Skrip disalin ke repo tiruan sementara (pagar menghitung root dari lokasinya), jadi
# .env repo yang sebenarnya tidak pernah dibaca. Yang diuji: jalur penolakan (tanpa satu pun
# perintah yang mengubah apa pun), argumen seed, urutan reset, dan pemeriksaan isolasi.
#   bash deploy/tests/demo-stack.test.sh
set -uo pipefail
unset COMPOSE_PROJECT_NAME COMPOSE_FILE GATEWAY_PORT EDGE_SUBNET UPSTREAM_NET GW_TRUSTED_PROXY \
  PUBLIC_BASE_URL DEMO_MODE TRIPAY_BASE_URL MAIL_DELIVERY CONFIRM BASE_URL DEMO_EVENT_HOURS

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
SRC="$HERE/../.."
WORK="$(mktemp -d "${TMPDIR:-/tmp}/demo-stack.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT
REPO="$WORK/eventbemhim-demo"
PROD="$WORK/eventbemhim"
mkdir -p "$REPO/scripts/demo" "$REPO/deploy/demo" "$PROD"
cp "$SRC/scripts/demo/lib.sh" "$REPO/scripts/demo/"
cp "$SRC/deploy/demo/pagar.sh" "$SRC/deploy/demo/stack.sh" "$SRC/deploy/demo/compose.demo.yml" "$REPO/deploy/demo/"
printf 'name: eventbemhim\nservices: {}\n' >"$REPO/docker-compose.yml"
# post-seed tiruan: catat BASE_URL dan argumen.
cat >"$REPO/scripts/demo/post-seed.sh" <<'EOF'
printf 'post-seed BASE_URL=%s %s\n' "${BASE_URL:-}" "$*" >>"$STUB_LOG"
EOF
printf 'PUBLIC_BASE_URL=https://bemhim.dandi.biz.id\n' >"$PROD/.env"

export STUB_LOG="$WORK/calls.log"
export FAKE_NETS="$WORK/nets"
cat >"$WORK/compose" <<'EOF'
#!/usr/bin/env bash
printf 'compose %s\n' "$*" >>"$STUB_LOG"
case "$*" in
  "config --format json") printf '{"name":"%s"}\n' "${FAKE_NAME:-eventbemhim-demo}"; exit 0 ;;
  "config --images")
    for i in ${FAKE_IMAGES:-eventbemhim-demo/api:local eventbemhim-demo/gateway:local postgres:18.6-alpine3.24}; do echo "$i"; done
    exit 0
    ;;
  ps\ --format*) for s in gateway api worker absensi; do echo "$s|healthy"; done; exit 0 ;;
  *"--profile tools run"*) exit "${STUB_RUN_RC:-0}" ;;
esac
exit 0
EOF
cat >"$WORK/docker" <<'EOF'
#!/usr/bin/env bash
printf 'docker %s\n' "$*" >>"$STUB_LOG"
case "$1 $2" in
  "ps -a") [ -n "${FAKE_PROD_WD:-}" ] && echo "$FAKE_PROD_WD"; exit 0 ;;
  "ps --filter") [ -n "${FAKE_PORT_PROJECTS:-}" ] && echo "$FAKE_PORT_PROJECTS"; exit 0 ;;
  "network ls") cut -d' ' -f1 "$FAKE_NETS" 2>/dev/null; exit 0 ;;
  "network inspect") awk -v n="${!#}" '$1 == n { print $2 " " }' "$FAKE_NETS" 2>/dev/null; exit 0 ;;
  "volume inspect")
    case " ${FAKE_VOL_MISSING:-} " in *" ${!#} "*) exit 1 ;; esac
    printf '%s' "${FAKE_VOL_LABEL:-eventbemhim-demo}"
    exit 0
    ;;
  "volume rm") exit "${FAKE_VOLRM_RC:-0}" ;;
esac
exit 1
EOF
chmod +x "$WORK/compose" "$WORK/docker"
export COMPOSE="$WORK/compose" DOCKER="$WORK/docker"
# curl tiruan (api_demo_mode di lib.sh): catat URL; jawab FAKE_AUTH_CONFIG atau gagal sambung.
mkdir -p "$WORK/bin"
cat >"$WORK/bin/curl" <<'EOF'
#!/usr/bin/env bash
printf 'curl %s\n' "${!#}" >>"$STUB_LOG"
[ -n "${FAKE_AUTH_CONFIG:-}" ] || exit 7
printf '%s' "$FAKE_AUTH_CONFIG"
EOF
chmod +x "$WORK/bin/curl"
# Tanpa jq (mis. image alpine untuk uji bash 5): jq tiruan cukup untuk `.name // empty`.
if ! command -v jq >/dev/null 2>&1; then
  printf '#!/bin/sh\nsed -n '"'"'s/.*"name":"\\([^"]*\\)".*/\\1/p'"'"'\n' >"$WORK/bin/jq"
  chmod +x "$WORK/bin/jq"
fi
PATH="$WORK/bin:$PATH"
HOST="$(hostname 2>/dev/null || uname -n)"
STACK="$REPO/deploy/demo/stack.sh"

GOOD_ENV=(
  COMPOSE_PROJECT_NAME=eventbemhim-demo
  COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml:deploy/demo/compose.demo.yml
  GATEWAY_PORT=3018
  EDGE_SUBNET=172.30.27.0/24
  UPSTREAM_NET=172.30.28
  GW_TRUSTED_PROXY=172.30.27.0/24
  PUBLIC_BASE_URL=https://demo-bemhim.dandi.biz.id
  DEMO_MODE=true
  TRIPAY_BASE_URL=https://tripay.co.id/api-sandbox
  MAIL_DELIVERY=log
)
PROD_NETS='eventbemhim_edge 172.30.17.0/24
eventbemhim_upstream 172.30.18.0/24
bridge 172.17.0.0/16
eventbemhim-demo_edge 172.30.27.0/24'

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); printf 'PASS  %s\n' "$1"; }
fail() { FAIL=$((FAIL + 1)); printf 'FAIL  %s: %s\n' "$1" "$2"; }

# setup [KEY=VAL...]: .env tiruan = GOOD_ENV dengan penggantian; "-KEY" menghapus kunci,
# "+KEY=VAL" menambah baris tanpa menghapus yang lama (kunci ganda).
setup() {
  local kv k skip line
  : >"$REPO/.env"
  for line in "${GOOD_ENV[@]}"; do
    k="${line%%=*}"
    skip=0
    for kv in "$@"; do
      case "$kv" in "-$k" | "$k="*) skip=1 ;; esac
    done
    [ "$skip" = 1 ] || echo "$line" >>"$REPO/.env"
  done
  for kv in "$@"; do
    case "$kv" in
      -*) ;;
      +*) echo "${kv#+}" >>"$REPO/.env" ;;
      *) echo "$kv" >>"$REPO/.env" ;;
    esac
  done
  echo "$HOST" >"$REPO/.demo-host"
  printf '%s\n' "$PROD_NETS" >"$FAKE_NETS"
  : >"$STUB_LOG"
}

# mutations: perintah yang mengubah sesuatu (selain baca: config, ps, inspect, ls, curl GET).
mutations() {
  grep -vE '^compose (config |ps --format)|^docker (ps |network |volume inspect)|^curl ' "$STUB_LOG" || true
}

OUT=""
RC=0
# check NAMA KODE POLA -- PERINTAH...
check() {
  local name="$1" want="$2" pat="$3"
  shift 4
  OUT="$("$@" 2>&1)"
  RC=$?
  if [ "$RC" != "$want" ]; then
    fail "$name" "kode keluar $RC, harap $want; keluaran: $OUT"
    return 1
  fi
  if [ -n "$pat" ] && ! printf '%s' "$OUT" | grep -qF -- "$pat"; then
    fail "$name" "keluaran tidak memuat '$pat': $OUT"
    return 1
  fi
  pass "$name"
}

# reject NAMA KODE POLA -- PERINTAH...: seperti check, plus tanpa satu pun perintah pengubah.
reject() {
  local name="$1"
  check "$@" || return 1
  if [ -n "$(mutations)" ]; then
    fail "$name (tanpa perubahan)" "$(mutations | tr '\n' ';')"
    return 1
  fi
}

# --- fungsi CIDR pagar ------------------------------------------------------------
# cidr KODE_HARAP EKSPRESI: jalankan fungsi pagar.sh di subshell repo tiruan.
cidr() {
  local want="$1" expr="$2" rc
  (cd "$REPO" && bash -c "source deploy/demo/pagar.sh && $expr") >/dev/null 2>&1
  rc=$?
  if [ "$rc" = "$want" ]; then pass "cidr: $expr"; else fail "cidr: $expr" "kode $rc, harap $want"; fi
}
setup
cidr 0 'pg_cidr_overlap 172.30.27.0/24 172.30.0.0/16'
cidr 1 'pg_cidr_overlap 172.30.27.0/24 172.30.28.0/24'
cidr 0 'pg_cidr_overlap 172.30.27.9 172.30.27.0/24'
cidr 0 'pg_cidr_within 172.30.27.1 172.30.27.0/24'
cidr 1 'pg_cidr_within 172.30.0.0/16 172.30.27.0/24'
cidr 1 'pg_cidr_overlap 172.30.27.0/33 172.30.27.0/24'
cidr 1 'pg_cidr_overlap fd00::/64 172.30.27.0/24'
cidr 0 '[ "$(pg_ip2int 010.0.0.1)" = 167772161 ]'
cidr 1 'pg_ip2int 1.2.3'
cidr 1 'pg_ip2int 1.2.3.256'

# --- cek -----------------------------------------------------------------------
setup
if check "cek: konfigurasi demo benar" 0 "Ringkasan: 0 cek gagal" -- bash "$STACK" cek; then
  [ -z "$(mutations)" ] || fail "cek tanpa perubahan" "$(mutations | tr '\n' ';')"
fi

setup -COMPOSE_PROJECT_NAME
reject "cek: .env tanpa COMPOSE_PROJECT_NAME" 1 ".env harus memuat COMPOSE_PROJECT_NAME=eventbemhim-demo" -- bash "$STACK" cek

setup GATEWAY_PORT=3017
reject "cek: port produksi" 1 "GATEWAY_PORT=3017 sama dengan port produksi" -- bash "$STACK" cek

setup
reject "cek: port dipakai project lain" 1 "port 3018 sudah dipakai kontainer project lain: proyek-lain" -- \
  env FAKE_PORT_PROJECTS=proyek-lain bash "$STACK" cek

setup EDGE_SUBNET=172.30.17.0/24 GW_TRUSTED_PROXY=172.30.17.1
reject "cek: subnet edge produksi" 1 "EDGE_SUBNET=172.30.17.0/24 sama dengan jaringan edge produksi" -- bash "$STACK" cek

setup
echo 'proyeklain_default 172.30.0.0/16' >>"$FAKE_NETS"
reject "cek: subnet beririsan jaringan Docker lain" 1 "UPSTREAM_NET=172.30.28 beririsan dengan jaringan Docker proyeklain_default (172.30.0.0/16)" -- \
  bash "$STACK" cek

setup UPSTREAM_NET=172.30.27
reject "cek: upstream beririsan dengan edge demo" 1 "UPSTREAM_NET=172.30.27 beririsan dengan EDGE_SUBNET=172.30.27.0/24" -- bash "$STACK" cek

setup GW_TRUSTED_PROXY=172.30.17.1
reject "cek: proxy tepercaya di luar subnet edge" 1 "GW_TRUSTED_PROXY=172.30.17.1 di luar EDGE_SUBNET=172.30.27.0/24" -- bash "$STACK" cek

setup GW_TRUSTED_PROXY=172.30.0.0/16
reject "cek: proxy tepercaya lebih luas dari subnet edge" 1 "GW_TRUSTED_PROXY=172.30.0.0/16 di luar EDGE_SUBNET" -- bash "$STACK" cek

setup COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml
reject "cek: COMPOSE_FILE tanpa overlay demo" 1 "COMPOSE_FILE harus memuat deploy/demo/compose.demo.yml" -- bash "$STACK" cek

setup PUBLIC_BASE_URL=https://bemhim.dandi.biz.id
reject "cek: host publik produksi" 1 "PUBLIC_BASE_URL demo memakai host produksi (bemhim.dandi.biz.id)" -- \
  env FAKE_PROD_WD="$PROD" bash "$STACK" cek

setup +EDGE_SUBNET=172.30.29.0/24
reject "cek: kunci ganda di .env" 1 "EDGE_SUBNET wajib diisi satu kali" -- bash "$STACK" cek

setup TRIPAY_BASE_URL=https://tripay.co.id/api
check "cek: Tripay produksi di .env hanya peringatan (overlay memaksa sandbox)" 0 "overlay demo tetap memaksa sandbox" -- bash "$STACK" cek

# --- pagar perintah pengubah ----------------------------------------------------------
setup -COMPOSE_PROJECT_NAME
reject "up: ditolak tanpa COMPOSE_PROJECT_NAME" 2 "ditolak:" -- bash "$STACK" up

setup
reject "up: ditolak bila shell menimpa project" 2 "COMPOSE_PROJECT_NAME di lingkungan shell = 'eventbemhim'" -- \
  env COMPOSE_PROJECT_NAME=eventbemhim bash "$STACK" up

setup
reject "up: ditolak di folder kerja produksi" 2 "adalah folder kerja project produksi" -- \
  env FAKE_PROD_WD="$REPO" bash "$STACK" up

setup
reject "up: ditolak bila compose merender project produksi" 2 "compose merender project 'eventbemhim'" -- \
  env FAKE_NAME=eventbemhim bash "$STACK" up

setup
reject "up: ditolak bila image bernama image produksi" 2 "image stack demo bernama image produksi (eventbemhim/api:local)" -- \
  env FAKE_IMAGES="eventbemhim/api:local postgres:18" bash "$STACK" up

setup GATEWAY_PORT=3017
reject "up: ditolak cek isolasi" 2 "cek isolasi gagal" -- bash "$STACK" up

setup DEMO_MODE=false
reject "up: ditolak DEMO_MODE=false" 2 "DEMO_MODE di .env bukan true" -- bash "$STACK" up

setup
rm -f "$REPO/.demo-host"
reject "seed: ditolak tanpa penanda .demo-host" 2 "penanda .demo-host tidak ada" -- bash "$STACK" seed

setup -COMPOSE_PROJECT_NAME
reject "stop: ditolak tanpa project demo (stop bisa mengenai produksi)" 2 "ditolak:" -- bash "$STACK" stop

setup
reject "reset: ditolak tanpa CONFIRM" 2 "Ulangi dengan CONFIRM=eventbemhim-demo" -- bash "$STACK" reset
[ -s "$STUB_LOG" ] && fail "reset tanpa CONFIRM tidak memanggil docker sama sekali" "$(tr '\n' ';' <"$STUB_LOG")"

setup
reject "reset: ditolak CONFIRM salah" 2 "Ulangi dengan CONFIRM=eventbemhim-demo" -- env CONFIRM=1 bash "$STACK" reset

setup
reject "hapus: ditolak tanpa CONFIRM" 2 "Ulangi dengan CONFIRM=eventbemhim-demo" -- bash "$STACK" hapus

# --- jalur lolos ---------------------------------------------------------------------------
setup
if check "up: lolos pagar" 0 "" -- bash "$STACK" up; then
  grep -qx 'compose up -d --build' "$STUB_LOG" || fail "argumen up" "$(tr '\n' ';' <"$STUB_LOG")"
fi

setup
if check "seed: meneruskan DEMO_MODE, URL, penanda; self-check longgar di port demo" 0 "" -- bash "$STACK" seed; then
  grep -qF -- 'compose --profile tools run --rm --no-deps -e DEMO_EVENT_HOURS=8 -e DEMO_MODE=true -e PUBLIC_BASE_URL=https://demo-bemhim.dandi.biz.id -e DEMO_HOST_VERIFIED=1 seed' "$STUB_LOG" ||
    fail "argumen seed" "$(tr '\n' ';' <"$STUB_LOG")"
  grep -qx 'post-seed BASE_URL=http://127.0.0.1:3018 --lenient' "$STUB_LOG" || fail "post-seed longgar" "$(tr '\n' ';' <"$STUB_LOG")"
fi

setup
if check "seed --seed-only: tanpa self-check" 0 "" -- bash "$STACK" seed --seed-only; then
  grep -q '^post-seed' "$STUB_LOG" && fail "seed-only tanpa post-seed" "post-seed terpanggil"
fi

setup
check "seed: kegagalan seed diteruskan" 3 "seed gagal (kode keluar 3)" -- env STUB_RUN_RC=3 bash "$STACK" seed

setup
if reject "seed: ditolak bila api demo masih DEMO_MODE=false" 2 "api demo masih memakai DEMO_MODE=false" -- \
  env FAKE_AUTH_CONFIG='{"turnstile_site_key":null,"google_enabled":false,"demo_mode":false}' bash "$STACK" seed; then
  grep -qx 'curl http://127.0.0.1:3018/api/v1/auth/config' "$STUB_LOG" || fail "api_demo_mode ke port demo" "$(tr '\n' ';' <"$STUB_LOG")"
fi

setup
if check "reset: urutan hapus kontainer, hapus volume, up, seed, self-check ketat" 0 "" -- env CONFIRM=eventbemhim-demo bash "$STACK" reset; then
  order="$(grep -E '^compose (rm|up)|^docker volume rm|^compose --profile tools run|^post-seed' "$STUB_LOG" | sed -E 's/ -e .*//' | tr '\n' ';')"
  want='compose rm --stop --force;docker volume rm eventbemhim-demo_pgdata;docker volume rm eventbemhim-demo_absensidata;docker volume rm eventbemhim-demo_rabbitmqdata;compose up -d;compose --profile tools run --rm --no-deps;post-seed BASE_URL=http://127.0.0.1:3018 ;'
  [ "$order" = "$want" ] || fail "urutan reset" "$order"
fi

setup
if check "reset: dibatalkan bila volume milik project lain" 1 "berlabel project 'eventbemhim'" -- \
  env CONFIRM=eventbemhim-demo FAKE_VOL_LABEL=eventbemhim bash "$STACK" reset; then
  grep -qE '^docker volume rm|^compose up' "$STUB_LOG" && fail "reset berhenti sebelum hapus volume/up" "$(tr '\n' ';' <"$STUB_LOG")"
fi

setup
if check "reset: volume yang belum ada dilewati" 0 "eventbemhim-demo_absensidata belum ada" -- \
  env CONFIRM=eventbemhim-demo FAKE_VOL_MISSING=eventbemhim-demo_absensidata bash "$STACK" reset; then
  grep -q 'docker volume rm eventbemhim-demo_absensidata' "$STUB_LOG" && fail "volume tidak ada tidak dihapus" "terpanggil"
fi

setup
if check "hapus: down dengan volume setelah CONFIRM" 0 "" -- env CONFIRM=eventbemhim-demo bash "$STACK" hapus; then
  grep -qx 'compose down --volumes --remove-orphans' "$STUB_LOG" || fail "argumen hapus" "$(tr '\n' ';' <"$STUB_LOG")"
fi

setup
check "perintah tidak dikenal" 2 "perintah tidak dikenal: naikkan" -- bash "$STACK" naikkan

echo
echo "Ringkasan: $PASS lulus, $FAIL gagal"
[ "$FAIL" = 0 ]
