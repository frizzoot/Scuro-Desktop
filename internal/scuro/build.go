package scuro

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

const (
	imageBuildJSON    = "image.build.json"
	imageBuildBuilder = "image.build.builder"
	imageTrustLocal   = "image.trust.local"
	hostLimits        = "host.limits"
	imageRecipe       = "image.recipe"
	userspaceARM      = "image.userspace.arm"
)

// validImageName matches Scuro's imagebuild.ValidName rule: 1-63 lowercase
// letters, digits, hyphens and underscores, starting with a letter or digit.
var validImageName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// BuildRecipe is one packaged or checkout recipe returned by scuro build -list -json.
type BuildRecipe struct {
	Name        string      `json:"name"`
	Description displayText `json:"description"`
}

// BuildRecipes is the list of built-in recipes available on the selected host.
type BuildRecipes struct {
	Error    string `json:"error"`
	CanBuild bool   `json:"can_build"`
	CanTrust bool   `json:"can_trust"`
	// CanSave: Scuro can save the recipe of an image of the user's own with its build.
	CanSave bool `json:"can_save"`
	// CanARM: a VM on this x86-64 host can translate programs for arm64.
	CanARM  bool          `json:"can_arm"`
	Recipes []BuildRecipe `json:"recipes"`
}

// SpecFile is a local spec.json file selected through the native file dialog.
// The session keeps its bytes so the webview never supplies a host path.
type SpecFile struct {
	Error     string      `json:"error"`
	Cancelled bool        `json:"cancelled"`
	Ref       string      `json:"ref"`
	File      displayText `json:"file"`

	gen  int
	text []byte
}

// BuildRequest chooses a built-in recipe or a picked spec file to preview.
type BuildRequest struct {
	Recipe   string `json:"recipe"`
	SpecRef  string `json:"spec_ref"`
	Name     string `json:"name"`
	NoPolicy bool   `json:"no_policy"`
	// Save keeps the recipe for a later rebuild. Scuro always does that for its own recipes.
	Save bool `json:"save"`
	// ARM takes packages for arm64. Scuro adds -arm64 to the name, unless Name gives another one.
	ARM bool `json:"arm"`
}

type BuildKernel struct {
	Kind         displayText   `json:"kind"`
	Version      displayText   `json:"version"`
	Release      uint64        `json:"release"`
	Architecture displayText   `json:"architecture"`
	SHA256       displayText   `json:"sha256"`
	EROFSZip     []displayText `json:"erofs_zip"`
	// Programs are the other processors whose programs the kernel can run with a translator.
	Programs []displayText `json:"programs"`
}

type BuildSigning struct {
	KeyPresent     bool        `json:"key_present"`
	TrustedForName bool        `json:"trusted_for_name"`
	SignerID       displayText `json:"signer_id"`
	EnrollHint     displayText `json:"enroll_hint"`
}

// BuildKeyStatus comes from scuro image key-status -json when the signing key
// is not yet trusted for the target image name.
type BuildKeyStatus struct {
	State       string      `json:"state"`
	Action      displayText `json:"action"`
	NextCommand displayText `json:"next_command"`
	CanOpen     bool        `json:"can_open"`
}

type BuildWorkload struct {
	Argv      []displayText `json:"argv"`
	UID       int           `json:"uid"`
	GID       int           `json:"gid"`
	LoginHome displayText   `json:"login_home"`
}

// BuildPolicyPreview is what the build does about the policy of the machines that
// start from the image. It has nothing to do with the access of the builder VM.
type BuildPolicyPreview struct {
	Action string      `json:"action"`
	Path   displayText `json:"path"`
	Rules  *Rules      `json:"rules"`
}

type BuilderVMResources struct {
	VCPUs     int           `json:"vcpus"`
	MemoryMiB int           `json:"memory_mib"`
	VaultMiB  int           `json:"vault_mib"`
	Egress    []displayText `json:"egress"`
}

