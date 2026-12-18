package books

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFENFromMovesAppliesUCIMoves(t *testing.T) {
	moves := []string{"d2d4", "b8c6", "c2c4", "b7b5", "c4b5"}
	fen, err := FENFromMoves(moves)
	if err != nil {
		t.Fatal(err)
	}

	want := "r1bqkbnr/p1pppppp/2n5/1P6/3P4/8/PP2PPPP/RNBQKBNR b KQkq - 0 3"
	if fen != want {
		t.Fatalf("FENFromMoves() = %q, want %q", fen, want)
	}
}

func TestFENFromMovesRejectsInvalidUCIMoves(t *testing.T) {
	for _, move := range []string{"e4", "e2e5"} {
		t.Run(move, func(t *testing.T) {
			if _, err := FENFromMoves([]string{move}); err == nil {
				t.Fatalf("expected %q to be rejected", move)
			}
		})
	}
}

func TestGetBookReusesDecodedBook(t *testing.T) {
	t.Chdir(t.TempDir())
	const bookName = "lazy-cache-test.bin"
	t.Cleanup(func() { delete(cachedBooks, bookName) })

	if _, err := getBook(bookName); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected a missing book error, got %v", err)
	}
	if err := os.Mkdir(booksDir, 0o700); err != nil {
		t.Fatal(err)
	}
	bookPath := filepath.Join(booksDir, bookName)
	if err := os.WriteFile(bookPath, make([]byte, 16), 0o600); err != nil {
		t.Fatal(err)
	}
	book, err := getBook(bookName)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(bookPath); err != nil {
		t.Fatal(err)
	}
	cachedBook, err := getBook(bookName)
	if err != nil {
		t.Fatal(err)
	}
	if cachedBook != book {
		t.Fatal("expected the same decoded book on the second lookup")
	}
}
