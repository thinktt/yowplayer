# Chessmaster 11 opening books

- `game.exe` handles opening books before The King searches. Each personality’s `.CMP` names its `.OBK`. If the named book fails to load, Chessmaster tries `CMX.OBK`.
- An `.OBK` stores a tree of move sequences, with two bytes per move. Chessmaster follows the moves actually played, then picks a reply at random using weights of 0, 1, 2, or 4. A zero-weight move can still lead to a prepared reply if the opponent plays it.
- The book draw uses a clock-seeded RNG in `game.exe`. For deterministic replay in YowPlayer, the game seed would need to drive both the book draw and the engine search.

## Converted Polyglot books

An `.OBK` uses 2 bytes per move in its tree. A Polyglot `.bin` uses 16 bytes per position-and-move entry, including an 8-byte position key. That’s 8× as many bytes per entry. Across 74 matching books, the originals totaled 5.54 MiB and the converted files totaled 34.68 MiB.

YowKing looks up the resulting position in a `.bin` file. Two move orders that reach the same position get the same lookup. In `CMX.OBK`, `1.Nc3 c5 2.Nf3` has a book reply of `2...Nc6`, while `1.Nf3 c5 2.Nc3` has no matching line. Recovering that distinction requires the original `.OBK` or a conversion that preserves move order.

Conversion can also shift the odds slightly. Fischer’s chance of opening with `e4` rises from 80% in the original book to 81.8% with the converted weights, an increase of 1.8 percentage points.

Verified by disassembling the installed `game.exe` and decoding the book files. In this build, the loader is at `0x533690`, the move history lookup at `0x534340`, and the picker at `0x534c00`.
