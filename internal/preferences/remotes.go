package preferences

import "errors"

// Remote is a Linux host that the user added, with the account there. HostKey is
// public. Identity is the path of a private key file on this computer, or "" for
// the default files. Desktop never reads that file.
type Remote struct {
	Name     string `json:"name"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	UID      int    `json:"uid"`
	HostKey  string `json:"host_key"`
	Identity string `json:"identity,omitempty"`
}

// RemotesFile is the path of the file with the remote hosts.
type RemotesFile string

// DefaultRemotes is the file in the configuration directory of the current user.
func DefaultRemotes() (RemotesFile, error) {
	path, err := inConfig("hosts.json")
	return RemotesFile(path), err
}

// SSHFolder is the folder for the files that the SSH client reads.
func SSHFolder() (string, error) { return inConfig("ssh") }

// Load reads the list. It is empty without an error when there is no file. The
// caller must check each entry before it uses it.
func (f RemotesFile) Load() ([]Remote, error) {
	var doc struct {
		Version int      `json:"version"`
		Hosts   []Remote `json:"hosts"`
	}
	if found, err := read(string(f), &doc); err != nil || !found {
		return nil, err
	}
	if doc.Version != version {
		return nil, errors.New("unsupported list of hosts")
	}
	return doc.Hosts, nil
}

// Save replaces the file in one step.
func (f RemotesFile) Save(hosts []Remote) error {
	return write(string(f), struct {
		Version int      `json:"version"`
		Hosts   []Remote `json:"hosts"`
	}{version, hosts})
}
