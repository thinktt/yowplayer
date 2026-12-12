#!/bin/sh
set -eu

image=${1:?Supply the King350 image name}
CDPATH= cd -- "$(dirname -- "$0")"

cpu_sets=$(docker run --rm --network none -e WORKERS="${WORKERS:-1}" \
  --entrypoint sh "$image" -ec '
    if [ "$(cat king_version 2>/dev/null)" != King350 ] || [ ! -f king350-calibration/cpu-sets.js ]; then
      echo "Run task build:dist:king350 and task build:image:king350 first." >&2
      exit 1
    fi
    exec node king350-calibration/cpu-sets.js
  ')

deployment_file=compose.king350.yaml
calibration_file=compose.king350.calibrate.yaml
deployment_output=$(mktemp .compose.king350.XXXXXX)
calibration_output=
trap 'rm -f -- "$deployment_output" "$calibration_output"' EXIT
calibration_output=$(mktemp .compose.king350.calibrate.XXXXXX)

{
  printf 'name: yowking-king350\n\nx-worker: &worker\n  image: "%s"\n' "$image"
  cat <<'YAML'
  init: true
  environment:
    NATS_TOKEN: ${NATS_TOKEN:-}
    NATS_URL: ${NATS_URL:-nats:4222}
    WORKER_TAG: ${WORKER_TAG:-}
    ENGINE_MOVE_TIMEOUT: ${ENGINE_MOVE_TIMEOUT:-}
    SHOULD_LOG_ENGINE: ${SHOULD_LOG_ENGINE:-}
    SHOULD_POST_INPUT: ${SHOULD_POST_INPUT:-}
  networks: [yow]
  restart: unless-stopped

networks:
  yow:
    external: true

services:
YAML
} > "$deployment_output"
printf 'x-worker: &worker\n  image: "%s"\n  init: true\n  network_mode: none\n\nservices:\n' "$image" > "$calibration_output"

printf '%s\n' "$cpu_sets" | tr ':' '\n' | while IFS= read -r cpus; do
  service=king350-$(printf '%s' "$cpus" | tr ',' '-')
  worker=$(printf '  %s:\n    <<: *worker\n    cpuset: "%s"' "$service" "$cpus")
  printf '%s\n' "$worker" >> "$calibration_output"
  cat >> "$deployment_output" <<YAML
$worker
    volumes:
      - type: bind
        source: ../calibrations/king350/$service/clockTimes.json
        target: /opt/yowking/calibrations/clockTimes.json
        read_only: true
        bind:
          create_host_path: false
YAML
done

docker compose -f "$deployment_output" config --quiet
docker compose -f "$calibration_output" config --quiet
mv "$deployment_output" "$deployment_file"
mv "$calibration_output" "$calibration_file"
echo "Saved deploy/$deployment_file and deploy/$calibration_file for CPU sets $cpu_sets"
