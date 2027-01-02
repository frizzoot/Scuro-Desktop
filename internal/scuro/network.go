package scuro

import (
	"encoding/json"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The features of a Scuro that records network activity, and that can add one
// read-only rule.
const (
	netActivity = "net.activity"
	allowRead   = "policy.allow.read"
)

// NetworkActivity is what one boot of a machine did on the network. The guest
// chose the names in it, so they never go into a log, a message or a setting.
type NetworkActivity struct {
	Error *Problem `json:"error"`
	// Missing says why there is no record: this Scuro, or its running service,
	// is older. Details.Denied has the recent refusals then. It stays empty for
	// every other error.
	Missing string `json:"missing"`
	Since   int64  `json:"since"`
	// Epoch and Seq are a place in the record. A row with a higher Seq in the
	// same epoch is newer.
	Epoch string `json:"epoch"`
	Seq   int64  `json:"seq"`
	// Dropped counts the rows that Scuro removed to make space.
	Dropped int                  `json:"dropped"`
	Rows    []NetworkActivityRow `json:"rows"`
	// Events are refusals without a destination.
	Events []NetworkEvent `json:"events"`
}

// NetworkActivityRow is one destination with one result.
type NetworkActivityRow struct {
	// Site is the same for all rows with this destination, or empty.
	Site   string      `json:"site"`
	Dest   displayText `json:"dest"`
	Result string      `json:"result"`
	Note   string      `json:"note"`
	Tone   string      `json:"tone"` // ok, warning or error
	// Request: the row counts HTTP requests on open connections.
	Request bool  `json:"request"`
	Count   int   `json:"count"`
	Last    int64 `json:"last"`
	Seq     int64 `json:"seq"`
	// Read: ReviewRule can review a read-only rule for it.
	Read bool `json:"read"`
	// Full: ReviewRule can review full access, because less is not enough.
	Full bool `json:"full"`
	// Block: a rule allows it now, and ReviewRule can review its end.
	Block bool `json:"block"`
}

// site is a destination that ReviewRule can allow or block. Its host stays as
// Scuro reported it. Each flag is an action that a row offers.
type site struct {
	id                identity
	host              string
	port              int
	read, full, block bool
}

// siteName is the form of a host in a rule. Scuro checks it in full.
var siteName = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_.-]{0,251}[a-z0-9])?$`)

// NetworkEvent is one kind of refusal with its count.
type NetworkEvent struct {
	Text  string `json:"text"`
	Count int    `json:"count"`
}

// netResults are the words for the results of Scuro, with a note where the
// words alone do not say what to do.
var netResults = map[string][2]string{
	"opened": {"Allowed"},

	"address_not_allowed":         {"Address not allowed", "The program used an IP address that no rule allows."},
	"budget_unknown":              {"Data budget unknown", "The service restarted during a budget period."},
	"budget_used":                 {"Data budget used up"},
	"inspection_off":              {"Inspection is off", "Read-only rules do not work on this host now."},
	"name_not_allowed":            {"Name not allowed", "The text is not a valid name, so Scuro did not keep it."},
	"networking_blocked":          {"Network block is active"},
	"no_rule":                     {"No rule for this destination"},
	"port_blocked":                {"Port always blocked", "The machine cannot use another DNS server. No rule can open this port."},
	"port_not_in_rule":            {"Port not in the rule", "A rule allows this name only on other ports."},
	"resolves_to_blocked_address": {"Name resolves to a blocked address", "The public name resolves to a private address."},

	"connect_failed":   {"Could not connect", "The policy allows it, but the site did not answer."},
	"guest_tls_failed": {"TLS failed in the machine", "The program does not accept the certificate of Scuro, which read-only access needs."},
	"name_not_found":   {"Name not found", "DNS has no address for this name."},
	"site_tls_failed":  {"TLS failed at the site", "The certificate of the site is not valid, or its TLS is too old."},

	"credential_refused":  {"Credential not sent", "A stored secret needs TLS and its own header."},
	"method_not_allowed":  {"Method not allowed", "Read-only access does not allow this request. A git clone over HTTPS and most APIs need full access."},
	"policy_changed":      {"Policy changed", "The rule was removed while the connection was open."},
	"request_limit":       {"Too many requests"},
	"request_not_allowed": {"Request not allowed"},
}

// NetworkActivity reads the record of the boot on screen. Nothing changes.
func (s *Session) NetworkActivity(ref string) NetworkActivity {
	s.mu.Lock()
	s.reads++
	read := s.reads
	s.mu.Unlock()
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return NetworkActivity{Error: problem}
	}
	if !c.has(netActivity) {
		return NetworkActivity{Missing: noActivity}
	}
	if (id.state != "running" && id.state != "paused") || !machineID.MatchString(id.boot) {
		return NetworkActivity{Error: &Problem{kindRetry, "Scuro records network activity only while a machine runs."}}
	}
	a, sites, failure := c.activityOf(id)
	switch {
	case !c.current():
		return NetworkActivity{Error: anotherHost()}
	case failure != "":
		return NetworkActivity{Error: &Problem{kindRetry, failure}}
	}
	c.offer(id, a.Rows, sites)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return NetworkActivity{Error: anotherHost()}
	}
	// A slow answer for a window that is closed does not replace the list of
	// the next one.
	if s.reads == read {
		s.sites = sites
	}
	return a
}

const noActivity = "This version of Scuro does not record network activity. That needs Scuro v0.1.0-alpha.3 on the host."

func (c scope) activityOf(id identity) (NetworkActivity, map[string]site, string) {
	return c.networkActivity(c.read("net", "activity", "-json", "-instance", id.boot, "@"+id.name), id)
}

// AllActivity is the network activity of all running machines of this account.
// It only informs: a rule needs the list of one machine.
type AllActivity struct {
	Missing  string            `json:"missing"`
	Machines []MachineActivity `json:"machines"`
}

// MachineActivity is the part of one machine. Problem says why it has no rows.
type MachineActivity struct {
	Ref     string               `json:"ref"`
	Problem string               `json:"problem"`
	Rows    []NetworkActivityRow `json:"rows"`
}

// AllNetworkActivity reads the record of each machine of the latest read. A
// machine that fails does not hide the others.
func (s *Session) AllNetworkActivity() AllActivity {
	none := AllActivity{Machines: []MachineActivity{}}
	c, problem := s.scope()
	if problem != nil {
		none.Missing = problem.Message
		return none
	}
	if !c.has(netActivity) {
		none.Missing = noActivity
		return none
	}
	var ids []identity
	s.mu.Lock()
	for _, id := range s.ids {
		// Another user's machine has no actions, and Scuro refuses to read it.
		if (id.state == "running" || id.state == "paused") && len(id.actions) != 0 && machineID.MatchString(id.boot) {
			ids = append(ids, id)
		}
	}
	s.mu.Unlock()
	slices.SortFunc(ids, func(a, b identity) int { return strings.Compare(a.name, b.name) })
	all := make([]MachineActivity, len(ids))
	missing := make([]string, len(ids))
	slots := make(chan struct{}, 4) // each read is a process on the host
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			a, _, failure := c.activityOf(id)
			all[i], missing[i] = MachineActivity{Ref: id.ref, Problem: failure, Rows: a.Rows}, a.Missing
			if all[i].Rows == nil {
				all[i].Rows = []NetworkActivityRow{}
			}
			for j := range all[i].Rows { // no rule starts from here
				r := &all[i].Rows[j]
				r.Site, r.Read, r.Full, r.Block = "", false, false, false
			}
		})
	}
	wg.Wait()
	if !c.current() {
		none.Missing = anotherHost().Message
		return none
	}
	for _, text := range missing {
		if text != "" { // the service is the same for all
			none.Missing = text
			return none
		}
	}
	return AllActivity{Machines: all}
}

// offer compares the rows with the active rules. It keeps full access only
// where it is missing, and finds the sites that a rule allows. Without a
// policy that Desktop can edit, there is neither.
func (c scope) offer(id identity, rows []NetworkActivityRow, sites map[string]site) {
	var egress []any
	known := false
	if slices.Contains(id.actions, EditPolicy) && slices.ContainsFunc(rows, func(r NetworkActivityRow) bool { return r.Full || r.Block }) {
		if d := c.draft(id); d.Error == "" && d.ReadOnly == "" && d.Live {
			doc, _ := d.open()
			egress, _ = doc["network"].(map[string]any)["egress"].([]any)
			known = true
		}
	}
	for i := range rows {
		r := &rows[i]
		at := sites[r.Site]
		allowed, full := false, false
		for _, e := range egress {
			if covers, _ := matches(e, at.host, at.port); covers {
				allowed = true
				full = full || e.(map[string]any)["access"] != "read_only"
			}
		}
		if r.Block && known && !allowed {
			r.Note = "The policy no longer allows this."
		}
		r.Full = r.Full && known && !full
		r.Block = r.Block && allowed
		at.read, at.full, at.block = at.read || r.Read, at.full || r.Full, at.block || r.Block
		if at.host != "" {
			sites[r.Site] = at
		}
	}
}

// matches reports if a rule of a policy covers a destination, and if it covers
// no other name or address. It follows the router of Scuro: a name matches
// only names, and an address only ranges.
func matches(rule any, host string, port int) (covers, exact bool) {
	e, _ := rule.(map[string]any)
	ports, _ := e["ports"].([]any)
	if host == "" || !slices.Contains(ports, any(json.Number(strconv.Itoa(port)))) {
		return false, false
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		text, _ := e["cidr"].(string)
		prefix, err := netip.ParsePrefix(text)
		return err == nil && prefix.Contains(addr.Unmap()), err == nil && prefix.IsSingleIP()
	}
	name, _ := e["host"].(string)
	name = strings.ToLower(name)
	if name == host {
		return true, true
	}
	suffix, ok := strings.CutPrefix(name, "*")
	return ok && (suffix == "" || strings.HasPrefix(suffix, ".") && strings.HasSuffix(host, suffix)), false
}

// close takes the port out of the rules that cover a destination. A rule
// without a port goes. wide are the closed rules that allow other sites too.
// With exact, those stay.
func (at site) close(network map[string]any, exact bool) (wide []displayText, changed bool) {
	list, _ := network["egress"].([]any)
	kept := []any{}
	for _, rule := range list {
		covers, only := matches(rule, at.host, at.port)
		if !covers || exact && !only {
			kept = append(kept, rule)
			continue
		}
		changed = true
		e := rule.(map[string]any)
		if !only {
			name, _ := e["host"].(string)
			cidr, _ := e["cidr"].(string)
			wide = append(wide, displayText(line(name+cidr)))
		}
		ports := slices.DeleteFunc(slices.Clone(e["ports"].([]any)), func(p any) bool { return p == any(json.Number(strconv.Itoa(at.port))) })
		if len(ports) != 0 {
			e["ports"] = ports
			kept = append(kept, e)
		}
	}
	put(network, "egress", kept)
	return wide, changed
}

// reviewSite previews full access to one site, or its end, as an edit of the
// active policy.
func (c scope) reviewSite(at site, block bool) Comparison {
	d := c.draft(at.id)
	if d.Error != "" || d.ReadOnly != "" {
		return Comparison{Error: d.Error + d.ReadOnly}
	}
	doc, ok := d.open()
	if !ok || !d.Live {
		return Comparison{Error: incompatible}
	}
	network := doc["network"].(map[string]any)
	wide, changed := at.close(network, !block)
	if block && !changed {
		return Comparison{Error: "The policy no longer allows this site. Refresh the network activity."}
	}
	if !block {
		entry, problem := NewInternet{Host: at.host, Ports: strconv.Itoa(at.port)}.rule(d.CanFull)
		if problem != "" {
			return Comparison{Error: problem}
		}
		list, _ := network["egress"].([]any)
		put(network, "egress", append(list, entry))
	}
	text, err := json.Marshal(doc)
	if err != nil {
		return Comparison{Error: incompatible}
	}
	r := c.compare(at.id, source{text: append(text, '\n')})
	r.Wide, r.ReplacesSaved = wide, d.SavedDiffers
	return r
}

// ReviewRule previews one change for a site in the list, for the active rules
// and for the next start: read-only access ("read"), full access ("full") or
// none ("block"). The page sends the reference of a row.
func (s *Session) ReviewRule(ref, action string) Comparison {
	offers := func(at site) bool {
		return map[string]bool{"read": at.read, "full": at.full, "block": at.block}[action]
	}
	s.mu.Lock()
	want := s.sites[ref]
	if s.live != nil && !offers(want) { // the row can be in Live View
		want = s.live.sites[ref]
	}
	s.mu.Unlock()
	if !offers(want) {
		return Comparison{Error: "This list is no longer current. Refresh the network activity."}
	}
	c, id, problem := s.lookup(want.id.ref)
	if problem != nil {
		return Comparison{Error: problem.Message}
	}
	want.id = id
	if action != "read" {
		return s.keepReview(c, c.reviewSite(want, action == "block"))
	}
	return s.keepReview(c, c.compare(id, source{read: net.JoinHostPort(want.host, strconv.Itoa(want.port))}))
}

// netEntry is one row of scuro net activity.
type netEntry struct {
	Host  string    `json:"host"`
	Port  int       `json:"port"`
	Kind  string    `json:"kind"`
	Code  string    `json:"code"`
	Count int       `json:"count"`
	Last  time.Time `json:"last_seen"`
	Seq   int64     `json:"last_seq"`
	Read  bool      `json:"can_allow_read"`
}

// netRecord is the record of one boot, in scuro net activity and scuro watch.
type netRecord struct {
	Instance string    `json:"instance"`
	Since    time.Time `json:"since"`
	Epoch    string    `json:"epoch"`
	Seq      int64     `json:"seq"`
	Dropped  int       `json:"dropped"`
	Events   struct {
		Streams   int `json:"too_many_streams"`
		Rate      int `json:"rate_limited"`
		Malformed int `json:"malformed"`
	} `json:"vm_events"`
	Entries []netEntry `json:"entries"`
}

func (c scope) networkActivity(r result, id identity) (NetworkActivity, map[string]site, string) {
	var reply struct {
		Schema    int    `json:"schema_version"`
		Name      string `json:"name"`
		Supported *bool  `json:"supported"`
		netRecord
	}
	if r.problem != "" || json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Name != id.name || reply.Supported == nil {
		return NetworkActivity{}, nil, r.failure()
	}
	if r.exit == 1 && !*reply.Supported {
		return NetworkActivity{Missing: "The running Scuro service is older than the installed Scuro. It records network activity after its next restart."}, nil, ""
	}
	if r.exit != 0 || !*reply.Supported || reply.Instance != id.boot || reply.Entries == nil {
		return NetworkActivity{}, nil, r.failure()
	}
	a, sites := c.activity(reply.netRecord, id)
	return a, sites, ""
}

// activity makes the rows of a record, and the destinations that a rule can name.
func (c scope) activity(rec netRecord, id identity) (NetworkActivity, map[string]site) {
	out := NetworkActivity{Since: rec.Since.Unix(), Epoch: line(rec.Epoch), Seq: rec.Seq, Dropped: rec.Dropped, Rows: []NetworkActivityRow{}, Events: []NetworkEvent{}}
	sites := map[string]site{}
	for _, e := range rec.Entries {
		row := e.row()
		if e.Host != "" {
			row.Site = digest(id.ref, e.Host, e.Port)
			addr, err := netip.ParseAddr(e.Host)
			if err == nil && e.Code == "address_not_allowed" {
				row.Full = addr.IsGlobalUnicast() && !private(netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
			}
			if err == nil || siteName.MatchString(e.Host) {
				sites[row.Site] = site{id: id, host: e.Host, port: e.Port}
				row.Block = e.Kind == "opened"
			} else {
				row.Full = false
			}
		}
		if e.Read && c.has(allowRead) && siteName.MatchString(e.Host) {
			row.Read = true
		}
		out.Rows = append(out.Rows, row)
	}
	for _, e := range []NetworkEvent{
		{"Too many open connections", rec.Events.Streams},
		{"Too many new connections", rec.Events.Rate},
		{"Malformed requests", rec.Events.Malformed},
	} {
		if e.Count != 0 {
			out.Events = append(out.Events, e)
		}
	}
	return out, sites
}

func (e netEntry) row() NetworkActivityRow {
	words, ok := netResults[e.Code]
	if !ok {
		// A newer Scuro has more results.
		words[0] = map[string]string{"opened": "Allowed", "refused": "Blocked", "failed": "Failed", "request_refused": "Request blocked"}[e.Kind]
		if words[0] == "" {
			words[0] = "Unknown result"
		}
	}
	row := NetworkActivityRow{Dest: "Invalid name", Result: words[0], Note: words[1], Tone: "warning",
		Request: e.Kind == "request_refused", Count: e.Count, Last: e.Last.Unix(), Seq: e.Seq}
	if e.Code == "no_rule" && e.Port == 22 {
		row.Full, row.Note = true, "Git over SSH and other SSH connections need full access."
	} else if e.Code == "method_not_allowed" || e.Code == "no_rule" && e.Port != 443 {
		// Read-only access works only with TLS on port 443.
		row.Full = true
	}
	if e.Host != "" {
		row.Dest = displayText(line(net.JoinHostPort(e.Host, strconv.Itoa(e.Port))))
	}
	switch e.Kind {
	case "opened":
		row.Tone = "ok"
	case "failed":
		row.Tone = "error"
	}
	return row
}
