#!/usr/bin/env bash
# Uji scripts/loadtest/run.sh dengan docker, compose, dan k6 tiruan: tidak ada beban dan tidak
# ada Docker sungguhan. Skrip disalin ke repo tiruan (pagar menghitung root dari lokasinya),
# jadi .env repo yang sebenarnya tidak pernah dibaca.
#   bash scripts/loadtest/tests/run.test.sh
set -uo pipefail
unset COMPOSE_PROJECT_NAME COMPOSE_FILE GATEWAY_PORT EDGE_SUBNET UPSTREAM_NET GW_TRUSTED_PROXY \
  PUBLIC_BASE_URL DEMO_MODE BASE_URL K6_RUNNER K6_BIN OUT_DIR RUN_ID PENGGUNA KONEKSI DEMO_PASSWORD

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
SRC="$HERE/../../.."
WORK="$(mktemp -d "${TMPDIR:-/tmp}/loadtest-run.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT
REPO="$WORK/eventbemhim-demo"
mkdir -p "$REPO/scripts/demo" "$REPO/deploy/demo" "$REPO/scripts/loadtest/lib"
cp "$SRC/scripts/demo/lib.sh" "$REPO/scripts/demo/"
cp "$SRC/deploy/demo/pagar.sh" "$REPO/deploy/demo/"
cp "$SRC/scripts/loadtest/run.sh" "$SRC/scripts/loadtest/auth.js" "$SRC/scripts/loadtest/gerbang.js" \
  "$SRC/scripts/loadtest/sse.js" "$REPO/scripts/loadtest/"
cp "$SRC/scripts/loadtest/lib/"* "$REPO/scripts/loadtest/lib/"
printf 'name: eventbemhim\nservices: {}\n' >"$REPO/docker-compose.yml"

PW="sandi-rahasia-uji-123"
export STUB_LOG="$WORK/calls.log" STUB_STATE="$WORK/state"
cat >"$WORK/compose" <<'EOF'
#!/usr/bin/env bash
printf 'compose %s\n' "$*" >>"$STUB_LOG"
case "$*" in
  "config --format json") printf '{"name":"%s"}\n' "${FAKE_NAME:-eventbemhim-demo}"; exit 0 ;;
  "config --images") echo "${FAKE_NAME:-eventbemhim-demo}/api:local"; exit 0 ;;
  "port gateway 8080") [ -n "${FAKE_PORT_OUT-127.0.0.1:3018}" ] && echo "${FAKE_PORT_OUT-127.0.0.1:3018}"; exit 0 ;;
  "ps -q") printf 'id-gateway\nid-api\nid-worker\nid-absensi\n'; exit 0 ;;
  ps\ -q\ *) echo "id-${!#}"; exit 0 ;;
esac
case "$*" in
  *"exec -T postgres psql"*"WITH sumber"*) echo "${FAKE_SIAPKAN:-120}" ;;
  *"exec -T postgres psql"*"SELECT count(*) FROM users"*) echo "${FAKE_SIAP:-120}" ;;
  *"exec -T postgres psql"*"WITH target"*) echo "120 3" ;;
esac
exit 0
EOF
cat >"$WORK/docker" <<'EOF'
#!/usr/bin/env bash
printf 'docker %s\n' "$*" >>"$STUB_LOG"
case "$1" in
  ps) [ "$2" = -a ] && [ -n "${FAKE_PROD_WD:-}" ] && echo "$FAKE_PROD_WD"; exit 0 ;;
  network) exit 0 ;;
  inspect)
    id="${!#}"
    n="$(cat "$STUB_STATE.$id" 2>/dev/null || echo 0)"
    echo $((n + 1)) >"$STUB_STATE.$id"
    if [ "id-${FAKE_RESTART_AFTER:-}" = "$id" ] && [ "$n" -ge 1 ]; then
      echo "1 true 2026-10-17T10:05:00Z"
    else
      echo "0 false 2026-10-17T09:00:00Z"
    fi
    exit 0
    ;;
  stats) echo "eventbemhim-demo-api-1 mem=50MiB/256MiB cpu=1.0%"; exit 0 ;;
  run)
    printf 'k6env DEMO_PASSWORD=%s BASE_URL=%s MODE=%s PENGGUNA=%s\n' "${DEMO_PASSWORD:+ada}" "${BASE_URL:-}" "${MODE:-}" "${PENGGUNA:-}" >>"$STUB_LOG"
    exit "${FAKE_K6_RC:-0}"
    ;;
