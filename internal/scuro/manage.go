package scuro

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The changes of one project that need a review. Each one is also the name of
// the Scuro command.
const (
	joinProject    = "add"
	leaveProject   = "remove"
	connectRoute   = "connect"
	closeRoute     = "disconnect"
	acceptPolicies = "accept"
	deleteProject  = "delete"
)

// ProjectRequest is a change that the user wants to review. Go looks up each
// name in the latest read, so the page cannot supply another one.
type ProjectRequest struct {
	Action  string `json:"action"`
	Ref     string `json:"ref"`     // the project
	Machine string `json:"machine"` // for add: the reference of the machine
	Member  string `json:"member"`  // for remove
	From    string `json:"from"`    // for connect and disconnect
	To      string `json:"to"`
	Port    int    `json:"port"`
}

// ProjectReview is what a change does to a project and to the policies of its
// members. Reading it changes nothing.
type ProjectReview struct {
	Error string `json:"error"` // no review: the reason
	// Token is empty when there is nothing to change.
	Token   string      `json:"token"`
	Action  string      `json:"action"`
	Project displayText `json:"project"`
	Member  string      `json:"member"`
	From    string      `json:"from"`
	To      string      `json:"to"`
	Port    int         `json:"port"`

	Listed   []Edit         `json:"listed"`   // in the list of the project
	Policies []PolicyChange `json:"policies"` // in the policies of its members
	Blocked  []displayText  `json:"blocked"`  // routes that do not work, so they are not listed
	// Stays is the access that the policies still give after the machine
	// left or the project is gone. Unknown is what Scuro could not read.
	Stays   []displayText `json:"stays"`
	Unknown []displayText `json:"unknown"`
	Also    []displayText `json:"also"` // other projects with this member

	// For a deletion: the machines stay, and so does each other file. Folder
	// says if the folder goes too.
	Machines []displayText `json:"machines"`
	Files    []displayText `json:"files"`
	More     bool          `json:"more_files"`
	Folder   bool          `json:"folder"`

	gen     int
	request ProjectRequest
	project Project
	id      identity // for add
	base    string   // names the reviewed files, policies and change for Scuro
}

// PolicyChange is what a review does to the policy of one member.
type PolicyChange struct {
	Member  displayText `json:"member"`
	File    displayText `json:"file"`
	When    string      `json:"when"` // now, next_start or file
	Changes []Edit      `json:"changes"`
	Saved   []Edit      `json:"saved"` // only for the next start of a running machine
}

