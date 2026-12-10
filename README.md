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

- Docker
- Task (`task`) CLI
- Go (for local `gobuild` / `build:dist` steps)
- A local Chessmaster install (for asset import)

Install Task if needed:

```bash
npm install --global @go-task/cli
```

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
`NATS_TOKEN` is used by the dev worker compose task.

## Top-Level Workflow

Current top-level steps:

1. Import Chessmaster assets
2. Import KingWCR
3. Build `dist/`
4. Build the main worker image
5. Deploy one dev worker (optional)

Tasks:

```bash
task import:cm
task import:kingwcr
task build:dist
task build:image
task deploy        # deploys one dev worker for now
```

## Task Summary

List tasks:

```bash
task --list --sort none
```

Most important tasks:

- `import:cm` - import Chessmaster engine/books/personalities into `assets/cm`
- `import:kingwcr` - import the KingWCR binary from `KINGWCR_PATH`
- `build:dist` - build `dist/` with KingWCR and its Work Clock calibration
- `build:image` - builds KingWCR as `zen:5000/yowking:latest` and `yowking:kingWCT`
- `deploy:dev` - starts one worker from `deploy/compose.dev.yaml`
- `deploy:dev:down` - stops the dev worker
- `dexi` - rebuild binaries/image and run dev worker attached (interactive logs)
- `din` - rebuild binaries/image, run dev worker detached, then shell in
- `depin` - run deps builder container and shell in for troubleshooting
- `clean:all` - reset generated artifacts + imported CM assets + helper image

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

- `deploy/compose.yowking.yaml` is a generated compose file for the production server.
- `deploy/compose.dev.yaml` is the simple single-worker dev compose file.

## KingWCR and the Legacy Build

The default build uses KingWCR, a patched version of The King. Its Work Clock
measures search work instead of elapsed time, allowing consistent play across
systems with different CPU speeds. This repository does not publish KingWCR.

If you don't have KingWCR, you can build the worker with the legacy engine from
Chessmaster 11. Run the calibration on the machine that will run the worker.

The King350 image is tagged `zen:5000/yowking:latest` and `yowking:king350`.
`task build:deployment:king350` uses the `yowking:king350` tag and saves a Compose
file under `calibrations/king350/` with
one worker pinned to one physical core by default. Use
`WORKERS=4 task build:deployment:king350` for four workers or
`WORKERS=all task build:deployment:king350` for every physical core Docker exposes.

Calibration uses `kingctl` and the historical Yowbot positions and search IDs.
It runs the same Compose services concurrently, with one search at a time in
each container. It needs no running workers or NATS server and can take a while.
The deployment mounts each worker's generated `clockTimes.json` read-only from
that worker's subdirectory under `calibrations/king350/`.

The optional turbo tasks use `sudo` to set a host-wide Linux CPU policy and save
it in a systemd service. Use the same setting during calibration and deployment.
`task turbo:on:king350` enables turbo again and saves that setting for boot.

### Alternate Task Flow

```bash
task import:cm
task build:dist:king350
task build:image:king350
task turbo:off:king350       # Optional, persists across reboots
task build:deployment:king350
task calibrate:king350
task deploy:king350
```
