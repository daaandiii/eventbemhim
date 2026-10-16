#!/usr/bin/env bash
# vertical-slice.sh: uji e2e irisan vertikal (gate G2) terhadap stack compose lokal.
#
#   bash scripts/e2e/vertical-slice.sh
#
# Alur: login peserta -> daftar event berbayar + consent -> buat pembayaran (kanal BRIVA,
# Tripay sandbox NYATA) -> tripaysim PAID ke callback -> poll tiket terbit & siap pindai ->
# login panitia -> buat gerbang -> enroll perangkat -> ambil kode tiket -> scan VALID ->
# scan ulang DUPLIKAT -> poll ringkasan kehadiran -> tutup event -> poll sertifikat ->
# verifikasi publik -> verifikasi rantai audit (admin) -> ledger memuat ticket_income.
#
# Event: default membuat klon Event A per run (berbayar Rp25.000, sedang berlangsung, milik BEM)
# lewat API panitia agar Event A hasil seed tetap berlangsung untuk demo. Set
# E2E_EVENT_SLUG=seminar-nasional-bem untuk memakai Event A langsung (sekali pakai: event ditutup).
#
# Butuh: curl, jq, docker compose (profil tools: seed sudah dijalankan, tripaysim).
# Rahasia dibaca dari .env tanpa dicetak; token/kode dimasking di output.
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${BASE_URL:-http://127.0.0.1:3017}"
API="$BASE/api/v1"
ABS="$BASE/absensi/api/v1"
CHANNEL="${E2E_CHANNEL:-BRIVA}"
POLL_SECS="${E2E_POLL_SECS:-90}"
PESERTA_EMAIL="${E2E_PESERTA_EMAIL:-peserta@example.com}"
PANITIA_EMAIL="${E2E_PANITIA_EMAIL:-panitia.bem@example.com}"
ORG_SLUG="${E2E_ORG_SLUG:-bem-unipi}"

env_get() { # env_get KEY: nilai dari .env (tanpa kutip), tidak pernah dicetak
  grep -E "^$1=" "$ROOT/.env" 2>/dev/null | head -1 | cut -d= -f2- | sed -e 's/^"//' -e 's/"$//' -e "s/^'//" -e "s/'\$//"
}
DEMO_PASSWORD="$(env_get DEMO_PASSWORD)"
ADMIN_EMAIL="$(env_get ADMIN_EMAILS | cut -d, -f1 | tr -d ' ')"

PASS=0
FAIL=0
mask() { local v="${1:-}"; [ -z "$v" ] && { echo "-"; return; }; echo "${v:0:6}...(${#v})"; }
pass() { PASS=$((PASS + 1)); printf 'PASS  %-34s %s\n' "$1" "${2:-}"; }
fail() {
  FAIL=$((FAIL + 1)); printf 'FAIL  %-34s %s\n' "$1" "${2:-}"
  echo "Ringkasan: $PASS PASS, $FAIL FAIL"; exit 1
}

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
BODY="$TMP/body.json"

# req METHOD URL [TOKEN] [JSON] [extra curl args...] -> set $CODE, body di $BODY
req() {
  local method="$1" url="$2" token="${3:-}" data="${4:-}"
  shift 4 2>/dev/null || shift $#
  local args=(-sS -o "$BODY" -w '%{http_code}' -X "$method" "$url" -H 'Accept: application/json')
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$data" ] && args+=(-H 'Content-Type: application/json' --data "$data")
  CODE="$(curl "${args[@]}" "$@" 2>"$TMP/curl.err")" || CODE="000"
}
jb() { jq -r "$1" "$BODY" 2>/dev/null; }
problem() { echo "HTTP $CODE $(jq -c '{code,detail}' "$BODY" 2>/dev/null || head -c 200 "$BODY")"; }

login() { # login EMAIL -> echo access token
  req POST "$API/auth/login" "" "$(jq -nc --arg e "$1" --arg p "$DEMO_PASSWORD" '{email:$e,password:$p}')"
  [ "$CODE" = "200" ] && jb '.access_token'
}

command -v jq >/dev/null || { echo "jq wajib terpasang"; exit 2; }
[ -n "$DEMO_PASSWORD" ] || { echo "DEMO_PASSWORD kosong di .env"; exit 2; }

# 0. stack sehat (gateway me-resolve ulang upstream tiap 10 dtk setelah kontainer dibuat ulang)
for _ in $(seq 1 30); do
  req GET "$BASE/api/healthz" "" ""
  [ "$CODE" = "200" ] && break
  sleep 1
done
[ "$CODE" = "200" ] && pass "stack sehat" "/api/healthz" || fail "stack sehat" "$(problem)"

# 1. login peserta
TOK_P="$(login "$PESERTA_EMAIL")"
[ -n "$TOK_P" ] && [ "$TOK_P" != "null" ] && pass "login peserta" "token=$(mask "$TOK_P")" || fail "login peserta" "$(problem)"

# 2. login panitia + org
TOK_O="$(login "$PANITIA_EMAIL")"
[ -n "$TOK_O" ] && [ "$TOK_O" != "null" ] || fail "login panitia" "$(problem)"
req GET "$API/me" "$TOK_O" ""
ORG_ID="$(jb '.memberships[]? | select(.org_slug=="'"$ORG_SLUG"'") | .org_id' | head -1)"
[ -n "$ORG_ID" ] && pass "login panitia" "org=$ORG_SLUG token=$(mask "$TOK_O")" || fail "login panitia" "bukan anggota $ORG_SLUG: $(problem)"

# 3. event berbayar
if [ -n "${E2E_EVENT_SLUG:-}" ]; then
  req GET "$API/events/$E2E_EVENT_SLUG" "" ""
  EVENT_ID="$(jb '.id')"
  [ "$CODE" = "200" ] && [ -n "$EVENT_ID" ] && pass "event (seed)" "$E2E_EVENT_SLUG" || fail "event (seed)" "$(problem)"
else
  NOW="$(date -u +%s)"
  SLUG="e2e-$NOW"
  STARTS="$(date -u -r $((NOW - 3600)) +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d @$((NOW - 3600)) +%Y-%m-%dT%H:%M:%SZ)"
  ENDS="$(date -u -r $((NOW + 8 * 3600)) +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d @$((NOW + 8 * 3600)) +%Y-%m-%dT%H:%M:%SZ)"
  req POST "$API/orgs/$ORG_ID/events" "$TOK_O" "$(jq -nc --arg s "$SLUG" --arg a "$STARTS" --arg b "$ENDS" '{
    slug:$s, title:"Seminar E2E Irisan Vertikal", summary:"Klon Event A untuk uji e2e.", venue:"Aula Utama UNIPI",
    starts_at:$a, ends_at:$b, timezone:"Asia/Jakarta", capacity:150, price_idr:25000,
    cert_title:"Sertifikat Peserta", cert_signatories:[{name:"Ketua Pelaksana",title:"Ketua Pelaksana"}]}')"
  EVENT_ID="$(jb '.id')"; VER="$(jb '.version')"
  [ "$CODE" = "201" ] || fail "buat event (panitia)" "$(problem)"
  req PATCH "$API/orgs/$ORG_ID/events/$EVENT_ID" "$TOK_O" "{\"status\":\"published\",\"version\":$VER}"
  [ "$CODE" = "200" ] && [ "$(jb '.status')" = "published" ] && pass "event berbayar dipublikasikan" "slug=$SLUG Rp25.000" \
    || fail "publikasi event" "$(problem)"
