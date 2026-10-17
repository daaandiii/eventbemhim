#!/usr/bin/env bash
# hari-h.sh: jalur cadangan hari-H untuk penanggung jawab teknis (BL-19). Dipakai bila panel
# belum punya tombol unduh/cetak daftar hadir atau pencarian di Check-in manual, atau untuk
# backfill kehadiran dalam jumlah banyak setelah gangguan (docs/ops/hari-h.md bagian 6 dan 8).
#
#   scripts/ops/hari-h.sh ekspor '<URL halaman panel event>' [opsi]
#   scripts/ops/hari-h.sh ekspor --org <ORG_ID> --event <EVENT_ID> [opsi]
#   scripts/ops/hari-h.sh hadir --data <berkas.json> (--no '3,15,27-31' | --kode 'AB12CD34,...')
#                               --alasan '<alasan tanpa data pribadi>' [--dry-run] [--yes] [opsi]
#
# Opsi umum: --url <BASE> (bawaan http://127.0.0.1:3017, yaitu gateway dari server tanpa
# Cloudflare; dari laptop di venue: https://bemhim.dandi.biz.id), --out <folder> (bawaan
# ~/eventbemhim-hari-h), --org <ORG_ID> (hadir: menimpa org yang tersimpan di berkas).
#
# Hanya memakai API publik yang sama dengan panel:
#   POST /api/v1/auth/login                                   (akun panitia anggota org event)
#   GET  /api/v1/orgs/{org}/events/{event}/participants/export?status=confirmed&format=json
#        (diaudit participants.exported; gagal audit = tidak ada data)
#   POST /api/v1/orgs/{org}/events/{event}/attendances/manual (diaudit attendance.manual)
#
# Keamanan: email dan sandi diminta di terminal (atau dua baris stdin bila bukan terminal);
# sandi dan token tidak pernah muncul di argumen proses, log, atau berkas (dialirkan ke curl
# lewat stdin). Berkas ekspor berisi data pribadi: folder 700, berkas 600, hapus paling lambat
# H+7. Nama peserta tidak dicetak ke terminal; keluaran hanya nomor baris dan kode tiket.
#
# Kode keluar: 0 sukses (termasuk peserta yang ternyata sudah tercatat), 1 sebagian/semua gagal
# atau galat API, 2 pemakaian salah atau prasyarat tidak ada, 3 login gagal.
set -euo pipefail
umask 077

BASE_URL="${HARI_H_URL:-http://127.0.0.1:3017}"
OUT_DIR="${HARI_H_OUT:-$HOME/eventbemhim-hari-h}"
UUID_RE='[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}'
TOKEN=""
EMAIL=""
PASS=""
TMP=""

log() { printf '%s\n' "$*" >&2; }
die() { log "GALAT: $1"; exit "${2:-1}"; }
usage() {
  sed -n '2,27p' "$0" | sed 's/^# \{0,1\}//'
}

cleanup() {
  [ -z "$TMP" ] || rm -rf "$TMP"
  TOKEN=""
  PASS=""
}
trap cleanup EXIT
trap 'cleanup; exit 130' INT TERM

need() { command -v "$1" >/dev/null 2>&1 || die "perintah '$1' tidak ditemukan; pasang dulu (mis. sudo apt install $1)" 2; }

# val OPSI NILAI: nilai opsi wajib ada (bukan opsi lain).
val() {
  case "${2-}" in '' | --*) die "opsi $1 butuh nilai" 2 ;; esac
  printf '%s' "$2"
}

is_uuid() { printf '%s' "$1" | grep -Eqx "$UUID_RE"; }

