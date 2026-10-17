#!/usr/bin/env bash
# lib.sh: helper bersama skrip operasi scripts/ops (di-source oleh backup.sh, restore-test.sh,
# dan deploy.sh; bukan untuk dijalankan langsung).
# Prinsip:
#   - tidak pernah mencetak isi .env, nilai rahasia, atau data pribadi;
#   - semua perintah compose lewat $COMPOSE dan docker lewat $DOCKER, sehingga uji skrip bisa
#     memakai tiruan (scripts/ops/tests/run.sh) tanpa menyentuh Docker;
#   - kompatibel bash 3.2 (macOS) dan bash 5 (Linux): tanpa array asosiatif, mapfile, atau
#     opsi GNU-only (date/stat/find/sed) kecuali lewat cabang deteksi.

OPS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
# OPS_REPO_DIR untuk uji (repo tiruan) dan deploy pertama dari salinan skrip tag baru saat repo
# server belum memuat scripts/ops (docs/ops/deploy.md bagian 5); selain itu repo = dua tingkat
# di atas skrip.
REPO_DIR="${OPS_REPO_DIR:-$(cd "$OPS_DIR/../.." && pwd -P)}"
COMPOSE="${COMPOSE:-docker compose}"
DOCKER="${DOCKER:-docker}"
EXPECTED_PROJECT="eventbemhim"
OPS_TAG="${OPS_TAG:-ops}"

# Pola nama set backup: <UTC>-<alasan>, mis. 20261017T021700Z-timer.
OPS_SET_RE='^[0-9]{8}T[0-9]{6}Z(-[a-z0-9-]+)?$'

ops_log() { printf '%s [%s] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$OPS_TAG" "$*" >&2; }
ops_warn() { ops_log "PERINGATAN: $*"; }
ops_err() { ops_log "GALAT: $*"; }

# $COMPOSE/$DOCKER sengaja tidak dikutip: nilainya bisa berupa dua kata ("docker compose").
# shellcheck disable=SC2086
ops_compose() { $COMPOSE "$@"; }
# shellcheck disable=SC2086
ops_docker() { $DOCKER "$@"; }

# ops_env_get KEY: nilai KEY di .env repo tanpa kutip (kosong bila tidak ada; baris terakhir
# menang seperti Compose). Hanya untuk dipakai internal; JANGAN pernah dicetak ke log.
ops_env_get() {
  local f="${OPS_ENV_FILE:-$REPO_DIR/.env}" line v
  [ -r "$f" ] || return 0
  line="$(grep -E "^$1=" "$f" 2>/dev/null | tail -n 1)" || true
  [ -n "$line" ] || return 0
  v="${line#*=}"
  v="${v%$'\r'}"
  case "$v" in
    \"*\") v="${v#\"}"; v="${v%\"}" ;;
    \'*\') v="${v#\'}"; v="${v%\'}" ;;
  esac
  printf '%s' "$v"
}

# ops_cfg KEY DEFAULT: nilai dari lingkungan (walau kosong), lalu .env repo, lalu DEFAULT.
ops_cfg() {
  local key="$1" def="${2-}" isset="" val=""
  case "$key" in '' | *[!A-Z0-9_]*) return 1 ;; esac
  eval "isset=\${$key+x}"
  if [ -n "$isset" ]; then
    eval "val=\${$key}"
  else
    val="$(ops_env_get "$key")"
    [ -n "$val" ] || val="$def"
  fi
  printf '%s' "$val"
}

ops_is_uint() { case "${1-}" in '' | *[!0-9]*) return 1 ;; *) return 0 ;; esac; }

# ops_now: epoch UTC sekarang (OPS_NOW_EPOCH hanya untuk uji retensi/jadwal).
ops_now() {
  if [ -n "${OPS_NOW_EPOCH:-}" ]; then printf '%s' "$OPS_NOW_EPOCH"; else date -u +%s; fi
}

ops_gnu_date() { date -u -d '@0' +%s >/dev/null 2>&1; }

# ops_ts_epoch NAMA_SET: epoch dari awalan YYYYmmddTHHMMSSZ (sufiks -alasan diabaikan).
ops_ts_epoch() {
  local t="${1%%-*}"
  case "$t" in
    [0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]T[0-9][0-9][0-9][0-9][0-9][0-9]Z) ;;
    *) return 1 ;;
  esac
  if ops_gnu_date; then
    date -u -d "${t:0:4}-${t:4:2}-${t:6:2} ${t:9:2}:${t:11:2}:${t:13:2}" +%s
  else
    date -u -j -f '%Y%m%dT%H%M%SZ' "$t" +%s
  fi
}

# ops_fmt_epoch EPOCH ZONA FORMAT, mis. ops_fmt_epoch 0 Asia/Jakarta '%Y-%m-%d %H:%M WIB'.
ops_fmt_epoch() {
  if ops_gnu_date; then TZ="$2" date -d "@$1" +"$3"; else TZ="$2" date -r "$1" +"$3"; fi
}

