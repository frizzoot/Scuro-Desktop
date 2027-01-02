package scuro

import (
	"io/fs"
	"os/exec"
	"syscall"
)

// dataless is SF_DATALESS from sys/stat.h.
const dataless = 0x40000000

// onlineOnly reports a file whose content is in iCloud and not on this Mac.
func onlineOnly(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Flags&dataless != 0
}

func showFolder(path string) error { return started(exec.Command("/usr/bin/open", path)) }
