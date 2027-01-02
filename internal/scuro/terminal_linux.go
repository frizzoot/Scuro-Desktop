package scuro

import (
	"errors"
	"os/exec"
)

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
