package scuro

import (
	"fmt"
	"regexp"
	"slices"
)

// portableUpgrade is the feature of a Scuro that can build an image of the
// isolated builder again, and says before that what changes.
const portableUpgrade = "upgrade.portable"

const (
	rebuildable  = "rebuildable"  // Scuro knows what the installed build was made from
	needsReview  = "needs_review" // a person must compare the recipe first
	rebuildStops = "blocked"
)

// Rebuild is what Scuro says about a new build of an image that its isolated
// builder made.
type Rebuild struct {
	State    string        `json:"state"`
	Recipe   displayText   `json:"recipe"`
	Problems []displayText `json:"problems"`
	// Review is the digest of everything that this review says: the installed build, what goes
	// into the new one and its state. Scuro builds only if it still has this value.
	Review      string      `json:"review"`
	Snapshot    displayText `json:"snapshot"`
	Newer       displayText `json:"newer_snapshot"` // a newer package archive
	NewPackages bool        `json:"new_packages"`   // this rebuild uses it
	Signer      displayText `json:"signer"`
	// Changes is missing when there is no recipe.
	Changes *RebuildChanges `json:"changes"`
	UsedBy  []displayText   `json:"used_by"`
}

// RebuildChanges compares the new build with the installed one.
type RebuildChanges struct {
	Kernel struct {
		Installed displayText `json:"installed"`
		New       displayText `json:"new"`
		Changes   bool        `json:"changes"`
	} `json:"kernel"`
	Agent    bool          `json:"agent_changes"`
	Debian   displayText   `json:"debian"`
	Programs displayText   `json:"programs"` // as in Image
	Packages []displayText `json:"packages"`
	// Known: Added and Removed are complete. Without it, Scuro does not know
	// what the installed build asked for.
	Known   bool          `json:"packages_known"`
	Added   []displayText `json:"added"`
	Removed []displayText `json:"removed"`
	Builder struct {
		VCPUs     int           `json:"vcpus"`
		MemoryMiB int           `json:"memory_mib"`
		VaultMiB  int           `json:"vault_mib"`
		Reads     []displayText `json:"reads"`
	} `json:"builder"`
}

var reviewDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// complete tells if a review can show all of b.
func (b *Rebuild) complete() bool {
	switch b.State {
	case rebuildStops:
		return true
	case rebuildable, needsReview:
		return b.Changes != nil && reviewDigest.MatchString(b.Review)
	}
	return false
}

// RebuildReview is what a person sees before a rebuild.
type RebuildReview struct {
	Error string  `json:"error"`
	Token string  `json:"token"`
	Image Upgrade `json:"image"`
	// KeyStatus says how to prepare the signing key, if that is in the way.
	KeyStatus *BuildKeyStatus `json:"key_status"`
	Shortfall []displayText   `json:"shortfall"`
	Warning   displayText     `json:"warning"`
	// OldServices: the services of Scuro are older than its programs. Scuro
	// upgrades nothing before they start again.
	OldServices bool        `json:"old_services"`
	CanRun      bool        `json:"can_run"`
	Command     displayText `json:"command"`

	gen     int
	args    []string
	keyArgs []string
}

// PreviewRebuild asks Scuro what a new build of an image changes. With newer, it
// takes its packages from the newer archive of this Scuro. Nothing changes.
func (s *Session) PreviewRebuild(image string, newer bool) RebuildReview {
	c, problem := s.scope()
	if problem != nil {
		return RebuildReview{Error: problem.Message}
	}
	if !c.has(portableUpgrade) {
		return RebuildReview{Error: "This version of Scuro cannot review a rebuild. Update Scuro, then refresh."}
	}
	if !validImageName.MatchString(image) {
		return RebuildReview{Error: "Select an image first."}
	}
	// The same options for the check and for the build, so that both are about
	// the same rebuild.
	what := []string{"-image", image}
	if newer {
		what = append(what, "-update-packages")
	}
	list, failure := upgrades(c.plan(append(slices.Clone(upgradeCheck), what...)...))
	if list == nil {
		return RebuildReview{Error: failure}
	}
	at := slices.IndexFunc(list.Items, func(u Upgrade) bool { return u.Component == "images" && string(u.Name) == image })
	if at < 0 {
		return RebuildReview{Error: incompatible}
	}
	r := RebuildReview{Image: list.Items[at], Shortfall: []displayText{}, gen: c.gen}
	b := r.Image.Rebuild
	if b == nil {
		return RebuildReview{Error: "Scuro cannot build the image " + image + " again with its isolated builder."}
	}
	if b.Changes != nil && c.has(hostLimits) {
		limits, warning := readHostLimits(c)
		vm := b.Changes.Builder
		r.Warning, r.Shortfall = displayText(warning), builderShortfall(limits, &BuilderVMResources{VCPUs: vm.VCPUs, MemoryMiB: vm.MemoryMiB})
	}
	if b.State == rebuildStops && c.has(imageTrustLocal) {
		if r.KeyStatus, r.keyArgs = readBuildKeyStatus(c, image); r.KeyStatus != nil && r.KeyStatus.State == "ready" {
			r.KeyStatus = nil
		}
	}
	r.OldServices = slices.ContainsFunc(list.Items, func(u Upgrade) bool { return u.Component == "programs" && u.State == "outdated" })
	r.CanRun = !r.OldServices && r.Image.State == "outdated" && r.Image.Action == "rebuild" && r.Image.Ready && b.State != rebuildStops && len(r.Shortfall) == 0
	if b.Review != "" {
		r.args = append(append([]string{"upgrade"}, what...), "-review", b.Review, "-y")
		r.Command = displayText("scuro " + shellWords(r.args))
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return RebuildReview{Error: "Another host was selected."}
	}
	s.buildSeq++
	r.Token = digest("rebuild", fmt.Sprint(s.buildSeq), image, b.Review)
	s.rebuilding = &r
	return r
}

// OpenRebuild starts the reviewed rebuild in a terminal, which asks for the
// password and shows the progress. Scuro compares the review again and builds
// nothing else. A review starts one terminal.
func (s *Session) OpenRebuild(token string) Launch {
	s.mu.Lock()
	c, problem := s.selected()
	r := s.rebuilding
	if problem != nil || r == nil || r.Token != token || r.gen != s.gen {
		s.mu.Unlock()
		return Launch{Error: "This review is no longer current. Review the rebuild again."}
	}
	if !r.CanRun {
		s.mu.Unlock()
		return Launch{Error: "This rebuild cannot start yet. Solve the problems in the review first."}
	}
	s.rebuilding = nil
	s.mu.Unlock()
	return c.opened(staying(r.args...), r.args)
}
