package scuro

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	copyLimit = 24 * time.Hour
	// maxFiles is what Scuro accepts in one copy.
	maxFiles = 1 << 20
	// maxNames keeps the command within the limit of Windows.
	maxNames = 24 << 10
)

// Pick is what the user picked in a system dialog: the files or the
// folder to send, or the folder on this PC that receives a copy. The page
// gets names and a reference. The paths that a copy uses stay in Go.
type Pick struct {
	Error     string   `json:"error"`
	Cancelled bool     `json:"cancelled"` // nothing was picked
	Ref       string   `json:"ref"`
	Names     []string `json:"names"`  // the first ones
	More      int      `json:"more"`   // how many names are left out
	Folder    bool     `json:"folder"` // one folder with all that is in it
	Files     int      `json:"files"`
	Bytes     int64    `json:"bytes"`
	// Online is how many files Windows has to download before it can read them.
	Online int    `json:"online"`
	Path   string `json:"path"` // of the folder that holds the names

	paths []string
}

// PickSources measures the files or the folder that the user picked to send.
func (s *Session) PickSources(paths []string) Pick {
	if len(paths) == 0 {
		return Pick{Cancelled: true}
	}
	sel := s.measure(s.root, paths)
	if sel.Error == "" {
		s.mu.Lock()
		s.sources = sel
		s.mu.Unlock()
	}
	return sel
}

// PickPlace keeps the folder on this PC that receives a copy.
func (s *Session) PickPlace(folder string) Pick {
	if folder == "" {
		return Pick{Cancelled: true}
	}
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return Pick{Error: "Desktop cannot open this folder. Choose another one."}
	}
	sel := Pick{Ref: digest("place", folder), Folder: true, Path: line(folder), Names: []string{line(filepath.Base(folder))}, paths: []string{folder}}
	s.mu.Lock()
	s.place = sel
	s.mu.Unlock()
	return sel
}

// measure counts what a copy would send. Scuro copies only files and folders,
// so a link is refused here, before anything is sent.
func (s *Session) measure(ctx context.Context, paths []string) Pick {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	seen := sha256.New() // the name, size and time of each entry
	sel := Pick{Names: []string{}, Path: line(filepath.Dir(paths[0])), paths: paths}
	entries := 0
	for _, picked := range paths {
		name := line(filepath.Base(picked))
		if filepath.Dir(picked) == picked {
			return Pick{Error: "Choose a folder, not a complete drive."}
		}
		if len(sel.Names) < 5 {
			sel.Names = append(sel.Names, name)
		} else {
			sel.More++
		}
		var problem string
		err := filepath.WalkDir(picked, func(at string, entry fs.DirEntry, err error) error {
			shown := name
			if rel, bad := filepath.Rel(filepath.Dir(picked), at); bad == nil {
				shown = line(rel)
			}
			var info fs.FileInfo
			if err == nil {
				info, err = entry.Info()
			}
			entries++
			switch {
			case ctx.Err() != nil || entries > maxFiles:
				problem = name + " holds too many files for one copy. Choose a smaller folder."
			case err != nil:
				problem = "Desktop cannot read " + shown + "."
			case !plain(at, info.Mode()):
				problem = shown + " is a link or a special file. Scuro copies only files and folders."
			case entry.IsDir():
				fmt.Fprintf(seen, "%q\n", at)
				sel.Folder = true
				return nil
			default:
				sel.Files++
				sel.Bytes += info.Size()
				fmt.Fprintf(seen, "%q %d %d\n", at, info.Size(), info.ModTime().UnixNano())
				if onlineOnly(info) {
					sel.Online++
				}
				return nil
			}
			return fs.SkipAll
		})
		if problem == "" && err != nil {
			problem = "Desktop cannot read " + name + "."
		}
		if problem != "" {
			return Pick{Error: problem}
		}
	}
	if sel.Files == 0 {
		return Pick{Error: "This folder holds no files."}
	}
	sel.Ref = digest("sources", paths, seen.Sum(nil))
	return sel
}

// The ways that Scuro can copy.
const (
	overSSH  = "ssh"   // with the account that SSH uses
	overHost = "agent" // as host commands, with the account of the workload
)

// copyWay prefers SSH, because the files then belong to the user's account in
// the machine and not to root. It is empty when the policy allows neither. An
// image without an SSH server leaves only the host commands.
func (c scope) copyWay(id identity, hostCommands bool) string {
	switch {
	case !slices.Contains(id.actions, CopyFiles):
		return ""
	case c.image(id.image).SSH == noSSH:
		if hostCommands {
			return overHost
		}
		return ""
	case slices.Contains(id.ports, 22) || slices.Contains(id.ports, 2222):
		return overSSH
	case hostCommands:
		return overHost
	case loginPort(id.ports):
		return overSSH
	}
	return ""
}

