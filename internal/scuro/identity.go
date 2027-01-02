package scuro

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
)

// identityFields are the identifiers of a VM record. They stay in Go. The
// webview gets a reference made from them.
type identityFields struct {
	Instance     string `json:"instance"`
	LastInstance string `json:"last_instance"`
	Definition   string `json:"definition"`
	Console      bool   `json:"console"` // scuro console can attach to it
	// Exec says if the machine takes commands from this host.
	Exec string `json:"exec_state"`
}

// identity is the untouched hostname with the boot and the saved definition
// behind one row of a snapshot.
type identity struct {
	ref        string
	name       string
	label      string // for display
	image      string
	state      string
	boot       string // this boot, or the last one of a stopped VM
	definition string
	actions    []Action
	ports      []int // that this host can reach
	sealed     bool  // its vault opens only with the build that it recorded
}

// Action is an operation on one existing VM.
type Action string

const (
	Start      Action = "start"
	Stop       Action = "stop"
	Restart    Action = "restart"
	Pause      Action = "pause"
	Resume     Action = "resume"
	Terminal   Action = "terminal"
	Shell      Action = "shell" // depends on the version of Scuro (reachable)
	Console    Action = "console"
	Logs       Action = "logs"
	CheckBoot  Action = "boot"
	CopyFiles  Action = "copy"
	Remove     Action = "remove"
	EditPolicy Action = "edit"
	SavePolicy Action = "save"
	EditLabel  Action = "label"
	// CloneMachine depends on the version of Scuro (clonable).
	CloneMachine Action = "clone"
	// These depend on the version of Scuro too (watchable).
	Watch          Action = "watch"
	Embed          Action = "embed" // a terminal in Live View
	BlockNetwork   Action = "block-network"
	RestoreNetwork Action = "restore-network"
)

// hostname is Scuro's rule: a DNS label that starts with a letter.
var hostname = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

// identify reads the identities before the names are changed for display. A
// row with an invalid or repeated hostname gets no reference.
func identify(records []machineRecord) []identity {
	seen := map[string]int{}
	for _, r := range records {
		seen[r.Name]++
	}
	ids := make([]identity, len(records))
	for i, r := range records {
		id := identity{name: r.Name, label: line(r.Label), image: line(r.Image), state: knownState(r.State), definition: r.Definition, boot: r.Instance, ports: r.Ports, actions: []Action{}}
		if id.label == "" {
			id.label = line(r.Name)
		}
		if id.boot == "" {
			id.boot = r.LastInstance
		}
		if hostname.MatchString(r.Name) && seen[r.Name] == 1 {
			id.ref = digest(id.name, id.boot, id.definition)
			id.actions = supported(id, r)
		}
		ids[i] = id
	}
	return ids
}

// machineID is Scuro's form of the ID of a boot or a definition.
var machineID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`)

// supported lists the actions that can be bound to the row. Scuro reports a
// definition only to its owner. An operation on a running VM needs the ID of
// its boot. IDs with another form, such as an option, never reach the CLI.
func supported(id identity, r machineRecord) []Action {
	actions := []Action{}
	if id.boot != "" && !machineID.MatchString(id.boot) || id.definition != "" && !machineID.MatchString(id.definition) {
		return actions
	}
	switch id.state {
	case "stopped":
		if id.definition != "" {
			actions = append(actions, Start, EditPolicy, SavePolicy, EditLabel, Remove)
		}
	case "running", "paused":
		if r.Instance == "" {
			return actions
		}
		actions = append(actions, Logs)
		if id.state == "paused" {
			actions = append(actions, Resume, Stop)
			if id.definition != "" {
				actions = append(actions, EditPolicy, SavePolicy, EditLabel)
			}
			return actions
		}
		if loginPort(r.Ports) {
			actions = append(actions, Terminal)
		}
		switch r.Exec {
		case "ready", "pending", "unknown": // not one that the policy switched off
			actions = append(actions, Shell)
		}
		if r.Console {
			actions = append(actions, Console)
		}
		if r.TPM == "measured" {
			actions = append(actions, CheckBoot)
		}
		actions = append(actions, CopyFiles, Stop)
		if id.definition != "" {
			actions = append(actions, Restart)
		}
		actions = append(actions, Pause)
		if id.definition != "" {
			actions = append(actions, EditPolicy, SavePolicy, EditLabel)
		}
	}
	return actions
}

// loginPort follows scuro ssh, which picks 22, then 2222, then the only port
// that the host can reach.
func loginPort(ports []int) bool {
	for _, p := range ports {
		if p == 22 || p == 2222 {
			return true
		}
	}
	return len(ports) == 1
}

// digest is a short, stable name for a set of values.
func digest(values ...any) string {
	b, _ := json.Marshal(values)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}