// BuildPreview is the full review of an image build before anything runs.
type BuildPreview struct {
	Error                string              `json:"error"`
	Token                string              `json:"token"`
	Name                 string              `json:"name"`
	Backend              string              `json:"backend"`
	BackendAvailable     bool                `json:"backend_available"`
	CanBuild             bool                `json:"can_build"`
	CanRun               bool                `json:"can_run"`
	Architecture         displayText         `json:"architecture"`
	Programs             displayText         `json:"programs"` // the processor of the programs, if the VM translates them
	Release              displayText         `json:"release"`
	Snapshot             displayText         `json:"snapshot"`
	SourceDateEpoch      int64               `json:"source_date_epoch"`
	Packages             []displayText       `json:"packages"`
	Kernel               BuildKernel         `json:"kernel"`
	Compression          displayText         `json:"compression"`
	CompressionRequested displayText         `json:"compression_requested"`
	Signing              BuildSigning        `json:"signing"`
	KeyStatus            *BuildKeyStatus     `json:"key_status"`
	Workload             BuildWorkload       `json:"workload"`
	Policy               BuildPolicyPreview  `json:"policy_preview"`
	SavesRecipe          *bool               `json:"saves_recipe"` // nil if Scuro does not say
	BuilderSource        displayText         `json:"builder_source"`
	BuilderSecurity      displayText         `json:"builder_security_source"`
	BuilderVM            *BuilderVMResources `json:"builder_vm"`
	Warnings             []displayText       `json:"warnings"`
	Shortfall            []displayText       `json:"shortfall"`
	KernelProblem        displayText         `json:"kernel_problem"`
	Command              displayText         `json:"command"`

	gen      int
	recipe   string
	specText []byte
	options  []string // of scuro build, the same for the review and the build
	plan     string   // digest of the reply that was reviewed
	keyArgs  []string
}

// buildSource is the source of a build on the host: a recipe or a shared spec file.
func buildSource(recipe, spec string) []string {
	if recipe != "" {
		return []string{recipe}
	}
	return []string{"-spec", spec}
}

// planBuild asks Scuro what scuro build does with these options and this source.
func (c scope) planBuild(options, source []string) result {
	return c.plan(slices.Concat([]string{"build", "-dry-run", "-json"}, options, source)...)
}

// BuildRecipes reads the recipes available on the selected host via
// scuro build -list -json.
func (s *Session) BuildRecipes() BuildRecipes {
	c, problem := s.scope()
	if problem != nil {
		return BuildRecipes{Error: problem.Message, Recipes: []BuildRecipe{}}
	}
	if !c.has(imageBuildJSON) {
		return BuildRecipes{Error: "This version of Scuro does not support build previews. Update Scuro, then refresh.", Recipes: []BuildRecipe{}}
	}
	r := c.read("build", "-list", "-json")
	var reply struct {
		Schema  int           `json:"schema_version"`
		Recipes []BuildRecipe `json:"recipes"`
	}
	if r.problem != "" || r.exit != 0 {
		return BuildRecipes{Error: r.failure(), Recipes: []BuildRecipe{}}
	}
	if json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Recipes == nil {
		return BuildRecipes{Error: incompatible, Recipes: []BuildRecipe{}}
	}
	out := make([]BuildRecipe, 0, len(reply.Recipes))
	for _, rec := range reply.Recipes {
		if !validImageName.MatchString(rec.Name) {
			return BuildRecipes{Error: incompatible, Recipes: []BuildRecipe{}}
		}
		// This one only checks a host, and its machine stops by itself. The list
		// is for images to work in, so it stays a recipe of the command line.
		if rec.Name != hostCheck {
			out = append(out, rec)
		}
	}
	return BuildRecipes{
		CanBuild: c.has(imageBuildBuilder),
		CanTrust: c.has(imageTrustLocal),
		CanSave:  c.has(imageRecipe),
		CanARM:   c.has(userspaceARM),
		Recipes:  out,
	}
}

// OpenSpecFile reads a spec.json file chosen via the native file dialog and
// stores its bytes in the session for subsequent PreviewBuild calls.
func (s *Session) OpenSpecFile(file string) SpecFile {
	c, problem := s.scope()
	if problem != nil {
		return SpecFile{Error: problem.Message}
	}
	if !c.has(imageBuildJSON) {
		return SpecFile{Error: "This version of Scuro does not support build previews. Update Scuro, then refresh."}
	}
	text, reason := readText(file)
	if reason != "" {
		return SpecFile{Error: reason}
	}
	var raw map[string]any
	if json.Unmarshal(text, &raw) != nil {
		return SpecFile{Error: "This file is not a valid JSON spec."}
	}
	spec := SpecFile{
		Ref:  digest("spec", string(text)),
		File: displayText(line(file)),
		gen:  c.gen,
		text: text,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return SpecFile{Error: "Another host was selected."}
	}
	s.spec = &spec
	return spec
}

