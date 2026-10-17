#!/usr/bin/env bash
# hari-h.sh (uji): menguji scripts/ops/hari-h.sh TANPA server. `curl` diganti tiruan di PATH
# yang meniru API login, ekspor peserta, dan check-in manual. Tidak menyentuh jaringan atau
# berkas di luar folder sementara. Dipanggil juga dari run.sh.
#   bash scripts/ops/tests/hari-h.sh
# Exit 0 bila semua lulus.
set -uo pipefail

OPS="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
T="$(mktemp -d "${TMPDIR:-/tmp}/ebh-harih-test.XXXXXX")"
T="$(cd "$T" && pwd -P)"
trap 'rm -rf "$T"' EXIT
PASS=0
FAILN=0
ok() { PASS=$((PASS + 1)); printf 'ok    %s\n' "$1"; }
bad() { FAILN=$((FAILN + 1)); printf 'GAGAL %s\n' "$1"; [ -z "${2-}" ] || printf '      %s\n' "$2"; }
check() {
  local name="$1"
  shift
  if "$@"; then ok "$name"; else bad "$name" "kondisi: $*"; fi
}
RC=0
# run PREFIX STDIN CMD...: stdin dari string (dua baris kredensial), keluaran ke PREFIX.out/.err.
run() {
  local p="$1" in="$2"
  shift 2
  printf '%b' "$in" | "$@" >"$p.out" 2>"$p.err"
  RC=$?
}

ORG="11111111-1111-4111-8111-111111111111"
EVT="22222222-2222-4222-8222-222222222222"
mkdir -p "$T/bin" "$T/shim"
export SHIM_DIR="$T/shim"

cat >"$SHIM_DIR/export.json" <<JSON
{"event":{"id":"$EVT","title":"Seminar <Uji> & Co","starts_at":"2026-10-20T01:00:00Z","ends_at":"2026-10-20T04:30:00.123Z","requires_npm":true},
 "npm_included":true,"generated_at":"2026-10-20T00:00:00+07:00",
 "items":[
  {"no":1,"registration_id":"r-ok","name":"Ani <script>x</script>","npm":"2210631170001","status":"confirmed","short_code":"AB12CD34","is_free":true,"payment_method":null,"registered_at":"2026-10-01T00:00:00Z","attended":false,"checked_in_at":null,"entry_method":null,"certificate_serial":null,"certificate_revoked":false},
  {"no":2,"registration_id":"r-already","name":"Budi","npm":null,"status":"confirmed","short_code":"EF56GH78","is_free":true,"payment_method":null,"registered_at":"2026-10-01T00:00:00Z","attended":true,"checked_in_at":"2026-10-20T00:15:00Z","entry_method":"qr","certificate_serial":null,"certificate_revoked":false},
  {"no":3,"registration_id":"r-pending","name":"Citra","npm":null,"status":"pending_payment","short_code":null,"is_free":false,"payment_method":null,"registered_at":"2026-10-01T00:00:00Z","attended":false,"checked_in_at":null,"entry_method":null,"certificate_serial":null,"certificate_revoked":false},
  {"no":4,"registration_id":"r-fail","name":"Dodi","npm":null,"status":"confirmed","short_code":"JK90MN12","is_free":true,"payment_method":null,"registered_at":"2026-10-01T00:00:00Z","attended":false,"checked_in_at":null,"entry_method":null,"certificate_serial":null,"certificate_revoked":false}
 ]}
JSON

cat >"$T/bin/curl" <<'SHIM'
#!/usr/bin/env bash
# Tiruan curl untuk uji hari-h.sh. Mencatat argumen (untuk memastikan rahasia tidak di argv).
set -u
S="$SHIM_DIR"
printf '%s\n' "curl $*" >>"$S/calls"
out="" method="GET" data="" cfg=0 url=""
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out="$2"; shift 2 ;;
    -w | -H | --connect-timeout | --max-time) shift 2 ;;
    -X) method="$2"; shift 2 ;;
    -K) cfg=1; shift 2 ;;
    --data-binary) data="$2"; shift 2 ;;
    -sS) shift ;;
    *) url="$1"; shift ;;
  esac
