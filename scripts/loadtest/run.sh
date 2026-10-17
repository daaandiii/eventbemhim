#!/usr/bin/env bash
# run.sh: menjalankan skenario uji beban k6 (BL-39) terhadap STACK DEMO lewat image grafana/k6
# (atau k6 lokal). Tidak pernah terhadap produksi: pagar instans demo jalur A, pagar stack demo
# terpisah (deploy/demo/pagar.sh) bila di host bersama, dan pagar target (BASE_URL harus gateway
# atau host publik stack yang sama). Panduan dan cara membaca hasil: scripts/loadtest/README.md.
#
#   scripts/loadtest/run.sh cek                        pagar dan target saja, tanpa beban
#   scripts/loadtest/run.sh siapkan                    akun peserta001..120 di DB demo bisa login (sandi DEMO_PASSWORD)
#   scripts/loadtest/run.sh auth [satu-ip|banyak-ip]   skenario A: lonjakan daftar akun lalu login
#   scripts/loadtest/run.sh gerbang                    skenario B: 2-4 gerbang x 30 pindaian/menit
#   scripts/loadtest/run.sh sse [satu-ip|banyak-ip]    skenario C: 300 koneksi SSE + probe API
#   scripts/loadtest/run.sh bersihkan                  akun uji kembali tanpa sandi, sesinya dicabut
#
# Env opsional: BASE_URL (bawaan http://127.0.0.1:<GATEWAY_PORT di .env, atau 3017>), K6_RUNNER
# (docker|lokal), K6_IMAGE, OUT_DIR (artifacts/loadtest), RUN_ID, dan parameter skenario (README).
# Kode keluar: 0 lulus, 99 ada ambang k6 terlewati, 2 pagar menolak, lainnya galat.
set -uo pipefail

LT_USER_BASE_URL="${BASE_URL:-}"
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../../deploy/demo/pagar.sh
source "$HERE/../../deploy/demo/pagar.sh"
cd "$DEMO_ROOT" || exit 2

# Image k6 dipin versi dan digest (indeks multi-arsitektur), sama dengan kebijakan image lain.
K6_IMAGE="${K6_IMAGE:-grafana/k6:1.6.1@sha256:a5ad6bc089a08d77c3ec49f3db8c6fa7a148e4073efcac44c675dbaf3568d8e1}"
K6_BIN="${K6_BIN:-k6}"
OUT_DIR="${OUT_DIR:-$DEMO_ROOT/artifacts/loadtest}"
RUN_ID="${RUN_ID:-$(date -u +%Y%m%dt%H%M%Sz)}"
# Parameter skenario yang diteruskan apa adanya ke k6 (bukan rahasia).
LT_PARAMS="PENGGUNA SEBARAN ALUR NOTICE_VERSION AKUN_UJI GERBANG SCAN_PER_MENIT DURASI PANITIA_EMAIL ORG_SLUG EVENT_SLUG KONEKSI PER_AKUN NAIK TAHAN"

usage() { sed -n '7,12p' "$HERE/run.sh" | sed 's/^# \{0,1\}//'; }

CMD="${1:-}"
MODE="${2:-satu-ip}"
case "$CMD" in
  cek | siapkan | bersihkan | gerbang) ;;
  auth | sse)
    case "$MODE" in satu-ip | banyak-ip) ;; *) echo "mode tidak dikenal: $MODE (satu-ip|banyak-ip)"; exit 2 ;; esac
    ;;
  -h | --help | help | '') usage; exit 0 ;;
  *) echo "perintah tidak dikenal: $CMD"; usage; exit 2 ;;
esac
[ "$CMD" = gerbang ] && MODE=satu-ip

GW_PORT="$(pg_cfg GATEWAY_PORT)"
case "$GW_PORT" in '' | *[!0-9]*) GW_PORT=3017 ;; esac
BASE_URL="${LT_USER_BASE_URL:-http://127.0.0.1:$GW_PORT}"
BASE_URL="${BASE_URL%/}"

RUNNER="${K6_RUNNER:-}"
if [ -z "$RUNNER" ]; then
  if [ "$(uname -s)" = Darwin ] && command -v "$K6_BIN" >/dev/null 2>&1; then RUNNER=lokal; else RUNNER=docker; fi
fi
case "$RUNNER" in docker | lokal) ;; *) echo "K6_RUNNER tidak dikenal: $RUNNER (docker|lokal)"; exit 2 ;; esac

