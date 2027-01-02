package scuro

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const workPath = "/home/dev/.config/scuro/projects/work/scuro.json"

var workBase = strings.Repeat("ab", 32)

// projectHost is a host with the project work: web may reach db, and api.lab
// is on a paired host.
func projectHost(t *testing.T) (*Session, *fakeHost, string) {
	s, h := local(t, dev("boot-1"), fakeVM{Name: "web", Label: "Web Server", State: "stopped", Definition: "d1"}, fakeVM{Name: "db", State: "stopped", Definition: "d2"})
	rule := func(from, to string, port int) object {
		return object{"check": "route", "from": from, "to": to, "port": port, "listed": true, "found": "Agreed", "result": "Pass"}
	}
	h.groups = []object{{"name": "work", "path": workPath, "status": "Pass", "routes": 2,
		"members": []object{{"name": "web", "kind": "vm"}, {"name": "db", "kind": "vm"}},
		"checks":  []object{rule("web", "db", 5432), rule("web", "api.lab", 443)}}}
	return s, h, s.Overview().Projects.List[0].Ref
}

// projectAnswer is a complete reply to one command.
func projectAnswer(args []string, more object) object {
	out := object{"schema_version": 1, "action": "project " + args[1], "project": "work", "path": workPath, "dry_run": slices.Contains(args, "-dry-run"),
		"changed": true, "added": []object{}, "removed": []object{}, "host_exec_on": []string{}, "host_exec_off": []string{}, "policies": []object{}, "blocked": []object{}}
	switch args[1] {
	case "add", "remove":
		out["member"] = strings.TrimPrefix(args[len(args)-1], "@")
	case "delete":
		out = object{"schema_version": 1, "action": "project delete", "project": "work", "dry_run": out["dry_run"], "deleted": object{"file": workPath, "folder": true},
			"kept_files": []string{}, "more_files": false, "kept_vms": []string{"web", "db"}, "still_allowed": []object{{"from": "web", "to": "db", "port": 5432}},
			"host_exec": []string{"db"}, "unknown": []string{"access"}}
	}
	if args[1] == "remove" {
		out["stays"] = object{"both_policies": []object{{"from": "web", "to": "db", "port": 5432}}, "member_policy": []object{}, "host_exec": true,
			"unknown": []string{}, "also_in": []string{"lab"}, "also_in_unknown": false}
	}
	if out["dry_run"] == true {
		out["base"] = workBase
	}
	for k, v := range more {
		out[k] = v
	}
	return out
}

// answer replaces the replies to the project commands other than ls.
func (h *fakeHost) answer(f func(args []string) result) {
	h.set(func() {
		h.before = func(args []string) *result {
			if args[0] != "project" || args[1] == "ls" {
				return nil
			}
			r := f(args)
			return &r
		}
	})
}

// sent is every project command that was not a preview or a list.
func (h *fakeHost) sent() (out []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.calls {
		if c[0] == "project" && c[1] != "ls" && !slices.Contains(c, "-dry-run") {
			out = append(out, strings.Join(c, " "))
		}
	}
	return out
}

