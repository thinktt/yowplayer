#!/bin/sh

# Check that dist contains the requested engine, then build and tag its Docker image

set -eu

engine=$1
latest_tag=$2
engine_tag=$3
CDPATH= cd -- "$(dirname -- "$0")/../.."

if [ "$(cat dist/king_version 2>/dev/null)" != "$engine" ]; then
  build_task=build:dist
  if [ "$engine" = King350 ]; then
    build_task=build:dist:king350
  fi
  echo "Run task $build_task first to build $engine in dist/." >&2
  exit 1
fi

docker build -f legacy/Dockerfile -t "$latest_tag" -t "$engine_tag" -t "${engine_tag##*/}" .
