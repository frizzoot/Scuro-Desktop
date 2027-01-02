package scuro

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// copying is a session with one machine and a host in WSL, so these tests use
// the paths of the platform that they run on. It keeps the Scuro command of each
// copy, which gets its result from answer.
func copying(t *testing.T, v fakeVM, answer func(stop context.Context, args []string) result) (*Session, *[][]string) {
	s, h := local(t, v)
	s.wsl, s.target = true, &Target{Kind: kindWSL, Distribution: "Ubuntu", User: "dev", UID: 1000}
	command := func(argv []string) []string {
		if !slices.Equal(argv[:5], []string{"--distribution", "Ubuntu", "--user", "dev", "--exec"}) {
			t.Errorf("another host: %q", argv)
		}
		return argv[5:]
	}
	s.exec = func(_ context.Context, _ time.Duration, argv []string) result {
		argv = command(argv)
		if argv[0] == "wslpath" {
			return result{stdout: []byte(linuxPath(argv[3]) + "\n")}
		}
		return h.scuro(argv[1:])
	}
	sent := &[][]string{}
	s.held = func(stop context.Context, _ time.Duration, argv []string) result {
		*sent = append(*sent, command(argv))
		return answer(stop, command(argv))
	}
	return s, sent
}

func linuxPath(path string) string {
	if drive, rest, ok := strings.Cut(filepath.ToSlash(path), ":/"); ok {
		return "/mnt/" + strings.ToLower(drive) + "/" + rest
	}
	return path
}

func copyDone(context.Context, []string) result {
	return reply(object{"schema_version": 1, "action": "cp", "name": "dev", "transport": "ssh"})
}

func write(t *testing.T, path, text string) string {
	t.Helper()
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil || os.WriteFile(path, []byte(text), 0o600) != nil {
		t.Fatal("no test file")
	}
	return path
}

func TestCopyToMachine(t *testing.T) {
	dir := t.TempDir()
	one, two := write(t, filepath.Join(dir, "a b.txt"), "12345"), write(t, filepath.Join(dir, "-c.txt"), "1")
	write(t, filepath.Join(dir, "tree", "x", "deep.txt"), "123")
	s, sent := copying(t, dev("boot-1"), copyDone)
	machine := ref(t, s, "dev")

	picked := s.PickSources([]string{one, two})
	if picked.Error != "" || picked.Files != 2 || picked.Bytes != 6 || picked.Folder || !slices.Equal(picked.Names, []string{"a b.txt", "-c.txt"}) {
		t.Fatalf("%+v", picked)
	}
	out := s.Copy(CopyRequest{Ref: machine, Path: " ~/new files ", Pick: picked.Ref})
	want := []string{"scuro", "cp", "-json", "-stdin-cancel", "-transport", "ssh", "-instance", "boot-1", linuxPath(one), linuxPath(two), "dev:./new files/"}
	if out.Status != done || out.Message != "2 files were copied to ~/new files/ in Development." || out.Name != "dev" || !slices.Equal((*sent)[0], want) {
		t.Fatalf("%+v\n%q", out, *sent)
	}
	if s.Copying() != "" || s.Pending() != "" {
		t.Fatal("the copy did not end")
	}

	tree := s.PickSources([]string{filepath.Join(dir, "tree")})
	out = s.Copy(CopyRequest{Ref: machine, Path: "/srv/", Pick: tree.Ref})
	if got := (*sent)[1]; out.Status != done || !tree.Folder || out.Message != "1 file was copied to /srv/ in Development." || !slices.Equal(got[8:], []string{"-r", linuxPath(filepath.Join(dir, "tree")), "dev:/srv/"}) {
		t.Fatalf("%+v\n%q", out, got)
	}

	// An earlier selection, and a folder that changed after it was measured.
	if out = s.Copy(CopyRequest{Ref: machine, Path: "~", Pick: picked.Ref}); out.Status != rejected {
		t.Fatalf("%+v", out)
	}
	write(t, filepath.Join(dir, "tree", "more.txt"), "1234")
	out = s.Copy(CopyRequest{Ref: machine, Path: "~", Pick: tree.Ref})
	if out.Status != changed || out.Pick == nil || out.Pick.Files != 2 || out.Pick.Bytes != 7 || len(*sent) != 2 {
		t.Fatalf("%+v", out)
	}
	if out = s.Copy(CopyRequest{Ref: machine, Path: "~", Pick: out.Pick.Ref}); out.Status != done || (*sent)[2][10] != "dev:./" {
		t.Fatalf("%+v\n%q", out, *sent)
	}
}

