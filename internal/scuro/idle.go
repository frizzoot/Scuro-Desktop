package scuro

import (
	"context"
	"slices"
	"strings"
	"time"
)

// WSL stops a distribution without a command, and its machines with it, soon
// after the last one ends. This file keeps such a host running.

// closeLimit is how long a window that closes waits for the list of machines.
const closeLimit = 3 * time.Second

// keepRunning keeps a host that stops by itself running, until another one is
// selected or Desktop ends. Call it with the mutex held.
func (s *Session) keepRunning() {
	host, ok := s.to(*s.target).(sleeper)
	if !ok || s.kept || s.idle == nil {
		return
	}
	s.kept = true
	gen, ctx := s.gen, s.ctx
	go func() {
		host.awake(ctx)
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
// change continues without the window. Copies, vault jobs and the terminal of Live
// View stop, and so can the machines in WSL.
type Closing struct {
	Change       string   `json:"change"`
	Copying      string   `json:"copying"`
	VaultJob     string   `json:"vault_job"`
	Terminal     string   `json:"terminal"` // the label of its machine
	Distribution string   `json:"distribution"`
	Machines     []Ending `json:"machines"`
}

// Empty reports whether nothing speaks against closing.
func (c Closing) Empty() bool {
	return c.Change == "" && c.Copying == "" && c.VaultJob == "" && c.Terminal == "" && len(c.Machines) == 0
}

// CanEnd reports, without a read, whether Closing can have something to say.
func (s *Session) CanEnd() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writing != "" || s.copying != "" || s.terminal.runs() || s.kept
}

// Closing reads the machines again, because one can have started or stopped
// since the last read. Without an answer, the last read counts.
func (s *Session) Closing() Closing {
	s.mu.Lock()
	c := Closing{Change: s.writing, Copying: s.copying, Machines: []Ending{}}
	if s.vaultRun != "" {
		c.VaultJob, c.Change = c.Change, ""
	}
	if s.terminal.runs() {
		c.Terminal = s.terminal.id.label
	}
	if !s.kept || s.target == nil {
		s.mu.Unlock()
		return c
	}
	gen, target := s.gen, *s.target
	host, ok := s.to(target).(sleeper)
	s.mu.Unlock()
	if !ok || !host.sleeps() {
		return c
	}
	_, ids, problem := machines(host.run(s.root, closeLimit, scuro("ps", "-a", "-json")))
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

// KeepMachines keeps the host running without Desktop, until its last machine
// stops. It does nothing if closing Desktop stops no machine.
func (s *Session) KeepMachines() error {
	s.mu.Lock()
	if s.target == nil {
		s.mu.Unlock()
		return nil
	}
	host, ok := s.to(*s.target).(sleeper)
	s.mu.Unlock()
	if !ok || !host.sleeps() {
		return nil
	}
	return host.leave()
}

// leaveRunning starts a command that goes on after Desktop ends.
func leaveRunning(argv []string) error {
	cmd := command(context.Background(), argv)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
