#!/usr/bin/env bash
# security-scan.sh: pemindaian keamanan terjadwal (BL-73) untuk workflow
# .github/workflows/security.yml; bisa juga dijalankan lokal bila docker, trivy, dan jq ada.
#
#   scripts/ops/security-scan.sh images [--no-build] [--dry-run]
#   scripts/ops/security-scan.sh govuln-report <govulncheck.json> <modul>
#   scripts/ops/security-scan.sh npm-report <folder>...
#
# images: bangun image buatan sendiri seperti compose (api, worker, absensi, web, gateway)
#   dengan tag ebh-scan/<nama>:ci tanpa push, lalu pindai dengan trivy bersama image pihak
#   ketiga yang dipin digest di docker-compose.yml (--no-build + SCAN_IMAGE_PREFIX/TAG untuk
#   memindai image yang sedang berjalan, mis. eventbemhim/*:local). Hanya kerentanan yang
#   SUDAH ada perbaikannya (--ignore-unfixed) yang dihitung. Gerbang:
#     - image sendiri gagal pada HIGH atau CRITICAL (perbaikannya di tangan kita: image dasar
#       baru lewat PR Dependabot, versi Go, atau paket);
#     - image pihak ketiga gagal pada CRITICAL; HIGH hanya peringatan karena perbaikannya
#       menunggu rilis upstream. Temuan pada jalur di SCAN_EXEMPT_TARGETS (default gosu di
#       image postgres) tidak ikut gerbang tetapi tetap dilaporkan sebagai "dikecualikan".
#   Pengecualian per CVE yang disetujui: berkas .trivyignore di akar repo (dibaca trivy dari
#   folder kerja; satu ID per baris, beri komentar alasan dan tanggal tinjau ulang).
# govuln-report: tabel Markdown semua temuan `govulncheck -format json`, termasuk modul yang
#   dibutuhkan tetapi tidak diimpor/terpanggil (informasi; gerbangnya langkah govulncheck biasa).
# npm-report: jumlah kerentanan `npm audit` (lockfile, termasuk devDependencies) per folder
#   (informasi; gerbangnya langkah npm audit biasa).
# Laporan Markdown ke stdout (workflow menambahkannya ke $GITHUB_STEP_SUMMARY); log, rincian,
# dan anotasi GitHub ke stderr.
# Exit: 0 lulus, 1 ada temuan di atas gerbang atau pemindaian gagal, 2 pemakaian salah.
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
OPS_TAG=security-scan
TRIVY="${TRIVY:-trivy}"
NPM="${NPM:-npm}"
SCAN_PREFIX="${SCAN_IMAGE_PREFIX:-ebh-scan}"
SCAN_TAG="${SCAN_IMAGE_TAG:-ci}"
DETAIL_MAX="${SCAN_DETAIL_MAX:-30}"
# Target (jalur berkas di image) yang temuannya tidak ikut gerbang, HANYA untuk image pihak
# ketiga; tetap tampil di ringkasan sebagai "dikecualikan". Default: gosu di image postgres
# resmi, dipakai entrypoint sekali saat start untuk turun hak akses lalu exec postgres (tanpa
# input jaringan), sehingga CVE stdlib Go di dalamnya tidak terjangkau; upstream (tianon/gosu,
# docker-library) memperlakukannya sebagai positif palsu dan baru membangun ulang bila
# govulncheck menemukan jalur yang terpanggil. Tanpa ini pemindaian mingguan selalu merah.
EXEMPT_TARGETS="${SCAN_EXEMPT_TARGETS-usr/local/bin/gosu}"

# Image buatan sendiri: nama, folder konteks build, target (- = stage terakhir). Samakan dengan
# bagian build di docker-compose.yml bila ada service atau Dockerfile baru.
OWN_IMAGES="api backend api
worker backend worker
absensi absensi -
web web -
gateway gateway -"

