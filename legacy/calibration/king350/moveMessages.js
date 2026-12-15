// Send calibration probes to tagged King350 workers over JetStream and match their replies
// When run directly, clear the temporary queue for this calibration run

const { randomBytes } = require('node:crypto')
const { connect, StringCodec } = require('nats')

const codec = StringCodec()
const pending = new Map()
const requestPrefix = randomBytes(6).toString('hex')
const replyTimeout = 10 * 60_000
const requestStream = 'move-req-stream'
const responseStream = 'move-res-stream'

let connection
let jetstream
let workerTag
let sequence = 0

async function connectToNats() {
  workerTag = process.env.KING350_CALIBRATION_TAG
  if (!/^yowking-king350-calibration-[a-z0-9-]+$/.test(workerTag || '')) {
    throw new Error('Run the calibration from task calibrate:king350 to use a dedicated worker tag')
  }
  const token = process.env.NATS_TOKEN
  if (!token) throw new Error('NATS_TOKEN is required for King350 calibration')
  connection = await connect({ servers: process.env.NATS_URL || 'nats:4222', token })
  connection.closed().then(error => rejectPending(error || new Error('NATS connection closed')))
  return connection.jetstreamManager()
}

function isMissing(error) {
  return String(error.code) === '404'
}

async function init() {
  const manager = await connectToNats()
  const deadline = Date.now() + 30_000
  while (true) {
    try {
      await manager.consumers.info(requestStream, `kingworkers-${workerTag}`)
      break
    } catch (error) {
      if (!isMissing(error)) throw error
      if (Date.now() >= deadline) {
        throw new Error(`No King350 workers are listening on move-req.${workerTag}`)
      }
      await new Promise(resolve => setTimeout(resolve, 250))
    }
  }

  jetstream = connection.jetstream()
  connection.subscribe(`move-res.${workerTag}`, {
    callback(error, message) {
      if (error) {
        rejectPending(error)
        return
      }

      let move
      try {
        move = JSON.parse(codec.decode(message.data))
      } catch (error) {
        rejectPending(error)
        return
      }

      const request = pending.get(move.gameId)
      if (!request) return
      if (move.err || move.warning || move.type !== 'engine' || !Number.isSafeInteger(move.id) || move.id < 1) {
        request.reject(new Error(move.err || move.warning || 'King350 returned no search ID'))
        return
      }
      move.time ??= 0
      move.eval ??= 0
      request.resolve(move)
    },
  })
  await connection.flush()
}

function rejectPending(error) {
  for (const request of pending.values()) {
    request.reject(error)
  }
}

function getMove(settings) {
  const { moves, cmpName, stopId, clockTime, randomIsOff, shouldSkipBook } = settings
  if (!Number.isSafeInteger(clockTime) || clockTime < 1) {
    return Promise.reject(new Error(`${cmpName}: calibration clock must be positive (got ${clockTime})`))
  }

  const gameId = requestPrefix + ++sequence
  const request = {
    moves,
    cmpName: cmpName.replace(/^JW/, 'Josh'),
    gameId,
    workerTag,
    apiTag: workerTag,
    stopId: stopId ?? 0,
    clockTime,
    randomIsOff,
    shouldSkipBook,
  }

  return new Promise((resolve, reject) => {
    const finish = (complete, value) => {
      clearTimeout(timer)
      pending.delete(gameId)
      complete(value)
    }
    const fail = error => finish(reject, new Error(`${cmpName} at clock ${clockTime}: ${error.message}`))
    const timer = setTimeout(() => fail(new Error('Timed out waiting for the worker')), replyTimeout)
    pending.set(gameId, { resolve: move => finish(resolve, move), reject: fail })
    jetstream.publish(`move-req.${workerTag}`, codec.encode(JSON.stringify(request))).catch(fail)
  })
}

async function close() {
  rejectPending(new Error('Calibration connection closed'))
  if (connection) await connection.close()
}

async function clearCalibrationQueue() {
  try {
    const manager = await connectToNats()
    for (const [stream, subject] of [[requestStream, 'move-req'], [responseStream, 'move-res']]) {
      try {
        await manager.streams.purge(stream, { filter: `${subject}.${workerTag}` })
      } catch (error) {
        if (!isMissing(error)) throw error
      }
    }
    try {
      await manager.consumers.delete(requestStream, `kingworkers-${workerTag}`)
    } catch (error) {
      if (!isMissing(error)) throw error
    }
  } finally {
    await close()
  }
}

if (require.main === module) {
  clearCalibrationQueue().catch(error => {
    console.error(error.message)
    process.exitCode = 1
  })
}

module.exports = { getMove, init, close }
