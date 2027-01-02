package scuro

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

// The remote hosts that the user added. A host is added once, with the key that
// the user compared. Each later connection needs the same key, and a new one is
// never accepted without the user.

// choice is a host that the user selected. Without a kind it is the saved one, or
// the default of this computer.
type choice struct{ kind, name string }

// RemoteHost is one entry of the list.
type RemoteHost struct {
	Name        string `json:"name"`
	User        string `json:"user"`
	Address     string `json:"address"`
	Fingerprint string `json:"fingerprint"`
}

// HostRequest is the Add Host form.
type HostRequest struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Port    int    `json:"port"`
	User    string `json:"user"`
	// KeyFile uses the private key file that the user picked last.
	KeyFile bool `json:"key_file"`
}

// HostCheck is the key that a new host has now. The user compares it.
type HostCheck struct {
	Error       string `json:"error"`
	Token       string `json:"token"`
	Address     string `json:"address"`
	KeyType     string `json:"key_type"`
	Fingerprint string `json:"fingerprint"`
}

// hostDraft is a host that the user checks now.
type hostDraft struct {
	token       string
	name        string
	login       sshLogin
	fingerprint string
}

// KeyFile is the private key file that the user picked in the system dialog. The
// page gets its name. Desktop passes the path to SSH and never reads the file.
type KeyFile struct {
	Name  string `json:"name"`
	Error string `json:"error"`
}

