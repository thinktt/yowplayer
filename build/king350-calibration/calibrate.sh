#!/bin/sh
set -eu

CDPATH= cd -- "$(dirname -- "$0")/../.."

deployment_dir=calibrations/king350
compose_file=deploy/compose.king350.yaml
if [ ! -s "$compose_file" ]; then
  echo "Run task build:deployment:king350 first." >&2
  exit 1
fi

mkdir -p "$deployment_dir"
output=$(mktemp -d "$deployment_dir/.calibration.XXXXXX")
project=yowking-king350-calibration-$$
cp "$compose_file" "$output/compose.yaml"

compose() {
  docker compose -p "$project" -f "$output/compose.yaml" -f "$output/compose.calibrate.yaml" "$@"
}

cleanup() {
  compose down --remove-orphans >/dev/null 2>&1 || true
  rm -r -- "$output"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

services=$(docker compose -f "$output/compose.yaml" config --services)
{
  printf 'services:\n'
  for service in $services; do
    printf '  %s:\n    network_mode: none\n' "$service"
  done
} > "$output/compose.calibrate.yaml"

pids=
for service in $services; do
  echo "Calibrating $service"
  compose run --rm --no-deps -T --entrypoint sh "$service" -ec '
    if [ "$(cat king_version 2>/dev/null)" != King350 ]; then
      echo "Run task build:dist:king350 and task build:image:king350 first." >&2
      exit 1
    fi
    exec node king350-calibration/docalibrate.js
  ' > "$output/$service.json" &
  pids="$pids $!"
done

is_failed=false
for pid in $pids; do
  wait "$pid" || is_failed=true
done
if [ "$is_failed" = true ]; then
  echo "King350 calibration failed. The previous clocks are still in place." >&2
  exit 1
fi

for service in $services; do
  mkdir -p "$deployment_dir/$service"
  mv "$output/$service.json" "$deployment_dir/$service/clockTimes.json"
  echo "Saved $deployment_dir/$service/clockTimes.json"
done
