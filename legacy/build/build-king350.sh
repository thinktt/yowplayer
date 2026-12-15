#!/bin/bash

# Build the books and personalities, then copy the Chessmaster 11 King350
# executable and the bundled development clocks into dist

set -e

if [ ! -f assets/cm/TheKing350.exe ]; then
  echo "Missing assets/cm/TheKing350.exe. Run task import:cm first." >&2
  exit 1
fi

bash ./scripts/build-assets.sh

echo "=== King Check ==="
./assets/tools/pks ./assets/cm/ ./dist/
mv dist/TheKing350.exe dist/TheKing.exe
echo "King350 hash check, valid and actual:"
echo "d858f0015870c458431ce79175d127de"
md5sum dist/TheKing.exe

mkdir -p dist/calibrations
cp assets/clockTimes.king350.dev.json dist/calibrations/clockTimes.json
echo "Build the image and deployment, then run task calibrate:king350 on the worker host."
printf '%s\n' King350 > dist/king_version
