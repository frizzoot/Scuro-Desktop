// Package preferences keeps the WSL distribution that the user selected, and
// the place of the window. The files hold no VM data and no credentials.
package preferences

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	version = 1
	most    = 16 << 10 // the size of a file
)

var errNowhere = errors.New("no configuration directory")

// Host is the selected installation, and the account that was verified then.
type Host struct {
	Distribution string `json:"distribution"`
	User         string `json:"user"`
	UID          int    `json:"uid"`
}

// File is the path of the file with the host.
type File string

// Default is the file in the configuration directory of the current user.
func Default() (File, error) {
	path, err := inConfig("host.json")
	return File(path), err
}

func inConfig(name string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "scuro-desktop", name), nil
}

// Load reads the selection. It returns nil without an error when there is
// none. The caller must verify the result against the host.
func (f File) Load() (*Host, error) {
	var doc struct {
		Version int `json:"version"`
		Host
		UID *int `json:"uid"` // without one, the account would be root
	}
	if found, err := read(string(f), &doc); err != nil || !found {
		return nil, err
	}
	if doc.Version != version || doc.Distribution == "" || doc.User == "" || doc.UID == nil || *doc.UID < 0 {
		return nil, errors.New("unsupported host selection")
	}
	doc.Host.UID = *doc.UID
	return &doc.Host, nil
}

// Save replaces the file in one step.
func (f File) Save(h Host) error {
	return write(string(f), struct {
		Version int `json:"version"`
		Host
	}{version, h})
}

// Clear forgets the selection.
func (f File) Clear() error {
	if err := os.Remove(string(f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// read fills doc from a small JSON file. It reports false without an error
// when there is no file.
func read(path string, doc any) (found bool, err error) {
	if path == "" {
		return false, errNowhere
	}
	// Do not wait for a pipe or a device.
	info, err := os.Stat(path)
	if err == nil && (!info.Mode().IsRegular() || info.Size() > most) {
		return false, errors.New("not a small file")
	}
	var r *os.File
	if err == nil {
		r, err = os.Open(path)
	}
	if errors.Is(err, fs.ErrNotExist) { // also when it was removed just now
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, most))
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(b, doc)
}

// write replaces the file in one step.
func write(path string, doc any) error {
	if path == "" {
		return errNowhere
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".new-") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(append(b, '\n'))
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
