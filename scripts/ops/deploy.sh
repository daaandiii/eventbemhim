#!/usr/bin/env bash
# deploy.sh: deploy versi rilis ke server produksi dengan backup, smoke test, dan rollback
# otomatis (BL-37). Dijalankan di server; skrip pindah sendiri ke direktori repo.
#
#   scripts/ops/deploy.sh v1.2.0          deploy tag rilis dari workflow release
#   scripts/ops/deploy.sh --rollback      kembali ke versi sebelum deploy sukses terakhir
#   scripts/ops/deploy.sh --smoke         smoke test stack yang sedang berjalan saja
#   scripts/ops/deploy.sh --status        versi berjalan, image :prev, freeze, backup terakhir
#
# Urutan deploy: kunci -> repo bersih + `docker compose config -q` -> cek freeze (H-1 s.d. H+1
# event dari DB, atau berkas FREEZE) -> git fetch + resolusi ref -> gerbang rilis (ref harus tag
# anotasi buatan .github/workflows/release.yml, yaitu CI + tes integrasi lulus pada commit itu;
# commit, cabang, atau tag manual hanya dengan --allow-unverified) -> konfirmasi -> backup.sh
# (pra-deploy, wajib sukses) -> tag image yang sedang berjalan sebagai :prev -> checkout ref
# -> `compose config -q` -> build (stack lama tetap melayani) -> `up -d --no-build` -> tunggu
# semua service sehat dan one-shot exit 0 -> smoke test (gw-healthz, /api/healthz, /api/readyz
# bila ada, readyz internal api dan absensi, SPA, /absensi/, /metrics harus 404).
# Bila up, sehat, atau smoke gagal: tag :prev dipasang kembali ke tag aslinya, checkout commit
# sebelumnya, `up -d --no-build`, tunggu sehat, smoke lagi. Skema DB TIDAK di-rollback
# (migrasi wajib aditif); bila perlu, pulihkan dari set backup pra-deploy (docs/ops/backup.md).
# COMPOSE_FILE (lingkungan atau .env) dihormati untuk override produksi.
# Exit: 0 sukses, 1 gagal tanpa perubahan pada stack berjalan, 2 pemakaian salah, 3 deploy gagal
# lalu rollback berhasil, 4 rollback gagal (butuh tindakan manual), 5 ditolak (freeze, repo
# kotor, deploy lain berjalan, ref tidak lolos gerbang rilis).
set -euo pipefail
umask 077
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
OPS_TAG=deploy

STATE_DIR="${DEPLOY_STATE_DIR:-${XDG_STATE_HOME:-${HOME:-}/.local/state}/eventbemhim}"
REQUIRED_SERVICES="${DEPLOY_REQUIRED_SERVICES:-gateway web api worker absensi postgres absensi-db rabbitmq}"
IMAGE_PREFIX="${DEPLOY_IMAGE_PREFIX:-eventbemhim/}"
SMOKE_BASE="${SMOKE_BASE_URL:-http://127.0.0.1:3017}"
SMOKE_RETRIES="${SMOKE_RETRIES:-10}"
SMOKE_SLEEP="${SMOKE_SLEEP:-2}"
READYZ_WAIT="${SMOKE_READYZ_WAIT:-120}"
HEALTH_POLL="${HEALTH_POLL:-5}"
HEALTH_TIMEOUT=300

MODE=deploy
REF=""
YES=0
DRY=0
ALLOW_FREEZE=""
SKIP_BACKUP=""
ALLOW_UNVERIFIED=""
ALLOW_DIRTY=0
NO_FETCH=0
STAGE=init
SNAP=""
NEW_SPEC=""
OLD_PREV=""
PREV_COMMIT=""
PREV_DESC=""
PREV_BRANCH=""
TARGET_COMMIT=""
TARGET_DESC=""
BACKUP_SET="-"
FREEZE_NOTE=""
GATE_NOTE=""
GATE_DESC="-"
GATE_RUN=""
GATE_WHY=""
BAD=""
FATAL=""
SMOKE_TMP=""

