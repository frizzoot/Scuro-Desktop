//go:build unix

package scuro

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"time"
)

const onWindows = false

const missing = "Scuro is unavailable. Install Scuro and check that scuro is on your PATH."

// command runs argv as built by Target.scuro. On Linux it names the program.
func command(ctx context.Context, argv []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	// Scuro starts other programs, such as scp. A stop at the limit ends them too.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != syscall.ESRCH {
			return err
		}
		return os.ErrProcessDone
	}
	return cmd
}

// started launches cmd and leaves it running. A launcher that fails at once
// opened nothing.
func started(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		return err
	case <-time.After(700 * time.Millisecond):
		return nil
	}
}
