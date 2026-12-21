#!/usr/bin/env bash
set -euo pipefail

OUT="${1:-dist/site}"
rm -rf "$OUT"
mkdir -p "$OUT"
cp -R site/. "$OUT/"
touch "$OUT/.nojekyll"
echo "Staged static site into $OUT"