# api METHOD PATH [BERKAS_BODY]: isi respons ke $TMP/resp, kode HTTP ke HTTP_CODE ("000" bila
# server tidak terjangkau). Header Authorization dialirkan lewat stdin (-K -), jadi token tidak
# terlihat di `ps`. Tidak dipanggil di subshell agar login ulang (TOKEN) bertahan.
HTTP_CODE=""
api() {
  local method="$1" path="$2" body="${3-}"
  local args=(-sS -o "$TMP/resp" -w '%{http_code}' -X "$method" --connect-timeout 10 --max-time 60
    -H 'Accept: application/json' -K -)
  if [ -n "$body" ]; then
    args+=(-H 'Content-Type: application/json' --data-binary "@$body")
  fi
  : >"$TMP/resp"
  if ! HTTP_CODE="$(printf 'header = "Authorization: Bearer %s"\n' "$TOKEN" | curl "${args[@]}" "$BASE_URL$path")"; then
    HTTP_CODE="000"
  fi
}

# problem: ringkasan galat problem+json dari $TMP/resp (tanpa isi lain).
problem() {
  local p
  p="$(jq -r '[.code // empty, (.detail // .title // empty)] | join(": ")' "$TMP/resp" 2>/dev/null || true)"
  [ -n "$p" ] || p="respons bukan JSON dari aplikasi (gateway, Cloudflare, atau proxy?)"
  printf '%s' "$p"
}

prompt_credentials() {
  if [ -t 0 ]; then
    printf 'Email akun panitia: ' >&2
    IFS= read -r EMAIL
    printf 'Sandi: ' >&2
    IFS= read -rs PASS
    printf '\n' >&2
  else
    IFS= read -r EMAIL || true
    IFS= read -r PASS || true
  fi
  if [ -z "$EMAIL" ] || [ -z "$PASS" ]; then die "email dan sandi wajib diisi" 2; fi
}

# login: tukar email+sandi dengan access token (15 menit). Body dialirkan lewat stdin.
login() {
  local code
  if ! code="$(jq -nc --arg e "$EMAIL" --arg p "$PASS" '{email: $e, password: $p}' |
    curl -sS -o "$TMP/resp" -w '%{http_code}' -X POST --connect-timeout 10 --max-time 60 \
      -H 'Accept: application/json' -H 'Content-Type: application/json' --data-binary @- \
      "$BASE_URL/api/v1/auth/login")"; then
    die "tidak bisa menghubungi $BASE_URL (server mati atau --url salah)" 1
  fi
  case "$code" in
    200) ;;
    401) die "login ditolak: email atau sandi salah, akun belum terverifikasi, atau akun demo" 3 ;;
    429) die "login dibatasi sementara (terlalu banyak percobaan); tunggu lalu coba lagi" 3 ;;
    *) die "login gagal (HTTP $code): $(problem)" 3 ;;
  esac
  TOKEN="$(jq -r '.access_token // empty' "$TMP/resp")"
  [ -n "$TOKEN" ] || die "respons login tanpa access_token" 3
  : >"$TMP/resp"
}

# api_auth: api() dengan satu kali login ulang bila token kedaluwarsa (401).
api_auth() {
  api "$@"
  if [ "$HTTP_CODE" = "401" ]; then
    log "token kedaluwarsa; masuk ulang"
    login
    api "$@"
  fi
}

