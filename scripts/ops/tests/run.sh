#!/usr/bin/env bash
# run.sh: uji skrip operasi scripts/ops (backup.sh, restore-test.sh, deploy.sh,
# security-scan.sh) TANPA Docker. `docker` dan `curl` diganti tiruan di PATH (folder sementara),
# `trivy` dan `npm` lewat variabel TRIVY/NPM; git memakai repo tiruan dengan origin lokal. Tidak
# menyentuh stack, port 3017, jaringan, atau berkas di luar folder sementara. Jalur age/gpg
# diuji bila alatnya terpasang (dilewati dengan keterangan bila tidak).
#   bash scripts/ops/tests/run.sh
# Exit 0 bila semua lulus.
# Subshell sengaja dipakai untuk mengisolasi variabel lingkungan tiap uji.
# shellcheck disable=SC2030,SC2031
set -uo pipefail

OPS="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
T="$(mktemp -d "${TMPDIR:-/tmp}/ebh-ops-test.XXXXXX")"
T="$(cd "$T" && pwd -P)"
trap 'rm -rf "$T"' EXIT
PASS=0
FAILN=0
SKIPN=0

ok() { PASS=$((PASS + 1)); printf 'ok    %s\n' "$1"; }
bad() { FAILN=$((FAILN + 1)); printf 'GAGAL %s\n' "$1"; [ -z "${2-}" ] || printf '      %s\n' "$2"; }
skip() { SKIPN=$((SKIPN + 1)); printf 'lewat %s (%s)\n' "$1" "$2"; }
check() { # NAMA KONDISI... (dievaluasi dengan test)
  local name="$1"
  shift
  if "$@"; then ok "$name"; else bad "$name" "kondisi: $*"; fi
}
has() { grep -q -- "$2" "$1"; }
# both PREFIX POLA: cari di PREFIX.out dan PREFIX.err (deploy menyalurkan stderr ke tee/stdout).
both() { cat "$1.out" "$1.err" 2>/dev/null | grep -q -- "$2"; }
hasnt() { ! grep -q -- "$2" "$1"; }

# run OUT_PREFIX CMD...: jalankan, simpan stdout/stderr ke $OUT_PREFIX.out/.err, kode ke RC.
RC=0
run() {
  local p="$1"
  shift
  "$@" >"$p.out" 2>"$p.err" </dev/null
  RC=$?
}

# ---------------------------------------------------------------- tiruan docker & curl
mkdir -p "$T/bin" "$T/shim"
export SHIM_DIR="$T/shim"
cat >"$T/bin/docker" <<'SHIM'
#!/usr/bin/env bash
# Tiruan docker/docker compose untuk uji skrip ops. State di $SHIM_DIR.
set -u
S="$SHIM_DIR"
printf '%s\n' "docker $*" >>"$S/calls"
img_id() { awk -v r="$1" '$1 == r { print $2; exit }' "$S/images"; }
set_img() { # REF ID (ID lama yang kehilangan tag tetap "ada" sebagai image menggantung)
  awk -v r="$1" '$1 == r { print $2 }' "$S/images" >>"$S/known_ids"
  awk -v r="$1" '$1 != r' "$S/images" >"$S/images.tmp"
  printf '%s %s\n' "$1" "$2" >>"$S/images.tmp"
  mv "$S/images.tmp" "$S/images"
}
api_new() { awk '$2 == "api" && $4 ~ /^sha256:new/ { f = 1 } END { exit !f }' "$S/containers"; }
toc() {
  local i=1 t
  echo ";"
  echo "; Archive created at 2026-10-17 02:17:03 UTC"
  echo ";"
  for t in $1; do
    [ "$t" = "${SHIM_TOC_MISSING:-}" ] && continue
    printf '%d; 0 16%03d TABLE DATA public %s owner\n' "$i" "$i" "$t"
    i=$((i + 1))
  done
}
psql_answer() { # DB SQL
  case "$2" in
    *pg_database_size*) echo 1048576 ;;
    *server_version*) echo 18.6 ;;
    *registration_opens_at*)
      [ "${SHIM_DB_DOWN:-0}" = 1 ] && return 2
      echo "${SHIM_BUSY:-0}" ;;
    *"FROM events e WHERE"*)
      [ "${SHIM_DB_DOWN:-0}" = 1 ] && return 2
      echo "${SHIM_FREEZE:-0}" ;;
    *"UNION ALL"* | *"count(*) FROM public."*)
      printf '%s\n' "$2" | tr ' ' '\n' | grep -E '^public\.' | sed -e 's/^public\.//' -e 's/$/|3/' ;;
    *goose_db_version*) echo 70 ;;
    *audit_head*) echo "${SHIM_AUDIT:-5|5|5|0|t|t}" ;;
    *eventbem_app*) echo "${SHIM_PRIV_EVB:-truefalsefalse}" ;;
    *absensi_app*) echo truefalse ;;
    *) echo 0 ;;
  esac
}
if [ "${1-}" = compose ]; then
  shift
  proj=""
  while [ $# -gt 0 ]; do
    case "$1" in
      -p | --project-name) proj="$2"; shift 2 ;;
      -f | --file) shift 2 ;;
      *) break ;;
    esac
  done
  cmd="${1-}"
  [ $# -eq 0 ] || shift
  case "$proj" in
    ebh-restore*)
      case "$cmd" in
        config) exit 0 ;;
        up) touch "$S/restore_up"; exit 0 ;;
        down) rm -f "$S/restore_up"; echo "down $proj" >>"$S/restore_log"; exit 0 ;;
        exec)
          [ -f "$S/restore_up" ] || exit 1
          [ "${1-}" = -T ] && shift
          svc="$1"; shift
          case "$1" in
            pg_isready) exit 0 ;;
            pg_restore)
              magic="$(head -c 5)"
              rest="$(wc -c | tr -d ' ')"
              echo "restore $svc magic=$magic bytes=$((rest + 5))" >>"$S/restore_log"
              [ "${SHIM_RESTORE_FAIL:-0}" = 1 ] && exit 1
              exit 0 ;;
            psql)
              sql=""; db=""
              while [ $# -gt 0 ]; do
                case "$1" in
                  -c) sql="$2"; shift ;;
                  -d) db="$2"; shift ;;
                esac
                shift
              done
              if [ -z "$sql" ]; then cat >/dev/null; echo "prep $svc" >>"$S/restore_log"; exit 0; fi
              psql_answer "$db" "$sql"; exit $? ;;
          esac
          exit 0 ;;
        *) exit 0 ;;
      esac
      ;;
  esac
  case "$cmd" in
    version) echo "Docker Compose version v2.99.0-shim" ;;
    config) exit "${SHIM_CONFIG_RC:-0}" ;;
    ps)
      all=0; svc=""
      while [ $# -gt 0 ]; do
        case "$1" in -a) all=1 ;; -q) ;; *) svc="$1" ;; esac
        shift
      done
      awk -v all="$all" -v svc="$svc" '(all == 1 || $5 == "running") && (svc == "" || $2 == svc) { print $1 }' "$S/containers" ;;
    build)
      n=0
      for r in $(awk '$1 ~ /^eventbemhim\/.*:local$/ { print $1 }' "$S/images"); do
        n=$((n + 1))
        set_img "$r" "sha256:new$n${r#eventbemhim/}"
        if [ "${SHIM_BUILD_FAIL:-0}" = 1 ]; then echo "build gagal (tiruan)" >&2; exit 1; fi
      done ;;
    up)
      awk -v imgs="$S/images" -v mig="${SHIM_MIGRATE_EXIT:-0}" -v unh="${SHIM_UNHEALTHY:-0}" '
        BEGIN { while ((getline l < imgs) > 0) { split(l, a, " "); m[a[1]] = a[2] } }
        {
          if ($3 ~ /^eventbemhim\//) $4 = m[$3]
          isnew = ($4 ~ /^sha256:new/)
          if ($8 == "no") { $5 = "exited"; $7 = ($2 == "migrate" && isnew) ? mig : 0 }
          else { $5 = "running"; $6 = (isnew && unh == 1 && $2 == "api") ? "unhealthy" : "healthy" }
          print
        }' "$S/containers" >"$S/containers.tmp" && mv "$S/containers.tmp" "$S/containers"
      if awk '$2 == "migrate" && $7 != 0 { f = 1 } END { exit !f }' "$S/containers"; then
        echo 'service "migrate" didn'"'"'t complete successfully: exit 1' >&2
        exit 1
      fi ;;
    exec)
      [ "${1-}" = -T ] && shift
      svc="$1"; shift
      case "$svc:$1" in
        postgres:pg_dump | absensi-db:pg_dump)
          [ "${SHIM_PGDUMP_FAIL:-}" = "$svc" ] && { echo "pg_dump: galat tiruan" >&2; exit 1; }
          printf 'PGDMP'
          printf 'isi-dump-%s-' "$svc"
          head -c 3000 /dev/zero | tr '\0' 'x' ;;
        postgres:pg_restore | absensi-db:pg_restore)
          cat >/dev/null
          if [ "$svc" = postgres ]; then
            toc "users events registrations payments ledger_entries audit_log goose_db_version organizations tickets attendances certificates outbox"
          else
            toc "passes scans goose_db_version clients devices"
          fi ;;
        postgres:psql | absensi-db:psql)
          sql=""; db=""
          while [ $# -gt 0 ]; do
            case "$1" in -c) sql="$2"; shift ;; -d) db="$2"; shift ;; esac
            shift
          done
          psql_answer "$db" "$sql"; exit $? ;;
        gateway:wget)
          if [ "${SHIM_READY_FAIL:-0}" = 1 ] && api_new; then exit 1; fi
          printf '{"status":"ok"}' ;;
        *) exit 0 ;;
      esac ;;
    *) exit 0 ;;
  esac
  exit 0
