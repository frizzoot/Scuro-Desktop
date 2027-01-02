package scuro

import (
	"slices"
	"strings"
	"testing"
)

const labKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestPeers(t *testing.T) {
	s, w := windowsSession(t)
	h := w.hosts["Ubuntu"]
	h.peers = []object{
		{"name": "lab", "address": "ssh://agent@10.0.0.21", "fingerprint": labKey, "paired_at": "2026-11-15T00:00:00Z"},
		{"name": "laptop", "fingerprint": strings.Repeat("f", 64), "paired_at": "0001-01-01T00:00:00Z"},
	}
	list := s.Overview().Inventory.Peers
	if len(list) != 2 || list[0].Name != "lab" || list[0].Address != "agent@10.0.0.21" || list[0].Paired != 1794700800 ||
		list[0].Fingerprint != "0123 4567 89ab cdef 0123 4567" || list[1].Address != "" || list[1].Paired != 0 {
		t.Fatalf("%+v", list)
	}
	lab := list[0].Ref
	if c := s.CheckPeer(lab); !c.OK || !strings.HasPrefix(c.Message, "lab answered") {
		t.Fatalf("%+v", c)
	}
	if last := h.calls[len(h.calls)-1]; !slices.Equal(last, []string{"peer", "ping", "lab"}) {
		t.Fatalf("%q", last)
	}
	if c := s.CheckPeer("lab"); c.OK || c.Message == "" || h.count("peer") != 2 {
		t.Fatalf("a name from the page reached Scuro: %+v", c)
	}
	h.before = func(args []string) *result {
		if args[0] == "peer" && args[1] == "ping" {
			return &result{exit: 1, stderr: "Error: Cannot reach lab: connection refused\n    Hint: Check the SSH service\n"}
		}
		return nil
	}
	if c := s.CheckPeer(lab); c.OK || c.Message != "Cannot reach lab: connection refused. Check the SSH service" {
		t.Fatalf("%+v", c)
	}
	h.before = nil

	// Another key is another host, also with the same name.
	h.set(func() { h.peers[0]["fingerprint"] = strings.Repeat("a", 64) })
	if now := s.Overview().Inventory.Peers; now[0].Ref == lab {
		t.Fatal("a replaced host kept its reference")
	}
	if c := s.CheckPeer(lab); c.OK || !strings.Contains(c.Message, "changed since the last read") {
		t.Fatalf("%+v", c)
	}
	s.Select(kindWSL, "Test Space é")
	if c := s.CheckPeer(lab); c.OK || len(w.bad) != 0 {
		t.Fatalf("%+v %q", c, w.bad)
	}
}

func TestPeerReplies(t *testing.T) {
	for _, reply := range []string{
		`{`, `{"schema_version":1}`, `{"schema_version":1,"peers":null}`, `{"schema_version":2,"peers":[]}`,
		`{"schema_version":1,"peers":[{"name":"-as","fingerprint":"` + labKey + `"}]}`,
		`{"schema_version":1,"peers":[{"name":"lab","fingerprint":"short"}]}`,
	} {
		if list, problem := peers(result{stdout: []byte(reply)}); list != nil || problem == "" {
			t.Errorf("accepted %s", reply)
		}
	}
	if list, problem := peers(result{stdout: []byte(`{"schema_version":1,"peers":[]}`)}); list == nil || problem != "" {
		t.Error("an empty list means that no host is paired")
	}
}
