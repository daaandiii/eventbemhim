#!/usr/bin/env bash
# seed.sh: isi data demo ke stack berjalan (idempoten) lalu gerbang Event A + self-check.
# Meneruskan DEMO_EVENT_HOURS dan PUBLIC_BASE_URL (dari .env) ke kontainer seed tanpa mencetaknya.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
cd "$DEMO_ROOT"
check_project || exit 2
seed_env=(-e "DEMO_EVENT_HOURS=${DEMO_EVENT_HOURS:-8}")
pub="$(env_get PUBLIC_BASE_URL)"
[ -n "$pub" ] && seed_env+=(-e "PUBLIC_BASE_URL=$pub")
$COMPOSE --profile tools run --rm --no-deps "${seed_env[@]}" seed | grep -v '"audit_append"' || true
sleep 5
bash "$DEMO_ROOT/scripts/demo/post-seed.sh" --lenient
