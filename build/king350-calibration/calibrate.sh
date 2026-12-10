#!/bin/sh
set -eu

image=${1:?Supply the King350 image name}
CDPATH= cd -- "$(dirname -- "$0")/../.."

cpu_sets=$(docker run --rm --network none -e CAL_WORKERS="${CAL_WORKERS:-1}" \
  --entrypoint sh "$image" -ec '
    if [ "$(cat king_version 2>/dev/null)" != King350 ] || [ ! -f king350-calibration/cpu-sets.js ]; then
      echo "Run task build:dist:king350 and task build:image first." >&2
      exit 1
    fi
    exec node king350-calibration/cpu-sets.js
  ')
cpu_list=$(printf '%s' "$cpu_sets" | tr ':' ',')
echo "Calibrating King350 on CPU sets $cpu_sets"

mkdir -p calibrations/king350
output=$(mktemp calibrations/king350/.clockTimes.XXXXXX)
trap 'rm -f "$output"' EXIT
docker run --rm --init --network none --cpuset-cpus "$cpu_list" \
  --entrypoint node "$image" king350-calibration/docalibrate.js "$cpu_sets" > "$output"
mv "$output" calibrations/king350/clockTimes.json
