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
	version := reply(object{"version": "v0.1.0", "agent_sha256": "new", "capabilities": []string{execTerminal}})
	h.before = func(args []string) *result {
		if args[0] == "version" {
			return &version
		}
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
		"stopped": "Refresh, then try again.", "not_ready": "Could not verify that Tools can open a shell. If the machine still starts, wait, then try again. Because of this", "later": "Could not verify that Tools can open a shell. Because of this"} {
		answer = reply(object{"schema_version": 1, "name": "dev", "ready": false, "reason": reason})
		answer.exit, answer.stderr = 1, "Error: Because of this\n"
		if l := s.OpenShell(r); !strings.Contains(l.Error, says) || l.Command != "" || (l.Rebuild == "workbench") != (reason == "unsupported") {
			t.Errorf("%s: %+v", reason, l)
		}
	}
	// A lost reply says nothing about the age of the agent.
	answer = reply(object{"schema_version": 1, "name": "dev", "ready": false, "reason": "not_ready"})
	answer.exit, answer.stderr = 1, "Error: commands not ready in dev: Scuro lost contact with the VM before it could confirm that the VM takes commands\n"
	if l := s.OpenShell(r); l.Rebuild != "" || l.Restart || !strings.Contains(l.Error, "Could not verify that Tools can open a shell.") || strings.Contains(l.Error, "too old") {
		t.Errorf("a lost reply: %+v", l)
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
	h.set(func() { h.features, h.before = nil, nil })
	if l := s.OpenShell(ref(t, s, "dev")); !strings.Contains(l.Error, "not available for Tools") {
		t.Fatalf("an older Scuro: %+v", l)
	}
}

// A machine keeps its old build until it restarts. Another build of the image is
// then no help, so Desktop must not ask for one again.
func TestShellNeedsNewBuild(t *testing.T) {
	const own, before = "new", "old"
	for name, c := range map[string]struct {
		agent   any    // of the installed image
		vault   string // the mode of the vault, or ""
		saved   bool
		broken  string // the command that fails
		fault   string // why Scuro cannot read the image
		missing bool   // the list does not have the image
		says    string
		rebuild bool
		restart bool
	}{
		"old image":                  {agent: before, saved: true, says: "is too old to open a shell. Build the image again, then restart Tools.", rebuild: true},
		"old image and sealed vault": {agent: before, vault: "sealed", saved: true, says: "Build the image again, then upgrade Tools.", rebuild: true},
		"image without an agent":     {saved: true, says: "Build the image again", rebuild: true},
		"built again":                {agent: own, saved: true, says: "has a new build, but Tools still runs the old one. Restart Tools, then open the shell.", restart: true},
		"plain vault":                {agent: own, vault: "plain", saved: true, says: "Restart Tools", restart: true},
		"sealed vault":               {agent: own, vault: "sealed", saved: true, says: "the encrypted vault of Tools opens only with the old one. Stop Tools, then select Open Upgrade"},
		"machine that is not saved":  {agent: own, says: "Restart Tools"},
		"no version":                 {agent: own, saved: true, broken: "version", says: "Could not verify if the image workbench has a newer one"},
		"no images":                  {agent: own, saved: true, broken: "image", says: "Could not verify if the image workbench has a newer one"},
		"image that is not readable": {saved: true, fault: "the manifest cannot be read", says: "Could not verify if the image workbench has a newer one. Try again."},
		"image that is missing":      {saved: true, missing: true, says: "Could not verify if the image workbench has a newer one. Try again."},
	} {
		t.Run(name, func(t *testing.T) {
			vm := workbench("ready")
			if !c.saved {
				vm.Definition = ""
			}
			s, h := local(t, vm)
			h.images, h.features = toolImages, []string{execTerminal}
			if c.vault != "" {
				h.vaults = []object{{"name": "other", "mode": "sealed"}, {"name": "dev", "mode": c.vault}}
			}
			r := ref(t, s, "dev")
			h.before = func(args []string) *result {
				answer := reply(object{"schema_version": 1, "name": "dev", "ready": false, "reason": "unsupported"})
				switch {
				case args[0] == c.broken:
					answer = fail("Broken")
				case args[0] == "version":
					answer = reply(object{"version": "v0.1.0", "agent_sha256": own})
				case args[0] == "image":
					image := object{"name": "workbench"}
					if c.agent != nil {
						image["agent_sha256"] = c.agent
					}
					if c.fault != "" {
						image["error"] = c.fault
					}
					images := []object{{"name": "debian", "agent_sha256": own}, image}
					if c.missing {
						images = images[:1]
					}
					answer = reply(object{"schema_version": 1, "images": images})
				default:
					answer.exit = 1
				}
				return &answer
			}
			l := s.OpenShell(r)
			if !strings.Contains(l.Error, c.says) || (l.Rebuild == "workbench") != c.rebuild || l.Restart != c.restart {
				t.Fatalf("%+v", l)
			}
		})
	}
}

func TestWaking(t *testing.T) {
	starting := workbench("unknown")
	starting.Health = "starting"
	other := starting
	other.Name, other.Instance, other.Definition = "two", "boot-b", "def-2"
	s, h := local(t, starting, other)
	refs := []string{ref(t, s, "dev"), ref(t, s, "two")}
	if !s.Waking(refs) {
		t.Error("both have not answered")
	}
	h.before = func([]string) *result { r := fail("Broken"); return &r }
	if !s.Waking(refs) {
		t.Error("a failed check is no answer")
	}
	h.before = nil
	h.set(func() { h.vms[1].Health = "ok" })
	if s.Waking(refs) || !s.Waking(refs[:1]) {
		t.Error("one answered")
	}
	h.set(func() { h.vms[0].Instance = "boot-c" })
	if s.Waking(refs[:1]) {
		t.Error("another boot")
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
