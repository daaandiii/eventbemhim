#!/usr/bin/env bash
# pagar.sh: pagar bersama stack demo terpisah (BL-38). Di-source oleh deploy/demo/stack.sh dan
# scripts/loadtest/run.sh, bukan dijalankan langsung. Memakai pagar instans demo jalur A
# (demo_guard di scripts/demo/lib.sh: DEMO_MODE=true dan host demo terverifikasi), lalu menambah
# pagar host bersama: project compose, checkout produksi, port, subnet, dan URL publik.
#
# Prinsip: tidak pernah mencetak isi .env atau nilai rahasia (yang dicetak hanya nama project,
# port, subnet, dan host URL); perintah docker/compose lewat $DOCKER/$COMPOSE agar bisa diuji
# dengan tiruan (deploy/tests/demo-stack.test.sh). Kompatibel bash 3.2 (macOS) dan bash 5.

# shellcheck source=../../scripts/demo/lib.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../scripts/demo" && pwd)/lib.sh"

DOCKER="${DOCKER:-docker}"
# Nama project stack demo di host bersama dan project produksi yang dilindungi.
DEMO_PROJECT="eventbemhim-demo"
PROD_PROJECT="eventbemhim"
# Nilai bawaan produksi (docker-compose.yml) yang tidak boleh dipakai ulang stack demo.
PROD_DEFAULT_PORT="3017"
PROD_DEFAULT_EDGE="172.30.17.0/24"
PROD_DEFAULT_UPSTREAM="172.30.18.0/24"
DEMO_OVERLAY="deploy/demo/compose.demo.yml"

PG_FAILS=0
pg_ok() { printf 'OK         %s\n' "$*"; }
pg_warn() { printf 'PERINGATAN %s\n' "$*"; }
pg_fail() {
  printf 'GAGAL      %s\n' "$*"
  PG_FAILS=$((PG_FAILS + 1))
}

# $COMPOSE/$DOCKER sengaja tidak dikutip: nilainya bisa dua kata ("docker compose").
# shellcheck disable=SC2086
pg_dc() { (cd "$DEMO_ROOT" && $COMPOSE "$@"); }
# shellcheck disable=SC2086
pg_dk() { $DOCKER "$@"; }

# pg_env_values KEY: nilai unik KEY di .env repo (tanpa kutip dan spasi), satu per baris.
pg_env_values() {
  env_all "$1" | tr -d '\r' | sed -e 's/[[:space:]]//g' -e '/^$/d' | sort -u
}

# pg_cfg KEY: nilai efektif seperti compose (lingkungan shell menang atas .env). Kunci yang
# muncul lebih dari sekali di .env dengan nilai berbeda menghasilkan penanda "<ganda>".
pg_cfg() {
  local key="$1" isset="" val="" vals
  case "$key" in '' | *[!A-Z0-9_]*) return 1 ;; esac
  eval "isset=\${$key+x}"
  if [ -n "$isset" ]; then
    eval "val=\${$key}"
    printf '%s' "$val"
    return 0
  fi
  vals="$(pg_env_values "$key")"
  if [ "$(printf '%s\n' "$vals" | sed '/^$/d' | wc -l | tr -d ' ')" -gt 1 ]; then
    printf '<ganda>'
    return 0
  fi
  printf '%s' "$vals"
}

# pg_realpath DIR: path fisik (tanpa symlink); kosong bila folder tidak ada.
pg_realpath() { (cd "$1" 2>/dev/null && pwd -P); }

# pg_prod_workdirs: folder kerja compose (label kontainer) project produksi, satu per baris.
pg_prod_workdirs() {
  pg_dk ps -a --filter "label=com.docker.compose.project=$PROD_PROJECT" \
    --format '{{.Label "com.docker.compose.project.working_dir"}}' 2>/dev/null | sed '/^$/d' | sort -u
}

# pg_net_subnet NAMA: subnet IPv4 jaringan Docker (kosong bila tidak ada).
pg_net_subnet() {
  pg_dk network inspect -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' "$1" 2>/dev/null |
    tr ' ' '\n' | grep -m 1 '\.' || true
}

# pg_url_host URL: host URL (huruf kecil); memakai url_host dari scripts/demo/lib.sh.
pg_url_host() { url_host "$(printf '%s' "$1" | tr -d '[:space:]')"; }