fi
case "${1-}" in
  build)
    # security-scan.sh: SHIM_DOCKER_BUILD_FAIL = ref image yang build-nya gagal.
    case " $* " in *" ${SHIM_DOCKER_BUILD_FAIL:-@@} "*) echo "build gagal (tiruan)" >&2; exit 1 ;; esac
    exit 0 ;;
  inspect)
    shift
    fmt=""
    if [ "${1-}" = -f ]; then fmt="$2"; shift 2; fi
    for id in "$@"; do
      line="$(awk -v c="$id" '$1 == c' "$S/containers")"
      [ -n "$line" ] || exit 1
      set -- $line
      h="$6"; [ "$h" = "-" ] && h=""
      case "$fmt" in
        *RestartPolicy*) echo "$2|$5|$h|$7|$8|" ;;
        *else*) echo "$2|$3|$4|${h:-$5}" ;;
        *Labels*) echo "$2|$3|$4" ;;
        *'Config.Image}}|{{.Image'*) echo "$3|$4" ;;
        *Config.Image*) echo "$3" ;;
        *) echo "$id" ;;
      esac
    done ;;
  image)
    shift
    sub="$1"; shift
    case "$sub" in
      inspect)
        fmt=""
        if [ "${1-}" = -f ]; then fmt="$2"; shift 2; fi
        x="$1"
        case "$x" in
          sha256:*) if grep -q " $x\$" "$S/images" || awk -v i="$x" '$4 == i { f = 1 } END { exit !f }' "$S/containers" || grep -qx "$x" "$S/known_ids" 2>/dev/null; then echo "$x"; else exit 1; fi ;;
          *) i="$(img_id "$x")"; [ -n "$i" ] || exit 1; echo "$i" ;;
        esac ;;
      tag)
        src="$1"; dst="$2"
        case "$src" in sha256:*) i="$src" ;; *) i="$(img_id "$src")" ;; esac
        [ -n "$i" ] || exit 1
        old="$(img_id "$dst")"
        [ -z "$old" ] || echo "$old" >>"$S/known_ids"
        set_img "$dst" "$i" ;;
      rm) echo "rm $1" >>"$S/image_rm"; exit 0 ;;
    esac ;;
  *) exit 0 ;;
esac
SHIM

cat >"$T/bin/curl" <<'SHIM'
#!/usr/bin/env bash
# Tiruan curl: smoke test dan ping healthchecks.
set -u
S="$SHIM_DIR"
out=""; fmt=""; url=""; data=""
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out="$2"; shift ;;
    -w) fmt="$2"; shift ;;
    -m | --retry) shift ;;
    --data-raw) data="$2"; shift ;;
    -*) ;;
    *) url="$1" ;;
  esac
  shift
done
printf '%s\n' "curl $url" >>"$S/calls"
case "$url" in
  https://hc.example/*)
    echo "ping ${url#https://hc.example/uuid} ${data}" >>"$S/pings"
    exit 0 ;;
esac
api_new() { awk '$2 == "api" && $4 ~ /^sha256:new/ { f = 1 } END { exit !f }' "$S/containers"; }
code=200; body="ok"
case "$url" in
  */gw-healthz) body="ok" ;;
  */api/healthz)
    body='{"service":"api","status":"ok"}'
    if [ "${SHIM_SMOKE_FAIL:-0}" = 1 ] && api_new; then code=500; body='{"error":"x"}'; fi ;;
  */api/readyz)
    case "${SHIM_READYZ:-404}" in
      200) body='{"status":"ok","checks":{"database":"ok","monitor":"ok"}}' ;;
      503)
        if api_new; then code=503; body='{"status":"degraded","checks":{"database":"ok","monitor":"stale"}}'
        else body='{"status":"ok","checks":{"database":"ok","monitor":"ok"}}'; fi ;;
      *) code=404; body='{"code":"NOT_FOUND"}' ;;
    esac ;;
  */absensi/) body='<!doctype html><html lang="id">' ;;
  */metrics) code=404; body='{"error":"not_found"}' ;;
  */) body='<!DOCTYPE html><html lang="id">' ;;
esac
[ -z "$out" ] || printf '%s' "$body" >"$out"
[ -z "$fmt" ] || printf '%s' "$code"
case "$code" in 2*) exit 0 ;; *) [ -n "$fmt" ] && exit 0 || exit 22 ;; esac
SHIM
chmod +x "$T/bin/docker" "$T/bin/curl"
export PATH="$T/bin:$PATH"

reset_shim() {
  rm -rf "$SHIM_DIR"
  mkdir -p "$SHIM_DIR"
  cat >"$SHIM_DIR/images" <<'EOF'
eventbemhim/gateway:local sha256:oldgateway
eventbemhim/web:local sha256:oldweb
eventbemhim/api:local sha256:oldapi
eventbemhim/worker:local sha256:oldworker
eventbemhim/absensi:local sha256:oldabsensi
postgres:18.6-alpine3.24@sha256:aaaa sha256:pgimage
rabbitmq:4.3.6-management-alpine@sha256:bbbb sha256:rmqimage
EOF
  cat >"$SHIM_DIR/containers" <<'EOF'
c01 gateway eventbemhim/gateway:local sha256:oldgateway running healthy 0 unless-stopped
c02 web eventbemhim/web:local sha256:oldweb running healthy 0 unless-stopped
c03 api eventbemhim/api:local sha256:oldapi running healthy 0 unless-stopped
c04 worker eventbemhim/worker:local sha256:oldworker running healthy 0 unless-stopped
c05 absensi eventbemhim/absensi:local sha256:oldabsensi running healthy 0 unless-stopped
c06 postgres postgres:18.6-alpine3.24@sha256:aaaa sha256:pgimage running healthy 0 unless-stopped
c07 absensi-db postgres:18.6-alpine3.24@sha256:aaaa sha256:pgimage running healthy 0 unless-stopped
c08 rabbitmq rabbitmq:4.3.6-management-alpine@sha256:bbbb sha256:rmqimage running healthy 0 unless-stopped
c09 migrate eventbemhim/api:local sha256:oldapi exited - 0 no
c10 db-init postgres:18.6-alpine3.24@sha256:aaaa sha256:pgimage exited - 0 no
c11 rabbitmq-init eventbemhim/worker:local sha256:oldworker exited - 0 no
EOF
  : >"$SHIM_DIR/calls"
}

# ---------------------------------------------------------------- repo tiruan
REPO="$T/repo"
# gate_tag NAMA COMMIT: tag anotasi dengan pesan berformat sama persis seperti job `tag` di
# .github/workflows/release.yml (kontrak dengan gate_verify di deploy.sh).
gate_tag() {
  git tag -a "$1" -F - <<EOF
Rilis $1

Gerbang-Rilis: lulus
Run: https://github.com/contoh/eventbemhim/actions/runs/1
Commit: $2
Cabang: main
Diperiksa: ci (go, web, ops, gitleaks) + integration (backend, absensi)
EOF
}
make_repo() {
  rm -rf "$REPO" "$T/origin.git"
  git init -q --bare "$T/origin.git"
  git init -q "$REPO"
  (
    cd "$REPO" || exit 1
    git config user.email uji@example.com
    git config user.name uji
    git config commit.gpgsign false
    git config tag.gpgsign false
    printf 'name: eventbemhim\nservices:\n  postgres:\n    image: postgres:18.6-alpine3.24@sha256:aaaa\n' >docker-compose.yml
    printf '.env\n' >.gitignore
    git add docker-compose.yml .gitignore
    git commit -q -m v1
    git tag v1
    c1="$(git rev-parse HEAD)"
    printf '# versi 2\n' >>docker-compose.yml
    git commit -q -am v2
    # v2 = tag rilis seperti buatan .github/workflows/release.yml (lolos gerbang).
    gate_tag v2 "$(git rev-parse HEAD)"
    printf '# versi 3\n' >>docker-compose.yml
    git commit -q -am v3
    # Tag v3-* untuk uji gerbang rilis: anotasi tanpa penanda, ringan, dan penanda commit lain.
    git tag -a v3-manual -m "rilis manual"
    git tag v3-ringan
    gate_tag v3-salah "$c1"
    git remote add origin "$T/origin.git"
    git push -q origin HEAD:refs/heads/main --tags
    git checkout -q --detach v1
  )
  printf 'PUBLIC_BASE_URL=http://127.0.0.1:3017\nDEMO_MODE=false\n' >"$REPO/.env"
}

