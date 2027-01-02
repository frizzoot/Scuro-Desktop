package scuro

import (
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// freeDisk is the space that this user can still fill. Tests replace it.
var freeDisk = func(folder string) (free uint64, err error) {
	name, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		return 0, err
	}
	err = windows.GetDiskFreeSpaceEx(name, &free, nil, nil)
	return free, err
}

// onlineOnly reports a file whose content is in OneDrive and not on this PC.
func onlineOnly(info fs.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&(windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS|windows.FILE_ATTRIBUTE_RECALL_ON_OPEN) != 0
}

// plain reports a file or a folder. Windows marks a junction, a link of WSL and
// a OneDrive file in the same way. Only the tag tells them apart.
func plain(at string, mode fs.FileMode) bool {
	if mode&fs.ModeIrregular != 0 {
		tag, err := reparseTag(at)
		return err == nil && cloudTag(tag) && mode&(fs.ModeType&^(fs.ModeDir|fs.ModeIrregular)) == 0
	}
	return mode.IsRegular() || mode.IsDir()
}

// cloudTag reports the tag of a cloud file. OneDrive uses one of 16 tags, from
// IO_REPARSE_TAG_CLOUD to IO_REPARSE_TAG_CLOUD_F.
func cloudTag(tag uint32) bool { return tag&^0xF000 == 0x9000001A&^0xF000 }

// reparseTag reads the tag, or 0 for an entry without one.
func reparseTag(at string) (uint32, error) {
	if filepath.IsAbs(at) && !strings.HasPrefix(at, `\\`) {
		at = `\\?\` + filepath.Clean(at) // no limit for the length
	}
	name, err := windows.UTF16PtrFromString(at)
	if err != nil {
		return 0, err
	}
	var found windows.Win32finddata
	h, err := windows.FindFirstFile(name, &found)
	if err != nil {
		return 0, err
	}
	windows.FindClose(h)
	if found.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		return 0, nil // Reserved0 has no meaning
	}
	return found.Reserved0, nil
}

// showFolder opens a folder in Explorer, which returns 1 also when it works.
func showFolder(path string) error {
	system, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(system, "explorer.exe"), path)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