// CopyRequest is one copy between this PC and a machine.
type CopyRequest struct {
	Ref  string `json:"ref"`
	From bool   `json:"from"` // from the machine to this PC
	// Path is the directory in the machine that receives the files, or what to
	// copy from the machine.
	Path string `json:"path"`
	// Pick is the reference of what the user picked on this PC.
	Pick string `json:"pick"`
}

// remotePath reads a path in the machine as the user typed it. Over SSH, a
// path can start in the home directory of the account.
func remotePath(text, way string, from bool) (remote, problem string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", "Enter a path in the machine."
	}
	// scp gives these characters a meaning of their own.
	if text != line(text) || strings.ContainsAny(text, "\"\\*?[]{}$`") {
		return "", "Enter a path without quotation marks, backslashes or any of these characters: * ? [ ] { } $ `"
	}
	// An older scp gives the path to the shell of the account.
	if way == overSSH && strings.ContainsAny(text, ";|&<>") {
		return "", "Enter a path without any of these characters: ; | & < >"
	}
	switch {
	case way == overSSH && (text == "~" || strings.HasPrefix(text, "~/")):
		text = "." + text[1:]
	case strings.HasPrefix(text, "~"), way != overSSH && !strings.HasPrefix(text, "/"):
		return "", "Enter a path that starts with a slash."
	}
	text = path.Clean(text)
	if from && slices.Contains([]string{"/", ".", ".."}, path.Base(text)) {
		return "", "Enter the path of one file or directory in the machine."
	}
	switch {
	case text == ".":
		text = "./"
	case !strings.HasPrefix(text, "/"):
		text = "./" + text
	}
	if !from && !strings.HasSuffix(text, "/") {
		text += "/" // the files always go into a directory
	}
	return text, ""
}

// shownPath is a path of remotePath in the words of the user.
func shownPath(remote string) string {
	if rest, ok := strings.CutPrefix(remote, "./"); ok {
		remote = "~/" + rest
	}
	return line(remote)
}

// hostPaths translates the picked files. One dialog returns files of one
// folder, so Windows needs one translation for all of them.
func (c scope) hostPaths(paths []string) ([]string, string) {
	missing := "Scuro cannot reach these files from " + c.target.Distribution + ". Copy them to a folder on this PC and choose them again."
	if !c.s.wsl {
		missing = "Desktop cannot pass this file name to Scuro. Rename the file without quotation marks, backslashes or control characters."
	}
	folders := map[string]string{}
	out := make([]string, len(paths))
	size := 0
	for i, p := range paths {
		dir, name := filepath.Split(p)
		if _, known := folders[dir]; !known {
			at, ok := c.hostPath(dir)
			if !ok {
				return nil, missing
			}
			folders[dir] = at
		}
		out[i] = path.Join(folders[dir], name)
		if !usablePath(out[i]) {
			return nil, missing
		}
		size += len(out[i]) + 3
	}
	if size > maxNames {
		return nil, "These are too many files for one copy. Put them in a folder and choose the folder."
	}
	return out, ""
}

// newFolder makes the folder for one copy from a machine, so a file on this
// PC is never replaced.
func newFolder(parent, name string) (string, error) {
	name += time.Now().Format(" 2006-01-02 15.04")
	for i := 1; ; i++ {
		at := filepath.Join(parent, name)
		if i > 1 {
			at += fmt.Sprintf(" (%d)", i)
		}
		if err := os.Mkdir(at, 0o700); !errors.Is(err, fs.ErrExist) || i == 100 {
			return at, err
		}
	}
}

// Copy runs one copy and returns its result. It has its own place next to the
// changes, so other machines can start and stop while it runs.
func (s *Session) Copy(q CopyRequest) Outcome {
	c, id, problem := s.lookup(q.Ref)
	if problem != nil {
		return refuse(problem)
	}
	s.mu.Lock()
	picked := s.sources
	if q.From {
		picked = s.place
	}
	s.mu.Unlock()
	if picked.Ref == "" || picked.Ref != q.Pick {
		return Outcome{Status: rejected, Message: "This selection is no longer current. Choose it again."}
	}
	stop, problem := c.beginCopy(id.label)
	if problem != nil {
		return refuse(problem)
	}
	defer s.endCopy()
	c.ctx = stop // a cancelled copy also ends the reads before it

	nothing := func(reason string) Outcome {
		if stop.Err() != nil {
			return Outcome{Status: cancelled, Message: "The copy was cancelled. Nothing was copied.", Name: id.name}
		}
		return Outcome{Status: rejected, Message: "Nothing was copied. " + reason, Name: id.name}
	}
	now, reason := c.again(id)
	if reason != "" {
		return nothing(reason)
	}
	way := c.copyWay(*now, false)
	if way != overSSH || !slices.Contains(now.ports, 22) && !slices.Contains(now.ports, 2222) {
		d, failure := details(c.read("info", "-json", "@"+id.name), id.name)
		if failure != "" {
			return nothing(failure)
		}
		way = c.copyWay(*now, d.HostExec)
	}
	if way == "" {
		return nothing("The policy of " + id.label + " allows no copies.")
	}
	remote, reason := remotePath(q.Path, way, q.From)
	if reason != "" {
		return nothing(reason)
	}
	args := []string{"cp", "-json", "-stdin-cancel", "-transport", way, "-instance", id.boot}
	address := id.name + ":" + remote
	if q.From {
		return c.receive(stop, id, picked, append(args, "-r", address), shownPath(remote), nothing)
	}

	again := s.measure(stop, picked.paths)
	switch {
	case again.Error != "":
		return nothing(again.Error)
	case again.Ref != picked.Ref:
		s.mu.Lock()
		s.sources = again
		s.mu.Unlock()
		return Outcome{Status: changed, Message: "The files changed since you chose them, so nothing was copied. Check them and copy again.", Name: id.name, Pick: &again}
	}
	sources, reason := c.hostPaths(picked.paths)
	if reason != "" || stop.Err() != nil {
		return nothing(reason)
	}
	if picked.Folder {
		args = append(args, "-r")
	}
	r := s.held(stop, copyLimit, c.target.scuro(append(append(args, sources...), address)...))
	files := fmt.Sprintf("%d files were", picked.Files)
	if picked.Files == 1 {
		files = "1 file was"
	}
	out := copied(stop, id, r, files+" copied to "+shownPath(remote)+" in "+id.label+".")
	if out.Status == unknown {
		out.Message += " Check " + shownPath(remote) + " in " + id.label + " before you copy again."
	}
	return out
}

