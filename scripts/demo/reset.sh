#!/usr/bin/env bash
# reset.sh: reset data demo (PLAN §10.7). DESTRUKTIF untuk DB eventbem dan absensi,
# hanya untuk mesin demo. Pagar (BL-13), semuanya wajib lolos sebelum apa pun disentuh:
#   - variabel make DEMO_MODE=true dan CONFIRM=<nama host mesin ini> (keluaran `hostname`);
#   - .env: DEMO_MODE=true dan host demo terverifikasi (PUBLIC_BASE_URL localhost/127.0.0.1,
#     atau penanda .demo-host berisi nama host mesin ini; lihat demo_guard di lib.sh);
#   - project compose = eventbemhim.
#     make demo-reset DEMO_MODE=true CONFIRM=<nama host>
# Urutan: cadangkan kedua DB (pg_dump -Fc ke artifacts/backups/, mode 600, wajib sukses;
# 10 cadangan terbaru per DB disimpan) -> stop api/worker/absensi -> purge antrean vhost
# eventbem -> DROP DATABASE ... WITH (FORCE) + recreate lewat psql superuser di kontainer DB
# (volume TIDAK dihapus) -> db-init, absensi-db-init, migrate -> seed -> start -> post-seed
# (gerbang Event A + self-check). DRY_RUN=1 hanya mencetak langkah (pagar tetap berlaku).
# Opsional: DEMO_EVENT_HOURS (default 8). Tidak mencetak isi .env.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
cd "$DEMO_ROOT"

if [ "${DEMO_MODE:-}" != "true" ]; then
  echo "demo-reset ditolak: jalankan 'make demo-reset DEMO_MODE=true CONFIRM=<nama host mesin ini>'"
  exit 2
fi
demo_guard || { echo "demo-reset ditolak; data tidak disentuh."; exit 2; }
if ! is_this_host "${CONFIRM:-}"; then
  echo "demo-reset ditolak: CONFIRM harus berisi nama host mesin ini (keluaran perintah 'hostname'), bukan 1."
  echo "  Mesin ini: $(hostname 2>/dev/null || uname -n). Bila benar mesin demo:"
  echo "  make demo-reset DEMO_MODE=true CONFIRM=<nama host>"
  exit 2
fi
check_project || exit 2

DRY="${DRY_RUN:-0}"
step() { printf '\n==> %s\n' "$*"; }
run() {
  if [ "$DRY" = "1" ]; then printf '    [dry-run] %s\n' "$*"; return 0; fi
  "$@"
}
psql_pg() { run $COMPOSE exec -T postgres psql -X -q -v ON_ERROR_STOP=1 -U postgres -d postgres -c "$1"; }
psql_abs() { run $COMPOSE exec -T absensi-db psql -X -q -v ON_ERROR_STOP=1 -U absensi -d postgres -c "$1"; }
oneshot() { run $COMPOSE up --no-deps --no-build --force-recreate --exit-code-from "$1" "$1"; }

BACKUP_DIR="$DEMO_ROOT/artifacts/backups"
BACKUP_KEEP=10
TS="$(date -u +%Y%m%dT%H%M%SZ)"

# backup_db SERVICE USER DB: pg_dump -Fc ke $BACKUP_DIR/DB-TS.dump. DB yang belum ada
# (reset sebelumnya berhenti setelah DROP) dilewati; galat lain membatalkan reset.
backup_db() {
  local svc="$1" user="$2" db="$3" out exists
  out="$BACKUP_DIR/$db-$TS.dump"
  if ! exists="$($COMPOSE exec -T "$svc" psql -X -tA -U "$user" -d postgres \
    -c "SELECT 1 FROM pg_database WHERE datname = '$db'" 2>/dev/null)"; then
    echo "    gagal memeriksa database $db di service $svc"
    return 1
  fi
  if [ "$(printf '%s' "$exists" | tr -d '[:space:]')" != "1" ]; then
    echo "    database $db belum ada; tidak ada yang dicadangkan"
    return 0
  fi
  if ! $COMPOSE exec -T "$svc" pg_dump -U "$user" -d "$db" -Fc >"$out.part"; then
    rm -f "$out.part"
    echo "    pg_dump $db gagal"
    return 1
  fi
  if [ "$(head -c 5 "$out.part" 2>/dev/null)" != "PGDMP" ]; then
    rm -f "$out.part"
    echo "    cadangan $db tidak valid (bukan format kustom pg_dump)"
    return 1
  fi
  mv "$out.part" "$out"
  echo "    $db -> artifacts/backups/$(basename "$out") ($(wc -c <"$out" | tr -d ' ') byte)"
}