ops_sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}

ops_sha256_stdin() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum | awk '{print $1}'
  else
    shasum -a 256 | awk '{print $1}'
  fi
}

ops_rand_hex() { od -An -tx1 -N "${1:-16}" /dev/urandom | tr -d ' \n'; }

ops_file_size() { wc -c <"$1" | tr -d ' '; }

# ops_human BYTE -> "12.3 MB"
ops_human() {
  awk -v b="$1" 'BEGIN { split("B KB MB GB TB", u, " "); i = 1
    while (b >= 1024 && i < 5) { b /= 1024; i++ }
    if (i == 1) printf "%d %s", b, u[i]; else printf "%.1f %s", b, u[i] }'
}

# ---------------------------------------------------------------- kunci (tidak jalan ganda)
# ops_lock BERKAS DETIK_TUNGGU: 0 bila kunci didapat, 1 bila sibuk. flock (Linux) dipakai bila
# ada; di macOS memakai direktori kunci berisi PID (kunci basi dari proses mati dibersihkan).
OPS_LOCK_DIR=""
ops_lock() {
  local file="$1" wait="${2:-0}" waited=0 pid
  if command -v flock >/dev/null 2>&1; then
    exec 9>>"$file" || return 1
    if [ "$wait" -gt 0 ]; then flock -w "$wait" 9 || return 1; else flock -n 9 || return 1; fi
    return 0
  fi
  while ! mkdir "$file.d" 2>/dev/null; do
    pid="$(cat "$file.d/pid" 2>/dev/null || true)"
    if [ -n "$pid" ] && ! kill -0 "$pid" 2>/dev/null; then
      rm -rf "$file.d"
      continue
    fi
    [ "$waited" -lt "$wait" ] || return 1
    sleep 1
    waited=$((waited + 1))
  done
  echo "$$" >"$file.d/pid"
  OPS_LOCK_DIR="$file.d"
  return 0
}

ops_unlock() {
  if [ -n "$OPS_LOCK_DIR" ]; then
    rm -rf "$OPS_LOCK_DIR"
    OPS_LOCK_DIR=""
  fi
  exec 9>&- 2>/dev/null || true
}

# ops_hc_ping URL SUFIKS [ISI]: ping healthchecks (URL kosong = tidak ada ping). URL tidak
# pernah dicetak (siapa pun yang tahu URL bisa mengirim ping palsu).
ops_hc_ping() {
  local url="${1-}" suffix="${2-}" body="${3-}"
  [ -n "$url" ] || return 0
  [ -z "$suffix" ] || url="${url%/}/$suffix"
  if ! curl -fsS -m 10 --retry 2 -o /dev/null --data-raw "$body" "$url" 2>/dev/null; then
    ops_warn "ping healthcheck${suffix:+ ($suffix)} gagal; diabaikan"
  fi
  return 0
}

# ops_check_project: tolak bila project compose bukan eventbemhim (env, .env, atau berkas).
ops_check_project() {
  local p
  p="$(ops_cfg COMPOSE_PROJECT_NAME "")"
  if [ -n "$p" ] && [ "$p" != "$EXPECTED_PROJECT" ]; then
    ops_err "COMPOSE_PROJECT_NAME=$p (harus $EXPECTED_PROJECT)"
    return 1
  fi
  if ! grep -qE "^name: ${EXPECTED_PROJECT}\$" "$REPO_DIR/docker-compose.yml" 2>/dev/null; then
    ops_err "$REPO_DIR/docker-compose.yml tidak ada atau bukan project $EXPECTED_PROJECT"
    return 1
  fi
  return 0
}

# ops_cid SERVICE: ID kontainer service yang sedang berjalan (kosong bila tidak berjalan).
ops_cid() {
  local out
  out="$(ops_compose ps -q "$1" 2>/dev/null)" || true
  printf '%s' "${out%%$'\n'*}"
}

# ops_psql_scalar SERVICE USER DB SQL: satu nilai (tanpa spasi) dari psql di kontainer DB.
ops_psql_scalar() {
  local out
  out="$(ops_compose exec -T "$1" psql -X -A -t -q -v ON_ERROR_STOP=1 -U "$2" -d "$3" -c "$4" 2>/dev/null)" || return 1
  printf '%s' "$out" | tr -d '[:space:]'
}

# Jendela freeze per event: dari 00:00 hari H-1 sampai 24:00 hari H+1 di zona event.
OPS_SQL_EVENT_WINDOW="e.status IN ('published', 'closed')
  AND now() >= (date_trunc('day', e.starts_at AT TIME ZONE e.timezone) - interval '1 day') AT TIME ZONE e.timezone
  AND now() <  (date_trunc('day', e.ends_at AT TIME ZONE e.timezone) + interval '2 day') AT TIME ZONE e.timezone"
