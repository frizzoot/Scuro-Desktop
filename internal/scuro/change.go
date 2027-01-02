package scuro

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// writeWait is how long Desktop waits for the result of a change. The
// command keeps running after that: stopping it could leave the change half
// done. writeLimit ends one that never exits.
const (
	writeWait  = 5 * time.Minute
	writeLimit = time.Hour
)

// Outcome is what is known about a change after its command.
type Outcome struct {
	// Status is one of the constants below. Only done confirms the request.
	Status  string `json:"status"`
	Message string `json:"message"`
	// Name is the hostname to show next, when the VM is listed.
	Name string `json:"name"`
	// Plan is the new preview when the status is changed.
	Plan *Plan `json:"plan"`
	// Removal is the new review of a removal in the same case.
	Removal *Removal `json:"removal"`
	// Comparison is the new review of a policy in the same case.
	Comparison *Comparison `json:"comparison"`
	// Deletion is the new review of a vault or disk in the same case.
	Deletion *Deletion `json:"deletion"`
	// Project is the new review of a change to a project in the same case.
	Project *ProjectReview `json:"project"`
	// Pick is what the user picked for a copy, measured again.
	Pick *Pick `json:"pick"`
	// Received: the folder of a copy from a machine can be opened.
	Received bool `json:"received"`
}

const (
	done     = "done"     // Scuro confirmed the request
	partial  = "partial"  // some of it happened, and Scuro says which part
	rejected = "rejected" // nothing changed
	changed  = "changed"  // nothing was sent: the preview is out of date
	unknown  = "unknown"  // the result is not confirmed

	// Only for a copy. The files that already arrived stay.
	failed    = "failed"
	cancelled = "cancelled"
)

func refuse(p *Problem) Outcome { return Outcome{Status: rejected, Message: p.Message} }

// write runs one change on the captured target. A refresh or a closed window
// does not stop the command. The session stays reserved
// until the command exits, also when the wait ends first.
func (c scope) write(args ...string) result { return c.writeThen(func() {}, args...) }

// writeThen is write with a last step for when the command has exited.
func (c scope) writeThen(last func(), args ...string) result {
	exited := make(chan result, 1)
	argv := c.target.scuro(args...)
	go func() {
		r := c.s.exec(context.WithoutCancel(c.ctx), writeLimit, argv)
		last()
		c.s.end()
		exited <- r
	}()
	timer := time.NewTimer(c.s.wait)
	defer timer.Stop()
	select {
	case r := <-exited:
		return r
	case <-timer.C:
		c.s.mu.Lock()
		c.s.reading = nil // a read that is still running predates this change
		c.s.mu.Unlock()
		return result{problem: "Scuro is still working on this request."}
	}
}

// Plan is the reviewed proposal for a new VM.
type Plan struct {
	Error string `json:"error"` // no proposal: the reason
	// Problems are the settings that Scuro does not accept.
	Problems []displayText `json:"problems"`

	Token string `json:"token"`
	Label string `json:"label"`
	Name  string `json:"name"`
	Image string `json:"image"`
	// Project is the project that the machine joins, or "".
	Project displayText `json:"project"`

	Kernel displayText `json:"kernel"`
	Rules
	// Shortfall is what the host lacks for a start now. A VM can still be
	// saved. Warnings are the CLI's other remarks.
	Shortfall []displayText `json:"shortfall"`
	Warnings  []string      `json:"warnings"`

	gen         int
	from        origin
	fingerprint string // everything reviewed except the free capacity
}

type planReply struct {
	Schema int    `json:"schema_version"`
	Action string `json:"action"`
	DryRun bool   `json:"dry_run"`
	Name   string `json:"name"`
	Label  string `json:"label"`
	Image  string `json:"image"`
	Policy json.RawMessage
	Plan   *struct {
		Name     string      `json:"name"`
		Release  uint64      `json:"release"`
		Kernel   displayText `json:"kernel"`
		KernelID string      `json:"kernel_sha256"`
		Driver   string      `json:"driver_volume"`
		Vault    int         `json:"vault_mib"`
		Capacity *struct {
			Problems []displayText `json:"problems"`
		} `json:"capacity"`
	} `json:"plan"`
}

