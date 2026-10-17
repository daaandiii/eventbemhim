#!/usr/bin/env bash
# backup.sh: backup terenkripsi DB core "eventbem", DB mitra "absensi", dan .env (BL-14).
#
#   scripts/ops/backup.sh                     backup sekarang (alasan "manual")
#   scripts/ops/backup.sh --if-due            mode timer: per jam saat masa sibuk (pendaftaran
#                                             dibuka atau H-1 s.d. H+1 event), harian di luar itu
#   scripts/ops/backup.sh --reason pre-deploy --wait-lock 900     (dipanggil deploy.sh)
#   scripts/ops/backup.sh --dry-run           cek konfigurasi + tampilkan rencana, tanpa menulis
#
# Alur: kunci (tidak jalan ganda) -> cek ruang disk -> pg_dump -Fc per DB lewat `docker compose
# exec` ke kontainer DB yang sudah berjalan -> validasi `pg_restore --list` + tabel kunci ->
# enkripsi (age, atau gpg simetris AES256) + verifikasi -> salinan .env terenkripsi ->
# MANIFEST.txt + SHA256SUMS -> rename atomik .partial-* menjadi <UTC>-<alasan>/ -> retensi ->
# salinan luar host (opsional) -> ping healthchecks (opsional). Set yang gagal tidak pernah
# terlihat lengkap; berkas dump tanpa enkripsi hanya ada sementara di folder .partial-* (700).
#
# Konfigurasi BACKUP_* dibaca dari lingkungan, lalu dari .env repo (lihat .env.example dan
# docs/ops/backup.md). Tanpa enkripsi yang siap, skrip menolak jalan (gagal-tertutup) kecuali
# BACKUP_ENCRYPTION=none. Tidak pernah mencetak isi .env, nilai rahasia, atau data pribadi.
# Exit: 0 sukses atau belum jatuh tempo, 1 gagal, 2 pemakaian/konfigurasi salah,
# 75 backup lain sedang berjalan. Baris stdout "BACKUP_SET=<nama>" hanya muncul bila sukses.
set -euo pipefail
umask 077
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
OPS_TAG=backup

BUSY_INTERVAL=3300   # mode per jam: jalan bila set terbaru berumur >= 55 menit
DAILY_INTERVAL=84600 # mode harian: jalan bila set terbaru berumur >= 23,5 jam
EVENTBEM_TABLES="users events registrations payments ledger_entries audit_log goose_db_version"
ABSENSI_TABLES="passes scans goose_db_version"
EVENTBEM_MIN_DATA=10
ABSENSI_MIN_DATA=3

DRY=0
IF_DUE=0
REASON=manual
WAIT_LOCK=0
NO_PING=0
ENC=""
WORK=""
SET=""
STARTED=0
FAIL_MSG=""
START=0
MANIFEST_FILES=""
SUMMARY=""
PG_IMAGE="-"
ABS_IMAGE="-"
PG_VERSION="-"

