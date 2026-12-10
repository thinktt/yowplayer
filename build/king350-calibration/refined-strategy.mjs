const NICE_MULTIPLIERS = [1, 2, 5, 10];

export function refinedInitialClock(averageStopTime, movesPerGame = 40, headroom = 1.5) {
  return Math.max(1, Math.round(averageStopTime * movesPerGame * headroom));
}

export function niceStep(value) {
  if (!Number.isFinite(value) || value <= 1) return 1;

  const magnitude = 10 ** Math.floor(Math.log10(value));
  const candidates = NICE_MULTIPLIERS.map((multiplier) => multiplier * magnitude);
  return candidates.reduce((closest, candidate) => (
    Math.abs(candidate - value) < Math.abs(closest - value) ? candidate : closest
  ));
}

export function refinedGrains(initialClock) {
  const rawGrains = [initialClock * 0.05, initialClock * 0.01, initialClock * 0.002];
  const grains = [];

  for (const rawGrain of rawGrains) {
    const grain = niceStep(rawGrain);
    if (!grains.includes(grain)) grains.push(grain);
  }

  return grains.sort((a, b) => b - a);
}

// Evaluate from the high side of the bracket. If exact matching is unavailable,
// retain the first low-side clock so calibration remains conservative.
export async function refineHighClock({ startClock, grains, evaluate }) {
  const attempts = [];
  let upperClock = startClock;
  let result = await evaluate(upperClock);
  attempts.push({ clockTime: upperClock, ...result });

  if (result.kind !== "high") {
    return { clockTime: upperClock, result, attempts, refined: false };
  }

  for (const grain of grains) {
    let lowerClock = null;

    while (lowerClock === null) {
      const candidate = upperClock - grain;
      if (candidate < 1) {
        throw new Error(`Clock search crossed below 1 while refining from ${upperClock} by ${grain}`);
      }

      result = await evaluate(candidate);
      attempts.push({ clockTime: candidate, ...result });

      if (result.kind === "match") {
        return { clockTime: candidate, result, attempts, refined: true };
      }
      if (result.kind === "high") {
        upperClock = candidate;
        continue;
      }

      lowerClock = candidate;
    }

    if (grain === grains.at(-1)) {
      return { clockTime: lowerClock, result, attempts, refined: true };
    }
  }

  throw new Error("Refined clock search finished without a low-side result");
}