usage() {
  cat <<'EOF'
Pemakaian:
  scripts/ops/security-scan.sh images [--no-build] [--dry-run]
  scripts/ops/security-scan.sh govuln-report <govulncheck.json> <modul>
  scripts/ops/security-scan.sh npm-report <folder>...

images        bangun image sendiri (tag ebh-scan/<nama>:ci) lalu pindai dengan trivy bersama
              image pihak ketiga dari docker-compose.yml
  --no-build  pakai image <prefix>/<nama>:<tag> yang sudah ada (tanpa build)
  --dry-run   tampilkan daftar image tanpa build/pindai
govuln-report ringkasan Markdown keluaran `govulncheck -format json`
npm-report    ringkasan Markdown `npm audit --package-lock-only --json` per folder

Lingkungan: TRIVY, NPM, DOCKER (perintah), SCAN_IMAGE_PREFIX (default ebh-scan),
SCAN_IMAGE_TAG (default ci), SCAN_DETAIL_MAX (baris rincian per image, default 30),
SCAN_EXEMPT_TARGETS (jalur di image pihak ketiga yang tidak ikut gerbang, dipisah spasi;
default usr/local/bin/gosu; kosongkan untuk mematikan).
Image yang sedang berjalan di server (tanpa build):
  SCAN_IMAGE_PREFIX=eventbemhim SCAN_IMAGE_TAG=local scripts/ops/security-scan.sh images --no-build
EOF
}

# shellcheck disable=SC2086 # $TRIVY/$NPM bisa berisi perintah + argumen, seperti $DOCKER di lib.sh
ops_trivy() { $TRIVY "$@"; }
# shellcheck disable=SC2086
ops_npm() { $NPM "$@"; }

need() { # PERINTAH NAMA
  if ! command -v "${1%% *}" >/dev/null 2>&1; then
    ops_err "$2 tidak tersedia"
    exit 2
  fi
}

# gh_annotate LEVEL JUDUL PESAN: anotasi di halaman run GitHub Actions (di luar Actions diam).
gh_annotate() {
  [ "${GITHUB_ACTIONS:-}" = true ] || return 0
  printf '::%s title=%s::%s\n' "$1" "$2" "$3" >&2
}

md_cell() { printf '%s' "$1" | tr '|\n' '/ '; }

# ---------------------------------------------------------------- images
# third_party_images: image pihak ketiga yang dipin digest di docker-compose.yml (unik).
third_party_images() {
  sed -n 's/^[[:space:]]*image:[[:space:]]*//p' "$REPO_DIR/docker-compose.yml" |
    sed -e 's/[[:space:]]*#.*$//' -e 's/^["'\'']//' -e 's/["'\'']$//' |
    { grep -E '@sha256:[0-9a-f]{64}$' || true; } |
    { grep -v '^eventbemhim/' || true; } |
    sort -u
}

IMG_ROWS=""
DETAIL_ROWS=""
FAILED=0

add_row() { # LABEL JENIS CRIT HIGH HASIL
  IMG_ROWS="$IMG_ROWS| $(md_cell "$1") | $2 | $3 | $4 | $5 |
"
}

