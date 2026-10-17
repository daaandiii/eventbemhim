#!/usr/bin/env bash
# guard_test.sh: uji pagar seed/demo-reset/post-seed (BL-13) tanpa docker dan tanpa reset
# sungguhan. Skrip demo disalin ke repo tiruan sementara (lib.sh menghitung root dari
# lokasinya), lalu COMPOSE diganti stub yang hanya mencatat argumen dan curl diganti stub
# GET /auth/config. Yang diuji: jalur penolakan (tidak ada satu pun perintah compose selain
# `ps`), petunjuk demo lokal, penolakan saat api berjalan masih DEMO_MODE=false, cadangan
# sebelum DROP, dan argumen yang diteruskan ke kontainer seed. Dijalankan oleh `make demo-guard-test` dan
# tes Go backend/cmd/seed (TestShellDemoGuards). Kode keluar 1 bila ada FAIL.
set -uo pipefail
unset DEMO_MODE CONFIRM DRY_RUN COMPOSE_PROJECT_NAME DEMO_EVENT_HOURS

SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
REPO="$WORK/repo"
mkdir -p "$REPO/scripts/demo"
cp "$SRC/lib.sh" "$SRC/reset.sh" "$SRC/seed.sh" "$SRC/post-seed.sh" "$REPO/scripts/demo/"
printf 'name: eventbemhim\nservices: {}\n' >"$REPO/docker-compose.yml"

export STUB_LOG="$WORK/compose.log"
cat >"$WORK/compose" <<'EOF'
#!/usr/bin/env bash
# Stub docker compose: catat argumen; tidak pernah menyentuh docker.
printf '%s\n' "$*" >>"$STUB_LOG"
case "$*" in
  ps\ *) exit 0 ;;
  *"SELECT 1 FROM pg_database"*) [ "${STUB_DB_EXISTS:-1}" = 1 ] && echo 1; exit 0 ;;
  *" pg_dump "*) [ "${STUB_PGDUMP_FAIL:-0}" = 1 ] && exit 1; printf 'PGDMP-tiruan'; exit 0 ;;
  *"--profile tools run"*) exit "${STUB_RUN_RC:-0}" ;;
esac
exit 1
EOF
chmod +x "$WORK/compose"
export COMPOSE="$WORK/compose"

# Stub curl: hanya GET .../auth/config (pemeriksaan DEMO_MODE api di seed.sh) yang dijawab, dari
# STUB_API_CONFIG; selain itu "tidak terjangkau". Tes tidak pernah menyentuh api sungguhan.
mkdir -p "$WORK/bin"
cat >"$WORK/bin/curl" <<'EOF'
#!/usr/bin/env bash
for a in "$@"; do
  case "$a" in
    */auth/config) [ -n "${STUB_API_CONFIG:-}" ] && { printf '%s' "$STUB_API_CONFIG"; exit 0; } ;;
  esac
done
exit 7
EOF
chmod +x "$WORK/bin/curl"
export PATH="$WORK/bin:$PATH"
unset STUB_API_CONFIG
HOST="$(hostname 2>/dev/null || uname -n)"
LOCAL_ENV=(DEMO_MODE=true PUBLIC_BASE_URL=http://localhost:3017)
PROD_ENV=(DEMO_MODE=true PUBLIC_BASE_URL=https://bemhim.dandi.biz.id)

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); printf 'PASS  %s\n' "$1"; }
fail() { FAIL=$((FAIL + 1)); printf 'FAIL  %s: %s\n' "$1" "$2"; }

# setup BARIS_ENV...: tulis .env repo tiruan; hapus penanda, cadangan, dan log stub.
setup() {
  if [ "$#" -gt 0 ]; then printf '%s\n' "$@" >"$REPO/.env"; else : >"$REPO/.env"; fi
  rm -rf "$REPO/.demo-host" "$REPO/artifacts"
  : >"$STUB_LOG"
}

# compose_calls: perintah compose selain `ps` (cek nama project) yang sempat dijalankan.
compose_calls() { grep -v '^ps ' "$STUB_LOG" || true; }

OUT=""
RC=0
# check NAMA KODE_HARAP POLA -- PERINTAH...: jalankan, cocokkan kode keluar dan pola keluaran.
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

# reject NAMA KODE_HARAP POLA -- PERINTAH...: seperti check, ditambah syarat tidak ada satu pun
# perintah compose (selain `ps`) yang sempat dijalankan.
reject() {
  local name="$1"
  check "$@" || return 1
  if [ -n "$(compose_calls)" ]; then
    fail "$name (tanpa compose)" "$(compose_calls | tr '\n' ';')"
    return 1
  fi
}

RESET="$REPO/scripts/demo/reset.sh"
SEED="$REPO/scripts/demo/seed.sh"
POST="$REPO/scripts/demo/post-seed.sh"

# --- demo-reset: jalur penolakan ---------------------------------------------
setup "${LOCAL_ENV[@]}"
reject "reset tanpa DEMO_MODE=true di baris perintah" 2 "DEMO_MODE=true CONFIRM" -- env CONFIRM="$HOST" bash "$RESET"