usage() {
  cat <<'EOF'
Pemakaian:
  scripts/ops/deploy.sh [opsi] <ref>     deploy tag rilis dari workflow release (commit, origin/<cabang>,
                                         atau tag manual hanya dengan --allow-unverified)
  scripts/ops/deploy.sh --rollback [opsi]
  scripts/ops/deploy.sh --smoke
  scripts/ops/deploy.sh --status

Opsi:
  --yes                    tanpa konfirmasi interaktif
  --dry-run                cek prasyarat + tampilkan rencana tanpa mengubah apa pun (git fetch tetap jalan)
  --allow-freeze ALASAN    izinkan deploy dalam jendela freeze H-1 s.d. H+1 (alasan dicatat)
  --allow-unverified ALASAN
                           izinkan ref yang bukan tag dari workflow release (CI + tes integrasi
                           belum terbukti lulus; darurat saja, alasan dicatat)
  --skip-backup ALASAN     lewati backup pra-deploy (tidak disarankan; alasan dicatat)
  --allow-dirty            izinkan perubahan lokal pada berkas terlacak
  --no-fetch               jangan git fetch (ref harus sudah ada di repo lokal)
  --health-timeout DETIK   batas tunggu service sehat (default 300)

Lingkungan: DEPLOY_STATE_DIR (default ~/.local/state/eventbemhim; berkas FREEZE di sini
mengaktifkan freeze manual), SMOKE_BASE_URL (default http://127.0.0.1:3017), SMOKE_READYZ_WAIT
(detik menunggu /api/readyz 200, default 120), SMOKE_PUBLIC_URL (default PUBLIC_BASE_URL; gagal
hanya peringatan), COMPOSE_FILE (override produksi).
EOF
}

fail() {
  ops_err "$*"
  exit 1
}

short_id() {
  local i="${1#sha256:}"
  printf '%.12s' "$i"
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --rollback) MODE=rollback ;;
      --smoke) MODE=smoke ;;
      --status) MODE=status ;;
      --yes) YES=1 ;;
      --dry-run) DRY=1 ;;
      --allow-dirty) ALLOW_DIRTY=1 ;;
      --no-fetch) NO_FETCH=1 ;;
      --allow-freeze | --allow-unverified | --skip-backup | --health-timeout)
        if [ $# -lt 2 ] || [ -z "$2" ]; then usage >&2; exit 2; fi
        case "$1" in
          --allow-freeze) ALLOW_FREEZE="$2" ;;
          --allow-unverified) ALLOW_UNVERIFIED="$2" ;;
          --skip-backup) SKIP_BACKUP="$2" ;;
          --health-timeout)
            ops_is_uint "$2" || { usage >&2; exit 2; }
            HEALTH_TIMEOUT="$2"
            ;;
        esac
        shift
        ;;
      -h | --help) usage; exit 0 ;;
      -*) ops_err "opsi tidak dikenal: $1"; usage >&2; exit 2 ;;
      *)
        if [ -n "$REF" ]; then usage >&2; exit 2; fi
        REF="$1"
        ;;
    esac
    shift
  done
  if [ "$MODE" = deploy ] && [ -z "$REF" ]; then usage >&2; exit 2; fi
  if [ "$MODE" != deploy ] && [ -n "$REF" ]; then usage >&2; exit 2; fi
  case "$REF" in
    -* | *..* | *[!A-Za-z0-9._/-]*) ops_err "ref tidak valid: $REF"; exit 2 ;;
  esac
}

# ---------------------------------------------------------------- catatan dan state
LOG_FILE=""
prepare_log() {
  local old n=0
  mkdir -p "$STATE_DIR/logs"
  chmod 700 "$STATE_DIR" "$STATE_DIR/logs"
  LOG_FILE="$STATE_DIR/logs/$MODE-$(date -u +%Y%m%dT%H%M%SZ).log"
  # Simpan 50 log terbaru per mode (nama berawalan waktu UTC, jadi urutan glob = urutan waktu).
  for old in "$STATE_DIR/logs/$MODE"-*.log; do
    if [ -e "$old" ]; then n=$((n + 1)); fi
  done
  for old in "$STATE_DIR/logs/$MODE"-*.log; do
    [ -e "$old" ] || continue
    [ "$n" -gt 50 ] || break
    rm -f "$old"
    n=$((n - 1))
  done
}

record_history() { # HASIL
  printf '%s %s %s %s -> %s %s backup=%s%s%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "${USER:-?}" "$MODE" \
    "${PREV_DESC:--}" "${TARGET_DESC:--}" "$1" "$BACKUP_SET" "${FREEZE_NOTE:+ freeze=$FREEZE_NOTE}" \
    "${GATE_NOTE:+ unverified=$GATE_NOTE}" >>"$STATE_DIR/deploy-history.log" 2>/dev/null || true
}

spec_encode() { printf '%s\n' "$1" | awk -F'|' 'NF == 2 { printf "%s%s=%s", (n++ ? ";" : ""), $1, $2 }'; }
spec_decode() { printf '%s' "$1" | tr ';' '\n' | awk -F'=' 'NF == 2 { print $1 "|" $2 }'; }

state_write() { # STATUS
  local f="$STATE_DIR/last-deploy.state"
  {
    echo "status=$1"
    echo "ts_utc=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "mode=$MODE"
    echo "prev_commit=$PREV_COMMIT"
    echo "prev_desc=$PREV_DESC"
    echo "target_commit=$TARGET_COMMIT"
    echo "target_desc=$TARGET_DESC"
    echo "backup_set=$BACKUP_SET"
    echo "release_gate=$GATE_DESC"
    echo "prev_images=$(spec_encode "$SNAP")"
    echo "new_images=$(spec_encode "$NEW_SPEC")"
  } >"$f.tmp"
  mv "$f.tmp" "$f"
}

state_get() { # KUNCI
  local line
  line="$(grep -E "^$1=" "$STATE_DIR/last-deploy.state" 2>/dev/null | tail -n 1)" || true
  printf '%s' "${line#*=}"
}

# ---------------------------------------------------------------- git
git_r() { git -C "$REPO_DIR" "$@"; }

describe() { git_r describe --tags --always "$1" 2>/dev/null || printf '%.12s' "$1"; }

