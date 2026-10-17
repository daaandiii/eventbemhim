#!/usr/bin/env bash
# email-flows.sh: uji e2e alur yang memicu templat email di luar irisan vertikal (PLAN §13 D3a:
# "semua templat email tercatat di email_log"), terhadap stack compose lokal.
#
#   bash scripts/e2e/email-flows.sh
#
# Alur (semua lewat API publik, kecuali satu fixture DB yang ditandai):
#   daftar akun baru e2e.mail.<ts>@example.com           -> verify
#   daftar ulang email yang sama                         -> account_exists
#   lupa kata sandi                                      -> reset
#   [fixture DB] tandai email akun uji terverifikasi (kode OTP hanya dikirim lewat email; domain
#   example.com disuppress mailer, jadi kode tidak bisa dibaca skrip) -> login akun uji
#   daftar event uji + pembayaran BRIVA (Tripay sandbox nyata) -> tripaysim EXPIRED -> payment_expired
#   panitia menerbitkan ulang sertifikat peserta demo di event e2e-* (BEM) -> certificate_reissued
#   akun uji menghapus akunnya sendiri (HAPUS + sandi)   -> erased
#   lalu event uji dibatalkan (bersih-bersih) dan email_log diperiksa per templat sejak skrip mulai.
#
# google_linked butuh login Google live (PLAN §14) dan mailtest butuh SMTP nyata (D3b): tidak diuji di sini.
# Penerima semua email adalah alamat example.com (disuppress dengan alasan reserved_domain, tetap tercatat).
# Butuh: curl, jq, openssl, docker compose (profil tools: tripaysim). Rahasia dibaca dari .env tanpa dicetak.
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BASE="${BASE_URL:-http://127.0.0.1:3017}"
API="$BASE/api/v1"
COMPOSE="${COMPOSE:-docker compose}"
CHANNEL="${E2E_CHANNEL:-BRIVA}"
POLL_SECS="${E2E_POLL_SECS:-90}"
PESERTA_EMAIL="${E2E_PESERTA_EMAIL:-peserta@example.com}"
PANITIA_EMAIL="${E2E_PANITIA_EMAIL:-panitia.bem@example.com}"
ORG_SLUG="${E2E_ORG_SLUG:-bem-unipi}"

env_get() { # env_get KEY: nilai dari .env (tanpa kutip), tidak pernah dicetak
  grep -E "^$1=" "$ROOT/.env" 2>/dev/null | head -1 | cut -d= -f2- | sed -e 's/^"//' -e 's/"$//' -e "s/^'//" -e "s/'\$//"
}
DEMO_PASSWORD="$(env_get DEMO_PASSWORD)"

PASS=0
FAIL=0
mask() { local v="${1:-}"; [ -z "$v" ] && { echo "-"; return; }; echo "${v:0:6}...(${#v})"; }
pass() { PASS=$((PASS + 1)); printf 'PASS  %-34s %s\n' "$1" "${2:-}"; }
fail() {
  FAIL=$((FAIL + 1)); printf 'FAIL  %-34s %s\n' "$1" "${2:-}"
  cleanup_event
  echo "Ringkasan: $PASS PASS, $FAIL FAIL"; exit 1
}

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
BODY="$TMP/body.json"

req() { # req METHOD URL [TOKEN] [JSON] [extra curl args...] -> $CODE, badan di $BODY
  local method="$1" url="$2" token="${3:-}" data="${4:-}"
  shift 4 2>/dev/null || shift $#
  local args=(-sS -o "$BODY" -w '%{http_code}' -X "$method" "$url" -H 'Accept: application/json')
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$data" ] && args+=(-H 'Content-Type: application/json' --data "$data")
  CODE="$(curl "${args[@]}" "$@" 2>"$TMP/curl.err")" || CODE="000"
}
jb() { jq -r "$1" "$BODY" 2>/dev/null; }
problem() { echo "HTTP $CODE $(jq -c '{code,detail}' "$BODY" 2>/dev/null || head -c 200 "$BODY")"; }
login() { # login EMAIL PASSWORD -> token
  req POST "$API/auth/login" "" "$(jq -nc --arg e "$1" --arg p "$2" '{email:$e,password:$p}')"
  [ "$CODE" = "200" ] && jb '.access_token'
}
psql_core() { $COMPOSE exec -T postgres psql -X -q -tA -U postgres -d eventbem -v ON_ERROR_STOP=1 -c "$1" 2>/dev/null; }
iso() { date -u -r "$1" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d "@$1" +%Y-%m-%dT%H:%M:%SZ; }