# scan_one REF LABEL JENIS: pindai satu image, nilai terhadap gerbang sesuai jenisnya.
scan_one() {
  local ref="$1" label="$2" kind="$3" json counts crit high exempt result ex=""
  json="$WORK/$(printf '%s' "$label" | tr -c 'A-Za-z0-9._-' '_').json"
  [ "$kind" = sendiri ] || ex="$EXEMPT_TARGETS"
  ops_log "trivy $label ($ref)"
  if ! ops_trivy image --quiet --scanners vuln --pkg-types os,library --ignore-unfixed \
    --severity HIGH,CRITICAL --timeout 15m --format json --output "$json" "$ref" </dev/null >&2; then
    ops_err "trivy gagal memindai $label"
    gh_annotate error "trivy $label" "pemindaian gagal (lihat log)"
    add_row "$label" "$kind" - - "**GAGAL** (pemindaian gagal)"
    FAILED=1
    return 0
  fi
  # Hitung pasangan unik (ID, paket): CVE yang sama di beberapa biner cukup dihitung sekali.
  # Temuan pada target yang dikecualikan (image pihak ketiga saja) dihitung terpisah.
  if ! counts="$(jq -r --arg ex "$ex" '($ex | split(" ") | map(select(length > 0))) as $exl
      | [.Results[]? as $r | $r.Vulnerabilities[]?
          | {i: .VulnerabilityID, p: .PkgName, s: .Severity, x: any($exl[]; . == $r.Target)}] | unique
      | "\(map(select((.x | not) and .s == "CRITICAL")) | length) \(map(select((.x | not) and .s == "HIGH")) | length) \(map(select(.x)) | length)"' \
      "$json" 2>/dev/null)" || [ -z "$counts" ]; then
    ops_err "laporan trivy $label tidak terbaca"
    add_row "$label" "$kind" - - "**GAGAL** (laporan tidak terbaca)"
    FAILED=1
    return 0
  fi
  read -r crit high exempt <<EOF
$counts
EOF
  if ! ops_is_uint "$crit" || ! ops_is_uint "$high" || ! ops_is_uint "$exempt"; then
    ops_err "jumlah temuan trivy $label tidak terduga: $counts"
    add_row "$label" "$kind" - - "**GAGAL** (laporan tidak terduga)"
    FAILED=1
    return 0
  fi
  if [ "$kind" = sendiri ] && [ $((crit + high)) -gt 0 ]; then
    result="**GAGAL**"
    FAILED=1
    gh_annotate error "trivy $label" "$crit CRITICAL, $high HIGH (sudah ada perbaikannya)"
  elif [ "$crit" -gt 0 ]; then
    result="**GAGAL**"
    FAILED=1
    gh_annotate error "trivy $label" "$crit CRITICAL (sudah ada perbaikannya)"
  elif [ "$high" -gt 0 ]; then
    result="peringatan"
    gh_annotate warning "trivy $label" "$high HIGH pada image pihak ketiga (menunggu upstream)"
  else
    result="lulus"
  fi
  [ "$exempt" = 0 ] || result="$result ($exempt dikecualikan)"
  ops_log "trivy $label: CRITICAL=$crit HIGH=$high dikecualikan=$exempt -> ${result//\*/}"
  add_row "$label" "$kind" "$crit" "$high" "$result"
  if [ $((crit + high + exempt)) -gt 0 ]; then
    jq -r --arg ex "$ex" '($ex | split(" ") | map(select(length > 0))) as $exl
      | [.Results[]? as $r | $r.Vulnerabilities[]? | any($exl[]; . == $r.Target) as $x
          | [$x, .Severity, .VulnerabilityID, .PkgName, .InstalledVersion, (.FixedVersion // "-"),
             ($r.Target + (if $x then " (dikecualikan)" else "" end))]]
      | unique | sort_by([.[0], (.[1] != "CRITICAL"), .[2]]) | .[] | .[1:]
      | map(tostring | gsub("\\|"; "/") | gsub("\n"; " ")) | join(" | ")' \
      "$json" >"$json.rows" 2>/dev/null || : >"$json.rows"
    # Label bisa memuat "/" (mis. org/image), jadi awk -v, bukan sed.
    awk -v l="$label" '{ gsub(/ [|] /, "  "); print "  " l "  " $0 }' "$json.rows" >&2
    DETAIL_ROWS="$DETAIL_ROWS$(head -n "$DETAIL_MAX" "$json.rows" | awk -v l="$(md_cell "$label")" '{ print "| " l " | " $0 " |" }')
"
  fi
}

cmd_images() {
  local build=1 dry=0 name ctx target ref label third version
  while [ $# -gt 0 ]; do
    case "$1" in
      --no-build) build=0 ;;
      --dry-run) dry=1 ;;
      -h | --help) usage; exit 0 ;;
      *) usage >&2; exit 2 ;;
    esac
    shift
  done
  [ -f "$REPO_DIR/docker-compose.yml" ] || { ops_err "$REPO_DIR/docker-compose.yml tidak ada"; exit 2; }
  third="$(third_party_images)"
  if [ -z "$third" ]; then
    # Gagal-tertutup: format compose berubah tidak boleh membuat pemindaian diam-diam kosong.
    ops_err "tidak ada image pihak ketiga ber-digest di docker-compose.yml (format berubah?)"
    exit 1
  fi
  if [ "$dry" = 1 ]; then
    echo "Image sendiri (build$([ "$build" = 1 ] || echo ' dilewati'), gerbang HIGH+CRITICAL):"
    while read -r name ctx target; do
      [ -n "$name" ] || continue
      echo "  $SCAN_PREFIX/$name:$SCAN_TAG  <- $ctx$([ "$target" = - ] || echo " (target $target)")"
    done <<EOF
