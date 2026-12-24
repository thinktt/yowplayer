package engine

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"sync"
	"syscall/js"
	"time"
)

const engineStartTimeout = 30 * time.Second

var activeEngine *engineProcess

type engineProcess struct {
	worker     js.Value
	stdin      workerInput
	stdout     *workerOutput
	stderr     *workerOutput
	outScanner *bufio.Scanner
	onMessage  js.Func
	onError    js.Func
	ready      chan struct{}
	closed     chan struct{}
	closeOnce  sync.Once
	exitErr    error
}

func getEngine() (*engineProcess, error) {
	if activeEngine != nil {
		select {
		case <-activeEngine.closed:
			activeEngine = nil
		default:
			return activeEngine, nil
		}
	}

	worker, err := newRookWorker()
	if err != nil {
		return nil, err
	}

	engine := &engineProcess{
		worker: worker,
		stdout: newWorkerOutput(),
		stderr: newWorkerOutput(),
		ready:  make(chan struct{}),
		closed: make(chan struct{}),
	}
	engine.stdin = workerInput{worker: worker, closed: engine.closed}
	engine.outScanner = bufio.NewScanner(engine.stdout)
	engine.onMessage = js.FuncOf(engine.handleMessage)
	engine.onError = js.FuncOf(func(_ js.Value, args []js.Value) any {
		event := args[0]
		event.Call("preventDefault")
		engine.fail(fmt.Errorf("Rook worker: %s", event.Get("message").String()))
		return nil
	})
	worker.Set("onmessage", engine.onMessage)
	worker.Set("onerror", engine.onError)
	go readEngineErrs(engine.stderr)

	worker.Call("postMessage", map[string]any{
		"command":             "start",
		"enableSeedCommand":   true,
		"enableFineWorkClock": true,
	})

	timer := time.NewTimer(engineStartTimeout)
	defer timer.Stop()
	select {
	case <-engine.ready:
		activeEngine = engine
		return engine, nil
	case <-engine.closed:
		return nil, engine.exitErr
	case <-timer.C:
		err = fmt.Errorf("Rook worker did not start within %s", engineStartTimeout)
		engine.stop(err)
		return nil, err
	}
}

func newRookWorker() (worker js.Value, err error) {
	constructor := js.Global().Get("Worker")
	if constructor.Type() != js.TypeFunction {
		return js.Undefined(), fmt.Errorf("this browser cannot start a Rook worker")
	}
	defer func() {
		if failure := recover(); failure != nil {
			exception, ok := failure.(js.Error)
			if !ok {
				panic(failure)
			}
			err = fmt.Errorf("create Rook worker: %w", exception)
		}
	}()
	worker = constructor.New("./rook-worker.js", map[string]any{"type": "module"})
	return worker, nil
}

func (engine *engineProcess) handleMessage(_ js.Value, args []js.Value) any {
	data := args[0].Get("data")
	switch data.Get("channel").String() {
	case "engineOut":
		engine.stdout.append(data.Get("text").String())
	case "engineErr":
		engine.stderr.append(data.Get("text").String())
	case "workerOut":
		if data.Get("ready").Truthy() {
			close(engine.ready)
		}
		if data.Get("closed").Truthy() {
			engine.stop(io.EOF)
		}
		if message := data.Get("error"); message.Type() == js.TypeString {
			engine.fail(fmt.Errorf("Rook worker: %s", message.String()))
		}
	}
	return nil
}

func (engine *engineProcess) fail(err error) {
	logger.Error(err)
	engine.stop(err)
}

func (engine *engineProcess) stop(err error) {
	engine.closeOnce.Do(func() {
		engine.exitErr = err
		close(engine.closed)
		engine.worker.Set("onmessage", js.Null())
		engine.worker.Set("onerror", js.Null())
		engine.worker.Call("terminate")
		engine.onMessage.Release()
		engine.onError.Release()
		engine.stdout.close()
		engine.stderr.close()
	})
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
	activeEngine.stop(io.EOF)
	activeEngine = nil
}

type workerInput struct {
	worker js.Value
	closed <-chan struct{}
}

func (input workerInput) Write(data []byte) (int, error) {
	select {
	case <-input.closed:
		return 0, io.ErrClosedPipe
	default:
		input.worker.Call("postMessage", string(data))
		return len(data), nil
	}
}

// Buffer output so JS callbacks can return before Go reads it
type workerOutput struct {
	changed  *sync.Cond
	buffer   bytes.Buffer
	isClosed bool
}

func newWorkerOutput() *workerOutput {
	return &workerOutput{changed: sync.NewCond(&sync.Mutex{})}
}

func (output *workerOutput) append(text string) {
	output.changed.L.Lock()
	defer output.changed.L.Unlock()

	output.buffer.WriteString(text)
	output.changed.Signal()
}

func (output *workerOutput) Read(data []byte) (int, error) {
	output.changed.L.Lock()
	defer output.changed.L.Unlock()

	for output.buffer.Len() == 0 && !output.isClosed {
		output.changed.Wait()
	}
	return output.buffer.Read(data)
}

func (output *workerOutput) close() {
	output.changed.L.Lock()
	defer output.changed.L.Unlock()

	output.isClosed = true
	output.changed.Broadcast()
}
