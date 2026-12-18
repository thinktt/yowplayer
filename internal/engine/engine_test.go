package engine

import (
	"bufio"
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
        go) printf '8 12 600000 100 e4 e5\n9 18 1050000 200 Nf3 Nc6\n' ;;
        quit) exit ;;
    esac
done
`
	if err := os.WriteFile(filepath.Join(dir, "rook"), []byte(engine), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("ENGINE_MOVE_TIMEOUT", "250ms")

	move, err := GetMove(models.MoveReq{GameId: "test"}, 12345)
	if err != nil {
		t.Fatal(err)
	}
	if move.AlgebraMove != "Nf3" || move.Warning == nil || move.Err != nil {
		t.Fatalf("expected the latest analysis move with a timeout warning, got %+v", move)
	}
	if move.WorkTime == nil || *move.WorkTime != 1050000 || move.SearchID == nil || *move.SearchID != 200 {
		t.Fatalf("expected work time and search ID from the latest post, got %+v", move)
	}
	if move.RealTime == nil || *move.RealTime < 250 {
		t.Fatalf("expected the elapsed wait to include the 250 ms timeout, got %+v", move)
	}
}

func TestReadEngineOutPublishesLatestCandidate(t *testing.T) {
	log = logrus.New().WithField("test", true)
	moveChan := make(chan engineMove, 1)

	output := bufio.NewScanner(strings.NewReader(
		"8 12 600000 100 e4 e5\n9 18 1050000 200 Nf3 Nc6\n",
	))
	readEngineOut(output, moveChan, 0, false, log)

	result := <-moveChan
	if !result.isFinalUpdate {
		t.Fatal("expected final engine output")
	}
	if result.moveData.AlgebraMove != "Nf3" {
		t.Fatalf("latest move = %q, want %q", result.moveData.AlgebraMove, "Nf3")
	}
	if result.moveData.SearchID == nil || *result.moveData.SearchID != 200 {
		t.Fatalf("expected the latest search ID to be 200, got %+v", result.moveData)
	}
	if result.moveData.Warning == nil || !result.searchDidNotComplete {
		t.Fatal("expected an early return warning when the engine output ends before a final move")
	}
}

func TestReadEngineOutKeepsSearchPostWithFinalMove(t *testing.T) {
	log := logrus.New().WithField("test", true)
	moveChan := make(chan engineMove, 1)
	output := bufio.NewScanner(strings.NewReader("8 12 0 0 e4 e5\nmove e2e4\n"))

	readEngineOut(output, moveChan, 0, false, log)

	result := <-moveChan
	move := result.moveData
	if result.searchDidNotComplete || move.CoordinateMove != "e2e4" || move.Warning != nil {
		t.Fatalf("expected a completed search, got %+v", result)
	}
	if move.WorkTime == nil || *move.WorkTime != 0 || move.SearchID == nil || *move.SearchID != 0 {
		t.Fatalf("expected the reported zero work time and search ID, got %+v", move)
	}
}

func TestReadEngineOutStopsAtRequestedSearchID(t *testing.T) {
	log := logrus.New().WithField("test", true)
	moveChan := make(chan engineMove, 1)
	output := bufio.NewScanner(strings.NewReader("8 12 600000 100 e4 e5\n9 18 1050000 200 Nf3 Nc6\nmove g1f3\n"))

	readEngineOut(output, moveChan, 100, false, log)

	result := <-moveChan
	move := result.moveData
	if !result.searchDidNotComplete || move.AlgebraMove != "e4" || move.Warning != nil {
		t.Fatalf("expected the candidate at the requested stop ID, got %+v", result)
	}
	if move.WorkTime == nil || *move.WorkTime != 600000 || move.SearchID == nil || *move.SearchID != 100 {
		t.Fatalf("expected telemetry from the requested checkpoint, got %+v", move)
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
