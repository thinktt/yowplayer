// Load Go's browser runtime helper
import './wasm_exec.js'

const go = new Go()

// Keep a logger for this script even when Yowplayer's logs are muted
const workerLogger = console.log.bind(console)

// Go calls this when it has a move to send back to the page
self.sendYowplayerMove = (replyJSON) => {
  const reply = JSON.parse(replyJSON)
  self.postMessage(reply)
}

self.onmessage = ({ data }) => {
  // We can accept move requests once Go has set up its handler
  const isReady = typeof self.acceptYowplayerMove === 'function'
  if (!isReady) {
    self.postMessage({ error: 'Yowplayer is not ready' })
    return
  }

  switch (data?.command) {
    case 'move':
      sendMove(data.moveReq)
      return
    case 'setLogging':
      setLogging(data.mode)
      return
    default:
      self.postMessage({ error: 'Unknown Yowplayer worker command' })
  }
}

function sendMove(moveReq) {
  if (!moveReq || typeof moveReq !== 'object' || Array.isArray(moveReq)) {
    self.postMessage({ error: 'The move command requires a moveReq object' })
    return
  }

  // Pass the page's request to yowPlayer and check whether it was queued
  const requestJSON = JSON.stringify(moveReq)
  const isAccepted = self.acceptYowplayerMove(requestJSON)

  // Yowplayer processes one move at a time and can queue one more before reporting busy
  if (!isAccepted) self.postMessage({ error: 'Yowplayer is busy' })
}

function setLogging(mode) {
  const isKnownMode = ['off', 'normal', 'engine'].includes(mode)
  if (!isKnownMode) {
    self.postMessage({ error: 'Logging mode must be off, normal, or engine' })
    return
  }

  const hasEngineLogs = mode === 'engine'
  const error = self.setYowplayerEngineLogging(hasEngineLogs)
  if (error) {
    self.postMessage({ error })
    return
  }

  // The Go runtime sends its console output through console.log
  if (mode === 'off') {
    console.log = () => {}
  } else {
    console.log = workerLogger
  }
  self.postMessage({ loggingMode: mode })
}

try {
  // Fetch the Yowplayer binary from beside this script and load it into Go's runtime
  const wasmURL = new URL('./yowplayer.wasm', import.meta.url)
  const wasmResponse = await fetch(wasmURL)
  const { instance } = await WebAssembly.instantiateStreaming(wasmResponse, go.importObject)

  // Run cmd/wasmworker/main.go while this worker is alive
  // Go loads the assets, registers its handlers, then tells the page it's ready
  await go.run(instance)
} catch (error) {
  self.postMessage({ error: error.message })
}
