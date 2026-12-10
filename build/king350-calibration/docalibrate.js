const { execFile } = require('node:child_process')
const { promisify } = require('node:util')
const { groups, positions } = require('./fixtures.json')
const initialClocks = require('../calibrations/clockTimes.json')

const run = promisify(execFile)
const clockStep = 50
const maxTrials = 16

async function search(cmpName, moves, clockTime) {
  const request = { cmpName, moves, clockTime, randomIsOff: true }
  const { stdout } = await run('./kingctl', ['move', '--skip-book', JSON.stringify(request)])
  const move = JSON.parse(stdout)
  if (move.err || move.warning || move.type !== 'engine' || !Number.isSafeInteger(move.id) || move.id < 1) {
    throw new Error(`${cmpName} at clock ${clockTime}: ${move.err || move.warning || 'no search ID returned'}`)
  }
  return move.id
}

async function scoreClock(probes, clockTime) {
  const score = { clockTime, exact: 0, under: 0, over: 0 }

  try {
    for (const { cmpName, moves, targetId } of probes) {
      const searchId = await search(cmpName, moves, clockTime)
      if (searchId === targetId) {
        score.exact++
      } else if (searchId < targetId) {
        score.under++
      } else {
        score.over++
      }
      process.stderr.write('*')
    }
  } finally {
    process.stderr.write('\n')
  }
  return score
}

async function calibrateGroup(group, targets) {
  const probes = Object.entries(targets).flatMap(([cmpName, ids]) =>
    ids.map((targetId, index) => ({ cmpName, targetId, moves: positions[index] }))
  )
  const results = []
  let clock = initialClocks[group]
  let lowerClock = 0
  let upperClock = 0

  // Widen the search until both sides are measured, then narrow it in steps of 50
  for (let trial = 0; trial < maxTrials; trial++) {
    console.error(`${group} ${clock}: running ${probes.length} searches`)
    const score = await scoreClock(probes, clock)
    results.push(score)
    console.error(`${group} ${clock}: ${score.exact} exact, ${score.under} under, ${score.over} over`)

    if (score.under > score.over) {
      lowerClock = clock
    } else if (score.over > score.under) {
      upperClock = clock
    } else {
      break
    }

    if (lowerClock && upperClock) {
      if (upperClock - lowerClock <= clockStep) break
      clock = Math.round((lowerClock + upperClock) / (2 * clockStep)) * clockStep
    } else if (lowerClock) {
      clock = Math.ceil((clock * 1.5) / clockStep) * clockStep
    } else {
      if (clock === clockStep) break
      clock = Math.max(clockStep, Math.floor(clock / (1.5 * clockStep)) * clockStep)
    }
  }

  // The historical calibrator picked the safest of the four most accurate clocks
  const [best] = results.sort((a, b) => b.exact - a.exact).slice(0, 4)
    .sort((a, b) => a.over - b.over || b.exact - a.exact || a.clockTime - b.clockTime)
  if (best.exact === 0) {
    throw new Error(`${group}: no matching search IDs found at the measured clocks`)
  }
  console.error(`${group}: selected ${best.clockTime}`)
  return best.clockTime
}

async function main() {
  const clocks = {}
  for (const [group, targets] of Object.entries(groups)) {
    clocks[group] = await calibrateGroup(group, targets)
  }
  console.log(JSON.stringify(clocks, null, 2))
}

main().catch(error => {
  console.error(error.message)
  process.exitCode = 1
})