resolve_target() {
  local cand c
  if [ "$NO_FETCH" = 0 ]; then
    ops_log "git fetch --tags origin"
    git_r fetch -q --tags origin || fail "git fetch gagal (cek akses ke GitHub)"
  fi
  for cand in "refs/tags/$REF" "refs/remotes/origin/$REF" "$REF"; do
    if c="$(git_r rev-parse -q --verify "$cand^{commit}" 2>/dev/null)"; then
      TARGET_COMMIT="$c"
      break
    fi
  done
  [ -n "$TARGET_COMMIT" ] || fail "ref '$REF' tidak ditemukan (tag, commit, atau origin/<cabang>)"
  TARGET_DESC="$(describe "$TARGET_COMMIT")"
  release_gate
}

# Penanda tag rilis yang ditulis .github/workflows/release.yml setelah CI dan tes integrasi lulus
# pada commit yang sama (format di docs/ops/ci.md). Bukan tanda tangan: tujuannya mencegah tag
# manual yang belum teruji ikut ter-deploy tanpa sengaja.
GATE_MARK="Gerbang-Rilis: lulus"

# gate_verify TAG COMMIT: 0 bila TAG adalah tag anotasi berpenanda gerbang untuk COMMIT (GATE_RUN
# = URL run workflow), selain itu 1 dengan alasan di GATE_WHY.
gate_verify() {
  local msg
  GATE_RUN=""
  if [ "$(git_r cat-file -t "refs/tags/$1" 2>/dev/null)" != tag ]; then
    GATE_WHY="tag $1 bukan tag anotasi buatan workflow release"
    return 1
  fi
  msg="$(git_r cat-file -p "refs/tags/$1" 2>/dev/null | sed '1,/^$/d')"
  if ! printf '%s\n' "$msg" | grep -qx "$GATE_MARK"; then
    GATE_WHY="tag $1 tidak memuat penanda gerbang rilis"
    return 1
  fi
  if ! printf '%s\n' "$msg" | grep -qx "Commit: $2"; then
    GATE_WHY="penanda gerbang rilis pada tag $1 untuk commit lain"
    return 1
  fi
  # Baris Run: pertama saja (sed berhenti sendiri; tanpa head agar tidak ada SIGPIPE + pipefail).
  GATE_RUN="$(printf '%s\n' "$msg" | sed -n '/^Run: /{s///p;q;}')"
  return 0
}

# release_gate: deploy produksi hanya untuk tag dari workflow release (BL-81). Pengecualian
# darurat lewat --allow-unverified "<alasan>" (dicatat di riwayat dan state).
release_gate() {
  if ! git_r rev-parse -q --verify "refs/tags/$REF" >/dev/null 2>&1; then
    GATE_WHY="'$REF' bukan tag"
  elif gate_verify "$REF" "$TARGET_COMMIT"; then
    GATE_DESC="lulus${GATE_RUN:+ $GATE_RUN}"
    ops_log "gerbang rilis: tag $REF lolos CI + tes integrasi${GATE_RUN:+ ($GATE_RUN)}"
    return 0
  fi
  if [ -n "$ALLOW_UNVERIFIED" ]; then
    GATE_NOTE="$(printf '%s' "$ALLOW_UNVERIFIED" | tr -s ' \n' '__' | cut -c1-80)"
    GATE_DESC="TIDAK TERVERIFIKASI ($GATE_WHY; --allow-unverified: $GATE_NOTE)"
    ops_warn "$GATE_WHY; dilanjutkan karena --allow-unverified: $ALLOW_UNVERIFIED"
    return 0
  fi
  ops_err "$GATE_WHY. Deploy produksi hanya untuk tag dari workflow release (CI + tes integrasi lulus; docs/ops/ci.md). Darurat: --allow-unverified \"<alasan>\""
  exit 5
}

restore_git() {
  if [ -n "$PREV_BRANCH" ] && [ "$(git_r rev-parse -q --verify "refs/heads/$PREV_BRANCH" 2>/dev/null)" = "$PREV_COMMIT" ]; then
    git_r checkout -q "$PREV_BRANCH"
  else
    git_r checkout -q --detach "$PREV_COMMIT"
  fi
}

# ---------------------------------------------------------------- image
image_repo() {
  local r="${1%@*}"
  case "${r##*/}" in *:*) r="${r%:*}" ;; esac
  printf '%s' "$r"
}

# snapshot_images: SNAP = baris "ref|image_id" untuk image buatan sendiri yang SEDANG berjalan
# (ID dari kontainer, bukan dari tag: tag :local bisa sudah dibangun ulang tanpa di-up).
snapshot_images() {
  local ids out ref id
  SNAP=""
  ids="$(ops_compose ps -q 2>/dev/null)" || ids=""
  [ -n "$ids" ] || return 0
  # shellcheck disable=SC2086
  out="$(ops_docker inspect -f '{{.Config.Image}}|{{.Image}}' $ids)" || fail "docker inspect gagal"
  while IFS='|' read -r ref id; do
    case "$ref" in "$IMAGE_PREFIX"*) ;; *) continue ;; esac
    case "
$SNAP" in *"
$ref|"*) continue ;; esac
    SNAP="$SNAP$ref|$id
"
  done <<EOF
$out
EOF
}

tag_prev() {
  local ref id prev old
  while IFS='|' read -r ref id; do
    [ -n "$ref" ] || continue
    prev="$(image_repo "$ref"):prev"
    old="$(ops_docker image inspect -f '{{.Id}}' "$prev" 2>/dev/null)" || old=""
    if [ -n "$old" ] && [ "$old" != "$id" ]; then OLD_PREV="$OLD_PREV $old"; fi
    ops_docker image tag "$id" "$prev" || fail "gagal memberi tag $prev"
    ops_log "tag $prev = $(short_id "$id") (sedang berjalan sebagai $ref)"
  done <<EOF
$SNAP
EOF
}

