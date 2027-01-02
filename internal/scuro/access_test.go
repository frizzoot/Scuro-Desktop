package scuro

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

const webPolicy = `{"version":1,"name":"web","image":{"min_tier":"native","rollback_protection":"required"},
"resources":{"vcpus":2,"memory_mib":1024,"vault_seal":"off_insecure"},"gpu":{"mode":"vfio","card":"auto","driver":"nvidia"},
"network":{"egress":[{"host":"*","ports":[80,443],"protocol":"tcp","access":"read_only"},{"cidr":"10.0.0.0/8","ports":[22],"access":"full","internal":true}],
"routes":[{"to":"db","port":5432}],"remote":[{"peer":"lab","vm":"api","port":80}],"host_services":[{"port":8080}],
"listen":[{"port":22,"from":["host","dev"]}],"local_ports":[{"local":9000,"to":"host","port":8080}],"host_exec":true,
"byte_budget":{"upload_mib":10,"period":"day"},"secrets":[{"name":"hidden-key","env":"KEY","hosts":["api.example.com"],"header":"Authorization"}],
"future":{"a":1}},"volumes":[{"name":"models","mount":"/models","mode":"rw"}]}`

func stopped(name string) fakeVM {
	return fakeVM{Name: name, Label: "Development", State: "stopped", LastInstance: "boot", Definition: "def"}
}

func policyRef(t *testing.T, s *Session) string {
	t.Helper()
	inv := s.Overview().Inventory
	if inv == nil || len(inv.Policies) != 1 {
		t.Fatalf("%+v", inv)
	}
	return inv.Policies[0].Ref
}

