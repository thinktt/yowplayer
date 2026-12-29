//go:build js && wasm

package main

import (
	"encoding/json"
	"os"
	"strconv"
	"syscall/js"

	"github.com/thinktt/yowking/internal/moves"
	"github.com/thinktt/yowking/pkg/models"
	"github.com/thinktt/yowking/pkg/personalities"
)

func main() {
	err := personalities.Load()
	if err != nil {
		js.Global().Call("postMessage", map[string]any{"error": err.Error()})
		return
	}

	requests := make(chan string, 1)
	acceptMove := js.FuncOf(func(_ js.Value, args []js.Value) any {
		request := args[0].String()
		select {
		case requests <- request:
			return true
		default:
			return false
		}
	})
	defer acceptMove.Release()
	js.Global().Set("acceptYowplayerMove", acceptMove)

	setEngineLogging := js.FuncOf(func(_ js.Value, args []js.Value) any {
		isEnabled := args[0].Bool()
		value := strconv.FormatBool(isEnabled)
		err := os.Setenv("SHOULD_LOG_ENGINE", value)
		if err != nil {
			return err.Error()
		}
		return nil
	})
	defer setEngineLogging.Release()
	js.Global().Set("setYowplayerEngineLogging", setEngineLogging)

	js.Global().Call("postMessage", map[string]any{"ready": true})

	// Run one request at a time and let the JS callback return immediately
	for request := range requests {
		move := getMove(request)
		reply, err := json.Marshal(move)
		if err != nil {
			js.Global().Call("postMessage", map[string]any{"error": err.Error()})
			continue
		}
		js.Global().Call("sendYowplayerMove", string(reply))
	}
}

func getMove(request string) models.MoveData {
	var moveReq models.MoveReq
	err := json.Unmarshal([]byte(request), &moveReq)
	if err != nil {
		message := err.Error()
		return models.MoveData{Err: &message}
	}

	move, err := moves.HandleMoveReq(moveReq)
	if err != nil {
		message := err.Error()
		move.Err = &message
	}
	move.GameId = moveReq.GameId
	move.Index = len(moveReq.Moves)
	return move
}
