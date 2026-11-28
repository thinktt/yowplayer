# The King Worker (yowking)

This repo packages Johan de Koning's chess engine [The King](https://www.chessprogramming.org/The_King) (from Chessmaster) as a worker service. 

The worker:
- consumes move requests from NATS
- selects book moves / personality settings
- runs The King engine
- replies with a move result

This repo is now worker-focused (engine wrapper + dependency build pipeline + container build/deploy helpers).

## Related Repos

Deploy `yowapi` first (API/orchestrator), then deploy this worker service.

- `yowapi` (API / game server / orchestrator): `https://github.com/thinktt/yowapi`

`yowapi` owns users/games/domain logic and sends move requests to this worker via NATS.

## What This Repo Builds

The runtime `dist/` folder contains:

- `dist/kingworker` (Linux worker binary)
- `dist/enginewrap.exe` (Wine-side wrapper for engine IO)
- `dist/kingctl` (local CLI for engine/book testing)
- `dist/TheKing.exe` (KingWCR engine)
- `dist/king_version` (engine name)
- `dist/books/*.bin` (Polyglot-style opening book artifacts)
- `dist/fixtures/*.json` (book/position test fixtures)
- `dist/personalities.json` (personality metadata/settings)
- `dist/calibrations/clockTimes.json` (copied calibration timings)

## Prerequisites

- Docker with the Compose v2 plugin (`docker compose`)
- A running NATS server with JetStream enabled for deployment and King350 calibration
- Standalone [Go Task binary](https://github.com/go-task/task/releases) (`task`)
- Go (for local `gobuild` / `build:dist` steps)
- A local Chessmaster install (for asset import)
- A sibling `../yeoldwiz` checkout with `yowdeps/assets/personalities.cfg` and `yowdeps/assets/tools/pks`

The standalone Task binary runs both workflows without Node.js on the host.

## Environment

This repo uses a single root `.env`.

Minimum values you are likely to need:

```bash
CM_DIR=/path/to/Chessmaster/install
KINGWCR_PATH=/path/to/KingWCR.exe
NATS_TOKEN=your-dev-nats-token
```

`CM_DIR` is used by `import:cm`.
`KINGWCR_PATH` is used by `import:kingwcr`.
`NATS_TOKEN` is required by the workers. Both generated deployments also read
`NATS_URL`, `WORKER_TAG`, and `ENGINE_MOVE_TIMEOUT` from the root `.env`.
`NATS_URL` defaults to `nats:4222`.

## Top-Level Workflow

Current top-level steps:

1. Import the Ye Old Wizard build assets
2. Import Chessmaster assets
3. Import KingWCR
4. Build `dist/`
5. Build the main worker image
6. Build the deployment
7. Deploy the workers (optional)

Tasks:

```bash
task import:yeoldwiz
task import:cm
task import:kingwcr
task build:dist
task build:image
task build:deployment
task deploy
```

## Task Summary

List tasks:

```bash
task --list --sort none
```

Most important tasks:

- `import:yeoldwiz` - copy the two build files from the sibling checkout
- `import:cm` - import Chessmaster engine/books/personalities into `assets/cm`
- `import:kingwcr` - import the KingWCR binary from `KINGWCR_PATH`
- `build:dist` - build `dist/` with KingWCR and its Work Clock calibration
- `build:image` - tags KingWCR as `zen:5000/yowking:latest` and `zen:5000/yowking:kingWCR`
- `build:deployment` - writes `deploy/compose.kingwcr.yaml`. Use `WORKERS=4` for four workers or `WORKERS=all` for one worker per logical CPU available to Docker. The default is one worker.
- `deploy` - starts the generated KingWCR deployment
- `deploy:dev` - starts one worker from `deploy/compose.dev.yaml`
- `deploy:dev:down` - stops the dev worker
- `dexi` - rebuild binaries/image and run dev worker attached (interactive logs)
- `din` - rebuild binaries/image, run dev worker detached, then shell in
- `depin` - run deps builder container and shell in for troubleshooting
- `clean:yeoldwiz` - remove the two files imported from Ye Old Wizard
- `clean:all` - remove generated artifacts, imported assets, and the helper image

## Kingctl

Kingclt is useful for doing some basic testing and diagnostic of the king engine and it's wrapper tools. During the build process it will automaticlly be compiled into the dist folder and works within the dist folder layout. This measn it will be placed into the container. The easiest way to run it is by using `task din` to build and enter the container then run the `./kingctl` from there. 

`kingctl` is built into `dist/` by `task gobuild` / `task build:dist`.

Commands:

- `./kingctl move '<json>'` - runs move resolution directly (book + engine), no NATS
- `./kingctl move --skip-book '<json>'` - bypasses book and goes straight to engine
- `./kingctl move '{"cmpName":"Josh7","gameId":"g1","moves":["e2e4","e7e5","g1f3"]}'` - move command with actual json example 
- `./kingctl book fens` - runs fixture-based book checks (reads `./fixtures/testFens.json`, writes summary to `/tmp/kingctl-book-fens.json`)
- `./kingctl book mem` - loads all books and prints memory usage deltas


Notes:

- `kingctl` resolves `books/` and `fixtures/` relative to the binary location.
- If `.env` exists in the directory you launch from, unset env vars are filled from it.

## Notes

- `deploy/compose.dev.yaml` is the simple single-worker dev compose file.

## KingWCR and the Legacy Build

The default build uses KingWCR, a patched version of The King. Its Work Clock
measures search work instead of elapsed time, allowing consistent play across
systems with different CPU speeds. This repository does not publish KingWCR.

If you don't have KingWCR, you can build the worker with the legacy engine from
Chessmaster 11 with these tasks.

```bash
task import:yeoldwiz
task import:cm
task build:dist:king350
task build:image:king350
task turbo:off:king350       # Optional, persists across reboots
task build:deployment:king350
task calibrate:king350
task deploy:king350
```

The optional persistent turbo setting requires `sudo` and systemd on the Linux host.

Run these tasks on the Linux host that will run the containers.
`build:deployment:king350` uses `WORKERS` to select one physical core per worker
and writes `deploy/compose.king350.yaml`.

`calibrate:king350` uses that file to start a temporary pool of pinned workers and
one Yowbot sender on the existing `yow` Docker network. The sender calibrates over
NATS, then tests the clocks with and without load. Bring any live King350 workers
down first so those CPUs are free.

The run logs are under `calibrations/king350/runs/`. A successful run saves one
shared `calibrations/king350/clockTimes.json` for `deploy:king350` to mount in every
worker. The bundled King350 defaults come from the historical XPS run.

For more on how YOW calibrated the personalities, see [the calibration history](history.md).