EVENT_ID=""; ORG_ID=""; TOK_O=""
cleanup_event() { # batalkan event uji (best effort, bukan asersi)
  [ -n "$EVENT_ID" ] && [ -n "$TOK_O" ] || return 0
  req GET "$API/orgs/$ORG_ID/events/$EVENT_ID" "$TOK_O" ""
  local ver; ver="$(jb '.version')"
  [ "$(jb '.status')" = "published" ] && req PATCH "$API/orgs/$ORG_ID/events/$EVENT_ID" "$TOK_O" "{\"status\":\"cancelled\",\"version\":$ver}"
  EVENT_ID=""
}

command -v jq >/dev/null || { echo "jq wajib terpasang"; exit 2; }
command -v openssl >/dev/null || { echo "openssl wajib terpasang"; exit 2; }
[ -n "$DEMO_PASSWORD" ] || { echo "DEMO_PASSWORD kosong di .env"; exit 2; }

START="$(date -u +%s)"
SINCE="$(iso "$START")"
for _ in $(seq 1 30); do
  req GET "$BASE/api/healthz" "" ""
  [ "$CODE" = "200" ] && break
  sleep 1
done
[ "$CODE" = "200" ] && pass "stack sehat" "/api/healthz" || fail "stack sehat" "$(problem)"
psql_core "SELECT 1" | grep -qx 1 || fail "akses psql (compose exec postgres)" "tidak bisa membaca DB core"

# 1. akun baru -> verify
U_EMAIL="e2e.mail.${START}.$RANDOM@example.com"
U_PASS="$(openssl rand -base64 24 | tr -d '/+=' | head -c 20)"
# Versi Pemberitahuan Privasi = web/src/config.ts (privacyNotice.version); tidak ada endpoint API-nya.
NOTICE="${E2E_NOTICE_VERSION:-1.0}"
REG_BODY="$(jq -nc --arg e "$U_EMAIL" --arg p "$U_PASS" --arg v "$NOTICE" '{email:$e,password:$p,full_name:"Uji Email E2E",
  npm:"",adult_confirmed:true,privacy_notice_version:$v,promotion_consent:false}')"
req POST "$API/auth/register" "" "$REG_BODY"
case "$CODE" in 200|201|202) pass "daftar akun baru" "email=$(mask "$U_EMAIL")";; *) fail "daftar akun baru" "$(problem)";; esac

# 2. daftar ulang email yang sama -> account_exists (respons sama, tanpa bocoran)
req POST "$API/auth/register" "" "$REG_BODY"
case "$CODE" in 200|201|202) pass "daftar ulang (email terdaftar)" "HTTP $CODE";; *) fail "daftar ulang (email terdaftar)" "$(problem)";; esac

# 3. lupa kata sandi -> reset
req POST "$API/auth/forgot-password" "" "$(jq -nc --arg e "$U_EMAIL" '{email:$e}')"
case "$CODE" in 200|202) pass "lupa kata sandi" "HTTP $CODE";; *) fail "lupa kata sandi" "$(problem)";; esac

# 4. [fixture DB] verifikasi email akun uji, lalu login
n="$(psql_core "UPDATE users SET email_verified_at = now(), updated_at = now()
  WHERE email = '$U_EMAIL' AND email LIKE 'e2e.mail.%@example.com' AND email_verified_at IS NULL RETURNING 1" | grep -c 1)"
[ "$n" = "1" ] || fail "fixture verifikasi email" "baris diperbarui: ${n:-0}"
TOK_U="$(login "$U_EMAIL" "$U_PASS")"
[ -n "$TOK_U" ] && [ "$TOK_U" != "null" ] && pass "login akun uji (fixture verifikasi)" "token=$(mask "$TOK_U")" \
  || fail "login akun uji" "$(problem)"

