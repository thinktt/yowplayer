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

  return {
    async getMove(moveReq) {
      const request = structuredClone(moveReq)
      return sendCommand({ command: 'move', moveReq: request })
    },

    async setLogging(mode) {
      await sendCommand({ command: 'setLogging', mode })
    },

    terminate() {
      closeWorker(new Error('Yowplayer has been terminated'))
    },
  }
}
