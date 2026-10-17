#!/usr/bin/env bash
# restore-test.sh: uji restore satu set backup ke project compose terpisah (BL-14).
#
#   scripts/ops/restore-test.sh                        set terbaru di BACKUP_DIR
#   scripts/ops/restore-test.sh --set 20261017T021700Z-timer
#   scripts/ops/restore-test.sh --set ./salinan/20261017T021700Z-timer --identity ~/kunci-backup.txt
#   scripts/ops/restore-test.sh --dry-run              cek SHA256SUMS + dekripsi saja, tanpa Docker
#   scripts/ops/restore-test.sh --keep                 biarkan project uji menyala untuk diperiksa
#
# Tidak menyentuh stack produksi: project compose "ebh-restore" (nama lain ditolak) dari berkas
# compose sementara yang hanya berisi dua kontainer postgres (image sama dengan produksi),
# jaringan internal sendiri, tanpa port, dan volume anonim yang dihapus di akhir (down -v).
# Alur: pilih set -> cek SHA256SUMS -> salin set ke folder kerja -> dekripsi ke sha256 dan
# cocokkan dengan MANIFEST -> naikkan project uji -> siapkan role dan DB persis seperti
# deploy/db-init.sh dan deploy/absensi-db-init.sh -> dekripsi dialirkan ke
# `pg_restore --single-transaction --exit-on-error` (tidak ada dump teks-asli di disk) -> cek
# jumlah baris tabel kunci, versi migrasi, struktur rantai audit, dan hak akses role app ->
# laporan RPO/RTO -> bongkar project uji.
# Kunci: --identity (age) atau --passphrase-file (gpg); default BACKUP_AGE_IDENTITY_FILE dan
# BACKUP_GPG_PASSPHRASE_FILE dari lingkungan atau .env. Tidak mencetak rahasia atau data pribadi
# (hanya jumlah baris). Exit: 0 lulus, 1 gagal, 2 pemakaian/konfigurasi salah, 75 uji lain jalan.
set -euo pipefail
umask 077
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
OPS_TAG=restore-test

PROJECT="${RESTORE_PROJECT:-ebh-restore}"
EVENTBEM_COUNT_TABLES="organizations users events registrations payments ledger_entries tickets attendances certificates audit_log outbox"
ABSENSI_COUNT_TABLES="clients devices passes scans webhook_deliveries"

SET_ARG=""
IDENTITY=""
PASSFILE=""
KEEP=0
DRY=0
WORK=""
RT_UP=0
SET_DIR=""
SET_NAME=""
FAIL_MSG=""
RESTORE_S=0
RESULT_LINES=""

usage() {
  cat <<'EOF'
Pemakaian: scripts/ops/restore-test.sh [--set NAMA|PATH] [--identity BERKAS] [--passphrase-file BERKAS]
                                       [--keep] [--dry-run]

  --set NAMA|PATH         set di BACKUP_DIR (nama) atau folder set (path); default set terbaru
  --identity BERKAS       kunci privat age (default BACKUP_AGE_IDENTITY_FILE)
  --passphrase-file F     passphrase gpg (default BACKUP_GPG_PASSPHRASE_FILE)
  --keep                  jangan bongkar project uji (perintah bongkar dicetak di akhir)
  --dry-run               hanya cek SHA256SUMS dan dekripsi (tanpa Docker); alias --verify-only

Lingkungan: BACKUP_DIR, RESTORE_PROJECT (default ebh-restore; harus berawalan ebh-restore),
RESTORE_PG_IMAGE (default image di MANIFEST, lalu image postgres di docker-compose.yml).
EOF
}

fail() {
  FAIL_MSG="$*"
  ops_err "$*"
  exit 1
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --set | --identity | --passphrase-file)
        if [ $# -lt 2 ]; then usage >&2; exit 2; fi
        case "$1" in
          --set) SET_ARG="$2" ;;
          --identity) IDENTITY="$2" ;;
          --passphrase-file) PASSFILE="$2" ;;
        esac
        shift
        ;;
      --keep) KEEP=1 ;;
      --dry-run | --verify-only) DRY=1 ;;
      -h | --help) usage; exit 0 ;;
      *) ops_err "opsi tidak dikenal: $1"; usage >&2; exit 2 ;;
    esac
    shift
  done
}

