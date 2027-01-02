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

var systemFolder = sync.OnceValues(windows.GetSystemDirectory)

// program finds the system copy of the program that argv is for, and its
// arguments. The arguments of ssh come after its name, as on other systems. All
// others are for wsl.exe, and start with one of its options.
func program(argv []string) (string, []string, error) {
	system, err := systemFolder()
	if len(argv) > 0 && argv[0] == "ssh" {
		return filepath.Join(system, "OpenSSH", "ssh.exe"), argv[1:], err
	}
	return filepath.Join(system, "wsl.exe"), argv, err
}

func command(ctx context.Context, argv []string) *exec.Cmd {
	path, args, err := program(argv)
	if err != nil {
		return &exec.Cmd{Err: err}
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}
