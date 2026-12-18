package engine

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/thinktt/yowking/pkg/models"
	"golang.org/x/sys/unix"
)

type MoveData = models.MoveData
type Settings = models.MoveReq

var engineLock sync.Mutex
var logger = logrus.New()
var log *logrus.Entry

const (
	defaultMoveTimeout = 15 * time.Minute
	engineStopTimeout  = 5 * time.Second
)

type engineMove struct {
	moveData             MoveData
	isFinalUpdate        bool
	searchDidNotComplete bool
}

func GetMove(settings Settings, moveSeed uint32) (MoveData, error) {
	engineLock.Lock()
	defer engineLock.Unlock()

	moveTimeout, err := getMoveTimeout()
	if err != nil {
		return MoveData{}, err
	}

	// fmt.Println(settings)
	log = logger.WithFields(logrus.Fields{
		"gameId": settings.GameId,
		"moveNo": len(settings.Moves),
	})
	isVerboseMode := strings.EqualFold(os.Getenv("SHOULD_LOG_ENGINE"), "true")

	engine, err := getEngine()
	if err != nil {
		return MoveData{}, err
	}

	// a channel for moves candidates with a single buffer
	// buffer, keeps reader from getting stuck if worker times out
	moveChan := make(chan engineMove, 1)

	// handle the move output in real time
	go readEngineOut(engine.outScanner, moveChan, settings.StopId, isVerboseMode, log)

	// applyRandomSetting allows external settings to override
	// a cmp's randomness, useful for some testing purposes
	applyRandomSetting(&settings)

	// log all the cmpVals with keys
	// fmt.Printf("%+v\n", settings.CmpVals)

	// prepare all the personality setting commands to be sent to the engine
	cmpLoaderTemplate := `cm_parm default
	cm_parm opp={{.Opp}} opn={{.Opn}} opb={{.Opb}} opr={{.Opr}} opq={{.Opq}}
	cm_parm myp={{.Myp}} myn={{.Myn}} myb={{.Myb}} myr={{.Myr}} myq={{.Myq}}
	cm_parm mycc={{.Mycc}} mymob={{.Mymob}} myks={{.Myks}}  mypp={{.Mypp}} mypw={{.Mypw}}
	cm_parm opcc={{.Opcc}} opmob={{.Opmob}} opks={{.Opks}} oppp={{.Oppp}} oppw={{.Oppw}}
	cm_parm cfd={{.Cfd}} sop={{.Sop}} avd={{.Avd}} rnd={{.Rnd}} sel={{.Sel}} md={{.Md}}
	cm_parm tts={{.Tts}}
	easy
	`
	t := template.Must(template.New("pValsTemplate").Parse(cmpLoaderTemplate))
	buf := &bytes.Buffer{}
	if err := t.Execute(buf, settings.CmpVals); err != nil {
		discardEngine()
		return MoveData{}, err
	}

	// log.Println("clockTime: ", settings.ClockTime)
	timeStr := fmt.Sprintf("time %d\n", settings.ClockTime)
	otimStr := fmt.Sprintf("otim %d\n", settings.ClockTime)
	seedStr := fmt.Sprintf("king_seed %d\n", moveSeed)

	// send settings to the engine
	engine.stdin.Write([]byte("xboard\n"))
	engine.stdin.Write([]byte("new\n"))
	engine.stdin.Write([]byte("force\n"))
	engine.stdin.Write([]byte("post\n"))
	engine.stdin.Write([]byte(timeStr))
	engine.stdin.Write([]byte(otimStr))
	engine.stdin.Write(buf.Bytes())
	engine.stdin.Write([]byte(seedStr))

	// send all the moves to the engine
	for _, move := range settings.Moves {
		moveStr := fmt.Sprintf("%s\n", move)
		engine.stdin.Write([]byte(moveStr))
	}

	// check for setup errors already reported by the engine before sending go
	select {
	case result := <-moveChan:
		// having move Data right now means the engine didn't like the settings
		if result.isFinalUpdate {
			discardEngine()
			return result.moveData, nil
		}
	default:
		log.Println("engine accepted the settings witouth error")
	}

	// measure the wait for the move, including any time spent before a fallback
	searchStart := time.Now()
	engine.stdin.Write([]byte("go\n"))

	moveData, searchDidNotComplete := waitForEngineMove(moveChan, moveTimeout)
	realTime := time.Since(searchStart).Milliseconds()

	// Record move timing only when we have a move to return
	if hasMove(moveData) {
		moveData.RealTime = &realTime
	}

	// Only reuse Rook after we read its final move
	if searchDidNotComplete {
		discardEngine()
	}

	return moveData, nil
}

func waitForEngineMove(moveChan <-chan engineMove, moveTimeout time.Duration) (MoveData, bool) {
	timer := time.NewTimer(moveTimeout)
	defer timer.Stop()

	var latestCandidate MoveData
	for {
		select {
		case update := <-moveChan:
			if update.isFinalUpdate {
				return update.moveData, update.searchDidNotComplete
			}

			if hasMove(update.moveData) {
				latestCandidate = update.moveData
			}

		case <-timer.C:
			return makeTimeoutResponse(latestCandidate, moveTimeout), true
		}
	}
}

func makeTimeoutResponse(moveCandidate MoveData, moveTimeout time.Duration) MoveData {
	if !hasMove(moveCandidate) {
		errMsg := fmt.Sprintf("engine timed out after %s without a usable move", moveTimeout)
		return MoveData{Err: &errMsg}
	}

	warning := fmt.Sprintf("engine timed out after %s; using latest analysis move", moveTimeout)
	moveCandidate.Warning = &warning
	moveCandidate.Type = "engine"
	return moveCandidate
}