# prune_backups: simpan BACKUP_KEEP cadangan terbaru per DB.
prune_backups() {
  local db
  for db in eventbem absensi; do
    { ls -1t "$BACKUP_DIR/$db-"*.dump 2>/dev/null || true; } | sed -n "$((BACKUP_KEEP + 1)),\$p" |
      while IFS= read -r f; do rm -f "$f"; done
  done
}

step "1/8 cadangkan database sebelum DROP (artifacts/backups/)"
if [ "$DRY" = "1" ]; then
  echo "    [dry-run] pg_dump -Fc eventbem -> artifacts/backups/eventbem-$TS.dump"
  echo "    [dry-run] pg_dump -Fc absensi -> artifacts/backups/absensi-$TS.dump"
else
  umask 077
  mkdir -p "$BACKUP_DIR"
  if ! backup_db postgres postgres eventbem || ! backup_db absensi-db absensi absensi; then
    echo "demo-reset dibatalkan sebelum DROP: cadangan gagal. Pastikan postgres dan absensi-db berjalan."
    exit 1
  fi
  prune_backups
fi

step "2/8 hentikan api, worker, absensi"
run $COMPOSE stop api worker absensi

step "3/8 purge antrean RabbitMQ (vhost eventbem)"
if [ "$DRY" = "1" ]; then
  echo "    [dry-run] rabbitmqctl purge_queue untuk setiap antrean vhost eventbem (kecuali amq.gen-*)"
else
  queues="$($COMPOSE exec -T rabbitmq rabbitmqctl list_queues -p eventbem name --quiet --no-table-headers 2>/dev/null || true)"
  n=0
  while IFS= read -r q; do
    [ -z "$q" ] && continue
    case "$q" in amq.gen-*) continue ;; esac
    $COMPOSE exec -T rabbitmq rabbitmqctl purge_queue -p eventbem "$q" --quiet >/dev/null 2>&1 && n=$((n + 1))
  done <<<"$queues"
  echo "    $n antrean dikosongkan"
fi

step "4/8 drop & recreate database (volume dipertahankan)"
psql_pg "DROP DATABASE IF EXISTS eventbem WITH (FORCE)"
psql_abs "DROP DATABASE IF EXISTS absensi WITH (FORCE)"
psql_abs "CREATE DATABASE absensi OWNER absensi"
echo "    eventbem dibuat ulang oleh db-init; absensi dibuat ulang lalu dialihkan ke absensi_owner oleh absensi-db-init"

step "5/8 db-init, absensi-db-init, migrate"
oneshot db-init
oneshot absensi-db-init
oneshot migrate

step "6/8 seed data demo (DEMO_EVENT_HOURS=${DEMO_EVENT_HOURS:-8})"
seed_env_args
run $COMPOSE --profile tools run --rm --no-deps "${SEED_ENV[@]}" seed

step "7/8 jalankan kembali absensi, api, worker"
run $COMPOSE up -d --no-build absensi api worker
if [ "$DRY" != "1" ]; then
  wait_healthy absensi api worker gateway
  # Beri worker waktu memproses outbox (pass, pesan contoh DLQ).
  for _ in $(seq 1 30); do
    d="$({ $COMPOSE exec -T rabbitmq rabbitmqctl list_queues -p eventbem name messages --quiet --no-table-headers 2>/dev/null || true; } \
      | awk '$1=="eventbem.absensi-sync.dlq"{print $2}')"
    [ "${d:-0}" -ge 1 ] 2>/dev/null && break
    sleep 2
  done
fi

step "8/8 gerbang Event A + self-check"
if [ "$DRY" = "1" ]; then
  echo "    [dry-run] bash scripts/demo/post-seed.sh"
else
  bash "$DEMO_ROOT/scripts/demo/post-seed.sh"
fi
echo
echo "demo-reset selesai. Cadangan sebelum reset: artifacts/backups/. Akun demo: make demo-accounts"
