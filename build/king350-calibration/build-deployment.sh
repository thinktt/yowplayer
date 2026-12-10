#!/bin/sh
set -eu

image=${1:?Supply the King350 image name}
CDPATH= cd -- "$(dirname -- "$0")/../.."

cpu_sets=$(docker run --rm --network none -e WORKERS="${WORKERS:-1}" \
  --entrypoint sh "$image" -ec '
    if [ "$(cat king_version 2>/dev/null)" != King350 ] || [ ! -f king350-calibration/cpu-sets.js ]; then
      echo "Run task build:dist:king350 and task build:image:king350 first." >&2
      exit 1
    fi
    exec node king350-calibration/cpu-sets.js
  ')

mkdir -p calibrations/king350
compose_file=calibrations/king350/compose.yaml
output=$(mktemp calibrations/king350/.compose.XXXXXX)
trap 'rm -f "$output"' EXIT
{
  printf 'services:\n'
  printf '%s\n' "$cpu_sets" | tr ':' '\n' | while IFS= read -r cpus; do
    service=king350-$(printf '%s' "$cpus" | tr ',' '-')
    printf '  %s:\n    image: "%s"\n    cpuset: "%s"\n    init: true\n' "$service" "$image" "$cpus"
  done
} > "$output"
docker compose -f "$output" config --quiet
mv "$output" "$compose_file"
echo "Saved $compose_file for CPU sets $cpu_sets"
