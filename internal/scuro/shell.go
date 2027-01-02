package scuro

import (
	"encoding/json"
	"slices"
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
	// Restart: the image has a new build, which this machine does not run yet.
	Restart bool `json:"restart"`
}

func noShell(text string) ShellLaunch { return ShellLaunch{Launch: Launch{Error: text}} }

// OpenShell opens a shell in this boot with scuro exec, in a separate terminal.
// It uses the host commands of the policy and no SSH server.
func (s *Session) OpenShell(ref string) ShellLaunch {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return noShell(problem.Message)
	}
	out := c.askShell(id)
	if out.Error == "" {
		out.Launch = c.launch("exec", "-tty", "-instance", id.boot, "@"+id.name)
	}
	return out
}

// askShell asks the guest agent if it can open a shell in this boot. Without this
// question, a terminal would close before anyone can read a refusal.
func (c scope) askShell(id identity) ShellLaunch {
	if !slices.Contains(id.actions, Shell) {
		return noShell("A shell is not available for " + id.label + ".")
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
		return noShell(r.failure())
	}
	if *reply.Ready {
		return ShellLaunch{}
	}
	switch reply.Reason {
	case "unsupported":
		return c.tooOld(id)
	case "not_allowed":
		return noShell("The policy of " + id.label + " does not allow commands from this host. Select Edit Policy and turn on host commands.")
	case "stopped":
		return noShell(id.label + " stopped or restarted. Refresh, then try again.")
	case "not_ready":
		return noShell("Could not verify that " + id.label + " can open a shell. If the machine still starts, wait, then try again. " + r.failure())
	}
	return noShell("Could not verify that " + id.label + " can open a shell. " + r.failure())
}

// tooOld says how a machine gets an agent that can open a shell. A machine keeps
// the build that it started with, so a new build of its image can be there.
func (c scope) tooOld(id identity) ShellLaunch {
	current, known := c.newAgent(id.image)
	if !known {
		return ShellLaunch{Launch: Launch{Error: "The Scuro agent in " + id.label + " is too old to open a shell. Could not verify if the image " + id.image + " has a newer one. Try again."}}
	}
	if !current {
		next := "restart "
		if id.sealed {
			next = "upgrade "
		}
		return ShellLaunch{Launch: Launch{Error: "The Scuro agent in the image " + id.image + " is too old to open a shell. Build the image again, then " + next + id.label + "."}, Rebuild: id.image}
	}
	built := "The image " + id.image + " has a new build, but "
	if id.sealed {
		return ShellLaunch{Launch: Launch{Error: built + "the encrypted vault of " + id.label + " opens only with the old one. Stop " + id.label + ", then select Open Upgrade in Host › Upgrades."}}
	}
	return ShellLaunch{Launch: Launch{Error: built + id.label + " still runs the old one. Restart " + id.label + ", then open the shell."}, Restart: slices.Contains(id.actions, Restart)}
}

// newAgent tells if the installed build of an image has the agent of this Scuro, and
// if Scuro could say it. It cannot for an image that it does not find or cannot read.
func (c scope) newAgent(image string) (current, known bool) {
	var own struct {
		Agent string `json:"agent_sha256"`
	}
	var list struct {
		Schema int `json:"schema_version"`
		Images []struct {
			Name  displayText `json:"name"`
			Agent string      `json:"agent_sha256"`
			Error string      `json:"error"`
		} `json:"images"`
	}
	version, images := c.read("version", "-json"), c.read("image", "ls", "-json")
	if version.problem != "" || version.exit != 0 || json.Unmarshal(version.stdout, &own) != nil || own.Agent == "" ||
		images.problem != "" || images.exit != 0 || json.Unmarshal(images.stdout, &list) != nil || list.Schema != 1 {
		return false, false
	}
	for _, i := range list.Images {
		if string(i.Name) == image && i.Error == "" {
			return i.Agent == own.Agent, true
		}
	}
	return false, false
}
