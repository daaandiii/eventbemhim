#!/bin/bash
# heavy.sh <perintah...> — jalankan suite berat (docker build, testcontainers, e2e) satu per satu lewat lock global.
set -uo pipefail
mkdir -p "$HOME/.eventbemhim/locks"
exec /usr/bin/lockf -k -t 3600 "$HOME/.eventbemhim/locks/heavy.lock" "$@"
