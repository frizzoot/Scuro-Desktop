package scuro

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// remote is the route over SSH to an account on another Linux host. All commands
// share one connection, which starts with the first command. A terminal has its
// own.
type remote struct {
	s      *Session
	target Target

	mu     sync.Mutex
	link   *link
	dialed chan struct{} // closed when the connection that starts now is there, or failed
	failed string        // why the last one failed
	at     time.Time     // and when
	closed bool
	// separate: Scuro on the host has no sessions, so each command has its own
	// connection. It was so at the time at, and an update of Scuro can change it.
	// slots limits how many there are at the same time.
	separate bool
	slots    chan struct{}
	picked   []func() // remove the copies of files that the user picked
}

const (
	// An SSH server refuses more than about ten logins at the same time.
	separateLogins = 4
	// dialLimit is for a connection with its login, and for the start of Scuro.
	dialLimit = 40 * time.Second
	// dialPause is how long a failure answers for the next requests too.
	dialPause = 2 * time.Second
	// separateTime is how long a host counts as one without sessions.
	separateTime = 5 * time.Minute
	// pickedLimit is the size of a policy file that Desktop copies to the host.
	pickedLimit = 1 << 20
	pickedFiles = 8
)

func newRemote(s *Session, target Target) *remote {
	return &remote{s: s, target: target, slots: make(chan struct{}, separateLogins)}
}

func (r *remote) login() sshLogin {
	t := r.target
	return sshLogin{t.Address, t.Port, t.User, t.hostKey, t.identity}
}

// ssh is the command line of a login. The problem says why there is none.
func (r *remote) ssh(terminal bool, argv []string) ([]string, string) {
	config, err := r.login().files(r.s.sshFolder)
	if err != nil {
		return nil, "Desktop could not save the SSH settings of this host. " + line(err.Error())
	}
	return sshArgs(config, terminal, shellCommand(argv)), ""
}

// connect returns the connection, and starts it if necessary. Without one, the
// host got no request. separate reports a Scuro without sessions.
func (r *remote) connect(ctx context.Context) (l *link, separate bool, problem string) {
	r.mu.Lock()
	for {
		switch {
		case r.closed:
			r.mu.Unlock()
			return nil, false, "The read was cancelled."
		case r.separate && (r.dialed != nil || time.Since(r.at) < separateTime):
			r.mu.Unlock()
			return nil, true, ""
		case r.link != nil && r.link.alive():
			defer r.mu.Unlock()
			return r.link, false, ""
		case r.dialed == nil && r.failed != "" && time.Since(r.at) < dialPause:
			defer r.mu.Unlock()
			return nil, false, r.failed
		case r.dialed == nil:
			r.link, r.dialed = nil, make(chan struct{})
			go r.dial(r.dialed)
		}
		dialed := r.dialed
		r.mu.Unlock()
		select {
		case <-dialed:
		case <-ctx.Done():
			return nil, false, "The read was cancelled."
		}
		r.mu.Lock()
	}
}

// dial starts one connection. It does not depend on the request that needed it
// first, because others wait for it too.
func (r *remote) dial(dialed chan struct{}) {
	l, separate, problem := r.start()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.link, r.separate, r.failed, r.at = l, separate, problem, time.Now()
	r.dialed = nil
	r.picked = nil // the files were on the connection before
	if l != nil && r.closed {
		l.hangUp()
	}
	close(dialed)
}

func (r *remote) start() (l *link, separate bool, problem string) {
	argv, problem := r.ssh(false, scuro("session", "-json"))
	if problem != "" {
		return nil, false, problem
	}
	p, err := r.s.dial(argv)
	if err != nil {
		return nil, false, noSSHClient
	}
	slow := time.AfterFunc(dialLimit, p.kill)
	defer slow.Stop()
	l, ready, ok := connectLink(p)
	if !ok {
		// The status of a program that ends by itself says what is missing.
		p.in.Close()
		defer time.AfterFunc(time.Second, p.kill).Stop()
		_, _ = io.Copy(io.Discard, p.out)
		diag, exit := p.wait()
		message, separate := r.refused(diag, exit)
		if separate {
			message = r.sameAccount()
		}
		return nil, separate && message == "", message
	}
	if *ready.UID != r.target.UID {
		l.hangUp()
		return nil, false, r.otherAccount()
	}
	return l, false, ""
}

func (r *remote) otherAccount() string {
	return r.target.Name + " signed Desktop in as a different Linux account. Remove the host from the list and add it again."
}

// sameAccount asks a host without sessions for its account, as the first record of a
// session says it. The problem is "" for the account in the list.
func (r *remote) sameAccount() (problem string) {
	argv, problem := r.ssh(false, []string{"id", "-u"})
	if problem != "" {
		return problem
	}
	got := r.s.exec(r.s.root, dialLimit, argv)
	if got.problem == "" && got.exit == 255 {
		return sshFailure(r.target.Name, r.login(), got.stderr)
	}
	uid, err := parseUID(got)
	switch {
	case err != nil:
		return "Desktop could not check the Linux account on " + r.target.Name + ". Try again."
	case uid != r.target.UID:
		return r.otherAccount()
	}
	return ""
}

