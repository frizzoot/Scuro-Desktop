package scuro

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestNetworkActivity(t *testing.T) {
	s, h := local(t, dev("boot"), stopped("web"))
	at := "2026-01-01T00:00:10Z"
	good := object{"schema_version": 1, "name": "dev", "supported": true, "instance": "boot", "since": at, "dropped": 0,
		"vm_events": object{"too_many_streams": 0, "rate_limited": 7, "malformed": 0},
		"entries": []object{
			{"host": "a.example\u202e.org", "port": 443, "kind": "failed", "code": "site_tls_failed", "count": 1, "last_seen": at},
			{"host": "2001:db8::1", "port": 443, "kind": "refused", "code": "address_not_allowed", "count": 1, "last_seen": at},
			{"host": "api.example.com", "port": 443, "kind": "request_refused", "code": "from_a_newer_scuro", "count": 1, "last_seen": at},
			{"host": "", "port": 443, "kind": "new", "code": "new", "count": 1, "last_seen": at},
		}}
	answer := reply(good)
	h.before = func(args []string) *result {
		if args[0] == "net" {
			return &answer
		}
		return nil
	}
	s.Overview()

	// Without the feature, the command does not run.
	if a := s.NetworkActivity(ref(t, s, "dev")); a.Error != nil || a.Missing == "" || h.count("net") != 0 {
		t.Fatalf("%+v", a)
	}
	h.set(func() { h.features = []string{netActivity} })
	s.Overview()
	a := s.NetworkActivity(ref(t, s, "dev"))
	if a.Error != nil || a.Missing != "" || len(a.Rows) != 4 || !slices.Equal(a.Events, []NetworkEvent{{"Too many new connections", 7}}) || a.Since != a.Rows[0].Last {
		t.Fatalf("%+v", a)
	}
	for i, want := range []NetworkActivityRow{
		{Dest: "a.example .org:443", Result: "TLS failed at the site", Tone: "error"},
		{Dest: "[2001:db8::1]:443", Result: "Address not allowed", Tone: "warning"},
		{Dest: "api.example.com:443", Result: "Request blocked", Tone: "warning", Request: true},
		{Dest: "Invalid name", Result: "Unknown result", Tone: "warning"},
	} {
		got := a.Rows[i]
		got.Site, got.Note, got.Count, got.Last = "", "", 0, 0
		if got != want {
			t.Errorf("%+v, want %+v", got, want)
		}
	}
	if !slices.ContainsFunc(h.calls, func(args []string) bool {
		return slices.Equal(args, []string{"net", "activity", "-json", "-instance", "boot", "@dev"})
	}) {
		t.Errorf("%q", h.calls)
	}
	if a := s.NetworkActivity(ref(t, s, "web")); a.Error == nil {
		t.Errorf("a stopped machine: %+v", a)
	}
	if a := s.NetworkActivity("other"); a.Error == nil || a.Error.Kind != kindGone {
		t.Errorf("%+v", a)
	}

	// Only an older service is a reason to show the old list. Each other
	// failure has its own message.
	old := reply(object{"schema_version": 1, "name": "dev", "supported": false})
	old.exit = 1
	other := func(key string, value any) result {
		next := object{}
		for k, v := range good {
			next[k] = v
		}
		next[key] = value
		return reply(next)
	}
	for name, c := range map[string]struct {
		r       result
		missing bool
		message string
	}{
		"old service":     {old, true, "older"},
		"stale instance":  {result{exit: 1, stderr: "Error: dev has restarted or was replaced since instance boot\n"}, false, "has restarted"},
		"no access":       {result{exit: 1, stderr: "Error: dev belongs to another user\n"}, false, "another user"},
		"timeout":         {result{problem: "Scuro did not respond in time."}, false, "in time"},
		"another boot":    {other("instance", "next"), false, incompatible},
		"another machine": {other("name", "web"), false, incompatible},
		"another version": {other("schema_version", 2), false, incompatible},
		"no list":         {other("entries", nil), false, incompatible},
		"not said":        {other("supported", nil), false, incompatible},
		"old, but exit 0": {other("supported", false), false, incompatible},
	} {
		answer = c.r
		a := s.NetworkActivity(ref(t, s, "dev"))
		got := a.Missing
		if a.Error != nil {
			got += a.Error.Message
		}
		if (a.Missing != "") != c.missing || (a.Error == nil) != c.missing || !strings.Contains(got, c.message) || len(a.Rows) != 0 {
			t.Errorf("%s: %+v %+v", name, a, a.Error)
		}
	}

	// A reply for a host that is not selected any more.
	h.before = func(args []string) *result {
		if args[0] == "net" {
			s.mu.Lock()
			s.gen++
			s.mu.Unlock()
			r := reply(good)
			return &r
		}
		return nil
	}
	if a := s.NetworkActivity(ref(t, s, "dev")); a.Error == nil || len(a.Rows) != 0 {
		t.Errorf("%+v", a)
	}
}

