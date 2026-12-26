package scuro

import (
	"io/fs"
	"os/exec"
)

func onlineOnly(fs.FileInfo) bool { return false }

// plain reports a file or a folder.
func plain(_ string, mode fs.FileMode) bool { return mode.IsRegular() || mode.IsDir() }

func showFolder(path string) error { return started(exec.Command("xdg-open", path)) }
