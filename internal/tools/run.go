package tools

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// RunError is a program that ended with an error.
type RunError struct {
	Err error
	// Output is what the program wrote about it.
	Output string
}

func (e *RunError) Error() string { return e.Err.Error() + ": " + e.Output }
func (e *RunError) Unwrap() error { return e.Err }

// Run starts a program without a window and returns what it writes. When the
// context ends, or Cosmic itself, the program ends with everything it started.
func Run(ctx context.Context, program string, arguments ...string) ([]byte, error) {
	return RunWith(ctx, nil, program, arguments...)
}

// RunWith does the same with more variables in the environment, such as "NAME=value".
func RunWith(ctx context.Context, environment []string, program string, arguments ...string) ([]byte, error) {
	command := exec.Command(program, arguments...)
	command.Env = append(os.Environ(), environment...)
	var out bytes.Buffer
	var problems tail
	command.Stdout, command.Stderr = &out, &problems
	// Something the program started could otherwise keep us waiting forever.
	command.WaitDelay = 5 * time.Second
	quiet(command)
	if err := command.Start(); err != nil {
		return nil, err
	}
	kill, release := tie(command.Process)
	defer release()
	ended := make(chan struct{})
	defer close(ended)
	go func() {
		select {
		case <-ctx.Done():
			kill()
		case <-ended:
		}
	}()
	err := command.Wait()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return nil, &RunError{err, strings.TrimSpace(problems.String())}
	}
	return out.Bytes(), nil
}

// tail keeps the end of a long text.
type tail struct {
	mu   sync.Mutex
	text []byte
}

const longestTail = 16 << 10

func (t *tail) Write(more []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.text = append(t.text, more...)
	if extra := len(t.text) - longestTail; extra > 0 {
		t.text = append([]byte{}, t.text[extra:]...)
	}
	return len(more), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.text)
}