func TestReviewRule(t *testing.T) {
	s, h := local(t, dev("boot"))
	h.features, h.policy = []string{netActivity, allowRead}, devPolicy
	at := "2026-01-01T00:00:10Z"
	entry := func(host string, port int, code string, can bool) object {
		return object{"host": host, "port": port, "kind": "refused", "code": code, "count": 1, "last_seen": at, "last_seq": 7, "can_allow_read": can}
	}
	activity := object{"schema_version": 1, "name": "dev", "supported": true, "instance": "boot", "since": at, "epoch": "e", "seq": 9,
		"vm_events": object{}, "entries": []object{entry("files.example.org", 443, "no_rule", true), entry("-y", 443, "no_rule", true),
			entry("github.com", 22, "no_rule", false), entry("api.example.com", 443, "method_not_allowed", false), entry("other.example.org", 80, "no_rule", false)}}
	base, dry := strings.Repeat("a", 64), object{}
	var answer result
	var applied [][]string
	h.before = func(args []string) *result {
		var r result
		switch {
		case args[0] == "net":
			r = reply(activity)
		case !slices.Contains(args, "-allow-read"):
			return nil
		case slices.Contains(args, "-dry-run"):
			out := object{"schema_version": 1, "name": "dev", "dry_run": true, "live": true, "base": base,
				"changes": []string{"+ egress to files.example.org:443 (read-only)"}, "saved_changes": []string{}, "saved_differs": true}
			for k, v := range dry {
				out[k] = v
			}
			r = reply(out)
		default:
			applied = append(applied, args)
			r = answer
		}
		return &r
	}
	s.Overview()
	a := s.NetworkActivity(ref(t, s, "dev"))
	if a.Error != nil || a.Epoch != "e" || a.Seq != 9 || len(a.Rows) != 5 {
		t.Fatalf("%+v", a)
	}
	for i, want := range []struct{ read, full bool }{{true, false}, {}, {false, true}, {false, true}, {false, true}} {
		if r := a.Rows[i]; r.Read != want.read || r.Full != want.full || r.Seq != 7 || r.Site == "" {
			t.Errorf("%+v", r)
		}
	}
	// Only a row that Scuro offers can start a review.
	for _, site := range []string{"", "files.example.org:443", a.Rows[1].Site, a.Rows[2].Site, a.Rows[4].Site} {
		if c := s.ReviewRule(site, "read"); c.Error == "" || c.Token != "" {
			t.Errorf("%q: %+v", site, c)
		}
	}
	site := a.Rows[0].Site
	c := s.ReviewRule(site, "read")
	if c.Error != "" || c.Token == "" || c.Rule != "files.example.org:443" || c.Unclear || c.LiveOnly || len(c.Now) != 1 || len(c.Next) != 0 {
		t.Fatalf("%+v", c)
	}

	// The policy changes after the review: nothing is sent.
	base = strings.Repeat("b", 64)
	out := s.ApplyPolicy(c.Token)
	if out.Status != changed || out.Comparison == nil || strings.Contains(out.Message, "file") || len(applied) != 0 {
		t.Fatalf("%+v", out)
	}
	good := object{"schema_version": 1, "name": "dev", "dry_run": false, "live": true, "changes": []string{"+ egress"}, "closed": 0, "save_failed": false}
	answer = reply(good)
	out = s.ApplyPolicy(out.Comparison.Token)
	if out.Status != done || !strings.Contains(out.Message, "in force and saved") || len(applied) != 1 {
		t.Fatalf("%+v", out)
	}
	if want := []string{"policy", "apply", "-y", "-json", "-base", base, "-instance", "boot", "-allow-read", "files.example.org:443", "@dev"}; !slices.Equal(applied[0], want) {
		t.Fatalf("%q", applied[0])
	}

	failed := reply(object{"schema_version": 1, "name": "dev", "dry_run": false, "live": true, "changes": []string{"+ egress"}, "save_failed": true})
	failed.exit = 1
	for name, x := range map[string]struct {
		dry             object
		answer          result
		status, message string
	}{
		"live only":    {object{"live_only": true}, reply(good), done, "until the machine stops"},
		"next start":   {object{"changes": []string{}, "saved_changes": []string{"+ egress"}}, reply(object{"schema_version": 1, "name": "dev", "dry_run": false, "live": true, "changes": []string{}}), done, "saved for the next start"},
		"not saved":    {nil, failed, partial, "The saved policy did not change"},
		"no answer":    {nil, result{problem: "Scuro is still working on this request."}, unknown, "not confirmed"},
		"it restarted": {nil, result{exit: 1, stderr: "Error: dev has stopped, restarted or was replaced\n"}, rejected, "Nothing was applied"},
	} {
		dry, answer, applied = x.dry, x.answer, nil
		c := s.ReviewRule(site, "read")
		out := s.ApplyPolicy(c.Token)
		if out.Status != x.status || !strings.Contains(out.Message, x.message) || len(applied) != 1 || strings.Contains(out.Message, "example.org") {
			t.Errorf("%s: %+v %d", name, out, len(applied))
		}
		if again := s.ApplyPolicy(c.Token); again.Status != rejected || len(applied) != 1 {
			t.Errorf("%s: a review was sent twice", name)
		}
	}

	// Without the feature, no row offers it.
	h.set(func() { h.features = []string{netActivity} })
	s.Overview()
	if a := s.NetworkActivity(ref(t, s, "dev")); a.Rows[0].Read {
		t.Error("offered without the feature")
	}
	if c := s.ReviewRule(site, "read"); c.Error == "" {
		t.Error("an old list was accepted")
	}
}