// PickKeyFile keeps the file for the next check of a host. Without a name, the user
// closed the dialog.
func (s *Session) PickKeyFile(file string) KeyFile {
	if file == "" {
		return KeyFile{}
	}
	if _, ok := sshValue(file); !ok {
		return KeyFile{Error: "Desktop cannot pass this key file to SSH. Rename it without quotation marks, dollar signs or control characters."}
	}
	if strings.HasSuffix(file, ".pub") {
		return KeyFile{Error: "This is the public key. Choose the private key, which is the file without .pub."}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keyFile = file
	return KeyFile{Name: line(filepath.Base(file))}
}

// remoteTarget is the entry as a host to select. The file is not trusted, so it checks
// everything that reaches the command line of ssh.
func remoteTarget(h preferences.Remote) (Target, bool) {
	l := sshLogin{h.Address, h.Port, h.User, h.HostKey, h.Identity}
	fingerprint, ok := hostKey(h.HostKey)
	if !ok || l.problem() != "" || hostLabel(h.Name) != "" || h.UID < 0 {
		return Target{}, false
	}
	return Target{Kind: kindSSH, Name: h.Name, Address: h.Address, Port: h.Port, User: h.User, UID: h.UID,
		Fingerprint: fingerprint, hostKey: h.HostKey, identity: h.Identity}, true
}

// hostLabel says what is wrong with the name of a host.
func hostLabel(name string) string {
	if name == "" || name != line(strings.TrimSpace(name)) || len([]rune(name)) > 40 {
		return "Enter a name with 1 to 40 characters for the host."
	}
	return ""
}

// remotes reads the list, without entries that are not valid.
func (s *Session) remotes() ([]Target, string) {
	saved, err := s.hosts.Load()
	if err != nil {
		return nil, "Desktop could not read the list of remote hosts. " + line(err.Error())
	}
	var all []Target
	for _, h := range saved {
		if t, ok := remoteTarget(h); ok {
			all = append(all, t)
		}
	}
	return all, ""
}

func (s *Session) findRemote(name string) (*Target, *Problem) {
	all, problem := s.remotes()
	if problem != "" {
		return nil, &Problem{kindChoose, problem}
	}
	for _, t := range all {
		if t.Name == name {
			return &t, nil
		}
	}
	return nil, &Problem{kindChoose, "The remote host " + line(name) + " is no longer in the list. Choose a host."}
}

// CheckHost reads the key of a host that the user wants to add. It does not sign in.
func (s *Session) CheckHost(q HostRequest) HostCheck {
	s.mu.Lock()
	s.adding = nil
	l := sshLogin{address: strings.TrimSpace(q.Address), port: q.Port, user: strings.TrimSpace(q.User)}
	if q.KeyFile {
		l.identity = s.keyFile
	}
	s.mu.Unlock()
	name := strings.TrimSpace(q.Name)
	if problem := hostLabel(name); problem != "" {
		return HostCheck{Error: problem}
	}
	if problem := l.problem(); problem != "" {
		return HostCheck{Error: problem}
	}
	all, problem := s.remotes()
	if problem != "" {
		return HostCheck{Error: problem}
	}
	if slices.ContainsFunc(all, func(t Target) bool { return strings.EqualFold(t.Name, name) }) {
		return HostCheck{Error: "A host with this name is in the list. Use another name, or remove that host first."}
	}
	key, problem := s.learnKey(s.root, name, l)
	if problem != "" {
		return HostCheck{Error: problem}
	}
	fingerprint, ok := hostKey(key)
	if !ok {
		return HostCheck{Error: "The host key of " + name + " has a type that Desktop does not accept."}
	}
	l.key = key
	kind, _, _ := strings.Cut(key, " ")
	draft := &hostDraft{rand.Text(), name, l, fingerprint}
	s.mu.Lock()
	s.adding = draft
	s.mu.Unlock()
	return HostCheck{Token: draft.token, Address: netAddress(l.address, l.port), Fingerprint: fingerprint, KeyType: keyLabel(kind)}
}

// keyLabel is the type of a key as ssh-keygen shows it.
func keyLabel(kind string) string {
	switch {
	case kind == "ssh-ed25519":
		return "ED25519"
	case kind == "ssh-rsa":
		return "RSA"
	}
	return "ECDSA"
}

// learnLimit is for a connection that only reads the key.
const learnLimit = 20 * time.Second

// learnKey asks the host for its key, in files that nothing else uses.
func (s *Session) learnKey(ctx context.Context, name string, l sshLogin) (key, problem string) {
	unsaved := "Desktop could not save the SSH settings of this host. Check that your account can write to its configuration folder."
	if s.sshFolder == "" || os.MkdirAll(s.sshFolder, 0o700) != nil {
		return "", unsaved
	}
	folder, err := os.MkdirTemp(s.sshFolder, ".check-")
	if err != nil {
		return "", unsaved
	}
	defer os.RemoveAll(folder)
	known, config := filepath.Join(folder, "key"), filepath.Join(folder, "conf")
	text, ok := l.config(known, true)
	if !ok || os.WriteFile(config, []byte(text), 0o600) != nil {
		return "", unsaved
	}
	r := s.exec(ctx, learnLimit, sshArgs(config, false, "true"))
	// The login then fails, because it offers no key.
	saved, _ := os.ReadFile(known)
	if fields := strings.Fields(firstLine(saved)); len(fields) == 3 && fields[0] == sshHost {
		return fields[1] + " " + fields[2], ""
	}
	switch {
	case r.unstarted:
		return "", noSSHClient
	case r.problem != "":
		return "", name + " did not answer in time. Check its address and that an SSH server runs there."
	}
	return "", sshFailure(name, l, r.stderr)
}

// AddHost signs in to the host that the user compared, and keeps it in the list.
func (s *Session) AddHost(token, fingerprint string) string {
	s.mu.Lock()
	d := s.adding
	s.mu.Unlock()
	if d == nil || d.token != token || d.fingerprint != fingerprint {
		return "This check is no longer current. Check the host again."
	}
	config, err := d.login.files(s.sshFolder)
	if err != nil {
		return "Desktop could not save the SSH settings of this host. " + line(err.Error())
	}
	r := s.exec(s.root, dialLimit, sshArgs(config, false, "id -u"))
	uid, err := parseUID(r)
	switch {
	case r.unstarted:
		return noSSHClient
	case r.problem != "":
		return d.name + " did not answer in time. Try again."
	case r.exit == 255:
		return sshFailure(d.name, d.login, r.stderr)
	case err != nil:
		return "Desktop could not read the Linux account on " + d.name + "."
	}
	l := d.login
	if err := s.changeRemotes(func(all []preferences.Remote) []preferences.Remote {
		all = slices.DeleteFunc(all, func(h preferences.Remote) bool { return strings.EqualFold(h.Name, d.name) })
		return append(all, preferences.Remote{Name: d.name, Address: l.address, Port: l.port, User: l.user, UID: uid, HostKey: l.key, Identity: l.identity})
	}); err != nil {
		return "Desktop could not save the list of remote hosts. " + line(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.adding == d {
		s.adding = nil
	}
	return ""
}

// RemoveHost takes a host out of the list. Nothing on the host changes. If it is
// the selected one, the default of this computer applies again.
func (s *Session) RemoveHost(name string) string {
	t, problem := s.findRemote(name)
	if problem != nil {
		return problem.Message
	}
	s.mu.Lock()
	selected := s.target != nil && s.target.Kind == kindSSH && s.target.Name == name || s.wanted == choice{kindSSH, name}
	if selected {
		if s.writing != "" || s.copying != "" {
			defer s.mu.Unlock()
			if s.writing != "" {
				return s.busy().Message
			}
			return s.copyRuns().Message
		}
		s.reset()
		s.wanted = choice{}
	}
	s.mu.Unlock()
	if saved, _ := s.prefs.Load(); saved != nil && saved.Remote == name {
		if err := s.prefs.Clear(); err != nil {
			return "Desktop could not remove the saved selection. " + line(err.Error())
		}
	}
	if err := s.changeRemotes(func(all []preferences.Remote) []preferences.Remote {
		return slices.DeleteFunc(all, func(h preferences.Remote) bool { return h.Name == name })
	}); err != nil {
		return "Desktop could not save the list of remote hosts. " + line(err.Error())
	}
	newRemote(s, *t).login().forget(s.sshFolder)
	return ""
}

func (s *Session) changeRemotes(change func([]preferences.Remote) []preferences.Remote) error {
	s.saving.Lock()
	defer s.saving.Unlock()
	all, err := s.hosts.Load()
	if err != nil {
		return err
	}
	return s.hosts.Save(change(all))
}
