package scuro

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// WSL stops a distribution without a command, and its machines with it, soon
// after the last one ends. This file keeps the distribution running.

// whileRunning ends soon after the last machine does. Like stay, it has no
// quotation mark and no backslash. Only a machine has an instance.
const whileRunning = `while scuro ps -json | grep -q instance; do sleep 30; done`

// closeLimit is how long a window that closes waits for the list of machines.
const closeLimit = 3 * time.Second

// keepRunning keeps the distribution of the host running, until another host is
// selected or Desktop ends. If the user stops WSL, only the next read starts it
// again. Call it with the mutex held.
func (s *Session) keepRunning() {
	if !s.wsl || s.kept || s.idle == nil {
		return
	}
	s.kept = true
	gen, ctx, argv := s.gen, s.ctx, s.target.wsl("cat")
	go func() {
		s.idle(ctx, argv)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.gen == gen {
			s.kept = false
		}
	}()
}

// active lists the machines of the last read that a stop of WSL would end.
// Call it with the mutex held.
func (s *Session) active() (vms []Ending) {
	for _, id := range s.ids {
		if id.state == "running" || id.state == "paused" {
			vms = append(vms, Ending{id.ref, id.name, id.label})
		}
	}
	slices.SortFunc(vms, func(a, b Ending) int { return strings.Compare(a.Label+a.Name, b.Label+b.Name) })
	return vms
}

// Ending is a machine that can stop when Desktop closes.
type Ending struct {
	Ref   string `json:"ref"`
	Name  string `json:"name"`
	Label string `json:"label"`
}

// Closing is what a closed window does to the work that is still running. A
// change continues without the window. Copies and vault jobs stop, and so
// can the machines in WSL.
type Closing struct {
	Change       string   `json:"change"`
	Copying      string   `json:"copying"`
	VaultJob     string   `json:"vault_job"`
	Distribution string   `json:"distribution"`
	Machines     []Ending `json:"machines"`
}

// Empty reports whether nothing speaks against closing.
func (c Closing) Empty() bool {
	return c.Change == "" && c.Copying == "" && c.VaultJob == "" && len(c.Machines) == 0
}

// CanEnd reports, without a read, whether Closing can have something to say.
func (s *Session) CanEnd() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writing != "" || s.copying != "" || s.kept
}

// Closing reads the machines again, because one can have started or stopped
// since the last read. Without an answer, the last read counts.
func (s *Session) Closing() Closing {
	s.mu.Lock()
	c := Closing{Change: s.writing, Copying: s.copying, Machines: []Ending{}}
	if s.vaultRun != "" {
		c.VaultJob, c.Change = c.Change, ""
	}
	if !s.wsl || !s.kept || s.target == nil {
		s.mu.Unlock()
		return c
	}
	gen, target := s.gen, *s.target
	s.mu.Unlock()
	if neverIdle(s.wslconfig) {
		return c
	}
	_, ids, problem := machines(s.exec(s.root, closeLimit, target.scuro("ps", "-a", "-json")))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != gen {
		return c
	}
	if problem == "" {
		s.ids = make(map[string]identity, len(ids))
		for _, id := range ids {
			if id.ref != "" {
				s.ids[id.ref] = id
			}
		}
	}
	c.Machines, c.Distribution = append(c.Machines, s.active()...), target.Distribution
	return c
}

// KeepMachines keeps the distribution running without Desktop, until its last
// machine stops. It does nothing if closing Desktop stops no machine.
func (s *Session) KeepMachines() error {
	s.mu.Lock()
	target := s.target
	s.mu.Unlock()
	if !s.wsl || target == nil || neverIdle(s.wslconfig) {
		return nil
	}
	return s.leave(target.wsl("sh", "-c", whileRunning))
}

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

// leaveRunning starts a command that goes on after Desktop ends.
func leaveRunning(argv []string) error {
	cmd := command(context.Background(), argv)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