// PreviewBuild runs scuro build -dry-run -json on the chosen recipe or spec
// file, checks host limits and signing-key readiness, and stores a single-use
// review token for OpenKeySetup / OpenBuild.
func (s *Session) PreviewBuild(q BuildRequest) BuildPreview {
	s.mu.Lock()
	c, problem := s.selected()
	spec := s.spec
	s.mu.Unlock()
	if problem != nil {
		return BuildPreview{Error: problem.Message}
	}
	if !c.has(imageBuildJSON) {
		return BuildPreview{Error: "This version of Scuro does not support build previews. Update Scuro, then refresh."}
	}
	if (q.Recipe == "") == (q.SpecRef == "") {
		return BuildPreview{Error: "Choose either a built-in recipe or a spec file."}
	}
	nameOverride := strings.TrimSpace(q.Name)
	if nameOverride != "" && !validImageName.MatchString(nameOverride) {
		return BuildPreview{Error: "Enter an image name of 1 to 63 lowercase letters, digits, hyphens and underscores, starting with a letter or digit."}
	}
	// With -y, Scuro plans the build that runs without questions.
	options := []string{"-y"}
	if nameOverride != "" {
		options = append(options, "-name", nameOverride)
	}
	if q.NoPolicy {
		options = append(options, "-no-policy")
	}
	if q.Save {
		if !c.has(imageRecipe) {
			return BuildPreview{Error: "This version of Scuro cannot save a recipe. Update Scuro, then refresh."}
		}
		options = append(options, "-remember")
	}
	if q.ARM {
		if !c.has(userspaceARM) {
			return BuildPreview{Error: "This host cannot build an image with programs for ARM. Update Scuro, then refresh."}
		}
		options = append(options, "-arch", "arm64")
	}
	var specText []byte
	var from string
	remove := func() {}
	if q.SpecRef != "" {
		if spec == nil || spec.Ref != q.SpecRef || spec.gen != c.gen {
			return BuildPreview{Error: "This spec file is no longer open. Select it again."}
		}
		specText = append([]byte(nil), spec.text...)
		shared, cleanup, reason := c.share(source{text: specText})
		if reason != "" {
			return BuildPreview{Error: reason}
		}
		remove, from = cleanup, shared
	} else if !validImageName.MatchString(q.Recipe) {
		return BuildPreview{Error: "Select a valid recipe."}
	}
	if q.Recipe != "" && !q.NoPolicy && !c.has(execTerminal) {
		options = append(options, c.recipePolicy(options, q.Recipe)...)
	}
	r := c.planBuild(options, buildSource(q.Recipe, from))
	remove()
	if r.problem != "" || r.exit != 0 {
		return BuildPreview{Error: r.failure()}
	}
	var reply struct {
		Schema               int           `json:"schema_version"`
		Name                 string        `json:"name"`
		Backend              string        `json:"backend"`
		BackendAvailable     bool          `json:"backend_available"`
		Architecture         displayText   `json:"architecture"`
		Programs             displayText   `json:"programs"` // not in every release
		Release              displayText   `json:"release"`
		Snapshot             displayText   `json:"snapshot"`
		SourceDateEpoch      int64         `json:"source_date_epoch"`
		Packages             []displayText `json:"packages"`
		Kernel               BuildKernel   `json:"kernel"`
		Compression          displayText   `json:"compression"`
		CompressionRequested displayText   `json:"compression_requested"`
		Signing              BuildSigning  `json:"signing"`
		Workload             BuildWorkload `json:"workload"`
		PolicyPreview        struct {
			Action string          `json:"action"`
			Path   displayText     `json:"path"`
			Policy json.RawMessage `json:"policy"`
		} `json:"policy_preview"`
		SavesRecipe     *bool       `json:"saves_recipe"`
		BuilderSource   displayText `json:"builder_source"`
		BuilderSecurity displayText `json:"builder_security_source"` // not in every release
		BuilderPolicy   *struct {
			Resources struct {
				VCPUs     int `json:"vcpus"`
				MemoryMiB int `json:"memory_mib"`
				VaultMiB  int `json:"vault_mib"`
			} `json:"resources"`
			Network struct {
				Egress []struct {
					Host   string `json:"host"`
					Ports  []int  `json:"ports"`
					Access string `json:"access"`
				} `json:"egress"`
			} `json:"network"`
		} `json:"builder_policy"`
		Warnings []displayText `json:"warnings"`
	}
	if json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || !validImageName.MatchString(reply.Name) || !validImageName.MatchString(reply.Backend) {
		return BuildPreview{Error: incompatible}
	}
	if reply.Packages == nil {
		reply.Packages = []displayText{}
	}
	if reply.Warnings == nil {
		reply.Warnings = []displayText{}
	}
	if reply.Kernel.EROFSZip == nil {
		reply.Kernel.EROFSZip = []displayText{}
	}
	if reply.Kernel.Programs == nil {
		reply.Kernel.Programs = []displayText{}
	}
	if reply.Programs == reply.Architecture {
		reply.Programs = ""
	}
	if reply.Workload.Argv == nil {
		reply.Workload.Argv = []displayText{}
	}
	preview := BuildPreview{
		Name:                 reply.Name,
		Backend:              reply.Backend,
		BackendAvailable:     reply.BackendAvailable,
		CanBuild:             c.has(imageBuildBuilder),
		Architecture:         reply.Architecture,
		Programs:             reply.Programs,
		Release:              reply.Release,
		Snapshot:             reply.Snapshot,
		SourceDateEpoch:      reply.SourceDateEpoch,
		Packages:             reply.Packages,
		Kernel:               reply.Kernel,
		Compression:          reply.Compression,
		CompressionRequested: reply.CompressionRequested,
		Signing:              reply.Signing,
		Workload:             reply.Workload,
		Policy:               BuildPolicyPreview{Action: reply.PolicyPreview.Action, Path: reply.PolicyPreview.Path},
		SavesRecipe:          reply.SavesRecipe,
		BuilderSource:        reply.BuilderSource,
		BuilderSecurity:      reply.BuilderSecurity,
		Warnings:             reply.Warnings,
		Shortfall:            []displayText{},
		gen:                  c.gen,
		recipe:               q.Recipe,
		specText:             specText,
		plan:                 digest(string(r.stdout)),
	}
	if text := reply.PolicyPreview.Policy; len(text) > 0 && string(text) != "null" {
		rules, _, ok := readPolicy(text)
		if !ok {
			return BuildPreview{Error: incompatible}
		}
		preview.Policy.Rules = &rules
	}

	if bp := reply.BuilderPolicy; bp != nil {
		vm := &BuilderVMResources{
			VCPUs:     bp.Resources.VCPUs,
			MemoryMiB: bp.Resources.MemoryMiB,
			VaultMiB:  bp.Resources.VaultMiB,
			Egress:    []displayText{},
		}
		for _, e := range bp.Network.Egress {
			ports := make([]string, 0, len(e.Ports))
			for _, p := range e.Ports {
				ports = append(ports, fmt.Sprint(p))
			}
			label := e.Host
			if len(ports) > 0 {
				label += ":" + strings.Join(ports, ",")
			}
			if e.Access == "read_only" {
				label += " (read-only)"
			}
			vm.Egress = append(vm.Egress, displayText(line(label)))
		}
		preview.BuilderVM = vm
	}

	var limits *Limits
	var limitsWarn string
	needLimits := preview.BuilderVM != nil && c.has(hostLimits)
	needKeyStatus := !preview.Signing.TrustedForName && c.has(imageTrustLocal)
	if needLimits && needKeyStatus {
		var wg sync.WaitGroup
		wg.Go(func() { limits, limitsWarn = readHostLimits(c) })
		wg.Go(func() { preview.KeyStatus, preview.keyArgs = readBuildKeyStatus(c, preview.Name) })
		wg.Wait()
	} else {
		if needLimits {
			limits, limitsWarn = readHostLimits(c)
		}
		if needKeyStatus {
			preview.KeyStatus, preview.keyArgs = readBuildKeyStatus(c, preview.Name)
		}
	}
	if limitsWarn != "" {
		preview.Warnings = append(preview.Warnings, displayText(limitsWarn))
	}
	if preview.BuilderVM != nil {
		preview.Shortfall = builderShortfall(limits, preview.BuilderVM)
	}

	preview.options = append(options, buildBackendArgs(preview.Backend)...)
	// OpenBuild writes specText to a private file.
	preview.Command = displayText("scuro " + shellWords(slices.Concat([]string{"build"}, preview.options, buildSource(q.Recipe, "<spec.json>"))))

	noKernel := preview.Kernel.Kind == "cpu" &&
		(preview.Kernel.SHA256 == "" || preview.Programs != "" && !slices.Contains(preview.Kernel.Programs, preview.Programs))
	if noKernel {
		filtered := preview.Warnings[:0]
		for _, w := range preview.Warnings {
			if preview.KernelProblem == "" && strings.Contains(strings.ToLower(string(w)), "kernel") {
				preview.KernelProblem = w
				continue
			}
			filtered = append(filtered, w)
		}
		preview.Warnings = filtered
		if preview.KernelProblem == "" {
			preview.KernelProblem = "No signed CPU guest kernel is installed for this host."
			if preview.Kernel.SHA256 != "" {
				preview.KernelProblem = "The signed CPU guest kernel cannot run programs for " + preview.Programs + "."
			}
		}
	}
	preview.CanRun = preview.CanBuild && preview.BackendAvailable && preview.Signing.TrustedForName && len(preview.Shortfall) == 0 && !noKernel

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return BuildPreview{Error: "Another host was selected."}
	}
	s.buildSeq++
	preview.Token = digest("build", fmt.Sprint(s.buildSeq), preview.Name, preview.Backend, q.Recipe, string(specText), preview.plan)
	s.building = &preview
	return preview
}

