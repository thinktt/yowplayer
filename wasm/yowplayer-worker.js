import './wasm_exec.js'

const go = new Go()

self.sendYowplayerMove = (reply) => {
  self.postMessage(JSON.parse(reply))
}

self.onmessage = ({ data }) => {
  if (typeof self.acceptYowplayerMove !== 'function') {
    self.postMessage({ error: 'Yowplayer is not ready' })
    return
  }

  const isAccepted = self.acceptYowplayerMove(JSON.stringify(data))
  if (!isAccepted) self.postMessage({ error: 'Yowplayer is busy' })
}

try {
  const url = new URL('./yowplayer.wasm', import.meta.url)
  const { instance } = await WebAssembly.instantiateStreaming(fetch(url), go.importObject)
  await go.run(instance)
} catch (error) {
  self.postMessage({ error: error.message })
}