$OWN_IMAGES
EOF
    echo "Image pihak ketiga dari docker-compose.yml (gerbang CRITICAL, HIGH = peringatan):"
    printf '%s\n' "$third" | sed 's/^/  /'
    echo "Target dikecualikan dari gerbang (pihak ketiga): ${EXEMPT_TARGETS:-tidak ada}"
    echo "(dry-run: tidak ada build/pindai)"
    return 0
  fi
  need jq jq
  need "$TRIVY" "trivy"
  [ "$build" = 0 ] || need "$DOCKER" "docker"
  WORK="$(mktemp -d "${TMPDIR:-/tmp}/ebh-scan.XXXXXX")"
  trap 'rm -rf "$WORK"' EXIT
  version="$(ops_trivy --version 2>/dev/null </dev/null)" || version=""
  version="$(printf '%s\n' "$version" | sed -n 's/^Version:[[:space:]]*//p')"
  version="${version%%$'\n'*}"

  # stdin perintah di dalam loop diarahkan ke /dev/null agar tidak memakan sisa here-doc.
  while read -r name ctx target; do
    [ -n "$name" ] || continue
    ref="$SCAN_PREFIX/$name:$SCAN_TAG"
    label="$name"
    if [ "$build" = 1 ]; then
      ops_log "build $ref dari $ctx$([ "$target" = - ] || echo " (target $target)")"
      if [ "$target" = - ]; then
        ops_docker build -t "$ref" "$REPO_DIR/$ctx" </dev/null >&2 || { build_failed "$label"; continue; }
      else
        ops_docker build --target "$target" -t "$ref" "$REPO_DIR/$ctx" </dev/null >&2 || { build_failed "$label"; continue; }
      fi
    fi
    scan_one "$ref" "$label" sendiri
  done <<EOF
$OWN_IMAGES
EOF
  while read -r ref; do
    [ -n "$ref" ] || continue
    label="${ref%%@*}"
    scan_one "$ref" "$label" "pihak ketiga"
  done <<EOF
$third
EOF

  echo "### Pemindaian image (trivy${version:+ $version})"
  echo
  echo "Hanya kerentanan yang sudah ada perbaikannya. Gerbang: image sendiri HIGH dan CRITICAL;"
  echo "image pihak ketiga CRITICAL (HIGH = peringatan). Pengecualian per CVE: \`.trivyignore\`."
  if [ -n "$EXEMPT_TARGETS" ]; then
    echo "Target pada image pihak ketiga yang tidak ikut gerbang (tetap dicantumkan): \`$EXEMPT_TARGETS\`."
  fi
  echo
  echo "| Image | Jenis | CRITICAL | HIGH | Hasil |"
  echo "|---|---|---:|---:|---|"
  printf '%s' "$IMG_ROWS"
  if [ -n "$DETAIL_ROWS" ]; then
    echo
    echo "<details><summary>Rincian temuan (maks. $DETAIL_MAX baris per image)</summary>"
    echo
    echo "| Image | Severity | ID | Paket | Terpasang | Perbaikan | Target |"
    echo "|---|---|---|---|---|---|---|"
    printf '%s' "$DETAIL_ROWS"
    echo
    echo "</details>"
  fi
  echo
  if [ "$FAILED" = 1 ]; then
    echo "Hasil: **GAGAL**. Langkah tindak lanjut: docs/ops/ci.md bagian Pemindaian mingguan."
    return 1
  fi
  echo "Hasil: lulus."
  return 0
}

build_failed() { # LABEL
  ops_err "build image $1 gagal"
  gh_annotate error "build $1" "docker build gagal (lihat log)"
  add_row "$1" sendiri - - "**GAGAL** (build gagal)"
  FAILED=1
}

