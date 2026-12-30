package scuro

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVaultCommandStopsScuro(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	ready := filepath.Join(dir, "scuro-ready")
	t.Setenv("VAULT_TEST_READY", ready)
	scuro := `#!/bin/sh
trap 'exit 130' TERM
touch "$VAULT_TEST_READY"
while :; do sleep 0.05; done
`
	if err := os.WriteFile(filepath.Join(dir, "scuro"), []byte(scuro), 0700); err != nil {
		t.Fatal(err)
	}
	stop, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan result, 1)
	go func() {
		done <- held(stop, 5*time.Second, []string{"sh", "-c", vaultCommand, "sh", "backup", "linux"})
	}()
	deadline := time.After(4 * time.Second)
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		select {
		case <-poll.C:
		case <-deadline:
			t.Fatal("Scuro did not start")
		}
	}
	cancel()
	r := <-done
	if r.exit != 130 || r.problem != "" {
		t.Fatalf("Scuro did not handle TERM: %+v", r)
	}
}

func TestVaultCommandChecksKeyFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	identity := filepath.Join(dir, "identity key")
	archive := filepath.Join(dir, "vault archive")
	if err := os.WriteFile(identity, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(identity, 0644); err != nil {
		t.Fatal(err)
	}
	scuro := "#!/bin/sh\nprintf '%s\\n' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "scuro"), []byte(scuro), 0700); err != nil {
		t.Fatal(err)
	}
	run := func(platform string) result {
		return held(t.Context(), 3*time.Second, []string{"sh", "-c", vaultCommand, "sh", "verify", platform, identity, archive})
	}
	if r := run("linux"); r.exit != 2 || !strings.Contains(r.stderr, "Remove group and other permissions") {
		t.Fatalf("accepted readable key: %+v", r)
	}
	if err := os.Chmod(identity, 0600); err != nil {
		t.Fatal(err)
	}
	if r := run("linux"); r.exit != 0 || string(r.stdout) != "vault\nverify\n-identity\n"+identity+"\n"+archive+"\n" {
		t.Fatalf("private key path did not reach the CLI: %+v", r)
	}
	stat := `#!/bin/sh
case "$1" in
	-f) printf '9p\n' ;;
	*) /usr/bin/stat "$@" ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0700); err != nil {
		t.Fatal(err)
	}
	if r := run("wsl"); r.exit != 2 || !strings.Contains(r.stderr, "distribution’s Linux filesystem") {
		t.Fatalf("accepted a Windows-mounted private key: %+v", r)
	}
}
