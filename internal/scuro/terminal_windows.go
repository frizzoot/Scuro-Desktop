package scuro

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const onWindows = true

// openTerminal starts wsl.exe or ssh.exe in a console window of its own. Windows shows
// it in the terminal that the user prefers. No other launcher parses the
// arguments. os/exec cannot do this: it always replaces the console handles.
func openTerminal(argv []string) error {
	path, args, err := program(argv)
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{path}, args...)))
	if err != nil {
		return err
	}
	var info windows.StartupInfo
	info.Cb = uint32(unsafe.Sizeof(info))
	var process windows.ProcessInformation
	if err := windows.CreateProcess(name, line, nil, nil, false, windows.CREATE_NEW_CONSOLE, nil, nil, &info, &process); err != nil {
		return err
	}
	defer windows.CloseHandle(process.Process)
	defer windows.CloseHandle(process.Thread)
	// A command that fails at once closes its window before anyone can read it.
	event, err := windows.WaitForSingleObject(process.Process, 1500)
	if err == nil && event == windows.WAIT_OBJECT_0 {
		var code uint32
		if windows.GetExitCodeProcess(process.Process, &code) == nil && code != 0 {
			return errors.New("the command ended at once")
		}
	}
	return nil
}