// Another file of the same size is not the one that the user picked.
func TestCopyNoticesAReplacedFile(t *testing.T) {
	tree := filepath.Join(t.TempDir(), "tree")
	file := write(t, filepath.Join(tree, "a"), "1234")
	s, sent := copying(t, dev("boot-1"), copyDone)
	q := CopyRequest{Ref: ref(t, s, "dev"), Path: "/srv", Pick: s.PickSources([]string{tree}).Ref}
	if err := os.Rename(file, filepath.Join(tree, "b")); err != nil {
		t.Fatal(err)
	}
	out := s.Copy(q)
	if out.Status != changed || len(*sent) != 0 {
		t.Fatalf("another name: %+v", out)
	}
	q.Pick = out.Pick.Ref
	later := time.Now().Add(time.Hour)
	if write(t, filepath.Join(tree, "b"), "5678"); os.Chtimes(filepath.Join(tree, "b"), later, later) != nil {
		t.Fatal("no time")
	}
	if out = s.Copy(q); out.Status != changed || len(*sent) != 0 {
		t.Fatalf("another content: %+v", out)
	}
	q.Pick = out.Pick.Ref
	if out = s.Copy(q); out.Status != done {
		t.Fatalf("%+v", out)
	}
}

// A copy can be cancelled before anything is sent.
func TestCancelBeforeTheCopy(t *testing.T) {
	s, sent := copying(t, dev("boot-1"), copyDone)
	q := CopyRequest{Ref: ref(t, s, "dev"), Path: "/srv", Pick: s.PickSources([]string{write(t, filepath.Join(t.TempDir(), "x"), "1")}).Ref}
	scuro := s.exec
	s.exec = func(ctx context.Context, limit time.Duration, argv []string) result {
		s.CancelCopy()
		if ctx.Err() == nil {
			t.Error("the read before the copy continues")
		}
		return scuro(ctx, limit, argv)
	}
	if out := s.Copy(q); out.Status != cancelled || len(*sent) != 0 {
		t.Fatalf("%+v", out)
	}
}

func TestCopyRefusesSelection(t *testing.T) {
	dir := t.TempDir()
	s, _ := local(t)
	if p := s.PickSources(nil); !p.Cancelled {
		t.Fatalf("%+v", p)
	}
	for name, make := range map[string]func(at string) error{
		"no files":           func(at string) error { return os.Mkdir(at, 0o700) },
		"cannot read":        func(string) error { return nil },
		"a complete drive":   nil,
		"link or a special ": func(at string) error { return os.Symlink(dir, at) },
	} {
		at := filepath.Join(dir, digest(name))
		if make == nil {
			at = filepath.VolumeName(dir) + string(filepath.Separator)
		} else if err := make(at); err != nil {
			t.Skip(err) // Windows can refuse a link
		}
		if p := s.PickSources([]string{at}); !strings.Contains(p.Error, name) || p.Ref != "" {
			t.Errorf("%s: %+v", name, p)
		}
	}
	if p := s.PickPlace(filepath.Join(dir, "none")); p.Error == "" {
		t.Fatalf("%+v", p)
	}
}

