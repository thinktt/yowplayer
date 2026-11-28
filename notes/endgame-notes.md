# Chessmaster 11 endgame tables

**Chessmaster 11’s GM personalities let the endgame table pick the move.** When the tablebase supplies a move, `game.exe` plays it directly. The King’s personality settings, including its evaluation preferences and randomness, don’t affect that choice.

- **The personality controls whether the lookup happens.** Fischer, Capablanca, Tal, and Chessmaster have it enabled. Stanley and the younger Josh profiles I checked have it disabled. The switch lives in the `.CMP` file. [Fischer’s personality file](/mnt/c/Users/toby/games/CM11/Data/Personalities/Fischer.CMP)
- **The table ranks moves by distance to mate.** With full coverage, Chessmaster picks the fastest forced mate when winning, preserves a draw when that’s the best outcome, and delays mate when losing. When moves tie for best, it keeps the first one in its move list. There’s no personality-based tie-break. [Chessmaster 11 executable](/mnt/c/Users/toby/games/CM11/game.exe)
- **The normal search still handles uncovered positions.** The gameplay path tries the opening book first, then the endgame tablebase, then falls back to The King if neither supplies a move. The code can try positions with up to six pieces, but the installed tables I inspected cover three- and four-piece endings and selected five-piece endings. [Installed endgame tables](/mnt/c/Users/toby/games/CM11/Data/EGDB)

I verified this in the installed binary and personality files. I didn’t run a live GUI match.