usage() {
  cat <<'EOF'
Pemakaian: scripts/ops/backup.sh [--if-due] [--reason ALASAN] [--wait-lock DETIK] [--no-ping] [--dry-run]

  --if-due          jalan hanya bila jatuh tempo (per jam saat masa sibuk, harian di luar itu)
  --reason ALASAN   label set, mis. manual, timer, pre-deploy (huruf kecil, angka, tanda minus)
  --wait-lock N     tunggu backup lain selesai maksimal N detik (default 0 = langsung keluar 75)
  --no-ping         jangan kirim ping healthchecks
  --dry-run         periksa konfigurasi, service, ruang disk, jadwal, dan retensi tanpa menulis

Konfigurasi (lingkungan, lalu .env repo): BACKUP_DIR, BACKUP_RETENTION_DAYS (14),
BACKUP_HOURLY_KEEP_HOURS (48), BACKUP_KEEP_MIN (3), BACKUP_MIN_FREE_MB (1024),
BACKUP_SCHEDULE (auto|hourly|daily), BACKUP_ENCRYPTION (auto|age|gpg|none),
BACKUP_AGE_RECIPIENT, BACKUP_AGE_RECIPIENTS_FILE, BACKUP_AGE_IDENTITY_FILE,
BACKUP_GPG_PASSPHRASE_FILE, BACKUP_REMOTE, BACKUP_HEALTHCHECK_URL. Rincian: docs/ops/backup.md.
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
      --dry-run) DRY=1 ;;
      --if-due) IF_DUE=1 ;;
      --no-ping) NO_PING=1 ;;
      --reason)
        if [ $# -lt 2 ]; then usage >&2; exit 2; fi
        REASON="$2"
        shift
        ;;
      --wait-lock)
        if [ $# -lt 2 ] || ! ops_is_uint "$2"; then usage >&2; exit 2; fi
        WAIT_LOCK="$2"
        shift
        ;;
      -h | --help) usage; exit 0 ;;
      *) ops_err "opsi tidak dikenal: $1"; usage >&2; exit 2 ;;
    esac
    shift
  done
  REASON="$(printf '%s' "$REASON" | tr '[:upper:]' '[:lower:]' | tr -c 'a-z0-9-' '-' | cut -c1-24 \
    | sed -e 's/^-*//' -e 's/-*$//')"
  [ -n "$REASON" ] || REASON=manual
}

load_config() {
  BACKUP_DIR="$(ops_cfg BACKUP_DIR "")"
  [ -n "$BACKUP_DIR" ] || BACKUP_DIR="${HOME:-}/eventbemhim-backups"
  RETENTION_DAYS="$(ops_cfg BACKUP_RETENTION_DAYS 14)"
  HOURLY_HOURS="$(ops_cfg BACKUP_HOURLY_KEEP_HOURS 48)"
  KEEP_MIN="$(ops_cfg BACKUP_KEEP_MIN 3)"
  MIN_FREE_MB="$(ops_cfg BACKUP_MIN_FREE_MB 1024)"
  SCHEDULE="$(ops_cfg BACKUP_SCHEDULE auto)"
  ENCRYPTION="$(ops_cfg BACKUP_ENCRYPTION auto)"
  AGE_RECIPIENT="$(ops_cfg BACKUP_AGE_RECIPIENT "")"
  AGE_RECIPIENTS_FILE="$(ops_cfg BACKUP_AGE_RECIPIENTS_FILE "")"
  AGE_IDENTITY_FILE="$(ops_cfg BACKUP_AGE_IDENTITY_FILE "")"
  GPG_PASSPHRASE_FILE="$(ops_cfg BACKUP_GPG_PASSPHRASE_FILE "")"
  REMOTE="$(ops_cfg BACKUP_REMOTE "")"
  HC_URL="$(ops_cfg BACKUP_HEALTHCHECK_URL "")"
  [ "$NO_PING" = 0 ] || HC_URL=""
  # Default kosong di .env.example berarti "pakai default".
  [ -n "$RETENTION_DAYS" ] || RETENTION_DAYS=14
  [ -n "$SCHEDULE" ] || SCHEDULE=auto
  [ -n "$ENCRYPTION" ] || ENCRYPTION=auto
}

need_uint() {
  if ! ops_is_uint "$2"; then
    ops_err "$1 harus bilangan bulat >= 0 (sekarang: '$2')"
    return 1
  fi
}

