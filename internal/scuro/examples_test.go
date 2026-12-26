package scuro

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// These tests use real replies of Scuro (see testdata/scuro/README.md). They
// fail when Desktop asks for a field or passes an option that Scuro does not have.

type example struct {
	Command []string        `json:"command"`
	Status  int             `json:"status"`
	Output  json.RawMessage `json:"output"`
	Errors  string          `json:"errors"`
}

func readExample(t *testing.T, name string) (example, result) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "scuro", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var e example
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatal(name, err)
	}
	return e, result{stdout: e.Output, stderr: e.Errors, exit: e.Status}
}

// exampleName is the file with the answer to one command.
func exampleName(args []string) string {
	name, last := args[0], args[len(args)-1]
	switch name {
	case "vault", "disk", "image", "forward", "peer", "project":
		name += "-" + args[1]
	case "policy":
		name += "-" + args[1]
		if args[1] == "show" {
			name += map[bool]string{true: "-vm", false: "-gpu"}[strings.HasPrefix(last, "@")]
		}
	case "upgrade":
		name += "-check"
	case "create":
		if slices.Contains(args, "-start") && !slices.Contains(args, "-dry-run") {
			name += "-start"
		}
	}
	if slices.Contains(args, "-dry-run") {
		name += "-dry-run"
	}
	return name
}

type exampleHost struct {
	mu      sync.Mutex
	instead map[string]string // other files for some commands
}

// onExamples is a session on a host that answers with the examples. Its machines
// are web (running), db (stopped), disk (paused, imported) and model.
func onExamples(t *testing.T) (*Session, *exampleHost) {
	h := &exampleHost{instead: map[string]string{}}
	s, _ := local(t)
	s.target = &Target{User: "user", UID: 1000}
	s.exec = func(_ context.Context, _ time.Duration, argv []string) result { return h.answer(t, argv[1:]) }
	s.held = s.exec
	return s, h
}

func (h *exampleHost) answer(t *testing.T, args []string) result {
	h.mu.Lock()
	defer h.mu.Unlock()
	name := exampleName(args)
	if other := h.instead[name]; other != "" {
		name = other
	}
	e, r := readExample(t, name)
	known := func(prefix string) (out []string) {
		for _, a := range args {
			if a == "--" {
				break
			}
			if strings.HasPrefix(a, prefix) && !slices.Contains(e.Command, a) {
				out = append(out, a)
			}
		}
		return out
	}
	// The example shows that Scuro takes these options for this machine.
	if new := append(known("-"), known("@")...); len(new) > 0 {
		t.Errorf("scuro %s: the example %s does not have %q", strings.Join(args, " "), name, new)
	}
	return r
}

// allSet fails for a field that is empty everywhere in v: then its name is not
// the one that Scuro uses, or the example is incomplete.
func allSet(t *testing.T, v any, except ...string) {
	t.Helper()
	set := map[string]bool{}
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Pointer:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Slice:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		case reflect.Struct:
			for i := range v.NumField() {
				f := v.Type().Field(i)
				if !f.IsExported() {
					continue
				}
				name := v.Type().Name() + "." + f.Name
				if !v.Field(i).IsZero() {
					set[name] = true
				} else if !set[name] {
					set[name] = false
				}
				walk(v.Field(i))
			}
		}
	}
	walk(reflect.ValueOf(v))
	for name, ok := range set {
		if ok == slices.Contains(except, name) {
			t.Errorf("%s: set %v", name, ok)
		}
	}
}

