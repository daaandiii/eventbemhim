#!/bin/bash
# Tambah/ubah satu kunci di .env tanpa mencetak nilainya.
#   env-set.sh KEY --random-hex N   nilai acak hex (N byte)
#   env-set.sh KEY --stdin          nilai dibaca dari stdin
#   env-set.sh KEY VALUE            hanya untuk nilai NON-rahasia
set -euo pipefail
ROOT="$(git rev-parse --show-toplevel)"
ENV_FILE="$ROOT/.env"
key="$1"; shift
case "${1:-}" in
  --random-hex) val="$(python3 -I -c 'import secrets,sys; print(secrets.token_hex(int(sys.argv[1])))' "${2:-32}")" ;;
  --stdin) IFS= read -r val ;;
  *) val="${1:-}" ;;
esac
python3 -I - "$ENV_FILE" "$key" "$val" <<'PY'
import os, sys
path, key, val = sys.argv[1:4]
lines = open(path, encoding="utf-8").read().splitlines() if os.path.exists(path) else []
if any(c in val for c in " #\"$`\\"):
    val = "'" + val.replace("'", "") + "'"
out, done = [], False
for ln in lines:
    if ln.startswith(key + "="):
        out.append(f"{key}={val}"); done = True
    else:
        out.append(ln)
if not done:
    out.append(f"{key}={val}")
fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
with os.fdopen(fd, "w", encoding="utf-8") as fh:
    fh.write("\n".join(out) + "\n")
print(f"{key}: len={len(val)} ({'diubah' if done else 'ditambah'})")
PY