// propose shows what Scuro would create. It changes nothing and reserves
// neither the hostname nor the capacity. Without a name, Scuro makes one from
// the label.
func (s *Session) propose(c scope, label, name string, from origin) Plan {
	p := c.preview(label, name, from)
	if p.Error == "" && !s.keep(c, &p) {
		return Plan{Error: "Another host was selected."}
	}
	return p
}

// keep makes p the one preview that Create accepts.
func (s *Session) keep(c scope, p *Plan) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return false
	}
	p.gen, p.Token = c.gen, p.fingerprint
	s.plan = p
	return true
}

func createArgs(label, name string, flags ...string) []string {
	args := append([]string{"create", "-json"}, flags...)
	if name != "" {
		args = append(args, "-hostname", name)
	}
	// Everything after -- is the label, so a label can start with a hyphen.
	return append(args, "--", label)
}

func (c scope) preview(label, name string, from origin) Plan {
	flags, remove, problem := c.flags(from)
	if problem != "" {
		return Plan{Error: problem}
	}
	defer remove()
	return c.previewFlags(label, name, from, flags)
}

func (c scope) previewFlags(label, name string, from origin, flags []string) Plan {
	r := c.plan(createArgs(label, name, append(flags, "-start", "-dry-run")...)...)
	var reply planReply
	// A shortfall exits 1 with a complete plan.
	if r.problem != "" || json.Unmarshal(r.stdout, &reply) != nil || (r.exit != 0 && r.exit != 1) {
		if r.problem == "" && from.src.text != nil {
			// Name the settings, not the private file that holds them.
			if found, _ := c.check(flags[1]); len(found) > 0 {
				return Plan{Error: "Scuro cannot use these settings.", Problems: found}
			}
		}
		return Plan{Error: r.failure()}
	}
	rules, _, ok := readPolicy(reply.Policy)
	if !ok || reply.Schema != 1 || reply.Action != "create" || !reply.DryRun || reply.Plan == nil || reply.Plan.Capacity == nil ||
		!hostname.MatchString(reply.Name) || (name != "" && reply.Name != name) ||
		(r.exit != 0) != (len(reply.Plan.Capacity.Problems) != 0) {
		return Plan{Error: incompatible}
	}
	// The label passed through WSL. It must arrive as it was typed.
	if reply.Label != label {
		return Plan{Error: otherLabel}
	}
	p := Plan{Label: label, Name: reply.Name, Image: line(reply.Image), Project: from.project.Name, Kernel: reply.Plan.Kernel, Rules: rules, from: from}
	if reply.Plan.Vault > 0 {
		p.Vault = reply.Plan.Vault
	}
	p.Shortfall = reply.Plan.Capacity.Problems
	p.Warnings = warnings(r.stderr)
	p.fingerprint = digest(reply.Name, label, reply.Image, string(reply.Policy),
		reply.Plan.Release, reply.Plan.Kernel, reply.Plan.KernelID, reply.Plan.Driver, reply.Plan.Vault, p.Warnings)
	p.Warnings = append(p.Warnings, unmet(c.image(p.Image), reply.Policy)...)
	return p
}

const otherLabel = "Scuro read a different label from the one you entered. Use a label without quotation marks or backslashes."

// warnings are the remarks of a command that otherwise worked.
func warnings(stderr string) []string {
	out := []string{}
	for row := range strings.Lines(stderr) {
		if text, ok := strings.CutPrefix(line(strings.TrimSpace(row)), "Warning: "); ok {
			out = append(out, text)
		}
	}
	return out
}