done
stdin=""
if [ "$cfg" = 1 ] || [ "$data" = "@-" ]; then stdin="$(cat)"; fi
body=""
case "$data" in
  @-) body="$stdin" ;;
  @*) body="$(cat "${data#@}")" ;;
esac
tok="$(printf '%s' "$stdin" | sed -n 's/^header = "Authorization: Bearer \(.*\)"$/\1/p')"
reply() { printf '%s' "$2" >"$out"; printf '%s' "$1"; }
path="${url#*://*/}"
path="/${path}"
case "$method $path" in
  "POST /api/v1/auth/login")
    n=$(($(cat "$S/logins" 2>/dev/null || echo 0) + 1)); echo "$n" >"$S/logins"
    if [ "$(printf '%s' "$body" | jq -r .password)" = "sandi-rahasia-123" ]; then
      reply 200 "{\"access_token\":\"tokenrahasia$n\",\"token_type\":\"Bearer\",\"expires_in\":900,\"user\":{}}"
    else
      reply 401 '{"code":"UNAUTHENTICATED","detail":"Email atau sandi salah."}'
    fi ;;
  "GET /api/v1/orgs/"*"/participants/export"*)
    printf '%s\n' "$path" >>"$S/exports"
    case "$tok" in tokenrahasia*) reply 200 "$(cat "$S/export.json")" ;; *) reply 401 '{}' ;; esac ;;
  "POST /api/v1/orgs/"*"/attendances/manual")
    printf '%s\n' "$body" >>"$S/manual"
    if [ -f "$S/expire_once" ]; then rm -f "$S/expire_once"; reply 401 '{"code":"UNAUTHENTICATED"}'; exit 0; fi
    case "$tok" in tokenrahasia*) ;; *) reply 401 '{}'; exit 0 ;; esac
    case "$(printf '%s' "$body" | jq -r .registration_id)" in
      r-ok) reply 201 '{"attendance_id":"a1","ticket_id":"t1"}' ;;
      r-already) reply 409 '{"code":"ALREADY_ATTENDED","detail":"Peserta ini sudah tercatat hadir."}' ;;
      r-fail) reply 500 '<html>Bad Gateway</html>' ;;
      *) reply 404 '{"code":"NOT_FOUND"}' ;;
    esac ;;
  *) reply 404 '{}' ;;
esac
SHIM
chmod +x "$T/bin/curl"
export PATH="$T/bin:$PATH"
export HARI_H_SLEEP=0
export HOME="$T/home"
mkdir -p "$HOME"
H="$OPS/hari-h.sh"
CRED='panitia@example.com\nsandi-rahasia-123\n'
reset_shim() { rm -f "$SHIM_DIR/calls" "$SHIM_DIR/logins" "$SHIM_DIR/manual" "$SHIM_DIR/exports" "$SHIM_DIR/expire_once"; }

# ------------------------------------------------------------------ dasar
run "$T/h0" '' bash "$H" --help
check "--help exit 0 dan memuat subperintah" bash -c "[ $RC = 0 ] && grep -q 'ekspor' '$T/h0.out' && grep -q 'hadir' '$T/h0.out'"
run "$T/h1" '' bash "$H" entah
check "subperintah tak dikenal -> exit 2" [ "$RC" = 2 ]

# ------------------------------------------------------------------ ekspor
reset_shim
run "$T/e1" "$CRED" bash "$H" ekspor "https://bemhim.dandi.biz.id/panel/$ORG/events/$EVT/kehadiran" --out "$T/out"
JSON_F="$(sed -n 's/^EKSPOR_JSON=//p' "$T/e1.out")"
HTML_F="$(sed -n 's/^EKSPOR_HTML=//p' "$T/e1.out")"
check "ekspor: sukses, berkas JSON dan HTML dibuat" bash -c "[ $RC = 0 ] && [ -s '$JSON_F' ] && [ -s '$HTML_F' ]"
check "ekspor: memakai status=confirmed&format=json untuk org/event dari alamat panel" \
  grep -q "^/api/v1/orgs/$ORG/events/$EVT/participants/export?status=confirmed&format=json$" "$SHIM_DIR/exports"
