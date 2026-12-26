package preferences

import (
	"os"
	"path/filepath"
)

// PageFolder is the folder where WebView2 keeps the display settings. By
// default WebView2 names it after the file of the program, so a renamed copy
// starts with new settings. This is the folder of a program that keeps its own
// name. An empty path selects the default.
func PageFolder() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "scuro-desktop.exe")
}
