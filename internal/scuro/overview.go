package scuro

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"unicode"
)

type Overview struct {
	// Stale: the user selected another host while this read ran. The reply
	// holds no data then.
	Stale       bool     `json:"stale"`
	Target      *Target  `json:"target"`
	TargetError *Problem `json:"targetError"`
	// Selectable: this platform has more than one possible host.
	Selectable bool `json:"selectable"`

	Inventory      *Inventory `json:"inventory"`
	InventoryError string     `json:"inventoryError"`
	Version        string     `json:"version"`
	Machines       []Machine  `json:"machines"`
	Doctor         *Doctor    `json:"doctor"`
	MachineError   string     `json:"machineError"`
	HostError      string     `json:"hostError"`
	Projects       *Projects  `json:"projects"`
	ProjectError   string     `json:"projectError"`
	Upgrades       *Upgrades  `json:"upgrades"`
	UpgradeError   string     `json:"upgradeError"`
	// Controls are missing without a ControlError for an older Scuro.
	Controls     *Controls `json:"controls"`
	ControlError string    `json:"controlError"`
	// CanBuild: this Scuro supports build recipe discovery and previews.
	CanBuild       bool `json:"can_build"`
	CanBackUpVault bool `json:"can_backup_vault"`

	features []string // the capabilities of scuro version -json
}

type Machine struct {
	// Ref names this boot, or this saved definition, for a later request. It
	// is empty when the record cannot be named safely.
	Ref string `json:"ref"`
	// Actions are the operations that this record supports.
	Actions []Action `json:"actions"`

	Health  displayText `json:"health"`
	Kernel  displayText `json:"kernel"`
	Channel displayText `json:"channel"`
	TPM     displayText `json:"tpm"`
	Ports   []int       `json:"host_ports"`
	Stats   *Stats      `json:"stats"`
	Name    string      `json:"name"`
	Label   string      `json:"label"`
	State   string      `json:"state"`
	Image   string      `json:"image"`
	Spec    *Spec       `json:"spec"`
	// SSH is the one of its image, or "" if the image is not in the list.
	SSH string `json:"ssh"`
	// Blocks are what cuts the network off: host, user or vm.
	Blocks []displayText `json:"network_blocks"`
}

type Stats struct {
	CPU   int   `json:"cpu_percent"`
	Used  int64 `json:"mem_used_mib"`
	Total int64 `json:"mem_total_mib"`
}

type Spec struct {
	Vault   int `json:"vault_mib"`
	Scratch int `json:"scratch_mib"`
	Egress  int `json:"egress"`
	Routes  int `json:"routes"`
	CPUs    int `json:"vcpus"`
	Memory  int `json:"memory_mib"`
}

type Doctor struct {
	OS       string    `json:"os"`
	Kernel   string    `json:"kernel"`
	OK       *bool     `json:"ok"`
	Findings []Finding `json:"findings"`
}

