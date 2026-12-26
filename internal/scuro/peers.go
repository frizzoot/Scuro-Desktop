package scuro

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// Peer is another Scuro host that this one is paired with. Scuro keeps the
// list. An entry is trust, not proof that the other host answers.
type Peer struct {
	Ref  string      `json:"ref"` // of this key: a replaced host gets another one
	Name displayText `json:"name"`
	// Address is how this host connects to the other one, as USER@HOST. It is
	// empty if only the other host can connect.
	Address     displayText `json:"address"`
	Fingerprint displayText `json:"fingerprint"` // its start, as scuro peer id shows it
	Paired      int64       `json:"paired"`

	name string
}

// These are the rules of Scuro. The first one keeps a name apart from an option.
var (
	peerName    = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,29}[a-z0-9])?$`)
	fingerprint = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func peers(r result) ([]Peer, string) {
	var reply struct {
		Schema int `json:"schema_version"`
		Peers  []struct {
			Name        string    `json:"name"`
			Address     string    `json:"address"`
			Fingerprint string    `json:"fingerprint"`
			Paired      time.Time `json:"paired_at"`
		} `json:"peers"`
	}
	if r.problem != "" || r.exit != 0 || json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Peers == nil {
		return nil, r.failure()
	}
	list := []Peer{}
	for _, p := range reply.Peers {
		if !peerName.MatchString(p.Name) || !fingerprint.MatchString(p.Fingerprint) {
			return nil, incompatible
		}
		row := Peer{
			Ref: digest("peer", p.Name, p.Fingerprint), name: p.Name, Name: displayText(p.Name),
			Address: displayText(line(strings.TrimPrefix(p.Address, "ssh://"))),
		}
		for i := 0; i < 24; i += 4 {
			row.Fingerprint += displayText(" " + p.Fingerprint[i:i+4])
		}
		row.Fingerprint = row.Fingerprint[1:]
		if !p.Paired.IsZero() {
			row.Paired = p.Paired.Unix()
		}
		list = append(list, row)
	}
	return list, ""
}

// addPeers puts the paired hosts next to the lists of the report, which does
// not have them.
func (inv *Inventory) addPeers(list []Peer, problem string) {
	inv.Peers = list
	inv.Summary = append(inv.Summary, Summary{Resource: "Peers", Complete: problem == "", Scope: "Host", Problem: displayText(problem)})
}

// CheckPeer asks Scuro to connect to a paired host once. Scuro checks the key
// of the host that answers. Nothing changes on either host.
func (s *Session) CheckPeer(ref string) Check {
	s.mu.Lock()
	c, problem := s.selected()
	name := s.peers[ref]
	s.mu.Unlock()
	if problem != nil {
		return Check{Message: problem.Message}
	}
	if name == "" {
		return Check{Message: "This paired host changed since the last read. Refresh, then try again."}
	}
	r := c.s.exec(c.ctx, probeLimit, c.target.scuro("peer", "ping", name))
	if r.problem == "" && r.exit == 0 {
		return Check{OK: true, Message: name + " answered with the key that this host trusts."}
	}
	return Check{Message: r.failure()}
}
