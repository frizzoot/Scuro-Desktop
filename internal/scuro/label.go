package scuro

import (
	"encoding/json"
	"slices"
	"strings"
)

// SetLabel changes only the label of the saved machine behind ref. Scuro
// refuses the request if the definition was replaced. The hostname stays, so
// the reference stays valid too.
func (s *Session) SetLabel(ref, label string) Outcome {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return refuse(problem)
	}
	if !slices.Contains(id.actions, EditLabel) {
		return refuse(&Problem{kindRetry, "This action is not available for " + id.label + "."})
	}
	label = strings.TrimSpace(label)
	if text := c.badLabel(label); text != "" {
		return refuse(&Problem{kindRetry, text})
	}
	if busy := c.begin(id.label); busy != nil {
		return refuse(busy)
	}
	now, reason := c.again(id)
	if reason == "" && now.label != id.label {
		reason = "It is " + now.label + " now. Review it again."
	}
	if reason != "" {
		s.end()
		return Outcome{Status: rejected, Message: "The label was not changed. " + reason, Name: id.name}
	}
	// Everything after -- is an operand, so a label can start with a hyphen.
	return c.labelled(id, label, c.write("rename", "-json", "-definition", id.definition, "--", "@"+id.name, label))
}

// badLabel says why a label cannot be sent, or "".
func (c scope) badLabel(label string) string {
	switch {
	case label == "":
		return "Enter a label."
	case label != line(label):
		return "Use a label without control or formatting characters."
	case c.target.Distribution != "" && strings.ContainsAny(label, `"\`):
		// WSL can change these characters on their way to Scuro.
		return "Use a label without quotation marks or backslashes."
	}
	return ""
}

// labelled interprets the reply. Without a clear one, it reads the label.
func (c scope) labelled(id identity, label string, r result) Outcome {
	if r.unstarted {
		return Outcome{Status: rejected, Message: r.problem, Name: id.name}
	}
	var reply changeReply
	if r.problem == "" && r.exit == 0 && json.Unmarshal(r.stdout, &reply) == nil && reply.Schema == 1 && reply.Action == "rename" && reply.Name == id.name {
		if reply.Label == label {
			return Outcome{Status: done, Message: "The label is now " + label + ". The hostname is still " + id.name + ".", Name: id.name}
		}
		if reply.Label != "" {
			return Outcome{Status: partial, Message: "The label is now " + line(reply.Label) + ". This is not the label that you entered.", Name: id.name}
		}
	}
	reason := " " + r.guarded()
	now, _, unread := c.find(id.name)
	switch {
	case unread != "" || now == nil:
		return Outcome{Status: unknown, Message: "The result is not confirmed. Refresh and check the label of " + id.name + " before you try again." + reason}
	case r.problem == "" && r.exit != 0 && (now.label == id.label || now.definition != id.definition):
		return Outcome{Status: rejected, Message: "The label was not changed." + reason, Name: id.name}
	}
	return Outcome{Status: unknown, Message: "The result is not confirmed. The label of " + id.name + " is " + now.label + " now. Check it before you try again." + reason, Name: id.name}
}
