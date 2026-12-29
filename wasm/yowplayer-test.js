import { createYowplayer } from './yowplayer.js'

const board = document.querySelector('#board')
const position = document.querySelector('#position')
const reset = document.querySelector('#reset')
const promotion = document.querySelector('#promotion')
const promotionControl = document.querySelector('#promotion-control')
const personality = document.querySelector('#personality')
const request = document.querySelector('#request')
const send = document.querySelector('#send')
const benchmark = document.querySelector('#benchmark')
const output = document.querySelector('#output')

const files = 'abcdefgh'
const startingRanks = ['rnbqkbnr', 'pppppppp', '', '', '', '', 'PPPPPPPP', 'RNBQKBNR']
const pieces = { p: '♟', n: '♞', b: '♝', r: '♜', q: '♛', k: '♚' }
const pieceNames = { p: 'pawn', n: 'knight', b: 'bishop', r: 'rook', q: 'queen', k: 'king' }
let boardPieces = new Map()
let ply = 0
let lastMove
let selectedSquare
let isBusy = false
let player

function readRequest() {
  const moveReq = JSON.parse(request.value)
  if (!moveReq || typeof moveReq !== 'object' || Array.isArray(moveReq)) {
    throw new Error('The move request must be a JSON object')
  }
  return moveReq
}

function showPosition(moveReq, focusedSquare) {
  const moves = moveReq.moves ?? []
  if (!Array.isArray(moves)) throw new Error('The move history must be an array')

  // Replay the coordinates for display. Yowplayer checks whether the moves are legal
  const nextBoard = new Map()
  for (const [row, rank] of startingRanks.entries()) {
    for (const [column, symbol] of [...rank].entries()) {
      const type = symbol.toLowerCase()
      const color = symbol === type ? 'b' : 'w'
      nextBoard.set(files[column] + (8 - row), { type, color })
    }
  }

  let latest
  for (const [index, coordinate] of moves.entries()) {
    if (typeof coordinate !== 'string' || !/^[a-h][1-8][a-h][1-8][qrbn]?$/.test(coordinate)) {
      throw new Error(`Invalid coordinate move at index ${index}`)
    }
    const from = coordinate.slice(0, 2)
    const to = coordinate.slice(2, 4)
    movePiece(nextBoard, from, to, coordinate[4])
    latest = { from, to }
  }

  boardPieces = nextBoard
  ply = moves.length
  lastMove = latest
  selectedSquare = undefined
  personality.value = moveReq.cmpName ?? ''
  renderBoard(focusedSquare)
}

function movePiece(pieces, from, to, promotionType) {
  const piece = pieces.get(from)
  if (!piece) throw new Error(`No piece on ${from} to display ${from}${to}`)

  // Display the rook move when the king castles
  const isCastle = piece.type === 'k' && /^e[18]$/.test(from) &&
    to[1] === from[1] && (to[0] === 'c' || to[0] === 'g')
  if (isCastle) {
    const isKingside = to[0] === 'g'
    const rookFrom = (isKingside ? 'h' : 'a') + from[1]
    const rookTo = (isKingside ? 'f' : 'd') + from[1]
    const rook = pieces.get(rookFrom)
    if (rook?.type === 'r') {
      pieces.delete(rookFrom)
      pieces.set(rookTo, rook)
    }
  }

  // An en passant capture removes the pawn beside the moving pawn
  const capturedSquare = to[0] + from[1]
  const captured = pieces.get(capturedSquare)
  const isEnPassant = piece.type === 'p' && from[0] !== to[0] &&
    !pieces.has(to) && captured?.type === 'p' && captured.color !== piece.color
  if (isEnPassant) pieces.delete(capturedSquare)

  pieces.delete(from)
  pieces.set(to, { ...piece, type: promotionType ?? piece.type })
}

function getTurn() {
  return ply % 2 === 0 ? 'w' : 'b'
}

function renderBoard(focusedSquare) {
  const turn = getTurn()
  const promotionFrom = turn === 'w' ? '7' : '2'
  const canPromote = boardPieces.get(selectedSquare)?.type === 'p' && selectedSquare[1] === promotionFrom
  promotionControl.hidden = !canPromote

  const squares = Array.from({ length: 64 }, (_, index) => {
    const row = Math.floor(index / 8)
    const column = index % 8
    const square = files[column] + (8 - row)
    const piece = boardPieces.get(square)
    const button = document.createElement('button')
    button.type = 'button'
    button.className = 'square'
    button.dataset.square = square
    button.classList.toggle('dark', (row + column) % 2 === 1)
    button.classList.toggle('white', piece?.color === 'w')
    button.classList.toggle('last', square === lastMove?.from || square === lastMove?.to)
    button.classList.toggle('selected', square === selectedSquare)
    button.setAttribute('aria-pressed', square === selectedSquare)

    let label = square
    if (piece) {
      const color = piece.color === 'w' ? 'white' : 'black'
      label = `${square}, ${color} ${pieceNames[piece.type]}`
      const symbol = document.createElement('span')
      symbol.className = 'piece'
      symbol.textContent = pieces[piece.type] + '\uFE0E'
      button.append(symbol)
    }
    button.setAttribute('aria-label', label)

    if (column === 0) addCoordinate(button, 'rank', 8 - row)
    if (row === 7) addCoordinate(button, 'file', files[column])
    return button
  })
  board.replaceChildren(...squares)
  if (focusedSquare) board.querySelector(`[data-square="${focusedSquare}"]`)?.focus({ preventScroll: true })

  const side = turn === 'w' ? 'White' : 'Black'
  position.textContent = `${side} to move`
}