check "ekspor: org disimpan di berkas untuk backfill" bash -c "[ \"\$(jq -r ._hari_h.org_id '$JSON_F')\" = '$ORG' ]"
# GNU stat dulu (di Linux `stat -f` berarti status filesystem), lalu BSD/macOS.
perm() { stat -c '%a' "$1" 2>/dev/null || stat -f '%Lp' "$1"; }
check "ekspor: izin berkas 600 dan folder 700" bash -c "[ '$(perm "$JSON_F")' = 600 ] && [ '$(perm "$HTML_F")' = 600 ] && [ '$(perm "$T/out")' = 700 ]"
check "ekspor: HTML di-escape (nama dan judul)" bash -c "grep -q 'Ani &lt;script&gt;x&lt;/script&gt;' '$HTML_F' && grep -q 'Seminar &lt;Uji&gt; &amp; Co' '$HTML_F' && ! grep -q '<script>' '$HTML_F'"
check "ekspor: waktu dalam WIB (UTC+7, pecahan detik dan offset)" bash -c "grep -q '20-10-2026 08.00 sampai 20-10-2026 11.30 WIB' '$HTML_F' && grep -q 'Diekspor: 20-10-2026 00.00 WIB' '$HTML_F' && grep -q 'ya, 20-10-2026 07.15' '$HTML_F'"
check "ekspor: kolom NPM, kode tiket, centang, jam, paraf" bash -c "grep -q '<th>NPM</th>' '$HTML_F' && grep -q '2210631170001' '$HTML_F' && grep -q '>AB12CD34<' '$HTML_F' && grep -q '<th>Paraf</th>' '$HTML_F' && grep -q 'RAHASIA' '$HTML_F'"
check "ekspor: nama peserta tidak dicetak ke terminal" bash -c "! grep -q 'Ani' '$T/e1.out' '$T/e1.err'"
check "ekspor: sandi dan token tidak pernah di argumen curl" bash -c "! grep -q 'sandi-rahasia-123' '$SHIM_DIR/calls' && ! grep -q 'tokenrahasia' '$SHIM_DIR/calls'"

reset_shim
run "$T/e2" "$CRED" bash "$H" ekspor "https://bemhim.dandi.biz.id/panel/bukan-uuid/events/x" --out "$T/out"
check "ekspor: alamat panel salah -> exit 2 tanpa login" bash -c "[ $RC = 2 ] && [ ! -f '$SHIM_DIR/logins' ]"
run "$T/e3" 'panitia@example.com\nsalah\n' bash "$H" ekspor --org "$ORG" --event "$EVT" --out "$T/out"
check "ekspor: sandi salah -> exit 3" bash -c "[ $RC = 3 ] && grep -q 'login ditolak' '$T/e3.err'"
run "$T/e4" "$CRED" bash "$H" ekspor --org "$ORG" --out "$T/out"
check "ekspor: tanpa --event -> exit 2" [ "$RC" = 2 ]
run "$T/e5" "$CRED" bash "$H" ekspor --org
check "ekspor: opsi tanpa nilai -> exit 2" bash -c "[ $RC = 2 ] && grep -q 'butuh nilai' '$T/e5.err'"

# ------------------------------------------------------------------ hadir
A='Daftar cetak Gerbang A, server mati 08.10 sampai 08.40'
reset_shim
run "$T/d1" '' bash "$H" hadir --data "$JSON_F" --no '1-3' --alasan "$A" --dry-run
check "hadir --dry-run: exit 0, tanpa login dan tanpa POST" bash -c "[ $RC = 0 ] && [ ! -f '$SHIM_DIR/logins' ] && [ ! -f '$SHIM_DIR/manual' ] && grep -q 'DILEWATI (status pending_payment)' '$T/d1.err'"
run "$T/d2" '' bash "$H" hadir --data "$JSON_F" --no '1,9' --alasan "$A" --dry-run
check "hadir: nomor yang tidak ada -> exit 2, tidak ada yang dicatat" bash -c "[ $RC = 2 ] && grep -q 'tidak ada di berkas: 9' '$T/d2.err' && [ ! -f '$SHIM_DIR/manual' ]"
run "$T/d3" '' bash "$H" hadir --data "$JSON_F" --no '1' --alasan 'Lupa HP ani@example.com' --dry-run
check "hadir: alasan berisi email ditolak" bash -c "[ $RC = 2 ] && grep -q 'data pribadi' '$T/d3.err'"
run "$T/d4" '' bash "$H" hadir --data "$JSON_F" --no '1' --alasan 'NPM 2210631170001' --dry-run
check "hadir: alasan berisi NPM ditolak" [ "$RC" = 2 ]
run "$T/d5" '' bash "$H" hadir --data "$JSON_F" --no '1' --alasan 'abc' --dry-run
check "hadir: alasan < 5 karakter ditolak" [ "$RC" = 2 ]
run "$T/d6" '' bash "$H" hadir --data "$JSON_F" --no '1' --kode 'AB12CD34' --alasan "$A" --dry-run
check "hadir: --no dan --kode bersamaan ditolak" [ "$RC" = 2 ]
run "$T/d7" '' bash "$H" hadir --data "$JSON_F" --no '3-1' --alasan "$A" --dry-run
check "hadir: rentang terbalik ditolak" bash -c "[ $RC = 2 ] && grep -q 'format --no salah' '$T/d7.err'"
run "$T/d8" '' bash "$H" hadir --data "$JSON_F" --kode 'ab12-cd34, ef56gh78' --alasan "$A" --dry-run
check "hadir --kode: huruf kecil dan tanda hubung dinormalkan" bash -c "[ $RC = 0 ] && grep -q 'No 1  kode AB12CD34' '$T/d8.err' && grep -q 'No 2  kode EF56GH78' '$T/d8.err'"
run "$T/d9" '' bash "$H" hadir --data "$JSON_F" --no '01,2' --alasan "$A"
check "hadir tanpa --yes dan tanpa terminal -> exit 2 sebelum login" bash -c "[ $RC = 2 ] && grep -q 'konfirmasi butuh terminal' '$T/d9.err' && [ ! -f '$SHIM_DIR/logins' ]"

