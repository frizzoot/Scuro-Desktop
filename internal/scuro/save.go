package scuro

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
)

// Saved is the result of Save Policy.
type Saved struct {
	Cancelled bool   `json:"cancelled"` // no file was chosen
	File      string `json:"file"`      // for display. Empty without a file.
	Error     string `json:"error"`
}

// PolicyFileName is what the system dialog offers for the policy of a machine.
func (s *Session) PolicyFileName(ref string) (name, problem string) {
	_, id, gone := s.lookup(ref)
	switch {
	case gone != nil:
		return "", gone.Message
	case !slices.Contains(id.actions, SavePolicy):
		return "", "Scuro does not give the policy of " + id.label + " to this account."
	}
	return id.name + ".json", ""
}

// SavePolicy writes the policy of a machine to the file that the user chose in
// the system dialog. Scuro writes the file itself, and never over another one.
func (s *Session) SavePolicy(ref, file string) Saved {
	if _, problem := s.PolicyFileName(ref); problem != "" {
		return Saved{Error: problem}
	}
	if file == "" {
		return Saved{Cancelled: true}
	}
	if filepath.Ext(file) == "" {
		file += ".json"
	}
	if _, err := os.Lstat(file); err == nil {
		return Saved{Error: "Nothing was saved. " + line(filepath.Base(file)) + " exists already. Choose a new name, because Scuro does not replace a file."}
	}
	c, id, gone := s.lookup(ref)
	if gone != nil {
		return Saved{Error: gone.Message}
	}
	folder := c.route.receive(c.ctx, filepath.Dir(file))
	if folder.problem != "" {
		return Saved{Error: "Nothing was saved. " + folder.problem}
	}
	defer folder.remove()
	target := path.Join(folder.path, filepath.Base(file))
	if !usablePath(target) {
		return Saved{Error: "Nothing was saved. " + c.route.phrases().noPlace}
	}
	if reason := c.unchanged(id); reason != "" {
		return Saved{Error: "Nothing was saved. " + reason}
	}
	r := c.plan("policy", "save", "-json", "@"+id.name, target)
	var reply struct {
		Schema int    `json:"schema_version"`
		Action string `json:"action"`
		Name   string `json:"name"`
		File   string `json:"file"`
	}
	switch {
	case r.unstarted:
		return Saved{Error: r.problem}
	case r.problem != "":
		return Saved{Error: "The result is not confirmed. Look for the file before you try again. " + r.problem}
	case r.exit != 0:
		return Saved{Error: "Nothing was saved. " + r.failure()}
	case json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Action != "policy save" || reply.Name != id.name || reply.File != target:
		return Saved{Error: "The result is not confirmed. Look for the file before you try again. " + incompatible}
	}
	if problem := folder.fetch(c.ctx, filepath.Base(file)); problem != "" {
		return Saved{Error: "Nothing was saved. " + problem}
	}
	// The command names a hostname and not a boot.
	if reason := c.unchanged(id); reason != "" {
		return Saved{Error: "The file " + line(filepath.Base(file)) + " was saved, but Desktop cannot confirm that it is the policy of this machine. " + reason}
	}
	return Saved{File: line(file)}
}