func TestReviewPolicy(t *testing.T) {
	s, h := local(t, dev("boot"))
	path := "/home/dev/my policies/web.json"
	h.files = map[string]string{path: webPolicy}
	d := s.ReviewPolicy(policyRef(t, s))
	b, _ := json.Marshal(d)
	if d.Error != "" || !d.Valid || d.Ref == "" || d.Name != "web" || string(d.File) != path || strings.Contains(string(b), "hidden") {
		t.Fatalf("%s", b)
	}
	for _, c := range []struct {
		got  []displayText
		want string
	}{
		{d.Egress, "Any public site port 80, 443 (read-only)|10.0.0.0/8 port 22 (private network)"},
		{d.Routes, "db port 5432|api on lab port 80|This host port 8080"},
		{d.Listen, "Port 22 from this host, dev"},
		{d.Local, "Port 9000 leads to this host port 8080"},
		{d.Credentials, "Sent only to api.example.com"},
		{d.Limits, "Data: 10 MiB up, no limit down per day"},
		{d.Required, "Rollback protection"},
		{d.Off, "Vault seal"},
		{d.Volumes, "models at /models (read-only)"},
		// Desktop must say which fields it cannot explain.
		{d.Unlisted, "network.future|volumes.mode"},
	} {
		if !slices.Equal(c.got, texts(c.want)) {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
	if d.GPU != "Card auto, driver nvidia" || !d.HostExec {
		t.Errorf("%q %v", d.GPU, d.HostExec)
	}

	h.set(func() { h.files[path] = "" })
	d = s.ReviewPolicy(policyRef(t, s))
	if d.Error != "" || d.Valid || d.Ref != "" || !slices.Equal(d.Problems, texts("name: is required|gpu.mode:   bad")) {
		t.Fatalf("%+v", d)
	}
	h.before = func(args []string) *result {
		if args[0] == "policy" {
			r := reply(object{"schema_version": 1, "files": []object{{"file": "/other", "valid": true}}})
			return &r
		}
		return nil
	}
	if d := s.ReviewPolicy(policyRef(t, s)); d.Error == "" || d.Valid {
		t.Fatal("accepted the result of another file")
	}
	for _, bad := range []string{"", "other", path} {
		if d := s.ReviewPolicy(bad); d.Error == "" {
			t.Fatalf("%q named a file", bad)
		}
	}
}

func texts(s string) (out []displayText) {
	for _, v := range strings.Split(s, "|") {
		out = append(out, displayText(v))
	}
	return out
}

func TestUnusablePolicyPath(t *testing.T) {
	s, h := local(t)
	for _, path := range []string{"policies/web.json", `/a\b.json`, "/a\"b.json", "/a\nb.json"} {
		h.files = map[string]string{path: webPolicy}
		if r := policyRef(t, s); r != "" {
			t.Errorf("%q has reference %q", path, r)
		}
		if d := s.CheckFile(path); d.Error == "" {
			t.Errorf("checked %q", path)
		}
	}
}

// The end of a name must not get lost on its way through wslpath.
func TestPathThroughWSL(t *testing.T) {
	s, _ := windowsSession(t)
	s.Overview()
	c, _ := s.scope()
	out := ""
	s.exec = func(context.Context, time.Duration, []string) result { return result{stdout: []byte(out)} }
	for text, want := range map[string]bool{"/mnt/c/a\n": true, "/mnt/c/a": true, "/mnt/c/a\n\n": false, "/mnt/c/a\r\n": false, "c/a\n": false} {
		out = text
		if _, ok := c.hostPath(`C:\a`); ok != want {
			t.Errorf("%q: %v", text, ok)
		}
	}
	out = "/mnt/c/a\n"
	if _, ok := c.hostPath("-w"); ok {
		t.Error("an option reached wslpath")
	}
}

func TestCheckWindowsFile(t *testing.T) {
	s, w := windowsSession(t)
	h := w.hosts["Ubuntu"]
	h.files = map[string]string{"/mnt/c/Users/Dev User/web.json": webPolicy}
	r := ref(t, s, "dev")
	d := s.CheckFile(`C:\Users\Dev User\web.json`)
	if d.Error != "" || !d.Valid || len(w.bad) != 0 {
		t.Fatalf("%+v %q", d, w.bad)
	}
	s.Overview() // a refresh keeps the file
	if c := s.ComparePolicy(d.Ref, r); c.Error != "" {
		t.Fatal(c.Error)
	}
	if d := s.CheckFile(`\\server\share\web.json`); d.Error == "" || d.Ref != "" {
		t.Fatalf("%+v", d)
	}
	s.Select(kindWSL, "Test Space é")
	if c := s.ComparePolicy(d.Ref, ref(t, s, "dev")); c.Error == "" {
		t.Fatal("a file survived the change of host")
	}
}

func TestComparePolicy(t *testing.T) {
	s, h := local(t, dev("boot"), stopped("web"))
	h.files = map[string]string{"/p/it's web.json": webPolicy}
	file := policyRef(t, s)
	c := s.ComparePolicy(file, ref(t, s, "dev"))
	now := []Edit{{"added", "egress to example.com:443"}, {"removed", "route to db:5432"}, {"changed", "host commands and file copy on"}}
	if c.Error != "" || !c.Live || !slices.Equal(c.Now, now) || !slices.Equal(c.Next, []Edit{{"added", "route to api:80"}}) || c.Unclear {
		t.Fatalf("%+v", c)
	}
	c = s.ComparePolicy(file, ref(t, s, "web"))
	if c.Error != "" || c.Live || len(c.Now) != 0 || !slices.Equal(c.Next, now) {
		t.Fatalf("%+v", c)
	}
	for _, call := range h.calls {
		if call[0] == "policy" && call[1] == "apply" && !slices.Contains(call, "-dry-run") {
			t.Fatal("a comparison applied the policy", call)
		}
	}

	var opened []string
	s.open = func(argv []string) error { opened = argv; return nil }
	if l := s.OpenApply(file, ref(t, s, "dev")); l.Error != "" || !slices.Equal(opened, []string{"scuro", "policy", "apply", "@dev", "/p/it's web.json"}) {
		t.Fatalf("%+v %q", l, opened)
	}
	old := ref(t, s, "dev")
	h.set(func() { h.vms[0] = dev("next") })
	if l := s.OpenApply(file, old); l.Error == "" || s.ComparePolicy(file, old).Error == "" {
		t.Fatal("a replaced machine was accepted")
	}
	s.open = func([]string) error { return context.Canceled }
	if l := s.OpenApply(file, ref(t, s, "dev")); l.Command != `scuro policy apply @dev '/p/it'\''s web.json'` {
		t.Fatalf("%+v", l)
	}
	h.before = func(args []string) *result {
		if args[0] == "policy" {
			r := fail("resources changed. Stop and start dev")
			return &r
		}
		return nil
	}
	if c := s.ComparePolicy(file, ref(t, s, "dev")); c.Error != "resources changed. Stop and start dev" {
		t.Fatalf("%+v", c)
	}
}

func TestRemove(t *testing.T) {
	s, h := local(t, stopped("dev"), dev("boot"))
	h.vms[1].Name = "web"
	h.vault = 6144
	if r := s.PreviewRemove(ref(t, s, "web")); r.Error == "" {
		t.Fatal("reviewed the removal of a running machine")
	}
	r := s.PreviewRemove(ref(t, s, "dev"))
	if r.Error != "" || r.Vault != 6144 || r.Disk != 0 || !slices.Equal(r.Projects, texts("work")) || len(r.Rules) != 1 {
		t.Fatalf("%+v", r)
	}
	if out := s.Remove("other"); out.Status != rejected || h.count("rm") != 0 {
		t.Fatalf("%+v", out)
	}
	// What stays changed after the review.
	h.vault = 0
	out := s.Remove(r.Token)
	if out.Status != changed || out.Removal == nil || out.Removal.Vault != 0 || h.count("rm") != 0 {
		t.Fatalf("%+v", out)
	}
	if again := s.Remove(r.Token); again.Status != rejected {
		t.Fatalf("an old review was accepted: %+v", again)
	}
	out = s.Remove(out.Removal.Token)
	if out.Status != done || out.Message != "Development was removed." || len(h.vms) != 1 || s.Pending() != "" {
		t.Fatalf("%+v", out)
	}
	if last := strings.Join(h.calls[len(h.calls)-1], " "); last != "rm -y -json -definition def @dev" {
		t.Fatal(last)
	}
}

func TestRemoveNeverReachesAReplacement(t *testing.T) {
	s, h := local(t, stopped("dev"))
	r := s.PreviewRemove(ref(t, s, "dev"))
	other := stopped("dev")
	other.Definition = "other"
	h.set(func() { h.vms[0] = other })
	if out := s.Remove(r.Token); out.Status != rejected || h.count("rm") != 0 {
		t.Fatalf("%+v", out)
	}
	// It is replaced after the last check. The ID in the command stops it.
	h.set(func() { h.vms[0] = stopped("dev") })
	r = s.PreviewRemove(ref(t, s, "dev"))
	h.before = func(args []string) *result {
		if args[0] == "rm" && !slices.Contains(args, "-dry-run") {
			h.set(func() { h.vms[0] = other })
		}
		return nil
	}
	if out := s.Remove(r.Token); out.Status != rejected || len(h.vms) != 1 || h.count("rm") != 1 {
		t.Fatalf("%+v", out)
	}
	if out := s.Remove(r.Token); out.Status != rejected || h.count("rm") != 1 {
		t.Fatalf("one review was used twice: %+v", out)
	}
}

func TestRemoveRecovery(t *testing.T) {
	removed := reply(object{"schema_version": 1, "action": "rm", "name": "dev"})
	removed.stderr = "Warning: The check of project work fails\n    Note: More\n"
	for _, c := range []struct {
		name   string
		answer result
		gone   bool
		list   bool
		want   string
	}{
		{"project problem", removed, true, true, done},
		{"refused", fail("dev is running"), false, true, rejected},
		{"lost reply, removed", result{problem: "Lost"}, true, true, unknown},
		{"lost reply, listed", result{problem: "Lost"}, false, true, unknown},
		{"daemon lost", fail("Cannot reach the daemon"), true, false, unknown},
		{"malformed success", result{stdout: []byte("{")}, false, true, unknown},
		{"not launched", result{problem: missing, unstarted: true}, false, true, rejected},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, h := local(t, stopped("dev"))
			r := s.PreviewRemove(ref(t, s, "dev"))
			sent := false
			h.before = func(args []string) *result {
				switch {
				case args[0] == "rm" && !slices.Contains(args, "-dry-run"):
					sent = true
					if c.gone {
						h.set(func() { h.vms = nil })
					}
					return &c.answer
				case args[0] == "ps" && sent && !c.list:
					r := fail("Daemon unavailable")
					return &r
				}
				return nil
			}
			out := s.Remove(r.Token)
			if out.Status != c.want || h.count("rm") != 1 || s.Pending() != "" {
				t.Fatalf("%+v", out)
			}
			if c.want == done && !strings.Contains(out.Message, "project work fails") {
				t.Fatal(out.Message)
			}
		})
	}
}