fi

# 4. daftar + consent
req POST "$API/events/$EVENT_ID/registrations" "$TOK_P" \
  '{"privacy_notice_version":"1.0","adult_confirmed":true,"certificate_name":"Peserta Demo","promotion_consent":false}'
REG_ID="$(jb '.id')"
case "$CODE" in 200|201) pass "daftar + consent" "reg=$(mask "$REG_ID") status=$(jb '.status')";; *) fail "daftar + consent" "$(problem)";; esac

# 5. pembayaran (Tripay sandbox nyata)
req POST "$API/registrations/$REG_ID/payments" "$TOK_P" "{\"method\":\"$CHANNEL\"}" -H "Idempotency-Key: e2e-$REG_ID"
PAY_ID="$(jb '.id')"; PAY_REF="$(jb '.reference // empty')"; MREF="$(jb '.merchant_ref')"
case "$CODE" in 200|201)
  [ -n "$PAY_REF" ] || fail "buat pembayaran $CHANNEL" "reference kosong: $(jq -c '{status,warning,simulated}' "$BODY")"
  pass "buat pembayaran $CHANNEL" "status=$(jb '.status') total=$(jb '.total_amount') ref=$(mask "$PAY_REF")";;
  *) fail "buat pembayaran $CHANNEL" "$(problem)";; esac

