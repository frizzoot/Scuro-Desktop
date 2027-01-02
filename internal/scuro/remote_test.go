package scuro

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

// testKey is a host key with this text in place of a real one.
func testKey(text string) string {
	kind := "ssh-ed25519"
	blob := append([]byte{0, 0, 0, byte(len(kind))}, kind...)
	return kind + " " + base64.StdEncoding.EncodeToString(append(blob, text...))
}

// fakeSSH stands in for the ssh client of this computer and for the hosts that it
// reaches. A host has one key and one Scuro.
type fakeSSH struct {
	t     *testing.T
	mu    sync.Mutex
	hosts map[string]*sshServer // by address
	dials int                   // connections with a session
	opens [][]string            // terminals
}

type sshServer struct {
	*fakeHost
	key     string
	refuse  string // the message of ssh in place of a login
	noSuch  bool   // a Scuro without sessions
	noScuro bool
	full    bool                      // no space for a copy
	cut     bool                      // the connection of a copy ends
	packs   func(out io.Writer) error // sends this in place of an archive
	user    string
	hold    chan struct{} // a reply of "report" waits for it
	deaf    bool          // requests get no reply
	stuck   chan struct{} // nothing reads the requests until it is closed
	pipes   []*fakePipe
	kept    []string          // commands that outlast the connection
	typed   string            // into the standard input of commands
	files   map[string]string // that the sessions made, as long as they are there
	waiting int               // files that a command in a terminal did not take yet
	sent    int               // files that the sessions made
	folders []string          // that the session made, and removed again
	t       *testing.T
}

// A fakePipe is one connection.
type fakePipe struct {
	in  *io.PipeReader
	out *io.PipeWriter
	end chan struct{}
}

func (p *fakePipe) cut() { p.in.Close(); p.out.Close() }

// remoteSession is a Desktop on a computer without a Scuro of its own, with two
// hosts in its list.
func remoteSession(t *testing.T) (*Session, *fakeSSH) {
	f := &fakeSSH{t: t, hosts: map[string]*sshServer{
		"192.0.2.1":       {fakeHost: &fakeHost{uid: 1000, vms: []fakeVM{dev("boot-a")}}, key: testKey("one"), user: "ann", files: map[string]string{}, t: t},
		"two.example.com": {fakeHost: &fakeHost{uid: 1001, vms: []fakeVM{dev("boot-b")}}, key: testKey("two"), user: "bob", files: map[string]string{}, t: t},
	}}
	dir := t.TempDir()
	s := NewSession(t.Context())
	s.wsl, s.local = false, false
	s.temp, s.sshFolder = filepath.Join(dir, "edits"), filepath.Join(dir, "My %Config", "ssh")
	s.prefs, s.hosts = preferences.File(filepath.Join(dir, "host.json")), preferences.RemotesFile(filepath.Join(dir, "hosts.json"))
	if err := s.hosts.Save([]preferences.Remote{
		{Name: "One", Address: "192.0.2.1", Port: 22, User: "ann", UID: 1000, HostKey: testKey("one")},
		{Name: "Two", Address: "two.example.com", Port: 2222, User: "bob", UID: 1001, HostKey: testKey("two"), Identity: filepath.Join(dir, "a key")},
	}); err != nil {
		t.Fatal(err)
	}
	s.exec, s.dial = f.exec, f.dial
	s.open = func(argv []string) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.opens = append(f.opens, argv)
		return nil
	}
	s.held = func(stop context.Context, limit time.Duration, argv []string) result {
		return f.exec(stop, limit, argv)
	}
	s.stream = func(ctx context.Context, argv []string, use streamUser) result {
		r := f.exec(ctx, 0, argv)
		use(strings.NewReader(string(r.stdout)), io.Discard)
		return r
	}
	return s, f
}

