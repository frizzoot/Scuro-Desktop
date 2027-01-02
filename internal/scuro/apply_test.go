package scuro

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestApplyPolicyFile(t *testing.T) {
	s, h := local(t, dev("boot"), stopped("web"))
	path := "/p/web.json"
	h.files, h.policy = map[string]string{path: webPolicy}, "{}"
	file := policyRef(t, s)
	c := s.ComparePolicy(file, ref(t, s, "dev"))
	if c.Error != "" || c.Token == "" {
		t.Fatalf("%+v", c)
	}
	if out := s.ApplyPolicy(""); out.Status != rejected || h.policy != "{}" {
		t.Fatalf("%+v", out)
	}
	// Another client changes the policy after the review.
	h.set(func() { h.policy = `{"other":1}` })
	out := s.ApplyPolicy(c.Token)
	if out.Status != changed || out.Comparison == nil || out.Comparison.Token == c.Token || h.policy != `{"other":1}` {
		t.Fatalf("%+v", out)
	}
	if again := s.ApplyPolicy(c.Token); again.Status != rejected {
		t.Fatalf("an old review was accepted: %+v", again)
	}
	out = s.ApplyPolicy(out.Comparison.Token)
	if out.Status != done || h.policy != webPolicy || !strings.Contains(out.Message, "2 open connections") || s.Pending() != "" {
		t.Fatalf("%+v", out)
	}
	last := h.calls[len(h.calls)-1]
	if len(last) != 8 || !slices.Equal(last[:5], []string{"policy", "apply", "-y", "-json", "-base"}) || !slices.Equal(last[6:], []string{"@dev", path}) {
		t.Fatalf("%q", last)
	}
	if c := s.ComparePolicy(file, ref(t, s, "dev")); c.Token != "" || len(c.Now) != 0 {
		t.Fatalf("nothing is left to apply: %+v", c)
	}
	h.set(func() { h.files[path] += " " })
	c = s.ComparePolicy(file, ref(t, s, "web"))
	if out := s.ApplyPolicy(c.Token); out.Status != done || !strings.Contains(out.Message, "next start") {
		t.Fatalf("%+v", out)
	}
	// Without a base from Scuro, the terminal keeps the question.
	h.set(func() { h.old, h.policy = true, "{}" })
	if c := s.ComparePolicy(file, ref(t, s, "dev")); c.Error != "" || c.Token != "" || len(c.Now) == 0 {
		t.Fatalf("%+v", c)
	}
}

// A machine that changes between the last check and the command.
func TestApplyIsBoundToTheReview(t *testing.T) {
	for _, change := range []func(*fakeHost){
		func(h *fakeHost) { h.policy = `{"other":1}` },
		func(h *fakeHost) { h.files["/p/web.json"] += " " },
	} {
		s, h := local(t, dev("boot"))
		h.files, h.policy = map[string]string{"/p/web.json": webPolicy}, "{}"
		c := s.ComparePolicy(policyRef(t, s), ref(t, s, "dev"))
		h.before = func(args []string) *result {
			if slices.Contains(args, "-base") {
				h.set(func() { change(h) })
			}
			return nil
		}
		out := s.ApplyPolicy(c.Token)
		if out.Status == done || h.policy == webPolicy || !strings.Contains(out.Message, "changed after the review") {
			t.Fatalf("%+v", out)
		}
	}
	s, h := local(t, dev("boot"))
	h.files = map[string]string{"/p/web.json": webPolicy}
	c := s.ComparePolicy(policyRef(t, s), ref(t, s, "dev"))
	h.set(func() { h.vms[0] = dev("next") })
	if out := s.ApplyPolicy(c.Token); out.Status != rejected || h.policy != "" {
		t.Fatalf("a new boot was accepted: %+v", out)
	}
}

