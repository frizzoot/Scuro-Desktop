package scuro

import "errors"

// openTerminal does not work on a Mac yet. The caller then shows the command.
func openTerminal([]string) error { return errors.New("no terminal") }