apply_tags() { # SPEC: pasang tag ref ke image_id
  local ref id
  while IFS='|' read -r ref id; do
    [ -n "$ref" ] || continue
    ops_docker image tag "$id" "$ref" || return 1
  done <<EOF
$1
EOF
}

spec_from_tags() { # SPEC lama -> SPEC dengan ID dari tag saat ini (setelah build)
  local ref id out=""
  while IFS='|' read -r ref id; do
    [ -n "$ref" ] || continue
    id="$(ops_docker image inspect -f '{{.Id}}' "$ref" 2>/dev/null)" || continue
    out="$out$ref|$id
"
  done <<EOF
$1
EOF
  printf '%s' "$out"
}

# running_mismatch SPEC: service yang kontainernya belum memakai image sesuai SPEC.
running_mismatch() {
  local ids out svc ref id want
  ids="$(ops_compose ps -q 2>/dev/null)" || return 0
  [ -n "$ids" ] || return 0
  # shellcheck disable=SC2086
  out="$(ops_docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}}|{{.Config.Image}}|{{.Image}}' $ids 2>/dev/null)" || return 0
  while IFS='|' read -r svc ref id; do
    [ -n "$svc" ] || continue
    want="$(printf '%s\n' "$1" | awk -F'|' -v r="$ref" '$1 == r { print $2; exit }')"
    if [ -n "$want" ] && [ "$want" != "$id" ]; then printf '%s ' "$svc"; fi
  done <<EOF
$out
EOF
}

cleanup_old_prev() {
  local id
  for id in $OLD_PREV; do
    case "
$SNAP
$NEW_SPEC" in *"|$id
"*) continue ;; esac
    if ops_docker image rm "$id" >/dev/null 2>&1; then ops_log "image :prev lama dihapus: $(short_id "$id")"; fi
  done
}

# ---------------------------------------------------------------- kesehatan stack
stack_state() {
  local ids
  ids="$(ops_compose ps -a -q 2>/dev/null)" || return 1
  [ -n "$ids" ] || return 0
  # shellcheck disable=SC2086
  ops_docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}}|{{.State.Status}}|{{if .State.Health}}{{.State.Health.Status}}{{end}}|{{.State.ExitCode}}|{{.HostConfig.RestartPolicy.Name}}|{{index .Config.Labels "com.docker.compose.oneoff"}}' $ids
}

# evaluate_stack STATE: 0 bila semua sehat. BAD = belum siap, FATAL = one-shot gagal.
evaluate_stack() {
  local svc st hl ex rp oo seen=" " req
  BAD=""
  FATAL=""
  while IFS='|' read -r svc st hl ex rp oo; do
    [ -n "$svc" ] || continue
    [ "$oo" != True ] || continue
    seen="$seen$svc "
    if [ "$rp" = no ]; then
      if [ "$st" = exited ]; then
        [ "$ex" = 0 ] || FATAL="$FATAL $svc(exit $ex)"
      else
        BAD="$BAD $svc($st)"
      fi
    elif [ "$st" != running ]; then
      BAD="$BAD $svc($st)"
    elif [ -n "$hl" ] && [ "$hl" != healthy ]; then
      BAD="$BAD $svc($hl)"
    fi
  done <<EOF
$1
EOF
  for req in $REQUIRED_SERVICES; do
    case "$seen" in *" $req "*) ;; *) BAD="$BAD $req(tidak-ada)" ;; esac
  done
  [ -z "$BAD" ] && [ -z "$FATAL" ]
}

wait_healthy() { # DETIK
  local deadline state
  deadline=$(($(date -u +%s) + $1))
  ops_log "menunggu semua service sehat (maks $1 detik)"
  while :; do
    state="$(stack_state)" || state=""
    if evaluate_stack "$state"; then
      ops_log "semua service sehat; one-shot selesai dengan exit 0"
      return 0
    fi
    if [ -n "$FATAL" ]; then
      ops_err "one-shot gagal:$FATAL (lihat: docker compose logs <service>)"
      return 1
    fi
    if [ "$(date -u +%s)" -ge "$deadline" ]; then
      ops_err "batas waktu habis; belum sehat:$BAD"
      return 1
    fi
    sleep "$HEALTH_POLL"
  done
}

# ---------------------------------------------------------------- smoke test
http_check() { # NAMA URL KODE [POLA]
  local name="$1" url="$2" want="$3" pat="${4-}" code="000" i
  for i in $(seq 1 "$SMOKE_RETRIES"); do
    code="$(curl -sS -o "$SMOKE_TMP" -w '%{http_code}' -m 10 "$url" 2>/dev/null)" || code="000"
    if [ "$code" = "$want" ] && { [ -z "$pat" ] || grep -qi -- "$pat" "$SMOKE_TMP"; }; then
      ops_log "smoke OK    $name (HTTP $code)"
      return 0
    fi
    [ "$i" -ge "$SMOKE_RETRIES" ] || sleep "$SMOKE_SLEEP"
  done
  ops_err "smoke GAGAL $name: HTTP $code (harap $want${pat:+, isi memuat $pat})"
  return 1
}

