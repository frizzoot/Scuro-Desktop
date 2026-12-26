package preferences

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowFile(t *testing.T) {
	f := WindowFile(filepath.Join(t.TempDir(), "new", "window.json"))
	if w, err := f.Load(); w != nil || err != nil {
		t.Fatal("a missing file is not a place", w, err)
	}
	for _, want := range []Window{
		{Width: 900, Height: 600},
		{Width: 1400, Height: 950, X: -1920, Y: -40, DPI: 120, Maximized: true},
	} {
		if err := f.Save(want); err != nil {
			t.Fatal(err)
		}
		if w, err := f.Load(); err != nil || *w != want {
			t.Fatal(w, err)
		}
	}
	for _, bad := range []string{
		"", "{", `{"version":2,"width":900,"height":600}`, `{"version":1}`, `{"version":1,"width":-900,"height":600}`,
		`{"version":1,"width":900,"height":99999999}`, `{"version":1,"width":900,"height":600,"x":99999999}`, `{"version":1,"width":900,"height":600,"dpi":-1}`, `{"version":1,"width":900,"height":600,"dpi":1}`,
	} {
		if err := os.WriteFile(string(f), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if w, err := f.Load(); w != nil || err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if WindowFile("").Save(Window{}) == nil {
		t.Fatal("saved without a directory")
	}
}
