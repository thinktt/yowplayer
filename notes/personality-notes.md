# Chessmaster personality files

YowPlayer originally used `personalities.cfg` for engine settings copied by hand from Chessmaster’s `cm_parm` logs captured with InBetween. The builder now reads the original `.CMP` files directly for both the personality metadata and the engine settings. [Personality builder](../build/personalitiesBuilder.js)

Chessmaster’s Material vs. Position slider adjusts five piece values and five positional weights for each side. Round the slider down to an even number `s`. For piece values, convert the raw value to a percentage of the standard piece value, drop the fraction, then multiply by `150 / (150 + s)` and drop the fraction again. For positional weights, multiply the raw value by `150 / (150 - s)` and drop the fraction.

Of the 188 personalities, **185 matched the previous JSON field for field**. These three changed:

- **Monique and Simon** had an extra `cm_parm default` line in their config blocks. The old parser read the table-size command as the pondering setting and left the table size out. Both now correctly get `ponder: easy` and a 16 MiB transposition table.
- **Petra** had the same parser issue, and her config block used Monique’s engine values. Petra now gets her own CMP values, including `rnd=0`, `md=1`, and `sop=27`, plus `ponder: easy` and a 16 MiB table.
