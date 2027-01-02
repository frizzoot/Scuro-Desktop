package scuro

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestTerminal(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	// Only the programs of this test and a shell: a terminal that is installed
	// on this computer must not open.
	if sh, err := exec.LookPath("sh"); err != nil {
		t.Fatal(err)
	} else if err := os.Symlink(sh, filepath.Join(dir, "sh")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("LOG", log)
	write("xdg-terminal-exec", `exec "$@"`)
	write("scuro", `printf '[%s]' "$@" > "$LOG"`)
	if err := openTerminal([]string{"scuro", "ssh", "-instance", "a b;$(id)", "@dev"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(log); string(b) != "[ssh][-instance][a b;$(id)][@dev]" {
		t.Fatalf("arguments changed: %s", b)
	}
	write("xdg-terminal-exec", "exit 1")
	if openTerminal([]string{"scuro"}) == nil {
		t.Fatal("a failed launch was reported as open")
	}
	write("kitty", `exec "$@"`)
	os.Remove(log)
	if err := openTerminal([]string{"scuro", "logs"}); err != nil {
		t.Fatal("the next terminal was not tried", err)
	}
	if b, _ := os.ReadFile(log); string(b) != "[logs]" {
		t.Fatalf("%s", b)
	}
	t.Setenv("PATH", t.TempDir())
	if openTerminal([]string{"scuro"}) == nil {
		t.Fatal("no terminal is installed")
	}
}