func TestProjectChanges(t *testing.T) {
	s, h, work := projectHost(t)
	added := object{"added": []object{{"from": "db", "to": "web", "port": 80}}, "host_exec_on": []string{"db"}, "removed": []object{{"from": "web", "to": "api.lab", "port": 443}},
		"policies": []object{{"member": "web", "file": nil, "when": "next_start", "changes": []string{"+ listen on 80"}, "saved_changes": []string{}},
			{"member": "db", "file": nil, "when": "now", "changes": []string{"+ route to web:80"}, "saved_changes": []string{"- route to old:1"}}},
		"blocked": []object{{"from": "db", "to": "web", "port": 81, "status": "Blocked", "note": "web does not serve port 81"}}}
	h.answer(func(args []string) result { return reply(projectAnswer(args, added)) })
	machine := ref(t, s, "dev")
	end := " " + workPath
	for _, c := range []struct {
		q       ProjectRequest
		command string
		message string
	}{
		{ProjectRequest{Action: "add", Machine: machine}, "add -json -base BASE" + end + " @dev", "Development is in the project work."},
		{ProjectRequest{Action: "remove", Member: "web"}, "remove -json -base BASE -y" + end + " @web", "web is no longer in the project work. Its policy was not changed."},
		{ProjectRequest{Action: "connect", From: "db", To: "web", Port: 80}, "connect -json -base BASE" + end + " @db @web 80", "The policies allow db to web on port 80. It can work after the next start of web."},
		{ProjectRequest{Action: "disconnect", From: "web", To: "api.lab", Port: 443}, "disconnect -json -base BASE" + end + " @web @api.lab 443", "The policies no longer allow web to api.lab on port 443."},
		{ProjectRequest{Action: "accept"}, "accept -json -base BASE" + end, "The project work now lists what the policies allow."},
		{ProjectRequest{Action: "delete"}, "delete -json -base BASE -y" + end, "The project work was deleted. Its machines and their policies were not changed."},
	} {
		h.set(func() { h.calls = nil })
		c.q.Ref = work
		r := s.PreviewProject(c.q)
		if r.Error != "" || r.Token == "" || len(h.sent()) != 0 {
			t.Errorf("%s: %+v", c.q.Action, r)
			continue
		}
		if out := s.ApplyProject(r.Token); out.Status != done || out.Message != c.message {
			t.Errorf("%s: %+v", c.q.Action, out)
		}
		if want := []string{"project " + strings.ReplaceAll(c.command, "BASE", workBase)}; !slices.Equal(h.sent(), want) {
			t.Errorf("%s: sent %q, not %q", c.q.Action, h.sent(), want)
		}
		if out := s.ApplyProject(r.Token); out.Status != rejected || len(h.sent()) != 1 {
			t.Errorf("%s: a review was used twice: %+v", c.q.Action, out)
		}
	}

	r := s.PreviewProject(ProjectRequest{Action: "connect", Ref: work, From: "db", To: "web", Port: 80})
	if got, want := fmt.Sprint(r.Listed, r.Policies, r.Blocked), "[{added db to web on port 80} {added Host commands in db} {removed web to api.lab on port 443}] "+
		"[{web  next_start [{added listen on 80}] []} {db  now [{added route to web:80}] [{removed route to old:1}]}] [db to web on port 81: web does not serve port 81]"; got != want {
		t.Errorf("connect:\n%s\n%s", got, want)
	}
	r = s.PreviewProject(ProjectRequest{Action: "remove", Ref: work, Member: "web"})
	if fmt.Sprint(r.Stays, r.Also, r.Unknown) != "[web to db on port 5432 Host commands in web] [lab] []" {
		t.Errorf("remove: %+v", r)
	}
	r = s.PreviewProject(ProjectRequest{Action: "delete", Ref: work})
	if fmt.Sprint(r.Machines, r.Stays, r.Folder, r.Unknown) != "[web db] [web to db on port 5432 Host commands in db] true [Scuro cannot read every policy, so the machines can keep more access than listed.]" {
		t.Errorf("delete: %+v", r)
	}
}

// The page can only name what the last read returned.
func TestProjectRequestsAreChecked(t *testing.T) {
	s, h, work := projectHost(t)
	h.answer(func(args []string) result { return reply(projectAnswer(args, nil)) })
	h.set(func() { h.calls = nil })
	for _, q := range []ProjectRequest{
		{Action: "delete", Ref: "other"},
		{Action: "delete", Ref: ""},
		{Action: "create", Ref: work},
		{Action: "", Ref: work},
		{Action: "add", Ref: work, Machine: "web"},
		{Action: "remove", Ref: work, Member: "dev"},
		{Action: "remove", Ref: work, Member: "-y"},
		{Action: "connect", Ref: work, From: "web", To: "dev", Port: 80},
		{Action: "connect", Ref: work, From: "web", To: "web", Port: 80},
		{Action: "connect", Ref: work, From: "web", To: "db", Port: 0},
		{Action: "connect", Ref: work, From: "web", To: "db", Port: 65536},
		{Action: "disconnect", Ref: work, From: "web", To: "db", Port: 5433},
		{Action: "disconnect", Ref: work, From: "db", To: "web", Port: 5432},
	} {
		if r := s.PreviewProject(q); r.Error == "" || r.Token != "" {
			t.Errorf("%+v: %+v", q, r)
		}
	}
	for _, name := range []string{"", "Work", "-json", "my project", "a/b", "work-", strings.Repeat("a", 64)} {
		if out := s.CreateProject(name); out.Status != rejected {
			t.Errorf("create %q: %+v", name, out)
		}
		if out := s.RenameProject(work, name); out.Status != rejected {
			t.Errorf("rename %q: %+v", name, out)
		}
	}
	if out := s.ApplyProject(""); out.Status != rejected {
		t.Errorf("%+v", out)
	}
	if len(h.calls) != 0 {
		t.Errorf("sent %q", h.calls)
	}
}