func TestReadScuro(t *testing.T) {
	s, h := onExamples(t)
	view := s.Overview()
	for part, problem := range map[string]string{"inventory": view.InventoryError, "machines": view.MachineError, "host": view.HostError,
		"projects": view.ProjectError, "upgrades": view.UpgradeError} {
		if problem != "" {
			t.Errorf("%s: %s", part, problem)
		}
	}
	if t.Failed() {
		return
	}
	if view.Version != "0.1.0-alpha.1" || len(view.Machines) != 4 || len(view.Doctor.Findings) != 3 || len(view.Projects.List[0].Members) != 3 || len(view.Inventory.Peers) != 2 {
		t.Errorf("%+v", view)
	}
	allSet(t, view.Machines)
	allSet(t, view.Inventory)
	allSet(t, view.Doctor)
	allSet(t, view.Upgrades)

	web := machineRef(t, view, "web")
	d := s.Details(web)
	if d.Error != nil {
		t.Fatal(d.Error)
	}
	allSet(t, d, "Details.Error")
	if port := s.CheckPort(web, 8080); !port.OK {
		t.Error(port)
	}
	boot := s.CheckBoot(web)
	if !boot.OK || len(boot.Parts) != 6 {
		t.Errorf("%+v", boot)
	}
	for _, part := range boot.Parts {
		if part.Value == "" || part.Value == "Unknown" {
			t.Errorf("%+v", part)
		}
	}
	if r := s.ReviewPolicy(view.Inventory.Policies[1].Ref); r.Error != "" || !r.Valid || r.Name == "" {
		t.Errorf("%+v", r)
	}
	if r := s.EditPolicy(web); r.Error != "" || !r.Live || !r.SavedDiffers || r.Name != "web" {
		t.Errorf("%+v", r)
	}
	c, _ := s.scope()
	for kind, want := range map[string]int{vaultKind: len(view.Inventory.Vaults), diskKind: len(view.Inventory.Disks), imageKind: len(view.Inventory.Images)} {
		if list, unread := c.stored(kind); unread != "" || len(list) != want || list[0].id == "" {
			t.Errorf("%s: %s %+v", kind, unread, list)
		}
	}
	if list, unread := c.forwards(); unread != "" || len(list) != 1 || list[0].Ref != view.Inventory.Forwards[0].Ref {
		t.Errorf("%s %+v", unread, list)
	}

	// Without a report, the machines come from their own list.
	h.instead["report"] = "report-unread"
	if view := s.Overview(); view.InventoryError == "" || view.MachineError != "" || len(view.Machines) != 4 {
		t.Errorf("%+v", view)
	}
	h.instead["ps"] = "ps-empty"
	if view := s.Overview(); view.MachineError != "" || len(view.Machines) != 0 {
		t.Errorf("%+v", view)
	}
	h.instead = map[string]string{"project-ls": "project-ls-empty", "upgrade-check": "upgrade-check-current"}
	if view := s.Overview(); view.ProjectError != "" || len(view.Projects.List) != 0 || view.UpgradeError != "" || view.Upgrades.Outdated != 0 {
		t.Errorf("%+v", view)
	}
	groups := view.Projects.List
	for list, status := range map[string]displayText{"project-ls-created": "Incomplete", "project-ls-review": "Fail", "project-ls-files": "Fail", "project-ls-broken": "Invalid"} {
		h.instead["project-ls"] = list
		view := s.Overview()
		if view.ProjectError != "" || view.Projects.List[0].Status != status {
			t.Fatalf("%s: %+v", list, view.Projects)
		}
		groups = append(groups, view.Projects.List...)
	}
	allSet(t, groups)
	h.instead = map[string]string{"forward-check": "forward-check-closed", "info": "info-missing", "policy-check": "policy-check-invalid"}
	s.Overview()
	if c := s.CheckPort(web, 8080); c.OK || c.Message == "" {
		t.Error(c)
	}
	if d := s.Details(web); d.Error == nil {
		t.Errorf("%+v", d)
	}
	if r := s.ReviewPolicy(view.Inventory.Policies[0].Ref); r.Error != "" || r.Valid || len(r.Problems) == 0 {
		t.Errorf("%+v", r)
	}
}

func machineRef(t *testing.T, view Overview, name string) string {
	t.Helper()
	for _, m := range view.Machines {
		if m.Name == name {
			return m.Ref
		}
	}
	t.Fatalf("%s is not listed", name)
	return ""
}

