#!/usr/bin/env bash
# stack.sh: pintu operasi stack demo kelas di host produksi bersama (BL-38). Setiap perintah
# melewati pagar deploy/demo/pagar.sh lebih dulu, sehingga perintah dari checkout yang salah
# konfigurasi tidak pernah menyentuh project produksi eventbemhim. Panduan: deploy/demo/README.md.
#
#   deploy/demo/stack.sh cek                  semua pagar + isolasi (port, subnet, URL, overlay); tidak mengubah apa pun
#   deploy/demo/stack.sh up [arg compose]     cek, lalu docker compose up -d --build
#   deploy/demo/stack.sh stop|start|restart   hentikan/jalankan ulang (data tetap)
#   deploy/demo/stack.sh ps|logs [arg]        status dan log
#   deploy/demo/stack.sh seed [--seed-only]   seed data demo (idempoten) + gerbang Event A + self-check longgar
#   deploy/demo/stack.sh tripaysim [arg]      simulator callback Tripay sandbox ke api demo
#   CONFIRM=eventbemhim-demo deploy/demo/stack.sh reset   hapus volume data demo, naik ulang, seed, self-check ketat
#   CONFIRM=eventbemhim-demo deploy/demo/stack.sh hapus   bongkar stack demo (kontainer, jaringan, volume)
# Jalankan dari root checkout demo. Kode keluar: 0 sukses, 1 gagal, 2 pagar menolak (tidak ada
# yang disentuh). Tidak pernah mencetak isi .env atau nilai rahasia.
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=pagar.sh
source "$HERE/pagar.sh"
cd "$DEMO_ROOT" || exit 2

usage() {
  sed -n '6,13p' "$HERE/stack.sh" | sed 's/^# \{0,1\}//'
}

# confirm_or_exit AKSI: aksi destruktif wajib CONFIRM=eventbemhim-demo.
confirm_or_exit() {
  if [ "${CONFIRM:-}" != "$DEMO_PROJECT" ]; then
    echo "$1 ditolak: aksi ini menghapus data stack demo. Ulangi dengan CONFIRM=$DEMO_PROJECT"
    exit 2
  fi
}

# isolation_or_exit: pagar isolasi host bersama sebelum stack dinaikkan.
isolation_or_exit() {
  PG_FAILS=0
  pg_isolation_checks
  if [ "$PG_FAILS" -ne 0 ]; then
    echo "ditolak: $PG_FAILS cek isolasi gagal; stack demo tidak disentuh"
    exit 2
  fi
}

# do_seed KETAT HANYA_SEED: seed (idempoten) lalu gerbang Event A + self-check lewat port gateway
# demo. KETAT=1 setelah reset (angka harus persis), 0 untuk stack yang sudah dipakai (longgar);
# HANYA_SEED=1 melewati gerbang dan self-check.
do_seed() {
  local strict="$1" only="$2" rc port
  port="$(pg_cfg GATEWAY_PORT)"
  # Sama dengan seed.sh jalur A: api demo yang masih membaca DEMO_MODE=false (kontainer dibuat
  # sebelum .env diubah) menolak akun demo, jadi seed ditolak lebih dulu. Dilewati bila api
  # belum terjangkau atau lib.sh versi lama.
  BASE_URL="http://127.0.0.1:$port"
  API="$BASE_URL/api/v1"
  if type api_demo_mode >/dev/null 2>&1 && [ "$(api_demo_mode)" = "false" ]; then
    echo "seed ditolak: api demo masih memakai DEMO_MODE=false. Jalankan deploy/demo/stack.sh up, lalu ulangi."
    return 2
  fi
  seed_env_args
  echo "== seed data demo (project $DEMO_PROJECT)"
  pg_dc --profile tools run --rm --no-deps "${SEED_ENV[@]}" seed | grep -v '"audit_append"'
  rc=${PIPESTATUS[0]}
  if [ "$rc" != 0 ]; then
    echo "seed gagal (kode keluar $rc)"
    return "$rc"
  fi
  [ "$only" = 1 ] && return 0
  echo "== gerbang Event A dan self-check lewat http://127.0.0.1:$port"
  if [ "$strict" = 1 ]; then
    BASE_URL="http://127.0.0.1:$port" bash "$DEMO_ROOT/scripts/demo/post-seed.sh"
  else
    BASE_URL="http://127.0.0.1:$port" bash "$DEMO_ROOT/scripts/demo/post-seed.sh" --lenient
  fi
}