# 5. panitia membuat event uji berbayar
TOK_O="$(login "$PANITIA_EMAIL" "$DEMO_PASSWORD")"
[ -n "$TOK_O" ] && [ "$TOK_O" != "null" ] || fail "login panitia" "$(problem)"
req GET "$API/me" "$TOK_O" ""
ORG_ID="$(jb '.memberships[]? | select(.org_slug=="'"$ORG_SLUG"'") | .org_id' | head -1)"
[ -n "$ORG_ID" ] || fail "login panitia" "bukan anggota $ORG_SLUG: $(problem)"
req POST "$API/orgs/$ORG_ID/events" "$TOK_O" "$(jq -nc --arg s "e2e-mail-$START" --arg a "$(iso $((START + 86400)))" --arg b "$(iso $((START + 90000)))" '{
  slug:$s, title:"Uji Email E2E", summary:"Event uji e2e templat email (dibatalkan otomatis).", venue:"Aula Utama UNIPI",
  starts_at:$a, ends_at:$b, timezone:"Asia/Jakarta", capacity:10, price_idr:25000,
  cert_title:"Sertifikat Peserta", cert_signatories:[{name:"Ketua Pelaksana",title:"Ketua Pelaksana"}]}')"
EVENT_ID="$(jb '.id')"; VER="$(jb '.version')"
[ "$CODE" = "201" ] || { EVENT_ID=""; fail "buat event uji" "$(problem)"; }
req PATCH "$API/orgs/$ORG_ID/events/$EVENT_ID" "$TOK_O" "{\"status\":\"published\",\"version\":$VER}"
[ "$CODE" = "200" ] && pass "event uji dipublikasikan" "slug=e2e-mail-$START" || fail "publikasi event uji" "$(problem)"

# 6. akun uji daftar + bayar, lalu tripaysim EXPIRED -> payment_expired
req POST "$API/events/$EVENT_ID/registrations" "$TOK_U" \
  '{"privacy_notice_version":"'"$NOTICE"'","adult_confirmed":true,"certificate_name":"Uji Email E2E","promotion_consent":false}'
REG_ID="$(jb '.id')"
case "$CODE" in 200|201) ;; *) fail "daftar event uji" "$(problem)";; esac
req POST "$API/registrations/$REG_ID/payments" "$TOK_U" "{\"method\":\"$CHANNEL\"}" -H "Idempotency-Key: e2e-mail-$REG_ID"
PAY_REF="$(jb '.reference // empty')"
case "$CODE" in 200|201) [ -n "$PAY_REF" ] || fail "buat pembayaran $CHANNEL" "reference kosong: $(jq -c '{status,warning,simulated}' "$BODY")";;
  *) fail "buat pembayaran $CHANNEL" "$(problem)";; esac
SIM="$(cd "$ROOT" && $COMPOSE --profile tools run --rm -T tripaysim -reference "$PAY_REF" -fetch -scenario expired 2>&1 | tail -1)"
echo "$SIM" | grep -q 'HTTP 200' || fail "tripaysim EXPIRED -> callback" "$(echo "$SIM" | sed -E 's/EBH-[A-Za-z0-9-]+/EBH-***/' | head -c 300)"
PST=""
for _ in $(seq 1 "$POLL_SECS"); do
  req GET "$API/me/registrations/$REG_ID" "$TOK_U" ""
  PST="$(jb '.payment.status // empty')"
  [ "$PST" = "EXPIRED" ] && break
  sleep 1
done
[ "$PST" = "EXPIRED" ] && pass "tripaysim EXPIRED -> pembayaran" "payment=EXPIRED reg=$(jb '.status')" \
  || fail "tripaysim EXPIRED -> pembayaran" "payment=${PST:-?}"
# Selama hold berlaku registrasi tetap pending_payment (boleh bayar ulang); email "pembayaran kedaluwarsa"
# baru dikirim saat sweeper meng-expire registrasi. [fixture DB] majukan waktu: hold_until ke masa lalu,
# lalu tunggu sweeper (tiap 1 menit).
n="$(psql_core "UPDATE registrations SET hold_until = now() - interval '1 minute', updated_at = now()
  WHERE id = '$REG_ID'::uuid AND status = 'pending_payment' RETURNING 1" | grep -c 1)"
