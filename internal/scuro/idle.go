package scuro

import (
	"context"
	"os"
	"path/filepath"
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

// active counts the machines of the last read that a stop of WSL would end.
// Call it with the mutex held.
func (s *Session) active() (n int) {
	for _, id := range s.ids {
		if id.state == "running" || id.state == "paused" {
			n++
		}
	}
	return n
}

// Ending says how many machines can stop when Desktop closes, and names their
// distribution. It is 0 when WSL does not stop it.
func (s *Session) Ending() (machinesRunning int, distribution string) {
	s.mu.Lock()
	if !s.wsl || !s.kept || s.target == nil {
		s.mu.Unlock()
		return 0, ""
	}
	target, last := *s.target, s.active()
	s.mu.Unlock()
	if neverIdle(s.wslconfig) {
		return 0, ""
	}
	// A machine can have started or stopped since the last read.
	if vms, _, problem := machines(s.exec(s.root, closeLimit, target.scuro("ps", "-json"))); problem == "" {
		last = len(vms)
	}
	return last, target.Distribution
}

// KeepMachines keeps the distribution running without Desktop, until its last
// machine stops.
func (s *Session) KeepMachines() error {
	s.mu.Lock()
	target := s.target
	s.mu.Unlock()
	if target == nil {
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
