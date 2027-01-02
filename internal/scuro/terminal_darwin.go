package scuro

import (
	"os"
	"os/exec"
	"strings"
)

// openTerminal opens a script in Terminal, or in the application that the user
// chose for .command files. A Mac has no way to open a window with arguments that
// needs no permission to control another application.
func openTerminal(argv []string) error {
	script, err := terminalScript(argv)
	if err != nil {
		return err
	}
	if err := started(exec.Command("/usr/bin/open", script)); err != nil {
		os.Remove(script)
		return err
	}
	return nil
}

// terminalScript writes a private script that deletes itself and then runs argv.
func terminalScript(argv []string) (string, error) {
	f, err := os.CreateTemp("", "scuro-*.command")
	if err != nil {
		return "", err
	}
	text := "#!/bin/sh\nrm -f -- \"$0\"\nset --"
	for _, arg := range argv {
		text += " '" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
	}
	_, err = f.WriteString(text + "\n" + hold + "\n")
	if err == nil {
		err = f.Chmod(0o700)
	}
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
