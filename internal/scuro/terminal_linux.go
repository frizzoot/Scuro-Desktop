package scuro

import (
	"errors"
	"os/exec"
	"time"
)

const onWindows = false

// terminals take a program and its arguments as separate arguments, after
// the ones listed. xdg-terminal-exec starts the one that the user prefers.
var terminals = [][]string{
	{"xdg-terminal-exec"},
	{"ptyxis", "--new-window", "--"},
	{"kgx", "--"},
	{"gnome-terminal", "--"},
	{"konsole", "-e"},
	{"xfce4-terminal", "-x"},
	{"kitty"},
	{"foot"},
	{"alacritty", "-e"},
	{"wezterm", "start", "--"},
	{"xterm", "-e"},
}

// hold keeps the window open after a failure, so the user can read it. The
// command arrives in "$@". No text becomes part of the script.
const hold = `"$@"; s=$?; [ "$s" -eq 0 ] || { printf '\nThe command ended with exit status %s. Press Enter to close this window. ' "$s"; read -r _; }; exit "$s"`

func terminalArgs(launcher, argv []string) []string {
	args := append([]string{}, launcher...)
	return append(append(args, "sh", "-c", hold, "sh"), argv...)
}

func openTerminal(argv []string) error {
	failed := errors.New("no terminal")
	for _, launcher := range terminals {
		if _, err := exec.LookPath(launcher[0]); err != nil {
			continue
		}
		args := terminalArgs(launcher, argv)
		if failed = started(exec.Command(args[0], args[1:]...)); failed == nil {
			return nil
		}
	}
	return failed
}

// started launches cmd and leaves it running. A launcher that fails at once
// did not open a terminal.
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