// Create saves the reviewed VM and starts it when asked. It checks the
// proposal again first. The hostname is fixed to the reviewed one, so Scuro
// refuses a repeated request instead of making a second VM.
func (s *Session) Create(token string, start bool) Outcome {
	s.mu.Lock()
	if s.plan == nil || s.plan.Token != token || s.plan.gen != s.gen || s.target == nil {
		s.mu.Unlock()
		return refuse(&Problem{kindRetry, "This preview is no longer current. Review the machine again."})
	}
	p := *s.plan
	c := scope{s, s.gen, s.ctx, *s.target, s.features}
	s.mu.Unlock()
	if busy := c.begin(p.Label); busy != nil {
		return refuse(busy)
	}
	// Share once across the re-preview and the create command.
	flags, remove, reason := c.flags(p.from)
	if reason != "" {
		s.end()
		return Outcome{Status: rejected, Message: reason}
	}
	// The name was free when the user saw it. If it is taken now, this
	// fails and nothing is sent.
	again := c.previewFlags(p.Label, p.Name, p.from, flags)
	if again.Error != "" || again.fingerprint != p.fingerprint || (start && len(again.Shortfall) != 0) {
		remove()
		s.end()
		if again.Error != "" {
			return Outcome{Status: rejected, Message: again.Error}
		}
		if !s.keep(c, &again) {
			return refuse(&Problem{kindRetry, "Another host was selected."})
		}
		message := "The proposal changed since the preview. Review it again."
		if again.fingerprint == p.fingerprint {
			message = "This host does not have the capacity to start the machine now."
		}
		return Outcome{Status: changed, Message: message, Plan: &again}
	}
	s.mu.Lock()
	if s.plan != nil && s.plan.Token == token {
		s.plan = nil // one preview, one request
	}
	s.mu.Unlock()
	if start {
		flags = append(flags, "-start")
	}
	return c.created("create", p, start, c.writeThen(remove, createArgs(p.Label, p.Name, flags...)...))
}

type changeReply struct {
	Schema     int      `json:"schema_version"`
	Action     string   `json:"action"`
	Name       string   `json:"name"`
	Label      string   `json:"label"`
	Outcome    string   `json:"outcome"`
	Completed  []string `json:"completed"`
	FailedStep string   `json:"failed_step"`
	VM         *struct {
		Name string `json:"name"`
		identityFields
	} `json:"vm"`
}

// created interprets the reply. Without a clear one, it looks for the VM.
// The hostname was free just before the request. action is create or clone.
func (c scope) created(action string, p Plan, start bool, r result) Outcome {
	if r.unstarted {
		return Outcome{Status: rejected, Message: r.problem}
	}
	label, project := line(p.Label), ""
	if p.Project != "" {
		project = " It is in the project " + string(p.Project) + "."
	}
	var reply changeReply
	matches := r.problem == "" && json.Unmarshal(r.stdout, &reply) == nil && reply.Schema == 1 && reply.Action == action && reply.Name == p.Name
	if matches && r.exit == 0 && reply.Outcome == "" {
		if !start {
			return Outcome{Status: done, Message: label + " was saved. It is stopped." + project, Name: p.Name}
		}
		if reply.VM != nil && reply.VM.Name == p.Name && reply.VM.Instance != "" {
			return Outcome{Status: done, Message: label + " is running." + project, Name: p.Name}
		}
	}
	saved := matches && r.exit == 1 && reply.Outcome == "partial" && slices.Contains(reply.Completed, "save")
	// Scuro saved the machine and then lost the answer to its start.
	lost := matches && r.exit == 1 && reply.Outcome == unknown && slices.Contains(reply.Completed, "save")
	reason := ""
	if r.exit != 0 || r.problem != "" {
		reason = " " + r.failure()
	}
	if saved && reply.FailedStep == "join" {
		return Outcome{Status: partial, Message: label + " was saved and is stopped, but it was not added to the project " + string(p.Project) + "." + reason, Name: p.Name}
	}
	now, machine, unread := c.find(p.Name)
	refused := r.problem == "" && r.exit == 1 && len(r.stdout) == 0
	// Another machine can have taken the hostname after the review.
	other := now != nil && (now.label != label || string(machine.Image) != string(p.Image))
	switch {
	case lost && (unread != "" || now != nil && now.state == "stopped"):
		return Outcome{Status: unknown, Message: label + " was saved. Its start is not confirmed." + reason, Name: p.Name}
	case unread != "":
		if saved {
			return Outcome{Status: partial, Message: label + " was saved, but it did not start." + reason, Name: p.Name}
		}
		return Outcome{Status: unknown, Message: "The result is not confirmed. Refresh and look for " + label + " before you create it again." + reason}
	case refused && (now == nil || other):
		return Outcome{Status: rejected, Message: "Nothing was created." + reason}
	case now == nil:
		return Outcome{Status: unknown, Message: label + " is not listed yet. Refresh before you create it again." + reason}
	case action == "clone":
		// The hostname alone does not show which request saved this machine.
		return Outcome{Status: unknown, Message: "A machine with the hostname " + p.Name + " is listed, but Scuro did not confirm that it is this copy. Check that machine before you start it or clone again." + reason, Name: p.Name}
	case now.state == "stopped" && start:
		if saved || r.problem == "" {
			return Outcome{Status: partial, Message: label + " was saved, but it did not start." + reason, Name: p.Name}
		}
		return Outcome{Status: unknown, Message: label + " was saved. Its start is not confirmed." + reason, Name: p.Name}
	case now.state == "stopped":
		return Outcome{Status: partial, Message: label + " was saved, but Scuro did not confirm the request." + reason, Name: p.Name}
	}
	return Outcome{Status: unknown, Message: label + " is listed as " + now.state + ", but Scuro did not confirm the request. Review it before you continue." + reason, Name: p.Name}
}