validate_config() {
  local phys
  need_uint BACKUP_RETENTION_DAYS "$RETENTION_DAYS" || return 1
  need_uint BACKUP_HOURLY_KEEP_HOURS "$HOURLY_HOURS" || return 1
  need_uint BACKUP_KEEP_MIN "$KEEP_MIN" || return 1
  need_uint BACKUP_MIN_FREE_MB "$MIN_FREE_MB" || return 1
  if [ "$RETENTION_DAYS" -lt 1 ] || [ "$KEEP_MIN" -lt 1 ]; then
    ops_err "BACKUP_RETENTION_DAYS dan BACKUP_KEEP_MIN minimal 1"
    return 1
  fi
  case "$SCHEDULE" in auto | hourly | daily) ;; *)
    ops_err "BACKUP_SCHEDULE harus auto, hourly, atau daily"
    return 1
    ;;
  esac
  case "$BACKUP_DIR" in
    /*) ;;
    *) ops_err "BACKUP_DIR harus path absolut"; return 1 ;;
  esac
  case "$BACKUP_DIR/" in
    */../* | */./*) ops_err "BACKUP_DIR tidak boleh memuat . atau .."; return 1 ;;
  esac
  BACKUP_DIR="${BACKUP_DIR%/}"
  if [ -z "$BACKUP_DIR" ] || [ "$BACKUP_DIR" = "${HOME%/}" ]; then
    ops_err "BACKUP_DIR tidak boleh / atau folder HOME; pakai subfolder khusus"
    return 1
  fi
  phys="$BACKUP_DIR"
  [ ! -d "$BACKUP_DIR" ] || phys="$(cd "$BACKUP_DIR" && pwd -P)"
  case "$phys/" in "$REPO_DIR/"*)
    ops_err "BACKUP_DIR harus di luar folder repo ($REPO_DIR)"
    return 1
    ;;
  esac
  case "$REPO_DIR/" in "$phys/"*)
    ops_err "BACKUP_DIR tidak boleh folder induk repo"
    return 1
    ;;
  esac
  if [ -n "$REMOTE" ]; then
    case "$REMOTE" in
      rclone:?* | rsync:?*) ;;
      *) ops_err "BACKUP_REMOTE harus berawalan rclone: atau rsync:"; return 1 ;;
    esac
  fi
  return 0
}

resolve_encryption() {
  local has_rcpt=0
  if [ -n "$AGE_RECIPIENT" ] || [ -n "$AGE_RECIPIENTS_FILE" ]; then has_rcpt=1; fi
  case "$ENCRYPTION" in
    auto)
      if [ "$has_rcpt" = 1 ] && command -v age >/dev/null 2>&1; then
        ENC=age
      elif [ -n "$GPG_PASSPHRASE_FILE" ] && command -v gpg >/dev/null 2>&1; then
        ENC=gpg
      else
        ops_err "enkripsi belum siap: isi BACKUP_AGE_RECIPIENT (dan pasang age) atau BACKUP_GPG_PASSPHRASE_FILE (dan pasang gpg); lihat docs/ops/backup.md. Backup tanpa enkripsi hanya bila BACKUP_ENCRYPTION=none."
        return 1
      fi
      ;;
    age)
      if [ "$has_rcpt" = 0 ]; then ops_err "BACKUP_ENCRYPTION=age butuh BACKUP_AGE_RECIPIENT atau BACKUP_AGE_RECIPIENTS_FILE"; return 1; fi
      if ! command -v age >/dev/null 2>&1; then ops_err "age tidak terpasang (sudo apt install age)"; return 1; fi
      ENC=age
      ;;
    gpg)
      if [ -z "$GPG_PASSPHRASE_FILE" ]; then ops_err "BACKUP_ENCRYPTION=gpg butuh BACKUP_GPG_PASSPHRASE_FILE"; return 1; fi
      if ! command -v gpg >/dev/null 2>&1; then ops_err "gpg tidak terpasang"; return 1; fi
      ENC=gpg
      ;;
    none) ENC=none ;;
    *) ops_err "BACKUP_ENCRYPTION harus auto, age, gpg, atau none"; return 1 ;;
  esac
  case "$ENC" in
    age)
      if [ -n "$AGE_RECIPIENT" ]; then
        case "$AGE_RECIPIENT" in
          age1* | "ssh-ed25519 "* | "ssh-rsa "*) ;;
          *) ops_err "BACKUP_AGE_RECIPIENT harus kunci publik age1... atau ssh-ed25519/ssh-rsa"; return 1 ;;
        esac
      fi
      if [ -n "$AGE_RECIPIENTS_FILE" ] && [ ! -r "$AGE_RECIPIENTS_FILE" ]; then
        ops_err "BACKUP_AGE_RECIPIENTS_FILE tidak terbaca"
        return 1
      fi
      if [ -n "$AGE_IDENTITY_FILE" ] && [ ! -r "$AGE_IDENTITY_FILE" ]; then
        ops_err "BACKUP_AGE_IDENTITY_FILE tidak terbaca"
        return 1
      fi
      OPS_AGE_IDENTITY="$AGE_IDENTITY_FILE"
      ;;
    gpg)
      if [ ! -s "$GPG_PASSPHRASE_FILE" ] || [ ! -r "$GPG_PASSPHRASE_FILE" ]; then
        ops_err "BACKUP_GPG_PASSPHRASE_FILE tidak ada, kosong, atau tidak terbaca"
        return 1
      fi
      if [ -n "$(find "$GPG_PASSPHRASE_FILE" -prune \( -perm -004 -o -perm -040 \) 2>/dev/null)" ]; then
        ops_err "BACKUP_GPG_PASSPHRASE_FILE bisa dibaca pengguna lain; jalankan chmod 600"
        return 1
      fi
      OPS_GPG_PASSFILE="$GPG_PASSPHRASE_FILE"
      ;;
    none)
      if [ -n "$REMOTE" ]; then
        ops_err "BACKUP_REMOTE ditolak untuk backup tanpa enkripsi (BACKUP_ENCRYPTION=none)"
        return 1
      fi
      ops_warn "BACKUP_ENCRYPTION=none: backup TIDAK terenkripsi (hanya dilindungi izin 700/600)"
      ;;
  esac
  return 0
}

enc_suffix() {
  case "$ENC" in
    age) printf '.age' ;;
    gpg) printf '.gpg' ;;
    *) printf '' ;;
  esac
}

# Daftar penerima age untuk MANIFEST: kunci age1 utuh (publik), kunci SSH hanya jenis + sidik.
age_recipients_desc() {
  local r out=""
  {
    [ -z "$AGE_RECIPIENT" ] || printf '%s\n' "$AGE_RECIPIENT"
    [ -z "$AGE_RECIPIENTS_FILE" ] || grep -vE '^[[:space:]]*(#|$)' "$AGE_RECIPIENTS_FILE" || true
  } >"$WORK/.rcpt"
  while IFS= read -r r; do
    case "$r" in
      age1*) out="$out ${r%% *}" ;;
      *) out="$out ${r%% *}:sha256-$(printf '%s' "$r" | awk '{print $2}' | ops_sha256_stdin | cut -c1-16)" ;;
    esac
  done <"$WORK/.rcpt"
  rm -f "$WORK/.rcpt"
  printf '%s' "${out# }"
}

encrypt_file() {
  local in="$1" out="$2"
  case "$ENC" in
    age)
      if [ -n "$AGE_RECIPIENT" ] && [ -n "$AGE_RECIPIENTS_FILE" ]; then
        age -r "$AGE_RECIPIENT" -R "$AGE_RECIPIENTS_FILE" -o "$out" "$in"
      elif [ -n "$AGE_RECIPIENT" ]; then
        age -r "$AGE_RECIPIENT" -o "$out" "$in"
      else
        age -R "$AGE_RECIPIENTS_FILE" -o "$out" "$in"
      fi
      ;;
    gpg) ops_gpg "$OPS_GPG_PASSFILE" --symmetric --cipher-algo AES256 --compress-algo none -o "$out" "$in" ;;
    *) return 1 ;;
  esac
}

# verify_encrypted BERKAS SHA_ASLI: dekripsi ulang bila kuncinya ada di mesin ini; tanpa
# identitas age (kunci privat sengaja di luar server) hanya header yang diperiksa.
verify_encrypted() {
  local f="$1" want="$2" got
  case "$ENC" in
    age)
      [ "$(head -c 21 "$f")" = "age-encryption.org/v1" ] || return 1
      [ -n "$AGE_IDENTITY_FILE" ] || return 0
      got="$(ops_decrypt "$f" | ops_sha256_stdin)" || return 1
      ;;
    gpg) got="$(ops_decrypt "$f" | ops_sha256_stdin)" || return 1 ;;
    *) got="$(ops_sha256 "$f")" ;;
  esac
  [ "$got" = "$want" ]
}

verify_mode_desc() {
  case "$ENC" in
    age) if [ -n "$AGE_IDENTITY_FILE" ]; then printf 'dekripsi ulang + sha256'; else printf 'header age (kunci privat tidak di mesin ini)'; fi ;;
    gpg) printf 'dekripsi ulang + sha256' ;;
    *) printf 'sha256' ;;
  esac
}

# ---------------------------------------------------------------- jadwal
# is_busy: 0 = masa sibuk, 1 = tidak, 2 = tidak diketahui (DB tidak terbaca).
is_busy() {
  local n
  n="$(ops_psql_scalar postgres postgres eventbem "$OPS_SQL_BUSY")" || return 2
  ops_is_uint "$n" || return 2
  if [ "$n" -gt 0 ]; then return 0; fi
  return 1
}

# is_due: 0 bila backup perlu dijalankan sekarang (mode --if-due).
DUE_DESC=""
is_due() {
  local newest age limit mode rc=0
  case "$SCHEDULE" in
    hourly) mode=per-jam ;;
    daily) mode=harian ;;
    *)
      is_busy || rc=$?
      case "$rc" in
        0) mode=per-jam ;;
        1) mode=harian ;;
        *) mode=per-jam; ops_warn "status masa sibuk tidak terbaca dari DB; dianggap sibuk" ;;
      esac
      ;;
  esac
  if [ "$mode" = per-jam ]; then limit=$BUSY_INTERVAL; else limit=$DAILY_INTERVAL; fi
  newest="$(ops_newest_set "$BACKUP_DIR")"
  if [ -z "$newest" ]; then
    DUE_DESC="mode $mode, belum ada set backup"
    return 0
  fi
  age=$(($(ops_now) - $(ops_ts_epoch "$newest")))
  DUE_DESC="mode $mode, set terbaru $newest berumur $((age / 60)) menit"
  [ "$age" -ge "$limit" ]
}

# ---------------------------------------------------------------- langkah backup
preflight_services() {
  local pg abs
  pg="$(ops_cid postgres)"
  abs="$(ops_cid absensi-db)"
  [ -n "$pg" ] || fail "service postgres tidak berjalan (cek: docker compose ps)"
  [ -n "$abs" ] || fail "service absensi-db tidak berjalan (cek: docker compose ps)"
  PG_IMAGE="$(ops_docker inspect -f '{{.Config.Image}}' "$pg" 2>/dev/null)" || PG_IMAGE="-"
  ABS_IMAGE="$(ops_docker inspect -f '{{.Config.Image}}' "$abs" 2>/dev/null)" || ABS_IMAGE="-"
  PG_VERSION="$(ops_psql_scalar postgres postgres eventbem 'SHOW server_version')" || PG_VERSION="-"
}

db_size() {
  local v
  v="$(ops_psql_scalar "$1" "$2" "$3" 'SELECT pg_database_size(current_database())')" || v=0
  ops_is_uint "$v" || v=0
  printf '%s' "$v"
}

# check_disk: sisakan BACKUP_MIN_FREE_MB + 2x ukuran DB (dump sementara + hasil enkripsi);
# disk server dipakai bersama layanan lain dan Postgres sendiri.
NEED_KB=0
AVAIL_KB=0
check_disk() {
  local s1 s2 dir="$BACKUP_DIR"
  while [ ! -d "$dir" ]; do dir="$(dirname "$dir")"; done
  s1="$(db_size postgres postgres eventbem)"
  s2="$(db_size absensi-db absensi absensi)"
  NEED_KB=$((MIN_FREE_MB * 1024 + (s1 + s2) * 2 / 1024))
  AVAIL_KB="$(df -Pk "$dir" | awk 'NR == 2 {print $4}')"
  ops_is_uint "$AVAIL_KB" || AVAIL_KB=0
  [ "$AVAIL_KB" -ge "$NEED_KB" ]
}

dump_one() {
  local svc="$1" user="$2" db="$3" tables="$4" min_data="$5"
  local plain="$WORK/$db.dump" toc="$WORK/.$db.toc" out sha n missing="" t size
  ops_log "pg_dump $db (service $svc)"
  if ! ops_compose exec -T "$svc" pg_dump -U "$user" -d "$db" -Fc --no-password >"$plain"; then
    fail "pg_dump $db gagal"
  fi
  size="$(ops_file_size "$plain")"
  [ "$size" -gt 0 ] || fail "hasil pg_dump $db kosong"
  [ "$(head -c 5 "$plain")" = "PGDMP" ] || fail "hasil pg_dump $db bukan arsip format kustom"
  if ! ops_compose exec -T "$svc" pg_restore --list <"$plain" >"$toc"; then
    fail "pg_restore --list gagal untuk $db (arsip rusak?)"
  fi
  n="$(grep -c ' TABLE DATA ' "$toc" || true)"
  [ "${n:-0}" -ge "$min_data" ] || fail "arsip $db hanya memuat ${n:-0} entri TABLE DATA (minimal $min_data)"
  for t in $tables; do
    grep -qE " TABLE DATA public $t( |\$)" "$toc" || missing="$missing $t"
  done
  [ -z "$missing" ] || fail "arsip $db tidak memuat data tabel:$missing"
  sha="$(ops_sha256 "$plain")"
  if [ "$ENC" = none ]; then
    out="$plain"
  else
    out="$plain$(enc_suffix)"
    encrypt_file "$plain" "$out" || fail "enkripsi $db gagal"
  fi
  verify_encrypted "$out" "$sha" || fail "verifikasi hasil enkripsi $db gagal"
  [ "$ENC" = none ] || rm -f "$plain"
  MANIFEST_FILES="${MANIFEST_FILES}file: ${out##*/} size=$(ops_file_size "$out") sha256_plain=$sha toc_entries=$(grep -c '^[0-9]' "$toc" || true) table_data=$n
