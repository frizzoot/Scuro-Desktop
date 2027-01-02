package scuro

import (
	"encoding/json"
	"path"
	"slices"
	"strings"
)

// displayText is for display only. Never use a cleaned value as a CLI operand.
type displayText string

func (s *displayText) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*s = displayText(line(value))
	return nil
}

// Inventory projects only the fields the views use. In particular, the CLI's
// secret list, policy folders and build identities do not cross the binding here.
type Inventory struct {
	Host     displayText `json:"host"`
	User     displayText `json:"user"`
	UID      *int        `json:"uid"`
	Summary  []Summary   `json:"summary"`
	Routes   []Route     `json:"routes"`
	Access   []Access    `json:"host_access"`
	Forwards []Forward   `json:"forwards"`
	Images   []Image     `json:"images"`
	Kernels  []Kernel    `json:"kernels"`
	Vaults   []Vault     `json:"vaults"`
	Disks    []Disk      `json:"disks"`
	Policies []Policy    `json:"policies"`
	GPUs     []GPU       `json:"gpus"`
	Peers    []Peer      `json:"peers"` // from another command
	Limits   *Limits     `json:"limits"`

	files   map[string]string  // policy paths by reference
	storage map[string]storage // vaults, disks and images by reference
	running map[string]forward // the forwards by reference
}

// Limits are the host's limits for all running and paused machines of all users
// together, and what those have. A limit of 0 means that there is none. It is
// nil when Scuro does not report it.
type Limits struct {
	VCPULimit          uint64 `json:"vcpu_limit"`
	MemoryMiBLimit     uint64 `json:"memory_mib_limit"`
	VCPUsAllocated     uint64 `json:"vcpus_allocated"`
	MemoryMiBAllocated uint64 `json:"memory_mib_allocated"`
}

type Summary struct {
	Resource displayText `json:"resource"`
	Complete bool        `json:"complete"`
	Scope    displayText `json:"scope"`
	Problem  displayText `json:"problem"`
}

type Route struct {
	From   displayText `json:"from"`
	To     displayText `json:"to"`
	Port   int         `json:"port"`
	Status displayText `json:"status"`
	Note   displayText `json:"note"`
	// Fix is Scuro's text for the smallest change that unblocks the route, in
	// the policy of FixVM. It is not a command. Do not parse it.
	Fix   displayText `json:"fix"`
	FixVM displayText `json:"fix_vm"`
	// Unavailable is "from" or "to": the end whose policy this account does
	// not get. The reason is not known.
	Unavailable displayText `json:"unavailable"`
}

type Access struct {
	VM      displayText   `json:"vm"`
	Kind    displayText   `json:"kind"`
	Target  displayText   `json:"target"`
	Open    *bool         `json:"open"`
	Covered []displayText `json:"covered_by"`
}

type Image struct {
	Ref  string `json:"ref"`
	Keep string `json:"keep"`

	Name    displayText `json:"name"`
	Tier    displayText `json:"tier"`
	Release uint64      `json:"release"`
	Error   displayText `json:"error"`
	Owner   displayText `json:"owner"`        // the user who signed it, or "" when Scuro does not know
	Bytes   uint64      `json:"stored_bytes"` // on the host. 0 from a Scuro that does not report it
	// Programs is the processor of the programs, if it is not that of the host and the VM translates them.
	Programs displayText `json:"programs"`

	// What the image needs from the policy of its machine. An image of an
	// imported disk has Boot "disk" and no needs.
	Boot    displayText   `json:"boot"`
	Vault   bool          `json:"needs_vault"`
	Scratch bool          `json:"needs_scratch"`
	Sources []displayText `json:"needs_sources"` // the first start installs from these sites
	Login   bool          `json:"needs_login"`   // it serves SSH to the host

	// SSH says if the image has an SSH server: hasSSH, noSSH or maybeSSH.
	SSH string `json:"ssh"`
	// Ends: the machine makes one web request and powers off.
	Ends bool `json:"ends"`
}

// Scuro reports only which images declare an SSH server. The built-in ones that
// do not have none. Any other image can have one.
const (
	hasSSH   = "yes"
	noSSH    = "no"
	maybeSSH = "unknown"
)

// hostCheck is the recipe of an image that only checks a host. Its machine stops
// by itself, so nobody can work in it.
const hostCheck = "base"

