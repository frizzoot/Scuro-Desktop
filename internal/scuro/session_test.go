package scuro

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf16"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

// fakeVM and fakeHost stand in for Scuro in one distribution, or on Linux.
type fakeVM struct {
	Name         string `json:"name"`
	Label        string `json:"label"`
	State        string `json:"state"`
	Instance     string `json:"instance,omitempty"`
	LastInstance string `json:"last_instance,omitempty"`
	Definition   string `json:"definition,omitempty"`
	Ports        []int  `json:"host_ports,omitempty"`
	Image        string `json:"image,omitempty"`
	TPM          string `json:"tpm,omitempty"`
	Console      bool   `json:"console,omitempty"`
	Exec         string `json:"exec_state,omitempty"`
	Health       string `json:"health,omitempty"`
}

type fakeHost struct {
	mu       sync.Mutex
	vms      []fakeVM
	uid      int
	calls    [][]string
	boots    int
	before   func(args []string) *result // answers in place of the host
	short    bool
	files    map[string]string // policy files; "" is one that Scuro rejects
	vault    int               // the vault of every VM, in MiB
	policy   string            // the policy of every VM
	old      bool              // a Scuro without a base for a review
	vaults   []object
	disks    []object
	images   []object
	gpus     []object
	hide     string   // a field that is missing in the preview of a clone
	features []string // of scuro version -json
	groups   []object // projects
	peers    []object // paired hosts
	routes   []object // background forwards
	made     []string // the policy file of each new VM, as text
}

// debianPolicy is the policy that Scuro uses for a new VM.
const debianPolicy = `{"version":1,"name":"debian","image":{"min_tier":"native"},"resources":{"vcpus":2,"memory_mib":2048,"vault_mib":6144,"scratch_mib":128},"boot":{"tpm":"required"},"gpu":{"mode":"none"},` +
	`"network":{"egress":[{"host":"deb.debian.org","ports":[443],"access":"read_only"}],"listen":[{"port":22,"from":["host"]}],"secrets":[{"name":"hidden-key","hosts":["api.example.com"]}]}}`

// form is New Machine as it opens.
func form(r Recipe, label string) NewMachine {
	return NewMachine{Ref: r.Ref, Label: label, Image: r.Image, CPUs: r.CPUs, Memory: r.Memory, Vault: r.Vault, Scratch: r.Scratch,
		Internet: "policy", HostSSH: r.HostSSH, GPU: "policy"}
}

func preview(s *Session, label string) Plan { return s.PreviewNew(form(s.ReadRecipe(""), label)) }

func (h *fakeHost) set(f func()) { h.mu.Lock(); defer h.mu.Unlock(); f() }

func (h *fakeHost) count(command string) (n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.calls {
		if c[0] == command && !slices.Contains(c, "-dry-run") && !slices.Contains(c, "-check") {
			n++
		}
	}
	return n
}

func reply(v any) result {
	b, _ := json.Marshal(v)
	return result{stdout: b}
}

func fail(text string) result { return result{exit: 1, stderr: "Error: " + text + "\n"} }

type object = map[string]any