# pg_ip2int A.B.C.D: bilangan bulat 32-bit; gagal bila bukan IPv4.
pg_ip2int() {
  local IFS=. a b c d
  read -r a b c d <<EOF
$1
EOF
  case "$a$b$c$d" in '' | *[!0-9]*) return 1 ;; esac
  [ -n "$a" ] && [ -n "$b" ] && [ -n "$c" ] && [ -n "$d" ] || return 1
  # 10#: angka berawalan nol tetap desimal (bukan oktal).
  a=$((10#$a)) b=$((10#$b)) c=$((10#$c)) d=$((10#$d))
  [ "$a" -le 255 ] && [ "$b" -le 255 ] && [ "$c" -le 255 ] && [ "$d" -le 255 ] || return 1
  printf '%s' $(((a << 24) | (b << 16) | (c << 8) | d))
}

# pg_cidr_overlap X Y: 0 bila dua CIDR IPv4 beririsan (alamat tanpa /n = /32). IPv6 = tidak.
pg_cidr_overlap() {
  local ax am bx bm ai bi m
  ax="${1%/*}"
  am="${1#*/}"
  [ "$am" = "$1" ] && am=32
  bx="${2%/*}"
  bm="${2#*/}"
  [ "$bm" = "$2" ] && bm=32
  case "$am$bm" in '' | *[!0-9]*) return 1 ;; esac
  [ "$am" -le 32 ] && [ "$bm" -le 32 ] || return 1
  ai="$(pg_ip2int "$ax")" || return 1
  bi="$(pg_ip2int "$bx")" || return 1
  m="$am"
  [ "$bm" -lt "$m" ] && m="$bm"
  [ $((ai >> (32 - m))) -eq $((bi >> (32 - m))) ]
}

# pg_cidr_within X Y: 0 bila CIDR/alamat X seluruhnya di dalam CIDR Y.
pg_cidr_within() {
  local xm ym
  xm="${1#*/}"
  [ "$xm" = "$1" ] && xm=32
  ym="${2#*/}"
  [ "$ym" = "$2" ] && ym=32
  case "$xm$ym" in '' | *[!0-9]*) return 1 ;; esac
  [ "$xm" -ge "$ym" ] && pg_cidr_overlap "$1" "$2"
}

# pg_prod_public_host: host PUBLIC_BASE_URL di .env checkout produksi (hanya baris itu yang dibaca).
pg_prod_public_host() {
  local wd line host=""
  while IFS= read -r wd; do
    [ -n "$wd" ] && [ -r "$wd/.env" ] || continue
    line="$( { grep -E '^PUBLIC_BASE_URL=' "$wd/.env" 2>/dev/null || true; } | tail -n 1 | cut -d= -f2- |
      sed -e 's/^"//' -e 's/"$//' -e "s/^'//" -e "s/'\$//")"
    host="$(pg_url_host "$line")"
  done <<EOF
$(pg_prod_workdirs)
EOF
  printf '%s' "$host"
}

# pg_project_checks: project compose checkout ini harus eventbemhim-demo dan checkout ini bukan
# checkout produksi. Dipakai semua perintah stack.sh (termasuk stop/ps) dan uji beban di server.
pg_project_checks() {
  local vals here wd
  if [ -n "${COMPOSE_PROJECT_NAME+x}" ] && [ "${COMPOSE_PROJECT_NAME}" != "$DEMO_PROJECT" ]; then
    pg_fail "COMPOSE_PROJECT_NAME di lingkungan shell = '${COMPOSE_PROJECT_NAME}', harus $DEMO_PROJECT (unset atau perbaiki)"
  fi
  vals="$(pg_env_values COMPOSE_PROJECT_NAME | tr '\n' ' ' | sed 's/ $//')"
  if [ "$vals" != "$DEMO_PROJECT" ]; then
    pg_fail ".env harus memuat COMPOSE_PROJECT_NAME=$DEMO_PROJECT (sekarang: '${vals:-kosong}'); tanpa itu compose memakai project produksi $PROD_PROJECT"
  else
    pg_ok ".env: COMPOSE_PROJECT_NAME=$DEMO_PROJECT"
  fi
  here="$(pg_realpath "$DEMO_ROOT")"
  while IFS= read -r wd; do
    [ -n "$wd" ] || continue
    if [ "$wd" = "$here" ] || [ "$(pg_realpath "$wd")" = "$here" ]; then
      pg_fail "checkout ini ($here) adalah folder kerja project produksi $PROD_PROJECT; stack demo wajib di checkout lain"
      return 0
    fi
  done <<EOF
$(pg_prod_workdirs)
EOF
  pg_ok "checkout ini bukan folder kerja project produksi"
}

