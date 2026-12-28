package scuro

import (
	"encoding/json"
	"slices"
	"strings"
)

// cloneReview is the feature of a Scuro that can preview a clone and refuse it
// when the machine is no longer the one of the preview.
const cloneReview = "clone.review"

// Clone is the reviewed copy of one machine. Memory, vault and disk are never
// part of it. The copy joins no project and does not start.
type Clone struct {
	Plan
	Source     string `json:"source"`      // its label
	SourceName string `json:"source_name"` // its hostname
	// Keys counts the public SSH keys that the copy accepts too.
	Keys int `json:"login_keys"`
	// RulesDiffer: the machine runs with other rules than its saved ones. The
	// copy gets the saved ones.
	RulesDiffer bool `json:"rules_differ"`

	id   identity
	base string // binds the copy to all of this
}

// clonable adds the action to each machine that can have a new label.
func clonable(vms []Machine, ids []identity) {
	for i := range ids {
		if slices.Contains(ids[i].actions, EditLabel) {
			ids[i].actions = append(slices.Clone(ids[i].actions), CloneMachine)
			vms[i].Actions = ids[i].actions
		}
	}
}

// PreviewClone asks Scuro what a copy with this label would be. It changes
// nothing and does not reserve the hostname.
func (s *Session) PreviewClone(ref, label string) Clone {
	refused := func(text string) Clone { return Clone{Plan: Plan{Error: text}} }
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return refused(problem.Message)
	}
	if !slices.Contains(id.actions, CloneMachine) {
		return refused("This action is not available for " + id.label + ".")
	}
	label = strings.TrimSpace(label)
	if text := c.badLabel(label); text != "" {
		return refused(text)
	}
	p := c.clone(id, label)
	if p.Error != "" {
		return p
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return refused("Another host was selected.")
	}
	p.gen, p.Token = c.gen, digest(p.base, p.id.ref, p.Name, p.Label, p.Image)
	s.cloning = &p
	return p
}

func (c scope) clone(id identity, label string) Clone {
	r := c.plan("clone", "-dry-run", "-json", "-definition", id.definition, "--", "@"+id.name, label)
	var reply struct {
		planReply
		Source     string `json:"source"`
		Definition string `json:"source_definition"`
		Base       string `json:"base"`
		Keys       *int   `json:"login_keys"`
		Differ     *bool  `json:"rules_differ"`
	}
	refused := func(text string) Clone { return Clone{Plan: Plan{Error: text}} }
	if r.problem != "" || r.exit != 0 {
		return refused(r.guarded())
	}
	if json.Unmarshal(r.stdout, &reply) != nil {
		return refused(incompatible)
	}
	rules, _, ok := readPolicy(reply.Policy)
	if !ok || reply.Schema != 1 || reply.Action != "clone" || !reply.DryRun || reply.Plan == nil || reply.Plan.Capacity == nil ||
		!hostname.MatchString(reply.Name) || reply.Name == id.name || reply.Source != id.name || reply.Definition != id.definition ||
		!machineID.MatchString(reply.Base) || !validOperand(reply.Image) || reply.Keys == nil || reply.Differ == nil {
		return refused(incompatible)
	}
	if reply.Label != label {
		return refused(otherLabel)
	}
	return Clone{
		Plan: Plan{Label: label, Name: reply.Name, Image: reply.Image, Kernel: reply.Plan.Kernel, Rules: rules,
			Shortfall: reply.Plan.Capacity.Problems, Warnings: []string{}},
		Source: id.label, SourceName: id.name, Keys: *reply.Keys, RulesDiffer: *reply.Differ, id: id, base: reply.Base,
	}
}

// Clone saves the reviewed copy, stopped. Scuro compares the machine, its saved
// policy and the copy with the review in the same step. The hostname is fixed,
// so a repeated request never makes a second copy.
func (s *Session) Clone(token string) Outcome {
	s.mu.Lock()
	if s.cloning == nil || s.cloning.Token != token || s.cloning.gen != s.gen || s.target == nil {
		s.mu.Unlock()
		return refuse(&Problem{kindRetry, "This review is no longer current. Review the copy again."})
	}
	p := *s.cloning
	c := scope{s, s.gen, s.ctx, *s.target, s.features}
	s.mu.Unlock()
	if busy := c.begin(p.Label); busy != nil {
		return refuse(busy)
	}
	s.mu.Lock()
	if s.cloning != nil && s.cloning.Token == token {
		s.cloning = nil // one review, one request
	}
	s.mu.Unlock()
	return c.created("clone", p.Plan, false, c.write("clone", "-json", "-definition", p.id.definition, "-base", p.base,
		"-hostname", p.Name, "--", "@"+p.id.name, p.Label))
}
