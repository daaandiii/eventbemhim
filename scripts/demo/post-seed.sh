#!/usr/bin/env bash
# post-seed.sh: langkah demo sesudah `seed` lewat API publik (127.0.0.1:3017):
#   1. pastikan Event A punya 1 gerbang (device Absensi) atas nama panitia BEM;
#   2. self-check angka demo lewat API (attendance-summary, ledger, dashboard, DLQ).
# Pemakaian: bash scripts/demo/post-seed.sh [--check-only] [--lenient]
#   --lenient: angka boleh >= target (stack bersama yang sudah dipakai e2e).
# Tidak mencetak sandi/token (token dimasking). Kode keluar 1 bila ada FAIL.
# Hanya untuk instans demo (demo_guard di lib.sh); selain itu keluar 2.
set -uo pipefail
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
demo_guard || exit 2

CHECK_ONLY=0
LENIENT=0
for a in "$@"; do
  case "$a" in
    --check-only) CHECK_ONLY=1 ;;
    --lenient) LENIENT=1 ;;
  esac
done

command -v jq >/dev/null || { echo "jq wajib terpasang"; exit 2; }
[ -n "$(env_get DEMO_PASSWORD)" ] || { echo "DEMO_PASSWORD kosong di .env"; exit 2; }

FAILS=0
row() { printf '%-5s %-34s %s\n' "$1" "$2" "${3:-}"; [ "$1" = "FAIL" ] && FAILS=$((FAILS + 1)); return 0; }
# expect NAME GOT WANT : exact (atau >= bila --lenient)
expect() {
  local name="$1" got="$2" want="$3"
  if [ -z "$got" ] || [ "$got" = "null" ]; then row FAIL "$name" "tidak terbaca (harap $want)"; return; fi
  if [ "$got" = "$want" ] || { [ "$LENIENT" = 1 ] && [ "$got" -ge "$want" ] 2>/dev/null; }; then
    row PASS "$name" "$got"
  else
    row FAIL "$name" "$got (harap $want)"
  fi
}

TOK="$(login panitia.bem@example.com)"
if [ -z "$TOK" ] || [ "$TOK" = "null" ]; then
  row FAIL "login panitia BEM" "HTTP $(cat "$DEMO_TMP/login_code" 2>/dev/null)"
  # 401 untuk akun demo yang sah biasanya berarti api dibuat sebelum DEMO_MODE=true ditulis di .env.
  if [ "$(api_demo_mode)" = "false" ]; then
    echo "api di $BASE_URL memakai DEMO_MODE=false sehingga akun demo ditolak. Buat ulang kontainer api dan worker"
    echo "agar membaca .env terbaru (stack lokal: docker compose up -d api worker), lalu ulangi."
  fi
  exit 1
fi
ORG_BEM="$(jb '(.user.memberships // .memberships)[]? | select(.org_slug=="bem-unipi") | .org_id' | head -1)"
req GET "$API/events/seminar-nasional-bem"
EVENT_A="$(jb '.id')"
[ -n "$ORG_BEM" ] && [ -n "$EVENT_A" ] && [ "$EVENT_A" != "null" ] || { row FAIL "org/event A" "tidak ditemukan"; exit 1; }

# 1. Gerbang (device) Event A
if [ "$CHECK_ONLY" = 0 ]; then
  req GET "$API/orgs/$ORG_BEM/events/$EVENT_A/gates" "$TOK"
  n="$(jb '.items | length')"
  if [ "$CODE" = "200" ] && [ "${n:-0}" -ge 1 ] 2>/dev/null; then
    row PASS "gerbang Event A" "sudah ada ($n)"
  else
    req POST "$API/orgs/$ORG_BEM/events/$EVENT_A/gates" "$TOK" '{"label":"Gerbang Utama Aula"}'
    if [ "$CODE" = "201" ] || [ "$CODE" = "200" ]; then row PASS "gerbang Event A" "dibuat (1 device)"
    else row FAIL "gerbang Event A" "HTTP $CODE $(jq -c '{code,detail}' "$BODY" 2>/dev/null)"; fi
  fi
fi

# 2. Self-check angka
req GET "$API/orgs/$ORG_BEM/events/$EVENT_A/attendance-summary" "$TOK"
expect "Event A lunas (confirmed)" "$(jb '.confirmed')" 95
expect "Event A hadir" "$(jb '.attended')" 87

req GET "$API/orgs/$ORG_BEM/ledger?event_id=$EVENT_A" "$TOK"
net="$(jb '(.summary.net // .net // empty)')"
expect "Event A saldo ledger (Rp)" "$net" 3175000

req GET "$API/orgs/$ORG_BEM/dashboard" "$TOK"
expect "dashboard BEM registrasi" "$(jb '.registrations_total')" 120
expect "dashboard BEM hadir" "$(jb '.checked_in_total')" 87

req GET "$API/orgs/$ORG_BEM/events/$EVENT_A/gates" "$TOK"
expect "device Event A" "$(jb '.items | length')" 1

TOKH="$(login panitia.hima@example.com)"
if [ -n "$TOKH" ] && [ "$TOKH" != "null" ]; then
  ORG_HIMA="$(jb '(.user.memberships // .memberships)[]? | select(.org_slug=="hima-ti") | .org_id' | head -1)"
  req GET "$API/orgs/$ORG_HIMA/dashboard" "$TOKH"
  expect "dashboard HIMA sertifikat" "$(jb '.certificates_total')" 26
else
  row FAIL "login panitia HIMA" "HTTP $(cat "$DEMO_TMP/login_code" 2>/dev/null)"
fi

req GET "$API/events/talkshow-karier-bem"
seats="$(jb '(.seats_available // .seats_left // empty)')"
expect "Event C sisa kursi" "$seats" 2

# DLQ (opsional: butuh akses docker compose)
if dlq="$(cd "$DEMO_ROOT" && $COMPOSE exec -T rabbitmq rabbitmqctl list_queues -p eventbem name messages --quiet --no-table-headers 2>/dev/null \
    | awk '$1=="eventbem.absensi-sync.dlq"{print $2}')" && [ -n "$dlq" ]; then
  if [ "$dlq" -ge 1 ] 2>/dev/null; then row PASS "pesan di DLQ absensi-sync" "$dlq"
  else row WARN "pesan di DLQ absensi-sync" "0 (worker belum memproses outbox?)"; fi
else
  row WARN "pesan di DLQ absensi-sync" "rabbitmqctl tidak terjangkau"
fi

echo
if [ "$FAILS" -gt 0 ]; then echo "self-check demo: $FAILS FAIL"; exit 1; fi
echo "self-check demo: OK"