func TestApplyRecovery(t *testing.T) {
	answer := func(live, unsaved bool, name string) result {
		r := reply(object{"schema_version": 1, "name": name, "live": live, "dry_run": false, "changes": []string{"+ a"}, "closed": 1, "save_failed": unsaved})
		if unsaved {
			r.exit, r.stderr = 1, "Warning: The rules are live but could not be saved\n"
		}
		return r
	}
	for _, c := range []struct {
		name    string
		answer  result
		applied bool
		list    bool
		want    string
		says    string
	}{
		{"applied", answer(true, false, "dev"), true, true, done, "One open connection was closed"},
		{"not saved", answer(true, true, "dev"), true, true, partial, "could not save them"},
		{"refused", fail("Not allowed"), false, true, rejected, "Nothing was applied. Not allowed"},
		{"refused, list unavailable", fail("Not allowed"), false, false, unknown, "not confirmed"},
		{"lost reply", result{problem: "Lost"}, false, true, unknown, "not confirmed"},
		{"lost reply, applied", result{problem: "Lost"}, true, true, unknown, "has this policy now"},
		{"error after the change", fail("No result"), true, true, unknown, "has this policy now"},
		{"another machine", answer(true, false, "web"), false, true, unknown, "not confirmed"},
		{"another state", answer(false, false, "dev"), true, true, unknown, "has this policy now"},
		{"malformed success", result{stdout: []byte("{")}, false, true, unknown, "not confirmed"},
		{"not launched", result{problem: missing, unstarted: true}, false, true, rejected, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, h := local(t, dev("boot"))
			h.files, h.policy = map[string]string{"/p/web.json": webPolicy}, "{}"
			token := s.ComparePolicy(policyRef(t, s), ref(t, s, "dev")).Token
			sent := 0
			h.before = func(args []string) *result {
				switch {
				case slices.Contains(args, "-base"):
					sent++
					if c.applied {
						h.set(func() { h.policy = webPolicy })
					}
					return &c.answer
				case args[0] == "ps" && sent > 0 && !c.list:
					r := fail("Daemon unavailable")
					return &r
				}
				return nil
			}
			out := s.ApplyPolicy(token)
			if again := s.ApplyPolicy(token); again.Status != rejected {
				t.Fatalf("%+v", again)
			}
			if out.Status != c.want || !strings.Contains(out.Message, c.says) || sent != 1 || s.Pending() != "" {
				t.Fatalf("%+v after %d requests", out, sent)
			}
		})
	}
}

const devPolicy = `{"version":1,"name":"dev","image":{"min_tier":"native"},"resources":{"vcpus":2,"memory_mib":1024,"new_limit":12345678901234567890},
"network":{"egress":[{"host":"a.example.com","ports":[443],"access":"full","note":"<kept>"},{"host":"b.example.com","ports":[443],"access":"full"}],
"routes":[{"to":"db","port":5432}],"remote":[{"peer":"lab","vm":"api","port":80}],"host_services":[{"port":8080},{"port":9090}],
"listen":[{"port":22,"from":["host"]}],"secrets":[{"name":"hidden-key","env":"KEY","hosts":["a.example.com"],"header":"Authorization"}],
"future":{"a":[1.50]}},"boot":{"tpm":"required"}}`

// same are the edits that change nothing.
func same(d Draft) PolicyEdits {
	return PolicyEdits{CPUs: d.CPUs, Memory: d.Memory, HostExec: d.HostExec}
}

func noFiles(t *testing.T, s *Session) {
	t.Helper()
	if left, _ := os.ReadDir(s.temp); len(left) != 0 {
		t.Fatalf("a policy was left behind: %v", left)
	}
}

