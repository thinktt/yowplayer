const { execFile } = require('node:child_process')
const { promisify } = require('node:util')
const { groups, positions } = require('./fixtures.json')

const run = promisify(execFile)
const stopClock = 3500000
const maxRuns = 80
const probeEnv = { ...process.env, ENGINE_MOVE_TIMEOUT: '4m' }

async function search(cmpName, moves, clockTime, stopId = 0) {
  const request = { cmpName, moves, stopId, clockTime, randomIsOff: true }
  const { stdout } = await run('./kingctl', ['move', '--skip-book', JSON.stringify(request)], { env: probeEnv })
  const move = JSON.parse(stdout)
  if (move.err || move.warning || move.type !== 'engine' || !Number.isSafeInteger(move.id) || move.id < 1) {
    throw new Error(`${cmpName} at clock ${clockTime}: ${move.err || move.warning || 'no search ID returned'}`)
  }
  return move
}

async function runPositions(cmpName, clockTime, stopTargets = []) {
  const moves = []
  try {
    for (const [index, position] of positions.entries()) {
      const stopId = stopTargets[index]?.id ?? 0
      moves.push(await search(cmpName, position, clockTime, stopId))
      process.stderr.write('*')
    }
  } finally {
    process.stderr.write('\n')
  }
  return moves
}

function sum(values, key) {
  return values.reduce((total, value) => total + Number(value[key] || 0), 0)
}

function getAverageMoveTime(moves) {
  return Math.round(sum(moves, 'time') / Math.max(moves.length, 1))
}

function getAccuracyStats(moves, targetMoves) {
  let discrepancyCount = 0
  let highCount = 0
  let lowCount = 0
  let desperados = 0
  let realMoveAccurate = 0

  for (const [index, move] of moves.entries()) {
    const targetMove = targetMoves[index]
    if (targetMove.id && move.id !== targetMove.id) discrepancyCount++
    if (targetMove.id && move.id > targetMove.id) highCount++
    if (move.id < targetMove.id) lowCount++
    if (move.id > targetMove.id && move.eval < -500) desperados++
    if (targetMove.id !== move.id && targetMove.algebraMove === move.algebraMove) realMoveAccurate++
  }

  const count = moves.length || 1
  return {
    averageTime: getAverageMoveTime(moves),
    idAccuracy: Math.round(((count - discrepancyCount) / count) * 100),
    realAccuracy: Math.round(((count - (discrepancyCount - realMoveAccurate)) / count) * 100),
    underAccuracy: Math.round(((count - (discrepancyCount - lowCount)) / count) * 100),
    highCount,
    lowCount,
    desperados,
  }
}

function getRunSum(runs, clockTime) {
  const count = runs.length || 1
  return {
    clockTime,
    idAccuracy: Math.round(sum(runs, 'idAccuracy') / count),
    realAccuracy: Math.round(sum(runs, 'realAccuracy') / count),
    underAccuracy: Math.round(sum(runs, 'underAccuracy') / count),
    highCount: sum(runs, 'highCount'),
    lowCount: sum(runs, 'lowCount'),
    desperados: sum(runs, 'desperados'),
    averageTime: Math.round(sum(runs, 'averageTime') / count),
  }
}

function classifyGroupRun(run) {
  if (run.idAccuracy === 100) return { kind: 'match', run }
  if (run.highCount === 0) return { kind: 'low', run }
  return { kind: 'high', run }
}

function compareSafetyFirst(a, b) {
  return b.realAccuracy - a.realAccuracy
    || b.idAccuracy - a.idAccuracy
    || a.highCount - b.highCount
    || a.clockTime - b.clockTime
}

function selectGroupClock(runs) {
  const sortedRuns = runs.slice().sort((a, b) => a.idAccuracy - b.idAccuracy)
  const topAccurateRuns = sortedRuns.slice(-4)
  const topAccurateByUnder = topAccurateRuns.slice().sort((a, b) => a.underAccuracy - b.underAccuracy)
  const safetyCandidates = runs.filter(run => run.underAccuracy >= 98 && run.highCount <= 3)
  return safetyCandidates.sort(compareSafetyFirst)[0] || topAccurateByUnder.at(-1)
}