setup DEMO_MODE=false PUBLIC_BASE_URL=http://localhost:3017
reject "reset dengan DEMO_MODE=false di .env" 2 "DEMO_MODE di .env bukan true" -- env DEMO_MODE=true CONFIRM="$HOST" bash "$RESET"

setup PUBLIC_BASE_URL=http://localhost:3017
reject "reset tanpa DEMO_MODE di .env" 2 "DEMO_MODE tidak ada" -- env DEMO_MODE=true CONFIRM="$HOST" bash "$RESET"

setup DEMO_MODE=true DEMO_MODE=false PUBLIC_BASE_URL=http://localhost:3017
reject "reset dengan DEMO_MODE ganda (true lalu false)" 2 "bukan true" -- env DEMO_MODE=true CONFIRM="$HOST" bash "$RESET"

setup "${PROD_ENV[@]}"
reject "reset di host produksi tanpa penanda" 2 "bukan localhost" -- env DEMO_MODE=true CONFIRM="$HOST" bash "$RESET"

setup "${PROD_ENV[@]}"
echo "bukan-host-ini" >"$REPO/.demo-host"
reject "reset dengan penanda berisi host lain" 2 ".demo-host" -- env DEMO_MODE=true CONFIRM="$HOST" bash "$RESET"

setup "${PROD_ENV[@]}"
: >"$REPO/.demo-host"
reject "reset dengan penanda kosong" 2 ".demo-host" -- env DEMO_MODE=true CONFIRM="$HOST" bash "$RESET"

setup DEMO_MODE=true PUBLIC_BASE_URL=http://localhost.evil.test:3017
reject "reset dengan host menyamar localhost" 2 "bukan localhost" -- env DEMO_MODE=true CONFIRM="$HOST" bash "$RESET"

setup DEMO_MODE=true PUBLIC_BASE_URL=http://127.0.0.1@evil.test
reject "reset dengan userinfo menyamar 127.0.0.1" 2 "bukan localhost" -- env DEMO_MODE=true CONFIRM="$HOST" bash "$RESET"

setup DEMO_MODE=true PUBLIC_BASE_URL=http://localhost:3017 PUBLIC_BASE_URL=https://bemhim.dandi.biz.id
reject "reset dengan PUBLIC_BASE_URL ganda" 2 "bukan localhost" -- env DEMO_MODE=true CONFIRM="$HOST" bash "$RESET"

setup DEMO_MODE=true
reject "reset tanpa PUBLIC_BASE_URL" 2 "host: kosong" -- env DEMO_MODE=true CONFIRM="$HOST" bash "$RESET"

setup "${LOCAL_ENV[@]}"
reject "reset dengan CONFIRM=1" 2 "CONFIRM harus berisi nama host" -- env DEMO_MODE=true CONFIRM=1 bash "$RESET"

setup "${LOCAL_ENV[@]}"
reject "reset dengan CONFIRM host lain" 2 "CONFIRM harus berisi nama host" -- env DEMO_MODE=true CONFIRM=mesin-lain bash "$RESET"

# --- demo-reset: lolos pagar, tanpa reset sungguhan ----------------------------
setup "${LOCAL_ENV[@]}"
if check "reset DRY_RUN=1 lolos pagar" 0 "[dry-run] pg_dump -Fc eventbem" -- env DEMO_MODE=true CONFIRM="$HOST" DRY_RUN=1 bash "$RESET"; then
  [ -z "$(compose_calls)" ] || fail "reset DRY_RUN=1 tanpa compose" "$(compose_calls | tr '\n' ';')"
fi