func TestAllNetworkActivity(t *testing.T) {
	s, h := local(t, dev("boot"), stopped("web"))
	at := "2026-01-01T00:00:10Z"
	answer := reply(object{"schema_version": 1, "name": "dev", "supported": true, "instance": "boot", "since": at, "dropped": 0,
		"vm_events": object{}, "entries": []object{{"host": "files.example.org", "port": 443, "kind": "refused", "code": "no_rule", "can_allow_read": true, "count": 1, "last_seen": at}}})
	h.before = func(args []string) *result {
		if args[0] == "net" {
			return &answer
		}
		return nil
	}
	s.Overview()
	if a := s.AllNetworkActivity(); a.Missing == "" || h.count("net") != 0 {
		t.Fatalf("%+v", a)
	}
	h.set(func() { h.features = []string{netActivity, allowRead} })
	s.Overview()
	open := s.NetworkActivity(ref(t, s, "dev"))
	site := open.Rows[0].Site
	// Only the running machine is read, and the rules of the open list stay.
	a := s.AllNetworkActivity()
	if a.Missing != "" || len(a.Machines) != 1 || a.Machines[0].Ref != ref(t, s, "dev") || len(a.Machines[0].Rows) != 1 || a.Machines[0].Rows[0].Read || h.count("net") != 2 {
		t.Fatalf("%+v", a)
	}
	if _, ok := s.sites[site]; !ok {
		t.Error("the list of the open machine is gone")
	}
	answer = reply(object{"schema_version": 1, "name": "dev", "supported": true, "instance": "another"})
	if a := s.AllNetworkActivity(); len(a.Machines) != 1 || a.Machines[0].Problem == "" || a.Machines[0].Rows == nil {
		t.Errorf("%+v", a)
	}
}

