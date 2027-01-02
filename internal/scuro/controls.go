package scuro

import (
	"encoding/json"
	"slices"
)

// controlJSON is the feature of a Scuro whose block and pause commands give a
// structured result.
const controlJSON = "control.json"

// Controls are the holds on all running machines of this account. What the
// account asked for and what is in force are separate, because the
// root user of the host can hold them too.
type Controls struct {
	Network  bool `json:"network"`  // this account blocked networking
	Machines bool `json:"machines"` // this account paused its machines
	// Releasing: a resume did not finish. Networking stays blocked.
	Releasing    bool `json:"releasing"`
	HostNetwork  bool `json:"host_network"` // root did
	HostMachines bool `json:"host_machines"`
	Blocked      bool `json:"blocked"` // networking is blocked now, for any reason
	// Fixed: Scuro cannot keep a change, so it accepts none.
	Fixed   bool         `json:"fixed"`
	Problem displayText  `json:"problem"`
	List    []Controlled `json:"list"`
}

// Controlled is one running or paused machine of this account.
type Controlled struct {
	Name  displayText `json:"name"`
	State string      `json:"state"`
	// Held: it ran before the pause of all machines, so the end of the pause
	// resumes it.
	Held    bool        `json:"held"`
	GPU     bool        `json:"gpu"`
	Problem displayText `json:"problem"`
}

// controlReply is what scuro control status prints. A change has it in control.
type controlReply struct {
	Schema      int         `json:"schema_version"`
	All         *bool       `json:"all"`
	Network     bool        `json:"network"`
	VMs         bool        `json:"vms"`
	Releasing   bool        `json:"releasing"`
	HostNetwork bool        `json:"host_network"`
	HostVMs     bool        `json:"host_vms"`
	Blocked     *bool       `json:"traffic_blocked"`
	Durable     bool        `json:"durable"`
	Problem     displayText `json:"problem"`
	VM          []struct {
		Name    displayText `json:"name"`
		State   string      `json:"state"`
		Resumes bool        `json:"resumes"`
		GPU     bool        `json:"gpu"`
		Problem displayText `json:"problem"`
	} `json:"vm"`
}

func (r controlReply) valid() bool { return r.All != nil && !*r.All && r.Blocked != nil }

func controls(r result) (*Controls, string) {
	var reply controlReply
	if r.problem != "" || r.exit != 0 || json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || !reply.valid() {
		return nil, r.failure()
	}
	out := &Controls{Network: reply.Network, Machines: reply.VMs, Releasing: reply.Releasing, HostNetwork: reply.HostNetwork, HostMachines: reply.HostVMs,
		Blocked: *reply.Blocked, Fixed: !reply.Durable, Problem: reply.Problem, List: []Controlled{}}
	for _, v := range reply.VM {
		out.List = append(out.List, Controlled{v.Name, knownState(v.State), v.Resumes, v.GPU, v.Problem})
	}
	return out, ""
}

// A control is one change for all machines of this account.
type control struct {
	args []string
	id   string // the action in the reply
	done string
}

var controlActions = map[string]control{
	"block":   {[]string{"control", "network", "block"}, "network-block", "The network of your machines is blocked."},
	"restore": {[]string{"control", "network", "restore"}, "network-restore", "Your network block ended."},
	"pause":   {[]string{"control", "vms", "pause"}, "vms-pause", "Your machines are paused."},
	"resume":  {[]string{"control", "vms", "resume"}, "vms-resume", "Your machines are no longer paused."},
}

// Control blocks or restores the networking of all machines of this account,
// or pauses or resumes them. The question on screen replaces the one of Scuro.
func (s *Session) Control(action string) Outcome {
	what, ok := controlActions[action]
	if !ok {
		return refuse(&Problem{kindRetry, "Desktop does not have this action."})
	}
	c, problem := s.scope()
	if problem != nil {
		return refuse(problem)
	}
	if !c.has(controlJSON) {
		return refuse(&Problem{kindRetry, "This version of Scuro cannot do this from Desktop. Update Scuro, then try again."})
	}
	if busy := c.begin("all machines"); busy != nil {
		return refuse(busy)
	}
	return what.outcome(c.write(append(slices.Clone(what.args), "-y", "-json")...))
}

func (what control) outcome(r result) Outcome {
	if r.unstarted {
		return Outcome{Status: rejected, Message: r.problem}
	}
	var reply struct {
		Schema   int          `json:"schema_version"`
		Action   string       `json:"action"`
		Complete *bool        `json:"complete"`
		Control  controlReply `json:"control"`
	}
	if r.problem != "" || json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Action != what.id ||
		reply.Complete == nil || !reply.Control.valid() || *reply.Complete != (r.exit == 0) {
		return Outcome{Status: unknown, Message: "The result is not confirmed. Refresh and check the state of your machines before you try again. " + r.failure()}
	}
	now := reply.Control
	if !*reply.Complete {
		message := "The change is not complete. "
		if *now.Blocked {
			message += "The network stays blocked. "
		}
		return Outcome{Status: partial, Message: message + r.failure()}
	}
	message := what.done
	paused := 0
	for _, v := range now.VM {
		if v.State == "paused" {
			paused++
		}
	}
	switch {
	case what.id == "network-restore" && *now.Blocked:
		message += " The network is still blocked, because " + map[bool]string{true: "root blocked the network or paused all machines on this host.", false: "the machines are paused."}[now.HostNetwork || now.HostVMs]
	case what.id == "vms-resume" && now.HostVMs:
		message += " They cannot run yet, because root paused all machines on this host."
	case what.id == "vms-resume" && paused != 0:
		message += " Machines that were already paused stay paused."
	}
	return Outcome{Status: done, Message: message}
}
