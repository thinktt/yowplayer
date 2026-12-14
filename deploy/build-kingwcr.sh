#!/bin/sh

# Generate deploy/compose.kingwcr.yaml with the requested number of KingWCR workers
# WORKERS=all uses one worker per logical CPU available to Docker

set -eu

image=${1:?Supply the KingWCR image name}
CDPATH= cd -- "$(dirname -- "$0")"

workers=${WORKERS:-1}
if [ "$workers" = all ]; then
  workers=$(docker run --rm --network none --entrypoint nproc "$image")
fi
case "$workers" in
  ''|0*|*[!0-9]*)
    echo "WORKERS must be a positive integer or all." >&2
    exit 1
    ;;
esac

compose_file=compose.kingwcr.yaml
output=$(mktemp .compose.kingwcr.XXXXXX)
trap 'rm -f "$output"' EXIT
{
  printf 'name: yowking-kingwcr\n\nx-worker: &worker\n  image: "%s"\n' "$image"
  cat <<'YAML'
  environment:
    NATS_TOKEN: ${NATS_TOKEN:-}
    NATS_URL: ${NATS_URL:-nats:4222}
    WORKER_TAG: ${WORKER_TAG:-}
    ENGINE_MOVE_TIMEOUT: ${ENGINE_MOVE_TIMEOUT:-}
    SHOULD_LOG_ENGINE: ${SHOULD_LOG_ENGINE:-}
    SHOULD_POST_INPUT: ${SHOULD_POST_INPUT:-}
  pids_limit: 8192
  restart: always
  networks:
    - yow

services:
YAML
  number=1
  while [ "$number" -le "$workers" ]; do
    name=$(printf 'yowking-%02d' "$number")
    printf '  %s:\n    <<: *worker\n    container_name: %s\n' "$name" "$name"
    number=$((number + 1))
  done
  printf '\nnetworks:\n  yow:\n    external: true\n'
} > "$output"
docker compose -f "$output" config --quiet
mv "$output" "$compose_file"
echo "Saved deploy/$compose_file for $workers worker(s)"
