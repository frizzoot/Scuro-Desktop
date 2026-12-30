package scuro

import (
	"context"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"

	"golang.org/x/sys/windows"
)

const missing = "Windows could not run WSL. Check that WSL is installed."

var wslPath = sync.OnceValues(func() (string, error) {
	system, err := windows.GetSystemDirectory()
	return filepath.Join(system, "wsl.exe"), err
})

// command passes argv, as built by Target.scuro, to the system copy of WSL.
func command(ctx context.Context, argv []string) *exec.Cmd {
	wsl, err := wslPath()
	if err != nil {
		return &exec.Cmd{Err: err}
	}
	cmd := exec.CommandContext(ctx, wsl, argv...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}