func readHostLimits(c scope) (*Limits, string) {
	r := c.read("limits", "show", "-json")
	if r.problem != "" || r.exit != 0 {
		return nil, "Desktop could not read the limits of this host. Scuro checks them again when the builder starts."
	}
	var reply struct {
		Schema             int     `json:"schema_version"`
		VCPULimit          *uint64 `json:"vcpu_limit"`
		MemoryMiBLimit     *uint64 `json:"memory_mib_limit"`
		VCPUsAllocated     *uint64 `json:"vcpus_allocated"`
		MemoryMiBAllocated *uint64 `json:"memory_mib_allocated"`
	}
	if json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 ||
		reply.VCPULimit == nil || reply.MemoryMiBLimit == nil ||
		reply.VCPUsAllocated == nil || reply.MemoryMiBAllocated == nil {
		return nil, "Desktop could not read the limits of this host. Scuro checks them again when the builder starts."
	}
	return &Limits{
		VCPULimit:          *reply.VCPULimit,
		MemoryMiBLimit:     *reply.MemoryMiBLimit,
		VCPUsAllocated:     *reply.VCPUsAllocated,
		MemoryMiBAllocated: *reply.MemoryMiBAllocated,
	}, ""
}

func builderShortfall(l *Limits, vm *BuilderVMResources) []displayText {
	if l == nil || vm == nil {
		return []displayText{}
	}
	out := []displayText{}
	if l.VCPULimit > 0 && vm.VCPUs > 0 && l.VCPUsAllocated+uint64(vm.VCPUs) > l.VCPULimit {
		out = append(out, displayText(fmt.Sprintf(
			"The builder VM would exceed the vCPU limit of this host: it needs %d vCPUs, and %d of %d vCPUs are already in use.",
			vm.VCPUs, l.VCPUsAllocated, l.VCPULimit)))
	}
	if l.MemoryMiBLimit > 0 && vm.MemoryMiB > 0 && l.MemoryMiBAllocated+uint64(vm.MemoryMiB) > l.MemoryMiBLimit {
		out = append(out, displayText(fmt.Sprintf(
			"The builder VM would exceed the memory limit of this host: it needs %d MiB, and %d of %d MiB are already in use.",
			vm.MemoryMiB, l.MemoryMiBAllocated, l.MemoryMiBLimit)))
	}
	return out
}