# lt_target_checks: BASE_URL harus gateway stack checkout ini (127.0.0.1:<port yang dipublish
# compose project ini>) atau host publik stack ini (PUBLIC_BASE_URL di .env yang sama).
lt_target_checks() {
  local host hostport port published pub_host
  host="$(url_host "$BASE_URL")"
  hostport="${BASE_URL#*://}"
  hostport="${hostport%%/*}"
  case "$hostport" in
    *\]:*) port="${hostport##*]:}" ;;
    \[*) port=80 ;;
    *:*) port="${hostport##*:}" ;;
    *) port=80 ;;
  esac
  case "$host" in
    127.0.0.1 | localhost | ::1)
      published="$(pg_dc port gateway 8080 2>/dev/null | head -n 1)"
      if [ -z "$published" ]; then
        pg_fail "gateway stack ini tidak berjalan (docker compose port gateway 8080 kosong)"
      elif [ "${published##*:}" != "$port" ]; then
        pg_fail "BASE_URL $BASE_URL bukan gateway stack ini (gateway stack ini: $published)"
      else
        pg_ok "target = gateway stack ini ($published); X-Real-IP dari sini dipercaya gateway"
      fi
      ;;
    *)
      pub_host="$(pg_url_host "$(pg_cfg PUBLIC_BASE_URL)")"
      if [ -z "$host" ] || [ "$host" != "$pub_host" ]; then
        pg_fail "host BASE_URL '${host:-kosong}' bukan host publik stack ini ('${pub_host:-kosong}')"
      elif [ "$MODE" = banyak-ip ]; then
        pg_fail "mode banyak-ip hanya lewat 127.0.0.1 (di jalur publik X-Real-IP ditimpa proxy depan)"
      else
        pg_ok "target = URL publik stack ini ($host), lewat Cloudflare dan proxy depan"
      fi
      ;;
  esac
}

# lt_guard: semua pagar; kembali 1 bila ada yang gagal (tanpa menjalankan apa pun).
lt_guard() {
  PG_FAILS=0
  echo "== Pagar uji beban ($CMD, mode $MODE)"
  pg_demo_guard
  if [ "$DEMO_HOST_VERIFIED" = 1 ]; then
    # Instans demo lewat penanda .demo-host (host bersama): wajib stack demo terpisah.
    pg_project_checks
    pg_compose_checks
  fi
  lt_target_checks
  [ "$PG_FAILS" -eq 0 ]
}

# lt_psql SQL: jalankan SQL di DB eventbem stack ini (kontainer postgres, superuser lokal).
lt_psql() {
  pg_dc exec -T postgres psql -X -q -tA -v ON_ERROR_STOP=1 -U postgres -d eventbem -c "$1"
}

SQL_SIAPKAN="$(
  cat <<'SQL'
WITH sumber AS (
  SELECT password_hash FROM users
  WHERE email = 'peserta@example.com' AND created_via = 'seed' AND is_demo AND password_hash IS NOT NULL
), diubah AS (
  UPDATE users u SET password_hash = s.password_hash, updated_at = now()
  FROM sumber s
  WHERE u.created_via = 'seed' AND u.is_demo AND u.password_hash IS NULL
    AND u.email ~ '^peserta[0-9]{3}@example\.com$'
  RETURNING 1
)
SELECT count(*) FROM diubah
SQL
)"
SQL_SIAP="SELECT count(*) FROM users WHERE created_via = 'seed' AND is_demo AND password_hash IS NOT NULL AND email ~ '^peserta[0-9]{3}@example\\.com\$'"
SQL_BERSIHKAN="$(
  cat <<'SQL'
WITH target AS (
  SELECT id FROM users
  WHERE created_via = 'seed' AND is_demo AND password_hash IS NOT NULL
    AND email ~ '^peserta[0-9]{3}@example\.com$'
), cabut AS (
  UPDATE refresh_tokens SET revoked_at = now()
  WHERE user_id IN (SELECT id FROM target) AND revoked_at IS NULL
  RETURNING 1
), ubah AS (
  UPDATE users SET password_hash = NULL, token_version = token_version + 1, updated_at = now()
  WHERE id IN (SELECT id FROM target)
  RETURNING 1
)
SELECT (SELECT count(*) FROM ubah) || ' ' || (SELECT count(*) FROM cabut)
SQL
)"

# lt_snapshot: "service restart oomkilled mulai" untuk service inti (deteksi api tumbang/OOM).
lt_snapshot() {
  local s id
  for s in gateway api worker absensi; do
    id="$(pg_dc ps -q "$s" 2>/dev/null | head -n 1)"
    if [ -z "$id" ]; then
      echo "$s - - -"
      continue
    fi
    echo "$s $(pg_dk inspect -f '{{.RestartCount}} {{.State.OOMKilled}} {{.State.StartedAt}}' "$id" 2>/dev/null)"
  done
}

# lt_compare SEBELUM SESUDAH: laporkan service yang restart/OOM selama uji.
lt_compare() {
  local before="$1" after="$2" s r1 r2 oom started b
  while read -r s r2 oom started; do
    [ -n "$s" ] || continue
    b="$(printf '%s\n' "$before" | awk -v s="$s" '$1 == s')"
    r1="$(printf '%s' "$b" | awk '{print $2}')"
    if [ "$b" != "$s $r2 $oom $started" ]; then
      echo "PERINGATAN $s berubah selama uji: restart ${r1:--} -> ${r2:--}, OOMKilled=${oom:--}, mulai ${started:--}"
    else
      echo "OK         $s stabil (restart ${r2:--}, OOMKilled=${oom:--})"
    fi
  done <<EOF
$after
EOF
}

