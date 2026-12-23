package personalities

import (
	"encoding/json"
	"fmt"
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

func init() {
	loadCmps()
	loadClockTimes()
}

// Reload reloads personalities and clock times from the current working directory.
func Reload() {
	CmpMap = make(map[string]models.Cmp)
	clockTimes = Clocktimes{}
	loadCmps()
	loadClockTimes()
}

func loadCmps() {
	file, err := assets.Open("personalities.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error opening file:", err)
		return
	}
	defer file.Close()

	err = json.NewDecoder(file).Decode(&CmpMap)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error decoding JSON:", err)
	}
}

func loadClockTimes() {
	clockTimesFile, err := assets.Open("clockTimes.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	defer clockTimesFile.Close()
	err = json.NewDecoder(clockTimesFile).Decode(&clockTimes)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	fmt.Fprintf(os.Stderr, "clockTimes loaded: %+v\n", clockTimes)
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
