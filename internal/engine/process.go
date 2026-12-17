package engine

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"syscall"
)

var activeEngine *engineProcess

type engineProcess struct {
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	stdout     io.ReadCloser
	stderr     io.ReadCloser
	outScanner *bufio.Scanner
}

func getEngine() (*engineProcess, error) {
	// Check the cached engine with xboard in case Rook exited between searches
	if activeEngine != nil {
		_, err := activeEngine.stdin.Write([]byte("xboard\n"))
		if err == nil {
			return activeEngine, nil
		}
		discardEngine()
	}

	// there is no active engine so let's create one
	cmd := exec.Command("./rook")

	// Give Rook its own process group so the worker can kill it if quit hangs
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	engine, err := cmd.StdinPipe()
	if err != nil {
		log.Println(err)
		return nil, err
	}

	engineOut, err := cmd.StdoutPipe()
	if err != nil {
		log.Println(err)
		return nil, err
	}

	engineErr, err := cmd.StderrPipe()
	if err != nil {
		log.Println(err)
		return nil, err
	}

	// start the engine
	err = cmd.Start()
	if err != nil {
		errToGo := fmt.Errorf("cmd.Run() failed with %s", err)
		return nil, errToGo
	}

	activeEngine = &engineProcess{
		cmd:        cmd,
		stdin:      engine,
		stdout:     engineOut,
		stderr:     engineErr,
		outScanner: bufio.NewScanner(engineOut),
	}
	go readEngineErrs(activeEngine.stderr)

	_, err = activeEngine.stdin.Write([]byte("xboard\n"))
	if err != nil {
		discardEngine()
		return nil, fmt.Errorf("send xboard to Rook: %w", err)
	}

	return activeEngine, nil
}

// Close stops the active engine if a search started one
func Close() {
	engineLock.Lock()
	defer engineLock.Unlock()

	if activeEngine != nil {
		discardEngine()
	}
}

func discardEngine() {
	stopEngine(activeEngine.stdin, activeEngine.cmd, log)
	activeEngine = nil
}
