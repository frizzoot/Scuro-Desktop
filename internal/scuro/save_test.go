package scuro

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSavePolicy(t *testing.T) {
	s, w := windowsSession(t)
	h := w.hosts["Ubuntu"]
	r := ref(t, s, "dev")
	dir := t.TempDir()
	if name, problem := s.PolicyFileName(r); name != "dev.json" || problem != "" {
		t.Fatal(name, problem)
	}
	saves := func() (list [][]string) {
		for _, c := range h.calls {
			if len(c) > 1 && c[1] == "save" {
				list = append(list, c)
			}
		}
		return list
	}
	var answer *result
	h.before = func(args []string) *result {
		if len(args) < 2 || args[1] != "save" {
			return nil
		}
		if answer != nil {
			return answer
		}
		out := reply(object{"schema_version": 1, "action": "policy save", "name": "dev", "file": args[4], "image": "debian", "running": true})
		return &out
	}
	if x := s.SavePolicy(r, ""); !x.Cancelled || len(saves()) != 0 {
		t.Fatalf("%+v", x)
	}
	// The dialog of Linux does not add the end of the name.
	file := filepath.Join(dir, "dev")
	if x := s.SavePolicy(r, file); x.Error != "" || x.File != file+".json" {
		t.Fatalf("%+v", x)
	}
	if got := saves(); len(got) != 1 || !slices.Equal(got[0], []string{"policy", "save", "-json", "@dev", linuxPath(file) + ".json"}) {
		t.Fatalf("%q", got)
	}

	old := write(t, filepath.Join(dir, "old.json"), "{}")
	if x := s.SavePolicy(r, old); !strings.Contains(x.Error, "exists already") || len(saves()) != 1 {
		t.Fatalf("%+v", x)
	}
	if x := s.SavePolicy("dev", file); x.Error == "" || len(saves()) != 1 {
		t.Fatalf("a name from the page reached Scuro: %+v", x)
	}
	for _, c := range []struct {
		r    result
		want string
	}{
		{fail("Cannot write the file"), "Nothing was saved. Cannot write"},
		{result{problem: "Scuro did not respond in time."}, "not confirmed"},
		{reply(object{"schema_version": 1, "action": "policy save", "name": "dev", "file": "/other"}), "not confirmed"},
	} {
		answer = &c.r
		if x := s.SavePolicy(r, file); x.File != "" || !strings.Contains(x.Error, c.want) {
			t.Errorf("%+v", x)
		}
	}
	// The machine was replaced while Scuro wrote the file.
	good := reply(object{"schema_version": 1, "action": "policy save", "name": "dev", "file": linuxPath(file) + ".json"})
	fake := h.before
	h.before = func(args []string) *result {
		if len(args) > 1 && args[1] == "save" {
			h.set(func() { h.vms[0].Definition = "other" })
			return &good
		}
		return nil
	}
	if x := s.SavePolicy(r, file); x.File != "" || !strings.Contains(x.Error, "cannot confirm that it is the policy") {
		t.Errorf("%+v", x)
	}
	h.set(func() { h.vms[0] = dev("boot-a"); h.before = fake })
	answer = nil
	before := len(saves())
	h.set(func() { h.vms[0].Instance = "boot-x" })
	if x := s.SavePolicy(r, file); !strings.Contains(x.Error, "restarted or was replaced") || len(saves()) != before {
		t.Fatalf("%+v", x)
	}
	if len(w.bad) != 0 {
		t.Fatalf("%q", w.bad)
	}
}