"
  SUMMARY="$SUMMARY $db=$(ops_human "$(ops_file_size "$out")")"
  rm -f "$toc"
}

backup_env() {
  local src="$REPO_DIR/.env" out sha
  if [ ! -f "$src" ]; then
    ops_warn ".env tidak ditemukan di $REPO_DIR; salinan .env dilewati"
    MANIFEST_FILES="${MANIFEST_FILES}env: tidak ada
"
    return 0
  fi
  sha="$(ops_sha256 "$src")"
  if [ "$ENC" = none ]; then
    out="$WORK/env"
    cp "$src" "$out"
  else
    out="$WORK/env$(enc_suffix)"
    encrypt_file "$src" "$out" || fail "enkripsi salinan .env gagal"
  fi
  verify_encrypted "$out" "$sha" || fail "verifikasi salinan .env gagal"
  MANIFEST_FILES="${MANIFEST_FILES}file: ${out##*/} size=$(ops_file_size "$out") sha256_plain=$sha
"
}

write_manifest() {
  local commit
  commit="$(git -C "$REPO_DIR" rev-parse HEAD 2>/dev/null)" || commit="-"
  {
    echo "format: eventbemhim-backup/1"
    echo "set: $SET"
    echo "created_utc: $(ops_fmt_epoch "$START" UTC '%Y-%m-%dT%H:%M:%SZ')"
    echo "created_wib: $(ops_fmt_epoch "$START" Asia/Jakarta '%Y-%m-%d %H:%M:%S') WIB"
    echo "reason: $REASON"
    echo "host: $(hostname 2>/dev/null || echo -)"
    echo "repo_commit: $commit"
    echo "encryption: $ENC"
    if [ "$ENC" = age ]; then echo "age_recipients: $(age_recipients_desc)"; fi
    echo "verify: $(verify_mode_desc)"
    echo "pg_image_eventbem: $PG_IMAGE"
    echo "pg_image_absensi: $ABS_IMAGE"
    echo "pg_version: $PG_VERSION"
    printf '%s' "$MANIFEST_FILES"
    echo "duration_s: $(($(date -u +%s) - START))"
  } >"$WORK/MANIFEST.txt"
}