# pg_compose_checks: hasil render compose (bukan hanya .env): nama project dan nama image.
# Isi konfigurasi tidak pernah dicetak; hanya nama project dan nama image yang dibaca.
pg_compose_checks() {
  local name images bad
  if ! command -v jq >/dev/null 2>&1; then
    pg_fail "jq wajib terpasang"
    return 0
  fi
  name="$(pg_dc config --format json 2>/dev/null | jq -r '.name // empty' 2>/dev/null)"
  if [ -z "$name" ]; then
    pg_fail "konfigurasi compose tidak bisa dirender (cek: docker compose config -q)"
    return 0
  fi
  if [ "$name" = "$DEMO_PROJECT" ]; then
    pg_ok "compose merender project $name"
  else
    pg_fail "compose merender project '$name', harus $DEMO_PROJECT"
  fi
  images="$(pg_dc config --images 2>/dev/null)"
  bad="$(printf '%s\n' "$images" | grep -E "^${PROD_PROJECT}/" | tr '\n' ' ' | sed 's/ $//')"
  if [ -n "$bad" ]; then
    pg_fail "image stack demo bernama image produksi ($bad); build akan menimpa image produksi"
  elif [ -n "$images" ]; then
    pg_ok "image buatan sendiri ber-prefix $DEMO_PROJECT/ (image produksi tidak tertimpa)"
  else
    pg_fail "daftar image compose kosong"
  fi
}

# pg_isolation_checks: port, subnet, proxy tepercaya, overlay, URL publik, Tripay, email.
pg_isolation_checks() {
  local port edge up up_cidr trusted cf host prod_host prod_edge prod_up used_by net sub nets
  port="$(pg_cfg GATEWAY_PORT)"
  case "$port" in
    '' | *[!0-9]*) pg_fail "GATEWAY_PORT wajib diisi angka di .env (mis. 3018), sekarang '${port:-kosong}'" ;;
    "$PROD_DEFAULT_PORT") pg_fail "GATEWAY_PORT=$port sama dengan port produksi" ;;
    *)
      used_by="$(pg_dk ps --filter "publish=$port" --format '{{.Label "com.docker.compose.project"}}' 2>/dev/null |
        sed '/^$/d' | sort -u | grep -v "^${DEMO_PROJECT}\$" | tr '\n' ' ' | sed 's/ $//' || true)"
      if [ -n "$used_by" ]; then
        pg_fail "port $port sudah dipakai kontainer project lain: $used_by"
      else
        pg_ok "port gateway demo: $port"
      fi
      ;;
  esac

  edge="$(pg_cfg EDGE_SUBNET)"
  up="$(pg_cfg UPSTREAM_NET)"
  up_cidr="${up}.0/24"
  prod_edge="$(pg_net_subnet "${PROD_PROJECT}_edge")"
  prod_up="$(pg_net_subnet "${PROD_PROJECT}_upstream")"
  if [ -z "$edge" ] || [ "$edge" = "<ganda>" ] || ! pg_ip2int "${edge%/*}" >/dev/null; then
    pg_fail "EDGE_SUBNET wajib diisi satu kali di .env berupa CIDR IPv4 (mis. 172.30.27.0/24)"
    edge=""
  elif pg_cidr_overlap "$edge" "$PROD_DEFAULT_EDGE" || { [ -n "$prod_edge" ] && pg_cidr_overlap "$edge" "$prod_edge"; }; then
    pg_fail "EDGE_SUBNET=$edge sama dengan jaringan edge produksi"
    edge=""
  else
    pg_ok "subnet edge demo: $edge"
  fi
  if [ -z "$up" ] || [ "$up" = "<ganda>" ] || ! pg_ip2int "$up.0" >/dev/null; then
    pg_fail "UPSTREAM_NET wajib diisi satu kali di .env berupa tiga oktet (mis. 172.30.28)"
    up=""
  elif pg_cidr_overlap "$up_cidr" "$PROD_DEFAULT_UPSTREAM" || { [ -n "$prod_up" ] && pg_cidr_overlap "$up_cidr" "$prod_up"; }; then
    pg_fail "UPSTREAM_NET=$up sama dengan jaringan upstream produksi"
    up=""
  elif [ -n "$edge" ] && pg_cidr_overlap "$up_cidr" "$edge"; then
    pg_fail "UPSTREAM_NET=$up beririsan dengan EDGE_SUBNET=$edge"
  else
    pg_ok "subnet upstream demo: $up_cidr"
  fi
  # Subnet yang beririsan dengan jaringan Docker lain (selain milik stack demo sendiri); Docker
  # akan menolak membuat jaringan, jadi lebih baik ketahuan sebelum `up`.
  nets="$(pg_dk network ls --format '{{.Name}}' 2>/dev/null | grep -v "^${DEMO_PROJECT}_" || true)"
  while IFS= read -r net; do
    [ -n "$net" ] || continue
    sub="$(pg_net_subnet "$net")"
    [ -n "$sub" ] || continue
    case "$net" in "${PROD_PROJECT}_edge" | "${PROD_PROJECT}_upstream") continue ;; esac
    if [ -n "$edge" ] && pg_cidr_overlap "$sub" "$edge"; then pg_fail "EDGE_SUBNET=$edge beririsan dengan jaringan Docker $net ($sub)"; fi
    if [ -n "$up" ] && pg_cidr_overlap "$sub" "$up_cidr"; then pg_fail "UPSTREAM_NET=$up beririsan dengan jaringan Docker $net ($sub)"; fi
  done <<EOF