# parse_nums '3,15,27-31' -> JSON array angka unik (berurutan). Kosong bila format salah.
parse_nums() {
  local spec="$1" part a b out="" n
  spec="$(printf '%s' "$spec" | tr -d ' ')"
  [ -n "$spec" ] || return 1
  local IFS=','
  for part in $spec; do
    case "$part" in
      '' ) continue ;;
      *[!0-9-]* ) return 1 ;;
      *-*)
        a="${part%%-*}"; b="${part#*-}"
        case "$a$b" in '' | *[!0-9]*) return 1 ;; esac
        case "$a" in '' | *[!0-9]*) return 1 ;; esac
        a=$((10#$a)); b=$((10#$b))
        [ "$a" -ge 1 ] && [ "$b" -ge "$a" ] && [ $((b - a)) -le 5000 ] || return 1
        n="$a"
        while [ "$n" -le "$b" ]; do out="$out$n,"; n=$((n + 1)); done
        ;;
      *)
        part=$((10#$part))
        [ "$part" -ge 1 ] || return 1
        out="$out$part,"
        ;;
    esac
  done
  [ -n "$out" ] || return 1
  printf '[%s]' "${out%,}" | jq -c 'unique'
}

# parse_codes 'ab12-cd34, EF56GH78' -> JSON array kode huruf besar tanpa spasi/tanda hubung.
parse_codes() {
  printf '%s' "$1" | jq -Rc 'split(",") | map(gsub("[\\s-]"; "") | ascii_upcase | select(length > 0)) | unique
    | if length == 0 or any(.[]; test("^[A-Z0-9]{4,16}$") | not) then error("format") else . end' 2>/dev/null
}

# ------------------------------------------------------------------------------- ekspor
cmd_ekspor() {
  local org="" event="" panel="" code stamp json html
  while [ $# -gt 0 ]; do
    case "$1" in
      --org) org="$(val --org "${2-}")"; shift 2 ;;
      --event) event="$(val --event "${2-}")"; shift 2 ;;
      --url) BASE_URL="$(val --url "${2-}")"; shift 2 ;;
      --out) OUT_DIR="$(val --out "${2-}")"; shift 2 ;;
      -h | --help) usage; exit 0 ;;
      -*) die "opsi tidak dikenal: $1" 2 ;;
      *) panel="$1"; shift ;;
    esac
  done
  if [ -n "$panel" ]; then
    local ids
    ids="$(printf '%s' "$panel" | grep -Eo "/panel/$UUID_RE/events/$UUID_RE" | head -n 1 || true)"
    [ -n "$ids" ] || die "alamat panel harus berbentuk .../panel/<ORG_ID>/events/<EVENT_ID>/..." 2
    org="$(printf '%s' "$ids" | cut -d/ -f3)"
    event="$(printf '%s' "$ids" | cut -d/ -f5)"
  fi
  if ! is_uuid "$org" || ! is_uuid "$event"; then
    die "ORG_ID dan EVENT_ID wajib (alamat panel, atau --org dan --event)" 2
  fi
  org="$(printf '%s' "$org" | tr '[:upper:]' '[:lower:]')"
  event="$(printf '%s' "$event" | tr '[:upper:]' '[:lower:]')"

  if [ ! -d "$OUT_DIR" ]; then
    if ! { mkdir -p "$OUT_DIR" && chmod 700 "$OUT_DIR"; }; then die "tidak bisa membuat folder $OUT_DIR" 2; fi
  elif [ -n "$(find "$OUT_DIR" -maxdepth 0 -perm -004 2>/dev/null)" ]; then
    log "PERINGATAN: folder $OUT_DIR bisa dibaca pengguna lain; berkas tetap dibuat 600"
  fi
  prompt_credentials
  login
  api_auth GET "/api/v1/orgs/$org/events/$event/participants/export?status=confirmed&format=json"
  code="$HTTP_CODE"
  case "$code" in
    200) ;;
    404) die "event tidak ditemukan untuk org ini, atau akun bukan anggota org (HTTP 404)" 1 ;;
    403) die "akses ditolak (HTTP 403): $(problem)" 1 ;;
    *) die "ekspor gagal (HTTP $code): $(problem)" 1 ;;
  esac
  jq -e '(.items | type) == "array" and (.event.id | type) == "string"' "$TMP/resp" >/dev/null 2>&1 ||
    die "respons ekspor tidak dikenali (versi server lama tanpa endpoint ekspor?)" 1

  stamp="$(date -u +%Y%m%dT%H%M%SZ)"
  json="$OUT_DIR/daftar-hadir-$event-$stamp.json"
  html="$OUT_DIR/daftar-hadir-$event-$stamp.html"
  jq --arg org "$org" --arg base "$BASE_URL" --arg at "$stamp" \
    '. + {_hari_h: {org_id: $org, base_url: $base, exported_at_utc: $at}}' "$TMP/resp" >"$json"
  : >"$TMP/resp"
  render_html "$json" >"$html"
  chmod 600 "$json" "$html"

  log "Ekspor selesai: $(jq '.items | length' "$json") peserta terkonfirmasi (diaudit participants.exported)."
  log "  data (untuk backfill): $json"
  log "  cetak (A4):            $html"
  log "Buka berkas .html di peramban lalu Cetak. Data pribadi: jangan dibagikan; hapus paling lambat H+7."
  printf 'EKSPOR_JSON=%s\nEKSPOR_HTML=%s\n' "$json" "$html"
}