# 6. tripaysim PAID -> callback
SIM="$(cd "$ROOT" && docker compose --profile tools run --rm -T tripaysim -reference "$PAY_REF" -fetch -scenario paid 2>&1 | tail -1)"
echo "$SIM" | grep -q 'HTTP 200' && pass "tripaysim PAID -> callback" "$(echo "$SIM" | sed -E 's/EBH-[A-Za-z0-9-]+/EBH-***/; s/(HTTP [0-9]+).*/\1/')" \
  || fail "tripaysim PAID -> callback" "$(echo "$SIM" | sed -E 's/EBH-[A-Za-z0-9-]+/EBH-***/' | head -c 300)"

# 7. poll tiket terbit & siap pindai
TICKET_ID=""; READY=""
for _ in $(seq 1 "$POLL_SECS"); do
  req GET "$API/me/registrations/$REG_ID" "$TOK_P" ""
  TICKET_ID="$(jb '.ticket.id // empty')"; READY="$(jb '.ticket.ready_to_scan // false')"
  [ -n "$TICKET_ID" ] && [ "$READY" = "true" ] && break
  sleep 1
done
[ -n "$TICKET_ID" ] && [ "$READY" = "true" ] && pass "tiket terbit & siap pindai" "journey=$(jb '.journey.code') ticket=$(mask "$TICKET_ID")" \
  || fail "tiket terbit & siap pindai" "reg=$(jb '.status') pay=$(jb '.payment.status') ticket=$(jb '.ticket.status') ready=$READY journey=$(jb '.journey.code')"

# 8. gerbang + enroll perangkat
req POST "$API/orgs/$ORG_ID/events/$EVENT_ID/gates" "$TOK_O" '{"label":"Gerbang E2E"}'
ENROLL_TOKEN="$(jb '.enroll_token')"
[ "$CODE" = "201" ] && pass "buat gerbang" "device=$(mask "$(jb '.device.id')") token=$(mask "$ENROLL_TOKEN")" || fail "buat gerbang" "$(problem)"
req POST "$ABS/devices/enroll" "" "$(jq -nc --arg t "$ENROLL_TOKEN" '{enroll_token:$t}')"
DEVICE_KEY="$(jb '.device_key')"
[ "$CODE" = "201" ] && [ -n "$DEVICE_KEY" ] && pass "enroll perangkat" "device_key=$(mask "$DEVICE_KEY")" || fail "enroll perangkat" "$(problem)"

# 9. kode tiket
req GET "$API/tickets/$TICKET_ID/qr" "$TOK_P" ""
TCODE="$(jb '.code')"
[ "$CODE" = "200" ] && [ -n "$TCODE" ] && pass "ambil kode tiket" "code=$(mask "$TCODE")" || fail "ambil kode tiket" "$(problem)"

# 10. scan VALID; 11. scan ulang: perangkat sama (<30 dtk) = ALREADY_RECORDED, gerbang lain = DUPLIKAT
scan() { # scan DEVICE_KEY
  local cid; cid="$(uuidgen | tr 'A-Z' 'a-z')"
  req POST "$ABS/scans" "" "$(jq -nc --arg c "$TCODE" --arg id "$cid" --arg t "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    '{client_scan_id:$id, code:$c, scanned_at:$t}')" -H "X-Device-Key: $1"
}
scan "$DEVICE_KEY"
[ "$CODE" = "200" ] && [ "$(jb '.result')" = "VALID" ] && pass "scan VALID" "$(jb '.message')" || fail "scan VALID" "result=$(jb '.result') $(problem)"
sleep 1
scan "$DEVICE_KEY"
R2="$(jb '.result')"
[ "$CODE" = "200" ] && [ "$R2" = "ALREADY_RECORDED" ] && pass "scan ulang (perangkat sama)" "result=$R2" \
  || fail "scan ulang (perangkat sama)" "result=$R2 $(problem)"
