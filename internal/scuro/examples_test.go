package scuro

import (
	"context"
	"encoding/json"
	"fmt"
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
	case "vault", "disk", "image", "forward", "peer", "project", "net":
		name += "-" + args[1]
	case "policy":
		name += "-" + args[1]
		if args[1] == "show" {
			name += map[bool]string{true: "-vm", false: "-gpu"}[strings.HasPrefix(last, "@")]
		}
	case "control":
		name += "-" + args[1]
		if args[1] != "status" {
			name += "-" + args[2]
		}
		if strings.HasPrefix(last, "@") {
			name += "-vm"
		}
	case "build":
		if slices.Contains(args, "-list") {
			return "build-list"
		}
		if slices.Contains(args, "-y") {
			return "build-preview-yes"
		}
		return "build-preview"
	case "limits":
		return "limits-show"
	case "upgrade", "exec":
		name += "-check"
		if slices.Contains(args, "-image") {
			name += "-image"
		}
	case "create":
		if slices.Contains(args, "-start") && !slices.Contains(args, "-dry-run") {
			name += "-start"
		}
	}
	if slices.Contains(args, "-allow-read") {
		name = "policy-allow-read"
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
	s.target = &Target{Kind: kindHere, User: "user", UID: 1000}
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
	if problems := differ(e.Command[1:], args); len(problems) > 0 {
		t.Errorf("scuro %s differs from the example %s:\n%s", strings.Join(args, " "), name, strings.Join(problems, "\n"))
	}
	return r
}

// A request is one command line of scuro, without the order of its options.
type request struct {
	options  map[string]string
	operands []string
}

// withValue lists the options that take a value. Those with true say which
// machine or review the request is for, so the value counts too.
var withValue = map[string]bool{"-instance": true, "-definition": true, "-base": true, "-allow-read": true, "-image": true, "-hostname": true, "-name": true, "-transport": false, "-from": false, "-wait": false}

// optional are the options that Desktop leaves out for some machines.
var optional = map[string][]string{"start": {"-definition"}, "create": {"-from", "-image", "-hostname"}}

