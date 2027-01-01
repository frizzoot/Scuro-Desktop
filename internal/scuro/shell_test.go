package scuro

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// workbench is a running machine of the image that has no SSH server.
func workbench(exec string, ports ...int) fakeVM {
	return fakeVM{Name: "dev", Label: "Tools", State: "running", Instance: "boot-a", Definition: "def", Ports: ports, Image: "workbench", Exec: exec}
}

var toolImages = []object{{"name": "workbench", "tier": "native"}, {"name": "base", "tier": "native"}, {"name": "debian", "tier": "native", "needs_login": true}, {"name": "own", "tier": "native"}, {"name": "disk", "tier": "fullvm", "boot": "disk"}}

func TestWaysIn(t *testing.T) {
	for name, c := range map[string]struct {
		vm   fakeVM
		old  bool // a Scuro without a terminal for commands
		ssh  string
		want []Action
	}{
		"workbench":                 {vm: workbench("ready"), ssh: noSSH, want: []Action{Shell}},
		"still starting":            {vm: workbench("pending"), ssh: noSSH, want: []Action{Shell}},
		"SSH on for the workbench":  {vm: workbench("ready", 22), ssh: noSSH, want: []Action{Shell}},
		"commands off":              {vm: workbench("disabled", 22), ssh: noSSH},
		"older Scuro":               {vm: workbench("ready", 22), old: true, ssh: noSSH},
		"debian":                    {vm: onImage(workbench("disabled", 22), "debian"), ssh: hasSSH, want: []Action{Terminal}},
		"debian with commands":      {vm: onImage(workbench("ready", 22), "debian"), ssh: hasSSH, want: []Action{Terminal, Shell}},
		"an image of the user":      {vm: onImage(workbench("disabled", 22), "own"), ssh: maybeSSH, want: []Action{Terminal}},
		"an image that is not read": {vm: onImage(workbench("unavailable", 22), "gone"), want: []Action{Terminal}},
	} {
		t.Run(name, func(t *testing.T) {
			s, h := local(t, c.vm)
			h.images = toolImages
			if !c.old {
				h.features = []string{execTerminal}
			}
			m := s.Overview().Machines[0]
			got := slices.DeleteFunc(m.Actions, func(a Action) bool { return a != Terminal && a != Shell })
			if m.SSH != c.ssh || !slices.Equal(got, c.want) {
				t.Fatalf("%q %v", m.SSH, got)
			}
		})
	}
}

func onImage(v fakeVM, image string) fakeVM { v.Image = image; return v }

func TestOpenShell(t *testing.T) {
	s, w := windowsSession(t)
	h := w.hosts["Ubuntu"]
	h.vms, h.images, h.features = []fakeVM{workbench("ready")}, toolImages, []string{execTerminal}
	var opened []string
	s.open = func(argv []string) error { opened = argv; return nil }
	answer := reply(object{"schema_version": 1, "name": "dev", "ready": true})
	h.before = func(args []string) *result {
		if args[0] != "exec" {
			return nil
		}
		if got := strings.Join(args, " "); got != "exec -check -tty -wait 30 -json -instance boot-a @dev" {
			t.Errorf("got %q", got)
		}
		return &answer
	}
	r := ref(t, s, "dev")
	if l := s.OpenShell(r); l.Error != "" || l.Rebuild != "" || strings.Join(opened, " ") != "--distribution Ubuntu --user dev --exec scuro exec -tty -instance boot-a @dev" {
		t.Fatalf("%+v %q", l, opened)
	}
	// Scuro cannot open it, so no window opens.
	opened = nil
	for reason, says := range map[string]string{"unsupported": "The Scuro agent in the image workbench is too old", "not_allowed": "turn on host commands",
		"stopped": "Refresh, then try again.", "not_ready": "Wait until it has started", "later": "Scuro cannot open a shell in Tools. Because of this"} {
		answer = reply(object{"schema_version": 1, "name": "dev", "ready": false, "reason": reason})
		answer.exit, answer.stderr = 1, "Error: Because of this\n"
		if l := s.OpenShell(r); !strings.Contains(l.Error, says) || l.Command != "" || (l.Rebuild == "workbench") != (reason == "unsupported") {
			t.Errorf("%s: %+v", reason, l)
		}
	}
	// A reply that does not fit its exit status is no permission.
	for name, other := range map[string]result{"ready and failed": {exit: 1, stdout: reply(object{"schema_version": 1, "name": "dev", "ready": true}).stdout},
		"another machine": reply(object{"schema_version": 1, "name": "web", "ready": true}), "no reply": {problem: missing, unstarted: true}, "no answer": reply(object{"schema_version": 1, "name": "dev"})} {
		answer = other
		if l := s.OpenShell(r); l.Error == "" || l.Rebuild != "" {
			t.Errorf("%s: %+v", name, l)
		}
	}
	if opened != nil {
		t.Errorf("opened %q", opened)
	}

	answer = reply(object{"schema_version": 1, "name": "dev", "ready": true})
	s.open = func([]string) error { return context.Canceled }
	if l := s.OpenShell(r); l.Error == "" || l.Command != "scuro exec -tty -instance boot-a @dev" {
		t.Fatalf("%+v", l)
	}
	h.set(func() { h.features = nil })
	if l := s.OpenShell(ref(t, s, "dev")); !strings.Contains(l.Error, "not available for Tools") {
		t.Fatalf("an older Scuro: %+v", l)
	}
}

// A copy over SSH cannot work with an image that has no server.
func TestCopyWithoutServer(t *testing.T) {
	for commands, want := range map[bool]string{true: overHost, false: ""} {
		s, h := local(t, workbench("ready", 22))
		h.images = toolImages
		h.before = func(args []string) *result {
			if args[0] != "info" {
				return nil
			}
			r := reply(object{"schema_version": 1, "name": "dev", "info": object{"live": true, "host_exec": commands}})
			return &r
		}
		if d := s.Details(ref(t, s, "dev")); d.Error != nil || d.Copy != want {
			t.Errorf("%v: %q %v", commands, d.Copy, d.Error)
		}
	}
}

func TestNewMachineWithoutServer(t *testing.T) {
	s, h := newHost(t)
	h.images = append(h.images, toolImages[:2]...)
	h.features = []string{execTerminal}
	s.Overview()
	r := s.ReadRecipe("")
	if !r.CanShell {
		t.Fatalf("%+v", r)
	}
	kinds := map[string]string{}
	for _, i := range r.Images {
		kinds[string(i.Name)] = i.SSH
		if i.Ends != (i.Name == "base") {
			t.Errorf("%+v", i)
		}
	}
	if kinds["workbench"] != noSSH || kinds["base"] != noSSH || kinds["debian"] != hasSSH || kinds["web"] != maybeSSH {
		t.Errorf("%v", kinds)
	}
	// The policy of Debian gives no way into a workbench.
	n := form(r, "Box")
	n.Image, n.HostSSH = "workbench", false
	p := s.PreviewNew(n)
	if p.Error != "" || len(p.Listen) != 0 || !slices.ContainsFunc(p.Warnings, func(w string) bool { return strings.Contains(w, "The image workbench has no SSH server") }) {
		t.Fatalf("%+v", p)
	}
}