func TestCopyFromMachine(t *testing.T) {
	dir := t.TempDir()
	arrives := true
	answer := copyDone
	s, sent := copying(t, dev("boot-1"), func(stop context.Context, argv []string) result {
		if folder := localPath(argv[len(argv)-1]); arrives {
			write(t, filepath.Join(folder, "out.txt"), "text")
		}
		return answer(stop, argv)
	})
	shown := ""
	s.show = func(folder string) error { shown = folder; return nil }
	machine := ref(t, s, "dev")
	place := s.PickPlace(dir)
	q := CopyRequest{Ref: machine, From: true, Path: "/var/log/out.txt", Pick: place.Ref}

	for i := range 2 {
		out := s.Copy(q)
		args := (*sent)[i]
		if out.Status != done || !out.Received || !slices.Equal(args[8:10], []string{"-r", "dev:/var/log/out.txt"}) || !strings.HasPrefix(args[10], linuxPath(dir)+"/dev 20") || !strings.HasSuffix(args[10], "/") {
			t.Fatalf("%+v\n%q", out, args)
		}
	}
	made, _ := os.ReadDir(dir)
	if len(made) != 2 {
		t.Fatal("two copies share a folder", made)
	}
	if info, _ := made[0].Info(); !onWindows && info.Mode().Perm() != 0o700 {
		t.Fatal("other accounts can read the copy", info.Mode())
	}
	if s.OpenReceived() != "" || linuxPath(shown)+"/" != (*sent)[1][10] {
		t.Fatal("another folder opened", shown)
	}

	// A copy that fails keeps what arrived, and leaves no empty folder.
	answer = func(context.Context, []string) result { return fail("the copy from dev failed: connection lost") }
	if out := s.Copy(q); out.Status != failed || !out.Received || !strings.Contains(out.Message, "What arrived is in ") {
		t.Fatalf("%+v", out)
	}
	arrives = false
	if out := s.Copy(q); out.Status != failed || out.Received || out.Message != "the copy from dev failed: connection lost." {
		t.Fatalf("%+v", out)
	}
	if made, _ := os.ReadDir(dir); len(made) != 3 {
		t.Fatal(made)
	}
	if s.OpenReceived(); linuxPath(shown)+"/" != (*sent)[2][10] {
		t.Fatal("a removed folder opened", shown)
	}
}

func TestRemotePath(t *testing.T) {
	for _, c := range []struct {
		text, way string
		from      bool
		want      string
		shown     string
	}{
		{"~", overSSH, false, "./", "~/"},
		{"~/", overSSH, false, "./", "~/"},
		{"~/a/../b", overSSH, false, "./b/", "~/b/"},
		{"/", overHost, false, "/", "/"},
		{"/srv//x/", overHost, false, "/srv/x/", "/srv/x/"},
		{"/srv/x/", overHost, true, "/srv/x", "/srv/x"},
		{"~/-x y", overSSH, true, "./-x y", "~/-x y"},
		{"~/a:b", overSSH, true, "./a:b", "~/a:b"},
		{"~", overSSH, true, "", ""},
		{"/", overHost, true, "", ""},
		{"~/..", overSSH, true, "", ""},
		{"~/x", overHost, true, "", ""},
		{"~root/x", overSSH, true, "", ""},
		{"x", overHost, false, "", ""},
		{"x", overSSH, false, "./x/", "~/x/"},
		{"", overSSH, false, "", ""},
		{`~/a"b`, overSSH, false, "", ""},
		{`C:\x`, overSSH, false, "", ""},
		{"/tmp/*", overSSH, true, "", ""},
		{"/tmp/$(id)", overSSH, true, "", ""},
		{"/tmp/a\nb", overSSH, true, "", ""},
		{"/tmp/a;id", overSSH, false, "", ""},
		{"/tmp/a|id", overSSH, true, "", ""},
		{"/tmp/a&id", overSSH, true, "", ""},
		{"/tmp/>a", overSSH, true, "", ""},
		{"/tmp/<a", overSSH, true, "", ""},
		{"/tmp/it's (1) #2", overSSH, true, "/tmp/it's (1) #2", "/tmp/it's (1) #2"},
		{"/tmp/R&D", overHost, true, "/tmp/R&D", "/tmp/R&D"},
	} {
		got, problem := remotePath(c.text, c.way, c.from)
		if got != c.want || (problem == "") != (c.want != "") || got != "" && shownPath(got) != c.shown {
			t.Errorf("%q: %q, %q", c.text, got, problem)
		}
	}
}

