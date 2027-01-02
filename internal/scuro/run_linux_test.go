package scuro

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLocalCLI(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
case "$*" in
  "version -json") echo '{"version":"v0.1.0"}' ;;
  "ps -a -json") echo '{"schema_version":1,"vms":[]}' ;;
  "doctor -json") echo '{"schema_version":1,"ok":false,"findings":[{"level":"error","message":"KVM missing"}]}'; exit 1 ;;
  *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "scuro"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	view := NewSession(t.Context()).Overview()
	if view.Version != "v0.1.0" || view.Machines == nil || view.Doctor == nil || *view.Doctor.OK || view.Selectable {
		t.Fatalf("%+v", view)
	}
	if view.Target == nil || view.Target.UID != os.Getuid() || view.Target.Distribution != "" {
		t.Fatalf("%+v", view.Target)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := run(ctx, time.Second, []string{"scuro", "version", "-json"}); r.problem == "" || strings.Contains(r.problem, "in time") {
		t.Fatal("a cancelled command is not a slow one", r)
	}
	t.Setenv("PATH", t.TempDir())
	if NewSession(t.Context()).Overview().MachineError != missing {
		t.Fatal("missing CLI was not reported")
	}
	if r := run(t.Context(), time.Second, []string{"scuro"}); !r.unstarted {
		t.Fatal("a missing program cannot have changed anything", r)
	}
}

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

// A copy ends by itself when its standard input closes.
func TestHeld(t *testing.T) {
	stop, cancel := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, cancel)
	r := held(stop, time.Minute, []string{"sh", "-c", "cat; echo cleaned up >&2; exit 1"})
	if r.problem != "" || r.exit != 1 || r.stderr != "cleaned up\n" {
		t.Fatalf("%+v", r)
	}
	if r := held(t.Context(), time.Minute, []string{"echo", "x"}); r.exit != 0 || string(r.stdout) != "x\n" {
		t.Fatalf("%+v", r)
	}
	if r := held(t.Context(), time.Minute, []string{"/no/such/program"}); !r.unstarted {
		t.Fatalf("%+v", r)
	}
	if r := held(t.Context(), 50*time.Millisecond, []string{"sleep", "9"}); r.problem == "" {
		t.Fatalf("%+v", r)
	}
}

func TestStream(t *testing.T) {
	stop, cancel := context.WithCancel(t.Context())
	var got []string
	r := stream(stop, []string{"sh", "-c", "echo one; cat; echo two; echo cleaned up >&2; exit 130"}, func(out io.Reader) {
		lines := bufio.NewScanner(out)
		for lines.Scan() {
			got = append(got, lines.Text())
			cancel() // the input closes only now
		}
	})
	if r.exit != 130 || r.stderr != "cleaned up\n" || !slices.Equal(got, []string{"one", "two"}) {
		t.Fatalf("%+v %q", r, got)
	}
	// Without a reader, the command ends too.
	if r := stream(t.Context(), []string{"sh", "-c", "echo one; cat; echo two; exit 3"}, func(io.Reader) {}); r.exit != 3 {
		t.Fatalf("%+v", r)
	}
	if r := stream(t.Context(), []string{"/no/such/program"}, func(io.Reader) { t.Error("there is no output") }); !r.unstarted {
		t.Fatalf("%+v", r)
	}
}

// A command can start a program that outlives it, or that hangs with it.
func TestCommandsWithChildren(t *testing.T) {
	r := run(t.Context(), time.Minute, []string{"sh", "-c", "sleep 5 & echo x"})
	if r.problem != "" || r.exit != 0 || string(r.stdout) != "x\n" {
		t.Fatalf("%+v", r)
	}
	file := filepath.Join(t.TempDir(), "pid")
	if r := run(t.Context(), 300*time.Millisecond, []string{"sh", "-c", "sleep 60 & echo $! > " + file + "; wait"}); r.problem == "" {
		t.Fatalf("%+v", r)
	}
	b, _ := os.ReadFile(file)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	for range 100 {
		// A process without a parent that waits for it stays as a zombie.
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil || strings.Contains(string(stat), ") Z ") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the program that the command started still runs")
}

// Long remarks do not hide a good reply.
func TestLongDiagnostics(t *testing.T) {
	r := run(t.Context(), time.Minute, []string{"sh", "-c", "head -c 40000 /dev/zero | tr '\\0' x >&2; echo x"})
	if r.problem != "" || r.exit != 0 || string(r.stdout) != "x\n" || len(r.stderr) != 16<<10 {
		t.Fatalf("%+v", r)
	}
}

func TestSpecialFilesAreNotCopied(t *testing.T) {
	at := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(at, 0o600); err != nil {
		t.Skip(err)
	}
	s, _ := local(t)
	if p := s.PickSources([]string{at}); !strings.Contains(p.Error, "special file") {
		t.Fatalf("%+v", p)
	}
	if plain(at, fs.ModeIrregular) {
		t.Fatal("an unknown kind of file is accepted")
	}
}
