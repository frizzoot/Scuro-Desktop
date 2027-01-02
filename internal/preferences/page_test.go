package preferences

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestPageFolder(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("a Mac has no WebView2")
	}
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	// Earlier versions used this folder, unless the user renamed the program.
	if got, want := PageFolder(), filepath.Join(dir, "scuro-desktop.exe"); got != want {
		t.Fatalf("%q is not %q", got, want)
	}
}
