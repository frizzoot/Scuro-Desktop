package preferences

import (
	"path/filepath"
	"testing"
)

func TestPageFolder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	// Earlier versions used this folder, unless the user renamed the program.
	if got, want := PageFolder(), filepath.Join(dir, "scuro-desktop.exe"); got != want {
		t.Fatalf("%q is not %q", got, want)
	}
}
