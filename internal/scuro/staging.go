package scuro

import (
	"os"
	"path/filepath"
	"time"
)

// staged is a kind of text that a command reads from a file. Scuro cannot open
// a pipe through wsl.exe.
type staged string

const (
	stagedPolicy staged = "policy"
	stagedSpec   staged = "spec"
)

func (w staged) label() string {
	if w == stagedSpec {
		return "spec file"
	}
	return string(w)
}

// stage writes the text to a private file on this computer. at translates its
// path for the host.
func (s *Session) stage(what staged, text []byte, at func(file string) (string, bool)) (path string, remove func(), problem string) {
	failed := "Desktop could not hand the " + what.label() + " to Scuro. "
	dir := s.temp
	if dir == "" || os.MkdirAll(dir, 0o700) != nil || !ownFolder(dir) {
		return "", nil, failed + "Check that your account can write to its cache folder."
	}
	s.sweepTemp(dir)
	f, err := os.CreateTemp(dir, string(what)+"-*.json")
	if err != nil {
		return "", nil, failed + "Check that your account can write to its cache folder."
	}
	remove = func() { os.Remove(f.Name()) }
	_, err = f.Write(text)
	if closed := f.Close(); err != nil || closed != nil {
		remove()
		return "", nil, failed + "Check the free disk space."
	}
	path, ok := at(f.Name())
	if !ok {
		remove()
		return "", nil, failed + "Its path cannot be used on this host."
	}
	return path, remove, ""
}

// sweepInterval is the shortest time between two looks for old files. A terminal
// can read the spec file of a build as long as specTTL after the launch.
const (
	sweepInterval = 15 * time.Minute
	specTTL       = 2 * time.Hour
)

func (s *Session) sweepTemp(dir string) {
	now := time.Now()
	s.mu.Lock()
	due := s.lastSweep.IsZero() || now.Sub(s.lastSweep) >= sweepInterval
	if due {
		s.lastSweep = now
	}
	s.mu.Unlock()
	if due {
		sweep(dir)
	}
}

// ownFolder reports a folder that only this account can use. It is not a link
// to another place.
func ownFolder(dir string) bool {
	info, err := os.Lstat(dir)
	return err == nil && info.IsDir() && (onWindows || info.Mode().Perm()&0o077 == 0 || os.Chmod(dir, 0o700) == nil)
}

// sweep deletes the temporary policy and spec files that a closed window left
// behind in one directory scan. No command runs this long.
func sweep(dir string) {
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return
	}
	old, _ := os.ReadDir(dir)
	for _, f := range old {
		name := f.Name()
		isPolicy, _ := filepath.Match("policy-*.json", name)
		isSpec, _ := filepath.Match("spec-*.json", name)
		if !isPolicy && !isSpec {
			continue
		}
		info, err := f.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		ttl := 2 * writeLimit
		if isSpec {
			ttl = specTTL
		}
		if time.Since(info.ModTime()) > ttl {
			os.Remove(filepath.Join(dir, name))
		}
	}
}