# readyz_public: /api/readyz (bila ada) baru 200 setelah DB menjawab DAN monitor worker
# berputar (putaran pertama bisa beberapa puluh detik setelah worker baru menyala), jadi
# ditunggu sampai SMOKE_READYZ_WAIT detik sebelum dianggap gagal. Isi jawaban hanya status
# kasar per komponen (tanpa rahasia) sehingga aman dicetak.
readyz_public() {
  local code="000" deadline
  deadline=$(($(date -u +%s) + READYZ_WAIT))
  while :; do
    code="$(curl -sS -o "$SMOKE_TMP" -w '%{http_code}' -m 10 "$SMOKE_BASE/api/readyz" 2>/dev/null)" || code="000"
    case "$code" in
      200) ops_log "smoke OK    api /api/readyz (HTTP 200)"; return 0 ;;
      404) ops_log "smoke lewat api /api/readyz (rute belum ada di versi ini)"; return 0 ;;
    esac
    [ "$(date -u +%s)" -lt "$deadline" ] || break
    sleep "$SMOKE_SLEEP"
  done
  ops_err "smoke GAGAL api /api/readyz: HTTP $code $(head -c 200 "$SMOKE_TMP" 2>/dev/null | tr -d '\n')"
  return 1
}

# internal_ready NAMA URL: readyz internal (cek DB) dari dalam kontainer gateway.
internal_ready() {
  local out i
  for i in $(seq 1 "$SMOKE_RETRIES"); do
    out="$(ops_compose exec -T gateway wget -q -T 5 -O - "$2" 2>/dev/null)" || out=""
    case "$out" in
      *'"status":"ok"'*) ops_log "smoke OK    $1"; return 0 ;;
    esac
    [ "$i" -ge "$SMOKE_RETRIES" ] || sleep "$SMOKE_SLEEP"
  done
  ops_err "smoke GAGAL $1"
  return 1
}

smoke() {
  local rc=0 pub
  SMOKE_TMP="$(mktemp "${TMPDIR:-/tmp}/ebh-smoke.XXXXXX")"
  http_check "gateway /gw-healthz" "$SMOKE_BASE/gw-healthz" 200 "ok" || rc=1
  http_check "api /api/healthz" "$SMOKE_BASE/api/healthz" 200 '"status":"ok"' || rc=1
  readyz_public || rc=1
  internal_ready "api /readyz (internal, cek DB)" "http://api:8080/readyz" || rc=1
  internal_ready "absensi /readyz (internal, cek DB)" "http://absensi:8080/readyz" || rc=1
  http_check "SPA /" "$SMOKE_BASE/" 200 "<html" || rc=1
  http_check "pemindai /absensi/" "$SMOKE_BASE/absensi/" 200 "<html" || rc=1
  http_check "/metrics tetap diblokir" "$SMOKE_BASE/metrics" 404 || rc=1
  pub="${SMOKE_PUBLIC_URL-$(ops_env_get PUBLIC_BASE_URL)}"
  case "$pub" in
    http://localhost* | http://127.0.0.1* | "") ;;
    http://* | https://*)
      if curl -fsS -o /dev/null -m 15 "${pub%/}/gw-healthz" 2>/dev/null; then
        ops_log "smoke OK    publik ${pub%/}/gw-healthz"
      else
        ops_warn "publik ${pub%/}/gw-healthz tidak terjangkau (cek Cloudflare/nginx host); tidak memicu rollback"
      fi
      ;;
  esac
  rm -f "$SMOKE_TMP"
  return "$rc"
}

# ---------------------------------------------------------------- langkah
preflight() {
  command -v git >/dev/null 2>&1 || fail "git tidak tersedia"
  command -v curl >/dev/null 2>&1 || fail "curl tidak tersedia"
  ops_compose version >/dev/null 2>&1 || fail "docker compose v2 tidak tersedia"
  git_r rev-parse --is-inside-work-tree >/dev/null 2>&1 || fail "$REPO_DIR bukan repo git"
  ops_check_project || exit 2
  if [ "$ALLOW_DIRTY" = 0 ] && [ -n "$(git_r status --porcelain --untracked-files=no)" ]; then
    ops_err "ada perubahan lokal pada berkas terlacak (git status). Commit atau buang dulu, atau pakai --allow-dirty."
    exit 5
  fi
  ops_compose config -q || fail "docker compose config -q gagal pada versi berjalan (cek .env; nilai tidak dicetak)"
}

# freeze_reason: cetak alasan; 0 = freeze aktif, 1 = tidak, 2 = tidak bisa dipastikan.
freeze_reason() {
  local n
  if [ -f "$STATE_DIR/FREEZE" ]; then
    printf 'berkas %s: %s' "$STATE_DIR/FREEZE" "$(head -c 200 "$STATE_DIR/FREEZE" | tr '\n' ' ')"
    return 0
  fi
  if ! n="$(ops_psql_scalar postgres postgres eventbem "$OPS_SQL_FREEZE")"; then
    printf 'DB eventbem tidak terbaca'
    return 2
  fi
  if ! ops_is_uint "$n"; then
    printf 'jawaban DB tidak terduga'
    return 2
  fi
  if [ "$n" -gt 0 ]; then
    printf '%s event dalam jendela H-1 s.d. H+1' "$n"
    return 0
  fi
  return 1
}