reset_shim
run "$T/r1" "$CRED" bash "$H" hadir --data "$JSON_F" --no '1-3' --alasan "$A" --yes
check "hadir: 1 dicatat, 1 sudah tercatat (409), 1 dilewati -> exit 0" bash -c "[ $RC = 0 ] && grep -q '^HADIR_DICATAT=1$' '$T/r1.out' && grep -q '^HADIR_SUDAH=1$' '$T/r1.out' && grep -q '^HADIR_GAGAL=0$' '$T/r1.out'"
check "hadir: hanya baris terkonfirmasi yang dikirim, body hanya registration_id + reason" bash -c "[ \"\$(wc -l <'$SHIM_DIR/manual' | tr -d ' ')\" = 2 ] && [ \"\$(head -n1 '$SHIM_DIR/manual' | jq -c 'keys')\" = '[\"reason\",\"registration_id\"]' ] && head -n1 '$SHIM_DIR/manual' | jq -e '.reason == \"$A\"' >/dev/null && ! grep -q r-pending '$SHIM_DIR/manual'"
check "hadir: sandi dan token tidak di argumen curl" bash -c "! grep -q 'sandi-rahasia-123' '$SHIM_DIR/calls' && ! grep -q 'tokenrahasia' '$SHIM_DIR/calls'"
check "hadir: nama peserta tidak dicetak ke terminal" bash -c "! grep -Eq 'Ani|Budi|Citra' '$T/r1.out' '$T/r1.err'"

reset_shim
run "$T/r2" "$CRED" bash "$H" hadir --data "$JSON_F" --no '1,4' --alasan "$A" --yes
check "hadir: galat server pada satu baris -> exit 1, baris lain tetap dicatat" bash -c "[ $RC = 1 ] && grep -q '^HADIR_DICATAT=1$' '$T/r2.out' && grep -q '^HADIR_GAGAL=1$' '$T/r2.out' && grep -q 'bukan JSON dari aplikasi' '$T/r2.err'"

reset_shim
touch "$SHIM_DIR/expire_once"
run "$T/r3" "$CRED" bash "$H" hadir --data "$JSON_F" --no '1' --alasan "$A" --yes
check "hadir: token kedaluwarsa (401) -> login ulang sekali lalu dicatat" bash -c "[ $RC = 0 ] && [ \"\$(cat '$SHIM_DIR/logins')\" = 2 ] && grep -q '^HADIR_DICATAT=1$' '$T/r3.out'"

reset_shim
run "$T/r4" "$CRED" bash "$H" hadir --data "$JSON_F" --no '1' --org 'bukan-uuid' --alasan "$A" --yes
check "hadir: --org tidak valid -> exit 2" [ "$RC" = 2 ]

echo
echo "hari-h.sh: lulus $PASS, gagal $FAILN"
[ "$FAILN" -eq 0 ]
