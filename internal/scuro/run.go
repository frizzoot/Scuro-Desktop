// Package scuro reads and manages VMs through the documented Scuro CLI. It
// never opens a daemon socket or takes a program name from the webview.
package scuro

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os/exec"
	"time"
)

type result struct {
	stdout  []byte
	stderr  string
	exit    int
	problem string // the command gave no usable reply; exit has no meaning
	// unstarted: the program could not be launched, so it changed nothing.
	unstarted bool
}

// Bound memory even when a child continues writing after a pipe error.
type limitBuffer struct {
	data     bytes.Buffer
	limit    int
	overflow bool
}

func (b *limitBuffer) Write(p []byte) (int, error) {
	size := len(p)
	if size > b.limit-b.data.Len() {
		b.overflow = true
		p = p[:b.limit-b.data.Len()]
	}
	b.data.Write(p)
	return size, nil
}

const (
	readLimit = 12 * time.Second
	// The first command in a stopped WSL distribution also starts it.
	probeLimit = 40 * time.Second
	// A copy that is cancelled removes the file that it was writing.
	stopWait = 15 * time.Second
)

// run reads. It stops the command at the deadline or when ctx ends.
func run(ctx context.Context, limit time.Duration, argv []string) result {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	return collect(ctx, command(ctx, argv))
}

// held runs a command that ends by itself when its standard input closes. That
// happens when stop ends, and also when Desktop ends for any reason.
func held(stop context.Context, limit time.Duration, argv []string) result {
	ctx, kill := context.WithTimeout(context.WithoutCancel(stop), limit)
	defer kill()
	cmd := command(ctx, argv)
	in, err := cmd.StdinPipe()
	if err != nil {
		return result{problem: missing, unstarted: true}
	}
	defer in.Close()
	defer context.AfterFunc(stop, func() {
		in.Close()
		time.AfterFunc(stopWait, kill)
	})()
	return collect(ctx, cmd)
}

// stream is held for a command that prints until it is stopped. read gets the
// output while the command runs. The command stops when read returns.
func stream(stop context.Context, argv []string, read func(io.Reader)) result {
	ctx, kill := context.WithCancel(context.WithoutCancel(stop))
	defer kill()
	cmd := command(ctx, argv)
	diag := limitBuffer{limit: 16 << 10}
	cmd.Stderr, cmd.WaitDelay = &diag, time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		return result{problem: missing, unstarted: true}
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return result{problem: missing, unstarted: true}
	}
	end := func() {
		in.Close()
		time.AfterFunc(stopWait, kill)
	}
	defer context.AfterFunc(stop, end)()
	read(out)
	end()
	_, _ = io.Copy(io.Discard, out)
	var exit *exec.ExitError
	if err := cmd.Wait(); err != nil && !errors.As(err, &exit) && !errors.Is(err, exec.ErrWaitDelay) {
		return result{problem: "The read was cancelled."}
	}
	return result{stderr: decodeText(diag.data.Bytes()), exit: cmd.ProcessState.ExitCode()}
}

// dial starts a program that talks with Desktop on its standard input and output.
func dial(argv []string) (*pipe, error) {
	ctx, kill := context.WithCancel(context.Background())
	cmd := command(ctx, argv)
	diag := limitBuffer{limit: 16 << 10}
	cmd.Stderr, cmd.WaitDelay = &diag, time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		kill()
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		kill()
		return nil, err
	}
	return &pipe{in, out, func() (string, int) {
		_ = cmd.Wait()
		kill()
		return decodeText(diag.data.Bytes()), cmd.ProcessState.ExitCode()
	}, kill}, nil
}

// keepOpen runs a command that reads its standard input until ctx or Desktop ends.
func keepOpen(ctx context.Context, argv []string) { held(ctx, math.MaxInt64, argv) }

// interrupted is for a command that a signal ended, for example at the shutdown of
// the host. It can have changed something before that.
const interrupted = "Scuro was stopped before it replied."

func collect(ctx context.Context, cmd *exec.Cmd) result {
	out := limitBuffer{limit: 4 << 20}
	diag := limitBuffer{limit: 16 << 10}
	cmd.Stdout, cmd.Stderr = &out, &diag
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return result{problem: "The read was cancelled."}
	case ctx.Err() != nil:
		return result{problem: "Scuro did not respond in time. Refresh to try again."}
	case out.overflow:
		return result{problem: "The reply is too large to display. Check the host in a terminal."}
	case errors.Is(err, exec.ErrWaitDelay): // it ended, but a program that it started did not
	case err != nil && !errors.As(err, &exit):
		return result{problem: missing, unstarted: cmd.Process == nil}
	case cmd.ProcessState.ExitCode() < 0:
		return result{problem: interrupted}
	}
	return result{stdout: out.data.Bytes(), stderr: decodeText(diag.data.Bytes()), exit: cmd.ProcessState.ExitCode()}
}
