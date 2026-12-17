package moves

import (
	"encoding/json"
	"testing"

	"github.com/thinktt/yowking/pkg/models"
)

func TestDeriveMoveSeed(t *testing.T) {
	tests := []struct {
		gameSeed uint32
		ply      int
		want     uint32
	}{
		{gameSeed: 12345, ply: 0, want: 2940642956},
		{gameSeed: 12345, ply: 3, want: 4227900352},
		{gameSeed: 12345, ply: 4, want: 698358027},
		{gameSeed: 54321, ply: 3, want: 1701402713},
		{gameSeed: 4294967295, ply: 3, want: 331836489},
	}
	for _, test := range tests {
		got := deriveMoveSeed(test.gameSeed, test.ply)
		if got != test.want {
			t.Errorf("deriveMoveSeed(%d, %d) = %d, want %d", test.gameSeed, test.ply, got, test.want)
		}
	}
}

func TestMoveReqWithoutGameSeedGetsFreshMoveSeeds(t *testing.T) {
	var request models.MoveReq
	err := json.Unmarshal([]byte(`{"moves":["e2e4"]}`), &request)
	if err != nil {
		t.Fatal(err)
	}
	if request.GameSeed != 0 {
		t.Fatalf("missing game seed decoded as %d, want 0", request.GameSeed)
	}

	seeds := make(map[uint32]bool)
	for range 8 {
		moveSeed := deriveMoveSeed(request.GameSeed, len(request.Moves))
		seeds[moveSeed] = true
	}
	if len(seeds) < 2 {
		t.Fatal("seedless requests all received the same move seed")
	}
}