# rt ARG...: docker compose untuk project uji saja. -p dan -f eksplisit, variabel COMPOSE_*
# dari lingkungan dibuang, dan cwd = folder kerja (tanpa .env), sehingga stack produksi
# tidak mungkin ikut tersentuh.
rt() {
  (
    unset COMPOSE_FILE COMPOSE_PROJECT_NAME COMPOSE_PROFILES
    cd "$WORK"
    ops_compose -p "$PROJECT" -f "$WORK/compose.yml" "$@"
  )
}

rt_psql() { # SERVICE USER DB SQL -> keluaran -A -t
  rt exec -T "$1" psql -X -A -t -q -v ON_ERROR_STOP=1 -U "$2" -d "$3" -c "$4"
}

manifest_get() {
  local v
  v="$(grep -E "^$1: " "$SET_DIR/MANIFEST.txt" 2>/dev/null | head -n 1)" || true
  printf '%s' "${v#*: }"
}

manifest_sha() { # NAMA_BERKAS -> sha256_plain di MANIFEST
  local line
  line="$(grep -E "^file: $1 " "$SET_DIR/MANIFEST.txt" 2>/dev/null | head -n 1)" || true
  line="${line##*sha256_plain=}"
  printf '%s' "${line%% *}"
}

resolve_set() {
  local newest
  if [ -n "$SET_ARG" ]; then
    case "$SET_ARG" in
      */*) SET_DIR="$SET_ARG" ;;
      *) SET_DIR="$BACKUP_DIR/$SET_ARG" ;;
    esac
  else
    newest="$(ops_newest_set "$BACKUP_DIR")"
    [ -n "$newest" ] || fail "tidak ada set backup di $BACKUP_DIR"
    SET_DIR="$BACKUP_DIR/$newest"
  fi
  [ -d "$SET_DIR" ] || fail "set tidak ditemukan: $SET_DIR"
  SET_DIR="$(cd "$SET_DIR" && pwd -P)"
  SET_NAME="${SET_DIR##*/}"
  [ -f "$SET_DIR/MANIFEST.txt" ] || fail "MANIFEST.txt tidak ada di set $SET_NAME"
  [ -f "$SET_DIR/SHA256SUMS" ] || fail "SHA256SUMS tidak ada di set $SET_NAME"
}

