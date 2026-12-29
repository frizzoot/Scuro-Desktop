package scuro

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Comparison is what a policy would change on one machine. Reading it changes
// nothing. With a token, ApplyPolicy accepts exactly this review.
type Comparison struct {
	Error string `json:"error"`
	// Problems are the reasons why Scuro cannot use an edited policy.
	Problems []displayText `json:"problems"`
	// Token is empty when there is nothing to apply. It is also empty for an
	// older Scuro, which cannot bind an apply to a review.
	Token string `json:"token"`
	// Live: the machine runs. Now is then what changes at once. A stopped
	// machine has only changes for the next start.
	Live bool   `json:"live"`
	Now  []Edit `json:"now"`
	Next []Edit `json:"next"`
	// Unclear: the saved policy differs, but Scuro did not say how.
	Unclear bool `json:"unclear"`
	// OnlyRemoves: Scuro established that the change adds no access.
	OnlyRemoves bool `json:"only_removes"`
	// Rule is the one read-only site that this review adds, or empty.
	Rule displayText `json:"rule"`
	// LiveOnly: Scuro cannot save the change for the next start.
	LiveOnly bool `json:"live_only"`
	// Wide are the rules that this review closes for one site, and that allow
	// other sites too.
	Wide []displayText `json:"wide"`
	// ReplacesSaved: the policy saved for the next start is different, and this
	// change replaces it.
	ReplacesSaved bool `json:"replaces_saved"`

	gen  int
	id   identity
	src  source
	base string // names the reviewed state and policy text for Scuro
}

// Edit is one difference, in the words of Scuro.
type Edit struct {
	Kind string      `json:"kind"` // added, removed or changed
	Text displayText `json:"text"`
}

// unnamed takes the name of a secret, its variable and its header out of a
// change, as policy.go does for the rules. The page needs only where it goes.
func unnamed(text string) string {
	rest, ok := strings.CutPrefix(text, "secret ")
	if !ok {
		return text
	}
	out := "a secret"
	if _, to, ok := strings.Cut(rest, " for "); ok {
		if hosts, _, ok := strings.Cut(to, ", header "); ok {
			out += " for " + hosts
		}
	}
	if strings.HasSuffix(rest, ", real value") {
		out += ", with its real value in the machine"
	} else if strings.HasSuffix(rest, ", sent by the guest agent") {
		out += ", sent by the guest agent"
	}
	return out
}

func edits(rows []string) []Edit {
	out := []Edit{}
	for _, row := range rows {
		sign, text, ok := strings.Cut(row, " ")
		kind := map[string]string{"+": "added", "-": "removed", "~": "changed"}[sign]
		if !ok || kind == "" {
			kind, text = "changed", row
		}
		out = append(out, Edit{kind, displayText(line(unnamed(text)))})
	}
	return out
}

// source is a policy for Scuro: a file on the host, or a text that Desktop
// holds, such as an edit. With read, it is one read-only rule for that HOST:PORT
// in place of a policy.
type source struct {
	path string
	text []byte
	read string
}

// args are the arguments of an apply. A rule is only for the boot on screen.
func (src source) args(id identity, path string, options ...string) []string {
	args := append([]string{"policy", "apply"}, options...)
	if src.read != "" {
		return append(args, "-instance", id.boot, "-allow-read", src.read, "@"+id.name)
	}
	return append(args, "@"+id.name, path)
}

// share gives Scuro a path for the policy. A text goes to a private
// file, because Scuro cannot open a pipe through wsl.exe. Call remove when the
// command that reads it has exited.
func (c scope) share(src source) (path string, remove func(), problem string) {
	if src.text == nil {
		return src.path, func() {}, ""
	}
	const failed = "Desktop could not hand the policy to Scuro. "
	dir := c.s.temp
	if dir == "" || os.MkdirAll(dir, 0o700) != nil || !ownFolder(dir) {
		return "", nil, failed + "Check that your account can write to its cache folder."
	}
	sweep(dir)
	f, err := os.CreateTemp(dir, "policy-*.json")
	if err != nil {
		return "", nil, failed + "Check that your account can write to its cache folder."
	}
	remove = func() { os.Remove(f.Name()) }
	_, err = f.Write(src.text)
	if closed := f.Close(); err != nil || closed != nil {
		remove()
		return "", nil, failed + "Check the free disk space."
	}
	path, ok := c.hostPath(f.Name())
	if !ok {
		remove()
		return "", nil, failed + "Its path cannot be used on this host."
	}
	return path, remove, ""
}