esac
exit 1
EOF
cat >"$WORK/k6" <<'EOF'
#!/usr/bin/env bash
printf 'k6 %s\n' "$*" >>"$STUB_LOG"
printf 'k6env DEMO_PASSWORD=%s BASE_URL=%s MODE=%s SUMMARY_FILE=%s\n' "${DEMO_PASSWORD:+ada}" "${BASE_URL:-}" "${MODE:-}" "${SUMMARY_FILE:-}" >>"$STUB_LOG"
exit "${FAKE_K6_RC:-0}"
EOF
chmod +x "$WORK/compose" "$WORK/docker" "$WORK/k6"
export COMPOSE="$WORK/compose" DOCKER="$WORK/docker"
# Tanpa jq (mis. image alpine untuk uji bash 5): jq tiruan cukup untuk `.name // empty`.
if ! command -v jq >/dev/null 2>&1; then
  mkdir -p "$WORK/bin"
  printf '#!/bin/sh\nsed -n '"'"'s/.*"name":"\\([^"]*\\)".*/\\1/p'"'"'\n' >"$WORK/bin/jq"
  chmod +x "$WORK/bin/jq"
  PATH="$WORK/bin:$PATH"
fi
HOST="$(hostname 2>/dev/null || uname -n)"
RUN="$REPO/scripts/loadtest/run.sh"

SERVER_ENV=(
  COMPOSE_PROJECT_NAME=eventbemhim-demo
  COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml:deploy/demo/compose.demo.yml
  GATEWAY_PORT=3018
  PUBLIC_BASE_URL=https://demo-bemhim.dandi.biz.id
  DEMO_MODE=true
  "DEMO_PASSWORD=$PW"
)
MAC_ENV=(PUBLIC_BASE_URL=http://localhost:3017 DEMO_MODE=true "DEMO_PASSWORD=$PW")
PROD_ENV=(PUBLIC_BASE_URL=https://bemhim.dandi.biz.id DEMO_MODE=true "DEMO_PASSWORD=$PW")

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); printf 'PASS  %s\n' "$1"; }
fail() { FAIL=$((FAIL + 1)); printf 'FAIL  %s: %s\n' "$1" "$2"; }

# setup [penanda] BARIS_ENV...: .env tiruan; penanda=1 menulis .demo-host.
setup() {
  local marker="$1"
  shift
  printf '%s\n' "$@" >"$REPO/.env"
  rm -f "$REPO/.demo-host" "$STUB_STATE".*
  [ "$marker" = 1 ] && echo "$HOST" >"$REPO/.demo-host"
  : >"$STUB_LOG"
}

# effects: perintah yang membebani atau mengubah data (k6, docker run, psql).
effects() { grep -E '^(k6 |docker run|compose exec)' "$STUB_LOG" || true; }

OUT=""
RC=0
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
reject() {
  local name="$1"
  check "$@" || return 1
  if [ -n "$(effects)" ]; then
    fail "$name (tanpa beban/perubahan)" "$(effects | tr '\n' ';')"
    return 1
  fi
}

# --- pagar --------------------------------------------------------------------
setup 1 "${SERVER_ENV[@]}"
check "cek: stack demo server" 0 "target = gateway stack ini (127.0.0.1:3018)" -- env K6_RUNNER=docker bash "$RUN" cek

setup 0 "${PROD_ENV[@]}"
reject "tolak: checkout produksi (tanpa penanda, URL publik)" 2 "penanda .demo-host tidak ada" -- bash "$RUN" auth

setup 1 "${PROD_ENV[@]}"
reject "tolak: penanda ada tetapi project bukan eventbemhim-demo" 2 ".env harus memuat COMPOSE_PROJECT_NAME=eventbemhim-demo" -- bash "$RUN" auth

setup 1 "${SERVER_ENV[@]}"
reject "tolak: penanda tersalin ke folder kerja produksi" 2 "adalah folder kerja project produksi" -- \
  env FAKE_PROD_WD="$REPO" bash "$RUN" sse

setup 1 "${SERVER_ENV[@]}"
reject "tolak: BASE_URL port produksi" 2 "BASE_URL http://127.0.0.1:3017 bukan gateway stack ini (gateway stack ini: 127.0.0.1:3018)" -- \
  env BASE_URL=http://127.0.0.1:3017 bash "$RUN" auth

setup 1 "${SERVER_ENV[@]}"
reject "tolak: host publik lain (produksi)" 2 "host BASE_URL 'bemhim.dandi.biz.id' bukan host publik stack ini" -- \
  env BASE_URL=https://bemhim.dandi.biz.id bash "$RUN" auth

setup 1 "${SERVER_ENV[@]}"
reject "tolak: banyak-ip lewat URL publik" 2 "mode banyak-ip hanya lewat 127.0.0.1" -- \
  env BASE_URL=https://demo-bemhim.dandi.biz.id bash "$RUN" sse banyak-ip

setup 1 "${SERVER_ENV[@]}"
reject "tolak: gateway stack tidak berjalan" 2 "gateway stack ini tidak berjalan" -- env FAKE_PORT_OUT= bash "$RUN" gerbang

setup 1 "${SERVER_ENV[@]}"
reject "tolak: mode tidak dikenal" 2 "mode tidak dikenal: dua-ip" -- bash "$RUN" auth dua-ip

setup 1 "${SERVER_ENV[@]}"
reject "tolak: perintah tidak dikenal" 2 "perintah tidak dikenal: semua" -- bash "$RUN" semua

setup 0 "${MAC_ENV[@]}"
check "cek: demo lokal Mac (project eventbemhim, localhost)" 0 "target = gateway stack ini (127.0.0.1:3017)" -- \
  env FAKE_NAME=eventbemhim FAKE_PORT_OUT=127.0.0.1:3017 K6_RUNNER=docker bash "$RUN" cek