// verbs are the words for a confirmed change.
var verbs = map[Action]string{Start: "is running", Stop: "is stopped", Restart: "restarted", Pause: "is paused", Resume: "is running"}

// Change runs one lifecycle action on the VM behind ref. It reads the VM
// again first. Scuro checks the ID of the boot too.
func (s *Session) Change(ref string, action Action) Outcome {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return refuse(problem)
	}
	if verbs[action] == "" || !slices.Contains(id.actions, action) {
		return refuse(&Problem{kindRetry, "This action is not available for " + id.label + "."})
	}
	if busy := c.begin(id.label); busy != nil {
		return refuse(busy)
	}
	now, _, unread := c.find(id.name)
	if reason := func() string {
		switch {
		case unread != "":
			return unread
		case !c.current():
			return "Another host was selected."
		case now == nil:
			return id.label + " is no longer listed on this host."
		case now.ref != ref:
			return id.label + " restarted or was replaced. Review it again."
		case !slices.Contains(now.actions, action):
			return id.label + " is " + now.state + " now."
		}
		return ""
	}(); reason != "" {
		s.end()
		return Outcome{Status: rejected, Message: "Nothing changed. " + reason}
	}
	args := []string{}
	if id.boot != "" {
		args = append(args, "-instance", id.boot)
	} else if action == Start {
		// A machine that never started has no boot to name.
		args = append(args, "-definition", id.definition)
	}
	if action == Start {
		if reason := c.shortfall(id, args); reason != "" {
			s.end()
			return Outcome{Status: rejected, Message: id.label + " did not start. " + reason, Name: id.name}
		}
	}
	r := c.write(slices.Concat([]string{string(action), "-json"}, args, []string{"@" + id.name})...)
	return c.finished(id, action, r)
}

// shortfall checks a saved VM against the host before a start.
func (c scope) shortfall(id identity, args []string) string {
	r := c.plan(slices.Concat([]string{"start", "-dry-run", "-json"}, args, []string{"@" + id.name})...)
	var reply struct {
		Schema int `json:"schema_version"`
		Plan   *struct {
			Capacity struct {
				Problems []displayText `json:"problems"`
			} `json:"capacity"`
		} `json:"plan"`
	}
	if r.problem != "" || len(r.stdout) == 0 {
		return r.guarded()
	}
	if json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Plan == nil {
		return incompatible
	}
	var out []string
	for _, p := range reply.Plan.Capacity.Problems {
		out = append(out, strings.TrimSuffix(string(p), ".")+".")
	}
	if len(out) == 0 && r.exit != 0 {
		return r.failure()
	}
	return strings.Join(out, " ")
}