freeze_gate() {
  local why rc=0 msg
  why="$(freeze_reason)" || rc=$?
  case "$rc" in
    1) ops_log "freeze: tidak aktif"; return 0 ;;
    0) msg="freeze aktif ($why)" ;;
    *) msg="status freeze tidak bisa dipastikan ($why)" ;;
  esac
  if [ -n "$ALLOW_FREEZE" ]; then
    ops_warn "$msg; dilanjutkan karena --allow-freeze: $ALLOW_FREEZE"
    FREEZE_NOTE="$(printf '%s' "$ALLOW_FREEZE" | tr -s ' \n' '__' | cut -c1-80)"
    return 0
  fi
  ops_err "$msg. Deploy ditolak (freeze H-1 s.d. H+1, docs/ops/runbook.md). Darurat: --allow-freeze \"<alasan>\""
  exit 5
}

confirm() {
  local ans
  [ "$YES" = 0 ] || return 0
  if [ ! -t 0 ]; then
    ops_err "butuh konfirmasi; jalankan dengan --yes untuk mode non-interaktif"
    exit 2
  fi
  printf 'Lanjutkan %s? Ketik "ya": ' "$1"
  read -r ans
  [ "$ans" = ya ] || { ops_log "dibatalkan"; exit 1; }
}

run_backup() { # ALASAN
  local out
  if [ -n "$SKIP_BACKUP" ]; then
    ops_warn "backup dilewati (--skip-backup: $SKIP_BACKUP)"
    BACKUP_SET="dilewati"
    return 0
  fi
  out="$(bash "$OPS_DIR/backup.sh" --reason "$1" --wait-lock 900)" || fail "backup $1 gagal; tidak ada yang diubah"
  BACKUP_SET="$(printf '%s\n' "$out" | sed -n 's/^BACKUP_SET=//p' | tail -n 1)"
  [ -n "$BACKUP_SET" ] || fail "backup.sh tidak melaporkan nama set; tidak ada yang diubah"
  ops_log "backup $1: $BACKUP_SET"
}

# start_stack SPEC: up -d --no-build, lalu pastikan kontainer benar-benar memakai image SPEC.
start_stack() {
  local mm
  ops_compose up -d --no-build || return 1
  mm="$(running_mismatch "$1")"
  if [ -n "$mm" ]; then
    ops_warn "image belum terganti pada: $mm; recreate paksa service tersebut"
    # shellcheck disable=SC2086
    ops_compose up -d --no-build --force-recreate $mm || return 1
    mm="$(running_mismatch "$1")"
    if [ -n "$mm" ]; then
      ops_err "image tetap tidak sesuai pada: $mm"
      return 1
    fi
  fi
  return 0
}

# switch_to SPEC COMMIT: pasang tag, checkout, jalankan, tunggu sehat, smoke.
switch_to() {
  apply_tags "$1" || { ops_err "gagal memasang tag image"; return 1; }
  git_r checkout -q --detach "$2" || { ops_err "gagal checkout $2"; return 1; }
  start_stack "$1" || return 1
  wait_healthy "$HEALTH_TIMEOUT" || return 1
  smoke
}

schema_note() {
  ops_log "Catatan skema: migrasi versi $TARGET_DESC yang sempat jalan TIDAK dibatalkan. Migrasi"
  ops_log "aditif tetap kompatibel dengan versi lama. Bila versi lama gagal karena skema, pulihkan"
  ops_log "set backup $BACKUP_SET (docs/ops/backup.md bagian Restore produksi)."
}

auto_rollback() { # ALASAN
  trap - INT TERM
  STAGE=rollback
  ops_err "deploy gagal: $1"
  record_history "gagal:$1"
  if [ -z "$SNAP" ]; then
    restore_git || true
    state_write rollback-unavailable
    ops_err "tidak ada image sebelumnya untuk rollback otomatis; commit dikembalikan ke $PREV_DESC."
    ops_err "Tindakan manual: perbaiki penyebab lalu deploy ulang (docs/ops/runbook.md bagian Deploy dan rollback)."
    exit 4
  fi
  ops_log "ROLLBACK otomatis ke $PREV_DESC (image :prev)"
  state_write rolling-back
  if switch_to "$SNAP" "$PREV_COMMIT"; then
    restore_git || true
    state_write rolled-back
    record_history "rollback-ok"
    ops_log "rollback berhasil: versi $PREV_DESC berjalan dan lolos smoke test."
    schema_note
    exit 3
  fi
  state_write rollback-failed
  record_history "rollback-gagal"
  ops_err "ROLLBACK GAGAL. Ikuti docs/ops/runbook.md bagian Deploy dan rollback. Backup pra-deploy: $BACKUP_SET"
  exit 4
}

# Ctrl-C / SIGTERM di tengah deploy: sebelum `up` cukup kembalikan tag dan commit; setelah
# `up` dimulai, stack bisa setengah jalan sehingga rollback penuh dijalankan.
# Dipanggil lewat trap INT/TERM.
# shellcheck disable=SC2317
on_signal() {
  trap - INT TERM
  case "$STAGE" in
    tagged | checked-out | built)
      ops_err "dihentikan; mengembalikan tag image dan commit"
      apply_tags "$SNAP" || true
      restore_git || true
      state_write aborted
      record_history "dibatalkan"
      exit 1
      ;;
    up) auto_rollback "dihentikan operator saat stack dinyalakan" ;;
    *) exit 130 ;;
  esac
}