export OPS_REPO_DIR="$REPO"
export OPS_GPG_HOME_BASE="${OPS_GPG_HOME_BASE:-${TMPDIR:-/tmp}}"
OPS_GPG_HOME_BASE="${OPS_GPG_HOME_BASE%/}"
unset BACKUP_DIR BACKUP_ENCRYPTION BACKUP_AGE_RECIPIENT BACKUP_AGE_RECIPIENTS_FILE BACKUP_AGE_IDENTITY_FILE \
  BACKUP_GPG_PASSPHRASE_FILE BACKUP_REMOTE BACKUP_HEALTHCHECK_URL BACKUP_SCHEDULE COMPOSE_FILE COMPOSE_PROJECT_NAME \
  COMPOSE DOCKER OPS_NOW_EPOCH 2>/dev/null || true

make_repo
reset_shim

# ================================================================ lib.sh
echo "== lib.sh"
if (
  # shellcheck source=../lib.sh
  source "$OPS/lib.sh"
  e="$(ops_ts_epoch 20261017T021700Z-timer)"
  [ "$e" = 1792203420 ] || { echo "epoch salah: $e"; exit 1; }
  [ "$(ops_fmt_epoch "$e" Asia/Jakarta '%Y-%m-%d %H:%M')" = "2026-10-17 09:17" ] || exit 1
  ! ops_ts_epoch bukan-set >/dev/null 2>&1 || exit 1
); then ok "ops_ts_epoch dan ops_fmt_epoch (UTC -> WIB)"; else bad "ops_ts_epoch dan ops_fmt_epoch (UTC -> WIB)"; fi

if (
  printf 'BACKUP_X="kutip ganda"\nBACKUP_Y=nilai\r\nBACKUP_Z=lama\nBACKUP_Z=baru\n' >"$T/env.cfg"
  export OPS_ENV_FILE="$T/env.cfg"
  # shellcheck source=../lib.sh
  source "$OPS/lib.sh"
  [ "$(ops_cfg BACKUP_X d)" = "kutip ganda" ] || exit 1
  [ "$(ops_cfg BACKUP_Y d)" = "nilai" ] || exit 1
  [ "$(ops_cfg BACKUP_Z d)" = "baru" ] || exit 1
  [ "$(ops_cfg BACKUP_W bawaan)" = "bawaan" ] || exit 1
  BACKUP_X="dari-env" && export BACKUP_X
  [ "$(ops_cfg BACKUP_X d)" = "dari-env" ] || exit 1
  BACKUP_X="" && [ "$(ops_cfg BACKUP_X d)" = "" ] || exit 1
  ! ops_cfg 'X;rm' d >/dev/null 2>&1 || exit 1
); then ok "ops_cfg: lingkungan > .env (kutip, CRLF, baris terakhir) > default"; else bad "ops_cfg: lingkungan > .env > default"; fi

if (
  # shellcheck source=../lib.sh
  source "$OPS/lib.sh"
  d="$T/prune"
  mkdir -p "$d"
  now="$(ops_ts_epoch 20261020T120000Z)"
  for n in 20261020T113000Z-timer 20261020T103000Z-timer 20261019T090000Z-pre-deploy 20261018T200000Z-timer \
    20261018T100000Z-timer 20261018T090000Z-timer 20261017T230000Z-timer 20261017T050000Z-timer \
    20261008T120000Z-timer 20261001T120000Z-timer; do mkdir -p "$d/$n"; done
  mkdir -p "$d/.partial-20261020T115900Z-timer" "$d/bukan-set"
  ops_prune_plan "$d" "$now" 14 48 3 >"$T/prune.plan"
  grep -q '^keep 20261020T113000Z-timer minimal' "$T/prune.plan" &&
    grep -q '^keep 20261019T090000Z-pre-deploy minimal' "$T/prune.plan" &&
    grep -q '^keep 20261018T200000Z-timer baru' "$T/prune.plan" &&
    grep -q '^keep 20261018T100000Z-timer harian' "$T/prune.plan" &&
    grep -q '^delete 20261018T090000Z-timer penipisan' "$T/prune.plan" &&
    grep -q '^keep 20261017T230000Z-timer harian' "$T/prune.plan" &&
    grep -q '^delete 20261017T050000Z-timer penipisan' "$T/prune.plan" &&
    grep -q '^keep 20261008T120000Z-timer harian' "$T/prune.plan" &&
    grep -q '^delete 20261001T120000Z-timer kedaluwarsa' "$T/prune.plan" &&
    ! grep -q 'partial\|bukan-set' "$T/prune.plan"
); then
  ok "retensi: minimal 3, semua <=48 jam, 1/hari, hapus >14 hari, abaikan .partial"
else
  bad "retensi: minimal 3, semua <=48 jam, 1/hari, hapus >14 hari"
  cat "$T/prune.plan" 2>/dev/null
fi

if (
  # shellcheck source=../lib.sh
  source "$OPS/lib.sh"
  d="$T/prune2"
  mkdir -p "$d/20260101T000000Z-timer" "$d/20260102T000000Z-timer"
  ops_prune_plan "$d" "$(ops_ts_epoch 20261020T000000Z)" 14 48 3 | grep -c '^keep' | grep -qx 2
); then ok "retensi: set lama tetap disimpan bila hanya itu yang ada (backup gagal berhari-hari)"; else bad "retensi: set lama dipertahankan"; fi

# ================================================================ backup.sh
echo "== backup.sh"
BK="$T/backups"
export BACKUP_DIR="$BK"
run "$T/b0" bash "$OPS/backup.sh"
check "backup menolak jalan tanpa enkripsi (exit 2)" [ "$RC" = 2 ]
check "pesan menjelaskan cara mengaktifkan enkripsi" has "$T/b0.err" "BACKUP_AGE_RECIPIENT"
check "tidak ada folder backup dibuat saat ditolak" [ ! -e "$BK" ]

BACKUP_DIR="$REPO/cadangan" run "$T/b1" env BACKUP_ENCRYPTION=none bash "$OPS/backup.sh"
check "BACKUP_DIR di dalam repo ditolak (exit 2)" [ "$RC" = 2 ]
run "$T/b2" env BACKUP_DIR=relatif BACKUP_ENCRYPTION=none bash "$OPS/backup.sh"
check "BACKUP_DIR relatif ditolak" [ "$RC" = 2 ]
run "$T/b3" env BACKUP_ENCRYPTION=none BACKUP_REMOTE=rsync:/tmp/x bash "$OPS/backup.sh"
check "salinan luar host tanpa enkripsi ditolak" [ "$RC" = 2 ]

run "$T/b4" env BACKUP_ENCRYPTION=none bash "$OPS/backup.sh" --dry-run
check "dry-run sukses" [ "$RC" = 0 ]
check "dry-run menampilkan rencana" has "$T/b4.out" "Rencana backup"
check "dry-run tidak membuat apa pun" [ ! -e "$BK" ]
check "dry-run tidak memanggil pg_dump" hasnt "$SHIM_DIR/calls" "pg_dump"

