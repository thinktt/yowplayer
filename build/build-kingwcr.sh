#!/bin/bash

# Build the books and personalities and install the imported KingWCR executable
# and its fixed Work Clock settings in dist

set -e

if [ ! -f assets/cm/KingWCR.exe ]; then
  echo "Missing assets/cm/KingWCR.exe. Run task import:kingwcr first." >&2
  exit 1
fi

echo "=== Building BIN books ==="
bash ./scripts/books2bin.sh
echo "Book bin folder hash check, valid and actual:"
echo "55fe7c8c118574aa7fde1f713dce046d"
md5=$(cd /build/dist/books && md5sum * | md5sum | head -c 32)
echo "$md5"

echo "=== Building personalities.json ==="
node ./scripts/personalitiesBuilder.js
echo "personalities.json hash check, valid and actual:"
echo "17e79cab47a4938f1428e2185002a20c"
md5sum dist/personalities.json

echo "=== Installing KingWCR ==="
cp assets/cm/KingWCR.exe dist/TheKing.exe
echo "KingWCR hash check, valid and actual:"
echo "b78de5f7a09ca216d91c96e988c5d7d1"
md5sum dist/TheKing.exe

mkdir -p dist/calibrations
cp assets/clockTimes.kingWCR.json dist/calibrations/clockTimes.json
printf '%s\n' KingWCR > dist/king_version
