#!/bin/bash
# Dead-man switch (docs/PLAN.md §11.7): menyalakan sesi headless HANYA bila sesi interaktif sudah mati.
# Dipanggil launchd tiap 30 menit. Tidak pernah membunuh proses lain.
set -uo pipefail
REPO="/Users/dandi/dev/eventbemhim"
LABEL="com.eventbemhim.resume"
PLIST="$HOME/Library/LaunchAgents/$LABEL.plist"
cd "$REPO" || exit 0
mkdir -p .agent/logs
log() { echo "$(date '+%F %T') $*" >> .agent/logs/deadman.log; }
selfremove() {
  log "berhenti permanen: $1"
  rm -f "$PLIST"
  launchctl bootout "gui/$(id -u)/$LABEL" 2>/dev/null
  exit 0
}

# 1) Kondisi berhenti permanen.
[ -f docs/DONE ] && selfremove "docs/DONE ada"
[ -f docs/STOP ] && selfremove "docs/STOP ada"
if [ -f .agent/deadman.expires ] && [ "$(date +%s)" -ge "$(cat .agent/deadman.expires)" ]; then
  selfremove "lewat batas waktu"
fi
runs=$(cat .agent/deadman.runs 2>/dev/null || echo 0)
[ "$runs" -ge 6 ] && selfremove "sudah $runs run"

# 2) Sesi interaktif orkestrator masih hidup?
if [ -f .agent/orchestrator.pid ]; then
  pid=$(cut -d'|' -f1 .agent/orchestrator.pid)
  saved=$(cut -d'|' -f2- .agent/orchestrator.pid)
  now=$(LC_ALL=C ps -o lstart= -p "$pid" 2>/dev/null | sed 's/^ *//;s/ *$//')
  if [ -n "$now" ] && [ "$now" = "$saved" ]; then
    log "sesi orkestrator hidup (pid $pid) -> keluar"
    exit 0
  fi
fi
while read -r pid args; do
  case "$args" in
    *attach*|*daemon*|*chrome-native-host*|*bg-pty-host*|*bg-spare*) continue ;;
  esac
  cwd=$(lsof -a -p "$pid" -d cwd -Fn 2>/dev/null | sed -n 's/^n//p' | head -1)
  if [ "$cwd" = "$REPO" ]; then
    log "proses claude lain hidup di repo (pid $pid) -> keluar"
    exit 0
  fi
done < <(ps -axo pid=,args= | awk '$2 ~ /(^|\/)claude$/ {print}')

# 3) Heartbeat masih baru (< 60 menit)?
if [ -f .agent/heartbeat ]; then
  age=$(( $(date +%s) - $(stat -f %m .agent/heartbeat) ))
  if [ "$age" -lt 3600 ]; then
    log "heartbeat ${age}s -> keluar"
    exit 0
  fi
fi

# 4) Jalankan sesi headless (satu instance) di bawah lock.
log "sesi mati & heartbeat basi -> menjalankan headless"
exec /usr/bin/lockf -s -t 0 "$REPO/.agent/deadman.lock" /bin/bash "$REPO/scripts/agent/run-headless.sh"