setup "${PROD_ENV[@]}"
echo "$HOST" >"$REPO/.demo-host"
# Stub gagal pada `stop` (langkah 2) sehingga reset berhenti tepat setelah cadangan.
if check "reset lewat penanda: cadangan dibuat sebelum langkah destruktif" 1 "eventbem -> artifacts/backups/" -- \
  env DEMO_MODE=true CONFIRM="$HOST" bash "$RESET"; then
  n="$(find "$REPO/artifacts/backups" -name '*.dump' | wc -l | tr -d ' ')"
  [ "$n" = 2 ] || fail "dua berkas cadangan" "ada $n"
  for f in "$REPO"/artifacts/backups/*.dump; do
    [ "$(head -c 5 "$f")" = "PGDMP" ] || fail "isi cadangan $(basename "$f")" "bukan PGDMP"
    [ "$(ls -l "$f" | cut -c1-10)" = "-rw-------" ] || fail "mode cadangan $(basename "$f")" "$(ls -l "$f" | cut -c1-10)"
  done
  grep -q 'stop api worker absensi' "$STUB_LOG" || fail "urutan reset" "langkah stop tidak tercapai setelah cadangan"
  grep -q 'DROP DATABASE' "$STUB_LOG" && fail "reset berhenti sebelum DROP" "DROP terpanggil"
fi

setup "${LOCAL_ENV[@]}"
if check "reset dibatalkan bila pg_dump gagal" 1 "dibatalkan sebelum DROP" -- \
  env DEMO_MODE=true CONFIRM="$HOST" STUB_PGDUMP_FAIL=1 bash "$RESET"; then
  grep -qE 'stop |DROP DATABASE' "$STUB_LOG" && fail "pg_dump gagal tanpa langkah destruktif" "$(tr '\n' ';' <"$STUB_LOG")"
  [ -z "$(find "$REPO/artifacts" -name '*.dump*' 2>/dev/null)" ] || fail "pg_dump gagal tanpa sisa berkas" "ada berkas cadangan"
fi

# --- seed ---------------------------------------------------------------------
setup DEMO_MODE=false PUBLIC_BASE_URL=http://localhost:3017
reject "seed dengan DEMO_MODE=false" 2 "DEMO_MODE di .env bukan true" -- bash "$SEED" --seed-only

# Klon baru yang menyalin .env.example (DEMO_MODE=false, host lokal): langkah demo lokal dicetak.
setup DEMO_MODE=false PUBLIC_BASE_URL=http://localhost:3017
reject "seed lokal DEMO_MODE=false memberi langkah demo lokal" 2 "docker compose up -d api worker" -- bash "$SEED" --seed-only

setup PUBLIC_BASE_URL=http://127.0.0.1:3017
reject "seed lokal tanpa DEMO_MODE memberi langkah demo lokal" 2 "ubah DEMO_MODE=true di .env" -- bash "$SEED" --seed-only

# Host produksi: tidak pernah disarankan menyalakan DEMO_MODE.
setup DEMO_MODE=false PUBLIC_BASE_URL=https://bemhim.dandi.biz.id
if reject "seed host produksi DEMO_MODE=false" 2 "bukan true" -- bash "$SEED" --seed-only; then
  printf '%s' "$OUT" | grep -q "Demo lokal" && fail "host produksi tanpa saran DEMO_MODE" "$OUT"
fi

setup "${PROD_ENV[@]}"
reject "seed di host produksi tanpa penanda" 2 "bukan localhost" -- bash "$SEED" --seed-only

# api yang berjalan belum dibuat ulang setelah .env diubah (demo_mode=false): seed ditolak
# sebelum compose run, dengan petunjuk membuat ulang api.
setup "${LOCAL_ENV[@]}"
reject "seed ditolak bila api berjalan dengan DEMO_MODE=false" 2 "docker compose up -d api worker" -- \
  env STUB_API_CONFIG='{"turnstile_site_key":null,"google_enabled":false,"demo_mode":false}' bash "$SEED" --seed-only

setup "${LOCAL_ENV[@]}"
if check "seed lanjut bila api berjalan dengan DEMO_MODE=true" 0 "" -- \
  env STUB_API_CONFIG='{"turnstile_site_key": null, "google_enabled": false, "demo_mode": true}' bash "$SEED" --seed-only; then
  grep -q -- '--profile tools run' "$STUB_LOG" || fail "compose run setelah api demo_mode=true" "$(tr '\n' ';' <"$STUB_LOG")"
fi

# api versi lama (tanpa demo_mode) atau tidak terjangkau: pemeriksaan dilewati.
setup "${LOCAL_ENV[@]}"
if check "seed lanjut bila api versi lama tanpa demo_mode" 0 "" -- \
  env STUB_API_CONFIG='{"turnstile_site_key":null,"google_enabled":true}' bash "$SEED" --seed-only; then
  grep -q -- '--profile tools run' "$STUB_LOG" || fail "compose run untuk api versi lama" "$(tr '\n' ';' <"$STUB_LOG")"
fi

setup "${LOCAL_ENV[@]}"
if check "seed lokal meneruskan DEMO_MODE dan PUBLIC_BASE_URL" 0 "" -- bash "$SEED" --seed-only; then
  grep -q -- '--profile tools run --rm --no-deps -e DEMO_EVENT_HOURS=8 -e DEMO_MODE=true -e PUBLIC_BASE_URL=http://localhost:3017 seed' "$STUB_LOG" ||
    fail "argumen seed lokal" "$(tr '\n' ';' <"$STUB_LOG")"
  grep -q DEMO_HOST_VERIFIED "$STUB_LOG" && fail "seed lokal tanpa DEMO_HOST_VERIFIED" "terkirim"
fi

setup "${PROD_ENV[@]}"
echo "$HOST" >"$REPO/.demo-host"
if check "seed lewat penanda meneruskan DEMO_HOST_VERIFIED=1" 0 "" -- bash "$SEED" --seed-only; then
  grep -q -- '-e DEMO_HOST_VERIFIED=1 seed' "$STUB_LOG" || fail "argumen seed penanda" "$(tr '\n' ';' <"$STUB_LOG")"
fi

setup "${LOCAL_ENV[@]}"
check "seed gagal tidak ditelan" 3 "seed gagal" -- env STUB_RUN_RC=3 bash "$SEED" --seed-only

# --- post-seed ----------------------------------------------------------------
setup DEMO_MODE=false PUBLIC_BASE_URL=http://localhost:3017
reject "post-seed dengan DEMO_MODE=false" 2 "bukan true" -- bash "$POST" --check-only

echo
echo "Ringkasan: $PASS lulus, $FAIL gagal"
[ "$FAIL" = 0 ]
