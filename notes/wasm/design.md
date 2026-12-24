# Yowplayer WASM — architecture design

This is the agreed design for porting Yowplayer to the browser while preserving its native architecture. It describes the intended shape, not an implementation specification or a claim that the WASM port is already complete.

## Design intent

The browser is another deployment target for Yowplayer, not a second implementation of it. Keep Go responsible for move resolution and engine management; keep Rook an independent Rust chess engine. Use the existing move request and response contracts on both platforms.

The key decision is that a **Web Worker is the browser counterpart of the native Rook subprocess**. The Yowplayer worker creates, owns and communicates with its own child Rook worker. They run in separate execution contexts, so a synchronous Rook search need not block Yowplayer's Go scheduler or the frontend.

## Browser architecture

![Yowplayer browser architecture](wasm.svg)

The frontend knows only about the Yowplayer worker and its move messages. Yowplayer is responsible for selecting personalities, deriving seeds, consulting opening books and obtaining an engine move when necessary. Rook's worker is an independent, reusable browser interface; it has no dependency on YOW.

## Native counterpart

![Yowplayer native architecture](native.svg)

The native deployment remains the reference for ownership and lifecycle. NATS is a transport at the entry point, not part of move resolution. The new browser build replaces platform primitives, not the core architecture.

## Proposed Go layout

```text
cmd/
  rookworker/main.go        # existing NATS entry point
  rookctl/main.go           # existing CLI entry point
  wasmworker/main.go        # proposed browser entry point
internal/
  moves/
    moves.go               # shared move composition
  engine/
    engine.go              # shared search protocol and result handling
    process_linux.go       # native process implementation
    process_js_wasm.go     # browser worker implementation
  assets/
    assets_linux.go        # local filesystem
    assets_js_wasm.go      # HTTP
  books/                   # shared lookup and caching
pkg/
  models/                  # shared MoveReq and MoveData
  personalities/           # shared personality interpretation
```

Use Go's platform filename constraints to select the appropriate implementation at compile time. The WASM target is `GOOS=js GOARCH=wasm`. Retain process management inside the `engine` package; there is no need to introduce a separate process package or export its private lifecycle functions.

Keep the validated native implementation as intact as possible. Move Unix-specific operations still in `engine.go` (including process-group termination) into the Linux adapter as necessary.

### Shared move composition

All three entry points use `moves.HandleMoveReq()`. The existing `moves` package already composes personality selection, seed derivation, book lookup, calibrated clock settings, engine fallback and draw evaluation. It does not own the engine process directly.

The browser entry point is thin: initialize assets, accept the move request, invoke shared move resolution, normalize errors and response metadata (including game ID and index), and return the response. It remains alive between requests, unlike the one-shot CLI. It does not need the NATS client, routing or acknowledgement machinery.

### Engine process boundary

| Responsibility | Linux | Browser |
|---|---|---|
| Create execution context | Native subprocess | Child Web Worker |
| Send commands | stdin | `postMessage` |
| Receive output | stdout/stderr | Worker messages |
| Reuse | Persistent Rook process | Persistent Rook worker |
| Recover | Discard and recreate process | Terminate and recreate worker |

`process_js_wasm.go` can use `syscall/js` directly to create the worker, register callbacks, send commands and terminate it. No separate JavaScript engine-management layer is needed.

Expose equivalent Go input/output streams to shared engine code; preserve output ordering, newline framing and EOF/error behavior. Keep protocol interpretation, personality commands, seed commands, parsing and search timeout policy in the engine layer. The process adapter owns platform mechanics and executes lifecycle operations.

The WASM adapter must bridge asynchronous worker output without blocking the JS event loop: copy/enqueue output in callbacks, return promptly, and deliver it to Go readers asynchronously. Do not perform a potentially blocking `io.Pipe.Write` directly in a JS callback. Engine readiness, worker failures, stream closure and cleanup should be explicit, including releasing registered JS callbacks on teardown.

### Asset boundary

Create an `internal/assets` package providing a common reader-oriented loading API. Its native implementation opens files; its WASM implementation fetches external assets over HTTP. Keep the existing JSON and Polyglot reader-based parsers, personality logic and book cache above that boundary.

Personalities, clock times and opening books remain external files, not embedded in either binary. Keep browser book loading lazy with a single-book cache, and preserve the native all-books preload option. The browser should not download every book at startup.

Asset initialization must finish before accepting moves; HTTP failures need to be distinguishable from a genuine book miss during diagnostics. Exact asset URLs and initialization configuration are implementation details.

## JavaScript ownership

Yowplayer's host script, provisionally `yowplayer-worker.js`, loads Go WASM with Go's supplied `wasm_exec.js`, exposes the readiness boundary and forwards the frontend's move requests and responses. Enter Go asynchronously so a request waiting on HTTP or engine output does not block the worker's JS event loop.

Rook's JavaScript should be split into two simple, independent layers:

- `rook.js`: loads/instantiates Rook WASM, owns the engine handle, wraps allocation/freeing, UTF-8 commands and output callbacks. It knows nothing about Web Workers.
- `rook-worker.js`: owns that Rook instance and handles messages. It knows nothing about Yowplayer or the WASM memory plumbing.

Rook already has a handwritten Rust WASM ABI and a minimal worker on `feature/wasm`. Build on these rather than introducing WASI, wasm-bindgen or an additional platform runtime. Keep diagnostic and benchmark harnesses distinct from the production interface; do not remove useful test infrastructure just to simplify the production path.

An ordinary message-based worker handles new commands between synchronous searches; it cannot receive a new message mid-search. Independent execution still lets Yowplayer receive output, enforce a timeout and terminate Rook. A shared-memory command queue or cooperative interruption protocol is not required for the initial move-generation path. Revisit graceful mid-search cancellation only if a concrete requirement warrants it.

## Behavioral continuity and validation

- Keep established game-seed and move-seed derivation, seeded book selection and personality settings in the shared Go code.
- Enable Rook's diagnostic seed command and fine-grained work-clock posts in WASM (the existing ABI supports `rook_create(3)`).
- Preserve move/search ID and work-time semantics, and continue measuring real elapsed search time at Yowplayer's engine boundary. Worker message scheduling may contribute to measured elapsed time; do not treat realTime as deterministic.
- Validate native behavior after the split, then compare native and browser results with identical assets, seeds and search settings, including book moves and diagnostic stop-ID cases. Exercise repeated moves, engine reuse, errors and timeout/restart.
- Keep game authority in YowAPI. The immediate browser goal is local move generation for the active game with server fallback, not a distributed browser worker fleet.

The proposed file names and interface details can be adjusted during implementation as long as the ownership boundaries, shared logic and native compatibility remain intact.