// ownFolder reports a folder that only this account can use. It is not a link
// to another place.
func ownFolder(dir string) bool {
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir() && (onWindows || info.Mode().Perm()&0o077 == 0 || os.Chmod(dir, 0o700) == nil)
}

// sweep deletes the files that a closed window left behind. No command runs
// this long.
func sweep(dir string) {
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return
	}
	old, _ := os.ReadDir(dir)
	for _, f := range old {
		info, err := f.Info()
		if ours, _ := filepath.Match("policy-*.json", f.Name()); ours && err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > 2*writeLimit {
			os.Remove(filepath.Join(dir, f.Name()))
		}
	}
	sweepSpecs(dir)
}

// reviewBase is the form of the base that Scuro reports.
var reviewBase = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ComparePolicy previews a policy file on the machine behind ref.
func (s *Session) ComparePolicy(file, ref string) Comparison {
	c, id, path, problem := s.pair(file, ref)
	if problem != nil {
		return Comparison{Error: problem.Message}
	}
	return s.keepReview(c, c.compare(id, source{path: path}))
}

// keepReview makes r the one review that ApplyPolicy accepts.
func (s *Session) keepReview(c scope, r Comparison) Comparison {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return Comparison{Error: "Another host was selected."}
	}
	s.review = nil
	if r.Error == "" && reviewBase.MatchString(r.base) && (len(r.Now) != 0 || len(r.Next) != 0 || r.Unclear) {
		r.gen, r.Token = c.gen, digest(r.id.ref, r.base)
		s.review = &r
	}
	return r
}

func (c scope) compare(id identity, src source) Comparison {
	path, remove, problem := c.share(src)
	if problem != "" {
		return Comparison{Error: problem}
	}
	defer remove()
	if src.text != nil {
		found, failure := c.check(path)
		if failure != "" {
			return Comparison{Error: failure}
		}
		if len(found) != 0 {
			return Comparison{Error: "Scuro cannot use these settings.", Problems: found}
		}
	}
	r := c.read(src.args(id, path, "-dry-run", "-json")...)
	// The reply names a hostname. Check that it is still the same machine.
	if problem := c.unchanged(id); problem != "" {
		return Comparison{Error: problem}
	}
	var reply struct {
		Schema       int      `json:"schema_version"`
		Name         string   `json:"name"`
		DryRun       bool     `json:"dry_run"`
		Live         *bool    `json:"live"`
		Changes      []string `json:"changes"`
		Saved        []string `json:"saved_changes"`
		Differs      bool     `json:"saved_differs"`
		Base         string   `json:"base"`
		Removes      bool     `json:"only_removes"`
		SavedRemoves bool     `json:"saved_only_removes"`
		LiveOnly     bool     `json:"live_only"`
	}
	if r.problem != "" || r.exit != 0 {
		return Comparison{Error: r.failure()}
	}
	if json.Unmarshal(r.stdout, &reply) != nil || reply.Schema != 1 || reply.Name != id.name || !reply.DryRun || reply.Live == nil || reply.Changes == nil {
		return Comparison{Error: incompatible}
	}
	out := Comparison{Live: *reply.Live, Now: []Edit{}, Next: edits(reply.Changes), OnlyRemoves: reply.Removes, Rule: displayText(line(src.read)), LiveOnly: reply.LiveOnly, id: id, src: src, base: reply.Base}
	if out.Live {
		out.Now, out.Next = edits(reply.Changes), edits(reply.Saved)
		// A rule leaves the other differences of the saved policy as they are.
		out.Unclear = src.read == "" && reply.Differs && len(reply.Saved) == 0
		if len(out.Now) == 0 {
			out.OnlyRemoves = reply.SavedRemoves
		}
	}
	return out
}