// finished interprets a lifecycle reply, then compares it with the list.
func (c scope) finished(id identity, action Action, r result) Outcome {
	if r.unstarted {
		return Outcome{Status: rejected, Message: r.problem, Name: id.name}
	}
	var reply changeReply
	if r.problem == "" && r.exit == 0 && json.Unmarshal(r.stdout, &reply) == nil && reply.Schema == 1 &&
		reply.Action == string(action) && reply.Name == id.name {
		booted := reply.VM != nil && reply.VM.Name == id.name && reply.VM.Instance != "" && reply.VM.Instance != id.boot
		switch {
		case action != Start && action != Restart,
			// A definition that was replaced just before the start is not
			// the reviewed VM.
			booted && (id.definition == "" || reply.VM.Definition == "" || reply.VM.Definition == id.definition):
			return Outcome{Status: done, Message: id.label + " " + verbs[action] + ".", Name: id.name}
		}
	}
	reason := " " + r.guarded()
	now, _, unread := c.find(id.name)
	switch {
	case unread != "" || now == nil:
		return Outcome{Status: unknown, Message: "The result is not confirmed. Refresh and check " + id.label + " before you try again." + reason}
	case r.problem == "" && r.exit != 0 && now.ref == id.ref && now.state == id.state:
		return Outcome{Status: rejected, Message: id.label + " is still " + now.state + "." + reason, Name: id.name}
	case r.problem == "" && r.exit != 0 && action == Restart && now.state == "stopped" && now.definition == id.definition:
		return Outcome{Status: partial, Message: id.label + " stopped, but it did not start again." + reason, Name: id.name}
	}
	return Outcome{Status: unknown, Message: "The result is not confirmed. " + id.label + " is " + now.state + " now. Review it before you try again." + reason, Name: id.name}
}

// SSH is the answer to one check for an SSH server.
type SSH struct {
	Ready bool `json:"ready"`
	// Ended: this boot is gone or not running, so more checks cannot help.
	Ended  bool   `json:"ended"`
	Detail string `json:"detail"`
}

// CheckSSH asks once whether the SSH server of this boot responds. It does
// not log in.
func (s *Session) CheckSSH(ref string) SSH {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return SSH{Ended: true, Detail: problem.Message}
	}
	if !slices.Contains(id.actions, Terminal) {
		return SSH{Ended: true, Detail: "SSH is not available for " + id.label + "."}
	}
	r := c.read("ssh", "-check", "-instance", id.boot, "@"+id.name)
	if r.problem == "" && r.exit == 0 {
		return SSH{Ready: true}
	}
	now, _, unread := c.find(id.name)
	ended := !c.current() || (unread == "" && (now == nil || now.ref != ref || now.state != "running"))
	return SSH{Ended: ended, Detail: r.failure()}
}

// Launch is the result of a request to open a terminal. Desktop does not see
// what happens in the terminal.
type Launch struct {
	Error string `json:"error"`
	// Command is what to run by hand when the terminal did not open.
	Command string `json:"command"`
}

// OpenTerminal logs in to this boot with scuro ssh, in a separate terminal.
// The login ends with the terminal. The VM keeps running.
func (s *Session) OpenTerminal(ref string) Launch {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return Launch{Error: problem.Message}
	}
	if !slices.Contains(id.actions, Terminal) {
		return Launch{Error: "SSH is not available for " + id.label + "."}
	}
	return c.launch("ssh", "-instance", id.boot, "@"+id.name)
}

// OpenDashboard opens the read-only terminal dashboard on this host.
func (s *Session) OpenDashboard() Launch {
	c, problem := s.scope()
	if problem != nil {
		return Launch{Error: problem.Message}
	}
	return c.launch("dashboard", "-read-only")
}

func (c scope) launch(args ...string) Launch { return c.opened(c.target.scuro(args...), args) }

// opened starts argv in a terminal. The arguments are for the message.
func (c scope) opened(argv, args []string) Launch {
	if err := c.s.open(argv); err != nil {
		message := "The terminal did not open. Run this command in a terminal on this host."
		if c.target.Distribution != "" {
			message = "The terminal did not open. Run this command in " + c.target.Distribution + " as " + c.target.User + "."
		}
		return Launch{Error: message, Command: "scuro " + shellWords(args)}
	}
	return Launch{}
}