func TestProjectReviewReplies(t *testing.T) {
	s, h, work := projectHost(t)
	exit := func(code int, text string) func([]string) result {
		return func([]string) result { return result{exit: code, stderr: "Error: " + text + "\n"} }
	}
	with := func(more object) func([]string) result {
		return func(args []string) result { return reply(projectAnswer(args, more)) }
	}
	for _, c := range []struct {
		name string
		f    func([]string) result
		want string // in the error, or empty for a review
	}{
		{"complete", with(nil), ""},
		{"an older Scuro", exit(2, "flag provided but not defined: -json"), "Update Scuro"},
		{"no base", with(object{"base": ""}), "Update Scuro"},
		{"refused", exit(1, "cannot change the policy of web"), "cannot change the policy of web"},
		{"lost", func([]string) result { return result{problem: "Lost"} }, "Lost"},
		{"another project", with(object{"project": "play"}), incompatible},
		{"another path", with(object{"path": "/other"}), incompatible},
		{"a real change", with(object{"dry_run": false}), incompatible},
		{"a new schema", with(object{"schema_version": 2}), incompatible},
		{"a missing list", with(object{"policies": nil}), incompatible},
		{"a new time", with(object{"policies": []object{{"member": "web", "when": "later"}}}), incompatible},
	} {
		h.answer(c.f)
		r := s.PreviewProject(ProjectRequest{Action: "connect", Ref: work, From: "web", To: "db", Port: 80})
		if (r.Error == "") != (c.want == "") || !strings.Contains(r.Error, c.want) || (r.Token == "") != (c.want != "") {
			t.Errorf("%s: %+v", c.name, r)
		}
	}
	// Nothing to change is an answer. It cannot be applied.
	h.answer(with(object{"changed": false}))
	if r := s.PreviewProject(ProjectRequest{Action: "accept", Ref: work}); r.Error != "" || r.Token != "" || s.grouping != nil {
		t.Errorf("%+v", r)
	}
	if len(h.sent()) != 0 {
		t.Errorf("sent %q", h.sent())
	}
}

func TestProjectResults(t *testing.T) {
	failed := func(outcome string, completed ...string) func([]string) result {
		return func(args []string) result {
			r := reply(projectAnswer(args, object{"outcome": outcome, "completed": append([]string{}, completed...), "failed_step": "project"}))
			r.exit, r.stderr = 1, "Error: The disk is full\n"
			return r
		}
	}
	for _, c := range []struct {
		name, action string
		f            func([]string) result // the reply to the change
		after        object                // for the review that follows
		status, want string
	}{
		{"halfway", "connect", failed("partial", "policy:db"), nil, partial, "The policy of db changed. The disk is full"},
		{"no answer", "connect", failed("unknown"), nil, unknown, "not confirmed"},
		{"refused", "connect", func([]string) result { return fail("The project changed after the review") }, nil, rejected, "Nothing was changed. The project changed"},
		{"refused by the base", "accept", func([]string) result { return fail("The project changed. Nothing was changed") }, nil, rejected, "The project changed. Nothing was changed"},
		{"refused deletion", "delete", func([]string) result { return fail("The project changed after the review") }, nil, rejected, "Nothing was deleted. The project changed"},
		{"not started", "accept", func([]string) result { return result{problem: "Missing", unstarted: true} }, nil, rejected, "Missing"},
		{"lost", "accept", func([]string) result { return result{problem: "Lost."} }, nil, unknown, "check the project work before you try again. Lost."},
		{"lost, but made", "accept", func([]string) result { return result{problem: "Lost."} }, object{"changed": false}, unknown, "Nothing is left to change"},
		{"lost deletion", "delete", func([]string) result { return result{problem: "Lost."} }, nil, unknown, "check the project work before you try again"},
		{"another reply", "accept", func(args []string) result { return reply(projectAnswer(args, object{"project": "play"})) }, nil, unknown, "not confirmed"},
		{"a base that is not a change", "accept", func(args []string) result { return reply(projectAnswer(args, object{"dry_run": true})) }, nil, unknown, "not confirmed"},
	} {
		s, h, work := projectHost(t)
		made := false
		h.answer(func(args []string) result {
			if !slices.Contains(args, "-dry-run") {
				made = true
				return c.f(args)
			}
			if made {
				return reply(projectAnswer(args, c.after))
			}
			return reply(projectAnswer(args, nil))
		})
		r := s.PreviewProject(ProjectRequest{Action: c.action, Ref: work, From: "web", To: "db", Port: 80})
		out := s.ApplyProject(r.Token)
		if out.Status != c.status || !strings.Contains(out.Message, c.want) || len(h.sent()) != 1 {
			t.Errorf("%s: %+v, sent %q", c.name, out, h.sent())
		}
	}
}