verify_sums() { # FOLDER
  local want name got n=0
  while read -r want name; do
    [ -n "$want" ] || continue
    case "$name" in */* | .*) fail "nama berkas tidak wajar di SHA256SUMS" ;; esac
    [ -f "$1/$name" ] || fail "berkas $name hilang dari set"
    got="$(ops_sha256 "$1/$name")"
    [ "$got" = "$want" ] || fail "sha256 $name tidak cocok (berkas rusak atau diubah)"
    n=$((n + 1))
  done <"$1/SHA256SUMS"
  [ "$n" -gt 0 ] || fail "SHA256SUMS kosong"
}

dump_file() { # eventbem|absensi -> nama berkas dump di set
  local f
  for f in "$1.dump.age" "$1.dump.gpg" "$1.dump"; do
    if [ -f "$SET_DIR/$f" ]; then
      printf '%s' "$f"
      return 0
    fi
  done
  return 1
}

# prepare_keys: siapkan kunci dekripsi. Mengembalikan 1 (tanpa keluar) bila kunci tidak ada,
# agar --dry-run tetap bisa memeriksa SHA256SUMS di server yang tidak menyimpan kunci privat.
KEY_PROBLEM=""
prepare_keys() {
  local f
  for f in "$EVB_FILE" "$ABS_FILE"; do
    case "$f" in
      *.age)
        if ! command -v age >/dev/null 2>&1; then KEY_PROBLEM="age tidak terpasang"; return 1; fi
        if [ -z "$IDENTITY" ]; then
          KEY_PROBLEM="set terenkripsi age: beri --identity <kunci privat> (kunci sengaja tidak disimpan di server)"
          return 1
        fi
        if [ ! -r "$IDENTITY" ]; then KEY_PROBLEM="kunci age tidak terbaca: $IDENTITY"; return 1; fi
        OPS_AGE_IDENTITY="$IDENTITY"
        ;;
      *.gpg)
        if ! command -v gpg >/dev/null 2>&1; then KEY_PROBLEM="gpg tidak terpasang"; return 1; fi
        if [ -z "$PASSFILE" ]; then KEY_PROBLEM="set terenkripsi gpg: beri --passphrase-file"; return 1; fi
        if [ ! -r "$PASSFILE" ]; then KEY_PROBLEM="berkas passphrase tidak terbaca"; return 1; fi
        OPS_GPG_PASSFILE="$PASSFILE"
        ops_gpg_init || fail "gagal menyiapkan GNUPGHOME sementara"
        ;;
    esac
  done
  return 0
}

decrypt_check() { # FOLDER BERKAS
  local want got
  want="$(manifest_sha "$2")"
  [ -n "$want" ] || fail "MANIFEST tidak memuat sha256 untuk $2"
  got="$(ops_decrypt "$1/$2" | ops_sha256_stdin)" || fail "dekripsi $2 gagal (kunci salah atau berkas rusak)"
  [ "$got" = "$want" ] || fail "isi $2 setelah dekripsi tidak cocok dengan MANIFEST"
}

pg_images() {
  local m
  PG_IMG="${RESTORE_PG_IMAGE:-}"
  ABS_IMG="${RESTORE_PG_IMAGE:-}"
  if [ -z "$PG_IMG" ]; then
    m="$(manifest_get pg_image_eventbem)"
    [ -z "$m" ] || [ "$m" = "-" ] || PG_IMG="$m"
    m="$(manifest_get pg_image_absensi)"
    [ -z "$m" ] || [ "$m" = "-" ] || ABS_IMG="$m"
  fi
  if [ -z "$PG_IMG" ]; then
    PG_IMG="$(awk '/^  postgres:/ {f = 1} f && $1 == "image:" {print $2; exit}' "$REPO_DIR/docker-compose.yml" 2>/dev/null)" || true
  fi
  [ -n "$ABS_IMG" ] || ABS_IMG="$PG_IMG"
  [ -n "$PG_IMG" ] || fail "image postgres tidak diketahui; set RESTORE_PG_IMAGE"
  case "$PG_IMG$ABS_IMG" in *[!A-Za-z0-9./:@_-]*) fail "nama image postgres tidak wajar" ;; esac
}

write_compose() {
  cat >"$WORK/compose.yml" <<EOF
# Dibuat scripts/ops/restore-test.sh untuk uji restore; aman dihapus (down -v).
name: $PROJECT
services:
  pg:
    image: "$PG_IMG"
    environment:
      TZ: UTC
      POSTGRES_PASSWORD: "$(ops_rand_hex 16)"
    networks: [restore]
    mem_limit: 512m
    security_opt: ["no-new-privileges:true"]
    labels:
      eventbemhim.restore-test: "1"
  absensi-db:
    image: "$ABS_IMG"
    environment:
      TZ: UTC
      POSTGRES_DB: absensi
      POSTGRES_USER: absensi
      POSTGRES_PASSWORD: "$(ops_rand_hex 16)"
    networks: [restore]
    mem_limit: 256m
    security_opt: ["no-new-privileges:true"]
    labels:
      eventbemhim.restore-test: "1"
networks:
  restore:
    internal: true
EOF
}

wait_pg() { # SERVICE USER DB
  local i
  for i in $(seq 1 90); do
    if rt exec -T "$1" pg_isready -q -h 127.0.0.1 -U "$2" -d "$3" >/dev/null 2>&1; then return 0; fi
    sleep 1
  done
  fail "kontainer uji $1 tidak siap dalam 90 detik"
}

# Role dan DB disiapkan sama seperti db-init/absensi-db-init (role tambahan sengaja TIDAK dibuat
# otomatis: bila dump butuh role lain, restore produksi juga akan gagal dan uji harus gagal).
prepare_db() {
  rt exec -T pg psql -X -q -v ON_ERROR_STOP=1 -U postgres -d postgres >/dev/null <<'SQL' || fail "persiapan role/DB eventbem gagal"
CREATE ROLE eventbem_owner NOLOGIN;
CREATE ROLE eventbem_app NOLOGIN;
CREATE DATABASE eventbem OWNER eventbem_owner;
REVOKE ALL ON DATABASE eventbem FROM PUBLIC;
GRANT CONNECT ON DATABASE eventbem TO eventbem_app;
SQL
  rt exec -T absensi-db psql -X -q -v ON_ERROR_STOP=1 -U absensi -d postgres >/dev/null <<'SQL' || fail "persiapan role/DB absensi gagal"
CREATE ROLE absensi_owner NOLOGIN;
CREATE ROLE absensi_app NOLOGIN;
ALTER DATABASE absensi OWNER TO absensi_owner;
REVOKE ALL ON DATABASE absensi FROM PUBLIC;
GRANT CONNECT ON DATABASE absensi TO absensi_app;
SQL
}

restore_db() { # BERKAS SERVICE USER DB
  local t0
  t0="$(date -u +%s)"
  ops_log "pg_restore $4 dari ${1##*/}"
  if ! ops_decrypt "$WORK/$1" | rt exec -T "$2" pg_restore -U "$3" -d "$4" --exit-on-error --single-transaction --no-password; then
    fail "pg_restore $4 gagal"
  fi
  RESTORE_S=$((RESTORE_S + $(date -u +%s) - t0))
}