# Event dalam jendela H-1 s.d. H+1 (freeze deploy). Event data contoh/demo (pembuat akun seed
# is_demo, mis. `seed --contoh`, docs/ops/contoh.md) tidak punya hari-H nyata dan tidak memicu freeze.
# shellcheck disable=SC2034 # dipakai deploy.sh
OPS_SQL_FREEZE="SELECT count(*) FROM events e WHERE $OPS_SQL_EVENT_WINDOW
  AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = e.created_by AND u.is_demo AND u.created_via = 'seed')"
# Masa sibuk backup: pendaftaran sedang dibuka ATAU jendela H-1 s.d. H+1.
# shellcheck disable=SC2034 # dipakai backup.sh
OPS_SQL_BUSY="SELECT count(*) FROM events e WHERE (e.status = 'published'
  AND coalesce(e.registration_opens_at, e.published_at, e.created_at) <= now()
  AND now() < coalesce(e.registration_closes_at, e.ends_at)) OR ($OPS_SQL_EVENT_WINDOW)"

# ---------------------------------------------------------------- enkripsi/dekripsi
OPS_GNUPGHOME=""
OPS_AGE_IDENTITY=""
OPS_GPG_PASSFILE=""

# ops_gpg_init: GNUPGHOME sementara berjalur pendek. gpg selalu memanggil gpg-agent, dan
# soket agent gagal dibuat bila jalurnya melebihi ~100 karakter (jalur TMPDIR panjang).
ops_gpg_init() {
  [ -z "$OPS_GNUPGHOME" ] || return 0
  OPS_GNUPGHOME="$(mktemp -d "${OPS_GPG_HOME_BASE:-/tmp}/ebh-gpg.XXXXXX")"
}

# ops_gpg BERKAS_PASSPHRASE ARG...: gpg non-interaktif tanpa cache passphrase.
ops_gpg() {
  local pf="$1"
  shift
  GNUPGHOME="$OPS_GNUPGHOME" gpg --batch --yes --quiet --no-tty --no-symkey-cache \
    --pinentry-mode loopback --passphrase-file "$pf" "$@"
}

ops_gpg_cleanup() {
  [ -n "$OPS_GNUPGHOME" ] || return 0
  gpgconf --homedir "$OPS_GNUPGHOME" --kill gpg-agent >/dev/null 2>&1 || true
  rm -rf "$OPS_GNUPGHOME"
  OPS_GNUPGHOME=""
}

# ops_decrypt BERKAS: isi asli ke stdout menurut ekstensi (.age, .gpg, selainnya disalin).
# Butuh OPS_AGE_IDENTITY untuk .age, atau OPS_GPG_PASSFILE + ops_gpg_init untuk .gpg.
ops_decrypt() {
  case "$1" in
    *.age) age -d -i "$OPS_AGE_IDENTITY" "$1" ;;
    *.gpg) ops_gpg "$OPS_GPG_PASSFILE" -d -o - "$1" ;;
    *) cat "$1" ;;
  esac
}

# ---------------------------------------------------------------- set backup
# ops_list_sets DIR: nama set lengkap, terbaru dulu.
ops_list_sets() {
  { ls -1 "$1" 2>/dev/null || true; } | { grep -E "$OPS_SET_RE" || true; } | sort -r
}

ops_newest_set() {
  local n
  for n in $(ops_list_sets "$1"); do
    printf '%s' "$n"
    return 0
  done
  return 0
}

# ops_prune_plan DIR NOW HARI JAM_PENUH MIN_SIMPAN: cetak "keep|delete NAMA ALASAN" per set.
#   - MIN_SIMPAN set terbaru selalu disimpan (walau sudah tua, mis. backup lama gagal terus);
#   - set lebih tua dari HARI dihapus;
#   - set berumur <= JAM_PENUH jam disimpan semua (backup per jam saat masa sibuk);
#   - di antara keduanya disimpan satu set (terbaru) per tanggal UTC.
ops_prune_plan() {
  local dir="$1" now="$2" days="$3" hours="$4" keepmin="$5"
  local i=0 name ep age day lastday=""
  for name in $(ops_list_sets "$dir"); do
    ep="$(ops_ts_epoch "$name")" || continue
    age=$((now - ep))
    if [ "$i" -lt "$keepmin" ]; then
      echo "keep $name minimal"
    elif [ "$age" -gt $((days * 86400)) ]; then
      echo "delete $name kedaluwarsa"
    elif [ "$age" -le $((hours * 3600)) ]; then
      echo "keep $name baru"
    else
      day="${name:0:8}"
      if [ "$day" != "$lastday" ]; then
        echo "keep $name harian"
        lastday="$day"
      else
        echo "delete $name penipisan"
      fi
    fi
    i=$((i + 1))
  done
}
