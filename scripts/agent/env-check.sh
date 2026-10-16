#!/bin/bash
# Cetak nama kunci .env beserta panjang nilainya. Tidak pernah mencetak nilai.
set -euo pipefail
ENV_FILE="${1:-$(git rev-parse --show-toplevel)/.env}"
awk -F= '/^[A-Z0-9_]+=/{k=$1; v=substr($0, index($0,"=")+1); gsub(/^'"'"'|'"'"'$/, "", v); printf "%-32s len=%d\n", k, length(v)}' "$ENV_FILE"
