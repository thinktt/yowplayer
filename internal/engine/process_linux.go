package engine

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"
	"golang.org/x/sys/unix"
)

const engineStopTimeout = 5 * time.Second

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
	cmd := exec.Command("./rook", "--diagnostic-seed-command", "--work-clock-post=work")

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