# render_html BERKAS_JSON: halaman cetak daftar hadir (tanpa skrip, tanpa sumber luar).
render_html() {
  jq -r '
    def wib:
      if . == null or . == "" then ""
      else (try (
        sub("\\.[0-9]+"; "") | sub("Z$"; "+00:00")
        | capture("^(?<d>[0-9T:-]{19})(?<s>[+-])(?<h>[0-9]{2}):(?<m>[0-9]{2})$") as $c
        | (($c.d + "Z") | fromdateiso8601)
          - ((if $c.s == "-" then -1 else 1 end) * (($c.h | tonumber) * 3600 + ($c.m | tonumber) * 60))
          + 25200
        | strftime("%d-%m-%Y %H.%M")
      ) catch .) end;
    def h: tostring | @html;
    .npm_included as $npm
    | "<!doctype html>\n<html lang=\"id\">\n<head>\n<meta charset=\"utf-8\">\n"
      + "<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n"
      + "<title>Daftar Hadir Cadangan</title>\n<style>\n"
      + "@page { size: A4 portrait; margin: 10mm; }\n"
      + "body { font-family: Arial, \"Liberation Sans\", sans-serif; font-size: 10pt; color: #000; background: #fff; margin: 0 auto; max-width: 190mm; }\n"
      + "h1 { font-size: 13pt; margin: 0 0 1mm; }\n"
      + ".rahasia { border: 2px solid #000; padding: 1.5mm 2mm; font-weight: 700; margin: 2mm 0; }\n"
      + ".meta { font-size: 9pt; margin-bottom: 2mm; }\n"
      + "table { width: 100%; border-collapse: collapse; }\n"
      + "thead { display: table-header-group; }\n"
      + "tr { page-break-inside: avoid; }\n"
      + "th, td { border: 1px solid #555; padding: 1.2mm 1.5mm; text-align: left; vertical-align: top; }\n"
      + "th { background: #eee; font-size: 9pt; }\n"
      + "td.no { width: 9mm; text-align: right; }\n"
      + "td.kode { font-family: \"Courier New\", monospace; font-weight: 700; letter-spacing: 0.5px; }\n"
      + "td.isi { width: 14mm; } td.paraf { width: 18mm; }\n"
      + "tr { height: 8mm; }\n"
      + "@media print { th { -webkit-print-color-adjust: exact; print-color-adjust: exact; } }\n"
      + "</style>\n</head>\n<body>\n"
      + "<h1>Daftar Hadir Cadangan: " + (.event.title | h) + "</h1>\n"
      + "<div class=\"meta\">Jadwal: " + (.event.starts_at | wib | h) + " sampai " + (.event.ends_at | wib | h)
      + " WIB. Diekspor: " + (.generated_at | wib | h) + " WIB. Peserta terkonfirmasi: " + (.items | length | h)
      + ". Gerbang: ________ Kepala gerbang: ________</div>\n"
      + "<div class=\"rahasia\">RAHASIA: data pribadi peserta. Jangan difoto, disalin, atau dikirim ke grup chat. "
      + "Kembalikan ke kepala gerbang setelah acara; dimusnahkan paling lambat H+7. "
      + "Centang hanya setelah identitas dicocokkan. Nomor baris dipakai untuk backfill.</div>\n"
      + "<table>\n<thead><tr><th>No</th><th>Nama</th>" + (if $npm then "<th>NPM</th>" else "" end)
      + "<th>Kode tiket</th><th>Sudah hadir saat ekspor</th><th>Centang</th><th>Jam</th><th>Paraf</th></tr></thead>\n<tbody>\n"
      + ([.items[] |
          "<tr><td class=\"no\">" + (.no | h) + "</td><td>" + (.name | h) + "</td>"
          + (if $npm then "<td>" + ((.npm // "") | h) + "</td>" else "" end)
          + "<td class=\"kode\">" + ((.short_code // "-") | h) + "</td>"
          + "<td>" + (if .attended then ("ya, " + (.checked_in_at | wib | h)) else "" end) + "</td>"
          + "<td class=\"isi\"></td><td class=\"isi\"></td><td class=\"paraf\"></td></tr>\n"
        ] | join(""))
      + "</tbody>\n</table>\n</body>\n</html>"
  ' "$1"
}

# -------------------------------------------------------------------------------- hadir
cmd_hadir() {
  local data="" org="" nums="" codes="" reason="" dry=0 yes=0 sel event
  while [ $# -gt 0 ]; do
    case "$1" in
      --data) data="$(val --data "${2-}")"; shift 2 ;;
      --org) org="$(val --org "${2-}")"; shift 2 ;;
      --no) nums="$(val --no "${2-}")"; shift 2 ;;
      --kode) codes="$(val --kode "${2-}")"; shift 2 ;;
      --alasan) reason="$(val --alasan "${2-}")"; shift 2 ;;
      --url) BASE_URL="$(val --url "${2-}")"; shift 2 ;;
      --dry-run) dry=1; shift ;;
      --yes) yes=1; shift ;;
      -h | --help) usage; exit 0 ;;
      *) die "argumen tidak dikenal: $1" 2 ;;
    esac
  done
  if [ -z "$data" ] || [ ! -f "$data" ]; then die "--data <berkas JSON hasil ekspor> wajib" 2; fi
  jq -e '(.items | type) == "array" and (.event.id | type) == "string"' "$data" >/dev/null 2>&1 ||
    die "berkas $data bukan hasil 'hari-h.sh ekspor'" 2
  event="$(jq -r '.event.id' "$data")"
  [ -n "$org" ] || org="$(jq -r '._hari_h.org_id // empty' "$data")"
  is_uuid "$org" || die "ORG_ID tidak ada di berkas; berikan --org <ORG_ID>" 2
  is_uuid "$event" || die "EVENT_ID di berkas tidak valid" 2

  if [ -n "$nums" ] && [ -n "$codes" ]; then die "pilih salah satu: --no atau --kode" 2; fi
  if [ -n "$nums" ]; then
    sel="$(parse_nums "$nums")" || die "format --no salah; contoh: --no '3,15,27-31'" 2
    jq -c --argjson want "$sel" '
      ([.items[].no]) as $have
      | {rows: [.items[] | select(.no as $n | $want | index($n))],
         missing: [$want[] | select(. as $n | $have | index($n) | not) | tostring]}' "$data" >"$TMP/sel"
  elif [ -n "$codes" ]; then
    sel="$(parse_codes "$codes")" || die "format --kode salah; contoh: --kode 'AB12CD34,EF56GH78'" 2
    jq -c --argjson want "$sel" '
      ([.items[] | (.short_code // "") | ascii_upcase]) as $have
      | {rows: [.items[] | select(((.short_code // "") | ascii_upcase) as $c | $c != "" and ($want | index($c)))],
         missing: [$want[] | select(. as $c | $have | index($c) | not)]}' "$data" >"$TMP/sel"
  else
    die "pilih peserta dengan --no '<nomor baris di daftar cetak>' atau --kode '<kode tiket>'" 2
  fi

  if [ "$(jq '.missing | length' "$TMP/sel")" -gt 0 ]; then
    die "tidak ada di berkas: $(jq -r '.missing | join(", ")' "$TMP/sel"). Tidak ada yang dicatat. Pastikan memakai berkas JSON yang sama dengan yang dicetak." 2
  fi

  reason="$(printf '%s' "$reason" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')"
  local rlen
  rlen="$(printf '%s' "$reason" | jq -Rr 'length')"
  if [ "$rlen" -lt 5 ] || [ "$rlen" -gt 200 ]; then
    die "--alasan wajib 5 sampai 200 karakter, tanpa nama, NPM, nomor HP, atau email (contoh: 'Daftar cetak Gerbang A, server mati 08.10 sampai 08.40')" 2
  fi
  if printf '%s' "$reason" | grep -Eq '@|[0-9]{8,}'; then
    die "--alasan tampak memuat email atau nomor (NPM/HP). Alasan masuk audit; tulis tanpa data pribadi." 2
  fi

  local total eligible
  total="$(jq '.rows | length' "$TMP/sel")"
  eligible="$(jq '[.rows[] | select(.status == "confirmed")] | length' "$TMP/sel")"
  log "Event $event, org $org, server $BASE_URL"
  log "Dipilih $total baris; $eligible terkonfirmasi. Alasan: $reason"
  jq -r '.rows[] | "  No \(.no)  kode \(.short_code // "-")  \(if .status != "confirmed" then "DILEWATI (status \(.status))" elif .attended then "sudah hadir saat ekspor (dicek ulang ke server)" else "akan dicatat hadir" end)"' "$TMP/sel" >&2
  if [ "$dry" = 1 ]; then
    log "Mode --dry-run: tidak ada yang dikirim."
    return 0
  fi
  [ "$eligible" -gt 0 ] || die "tidak ada baris terkonfirmasi untuk dicatat" 1
  if [ "$yes" != 1 ]; then
    [ -t 0 ] || die "konfirmasi butuh terminal; tambahkan --yes untuk sesi non-interaktif" 2
    printf 'Catat hadir %s peserta? Ketik "ya": ' "$eligible" >&2
    local ans
    IFS= read -r ans
    [ "$ans" = "ya" ] || die "dibatalkan; tidak ada yang dicatat" 1
  fi

  prompt_credentials
  login
  local created=0 already=0 failed=0 skipped=0 no rid kode status code
  jq -r '.rows[] | [.no, .registration_id, (.short_code // "-"), .status] | @tsv' "$TMP/sel" >"$TMP/rows"
  while IFS=$'\t' read -r no rid kode status; do
    if [ "$status" != "confirmed" ]; then
      skipped=$((skipped + 1))
      continue
    fi
    jq -nc --arg r "$rid" --arg a "$reason" '{registration_id: $r, reason: $a}' >"$TMP/body"
    api_auth POST "/api/v1/orgs/$org/events/$event/attendances/manual" "$TMP/body"
    code="$HTTP_CODE"
    case "$code" in
      201) created=$((created + 1)); log "  No $no ($kode): dicatat hadir" ;;
      200) already=$((already + 1)); log "  No $no ($kode): sudah tercatat" ;;
      409)
        if [ "$(jq -r '.code // empty' "$TMP/resp" 2>/dev/null)" = "ALREADY_ATTENDED" ]; then
          already=$((already + 1)); log "  No $no ($kode): sudah tercatat hadir"
        else
          failed=$((failed + 1)); log "  No $no ($kode): GAGAL (HTTP 409) $(problem)"
        fi
        ;;
      *) failed=$((failed + 1)); log "  No $no ($kode): GAGAL (HTTP $code) $(problem)" ;;
    esac
    sleep "${HARI_H_SLEEP:-0.2}"
  done <"$TMP/rows"
  log "Selesai: $created dicatat, $already sudah tercatat, $skipped dilewati, $failed gagal."
  printf 'HADIR_DICATAT=%s\nHADIR_SUDAH=%s\nHADIR_GAGAL=%s\n' "$created" "$already" "$failed"
  [ "$failed" -eq 0 ]
}

main() {
  need curl
  need jq
  TMP="$(mktemp -d "${TMPDIR:-/tmp}/ebh-harih.XXXXXX")"
  local sub="${1-}"
  [ $# -eq 0 ] || shift
  case "$sub" in
    ekspor) cmd_ekspor "$@" ;;
    hadir) cmd_hadir "$@" ;;
    -h | --help | help | '') usage; [ -n "$sub" ] || exit 2 ;;
    *) log "subperintah tidak dikenal: $sub"; usage; exit 2 ;;
  esac
}

main "$@"
