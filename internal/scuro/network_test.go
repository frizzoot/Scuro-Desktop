package scuro

import (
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
		{Dest: "api.example.com:443", Result: "Request refused", Tone: "warning", Request: true},
		{Dest: "Invalid name", Result: "Unknown result", Tone: "warning"},
	} {
		got := a.Rows[i]
		got.Note, got.Count, got.Last = "", 0, 0
		if got != want {
			t.Errorf("%+v, want %+v", got, want)
		}
	}
	if last := h.calls[len(h.calls)-1]; !slices.Equal(last, []string{"net", "activity", "-json", "-instance", "boot", "@dev"}) {
		t.Errorf("%q", last)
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