if command -v age >/dev/null 2>&1 && command -v age-keygen >/dev/null 2>&1; then
  age-keygen -o "$T/age.key" 2>/dev/null
  AGE_PUB="$(age-keygen -y "$T/age.key")"
  : >"$SHIM_DIR/calls"
  run "$T/b5" env BACKUP_AGE_RECIPIENT="$AGE_PUB" BACKUP_AGE_IDENTITY_FILE="$T/age.key" \
    BACKUP_HEALTHCHECK_URL=https://hc.example/uuid bash "$OPS/backup.sh" --reason "Uji Manual!"
  check "backup age sukses" [ "$RC" = 0 ]
  SETN="$(sed -n 's/^BACKUP_SET=//p' "$T/b5.out")"
  check "stdout memuat BACKUP_SET=<nama> dengan alasan tersanitasi" bash -c "printf '%s' '$SETN' | grep -Eq '^[0-9]{8}T[0-9]{6}Z-uji-manual\$'"
  S1="$BK/$SETN"
  check "set berisi dump terenkripsi, env, MANIFEST, SHA256SUMS" bash -c "[ -f '$S1/eventbem.dump.age' ] && [ -f '$S1/absensi.dump.age' ] && [ -f '$S1/env.age' ] && [ -f '$S1/MANIFEST.txt' ] && [ -f '$S1/SHA256SUMS' ]"
  check "tidak ada dump teks-asli tersisa" bash -c "! ls '$S1' | grep -qE '\\.dump\$|^env\$'"
  check "tidak ada folder .partial tersisa" bash -c "! ls -a '$BK' | grep -q '^\\.partial'"
  check "izin folder backup 700" bash -c "[ -z \"\$(find '$BK' -maxdepth 0 -perm -007)\" ] && [ -z \"\$(find '$BK' -maxdepth 0 -perm -070)\" ]"
  check "izin berkas set 600" bash -c "[ -z \"\$(find '$S1' -type f \\( -perm -004 -o -perm -040 \\))\" ]"
  check "symlink latest menunjuk set baru" [ "$(readlink "$BK/latest")" = "$SETN" ]
  age -d -i "$T/age.key" "$S1/eventbem.dump.age" >"$T/dec.dump" 2>/dev/null
  check "dump eventbem bisa didekripsi dan diawali PGDMP" [ "$(head -c 5 "$T/dec.dump")" = PGDMP ]
  age -d -i "$T/age.key" "$S1/env.age" >"$T/dec.env" 2>/dev/null
  check "salinan .env terenkripsi identik dengan .env" cmp -s "$T/dec.env" "$REPO/.env"
  check "MANIFEST mencatat enkripsi, verifikasi, dan penerima" bash -c "grep -q '^encryption: age' '$S1/MANIFEST.txt' && grep -q '^verify: dekripsi ulang' '$S1/MANIFEST.txt' && grep -q '^age_recipients: age1' '$S1/MANIFEST.txt'"
  check "MANIFEST tidak memuat isi .env" hasnt "$S1/MANIFEST.txt" "PUBLIC_BASE_URL"
  check "log tidak memuat isi .env" bash -c "! grep -q 'PUBLIC_BASE_URL\\|127.0.0.1:3017' '$T/b5.err' '$T/b5.out'"
  check "SHA256SUMS valid" bash -c "source '$OPS/lib.sh' && cd '$S1' && while read -r h n; do [ \"\$(ops_sha256 \"\$n\")\" = \"\$h\" ] || exit 1; done < SHA256SUMS"
  check "ping start lalu sukses (tanpa URL di log)" bash -c "grep -q '^ping /start' '$SHIM_DIR/pings' && grep -q '^ping  set=' '$SHIM_DIR/pings' && ! grep -q 'hc.example' '$T/b5.err'"
  check ".last-run ok" bash -c "grep -q '^ok ' '$BK/.last-run'"

  # restore-test: verifikasi tanpa Docker, lalu jalur penuh dengan compose tiruan.
  echo "== restore-test.sh"
  run "$T/r1" bash "$OPS/restore-test.sh" --dry-run --identity "$T/age.key"
  check "restore-test --dry-run lulus (sha256 + dekripsi)" [ "$RC" = 0 ]
  check "restore-test --dry-run melaporkan integritas" has "$T/r1.out" "cocok dengan MANIFEST"
  run "$T/r1b" bash "$OPS/restore-test.sh" --dry-run
  check "restore-test --dry-run tanpa kunci tetap cek SHA256SUMS" bash -c "[ $RC = 0 ] && grep -q 'dekripsi dilewati' '$T/r1b.out'"
  : >"$SHIM_DIR/calls"
  run "$T/r2" bash "$OPS/restore-test.sh" --identity "$T/age.key"
  check "restore-test penuh lulus (compose tiruan)" [ "$RC" = 0 ]
  check "restore-test melaporkan LULUS dan RTO" bash -c "grep -q 'HASIL            : LULUS' '$T/r2.out' && grep -q 'RTO komponen DB' '$T/r2.out'"
  check "kedua DB di-restore dari aliran terdekripsi (PGDMP)" bash -c "grep -q 'restore pg magic=PGDMP' '$SHIM_DIR/restore_log' && grep -q 'restore absensi-db magic=PGDMP' '$SHIM_DIR/restore_log'"
  check "role disiapkan sebelum restore" bash -c "grep -q 'prep pg' '$SHIM_DIR/restore_log' && grep -q 'prep absensi-db' '$SHIM_DIR/restore_log'"
  check "project uji dibongkar (down -v)" bash -c "[ ! -f '$SHIM_DIR/restore_up' ] && grep -q 'down ebh-restore' '$SHIM_DIR/restore_log'"
  check "restore-test hanya memanggil compose dengan -p ebh-restore" bash -c "! grep '^docker compose' '$SHIM_DIR/calls' | grep -v '^docker compose version' | grep -vq -- '-p ebh-restore '"
  check "folder kerja uji dibersihkan" bash -c "! ls -a '$BK' | grep -q '^\\.restore-test\\.'"
  check "status uji restore ditulis" bash -c "grep -q '^ok ' '$BK/.restore-test-last'"
  SHIM_AUDIT="5|5|4|0|t|t" run "$T/r3" bash "$OPS/restore-test.sh" --identity "$T/age.key"
  check "restore-test gagal bila audit_head tidak cocok" bash -c "[ $RC = 1 ] && grep -q 'rantai audit     : RUSAK' '$T/r3.out'"
  SHIM_PRIV_EVB="truetruefalse" run "$T/r4" bash "$OPS/restore-test.sh" --identity "$T/age.key"
  check "restore-test gagal bila eventbem_app bisa UPDATE audit_log" [ "$RC" = 1 ]
  RESTORE_PROJECT=eventbemhim run "$T/r5" bash "$OPS/restore-test.sh" --identity "$T/age.key"
  check "restore-test menolak project produksi (exit 2)" [ "$RC" = 2 ]
  cp -R "$S1" "$T/rusak"
  printf 'x' >>"$T/rusak/absensi.dump.age"
  run "$T/r6" bash "$OPS/restore-test.sh" --dry-run --set "$T/rusak" --identity "$T/age.key"
  check "restore-test mendeteksi berkas rusak" bash -c "[ $RC = 1 ] && grep -q 'tidak cocok' '$T/r6.err'"
  run "$T/r7" bash "$OPS/restore-test.sh" --identity "$T/age.key" --set "$T/rusak"
  check "restore-test tidak menaikkan project bila set rusak" bash -c "[ $RC = 1 ] && [ ! -f '$SHIM_DIR/restore_up' ]"

  echo "== backup.sh (lanjutan)"
  # Jadwal --if-due: set baru (0 menit) -> belum jatuh tempo baik sibuk maupun tidak.
  run "$T/b6" env BACKUP_AGE_RECIPIENT="$AGE_PUB" bash "$OPS/backup.sh" --if-due --reason timer
  check "--if-due: set baru ada -> dilewati tanpa set baru" bash -c "[ $RC = 0 ] && grep -q 'belum jatuh tempo' '$T/b6.err' && ! grep -q BACKUP_SET '$T/b6.out'"
  NOW_PLUS_1H=$(($(date -u +%s) + 3700))
  OPS_NOW_EPOCH=$NOW_PLUS_1H SHIM_BUSY=0 run "$T/b7" env BACKUP_AGE_RECIPIENT="$AGE_PUB" bash "$OPS/backup.sh" --if-due --dry-run
  check "--if-due: 1 jam, tidak sibuk -> belum jatuh tempo (harian)" has "$T/b7.out" "belum jatuh tempo (mode harian"
  OPS_NOW_EPOCH=$NOW_PLUS_1H SHIM_BUSY=2 run "$T/b8" env BACKUP_AGE_RECIPIENT="$AGE_PUB" bash "$OPS/backup.sh" --if-due --dry-run
  check "--if-due: 1 jam, pendaftaran dibuka -> jatuh tempo (per jam)" has "$T/b8.out" "jatuh tempo (mode per-jam"
  OPS_NOW_EPOCH=$NOW_PLUS_1H SHIM_DB_DOWN=1 run "$T/b9" env BACKUP_AGE_RECIPIENT="$AGE_PUB" bash "$OPS/backup.sh" --if-due --dry-run
  check "--if-due: DB tidak terbaca -> dianggap sibuk" bash -c "grep -q 'jatuh tempo (mode per-jam' '$T/b9.out' && grep -q 'dianggap sibuk' '$T/b9.err'"
  OPS_NOW_EPOCH=$(($(date -u +%s) + 86400)) SHIM_BUSY=0 run "$T/b10" env BACKUP_AGE_RECIPIENT="$AGE_PUB" bash "$OPS/backup.sh" --if-due --dry-run
  check "--if-due: 24 jam, tidak sibuk -> jatuh tempo (harian)" has "$T/b10.out" "jatuh tempo (mode harian"

  # Gagal di tengah: tidak ada set setengah jadi, ping /fail, .last-run fail.
  : >"$SHIM_DIR/pings"
  SHIM_PGDUMP_FAIL=absensi-db run "$T/b11" env BACKUP_AGE_RECIPIENT="$AGE_PUB" BACKUP_HEALTHCHECK_URL=https://hc.example/uuid bash "$OPS/backup.sh"
  check "pg_dump gagal -> exit 1" [ "$RC" = 1 ]
  check "pg_dump gagal -> tidak ada set baru/.partial, dump teks-asli terhapus" bash -c "[ \$(ls '$BK' | grep -cE '^[0-9]{8}T') = 1 ] && ! ls -a '$BK' | grep -q '^\\.partial'"
  check "pg_dump gagal -> ping /fail berisi alasan" has "$SHIM_DIR/pings" "^ping /fail backup gagal: pg_dump absensi gagal"
  check "pg_dump gagal -> .last-run fail" bash -c "grep -q '^fail ' '$BK/.last-run'"
  SHIM_TOC_MISSING=audit_log run "$T/b12" env BACKUP_AGE_RECIPIENT="$AGE_PUB" bash "$OPS/backup.sh"
  check "arsip tanpa data audit_log ditolak" bash -c "[ $RC = 1 ] && grep -q 'tidak memuat data tabel: audit_log' '$T/b12.err'"

  # Kunci: backup lain berjalan -> exit 75.
  if command -v flock >/dev/null 2>&1; then
    (flock 9 && sleep 3) 9>>"$BK/.lock" &
    LOCKPID=$!
    sleep 0.5
  else
    mkdir -p "$BK/.lock.d"
    echo $$ >"$BK/.lock.d/pid"
    LOCKPID=""
  fi
  run "$T/b13" env BACKUP_AGE_RECIPIENT="$AGE_PUB" bash "$OPS/backup.sh"
  check "backup lain berjalan -> exit 75, tanpa set baru" bash -c "[ $RC = 75 ] && grep -q 'sedang berjalan' '$T/b13.err'"
  if [ -n "$LOCKPID" ]; then wait "$LOCKPID" 2>/dev/null; else rm -rf "$BK/.lock.d"; fi
  if ! command -v flock >/dev/null 2>&1; then
    mkdir -p "$BK/.lock.d"
    echo 999999 >"$BK/.lock.d/pid"
    run "$T/b14" env BACKUP_AGE_RECIPIENT="$AGE_PUB" bash "$OPS/backup.sh" --reason kunci-basi
    check "kunci basi (PID mati) dibersihkan" [ "$RC" = 0 ]
  fi

  # Retensi + salinan luar host (rsync ke folder lokal).
  for n in 20250101T000000Z-timer 20250102T000000Z-timer; do mkdir -p "$BK/$n"; done
  mkdir -p "$T/remote"
  run "$T/b15" env BACKUP_AGE_RECIPIENT="$AGE_PUB" BACKUP_REMOTE="rsync:$T/remote" BACKUP_KEEP_MIN=1 bash "$OPS/backup.sh"
  S2="$(sed -n 's/^BACKUP_SET=//p' "$T/b15.out")"
  check "retensi menghapus set > 14 hari" bash -c "[ $RC = 0 ] && [ ! -d '$BK/20250101T000000Z-timer' ] && [ ! -d '$BK/20250102T000000Z-timer' ]"
  check "salinan rsync ke tujuan luar host" [ -f "$T/remote/$S2/eventbem.dump.age" ]
  mkdir -p "$BK/.partial-20250101T000000Z-x" && touch "$BK/.partial-20250101T000000Z-x/eventbem.dump"
  run "$T/b16" env BACKUP_AGE_RECIPIENT="$AGE_PUB" bash "$OPS/backup.sh"
  check "sisa .partial (dump teks-asli) dibersihkan saat backup berikutnya" bash -c "[ $RC = 0 ] && [ ! -d '$BK/.partial-20250101T000000Z-x' ]"