[ "$n" = "1" ] || fail "fixture hold habis" "baris diperbarui: ${n:-0}"
RST=""
for _ in $(seq 1 "$POLL_SECS"); do
  req GET "$API/me/registrations/$REG_ID" "$TOK_U" ""
  RST="$(jb '.status // empty')"
  [ "$RST" = "expired" ] && break
  sleep 1
done
[ "$RST" = "expired" ] && pass "sweeper: registrasi kedaluwarsa" "journey=$(jb '.journey.code')" \
  || fail "sweeper: registrasi kedaluwarsa" "status=${RST:-?}"
# Tunggu email tercatat SEBELUM akun dihapus (notify tidak mengirim ke akun yang sudah dihapus).
wait_tpl() { # wait_tpl TEMPLATE -> 0 bila tercatat sejak skrip mulai
  local _
  for _ in $(seq 1 "$POLL_SECS"); do
    [ "$(psql_core "SELECT count(*) FROM email_log WHERE template = '$1' AND created_at >= '$SINCE'::timestamptz")" -ge 1 ] 2>/dev/null && return 0
    sleep 1
  done
  return 1
}
wait_tpl payment_expired || fail "email payment_expired" "belum tercatat setelah ${POLL_SECS} dtk"

# 7. panitia menerbitkan ulang sertifikat peserta demo (event e2e-* milik BEM) -> certificate_reissued
TOK_P="$(login "$PESERTA_EMAIL" "$DEMO_PASSWORD")"
[ -n "$TOK_P" ] && [ "$TOK_P" != "null" ] || fail "login peserta" "$(problem)"
req GET "$API/me/registrations" "$TOK_P" ""
CERT_ID="$(jb '[.items[]? | select(.certificate != null and .certificate.revoked_at == null and (.event.slug | startswith("e2e-")))][0].certificate.id // empty')"
[ -n "$CERT_ID" ] || fail "cari sertifikat e2e" "belum ada sertifikat di event e2e-* (jalankan vertical-slice.sh dulu)"
req POST "$API/orgs/$ORG_ID/certificates/$CERT_ID/reissue" "$TOK_O" '{"reason_code":"name_correction"}'
[ "$CODE" = "200" ] && pass "terbit ulang sertifikat" "cert=$(mask "$CERT_ID") versi=$(jb '.version')" || fail "terbit ulang sertifikat" "$(problem)"

# 8. akun uji menghapus akunnya -> erased
req POST "$API/me/erase" "$TOK_U" "$(jq -nc --arg p "$U_PASS" '{confirm:"HAPUS",password:$p}')"
case "$CODE" in 200|202|204) pass "hapus akun uji" "HTTP $CODE";; *) fail "hapus akun uji" "$(problem)";; esac

cleanup_event

# 9. email_log memuat tiap templat sejak skrip mulai (pengiriman asinkron lewat outbox -> worker notify)
want="verify account_exists reset payment_expired certificate_reissued erased"
got=""
for _ in $(seq 1 "$POLL_SECS"); do
  got="$(psql_core "SELECT string_agg(DISTINCT template, ' ') FROM email_log WHERE created_at >= '$SINCE'::timestamptz")"
  missing=""
  for t in $want; do [[ " $got " == *" $t "* ]] || missing+=" $t"; done
  [ -z "$missing" ] && break
  sleep 1
done
for t in $want; do
  row="$(psql_core "SELECT status || COALESCE('/' || suppress_reason, '') FROM email_log
    WHERE template = '$t' AND created_at >= '$SINCE'::timestamptz ORDER BY created_at DESC LIMIT 1")"
  [ -n "$row" ] && pass "email_log: $t" "$row" || fail "email_log: $t" "belum tercatat setelah ${POLL_SECS} dtk"
done

echo "Ringkasan: $PASS PASS, $FAIL FAIL"
[ "$FAIL" = 0 ]
