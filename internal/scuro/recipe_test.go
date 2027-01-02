package scuro

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const toolsPolicy = `{"version":1,"name":"debian-tools","image":{"name":"debian","min_tier":"native"},"resources":{"vcpus":4,"memory_mib":8192,"vault_mib":24576},
"network":{"egress":[{"host":"pypi.org","ports":[443],"access":"read_only"}],"listen":[{"port":22,"from":["host"]}],"secrets":[{"name":"hidden-key","hosts":["pypi.org"]}]}}`

func recipeFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "debian-tools.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRecipe(t *testing.T) {
	s, w := windowsSession(t)
	h := w.hosts["Ubuntu"]
	s.Overview()
	path := recipeFile(t, toolsPolicy)
	r := s.OpenRecipe(path)
	b, _ := json.Marshal(r)
	if r.Error != "" || !r.Valid || r.Ref == "" || r.Image != "debian" || !r.HostSSH || string(r.File) != path || r.CPUs != 4 || strings.Contains(string(b), "hidden") {
		t.Fatalf("%s", b)
	}
	// The file changes, then disappears. The machine gets the reviewed text.
	if err := os.WriteFile(path, []byte(strings.Replace(toolsPolicy, "read_only", "full", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	p := s.PreviewNew(form(r, "My Tools"))
	if p.Error != "" || p.Name != "my-tools" || p.Memory != 8192 || p.Egress[0] != "pypi.org port 443 (read-only)" || len(h.made) != 0 {
		t.Fatalf("%+v", p)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if out := s.Create(p.Token, true); out.Status != done || !slices.Equal(h.made, []string{toolsPolicy}) {
		t.Fatalf("%+v %q", out, h.made)
	}
	last := h.calls[len(h.calls)-1]
	if slices.Contains(last, "-image") || !slices.Equal(last[4:], []string{"-start", "-hostname", "my-tools", "--", "My Tools"}) {
		t.Fatalf("got %q", last)
	}
	noFiles(t, s)
	// The default is still the default.
	if p := preview(s, "Plain"); p.CPUs != 2 {
		t.Fatalf("%+v", p)
	}

	// A changed plan keeps the file for the second review.
	p = s.PreviewNew(form(s.OpenRecipe(recipeFile(t, toolsPolicy)), "Second"))
	h.set(func() { h.short = true })
	out := s.Create(p.Token, true)
	if out.Status != changed || len(h.made) != 1 {
		t.Fatalf("%+v", out)
	}
	if out = s.Create(out.Plan.Token, false); out.Status != done || len(h.made) != 2 || h.made[1] != toolsPolicy {
		t.Fatalf("%+v", out)
	}
	noFiles(t, s)
	if len(w.bad) != 0 {
		t.Fatal(w.bad)
	}
	s.Select(kindWSL, "Test Space é")
	s.Overview()
	if p := s.PreviewNew(form(r, "Other")); p.Error == "" {
		t.Fatal("a file survived the change of host")
	}
}

func TestRecipeWithoutImage(t *testing.T) {
	s, w := windowsSession(t)
	h := w.hosts["Ubuntu"]
	h.images = []object{{"name": "debian", "tier": "native"}, {"name": "broken", "error": "No signature"}, {"name": "-from"}, {"name": "web"}}
	s.Overview()
	r := s.OpenRecipe(recipeFile(t, strings.Replace(toolsPolicy, `"name":"debian",`, "", 1)))
	if r.Error != "" || r.Image != "" || len(r.Images) != 2 || r.Images[0].Name != "debian" || r.Images[1].Name != "web" {
		t.Fatalf("%+v", r)
	}
	for _, image := range []string{"", "broken", "-from", "other"} {
		n := form(r, "Box")
		n.Image = image
		if p := s.PreviewNew(n); p.Error == "" {
			t.Errorf("accepted the image %q", image)
		}
	}
	n := form(r, "Box")
	n.Image = "web"
	p := s.PreviewNew(n)
	if out := s.Create(p.Token, false); p.Image != "web" || out.Status != done {
		t.Fatalf("%+v %+v", p, out)
	}
	if last := h.calls[len(h.calls)-1]; !slices.Contains(last, "web") {
		t.Fatalf("got %q", last)
	}
}

func TestUnusableRecipe(t *testing.T) {
	s, _ := windowsSession(t)
	s.Overview()
	r := s.OpenRecipe(recipeFile(t, ""))
	if r.Error != "" || r.Valid || r.Ref != "" || !slices.Equal(r.Problems, texts("name: is required|gpu.mode:   bad")) {
		t.Fatalf("%+v", r)
	}
	if p := s.PreviewNew(form(r, "Box")); p.Error == "" {
		t.Fatal("used a file that is not valid")
	}
	for name, path := range map[string]string{
		"too large": recipeFile(t, strings.Repeat(" ", recipeLimit+1)), "could not read": t.TempDir(), "still exists": filepath.Join(t.TempDir(), "gone.json"),
	} {
		if r := s.OpenRecipe(path); !strings.Contains(r.Error, name) {
			t.Errorf("%s: %+v", name, r)
		}
	}
	noFiles(t, s)
}

// newHost has what New Machine offers.
func newHost(t *testing.T) (*Session, *fakeHost) {
	s, w := windowsSession(t)
	h := w.hosts["Ubuntu"]
	h.images = []object{
		{"name": "debian", "tier": "native", "needs_vault": true, "needs_login": true, "needs_sources": []string{"deb.debian.org", "snapshot.debian.org"}},
		{"name": "web"},
	}
	h.gpus = []object{
		{"addr": "0000:00:02.0", "id": "8086:3e92", "driver": "i915", "state": "unsupported"},
		{"addr": "0000:01:00.0", "id": "10de:2484", "state": "free"},
	}
	h.groups = []object{{"name": "work", "path": "/home/dev/.config/scuro/projects/work/scuro.json", "status": "Pass", "members": []object{}, "checks": []object{}}}
	h.files = map[string]string{"/etc/scuro/policies/web.json": strings.Replace(webPolicy, `"name":"debian",`, "", 1)}
	s.Overview()
	return s, h
}

func TestNewMachine(t *testing.T) {
	s, h := newHost(t)
	r := s.ReadRecipe("")
	if r.Error != "" || !r.Valid || r.File != "" || r.Image != "debian" || !r.HostSSH || r.CPUs != 2 || len(r.Images) != 2 || len(r.GPUs) != 1 {
		t.Fatalf("%+v", r)
	}
	n := form(r, "Box")
	n.Hostname, n.Project = " Lab ", s.Overview().Projects.List[0].Ref
	n.CPUs, n.Memory, n.Vault, n.Scratch = 4, 8192, 20480, 0
	n.Internet, n.Sites = "sites", []NewInternet{{Host: "pypi.org", Ports: "443", ReadOnly: true}, {Host: "deb.debian.org", Ports: "80 443"}}
	n.Sources, n.HostSSH, n.GPU = true, false, "0000:01:00.0"
	p := s.PreviewNew(n)
	if p.Error != "" || p.Name != "lab" || p.Project != "work" || p.CPUs != 4 || p.Vault != 20480 || p.GPU != "Card 0000:01:00.0, driver auto" ||
		!slices.Equal(p.Egress, texts("pypi.org port 443 (read-only)|deb.debian.org port 80, 443|snapshot.debian.org port 443 (read-only)")) ||
		len(p.Listen) != 0 || len(p.Warnings) != 1 || !strings.HasPrefix(p.Warnings[0], "SSH from this host is off") {
		t.Fatalf("%+v", p)
	}
	out := s.Create(p.Token, true)
	if out.Status != done || out.Name != "lab" || out.Message != "Box is running. It is in the project work." {
		t.Fatalf("%+v", out)
	}
	noFiles(t, s)
	last := h.calls[len(h.calls)-1]
	if !slices.Equal(last[4:], []string{"-image", "debian", "-project", "/home/dev/.config/scuro/projects/work/scuro.json", "-start", "-hostname", "lab", "--", "Box"}) {
		t.Fatalf("got %q", last)
	}
	// Only the settings of the form changed.
	want := strings.NewReplacer(`"vcpus":2,"memory_mib":2048,"vault_mib":6144,"scratch_mib":128`, `"vcpus":4,"memory_mib":8192,"vault_mib":20480`,
		`{"tpm":"required"}`, `{"kernel":"gpu","tpm":"required"}`, `{"mode":"none"}`, `{"card":"0000:01:00.0","driver":"auto","mode":"vfio"}`,
		`{"host":"deb.debian.org","ports":[443],"access":"read_only"}`, `{"host":"pypi.org","ports":[443],"access":"read_only"},{"host":"deb.debian.org","ports":[80,443],"access":"full"},{"host":"snapshot.debian.org","ports":[443],"access":"read_only"}`,
		`"listen":[{"port":22,"from":["host"]}],`, "").Replace(debianPolicy)
	if !equal(t, h.made[0], want) {
		t.Fatalf("got  %s\nwant %s", h.made[0], want)
	}
}

// Full access to any site needs a Scuro with the feature. The review says what
// it allows, and a change of a machine can take it back.
func TestFullInternet(t *testing.T) {
	s, h := newHost(t)
	r := s.ReadRecipe("")
	n := form(r, "Box")
	n.Internet, n.Sources = "full", true
	if p := s.PreviewNew(n); r.CanFull || p.Error == "" || !strings.Contains(p.Error, "Update Scuro") {
		t.Fatalf("an older Scuro: %+v", p)
	}
	h.set(func() { h.features = []string{"internet.full"} })
	s.Overview()
	r = s.ReadRecipe("")
	n = form(r, "Box")
	if p := s.PreviewNew(n); !r.CanFull || p.FullInternet {
		t.Fatalf("the policy as it is: %+v", p)
	}
	n.Internet = "web"
	if p := s.PreviewNew(n); p.Error != "" || p.FullInternet {
		t.Fatalf("read-only: %+v", p)
	}
	n.Internet, n.Sources = "full", true
	p := s.PreviewNew(n)
	if p.Error != "" || !p.FullInternet || len(p.Warnings) != 0 || !slices.Equal(p.Egress, texts("Any public site port 22, 80, 443")) {
		t.Fatalf("%+v", p)
	}
	if out := s.Create(p.Token, false); out.Status != done {
		t.Fatalf("%+v", out)
	}
	if !strings.Contains(h.made[0], `"egress":[{"access":"full","host":"*","ports":[22,80,443]}]`) {
		t.Fatal(h.made[0])
	}
}

// Full access replaces the rules for the Internet. The rules for the host and
// other machines stay, and the form can show both.
func TestFullInternetKeepsRoutes(t *testing.T) {
	s, h := newHost(t)
	h.set(func() { h.features = []string{"internet.full"} })
	s.Overview()
	const network = `{"version":1,"name":"debian-tools","image":{"name":"debian","min_tier":"native"},"resources":{"vcpus":2,"memory_mib":2048},
"network":{"egress":[%s],"routes":[{"to":"db","port":5432}],"remote":[{"peer":"lab","vm":"model","port":8080}],"host_services":[{"port":1234}]}}`
	const private = `{"cidr":"10.0.0.0/8","ports":[443],"access":"full","internal":true}`
	r := s.OpenRecipe(recipeFile(t, fmt.Sprintf(network, private)))
	routes := texts("db port 5432|model on lab port 8080|This host port 1234")
	if !slices.Equal(r.Egress, texts("10.0.0.0/8 port 443 (private network)")) || !slices.Equal(r.Routes, routes) {
		t.Fatalf("%+v", r)
	}
	n := form(r, "Box")
	n.Internet = "full"
	p := s.PreviewNew(n)
	if p.Error != "" || !p.FullInternet || !slices.Equal(p.Egress, texts("Any public site port 22, 80, 443")) || !slices.Equal(p.Routes, routes) {
		t.Fatalf("%+v", p)
	}
	if out := s.Create(p.Token, false); out.Status != done {
		t.Fatalf("%+v", out)
	}
	if want := fmt.Sprintf(network, `{"access":"full","host":"*","ports":[22,80,443]}`); !equal(t, h.made[0], want) {
		t.Fatalf("got  %s\nwant %s", h.made[0], want)
	}
}

// Each way to write full access to any site needs the feature. Read-only
// access to any site and full access to one site do not.
func TestFullInternetNeedsTheFeature(t *testing.T) {
	doc, _ := json.Marshal(json.RawMessage(debianPolicy))
	rules, _, ok := readPolicy(doc)
	if !ok {
		t.Fatal("the policy cannot be read")
	}
	for _, c := range []struct {
		site   NewInternet
		refuse bool
	}{
		{NewInternet{Host: "*", Ports: "443"}, true},
		{NewInternet{Host: " * ", Ports: "8443"}, true},
		{NewInternet{Host: "*", Ports: "443", ReadOnly: true}, false},
		{NewInternet{Host: "example.com", Ports: "443"}, false},
	} {
		for _, can := range []bool{false, true} {
			want := ""
			if c.refuse && !can {
				want = noFull
			}
			r := Recipe{Document: Document{Rules: rules}, CanFull: can, text: doc}
			n := form(r, "Box")
			n.Internet, n.Sites = "sites", []NewInternet{c.site}
			if _, problem := r.with(n, Image{}); problem != want {
				t.Errorf("new machine, %+v, feature %v: %q", c.site, can, problem)
			}
			d := Draft{Rules: rules, CanFull: can, text: doc}
			if _, problem := d.edited(PolicyEdits{CPUs: d.CPUs, Memory: d.Memory, HostExec: d.HostExec, AddInternet: []NewInternet{c.site}}); problem != want {
				t.Errorf("edit, %+v, feature %v: %q", c.site, can, problem)
			}
		}
	}
}

func equal(t *testing.T, a, b string) bool {
	t.Helper()
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		t.Fatal("not JSON")
	}
	return reflect.DeepEqual(x, y)
}

func TestNewMachineNeeds(t *testing.T) {
	s, h := newHost(t)
	r := s.ReadRecipe("")
	n := form(r, "Box")
	// The standard policy of this host misses one site of the image.
	if p := s.PreviewNew(n); len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "needs snapshot.debian.org,") {
		t.Fatalf("%+v", p)
	}
	n.Internet = "web"
	if p := s.PreviewNew(n); len(p.Warnings) != 0 || !slices.Equal(p.Egress, texts("Any public site port 80, 443 (read-only)")) {
		t.Fatalf("%+v", p)
	}
	n.Internet = "none"
	if p := s.PreviewNew(n); len(p.Egress) != 0 || !strings.Contains(p.Warnings[0], "needs deb.debian.org and snapshot.debian.org,") {
		t.Fatalf("%+v", p)
	}
	// Another image has other needs.
	n.Image, n.Vault = "web", 0
	if p := s.PreviewNew(n); p.Error != "" || p.Image != "web" || p.Vault != 0 || len(p.Warnings) != 0 {
		t.Fatalf("%+v", p)
	}
	for want, change := range map[string]func(*NewMachine){
		"no longer open": func(n *NewMachine) { n.Ref = "other" },
		"at least one":   func(n *NewMachine) { n.Internet = "sites" },
		"as numbers":     func(n *NewMachine) { n.Internet, n.Sites = "sites", []NewInternet{{Host: "a.com", Ports: "x"}} },
		"hostname":       func(n *NewMachine) { n.Hostname = "-from" },
		"project":        func(n *NewMachine) { n.Project = "/etc" },
		"GPU":            func(n *NewMachine) { n.GPU = "0000:09:00.0" },
		"image":          func(n *NewMachine) { n.Image = "other" },
	} {
		n := form(r, "Box")
		change(&n)
		if p := s.PreviewNew(n); !strings.Contains(p.Error, want) {
			t.Errorf("%s: %+v", want, p)
		}
	}
	// Scuro refuses a value. The answer names it without the private file.
	n = form(r, "Box")
	n.CPUs = 99
	h.before = func(args []string) *result {
		var out result
		switch path := args[len(args)-1]; {
		case args[0] == "create":
			out = fail(args[3] + ": resources.vcpus: 99 is outside 1-64")
		case args[0] == "policy" && args[1] == "check":
			out = reply(object{"schema_version": 1, "files": []object{{"file": path, "valid": false, "error": path + ": policy is not valid:\n  resources.vcpus: 99 is outside 1-64"}}})
			out.exit = 1
		default:
			return nil
		}
		return &out
	}
	if p := s.PreviewNew(n); p.Error != "Scuro cannot use these settings." || !slices.Equal(p.Problems, texts("resources.vcpus: 99 is outside 1-64")) {
		t.Fatalf("%+v", p)
	}
	noFiles(t, s)
	if h.count("create") != 0 {
		t.Fatal("a preview created a machine")
	}
}

func TestNewMachineFromList(t *testing.T) {
	s, h := newHost(t)
	ref := s.Overview().Inventory.Policies[0].Ref
	r := s.ReadRecipe(ref)
	// The policy names no image, so the image with its name is used.
	if r.Error != "" || r.Image != "web" || r.File != "/etc/scuro/policies/web.json" {
		t.Fatalf("%+v", r)
	}
	p := s.PreviewNew(form(r, "Site"))
	if out := s.Create(p.Token, false); out.Status != done || !equal(t, h.made[0], h.files["/etc/scuro/policies/web.json"]) {
		t.Fatalf("%+v %+v", p, out)
	}
	if r := s.ReadRecipe("other"); r.Error == "" {
		t.Fatal("opened a file that is not in the list")
	}
	h.before = func(args []string) *result {
		if args[0] == "policy" {
			r := fail("No policy debian.json")
			return &r
		}
		return nil
	}
	if r := s.ReadRecipe(""); r.Error != "No policy debian.json" || r.Ref != "" {
		t.Fatalf("%+v", r)
	}
}

func TestGraphics(t *testing.T) {
	const gpu = `{"boot":{"kernel":"gpu","tpm":"required"},"gpu":{"mode":"vfio","card":"auto","driver":"auto","vram_wipe":"required"}}`
	system := Image{Name: "debian", Vault: true}
	for _, c := range []struct {
		card  string
		image Image
		from  string
		want  string
	}{
		{"none", system, gpu, `{"boot":{"tpm":"required"},"gpu":{"mode":"none"}}`},
		{"0000:01:00.0", system, gpu, strings.Replace(gpu, `"auto"`, `"0000:01:00.0"`, 1)},
		{"0000:01:00.0", system, `{}`, `{"boot":{"kernel":"gpu"},"gpu":{"mode":"vfio","card":"0000:01:00.0","driver":"auto"}}`},
		{"0000:01:00.0", Image{Name: "cuda"}, `{"gpu":{"mode":"vfio","devices":["0000:02:00.0"]}}`, `{"gpu":{"mode":"vfio","card":"0000:01:00.0"}}`},
	} {
		var doc map[string]any
		if err := json.Unmarshal([]byte(c.from), &doc); err != nil {
			t.Fatal(err)
		}
		graphics(doc, c.card, c.image)
		if got, _ := json.Marshal(doc); !equal(t, string(got), c.want) {
			t.Errorf("%s from %s: %s", c.card, c.from, got)
		}
	}
}

func TestHostSSH(t *testing.T) {
	s, _ := newHost(t)
	n := func(r Recipe, on bool) NewMachine {
		n := form(r, "Box")
		n.HostSSH = on
		return n
	}
	with := func(listen string) Recipe {
		return s.OpenRecipe(recipeFile(t, strings.Replace(toolsPolicy, `[{"port":22,"from":["host"]}]`, listen, 1)))
	}
	// Other callers and other ports keep their access.
	if p := s.PreviewNew(n(with(`[{"port":22,"from":["web","host"]},{"port":80,"from":["host"]}]`), false)); !slices.Equal(p.Listen, texts("Port 22 from web|Port 80 from this host")) {
		t.Fatalf("%+v", p)
	}
	r := with(`[{"port":22,"from":["web"]}]`)
	if p := s.PreviewNew(n(r, true)); r.HostSSH || !slices.Equal(p.Listen, texts("Port 22 from web, this host")) {
		t.Fatalf("%+v", p)
	}
	if p := s.PreviewNew(n(with(`[]`), true)); !slices.Equal(p.Listen, texts("Port 22 from this host")) {
		t.Fatalf("%+v", p)
	}
}