// receive copies from the machine into a new folder on this PC.
func (c scope) receive(stop context.Context, id identity, place Pick, args []string, what string, nothing func(string) Outcome) Outcome {
	folder, err := newFolder(place.paths[0], id.name)
	if err != nil {
		return nothing("Desktop could not make a folder in " + place.Path + ".")
	}
	dest, ok := c.hostPath(folder)
	if !ok || stop.Err() != nil {
		os.Remove(folder)
		return nothing("Scuro cannot reach this folder. Choose another one.")
	}
	r := c.s.held(stop, copyLimit, c.target.scuro(append(args, dest+"/")...))
	out := copied(stop, id, r, what+" was copied from "+id.label+" to "+line(folder)+".")
	// This removes only a folder that is still empty.
	if out.Status != done && os.Remove(folder) == nil {
		return out
	}
	if out.Status != done {
		out.Message += " What arrived is in " + line(folder) + "."
	}
	c.s.mu.Lock()
	c.s.received = folder
	c.s.mu.Unlock()
	out.Received = true
	return out
}

// copied interprets the end of a copy.
func copied(stop context.Context, id identity, r result, confirmed string) Outcome {
	out := Outcome{Name: id.name}
	var reply struct {
		Schema int    `json:"schema_version"`
		Action string `json:"action"`
		Name   string `json:"name"`
	}
	switch {
	case r.unstarted:
		out.Status, out.Message = rejected, r.problem
	case r.problem == "" && r.exit == 0 && json.Unmarshal(r.stdout, &reply) == nil && reply.Schema == 1 && reply.Action == "cp" && reply.Name == id.name:
		out.Status, out.Message = done, confirmed
	case r.problem == "" && r.exit == 2:
		out.Status, out.Message = rejected, "Nothing was copied. This version of Scuro cannot copy files for Desktop. Update Scuro on this host."
	case r.problem == "" && r.exit != 0 && stop.Err() != nil:
		out.Status, out.Message = cancelled, strings.TrimSuffix(r.failure(), ".")+"."
	case r.problem == "" && r.exit != 0:
		out.Status, out.Message = failed, strings.TrimSuffix(r.failure(), ".")+"."
	case stop.Err() != nil:
		out.Status, out.Message = unknown, "The copy was cancelled, but Scuro did not confirm its end."
	default:
		out.Status, out.Message = unknown, "Scuro did not confirm the end of the copy."
	}
	return out
}

// CancelCopy asks the copy that runs to stop. Its result still arrives.
func (s *Session) CancelCopy() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopCopy != nil {
		s.stopCopy()
	}
}

// OpenReceived shows the folder of the last copy from a machine.
func (s *Session) OpenReceived() string {
	s.mu.Lock()
	folder := s.received
	s.mu.Unlock()
	if folder == "" || s.show(folder) != nil {
		return "The folder did not open."
	}
	return ""
}

func (c scope) beginCopy(label string) (context.Context, *Problem) {
	s := c.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return nil, anotherHost()
	}
	if s.copying != "" {
		return nil, s.copyRuns()
	}
	ctx, cancel := context.WithCancel(s.root)
	s.copying, s.stopCopy = label, cancel
	return ctx, nil
}

func (s *Session) endCopy() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopCopy()
	s.copying, s.stopCopy = "", nil
}

func (s *Session) copyRuns() *Problem {
	return &Problem{kindRetry, "Wait for the copy with " + s.copying + " to finish, or cancel it."}
}
