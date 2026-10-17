#!/usr/bin/env bash
# seed.sh: isi data demo ke stack berjalan (idempoten) lalu gerbang Event A + self-check.
# Pagar instans demo (demo_guard di lib.sh, BL-13) wajib lolos lebih dulu. DEMO_MODE dan
# PUBLIC_BASE_URL (dari .env), DEMO_EVENT_HOURS, serta DEMO_HOST_VERIFIED (bila lolos lewat
# penanda .demo-host) diteruskan ke kontainer seed tanpa dicetak; seed memeriksa ulang.
# Bila api di BASE_URL (bawaan 127.0.0.1:3017) menjawab demo_mode=false, seed ditolak dengan
# petunjuk membuat ulang api (akun demo pasti ditolak masuk oleh api itu).
# --seed-only: hanya seed, tanpa gerbang/self-check (dipakai `make seed`).
set -euo pipefail
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
cd "$DEMO_ROOT"

SEED_ONLY=0
for a in "$@"; do
  case "$a" in
    --seed-only) SEED_ONLY=1 ;;
  esac
done

demo_guard || { echo "seed ditolak; data tidak disentuh."; exit 2; }
check_project || exit 2
# api yang sedang berjalan harus sudah membaca DEMO_MODE=true: kontainer yang dibuat sebelum .env
# diubah tetap memakai nilai lama, dan akun demo lalu ditolak saat masuk walau seed berhasil.
# Dilewati bila api tidak terjangkau di BASE_URL (mis. stack belum naik) atau versi lama.
if [ "$(api_demo_mode)" = "false" ]; then
  echo "seed ditolak: api di $BASE_URL masih memakai DEMO_MODE=false (kontainer dibuat sebelum .env diubah),"
  echo "  sehingga akun demo akan ditolak saat masuk. Buat ulang api dan worker agar membaca .env terbaru:"
  echo "    docker compose up -d api worker"
  echo "  lalu ulangi perintah ini. Data tidak disentuh."
  exit 2
fi
seed_env_args
set +e
$COMPOSE --profile tools run --rm --no-deps "${SEED_ENV[@]}" seed | grep -v '"audit_append"'
rc=${PIPESTATUS[0]}
set -e
if [ "$rc" != "0" ]; then
  echo "seed gagal (kode keluar $rc)"
  exit "$rc"
fi
[ "$SEED_ONLY" = "1" ] && exit 0
sleep 5
bash "$DEMO_ROOT/scripts/demo/post-seed.sh" --lenient