// describe adds what Desktop knows about the built-in images.
func (i *Image) describe() {
	name := i.Name
	if i.Programs != "" {
		name = displayText(strings.TrimSuffix(string(name), "-"+string(i.Programs)))
	}
	ours := i.Boot != "disk" && (name == hostCheck || name == "workbench")
	i.Ends = ours && name == hostCheck
	switch {
	case i.Login:
		i.SSH = hasSSH
	case ours:
		i.SSH = noSSH
	default:
		i.SSH = maybeSSH
	}
}

type Kernel struct {
	Kind    displayText `json:"kind"`
	Version displayText `json:"version"`
	Release uint64      `json:"release"`
	Error   displayText `json:"error"`
}

type Vault struct {
	// Ref names this one vault for a request. Keep is why Desktop cannot
	// delete it, or "".
	Ref  string `json:"ref"`
	Keep string `json:"keep"`

	Name  displayText `json:"name"`
	Mode  displayText `json:"mode"`
	Size  int         `json:"mib"`
	InUse bool        `json:"in_use"`
	Busy  bool        `json:"busy"`
	Owner *int        `json:"owner_uid"`
	Error displayText `json:"error"`
}

type Disk struct {
	Ref  string `json:"ref"`
	Keep string `json:"keep"`

	Name       displayText `json:"name"`
	Image      displayText `json:"image"`
	Bytes      uint64      `json:"bytes"`
	InUse      bool        `json:"in_use"`
	Unreadable bool        `json:"unreadable"`
	Ephemeral  bool        `json:"ephemeral"`
	Created    int64       `json:"created"`
	Owner      *int        `json:"owner_uid"`
}

type Policy struct {
	// Ref names the file for a review. It is empty when the path cannot be
	// passed to Scuro.
	Ref      string        `json:"ref"`
	Name     displayText   `json:"name"`
	File     displayText   `json:"file"` // without its folder
	Valid    *bool         `json:"valid"`
	Problems []displayText `json:"problems"`
}

type GPU struct {
	Addr   displayText `json:"addr"`
	ID     displayText `json:"id"`
	Driver displayText `json:"driver"`
	State  displayText `json:"state"`
}

// Read machines and related resources from the same report. A missing list
// must never be mistaken for an empty one. Optional, incomplete lists keep
// their problem and scope from the summary.
func inventory(r result) (*Inventory, []Machine, []identity, string) {
	var doc struct {
		Schema   int             `json:"schema_version"`
		Machines []machineRecord `json:"machines"`
		Policies []struct {
			Policy
			Path string `json:"path"`
		} `json:"policies"`
		Vaults []vaultRecord `json:"vaults"`
		Disks  []diskRecord  `json:"disks"`
		Images []imageRecord `json:"images"`
		Inventory
	}
	if r.problem != "" || r.exit != 0 || json.Unmarshal(r.stdout, &doc) != nil || doc.Schema != 2 || len(doc.Summary) == 0 {
		return nil, nil, nil, r.failure()
	}
	for _, row := range doc.Summary {
		if row.Resource == "Machines" && row.Complete {
			vms, ids, problem := cleanMachines(doc.Machines)
			if problem == "" {
				doc.files = map[string]string{}
				if doc.Policies != nil {
					doc.Inventory.Policies = []Policy{}
				}
				for _, p := range doc.Policies {
					p.Ref, p.File = "", displayText(line(path.Base(p.Path)))
					if usablePath(p.Path) {
						p.Ref = fileRef(p.Path)
						doc.files[p.Ref] = p.Path
					}
					doc.Inventory.Policies = append(doc.Inventory.Policies, p.Policy)
				}
				// Only machines with a GPU need this kernel. Scuro does not count
				// a missing one either.
				doc.Kernels = slices.DeleteFunc(doc.Kernels, func(k Kernel) bool { return k.Kind == "gpu" && k.Error == "not found" })
				doc.running = identifyForwards(doc.Forwards)
				storages(doc.Vaults, doc.Disks, doc.Images, vms, &doc.Inventory)
				return &doc.Inventory, vms, ids, ""
			}
			break
		}
		if row.Resource == "Machines" && row.Problem != "" {
			return nil, nil, nil, string(row.Problem)
		}
	}
	return nil, nil, nil, incompatible
}
