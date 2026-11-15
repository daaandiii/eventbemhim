#!/bin/bash
# Render segmen papercut ke artifacts/video/pc/<seg>.mp4 (1920x1080, 30 fps, SFX di dalam berkas).
#   tools/render.sh                  semua segmen
#   tools/render.sh pembuka bab3     segmen tertentu
set -euo pipefail
cd "$(dirname "$0")/.."
OUT=../../../artifacts/video/pc
mkdir -p "$OUT"
SEGS=("$@"); [ ${#SEGS[@]} -gt 0 ] || SEGS=(pembuka arsitektur bab1 bab2 bab3 bab4 bab5 penutup)
for s in "${SEGS[@]}"; do
  npx remotion render src/index.ts "$s" "$OUT/$s.mp4" --codec=h264 --crf=16 --audio-codec=aac --log=error
  echo "$s -> $OUT/$s.mp4"
done