func TestEditPolicy(t *testing.T) {
	s, w := windowsSession(t)
	h := w.hosts["Ubuntu"]
	h.vms, h.policy = []fakeVM{stopped("dev")}, devPolicy
	d := s.EditPolicy(ref(t, s, "dev"))
	b, _ := json.Marshal(d)
	if d.Error != "" || d.ReadOnly != "" || d.Live || len(d.Routes) != 4 || len(d.Unlisted) != 3 || strings.Contains(string(b), "hidden") {
		t.Fatalf("%s", b)
	}
	if c := s.ReviewEdit(d.Token, same(d)); c.Error != "This edit changes nothing." {
		t.Fatalf("%+v", c)
	}
	e := same(d)
	e.CPUs, e.HostExec = 4, true
	e.RemoveInternet, e.RemoveRoutes, e.RemoveListen = []int{1}, []int{0, 2}, []int{0}
	e.AddInternet = []NewInternet{{" C.example.com", "80, 443", true}, {"192.168.1.5", "22", false}, {"8.8.8.0/24", "53", false}}
	e.AddRoutes = []NewRoute{{"Web", 80}}
	e.AddListen = []NewListen{{8080, "host, web"}}
	c := s.ReviewEdit(d.Token, e)
	if c.Error != "" || c.Token == "" || h.policy != devPolicy {
		t.Fatalf("%+v", c)
	}
	noFiles(t, s)
	if out := s.ApplyPolicy(c.Token); out.Status != done {
		t.Fatalf("%+v", out)
	}
	noFiles(t, s)
	want := strings.NewReplacer(`"vcpus":2`, `"vcpus":4`,
		`{"host":"b.example.com","ports":[443],"access":"full"}`, `{"host":"c.example.com","ports":[80,443],"access":"read_only"},
		{"cidr":"192.168.1.5/32","ports":[22],"access":"full","internal":true},{"cidr":"8.8.8.0/24","ports":[53],"access":"full"}`,
		`{"to":"db","port":5432}`, `{"to":"web","port":80}`, `{"port":8080},`, ``,
		`{"port":22,"from":["host"]}`, `{"port":8080,"from":["host","web"]}`, `"future"`, `"host_exec":true,"future"`).Replace(devPolicy)
	if !reflect.DeepEqual(decoded(t, h.policy), decoded(t, want)) {
		t.Fatalf("got  %s\nwant %s", h.policy, want)
	}
	for _, digits := range []string{"12345678901234567890", "1.50"} {
		if !strings.Contains(h.policy, digits) {
			t.Fatalf("%s changed", digits)
		}
	}

	// Scuro accepts one rule for each port. A caller joins the rule that is there.
	d = s.EditPolicy(ref(t, s, "dev"))
	e = same(d)
	e.AddListen = []NewListen{{8080, "web, API"}, {9000, "web"}, {9000, "lab/api"}}
	if out := s.ApplyPolicy(s.ReviewEdit(d.Token, e).Token); out.Status != done {
		t.Fatalf("%+v", out)
	}
	if got := decoded(t, h.policy).(map[string]any)["network"].(map[string]any)["listen"]; !reflect.DeepEqual(got, decoded(t, `[{"port":8080,"from":["host","web","api"]},{"port":9000,"from":["web","lab/api"]}]`)) {
		t.Fatalf("%v", got)
	}

	// A machine on a paired host has a list of its own.
	d = s.EditPolicy(ref(t, s, "dev"))
	e = same(d)
	e.AddRoutes = []NewRoute{{" Model-Server.lab", 8080}, {"api.scuro", 81}}
	if out := s.ApplyPolicy(s.ReviewEdit(d.Token, e).Token); out.Status != done {
		t.Fatalf("%+v", out)
	}
	if d = s.EditPolicy(ref(t, s, "dev")); !slices.Contains(d.Routes, "model-server on lab port 8080") || !slices.Contains(d.Routes, "api port 81") {
		t.Fatalf("%q", d.Routes)
	}
	if len(w.bad) != 0 {
		t.Fatal(w.bad)
	}
}

