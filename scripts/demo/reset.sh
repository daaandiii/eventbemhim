#!/usr/bin/env bash
# reset.sh: reset data demo (PLAN §10.7). DESTRUKTIF untuk DB eventbem dan absensi.
# Wajib: DEMO_MODE=true CONFIRM=1, project compose = eventbemhim.
#   make demo-reset DEMO_MODE=true CONFIRM=1
# Urutan: stop api/worker/absensi -> purge antrean vhost eventbem -> DROP DATABASE
# ... WITH (FORCE) + recreate lewat psql superuser di kontainer DB (volume TIDAK
# dihapus) -> db-init, absensi-db-init, migrate -> seed -> start -> post-seed
# (gerbang Event A + self-check). DRY_RUN=1 hanya mencetak langkah.
# Opsional: DEMO_EVENT_HOURS (default 8). Tidak mencetak isi .env.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
cd "$DEMO_ROOT"

if [ "${DEMO_MODE:-}" != "true" ] || [ "${CONFIRM:-}" != "1" ]; then
  echo "demo-reset ditolak: jalankan 'make demo-reset DEMO_MODE=true CONFIRM=1'"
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

step "1/7 hentikan api, worker, absensi"
run $COMPOSE stop api worker absensi

step "2/7 purge antrean RabbitMQ (vhost eventbem)"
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

step "3/7 drop & recreate database (volume dipertahankan)"
psql_pg "DROP DATABASE IF EXISTS eventbem WITH (FORCE)"
psql_abs "DROP DATABASE IF EXISTS absensi WITH (FORCE)"
psql_abs "CREATE DATABASE absensi OWNER absensi"
echo "    eventbem dibuat ulang oleh db-init; absensi dibuat ulang lalu dialihkan ke absensi_owner oleh absensi-db-init"

step "4/7 db-init, absensi-db-init, migrate"
oneshot db-init
oneshot absensi-db-init
oneshot migrate

step "5/7 seed data demo (DEMO_EVENT_HOURS=${DEMO_EVENT_HOURS:-8})"
seed_env=(-e "DEMO_EVENT_HOURS=${DEMO_EVENT_HOURS:-8}")
pub="$(env_get PUBLIC_BASE_URL)"
[ -n "$pub" ] && seed_env+=(-e "PUBLIC_BASE_URL=$pub")
run $COMPOSE --profile tools run --rm --no-deps "${seed_env[@]}" seed

step "6/7 jalankan kembali absensi, api, worker"
run $COMPOSE up -d --no-build absensi api worker
if [ "$DRY" != "1" ]; then
  wait_healthy absensi api worker gateway
  # Beri worker waktu memproses outbox (pass, pesan contoh DLQ).
  for _ in $(seq 1 30); do
    d="$($COMPOSE exec -T rabbitmq rabbitmqctl list_queues -p eventbem name messages --quiet --no-table-headers 2>/dev/null \
      | awk '$1=="eventbem.absensi-sync.dlq"{print $2}')"
    [ "${d:-0}" -ge 1 ] 2>/dev/null && break
    sleep 2
  done
fi

step "7/7 gerbang Event A + self-check"
if [ "$DRY" = "1" ]; then
  echo "    [dry-run] bash scripts/demo/post-seed.sh"
else
  bash "$DEMO_ROOT/scripts/demo/post-seed.sh"
fi
echo
echo "demo-reset selesai. Akun demo: make demo-accounts"
