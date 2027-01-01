package scuro

import (
	"encoding/json"
	"slices"
	"strings"
)

// execTerminal is the feature of a Scuro that can give a host command a terminal.
const execTerminal = "exec.pty"

// reachable removes the ways into a machine that cannot work: SSH to an image
// that has no server, and a shell that this Scuro cannot open.
func reachable(vms []Machine, ids []identity, images []Image, shells bool) {
	for i := range vms {
		if at := slices.IndexFunc(images, named(vms[i].Image)); at >= 0 {
			vms[i].SSH = images[at].SSH
		}
		ids[i].actions = slices.DeleteFunc(slices.Clone(ids[i].actions), func(a Action) bool {
			return a == Terminal && vms[i].SSH == noSSH || a == Shell && !shells
		})
		vms[i].Actions = ids[i].actions
	}
}

// ShellLaunch is the result of a request for a shell.
type ShellLaunch struct {
	Launch
	// Rebuild is the image with an agent that is too old for a shell, or "".
	Rebuild string `json:"rebuild"`
}

// OpenShell opens a shell in this boot with scuro exec, in a separate terminal.
// It uses the host commands of the policy and no SSH server. Scuro first asks the
// agent, because the terminal closes before anyone can read a refusal.
func (s *Session) OpenShell(ref string) ShellLaunch {
	refused := func(text string) ShellLaunch { return ShellLaunch{Launch: Launch{Error: text}} }
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return refused(problem.Message)
	}
	if !slices.Contains(id.actions, Shell) {
		return refused("A shell is not available for " + id.label + ".")
	}
	r := c.plan("exec", "-check", "-tty", "-wait", "30", "-json", "-instance", id.boot, "@"+id.name)
	var reply struct {
		Schema int    `json:"schema_version"`
		Name   string `json:"name"`
		Ready  *bool  `json:"ready"`
		Reason string `json:"reason"`
	}
	if r.problem != "" || json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Name != id.name ||
		reply.Ready == nil || *reply.Ready != (r.exit == 0) {
		return refused(r.failure())
	}
	if *reply.Ready {
		return ShellLaunch{Launch: c.launch("exec", "-tty", "-instance", id.boot, "@"+id.name)}
	}
	switch reply.Reason {
	case "unsupported":
		return ShellLaunch{refused("The Scuro agent in the image " + id.image + " is too old to open a shell. Build the image again, then restart " + id.label + ".").Launch, id.image}
	case "not_allowed":
		return refused("The policy of " + id.label + " does not allow commands from this host. Select Edit Policy and turn on host commands.")
	case "stopped":
		return refused(id.label + " stopped or restarted. Refresh, then try again.")
	case "not_ready":
		return refused(id.label + " does not take commands yet. Wait until it has started, then try again.")
	}
	return refused(strings.TrimSpace("Scuro cannot open a shell in " + id.label + ". " + r.failure()))
}
