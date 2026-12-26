package preferences

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHostFile(t *testing.T) {
	f := File(filepath.Join(t.TempDir(), "new", "host.json"))
	if h, err := f.Load(); h != nil || err != nil {
		t.Fatal("a missing file is not a selection", h, err)
	}
	want := Host{Distribution: "Test Distribution é", User: "dev", UID: 1000}
	for range 2 {
		if err := f.Save(want); err != nil {
			t.Fatal(err)
		}
	}
	if h, err := f.Load(); err != nil || *h != want {
		t.Fatal(h, err)
	}
	if st, err := os.Stat(string(f)); err != nil || (runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0) {
		t.Fatal("the file is readable by others", err)
	}
	if left, _ := os.ReadDir(filepath.Dir(string(f))); len(left) != 1 {
		t.Fatal("temporary files remain", left)
	}
	for _, bad := range []string{"", "{", `{"version":2,"distribution":"a","user":"b"}`, `{"version":1,"user":"b"}`, `{"version":1,"distribution":"a","user":"b","uid":-1}`, `{"version":1,"distribution":"a","user":"b"}`, `{"version":1,"distribution":"a","user":"b","uid":0}` + strings.Repeat(" ", most)} {
		if err := os.WriteFile(string(f), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if h, err := f.Load(); h != nil || err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	for range 2 {
		if err := f.Clear(); err != nil {
			t.Fatal(err)
		}
	}
	if File("").Save(want) == nil {
		t.Fatal("saved without a directory")
	}
}