func readRequest(args []string) request {
	r := request{options: map[string]string{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			r.operands = append(r.operands, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") {
			r.operands = append(r.operands, a)
			continue
		}
		counts, value := withValue[a], ""
		if _, takes := withValue[a]; takes {
			if i++; i < len(args) && counts {
				value = args[i]
			}
		}
		r.options[a] = value
	}
	return r
}

// differ says how a request of Desktop is not the one that Scuro answered in
// the example: an option or its value that is missing, new or wrong, another
// number of operands, or another machine. Paths and labels can differ, and so
// can the order of the options.
func differ(example, args []string) (problems []string) {
	want, got := readRequest(example), readRequest(args)
	for name, value := range want.options {
		if is, ok := got.options[name]; !ok {
			if !slices.Contains(optional[example[0]], name) {
				problems = append(problems, "missing "+name)
			}
		} else if is != value {
			problems = append(problems, name+" is "+is+", want "+value)
		}
	}
	for name := range got.options {
		if _, ok := want.options[name]; !ok {
			problems = append(problems, "new "+name)
		}
	}
	if len(got.operands) != len(want.operands) {
		problems = append(problems, fmt.Sprintf("%d operands, want %d", len(got.operands), len(want.operands)))
	} else {
		for i, a := range got.operands {
			b := want.operands[i]
			if example[0] == "cp" { // a name that contains the path needs no "@"
				a, b = strings.TrimPrefix(a, "@"), strings.TrimPrefix(b, "@")
			}
			if a != b && (strings.HasPrefix(a, "@") || strings.HasPrefix(b, "@")) {
				problems = append(problems, a+", want "+b)
			}
		}
	}
	slices.Sort(problems)
	return problems
}

func TestDiffer(t *testing.T) {
	stop := []string{"stop", "-json", "-instance", "RUN1", "@web"}
	start := []string{"start", "-json", "-instance", "RUN1", "-definition", "WEB", "@web"}
	label := []string{"rename", "-json", "-definition", "WEB", "--", "@web", "Front end"}
	for args, c := range map[string]struct {
		example []string
		want    string
	}{
		"stop -instance RUN1 -json @web":                  {stop, ""},
		"stop -json @web":                                 {stop, "missing -instance"},
		"stop -json -instance RUN2 @web":                  {stop, "-instance is RUN2, want RUN1"},
		"stop -json -instance RUN1 -force @web":           {stop, "new -force"},
		"stop -json -instance RUN1 @db":                   {stop, "@db, want @web"},
		"stop -json -instance RUN1 web":                   {stop, "web, want @web"},
		"stop -json -instance RUN1":                       {stop, "1 operands, want 2"},
		"stop -json @web -instance":                       {stop, "-instance is , want RUN1"},
		"start -json -instance RUN1 @web":                 {start, ""},
		"start -json -instance RUN1 -definition DB @web":  {start, "-definition is DB, want WEB"},
		"start -json -definition WEB @web":                {start, "missing -instance"},
		"rename -json -definition WEB -- @web -instance":  {label, ""},
		"rename -json -definition DB -- @web Label":       {label, "-definition is DB, want WEB"},
		"rename -json -- @web -definition":                {label, "missing -definition"},
		"rename -json -definition WEB -- @web Label More": {label, "4 operands, want 3"},
	} {
		if got := strings.Join(differ(c.example, strings.Fields(args)), "; "); got != c.want {
			t.Errorf("%s: %q, want %q", args, got, c.want)
		}
	}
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
	if l := view.Inventory.Limits; l == nil || *l != (Limits{VCPULimit: 12, MemoryMiBLimit: 16384, VCPUsAllocated: 6, MemoryMiBAllocated: 6144}) {
		t.Errorf("limits: %+v", l)
	}
	if view.Version != "v0.1.0-alpha.1" || !view.CanBuild || len(view.Machines) != 4 || len(view.Doctor.Findings) != 3 || len(view.Projects.List[0].Members) != 3 || len(view.Inventory.Peers) != 2 {
		t.Errorf("%+v", view)
	}
	recipes := s.BuildRecipes()
	if recipes.Error != "" || !recipes.CanBuild || !recipes.CanTrust || len(recipes.Recipes) != 1 || recipes.Recipes[0].Name != "workbench" {
		t.Errorf("build recipes: %+v", recipes)
	}
	buildPrev := s.PreviewBuild(BuildRequest{Recipe: "workbench"})
	if buildPrev.Error != "" || buildPrev.Name != "workbench" || buildPrev.Backend != "builder" || !buildPrev.BackendAvailable ||
		!buildPrev.CanBuild || buildPrev.CanRun || buildPrev.KeyStatus == nil || buildPrev.KeyStatus.State != "missing" || !buildPrev.KeyStatus.CanOpen ||
		buildPrev.BuilderVM == nil || buildPrev.BuilderVM.VCPUs != 2 || len(buildPrev.Shortfall) != 0 ||
		buildPrev.BuilderSource != "https://snapshot.debian.org/archive/debian/20261227T000000Z/" ||
		buildPrev.BuilderSecurity != "https://snapshot.debian.org/archive/debian-security/20261227T000000Z/" ||
		buildPrev.Policy.Action != "write" || buildPrev.Policy.Rules == nil || !buildPrev.Policy.Rules.HostExec {
		t.Errorf("build preview: %+v", buildPrev)
	}
	rebuild := s.PreviewRebuild("workbench", false)
	if b := rebuild.Image.Rebuild; rebuild.Error != "" || !rebuild.CanRun || b.State != needsReview || b.Changes.Builder.VCPUs != 2 || len(b.UsedBy) != 1 {
		t.Errorf("rebuild: %+v", rebuild)
	}
	// Verify direct limits-show.json parsing through PreviewBuild with empty and stale cached limits.
	s.mu.Lock()
	s.limits = nil
	s.mu.Unlock()
	if prev := s.PreviewBuild(BuildRequest{Recipe: "workbench"}); prev.Error != "" || len(prev.Shortfall) != 0 ||
		slices.ContainsFunc(prev.Warnings, func(w displayText) bool { return strings.Contains(strings.ToLower(string(w)), "limits") }) {
		t.Errorf("build preview with empty limits cache: %+v", prev)
	}
	s.mu.Lock()
	s.limits = &Limits{VCPULimit: 1, MemoryMiBLimit: 512, VCPUsAllocated: 1, MemoryMiBAllocated: 512}
	s.mu.Unlock()
	if prev := s.PreviewBuild(BuildRequest{Recipe: "workbench"}); prev.Error != "" || len(prev.Shortfall) != 0 {
		t.Errorf("build preview must refresh limits instead of using stale cache: %+v", prev)
	}
	// Exercise both vault-backup fixtures through the result parser.
	_, vbOK := readExample(t, "vault-backup")
	if res := backupResult(vbOK, storage{name: "db", id: "DBVAULTAAAAAAAAAAAAAAAAAAA"}, "/home/user/db.scuro-vault", true, false); res.Status != "done" {
		t.Errorf("vault-backup fixture: %+v", res)
	}
	_, vbPartial := readExample(t, "vault-backup-no-image")
	if res := backupResult(vbPartial, storage{name: "db", id: "DBVAULTAAAAAAAAAAAAAAAAAAA"}, "/home/user/db-2.scuro-vault", true, false); res.Status != "partial" {
		t.Errorf("vault-backup-no-image fixture: %+v", res)
	}
	allSet(t, view.Machines)
	allSet(t, view.Inventory, "Image.Ends") // only the image base
	allSet(t, view.Doctor)
	allSet(t, view.Upgrades)
	if c := view.Controls; c == nil || c.Blocked || c.Fixed || len(c.List) != 3 {
		t.Errorf("%+v %s", c, view.ControlError)
	}

	web := machineRef(t, view, "web")
	d := s.Details(web)
	if d.Error != nil {
		t.Fatal(d.Error)
	}
	allSet(t, d, "Details.Error")
	a := s.NetworkActivity(web)
	if a.Error != nil || a.Missing != "" || len(a.Rows) != 3 || len(a.Events) != 3 {
		t.Fatalf("%+v", a)
	}
	allSet(t, a, "NetworkActivity.Error", "NetworkActivity.Missing", "NetworkActivityRow.Request", "NetworkActivityRow.Full", "NetworkActivityRow.Block")
	h.instead["net-activity"] = "net-activity-old-service"
	if a := s.NetworkActivity(web); a.Error != nil || a.Missing == "" {
		t.Errorf("%+v", a)
	}
	delete(h.instead, "net-activity")
	var opened []string
	s.open = func(argv []string) error { opened = argv; return nil }
	if l := s.OpenShell(web); l.Error != "" || l.Rebuild != "" || !slices.Contains(opened, "-tty") {
		t.Errorf("%+v %q", l, opened)
	}
	h.instead["exec-check"] = "exec-check-unsupported"
	// The image has the agent of this Scuro, and web has a sealed vault.
	if l := s.OpenShell(web); l.Rebuild != "" || l.Restart || !strings.Contains(l.Error, "the encrypted vault of Web server opens only with the old one") {
		t.Errorf("%+v", l)
	}
	if !s.Waking([]string{machineRef(t, view, "model")}) || s.Waking([]string{web}) {
		t.Error("starting machines")
	}
	delete(h.instead, "exec-check")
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
	for action := range controlActions {
		is(action, done, s.Control(action))
	}
	h.instead["control-vms-resume"] = "control-vms-resume-partial"
	is("resume all", partial, s.Control("resume"))
	delete(h.instead, "control-vms-resume")
	is("block one", done, s.BlockNetwork(web, true))
	is("restore one", done, s.BlockNetwork(web, false))
	h.instead["control-network-restore-vm"] = "control-network-restore-vm-refused"
	if o := s.BlockNetwork(web, false); o.Status != rejected || !strings.Contains(o.Message, "Only root can restore it") {
		t.Errorf("%+v", o)
	}

	copied := s.PreviewClone(db, "Database copy")
	if copied.Error != "" || copied.Name != "database-copy" || copied.Keys != 1 || !copied.RulesDiffer {
		t.Errorf("%+v", copied)
	}
	is("clone", done, s.Clone(copied.Token))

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
	c = s.ReviewRule(s.NetworkActivity(web).Rows[0].Site, "read")
	if c.Error != "" || c.Rule != "files.example.org:443" || !c.LiveOnly || c.Unclear || len(c.Now) != 1 || len(c.Next) != 0 {
		t.Errorf("%+v", c)
	}
	is("allow read", done, s.ApplyPolicy(c.Token))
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