# do_reset: hapus volume data demo (bukan DROP DATABASE di kontainer yang berjalan), naik ulang,
# seed, self-check ketat. Jaringan dipertahankan (proxy depan yang di-attach tidak terputus).
do_reset() {
  local v name owner
  echo "== 1/4 hentikan dan hapus kontainer stack demo (jaringan dipertahankan)"
  pg_dc rm --stop --force || { echo "reset gagal di langkah 1"; return 1; }
  echo "== 2/4 hapus volume data demo"
  for v in pgdata absensidata rabbitmqdata; do
    name="${DEMO_PROJECT}_$v"
    if ! owner="$(pg_dk volume inspect -f '{{index .Labels "com.docker.compose.project"}}' "$name" 2>/dev/null)"; then
      echo "    $name belum ada"
      continue
    fi
    if [ "$owner" != "$DEMO_PROJECT" ]; then
      echo "reset dibatalkan: volume $name berlabel project '$owner', bukan $DEMO_PROJECT"
      return 1
    fi
    pg_dk volume rm "$name" >/dev/null || { echo "reset dibatalkan: volume $name gagal dihapus (masih dipakai?)"; return 1; }
    echo "    $name dihapus"
  done
  echo "== 3/4 naikkan ulang (db-init, migrate, rabbit-init berjalan otomatis)"
  pg_dc up -d || { echo "reset gagal di langkah 3"; return 1; }
  wait_healthy gateway api worker absensi || return 1
  echo "== 4/4 seed, gerbang Event A, self-check ketat"
  do_seed 1 0
}

cmd="${1:-}"
[ $# -gt 0 ] && shift
case "$cmd" in
  cek | up | stop | start | restart | ps | logs | seed | tripaysim | reset | hapus) ;;
  -h | --help | help | '')
    usage
    exit 0
    ;;
  *)
    echo "perintah tidak dikenal: $cmd"
    usage
    exit 2
    ;;
esac

# cek: tampilkan semua hasil (pagar dan isolasi) walau ada yang gagal; tidak mengubah apa pun.
if [ "$cmd" = cek ]; then
  pg_require_demo cek
  fails="$PG_FAILS"
  PG_FAILS=0
  echo "== Isolasi dari produksi"
  pg_isolation_checks
  fails=$((fails + PG_FAILS))
  echo "Ringkasan: $fails cek gagal"
  [ "$fails" -eq 0 ] || exit 1
  exit 0
fi

# Aksi destruktif: konfirmasi diperiksa sebelum pagar lain, tanpa menyentuh docker.
case "$cmd" in reset | hapus) confirm_or_exit "$cmd" ;; esac

if ! pg_require_demo "$cmd"; then
  echo "ditolak: $PG_FAILS cek pagar gagal; stack demo dan produksi tidak disentuh"
  exit 2
fi

case "$cmd" in
  up)
    isolation_or_exit
    pg_dc up -d --build "$@"
    ;;
  stop | start | restart | ps)
    pg_dc "$cmd" "$@"
    ;;
  logs)
    pg_dc logs --tail=200 "$@"
    ;;
  seed)
    only=0
    for a in "$@"; do [ "$a" = "--seed-only" ] && only=1; done
    do_seed 0 "$only"
    ;;
  tripaysim)
    pg_dc --profile tools run --rm tripaysim "$@"
    ;;
  reset)
    isolation_or_exit
    do_reset
    ;;
  hapus)
    echo "== bongkar stack demo $DEMO_PROJECT (kontainer, jaringan, volume)"
    echo "   Bila proxy depan di-attach ke jaringan ${DEMO_PROJECT}_edge, lepaskan dulu (docker network disconnect)."
    pg_dc down --volumes --remove-orphans
    ;;
esac