func TestCopyWay(t *testing.T) {
	for _, c := range []struct {
		state string
		ports []int
		exec  bool
		want  string
	}{
		{"running", []int{22, 80}, true, overSSH},
		{"running", []int{80, 2222}, false, overSSH},
		{"running", []int{8080}, true, overHost},
		{"running", []int{8080}, false, overSSH},
		{"running", nil, true, overHost},
		{"running", []int{80, 81}, false, ""},
		{"running", nil, false, ""},
		{"paused", []int{22}, true, ""},
		{"stopped", []int{22}, true, ""},
	} {
		v := dev("boot-1")
		v.State, v.Ports = c.state, c.ports
		s, h := local(t, v)
		h.before = func(args []string) *result {
			if args[0] != "info" {
				return nil
			}
			r := reply(object{"schema_version": 1, "name": "dev", "info": object{"live": true, "host_exec": c.exec}})
			return &r
		}
		if d := s.Details(ref(t, s, "dev")); d.Error != nil || d.Copy != c.want {
			t.Errorf("%+v: %q %v", c, d.Copy, d.Error)
		}
	}
}

func TestCopyResult(t *testing.T) {
	file := write(t, filepath.Join(t.TempDir(), "x"), "1")
	for name, c := range map[string]struct {
		r      result
		status string
		says   string
	}{
		"other machine": {reply(object{"schema_version": 1, "action": "cp", "name": "web"}), unknown, "Check /srv/ in Development"},
		"killed":        {result{problem: "The read was cancelled."}, unknown, "did not confirm"},
		"old Scuro":     {result{exit: 2, stderr: "flag provided but not defined: -json"}, rejected, "Update Scuro"},
		"no Scuro":      {result{problem: missing, unstarted: true}, rejected, missing},
		"failure":       {result{exit: 1, stderr: "Error: The SSH server in the VM accepted no key\n    Hint: Unlock the key\n"}, failed, "accepted no key. Unlock the key"},
	} {
		t.Run(name, func(t *testing.T) {
			s, sent := copying(t, dev("boot-1"), func(context.Context, []string) result { return c.r })
			machine := ref(t, s, "dev")
			out := s.Copy(CopyRequest{Ref: machine, Path: "/srv", Pick: s.PickSources([]string{file}).Ref})
			if out.Status != c.status || !strings.Contains(out.Message, c.says) || len(*sent) != 1 || s.Copying() != "" {
				t.Fatalf("%+v", out)
			}
		})
	}
}

func TestCopyChecksMachine(t *testing.T) {
	file := write(t, filepath.Join(t.TempDir(), "x"), "1")
	s, h := local(t, dev("boot-1"))
	s.held = func(context.Context, time.Duration, []string) result { t.Error("a copy was sent"); return result{} }
	machine := ref(t, s, "dev")
	q := CopyRequest{Ref: machine, Path: "/srv", Pick: s.PickSources([]string{file}).Ref}
	h.set(func() { h.vms[0].Instance = "boot-2" })
	if out := s.Copy(q); out.Status != rejected || !strings.Contains(out.Message, "restarted or was replaced") {
		t.Fatalf("%+v", out)
	}
	h.set(func() { h.vms[0] = dev("boot-1"); h.vms[0].Ports = []int{80, 81} })
	if out := s.Copy(q); out.Status != rejected || !strings.Contains(out.Message, "allows no copies") {
		t.Fatalf("%+v", out)
	}
	if out := s.Copy(CopyRequest{Ref: "none", Path: "/srv", Pick: q.Pick}); out.Status != rejected {
		t.Fatalf("%+v", out)
	}
}

