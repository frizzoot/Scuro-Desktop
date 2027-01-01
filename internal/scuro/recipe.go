package scuro

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
)

// recipeLimit is the largest policy that Scuro accepts.
const recipeLimit = 64 << 10

// standard is the policy of a new machine when the user names none. Scuro
// uses the same one.
const standard = "debian"

// Recipe is the policy that a new machine starts from: the standard one, one
// of the policy list, or a file that the user picked, such as one from
// Scuro.io. The session keeps the text, so a later change of the file has no
// effect.
type Recipe struct {
	Document
	// Image is the image that the policy leads to, or "".
	Image   string `json:"image"`
	HostSSH bool   `json:"host_ssh"` // the host can log in on port 22
	// CanFull: this Scuro accepts full access to any site.
	CanFull bool `json:"can_full_internet"`
	// CanShell: this Scuro can open a shell in a machine without SSH.
	CanShell bool `json:"can_shell"`
	// Images and GPUs are the choices on this host. A GPU that Scuro does not
	// support is not one of them.
	Images []Image `json:"images"`
	GPUs   []GPU   `json:"gpus"`

	gen      int
	text     []byte
	standard bool
}

// NewMachine is the form for a new machine. A setting with the value of the
// recipe leaves the policy as it is.
type NewMachine struct {
	Ref      string `json:"ref"` // of the recipe
	Label    string `json:"label"`
	Hostname string `json:"hostname"` // empty: Scuro makes one from the label
	Project  string `json:"project"`  // a reference, or empty
	Image    string `json:"image"`

	CPUs    int `json:"vcpus"`
	Memory  int `json:"memory_mib"`
	Vault   int `json:"vault_mib"`
	Scratch int `json:"scratch_mib"`

	Internet string        `json:"internet"` // policy, none, web, full or sites
	Sites    []NewInternet `json:"sites"`
	// Sources adds the sites that the image installs from.
	Sources bool   `json:"sources"`
	HostSSH bool   `json:"host_ssh"`
	GPU     string `json:"gpu"` // policy, none or the address of a card
}

// origin is what a new machine is made from. Without a text, that is the
// standard policy.
type origin struct {
	src     source
	image   string // if the policy does not name it
	project Project
}

// flags hands the origin to scuro create. Call remove when the command has
// exited.
func (c scope) flags(from origin) (flags []string, remove func(), problem string) {
	remove = func() {}
	if from.src.text != nil {
		path := ""
		if path, remove, problem = c.share(from.src); problem != "" {
			return nil, nil, problem
		}
		flags = append(flags, "-from", path)
	}
	if from.image != "" {
		flags = append(flags, "-image", from.image)
	}
	if from.project.path != "" {
		flags = append(flags, "-project", from.project.path)
	}
	return flags, remove, ""
}

func noRecipe(problem string) Recipe { return Recipe{Document: Document{Error: problem}} }

// ReadRecipe opens a policy of the list for a new machine, or the standard one
// without a reference. It creates nothing.
func (s *Session) ReadRecipe(ref string) Recipe {
	if ref == "" {
		c, problem := s.scope()
		if problem != nil {
			return noRecipe(problem.Message)
		}
		return s.prepare(c, c.shown(standard), standard, true)
	}
	c, file, problem := s.file(ref)
	if problem != nil {
		return noRecipe(problem.Message)
	}
	return s.prepare(c, c.document(ref, file), strings.TrimSuffix(path.Base(file), ".json"), false)
}

// OpenRecipe reads a file that the user picked in the system dialog, and
// shows what Scuro makes of it. It creates nothing.
func (s *Session) OpenRecipe(file string) Recipe {
	c, problem := s.scope()
	if problem != nil {
		return noRecipe(problem.Message)
	}
	text, reason := readText(file)
	if reason != "" {
		return noRecipe(reason)
	}
	shared, remove, reason := c.share(source{text: text})
	if reason != "" {
		return noRecipe(reason)
	}
	defer remove()
	d := c.document("file", shared)
	if d.Error == "" {
		d.File, d.text = displayText(line(file)), text
	}
	return s.prepare(c, d, "", false)
}

