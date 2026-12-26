package scuro

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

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
