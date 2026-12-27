package scuro

import (
	"bytes"
	"encoding/json"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Draft is the policy of one machine, open for an edit. The document stays in
// Go. The page gets the rows that it can remove, in their original order.
type Draft struct {
	Error string `json:"error"`
	Token string `json:"token"`
	Label string `json:"label"`
	Name  string `json:"name"`
	// ReadOnly says why Desktop cannot edit this policy.
	ReadOnly string `json:"read_only"`
	// Live: the machine runs, so its CPUs and memory cannot change.
	Live bool `json:"live"`
	// SavedDiffers: the next start would use other rules than these.
	SavedDiffers bool `json:"saved_differs"`
	// CanFull: this Scuro accepts full access to any site.
	CanFull bool `json:"can_full_internet"`
	Rules

	gen  int
	id   identity
	text []byte
}

// PolicyEdits are the changes to a draft. Remove lists hold row numbers.
type PolicyEdits struct {
	CPUs     int  `json:"vcpus"`
	Memory   int  `json:"memory_mib"`
	HostExec bool `json:"host_exec"`

	RemoveInternet []int `json:"remove_internet"`
	RemoveRoutes   []int `json:"remove_routes"`
	RemoveListen   []int `json:"remove_listen"`

	AddInternet []NewInternet `json:"add_internet"`
	AddRoutes   []NewRoute    `json:"add_routes"`
	AddListen   []NewListen   `json:"add_listen"`
}

// NewInternet is a site or an address range, with its ports as text.
type NewInternet struct {
	Host     string `json:"host"`
	Ports    string `json:"ports"`
	ReadOnly bool   `json:"read_only"`
}

// noFull is the problem of full access to any site with an older Scuro.
const noFull = "This Scuro does not support full access to any website. Update Scuro on the host."

// rule is the entry in a policy, or a problem. canFull: this Scuro accepts
// full access to any site.
func (n NewInternet) rule(canFull bool) (map[string]any, string) {
	entry := map[string]any{"access": "full"}
	if n.ReadOnly {
		entry["access"] = "read_only"
	}
	ports := []int{}
	for _, word := range words(n.Ports) {
		port, err := strconv.Atoi(word)
		if err != nil {
			return nil, "Enter the ports of " + line(n.Host) + " as numbers, such as 80, 443."
		}
		ports = append(ports, port)
	}
	entry["ports"] = ports
	host := strings.ToLower(strings.TrimSpace(n.Host))
	if host == anySite && !n.ReadOnly && !canFull {
		return nil, noFull
	}
	if addr, err := netip.ParseAddr(host); err == nil && addr.Zone() == "" {
		host = netip.PrefixFrom(addr, addr.BitLen()).String()
	}
	r, err := netip.ParsePrefix(host)
	if err != nil {
		entry["host"] = host
		return entry, ""
	}
	if n.ReadOnly {
		return nil, "Read-only access needs a site name. Use full access for " + host + "."
	}
	entry["cidr"] = host
	if private(r) {
		entry["internal"] = true
	}
	return entry, ""
}

// NewRoute lets the machine connect to a port of another machine. The name
// VM.PEER is a machine on a paired host.
type NewRoute struct {
	To   string `json:"to"`
	Port int    `json:"port"`
}

// NewListen opens a port to machines, or to "host".
type NewListen struct {
	Port int    `json:"port"`
	From string `json:"from"`
}

// EditPolicy opens the policy of a machine for an edit: the rules in force
// while it runs, or the saved policy.
func (s *Session) EditPolicy(ref string) Draft {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return Draft{Error: problem.Message}
	}
	if !slices.Contains(id.actions, EditPolicy) {
		return Draft{Error: "Only the owner can edit the policy of a saved machine."}
	}
	d := c.draft(id)
	if d.Error != "" || d.ReadOnly != "" {
		return d
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return Draft{Error: "Another host was selected."}
	}
	s.draft = &d
	return d
}

func (c scope) draft(id identity) Draft {
	r := c.read("policy", "show", "-json", "@"+id.name)
	if problem := c.unchanged(id); problem != "" {
		return Draft{Error: problem}
	}
	var shown struct {
		Schema  int             `json:"schema_version"`
		Name    string          `json:"name"`
		Policy  json.RawMessage `json:"policy"`
		Running *bool           `json:"running"`
		Differs bool            `json:"saved_differs"`
	}
	if r.problem != "" || r.exit != 0 {
		return Draft{Error: "Desktop could not read this policy. An older Scuro does not support it. " + r.failure()}
	}
	if json.Unmarshal(r.stdout, &shown) != nil || shown.Schema != 1 || shown.Name != id.name || shown.Running == nil {
		return Draft{Error: incompatible}
	}
	rules, name, ok := readPolicy(shown.Policy)
	if !ok || name != id.name {
		return Draft{Error: incompatible}
	}
	d := Draft{Label: id.label, Name: id.name, Live: *shown.Running, SavedDiffers: shown.Differs, CanFull: c.has(fullInternet), Rules: rules, gen: c.gen, id: id, text: shown.Policy}
	d.Token = digest(id.ref, d.Live, d.SavedDiffers, string(d.text))
	if _, ok := d.open(); !ok {
		d.ReadOnly = "This policy has a format that this version of Desktop does not know. Edit it with scuro policy save and scuro policy apply."
	}
	return d
}

// decode reads a policy without a type, so that an edit keeps the fields that
// Desktop does not know. A result has the sections network and resources.
func decode(text []byte) (map[string]any, bool) {
	dec := json.NewDecoder(bytes.NewReader(text))
	dec.UseNumber() // a number keeps its digits
	var doc map[string]any
	if dec.Decode(&doc) != nil || doc["version"] != json.Number("1") {
		return nil, false
	}
	if doc["network"] == nil {
		doc["network"] = map[string]any{}
	}
	_, network := doc["network"].(map[string]any)
	_, resources := doc["resources"].(map[string]any)
	return doc, network && resources
}

