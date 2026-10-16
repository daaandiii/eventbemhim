#!/bin/bash
# status.sh — ringkasan read-only untuk pagi hari (tidak mengubah apa pun).
set -uo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT" || exit 1
echo "== waktu: $(date '+%F %T %Z')"
echo "== git"; git log --oneline -8 2>/dev/null; git status --short | head -20
echo "== sedang berjalan (PROGRESS.md)"; awk '/^## Sedang berjalan/{f=1;next} /^## /{f=0} f' docs/PROGRESS.md 2>/dev/null | head -20
echo "== docker compose"; docker compose ps --format 'table {{.Service}}\t{{.Status}}' 2>/dev/null
echo "== sumber daya"; "$ROOT/scripts/agent/disk-guard.sh" check; "$ROOT/scripts/agent/mem-guard.sh"
echo "== dead-man switch"; launchctl print "gui/$(id -u)/com.eventbemhim.resume" 2>/dev/null | grep -E 'state|last exit' || echo "tidak aktif"
[ -f docs/DONE ] && echo "== DONE: $(cat docs/DONE)"
exit 0
