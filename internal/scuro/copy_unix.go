//go:build unix

package scuro

import (
	"io/fs"
	"syscall"
)

// freeDisk is the space that this user can still fill. Tests replace it.
var freeDisk = func(folder string) (uint64, error) {
	var disk syscall.Statfs_t
	if err := syscall.Statfs(folder, &disk); err != nil {
		return 0, err
	}
	return disk.Bavail * uint64(disk.Bsize), nil
}

// plain reports a file or a folder.
func plain(_ string, mode fs.FileMode) bool { return mode.IsRegular() || mode.IsDir() }