$nets
EOF

  trusted="$(pg_cfg GW_TRUSTED_PROXY)"
  if [ -z "$trusted" ] || [ "$trusted" = "<ganda>" ]; then
    pg_fail "GW_TRUSTED_PROXY wajib diisi satu kali (mis. subnet edge demo)"
  elif [ -n "$edge" ] && ! pg_cidr_within "$trusted" "$edge"; then
    pg_fail "GW_TRUSTED_PROXY=$trusted di luar EDGE_SUBNET=$edge; IP asli pengunjung tidak akan terbaca"
  else
    pg_ok "proxy tepercaya gateway demo: $trusted"
  fi

  cf="$(pg_cfg COMPOSE_FILE)"
  case ":$cf:" in
    *":$DEMO_OVERLAY:"*) pg_ok "COMPOSE_FILE memuat $DEMO_OVERLAY (Tripay dipaksa sandbox)" ;;
    *) pg_fail "COMPOSE_FILE harus memuat $DEMO_OVERLAY (contoh: deploy/demo/demo.env.example)" ;;
  esac

  host="$(pg_url_host "$(pg_cfg PUBLIC_BASE_URL)")"
  prod_host="$(pg_prod_public_host)"
  if [ -z "$host" ]; then
    pg_fail "PUBLIC_BASE_URL demo kosong atau tidak valid"
  elif [ -n "$prod_host" ] && [ "$host" = "$prod_host" ]; then
    pg_fail "PUBLIC_BASE_URL demo memakai host produksi ($host); pakai subdomain demo"
  else
    pg_ok "host publik demo: $host"
  fi

  case "$(pg_cfg TRIPAY_BASE_URL)" in
    *api-sandbox*) pg_ok "TRIPAY_BASE_URL di .env = sandbox" ;;
    *) pg_warn "TRIPAY_BASE_URL di .env bukan sandbox; overlay demo tetap memaksa sandbox, isi kunci Tripay SANDBOX" ;;
  esac
  case "$(pg_cfg MAIL_DELIVERY)" in
    smtp) pg_warn "MAIL_DELIVERY=smtp: kuota akun SMTP ikut terpakai; pakai akun SMTP terpisah dari produksi" ;;
  esac
}

# pg_demo_guard: pagar instans demo jalur A (DEMO_MODE=true dan host demo terverifikasi).
pg_demo_guard() {
  local msg
  if msg="$(demo_guard)"; then
    # Subshell di atas hanya untuk menangkap pesan; ulangi di shell ini agar
    # DEMO_HOST_VERIFIED ikut terset (dipakai seed_env_args).
    demo_guard >/dev/null
    pg_ok "pagar instans demo jalur A (DEMO_MODE=true, host demo terverifikasi)"
  else
    pg_fail "pagar instans demo: $(printf '%s' "$msg" | tr '\n' ' ' | sed 's/  */ /g')"
  fi
}

# pg_require_demo JUDUL: pagar wajib sebelum perintah apa pun yang menyentuh stack (termasuk
# stop dan ps, karena project yang salah = project produksi). Kembali 1 bila ada yang gagal.
pg_require_demo() {
  PG_FAILS=0
  echo "== Pagar stack demo: $1"
  pg_demo_guard
  pg_project_checks
  pg_compose_checks
  [ "$PG_FAILS" -eq 0 ]
}
