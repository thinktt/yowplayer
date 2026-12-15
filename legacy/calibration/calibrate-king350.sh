#!/bin/sh

# Start a temporary pool of pinned King350 workers and run the Yowbot calibrator over NATS
# Save one shared clockTimes.json after calibration and both validation runs succeed

set -eu

CDPATH= cd -- "$(dirname -- "$0")/../.."

compose_file=deploy/compose.king350.yaml
results_dir=$PWD/calibrations/king350
run_dir=
workers_started=false

if [ ! -s "$compose_file" ]; then
  echo "Run task build:deployment:king350 first." >&2
  exit 1
fi

live_compose() {
  docker compose --env-file .env -f "$compose_file" "$@"
}

compose() {
  live_compose -p "$project" "$@"
}

run_sender() {
  compose run --rm --no-deps -T --user "$(id -u):$(id -g)" \
    -v "$run_dir:/opt/yowking/king350-calibration/calibrations" \
    --entrypoint sh yowcal -ec "$@"
}

mkdir -p "$results_dir/runs"
if ! mkdir "$results_dir/.lock"; then
  echo "A King350 calibration or deployment is already in progress." >&2
  exit 1
fi

cleanup() {
  if [ "$workers_started" = true ]; then
    if compose --profile calibration down --remove-orphans; then
      run_sender 'node moveMessages.js' || echo "Could not clean up the calibration queue $project." >&2
    else
      echo "Could not stop the calibration project $project." >&2
    fi
  fi
  if [ -n "$run_dir" ]; then
    rm -f -- "$run_dir/input-clockTimes.json"
  fi
  rmdir "$results_dir/.lock"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

services=$(live_compose --profile calibration config --services)
if ! printf '%s\n' "$services" | grep -qx yowcal; then
  echo "Regenerate the King350 Compose file with task build:deployment:king350." >&2
  exit 1
fi
worker_count=$(printf '%s\n' "$services" | awk '/^king350-/ { count++ } END { print count+0 }')
if [ "$worker_count" -eq 0 ]; then
  echo "The King350 Compose file has no workers." >&2
  exit 1
fi

running=$(live_compose ps --status running --quiet)
if [ -n "$running" ]; then
  echo "Bring down the live King350 workers before recalibrating their CPUs." >&2
  exit 1
fi

run_dir=$(mktemp -d "$results_dir/runs/$(date -u +%Y%m%dT%H%M%S).XXXXXX")
run_name=$(basename "$run_dir" | tr '[:upper:].' '[:lower:]-')
project=yowking-king350-calibration-$run_name

export KING350_CLOCK_FILE="$run_dir/input-clockTimes.json"
export KING350_CALIBRATION_TAG="$project"
export WORKER_TAG="$project"
export ENGINE_MOVE_TIMEOUT=4m
cp legacy/assets/clockTimes.king350.dev.json "$KING350_CLOCK_FILE"

echo "Calibrating King350 on $worker_count pinned worker(s). Results: $run_dir"
workers_started=true
compose up -d --wait

run_sender '
  if [ "$(cat ../king_version)" != King350 ] || [ ! -f docalibrate.js ]; then
    echo "Run task build:dist:king350 and task build:image:king350 first." >&2
    exit 1
  fi
  node docalibrate.js cal host "$1"
  node docalibrate.js test host "$1"
  node docalibrate.js test host 0
  node -e "
    const clocks = require(\"./calibrations/clockTimes.json\")
    for (const group of [\"Easy\", \"Hard\", \"GM\"]) {
      if (!Number.isSafeInteger(clocks[group]) || clocks[group] < 1) {
        throw new Error(\"Missing valid King350 clock for \" + group)
      }
    }
  "
' sh "$worker_count"

cp "$run_dir/clockTimes.json" "$run_dir/live-clockTimes.json"
mv "$run_dir/live-clockTimes.json" "$results_dir/clockTimes.json"
echo "Saved $results_dir/clockTimes.json"
