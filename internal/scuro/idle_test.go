package scuro

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// keeping is a session on Windows that keeps its distribution running.
func keeping(t *testing.T) (*Session, *fakeWSL, *[][]string) {
	s, w := windowsSession(t)
	s.idle = func(ctx context.Context, _ []string) { <-ctx.Done() }
	left := new([][]string)
	s.leave = func(argv []string) error { *left = append(*left, argv); return nil }
	return s, w, left
}

// ending counts the machines that end, and names their distribution.
func ending(s *Session) (int, string) {
	c := s.Closing()
	return len(c.Machines), c.Distribution
}

func TestClosing(t *testing.T) {
	s, w, left := keeping(t)
	if n, _ := ending(s); n != 0 {
		t.Errorf("before the first read: %d", n)
	}
	s.Overview()
	if n, d := ending(s); n != 1 || d != "Ubuntu" {
		t.Errorf("got %d in %q", n, d)
	}
	// The page can stop each of them.
	if c := s.Closing(); c.Empty() || !s.CanEnd() || s.Change(c.Machines[0].Ref, Stop).Status == rejected {
		t.Errorf("got %+v", c)
	}
	w.hosts["Ubuntu"].set(func() { w.hosts["Ubuntu"].vms[0].State = "running" })
	s.Overview()
	if err := s.KeepMachines(); err != nil {
		t.Error(err)
	}
	if want := []string{"--distribution", "Ubuntu", "--user", "dev", "--exec", "sh", "-c", whileRunning}; len(*left) != 1 || !slices.Equal((*left)[0], want) {
		t.Errorf("left %q", *left)
	}
	// The host does not answer: the last read counts.
	w.hosts["Ubuntu"].set(func() {
		w.hosts["Ubuntu"].before = func([]string) *result { return &result{problem: "slow"} }
	})
	if n, _ := ending(s); n != 1 {
		t.Errorf("without an answer: %d", n)
	}
	// The machine stopped after the last read.
	w.hosts["Ubuntu"].set(func() {
		w.hosts["Ubuntu"].before = func([]string) *result { return &result{stdout: []byte(`{"schema_version":1,"vms":[]}`)} }
	})
	if n, _ := ending(s); n != 0 {
		t.Errorf("after the stop: %d", n)
	}
	w.hosts["Ubuntu"].set(func() { w.hosts["Ubuntu"].before = nil })
	s.wslconfig = filepath.Join(t.TempDir(), ".wslconfig")
	if err := os.WriteFile(s.wslconfig, []byte("[general]\r\ninstanceIdleTimeout = -1\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, _ := ending(s); n != 0 {
		t.Errorf("WSL does not stop it: %d", n)
	}
	if err := s.KeepMachines(); err != nil || len(*left) != 1 {
		t.Errorf("WSL does not stop it, but Desktop left %q, %v", *left, err)
	}
	l, _ := local(t, dev("boot"))
	l.Overview()
	if n, _ := ending(l); n != 0 {
		t.Errorf("on Linux: %d", n)
	}
	l.leave = s.leave
	if err := l.KeepMachines(); err != nil || len(*left) != 1 {
		t.Errorf("on Linux, Desktop left %q, %v", *left, err)
	}
	if l.CanEnd() {
		t.Error("on Linux, nothing ends")
	}
	l.writing, l.copying = "Development", "Research"
	if c := l.Closing(); !l.CanEnd() || c.Change != "Development" || c.Copying != "Research" || c.Empty() {
		t.Errorf("work: %+v", c)
	}
}

// Another host on screen does not end the machines of the first one.
func TestSelectKeepsMachines(t *testing.T) {
	s, w, _ := keeping(t)
	left := make(chan []string, 9)
	s.leave = func(argv []string) error { left <- argv; return nil }
	s.Overview()
	s.Select(kindWSL, "Test Space é")
	select {
	case argv := <-left:
		if argv[1] != "Ubuntu" || argv[len(argv)-1] != whileRunning {
			t.Errorf("left %q", argv)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the first host was not kept")
	}
	w.hosts["Test Space é"].set(func() { w.hosts["Test Space é"].vms[0].State = "stopped" })
	s.Overview()
	s.Select(kindWSL, "Ubuntu")
	time.Sleep(50 * time.Millisecond)
	if len(left) != 0 {
		t.Error("kept a host without a running machine")
	}
}

func TestNeverIdle(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".wslconfig")
	if neverIdle(path) || neverIdle("") {
		t.Error("no file")
	}
	for text, want := range map[string]bool{
		"[general]\ninstanceIdleTimeout=-1":                                         true,
		"\ufeff[General]\r\nInstanceIdleTimeout = -1 # stay\r\n":                    true,
		"[wsl2]\nmemory=8GB\n\n[general]\ninstanceIdleTimeout=-1\n[experimental]\n": true,
		"[wsl2]\ninstanceIdleTimeout=-1":                                            false,
		"[wsl2]\nvmIdleTimeout=-1":                                                  false,
		"[general]\n#instanceIdleTimeout=-1":                                        false,
		"[general]\ninstanceIdleTimeout=15000":                                      false,
		"[general]\ninstanceIdleTimeout":                                            false,
		"":                                                                          false,
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if neverIdle(path) != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
}

// The script ends after the last machine does.
func TestWhileRunning(t *testing.T) {
	if onWindows {
		t.Skip("needs a shell")
	}
	if strings.ContainsAny(whileRunning, `"'\`) {
		t.Error("wsl.exe can change these characters")
	}
	dir := t.TempDir()
	for name, script := range map[string]string{
		"scuro": "#!/bin/sh\n[ \"$*\" = 'ps -json' ] || exit 2\necho x >> " + dir + "/reads\nif [ $(wc -l < " + dir + "/reads) -lt 3 ]; then echo '{\"schema_version\":1,\"vms\":[{\"instance\":\"A\"}]}'; else echo '{\"schema_version\":1,\"vms\":[]}'; fi\n",
		"sleep": "#!/bin/sh\necho \"$1\" >> " + dir + "/waits\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", whileRunning)
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if waits, _ := os.ReadFile(filepath.Join(dir, "waits")); string(waits) != "30\n30\n" {
		t.Errorf("waited %q", waits)
	}
}
