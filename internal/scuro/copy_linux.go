package scuro

import (
	"io/fs"
	"os/exec"
)

func onlineOnly(fs.FileInfo) bool { return false }

func showFolder(path string) error { return started(exec.Command("xdg-open", path)) }