# --- persiapan akun uji -----------------------------------------------------------
setup 1 "${SERVER_ENV[@]}"
if check "siapkan: akun uji di DB demo" 0 "akun uji disiapkan: 120 baru, 120 siap" -- bash "$RUN" siapkan; then
  grep -q 'compose exec -T postgres psql -X -q -tA -v ON_ERROR_STOP=1 -U postgres -d eventbem -c WITH sumber' "$STUB_LOG" ||
    fail "argumen psql siapkan" "$(tr '\n' ';' <"$STUB_LOG")"
  printf '%s' "$OUT" | grep -qF "maksimal KONEKSI skenario sse = 360" || fail "batas koneksi sse" "$OUT"
fi

setup 1 "${SERVER_ENV[@]}"
check "siapkan: tanpa akun seed" 1 "tidak ada akun uji: jalankan seed demo dulu" -- env FAKE_SIAPKAN=0 FAKE_SIAP=0 bash "$RUN" siapkan

setup 1 "${SERVER_ENV[@]}"
check "bersihkan: akun uji tanpa sandi, sesi dicabut" 0 "akun uji dikembalikan tanpa sandi: 120; sesi refresh dicabut: 3" -- bash "$RUN" bersihkan

# --- menjalankan k6 ------------------------------------------------------------------
setup 1 "${SERVER_ENV[@]}"
if check "auth satu-ip lewat image k6" 0 "Hasil: semua ambang lulus" -- env K6_RUNNER=docker bash "$RUN" auth; then
  line="$(grep '^docker run' "$STUB_LOG")"
  for want in "--network host" "--read-only" "--cap-drop ALL" "-e DEMO_PASSWORD " "-e SUMMARY_FILE=/out/" \
    "grafana/k6:1.6.1@sha256:a5ad6bc089a08d77c3ec49f3db8c6fa7a148e4073efcac44c675dbaf3568d8e1 run --quiet --include-system-env-vars /scripts/auth.js"; do
    printf '%s' "$line" | grep -qF -- "$want" || fail "argumen docker run memuat '$want'" "$line"
  done
  grep -qx 'k6env DEMO_PASSWORD=ada BASE_URL=http://127.0.0.1:3018 MODE=satu-ip PENGGUNA=' "$STUB_LOG" ||
    fail "env k6" "$(grep k6env "$STUB_LOG")"
  printf '%s' "$OUT" | grep -qF "OK         api stabil" || fail "snapshot api stabil" "$OUT"
fi
grep -qF -- "$PW" "$STUB_LOG" && fail "sandi demo tidak pernah muncul di argumen perintah" "bocor"

setup 1 "${SERVER_ENV[@]}"
if check "auth banyak-ip meneruskan parameter" 0 "" -- env K6_RUNNER=docker PENGGUNA=50 bash "$RUN" auth banyak-ip; then
  grep -q -- '-e PENGGUNA' "$STUB_LOG" || fail "parameter PENGGUNA" "$(grep '^docker run' "$STUB_LOG")"
  grep -qx 'k6env DEMO_PASSWORD=ada BASE_URL=http://127.0.0.1:3018 MODE=banyak-ip PENGGUNA=50' "$STUB_LOG" ||
    fail "env k6 banyak-ip" "$(grep k6env "$STUB_LOG")"
fi

setup 1 "${SERVER_ENV[@]}"
check "sse: ambang terlewati diteruskan (99)" 99 "ada ambang yang terlewati" -- env K6_RUNNER=docker FAKE_K6_RC=99 bash "$RUN" sse

setup 1 "${SERVER_ENV[@]}"
check "api restart/OOM selama uji dilaporkan" 0 "PERINGATAN api berubah selama uji: restart 0 -> 1, OOMKilled=true" -- \
  env K6_RUNNER=docker FAKE_RESTART_AFTER=api bash "$RUN" gerbang

setup 1 "${SERVER_ENV[@]}"
if check "k6 lokal" 0 "" -- env K6_RUNNER=lokal K6_BIN="$WORK/k6" bash "$RUN" gerbang; then
  grep -qE "^k6 run --quiet --include-system-env-vars .*/scripts/loadtest/gerbang.js$" "$STUB_LOG" ||
    fail "argumen k6 lokal" "$(grep '^k6 ' "$STUB_LOG")"
  grep -qE '^k6env DEMO_PASSWORD=ada BASE_URL=http://127.0.0.1:3018 MODE=satu-ip SUMMARY_FILE=.*/artifacts/loadtest/.*-gerbang-satu-ip\.json$' "$STUB_LOG" ||
    fail "env k6 lokal" "$(grep k6env "$STUB_LOG")"
fi
grep -qF -- "$PW" "$STUB_LOG" && fail "sandi demo tidak muncul di argumen k6 lokal" "bocor"

echo
echo "Ringkasan: $PASS lulus, $FAIL gagal"
[ "$FAIL" = 0 ]