async function measureStopTimes(personalities, group) {
  console.error(`Phase 1/3: Finding initial clock estimate from stop-ID observations (${group})`)
  const stopMoves = new Map()
  let averageTimeSum = 0
  for (const [cmpName, targets] of personalities) {
    process.stderr.write(`Measuring ${cmpName} `)
    const moves = await runPositions(cmpName, stopClock, targets)
    const averageTime = getAverageMoveTime(moves)
    stopMoves.set(cmpName, moves)
    averageTimeSum += averageTime
    console.error(`${cmpName}: average stop time ${averageTime}`)
  }
  return { stopMoves, averageStopTime: averageTimeSum / personalities.length }
}

async function crankDown(personalities, stopMoves, initialClock, { refinedGrains, refineHighClock }) {
  let clockTimeSum = 0
  for (const [cmpName] of personalities) {
    let clockTime = initialClock
    const targets = stopMoves.get(cmpName)
    for (const [index, position] of positions.entries()) {
      const targetId = targets[index].id
      const result = await refineHighClock({
        startClock: clockTime,
        grains: refinedGrains(clockTime),
        evaluate: async candidateClock => {
          const move = await search(cmpName, position, candidateClock)
          let kind = 'high'
          if (move.id === targetId) {
            kind = 'match'
          } else if (move.id < targetId || move.eval < -500) {
            kind = 'low'
          }
          console.error(`${cmpName}: ${move.id} vs ${targetId} ${kind.toUpperCase()} @ ${candidateClock}`)
          return { kind, move }
        },
      })
      clockTime = result.clockTime
    }
    clockTimeSum += clockTime
  }
  return Math.round(clockTimeSum / personalities.length)
}

async function scoreGroupClock(personalities, clockTime) {
  const runs = []
  for (const [cmpName, targets] of personalities) {
    process.stderr.write(`Running ${cmpName} @ ${clockTime} `)
    const moves = await runPositions(cmpName, clockTime)
    runs.push(getAccuracyStats(moves, targets))
  }
  return getRunSum(runs, clockTime)
}

async function calibrateGroup(group, targets, strategy) {
  const personalities = Object.entries(targets)
  const { stopMoves, averageStopTime } = await measureStopTimes(personalities, group)
  const initialClock = strategy.refinedInitialClock(averageStopTime)

  console.error(`Phase 2/3: Cranking down per-position clocks (${group}) from ${initialClock}`)
  const startClock = await crankDown(personalities, stopMoves, initialClock, strategy)

  console.error(`Phase 3/3: Finding the best group clock time (${group}) from ${startClock}`)
  const runs = new Map()
  let attemptedRuns = 0
  await strategy.refineHighClock({
    startClock,
    grains: strategy.refinedGrains(startClock),
    evaluate: async clockTime => {
      if (attemptedRuns >= maxRuns) {
        throw new Error(`Refined calibration reached max-runs=${maxRuns} before finding a low-side bracket`)
      }
      attemptedRuns++
      if (!runs.has(clockTime)) {
        const run = await scoreGroupClock(personalities, clockTime)
        console.error(`${group} clock=${clockTime} ${run.idAccuracy}/${run.realAccuracy}/${run.underAccuracy} high=${run.highCount} low=${run.lowCount}`)
        runs.set(clockTime, run)
      }
      return classifyGroupRun(runs.get(clockTime))
    },
  })

  const best = selectGroupClock([...runs.values()])
  console.error(`Picked ${group} clockTime: ${best.clockTime}`)
  return best.clockTime
}

async function main() {
  const strategy = await import('./refined-strategy.mjs')
  const clocks = {}
  for (const [group, targets] of Object.entries(groups)) {
    clocks[group] = await calibrateGroup(group, targets, strategy)
  }
  console.log(JSON.stringify(clocks, null, 2))
}

main().catch(error => {
  console.error(error.message)
  process.exitCode = 1
})
