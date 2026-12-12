#!/bin/sh
set -eu

CDPATH= cd -- "$(dirname -- "$0")/../.."

deployment_dir=calibrations/king350
compose_file=deploy/compose.king350.yaml
if [ ! -s "$compose_file" ]; then
  echo "Run task build:deployment:king350 first." >&2
  exit 1
fi

compose() {
  docker compose --env-file .env -f "$compose_file" "$@"
}

services=$(compose config --services)
for service in $services; do
  if [ ! -s "$deployment_dir/$service/clockTimes.json" ]; then
    echo "Run task calibrate:king350 first to create the clocks for $service." >&2
    exit 1
  fi
done

images=$(compose config --images | sort -u)
for image in $images; do
  docker run --rm --network none --entrypoint sh "$image" -ec '
    if [ "$(cat king_version 2>/dev/null)" != King350 ]; then
      echo "Run task build:dist:king350 and task build:image:king350 first." >&2
      exit 1
    fi
  '
done

compose up -d --remove-orphans