// prepare keeps d for the previews of a new machine. For a policy that names no
// image, Scuro uses the image with the name of the policy.
func (s *Session) prepare(c scope, d Document, name string, standard bool) Recipe {
	r := Recipe{Document: d, Images: []Image{}, GPUs: []GPU{}, CanFull: c.has(fullInternet), CanShell: c.has(execTerminal), gen: c.gen, text: d.text, standard: standard}
	if d.Error != "" || !d.Valid {
		return r
	}
	var doc policyDocument
	if json.Unmarshal(r.text, &doc) != nil {
		return noRecipe(incompatible)
	}
	r.Ref, r.Image, r.HostSSH = digest("recipe", string(r.text)), line(doc.Image.Name), doc.hostSSH()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return noRecipe("Another host was selected.")
	}
	r.Images = append(r.Images, s.images...)
	for _, g := range s.gpus {
		// Scuro refuses to start a machine with such a card.
		if g.State != "unsupported" {
			r.GPUs = append(r.GPUs, g)
		}
	}
	if r.Image == "" && (standard || slices.ContainsFunc(s.images, named(name))) {
		r.Image = name
	}
	s.recipe = &r
	return r
}

func named(name string) func(Image) bool {
	return func(i Image) bool { return string(i.Name) == name }
}

// image is an installed image of the last read. An unknown one has no needs.
func (c scope) image(name string) Image {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if i := slices.IndexFunc(c.s.images, named(name)); i >= 0 {
		return c.s.images[i]
	}
	return Image{Name: displayText(name)}
}

func (p policyDocument) hostSSH() bool {
	for _, l := range p.Network.Listen {
		if l.Port == 22 && slices.Contains(l.From, "host") {
			return true
		}
	}
	return false
}

// unreached are the sites that the image installs from and that the policy
// does not reach.
func (p policyDocument) unreached(image Image) []string {
	out := []string{}
	for _, site := range image.Sources {
		reached := false
		for _, e := range p.Network.Egress {
			reached = reached || (e.Host == string(site) || e.Host == anySite) && slices.Contains(e.Ports, 443)
		}
		if !reached {
			out = append(out, string(site))
		}
	}
	return out
}

// unmet are the needs of the image that Scuro does not check in a preview.
func unmet(image Image, policy []byte) (out []string) {
	var p policyDocument
	if json.Unmarshal(policy, &p) != nil {
		return nil
	}
	if sites := p.unreached(image); len(sites) > 0 {
		out = append(out, "The image "+string(image.Name)+" installs its system on the first start. It needs "+strings.Join(sites, " and ")+", but this machine cannot reach them.")
	}
	if image.Login && !p.hostSSH() {
		out = append(out, "SSH from this host is off, so you cannot open a terminal in this machine.")
	}
	if image.SSH == noSSH && !image.Ends && !p.Network.HostExec {
		out = append(out, "The image "+string(image.Name)+" has no SSH server, and this policy does not allow commands from this host. You cannot open a shell in this machine or copy files.")
	}
	return out
}

// with returns the policy of the recipe with the settings of the form, or a
// problem. Scuro checks the values. Everything else stays as it is.
func (r Recipe) with(n NewMachine, image Image) ([]byte, string) {
	doc, ok := decode(r.text)
	if !ok {
		return nil, incompatible
	}
	before, _ := json.Marshal(doc)
	resources, network := doc["resources"].(map[string]any), doc["network"].(map[string]any)
	set := func(name string, now, was int) {
		if now != was && now == 0 {
			delete(resources, name)
		} else if now != was {
			resources[name] = now
		}
	}
	set("vcpus", n.CPUs, r.CPUs)
	set("memory_mib", n.Memory, r.Memory)
	set("vault_mib", n.Vault, r.Vault)
	set("scratch_mib", n.Scratch, r.Scratch)
	if n.Vault == 0 && r.Vault != 0 {
		delete(resources, "vault_seal")
	}

	egress, _ := network["egress"].([]any)
	switch n.Internet {
	case "policy":
	case "none":
		egress = nil
	case "web":
		egress = []any{map[string]any{"host": anySite, "ports": []int{80, 443}, "access": "read_only"}}
	case "full":
		if !r.CanFull {
			return nil, noFull
		}
		// The ports of scuro policy new -network web-full.
		egress = []any{map[string]any{"host": anySite, "ports": []int{22, 80, 443}, "access": "full"}}
	case "sites":
		egress = nil
		for _, site := range n.Sites {
			entry, problem := site.rule(r.CanFull)
			if problem != "" {
				return nil, problem
			}
			egress = append(egress, entry)
		}
		if len(egress) == 0 {
			return nil, "Add at least one site, or select another Internet setting."
		}
	default:
		return nil, incompatible
	}
	put(network, "egress", egress)
	if n.Sources {
		var p policyDocument
		if text, err := json.Marshal(doc); err != nil || json.Unmarshal(text, &p) != nil {
			return nil, incompatible
		}
		for _, site := range p.unreached(image) {
			egress = append(egress, map[string]any{"host": site, "ports": []int{443}, "access": "read_only"})
		}
		put(network, "egress", egress)
	}
	if n.HostSSH != r.HostSSH {
		login(network, n.HostSSH)
	}
	if n.GPU != "policy" {
		if n.GPU != "none" && !slices.ContainsFunc(r.GPUs, func(g GPU) bool { return string(g.Addr) == n.GPU }) {
			return nil, "This GPU is no longer in the list. Open the form again."
		}
		graphics(doc, n.GPU, image)
	}
	after, err := json.Marshal(doc)
	if err != nil {
		return nil, incompatible
	}
	if bytes.Equal(before, after) {
		return r.text, ""
	}
	return append(after, '\n'), ""
}

