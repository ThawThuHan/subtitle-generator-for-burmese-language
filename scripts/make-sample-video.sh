#!/bin/sh
# Builds a synthetic English test video from testdata/sample-en.txt with macOS text-to-speech.
# Good for pipeline and timing checks; use a real recording to judge translation quality.
# Usage: scripts/make-sample-video.sh OUT.mp4 [VOICE]
set -eu
out=${1:?usage: make-sample-video.sh OUT.mp4 [VOICE]}
voice=${2:-Samantha}
here=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# A 0.8 s pause after each paragraph, so VAD sees real gaps between sentences.
awk 'NF { print $0 " [[slnc 800]]" }' "$here/testdata/sample-en.txt" > "$tmp/script.txt"
say -v "$voice" -r 170 -f "$tmp/script.txt" -o "$tmp/speech.aiff"

ffmpeg -nostdin -hide_banner -loglevel error -y \
  -f lavfi -i "color=c=0x223344:s=640x360:r=25" \
  -i "$tmp/speech.aiff" \
  -shortest -c:v libx264 -preset veryfast -tune stillimage -pix_fmt yuv420p \
  -c:a aac -b:a 128k "$out"
echo "wrote $out"
