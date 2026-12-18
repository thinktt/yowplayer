package moves

import (
	"encoding/json"
	"testing"

	"github.com/thinktt/yowking/pkg/models"
)

func TestGetMoveSeed(t *testing.T) {
	tests := []struct {
		gameSeed uint32
		ply      int
		want     uint32
	}{
		{gameSeed: 12345, ply: 0, want: 2767392447},
		{gameSeed: 12345, ply: 3, want: 3524426723},
		{gameSeed: 12345, ply: 4, want: 1604390134},
		{gameSeed: 54321, ply: 3, want: 579989283},
		{gameSeed: 4294967295, ply: 3, want: 3844520343},
	}
	for _, test := range tests {
		request := models.MoveReq{GameSeed: &test.gameSeed, Moves: make([]string, test.ply)}
		got := getMoveSeed(request)
		if got != test.want {
			t.Errorf("getMoveSeed(game seed %d, ply %d) = %d, want %d", test.gameSeed, test.ply, got, test.want)
		}
	}
}

func TestGetMoveSeedPrefersExplicitZero(t *testing.T) {
	gameSeed := uint32(12345)
	moveSeed := uint32(0)
	got := getMoveSeed(models.MoveReq{GameSeed: &gameSeed, MoveSeedOverride: &moveSeed})
	if got != moveSeed {
		t.Errorf("getMoveSeed() = %d, want %d", got, moveSeed)
	}
}

func TestMoveReqWithZeroGameSeedIsDeterministic(t *testing.T) {
	var request models.MoveReq
	err := json.Unmarshal([]byte(`{"gameSeed":0}`), &request)
	if err != nil {
		t.Fatal(err)
	}
	if request.GameSeed == nil || *request.GameSeed != 0 {
		t.Fatal("expected an explicit game seed of zero")
	}

	const want uint32 = 2065550767
	got := getMoveSeed(request)
	if got != want {
		t.Errorf("move seed = %d, want %d", got, want)
	}
}

func TestMoveReqWithoutGameSeedGetsFreshMoveSeeds(t *testing.T) {
	tests := []struct {
		name string
		json string
	}{
		{name: "omitted", json: `{"moves":["e2e4"]}`},
		{name: "null", json: `{"moves":["e2e4"],"gameSeed":null}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var request models.MoveReq
			err := json.Unmarshal([]byte(test.json), &request)
			if err != nil {
				t.Fatal(err)
			}
			if request.GameSeed != nil {
				t.Fatal("expected no game seed")
			}

			seeds := make(map[uint32]bool)
			for range 8 {
				moveSeed := getMoveSeed(request)
				seeds[moveSeed] = true
			}
			if len(seeds) < 2 {
				t.Fatal("seedless requests all received the same move seed")
			}
		})
	}
}