print_plan() {
  local cf
  cf="$(ops_cfg COMPOSE_FILE "")"
  echo "== Rencana $MODE =="
  echo "repo            : $REPO_DIR"
  echo "dari            : $PREV_DESC ($(printf '%.12s' "$PREV_COMMIT"))${PREV_BRANCH:+ cabang $PREV_BRANCH}"
  echo "ke              : $TARGET_DESC ($(printf '%.12s' "$TARGET_COMMIT"))"
  [ "$MODE" != deploy ] || echo "gerbang rilis   : $GATE_DESC"
  echo "berkas compose  : ${cf:-docker-compose.yml (default)}"
  if [ -n "$SNAP" ]; then
    echo "image :prev     :$(printf '%s' "$SNAP" | awk -F'|' 'NF == 2 { printf " %s", $1 }')"
  else
    echo "image :prev     : TIDAK ADA (stack belum berjalan); rollback otomatis image tidak tersedia"
  fi
  if [ -n "$SKIP_BACKUP" ]; then echo "backup          : DILEWATI ($SKIP_BACKUP)"; else echo "backup          : scripts/ops/backup.sh --reason $1"; fi
  echo "batas sehat     : $HEALTH_TIMEOUT detik"
  echo "smoke           : $SMOKE_BASE (gw-healthz, api/healthz, api/readyz, readyz internal, /, /absensi/, /metrics=404)"
}

do_deploy() {
  local abort_rc
  preflight
  freeze_gate
  resolve_target
  PREV_COMMIT="$(git_r rev-parse HEAD)"
  PREV_DESC="$(describe "$PREV_COMMIT")"
  PREV_BRANCH="$(git_r symbolic-ref -q --short HEAD 2>/dev/null || true)"
  snapshot_images
  print_plan pre-deploy
  [ "$PREV_COMMIT" != "$TARGET_COMMIT" ] || ops_warn "target sama dengan commit yang berjalan; image tetap dibangun ulang"
  if [ "$DRY" = 1 ]; then
    echo "langkah         : backup -> tag :prev -> checkout -> config -q -> build -> up -d --no-build -> tunggu sehat -> smoke -> (gagal: rollback)"
    echo "(dry-run: tidak ada yang diubah)"
    return 0
  fi
  confirm "deploy $TARGET_DESC"

  run_backup pre-deploy
  STAGE=tagged
  trap on_signal INT TERM
  tag_prev
  state_write in-progress

  abort_rc=0
  ops_log "checkout $TARGET_DESC"
  git_r checkout -q --detach "$TARGET_COMMIT" || abort_rc=1
  STAGE=checked-out
  if [ "$abort_rc" = 0 ] && ! ops_compose config -q; then
    ops_err "docker compose config -q gagal pada $TARGET_DESC (variabel .env baru yang wajib?)"
    abort_rc=1
  fi
  if [ "$abort_rc" = 0 ]; then
    ops_log "build image $TARGET_DESC (stack lama tetap melayani)"
    if ! ops_compose build; then
      ops_err "build gagal"
      abort_rc=1
    fi
  fi
  if [ "$abort_rc" != 0 ]; then
    apply_tags "$SNAP" || ops_warn "gagal mengembalikan sebagian tag image"
    restore_git || ops_warn "gagal mengembalikan commit; jalankan: git checkout $PREV_COMMIT"
    state_write aborted
    record_history "dibatalkan-sebelum-up"
    fail "deploy dibatalkan sebelum stack diubah; versi $PREV_DESC tetap berjalan"
  fi
  STAGE=built
  NEW_SPEC="$(spec_from_tags "$SNAP")"

  STAGE=up
  ops_log "menjalankan $TARGET_DESC (up -d --no-build)"
  start_stack "$NEW_SPEC" || auto_rollback "docker compose up gagal"
  wait_healthy "$HEALTH_TIMEOUT" || auto_rollback "service tidak sehat"
  smoke || auto_rollback "smoke test gagal"

  STAGE=selesai
  trap - INT TERM
  state_write ok
  record_history "ok"
  cleanup_old_prev
  ops_log "deploy $TARGET_DESC selesai. Rollback cepat bila perlu: scripts/ops/deploy.sh --rollback"
}