write_sums() {
  local f
  : >"$WORK/SHA256SUMS"
  for f in "$WORK"/*; do
    [ -f "$f" ] || continue
    [ "${f##*/}" != SHA256SUMS ] || continue
    printf '%s  %s\n' "$(ops_sha256 "$f")" "${f##*/}" >>"$WORK/SHA256SUMS"
  done
}

remote_copy() {
  [ -n "$REMOTE" ] || return 0
  ops_log "menyalin set ke luar host (${REMOTE%%:*})"
  case "$REMOTE" in
    rclone:*) rclone copy --immutable "$BACKUP_DIR/$SET" "${REMOTE#rclone:}/$SET" ;;
    rsync:*) rsync -a "$BACKUP_DIR/$SET" "${REMOTE#rsync:}/" ;;
  esac
}

prune_sets() {
  local action name why plan now
  now="$(ops_now)"
  # Rencana dihitung ke variabel dulu: substitusi perintah di dalam here-doc rawan salah urai
  # di bash 3.2.
  plan="$(ops_prune_plan "$BACKUP_DIR" "$now" "$RETENTION_DAYS" "$HOURLY_HOURS" "$KEEP_MIN")"
  while read -r action name why; do
    [ "$action" = delete ] || continue
    if ! printf '%s' "$name" | grep -qE "$OPS_SET_RE"; then continue; fi
    rm -rf -- "${BACKUP_DIR:?}/$name"
    ops_log "retensi: hapus $name ($why)"
  done <<EOF
$plan
EOF
}

