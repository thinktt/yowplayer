export async function createYowplayer() {
  const workerURL = new URL('./yowplayer-worker.js', import.meta.url)
  const worker = new Worker(workerURL, { type: 'module' })
  let pendingReply
  let workerError
  let queue = Promise.resolve()

  function closeWorker(error) {
    if (workerError) return

    workerError = error
    worker.terminate()
    if (pendingReply) {
      pendingReply.reject(error)
      pendingReply = undefined
    }
  }

  worker.onmessage = ({ data }) => {
    if (!pendingReply) return

    const reply = pendingReply
    pendingReply = undefined
    if (data.error) {
      reply.reject(new Error(data.error))
      return
    }
    reply.resolve(data)
  }

  worker.onerror = ({ message }) => {
    closeWorker(new Error(message || 'Yowplayer worker failed'))
  }
  worker.onmessageerror = () => {
    closeWorker(new Error('Could not read the Yowplayer worker reply'))
  }

  // Wait for Go to load its assets and register the worker handlers
  try {
    const ready = await new Promise((resolve, reject) => {
      pendingReply = { resolve, reject }
    })
    if (!ready.ready) throw new Error('Expected Yowplayer to send ready')
  } catch (error) {
    closeWorker(error)
    throw error
  }

  function sendCommand(message) {
    // Send one command at a time so the next reply belongs to that command
    const response = queue.then(() => {
      if (workerError) throw workerError

      return new Promise((resolve, reject) => {
        pendingReply = { resolve, reject }
        try {
          worker.postMessage(message)
        } catch (error) {
          pendingReply = undefined
          reject(error)
        }
      })
    })

    // A failed command should leave the queue usable
    queue = response.catch(() => {})
    return response
  }

  async function getMove(moveReq) {
    const request = structuredClone(moveReq)
    return sendCommand({ command: 'move', moveReq: request })
  }

  return {
    getMove,

    async setLogging(mode) {
      await sendCommand({ command: 'setLogging', mode })
    },

    async benchmark() {
      const gameSeed = 12345
      const results = []

      for (const position of benchmarkPositions) {
        const moveReq = { ...position, gameSeed }
        const start = performance.now()
        const move = await getMove(moveReq)
        const elapsed = performance.now() - start
        if (move.err) throw new Error(`${position.gameId}: ${move.err}`)

        const { type, coordinateMove, searchId, workTime, realTime } = move
        const result = {
          gameId: position.gameId,
          cmpName: position.cmpName,
          type,
          coordinateMove,
          searchId,
          workTime,
          realTime,
        }
        // Timing includes fetching and loading the book if it is uncached
        if (type === 'book') result.bookLookupMs = elapsed
        results.push(result)
      }
      return results
    },

    terminate() {
      closeWorker(new Error('Yowplayer has been terminated'))
    },
  }
}

const benchmarkPositions = [
  {
    gameId: 'book-opening',
    cmpName: 'Wizard',
    moves: ['e2e4'],
  },
  // Engine positions from king-spec's Rook profiling workloads
  {
    gameId: 'profile-49',
    cmpName: 'Morphy',
    moves: [
      'e2e4', 'e7e5', 'f2f4', 'e5f4', 'f1c4', 'd8h4', 'e1f1', 'b7b5',
      'c4b5', 'g8f6', 'g1f3', 'h4h6', 'd2d3', 'f6h5', 'f3h4', 'h6g5',
      'h4f5', 'c7c6', 'g2g4', 'h5f6', 'h1g1', 'c6b5', 'h2h4', 'g5g6',
      'h4h5', 'g6g5', 'd1f3', 'f6g8', 'c1f4', 'g5f6', 'b1c3', 'f8c5',
      'c3d5', 'f6b2',
    ],
  },
  {
    gameId: 'profile-52',
    cmpName: 'Wizard',
    moves: [
      'd2d4', 'b7b6', 'c1f4', 'e7e6', 'g1f3', 'c8b7', 'e2e3', 'b7c6',
      'f1d3', 'f8b4', 'c2c3', 'b4a5', 'b2b4', 'g8e7', 'b4a5', 'd8c8',
    ],
  },
]
