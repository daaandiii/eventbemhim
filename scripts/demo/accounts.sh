#!/usr/bin/env bash
# accounts.sh: cetak akun demo (email saja). Sandi TIDAK dicetak.
set -uo pipefail
# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

printf '%-28s %s\n' "Email" "Peran"
printf '%-28s %s\n' "----------------------------" "------------------------------"
admins="$(env_get ADMIN_EMAILS)"
i=0
IFS=',' read -r -a list <<<"$admins"
for a in "${list[@]}"; do
  a="$(echo "$a" | tr -d '[:space:]' | tr '[:upper:]' '[:lower:]')"
  [ -z "$a" ] && continue
  i=$((i + 1))
  printf '%-28s %s\n' "$a" "Admin $i (dari ADMIN_EMAILS)"
done
[ "$i" -eq 0 ] && printf '%-28s %s\n' "(kosong)" "ADMIN_EMAILS belum diisi di .env"
for row in "${DEMO_ACCOUNTS[@]}"; do
  printf '%-28s %s\n' "${row%%|*}" "${row#*|}"
done
printf '%-28s %s\n' "peserta001..120@example.com" "Peserta massal Event A/D (tanpa sandi, tidak bisa login)"
echo
echo "Sandi semua akun demo: lihat DEMO_PASSWORD di .env (tidak dicetak)."
