#!/bin/sh
set -eu

image=${1:?Supply the King350 image name}
CDPATH= cd -- "$(dirname -- "$0")/../.."

if [ ! -s calibrations/king350/clockTimes.json ]; then
  echo "Run task calibrate:king350 first to create calibrations/king350/clockTimes.json." >&2
  exit 1
fi

docker run --rm --network none --entrypoint sh "$image" -ec '
  if [ "$(cat king_version 2>/dev/null)" != King350 ]; then
    echo "Run task build:dist:king350 and task build:image first." >&2
    exit 1
  fi
'

KING350_IMAGE=$image docker compose --env-file .env \
  -f deploy/compose.dev.yaml -f deploy/compose.king350.yaml up -d