do_rollback() {
  local st prev_spec cur_commit cur_spec id
  preflight
  st="$(state_get status)"
  [ "$st" = ok ] || fail "rollback manual hanya untuk deploy sukses terakhir (status sekarang: ${st:-tidak ada state})"
  PREV_COMMIT="$(state_get prev_commit)"
  prev_spec="$(spec_decode "$(state_get prev_images)")"
  if [ -z "$PREV_COMMIT" ] || [ -z "$prev_spec" ]; then
    fail "state deploy tidak lengkap (prev_commit/prev_images)"
  fi
  while IFS='|' read -r _ id; do
    [ -n "$id" ] || continue
    ops_docker image inspect "$id" >/dev/null 2>&1 || fail "image sebelumnya $(short_id "$id") sudah tidak ada; rollback cepat tidak mungkin"
  done <<EOF
$prev_spec
EOF
  cur_commit="$(git_r rev-parse HEAD)"
  snapshot_images
  cur_spec="$SNAP"
  PREV_DESC="$(describe "$cur_commit")"
  TARGET_COMMIT="$PREV_COMMIT"
  TARGET_DESC="$(describe "$PREV_COMMIT")"
  print_plan pre-rollback
  if [ "$DRY" = 1 ]; then
    echo "(dry-run: tidak ada yang diubah)"
    return 0
  fi
  confirm "rollback ke $TARGET_DESC"
  run_backup pre-rollback
  STAGE=up
  if switch_to "$prev_spec" "$PREV_COMMIT"; then
    SNAP="$cur_spec"
    NEW_SPEC="$prev_spec"
    PREV_COMMIT="$cur_commit"
    state_write manual-rollback
    record_history "ok"
    ops_log "rollback ke $TARGET_DESC selesai."
    schema_note
    return 0
  fi
  ops_err "rollback gagal; kembali ke versi semula $PREV_DESC"
  if [ -n "$cur_spec" ] && switch_to "$cur_spec" "$cur_commit"; then
    record_history "rollback-gagal-dipulihkan"
    exit 3
  fi
  record_history "rollback-gagal"
  ops_err "versi semula juga gagal dinyalakan. Ikuti docs/ops/runbook.md bagian Deploy dan rollback."
  exit 4
}

# head_gate: status gerbang rilis commit yang sedang di-checkout (tag mana pun yang menunjuk HEAD).
head_gate() {
  local head t
  head="$(git_r rev-parse HEAD 2>/dev/null)" || { echo "tidak diketahui"; return 0; }
  for t in $(git_r tag --points-at HEAD 2>/dev/null); do
    if gate_verify "$t" "$head"; then
      echo "lulus (tag $t${GATE_RUN:+, $GATE_RUN})"
      return 0
    fi
  done
  echo "tidak terverifikasi (HEAD bukan tag dari workflow release)"
}

do_status() {
  local ids out backup_dir newest lr rc=0 why cf
  cf="$(ops_cfg COMPOSE_FILE "")"
  echo "repo            : $REPO_DIR @ $(describe HEAD) ($(git_r rev-parse --short=12 HEAD 2>/dev/null || echo -))"
  echo "gerbang rilis   : $(head_gate)"
  echo "berkas compose  : ${cf:-docker-compose.yml (default)}"
  ids="$(ops_compose ps -q 2>/dev/null)" || ids=""
  if [ -n "$ids" ]; then
    # shellcheck disable=SC2086
    out="$(ops_docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}}|{{.Config.Image}}|{{.Image}}|{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' $ids 2>/dev/null)" || out=""
    echo "service berjalan:"
    printf '%s\n' "$out" | awk -F'|' 'NF >= 4 { id = $3; sub(/^sha256:/, "", id); printf "  %-12s %-34s %.12s %s\n", $1, $2, id, $4 }' | sort
  else
    echo "service berjalan: tidak ada"
  fi
  echo "deploy terakhir : $(state_get status) $(state_get ts_utc) $(state_get prev_desc) -> $(state_get target_desc) backup=$(state_get backup_set)"
  why="$(freeze_reason)" || rc=$?
  case "$rc" in
    0) echo "freeze          : AKTIF ($why)" ;;
    1) echo "freeze          : tidak aktif" ;;
    *) echo "freeze          : tidak diketahui ($why)" ;;
  esac
  backup_dir="$(ops_cfg BACKUP_DIR "")"
  [ -n "$backup_dir" ] || backup_dir="${HOME:-}/eventbemhim-backups"
  newest="$(ops_newest_set "$backup_dir")"
  if [ -n "$newest" ]; then
    echo "backup terbaru  : $newest (umur $((($(ops_now) - $(ops_ts_epoch "$newest")) / 60)) menit)"
  else
    echo "backup terbaru  : tidak ada di $backup_dir"
  fi
  lr="$(cat "$backup_dir/.last-run" 2>/dev/null || true)"
  [ -z "$lr" ] || echo "backup terakhir : $lr"
  lr="$(cat "$backup_dir/.restore-test-last" 2>/dev/null || true)"
  [ -z "$lr" ] || echo "uji restore     : $lr"
}

run_mode() {
  if [ "$DRY" = 0 ]; then
    if ! ops_lock "$STATE_DIR/deploy.lock" 0; then
      ops_err "deploy/rollback lain sedang berjalan"
      exit 5
    fi
    trap ops_unlock EXIT
    ops_log "log: $LOG_FILE"
  fi
  case "$MODE" in
    deploy) do_deploy ;;
    rollback) do_rollback ;;
  esac
}

main() {
  parse_args "$@"
  cd "$REPO_DIR"
  case "$MODE" in
    status)
      do_status
      return 0
      ;;
    smoke)
      ops_check_project || exit 2
      smoke || exit 1
      return 0
      ;;
  esac
  if [ "$DRY" = 1 ]; then
    run_mode
    return 0
  fi
  prepare_log
  # Semua keluaran juga masuk berkas log. tee mengabaikan SIGINT/SIGTERM agar rollback setelah
  # Ctrl-C tetap bisa menulis; pipeline (bukan process substitution) menjamin log tuntas
  # sebelum skrip selesai.
  run_mode 2>&1 | (trap '' INT TERM && exec tee -a "$LOG_FILE")
  return "${PIPESTATUS[0]}"
}

main "$@"
exit $?