else
  skip "jalur age (backup + restore-test)" "age/age-keygen tidak terpasang"
fi

# gpg: soket gpg-agent butuh jalur pendek; OPS_GPG_HOME_BASE default /tmp.
if command -v gpg >/dev/null 2>&1 && [ -d "$OPS_GPG_HOME_BASE" ] && [ -w "$OPS_GPG_HOME_BASE" ] && [ "${#OPS_GPG_HOME_BASE}" -le 40 ]; then
  echo "== gpg"
  BKG="$T/backups-gpg"
  printf 'passphrase-uji-%s\n' "$(od -An -tx1 -N8 /dev/urandom | tr -d ' \n')" >"$T/pass"
  chmod 644 "$T/pass"
  run "$T/g0" env BACKUP_DIR="$BKG" BACKUP_GPG_PASSPHRASE_FILE="$T/pass" bash "$OPS/backup.sh"
  check "gpg: berkas passphrase yang bisa dibaca orang lain ditolak" bash -c "[ $RC = 2 ] && grep -q 'chmod 600' '$T/g0.err'"
  chmod 600 "$T/pass"
  run "$T/g1" env BACKUP_DIR="$BKG" BACKUP_GPG_PASSPHRASE_FILE="$T/pass" bash "$OPS/backup.sh"
  SG="$BKG/$(sed -n 's/^BACKUP_SET=//p' "$T/g1.out")"
  check "gpg: backup sukses dengan dump .gpg" bash -c "[ $RC = 0 ] && [ -f '$SG/eventbem.dump.gpg' ] && grep -q '^encryption: gpg' '$SG/MANIFEST.txt'"
  run "$T/g2" env BACKUP_DIR="$BKG" bash "$OPS/restore-test.sh" --dry-run --passphrase-file "$T/pass"
  check "gpg: restore-test --dry-run mendekripsi dan mencocokkan" [ "$RC" = 0 ]
  check "gpg: GNUPGHOME sementara dibersihkan" bash -c "! ls '$OPS_GPG_HOME_BASE' 2>/dev/null | grep -q '^ebh-gpg\\.'"
else
  skip "jalur gpg" "gpg tidak terpasang atau OPS_GPG_HOME_BASE tidak berjalur pendek"
fi

# ================================================================ deploy.sh
echo "== deploy.sh"
export DEPLOY_STATE_DIR="$T/state" BACKUP_ENCRYPTION=none BACKUP_DIR="$T/backups-deploy" \
  SMOKE_RETRIES=2 SMOKE_SLEEP=0 HEALTH_POLL=0
head_desc() { git -C "$REPO" describe --tags --always HEAD; }
tag_of() { awk -v r="$1" '$1 == r { print $2 }' "$SHIM_DIR/images"; }
cid_img() { awk -v s="$1" '$2 == s { print $4 }' "$SHIM_DIR/containers"; }

make_repo
reset_shim
run "$T/d0" bash "$OPS/deploy.sh" v2 --dry-run
check "deploy --dry-run sukses" [ "$RC" = 0 ]
check "deploy --dry-run menampilkan rencana v1 -> v2" bash -c "grep -q 'dari            : v1' '$T/d0.out' && grep -q 'ke              : v2' '$T/d0.out'"
check "deploy --dry-run: tag dari workflow release lolos gerbang rilis" bash -c "grep -q 'gerbang rilis   : lulus https://github.com/contoh/eventbemhim/actions/runs/1' '$T/d0.out'"
check "deploy --dry-run tidak mengubah HEAD/tag/kontainer" bash -c "[ \"\$(git -C '$REPO' describe --tags HEAD)\" = v1 ] && ! grep -qE 'image tag|compose (build|up)' '$SHIM_DIR/calls'"

run "$T/d1" bash "$OPS/deploy.sh" v2
check "deploy tanpa --yes di non-TTY ditolak (exit 2)" [ "$RC" = 2 ]

SHIM_FREEZE=1 run "$T/d2" bash "$OPS/deploy.sh" v2 --yes
check "freeze H-1..H+1 aktif -> ditolak (exit 5)" bash -c "[ $RC = 5 ]" && check "pesan freeze aktif" both "$T/d2" "freeze aktif"
SHIM_DB_DOWN=1 run "$T/d3" bash "$OPS/deploy.sh" v2 --yes
check "status freeze tidak terbaca -> ditolak (gagal-tertutup)" [ "$RC" = 5 ]
mkdir -p "$DEPLOY_STATE_DIR" && echo "pendaftaran ramai" >"$DEPLOY_STATE_DIR/FREEZE"
run "$T/d4" bash "$OPS/deploy.sh" v2 --yes
check "berkas FREEZE manual -> ditolak" [ "$RC" = 5 ] && check "pesan menyebut isi FREEZE" both "$T/d4" "pendaftaran ramai"
rm -f "$DEPLOY_STATE_DIR/FREEZE"
echo "# ubah lokal" >>"$REPO/docker-compose.yml"
run "$T/d5" bash "$OPS/deploy.sh" v2 --yes
check "repo kotor -> ditolak (exit 5)" [ "$RC" = 5 ]
git -C "$REPO" checkout -q -- docker-compose.yml