// open decodes the document. It fails if a list that Desktop edits does not
// have one row for each entry on screen.
func (d Draft) open() (map[string]any, bool) {
	doc, ok := decode(d.text)
	if !ok {
		return nil, false
	}
	network := doc["network"].(map[string]any)
	count := func(names ...string) (n int) {
		for _, name := range names {
			list, _ := network[name].([]any)
			n += len(list)
		}
		return n
	}
	return doc, count("egress") == len(d.Egress) && count("listen") == len(d.Listen) && count(routeLists...) == len(d.Routes)
}

// routeLists are the lists behind Rules.Routes, in the same order.
var routeLists = []string{"routes", "remote", "host_services"}

// cut removes rows from lists that the page shows as one.
func cut(network map[string]any, rows []int, names ...string) {
	at := 0
	for _, name := range names {
		list, _ := network[name].([]any)
		kept := []any{}
		for _, entry := range list {
			if !slices.Contains(rows, at) {
				kept = append(kept, entry)
			}
			at++
		}
		put(network, name, kept)
	}
}

// put sets a list. Scuro leaves an empty one out.
func put(network map[string]any, name string, list []any) {
	if len(list) == 0 {
		delete(network, name)
	} else {
		network[name] = list
	}
}

func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

// joined adds callers to the rule that accepts the port already. Scuro
// allows one rule for each port.
func joined(listen any, n NewListen) bool {
	rules, _ := listen.([]any)
	for _, r := range rules {
		rule, _ := r.(map[string]any)
		from, ok := rule["from"].([]any)
		if ok && rule["port"] == json.Number(strconv.Itoa(n.Port)) {
			rule["from"] = callers(from, n.From)
			return true
		}
	}
	return false
}

func callers(from []any, more string) []any {
	for _, name := range words(strings.ToLower(more)) {
		if !slices.Contains(from, any(name)) {
			from = append(from, name)
		}
	}
	return from
}

// edited returns the document with the changes, or a problem. Scuro checks
// the values. Everything that is not named here stays as it is.
func (d Draft) edited(e PolicyEdits) ([]byte, string) {
	doc, ok := d.open()
	if !ok {
		return nil, incompatible
	}
	network, resources := doc["network"].(map[string]any), doc["resources"].(map[string]any)
	before, _ := json.Marshal(doc)
	if d.Live && (e.CPUs != d.CPUs || e.Memory != d.Memory) {
		return nil, "Stop the machine to change its CPUs or memory."
	}
	if e.CPUs != d.CPUs {
		resources["vcpus"] = e.CPUs
	}
	if e.Memory != d.Memory {
		resources["memory_mib"] = e.Memory
	}
	if e.HostExec != d.HostExec {
		network["host_exec"] = e.HostExec
	}
	cut(network, e.RemoveInternet, "egress")
	cut(network, e.RemoveRoutes, routeLists...)
	cut(network, e.RemoveListen, "listen")

	add := func(name string, entry map[string]any) {
		list, _ := network[name].([]any)
		put(network, name, append(list, entry))
	}
	for _, n := range e.AddInternet {
		entry, problem := n.rule(d.CanFull)
		if problem != "" {
			return nil, problem
		}
		add("egress", entry)
	}
	for _, n := range e.AddRoutes {
		// In a machine, NAME.scuro is a machine of this host.
		to := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(n.To)), ".scuro")
		if vm, peer, ok := strings.Cut(to, "."); ok {
			add("remote", map[string]any{"peer": peer, "vm": vm, "port": n.Port})
		} else {
			add("routes", map[string]any{"to": to, "port": n.Port})
		}
	}
	for _, n := range e.AddListen {
		if !joined(network["listen"], n) {
			add("listen", map[string]any{"port": json.Number(strconv.Itoa(n.Port)), "from": callers([]any{}, n.From)})
		}
	}
	after, err := json.Marshal(doc)
	switch {
	case err != nil:
		return nil, incompatible
	case bytes.Equal(before, after):
		return nil, "This edit changes nothing."
	}
	return append(after, '\n'), ""
}

var sharedRange = netip.MustParsePrefix("100.64.0.0/10")

// private reports a range that Scuro opens only with "internal". The review
// then shows it as a private network.
func private(p netip.Prefix) bool {
	return p.Addr().IsPrivate() || sharedRange.Contains(p.Addr())
}

// ReviewEdit previews the edited policy on its machine. Nothing changes and
// nothing is kept on the host.
func (s *Session) ReviewEdit(token string, e PolicyEdits) Comparison {
	s.mu.Lock()
	if s.draft == nil || s.draft.Token != token || s.draft.gen != s.gen || s.target == nil {
		s.mu.Unlock()
		return Comparison{Error: "This edit is no longer current. Open the policy again."}
	}
	d := *s.draft
	c := scope{s, s.gen, s.ctx, *s.target, s.features}
	s.mu.Unlock()
	text, problem := d.edited(e)
	if problem != "" {
		return Comparison{Error: problem}
	}
	// An edit of an older policy would undo the newer one.
	if now := c.draft(d.id); now.Error != "" {
		return Comparison{Error: now.Error}
	} else if now.Token != d.Token {
		return Comparison{Error: "The policy of " + d.Label + " changed since you opened this edit. Open the policy again."}
	}
	return s.keepReview(c, c.compare(d.id, source{text: text}))
}