lt_stats() {
  local ids
  ids="$(pg_dc ps -q 2>/dev/null | tr '\n' ' ')"
  # shellcheck disable=SC2086
  [ -n "$ids" ] && pg_dk stats --no-stream --format '{{.Name}} mem={{.MemUsage}} cpu={{.CPUPerc}}' $ids 2>/dev/null
}

# lt_k6 SKRIP NAMA: jalankan k6. DEMO_PASSWORD hanya lewat lingkungan proses (tidak di argv).
lt_k6() {
  local script="$1" name="$2" pw k
  local envargs=()
  pw="$(env_get DEMO_PASSWORD)"
  (umask 077 && mkdir -p "$OUT_DIR") || { echo "tidak bisa membuat $OUT_DIR"; return 1; }
  export BASE_URL MODE RUN_ID
  for k in $LT_PARAMS; do
    # shellcheck disable=SC2163
    [ -n "${!k:-}" ] && export "$k"
  done
  echo "== k6 $script ($RUNNER), target $BASE_URL, mode $MODE, run $RUN_ID"
  if [ "$RUNNER" = lokal ]; then
    DEMO_PASSWORD="$pw" SUMMARY_FILE="$OUT_DIR/$name.json" K6_NO_USAGE_REPORT=true \
      "$K6_BIN" run --quiet --include-system-env-vars "$HERE/$script"
    return $?
  fi
  [ "$(uname -s)" = Darwin ] && echo "PERINGATAN Docker Desktop: --network host mungkin tidak menjangkau 127.0.0.1 Mac; pakai K6_RUNNER=lokal"
  envargs=(-e K6_NO_USAGE_REPORT=true -e BASE_URL -e MODE -e RUN_ID -e "SUMMARY_FILE=/out/$name.json" -e DEMO_PASSWORD)
  for k in $LT_PARAMS; do
    [ -n "${!k:-}" ] && envargs+=(-e "$k")
  done
  # shellcheck disable=SC2086
  DEMO_PASSWORD="$pw" $DOCKER run --rm --network host --user "$(id -u):$(id -g)" \
    --cap-drop ALL --security-opt no-new-privileges --read-only --tmpfs /tmp:size=64m \
    -v "$HERE:/scripts:ro" -v "$OUT_DIR:/out" "${envargs[@]}" \
    "$K6_IMAGE" run --quiet --include-system-env-vars "/scripts/$script"
}

if ! lt_guard; then
  echo "ditolak: $PG_FAILS cek gagal; tidak ada beban dan tidak ada data yang disentuh"
  exit 2
fi

case "$CMD" in
  cek)
    echo "Runner: $RUNNER$([ "$RUNNER" = docker ] && printf ' (%s)' "$K6_IMAGE")"
    echo "Hasil akan ditulis ke: $OUT_DIR"
    exit 0
    ;;
  siapkan)
    n="$(lt_psql "$SQL_SIAPKAN")" || { echo "siapkan gagal (postgres stack ini berjalan?)"; exit 1; }
    total="$(lt_psql "$SQL_SIAP")" || exit 1
    n="$(printf '%s' "$n" | tr -d '[:space:]')"
    total="$(printf '%s' "$total" | tr -d '[:space:]')"
    echo "akun uji disiapkan: $n baru, $total siap (peserta001..@example.com, sandi = DEMO_PASSWORD)"
    if [ "${total:-0}" -eq 0 ] 2>/dev/null; then
      echo "tidak ada akun uji: jalankan seed demo dulu (deploy/demo/stack.sh seed atau make seed)"
      exit 1
    fi
    echo "maksimal KONEKSI skenario sse = $((total * 3)) (3 stream per akun)"
    exit 0
    ;;
  bersihkan)
    out="$(lt_psql "$SQL_BERSIHKAN")" || { echo "bersihkan gagal"; exit 1; }
    # shellcheck disable=SC2086
    set -- $out
    echo "akun uji dikembalikan tanpa sandi: ${1:-0}; sesi refresh dicabut: ${2:-0}"
    echo "Akun daftar uji (ub-*@example.com) dan gerbang uji yang tersisa hilang saat reset demo."
    exit 0
    ;;
esac

NAME="$RUN_ID-$CMD-$MODE"
BEFORE="$(lt_snapshot)"
lt_k6 "$CMD.js" "$NAME"
RC=$?
echo "== Kondisi kontainer sesudah uji"
lt_compare "$BEFORE" "$(lt_snapshot)"
lt_stats
echo "Ringkasan JSON: $OUT_DIR/$NAME.json"
case "$RC" in
  0) echo "Hasil: semua ambang lulus" ;;
  99) echo "Hasil: ada ambang yang terlewati (lihat baris GAGAL di ringkasan)" ;;
  *) echo "Hasil: k6 berhenti dengan kode $RC" ;;
esac
exit "$RC"