// Other changes go on during a copy. Only a second copy has to wait.
func TestCopyHasItsOwnPlace(t *testing.T) {
	file := write(t, filepath.Join(t.TempDir(), "x"), "1")
	runs := make(chan struct{})
	s, _ := copying(t, dev("boot-1"), func(stop context.Context, _ []string) result {
		close(runs)
		<-stop.Done()
		return fail("The copy was cancelled")
	})
	machine := ref(t, s, "dev")
	q := CopyRequest{Ref: machine, Path: "/srv", Pick: s.PickSources([]string{file}).Ref}
	ended := make(chan Outcome)
	go func() { ended <- s.Copy(q) }()
	<-runs
	if s.Copying() != "Development" || s.Pending() != "" {
		t.Fatal("the copy is not shown")
	}
	if out := s.Copy(q); out.Status != rejected || !strings.Contains(out.Message, "Wait for the copy with Development") {
		t.Fatalf("%+v", out)
	}
	if out := s.Change(machine, Pause); out.Status != done {
		t.Fatalf("%+v", out)
	}
	if sel := s.Select(kindWSL, "Ubuntu"); sel.Error == nil {
		t.Fatal("the host changed during a copy")
	}
	s.CancelCopy()
	if out := <-ended; out.Status != cancelled || s.Copying() != "" {
		t.Fatalf("%+v", out)
	}
	s.CancelCopy() // nothing runs
}

func TestCopyTranslatesOnce(t *testing.T) {
	dir := t.TempDir()
	files := []string{write(t, filepath.Join(dir, "a.txt"), "1"), write(t, filepath.Join(dir, "b.txt"), "1")}
	s, sent := copying(t, dev("boot-1"), copyDone)
	machine := ref(t, s, "dev")
	translated, scuro := 0, s.exec
	s.exec = func(ctx context.Context, limit time.Duration, argv []string) result {
		if argv[5] == "wslpath" {
			translated++
		}
		return scuro(ctx, limit, argv)
	}
	q := CopyRequest{Ref: machine, Path: "~", Pick: s.PickSources(files).Ref}
	if out := s.Copy(q); out.Status != done || translated != 1 {
		t.Fatalf("%+v %d", out, translated)
	}
	s.exec = func(ctx context.Context, limit time.Duration, argv []string) result {
		if argv[5] == "wslpath" {
			return result{exit: 1}
		}
		return scuro(ctx, limit, argv)
	}
	if out := s.Copy(q); out.Status != rejected || !strings.Contains(out.Message, "cannot reach these files from Ubuntu") || len(*sent) != 1 {
		t.Fatalf("%+v", out)
	}
	place := s.PickPlace(dir)
	if out := s.Copy(CopyRequest{Ref: machine, From: true, Path: "/x", Pick: place.Ref}); out.Status != rejected || len(*sent) != 1 {
		t.Fatalf("%+v", out)
	}
	if left, _ := os.ReadDir(dir); len(left) != 2 {
		t.Fatal("the new folder stayed", left)
	}
}

func TestCopyOverHostCommands(t *testing.T) {
	v := dev("boot-1")
	v.Ports = nil
	s, sent := copying(t, v, copyDone)
	scuro := s.exec
	s.exec = func(ctx context.Context, limit time.Duration, argv []string) result {
		if argv[6] == "info" {
			return reply(object{"schema_version": 1, "name": "dev", "info": object{"live": true, "host_exec": true}})
		}
		return scuro(ctx, limit, argv)
	}
	q := CopyRequest{Ref: ref(t, s, "dev"), Path: "/srv", Pick: s.PickSources([]string{write(t, filepath.Join(t.TempDir(), "x"), "1")}).Ref}
	if out := s.Copy(q); out.Status != done || !slices.Equal((*sent)[0][4:6], []string{"-transport", "agent"}) {
		t.Fatalf("%+v %q", out, *sent)
	}
	q.Path = "~"
	if out := s.Copy(q); out.Status != rejected || !strings.Contains(out.Message, "starts with a slash") {
		t.Fatalf("%+v", out)
	}
}