func TestProjectReviewChanged(t *testing.T) {
	s, h, work := projectHost(t)
	base := workBase
	h.answer(func(args []string) result { return reply(projectAnswer(args, object{"base": base})) })
	r := s.PreviewProject(ProjectRequest{Action: "remove", Ref: work, Member: "web"})
	base = strings.Repeat("cd", 32)
	out := s.ApplyProject(r.Token)
	if out.Status != changed || out.Project == nil || out.Project.Token == "" || out.Project.Token == r.Token || len(h.sent()) != 0 {
		t.Fatalf("%+v, sent %q", out, h.sent())
	}
	h.answer(func(args []string) result {
		out := projectAnswer(args, nil)
		if out["dry_run"] == true {
			out["base"] = base
		}
		return reply(out)
	})
	if out = s.ApplyProject(out.Project.Token); out.Status != done || len(h.sent()) != 1 || !strings.Contains(h.sent()[0], base) {
		t.Fatalf("%+v, sent %q", out, h.sent())
	}

	// Another machine with the same hostname is not the one selected.
	r = s.PreviewProject(ProjectRequest{Action: "add", Ref: work, Machine: ref(t, s, "dev")})
	h.set(func() { h.vms[0].Instance = "boot-9" })
	if out := s.ApplyProject(r.Token); out.Status != rejected || !strings.Contains(out.Message, "replaced") || len(h.sent()) != 1 {
		t.Fatalf("%+v, sent %q", out, h.sent())
	}
	// A change of host ends the review.
	r = s.PreviewProject(ProjectRequest{Action: "accept", Ref: work})
	s.gen++
	if out := s.ApplyProject(r.Token); out.Status != rejected || len(h.sent()) != 1 {
		t.Fatalf("%+v, sent %q", out, h.sent())
	}
}

func TestProjectNames(t *testing.T) {
	named := func(args []string) result {
		return reply(object{"schema_version": 1, "action": "project " + args[1], "project": args[len(args)-1], "path": "/x"})
	}
	exists := func([]string) result { return fail("cannot create the project. A project named work exists") }
	for _, c := range []struct {
		name         string
		f            func([]string) result
		status, want string
	}{
		{"done", named, done, ""},
		{"in use", exists, rejected, "exists"},
		{"an older Scuro", func([]string) result { return result{exit: 2, stderr: "usage"} }, rejected, "Update Scuro"},
		{"lost", func([]string) result { return result{problem: "Lost."} }, unknown, "look for the project lab"},
		{"another name", func([]string) result {
			return reply(object{"schema_version": 1, "action": "project create", "project": "x"})
		}, unknown, "not confirmed"},
	} {
		s, h, work := projectHost(t)
		h.answer(c.f)
		if out := s.CreateProject("lab"); out.Status != c.status || !strings.Contains(out.Message, c.want) {
			t.Errorf("create, %s: %+v", c.name, out)
		}
		if out := s.RenameProject(work, "lab"); out.Status != c.status || !strings.Contains(out.Message, c.want) {
			t.Errorf("rename, %s: %+v", c.name, out)
		}
		if want := []string{"project create -json lab", "project rename -json " + workPath + " lab"}; !slices.Equal(h.sent(), want) {
			t.Errorf("%s: sent %q", c.name, h.sent())
		}
	}
	// A lost reply is not proof of a failure.
	s, h, _ := projectHost(t)
	h.answer(func([]string) result { return result{problem: "Lost."} })
	if out := s.CreateProject("work"); out.Status != unknown || !strings.Contains(out.Message, "is listed") {
		t.Errorf("%+v", out)
	}
}
