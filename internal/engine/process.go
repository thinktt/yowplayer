package engine

import (
	"fmt"
	"io"
	"os/exec"
	"syscall"
)

type engineProcess struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr io.ReadCloser
}

func getEngine() (*engineProcess, error) {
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

	process := &engineProcess{
		cmd:    cmd,
		stdin:  engine,
		stdout: engineOut,
		stderr: engineErr,
	}
	return process, nil
}