clean_stale_partials() {
  local d
  for d in "$BACKUP_DIR"/.partial-*; do
    [ -d "$d" ] || continue
    rm -rf -- "$d"
    ops_warn "sisa backup tidak lengkap dihapus: ${d##*/}"
  done
}

write_last_run() {
  printf '%s %s %s\n' "$1" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$2" >"$BACKUP_DIR/.last-run" 2>/dev/null || true
}

# Dipanggil lewat trap EXIT.
# shellcheck disable=SC2317
on_exit() {
  local rc=$?
  set +e
  if [ -n "$WORK" ] && [ -d "$WORK" ]; then rm -rf -- "$WORK"; fi
  ops_gpg_cleanup
  if [ "$STARTED" = 1 ] && [ "$rc" -ne 0 ]; then
    write_last_run fail "${FAIL_MSG:-exit $rc}"
    ops_hc_ping "$HC_URL" fail "backup gagal: ${FAIL_MSG:-exit $rc}"
  fi
  ops_unlock
  exit "$rc"
}

dry_run_report() {
  local rc=0 svc_pg svc_abs del
  echo "== Rencana backup (dry-run, tidak ada yang ditulis) =="
  echo "repo            : $REPO_DIR"
  if [ -d "$BACKUP_DIR" ]; then echo "folder backup   : $BACKUP_DIR (ada)"; else echo "folder backup   : $BACKUP_DIR (akan dibuat, izin 700)"; fi
  case "$ENC" in
    age) echo "enkripsi        : age ($(verify_mode_desc))" ;;
    gpg) echo "enkripsi        : gpg simetris AES256 ($(verify_mode_desc))" ;;
    *) echo "enkripsi        : TIDAK ADA (BACKUP_ENCRYPTION=none)" ;;
  esac
  echo "retensi         : ${RETENTION_DAYS} hari; semua set <= ${HOURLY_HOURS} jam; 1 set/hari setelahnya; minimal ${KEEP_MIN} set terbaru"
  if [ -n "$REMOTE" ]; then echo "luar host       : ${REMOTE%%:*}"; else echo "luar host       : tidak (lokal saja)"; fi
  if [ -n "$HC_URL" ]; then echo "healthchecks    : aktif"; else echo "healthchecks    : tidak"; fi
  svc_pg="$(ops_cid postgres)"
  svc_abs="$(ops_cid absensi-db)"
  echo "service postgres: $([ -n "$svc_pg" ] && echo berjalan || echo TIDAK BERJALAN)"
  echo "service absensi : $([ -n "$svc_abs" ] && echo berjalan || echo TIDAK BERJALAN)"
  { [ -n "$svc_pg" ] && [ -n "$svc_abs" ]; } || rc=1
  if check_disk; then
    echo "ruang disk      : tersedia $((AVAIL_KB / 1024)) MB, perlu >= $((NEED_KB / 1024)) MB"
  else
    echo "ruang disk      : KURANG (tersedia $((AVAIL_KB / 1024)) MB, perlu >= $((NEED_KB / 1024)) MB)"
    rc=1
  fi
  if [ "$IF_DUE" = 1 ]; then
    if is_due; then echo "jadwal          : jatuh tempo ($DUE_DESC)"; else echo "jadwal          : belum jatuh tempo ($DUE_DESC)"; fi
  fi
  del="$(ops_prune_plan "$BACKUP_DIR" "$(ops_now)" "$RETENTION_DAYS" "$HOURLY_HOURS" "$KEEP_MIN" | awk '$1 == "delete" {printf " %s", $2}')"
  echo "retensi (kini)  : ${del:- tidak ada set yang dihapus}"
  echo "langkah         : pg_dump eventbem + absensi -> pg_restore --list -> enkripsi -> .env -> MANIFEST/SHA256SUMS -> set <UTC>-$REASON"
  return "$rc"
}

