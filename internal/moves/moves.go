package moves

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"runtime"

	"github.com/sirupsen/logrus"
	"github.com/thinktt/yowking/internal/books"
	"github.com/thinktt/yowking/internal/engine"
	"github.com/thinktt/yowking/pkg/models"
	"github.com/thinktt/yowking/pkg/personalities"
)

// rookVersion matches the release pinned by task import:rook
const rookVersion = "1.0.0"

// HandleMoveReq resolves a move request via book lookup first, then engine fallback.
func HandleMoveReq(moveReq models.MoveReq) (models.MoveData, error) {
	logContext := logrus.WithFields(logrus.Fields{
		"gameId": moveReq.GameId,
		"moveNo": len(moveReq.Moves),
	})

	cmp, ok := personalities.CmpMap[moveReq.CmpName]
	if !ok {
		errMsg := fmt.Sprintf("%s is not a valid personality", moveReq.CmpName)
		logContext.Error(errMsg)
		return models.MoveData{Err: &errMsg}, nil
	}
	logContext.Println("playing as", cmp.Name, "using book", cmp.Book)

	moveSeed := deriveMoveSeed(moveReq.GameSeed, len(moveReq.Moves))
	platform := runtime.GOOS + "/" + runtime.GOARCH

	if moveReq.ShouldSkipBook {
		logContext.Println("shouldSkipBook is set, skipping book check")
	} else {
		bookMove, err := books.GetMove(moveReq.Moves, cmp.Book, moveSeed)
		if err == nil {
			bookMove.BookName = cmp.Book
			bookMove.Platform = platform
			bookMove.GameId = moveReq.GameId
			bookMove.WorkerTag = moveReq.WorkerTag
			logContext.Println("book move found:", bookMove.CoordinateMove)
			return bookMove, nil
		}
		logContext.Println("no book move found, sending move to engine")
	}

	settings := moveReq
	settings.CmpVals = cmp.Vals
	if moveReq.ClockTime == 0 {
		settings.ClockTime = personalities.GetClockTime(cmp)
		logContext.Println("using calibrated clock time:", settings.ClockTime)
	} else {
		logContext.Println("using manual clock time:", settings.ClockTime)
	}

	moveData, err := engine.GetMove(settings, moveSeed)
	if err != nil {
		logContext.Error("There was ane error getting the move: ", err)
		return models.MoveData{}, err
	}

	if moveData.Err != nil {
		logContext.Error(*moveData.Err)
		return moveData, nil
	}

	moveData.WillAcceptDraw = personalities.GetDrawEval(moveData.Eval, settings)
	moveData.Type = "engine"
	moveData.Platform = platform
	moveData.Engine = "rook"
	moveData.EngineVersion = rookVersion
	moveData.GameId = moveReq.GameId
	moveData.WorkerTag = moveReq.WorkerTag

	logContext.Println("move received from engine:", moveData.CoordinateMove)
	return moveData, nil
}

func deriveMoveSeed(gameSeed *uint32, ply int) uint32 {
	// Only requests without a game seed get a fresh seed. Zero is a valid game seed
	if gameSeed == nil {
		var seed [4]byte
		rand.Read(seed[:])
		return binary.BigEndian.Uint32(seed[:])
	}

	// SplitMix64 spreads nearby game seeds and plies evenly across the seed range
	// with less work than SHA-256. Keep this stable for replay
	x := uint64(*gameSeed)<<32 | uint64(uint32(ply))
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	x ^= x >> 31

	return uint32(x)
}
