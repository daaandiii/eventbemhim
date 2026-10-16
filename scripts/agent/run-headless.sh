#!/bin/bash
# Dijalankan oleh resume-if-stalled.sh di bawah lock. Office tidak pernah dijalankan dari sini (EBH_NO_OFFICE=1).
set -uo pipefail
REPO="/Users/dandi/dev/eventbemhim"
cd "$REPO" || exit 0
runs=$(( $(cat .agent/deadman.runs 2>/dev/null || echo 0) + 1 ))
echo "$runs" > .agent/deadman.runs
ts=$(date +%Y%m%d-%H%M%S)
echo "$$" > .agent/headless.pid
export DISABLE_AUTOUPDATER=1
export CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=3600000
export CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS=3
export EBH_NO_OFFICE=1
/Users/dandi/.local/bin/claude -p "$(cat docs/GOAL-HEADLESS.txt)" \
  --effort max \
  --dangerously-skip-permissions \
  --settings .agent/headless-settings.json \
  --output-format stream-json --verbose > ".agent/logs/headless-$ts.jsonl" 2>&1
echo "$(date '+%F %T') headless run #$runs selesai exit=$?" >> .agent/logs/deadman.log
rm -f .agent/headless.pid
