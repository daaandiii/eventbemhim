#!/bin/bash
# disk-guard.sh check|clean — WARN <12 GiB, LOW <9 GiB, STOP <6 GiB.
# 'clean' HANYA menyentuh artefak milik proyek ini (user: sistem & proyek lain tidak boleh disentuh).
set -uo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
mode="${1:-check}"
free_gib=$(df -g /System/Volumes/Data | awk 'NR==2{print $4}')
status=OK
[ "$free_gib" -lt 12 ] && status=WARN
[ "$free_gib" -lt 9 ] && status=LOW
[ "$free_gib" -lt 6 ] && status=STOP
echo "disk_free_gib=$free_gib status=$status"
if [ "$mode" = "clean" ] && [ "$status" != "OK" ]; then
  ids=$(docker images -q --filter label=org.opencontainers.image.vendor=eventbemhim --filter dangling=true)
  [ -n "$ids" ] && docker image rm $ids >/dev/null 2>&1
  docker compose -p ebh-test down -v --remove-orphans >/dev/null 2>&1
  rm -rf "$ROOT/web/dist" "$ROOT/web/coverage" "$ROOT/web/test-results" "$ROOT/web/playwright-report" \
         "$ROOT/backend/bin" "$ROOT/absensi/bin" "$ROOT/artifacts"
  echo "disk_free_gib_after=$(df -g /System/Volumes/Data | awk 'NR==2{print $4}')"
fi
[ "$status" = "STOP" ] && exit 3
exit 0