func (h *fakeHost) scuro(args []string) result {
	h.mu.Lock()
	h.calls = append(h.calls, args)
	before := h.before
	h.mu.Unlock()
	if before != nil {
		if r := before(args); r != nil {
			return *r
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.vms == nil {
		h.vms = []fakeVM{} // only an empty list means that there are no VMs
	}
	last := args[len(args)-1]
	label := ""
	if args[0] == "rename" || args[0] == "clone" {
		label, last = last, args[len(args)-2]
	}
	index := slices.IndexFunc(h.vms, func(v fakeVM) bool { return "@"+v.Name == last })
	instance := ""
	if i := slices.Index(args, "-instance"); i >= 0 {
		instance = args[i+1]
	}
	dry := slices.Contains(args, "-dry-run")
	problems := []string{}
	if h.short {
		problems = append(problems, "Not enough memory")
	}
	switch args[0] {
	case "version":
		return reply(object{"version": "v0.1.0", "capabilities": h.features})
	case "report":
		policies, forwards := []object{}, []object{}
		for _, f := range h.routes {
			f = maps.Clone(f)
			f["needs_key"] = f["key_file"] != "-"
			delete(f, "key_file") // only scuro forward ls has it
			forwards = append(forwards, f)
		}
		for path := range h.files {
			policies = append(policies, object{"name": "web", "path": path, "valid": true})
		}
		return reply(object{"schema_version": 2, "host": "test", "user": "dev", "uid": h.uid,
			"summary": []object{{"resource": "Machines", "complete": true}}, "machines": h.vms, "policies": policies, "vaults": rows(h.vaults), "disks": rows(h.disks), "images": rows(h.images), "gpus": rows(h.gpus), "forwards": forwards})
	case "policy":
		text, ok := h.files[last]
		if b, err := os.ReadFile(localPath(last)); !ok && err == nil {
			text, ok = string(b), true // the file of an edit
		}
		live := func(name string) bool {
			return slices.ContainsFunc(h.vms, func(v fakeVM) bool { return "@"+v.Name == name && v.State != "stopped" })
		}
		switch {
		case args[1] == "show" && strings.HasPrefix(last, "@"):
			if h.old || index < 0 {
				return fail("No policy " + last)
			}
			return reply(object{"schema_version": 1, "policy": json.RawMessage(h.policy), "name": last[1:], "running": live(last), "saved_differs": false})
		case args[1] == "check" && text == "":
			problem := "cannot read " + last + ": not found"
			if ok {
				problem = last + ": policy is not valid:\n  name: is required\n  gpu.mode: \u202e bad"
			}
			r := reply(object{"schema_version": 1, "files": []object{{"file": last, "valid": false, "error": problem}}})
			r.exit = 1
			return r
		case args[1] == "check":
			return reply(object{"schema_version": 1, "files": []object{{"file": last, "valid": true, "name": "web"}}})
		case args[1] == "show" && last == "debian":
			return reply(object{"schema_version": 1, "policy": json.RawMessage(debianPolicy)})
		case args[1] == "show":
			return reply(object{"schema_version": 1, "policy": json.RawMessage(text), "hash": "sha256:hidden"})
		}
		target := args[len(args)-2]
		base := fmt.Sprintf("%x", sha256.Sum256([]byte(h.policy+text)))
		out := object{"schema_version": 1, "name": target[1:], "live": live(target), "dry_run": dry, "closed": 0, "saved_changes": []string{}, "save_failed": false,
			"changes": []string{"+ egress to example.com:443", "- route to db:5432", "~ host commands and file copy on"}}
		if !dry {
			if i := slices.Index(args, "-base"); i < 0 || args[i+1] != base || !slices.Contains(args, "-y") {
				return fail("The policy changed after the review")
			}
			h.policy, out["closed"] = text, 2
			return reply(out)
		}
		if h.policy == text {
			out["changes"] = []string{}
		} else if live(target) {
			out["saved_differs"], out["saved_changes"] = true, []string{"+ route to api:80"}
		}
		if !h.old {
			out["base"], out["only_removes"] = base, false
		}
		return reply(out)
	case "vault", "disk", "image":
		list, guard, id := &h.vaults, "-id", "id"
		switch args[0] {
		case "disk":
			list = &h.disks
		case "image":
			list, guard, id = &h.images, "-manifest", "manifest"
		}
		if args[1] == "ls" {
			return reply(object{"schema_version": 1, args[0] + "s": rows(*list)})
		}
		if len(args) != 6 || args[1] != "rm" || args[2] != "-y" || args[3] != guard || args[4] == "" {
			return fail("Unsafe request")
		}
		for i, x := range *list {
			if x["name"] == last && x[id] == args[4] {
				*list = slices.Delete(*list, i, i+1)
				return result{stdout: []byte("OK: Removed\n")}
			}
		}
		return fail("This is not the one selected for removal")
	case "forward":
		port := last
		switch args[1] {
		case "ls":
			return reply(object{"schema_version": 1, "forwards": rows(h.routes)})
		case "check":
			n, _ := strconv.Atoi(port)
			return reply(object{"schema_version": 1, "name": args[3][1:], "port": n, "code": "ok"})
		case "stop":
			h.routes = slices.DeleteFunc(h.routes, func(f object) bool { return f["vm"] == args[2] && f["port"] == port })
			return result{stdout: []byte("OK: Stopped\n")}
		}
		name := args[4][1:]
		h.routes = append(h.routes, object{"vm": name, "port": port, "state": "active/running", "listen": args[3], "key_file": "/home/dev/.config/scuro/forward-" + name + "-" + port + ".key"})
		return result{stdout: []byte("OK: Started a background forward\n")}
	case "peer":
		if args[1] == "ls" {
			return reply(object{"schema_version": 1, "peers": rows(h.peers)})
		}
		return result{stdout: []byte("OK: " + last + " answered as " + last + "-host\n")}
	case "project":
		return reply(object{"schema_version": 1, "projects": rows(h.groups), "issues": []string{}})
	case "ps":
		return reply(object{"schema_version": 1, "vms": h.vms})
	case "doctor":
		return reply(object{"schema_version": 1, "ok": true, "findings": []object{}})
	case "upgrade":
		return reply(object{"schema_version": 1, "up_to_date": true, "outdated": 0, "items": []object{}})
	case "create":
		label := last
		name := strings.ReplaceAll(strings.ToLower(strings.TrimLeft(label, "-")), " ", "-")
		if i := slices.Index(args, "-hostname"); i >= 0 {
			name = args[i+1]
		}
		if slices.ContainsFunc(h.vms, func(v fakeVM) bool { return v.Name == name }) {
			return fail("The hostname is in use")
		}
		out := object{"schema_version": 1, "action": "create", "name": name, "label": label, "image": "debian"}
		start := slices.Contains(args, "-start")
		shown := json.RawMessage(debianPolicy)
		if i := slices.Index(args, "-from"); i >= 0 {
			b, err := os.ReadFile(localPath(args[i+1]))
			if err != nil {
				return fail("No policy file")
			}
			shown = b
			if !dry {
				h.made = append(h.made, string(b))
			}
		}
		if i := slices.Index(args, "-image"); i >= 0 {
			out["image"] = args[i+1]
		}
		if dry {
			out["dry_run"], out["policy"] = true, shown
			out["plan"] = object{"name": name, "capacity": object{"problems": problems}}
			r := reply(out)
			if start && h.short {
				r.exit = 1
			}
			return r
		}
		v := fakeVM{Name: name, Label: label, State: "stopped", Definition: "def-" + name}
		if start {
			h.boots++
			v.State, v.Instance, v.Ports = "running", fmt.Sprint("boot-", h.boots), []int{22}
			out["vm"] = v
		}
		h.vms = append(h.vms, v)
		return reply(out)
	}
	if index < 0 {
		return fail("No such VM")
	}
	v := &h.vms[index]
	if instance != "" && instance != v.Instance+v.LastInstance {
		return fail("A different VM instance")
	}
	out := object{"schema_version": 1, "action": args[0], "name": v.Name}
	switch args[0] {
	case "rm":
		if i := slices.Index(args, "-definition"); i < 0 || args[i+1] != v.Definition {
			return fail("The saved VM was replaced")
		}
		if !dry {
			h.vms = slices.Delete(h.vms, index, index+1)
			return reply(out)
		}
		out["dry_run"], out["verdict"], out["definition"] = true, "eligible", v.Definition
		out["projects"], out["issues"], out["unknown"], out["rules_that_stay"] = []string{"work"}, []string{}, []string{}, []string{"web → dev:80"}
		if h.vault > 0 {
			out["vault"] = object{"mib": h.vault}
		}
		return reply(out)
	case "info":
		return reply(object{"schema_version": 1, "name": v.Name, "info": object{"live": true, "policy_hash": "a", "saved_policy_hash": "b",
			"egress": []string{"<b>example.com</b>\u202e 443"}, "secrets": []string{"hidden-key"}, "saved_changes": []string{"+ egress", "- secret hidden-key as HIDDEN_ENV for api.example.com, header hidden-header, format hidden {}, real value"}}})
	case "rename":
		if i := slices.Index(args, "-definition"); i < 0 || args[i+1] != v.Definition {
			return fail("The saved VM was replaced")
		}
		out["old_label"], out["label"], v.Label = v.Label, label, label
	case "clone":
		if i := slices.Index(args, "-definition"); i < 0 || args[i+1] != v.Definition {
			return fail("The saved VM was replaced")
		}
		name := strings.ReplaceAll(strings.ToLower(strings.TrimLeft(label, "-")), " ", "-")
		if i := slices.Index(args, "-hostname"); i >= 0 {
			name = args[i+1]
		}
		if slices.ContainsFunc(h.vms, func(v fakeVM) bool { return v.Name == name }) {
			return fail("The hostname is in use")
		}
		base := "base-" + v.Definition
		out["name"], out["label"], out["source"] = name, label, v.Name
		if dry {
			out["dry_run"], out["policy"], out["image"], out["base"], out["source_definition"] = true, json.RawMessage(debianPolicy), "debian", base, v.Definition
			out["login_keys"], out["rules_differ"], out["plan"] = 1, true, object{"name": name, "capacity": object{"problems": problems}}
			delete(out, h.hide)
			return reply(out)
		}
		if i := slices.Index(args, "-base"); i < 0 || args[i+1] != base {
			return fail("The VM changed after the preview")
		}
		h.vms = append(h.vms, fakeVM{Name: name, Label: label, State: "stopped", Definition: "def-" + name})
	case "ssh", "attest":
		return result{}
	case "stop":
		v.State, v.LastInstance, v.Instance = "stopped", v.Instance, ""
	case "pause":
		v.State = "paused"
	case "resume":
		v.State = "running"
	case "start", "restart":
		if i := slices.Index(args, "-definition"); instance == "" && (i < 0 || args[i+1] != v.Definition) {
			return fail("The saved VM was replaced")
		}
		if dry {
			r := reply(object{"schema_version": 1, "plan": object{"capacity": object{"problems": problems}}})
			if h.short {
				r.exit = 1
			}
			return r
		}
		h.boots++
		v.State, v.Instance, v.LastInstance = "running", fmt.Sprint("boot-", h.boots), ""
		out["vm"] = v
	}
	return reply(out)
}

func rows(list []object) []object { return append([]object{}, list...) }

// localPath undoes the translation of a path for WSL.
func localPath(path string) string {
	if rest, ok := strings.CutPrefix(path, "/mnt/"); ok && len(rest) > 2 && rest[1] == '/' {
		return rest[:1] + ":" + rest[1:]
	}
	return path
}

func dev(instance string) fakeVM {
	return fakeVM{Name: "dev", Label: "Development", State: "running", Instance: instance, Definition: "def", Ports: []int{22}}
}

// local is a Linux session on one host.
func local(t *testing.T, vms ...fakeVM) (*Session, *fakeHost) {
	h := &fakeHost{uid: 1000, vms: vms}
	s := NewSession(t.Context())
	// Windows accounts have no UID, and these tests run there too.
	s.wsl, s.target = false, &Target{Kind: kindHere, User: "dev", UID: h.uid}
	s.exec = func(_ context.Context, _ time.Duration, argv []string) result {
		if argv[0] != "scuro" {
			t.Errorf("unexpected program %q", argv)
		}
		return h.scuro(argv[1:])
	}
	return s, h
}

func ref(t *testing.T, s *Session, name string) string {
	t.Helper()
	for _, m := range s.Overview().Machines {
		if m.Name == name {
			return m.Ref
		}
	}
	t.Fatalf("%s is not listed", name)
	return ""
}

func utf16le(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

// fakeWSL has distributions with their own accounts and hosts.
type fakeWSL struct {
	mu    sync.Mutex
	names []string
	def   string
	hosts map[string]*fakeHost
	bad   []string // commands that did not name the distribution and account
}

func windowsSession(t *testing.T) (*Session, *fakeWSL) {
	w := &fakeWSL{names: []string{"Ubuntu", "Test Space é"}, def: "Ubuntu", hosts: map[string]*fakeHost{
		"Ubuntu":       {uid: 1000, vms: []fakeVM{dev("boot-a")}},
		"Test Space é": {uid: 1001, vms: []fakeVM{dev("boot-b")}},
	}}
	s := NewSession(t.Context())
	s.wsl = true
	s.temp = filepath.Join(t.TempDir(), "edits")
	s.prefs = preferences.File(filepath.Join(t.TempDir(), "host.json"))
	s.exec, s.idle, s.wslconfig = w.run, nil, ""
	s.leave = func(argv []string) error { t.Errorf("left %q", argv); return nil }
	return s, w
}

func (w *fakeWSL) run(ctx context.Context, _ time.Duration, argv []string) result {
	w.mu.Lock()
	names, def := w.names, w.def
	w.mu.Unlock()
	if slices.Equal(argv, []string{"--list", "--quiet"}) {
		return result{stdout: utf16le(strings.Join(names, "\r\n") + "\r\n")}
	}
	if slices.Equal(argv, []string{"--exec", "printenv", "WSL_DISTRO_NAME"}) {
		return result{stdout: []byte(def + "\n")}
	}
	h := w.hosts[argv[1]]
	switch {
	case slices.Equal(argv[2:], []string{"--exec", "id", "-un"}):
		return result{stdout: []byte("dev\n")}
	case len(argv) == 9 && slices.Equal(argv[2:8], []string{"--user", "dev", "--exec", "wslpath", "-a", "-u"}):
		if strings.HasPrefix(argv[8], "/") && !strings.HasPrefix(argv[8], "//") {
			return result{stdout: []byte(argv[8] + "\n")} // these tests on Linux
		}
		drive, rest, ok := strings.Cut(argv[8], ":/")
		if !ok || strings.Contains(rest, `\`) {
			return result{exit: 1}
		}
		return result{stdout: []byte("/mnt/" + strings.ToLower(drive) + "/" + rest + "\n")}
	case slices.Equal(argv[2:], []string{"--user", "dev", "--exec", "id", "-u"}):
		return result{stdout: fmt.Appendln(nil, h.uid)}
	case argv[0] == "--distribution" && slices.Equal(argv[2:6], []string{"--user", "dev", "--exec", "scuro"}):
		return h.scuro(argv[6:])
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.bad = append(w.bad, strings.Join(argv, " "))
	return result{exit: 1}
}

func TestDefaultDistributionIsPinned(t *testing.T) {
	s, w := windowsSession(t)
	w.hosts["Ubuntu"].before = func(args []string) *result {
		w.mu.Lock()
		w.def = "Test Space é" // the default changes during the first read
		w.mu.Unlock()
		return nil
	}
	for range 2 {
		v := s.Overview()
		if v.Target == nil || v.Target.Distribution != "Ubuntu" || v.Target.User != "dev" || len(v.Machines) != 1 {
			t.Fatalf("%+v %+v", v.Target, v.TargetError)
		}
	}
	if len(w.hosts["Test Space é"].calls) != 0 || len(w.bad) != 0 {
		t.Fatal("a command left the selected host", w.bad)
	}
	if s.Targets().Saved {
		t.Fatal("the default was saved without a selection")
	}
}

func TestSwitchRejectsLateReads(t *testing.T) {
	s, w := windowsSession(t)
	old := ref(t, s, "dev")
	entered, release := make(chan bool), make(chan bool)
	var once sync.Once
	w.hosts["Ubuntu"].set(func() {
		w.hosts["Ubuntu"].before = func(args []string) *result {
			if args[0] == "report" {
				once.Do(func() { entered <- true; <-release })
			}
			return nil
		}
	})
	late := make(chan Overview)
	go func() { late <- s.Overview() }()
	<-entered
	if sel := s.Select(kindWSL, "Test Space é"); sel.Error != nil || sel.Notice != "" {
		t.Fatalf("%+v", sel)
	}
	if _, _, p := s.lookup(old); p == nil {
		t.Fatal("a reference survived the change of host")
	}
	now := ref(t, s, "dev")
	release <- true
	if v := <-late; !v.Stale || v.Machines != nil || v.Target != nil {
		t.Fatalf("the late read was not rejected: %+v", v)
	}
	if now == old {
		t.Fatal("two hosts share a reference")
	}
	if _, id, p := s.lookup(now); p != nil || id.boot != "boot-b" {
		t.Fatal("the late read replaced the machine list", p)
	}
	if out := s.Change(now, Stop); out.Status != done || w.hosts["Ubuntu"].count("stop") != 0 {
		t.Fatalf("%+v", out)
	}
	if len(w.bad) != 0 {
		t.Fatal(w.bad)
	}
}

func TestSavedHost(t *testing.T) {
	s, w := windowsSession(t)
	if sel := s.Select(kindWSL, "Test Space é"); sel.Error != nil {
		t.Fatal(sel.Error)
	}
	again := func() Overview {
		n := NewSession(t.Context())
		n.wsl, n.prefs, n.exec = true, s.prefs, w.run
		return n.Overview()
	}
	if v := again(); v.Target == nil || v.Target.Distribution != "Test Space é" {
		t.Fatalf("%+v", v.TargetError)
	}
	w.hosts["Test Space é"].uid = 5
	if v := again(); v.Target != nil || v.TargetError.Kind != kindChoose || v.Machines != nil {
		t.Fatalf("accepted a changed account: %+v", v.Target)
	}
	w.names = []string{"Ubuntu"}
	if v := again(); v.Target != nil || v.TargetError.Kind != kindChoose {
		t.Fatalf("replaced a missing host: %+v", v.Target)
	}
	if sel := s.Select(kindWSL, "Test Space é"); sel.Error == nil {
		t.Fatal("selected a missing host")
	}
	// A failed switch must not fall back on the next refresh.
	if v := s.Overview(); v.Target != nil || v.TargetError == nil {
		t.Fatalf("%+v", v.Target)
	}
	if sel := s.Select("", ""); sel.Error != nil || sel.Target.Distribution != "Ubuntu" || s.Targets().Saved {
		t.Fatalf("%+v", sel)
	}
}

func TestSelectionWithoutScuroIsNotSaved(t *testing.T) {
	s, w := windowsSession(t)
	w.hosts["Ubuntu"].before = func([]string) *result { return &result{exit: 127} }
	sel := s.Select(kindWSL, "Ubuntu")
	if sel.Target == nil || !strings.Contains(sel.Notice, "Ubuntu") || s.Targets().Saved {
		t.Fatalf("%+v", sel)
	}
	s.prefs = ""
	w.hosts["Ubuntu"].before = nil
	if sel := s.Select(kindWSL, "Ubuntu"); sel.Error != nil || sel.Notice == "" {
		t.Fatalf("a session-only choice was not identified: %+v", sel)
	}
}

func TestReportFromAnotherAccount(t *testing.T) {
	s, h := local(t, dev("boot"))
	h.uid += 7
	if v := s.Overview(); v.Machines != nil || v.TargetError == nil {
		t.Fatalf("%+v", v)
	}

	// Nothing that belongs to the first account stays valid.
	h.uid -= 7
	account := Target{Kind: kindHere, User: "dev", UID: h.uid}
	s.target = &account
	old := ref(t, s, "dev")
	recipe := s.ReadRecipe("")
	plan := s.PreviewNew(form(recipe, "Box"))
	c, _, _ := s.lookup(old)
	if plan.Token == "" {
		t.Fatalf("%+v", plan)
	}
	h.uid += 7
	if v := s.Overview(); v.TargetError == nil || v.Stale {
		t.Fatalf("%+v", v)
	}
	h.uid -= 7
	s.target = &account
	s.Overview()
	if out := s.Create(plan.Token, false); out.Status != rejected || h.count("create") != 0 {
		t.Fatalf("a preview of the other account was used: %+v", out)
	}
	if p := s.PreviewNew(form(recipe, "Box")); p.Error == "" {
		t.Fatalf("a policy of the other account was used: %+v", p)
	}
	if c.current() || c.ctx.Err() == nil {
		t.Fatal("a request for the other account continues")
	}
}

// A read that started before a change can finish after the next one.
func TestOlderReadIsStale(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, h := local(t, dev("first"))
		s.Overview()
		release := make(chan bool)
		var once sync.Once
		h.before = func(args []string) *result {
			if args[0] == "ps" || args[0] == "report" {
				wait := false
				once.Do(func() { wait = true })
				if wait {
					<-release
				}
			}
			return nil
		}
		older := make(chan Overview)
		go func() { older <- s.Overview() }()
		synctest.Wait()
		s.end() // a change finished
		if v := s.Overview(); v.Stale || len(v.Machines) != 1 {
			t.Fatalf("%+v", v)
		}
		release <- true
		if v := <-older; !v.Stale || v.Machines != nil {
			t.Fatalf("%+v", v)
		}
	})
}

// A request that waited while the host changed must not change the old host.
func TestChangeOfADeselectedHost(t *testing.T) {
	s, w := windowsSession(t)
	c, _, problem := s.lookup(ref(t, s, "dev"))
	if problem != nil {
		t.Fatal(problem)
	}
	if sel := s.Select(kindWSL, "Test Space é"); sel.Error != nil {
		t.Fatal(sel.Error)
	}
	if busy := c.begin("Development"); busy == nil || s.Pending() != "" {
		t.Fatal("the old host was reserved")
	}
	if _, busy := c.beginCopy("Development"); busy == nil || s.Copying() != "" {
		t.Fatal("a copy with the old host started")
	}
	if len(w.bad) != 0 {
		t.Fatal(w.bad)
	}
}

// Of two selections, the file keeps the later one.
func TestOlderSelectionIsNotSaved(t *testing.T) {
	s, _ := windowsSession(t)
	if sel := s.Select(kindWSL, "Ubuntu"); sel.Error != nil || !s.Targets().Saved {
		t.Fatalf("%+v", sel)
	}
	if err := s.choose(s.gen-1, s.prefs.Clear); err != nil || !s.Targets().Saved {
		t.Fatal("an older selection changed the file", err)
	}
}

// A read that found the saved host just before it was forgotten must not bring
// that host back.
func TestForgottenHostStaysForgotten(t *testing.T) {
	s, w := windowsSession(t)
	if sel := s.Select(kindWSL, "Test Space é"); sel.Error != nil {
		t.Fatal(sel.Error)
	}
	reached, release := make(chan bool), make(chan bool)
	var once sync.Once
	s.exec = func(ctx context.Context, limit time.Duration, argv []string) result {
		if slices.Contains(argv, "Test Space é") {
			once.Do(func() { reached <- true; <-release })
		}
		return w.run(ctx, limit, argv)
	}
	s.saving.Lock() // Select waits before it removes the file
	gen := s.gen
	selected, read := make(chan Selection), make(chan Overview)
	go func() { selected <- s.Select("", "") }()
	for c := (scope{s: s, gen: gen}); c.current(); {
		time.Sleep(time.Millisecond)
	}
	go func() { read <- s.Overview() }()
	<-reached
	s.saving.Unlock()
	if sel := <-selected; sel.Error != nil || sel.Target.Distribution != "Ubuntu" {
		t.Fatalf("%+v", sel)
	}
	release <- true
	if v := <-read; !v.Stale {
		t.Fatalf("%+v", v.Target)
	}
	if v := s.Overview(); v.Target == nil || v.Target.Distribution != "Ubuntu" {
		t.Fatalf("%+v", v.Target)
	}
}

// WSL stops an idle distribution, so the first command can have to start it.
func TestFirstCommandCanStartTheDistribution(t *testing.T) {
	s, w := windowsSession(t)
	limits := map[string]time.Duration{}
	var mu sync.Mutex
	s.exec = func(ctx context.Context, limit time.Duration, argv []string) result {
		if len(argv) > 6 {
			mu.Lock()
			limits[argv[6]] = limit
			mu.Unlock()
		}
		return w.run(ctx, limit, argv)
	}
	s.Overview()
	if limits["version"] != probeLimit || limits["report"] != readLimit {
		t.Fatal(limits)
	}
}

func TestDistributionNames(t *testing.T) {
	want := []string{"Ubuntu-24.04", "My Distro é"}
	text := "Ubuntu-24.04\r\nMy Distro é\r\n\r\nUbuntu-24.04\r\n--exec\r\nbad\x01name\r\nbad\"name\r\n"
	for name, b := range map[string][]byte{
		"UTF-16LE": utf16le(text), "UTF-16LE with a mark": utf16le("\ufeff" + text),
		"UTF-8": []byte(text), "UTF-8 with a mark": []byte("\ufeff" + text),
	} {
		if got := distributions(b); !slices.Equal(got, want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	for _, b := range [][]byte{nil, {0}, {0xff, 0xfe}, {0xff, 0xfe, 1}} {
		if got := distributions(b); len(got) != 0 {
			t.Errorf("%v: %q", b, got)
		}
	}
	if u, err := parseUser(result{stdout: []byte("a b\n")}); err == nil {
		t.Error("accepted account", u)
	}
	if id, err := parseUID(result{stdout: []byte("-1\n")}); err == nil {
		t.Error("accepted UID", id)
	}
}

func TestIdentity(t *testing.T) {
	s, h := local(t,
		dev("boot-1"),
		fakeVM{Name: "web", Label: "dev", State: "stopped", Definition: "def-web"},
		fakeVM{Name: "twin", State: "stopped", Definition: "a"}, fakeVM{Name: "twin", State: "stopped", Definition: "b"},
		fakeVM{Name: "-force", State: "running", Instance: "x"}, fakeVM{Name: "UPPER", State: "running", Instance: "x"},
		fakeVM{Name: "old", State: "running"}, fakeVM{Name: "other", State: "stopped"},
		fakeVM{Name: "option", State: "running", Instance: "-force"},
		fakeVM{Name: "yes", State: "stopped", Definition: "-y"}, fakeVM{Name: "words", State: "stopped", Definition: "a b"},
	)
	refs := map[string]string{}
	for _, m := range s.Overview().Machines {
		refs[m.Name] = m.Ref
		if usable := m.Name == "dev" || m.Name == "web"; usable != (len(m.Actions) > 0) {
			t.Errorf("%s offers %v", m.Name, m.Actions)
		}
		if bad := m.Name == "twin" || m.Name == "-force" || m.Name == "UPPER"; bad != (m.Ref == "") {
			t.Errorf("%s has reference %q", m.Name, m.Ref)
		}
	}
	if d := s.Details(refs["web"]); d.Error != nil {
		t.Fatal(d.Error)
	}
	if !slices.ContainsFunc(h.calls, func(c []string) bool { return slices.Equal(c, []string{"info", "-json", "@web"}) }) {
		t.Fatal("the hostname was not used", h.calls)
	}
	if d := s.Details(""); d.Error == nil {
		t.Fatal("an empty reference named a machine")
	}
	// The reference follows a boot through its stop, but not to the next one.
	h.set(func() { h.vms[0].State, h.vms[0].Instance, h.vms[0].LastInstance = "stopped", "", "boot-1" })
	if ref(t, s, "dev") != refs["dev"] {
		t.Fatal("a stop changed the reference")
	}
	h.set(func() { h.vms[0] = dev("boot-2") })
	if d := s.Details(refs["dev"]); d.Error == nil || d.Error.Kind != kindGone || d.Egress != nil {
		t.Fatalf("details of a replaced boot: %+v", d)
	}
}

func TestDetailsReply(t *testing.T) {
	s, h := local(t, dev("boot-1"))
	r := ref(t, s, "dev")
	d := s.Details(r)
	b, _ := json.Marshal(d)
	if d.Error != nil || !d.Live || d.NextStart != "different" || d.Egress[0] != "<b>example.com</b>  443" || strings.Contains(string(b), "hidden") ||
		!slices.Equal(d.Changes, []displayText{"+ egress", "- a secret for api.example.com, with its real value in the machine"}) {
		t.Fatalf("%s", b)
	}
	good := `{"schema_version":1,"name":"dev","info":{"live":false,"policy_hash":"a","new":1}}`
	if d, p := details(result{stdout: []byte(good)}, "dev"); p != "" || d.Live || d.NextStart != "unknown" {
		t.Fatal(p, d)
	}
	for _, bad := range []string{
		`{`, `{}`, strings.Replace(good, `:1,"name"`, `:2,"name"`, 1), strings.Replace(good, `"dev"`, `"web"`, 1),
		strings.Replace(good, `"live":false,`, "", 1), `{"schema_version":1,"name":"dev","info":null}`,
	} {
		if _, p := details(result{stdout: []byte(bad)}, "dev"); p == "" {
			t.Errorf("accepted %s", bad)
		}
	}
	h.before = func(args []string) *result {
		if args[0] == "info" {
			r := fail("Not allowed")
			return &r
		}
		return nil
	}
	if d := s.Details(r); d.Error == nil || d.Error.Kind != kindRetry || d.Error.Message != "Not allowed" {
		t.Fatalf("%+v", d.Error)
	}
	h.set(func() { h.vms = nil })
	if d := s.Details(r); d.Error == nil || d.Error.Kind != kindGone {
		t.Fatalf("%+v", d.Error)
	}
}

func TestCreate(t *testing.T) {
	s, h := local(t)
	s.Overview()
	p := preview(s, "-x My Box")
	if p.Error != "" || p.Name != "x-my-box" || p.CPUs != 2 || p.Vault != 6144 || len(p.Credentials) != 1 || p.Credentials[0] != "Sent only to api.example.com" || p.Egress[0] != "deb.debian.org port 443 (read-only)" || p.Listen[0] != "Port 22 from this host" {
		t.Fatalf("%+v", p)
	}
	if len(h.vms) != 0 || h.count("create") != 0 {
		t.Fatal("a preview created a machine")
	}
	if out := s.Create("other", true); out.Status != rejected {
		t.Fatalf("%+v", out)
	}
	out := s.Create(p.Token, true)
	if out.Status != done || out.Name != "x-my-box" || len(h.vms) != 1 {
		t.Fatalf("%+v", out)
	}
	want := []string{"create", "-json", "-image", "debian", "-start", "-hostname", "x-my-box", "--", "-x My Box"}
	if last := h.calls[len(h.calls)-1]; !slices.Equal(last, want) {
		t.Fatalf("got %q", last)
	}
	if out := s.Create(p.Token, true); out.Status != rejected || len(h.vms) != 1 {
		t.Fatalf("one preview created twice: %+v", out)
	}
	p = preview(s, "Saved")
	if out := s.Create(p.Token, false); out.Status != done || h.vms[1].State != "stopped" {
		t.Fatalf("%+v", out)
	}
}

func TestCreateReviewsChanges(t *testing.T) {
	s, h := local(t)
	s.Overview()
	p := preview(s, "Box")
	h.short = true
	out := s.Create(p.Token, true)
	if out.Status != changed || out.Plan == nil || len(out.Plan.Shortfall) != 1 || h.count("create") != 0 {
		t.Fatalf("%+v", out)
	}
	if again := s.Create(out.Plan.Token, false); again.Status != done {
		t.Fatalf("a shortfall blocks only the start: %+v", again)
	}
	h.short = false
	p = preview(s, "Taken")
	h.set(func() { h.vms = append(h.vms, fakeVM{Name: "taken", State: "stopped", Definition: "other"}) })
	if out := s.Create(p.Token, true); out.Status != rejected || h.count("create") != 1 {
		t.Fatalf("%+v", out)
	}
	h.before = func(args []string) *result {
		if args[0] != "create" {
			return nil
		}
		r := reply(object{"schema_version": 1, "action": "create", "dry_run": true, "name": "box", "label": "changed",
			"policy": object{"resources": object{}}, "plan": object{"capacity": object{"problems": []string{}}}})
		return &r
	}
	if p := preview(s, `a "b"`); p.Error == "" {
		t.Fatal("accepted a label that changed on the way")
	}
}

// Each case answers the create command. The host then holds what it says.
func TestCreateRecovery(t *testing.T) {
	saved := fakeVM{Name: "box", Label: "Box", State: "stopped", Definition: "def"}
	part := `{"schema_version":1,"action":"create","name":"box","label":"Box","outcome":%q,"completed":["save"],"failed_step":"start"}`
	unjoined := strings.Replace(fmt.Sprintf(part, "partial"), `"failed_step":"start"`, `"failed_step":"join"`, 1)
	for _, c := range []struct {
		name   string
		answer result
		vms    []fakeVM
		list   bool // the machine list can be read afterwards
		want   string
	}{
		{"refused", fail("No login key"), nil, true, rejected},
		{"saved, not started", result{exit: 1, stdout: fmt.Appendf(nil, part, "partial"), stderr: "Error: No memory"}, []fakeVM{saved}, true, partial},
		{"saved, not in the project", result{exit: 1, stdout: []byte(unjoined), stderr: "Error: The project changed"}, []fakeVM{saved}, true, partial},
		{"saved, list unavailable", result{exit: 1, stdout: fmt.Appendf(nil, part, "partial")}, nil, false, partial},
		{"start unconfirmed, stopped", result{exit: 1, stdout: fmt.Appendf(nil, part, "unknown")}, []fakeVM{saved}, true, unknown},
		{"start unconfirmed, list unavailable", result{exit: 1, stdout: fmt.Appendf(nil, part, "unknown")}, nil, false, unknown},
		{"start unconfirmed", result{exit: 1, stdout: fmt.Appendf(nil, part, "unknown")}, []fakeVM{{Name: "box", State: "running", Instance: "b", Definition: "def"}}, true, unknown},
		{"lost reply, created", result{problem: "Lost"}, []fakeVM{{Name: "box", State: "running", Instance: "b", Definition: "def"}}, true, unknown},
		{"lost reply, saved", result{problem: "Lost"}, []fakeVM{saved}, true, unknown},
		{"lost reply, not listed", result{problem: "Lost"}, nil, true, unknown},
		{"daemon lost", fail("Cannot reach the daemon"), nil, false, unknown},
		{"malformed success", result{stdout: []byte("{")}, nil, true, unknown},
		{"wrong name", reply(object{"schema_version": 1, "action": "create", "name": "box-2", "vm": saved}), nil, true, unknown},
		{"not launched", result{problem: missing, unstarted: true}, nil, true, rejected},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, h := local(t)
			s.Overview()
			p := preview(s, "Box")
			sent := false
			h.before = func(args []string) *result {
				switch {
				case args[0] == "create" && !slices.Contains(args, "-dry-run"):
					sent = true
					h.set(func() { h.vms = c.vms })
					return &c.answer
				case args[0] == "ps" && sent && !c.list:
					r := fail("Daemon unavailable")
					return &r
				}
				return nil
			}
			out := s.Create(p.Token, true)
			if out.Status != c.want || h.count("create") != 1 {
				t.Fatalf("got %+v after %d requests", out, h.count("create"))
			}
			if s.Pending() != "" {
				t.Fatal("the session stayed busy")
			}
		})
	}
}

func TestLifecycle(t *testing.T) {
	s, h := local(t, dev("first"))
	for _, step := range []struct {
		action Action
		state  string
		args   string
	}{
		{Pause, "paused", "pause -json -instance first @dev"},
		{Resume, "running", "resume -json -instance first @dev"},
		{Restart, "running", "restart -json -instance first @dev"},
		{Stop, "stopped", "stop -json -instance boot-1 @dev"},
		{Start, "running", "start -json -instance boot-1 @dev"},
	} {
		out := s.Change(ref(t, s, "dev"), step.action)
		if out.Status != done || out.Name != "dev" || h.vms[0].State != step.state {
			t.Fatalf("%s: %+v", step.action, out)
		}
		if last := strings.Join(h.calls[len(h.calls)-1], " "); last != step.args {
			t.Fatalf("got %s", last)
		}
	}
	r := ref(t, s, "dev")
	for _, a := range []Action{Start, Resume, Remove, EditPolicy, "rm", "", Terminal} {
		if out := s.Change(r, a); out.Status != rejected {
			t.Errorf("%q: %+v", a, out)
		}
	}
}

func TestChangeNeverReachesAReplacement(t *testing.T) {
	s, h := local(t, dev("first"))
	r := ref(t, s, "dev")
	h.set(func() { h.vms[0] = dev("second") })
	for _, a := range []Action{Stop, Restart, Pause} {
		if out := s.Change(r, a); out.Status != rejected || h.count(string(a)) != 0 {
			t.Fatalf("%+v", out)
		}
	}
	// It is replaced after the check. The ID in the command stops it.
	r = ref(t, s, "dev")
	h.before = func(args []string) *result {
		if args[0] == "stop" || args[0] == "pause" {
			h.set(func() { h.vms[0] = dev("third") })
		}
		return nil
	}
	if out := s.Change(r, Pause); out.Status != unknown || h.vms[0].State != "running" {
		t.Fatalf("%+v", out)
	}
	h.set(func() { h.vms[0] = dev("second") })
	if out := s.Change(r, Stop); out.Status != unknown || h.vms[0].State != "running" {
		t.Fatalf("%+v", out)
	}
	if out := s.Change(r, Stop); out.Status != rejected || h.count("stop") != 1 {
		t.Fatalf("a refused action was sent again: %+v", out)
	}
}

func TestLifecycleFailures(t *testing.T) {
	for _, c := range []struct {
		name   string
		action Action
		answer result
		after  fakeVM
		want   string
		text   string
	}{
		{"did not stop", Stop, fail("dev did not stop cleanly"), dev("first"), rejected, "did not stop cleanly"},
		{"older Scuro", Pause, result{exit: 2, stderr: "Usage: scuro pause [-json] VM\n"}, dev("first"), rejected, "is still running. This version of Scuro cannot check which machine it changes. Update Scuro"},
		{"lost stop", Stop, result{problem: "Lost"}, dev("first"), unknown, "Lost"},
		{"stopped only", Restart, fail("No memory"), fakeVM{Name: "dev", State: "stopped", LastInstance: "first", Definition: "def"}, partial, "No memory"},
		{"same boot after restart", Restart, reply(object{"schema_version": 1, "action": "restart", "name": "dev", "vm": dev("first")}), dev("first"), unknown, "not confirmed"},
		{"other definition", Restart, reply(object{"schema_version": 1, "action": "restart", "name": "dev", "vm": object{"name": "dev", "instance": "x", "definition": "other"}}), dev("x"), unknown, "not confirmed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, h := local(t, dev("first"))
			r := ref(t, s, "dev")
			h.before = func(args []string) *result {
				if args[0] == string(c.action) {
					h.set(func() { h.vms[0] = c.after })
					return &c.answer
				}
				return nil
			}
			if out := s.Change(r, c.action); out.Status != c.want || !strings.Contains(out.Message, c.text) {
				t.Fatalf("%+v", out)
			}
		})
	}
	s, h := local(t, fakeVM{Name: "dev", State: "stopped", Definition: "def"})
	h.short = true
	if out := s.Change(ref(t, s, "dev"), Start); out.Status != rejected || !strings.Contains(out.Message, "Not enough memory") || h.count("start") != 0 {
		t.Fatalf("%+v", out)
	}
}

// A machine that never started has no boot, so its definition names it.
func TestFirstStart(t *testing.T) {
	s, h := local(t, fakeVM{Name: "dev", State: "stopped", Definition: "def"})
	r := ref(t, s, "dev")
	if out := s.Change(r, Start); out.Status != done {
		t.Fatalf("%+v", out)
	}
	for _, c := range h.calls {
		if c[0] == "start" && !strings.HasSuffix(strings.Join(c, " "), "-json -definition def @dev") {
			t.Fatal(c)
		}
	}
	if h.count("start") != 1 {
		t.Fatal(h.calls)
	}

	s, h = local(t, fakeVM{Name: "dev", State: "stopped", Definition: "def"})
	h.before = func(args []string) *result {
		if args[0] == "start" {
			return &result{exit: 2, stderr: "flag provided but not defined: -definition\n"}
		}
		return nil
	}
	if out := s.Change(ref(t, s, "dev"), Start); out.Status != rejected || !strings.Contains(out.Message, "Update Scuro") || strings.Contains(out.Message, "flag") {
		t.Fatalf("an older Scuro: %+v", out)
	}
}

func TestOneChangeAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, h := local(t, dev("first"))
		r := ref(t, s, "dev")
		release := make(chan bool)
		h.before = func(args []string) *result {
			if args[0] == "stop" {
				<-release
			}
			return nil
		}
		first := make(chan Outcome)
		go func() { first <- s.Change(r, Stop) }()
		synctest.Wait()
		if s.Pending() != "Development" {
			t.Fatal("no pending change")
		}
		if out := s.Change(r, Stop); out.Status != rejected {
			t.Fatalf("%+v", out)
		}
		s.wsl = true
		if sel := s.Select(kindWSL, "Ubuntu"); sel.Error == nil {
			t.Fatal("the host changed during an action")
		}
		// The wait ends first. The command goes on and the session stays reserved.
		if out := <-first; out.Status != unknown {
			t.Fatalf("%+v", out)
		}
		if out := s.Change(r, Stop); out.Status != rejected || h.count("stop") != 1 {
			t.Fatalf("%+v", out)
		}
		release <- true
		synctest.Wait()
		if s.Pending() != "" || h.vms[0].State != "stopped" {
			t.Fatal("the change did not finish")
		}
	})
}

func TestConnect(t *testing.T) {
	s, w := windowsSession(t)
	var opened []string
	s.open = func(argv []string) error { opened = argv; return nil }
	r := ref(t, s, "dev")
	if c := s.CheckSSH(r); !c.Ready {
		t.Fatalf("%+v", c)
	}
	if l := s.OpenTerminal(r); l.Error != "" || strings.Join(opened, " ") != "--distribution Ubuntu --user dev --exec scuro ssh -instance boot-a @dev" {
		t.Fatalf("%+v %q", l, opened)
	}
	if l := s.OpenDashboard(); l.Error != "" || strings.Join(opened, " ") != "--distribution Ubuntu --user dev --exec scuro dashboard -read-only" {
		t.Fatalf("%+v %q", l, opened)
	}
	s.open = func([]string) error { return context.Canceled }
	if l := s.OpenTerminal(r); l.Error == "" || l.Command != "scuro ssh -instance boot-a @dev" {
		t.Fatalf("%+v", l)
	}
	h := w.hosts["Ubuntu"]
	h.before = func(args []string) *result {
		if args[0] == "ssh" {
			r := fail("Not ready")
			return &r
		}
		return nil
	}
	if c := s.CheckSSH(r); c.Ready || c.Ended || c.Detail != "Not ready" {
		t.Fatalf("%+v", c)
	}
	h.set(func() { h.vms[0] = dev("next") })
	if c := s.CheckSSH(r); !c.Ended {
		t.Fatalf("a check followed another boot: %+v", c)
	}
}

// The selected distribution stays running, and only that one.
func TestKeepRunning(t *testing.T) {
	s, _ := windowsSession(t)
	started, ended := make(chan string, 9), make(chan string, 9)
	quit := make(chan bool)
	s.leave = func([]string) error { return nil }
	s.idle = func(ctx context.Context, argv []string) {
		started <- strings.Join(argv, " ")
		select {
		case <-ctx.Done():
		case <-quit:
		}
		ended <- argv[1]
	}
	next := func(c chan string) string {
		t.Helper()
		select {
		case v := <-c:
			return v
		case <-time.After(5 * time.Second):
			t.Fatal("nothing happened")
			return ""
		}
	}
	s.Overview()
	s.Overview()
	if got := next(started); got != "--distribution Ubuntu --user dev --exec cat" {
		t.Errorf("got %q", got)
	}
	s.Select(kindWSL, "Test Space é")
	if got := next(ended); got != "Ubuntu" {
		t.Errorf("ended %q", got)
	}
	if got := next(started); !strings.HasPrefix(got, "--distribution Test Space é ") {
		t.Errorf("got %q", got)
	}
	// The user stops WSL. Only the next read starts the distribution again.
	quit <- true
	next(ended)
	time.Sleep(50 * time.Millisecond)
	if len(started) != 0 {
		t.Error("started again without a read")
	}
	s.Overview()
	next(started)
	if len(started) != 0 {
		t.Error("two commands keep one distribution running")
	}
}

func TestKeepOpenEnds(t *testing.T) {
	if onWindows {
		t.Skip("needs WSL")
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { keepOpen(ctx, []string{"cat"}); close(done) }()
	select {
	case <-done:
		t.Fatal("it did not stay open")
	case <-time.After(200 * time.Millisecond):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("it did not end")
	}
}
