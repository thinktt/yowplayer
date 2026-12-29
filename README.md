# YowPlayer

YowPlayer is the chess worker for Ye Old Wizard. It gets move requests from NATS, loads the Chessmaster personality, and checks its opening book. If there’s no book move, it asks [The Rook](https://github.com/thinktt/rook) chess engine to search. Each worker keeps Rook running between moves and starts a fresh process if a search times out or ends early.

[YowAPI](https://github.com/thinktt/yowapi) owns users and games. It sends the move requests to YowPlayer and saves the replies.

## What This Repo Builds

- `dist/rookworker` is the Linux worker
- `dist/rookctl` is the local CLI for testing the engine and books
- `dist/rook` is Rook v1.1.0 for Linux x86-64
- `dist/personalities.json` is built directly from the Chessmaster `.CMP` files
- `dist/books/` contains the converted opening books
- `dist/clockTimes.json` contains the Easy, Hard, and GM Work Clock settings
- `dist/fixtures/` contains positions for the book tests

`Dockerfile.dist` runs the asset builder. It uses Wine to run the book converter. `Dockerfile` packages the finished `dist/` folder into the Alpine worker image.

## Prerequisites

- Docker with Compose v2
- [Go Task](https://github.com/go-task/task/releases), Go 1.25 or newer, and `curl`
- A Chessmaster 11 install for the books and personalities
- For deployment, a running NATS server with JetStream enabled and the external `yow` Docker network

## Environment

Copy `env-template` to `.env` in the root of the repo and fill in the values you need.

```sh
CM_DIR=/path/to/Chessmaster/install
NATS_TOKEN=your-dev-nats-token
```

`CM_DIR` is used by `task import:cm`. Use the same `NATS_TOKEN` as your NATS server. The Compose files default to `nats:4222`. Set `NATS_URL` if your server is elsewhere, or `WORKER_TAG` if you want the workers to listen on a specific queue. `ENGINE_MOVE_TIMEOUT` defaults to `15m`. Set `SHOULD_LOG_ENGINE=true` to see Rook’s search output in the worker logs.

When run directly, `rookworker` loads one book at a time by default. Set
`CACHE_ALL_BOOKS=true` to preload all books at startup. The worker image
sets this for every container. Set it to `false` in the container environment
to use lazy single-book loading.

## Build and Deploy

```sh
task import:cm
task import:rook
task build:dist
task build:image
task build:deployment
task deploy
```

`task build:image` tags the image as `zen:5000/yowplayer:latest`. `task build:deployment` writes `deploy/compose.rook.yaml` with one worker by default. Use `WORKERS=6 task build:deployment` for six workers or `WORKERS=all task build:deployment` for one per logical CPU available to Docker.

Run `task --list --sort none` to see the other tasks. For a quick test, `task deploy:dev` starts one worker from `deploy/compose.dev.yaml`. `task dexi` rebuilds and runs it in the foreground. `task din` rebuilds, starts it in the background, and opens a shell.

## WASM

Run `task import:cm`, `task import:rook`, and `task build:dist` to build the
browser files and their assets. To rebuild just YowPlayer's browser files,
run `task build:wasm`.

Import `createYowplayer()` from `yowplayer.js` and call
`player.getMove(moveReq)` to get a move in the browser without NATS.

For the demo, run `task build:wasm:demo`, serve `dist/` over HTTP, and open
`yowplayer-test.html`. Use **Run benchmark** to time an opening book lookup
and two engine searches.

## rookctl

Run `rookctl` from `dist/` to test a move without NATS. It uses the same books and engine as the worker. `--skip-book` sends the position straight to Rook.

```sh
cd dist
./rookctl move '{"cmpName":"Josh7","gameId":"g1","moves":["e2e4","e7e5","g1f3"]}'
./rookctl move --skip-book '{"cmpName":"Josh7","gameId":"g1","moves":["e2e4","e7e5","g1f3"]}'
./rookctl book fens
./rookctl book mem
```

`book fens` runs the saved positions and writes a summary to `/tmp/rookctl-book-fens.json`. `book mem` loads all the books and reports their memory use.

## Notes

- [Personality files and how they’re decoded](notes/personality-notes.md)
- [Opening books](notes/book-notes.md)
- [Endgame tables](notes/endgame-notes.md)
- [How YOW calibrated the personalities](history.md)

The old King350 and KingWCR build files are in [legacy/](legacy/).