// connect checks the command line and the configuration as OpenSSH reads them. It
// returns the command, or the failure of the login.
func (f *fakeSSH) connect(argv []string) (*sshServer, string, string) {
	f.t.Helper()
	if len(argv) != 6 || argv[0] != "ssh" || argv[1] != "-F" || argv[4] != sshHost || !slices.Contains([]string{"-T", "-t"}, argv[3]) {
		f.t.Errorf("unexpected command %q", argv)
		return nil, "", "usage"
	}
	text, err := os.ReadFile(argv[2])
	if err != nil {
		f.t.Error(err)
		return nil, "", "no configuration"
	}
	set := map[string]string{}
	for row := range strings.Lines(string(text)) {
		name, value, _ := strings.Cut(strings.TrimSpace(row), " ")
		if set[name] != "" {
			f.t.Errorf("%s is there twice", name)
		}
		if strings.HasPrefix(value, `"`) {
			value = strings.ReplaceAll(strings.Trim(value, `"`), "%%", "%")
			value = strings.ReplaceAll(value, `\\`, `\`)
		}
		set[name] = value
	}
	for name, want := range map[string]string{
		"BatchMode": "yes", "ForwardAgent": "no", "ForwardX11": "no", "ClearAllForwardings": "yes", "PermitLocalCommand": "no", "ProxyCommand": "none",
		"ControlMaster": "no", "ControlPath": "none", "PasswordAuthentication": "no", "KbdInteractiveAuthentication": "no", "UpdateHostKeys": "no",
		"HostKeyAlias": sshHost, "GlobalKnownHostsFile": set["UserKnownHostsFile"],
	} {
		if set[name] != want {
			f.t.Errorf("%s is %q", name, set[name])
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	h := f.hosts[set["HostName"]]
	if h == nil {
		return nil, "", "ssh: connect to host " + set["HostName"] + " port " + set["Port"] + ": Connection refused\r\n"
	}
	known, _ := os.ReadFile(set["UserKnownHostsFile"])
	entry := sshHost + " " + h.key + "\n"
	switch {
	case set["StrictHostKeyChecking"] == "accept-new" && len(known) == 0:
		if set["PreferredAuthentications"] != "none" {
			f.t.Error("a login with a key that the user did not compare")
		}
		if err := os.WriteFile(set["UserKnownHostsFile"], []byte(entry), 0o600); err != nil {
			f.t.Error(err)
		}
		return nil, "", "ann@host: Permission denied (publickey)."
	case set["StrictHostKeyChecking"] != "yes" || string(known) != entry:
		return nil, "", "@@@@\n@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @\n@@@@\nHost key verification failed."
	case h.refuse != "":
		return nil, "", h.refuse
	case set["User"] != h.user:
		return nil, "", set["User"] + "@host: Permission denied (publickey)."
	}
	return h, argv[5], ""
}

func (f *fakeSSH) exec(_ context.Context, _ time.Duration, argv []string) result {
	h, command, failure := f.connect(argv)
	switch {
	case failure != "":
		return result{exit: 255, stderr: failure}
	case command == "id -u":
		return result{stdout: []byte(map[int]string{1000: "1000\n", 1001: "1001\n"}[h.uid])}
	case h.noScuro:
		return result{exit: 127, stderr: "sh: 1: scuro: not found"}
	}
	args := strings.Fields(command)
	if args[0] != "scuro" {
		f.t.Errorf("unexpected command %q", command)
	}
	return h.scuro(args[1:])
}

func (f *fakeSSH) dial(argv []string) (*pipe, error) {
	h, command, failure := f.connect(argv)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	p := &fakePipe{inR, outW, make(chan struct{})}
	diag, exit := failure, 255
	switch {
	case failure != "":
	case strings.HasPrefix(command, "scuro session -unpack ") || strings.HasPrefix(command, "scuro session -pack "):
		go func() { diag, exit = h.carry(p, strings.Fields(command)); p.cut(); close(p.end) }()
		return &pipe{inW, outR, func() (string, int) { <-p.end; return diag, exit }, p.cut}, nil
	case command != "scuro session -json":
		f.t.Errorf("unexpected command %q", command)
	case h.noScuro:
		diag, exit = "sh: 1: scuro: not found", 127
	case h.noSuch:
		diag, exit = `Error: unknown command "session"`, 2
	default:
		f.mu.Lock()
		f.dials++
		h.pipes = append(h.pipes, p)
		f.mu.Unlock()
		diag, exit = "", 0
		go func() { h.serve(p); p.cut(); close(p.end) }()
	}
	if exit != 0 {
		p.cut()
		close(p.end)
	}
	return &pipe{inW, outR, func() (string, int) { <-p.end; return diag, exit }, p.cut}, nil
}

// carry is scuro session -unpack and -pack.
func (h *sshServer) carry(p *fakePipe, args []string) (string, int) {
	if h.cut {
		return "Connection to host closed by remote host.", 255
	}
	folder := localPath(strings.Trim(args[3], "'")) // in quotation marks for the name of a folder on Windows
	if args[2] == "-unpack" {
		if h.full {
			return "Error: The disk of this host has no space for a copy of 5 B", 1
		}
		if err := unpack(folder, "", p.in); err != nil {
			return "Error: " + err.Error(), 1
		}
		return "", 0
	}
	if h.packs != nil {
		if err := h.packs(p.out); err != nil {
			return "Error: " + err.Error(), 1
		}
		return "", 0
	}
	inside, _ := filepath.Glob(filepath.Join(folder, "*"))
	if err := pack(p.out, inside); err != nil {
		return "Error: " + err.Error(), 1
	}
	return "", 0
}

// serve is scuro session.
func (h *sshServer) serve(p *fakePipe) {
	var writing sync.Mutex
	send := func(r object) {
		r["schema_version"] = 1
		b, _ := json.Marshal(r)
		writing.Lock()
		defer writing.Unlock()
		_, _ = p.out.Write(append(b, '\n'))
	}
	_, _ = io.WriteString(p.out, "Welcome to this host!\n")
	send(object{"record": "ready", "user": h.user, "uid": h.uid})
	inputs, folders, files, kept := map[int64]chan struct{}{}, map[int64]string{}, map[int64]string{}, map[int64]string{}
	lines := bufio.NewScanner(p.in)
	lines.Buffer(nil, 2<<20)
	var all sync.WaitGroup
	for lines.Scan() {
		var q sessionRequest
		if json.Unmarshal(lines.Bytes(), &q) != nil {
			return
		}
		var deaf bool
		var stuck chan struct{}
		h.set(func() {
			if deaf, stuck = h.deaf, h.stuck; len(q.Run) > 0 && (deaf || stuck != nil) {
				h.calls = append(h.calls, q.Run)
			}
		})
		if stuck != nil {
			<-stuck
		}
		if deaf || stuck != nil {
			continue
		}
		switch {
		case q.File != nil:
			path, full := "", false
			h.set(func() {
				h.sent++
				if full = q.Keep && h.waiting == 32 || !q.Keep && len(files)+len(folders) == 32; full {
					return
				}
				if path = fmt.Sprintf("/run/user/1/scuro-session-%d/%s", h.sent, q.File.Name); q.Keep {
					h.waiting++
					path = fmt.Sprintf("/home/ann/.local/state/scuro/session/file-%d/%s", h.sent, q.File.Name)
				} else {
					files[q.ID] = path
				}
				h.files[path] = string(q.File.Data)
			})
			if full {
				send(object{"record": "end", "id": q.ID, "error": "More than 32 files"})
				continue
			}
			if q.Keep {
				kept[q.ID] = path
			}
			send(object{"record": "stored", "id": q.ID, "path": path})
			continue
		case q.Folder:
			folder := h.t.TempDir()
			h.set(func() { h.folders = append(h.folders, folder) })
			folders[q.ID] = folder
			send(object{"record": "stored", "id": q.ID, "path": linuxPath(folder)})
			continue
		case q.Close && folders[q.ID] != "":
			os.RemoveAll(folders[q.ID])
			delete(folders, q.ID)
			send(object{"record": "end", "id": q.ID})
			continue
		case q.Close && files[q.ID]+kept[q.ID] != "":
			if kept[q.ID] != "" {
				h.take(kept[q.ID])
			}
			h.set(func() { delete(h.files, files[q.ID]) })
			delete(files, q.ID)
			delete(kept, q.ID)
			send(object{"record": "end", "id": q.ID})
			continue
		case len(q.Data) > 0 && inputs[q.ID] != nil:
			h.set(func() { h.typed += string(q.Data) })
			continue
		case q.Close && inputs[q.ID] != nil:
			close(inputs[q.ID])
			delete(inputs, q.ID)
			continue
		case len(q.Run) == 0:
			continue
		}
		if q.Keep {
			h.set(func() { h.kept = append(h.kept, q.Run[0]) })
		}
		var closed chan struct{}
		if q.Input {
			closed = make(chan struct{})
			inputs[q.ID] = closed
		}
		all.Go(func() {
			if q.Run[0] == "report" && h.hold != nil {
				<-h.hold
			}
			if q.Run[0] == "forever" {
				send(object{"record": "output", "id": q.ID, "stdout": []byte("first\n")})
				<-closed
			}
			r := h.scuro(q.Run)
			for part := range slices.Chunk(r.stdout, 1000) {
				send(object{"record": "output", "id": q.ID, "stdout": part})
			}
			send(object{"record": "output", "id": q.ID, "stderr": []byte(r.stderr)})
			send(object{"record": "end", "id": q.ID, "exit": r.exit})
		})
	}
	for _, closed := range inputs {
		close(closed)
	}
	all.Wait()
	for _, path := range files {
		h.set(func() { delete(h.files, path) })
	}
}

// take is a command that read a file and deletes it.
func (h *sshServer) take(path string) (text string, there bool) {
	h.set(func() {
		if text, there = h.files[path]; there {
			h.waiting--
			delete(h.files, path)
		}
	})
	return text, there
}

func names(ms []Machine) (all []string) {
	for _, m := range ms {
		all = append(all, m.Name)
	}
	return all
}

func TestRemoteHost(t *testing.T) {
	s, f := remoteSession(t)
	if v := s.Overview(); v.Target != nil || v.TargetError == nil || v.TargetError.Kind != kindChoose {
		t.Fatalf("a computer without a host has %+v", v.Target)
	}
	if sel := s.Select(kindSSH, "One"); sel.Error != nil || sel.Notice != "" || sel.Target.Name != "One" || sel.Target.UID != 1000 || !strings.HasPrefix(sel.Target.Fingerprint, "SHA256:") {
		t.Fatalf("%+v %+v", sel, sel.Error)
	}
	for range 3 {
		if v := s.Overview(); v.TargetError != nil || v.Version == "" || !slices.Equal(names(v.Machines), []string{"dev"}) {
			t.Fatalf("%+v", v)
		}
	}
	if f.dials != 1 {
		t.Errorf("%d connections for one host", f.dials)
	}
	one := f.hosts["192.0.2.1"]
	if out := s.Change(ref(t, s, "dev"), Stop); out.Status != done {
		t.Errorf("%+v", out)
	}
	if !slices.Equal(one.kept, []string{"stop"}) { // no read outlasts the connection
		t.Errorf("kept %q", one.kept)
	}

	// The selection stays for the next launch.
	n := NewSession(t.Context())
	n.wsl, n.local, n.prefs, n.hosts, n.sshFolder, n.exec, n.dial = false, false, s.prefs, s.hosts, s.sshFolder, f.exec, f.dial
	if v := n.Overview(); v.Target == nil || v.Target.Name != "One" || v.Version == "" {
		t.Errorf("%+v %+v", v.Target, v.TargetError)
	}

	// A second host has another connection, and the first one ends.
	if sel := s.Select(kindSSH, "Two"); sel.Error != nil || sel.Notice != "" {
		t.Fatalf("%+v", sel)
	}
	select {
	case <-one.pipes[0].end:
	case <-time.After(5 * time.Second):
		t.Error("the connection to the first host stays")
	}
	if v := s.Overview(); v.Target.Name != "Two" || v.Target.UID != 1001 {
		t.Errorf("%+v", v.Target)
	}
}

// A reply of the first host never reaches the view of the second one.
func TestRemoteSwitch(t *testing.T) {
	s, f := remoteSession(t)
	one := f.hosts["192.0.2.1"]
	one.vms[0].Name = "only-on-one"
	one.hold = make(chan struct{})
	if sel := s.Select(kindSSH, "One"); sel.Error != nil {
		t.Fatal(sel.Error)
	}
	late := make(chan Overview)
	go func() { late <- s.Overview() }()
	for one.count("doctor") == 0 {
		time.Sleep(time.Millisecond)
	}
	if sel := s.Select(kindSSH, "Two"); sel.Error != nil {
		t.Fatal(sel.Error)
	}
	if v := <-late; !v.Stale || v.Machines != nil {
		t.Errorf("%+v", v)
	}
	close(one.hold)
	if v := s.Overview(); v.Target.Name != "Two" || !slices.Equal(names(v.Machines), []string{"dev"}) {
		t.Errorf("%+v", v)
	}
}

func TestRemoteKeyChanged(t *testing.T) {
	s, f := remoteSession(t)
	f.hosts["192.0.2.1"].key = testKey("another")
	sel := s.Select(kindSSH, "One")
	if sel.Notice == "" || !strings.Contains(sel.Notice, "different host key") || f.dials != 0 {
		t.Errorf("%+v", sel)
	}
	if v := s.Overview(); v.Version != "" || v.Machines != nil || !strings.Contains(v.HostError, "different host key") {
		t.Errorf("%+v", v)
	}
	if saved, _ := s.prefs.Load(); saved != nil {
		t.Error("the selection is saved", saved)
	}
}

func TestRemoteRefused(t *testing.T) {
	for name, x := range map[string]struct {
		change func(h *sshServer, f *fakeSSH)
		want   string
	}{
		"no login":        {func(h *sshServer, _ *fakeSSH) { h.refuse = "ann@192.0.2.1: Permission denied (publickey)." }, "did not accept the SSH key"},
		"not there":       {func(_ *sshServer, f *fakeSSH) { delete(f.hosts, "192.0.2.1") }, "One at 192.0.2.1. SSH reported: ssh: connect to host 192.0.2.1 port 22: Connection refused."},
		"no Scuro":        {func(h *sshServer, _ *fakeSSH) { h.noScuro = true }, "Scuro is not installed on One"},
		"another account": {func(h *sshServer, _ *fakeSSH) { h.uid = 7 }, "different Linux account"},
	} {
		t.Run(name, func(t *testing.T) {
			s, f := remoteSession(t)
			x.change(f.hosts["192.0.2.1"], f)
			if sel := s.Select(kindSSH, "One"); !strings.Contains(sel.Notice, x.want) {
				t.Errorf("%+v", sel)
			}
		})
	}
}

// A lost connection ends each request, and the next read starts another one. A
// change is then not confirmed, and Desktop does not send it again.
func TestRemoteLost(t *testing.T) {
	s, f := remoteSession(t)
	s.Select(kindSSH, "One")
	one := f.hosts["192.0.2.1"]
	dev := ref(t, s, "dev")
	// The shutdown of the host ends the command before the connection.
	one.set(func() {
		one.before = func(args []string) *result {
			if args[0] == "stop" {
				return &result{exit: -1}
			}
			return nil
		}
	})
	if out := s.Change(dev, Stop); out.Status != unknown || !strings.Contains(out.Message, interrupted) {
		t.Errorf("%+v", out)
	}

	one.set(func() {
		one.before = func(args []string) *result {
			if args[0] == "stop" {
				one.pipes[0].cut()
			}
			return nil
		}
	})
	if out := s.Change(dev, Stop); out.Status != unknown {
		t.Errorf("%+v", out)
	}
	if n := one.count("stop"); n != 2 {
		t.Errorf("sent %d times", n-1)
	}
	if v := s.Overview(); v.Version == "" || f.dials != 2 {
		t.Errorf("%d connections, %+v", f.dials, v)
	}
}

// A Scuro without sessions still works, with a connection for each command.
func TestRemoteWithoutSession(t *testing.T) {
	s, f := remoteSession(t)
	one := f.hosts["192.0.2.1"]
	one.noSuch = true
	if sel := s.Select(kindSSH, "One"); sel.Error != nil || sel.Notice != "" {
		t.Fatalf("%+v", sel)
	}
	if v := s.Overview(); v.Version == "" || len(v.Machines) != 1 {
		t.Errorf("%+v", v)
	}
	if out := s.Change(ref(t, s, "dev"), Stop); out.Status != done {
		t.Errorf("%+v", out)
	}
	s.mu.Lock()
	c := s.bound()
	s.mu.Unlock()
	if _, _, problem := c.route.stage(c.ctx, stagedPolicy, []byte("{}")); !strings.Contains(problem, "Update Scuro") {
		t.Errorf("%q", problem)
	}
}

// Without the first record of a session, Desktop asks for the account itself.
func TestRemoteWithoutSessionAnotherAccount(t *testing.T) {
	s, f := remoteSession(t)
	one := f.hosts["192.0.2.1"]
	one.noSuch, one.uid = true, 1001
	if sel := s.Select(kindSSH, "One"); !strings.Contains(sel.Notice, "different Linux account") {
		t.Errorf("%+v", sel)
	}
	if v := s.Overview(); v.Version != "" || !strings.Contains(v.HostError, "different Linux account") {
		t.Errorf("%+v", v)
	}
	if n := one.count("version"); n != 0 {
		t.Errorf("%d commands for the other account", n)
	}
}

// After an update of Scuro, the host has sessions.
func TestRemoteUpdated(t *testing.T) {
	s, f := remoteSession(t)
	one := f.hosts["192.0.2.1"]
	one.noSuch = true
	s.Select(kindSSH, "One")
	one.set(func() { one.noSuch = false })
	s.mu.Lock()
	r := s.bound().route.(*remote)
	s.mu.Unlock()
	if l, separate, problem := r.connect(t.Context()); l != nil || !separate || problem != "" {
		t.Errorf("at once: %v %v %q", l, separate, problem)
	}
	r.mu.Lock()
	r.at = r.at.Add(-separateTime)
	r.mu.Unlock()
	if l, separate, problem := r.connect(t.Context()); l == nil || separate || problem != "" {
		t.Errorf("later: %v %v %q", l, separate, problem)
	}
}

// The build in a terminal has its own login. It can start long after Desktop has left the
// host, and the host keeps no file for a build that ended or that Desktop did not start.
func TestRemoteBuildFile(t *testing.T) {
	const spec = `{"version":1,"name":"mytool","kernel":"cpu"}`
	s, f := remoteSession(t)
	one := f.hosts["192.0.2.1"]
	one.features = []string{imageBuildJSON, imageBuildBuilder, imageTrustLocal}
	vcpus := 2
	one.before = func(args []string) *result {
		if args[0] != "build" {
			return nil
		}
		one.set(func() {
			if at := args[len(args)-1]; one.files[at] != spec {
				t.Errorf("%q has %q", at, one.files[at])
			}
		})
		return &result{stdout: previewJSON("mytool", true, true, vcpus, 2048)}
	}
	s.Select(kindSSH, "One")
	s.Overview() // tells what this Scuro can do
	file := s.OpenSpecFile(write(t, filepath.Join(t.TempDir(), "my spec.json"), spec))
	review := func() string {
		t.Helper()
		p := s.PreviewBuild(BuildRequest{SpecRef: file.Ref})
		if p.Error != "" || !p.CanRun {
			t.Fatalf("%+v %+v", file, p)
		}
		return p.Token
	}
	// fileOf is the file that a command in a terminal reads.
	fileOf := func(command string) string {
		words := strings.Fields(command)
		at := slices.Index(words, "-spec") + 1
		if at == 0 || at == len(words) {
			t.Fatalf("no file in %q", command)
		}
		return words[at]
	}
	left := func() (n int) {
		one.set(func() { n = len(one.files) })
		return n
	}

	for i := range 40 {
		if l := s.OpenBuild(review()); l.Error != "" || len(f.opens) != i+1 {
			t.Fatalf("%d: %+v %q", i, l, f.opens)
		}
		if text, there := one.take(fileOf(f.opens[i][5])); text != spec || !there {
			t.Fatalf("%d: %q", i, text)
		}
	}
	for i := range 40 {
		token := review()
		vcpus = 4
		if l := s.OpenBuild(token); !strings.Contains(l.Error, "changed after the review") {
			t.Fatalf("%d: %+v", i, l)
		}
		vcpus = 2
	}
	// The host can delete a file a moment after the reply.
	for range 200 {
		if left() > 0 {
			time.Sleep(5 * time.Millisecond)
		}
	}
	if n := left(); n != 0 || f.dials != 1 {
		t.Fatalf("%d files, %d connections", n, f.dials)
	}

	// A command that the user can copy needs its file. Only 32 files can wait.
	terminal := s.open
	s.open = func([]string) error { return os.ErrPermission }
	var commands []string
	for range 32 {
		l := s.OpenBuild(review())
		commands = append(commands, l.Command)
		if text := one.files[fileOf(l.Command)]; l.Error == "" || text != spec {
			t.Fatalf("%+v %q", l, text)
		}
	}
	s.open = terminal
	if l := s.OpenBuild(review()); l.Command != "" || !strings.Contains(l.Error, "on One. The host says: More than 32 files.") {
		t.Errorf("%+v", l)
	}
	for _, command := range commands {
		one.take(fileOf(command))
	}

	// The terminal still connects when the user goes to another host.
	if l := s.OpenBuild(review()); l.Error != "" {
		t.Fatalf("%+v", l)
	}
	if sel := s.Select(kindSSH, "Two"); sel.Error != nil {
		t.Fatalf("%+v", sel)
	}
	<-one.pipes[0].end
	if text, there := one.take(fileOf(f.opens[len(f.opens)-1][5])); text != spec || !there || left() != 0 {
		t.Errorf("%q, and %d others", text, left())
	}
}

func TestRemoteStreamAndFiles(t *testing.T) {
	s, f := remoteSession(t)
	s.Select(kindSSH, "One")
	s.mu.Lock()
	c := s.bound()
	s.mu.Unlock()
	stop, cancel := context.WithCancel(t.Context())
	got := ""
	r := c.route.stream(stop, scuro("forever"), func(out io.Reader, in io.Writer) {
		b := make([]byte, 100)
		n, _ := out.Read(b)
		got = string(b[:n])
		io.WriteString(in, strings.Repeat("x", dataPart)+"end\n")
		cancel()
		if n, err := out.Read(b); err != io.EOF {
			_ = n // the last words of the command can still come
		}
	})
	if got != "first\n" || r.problem != "" {
		t.Errorf("%q %+v", got, r)
	}

	one := f.hosts["192.0.2.1"]
	if one.typed != strings.Repeat("x", dataPart)+"end\n" {
		t.Errorf("%d bytes of input arrived", len(one.typed))
	}
	path, remove, problem := c.route.stage(c.ctx, stagedPolicy, []byte(`{"a":1}`))
	if problem != "" || one.files[path] != `{"a":1}` || filepath.Base(path) != "policy.json" {
		t.Errorf("%q %q", path, problem)
	}
	remove()
	file := filepath.Join(t.TempDir(), "lab rules.json")
	if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if at, ok := c.route.path(c.ctx, file); !ok || filepath.Base(at) != "lab rules.json" || one.files[at] != "{}" {
		t.Errorf("%q", at)
	}
	if at, ok := c.route.path(c.ctx, filepath.Dir(file)); ok {
		t.Errorf("a folder has the path %q", at)
	}
}

func TestRemoteCopy(t *testing.T) {
	s, f := remoteSession(t)
	s.Select(kindSSH, "One")
	one := f.hosts["192.0.2.1"]
	dir := t.TempDir()
	sources := []string{write(t, filepath.Join(dir, "a b.txt"), "text"), filepath.Dir(write(t, filepath.Join(dir, "tree", "in", "c"), "deep"))}
	got := map[string]string{}
	one.before = func(args []string) *result {
		if args[0] != "cp" {
			return nil
		}
		ends := args[len(args)-1]
		if folder, from := strings.CutSuffix(ends, "/"); from && !strings.Contains(ends, ":") {
			write(t, filepath.Join(localPath(folder), "logs", "x.log"), "a log")
			out := copyDone(t.Context(), args)
			return &out
		}
		for _, at := range args {
			if !strings.HasPrefix(at, "/") && !filepath.IsAbs(at) {
				continue
			}
			_ = filepath.WalkDir(localPath(at), func(at string, entry os.DirEntry, err error) error {
				if err == nil && !entry.IsDir() {
					text, _ := os.ReadFile(at)
					got[filepath.Base(at)] = string(text)
				}
				return err
			})
		}
		out := copyDone(t.Context(), args)
		return &out
	}
	to := CopyRequest{Ref: ref(t, s, "dev"), Path: "/tmp", Pick: s.PickSources(sources).Ref}
	if out := s.Copy(to); out.Status != done || got["a b.txt"] != "text" || got["c"] != "deep" {
		t.Errorf("%+v %q", out, got)
	}
	place := t.TempDir()
	from := CopyRequest{Ref: to.Ref, From: true, Path: "/var/logs", Pick: s.PickPlace(place).Ref}
	out := s.Copy(from)
	if text, err := os.ReadFile(filepath.Join(s.received, "logs", "x.log")); out.Status != done || !out.Received || string(text) != "a log" {
		t.Errorf("%+v %v", out, err)
	}
	gone := func(folder string) bool { _, err := os.Stat(folder); return err != nil }
	for range 1000 { // the host removes them after the reply
		if gone(one.folders[0]) && gone(one.folders[1]) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if len(one.folders) != 2 || !gone(one.folders[0]) || !gone(one.folders[1]) {
		t.Errorf("%q stay on the host", one.folders)
	}

	// What does not reach the host is not copied, and no empty folder stays here.
	one.full = true
	if out := s.Copy(to); out.Status != rejected || !strings.Contains(out.Message, "has no space") {
		t.Errorf("%+v", out)
	}
	one.cut = true
	if out := s.Copy(to); out.Status != rejected || !strings.Contains(out.Message, "One") {
		t.Errorf("%+v", out)
	}
	if out := s.Copy(from); out.Status != failed || out.Received {
		t.Errorf("%+v", out)
	}
	if made, _ := os.ReadDir(place); len(made) != 1 {
		t.Error(made)
	}
}

// Desktop does not wait for a host that goes on sending after it refused a copy.
func TestRemoteCopyRefused(t *testing.T) {
	s, f := remoteSession(t)
	s.Select(kindSSH, "One")
	one := f.hosts["192.0.2.1"]
	one.before = func(args []string) *result {
		if args[0] != "cp" {
			return nil
		}
		out := copyDone(t.Context(), args)
		return &out
	}
	file := func(h tar.Header) func(io.Writer) error {
		return func(out io.Writer) error { return tar.NewWriter(out).WriteHeader(&h) }
	}
	forever := func(out io.Writer) error { _, err := io.Copy(out, endless{}); return err }
	for name, test := range map[string]struct {
		packs func(io.Writer) error
		want  string
	}{
		"a link":         {file(tar.Header{Name: "a", Typeflag: tar.TypeSymlink, Linkname: "/etc"}), "cannot save a on this computer"},
		"too large":      {file(tar.Header{Name: "b", Typeflag: tar.TypeReg, Size: 1 << 60}), "The disk has no space"},
		"without an end": {func(out io.Writer) error { return tar.NewWriter(out).Close() }, "One sent a copy that Desktop cannot read."},
		"not an archive": {func(out io.Writer) error { _, err := out.Write(bytes.Repeat([]byte("text"), 200)); return err }, "One sent a copy that Desktop cannot read."},
	} {
		one.packs = func(out io.Writer) error { return errors.Join(test.packs(out), forever(out)) }
		began := time.Now()
		out := s.Copy(CopyRequest{Ref: ref(t, s, "dev"), From: true, Path: "/var/logs", Pick: s.PickPlace(t.TempDir()).Ref})
		if out.Status != failed || !strings.Contains(out.Message, test.want) {
			t.Errorf("%s: %+v", name, out)
		}
		if took := time.Since(began); took > stopLimit/2 {
			t.Errorf("%s: waited %v", name, took)
		}
	}
	// A host that ends with a reason has the last word.
	one.packs = func(io.Writer) error { return errors.New("The disk cannot be read") }
	if out := s.Copy(CopyRequest{Ref: ref(t, s, "dev"), From: true, Path: "/var/logs", Pick: s.PickPlace(t.TempDir()).Ref}); out.Status != failed || !strings.Contains(out.Message, "The disk cannot be read") {
		t.Errorf("%+v", out)
	}
}

func TestRemoteSavePolicy(t *testing.T) {
	s, f := remoteSession(t)
	s.Select(kindSSH, "One")
	extra := false
	f.hosts["192.0.2.1"].before = func(args []string) *result {
		if len(args) < 2 || args[1] != "save" {
			return nil
		}
		write(t, localPath(args[4]), "{}")
		if extra {
			write(t, filepath.Join(filepath.Dir(localPath(args[4])), "a.desktop"), "no")
		}
		out := reply(object{"schema_version": 1, "action": "policy save", "name": "dev", "file": args[4]})
		return &out
	}
	dir := t.TempDir()
	if x := s.SavePolicy(ref(t, s, "dev"), filepath.Join(dir, "my rules")); x.Error != "" {
		t.Errorf("%+v", x)
	}
	if text, err := os.ReadFile(filepath.Join(dir, "my rules.json")); string(text) != "{}" {
		t.Error(err)
	}
	// The host chooses no names in a folder of the user.
	extra = true
	if x := s.SavePolicy(ref(t, s, "dev"), filepath.Join(dir, "b.json")); !strings.Contains(x.Error, "a.desktop") {
		t.Errorf("%+v", x)
	}
	if made, _ := os.ReadDir(dir); len(made) != 1 {
		t.Error(made)
	}
}

func TestRemoteTerminal(t *testing.T) {
	s, f := remoteSession(t)
	s.Select(kindSSH, "Two")
	if l := s.OpenTerminal(ref(t, s, "dev")); l.Error != "" {
		t.Fatal(l.Error)
	}
	argv := f.opens[0]
	if _, command, failure := f.connect(argv); failure != "" || argv[3] != "-t" || command != "scuro ssh -instance boot-b @dev" {
		t.Errorf("%q %s", argv, failure)
	}
	s.open = func([]string) error { return io.EOF }
	if l := s.OpenTerminal(ref(t, s, "dev")); !strings.Contains(l.Error, "Run this command on Two as bob.") {
		t.Errorf("%+v", l)
	}
}

func TestAddHost(t *testing.T) {
	s, f := remoteSession(t)
	f.hosts["192.0.2.9"] = &sshServer{fakeHost: &fakeHost{uid: 1000, vms: []fakeVM{dev("boot-c")}}, key: testKey("nine"), user: "ann", files: map[string]string{}}
	form := HostRequest{Name: " Pi é ", Address: "192.0.2.9", Port: 2222, User: "ann"}
	check := s.CheckHost(form)
	want, _ := hostKey(testKey("nine"))
	if check.Error != "" || check.Fingerprint != want || check.KeyType != "ED25519" || check.Address != "192.0.2.9:2222" {
		t.Fatalf("%+v", check)
	}
	if left, _ := filepath.Glob(filepath.Join(s.sshFolder, ".*")); len(left) != 0 {
		t.Error("files stay:", left)
	}
	if problem := s.AddHost(check.Token, "SHA256:other"); problem == "" {
		t.Error("added a key that was not on screen")
	}
	// The host can have another key by now. Nothing is saved then.
	f.hosts["192.0.2.9"].key = testKey("changed")
	if problem := s.AddHost(check.Token, check.Fingerprint); !strings.Contains(problem, "different host key") {
		t.Errorf("%q", problem)
	}
	f.hosts["192.0.2.9"].key = testKey("nine")
	if problem := s.AddHost(check.Token, check.Fingerprint); problem != "" {
		t.Fatal(problem)
	}
	if problem := s.AddHost(check.Token, check.Fingerprint); problem == "" {
		t.Error("added twice")
	}
	if all := s.Targets(); len(all.Hosts) != 3 || all.Hosts[2] != (RemoteHost{"Pi é", "ann", "192.0.2.9:2222", want}) || all.Here || all.WSL {
		t.Errorf("%+v", all)
	}
	if sel := s.Select(kindSSH, "Pi é"); sel.Error != nil || sel.Notice != "" {
		t.Errorf("%+v", sel)
	}
	if again := s.CheckHost(HostRequest{Name: "pi É", Address: "192.0.2.9", Port: 22, User: "ann"}); !strings.Contains(again.Error, "with this name") {
		t.Errorf("%+v", again)
	}

	// A host that is removed is no longer selected, and its files are gone.
	if problem := s.RemoveHost("Pi é"); problem != "" {
		t.Fatal(problem)
	}
	if saved, _ := s.prefs.Load(); saved != nil {
		t.Error("still selected", saved)
	}
	if v := s.Overview(); v.Target != nil {
		t.Errorf("%+v", v.Target)
	}
	if files, _ := os.ReadDir(s.sshFolder); len(files) != 0 {
		t.Error("files stay:", files)
	}
	if len(s.Targets().Hosts) != 2 {
		t.Error("the other hosts are gone")
	}
}

func TestHostForm(t *testing.T) {
	s, _ := remoteSession(t)
	good := HostRequest{Name: "Pi", Address: "pi.example.com", Port: 22, User: "ann"}
	for name, change := range map[string]func(*HostRequest){
		"no name": func(q *HostRequest) { q.Name = " " }, "line end": func(q *HostRequest) { q.Name = "a\nb" }, "long name": func(q *HostRequest) { q.Name = strings.Repeat("é", 41) },
		"no address": func(q *HostRequest) { q.Address = "" }, "option": func(q *HostRequest) { q.Address = "-oProxyCommand=x" }, "account in it": func(q *HostRequest) { q.Address = "ann@pi" },
		"port in it": func(q *HostRequest) { q.Address = "pi:22" }, "second row": func(q *HostRequest) { q.Address = "pi\nProxyCommand x" }, "zone": func(q *HostRequest) { q.Address = "fe80::1%eth0" },
		"token": func(q *HostRequest) { q.Address = "%h" }, "port": func(q *HostRequest) { q.Port = 0 }, "big port": func(q *HostRequest) { q.Port = 65536 },
		"no account": func(q *HostRequest) { q.User = "" }, "account option": func(q *HostRequest) { q.User = "-x" }, "account with a space": func(q *HostRequest) { q.User = "a b" },
	} {
		q := good
		change(&q)
		if r := s.CheckHost(q); r.Error == "" || strings.Contains(r.Error, "SSH reported") {
			t.Errorf("%s: %+v", name, r)
		}
	}
	for address, shown := range map[string]string{"2001:db8::7": "[2001:db8::7]:2222", "192.0.2.5": "192.0.2.5:2222", "a-b.example": "a-b.example:2222"} {
		if p := (sshLogin{address: address, port: 2222, user: "a.b-c_d@corp"}).problem(); p != "" {
			t.Errorf("%s: %s", address, p)
		}
		if got := netAddress(address, 2222); got != shown {
			t.Errorf("%q", got)
		}
	}
	if k := s.PickKeyFile(filepath.Join(t.TempDir(), "id_ed25519.pub")); k.Error == "" {
		t.Error("accepted a public key")
	}
}

// The login shell of an account gives Scuro the same arguments, whichever it is.
func TestShellCommand(t *testing.T) {
	if onWindows {
		t.Skip("the shell runs on the host, and a shell for Windows gets its arguments changed")
	}
	args := []string{"plain", "", " two words ", `it's "here"`, `a\b \\ \' \n`, "$HOME ${x} $(id) `id`", "a;b|c&d<e>f", "* ? [a] {b,c} ~ ~root", "!! !x #no", "=ls %1 ^a", "é ü 漢字", "-n", "--", "@web:/tmp/"}
	command := shellCommand(append([]string{"printf", "%s\\n"}, args...))
	tried := 0
	for _, shell := range []string{"sh", "dash", "bash", "zsh", "fish", "tcsh", "busybox"} {
		path, err := exec.LookPath(shell)
		if err != nil {
			continue
		}
		argv := []string{path, "-c", command}
		if shell == "busybox" {
			argv = []string{path, "sh", "-c", command}
		}
		out, err := exec.Command(argv[0], argv[1:]...).Output()
		if want := strings.Join(args, "\n") + "\n"; err != nil || string(out) != want {
			t.Errorf("%s: %v\n%s", shell, err, out)
		}
		tried++
	}
	if tried == 0 {
		t.Skip("no shell")
	}
}
