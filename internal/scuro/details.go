package scuro

import (
	"encoding/json"
	"strings"
)

// Details is the display model of one VM's policy. The secret names, the
// policy document and its hashes stay behind.
type Details struct {
	Error *Problem `json:"error"`
	// Live: these are the rules of the running VM. Otherwise they are the
	// ones saved for its next start.
	Live bool `json:"live"`
	// NextStart compares the rules in force with the saved ones: "same",
	// "different", or "unknown" when Scuro did not report both.
	NextStart string        `json:"next_start"`
	Changes   []displayText `json:"saved_changes"`

	Disk     displayText   `json:"disk"`
	GPU      displayText   `json:"gpu_mode"`
	Volumes  []displayText `json:"volumes"`
	Egress   []displayText `json:"egress"`
	Full     bool          `json:"full_internet"`
	Routes   []displayText `json:"routes"`
	Listen   []displayText `json:"listen"`
	HostExec bool          `json:"host_exec"`
	Budget   []displayText `json:"budget"`
	Resets   displayText   `json:"budget_resets"`

	Channel  displayText `json:"secure_channel"`
	EndToEnd displayText `json:"end_to_end"`
	Scratch  displayText `json:"scratch_encryption"`
	Vault    displayText `json:"vault_seal"`
	TPM      displayText `json:"boot_tpm"`
	Rollback displayText `json:"rollback"`
	Denied   []Denied    `json:"denied"`

	// Copy is how Scuro can copy files now, or "" if the policy allows no copies.
	Copy string `json:"copy"`
}

// Denied is one recent refusal. The guest chose the destination text.
type Denied struct {
	At     int64       `json:"at"`
	Kind   displayText `json:"kind"`
	Dest   displayText `json:"dest"`
	Reason displayText `json:"reason"`
}

// Details reads the policy of one VM. It then reads the list again, because
// the reply names a hostname and not a boot.
func (s *Session) Details(ref string) Details {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return Details{Error: problem}
	}
	d, failure := details(c.read("info", "-json", "@"+id.name), id.name)
	now, _, unread := c.find(id.name)
	switch {
	case !c.current():
		return Details{Error: &Problem{kindGone, "Another host was selected."}}
	case unread != "":
		return Details{Error: &Problem{kindRetry, unread}}
	case now == nil:
		return Details{Error: &Problem{kindGone, id.label + " is no longer listed on this host."}}
	case now.ref != ref:
		return Details{Error: &Problem{kindGone, id.label + " restarted or was replaced."}}
	case failure != "":
		return Details{Error: &Problem{kindRetry, failure}}
	}
	d.Copy = c.copyWay(*now, d.HostExec)
	return d
}

func details(r result, name string) (Details, string) {
	var reply struct {
		Schema int    `json:"schema_version"`
		Name   string `json:"name"`
		Info   *struct {
			Live  *bool  `json:"live"`
			Hash  string `json:"policy_hash"`
			Saved string `json:"saved_policy_hash"`
			Details
		} `json:"info"`
	}
	if r.problem != "" || r.exit != 0 || json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 ||
		reply.Name != name || reply.Info == nil || reply.Info.Live == nil {
		return Details{}, r.failure()
	}
	d := reply.Info.Details
	d.Error, d.Live, d.NextStart = nil, *reply.Info.Live, "unknown"
	for i, change := range d.Changes {
		if sign, text, ok := strings.Cut(string(change), " "); ok && len(sign) == 1 {
			d.Changes[i] = displayText(sign + " " + unnamed(text))
		}
	}
	if reply.Info.Hash != "" && reply.Info.Saved != "" {
		d.NextStart = "different"
		if reply.Info.Hash == reply.Info.Saved {
			d.NextStart = "same"
		}
	}
	return d, ""
}