func decoded(t *testing.T, text string) (v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestEditRefusals(t *testing.T) {
	s, w := windowsSession(t)
	h := w.hosts["Ubuntu"]
	h.policy = devPolicy
	d := s.EditPolicy(ref(t, s, "dev"))
	if !d.Live {
		t.Fatalf("%+v", d)
	}
	for name, change := range map[string]func(*PolicyEdits){
		"Stop the machine": func(e *PolicyEdits) { e.Memory = 4096 },
		"as numbers":       func(e *PolicyEdits) { e.AddInternet = []NewInternet{{"a.example.com", "https", false}} },
		"needs a site":     func(e *PolicyEdits) { e.AddInternet = []NewInternet{{"10.0.0.0/8", "22", true}} },
	} {
		e := same(d)
		change(&e)
		if c := s.ReviewEdit(d.Token, e); !strings.Contains(c.Error, name) || c.Token != "" {
			t.Errorf("%s: %+v", name, c)
		}
	}
	// Scuro checks the values. Its reasons are text.
	e := same(d)
	e.RemoveRoutes = []int{0}
	h.before = func(args []string) *result {
		if args[1] != "check" {
			return nil
		}
		r := reply(object{"schema_version": 1, "files": []object{{"file": args[3], "valid": false, "error": args[3] + ": policy is not valid:\n  network: bad"}}})
		r.exit = 1
		return &r
	}
	if c := s.ReviewEdit(d.Token, e); c.Error == "" || !slices.Equal(c.Problems, texts("network: bad")) {
		t.Fatalf("%+v", c)
	}
	h.before = nil

	// The policy changes in the CLI: before the review, then after it.
	h.set(func() { h.policy = strings.Replace(devPolicy, "a.example", "z.example", 1) })
	if c := s.ReviewEdit(d.Token, e); !strings.Contains(c.Error, "changed since") {
		t.Fatalf("%+v", c)
	}
	d = s.EditPolicy(ref(t, s, "dev"))
	c := s.ReviewEdit(d.Token, e)
	h.set(func() { h.policy = devPolicy })
	if out := s.ApplyPolicy(c.Token); out.Status != rejected || out.Comparison != nil || h.policy != devPolicy {
		t.Fatalf("%+v", out)
	}
	// Another boot, then another host.
	d = s.EditPolicy(ref(t, s, "dev"))
	h.set(func() { h.vms[0] = dev("next") })
	if c := s.ReviewEdit(d.Token, e); c.Error == "" {
		t.Fatal("a new boot was accepted")
	}
	s.Overview()
	d = s.EditPolicy(ref(t, s, "dev"))
	c = s.ReviewEdit(d.Token, e)
	s.Select(kindWSL, "Test Space é")
	if s.ReviewEdit(d.Token, e).Error == "" || s.ApplyPolicy(c.Token).Status != rejected || h.policy != devPolicy {
		t.Fatal("an edit survived the change of host")
	}
	noFiles(t, s)
}

func TestReadOnlyPolicy(t *testing.T) {
	for _, policy := range []string{
		strings.Replace(devPolicy, `"version":1`, `"version":2`, 1),
		strings.Replace(devPolicy, `"name":"dev"`, `"name":"web"`, 1),
		`{"version":1,"name":"dev"}`,
	} {
		s, h := local(t, dev("boot"))
		h.policy = policy
		if d := s.EditPolicy(ref(t, s, "dev")); d.Error+d.ReadOnly == "" || d.ReadOnly != "" && s.ReviewEdit(d.Token, same(d)).Error == "" {
			t.Errorf("%s: %+v", policy, d)
		}
	}
	s, h := local(t, dev("boot"))
	h.vms[0].Definition = "" // another account owns it
	h.policy = devPolicy
	if d := s.EditPolicy(ref(t, s, "dev")); d.Error == "" {
		t.Fatalf("%+v", d)
	}
}

// The command outlives the wait. Its file stays until it exits.
func TestSlowApply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, w := windowsSession(t)
		h := w.hosts["Ubuntu"]
		h.policy = devPolicy
		if err := os.MkdirAll(s.temp, 0o700); err != nil {
			t.Fatal(err)
		}
		stale := filepath.Join(s.temp, "policy-1.json")
		if err := os.WriteFile(stale, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(stale, time.Unix(0, 0), time.Unix(0, 0)); err != nil {
			t.Fatal(err)
		}
		d := s.EditPolicy(ref(t, s, "dev"))
		e := same(d)
		e.RemoveListen = []int{0}
		c := s.ReviewEdit(d.Token, e)
		h.before = func(args []string) *result {
			if slices.Contains(args, "-base") {
				time.Sleep(2 * writeWait)
				if _, err := os.Stat(localPath(args[len(args)-1])); err != nil {
					t.Error("the file was removed too early")
				}
			}
			return nil
		}
		if out := s.ApplyPolicy(c.Token); out.Status != unknown || s.Pending() == "" {
			t.Fatalf("%+v", out)
		}
		time.Sleep(2 * writeWait)
		synctest.Wait()
		if s.Pending() != "" || h.policy == devPolicy {
			t.Fatal("the change did not finish")
		}
		noFiles(t, s)
	})
}