// A window can close before its list is there. The late answer does not replace
// the list of the next window.
func TestLateNetworkActivity(t *testing.T) {
	s, h := local(t, dev("boot"))
	other := dev("boot2")
	other.Name = "other"
	h.vms = []fakeVM{dev("boot"), other}
	h.features = []string{netActivity, allowRead}
	started, release := make(chan bool), make(chan bool)
	h.before = func(args []string) *result {
		if args[0] != "net" {
			return nil
		}
		name, boot := "other", "boot2"
		if slices.Contains(args, "@dev") || slices.Contains(args, "boot") {
			name, boot = "dev", "boot"
			started <- true
			<-release
		}
		r := reply(object{"schema_version": 1, "name": name, "supported": true, "instance": boot, "since": "2026-01-01T00:00:10Z", "vm_events": object{}, "entries": []object{
			{"host": name + ".example.com", "port": 443, "kind": "refused", "code": "no_rule", "can_allow_read": true, "count": 1, "last_seen": "2026-01-01T00:00:10Z"}}})
		return &r
	}
	s.Overview()
	first, second := ref(t, s, "dev"), ref(t, s, "other")
	late := make(chan NetworkActivity)
	go func() { late <- s.NetworkActivity(first) }()
	<-started
	now := s.NetworkActivity(second)
	release <- true
	old := <-late
	if now.Error != nil || old.Error != nil || len(now.Rows) != 1 || len(old.Rows) != 1 {
		t.Fatalf("%+v\n%+v", now, old)
	}
	const stale = "no longer current"
	if s.sites[now.Rows[0].Site].id.ref != second || len(s.sites) != 1 {
		t.Errorf("%+v", s.sites)
	}
	if c := s.ReviewRule(now.Rows[0].Site, "read"); strings.Contains(c.Error, stale) {
		t.Errorf("%+v", c)
	}
	if c := s.ReviewRule(old.Rows[0].Site, "read"); !strings.Contains(c.Error, stale) || c.Token != "" {
		t.Errorf("%+v", c)
	}
}