func TestRemovalReview(t *testing.T) {
	good := object{"schema_version": 1, "action": "rm", "name": "dev", "dry_run": true, "verdict": "eligible", "definition": "def",
		"projects": []string{}, "issues": []string{}, "rules_that_stay": []string{}, "unknown": []string{"vaults"}}
	for _, c := range []struct {
		field string
		value any
		exit  int
		ok    bool
	}{
		{"schema_version", 1, 0, true}, {"schema_version", 2, 0, false}, {"name", "web", 0, false}, {"dry_run", false, 0, false},
		{"definition", "other", 0, false}, {"unknown", nil, 0, false}, {"verdict", "refused", 0, false}, {"verdict", "eligible", 1, false},
		{"verdict", "refused", 1, false}, {"verdict", "unknown", 1, false},
	} {
		s, h := local(t, stopped("dev"))
		r := ref(t, s, "dev")
		doc := object{}
		for k, v := range good {
			doc[k] = v
		}
		doc[c.field] = c.value
		h.before = func(args []string) *result {
			if args[0] == "rm" {
				r := reply(doc)
				r.exit = c.exit
				return &r
			}
			return nil
		}
		if got := s.PreviewRemove(r); (got.Error == "") != c.ok || (c.ok && got.Unknown[0] != "vaults") {
			t.Errorf("%s=%v exit %d: %+v", c.field, c.value, c.exit, got)
		}
	}
}
