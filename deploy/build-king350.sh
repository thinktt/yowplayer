#!/bin/sh

# Generate deploy/compose.king350.yaml with CPU-pinned King350 workers and the calibration sender
# Live workers mount the shared clock file produced by calibration

set -eu

image=${1:?Supply the King350 image name}
CDPATH= cd -- "$(dirname -- "$0")"

cpu_sets=$(sh ./cpu-sets.sh)

deployment_file=compose.king350.yaml
deployment_output=$(mktemp .compose.king350.XXXXXX)
trap 'rm -f -- "$deployment_output"' EXIT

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
  yowcal:
    <<: *worker
    profiles: [calibration]
    working_dir: /opt/yowking/king350-calibration
    restart: "no"
    environment:
      NATS_TOKEN: ${NATS_TOKEN:-}
      NATS_URL: ${NATS_URL:-nats:4222}
      KING350_CALIBRATION_TAG: ${KING350_CALIBRATION_TAG:-}
YAML
} > "$deployment_output"

printf '%s\n' "$cpu_sets" | tr ':' '\n' | while IFS= read -r cpus; do
  service=king350-$(printf '%s' "$cpus" | tr ',' '-')
  worker=$(printf '  %s:\n    <<: *worker\n    cpuset: "%s"' "$service" "$cpus")
  cat >> "$deployment_output" <<YAML
$worker
    volumes:
      - type: bind
        source: \${KING350_CLOCK_FILE:-../calibrations/king350/clockTimes.json}
        target: /opt/yowking/calibrations/clockTimes.json
        read_only: true
        bind:
          create_host_path: false
YAML
done

docker compose -f "$deployment_output" config --quiet
mv "$deployment_output" "$deployment_file"
echo "Saved deploy/$deployment_file for CPU sets $cpu_sets"