: >"$SHIM_DIR/calls"
run "$T/d6" bash "$OPS/deploy.sh" v2 --yes
check "deploy v2 sukses (exit 0)" [ "$RC" = 0 ]
check "HEAD sekarang v2" [ "$(head_desc)" = v2 ]
check "tag :prev = image yang berjalan sebelumnya" bash -c "[ '$(tag_of eventbemhim/api:prev)' = sha256:oldapi ] && [ '$(tag_of eventbemhim/web:prev)' = sha256:oldweb ]"
check "kontainer api memakai image baru" bash -c "case '$(cid_img api)' in sha256:new*) exit 0;; *) exit 1;; esac"
check "urutan: backup -> tag -> build -> up" bash -c "awk '/pg_dump/ && !b { b = NR } /image tag sha256:oldapi eventbemhim\\/api:prev/ && !t { t = NR } /compose build/ && !c { c = NR } /compose up -d --no-build/ && !u { u = NR } END { exit !(b && t && c && u && b < t && t < c && c < u) }' '$SHIM_DIR/calls'"
check "state ok + riwayat + log deploy" bash -c "grep -q '^status=ok' '$DEPLOY_STATE_DIR/last-deploy.state' && grep -q ' ok backup=' '$DEPLOY_STATE_DIR/deploy-history.log' && ls '$DEPLOY_STATE_DIR/logs' | grep -q '^deploy-'"
check "smoke menyentuh semua titik" bash -c "for p in gw-healthz api/healthz api/readyz absensi/ metrics; do grep -q \"curl http://127.0.0.1:3017/\$p\" '$SHIM_DIR/calls' || exit 1; done; grep -q 'exec -T gateway wget' '$SHIM_DIR/calls'"
check "readyz publik 404 dicatat sebagai dilewati" both "$T/d6" "rute belum ada"

run "$T/d7" bash "$OPS/deploy.sh" --status
check "--status menampilkan versi, deploy terakhir, freeze, backup" bash -c "[ $RC = 0 ] && grep -q 'deploy terakhir : ok' '$T/d7.out' && grep -q 'freeze          : tidak aktif' '$T/d7.out' && grep -q 'backup terbaru  : ' '$T/d7.out'"
check "--status menampilkan gerbang rilis versi berjalan" has "$T/d7.out" "gerbang rilis   : lulus (tag v2"
check "state mencatat gerbang rilis" has "$DEPLOY_STATE_DIR/last-deploy.state" "^release_gate=lulus"

run "$T/d8" bash "$OPS/deploy.sh" --rollback --yes
check "--rollback manual sukses kembali ke v1" bash -c "[ $RC = 0 ] && [ \"\$(git -C '$REPO' describe --tags HEAD)\" = v1 ] && [ '$(cid_img api)' = sha256:oldapi ]"
run "$T/d9" bash "$OPS/deploy.sh" --rollback --yes
check "--rollback kedua ditolak (bukan deploy sukses terakhir)" [ "$RC" = 1 ]

# Smoke gagal setelah up -> rollback otomatis.
make_repo
reset_shim
SHIM_SMOKE_FAIL=1 run "$T/d10" bash "$OPS/deploy.sh" v2 --yes
check "smoke gagal -> rollback otomatis, exit 3" [ "$RC" = 3 ]
check "rollback: HEAD kembali ke v1" [ "$(head_desc)" = v1 ]
check "rollback: tag :local kembali ke image lama" bash -c "[ '$(tag_of eventbemhim/api:local)' = sha256:oldapi ] && [ '$(tag_of eventbemhim/web:local)' = sha256:oldweb ]"
check "rollback: kontainer kembali ke image lama" [ "$(cid_img api)" = sha256:oldapi ]
check "rollback: state rolled-back" has "$DEPLOY_STATE_DIR/last-deploy.state" "^status=rolled-back"
check "rollback: catatan skema dicetak" both "$T/d10" "Catatan skema"

# Migrasi gagal (one-shot exit 1) -> up gagal -> rollback.
make_repo
reset_shim
SHIM_MIGRATE_EXIT=1 run "$T/d11" bash "$OPS/deploy.sh" v2 --yes
check "migrate gagal -> rollback otomatis, exit 3" bash -c "[ $RC = 3 ] && [ '$(cid_img api)' = sha256:oldapi ]"

# Service tidak sehat sampai batas waktu -> rollback.
make_repo
reset_shim
SHIM_UNHEALTHY=1 run "$T/d12" bash "$OPS/deploy.sh" v2 --yes --health-timeout 1
check "api unhealthy -> rollback otomatis, exit 3" [ "$RC" = 3 ]
check "pesan menyebut api(unhealthy)" both "$T/d12" "belum sehat: api(unhealthy)"

# Build gagal -> tag dan commit dikembalikan, stack tidak disentuh.
make_repo
reset_shim
SHIM_BUILD_FAIL=1 run "$T/d13" bash "$OPS/deploy.sh" v2 --yes
check "build gagal -> exit 1 tanpa up" bash -c "[ $RC = 1 ] && ! grep -q 'compose up' '$SHIM_DIR/calls'"
check "build gagal -> tag :local dan HEAD dikembalikan" bash -c "[ '$(tag_of eventbemhim/gateway:local)' = sha256:oldgateway ] && [ \"\$(git -C '$REPO' describe --tags HEAD)\" = v1 ]"

# Backup pra-deploy gagal -> tidak ada perubahan apa pun.
make_repo
reset_shim
SHIM_PGDUMP_FAIL=postgres run "$T/d14" bash "$OPS/deploy.sh" v2 --yes
check "backup pra-deploy gagal -> exit 1 tanpa tag/checkout" bash -c "[ $RC = 1 ] && ! grep -q 'image tag' '$SHIM_DIR/calls' && [ \"\$(git -C '$REPO' describe --tags HEAD)\" = v1 ]"

# Freeze dengan izin darurat tercatat.
make_repo
reset_shim
SHIM_FREEZE=1 run "$T/d15" bash "$OPS/deploy.sh" v2 --yes --allow-freeze "perbaikan gerbang"
check "--allow-freeze melanjutkan deploy dan mencatat alasan" bash -c "[ $RC = 0 ] && grep -q 'freeze=perbaikan_gerbang' '$DEPLOY_STATE_DIR/deploy-history.log'"

# /api/readyz (versi dengan rute readyz): 200 lulus; 503 berkepanjangan -> rollback.
make_repo
reset_shim
SHIM_READYZ=200 run "$T/d19" bash "$OPS/deploy.sh" v2 --yes
check "readyz 200 -> deploy sukses" bash -c "[ $RC = 0 ]" && check "readyz 200 dicatat OK" both "$T/d19" "smoke OK    api /api/readyz (HTTP 200)"
make_repo
reset_shim
SHIM_READYZ=503 SMOKE_READYZ_WAIT=1 run "$T/d20" bash "$OPS/deploy.sh" v2 --yes
check "readyz 503 berkepanjangan -> rollback otomatis, exit 3" [ "$RC" = 3 ]
check "pesan readyz memuat status komponen" both "$T/d20" '"monitor":"stale"'

run "$T/d16" bash "$OPS/deploy.sh" 'v2;rm -rf /' --yes
check "ref tidak valid ditolak (exit 2)" [ "$RC" = 2 ]
run "$T/d17" bash "$OPS/deploy.sh" tidak-ada --yes --no-fetch
check "ref tidak ditemukan -> exit 1" [ "$RC" = 1 ]
run "$T/d18" bash "$OPS/deploy.sh" --smoke
check "--smoke terhadap stack tiruan lulus" [ "$RC" = 0 ]

