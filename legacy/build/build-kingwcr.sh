#!/bin/bash

# Build the books and personalities and install the imported KingWCR executable
# and its fixed Work Clock settings in dist

set -e

if [ ! -f assets/cm/KingWCR.exe ]; then
  echo "Missing assets/cm/KingWCR.exe. Run task import:kingwcr first." >&2
  exit 1
fi

bash ./scripts/build-assets.sh

echo "=== Installing KingWCR ==="
cp assets/cm/KingWCR.exe dist/TheKing.exe
echo "KingWCR hash check, valid and actual:"
echo "b78de5f7a09ca216d91c96e988c5d7d1"
md5sum dist/TheKing.exe

mkdir -p dist/calibrations
cp assets/clockTimes.kingWCR.json dist/calibrations/clockTimes.json
printf '%s\n' KingWCR > dist/king_version