# ---------------------------------------------------------------- govulncheck
cmd_govuln_report() {
  local file="${1-}" mod="${2-}" out
  if [ $# -ne 2 ] || [ -z "$file" ] || [ -z "$mod" ]; then usage >&2; exit 2; fi
  need jq jq
  [ -s "$file" ] || { ops_err "keluaran govulncheck kosong atau tidak ada: $file"; exit 1; }
  # Tingkat temuan: 3 = fungsi rentan terpanggil, 2 = paket rentan diimpor, 1 = hanya modul.
  if ! out="$(jq -rs --arg mod "$mod" '
      (map(select(.osv != null) | {key: .osv.id, value: .osv}) | from_entries) as $osv
      | [.[] | select(.finding != null) | .finding] as $f
      | ($f | group_by(.osv) | map({
          id: .[0].osv,
          lvl: (if any(.[]; (((.trace // [])[0].function // "") | length) > 0) then 3
                elif any(.[]; (((.trace // [])[0].package // "") | length) > 0) then 2
                else 1 end),
          mod: ((.[0].trace // [])[0].module // "-"),
          ver: ((.[0].trace // [])[0].version // "-"),
          fix: ((map(.fixed_version // empty) | first) // "belum ada"),
          sum: (($osv[.[0].osv].summary // "") | gsub("\\|"; "/") | gsub("\n"; " "))
        }) | sort_by([(0 - .lvl), .id])) as $rows
      | "#### govulncheck: \($mod)", "",
        (if ($rows | length) == 0 then "Tidak ada temuan, termasuk tingkat modul."
         else
           "| ID | Tingkat | Modul | Versi | Perbaikan | Ringkasan |",
           "|---|---|---|---|---|---|",
           ($rows[] | "| [\(.id)](https://pkg.go.dev/vuln/\(.id)) | \(["-", "hanya modul (tidak diimpor)", "diimpor, tidak terpanggil", "**TERPANGGIL**"][.lvl]) | \(.mod) | \(.ver) | \(.fix) | \(.sum) |"),
           "",
           "Terpanggil: \([$rows[] | select(.lvl == 3)] | length); diimpor tanpa terpanggil: \([$rows[] | select(.lvl == 2)] | length); hanya modul: \([$rows[] | select(.lvl == 1)] | length)."
         end), ""
    ' "$file" 2>/dev/null)"; then
    ops_err "keluaran govulncheck JSON tidak terbaca: $file"
    exit 1
  fi
  printf '%s\n' "$out"
}

# ---------------------------------------------------------------- npm audit
cmd_npm_report() {
  local d out line
  if [ $# -lt 1 ]; then usage >&2; exit 2; fi
  need jq jq
  echo "#### npm audit (lockfile, termasuk devDependencies)"
  echo
  echo "| Folder | critical | high | moderate | low | Total |"
  echo "|---|---:|---:|---:|---:|---:|"
  for d in "$@"; do
    if [ ! -f "$REPO_DIR/$d/package-lock.json" ]; then
      echo "| $(md_cell "$d") | - | - | - | - | tidak ada package-lock.json |"
      continue
    fi
    # npm audit keluar non-nol bila ada kerentanan; jumlahnya tetap dibaca dari JSON.
    out="$(cd "$REPO_DIR/$d" && ops_npm audit --package-lock-only --json 2>/dev/null)" || true
    line="$(printf '%s' "$out" | jq -r --arg d "$(md_cell "$d")" '.metadata.vulnerabilities as $v
      | if ($v | type) != "object" then error("tanpa metadata")
        else "| \($d) | \($v.critical // 0) | \($v.high // 0) | \($v.moderate // 0) | \($v.low // 0) | \($v.total // 0) |" end' 2>/dev/null)" || line=""
    if [ -z "$line" ]; then
      echo "| $(md_cell "$d") | - | - | - | - | gagal dijalankan |"
      ops_warn "npm audit gagal dijalankan untuk $d"
      gh_annotate warning "npm audit $d" "npm audit gagal dijalankan (lihat log)"
    else
      echo "$line"
    fi
  done
  echo
}

main() {
  local cmd="${1-}"
  [ $# -eq 0 ] || shift
  case "$cmd" in
    # trivy membaca .trivyignore dari folder kerja, jadi images jalan dari akar repo.
    images) cd "$REPO_DIR" && cmd_images "$@" ;;
    govuln-report) cmd_govuln_report "$@" ;;
    npm-report) cmd_npm_report "$@" ;;
    -h | --help) usage ;;
    *) usage >&2; exit 2 ;;
  esac
}

main "$@"
