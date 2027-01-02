package scuro

import (
	"encoding/json"
	"slices"
	"strings"
)

// Removal is the reviewed removal of one saved machine: what goes and what
// stays. Storage is never part of it.
type Removal struct {
	Error string `json:"error"` // no review: the reason
	Token string `json:"token"`
	Label string `json:"label"`
	Name  string `json:"name"`

	Projects []displayText `json:"projects"` // the machine leaves these
	Issues   []displayText `json:"issues"`   // projects that could not be read
	Vault    int           `json:"vault_mib"`
	Disk     uint64        `json:"disk_bytes"`
	Rules    []displayText `json:"rules"` // rules of other machines that name it
	// Unknown are the parts that Scuro could not read: projects, vaults,
	// disks or network. They can hold more than the lists above show.
	Unknown []displayText `json:"unknown"`

	gen         int
	id          identity
	fingerprint string
}

// PreviewRemove asks Scuro what a removal would do. It changes nothing.
func (s *Session) PreviewRemove(ref string) Removal {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return Removal{Error: problem.Message}
	}
	if !slices.Contains(id.actions, Remove) {
		return Removal{Error: "Only a stopped machine can be removed."}
	}
	r := c.removal(id)
	if r.Error == "" && !s.keepRemoval(c, &r) {
		return Removal{Error: "Another host was selected."}
	}
	return r
}

// keepRemoval makes r the one review that Remove accepts.
func (s *Session) keepRemoval(c scope, r *Removal) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return false
	}
	r.gen, r.Token = c.gen, r.fingerprint
	s.removing = r
	return true
}

func (c scope) removal(id identity) Removal {
	r := c.read("rm", "-dry-run", "-json", "-definition", id.definition, "@"+id.name)
	var reply struct {
		Schema     int           `json:"schema_version"`
		Action     string        `json:"action"`
		Name       string        `json:"name"`
		DryRun     bool          `json:"dry_run"`
		Verdict    string        `json:"verdict"`
		Reason     displayText   `json:"reason"`
		Definition string        `json:"definition"`
		Projects   []displayText `json:"projects"`
		Issues     []displayText `json:"issues"`
		Vault      *struct {
			Size int `json:"mib"`
		} `json:"vault"`
		Disk *struct {
			Bytes uint64 `json:"bytes"`
		} `json:"disk"`
		Rules   []displayText `json:"rules_that_stay"`
		Unknown []displayText `json:"unknown"`
	}
	// A refusal exits 1 with a complete review.
	if r.problem != "" || (r.exit != 0 && r.exit != 1) || len(r.stdout) == 0 {
		return Removal{Error: r.failure()}
	}
	if json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Action != "rm" || !reply.DryRun || reply.Name != id.name ||
		(reply.Verdict == "eligible") != (r.exit == 0) {
		return Removal{Error: incompatible}
	}
	if r.exit != 0 {
		if reply.Reason == "" {
			return Removal{Error: r.failure()}
		}
		return Removal{Error: strings.TrimSuffix(string(reply.Reason), ".") + "."}
	}
	// Without these lists, the review could hide something that stays.
	if reply.Definition != id.definition || reply.Projects == nil || reply.Issues == nil || reply.Rules == nil || reply.Unknown == nil {
		return Removal{Error: incompatible}
	}
	out := Removal{Label: id.label, Name: id.name, Projects: reply.Projects, Issues: reply.Issues, Rules: reply.Rules, Unknown: reply.Unknown, id: id}
	if reply.Vault != nil {
		out.Vault = reply.Vault.Size
	}
	if reply.Disk != nil {
		out.Disk = reply.Disk.Bytes
	}
	out.fingerprint = digest(id.ref, out.Projects, out.Issues, reply.Vault, reply.Disk, out.Rules, out.Unknown)
	return out
}

// Remove deletes the reviewed definition and its policy. It reviews again
// first, and Scuro refuses the request if the definition was replaced.
func (s *Session) Remove(token string) Outcome {
	s.mu.Lock()
	if s.removing == nil || s.removing.Token != token || s.removing.gen != s.gen || s.target == nil {
		s.mu.Unlock()
		return refuse(&Problem{kindRetry, "This review is no longer current. Review the removal again."})
	}
	reviewed := *s.removing
	c := scope{s, s.gen, s.ctx, *s.target, s.features}
	s.mu.Unlock()
	id := reviewed.id
	if busy := c.begin(id.label); busy != nil {
		return refuse(busy)
	}
	if reason := c.unchanged(id); reason != "" {
		s.end()
		return Outcome{Status: rejected, Message: "Nothing was removed. " + reason}
	}
	again := c.removal(id)
	if again.Error != "" {
		s.end()
		return Outcome{Status: rejected, Message: "Nothing was removed. " + again.Error, Name: id.name}
	}
	if again.fingerprint != reviewed.fingerprint {
		s.end()
		if !s.keepRemoval(c, &again) {
			return refuse(&Problem{kindRetry, "Another host was selected."})
		}
		return Outcome{Status: changed, Message: "The review is out of date, because the storage, the rules or the projects changed. Review the removal again.", Name: id.name, Removal: &again}
	}
	s.mu.Lock()
	if s.removing != nil && s.removing.Token == token {
		s.removing = nil // one review, one request
	}
	s.mu.Unlock()
	return c.removed(reviewed, c.write("rm", "-y", "-json", "-definition", id.definition, "@"+id.name))
}

// removed interprets the reply. Without a clear one, it looks for the machine.
func (c scope) removed(reviewed Removal, r result) Outcome {
	id := reviewed.id
	if r.unstarted {
		return Outcome{Status: rejected, Message: r.problem, Name: id.name}
	}
	var reply changeReply
	if r.problem == "" && r.exit == 0 && json.Unmarshal(r.stdout, &reply) == nil && reply.Schema == 1 && reply.Action == "rm" && reply.Name == id.name {
		message := id.label + " was removed."
		switch {
		case reviewed.Vault > 0 && reviewed.Disk > 0:
			message += " Its vault and its disk stay on the host."
		case reviewed.Vault > 0:
			message += " Its vault stays on the host."
		case reviewed.Disk > 0:
			message += " Its disk stays on the host."
		}
		if slices.Contains(reviewed.Unknown, "vaults") || slices.Contains(reviewed.Unknown, "disks") {
			message += " Scuro could not check all of its storage. Look for it in Assets."
		}
		// Scuro removes the machine first, then updates the projects.
		for _, text := range warnings(r.stderr) {
			message += " " + strings.TrimSuffix(text, ".") + "."
		}
		return Outcome{Status: done, Message: message}
	}
	reason := " " + r.failure()
	now, _, unread := c.find(id.name)
	switch {
	case unread != "":
		return Outcome{Status: unknown, Message: "The result is not confirmed. Refresh and look for " + id.label + " before you try again." + reason}
	case now == nil:
		return Outcome{Status: unknown, Message: id.label + " is no longer listed, but Scuro did not confirm the removal." + reason}
	case r.problem == "" && r.exit != 0:
		return Outcome{Status: rejected, Message: "Nothing was removed." + reason, Name: id.name}
	}
	return Outcome{Status: unknown, Message: "The result is not confirmed. " + id.label + " is still listed. Review it before you try again." + reason, Name: id.name}
}
