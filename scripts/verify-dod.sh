#!/usr/bin/env bash
# verify-dod.sh: cek Definition of Done (PLAN §13), mencetak tabel PASS/FAIL/BLOCKED-EXTERNAL.
# Tidak pernah mencetak isi .env atau nilai rahasia.
# Variabel opsional: BASE_URL (default http://127.0.0.1:3017), COMPOSE (default "docker compose").
set -uo pipefail

BASE_URL="${BASE_URL:-http://127.0.0.1:3017}"
COMPOSE="${COMPOSE:-docker compose}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 2

LONG_RUNNING=(gateway web api worker absensi postgres absensi-db rabbitmq)
ONE_SHOT=(db-init rabbitmq-init migrate)

declare -a ROW_ID ROW_STATUS ROW_NOTE
record() { ROW_ID+=("$1"); ROW_STATUS+=("$2"); ROW_NOTE+=("$3"); }

# ---------------------------------------------------------------- D1
check_d1() {
  local ps_out problems="" svc line state health code
  if ! ps_out="$($COMPOSE ps -a --format '{{.Service}}|{{.State}}|{{.Health}}|{{.ExitCode}}' 2>/dev/null)"; then
    record D1 FAIL "docker compose ps gagal"
    return
  fi
  for svc in "${LONG_RUNNING[@]}"; do
    line="$(grep -E "^${svc}\|" <<<"$ps_out" | head -n1)"
    if [[ -z "$line" ]]; then problems+=" ${svc}:tidak-ada"; continue; fi
    IFS='|' read -r _ state health _ <<<"$line"
    if [[ "$state" != "running" || "$health" != "healthy" ]]; then
      problems+=" ${svc}:${state}/${health:-tanpa-health}"
    fi
  done
  for svc in "${ONE_SHOT[@]}"; do
    line="$(grep -E "^${svc}\|" <<<"$ps_out" | head -n1)"
    if [[ -z "$line" ]]; then problems+=" ${svc}:tidak-ada"; continue; fi
    IFS='|' read -r _ state _ code <<<"$line"
    if [[ "$state" != "exited" || "$code" != "0" ]]; then
      problems+=" ${svc}:${state}(${code})"
    fi
  done

  # Port 3017 hanya boleh listen di loopback.
  local listeners bad
  if command -v lsof >/dev/null 2>&1; then
    listeners="$(lsof -nP -iTCP:3017 -sTCP:LISTEN 2>/dev/null | awk 'NR>1{print $9}' | sort -u)"
    if [[ -z "$listeners" ]]; then
      problems+=" port3017:tidak-listen"
    else
      bad="$(grep -vE '^(127\.0\.0\.1|\[::1\]):3017$' <<<"$listeners" | tr '\n' ' ')"
      [[ -n "$bad" ]] && problems+=" port3017:terbuka-di:${bad% }"
    fi
  else
    problems+=" lsof:tidak-ada"
  fi
  local published
  published="$($COMPOSE port gateway 8080 2>/dev/null | tr '\n' ' ')"
  if [[ -n "$published" && ! "$published" =~ ^127\.0\.0\.1:3017[[:space:]]*$ ]]; then
    problems+=" compose-port:${published% }"
  fi

  if [[ -z "$problems" ]]; then
    record D1 PASS "8 service healthy, 3 one-shot Exited(0), 3017 hanya 127.0.0.1"
  else
    record D1 FAIL "${problems# }"
  fi
}

# ---------------------------------------------------------------- D2
http_code() {
  curl -s -o /dev/null -w '%{http_code}' --max-time 5 "${BASE_URL}$1" 2>/dev/null || true
}

check_d2() {
  local problems="" path want got
  local -a checks=(
    "/api/healthz 200"
    "/ 200"
    "/absensi/ 200"
    "/gw-healthz 200"
    "/metrics 404"
    "/api/v1/webhooks/absensi 404"
    "/absensi/api/v1/passes 404"
    "/absensi/api/v1/devices 404"
    "/absensi/api/v1/webhook-deliveries 404"
    "/absensi/api/v1/status 404"
  )
  local item
  for item in "${checks[@]}"; do
    path="${item% *}"; want="${item##* }"
    got="$(http_code "$path")"
    [[ "$got" == "$want" ]] || problems+=" ${path}=${got:-000}(harap ${want})"
  done
  if [[ -z "$problems" ]]; then
    record D2 PASS "endpoint publik 200, internal & /metrics 404"
  else
    record D2 FAIL "${problems# }"
  fi
}

# ---------------------------------------------------------------- D3..D7
not_yet() { record "$1" FAIL "belum diimplementasikan"; }

check_d1
check_d2
not_yet D3a
not_yet D3b
not_yet D4
not_yet D5
not_yet D6
not_yet D7

# ---------------------------------------------------------------- tabel
printf '\n%-5s | %-16s | %s\n' "Cek" "Status" "Catatan"
printf '%s\n' "------+------------------+----------------------------------------------"
fail=0
for i in "${!ROW_ID[@]}"; do
  printf '%-5s | %-16s | %s\n' "${ROW_ID[$i]}" "${ROW_STATUS[$i]}" "${ROW_NOTE[$i]}"
  [[ "${ROW_STATUS[$i]}" == "FAIL" ]] && fail=1
done
echo
exit "$fail"
