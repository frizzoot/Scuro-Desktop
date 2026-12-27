package window

import "golang.org/x/sys/windows"

// Ask shows a question with Yes, No and Cancel. Wails has no such dialog.
func Ask(title, text string) Answer {
	t, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return Cancel
	}
	m, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return Cancel
	}
	// The window is the owner, so it takes no input while the question is open.
	answer, err := windows.MessageBox(windows.HWND(own()), m, t, windows.MB_YESNOCANCEL|windows.MB_ICONWARNING)
	switch {
	case err != nil, answer == 7: // a question that cannot open must not keep the window open
		return No
	case answer == 6:
		return Yes
	}
	return Cancel
}
