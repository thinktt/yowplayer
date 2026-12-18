package books

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sync"

	chess "github.com/corentings/chess/v2"
	"github.com/thinktt/yowking/pkg/models"
)

// BookMove mirrors the useful polyglot fields for regression/testing.
type BookMove struct {
	Move   string
	Weight uint16
}

const booksDir = "books"

var ErrNoBookMove = errors.New("no book move")

var cachedBooks = make(map[string]*chess.PolyglotBook)
var bookCacheLock sync.Mutex

// GetMove applies the provided move list and returns a weighted-random move from the named book.
func GetMove(moves []string, bookName string, moveSeed uint32) (models.MoveData, error) {
	move, err := HeavyMoveFromMoves(moves, bookName, moveSeed)
	if err != nil {
		errStr := err.Error()
		return models.MoveData{Err: &errStr}, err
	}

	return models.MoveData{
		CoordinateMove: move,
		WillAcceptDraw: false,
		Type:           "book",
	}, nil
}

func HeavyMoveFromMoves(moves []string, bookName string, moveSeed uint32) (string, error) {
	fen, err := FENFromMoves(moves)
	if err != nil {
		return "", err
	}
	return HeavyMoveFromFEN(fen, bookName, moveSeed)
}

// FENFromMoves applies a move list from the initial position and returns the resulting FEN.
func FENFromMoves(moves []string) (string, error) {
	g := chess.NewGame()
	for i, s := range moves {
		if err := g.PushNotationMove(s, chess.UCINotation{}, nil); err != nil {
			return "", fmt.Errorf("apply move %d (%q): %w", i+1, s, err)
		}
	}
	return g.FEN(), nil
}

// HeavyMoveFromFEN selects a weighted-random move, ignoring zero-weight entries.
func HeavyMoveFromFEN(fen, bookName string, moveSeed uint32) (string, error) {
	bookMoves, err := GetAllBookMoves(fen, bookName)
	if err != nil {
		return "", err
	}
	if len(bookMoves) == 0 {
		return "", ErrNoBookMove
	}

	weighted := make([]string, 0)
	for _, m := range bookMoves {
		for i := uint16(0); i < m.Weight; i++ {
			weighted = append(weighted, m.Move)
		}
	}
	if len(weighted) == 0 {
		return "", ErrNoBookMove
	}

	r := rand.New(rand.NewSource(int64(moveSeed)))
	return weighted[r.Intn(len(weighted))], nil
}

// GetAllBookMoves returns all moves in the named book for the FEN.
func GetAllBookMoves(fen, bookName string) ([]BookMove, error) {
	book, err := getBook(bookName)
	if err != nil {
		return nil, err
	}

	hasher := chess.NewChessHasher()
	hashHex, err := hasher.HashPosition(fen)
	if err != nil {
		return nil, fmt.Errorf("hash fen: %w", err)
	}

	entries := book.FindMoves(chess.ZobristHashToUint64(hashHex))
	moves := make([]BookMove, 0, len(entries))
	for _, entry := range entries {
		moveStr, err := polyglotEntryToUCIMove(entry)
		if err != nil {
			return nil, err
		}
		moves = append(moves, BookMove{
			Move:   moveStr,
			Weight: entry.Weight,
		})
	}

	return moves, nil
}

func getBook(bookName string) (*chess.PolyglotBook, error) {
	bookCacheLock.Lock()
	defer bookCacheLock.Unlock()

	book, isCached := cachedBooks[bookName]
	if isCached {
		return book, nil
	}

	bookPath := filepath.Join(booksDir, bookName)

	f, err := os.Open(bookPath)
	if err != nil {
		return nil, fmt.Errorf("open polyglot book %q: %w", bookPath, err)
	}
	defer f.Close()

	book, err = chess.LoadFromReader(f)
	if err != nil {
		return nil, fmt.Errorf("load polyglot book %q: %w", bookPath, err)
	}
	cachedBooks[bookName] = book
	return book, nil
}

func polyglotEntryToUCIMove(entry chess.PolyglotEntry) (string, error) {
	pm := chess.DecodeMove(entry.Move)
	move := pm.ToMove()

	from := move.S1().String()
	to := move.S2().String()
	if from == "" || to == "" {
		return "", fmt.Errorf("decode polyglot move %#x", entry.Move)
	}

	uci := from + to
	switch move.Promo() {
	case chess.Knight:
		uci += "n"
	case chess.Bishop:
		uci += "b"
	case chess.Rook:
		uci += "r"
	case chess.Queen:
		uci += "q"
	}

	return uci, nil
}
