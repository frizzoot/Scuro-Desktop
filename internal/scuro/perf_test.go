package scuro

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestTempHostPathCachedPerGeneration(t *testing.T) {
	var wslCalls atomic.Int32
	s := NewSession(context.Background())
	s.wsl = true
	s.temp = t.TempDir()
	s.target = &Target{Kind: kindWSL, Distribution: "Ubuntu", User: "dev", UID: 1000}
	s.exec = func(_ context.Context, _ time.Duration, argv []string) result {
		if slices.Contains(argv, "wslpath") {
			wslCalls.Add(1)
			return result{stdout: []byte("/mnt/c/cache/scuro-desktop\n")}
		}
		return result{}
	}

	c, problem := s.scope()
	if problem != nil {
		t.Fatal(problem)
	}
	p1, rem1, err1 := c.share(source{text: []byte(`{"version":1}`)})
	if err1 != "" {
		t.Fatalf("first share: %s", err1)
	}
	defer rem1()
	p2, rem2, err2 := c.share(source{text: []byte(`{"version":1}`)})
	if err2 != "" {
		t.Fatalf("second share: %s", err2)
	}
	defer rem2()
	if p1 == "" || p2 == "" || p1 == p2 {
		t.Fatalf("unexpected shared paths: %q %q", p1, p2)
	}
	if got := wslCalls.Load(); got != 1 {
		t.Fatalf("expected 1 wslpath call for cached temp dir, got %d", got)
	}

	// Host reset invalidates the cached temp host path.
	s.mu.Lock()
	s.reset()
	s.target = &Target{Kind: kindWSL, Distribution: "Debian", User: "dev", UID: 1000}
	s.mu.Unlock()
	c2, _ := s.scope()
	_, rem3, err3 := c2.share(source{text: []byte(`{"version":1}`)})
	if err3 != "" {
		t.Fatalf("post-reset share: %s", err3)
	}
	defer rem3()
	if got := wslCalls.Load(); got != 2 {
		t.Fatalf("expected 2 wslpath calls after reset, got %d", got)
	}
}

func TestPrefetchConsumedOnce(t *testing.T) {
	var reads atomic.Int32
	s := NewSession(context.Background())
	s.wsl = false
	s.target = &Target{Kind: kindHere, User: "dev", UID: 1000}
	s.exec = func(_ context.Context, _ time.Duration, argv []string) result {
		if slices.Contains(argv, "version") {
			reads.Add(1)
			return result{stdout: []byte(`{"version":"v0.1.0-alpha.4"}`)}
		}
		return result{exit: 1, stderr: "Error: unavailable"}
	}

	s.Prefetch()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		ready := s.prefetched != nil
		s.mu.Unlock()
		if ready {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	v1 := s.Overview()
	if v1.Version != "v0.1.0-alpha.4" {
		t.Fatalf("prefetched overview: %+v", v1)
	}
	if got := reads.Load(); got != 1 {
		t.Fatalf("expected 1 CLI version read after consuming prefetch, got %d", got)
	}
	// Second Overview must perform a fresh read.
	v2 := s.Overview()
	if v2.Version != "v0.1.0-alpha.4" || reads.Load() != 2 {
		t.Fatalf("second overview should refresh: reads=%d view=%+v", reads.Load(), v2)
	}
}

// The window usually asks for its first view while the read is still running.
// It then has that view, and the next refresh must not return it again.
func TestPrefetchSharedIsNotKept(t *testing.T) {
	var reads atomic.Int32
	started, finish := make(chan struct{}), make(chan struct{})
	s := NewSession(context.Background())
	s.wsl = false
	s.target = &Target{Kind: kindHere, User: "dev", UID: 1000}
	s.exec = func(_ context.Context, _ time.Duration, argv []string) result {
		if slices.Contains(argv, "version") {
			if reads.Add(1) == 1 {
				close(started)
				<-finish
			}
			return result{stdout: []byte(`{"version":"v0.1.0-alpha.4"}`)}
		}
		return result{exit: 1, stderr: "Error: unavailable"}
	}

	s.Prefetch()
	<-started
	first := make(chan Overview)
	go func() { first <- s.Overview() }()
	for {
		s.mu.Lock()
		waiting := s.reading.shared
		s.mu.Unlock()
		if waiting {
			break
		}
		time.Sleep(time.Millisecond)
	}
	close(finish)
	if v := <-first; v.Version != "v0.1.0-alpha.4" || reads.Load() != 1 {
		t.Fatalf("first overview: reads=%d view=%+v", reads.Load(), v)
	}
	if s.Overview(); reads.Load() != 2 {
		t.Fatalf("the refresh returned the first view again: reads=%d", reads.Load())
	}
}
