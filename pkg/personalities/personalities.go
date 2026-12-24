package personalities

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/thinktt/yowking/internal/assets"
	"github.com/thinktt/yowking/pkg/models"
)

var CmpMap = make(map[string]models.Cmp)

type Clocktimes struct {
	Easy int
	Hard int
	Gm   int
}

var clockTimes Clocktimes

// Load reads the personalities and their clock times before move requests are accepted.
func Load() error {
	var cmps map[string]models.Cmp
	err := loadJSON("personalities.json", &cmps)
	if err != nil {
		return err
	}
	if len(cmps) == 0 {
		return fmt.Errorf("personalities.json contains no personalities")
	}

	var clocks Clocktimes
	err = loadJSON("clockTimes.json", &clocks)
	if err != nil {
		return err
	}
	if clocks.Easy <= 0 || clocks.Hard <= 0 || clocks.Gm <= 0 {
		return fmt.Errorf("clockTimes.json requires positive Easy, Hard, and GM values")
	}

	CmpMap = cmps
	clockTimes = clocks
	fmt.Fprintf(os.Stderr, "clockTimes loaded: %+v\n", clockTimes)
	return nil
}

func loadJSON(path string, target any) error {
	file, err := assets.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	err = json.Unmarshal(data, target)
	if err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func GetDrawEval(currentEval int, settings models.MoveReq) bool {
	contemtForDraw, err := strconv.Atoi(settings.CmpVals.Cfd)
	if err != nil {
		return false
	}

	if len(settings.Moves) <= 30 {
		return false
	}

	return (currentEval + contemtForDraw) < 0
}

func GetClockTime(cmp models.Cmp) int {
	if cmp.Ponder == "easy" {
		return clockTimes.Easy
	}

	if cmp.Rating >= 2700 {
		return clockTimes.Gm
	}

	return clockTimes.Hard
}