// The names of a secret stay in Go, as in the rules of a policy.
func TestSecretsInChanges(t *testing.T) {
	for in, want := range map[string]string{
		"+ secret key as KEY for a.example.com, b.example.com, header X-Key, type bearer, format Token {}":     "a secret for a.example.com, b.example.com",
		"- secret key as KEY for a.example.com, header Authorization, real value":                              "a secret for a.example.com, with its real value in the machine",
		"+ secret key as KEY for a.scuro, header Authorization, sent by the guest agent":                       "a secret for a.scuro, sent by the guest agent",
		"- secret key as KEY for a.scuro, header X-Key, type bearer, format Token {}, sent by the guest agent": "a secret for a.scuro, sent by the guest agent",
		"+ secret key as KEY, real value": "a secret, with its real value in the machine",
		"+ secret in a new form":          "a secret",
		"+ secrets of a kind":             "secrets of a kind",
	} {
		if got := edits([]string{in})[0]; string(got.Text) != want {
			t.Errorf("%q: %+v", in, got)
		}
	}
}

func TestPrivateFolder(t *testing.T) {
	src := source{text: []byte("{}")}
	s, _ := windowsSession(t)
	s.Overview()
	c, _ := s.scope()
	other := t.TempDir()
	old := time.Now().Add(-3 * writeLimit)
	kept := write(t, filepath.Join(other, "policy-x.json"), "{}")
	os.Chtimes(kept, old, old)
	s.temp = filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(other, s.temp); err != nil {
		t.Skip(err) // Windows can refuse a link
	}
	if _, _, problem := c.share(src); problem == "" {
		t.Fatal("a link was used as the private folder")
	}
	sweep(s.temp)
	if _, err := os.Stat(kept); err != nil {
		t.Fatal("a file outside the private folder was deleted")
	}

	s.temp = t.TempDir()
	left := write(t, filepath.Join(s.temp, "policy-left.json"), "{}")
	stays := []string{write(t, filepath.Join(s.temp, "policy-notes.txt"), "x"), write(t, filepath.Join(s.temp, "policy-d.json", "x"), "x")}
	for _, at := range []string{left, stays[0], filepath.Dir(stays[1])} {
		os.Chtimes(at, old, old)
	}
	recent := write(t, filepath.Join(s.temp, "policy-recent.json"), "{}")
	if !onWindows {
		os.Chmod(s.temp, 0o755)
	}
	path, remove, problem := c.share(src)
	if problem != "" {
		t.Fatal(problem)
	}
	remove()
	if _, err := os.Stat(localPath(path)); err == nil {
		t.Error("the policy file stayed")
	}
	if _, err := os.Stat(left); err == nil {
		t.Error("an old file stayed")
	}
	for _, at := range append(stays, recent) {
		if _, err := os.Stat(at); err != nil {
			t.Error(err)
		}
	}
	if info, _ := os.Stat(s.temp); !onWindows && info.Mode().Perm() != 0o700 {
		t.Error("other accounts can read the folder", info.Mode())
	}
}
