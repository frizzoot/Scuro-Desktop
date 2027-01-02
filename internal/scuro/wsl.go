package scuro

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/frizzoot/Scuro-Desktop/internal/preferences"
)

// distribution is the route from Windows to an account in a WSL distribution.
// wsl.exe starts each program there. It can change a quotation mark and a
// backslash on the way.
type distribution struct {
	s      *Session
	target Target

	mu   sync.Mutex
	temp string // where the distribution finds the folder for staged files, or ""
}

func (d *distribution) run(ctx context.Context, limit time.Duration, argv []string) result {
	return d.s.exec(ctx, limit, d.target.wsl(argv...))
}

func (d *distribution) held(stop context.Context, limit time.Duration, argv []string) result {
	return d.s.held(stop, limit, d.target.wsl(argv...))
}

func (d *distribution) stream(stop context.Context, argv []string, read func(io.Reader)) result {
	return d.s.stream(stop, d.target.wsl(argv...), read)
}

func (d *distribution) open(argv []string) error { return d.s.open(d.target.wsl(argv...)) }

// path asks the distribution, because its user can choose where it finds the
// drives of Windows.
func (d *distribution) path(ctx context.Context, file string) (string, bool) {
	if !validOperand(file) {
		return "", false
	}
	// wslpath accepts both separators. A backslash can change on the way.
	r := d.run(ctx, probeLimit, []string{"wslpath", "-a", "-u", strings.ReplaceAll(file, `\`, "/")})
	if r.problem != "" || r.exit != 0 {
		return "", false
	}
	// Only the last line end is not part of the name.
	at := strings.TrimSuffix(decodeText(r.stdout), "\n")
	return at, usablePath(at)
}

func (d *distribution) vaultPath(ctx context.Context, file string) (string, bool) {
	if strings.HasPrefix(strings.ReplaceAll(file, `\`, "/"), "//") {
		return distributionPath(file, d.target.Distribution)
	}
	return d.path(ctx, file)
}

func (d *distribution) keeps(file string) bool {
	_, ok := distributionPath(file, d.target.Distribution)
	return ok
}

func (d *distribution) stage(ctx context.Context, what staged, text []byte) (string, func(), string) {
	return d.s.stage(what, text, func(file string) (string, bool) { return d.stagedPath(ctx, file) })
}

// stagedPath is path for a file in the folder for staged files. It asks for the
// folder once.
func (d *distribution) stagedPath(ctx context.Context, file string) (string, bool) {
	d.mu.Lock()
	folder := d.temp
	d.mu.Unlock()
	if folder == "" {
		var ok bool
		if folder, ok = d.path(ctx, filepath.Dir(file)); !ok {
			return "", false
		}
		d.mu.Lock()
		d.temp = folder
		d.mu.Unlock()
	}
	at := strings.TrimRight(folder, "/") + "/" + filepath.Base(file)
	return at, usablePath(at)
}

func (d *distribution) send(ctx context.Context, files []string, _ int64) outgoing {
	return shared(files, func(folder string) (string, bool) { return d.path(ctx, folder) }, d.phrases().noFiles)
}

func (d *distribution) receive(ctx context.Context, folder string) incoming {
	return sharedFolder(folder, func(folder string) (string, bool) { return d.path(ctx, folder) }, d.phrases().noFolder)
}

// The first command can have to start an idle distribution.
func (*distribution) first() time.Duration { return probeLimit }

func (*distribution) intact(text string) bool { return !strings.ContainsAny(text, `"\`) }
func (*distribution) kind() string            { return kindWSL }

func (d *distribution) phrases() phrases {
	name, account := d.target.Distribution, d.target.User
	return phrases{
		noScuro:    "Desktop could not run Scuro in " + name + ". Check that Scuro is installed for the account " + account + ".",
		noTerminal: "Run this command in " + name + " as " + account + ".",
		noFile:     "Desktop could not find this file from " + name + ". Copy it to a folder that the distribution can read, then check it again.",
		noFiles:    "Scuro cannot reach these files from " + name + ". Copy them to a folder on this PC and choose them again.",
		noFolder:   noFolder,
		noPlace:    "Scuro cannot use this name or folder from " + name + ". Choose another one on this PC.",
		noKey:      "Choose the private key through the selected WSL distribution’s Linux filesystem.",
	}
}

// whileRunning ends soon after the last machine does. Like stay, it has no
// quotation mark and no backslash. Only a machine has an instance.
const whileRunning = `while scuro ps -json | grep -q instance; do sleep 30; done`

// awake keeps the distribution running. If the user stops WSL, only the next read
// starts it again.
func (d *distribution) awake(ctx context.Context) { d.s.idle(ctx, d.target.wsl("cat")) }

func (d *distribution) leave() error { return d.s.leave(d.target.wsl("sh", "-c", whileRunning)) }

func (d *distribution) sleeps() bool { return !neverIdle(d.s.wslconfig) }

// neverIdle reports whether the settings of WSL turn its stop off. A file that
// cannot be read has no settings.
func neverIdle(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<10 {
		return false
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	section, never := "", false
	for row := range strings.Lines(strings.ToLower(strings.TrimPrefix(string(text), "\ufeff"))) {
		row, _, _ = strings.Cut(row, "#")
		row = strings.TrimSpace(row)
		if strings.HasPrefix(row, "[") {
			section = row
			continue
		}
		key, value, _ := strings.Cut(row, "=")
		if section == "[general]" && strings.TrimSpace(key) == "instanceidletimeout" {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			never = err == nil && n < 0
		}
	}
	return never
}

// wslConfig is the file with the settings of WSL, or "".
func wslConfig() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".wslconfig")
}

// wsl builds the arguments of wsl.exe for a program in the distribution. Each one
// names the distribution and the account, so a change to the WSL default cannot
// redirect it.
func (t Target) wsl(args ...string) []string {
	return append([]string{"--distribution", t.Distribution, "--user", t.User, "--exec"}, args...)
}

// distributions reads "wsl.exe --list --quiet": one name in each line. It
// drops a row that cannot be passed back to wsl.exe.
func distributions(out []byte) []string {
	names := []string{}
	for row := range strings.Lines(decodeText(out)) {
		row = strings.TrimSpace(row)
		if validOperand(row) && !slices.Contains(names, row) {
			names = append(names, row)
		}
	}
	return names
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

// findDistribution finds and verifies a distribution and its account.
func (s *Session) findDistribution(ctx context.Context, wanted string, saved *preferences.Host) (*Target, *Problem) {
	names, problem := s.distributions(ctx)
	if problem != "" {
		return nil, &Problem{kindRetry, problem}
	}
	if wanted == "" {
		if saved != nil {
			return s.verify(ctx, Target{Kind: kindWSL, Distribution: saved.Distribution, User: saved.User, UID: saved.UID}, names)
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
	target := Target{Kind: kindWSL, Distribution: wanted, User: account}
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

func parseUser(r result) (string, error) {
	name := strings.TrimSpace(decodeText(r.stdout))
	if r.problem != "" || r.exit != 0 || !validOperand(name) || strings.ContainsFunc(name, unicode.IsSpace) {
		return "", errors.New("no account")
	}
	return name, nil
}

func parseUID(r result) (int, error) {
	if r.problem != "" || r.exit != 0 {
		return 0, errors.New("no UID")
	}
	uid, err := strconv.ParseUint(strings.TrimSpace(decodeText(r.stdout)), 10, 32)
	return int(uid), err
}

// distributionPath is the path in the distribution for a file that Windows shows
// under \\wsl.localhost.
func distributionPath(file, distribution string) (string, bool) {
	parts := strings.SplitN(strings.ReplaceAll(file, `\`, "/"), "/", 5)
	if len(parts) != 5 || parts[0] != "" || parts[1] != "" ||
		(!strings.EqualFold(parts[2], "wsl.localhost") && !strings.EqualFold(parts[2], "wsl$")) ||
		!strings.EqualFold(parts[3], distribution) || parts[4] == "" {
		return "", false
	}
	linux := "/" + parts[4]
	return linux, usablePath(linux) && !slices.Contains(strings.Split(linux, "/"), "..")
}