# Gerbang rilis (BL-81): hanya tag anotasi berpenanda dari workflow release untuk commit itu.
make_repo
reset_shim
untouched() { # deploy ditolak sebelum backup, tag image, build/up, atau checkout
  ! grep -qE 'pg_dump|image tag|compose (build|up)' "$SHIM_DIR/calls" && [ "$(head_desc)" = v1 ]
}
run "$T/d21" bash "$OPS/deploy.sh" v3-manual --yes
check "gerbang: tag anotasi tanpa penanda -> ditolak (exit 5)" bash -c "[ $RC = 5 ]" && check "gerbang: pesan menyebut penanda dan jalan darurat" bash -c "grep -q 'tidak memuat penanda gerbang rilis' '$T/d21.out' && grep -q 'allow-unverified' '$T/d21.out'"
check "gerbang: ditolak sebelum backup, tag image, atau checkout" untouched
run "$T/d22" bash "$OPS/deploy.sh" v3-ringan --yes
check "gerbang: tag ringan (manual) -> ditolak" bash -c "[ $RC = 5 ] && grep -q 'bukan tag anotasi' '$T/d22.out'"
run "$T/d23" bash "$OPS/deploy.sh" main --yes
check "gerbang: cabang origin/main -> ditolak" bash -c "[ $RC = 5 ] && grep -q \"'main' bukan tag\" '$T/d23.out'"
run "$T/d24" bash "$OPS/deploy.sh" v3-salah --yes
check "gerbang: penanda untuk commit lain -> ditolak" bash -c "[ $RC = 5 ] && grep -q 'untuk commit lain' '$T/d24.out'"
run "$T/d25" bash "$OPS/deploy.sh" v3-ringan --dry-run
check "gerbang: --dry-run juga menolak ref tak terverifikasi" bash -c "[ $RC = 5 ]"
check "gerbang: semua penolakan tidak menyentuh stack" untouched
run "$T/d26" bash "$OPS/deploy.sh" v3-ringan --yes --allow-unverified "hotfix darurat"
check "gerbang: --allow-unverified melanjutkan deploy (exit 0)" [ "$RC" = 0 ]
check "gerbang: alasan --allow-unverified tercatat di riwayat dan state" bash -c "grep -q 'unverified=hotfix_darurat' '$DEPLOY_STATE_DIR/deploy-history.log' && grep -q '^release_gate=TIDAK TERVERIFIKASI' '$DEPLOY_STATE_DIR/last-deploy.state'"
run "$T/d27" bash "$OPS/deploy.sh" --status
check "--status: versi tanpa tag rilis tampil tidak terverifikasi" has "$T/d27.out" "gerbang rilis   : tidak terverifikasi"

# ================================================================ security-scan.sh
echo "== security-scan.sh"
SR="$T/scanrepo"
mkdir -p "$SR/web" "$SR/tools" "$SR/rusak" "$SR/kosong" "$T/scanbin"
for d in web tools rusak; do echo '{}' >"$SR/$d/package-lock.json"; done
PG_REF="postgres:18.6-alpine3.24@sha256:77f585114c32fbca283dc835b0596f4e52b51b4c6662d7810b2f4084f60a1873"
RMQ_REF="rabbitmq:4.3.6-management-alpine@sha256:3505b6096cdbc083bcc363e74366f575ecd0c1a55be4dadcbc60fa08e34647e1"
cat >"$SR/docker-compose.yml" <<EOF
name: eventbemhim
services:
  api:
    image: eventbemhim/api:local
  postgres:
    image: $PG_REF
  absensi-db:
    image: "$PG_REF"
  rabbitmq:
    image: $RMQ_REF # dipin digest
  cache:
    image: redis:7
EOF
cat >"$T/scanbin/trivy" <<'SHIM'
#!/usr/bin/env bash
# Tiruan trivy: laporan JSON per image. SHIM_TRIVY_API / SHIM_TRIVY_PG = "CRITICAL,HIGH" pada
# paket OS; SHIM_TRIVY_GOSU = "CRITICAL,HIGH" pada target usr/local/bin/gosu milik image yang
# cocok dengan SHIM_TRIVY_GOSU_REF (default postgres:); SHIM_TRIVY_FAIL = potongan ref yang
# pemindaiannya gagal. CVE CRITICAL OS pertama diulang di target app/biner (uji hitung unik).
set -u
printf '%s\n' "trivy $*" >>"$SHIM_DIR/calls"
if [ "${1-}" = --version ]; then echo "Version: 0.75.0"; exit 0; fi
out=""; ref=""
while [ $# -gt 0 ]; do
  case "$1" in
    --output) out="$2"; shift ;;
    --scanners | --pkg-types | --severity | --timeout | --format) shift ;;
    -* | image) ;;
    *) ref="$1" ;;
  esac
  shift
done
case "$ref" in *"${SHIM_TRIVY_FAIL:-@@}"*) echo "galat tiruan" >&2; exit 1 ;; esac
case "$ref" in
  ebh-scan/api:ci) spec="${SHIM_TRIVY_API:-0,0}" ;;
  postgres:*) spec="${SHIM_TRIVY_PG:-0,0}" ;;
  *) spec="0,0" ;;
esac
gosu="0,0"
case "$ref" in "${SHIM_TRIVY_GOSU_REF:-postgres:}"*) gosu="${SHIM_TRIVY_GOSU:-0,0}" ;; esac
v() { printf '{"VulnerabilityID":"%s","PkgName":"%s","InstalledVersion":"1.0","FixedVersion":"1.1","Severity":"%s"}' "$1" "$2" "$3"; }
gen() { # SPEC AWALAN_ID PAKET
  local c="${1%,*}" h="${1#*,}" i=0 sep=""
  while [ "$i" -lt "$c" ]; do printf '%s' "$sep"; v "CVE-2026-${2}1000$i" "$3" CRITICAL; sep=","; i=$((i + 1)); done
  i=0
  while [ "$i" -lt "$h" ]; do printf '%s' "$sep"; v "CVE-2026-${2}2000$i" "$3" HIGH; sep=","; i=$((i + 1)); done
}
{
  printf '{"SchemaVersion":2,"ArtifactName":"%s","Results":[' "$ref"
  printf '{"Target":"%s (alpine 3.24)","Class":"os-pkgs","Vulnerabilities":[%s]},' "$ref" "$(gen "$spec" "" libos)"
  printf '{"Target":"app/biner","Class":"lang-pkgs","Vulnerabilities":'
  if [ "${spec%,*}" -gt 0 ]; then printf '['; v CVE-2026-10000 libos CRITICAL; printf ']'; else printf 'null'; fi
  printf '},{"Target":"usr/local/bin/gosu","Class":"lang-pkgs","Vulnerabilities":[%s]}]}\n' "$(gen "$gosu" 9 stdlib)"
} >"$out"
SHIM
cat >"$T/scanbin/npm" <<'SHIM'
#!/usr/bin/env bash
# Tiruan npm audit --json per nama folder kerja.
set -u
printf '%s\n' "npm $* @ ${PWD##*/}" >>"$SHIM_DIR/calls"
case "${PWD##*/}" in
  rusak) echo 'bukan json'; exit 1 ;;
  web) echo '{"auditReportVersion":2,"vulnerabilities":{},"metadata":{"vulnerabilities":{"info":0,"low":1,"moderate":2,"high":3,"critical":0,"total":6}}}'; exit 1 ;;
  *) echo '{"auditReportVersion":2,"vulnerabilities":{},"metadata":{"vulnerabilities":{"info":0,"low":0,"moderate":0,"high":0,"critical":0,"total":0}}}' ;;
esac
SHIM
chmod +x "$T/scanbin/trivy" "$T/scanbin/npm"
scan() { # PREFIX ARG...: security-scan.sh terhadap repo tiruan dengan trivy/npm/docker tiruan
  local p="$1"
  shift
  : >"$SHIM_DIR/calls"
  run "$p" env OPS_REPO_DIR="$SR" TRIVY="$T/scanbin/trivy" NPM="$T/scanbin/npm" GITHUB_ACTIONS=true \
    bash "$OPS/security-scan.sh" "$@"
}
reset_shim

scan "$T/s1" images --dry-run
check "scan --dry-run: 5 image sendiri + 2 pihak ketiga ber-digest (unik)" bash -c "[ $RC = 0 ] && [ \$(grep -c 'ebh-scan/.*:ci' '$T/s1.out') = 5 ] && [ \$(grep -c '@sha256:' '$T/s1.out') = 2 ] && ! grep -qE 'redis:7|eventbemhim/api' '$T/s1.out'"
check "scan --dry-run: tanpa build/pindai" bash -c "! grep -qE '^(docker build|trivy)' '$SHIM_DIR/calls'"

scan "$T/s2" images
check "scan bersih: exit 0, ringkasan lulus" bash -c "[ $RC = 0 ] && grep -q '^Hasil: lulus' '$T/s2.out' && grep -q 'trivy 0.75.0' '$T/s2.out'"
check "scan bersih: build 5 image (target api/worker) dan 7 pemindaian" bash -c "[ \$(grep -c '^docker build' '$SHIM_DIR/calls') = 5 ] && grep -q 'build --target worker -t ebh-scan/worker:ci' '$SHIM_DIR/calls' && [ \$(grep -c '^trivy image' '$SHIM_DIR/calls') = 7 ]"
check "scan: hanya kerentanan yang sudah ada perbaikannya, HIGH+CRITICAL" bash -c "grep '^trivy image' '$SHIM_DIR/calls' | grep -v -- '--ignore-unfixed' | grep -q . && exit 1; grep -q -- '--severity HIGH,CRITICAL' '$SHIM_DIR/calls'"

