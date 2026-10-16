#!/bin/bash
# mem-guard.sh — luncurkan run berat hanya bila memory free >= 20%; < 10% = CRITICAL (kurangi paralel ke 4).
set -uo pipefail
free=$(memory_pressure 2>/dev/null | awk -F': ' '/free percentage/{gsub("%","",$2); print $2+0}')
swap=$(sysctl -n vm.swapusage | awk '{print $6}')
status=OK
[ "${free:-0}" -lt 20 ] && status=LOW
[ "${free:-0}" -lt 10 ] && status=CRITICAL
echo "mem_free_pct=${free:-?} swap_used=${swap:-?} status=$status"
[ "$status" = "CRITICAL" ] && exit 3
exit 0
