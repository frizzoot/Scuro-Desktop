package scuro

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
)

// Document is one policy file on the selected host, as Scuro reads it.
type Document struct {
	Error     string `json:"error"`     // the file has no result: the reason
	Cancelled bool   `json:"cancelled"` // no file was picked
	// Ref names the file for a comparison. It is empty without a valid file.
	Ref      string        `json:"ref"`
	File     displayText   `json:"file"`
	Valid    bool          `json:"valid"`
	Problems []displayText `json:"problems"`
	Name     displayText   `json:"name"` // the hostname in the policy
	Rules

	text []byte
}

// usablePath accepts an absolute Linux path that reaches Scuro unchanged as
// one argument, also through wsl.exe.
func usablePath(path string) bool {
	return strings.HasPrefix(path, "/") && validOperand(path) && !strings.Contains(path, `\`)
}

// ReviewPolicy reads a file from the policy list.
func (s *Session) ReviewPolicy(ref string) Document {
	c, path, problem := s.file(ref)
	if problem != nil {
		return Document{Error: problem.Message}
	}
	return c.document(ref, path)
}

// CheckFile reads a file that the user picked in the system dialog. The path
// comes from that dialog, never from the page. Scuro opens the file itself,
// so on Windows the selected distribution must be able to reach it.
func (s *Session) CheckFile(path string) Document {
	c, problem := s.scope()
	if problem != nil {
		return Document{Error: problem.Message}
	}
	path, ok := c.hostPath(path)
	if !ok && s.wsl {
		return Document{Error: "Desktop could not find this file from " + c.target.Distribution + ". Copy it to a folder that the distribution can read, then check it again."}
	}
	if !ok {
		return Document{Error: "Desktop cannot pass this file name to Scuro. Rename the file without quotation marks, backslashes or control characters."}
	}
	d := c.document(fileRef(path), path)
	if d.Ref != "" {
		s.mu.Lock()
		if s.gen == c.gen {
			s.picked = path
		}
		s.mu.Unlock()
	}
	return d
}

// hostPath is the path that Scuro uses for a local file. On Windows, the
// distribution translates it.
func (c scope) hostPath(path string) (string, bool) {
	if c.s.wsl {
		if !validOperand(path) {
			return "", false
		}
		// wslpath accepts both separators. A backslash can change on the way.
		r := c.s.exec(c.ctx, probeLimit, c.target.wsl("wslpath", "-a", "-u", strings.ReplaceAll(path, `\`, "/")))
		if r.problem != "" || r.exit != 0 {
			return "", false
		}
		// Only the last line end is not part of the name.
		path = strings.TrimSuffix(decodeText(r.stdout), "\n")
	}
	return path, usablePath(path)
}

func fileRef(path string) string { return digest("policy", path) }

// file finds the path behind a reference: a file of the latest report, or
// the last one that the user picked.
func (s *Session) file(ref string) (scope, string, *Problem) {
	c, problem := s.scope()
	if problem != nil {
		return c, "", problem
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.files[ref]
	if path == "" && s.picked != "" && ref == fileRef(s.picked) {
		path = s.picked
	}
	if path == "" || s.gen != c.gen {
		return c, "", &Problem{kindGone, "This policy file is no longer in the list. Refresh and select it again."}
	}
	return c, path, nil
}

// check validates a file. A valid one has no problems. The error says why
// there is no result.
func (c scope) check(path string) (found []displayText, failure string) {
	r := c.read("policy", "check", "-json", path)
	var checked struct {
		Schema int `json:"schema_version"`
		Files  []struct {
			File  string `json:"file"`
			Valid bool   `json:"valid"`
			Error string `json:"error"`
		} `json:"files"`
	}
	// An invalid file exits 1 with a complete reply.
	if r.problem != "" || (r.exit != 0 && r.exit != 1) || len(r.stdout) == 0 {
		return nil, r.failure()
	}
	if json.Unmarshal(r.stdout, &checked) != nil || checked.Schema != 1 || len(checked.Files) != 1 || checked.Files[0].Valid != (r.exit == 0) {
		return nil, incompatible
	}
	file := checked.Files[0]
	if file.File != path {
		return nil, "Scuro read a different file from the one you selected. Rename the file, then check it again."
	}
	if file.Valid {
		return []displayText{}, ""
	}
	if found = problems(file.Error, path); len(found) == 0 {
		found = []displayText{"Scuro did not give a reason."}
	}
	return found, ""
}

func (c scope) document(ref, path string) Document {
	var (
		wg      sync.WaitGroup
		found   []displayText
		failure string
		d       Document
	)
	wg.Go(func() { found, failure = c.check(path) })
	wg.Go(func() { d = c.shown(path) })
	wg.Wait()
	if failure != "" {
		return Document{Error: failure}
	}
	if len(found) != 0 {
		d = Document{}
	}
	if d.Error == "" {
		d.File, d.Problems = displayText(line(path)), found
	}
	if d.Valid {
		d.Ref = ref
	}
	return d
}

// shown reads a policy that Scuro accepts: a file, or the name of a policy.
func (c scope) shown(policy string) Document {
	r := c.read("policy", "show", "-json", policy)
	var shown struct {
		Schema int             `json:"schema_version"`
		Policy json.RawMessage `json:"policy"`
	}
	if r.problem != "" || r.exit != 0 {
		return Document{Error: r.failure()}
	}
	if json.Unmarshal(r.stdout, &shown) != nil || shown.Schema != 1 {
		return Document{Error: incompatible}
	}
	rules, name, ok := readPolicy(shown.Policy)
	if !ok {
		return Document{Error: incompatible}
	}
	return Document{Valid: true, Problems: []displayText{}, Name: displayText(line(name)), Rules: rules, text: shown.Policy}
}

// problems splits the text of the validator: a heading, then one problem in
// each line. The file name is already on screen.
func problems(text, path string) []displayText {
	out := []displayText{}
	rows := strings.Split(strings.TrimSpace(text), "\n")
	if len(rows) > 1 && strings.HasSuffix(rows[0], ":") {
		rows = rows[1:]
	}
	for _, row := range rows {
		row = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(row), path+": "), "policy: ")
		if row = strings.TrimSpace(line(row)); row != "" {
			out = append(out, displayText(row))
		}
	}
	return out
}

// OpenApply starts scuro policy apply in a terminal. Scuro compares again
// there. It asks before a change that can add access, and applies one that
// only removes access without a question.
func (s *Session) OpenApply(file, ref string) Launch {
	c, id, path, problem := s.pair(file, ref)
	if problem != nil {
		return Launch{Error: problem.Message}
	}
	if problem := c.unchanged(id); problem != "" {
		return Launch{Error: problem}
	}
	return c.launch("policy", "apply", "@"+id.name, path)
}

// pair resolves a file and a machine on the same host.
func (s *Session) pair(file, ref string) (scope, identity, string, *Problem) {
	c, path, problem := s.file(file)
	if problem != nil {
		return c, identity{}, "", problem
	}
	m, id, problem := s.lookup(ref)
	if problem == nil && m.gen != c.gen {
		problem = &Problem{kindGone, "Another host was selected."}
	}
	return m, id, path, problem
}

// unchanged reads the list again and says why id is not the reviewed
// machine any more, or "".
func (c scope) unchanged(id identity) string {
	_, reason := c.again(id)
	return reason
}

// again is unchanged with the machine as it is now.
func (c scope) again(id identity) (*identity, string) {
	now, _, unread := c.find(id.name)
	switch {
	case !c.current():
		return nil, "Another host was selected."
	case unread != "":
		return nil, unread
	case now == nil:
		return nil, id.label + " is no longer listed on this host."
	case now.ref != id.ref:
		return nil, id.label + " restarted or was replaced. Review it again."
	}
	return now, ""
}

// shellWord quotes an argument in a command that the user can paste.
func shellWord(s string) string {
	if s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@%+=:,./_-", r)
	}) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func shellWords(args []string) string {
	words := slices.Clone(args)
	for i := range words {
		words[i] = shellWord(words[i])
	}
	return strings.Join(words, " ")
}