count_sql() {
  local t sql=""
  for t in $1; do
    sql="$sql${sql:+ UNION ALL }SELECT '$t', count(*) FROM public.$t"
  done
  printf '%s' "$sql"
}

note() { RESULT_LINES="$RESULT_LINES$1
"; }

# Struktur rantai audit tanpa kunci HMAC: seq tanpa celah, tiap prev_mac = mac baris
# sebelumnya, baris pertama berawal dari genesis (32 byte nol), dan audit_head = ekor rantai.
AUDIT_SQL="SELECT (SELECT count(*) FROM audit_log),
  (SELECT coalesce(max(seq), 0) FROM audit_log),
  (SELECT seq FROM audit_head WHERE id = 1),
  (SELECT count(*) FROM audit_log a JOIN audit_log b ON b.seq = a.seq + 1 WHERE b.prev_mac <> a.mac),
  (SELECT coalesce((SELECT mac FROM audit_log ORDER BY seq DESC LIMIT 1) = (SELECT last_mac FROM audit_head WHERE id = 1), true)),
  (SELECT coalesce((SELECT prev_mac FROM audit_log ORDER BY seq LIMIT 1) = decode(repeat('00', 32), 'hex'), true))"

check_eventbem() {
  local out v n max head broken headok genesis p aud
  out="$(rt_psql pg postgres eventbem "$(count_sql "$EVENTBEM_COUNT_TABLES")" | tr '\n' ' ' | sed -e 's/|/=/g' -e 's/ *$//')" \
    || fail "hitung baris eventbem gagal (tabel kunci hilang?)"
  note "  baris eventbem   : $out"
  v="$(rt_psql pg postgres eventbem 'SELECT coalesce(max(version_id), 0) FROM goose_db_version WHERE is_applied')" \
    || fail "goose_db_version eventbem tidak terbaca"
  note "  migrasi eventbem : versi $v"
  aud="$(rt_psql pg postgres eventbem "$AUDIT_SQL" 2>/dev/null)" || aud='x|x|x|x|x|x'
  IFS='|' read -r n max head broken headok genesis <<EOF
$aud
EOF
  if [ "$n" = "$max" ] && [ "$n" = "$head" ] && [ "$broken" = 0 ] && [ "$headok" = t ] && [ "$genesis" = t ]; then
    note "  rantai audit     : $n baris, seq tanpa celah, tautan prev_mac utuh, audit_head cocok"
  else
    note "  rantai audit     : RUSAK (baris=$n max_seq=$max head=$head tautan_putus=$broken head_cocok=$headok genesis=$genesis)"
    return 1
  fi
  p="$(rt_psql pg postgres eventbem "SELECT has_table_privilege('eventbem_app', 'public.users', 'SELECT')::text
    || has_table_privilege('eventbem_app', 'public.audit_log', 'UPDATE')::text
    || has_table_privilege('eventbem_app', 'public.ledger_entries', 'DELETE')::text")" || p="?"
  if [ "$p" = "truefalsefalse" ]; then
    note "  hak eventbem_app : sesuai (baca users; tanpa UPDATE audit_log; tanpa DELETE ledger_entries)"
  else
    note "  hak eventbem_app : TIDAK SESUAI ($p)"
    return 1
  fi
}

check_absensi() {
  local out v p
  out="$(rt_psql absensi-db absensi absensi "$(count_sql "$ABSENSI_COUNT_TABLES")" | tr '\n' ' ' | sed -e 's/|/=/g' -e 's/ *$//')" \
    || fail "hitung baris absensi gagal (tabel kunci hilang?)"
  note "  baris absensi    : $out"
  v="$(rt_psql absensi-db absensi absensi 'SELECT coalesce(max(version_id), 0) FROM goose_db_version WHERE is_applied')" \
    || fail "goose_db_version absensi tidak terbaca"
  note "  migrasi absensi  : versi $v"
  p="$(rt_psql absensi-db absensi absensi "SELECT has_table_privilege('absensi_app', 'public.scans', 'INSERT')::text
    || has_table_privilege('absensi_app', 'public.scans', 'DELETE')::text")" || p="?"
  if [ "$p" = "truefalse" ]; then
    note "  hak absensi_app  : sesuai (INSERT scans; tanpa DELETE)"
  else
    note "  hak absensi_app  : TIDAK SESUAI ($p)"
    return 1
  fi
}

# Dipanggil dari on_exit (trap EXIT).
# shellcheck disable=SC2317
write_status() {
  if [ ! -d "$BACKUP_DIR" ] || [ ! -w "$BACKUP_DIR" ]; then return 0; fi
  printf '%s %s %s restore_s=%s%s\n' "$1" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$SET_NAME" "$RESTORE_S" "${2:+ alasan=$2}" \
    >"$BACKUP_DIR/.restore-test-last" 2>/dev/null || true
}

# shellcheck disable=SC2317
on_exit() {
  local rc=$?
  set +e
  if [ "$RT_UP" = 1 ]; then
    if [ "$KEEP" = 1 ]; then
      ops_log "project uji dibiarkan menyala (--keep). Bongkar dengan:"
      ops_log "  docker compose -p $PROJECT -f $WORK/compose.yml down -v && rm -rf $WORK"
    elif ! rt down -v --remove-orphans >/dev/null 2>&1; then
      ops_warn "bongkar project uji gagal; jalankan: docker compose -p $PROJECT -f $WORK/compose.yml down -v"
    fi
  fi
  if [ -n "$WORK" ] && [ -d "$WORK" ] && { [ "$KEEP" != 1 ] || [ "$RT_UP" != 1 ]; }; then
    rm -rf -- "$WORK"
  fi
  ops_gpg_cleanup
  if [ "$DRY" != 1 ] && [ -n "$SET_NAME" ]; then
    if [ "$rc" -eq 0 ]; then write_status ok; else write_status fail "${FAIL_MSG:-exit $rc}"; fi
  fi
  ops_unlock
  exit "$rc"
}

main() {
  local base created_ep age_min total_t0 rc=0 f
  parse_args "$@"
  case "$PROJECT" in
    ebh-restore | ebh-restore-[a-z0-9]*) ;;
    *) ops_err "RESTORE_PROJECT harus berawalan ebh-restore (sekarang: $PROJECT)"; exit 2 ;;
  esac
  case "$PROJECT" in *[!a-z0-9_-]*) ops_err "RESTORE_PROJECT hanya boleh huruf kecil, angka, - dan _"; exit 2 ;; esac
  BACKUP_DIR="$(ops_cfg BACKUP_DIR "")"
  [ -n "$BACKUP_DIR" ] || BACKUP_DIR="${HOME:-}/eventbemhim-backups"
  BACKUP_DIR="${BACKUP_DIR%/}"
  [ -n "$IDENTITY" ] || IDENTITY="$(ops_cfg BACKUP_AGE_IDENTITY_FILE "")"
  [ -n "$PASSFILE" ] || PASSFILE="$(ops_cfg BACKUP_GPG_PASSPHRASE_FILE "")"

  trap on_exit EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  total_t0="$(date -u +%s)"

  resolve_set
  verify_sums "$SET_DIR"
  EVB_FILE="$(dump_file eventbem)" || fail "dump eventbem tidak ada di set $SET_NAME"
  ABS_FILE="$(dump_file absensi)" || fail "dump absensi tidak ada di set $SET_NAME"
  created_ep="$(ops_ts_epoch "$SET_NAME")" || created_ep=""

  if [ "$DRY" = 1 ]; then
    echo "== Verifikasi set (tanpa Docker) =="
    echo "set        : $SET_NAME ($(manifest_get created_wib))"
    echo "enkripsi   : $(manifest_get encryption)"
    if prepare_keys; then
      for f in "$EVB_FILE" "$ABS_FILE"; do decrypt_check "$SET_DIR" "$f"; done
      echo "integritas : SHA256SUMS cocok; isi $EVB_FILE dan $ABS_FILE cocok dengan MANIFEST setelah dekripsi"
    else
      echo "integritas : SHA256SUMS cocok; dekripsi dilewati ($KEY_PROBLEM)"
    fi
    echo "langkah uji: project $PROJECT (image $(manifest_get pg_image_eventbem)) -> role seperti db-init -> pg_restore -> cek baris, migrasi, rantai audit, hak role app"
    return 0
  fi

  prepare_keys || fail "$KEY_PROBLEM"
  ops_compose version >/dev/null 2>&1 || fail "docker compose tidak tersedia di mesin ini"
  base="$BACKUP_DIR"
  [ -d "$base" ] && [ -w "$base" ] || base="${TMPDIR:-/tmp}"
  base="${base%/}"
  if ! ops_lock "$base/.restore-test.lock" 0; then
    ops_log "uji restore lain sedang berjalan"
    exit 75
  fi
  WORK="$(mktemp -d "$base/.restore-test.XXXXXX")"
  # Salin set dulu (semuanya terenkripsi): retensi backup boleh berjalan tanpa mengganggu uji.
  for f in "$SET_DIR"/*; do
    [ -f "$f" ] || continue
    cp "$f" "$WORK/" || fail "gagal menyalin ${f##*/} dari set"
  done
  verify_sums "$WORK"
  # Mulai sini semua bacaan (MANIFEST, dump) dari salinan kerja.
  SET_DIR="$WORK"
  for f in "$EVB_FILE" "$ABS_FILE"; do decrypt_check "$WORK" "$f"; done
  ops_log "set $SET_NAME utuh (SHA256SUMS + sha256 isi cocok)"

  pg_images
  write_compose
  rt config -q || fail "berkas compose uji tidak valid"
  rt down -v --remove-orphans >/dev/null 2>&1 || true
  ops_log "menaikkan project uji $PROJECT (image $PG_IMG)"
  RT_UP=1
  rt up -d || fail "gagal menaikkan project uji $PROJECT"
  wait_pg pg postgres postgres
  wait_pg absensi-db absensi absensi
  prepare_db
  restore_db "$EVB_FILE" pg postgres eventbem
  restore_db "$ABS_FILE" absensi-db absensi absensi

  check_eventbem || rc=1
  check_absensi || rc=1

  echo "== Hasil uji restore =="
  if [ -n "$created_ep" ]; then
    age_min=$((($(ops_now) - created_ep) / 60))
    echo "set              : $SET_NAME (dibuat $(ops_fmt_epoch "$created_ep" Asia/Jakarta '%Y-%m-%d %H:%M') WIB, umur $age_min menit)"
  else
    echo "set              : $SET_NAME"
  fi
  echo "enkripsi         : $(manifest_get encryption)"
  echo "integritas       : SHA256SUMS cocok; isi dump cocok dengan MANIFEST"
  printf '%s' "$RESULT_LINES"
  echo "RTO komponen DB  : $RESTORE_S detik (dekripsi + pg_restore kedua DB); total uji $(($(date -u +%s) - total_t0)) detik"
  if [ "$rc" -eq 0 ]; then
    echo "HASIL            : LULUS"
  else
    FAIL_MSG="pemeriksaan pasca-restore gagal"
    echo "HASIL            : GAGAL"
  fi
  return "$rc"
}

main "$@"
exit $?