func getMoveTimeout() (time.Duration, error) {
	value := strings.TrimSpace(os.Getenv("ENGINE_MOVE_TIMEOUT"))
	if value == "" {
		return defaultMoveTimeout, nil
	}

	timeout, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("ENGINE_MOVE_TIMEOUT must be a duration: %w", err)
	}
	if timeout <= 0 {
		return 0, errors.New("ENGINE_MOVE_TIMEOUT must be greater than zero")
	}
	return timeout, nil
}

func hasMove(moveData MoveData) bool {
	return moveData.CoordinateMove != "" || moveData.AlgebraMove != ""
}

func stopEngine(engine io.WriteCloser, cmd *exec.Cmd, log *logrus.Entry) {
	if _, err := engine.Write([]byte("quit\n")); err != nil {
		log.WithError(err).Debug("failed to send quit to engine")
	}
	if err := engine.Close(); err != nil {
		log.WithError(err).Debug("failed to close engine input")
	}
	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	select {
	case err := <-waitDone:
		if err != nil {
			log.WithError(err).Debug("engine exited with error")
		}
	case <-time.After(engineStopTimeout):
		log.Warn("engine did not exit after quit; killing process group")
		if err := unix.Kill(-cmd.Process.Pid, unix.SIGKILL); err != nil {
			log.WithError(err).Debug("failed to kill engine process group")
			_ = cmd.Process.Kill()
		}
		select {
		case err := <-waitDone:
			if err != nil {
				log.WithError(err).Debug("engine exited after kill")
			}
		case <-time.After(engineStopTimeout):
			log.Error("engine did not exit after kill")
		}
	}

	log.Println("engine closed")
}

func readEngineOut(s *bufio.Scanner, moveChan chan engineMove, stopId int, isVerboseMode bool, log *logrus.Entry) {
	moveCandidate := MoveData{}
	isFinalUpdate := false
	searchDidNotComplete := true

	for s.Scan() {
		engineLine := s.Text()
		if isVerboseMode {
			log.Println(engineLine)
		}

		// if the engine finds a setting error send empty move response with an error
		if strings.Contains(engineLine, "Error") ||
			strings.Contains(engineLine, "Illegal") {
			errStr := "callout by engine: " + engineLine
			moveCandidate = MoveData{Err: &errStr}
			isFinalUpdate = true
			break
		}

		// check if the engine line final move result
		words := strings.Fields(engineLine)
		if strings.Contains(engineLine, "move") && len(words) == 2 {
			moveCandidate.CoordinateMove = strings.Fields(engineLine)[1]
			isFinalUpdate = true
			searchDidNotComplete = false
			break
		}

		// parse the enginLine if it is a move line
		moveData, err := parseMoveLine(words)
		if err != nil {
			continue
		}
		moveCandidate = moveData
		sendLatestEngineMove(moveChan, engineMove{moveData: moveCandidate})

		// if the move line is the stopId move line, break and send this move
		// Zero means no requested stop, even if Rook posts a zero SearchID
		if stopId != 0 && *moveData.SearchID == stopId {
			log.Println("engine found stopId, move:", moveData.AlgebraMove)
			isFinalUpdate = true
			break
		}
	}
	if err := s.Err(); err != nil {
		log.WithError(err).Error("failed to read engine output")
	}

	hasCandidate := hasMove(moveCandidate)
	if !isFinalUpdate && hasCandidate {
		warning := "engine output closed before the final move; using latest analysis move"
		moveCandidate.Warning = &warning
	}
	if !isFinalUpdate && !hasCandidate {
		errStr := "engine output closed before producing a move"
		moveCandidate.Err = &errStr
	}
	sendLatestEngineMove(moveChan, engineMove{
		moveData:             moveCandidate,
		isFinalUpdate:        true,
		searchDidNotComplete: searchDidNotComplete,
	})
}

func sendLatestEngineMove(moveChan chan engineMove, result engineMove) {
	select {
	case moveChan <- result:
		return
	default:
	}

	select {
	case <-moveChan:
	default:
	}
	moveChan <- result
}

func readEngineErrs(r io.Reader) {
	s := bufio.NewScanner(r)
	for s.Scan() {
		engineLine := s.Text()
		logger.Error("Engine ERR:", engineLine)
	}
	if err := s.Err(); err != nil {
		logger.WithError(err).Error("failed to read engine error output")
	}
}

func parseMoveLine(words []string) (MoveData, error) {
	if len(words) < 5 {
		return MoveData{}, errors.New("not enough words for move line")
	}

	// only a valid move line if first 4 words are numbers
	var err error
	var numbers [4]int
	for i := 0; i < 4; i++ {
		numbers[i], err = strconv.Atoi(words[i])
		if err != nil {
			return MoveData{}, errors.New("first 4 words of engine line are not numbers")
		}
	}

	moveData := MoveData{
		Depth:          numbers[0],
		Eval:           numbers[1],
		WorkTime:       &numbers[2],
		SearchID:       &numbers[3],
		AlgebraMove:    words[4],
		CoordinateMove: "",
	}

	return moveData, nil
}

func applyRandomSetting(settings *Settings) {
	if settings.RandomIsOff {
		settings.CmpVals.Rnd = "0"
		log.Info("randomIsOff is set, setting cmp rnd val to 0")
		return
	}

	if settings.RandomOverride != nil {
		settings.CmpVals.Rnd = strconv.Itoa(*settings.RandomOverride)
		log.WithField("randomOverride", *settings.RandomOverride).Info("using random override")
	}
}
