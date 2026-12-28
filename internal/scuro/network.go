package scuro

import (
	"encoding/json"
	"net"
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
	// Full: it needs full access, which only an edit of the policy gives.
	Full bool `json:"full"`
}

// site is a destination that ReviewRule can add. Its host stays as Scuro
// reported it.
type site struct {
	id   identity
	dest string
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
	"opened": {"Opened"},

	"address_not_allowed":         {"Address not allowed", "The program used an IP address that no rule has."},
	"budget_unknown":              {"Data budget unknown", "The service restarted during a budget period."},
	"budget_used":                 {"Data budget used up"},
	"inspection_off":              {"Inspection is off", "Read-only rules do not work on this host now."},
	"name_not_allowed":            {"Name not allowed", "The text is not a valid name, so Scuro did not keep it."},
	"networking_blocked":          {"Networking blocked by host controls"},
	"no_rule":                     {"No rule for this destination"},
	"port_blocked":                {"Port always blocked", "The machine cannot use another DNS server. No rule can open this port."},
	"port_not_in_rule":            {"Port not in the rule", "A rule has this name with other ports."},
	"resolves_to_blocked_address": {"Name leads to a blocked address", "A public name with a private address."},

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
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return NetworkActivity{Error: anotherHost()}
	}
	s.sites = sites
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
				all[i].Rows[j].Site, all[i].Rows[j].Read, all[i].Rows[j].Full = "", false, false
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

// ReviewRule previews read-only access to one refused site: for the rules in
// force, and for the next start. The page sends the reference of a row.
func (s *Session) ReviewRule(ref string) Comparison {
	s.mu.Lock()
	want, ok := s.sites[ref]
	s.mu.Unlock()
	if !ok {
		return Comparison{Error: "This list is no longer current. Refresh the network activity."}
	}
	c, id, problem := s.lookup(want.id.ref)
	if problem != nil {
		return Comparison{Error: problem.Message}
	}
	return s.keepReview(c, c.compare(id, source{read: want.dest}))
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

func (c scope) networkActivity(r result, id identity) (NetworkActivity, map[string]site, string) {
	var reply struct {
		Schema    int       `json:"schema_version"`
		Name      string    `json:"name"`
		Supported *bool     `json:"supported"`
		Instance  string    `json:"instance"`
		Since     time.Time `json:"since"`
		Epoch     string    `json:"epoch"`
		Seq       int64     `json:"seq"`
		Dropped   int       `json:"dropped"`
		Events    struct {
			Streams   int `json:"too_many_streams"`
			Rate      int `json:"rate_limited"`
			Malformed int `json:"malformed"`
		} `json:"vm_events"`
		Entries []netEntry `json:"entries"`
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
	out := NetworkActivity{Since: reply.Since.Unix(), Epoch: line(reply.Epoch), Seq: reply.Seq, Dropped: reply.Dropped, Rows: []NetworkActivityRow{}, Events: []NetworkEvent{}}
	sites := map[string]site{}
	for _, e := range reply.Entries {
		row := e.row()
		if e.Host != "" {
			row.Site = digest(id.ref, e.Host, e.Port)
		}
		if e.Read && c.has(allowRead) && siteName.MatchString(e.Host) {
			row.Read = true
			sites[row.Site] = site{id, net.JoinHostPort(e.Host, strconv.Itoa(e.Port))}
		}
		out.Rows = append(out.Rows, row)
	}
	for _, e := range []NetworkEvent{
		{"Too many open connections", reply.Events.Streams},
		{"Too many new connections", reply.Events.Rate},
		{"Malformed requests", reply.Events.Malformed},
	} {
		if e.Count != 0 {
			out.Events = append(out.Events, e)
		}
	}
	return out, sites, ""
}

func (e netEntry) row() NetworkActivityRow {
	words, ok := netResults[e.Code]
	if !ok {
		// A newer Scuro has more results.
		words[0] = map[string]string{"opened": "Opened", "refused": "Refused", "failed": "Failed", "request_refused": "Request refused"}[e.Kind]
		if words[0] == "" {
			words[0] = "Unknown result"
		}
	}
	row := NetworkActivityRow{Dest: "Invalid name", Result: words[0], Note: words[1], Tone: "warning",
		Request: e.Kind == "request_refused", Count: e.Count, Last: e.Last.Unix(), Seq: e.Seq}
	if e.Code == "no_rule" && e.Port == 22 {
		row.Full, row.Note = true, "Git over SSH and other SSH connections need full access."
	} else if e.Code == "method_not_allowed" {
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