func readBuildKeyStatus(c scope, name string) (*BuildKeyStatus, []string) {
	r := c.read("image", "key-status", "-json", "-name", name)
	var reply struct {
		Schema      int         `json:"schema_version"`
		State       string      `json:"state"`
		Action      displayText `json:"action"`
		NextCommand displayText `json:"next_command"`
	}
	if r.problem != "" || r.exit != 0 || json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.State == "" {
		return nil, nil
	}
	st := &BuildKeyStatus{
		State:       reply.State,
		Action:      reply.Action,
		NextCommand: reply.NextCommand,
	}
	var args []string
	switch reply.State {
	case "missing":
		args = []string{"image", "keygen"}
		st.CanOpen = true
	case "untrusted":
		args = []string{"image", "trust-local", "-scope", name}
		st.CanOpen = true
	}
	return st, args
}

// OpenKeySetup opens the command that prepares the local signing key for the
// reviewed build or rebuild in a host terminal (never prompting for sudo inside
// the webview).
func (s *Session) OpenKeySetup(token string) Launch {
	s.mu.Lock()
	c, problem := s.selected()
	var args []string
	current := false
	if b := s.building; b != nil && b.Token == token && b.gen == s.gen {
		args, current = b.keyArgs, true
	}
	if r := s.rebuilding; r != nil && r.Token == token && r.gen == s.gen {
		args, current = r.keyArgs, true
	}
	s.mu.Unlock()
	if problem != nil || !current {
		return Launch{Error: "This build review is no longer current. Review it again."}
	}
	if len(args) == 0 {
		return Launch{Error: "Key setup cannot be opened automatically for this key state."}
	}
	return c.opened(staying(args...), args)
}