// Scuro checks these names again. This keeps a name that Desktop did not
// clean, and an end on a paired host, apart from an option or a path.
var endpoint = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}([./][a-z][a-z0-9-]{0,62})?$`)

const oldProjects = "This version of Scuro cannot review a change to a project. Update Scuro, then try again."

// group finds a project of the latest read.
func (s *Session) group(ref string) (scope, Project, *Problem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, problem := s.selected()
	if problem != nil {
		return c, Project{}, problem
	}
	p, ok := s.projects[ref]
	if !ok {
		return c, p, &Problem{kindGone, "This project changed since the last read. Refresh and review it again."}
	}
	return c, p, nil
}

// PreviewProject asks Scuro what a change would do. It changes nothing.
func (s *Session) PreviewProject(q ProjectRequest) ProjectReview {
	c, p, problem := s.group(q.Ref)
	if problem != nil {
		return ProjectReview{Error: problem.Message}
	}
	r := ProjectReview{request: q, project: p}
	member := func(name string) bool {
		return hostname.MatchString(name) && slices.ContainsFunc(p.Members, func(m Member) bool { return string(m.Name) == name })
	}
	const moved = "This project changed since the last read. Refresh and review it again."
	switch q.Action {
	case joinProject:
		m, id, problem := s.lookup(q.Machine)
		if problem == nil && m.gen != c.gen {
			problem = anotherHost()
		}
		if problem != nil {
			return ProjectReview{Error: problem.Message}
		}
		r.id = id
	case leaveProject:
		if !member(q.Member) {
			return ProjectReview{Error: moved}
		}
	case connectRoute:
		if !member(q.From) || !member(q.To) {
			return ProjectReview{Error: moved}
		}
		if q.From == q.To {
			return ProjectReview{Error: "Select two different machines."}
		}
		if q.Port < 1 || q.Port > 65535 {
			return ProjectReview{Error: "Enter a port from 1 to 65535."}
		}
	case closeRoute:
		if !endpoint.MatchString(q.From) || !endpoint.MatchString(q.To) || !slices.ContainsFunc(p.Checks, func(x Rule) bool {
			return x.Check == "route" && string(x.From) == q.From && string(x.To) == q.To && x.Port == q.Port
		}) {
			return ProjectReview{Error: moved}
		}
	case acceptPolicies, deleteProject:
	default:
		return ProjectReview{Error: "This action is not available."}
	}
	return s.keepProject(c, c.review(r))
}

// keepProject makes r the one review that ApplyProject accepts.
func (s *Session) keepProject(c scope, r ProjectReview) ProjectReview {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return ProjectReview{Error: "Another host was selected."}
	}
	s.grouping = nil
	if r.Error == "" && r.base != "" {
		r.gen, r.Token = c.gen, digest("project", r.Action, r.base)
		s.grouping = &r
	}
	return r
}

// args is the command for a review, with its options in front of its names.
func (r ProjectReview) args(options ...string) []string {
	q := r.request
	args := append([]string{"project", q.Action, "-json"}, options...)
	args = append(args, r.project.path)
	switch q.Action {
	case joinProject:
		args = append(args, "@"+r.id.name)
	case leaveProject:
		args = append(args, "@"+q.Member)
	case connectRoute, closeRoute:
		args = append(args, "@"+q.From, "@"+q.To, strconv.Itoa(q.Port))
	}
	return args
}

type projectRoute struct {
	From displayText `json:"from"`
	To   displayText `json:"to"`
	Port int         `json:"port"`
	Note displayText `json:"note"`
}

func (r projectRoute) text() displayText {
	return displayText(fmt.Sprintf("%s to %s on port %d", r.From, r.To, r.Port))
}

func hostCommands(name displayText) displayText { return "Host commands in " + name }

type projectReply struct {
	Schema  int         `json:"schema_version"`
	Action  string      `json:"action"`
	Project displayText `json:"project"`
	Path    string      `json:"path"`
	Member  string      `json:"member"`
	DryRun  *bool       `json:"dry_run"`
	Base    string      `json:"base"`

	Changed  *bool          `json:"changed"`
	Added    []projectRoute `json:"added"`
	Removed  []projectRoute `json:"removed"`
	HostOn   []displayText  `json:"host_exec_on"`
	HostOff  []displayText  `json:"host_exec_off"`
	Policies []struct {
		Member  displayText `json:"member"`
		File    displayText `json:"file"`
		When    string      `json:"when"`
		Changes []string    `json:"changes"`
		Saved   []string    `json:"saved_changes"`
	} `json:"policies"`
	Blocked []projectRoute `json:"blocked"`
	Stays   *struct {
		Both        []projectRoute `json:"both_policies"`
		Member      []projectRoute `json:"member_policy"`
		HostExec    bool           `json:"host_exec"`
		Unknown     []displayText  `json:"unknown"`
		Also        []displayText  `json:"also_in"`
		AlsoUnknown bool           `json:"also_in_unknown"`
	} `json:"stays"`

	// After a change that stopped halfway.
	Outcome   string   `json:"outcome"`
	Completed []string `json:"completed"`

	// For a deletion.
	Deleted *struct {
		File   string `json:"file"`
		Folder bool   `json:"folder"`
	} `json:"deleted"`
	KeptFiles []displayText  `json:"kept_files"`
	MoreFiles bool           `json:"more_files"`
	KeptVMs   []displayText  `json:"kept_vms"`
	Allowed   []projectRoute `json:"still_allowed"`
	HostExec  []displayText  `json:"host_exec"`
	Unknown   []displayText  `json:"unknown"`
}

// answers says if the reply is for this request.
func (x projectReply) answers(r ProjectReview, dry bool) bool {
	q := r.request
	if x.Schema != 1 || x.Action != "project "+q.Action || x.Project != r.project.Name || x.DryRun == nil || *x.DryRun != dry {
		return false
	}
	if q.Action == deleteProject {
		return x.Deleted != nil && x.Deleted.File == r.project.path && x.KeptFiles != nil && x.KeptVMs != nil && x.Allowed != nil && x.HostExec != nil && x.Unknown != nil
	}
	name := map[string]string{joinProject: r.id.name, leaveProject: q.Member}[q.Action]
	return x.Path == r.project.path && x.Member == name && x.Changed != nil &&
		(q.Action != leaveProject || x.Stays != nil) &&
		x.Added != nil && x.Removed != nil && x.HostOn != nil && x.HostOff != nil && x.Policies != nil && x.Blocked != nil
}

// review makes a new review of the same request.
func (c scope) review(r ProjectReview) ProjectReview {
	q := r.request
	if q.Action == joinProject {
		if reason := c.unchanged(r.id); reason != "" {
			return ProjectReview{Error: reason}
		}
	}
	res := c.read(r.args("-dry-run")...)
	var x projectReply
	switch {
	case res.problem == "" && res.exit == 2: // Scuro did not accept the options
		return ProjectReview{Error: oldProjects}
	case res.problem != "" || res.exit != 0:
		return ProjectReview{Error: res.failure()}
	case json.Unmarshal(res.stdout, &x) != nil || !x.answers(r, true):
		return ProjectReview{Error: incompatible}
	case !reviewBase.MatchString(x.Base):
		return ProjectReview{Error: oldProjects}
	}
	out := ProjectReview{Action: q.Action, Project: r.project.Name, Member: x.Member, From: q.From, To: q.To, Port: q.Port,
		Listed: []Edit{}, Policies: []PolicyChange{}, Blocked: []displayText{}, Stays: []displayText{}, Unknown: []displayText{}, Also: []displayText{},
		request: q, project: r.project, id: r.id}
	if q.Action == deleteProject {
		out.base = x.Base
		out.Machines, out.Files, out.More, out.Folder = x.KeptVMs, x.KeptFiles, x.MoreFiles, x.Deleted.Folder
		for _, route := range x.Allowed {
			out.Stays = append(out.Stays, route.text())
		}
		for _, name := range x.HostExec {
			out.Stays = append(out.Stays, hostCommands(name))
		}
		for _, part := range x.Unknown {
			text := map[displayText]displayText{
				"files":   "Scuro cannot list the directory of the project, so the directory is kept.",
				"members": "Scuro cannot read the project file, so its members are not known.",
				"access":  "Scuro cannot read every policy, so the machines can keep more access than listed.",
			}[part]
			if text == "" {
				text = "Scuro could not read this: " + part + "."
			}
			out.Unknown = append(out.Unknown, text)
		}
		return out
	}
	if *x.Changed {
		out.base = x.Base
	}
	for _, route := range x.Added {
		out.Listed = append(out.Listed, Edit{"added", route.text()})
	}
	for _, name := range x.HostOn {
		out.Listed = append(out.Listed, Edit{"added", hostCommands(name)})
	}
	for _, route := range x.Removed {
		out.Listed = append(out.Listed, Edit{"removed", route.text()})
	}
	for _, name := range x.HostOff {
		out.Listed = append(out.Listed, Edit{"removed", hostCommands(name)})
	}
	for _, p := range x.Policies {
		if p.When != "now" && p.When != "next_start" && p.When != "file" {
			return ProjectReview{Error: incompatible}
		}
		out.Policies = append(out.Policies, PolicyChange{Member: p.Member, File: p.File, When: p.When, Changes: edits(p.Changes), Saved: edits(p.Saved)})
	}
	for _, route := range x.Blocked {
		text := route.text()
		if route.Note != "" {
			text += ": " + route.Note
		}
		out.Blocked = append(out.Blocked, text)
	}
	if x.Stays != nil {
		for _, route := range slices.Concat(x.Stays.Both, x.Stays.Member) {
			out.Stays = append(out.Stays, route.text())
		}
		if x.Stays.HostExec {
			out.Stays = append(out.Stays, hostCommands(displayText(x.Member)))
		}
		out.Unknown = append(out.Unknown, x.Stays.Unknown...)
		out.Also = append(out.Also, x.Stays.Also...)
		if x.Stays.AlsoUnknown {
			out.Unknown = append(out.Unknown, "Scuro cannot read every project, so the machine can be in more of them.")
		}
	}
	return out
}

// ApplyProject makes the reviewed change. It reviews again first. Scuro
// refuses the request if the project, a policy or the change is not the
// reviewed one.
func (s *Session) ApplyProject(token string) Outcome {
	s.mu.Lock()
	if s.grouping == nil || token == "" || s.grouping.Token != token || s.grouping.gen != s.gen || s.target == nil {
		s.mu.Unlock()
		return refuse(&Problem{kindRetry, "This review is no longer current. Review the change again."})
	}
	reviewed := *s.grouping
	c := scope{s, s.gen, s.ctx, *s.target, s.features}
	s.mu.Unlock()
	nothing := "Nothing was changed. "
	if reviewed.Action == deleteProject {
		nothing = "Nothing was deleted. "
	}
	if busy := c.begin("the project " + string(reviewed.Project)); busy != nil {
		return refuse(busy)
	}
	again := c.review(reviewed)
	if again.Error != "" {
		s.end()
		return Outcome{Status: rejected, Message: nothing + again.Error}
	}
	if again.base != reviewed.base {
		s.end()
		again = s.keepProject(c, again)
		if again.Error != "" {
			return refuse(&Problem{kindRetry, again.Error})
		}
		return Outcome{Status: changed, Message: "The project or a policy changed since the review. Review the change again.", Project: &again}
	}
	s.mu.Lock()
	if s.grouping != nil && s.grouping.Token == token {
		s.grouping = nil // one review, one request
	}
	s.mu.Unlock()
	options := []string{"-base", reviewed.base}
	if reviewed.Action == leaveProject || reviewed.Action == deleteProject {
		// -y answers the question that the review on screen replaces.
		options = append(options, "-y")
	}
	return c.regrouped(reviewed, nothing, c.write(reviewed.args(options...)...))
}

// regrouped interprets the reply. Without a clear one, it reviews again.
func (c scope) regrouped(r ProjectReview, nothing string, res result) Outcome {
	if res.unstarted {
		return Outcome{Status: rejected, Message: res.problem}
	}
	var x projectReply
	clear := res.problem == "" && json.Unmarshal(res.stdout, &x) == nil && x.answers(r, false)
	if clear && res.exit == 0 && x.Outcome == "" {
		message := r.success(x)
		for _, text := range warnings(res.stderr) {
			message += " " + strings.TrimSuffix(text, ".") + "."
		}
		return Outcome{Status: done, Message: message}
	}
	reason := " " + res.failure()
	project := "the project " + string(r.Project)
	switch {
	case clear && res.exit == 1 && x.Outcome == partial:
		return Outcome{Status: partial, Message: "Only a part of this change was made." + completed(x.Completed) + reason}
	case clear && res.exit == 1 && x.Outcome == unknown:
		return Outcome{Status: unknown, Message: "The result is not confirmed." + completed(x.Completed) + " Refresh and check " + project + " before you try again." + reason}
	case res.problem == "" && res.exit == 1 && len(res.stdout) == 0:
		// Scuro then says that it changed nothing.
		reason = strings.TrimSpace(reason)
		if strings.Contains(reason, strings.TrimSuffix(nothing, ". ")) {
			nothing = ""
		}
		return Outcome{Status: rejected, Message: nothing + reason}
	}
	if r.Action == deleteProject {
		list, unread := c.projects()
		if unread == "" && !slices.ContainsFunc(list.List, func(p Project) bool { return p.Ref == r.project.Ref }) {
			return Outcome{Status: unknown, Message: "The project " + string(r.Project) + " is no longer listed, but Scuro did not confirm the deletion." + reason}
		}
	} else if now := c.review(r); now.Error == "" && now.base == "" {
		return Outcome{Status: unknown, Message: "Nothing is left to change, but Scuro did not confirm the request. Refresh and check " + project + "." + reason}
	}
	return Outcome{Status: unknown, Message: "The result is not confirmed. Refresh and check " + project + " before you try again." + reason}
}

func (r ProjectReview) success(x projectReply) string {
	project := string(r.Project)
	route := fmt.Sprintf("%s to %s on port %d", r.From, r.To, r.Port)
	// A route needs both policies. One of them is enough to end it.
	var later []string
	now := false
	for _, p := range r.Policies {
		now = now || p.When == "now"
		if p.When == "next_start" {
			later = append(later, string(p.Member))
		}
	}
	next := strings.Join(later, " and ")
	switch r.Action {
	case joinProject:
		return r.id.label + " is in the project " + project + "."
	case leaveProject:
		return r.Member + " is no longer in the project " + project + ". Its policy was not changed."
	case connectRoute:
		if next != "" {
			next = " It can work after the next start of " + next + "."
		}
		return "The policies allow " + route + "." + next
	case closeRoute:
		if next != "" && !now {
			return "The policies no longer allow " + route + ". This takes effect at the next start of " + next + "."
		}
		return "The policies no longer allow " + route + "."
	case acceptPolicies:
		return "The project " + project + " now lists what the policies allow."
	}
	message := "The project " + project + " was deleted. Its machines and their policies were not changed."
	if !x.Deleted.Folder {
		message += " Its directory and the other files in it are kept."
	}
	return message
}

// completed names the policies that a stopped change saved.
func completed(steps []string) string {
	var names []string
	for _, step := range steps {
		if name, ok := strings.CutPrefix(step, "policy:"); ok && endpoint.MatchString(name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	if len(names) == 1 {
		return " The policy of " + names[0] + " changed."
	}
	return " The policies of " + strings.Join(names, " and ") + " changed."
}

func (c scope) projects() (*Projects, string) { return projects(c.read("project", "ls", "-json")) }

const projectName = "Use 1 to 63 lowercase letters, digits or hyphens. Start with a letter."

// CreateProject makes a project without members. Scuro refuses a name that is
// in use, so a repeat cannot change another project.
func (s *Session) CreateProject(name string) Outcome {
	c, problem := s.scope()
	if problem != nil {
		return refuse(problem)
	}
	if !hostname.MatchString(name) {
		return refuse(&Problem{kindRetry, projectName})
	}
	if busy := c.begin("the project " + name); busy != nil {
		return refuse(busy)
	}
	return c.named(name, "", c.write("project", "create", "-json", name))
}

// RenameProject changes only the name of a project.
func (s *Session) RenameProject(ref, name string) Outcome {
	c, p, problem := s.group(ref)
	if problem != nil {
		return refuse(problem)
	}
	if !hostname.MatchString(name) {
		return refuse(&Problem{kindRetry, projectName})
	}
	if busy := c.begin("the project " + string(p.Name)); busy != nil {
		return refuse(busy)
	}
	return c.named(name, string(p.Name), c.write("project", "rename", "-json", p.path, name))
}

// named interprets the reply to a new name. Without a clear one, it reads the
// list. old is empty for a new project.
func (c scope) named(name, old string, r result) Outcome {
	action, message := "project create", "The project "+name+" was created."
	if old != "" {
		action, message = "project rename", "The project "+old+" is now "+name+"."
	}
	if r.unstarted {
		return Outcome{Status: rejected, Message: r.problem}
	}
	var reply struct {
		Schema  int    `json:"schema_version"`
		Action  string `json:"action"`
		Project string `json:"project"`
	}
	if r.problem == "" && r.exit == 0 && json.Unmarshal(r.stdout, &reply) == nil && reply.Schema == 1 && reply.Action == action && reply.Project == name {
		return Outcome{Status: done, Message: message}
	}
	if r.problem == "" && r.exit == 2 { // Scuro did not accept -json
		return Outcome{Status: rejected, Message: "This version of Scuro cannot confirm a change to a project. Update Scuro, then try again."}
	}
	if r.problem == "" && r.exit == 1 {
		return Outcome{Status: rejected, Message: strings.TrimSuffix(r.failure(), ".") + "."}
	}
	reason := " " + r.failure()
	if list, unread := c.projects(); unread == "" && slices.ContainsFunc(list.List, func(p Project) bool { return string(p.Name) == name }) {
		return Outcome{Status: unknown, Message: "The project " + name + " is listed, but Scuro did not confirm the request." + reason}
	}
	return Outcome{Status: unknown, Message: "The result is not confirmed. Refresh and look for the project " + name + " before you try again." + reason}
}