func TestAllowAndBlockSites(t *testing.T) {
	s, w := windowsSession(t) // a review hands an edited policy to Scuro
	h := w.hosts["Ubuntu"]
	h.vms = []fakeVM{dev("boot")}
	h.features = []string{netActivity, allowRead}
	doc, _ := decode([]byte(devPolicy))
	doc["network"].(map[string]any)["egress"] = []object{
		{"host": "api.example.com", "ports": []int{80, 443}, "access": "read_only"},
		{"host": "files.example.com", "ports": []int{443}, "access": "full"},
		{"host": "*.debian.org", "ports": []int{443}, "access": "read_only"},
		{"cidr": "203.0.113.0/24", "ports": []int{443}, "access": "full"},
	}
	text, _ := json.Marshal(doc)
	h.policy = string(text)
	entry := func(host string, port int, kind, code string) object {
		return object{"host": host, "port": port, "kind": kind, "code": code, "count": 1, "last_seen": "2026-01-01T00:00:10Z"}
	}
	h.before = func(args []string) *result {
		if args[0] != "net" {
			return nil
		}
		r := reply(object{"schema_version": 1, "name": "dev", "supported": true, "instance": "boot", "since": "2026-01-01T00:00:10Z", "vm_events": object{}, "entries": []object{
			entry("api.example.com", 443, "opened", "opened"), entry("api.example.com", 443, "request_refused", "method_not_allowed"),
			entry("files.example.com", 443, "opened", "opened"), entry("files.example.com", 443, "request_refused", "method_not_allowed"),
			entry("deb.debian.org", 443, "opened", "opened"), entry("debian.org", 443, "opened", "opened"),
			entry("203.0.113.9", 443, "opened", "opened"), entry("198.51.100.7", 443, "refused", "address_not_allowed"),
			entry("10.0.0.7", 443, "refused", "address_not_allowed"), entry("github.com", 22, "refused", "no_rule"), entry("other.example.com", 443, "failed", "name_not_found"),
		}})
		return &r
	}
	s.Overview()
	a := s.NetworkActivity(ref(t, s, "dev"))
	if a.Error != nil || len(a.Rows) != 11 {
		t.Fatalf("%+v", a)
	}
	for i, want := range []struct{ full, block bool }{{false, true}, {true, false}, {false, true}, {}, {false, true}, {}, {false, true}, {true, false}, {}, {true, false}, {}} {
		if r := a.Rows[i]; r.Read || r.Full != want.full || r.Block != want.block {
			t.Errorf("%+v", r)
		}
	}
	if !strings.Contains(string(a.Rows[5].Note), "no longer allows") {
		t.Errorf("%+v", a.Rows[5])
	}
	for _, x := range []struct {
		row    int
		action string
	}{{0, "read"}, {0, ""}, {3, "full"}, {5, "block"}, {8, "full"}, {10, "full"}} {
		if c := s.ReviewRule(a.Rows[x.row].Site, x.action); c.Error == "" || c.Token != "" {
			t.Errorf("%+v: %+v", x, c)
		}
	}
	rules := func() string {
		doc, _ := decode([]byte(h.policy))
		text, _ := json.Marshal(doc["network"].(map[string]any)["egress"])
		return string(text)
	}
	before := h.policy
	const api, files, deb, addr = `{"access":"read_only","host":"api.example.com","ports":[80,443]}`, `{"access":"full","host":"files.example.com","ports":[443]}`,
		`{"access":"read_only","host":"*.debian.org","ports":[443]}`, `{"access":"full","cidr":"203.0.113.0/24","ports":[443]}`
	const api80 = `{"access":"read_only","host":"api.example.com","ports":[80]}`
	for _, x := range []struct {
		row          int
		action, wide string
		want         []string
	}{
		{0, "block", "", []string{api80, files, deb, addr}},
		{2, "block", "", []string{api, deb, addr}},
		{4, "block", "*.debian.org", []string{api, files, addr}},
		{6, "block", "203.0.113.0/24", []string{api, files, deb}},
		{1, "full", "", []string{api80, files, deb, addr, `{"access":"full","host":"api.example.com","ports":[443]}`}},
		{7, "full", "", []string{api, files, deb, addr, `{"access":"full","cidr":"198.51.100.7/32","ports":[443]}`}},
	} {
		h.policy = before
		c := s.ReviewRule(a.Rows[x.row].Site, x.action)
		if c.Error != "" || c.Token == "" || c.Rule != "" || (x.wide == "") != (len(c.Wide) == 0) || x.wide != "" && string(c.Wide[0]) != x.wide {
			t.Fatalf("%+v: %+v", x, c)
		}
		if h.policy != before {
			t.Fatal("a review changed the policy")
		}
		if out := s.ApplyPolicy(c.Token); out.Status != done || strings.Contains(out.Message, "example") {
			t.Fatalf("%+v: %+v", x, out)
		}
		if want := "[" + strings.Join(x.want, ",") + "]"; rules() != want {
			t.Errorf("%+v\n%s\n%s", x, rules(), want)
		}
	}
}
