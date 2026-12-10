#!/bin/bash
set -e

if [ ! -f assets/cm/TheKing350.exe ]; then
  echo "Missing assets/cm/TheKing350.exe. Run task import:cm first." >&2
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

echo "=== King Check ==="
./assets/tools/pks ./assets/cm/ ./dist/
mv dist/TheKing350.exe dist/TheKing.exe
echo "King350 hash check, valid and actual:"
echo "d858f0015870c458431ce79175d127de"
md5sum dist/TheKing.exe

mkdir -p dist/calibrations
cp assets/clockTimes.king350.dev.json dist/calibrations/clockTimes.json
mkdir -p dist/king350-calibration
cp scripts/king350-calibration/*.js scripts/king350-calibration/*.mjs \
  scripts/king350-calibration/fixtures.json dist/king350-calibration/
echo "Build the image and deployment, then run task calibrate:king350 on the worker host."
printf '%s\n' King350 > dist/king_version
