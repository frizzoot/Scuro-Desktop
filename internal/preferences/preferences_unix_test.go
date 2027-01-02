//go:build unix

package preferences

import (
	"path/filepath"
	"syscall"
	"testing"
)

// A pipe has no end, so reading one would stop the start of Desktop.
func TestPipeIsNoFile(t *testing.T) {
	at := filepath.Join(t.TempDir(), "host.json")
	if err := syscall.Mkfifo(at, 0o600); err != nil {
		t.Skip(err)
	}
	if h, err := File(at).Load(); h != nil || err == nil {
		t.Fatal(h, err)
	}
}
