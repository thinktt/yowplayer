# History Ye Old Wizard Calibrations

If you run Chessmaster 11 on a modern computer with its default settings, many of the personalities will be obnoxiously strong, particularly in the endgame.

Many of the Chessmaster personalities have their origins in the late 90s. John Merlino and his team created over 100 personalities for Chessmaster 6000 (1998) and went through an extensive rating process for Chessmaster 8000 (2000), playing over 10,000 games, nearly 3,000 of which were against USCF-rated human players. Chessmaster 9000 (2002) was the last version developed by the original team before development was moved to Ubisoft's team in Bucharest.

Chessmaster was designed to allow the strengths of the personalities to change with the speed of the computer. It even ran a CPU benchmark on startup to adjust their displayed ratings. My guess is that the creators wanted the GM personalities to benefit from faster computers, but this also had the effect of changing the temperament of many of the weaker personalities.

While the King chess engine does have settings to limit search depth, most of the personalities don't use them and instead search based on how much time they are given. So the question was, how do we preserve the original style of play of the personalities without changing their personality settings?

## Time Controls

Chessmaster has an "N seconds per move" time control which defaults to 10 seconds. As best I remember, this was also the default time control in Practice Mode in Chessmaster 10. Under the hood, what Chessmaster actually does is give the King a clock of 40 moves at 10 seconds per move (`10 * 100 * 40 = 40000` centiseconds).

Another issue was that many of the personalities use pondering (the `hard` setting). Essentially the King guesses what move you're going to make and starts searching while you're thinking about your move. If you make the move it guessed, it has potentially had a lot more time to search that position.

Since YOW workers don't ponder, I decided to compensate for this by giving these personalities 50% more time. I also doubled the time for the GM personalities in an effort to make them sufficiently strong. I never played much against the GM personalities myself, so admittedly they have been somewhat neglected in my testing.

This gave us three groups:

| Group | Seconds per move | Engine clock |
|---|---:|---:|
| Easy | 10 | 40000 |
| Hard | 15 | 60000 |
| GM | 20 | 80000 |

There wasn't anything particularly scientific about these numbers. They were pragmatic choices.

## Calibration

I played a lot of Chessmaster 10 in 2004 on a computer I had built with a 2.66 GHz Pentium 4. However, given the age of the personalities, I wanted to use something considerably slower as my baseline.

I had an old ASUS Eee PC 1000HA netbook with a rather underpowered 1.6 GHz Intel Atom N270 processor. I remember staying up late playing Chessmaster in bed on this little netbook and enjoying the way the personalities played on it, so I decided to use it as my reference machine.

Interestingly, looking back at historical chess engine benchmarks, the Atom N270 was roughly comparable to a high-end Pentium III from around 2000. This puts it in the ballpark of the hardware that was available when the Chessmaster team was testing and rating the personalities, though I don't know what hardware or time controls they actually used.

I picked a number of chess positions and personalities across the three groups, ran them on the netbook with their respective time controls, and recorded their search results. One of the things I discovered was that with randomness turned off, the King's SearchIDs were consistent across different computers. This gave me a way to measure how far into a search the engine had gotten, independent of the speed of the computer.

Ultimately, the only lever I really had to adjust the strength of the personalities while staying faithful to their original style of play was the clock I gave the engine. From this I developed the calibration system, which attempts to reproduce the amount of searching done on the original netbook by adjusting the clock given to the engine on each machine running YOW workers.

## CPU Isolation and Turbo Boost

The problem with all of this is that even after calibrating a machine, the amount of searching the King does in a given amount of time isn't necessarily consistent. Modern CPUs dynamically change their clock speeds depending on things like system load, temperature and how many cores are in use. Other processes running on the machine can also interfere with the search.

This became particularly problematic when running multiple instances of the King on the same machine. Ideally, it shouldn't matter which worker on which machine a move request gets sent to.

To get around this I isolated CPU cores from the rest of the system, pinned the individual workers to their own cores and disabled turbo boost. The idea was to give each instance of the King a relatively consistent amount of computational power.

While this all worked reasonably well, it was a pretty convoluted solution to what was fundamentally a problem with using real time as a measure of computational work.

## The Work Clock Solution

The solution to all of these problems was to patch the King itself. The idea was to move the King's wall clock away from the real clock of the machine and instead give it a virtual clock (a work clock) that ticks based on how much computational work the engine has done rather than how much real time has passed.

The nice thing about this approach is that we preserve the King's internal time management logic, but the passage of time as perceived by the engine is now independent of the machine it's running on. A faster computer will simply do the same amount of searching in less real time.

This patch became KingWCR. Rather than trying to achieve computational stability externally, we now have it built directly into the engine. There is no longer a need to calibrate individual machines, isolate CPUs, pin workers or disable turbo boost. With randomness controlled, we can get deterministic results across machines regardless of their speed or how busy they are.

## From King to Rook

Rook is a new chess engine written in Rust with the goal of faithfully simulating the Chessmaster personalities without being dependent on the original King engine. KingWCR was used as a reference in developing the specification and conformance tests for Rook.

In building Rook, I wanted to preserve the work clock as our solution to the calibration problem and have it built into the new engine from the beginning. See the Rook project for more details.

## Historical References

Some interesting posts by John Merlino on the history and development of the Chessmaster personalities:

- [Chessmaster 8000 — Personality Rating Process (2005)](https://forums.tomshardware.com/threads/chessmaster-8000-question.144666/)
- [Chessmaster 9000 — Ratings and CPU Performance (2003)](https://groups.google.com/g/rec.games.chess.computer/c/rmafKZJwoK4)
- [Chessmaster Personality Development (2011)](https://talkchess.com/viewtopic.php?t=40791)
- [One Ply Chess Engine — Lacey and the Origins of the Personalities (2011)](https://talkchess.com/viewtopic.php?start=10&t=40165)
- [The End of the Original Chessmaster Development Team (2021)](https://talkchess.com/viewtopic.php?p=901953)
- [The Merlino Papers — A Collection of Merlino's Forum Posts](https://www.chess.com/forum/view/general/how-strong-is-chessmaster-10th-edition?page=3)