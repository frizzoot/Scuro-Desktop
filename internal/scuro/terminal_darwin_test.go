package scuro

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTerminalScript(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv("LOG", log)
	script, err := terminalScript([]string{"sh", "-c", `printf '[%s]' "$@" > "$LOG"`, "sh", "a b;$(id)", "it's", "", `\n "q"`, "two\nlines", "é"})
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(script); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatal(info, err)
	}
	if out, err := exec.Command(script).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if b, _ := os.ReadFile(log); string(b) != "[a b;$(id)][it's][]"+`[\n "q"]`+"[two\nlines][é]" {
		t.Errorf("arguments changed: %s", b)
	}
	if _, err := os.Stat(script); err == nil {
		t.Error("the script stays")
	}
}