type Finding struct {
	Level   string `json:"level"`
	Group   string `json:"group"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

const incompatible = "Scuro returned an unsupported reply. Check the CLI version."

// read collects one snapshot. Every command goes through call, which fixes
// the target. The report, the projects, the paired hosts, the host checks and
// the upgrades run at the same time, and a failure of one does not hide the others.
//
// known holds the capabilities that the previous read of this same host
// reported. Without them (the first read of a host), scuro version runs alone
// first, so a host without a working CLI costs one command. With them, the
// version runs together with the other reads; its result still decides: a
// failed version discards everything else, and a feature that is no longer
// reported discards its optimistic read.
func read(call func(...string) result, unavailable string, known []string) (Overview, []identity) {
	var view Overview
	var version, problem string
	var features []string
	if known == nil {
		if version, features, problem = cliVersion(call, unavailable); problem != "" {
			return failedRead(problem), nil
		}
	}
	var ids []identity
	var paired []Peer
	var unpaired string
	var controlsView *Controls
	var controlError string
	var wg sync.WaitGroup
	if known != nil {
		wg.Go(func() { version, features, problem = cliVersion(call, unavailable) })
	}
	wg.Go(func() { paired, unpaired = peers(call("peer", "ls", "-json")) })
	wg.Go(func() { view.Doctor, view.HostError = checks(call("doctor", "-json")) })
	wg.Go(func() { view.Projects, view.ProjectError = projects(call("project", "ls", "-json")) })
	wg.Go(func() { view.Upgrades, view.UpgradeError = upgrades(call(upgradeCheck...)) })
	early := slices.Contains(known, controlJSON) || (known == nil && slices.Contains(features, controlJSON))
	if early {
		wg.Go(func() { controlsView, controlError = controls(call("control", "status", "-json")) })
	}
	view.Inventory, view.Machines, ids, view.InventoryError = inventory(call("report", "-json"))
	if view.Inventory == nil {
		view.Machines, ids, view.MachineError = machines(call("ps", "-a", "-json"))
	}
	wg.Wait()
	if problem != "" {
		return failedRead(problem), nil
	}
	view.Version, view.features = version, features
	view.CanBuild = slices.Contains(features, imageBuildJSON)
	view.CanBackUpVault = slices.Contains(features, vaultBackupJSON)
	if slices.Contains(features, controlJSON) {
		if !early {
			controlsView, controlError = controls(call("control", "status", "-json"))
		}
		view.Controls, view.ControlError = controlsView, controlError
	}
	if slices.Contains(features, cloneReview) {
		clonable(view.Machines, ids)
	}
	var images []Image
	if view.Inventory != nil {
		images = view.Inventory.Images
	}
	reachable(view.Machines, ids, images, slices.Contains(features, execTerminal))
	watchable(view.Machines, ids, features)
	if view.Inventory != nil {
		for i := range ids {
			ids[i].sealed = slices.ContainsFunc(view.Inventory.Vaults, func(v Vault) bool { return string(v.Name) == ids[i].name && v.Mode == "sealed" })
		}
		view.Inventory.addPeers(paired, unpaired)
	}
	return view, ids
}

// failedRead is the view of a host whose CLI did not answer scuro version.
func failedRead(problem string) Overview {
	var view Overview
	view.MachineError, view.HostError, view.ProjectError, view.UpgradeError = problem, problem, problem, problem
	return view
}

// cliVersion also returns the names of the optional features of this Scuro.
// Scuro v0.1.0-alpha.1 has no such list.
func cliVersion(call func(...string) result, unavailable string) (version string, features []string, problem string) {
	r := call("version", "-json")
	var build struct {
		Version      string   `json:"version"`
		Capabilities []string `json:"capabilities"`
	}
	switch {
	case r.unstarted:
		return "", nil, r.problem
	case r.problem == "" && r.exit != 0:
		return "", nil, unavailable
	case r.problem != "" || json.Unmarshal(r.stdout, &build) != nil || build.Version == "":
		return "", nil, r.failure()
	}
	return line(build.Version), build.Capabilities, ""
}

func (r result) failure() string {
	if r.problem != "" {
		return r.problem
	}
	if r.exit != 0 {
		if msg := diagnostic(r.stderr); msg != "" {
			return msg
		}
		return "The command failed. Check the host in a terminal."
	}
	return incompatible
}

// guarded is failure for a change that names the machine by its ID. An older
// Scuro does not accept that argument, so it exits with a usage error.
func (r result) guarded() string {
	if r.problem == "" && r.exit == 2 {
		return "This version of Scuro cannot check which machine it changes. Update Scuro, then try again."
	}
	return r.failure()
}

// diagnostic turns the CLI's error text into sentences for display. Never
// use the words to decide what happened.
func diagnostic(stderr string) string {
	var out string
	for row := range strings.Lines(stderr) {
		detail := strings.HasPrefix(row, "    ") // Scuro starts a new sentence there
		row = strings.TrimSpace(line(row))
		text := strings.TrimPrefix(strings.TrimPrefix(row, "Error: "), "Hint: ")
		if out != "" && text != "" && (detail || text != row) && !strings.ContainsAny(out[len(out)-1:], ".:?!") {
			out += "."
		}
		if text != "" {
			out += " " + text
		}
		out = strings.TrimSpace(out)
	}
	return out
}

type machineRecord struct {
	Machine
	identityFields
}

func machines(r result) ([]Machine, []identity, string) {
	var list struct {
		Schema int             `json:"schema_version"`
		VMs    []machineRecord `json:"vms"`
	}
	if r.problem != "" || r.exit != 0 || json.Unmarshal(r.stdout, &list) != nil || list.Schema != 1 || list.VMs == nil {
		return nil, nil, r.failure()
	}
	return cleanMachines(list.VMs)
}

// Waking tells if these machines still have not answered Scuro since their start.
// A failed check is no answer either.
func (s *Session) Waking(refs []string) bool {
	c, problem := s.scope()
	if problem != nil {
		return true
	}
	vms, _, unread := machines(c.read("ps", "-a", "-json"))
	return unread != "" || !slices.ContainsFunc(refs, func(ref string) bool {
		return !slices.ContainsFunc(vms, func(m Machine) bool { return m.Ref == ref && m.Health == "starting" })
	})
}

func cleanMachines(records []machineRecord) ([]Machine, []identity, string) {
	if records == nil {
		return nil, nil, incompatible
	}
	vms := make([]Machine, len(records))
	ids := identify(records)
	for i := range records {
		m := &records[i].Machine
		if strings.TrimSpace(m.Name) == "" {
			return nil, nil, incompatible
		}
		m.State = knownState(m.State)
		m.Name, m.Label, m.Image = line(m.Name), line(m.Label), line(m.Image)
		m.Ref, m.Actions, m.SSH = ids[i].ref, ids[i].actions, ""
		vms[i] = *m
	}
	return vms, ids, ""
}

func knownState(s string) string {
	switch s {
	case "":
		return "running" // Older helpers omit the running state.
	case "running", "stopped", "paused":
		return s
	}
	return "unknown"
}

func checks(r result) (*Doctor, string) {
	var reply struct {
		Schema int `json:"schema_version"`
		Doctor
	}
	// doctor exits 1 with useful findings when a required check fails.
	if r.problem != "" || (r.exit != 0 && r.exit != 1) || json.Unmarshal(r.stdout, &reply) != nil ||
		reply.Schema != 1 || reply.OK == nil || *reply.OK != (r.exit == 0) || reply.Findings == nil {
		return nil, r.failure()
	}
	reply.OS, reply.Kernel = line(reply.OS), line(reply.Kernel)
	for i := range reply.Findings {
		f := &reply.Findings[i]
		if (f.Level != "ok" && f.Level != "warning" && f.Level != "error") || f.Message == "" {
			return nil, incompatible
		}
		f.Message, f.Hint, f.Group = line(f.Message), line(f.Hint), line(f.Group)
	}
	return &reply.Doctor, ""
}

// A label or diagnostic must stay on one line, with its original text direction.
func line(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return ' '
		}
		return r
	}, s)
}