// login opens port 22 to this host, or closes it.
func login(network map[string]any, on bool) {
	rules, _ := network["listen"].([]any)
	if on {
		if !joined(rules, NewListen{22, "host"}) {
			rules = append(rules, map[string]any{"port": json.Number(strconv.Itoa(22)), "from": []any{"host"}})
		}
		put(network, "listen", rules)
		return
	}
	kept := []any{}
	for _, entry := range rules {
		rule, _ := entry.(map[string]any)
		if from, ok := rule["from"].([]any); ok && rule["port"] == json.Number("22") {
			from = slices.DeleteFunc(from, func(name any) bool { return name == "host" })
			if len(from) == 0 {
				continue
			}
			rule["from"] = from
		}
		kept = append(kept, entry)
	}
	put(network, "listen", kept)
}

// graphics gives the machine one card, or none.
func graphics(doc map[string]any, card string, image Image) {
	section := func(name string) map[string]any {
		if old, ok := doc[name].(map[string]any); ok {
			return old
		}
		return map[string]any{}
	}
	gpu, boot := section("gpu"), section("boot")
	if card == "none" {
		if gpu["mode"] == "vfio" && boot["kernel"] == "gpu" {
			delete(boot, "kernel")
		}
		doc["gpu"] = map[string]any{"mode": "none"}
		return
	}
	doc["gpu"] = gpu
	delete(gpu, "devices")
	gpu["mode"], gpu["card"] = "vfio", card
	// The system image of Scuro has no driver of its own. The driver comes
	// from a volume that belongs to the GPU kernel.
	if image.Name == standard && image.Boot != "disk" && image.Vault {
		boot["kernel"], doc["boot"] = "gpu", boot
		if gpu["driver"] == nil {
			gpu["driver"] = "auto"
		}
	}
}

// PreviewNew shows the machine that Scuro would create from the form. It
// changes nothing.
func (s *Session) PreviewNew(n NewMachine) Plan {
	s.mu.Lock()
	c, problem := s.selected()
	r, project := s.recipe, s.projects[n.Project]
	s.mu.Unlock()
	if problem != nil {
		return Plan{Error: problem.Message}
	}
	name := strings.ToLower(strings.TrimSpace(n.Hostname))
	switch {
	case r == nil || r.Ref != n.Ref || r.gen != c.gen:
		return Plan{Error: "This policy is no longer open. Select it again."}
	case n.Image != r.Image && !slices.ContainsFunc(r.Images, named(n.Image)), !validOperand(n.Image):
		return Plan{Error: "Select an installed image for this machine."}
	case name != "" && !hostname.MatchString(name):
		return Plan{Error: "Enter a hostname of at most 63 letters from a to z, digits and hyphens. It starts with a letter."}
	case n.Project != "" && project.path == "":
		return Plan{Error: "This project is no longer in the list. Refresh and select it again."}
	}
	text, reason := r.with(n, c.image(n.Image))
	if reason != "" {
		return Plan{Error: reason}
	}
	from := origin{src: source{text: text}, project: project}
	var doc policyDocument
	if json.Unmarshal(text, &doc) != nil {
		return Plan{Error: incompatible}
	}
	if doc.Image.Name != n.Image {
		from.image = n.Image
	}
	if r.standard && bytes.Equal(text, r.text) {
		from.src.text = nil // Scuro reads the same policy itself
	}
	return s.propose(c, n.Label, name, from)
}

func readText(path string) (text []byte, problem string) {
	const failed = "Desktop could not read this file. Check that it still exists and that your account can open it."
	// Do not wait for a pipe or a device.
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return nil, failed
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, failed
	}
	defer f.Close()
	if text, err = io.ReadAll(io.LimitReader(f, recipeLimit+1)); err != nil {
		return nil, failed
	}
	if len(text) > recipeLimit {
		return nil, "This file is too large for a policy. The limit is 64 KiB."
	}
	return text, ""
}
