#!/usr/bin/env bash
# contoh.sh: isi DATA CONTOH yang aman untuk produksi (6 event gratis + 1 event berbayar dengan
# pendaftaran sudah ditutup, pendaftar sintetis @example.com) lewat `seed --contoh`. Idempoten:
# dijalankan ulang tidak menggandakan apa pun. Tidak pernah menghapus data. Rincian, cara
# memeriksa, dan cara membatalkan: docs/ops/contoh.md.
#
#   scripts/ops/contoh.sh <host PUBLIC_BASE_URL>      mis. scripts/ops/contoh.sh bemhim.dandi.biz.id
#   CONTOH_CONFIRM=<host> scripts/ops/contoh.sh
#
# Host konfirmasi wajib sama dengan host PUBLIC_BASE_URL di .env (diperiksa ulang oleh seed).
# PDP_CONTACT_EMAIL dari .env diteruskan agar kontak org yang kosong terisi; nilai .env lain
# tidak dibaca dan tidak dicetak. Image seed = image api yang sudah dibangun deploy (tanpa build).
#
# Kode keluar: 0 sukses, 1 seed gagal, 2 pemakaian salah atau konfirmasi tidak cocok.
set -euo pipefail
OPS_TAG="contoh"
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
cd "$REPO_DIR"

usage() { sed -n '2,13p' "$0" | sed 's/^# \{0,1\}//'; }

CONFIRM="${CONTOH_CONFIRM:-}"
case "${1-}" in
  -h | --help) usage; exit 0 ;;
  "") ;;
  -*) ops_err "opsi tidak dikenal: $1"; usage >&2; exit 2 ;;
  *) CONFIRM="$1" ;;
esac
[ "$#" -le 1 ] || { ops_err "terlalu banyak argumen"; usage >&2; exit 2; }
if [ -z "$CONFIRM" ]; then
  ops_err "host konfirmasi wajib, mis. scripts/ops/contoh.sh bemhim.dandi.biz.id"
  exit 2
fi
case "$CONFIRM" in *[!A-Za-z0-9.:-]*) ops_err "host konfirmasi tidak valid"; exit 2 ;; esac

ops_check_project || exit 2

# Host PUBLIC_BASE_URL (bukan rahasia) untuk pesan yang jelas; seed tetap memeriksa sendiri.
base="$(ops_cfg PUBLIC_BASE_URL "")"
host="${base#*://}"
host="${host%%/*}"
host="${host%:*}"
host="$(printf '%s' "$host" | tr '[:upper:]' '[:lower:]')"
want="$(printf '%s' "$CONFIRM" | tr '[:upper:]' '[:lower:]')"
is_local() { case "$1" in localhost | 127.0.0.1 | ::1 | '[::1]') return 0 ;; *) return 1 ;; esac; }
if [ -z "$host" ]; then
  ops_err "PUBLIC_BASE_URL di .env kosong; data contoh tidak ditulis"
  exit 2
fi
if [ "$want" != "$host" ] && ! { is_local "$want" && is_local "$host"; }; then
  ops_err "konfirmasi '$want' tidak sama dengan host PUBLIC_BASE_URL '$host'; data tidak disentuh"
  exit 2
fi

pdp="$(ops_cfg PDP_CONTACT_EMAIL "")"
ops_log "menulis data contoh ke instans $host (idempoten)"
set +e
ops_compose --profile tools run --rm --no-deps -T \
  -e CONTOH_CONFIRM="$want" -e PDP_CONTACT_EMAIL="$pdp" \
  seed --contoh | grep -v '"audit_append"'
rc=${PIPESTATUS[0]}
set -e
if [ "$rc" != "0" ]; then
  ops_err "seed --contoh gagal (kode keluar $rc); tx dibatalkan, data tidak berubah"
  exit 1
fi
ops_log "selesai. Tiket pendaftar contoh terbit lewat worker dalam beberapa detik."
ops_log "periksa: curl -s ${base%/}/api/v1/events?when=upcoming | jq '.items[].title'"
