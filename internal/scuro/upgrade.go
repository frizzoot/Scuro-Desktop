package scuro

import "encoding/json"

// Upgrades is the plan of scuro upgrade: each component of Scuro on this host, next
// to the one that would replace it. Desktop shows it and changes nothing.
type Upgrades struct {
	Outdated int       `json:"outdated"`
	Items    []Upgrade `json:"items"`
}

type Upgrade struct {
	Component displayText `json:"component"` // programs, kernel, images, gpu or machines
	Name      displayText `json:"name"`      // the hostname of a machine
	State     string      `json:"state"`
	Installed displayText `json:"installed"`
	Available displayText `json:"available"`
	Reason    displayText `json:"reason"`
	Action    displayText `json:"action"`
	// WaitsFor are the machines that must stop before this component can change.
	WaitsFor []displayText `json:"waits_for"`
	// NeedsRestart: the machine runs, and Scuro does not stop it by itself.
	NeedsRestart bool        `json:"needs_restart"`
	Command      displayText `json:"command"`
	Note         displayText `json:"note"`
	Ready        bool        `json:"ready"` // the upgrade can do it now
	// Rebuild is for an image of the isolated builder. It has its own review.
	Rebuild *Rebuild `json:"rebuild"`
}

// This does not ask kernel.org, so a refresh works without a network. It exits
// with this status when a component is out of date.
var upgradeCheck = []string{"upgrade", "-check", "-json", "-offline"}

const outdated = 3

func upgrades(r result) (*Upgrades, string) {
	var reply struct {
		Schema   int   `json:"schema_version"`
		UpToDate *bool `json:"up_to_date"`
		Upgrades
	}
	if r.problem == "" && r.exit == 2 {
		return nil, "This version of Scuro cannot compare its components. Update Scuro, then refresh."
	}
	if r.problem != "" || (r.exit != 0 && r.exit != outdated) || json.Unmarshal(r.stdout, &reply) != nil ||
		reply.Schema != 1 || reply.UpToDate == nil || *reply.UpToDate != (r.exit == 0) || reply.Items == nil {
		if r.exit == outdated {
			return nil, incompatible // it is no failure, so there is no text
		}
		return nil, r.failure()
	}
	old := 0
	for i := range reply.Items {
		u := &reply.Items[i]
		if u.Component == "" || u.Name == "" {
			return nil, incompatible
		}
		switch u.State {
		case "current":
		case "outdated":
			old++
		default:
			u.State = "unknown"
		}
		if u.Rebuild != nil && !u.Rebuild.complete() {
			u.Rebuild = nil
		}
	}
	if old != reply.Outdated || (old == 0) != *reply.UpToDate {
		return nil, incompatible
	}
	return &reply.Upgrades, ""
}

// OpenUpgrade opens scuro upgrade in a terminal. It shows the plan and asks
// before it changes anything. The window stays, so the result can be read.
func (s *Session) OpenUpgrade() Launch {
	c, problem := s.scope()
	if problem != nil {
		return Launch{Error: problem.Message}
	}
	return c.opened(c.target.staying("upgrade"), []string{"upgrade"})
}