// OpenBuild launches the reviewed scuro build command in a host terminal so
// the user sees live progress, can cancel with Ctrl-C, and enters sudo in their
// own terminal if installing. Atomically consumes the single-use review token
// under the session lock before any file or terminal I/O.
func (s *Session) OpenBuild(token string) Launch {
	s.mu.Lock()
	if s.building == nil || s.building.Token != token || s.building.gen != s.gen || s.target == nil {
		s.mu.Unlock()
		return Launch{Error: "This build review is no longer current. Review it again."}
	}
	reviewed := *s.building
	if !reviewed.CanRun {
		s.mu.Unlock()
		return Launch{Error: "This build is not ready to run. Resolve the signing, kernel, or capacity issue first."}
	}
	s.building = nil // reserve/consume before I/O so concurrent calls cannot open two terminals
	c := s.bound()
	s.mu.Unlock()

	var spec string
	remove := func() {}
	if reviewed.recipe == "" {
		var problem string
		if spec, remove, problem = c.route.stage(c.ctx, stagedSpec, reviewed.specText); problem != "" {
			return Launch{Error: problem}
		}
	}
	source := buildSource(reviewed.recipe, spec)
	launch := c.openReviewed(reviewed, source)
	if launch.Error != "" && launch.Command == "" {
		remove() // no build reads it
	}
	return launch
}

// openReviewed starts the build if it still is the reviewed one: a policy, a recipe
// or a kernel can change while the review is on the screen.
func (c scope) openReviewed(reviewed BuildPreview, source []string) Launch {
	now := c.planBuild(reviewed.options, source)
	if now.problem != "" || now.exit != 0 {
		return Launch{Error: now.failure()}
	}
	if digest(string(now.stdout)) != reviewed.plan {
		return Launch{Error: "The plan of this build changed after the review. Review it again."}
	}
	args := slices.Concat([]string{"build"}, reviewed.options, source)
	if hasSpace(args) {
		return c.launch(args...)
	}
	return c.opened(staying(args...), args)
}

// recipePolicy is the option that gives an image the policy of its recipe. A Scuro
// without a terminal in scuro exec does not take that policy by itself.
func (c scope) recipePolicy(options []string, recipe string) []string {
	var plan struct {
		Policy struct{ Action, Path string } `json:"policy_preview"`
	}
	r := c.planBuild(slices.DeleteFunc(slices.Clone(options), func(o string) bool { return o == "-y" }), []string{recipe})
	if r.problem != "" || r.exit != 0 || json.Unmarshal(r.stdout, &plan) != nil ||
		plan.Policy.Action != "template" || !validOperand(plan.Policy.Path) {
		return nil
	}
	return []string{"-policy-from", plan.Policy.Path}
}

func buildBackendArgs(backend string) []string {
	switch backend {
	case "builder", "mkosi":
		return []string{"-backend", backend}
	default:
		// scuro build only accepts -backend builder|mkosi; source builds such
		// as debootstrap select their own backend without a flag.
		return nil
	}
}

func hasSpace(args []string) bool {
	for _, a := range args {
		if strings.ContainsAny(a, " \t\r\n") {
			return true
		}
	}
	return false
}
