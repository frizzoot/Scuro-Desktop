package scuro

import (
	"context"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

// Problem says why an operation has no result. Kind selects the recovery
// that the interface offers. The CLI's words never set it.
type Problem struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

const (
	kindChoose = "choose" // select a host
	kindRetry  = "retry"  // the same request can work later
	kindGone   = "gone"   // the VM is not the one on screen
)

// Session owns the selected host and everything read from it. A change of
// host starts a new generation, which cancels and rejects older reads. The
// mutex guards the fields only. No command runs while it is held.
type Session struct {
	wsl   bool // hosts are WSL distributions
	prefs preferences.File
	exec  func(ctx context.Context, limit time.Duration, argv []string) result
	open  func(argv []string) error // an interactive command in a terminal
	held  func(stop context.Context, limit time.Duration, argv []string) result
	// stream runs a command that prints until stop ends.
	stream func(stop context.Context, argv []string, read func(io.Reader)) result
	show   func(folder string) error
	idle   func(ctx context.Context, argv []string) // runs argv until ctx ends
	leave  func(argv []string) error                // runs argv on without Desktop
	root   context.Context
	wait   time.Duration // for the result of a change
	temp   string        // a private folder for the text of a policy, or ""

	wslconfig string // the file with the settings of WSL

	saving sync.Mutex // for the file with the selection

	mu         sync.Mutex
	gen        int
	ctx        context.Context
	cancel     context.CancelFunc
	wanted     string // the distribution selected in this session, if any
	target     *Target
	kept       bool // a command keeps the distribution of target running
	reading    *reading
	seq        int // the last read started
	shown      int // the read that supplied ids
	ids        map[string]identity
	files      map[string]string  // policy paths of the last read, by reference
	storage    map[string]storage // vaults, disks and images of the last read, by reference
	forwards   map[string]forward // the forwards of the last read, by reference
	images     []Image            // usable images of the last read
	gpus       []GPU              // the cards of the last read
	limits     *Limits            // host resource limits of the last read
	spec       *SpecFile
	building   *BuildPreview
	rebuilding *RebuildReview
	buildSeq   uint64 // monotonic ID so every build preview has a unique token
	tempHost   string // cached host path of s.temp for this gen
	lastSweep  time.Time
	prefetched *Overview          // one-shot startup prefetch, cleared on read or reset
	sites      map[string]site    // the destinations of the last network activity
	reads      int                // the network activity that was asked for last
	live       *live              // the open Live View, if any
	lives      int                // numbers them
	features   []string           // what this Scuro can do, from the last read
	projects   map[string]Project // the projects of the last read, by reference
	peers      map[string]string  // the names of the paired hosts, by reference
	picked     string             // the policy path that the user picked last
	recipe     *Recipe
	plan       *Plan
	cloning    *Clone
	removing   *Removal
	deleting   *Deletion
	vaultDraft *vaultDraft
	vaultRun   string // token of the operation that can be cancelled
	stopVault  context.CancelFunc
	draft      *Draft
	grouping   *ProjectReview
	review     *Comparison
	writing    string // what a command is changing: the label of a VM, its storage, an image or a project

	copying  string // the label of the machine that a copy runs with
	stopCopy context.CancelFunc
	sources  Pick   // the files that the user picked last
	place    Pick   // the folder for copies from a machine
	received string // the folder of the last one
}

type reading struct {
	done   chan struct{}
	view   Overview
	shared bool // another call waits for the view
}

// NewSession uses the CLI on Linux and WSL on Windows. The context ends every
// read. It never ends a command that changes a VM.
func NewSession(ctx context.Context) *Session {
	prefs, _ := preferences.Default() // an empty path reports its own errors
	s := &Session{wsl: onWindows, prefs: prefs, exec: run, open: openTerminal, held: held, stream: stream, show: showFolder, idle: keepOpen, leave: leaveRunning, wslconfig: wslConfig(), root: ctx, wait: writeWait}
	if cache, err := os.UserCacheDir(); err == nil {
		s.temp = filepath.Join(cache, "scuro-desktop")
	}
	s.ctx, s.cancel = context.WithCancel(ctx)
	go sweep(s.temp)
	return s
}

// reset starts a new generation: it cancels the reads, and forgets the host and
// everything that belongs to it. Call it with the mutex held.
func (s *Session) reset() {
	s.cancel()
	s.gen++
	s.vaultDraft = nil
	s.ctx, s.cancel = context.WithCancel(s.root)
	s.target, s.reading, s.kept = nil, nil, false
	s.ids, s.files, s.storage, s.forwards, s.projects, s.peers = nil, nil, nil, nil, nil, nil
	s.images, s.gpus, s.limits, s.spec, s.building, s.rebuilding = nil, nil, nil, nil, nil, nil
	s.tempHost, s.prefetched = "", nil
	s.features, s.sites, s.live, s.picked, s.received = nil, nil, nil, "", ""
	s.recipe, s.plan, s.cloning, s.removing, s.deleting, s.draft, s.grouping, s.review = nil, nil, nil, nil, nil, nil, nil, nil
}

// scope is one consistent view of the session for a request.
type scope struct {
	s      *Session
	gen    int
	ctx    context.Context
	target Target
	// features are the capabilities of this Scuro. Without a name in this list
	// Desktop does what works with Scuro v0.1.0-alpha.1.
	features []string
}

func (c scope) has(feature string) bool { return slices.Contains(c.features, feature) }

// scope captures the selected host for one request.
func (s *Session) scope() (scope, *Problem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.selected()
}

// selected is scope for a caller that holds the mutex, so that it can read the
// lists of the same host.
func (s *Session) selected() (scope, *Problem) {
	if s.target == nil {
		return scope{}, &Problem{kindChoose, "Select a host first."}
	}
	return scope{s, s.gen, s.ctx, *s.target, s.features}, nil
}

func (c scope) read(args ...string) result {
	limit := readLimit
	if args[0] == "version" && c.target.Distribution != "" {
		limit = probeLimit // the first command can have to start an idle distribution
	}
	return c.s.exec(c.ctx, limit, c.target.scuro(args...))
}

// plan allows more time than a read: Scuro measures the host for it.
func (c scope) plan(args ...string) result {
	return c.s.exec(c.ctx, probeLimit, c.target.scuro(args...))
}

func (c scope) current() bool {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	return c.s.gen == c.gen
}

func (c scope) unavailable() string {
	if c.target.Distribution == "" {
		return missing
	}
	return "Desktop could not run Scuro in " + c.target.Distribution + ". Check that Scuro is installed for the account " + c.target.User + "."
}

// Prefetch starts one background Overview read while the window initializes.
// Its result is consumed at most once by the initial Overview call and is
// discarded on any host switch. If that call arrives during the read, it
// shares the result and nothing is kept, so a later refresh always reads again.
func (s *Session) Prefetch() {
	go func() {
		s.mu.Lock()
		if s.reading != nil || s.shown > 0 || s.prefetched != nil {
			s.mu.Unlock()
			return
		}
		s.overview(true)
	}()
}

// Overview reads the selected host. Requests that arrive during a read share
// its result.
func (s *Session) Overview() Overview {
	s.mu.Lock()
	if s.prefetched != nil {
		view := *s.prefetched
		s.prefetched = nil
		s.mu.Unlock()
		return view
	}
	if r := s.reading; r != nil {
		r.shared = true
		s.mu.Unlock()
		<-r.done
		return r.view
	}
	return s.overview(false)
}

// overview starts a read. The caller holds the lock, which overview releases.
// It keeps the view for the next Overview call only if keep is set and no call
// shared the read.
func (s *Session) overview(keep bool) Overview {
	r := &reading{done: make(chan struct{})}
	s.reading = r
	s.seq++
	seq, gen, ctx, target, wanted := s.seq, s.gen, s.ctx, s.target, s.wanted
	// The capabilities of the last read of this host. A new host has none, so
	// its first read checks the CLI before anything else.
	var known []string
	if target != nil {
		known = s.features
	}
	s.mu.Unlock()

	var ids []identity
	var problem *Problem
	other := false // another account answered
	if target == nil {
		target, problem = s.resolve(ctx, wanted)
	}
	if problem == nil {
		c := scope{s, gen, ctx, *target, nil}
		r.view, ids = read(c.read, c.unavailable(), known)
		if inv := r.view.Inventory; inv != nil && inv.UID != nil && *inv.UID != target.UID {
			r.view, ids, target, other = Overview{}, nil, nil, true
			problem = &Problem{kindChoose, "Scuro answered as a different Linux account. Select the host again."}
		}
	}
	r.view.Target, r.view.TargetError = target, problem
	r.view.Selectable = s.wsl

	s.mu.Lock()
	switch {
	case s.gen != gen:
		r.view = Overview{Stale: true}
	case seq <= s.shown: // a later read finished first
		r.view = Overview{Stale: true}
	case other:
		s.reset()
		s.shown = seq
	default:
		s.target, s.shown, s.features = target, seq, r.view.features
		if target != nil {
			s.keepRunning()
		}
		s.ids = make(map[string]identity, len(ids))
		for _, id := range ids {
			if id.ref != "" {
				s.ids[id.ref] = id
			}
		}
		s.files, s.storage, s.forwards, s.images, s.gpus, s.limits, s.projects, s.peers = nil, nil, nil, nil, nil, nil, map[string]Project{}, map[string]string{}
		if inv := r.view.Inventory; inv != nil {
			s.files, s.storage, s.forwards, s.gpus, s.limits = inv.files, inv.storage, inv.running, inv.GPUs, inv.Limits
			for _, p := range inv.Peers {
				s.peers[p.Ref] = p.name
			}
			for _, image := range inv.Images {
				if image.Error == "" && validOperand(string(image.Name)) {
					s.images = append(s.images, image)
				}
			}
		}
		if r.view.Projects != nil {
			for _, p := range r.view.Projects.List {
				if p.path != "" {
					s.projects[p.Ref] = p
				}
			}
		}
	}
	if s.reading == r {
		s.reading = nil
		if keep && !r.shared && !r.view.Stale {
			view := r.view
			s.prefetched = &view
		}
	}
	s.mu.Unlock()
	close(r.done)
	return r.view
}

// Targets is the list of hosts to choose from. Listing them starts none.
type Targets struct {
	Choices []string `json:"choices"`
	Saved   bool     `json:"saved"` // a selection is kept for the next launch
	Error   string   `json:"error"`
}

func (s *Session) Targets() Targets {
	if !s.wsl {
		return Targets{Choices: []string{}}
	}
	names, problem := s.distributions(s.root)
	saved, _ := s.prefs.Load()
	return Targets{Choices: names, Saved: saved != nil, Error: problem}
}

func (s *Session) distributions(ctx context.Context) ([]string, string) {
	r := s.exec(ctx, probeLimit, []string{"--list", "--quiet"})
	if r.problem != "" {
		return []string{}, r.problem
	}
	names := []string{}
	if r.exit == 0 {
		names = distributions(r.stdout)
	}
	if len(names) == 0 {
		return names, "WSL has no Linux distribution. Install one, then set up Scuro in it."
	}
	return names, ""
}

// Selection is the result of a change of host.
type Selection struct {
	Target *Target  `json:"target"`
	Error  *Problem `json:"error"`
	// Notice: the host is in use, but the choice is not saved.
	Notice string `json:"notice"`
}

// Select changes the host. An empty name forgets the saved choice and uses
// the WSL default. The old host's data becomes invalid at once, also when the
// new host then fails.
func (s *Session) Select(distribution string) Selection {
	if !s.wsl {
		return Selection{Error: &Problem{kindRetry, "This platform has one host."}}
	}
	s.mu.Lock()
	if s.writing != "" {
		defer s.mu.Unlock()
		return Selection{Error: s.busy()}
	}
	if s.copying != "" {
		defer s.mu.Unlock()
		return Selection{Error: s.copyRuns()}
	}
	if s.kept && s.target != nil && s.target.Distribution != distribution && len(s.active()) > 0 {
		// The machines of the old host do not depend on what Desktop shows.
		go s.leave(s.target.wsl("sh", "-c", whileRunning))
	}
	s.reset()
	s.wanted = distribution
	gen, ctx := s.gen, s.ctx
	s.mu.Unlock()

	var notice string
	if distribution == "" {
		if err := s.choose(gen, s.prefs.Clear); err != nil {
			return Selection{Error: &Problem{kindRetry, "Desktop could not remove the saved selection. " + line(err.Error())}}
		}
		s.mu.Lock()
		if s.gen == gen && (s.reading != nil || s.target != nil) {
			// A read that started before the file was gone can use the old host.
			s.reset()
			gen, ctx = s.gen, s.ctx
		}
		s.mu.Unlock()
	}
	target, problem := s.resolve(ctx, distribution)
	if problem != nil {
		return Selection{Error: problem}
	}
	c := scope{s, gen, ctx, *target, nil}
	// The CLI has to run before the choice is kept.
	if _, _, failed := cliVersion(c.read, c.unavailable()); failed != "" {
		notice = "This selection is not saved. " + failed
	} else if distribution != "" {
		if s.choose(gen, func() error { return s.prefs.Save(preferences.Host(*target)) }) != nil {
			notice = "Desktop could not save this selection. It applies until you close the window."
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen {
		return Selection{Error: anotherHost()}
	}
	if s.target != nil && *s.target != *target {
		// A read at the same time found the host that was saved before.
		s.reset()
	}
	s.target = target
	s.keepRunning()
	return Selection{Target: target, Notice: notice}
}

// choose changes the saved selection, unless a later one replaced this one.
func (s *Session) choose(gen int, change func() error) error {
	s.saving.Lock()
	defer s.saving.Unlock()
	if !(scope{s: s, gen: gen}).current() {
		return nil
	}
	return change()
}

func anotherHost() *Problem { return &Problem{kindRetry, "Another host was selected."} }

// resolve finds and verifies the host: the one selected in this session, the
// saved one, or the WSL default. A choice that fails is never replaced by
// another host.
func (s *Session) resolve(ctx context.Context, wanted string) (*Target, *Problem) {
	if !s.wsl {
		u, err := user.Current()
		if err != nil {
			return nil, &Problem{kindRetry, "Desktop could not identify the current account."}
		}
		uid, err := strconv.Atoi(u.Uid)
		if err != nil {
			return nil, &Problem{kindRetry, "Desktop could not identify the current account."}
		}
		return &Target{User: line(u.Username), UID: uid}, nil
	}
	names, problem := s.distributions(ctx)
	if problem != "" {
		return nil, &Problem{kindRetry, problem}
	}
	if wanted == "" {
		saved, err := s.prefs.Load()
		if err != nil {
			return nil, &Problem{kindChoose, "Desktop could not read the saved host selection. Choose the distribution that contains Scuro."}
		}
		if saved != nil {
			return s.verify(ctx, Target(*saved), names)
		}
		r := s.exec(ctx, probeLimit, []string{"--exec", "printenv", "WSL_DISTRO_NAME"})
		if r.problem == "" && r.exit == 0 {
			wanted = firstLine(r.stdout)
		}
		if !slices.Contains(names, wanted) {
			return nil, &Problem{kindChoose, "Desktop could not identify the default WSL distribution. Choose the distribution that contains Scuro."}
		}
	}
	if !slices.Contains(names, wanted) {
		return nil, &Problem{kindChoose, "The selected WSL distribution is no longer available. Choose the distribution that contains Scuro."}
	}
	account, err := parseUser(s.exec(ctx, probeLimit, []string{"--distribution", wanted, "--exec", "id", "-un"}))
	if err != nil {
		return nil, &Problem{kindRetry, "Desktop could not read the Linux account in " + wanted + "."}
	}
	target := Target{Distribution: wanted, User: account}
	if target.UID, err = parseUID(s.exec(ctx, probeLimit, target.wsl("id", "-u"))); err != nil {
		return nil, &Problem{kindRetry, "Desktop could not verify the Linux account " + account + " in " + wanted + "."}
	}
	return &target, nil
}

// verify checks a saved selection. The file is not trusted: the distribution
// must be in the list, and the account must still have the same UID.
func (s *Session) verify(ctx context.Context, saved Target, names []string) (*Target, *Problem) {
	if !slices.Contains(names, saved.Distribution) {
		return nil, &Problem{kindChoose, "The selected WSL distribution is no longer available. Choose the distribution that contains Scuro."}
	}
	if !validOperand(saved.User) || strings.ContainsFunc(saved.User, unicode.IsSpace) {
		return nil, &Problem{kindChoose, "Desktop could not read the saved host selection. Choose the distribution that contains Scuro."}
	}
	r := s.exec(ctx, probeLimit, saved.wsl("id", "-u"))
	if r.problem != "" {
		return nil, &Problem{kindRetry, r.problem}
	}
	if uid, err := parseUID(r); err != nil || uid != saved.UID {
		return nil, &Problem{kindChoose, "The Linux account in " + saved.Distribution + " changed since you selected it. Select the host again."}
	}
	return &saved, nil
}

func firstLine(b []byte) string {
	for row := range strings.Lines(decodeText(b)) {
		return strings.TrimSpace(row)
	}
	return ""
}

// lookup finds the VM behind a reference of the latest snapshot.
func (s *Session) lookup(ref string) (scope, identity, *Problem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.ids[ref]
	if !ok || s.target == nil {
		return scope{}, identity{}, &Problem{kindGone, "This machine changed since the last read. Review it again."}
	}
	return scope{s, s.gen, s.ctx, *s.target, s.features}, id, nil
}

// find reads the machine list again and returns the VM with this hostname,
// or nil when it is not listed.
func (c scope) find(name string) (*identity, *Machine, string) {
	vms, ids, problem := machines(c.read("ps", "-a", "-json"))
	if problem != "" {
		return nil, nil, problem
	}
	for i := range ids {
		if ids[i].name == name {
			return &ids[i], &vms[i], ""
		}
	}
	return nil, nil, ""
}

func (s *Session) busy() *Problem {
	return &Problem{kindRetry, "Wait for the current action on " + s.writing + " to finish."}
}

// begin reserves the session for one change on the host of c. A second change is
// refused, so a repeated click cannot submit twice. Call end when the command
// has exited.
func (c scope) begin(label string) *Problem {
	s := c.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return anotherHost()
	}
	if s.writing != "" {
		return s.busy()
	}
	s.writing = label
	return nil
}

func (s *Session) end() {
	s.mu.Lock()
	s.writing = ""
	// A read that started before the change is out of date.
	s.reading = nil
	s.mu.Unlock()
}

// Pending names what a running command is changing, or "".
func (s *Session) Pending() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writing
}

// Copying names the machine that a copy runs with, or "".
func (s *Session) Copying() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.copying
}
