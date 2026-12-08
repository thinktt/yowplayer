package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/thinktt/yowking/pkg/models"
)

func TestGetMoveReturnsLatestPostAtTimeout(t *testing.T) {
	dir := t.TempDir()
	engine := `#!/bin/sh
while read -r command; do
    case "$command" in
        go) printf '8 12 20 100 e4 e5\n9 18 35 200 Nf3 Nc6\n' ;;
        quit) exit ;;
    esac
done
`
	if err := os.WriteFile(filepath.Join(dir, "wine"), []byte(engine), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("IS_WSL", "false")
	t.Setenv("ENGINE_MOVE_TIMEOUT", "250ms")

	move, err := GetMove(models.MoveReq{GameId: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if move.AlgebraMove != "Nf3" || move.Id != 200 || move.Warning == nil || move.Err != nil {
		t.Fatalf("expected the latest analysis move with a timeout warning, got %+v", move)
	}
}

func TestReadEngineOutPublishesLatestCandidate(t *testing.T) {
	log = logrus.New().WithField("test", true)
	moveChan := make(chan engineMove, 1)

	readEngineOut(strings.NewReader(
		"8 12 20 100 e4 e5\n9 18 35 200 Nf3 Nc6\n",
	), moveChan, 0)

	result := <-moveChan
	if !result.isFinalUpdate {
		t.Fatal("expected final engine output")
	}
	if result.moveData.AlgebraMove != "Nf3" {
		t.Fatalf("latest move = %q, want %q", result.moveData.AlgebraMove, "Nf3")
	}
	if result.moveData.Id != 200 {
		t.Fatalf("latest ID = %d, want 200", result.moveData.Id)
	}
}

func TestGetMoveTimeout(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		t.Setenv("ENGINE_MOVE_TIMEOUT", "")
		timeout, err := getMoveTimeout()
		if err != nil {
			t.Fatal(err)
		}
		if timeout != 15*time.Minute {
			t.Fatalf("timeout = %s, want 15m", timeout)
		}
	})

	t.Run("configured", func(t *testing.T) {
		t.Setenv("ENGINE_MOVE_TIMEOUT", "90s")
		timeout, err := getMoveTimeout()
		if err != nil {
			t.Fatal(err)
		}
		if timeout != 90*time.Second {
			t.Fatalf("timeout = %s, want 90s", timeout)
		}
	})

	t.Run("invalid", func(t *testing.T) {
		t.Setenv("ENGINE_MOVE_TIMEOUT", "soon")
		if _, err := getMoveTimeout(); err == nil {
			t.Fatal("expected invalid timeout error")
		}
	})
}
