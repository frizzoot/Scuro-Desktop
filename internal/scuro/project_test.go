package scuro

import (
	"strings"
	"testing"
)

func TestProjects(t *testing.T) {
	member := object{"name": "web", "kind": "vm"}
	unread := object{"name": "db", "kind": "vm", "problem": "the policy\u202e cannot be read"}
	rule := func(found, result string) object {
		return object{"check": "route", "from": "web", "to": "db", "port": 5432, "listed": true, "found": found, "result": result, "note": "db does not serve port 5432"}
	}
	project := func(status string, members, checks []object) object {
		return object{"name": "work", "path": "/hidden/work/scuro.json", "status": status, "routes": 1, "members": members, "checks": checks}
	}
	for _, c := range []struct {
		name string
		row  object
		want string
	}{
		{"pass", project("Pass", []object{member}, []object{rule("Agreed", "Pass")}), "Pass"},
		{"fail", project("Fail", []object{member, unread}, []object{rule("Blocked", "Fail")}), "Fail"},
		{"partly readable", with(project("Incomplete", []object{member, unread}, []object{rule("Unknown", "Incomplete")}), "reason", "policy_unreadable"), "Incomplete"},
		{"no members", with(project("Incomplete", []object{}, []object{}), "reason", "no_members"), "Incomplete"},
		{"invalid", with(project("Invalid", []object{}, []object{}), "problem", "version: must be 1"), "Invalid"},
		{"new status", project("Paused", []object{member}, []object{}), "Unknown"},
		{"pass with a failed rule", project("Pass", []object{member}, []object{rule("Blocked", "Fail")}), "Unknown"},
		{"pass with a new result", project("Pass", []object{member}, []object{rule("Agreed", "Later")}), "Unknown"},
		{"pass with an unread member", project("Pass", []object{member, unread}, []object{}), "Unknown"},
		{"pass without members", project("Pass", []object{}, []object{}), "Unknown"},
	} {
		got, problem := projects(reply(object{"schema_version": 1, "projects": []object{c.row}, "issues": []string{}}))
		if problem != "" || len(got.List) != 1 || string(got.List[0].Status) != c.want {
			t.Errorf("%s: %+v %q", c.name, got, problem)
			continue
		}
		p := got.List[0]
		reason, _ := c.row["reason"].(string)
		if p.Reason != reason || p.Ref == "" || p.Routes != 1 || len(p.Members) != len(c.row["members"].([]object)) {
			t.Errorf("%s: lost a field: %+v", c.name, p)
		}
		for _, m := range p.Members {
			if strings.Contains(string(m.Problem), "\u202e") {
				t.Errorf("%s: a problem was not cleaned", c.name)
			}
		}
	}
}

func TestProjectReply(t *testing.T) {
	good := object{"name": "work", "path": "/a", "status": "Pass", "members": []object{}, "checks": []object{}}
	list := func(row object, issues ...string) object {
		return object{"schema_version": 1, "projects": []object{row}, "issues": append([]string{}, issues...)}
	}
	exit := func(r result, code int) result { r.exit = code; return r }
	for _, c := range []struct {
		name string
		r    result
		ok   bool
	}{
		{"complete", reply(list(good)), true},
		{"issues", exit(reply(list(good, "Only the first 200 projects were read")), 1), true},
		{"issues with exit 0", reply(list(good, "Not read")), false},
		{"exit 1 without issues", exit(reply(list(good)), 1), false},
		{"older CLI", result{exit: 2, stderr: "Error: unknown command"}, false},
		{"lost", result{problem: "Lost"}, false},
		{"no list", reply(object{"schema_version": 1, "issues": []string{}}), false},
		{"no issues field", reply(object{"schema_version": 1, "projects": []object{}}), false},
		{"new schema", reply(with(list(good), "schema_version", 2)), false},
		{"no members field", reply(list(with(good, "members", nil))), false},
		{"no checks field", reply(list(with(good, "checks", nil))), false},
		{"no name", reply(list(with(good, "name", ""))), false},
	} {
		got, problem := projects(c.r)
		if (got != nil) != c.ok || (problem == "") != c.ok {
			t.Errorf("%s: %+v %q", c.name, got, problem)
		}
	}
	got, _ := projects(exit(reply(list(good, "Not read")), 1))
	if len(got.Issues) != 1 || len(got.List) != 1 {
		t.Fatalf("%+v", got)
	}
}