// refused explains a connection without a session. 255 is the exit status of ssh
// itself, and the others are those of the command on the host.
func (r *remote) refused(diag string, exit int) (message string, separate bool) {
	switch exit {
	case 2: // the usage of a Scuro that does not know the command
		return "", true
	case 126, 127:
		return r.phrases().noScuro, false
	}
	return sshFailure(r.target.Name, r.login(), diag), false
}

const noSSHClient = "Desktop could not run the SSH client of this computer. Check that OpenSSH is installed."

// alone runs a command on a connection of its own.
func (r *remote) alone(ctx context.Context, argv []string, run func(argv []string) result) result {
	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	case <-ctx.Done():
		return result{problem: "The read was cancelled.", unstarted: true}
	}
	line, problem := r.ssh(false, argv)
	if problem != "" {
		return result{problem: problem, unstarted: true}
	}
	got := run(line)
	switch {
	case got.unstarted:
		got.problem = noSSHClient
	case got.problem == "" && got.exit == 255:
		// ssh failed. The command can have started before that.
		return result{problem: sshFailure(r.target.Name, r.login(), got.stderr)}
	}
	return got
}

// Each of these runs scuro. The only other program that runs on a host is id.

func (r *remote) run(ctx context.Context, limit time.Duration, argv []string) result {
	l, separate, problem := r.connect(ctx)
	switch {
	case separate:
		return r.alone(ctx, argv, func(line []string) result { return r.s.exec(ctx, limit, line) })
	case l == nil:
		return result{problem: problem, unstarted: true}
	}
	// Without an end of ctx, the command changes something.
	return l.run(ctx, limit, argv[1:], ctx.Done() == nil)
}

func (r *remote) held(stop context.Context, limit time.Duration, argv []string) result {
	l, separate, problem := r.connect(stop)
	switch {
	case separate:
		return r.alone(stop, argv, func(line []string) result { return r.s.held(stop, limit, line) })
	case l == nil:
		return result{problem: problem, unstarted: true}
	}
	return l.held(stop, limit, argv[1:])
}

func (r *remote) stream(stop context.Context, argv []string, read func(io.Reader)) result {
	l, separate, problem := r.connect(stop)
	switch {
	case separate:
		return r.alone(stop, argv, func(line []string) result { return r.s.stream(stop, line, read) })
	case l == nil:
		return result{problem: problem, unstarted: true}
	}
	return l.stream(stop, argv[1:], read)
}

func (r *remote) open(argv []string) error {
	line, problem := r.ssh(true, argv)
	if problem != "" {
		return errors.New(problem)
	}
	return r.s.open(line)
}

// path copies a policy file of this computer to the host. A folder has no path there.
func (r *remote) path(ctx context.Context, file string) (string, bool) {
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > pickedLimit {
		return "", false
	}
	text, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}
	name := filepath.Base(file)
	if !validOperand(name) || name[0] == '.' {
		name = "policy.json"
	}
	at, remove, problem := r.put(ctx, sessionRequest{File: &sessionFile{name, text}})
	if problem != "" {
		return "", false
	}
	// The user can apply the file some time later, so the newest ones stay.
	r.mu.Lock()
	r.picked = append(r.picked, remove)
	if len(r.picked) > pickedFiles {
		go r.picked[0]()
		r.picked = slices.Delete(r.picked, 0, 1)
	}
	r.mu.Unlock()
	return at, true
}

func (r *remote) put(ctx context.Context, file sessionRequest) (path string, remove func(), problem string) {
	l, separate, problem := r.connect(ctx)
	switch {
	case separate:
		return "", nil, "Update Scuro on this host, then try again."
	case l == nil:
		return "", nil, problem
	}
	return l.store(ctx, file)
}

func (*remote) vaultPath(context.Context, string) (string, bool) { return "", false }
func (*remote) keeps(string) bool                                { return false }

// stage keeps the text in a private file of the connection, which is gone with it. A
// terminal has its own login, and can start much later. So the build that it runs
// gets a file that outlasts the connection, and deletes the file itself.
func (r *remote) stage(ctx context.Context, what staged, text []byte) (string, func(), string) {
	path, remove, problem := r.put(ctx, sessionRequest{File: &sessionFile{string(what) + ".json", text}, Keep: what == stagedSpec})
	if problem != "" {
		return "", nil, "Desktop could not hand the " + what.label() + " to Scuro on " + r.target.Name + ". " + problem
	}
	return path, remove, ""
}

func (*remote) first() time.Duration { return probeLimit }
func (*remote) intact(string) bool   { return true }
func (*remote) kind() string         { return kindSSH }

func (r *remote) phrases() phrases {
	name := r.target.Name
	const here = "Desktop could not copy this file to the host. Choose a policy file on this computer that is smaller than 1 MiB."
	return phrases{
		noScuro:    "Scuro is not installed on " + name + ", or the account " + r.target.User + " cannot run it.",
		noTerminal: "Run this command on " + name + " as " + r.target.User + ".",
		noFile:     here,
		noPlace:    "Use a name without quotation marks, backslashes or control characters.",
		noVault:    "Desktop cannot back up or verify a vault on " + name + " yet. Use Scuro in a terminal on that host.",
	}
}

// close ends the connection of a host that is no longer selected. A command that
// changes something still finishes there.
func (r *remote) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.link != nil {
		r.link.hangUp()
	}
}