SHIM_TRIVY_API=1,1 scan "$T/s3" images
check "image sendiri dengan HIGH/CRITICAL -> exit 1" [ "$RC" = 1 ]
check "image sendiri: CVE ganda di dua target dihitung sekali" bash -c "grep -q '^| api | sendiri | 1 | 1 | \*\*GAGAL\*\* |' '$T/s3.out'"
check "image sendiri: anotasi error + rincian CVE di ringkasan" bash -c "grep -q '^::error title=trivy api::1 CRITICAL, 1 HIGH' '$T/s3.err' && grep -q '| api | CRITICAL | CVE-2026-10000 | libos |' '$T/s3.out'"

SHIM_TRIVY_PG=0,2 scan "$T/s4" images
check "pihak ketiga hanya HIGH -> peringatan, exit 0" bash -c "[ $RC = 0 ] && grep -q '| postgres:18.6-alpine3.24 | pihak ketiga | 0 | 2 | peringatan |' '$T/s4.out' && grep -q '^::warning title=trivy postgres' '$T/s4.err'"
SHIM_TRIVY_PG=1,0 scan "$T/s5" images
check "pihak ketiga CRITICAL -> exit 1" bash -c "[ $RC = 1 ] && grep -q '| postgres:18.6-alpine3.24 | pihak ketiga | 1 | 0 | \*\*GAGAL\*\* |' '$T/s5.out'"
SHIM_TRIVY_GOSU=1,3 scan "$T/s5b" images
check "gosu di image pihak ketiga: dikecualikan dari gerbang, tetap tercantum" bash -c "[ $RC = 0 ] && grep -q '| postgres:18.6-alpine3.24 | pihak ketiga | 0 | 0 | lulus (4 dikecualikan) |' '$T/s5b.out' && grep -q 'usr/local/bin/gosu (dikecualikan) |' '$T/s5b.out'"
SHIM_TRIVY_GOSU=1,3 SCAN_EXEMPT_TARGETS="" scan "$T/s5c" images
check "SCAN_EXEMPT_TARGETS kosong -> gosu ikut gerbang (exit 1)" bash -c "[ $RC = 1 ] && grep -q '| postgres:18.6-alpine3.24 | pihak ketiga | 1 | 3 | \*\*GAGAL\*\* |' '$T/s5c.out'"
SHIM_TRIVY_GOSU=0,1 SHIM_TRIVY_GOSU_REF=ebh-scan/api scan "$T/s5d" images
check "pengecualian target tidak berlaku untuk image sendiri" bash -c "[ $RC = 1 ] && grep -q '| api | sendiri | 0 | 1 | \*\*GAGAL\*\* |' '$T/s5d.out'"

SHIM_TRIVY_FAIL=rabbitmq scan "$T/s6" images
check "trivy gagal pada satu image -> exit 1, image lain tetap dipindai" bash -c "[ $RC = 1 ] && grep -q 'pemindaian gagal' '$T/s6.out' && [ \$(grep -c '^trivy image' '$SHIM_DIR/calls') = 7 ]"
SHIM_DOCKER_BUILD_FAIL=ebh-scan/web:ci scan "$T/s7" images
check "build gagal -> exit 1, image itu tidak dipindai, lainnya tetap" bash -c "[ $RC = 1 ] && grep -q '| web | sendiri | - | - | \*\*GAGAL\*\* (build gagal) |' '$T/s7.out' && ! grep -q '^trivy image.*ebh-scan/web:ci' '$SHIM_DIR/calls' && [ \$(grep -c '^trivy image' '$SHIM_DIR/calls') = 6 ]"
cp "$SR/docker-compose.yml" "$T/compose.bak"
printf 'name: eventbemhim\nservices:\n  db:\n    image: postgres:18\n' >"$SR/docker-compose.yml"
scan "$T/s8" images --dry-run
check "compose tanpa image ber-digest -> gagal-tertutup (exit 1)" bash -c "[ $RC = 1 ] && grep -q 'tidak ada image pihak ketiga' '$T/s8.err'"
mv "$T/compose.bak" "$SR/docker-compose.yml"

cat >"$T/govuln.json" <<'EOF'
{"config":{"scanner_name":"govulncheck","scan_level":"symbol"}}
{"progress":{"message":"Scanning your code..."}}
{"osv":{"id":"GO-2026-5932","summary":"The golang.org/x/crypto/openpgp package is unmaintained"}}
{"finding":{"osv":"GO-2026-5932","trace":[{"module":"golang.org/x/crypto","version":"v0.58.0"}]}}
{"osv":{"id":"GO-2026-9999","summary":"Contoh | ringkasan"}}
{"finding":{"osv":"GO-2026-9999","fixed_version":"v1.2.3","trace":[{"module":"example.com/m","version":"v1.2.0"}]}}
{"finding":{"osv":"GO-2026-9999","fixed_version":"v1.2.3","trace":[{"module":"example.com/m","version":"v1.2.0","package":"example.com/m/p","function":"Do"},{"module":"github.com/daaandiii/eventbemhim/backend","package":"main","function":"main"}]}}
{"osv":{"id":"GO-2026-8888","summary":"Paket diimpor"}}
{"finding":{"osv":"GO-2026-8888","fixed_version":"v0.2.0","trace":[{"module":"example.com/n","version":"v0.1.0","package":"example.com/n/q"}]}}
EOF
run "$T/s9" bash "$OPS/security-scan.sh" govuln-report "$T/govuln.json" backend
check "govuln-report: tingkat terpanggil/diimpor/modul + versi perbaikan" bash -c "[ $RC = 0 ] && grep -q 'GO-2026-9999.*TERPANGGIL.*example.com/m | v1.2.0 | v1.2.3 | Contoh / ringkasan' '$T/s9.out' && grep -q 'GO-2026-8888.*diimpor, tidak terpanggil' '$T/s9.out' && grep -q 'GO-2026-5932.*hanya modul.*belum ada' '$T/s9.out'"
check "govuln-report: urutan terpanggil dulu, ringkasan jumlah" bash -c "[ \"\$(grep -o 'GO-2026-[0-9]*\\]' '$T/s9.out' | head -n 1)\" = 'GO-2026-9999]' ] && grep -q 'Terpanggil: 1; diimpor tanpa terpanggil: 1; hanya modul: 1' '$T/s9.out'"
printf '{"config":{}}\n' >"$T/govuln-kosong.json"
run "$T/s10" bash "$OPS/security-scan.sh" govuln-report "$T/govuln-kosong.json" absensi
check "govuln-report: tanpa temuan" bash -c "[ $RC = 0 ] && grep -q 'Tidak ada temuan' '$T/s10.out'"
echo 'bukan json' >"$T/govuln-rusak.json"
run "$T/s11" bash "$OPS/security-scan.sh" govuln-report "$T/govuln-rusak.json" x
check "govuln-report: JSON rusak -> exit 1" [ "$RC" = 1 ]

scan "$T/s12" npm-report web tools rusak kosong
check "npm-report: jumlah per folder, folder gagal/tanpa lockfile ditandai" bash -c "[ $RC = 0 ] && grep -q '| web | 0 | 3 | 2 | 1 | 6 |' '$T/s12.out' && grep -q '| tools | 0 | 0 | 0 | 0 | 0 |' '$T/s12.out' && grep -q '| rusak | - | - | - | - | gagal dijalankan |' '$T/s12.out' && grep -q '| kosong | - | - | - | - | tidak ada package-lock.json |' '$T/s12.out'"
check "npm-report: hanya membaca lockfile (--package-lock-only)" bash -c "grep '^npm audit' '$SHIM_DIR/calls' | grep -qv -- '--package-lock-only' && exit 1; grep -q '^npm audit --package-lock-only --json @ web' '$SHIM_DIR/calls'"

# ---------------------------------------------------------------- hari-h.sh (uji terpisah)
if bash "$OPS/tests/hari-h.sh" >"$T/harih.out" 2>&1; then
  ok "hari-h.sh: $(tail -n 1 "$T/harih.out")"
else
  bad "hari-h.sh: $(tail -n 1 "$T/harih.out")" "$(grep '^GAGAL' "$T/harih.out" | head -n 5 | tr '\n' ' ')"
fi

echo
echo "lulus: $PASS  gagal: $FAILN  dilewati: $SKIPN"
[ "$FAILN" -eq 0 ]