req POST "$API/orgs/$ORG_ID/events/$EVENT_ID/gates" "$TOK_O" '{"label":"Gerbang E2E 2"}'
[ "$CODE" = "201" ] || fail "buat gerbang kedua" "$(problem)"
req POST "$ABS/devices/enroll" "" "$(jq -nc --arg t "$(jb '.enroll_token')" '{enroll_token:$t}')"
DEVICE_KEY2="$(jb '.device_key')"
[ "$CODE" = "201" ] && [ -n "$DEVICE_KEY2" ] || fail "enroll perangkat kedua" "$(problem)"
scan "$DEVICE_KEY2"
R3="$(jb '.result')"
[ "$CODE" = "200" ] && [ "$R3" = "DUPLIKAT" ] && pass "scan ulang DUPLIKAT (gerbang 2)" "$(jb '.message')" \
  || fail "scan ulang DUPLIKAT (gerbang 2)" "result=$R3 $(problem)"

# 12. poll ringkasan kehadiran (webhook absensi -> core)
ATT=0
for _ in $(seq 1 "$POLL_SECS"); do
  req GET "$API/orgs/$ORG_ID/events/$EVENT_ID/attendance-summary" "$TOK_O" ""
  ATT="$(jb '.attended // 0')"
  [ "${ATT:-0}" -ge 1 ] 2>/dev/null && break
  sleep 1
done
[ "${ATT:-0}" -ge 1 ] 2>/dev/null && pass "kehadiran tercatat" "attended=$ATT confirmed=$(jb '.confirmed')" || fail "kehadiran tercatat" "$(jq -c . "$BODY" | head -c 300)"

# 13. tutup event
req POST "$API/orgs/$ORG_ID/events/$EVENT_ID/close" "$TOK_O" '{}'
case "$CODE" in 200|202|204) pass "panitia tutup event" "HTTP $CODE";; *) fail "panitia tutup event" "$(problem)";; esac

# 14. poll sertifikat
VCODE=""
for _ in $(seq 1 "$POLL_SECS"); do
  req GET "$API/me/certificates" "$TOK_P" ""
  VCODE="$(jq -r --arg e "$EVENT_ID" '[.items[]? | select((.event_id? // .event.id?) == $e and (.verify_code? // "") != "")][0].verify_code // empty' "$BODY" 2>/dev/null)"
  [ -n "$VCODE" ] && break
  sleep 1
done
[ -n "$VCODE" ] && pass "sertifikat terbit" "verify=$(mask "$VCODE")" || fail "sertifikat terbit" "$(jq -c . "$BODY" | head -c 300)"

# 15. verifikasi publik
req GET "$API/verify/$VCODE" "" ""
[ "$CODE" = "200" ] && pass "verifikasi publik" "status=$(jb '.status // .state // "ok"')" || fail "verifikasi publik" "$(problem)"

# 16. rantai audit valid (admin)
TOK_A="$(login "$ADMIN_EMAIL")"
[ -n "$TOK_A" ] && [ "$TOK_A" != "null" ] || fail "login admin" "$(problem)"
req GET "$API/admin/audit/verify" "$TOK_A" ""
[ "$CODE" = "200" ] && [ "$(jb '.valid')" = "true" ] && pass "audit chain valid" "head_seq=$(jb '.head.seq') checkpoint_ok=$(jb '.checkpoint_ok')" \
  || fail "audit chain valid" "$(jq -c '{valid,first_broken_seq,valid_until_seq}' "$BODY" 2>/dev/null || problem)"

# 17. ledger ticket_income
req GET "$API/orgs/$ORG_ID/ledger?event_id=$EVENT_ID" "$TOK_O" ""
INC="$(jq -r --arg e "$EVENT_ID" '[.. | objects | select(.kind? == "ticket_income" and (.event_id? == $e))][0].amount // empty' "$BODY" 2>/dev/null)"
[ "$CODE" = "200" ] && [ -n "$INC" ] && pass "ledger ticket_income" "amount=$INC" || fail "ledger ticket_income" "$(problem)"

echo "Ringkasan: $PASS PASS, $FAIL FAIL"
