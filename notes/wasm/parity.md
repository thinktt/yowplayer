# Linux and browser WASM parity

YowPlayer with Rook v1.1.0 matched on all 632 positions from the 12-game
`king-spec/conformance/gate-replay/accepted-games-v1.json` fixture set.

- All 11 opening book moves matched.
- All 621 engine moves matched, including search ID and work time.
- There were no errors, timeouts, or fallback moves.

Each platform received the same recorded move history, personality, and
game seed at every position. Workers stayed alive between requests. The
test compared native Linux move handling with the Chromium WASM worker.
Real time was excluded from the comparison.

A separate opening book test used Joey at the starting position. Linux and
WASM matched all 12 requests across 10 seeds. Seed `12345` picked `d2d4`
and seed `0` picked `e2e4`. Both choices repeated on both platforms.