function addCoordinate(button, className, value) {
  const label = document.createElement('span')
  label.className = `coordinate ${className}`
  label.textContent = value
  button.append(label)
}

function writeRequest(moveReq) {
  request.value = JSON.stringify(moveReq, null, 2)
}

function appendMove(moveReq, coordinateMove, focusedSquare) {
  const nextRequest = { ...moveReq, moves: [...(moveReq.moves ?? []), coordinateMove] }
  showPosition(nextRequest, focusedSquare)
  writeRequest(nextRequest)
}

function showRequestPosition() {
  try {
    showPosition(readRequest())
  } catch (error) {
    position.textContent = error.message
  }
}

board.onclick = ({ target }) => {
  const square = target.closest('[data-square]')?.dataset.square
  if (!square) return

  const turn = getTurn()
  const piece = boardPieces.get(square)
  if (selectedSquare && piece?.color !== turn) {
    try {
      const selectedPiece = boardPieces.get(selectedSquare)
      const promotionRank = turn === 'w' ? '8' : '1'
      const isPromotion = selectedPiece.type === 'p' && square[1] === promotionRank
      const promotionType = isPromotion ? promotion.value : ''
      const coordinate = selectedSquare + square + promotionType
      appendMove(readRequest(), coordinate, square)
    } catch (error) {
      position.textContent = error.message
    }
    return
  }

  if (square !== selectedSquare && piece?.color === turn) {
    selectedSquare = square
    promotion.value = 'q'
  } else {
    selectedSquare = undefined
  }
  renderBoard(square)
}

request.oninput = showRequestPosition

personality.onchange = () => {
  try {
    const moveReq = readRequest()
    moveReq.cmpName = personality.value
    writeRequest(moveReq)
  } catch (error) {
    position.textContent = error.message
  }
}

reset.onclick = () => {
  try {
    resetBoard(readRequest())
  } catch (error) {
    position.textContent = error.message
  }
}

function resetBoard(moveReq) {
  const initialRequest = { ...moveReq, moves: [] }
  showPosition(initialRequest)
  writeRequest(initialRequest)
}

function setBusy(value) {
  isBusy = value
  send.disabled = value
  benchmark.disabled = value
  reset.disabled = value
  request.readOnly = value
  board.inert = value
  promotion.disabled = value
  personality.disabled = value || personality.options.length === 1
}

send.onclick = async () => {
  setBusy(true)
  try {
    const moveReq = readRequest()
    showRequestPosition()
    output.textContent = 'Getting move…'
    const move = await player.getMove(moveReq)
    output.textContent = JSON.stringify(move, null, 2)
    if (move.err) {
      resetBoard(moveReq)
      position.textContent = 'Move request failed. Board reset'
      return
    }

    // Some diagnostic replies report analysis with no coordinate move to play
    if (move.coordinateMove) {
      try {
        appendMove(moveReq, move.coordinateMove)
      } catch (error) {
        position.textContent = error.message
      }
    }
  } catch (error) {
    output.textContent = error.message
  } finally {
    setBusy(false)
  }
}

benchmark.onclick = async () => {
  setBusy(true)
  try {
    output.textContent = 'Running benchmark…'
    const results = await player.benchmark()
    output.textContent = JSON.stringify(results, null, 2)
  } catch (error) {
    output.textContent = error.message
  } finally {
    setBusy(false)
  }
}

async function loadPersonalities() {
  const response = await fetch('./personalities.json')
  if (!response.ok) throw new Error(`Could not load personalities (HTTP ${response.status})`)
  const personalities = await response.json()
  for (const name of Object.keys(personalities).sort()) {
    const label = personalities[name].name || name
    personality.add(new Option(label, name))
  }
  personality.value = readRequest().cmpName ?? ''
  personality.disabled = isBusy
}

showRequestPosition()
loadPersonalities().catch(error => {
  personality.options[0].textContent = error.message
})

try {
  player = await createYowplayer()
  window.yowplayer = player
  output.textContent = 'Ready'
  send.disabled = false
  benchmark.disabled = false
} catch (error) {
  output.textContent = error.message
}