main() {
  parse_args "$@"
  load_config
  validate_config || exit 2
  cd "$REPO_DIR"
  ops_check_project || exit 2
  resolve_encryption || exit 2
  if [ "$DRY" = 1 ]; then
    dry_run_report || exit 1
    exit 0
  fi

  if [ ! -d "$BACKUP_DIR" ]; then
    mkdir -p "$BACKUP_DIR" || { ops_err "gagal membuat $BACKUP_DIR"; exit 1; }
  fi
  if [ ! -O "$BACKUP_DIR" ]; then
    ops_err "$BACKUP_DIR bukan milik pengguna ini"
    exit 2
  fi
  chmod 700 "$BACKUP_DIR"
  if ! ops_lock "$BACKUP_DIR/.lock" "$WAIT_LOCK"; then
    ops_log "backup lain sedang berjalan; dilewati"
    exit 75
  fi
  trap on_exit EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  set -o errtrace
  trap 'FAIL_MSG="${FAIL_MSG:-perintah gagal di baris $LINENO}"' ERR
  clean_stale_partials

  if [ "$IF_DUE" = 1 ]; then
    if ! is_due; then
      ops_log "belum jatuh tempo: $DUE_DESC"
      exit 0
    fi
    ops_log "jatuh tempo: $DUE_DESC"
  fi

  STARTED=1
  START="$(date -u +%s)"
  ops_hc_ping "$HC_URL" start
  [ "$ENC" != gpg ] || ops_gpg_init || fail "gagal menyiapkan GNUPGHOME sementara"
  preflight_services
  check_disk || fail "ruang disk kurang di $BACKUP_DIR: tersedia $((AVAIL_KB / 1024)) MB, perlu >= $((NEED_KB / 1024)) MB (BACKUP_MIN_FREE_MB + 2x ukuran DB)"

  SET="$(date -u +%Y%m%dT%H%M%SZ)-$REASON"
  while [ -e "$BACKUP_DIR/$SET" ]; do
    sleep 1
    SET="$(date -u +%Y%m%dT%H%M%SZ)-$REASON"
  done
  WORK="$BACKUP_DIR/.partial-$SET"
  mkdir -m 700 "$WORK"

  dump_one postgres postgres eventbem "$EVENTBEM_TABLES" "$EVENTBEM_MIN_DATA"
  dump_one absensi-db absensi absensi "$ABSENSI_TABLES" "$ABSENSI_MIN_DATA"
  backup_env
  write_manifest
  write_sums
  chmod 600 "$WORK"/*
  mv "$WORK" "$BACKUP_DIR/$SET"
  WORK=""
  ln -sfn "$SET" "$BACKUP_DIR/latest"
  ops_log "set $SET selesai ($ENC):$SUMMARY"

  prune_sets
  remote_copy || fail "salinan luar host gagal (set lokal $SET tetap utuh)"
  write_last_run ok "$SET"
  ops_hc_ping "$HC_URL" "" "set=$SET enc=$ENC$SUMMARY"
  echo "BACKUP_SET=$SET"
}

main "$@"
exit $?