func TestChangeScuro(t *testing.T) {
	s, h := onExamples(t)
	view := s.Overview()
	web, db, disk := machineRef(t, view, "web"), machineRef(t, view, "db"), machineRef(t, view, "disk")
	is := func(what, status string, o Outcome) {
		t.Helper()
		if o.Status != status {
			t.Errorf("%s: %+v", what, o)
		}
	}
	is("start", done, s.Change(db, Start))
	is("stop", done, s.Change(web, Stop))
	is("restart", done, s.Change(web, Restart))
	is("pause", done, s.Change(web, Pause))
	is("resume", done, s.Change(disk, Resume))
	is("label", done, s.SetLabel(web, "Front end"))

	r := s.PreviewRemove(db)
	if r.Error != "" || r.Vault == 0 || r.Disk == 0 || len(r.Rules) == 0 {
		t.Errorf("%+v", r)
	}
	is("remove", done, s.Remove(r.Token))

	c := s.ComparePolicy(view.Inventory.Policies[1].Ref, web)
	if c.Error != "" || !c.Live || len(c.Now) == 0 || len(c.Next) == 0 {
		t.Errorf("%+v", c)
	}
	is("apply", done, s.ApplyPolicy(c.Token))
	if runtime.GOOS != "windows" { // the paths are those of a Linux host
		files := s.PickSources([]string{write(t, filepath.Join(t.TempDir(), "notes.txt"), "notes")})
		is("copy", done, s.Copy(CopyRequest{Ref: web, Pick: files.Ref, Path: "/tmp/"}))
		if saved := s.SavePolicy(web, "/home/user/web.json"); saved.Error != "" {
			t.Error(saved)
		}
	}

	p := preview(s, "File server")
	if p.Error != "" || p.Name != "file-server" || p.Kernel == "" || len(p.Shortfall) != 0 {
		t.Fatalf("%+v", p)
	}
	is("create", done, s.Create(p.Token, false))
	is("create and start", done, s.Create(preview(s, "File server").Token, true))

	h.instead = map[string]string{"start-dry-run": "start-dry-run-short", "create-dry-run": "create-dry-run-short", "rm-dry-run": "rm-dry-run-refused"}
	if o := s.Change(db, Start); o.Status != rejected || !strings.Contains(o.Message, "512 MiB of free memory") {
		t.Errorf("%+v", o)
	}
	if p := preview(s, "File server"); p.Error != "" || len(p.Shortfall) != 1 {
		t.Errorf("%+v", p)
	}
	h.instead = map[string]string{"create-start": "create-start-failed", "policy-apply-dry-run": "policy-apply-stop-first"}
	if o := s.Create(preview(s, "File server").Token, true); o.Status == done || !strings.Contains(o.Message, "The image debian is not valid") {
		t.Errorf("%+v", o)
	}
	if c := s.ComparePolicy(view.Inventory.Policies[1].Ref, web); !strings.Contains(c.Error, "running VM cannot change") {
		t.Errorf("%+v", c)
	}
}

func TestChangeScuroProjects(t *testing.T) {
	s, h := onExamples(t)
	view := s.Overview()
	site := view.Projects.List[0].Ref
	for _, q := range []ProjectRequest{
		{Action: joinProject, Machine: machineRef(t, view, "web")},
		{Action: connectRoute, From: "web", To: "db", Port: 5432},
		{Action: acceptPolicies},
		{Action: leaveProject, Member: "api"},
		{Action: deleteProject},
	} {
		q.Ref = site
		r := s.PreviewProject(q)
		if r.Error != "" || r.Token == "" {
			t.Errorf("%s: %+v", q.Action, r)
			continue
		}
		if o := s.ApplyProject(r.Token); o.Status != done {
			t.Errorf("%s: %+v", q.Action, o)
		}
	}
	if o := s.CreateProject("site"); o.Status != done {
		t.Errorf("%+v", o)
	}
	if o := s.RenameProject(site, "moved"); o.Status != done {
		t.Errorf("%+v", o)
	}
	h.instead = map[string]string{"project-create": "project-create-taken", "project-add": "project-add-changed"}
	if o := s.CreateProject("site"); o.Status != rejected {
		t.Errorf("%+v", o)
	}
	r := s.PreviewProject(ProjectRequest{Ref: site, Action: joinProject, Machine: machineRef(t, view, "web")})
	if o := s.ApplyProject(r.Token); o.Status != rejected {
		t.Errorf("%+v", o)
	}
}