// ApplyPolicy applies the reviewed policy. It compares again first. Scuro
// refuses the request if the machine, its policy or the policy text is not the
// reviewed one. -y answers the question that the review on screen replaces.
func (s *Session) ApplyPolicy(token string) Outcome {
	s.mu.Lock()
	if s.review == nil || s.review.Token != token || s.review.gen != s.gen || s.target == nil {
		s.mu.Unlock()
		return refuse(&Problem{kindRetry, "This review is no longer current. Review the changes again."})
	}
	reviewed := *s.review
	c := scope{s, s.gen, s.ctx, *s.target, s.features}
	s.mu.Unlock()
	id := reviewed.id
	if busy := c.begin(id.label); busy != nil {
		return refuse(busy)
	}
	again := c.compare(id, reviewed.src)
	if again.Error != "" {
		s.end()
		return Outcome{Status: rejected, Message: "Nothing was applied. " + again.Error, Name: id.name}
	}
	if again.base != reviewed.base {
		s.end()
		if reviewed.src.text != nil {
			// The edit started from a policy that is not in use any more.
			return Outcome{Status: rejected, Message: "Nothing was applied. The policy of " + id.label + " changed since you opened this edit. Edit it again.", Name: id.name}
		}
		again = s.keepReview(c, again)
		if again.Error != "" {
			return refuse(&Problem{kindRetry, again.Error})
		}
		what := "The machine, its policy or the file"
		if reviewed.src.read != "" {
			what = "The machine or its policy"
		}
		return Outcome{Status: changed, Message: what + " changed since the review. Review the changes again.", Name: id.name, Comparison: &again}
	}
	path, remove, problem := c.share(reviewed.src)
	if problem != "" {
		s.end()
		return Outcome{Status: rejected, Message: problem, Name: id.name}
	}
	s.mu.Lock()
	if s.review != nil && s.review.Token == token {
		s.review = nil // one review, one request
	}
	s.mu.Unlock()
	return c.applied(reviewed, c.writeThen(remove, reviewed.src.args(id, path, "-y", "-json", "-base", reviewed.base)...))
}

// applied interprets the reply. Without a clear one, it compares again.
func (c scope) applied(reviewed Comparison, r result) Outcome {
	id := reviewed.id
	if r.unstarted {
		return Outcome{Status: rejected, Message: r.problem, Name: id.name}
	}
	var reply struct {
		Schema     int      `json:"schema_version"`
		Name       string   `json:"name"`
		DryRun     *bool    `json:"dry_run"`
		Live       *bool    `json:"live"`
		Changes    []string `json:"changes"`
		Closed     int      `json:"closed"`
		SaveFailed bool     `json:"save_failed"`
	}
	if r.problem == "" && json.Unmarshal(r.stdout, &reply) == nil && reply.Schema == 1 && reply.Name == id.name &&
		reply.DryRun != nil && !*reply.DryRun && reply.Live != nil && *reply.Live == reviewed.Live {
		closed := ""
		if reply.Closed == 1 {
			closed = " One open connection was closed."
		} else if reply.Closed > 1 {
			closed = fmt.Sprintf(" %d open connections were closed.", reply.Closed)
		}
		switch {
		case r.exit == 1 && *reply.Live && reply.SaveFailed && reviewed.src.read != "":
			return Outcome{Status: partial, Message: "The new rule of " + id.label + " is in force, but Scuro could not save it for the next start." +
				" The saved policy did not change. Check the host, then refresh the network activity and review the rule again.", Name: id.name}
		case r.exit == 0 && reviewed.LiveOnly:
			return Outcome{Status: done, Message: "The new rule of " + id.label + " is in force until the machine stops. Scuro cannot save it for the next start.", Name: id.name}
		case r.exit == 1 && *reply.Live && reply.SaveFailed:
			return Outcome{Status: partial, Message: "The new network rules of " + id.label + " are in force, but Scuro could not save them." + closed +
				" A restart brings back the policy that was saved before. Check the host, then apply the policy again.", Name: id.name}
		case r.exit != 0 || reply.SaveFailed:
		case !*reply.Live:
			return Outcome{Status: done, Message: "The policy of " + id.label + " is saved. It takes effect at the next start.", Name: id.name}
		case len(reply.Changes) == 0 && reviewed.src.read != "":
			return Outcome{Status: done, Message: "The rule is saved for the next start of " + id.label + ".", Name: id.name}
		case len(reply.Changes) == 0:
			return Outcome{Status: done, Message: "The rules in force are saved for the next start of " + id.label + ".", Name: id.name}
		default:
			return Outcome{Status: done, Message: "The new network rules of " + id.label + " are in force and saved." + closed, Name: id.name}
		}
	}
	reason := " " + r.failure()
	now := c.compare(id, reviewed.src)
	switch {
	case now.Error != "":
		return Outcome{Status: unknown, Message: "The result is not confirmed. Refresh and check the rules of " + id.label + " before you try again." + reason, Name: id.name}
	case r.problem == "" && r.exit != 0 && now.base == reviewed.base:
		return Outcome{Status: rejected, Message: "Nothing was applied." + reason, Name: id.name}
	case len(now.Now) == 0 && len(now.Next) == 0 && !now.Unclear:
		return Outcome{Status: unknown, Message: id.label + " has this policy now, but Scuro did not confirm the request." + reason, Name: id.name}
	}
	return Outcome{Status: unknown, Message: "The result is not confirmed. Review the rules of " + id.label + " before you try again." + reason, Name: id.name}
}
