package scuro

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// quietLink is a connection to a host that says that it is ready, and then does
// only what host does.
func quietLink(t *testing.T, host func(in io.Reader)) *link {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	killed := make(chan struct{})
	kill := sync.OnceFunc(func() { inR.Close(); outW.Close(); close(killed) })
	go func() {
		io.WriteString(outW, `{"schema_version":1,"record":"ready","user":"ann","uid":1000}`+"\n")
		host(inR)
	}()
	l, _, ok := connectLink(&pipe{inW, outR, func() (string, int) { <-killed; return "", 255 }, kill})
	if !ok {
		t.Fatal("no connection")
	}
	return l
}

// after runs what in the background, and tells how long it takes.
func after(what func() result) chan time.Duration {
	took := make(chan time.Duration, 1)
	at := time.Now()
	go func() {
		what()
		took <- time.Since(at)
	}()
	return took
}

// A host that stops reading holds up no request longer than its limit. Only what it
// can have read has an unknown end.
func TestLinkStopsReading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := quietLink(t, func(in io.Reader) { in.Read(make([]byte, 1)) })
		at := time.Now()
		if r := l.run(t.Context(), 40*time.Millisecond, []string{"stop"}, true); r.problem == "" || r.unstarted || time.Since(at) != 40*time.Millisecond {
			t.Errorf("the request on its way: %+v after %v", r, time.Since(at))
		}
		at = time.Now()
		if r := l.run(t.Context(), 40*time.Millisecond, []string{"start"}, true); r.problem == "" || !r.unstarted || time.Since(at) != 40*time.Millisecond {
			t.Errorf("a request in the queue: %+v after %v", r, time.Since(at))
		}
		stop, cancel := context.WithCancel(t.Context())
		time.AfterFunc(time.Second, cancel)
		at = time.Now()
		if r := l.stream(stop, []string{"watch"}, func(out io.Reader, _ io.Writer) { io.Copy(io.Discard, out) }); !r.unstarted || time.Since(at) != time.Second {
			t.Errorf("a stream in the queue: %+v after %v", r, time.Since(at))
		}
		if _, _, problem := l.store(stop, sessionRequest{Folder: true}); problem == "" {
			t.Error("a folder on this host")
		}
		for range queueLimit {
			l.begin(sessionRequest{Run: []string{"report"}}, nil)
		}
		if c, problem := l.begin(sessionRequest{Run: []string{"report"}}, nil); c != nil || problem == "" {
			t.Error("the queue has no limit")
		}

		// What still waits ends with the connection.
		if !l.alive() {
			t.Fatal("the connection ended too early")
		}
		<-l.ended
		if took := time.Since(at); took > linkGrace || l.alive() {
			t.Errorf("the connection ended after %v", took)
		}
		if r := l.run(t.Context(), time.Hour, []string{"start"}, true); !r.unstarted {
			t.Errorf("after the end: %+v", r)
		}
	})
}

// What a user types waits for the host, keeps its order and ends with the connection.
func TestLinkInputWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const parts = 3 * queueLimit
		var typed strings.Builder
		more, pause := make(chan struct{}), parts/3
		l := quietLink(t, func(in io.Reader) {
			for lines := bufio.NewScanner(in); lines.Scan(); {
				var q sessionRequest
				if json.Unmarshal(lines.Bytes(), &q); len(q.Data) == 0 {
					continue
				}
				if typed.Write(q.Data); typed.Len() == pause {
					<-more
				}
			}
		})
		want := ""
		r := l.stream(t.Context(), []string{"terminal"}, func(_ io.Reader, in io.Writer) {
			time.AfterFunc(time.Second, func() { close(more) })
			at := time.Now()
			for i := range parts {
				text := string(rune('a' + i%26))
				if n, err := in.Write([]byte(text)); n != 1 || err != nil {
					t.Fatalf("%d: %d %v", i, n, err)
				}
				want += text
			}
			if took := time.Since(at); took != time.Second {
				t.Errorf("the queue has no limit for input: %v", took)
			}
			synctest.Wait()
			if typed.String() != want {
				t.Errorf("got %q", typed.String())
			}

			more, pause = make(chan struct{}), typed.Len()+1
			at = time.Now()
			for err := error(nil); err == nil; {
				_, err = in.Write([]byte("x"))
			}
			if took := time.Since(at); took != linkGrace {
				t.Errorf("the input ended after %v", took)
			}
			close(more)
		})
		if r.problem != lostLink || r.unstarted {
			t.Errorf("%+v", r)
		}
		<-l.ended
	})
}

// The same for a host that reads each request and answers none.
func TestLinkStopsAnswering(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var got []string
		l := quietLink(t, func(in io.Reader) {
			for lines := bufio.NewScanner(in); lines.Scan(); {
				got = append(got, lines.Text())
			}
		})
		kept := after(func() result { return l.run(context.WithoutCancel(t.Context()), 2*time.Minute, []string{"stop"}, true) })
		read := after(func() result { return l.run(t.Context(), time.Hour, []string{"report"}, false) })
		stop, cancel := context.WithCancel(t.Context())
		time.AfterFunc(time.Second, cancel)
		at := time.Now()
		if r := l.stream(stop, []string{"watch"}, func(out io.Reader, _ io.Writer) { io.Copy(io.Discard, out) }); r.problem != lostLink || r.unstarted || time.Since(at) != time.Second+stopWait+linkGrace {
			t.Errorf("a stream: %+v after %v", r, time.Since(at))
		}
		synctest.Wait()
		if l.alive() {
			t.Error("the next request uses the same connection")
		}
		// A command that changes something keeps the connection for its own time.
		select {
		case <-l.ended:
			t.Error("the connection ended before the command that was kept")
		default:
		}
		if took := <-kept; took != 2*time.Minute {
			t.Errorf("the command that was kept ended after %v", took)
		}
		<-l.ended
		if took := <-read; took > 2*time.Minute+2*linkGrace {
			t.Errorf("a read ended after %v", took)
		}
		synctest.Wait()
		if all := strings.Join(got, "\n"); strings.Count(all, `"stop"`) != 1 {
			t.Errorf("the host got\n%s", all)
		}
	})
}

// Another host works at once when the selected one stops to answer, and nothing of
// the first one stays.
func TestRemoteStopsAnswering(t *testing.T) {
	for name, silence := range map[string]func(*sshServer){
		"reads no request": func(h *sshServer) { h.stuck = make(chan struct{}) },
		"answers none":     func(h *sshServer) { h.deaf = true },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s, f := remoteSession(t)
				s.Select(kindSSH, "One")
				one, dev := f.hosts["192.0.2.1"], ref(t, s, "dev")
				s.mu.Lock()
				c := s.bound()
				s.mu.Unlock()
				stop, cancel := context.WithCancel(t.Context())
				live := after(func() result {
					return c.route.stream(stop, scuro("forever"), func(out io.Reader, _ io.Writer) { io.Copy(io.Discard, out) })
				})
				synctest.Wait()
				one.set(func() { silence(one) })
				before := one.count("stop")

				out := s.Change(dev, Stop)
				if out.Status == done {
					t.Errorf("%+v", out)
				}
				time.AfterFunc(time.Second, cancel)
				if sent := c.route.(*remote).send(stop, nil, 0); sent.problem == "" {
					t.Errorf("%+v", sent)
				}
				at := time.Now()
				if sel := s.Select(kindSSH, "Two"); sel.Error != nil || sel.Notice != "" {
					t.Errorf("%+v", sel)
				}
				if v := s.Overview(); v.Version == "" || v.Target.Name != "Two" || time.Since(at) > time.Second {
					t.Errorf("%+v after %v", v, time.Since(at))
				}
				if took := <-live; took > writeWait+stopWait+3*linkGrace {
					t.Errorf("Live View ended after %v", took)
				}
				if one.stuck != nil {
					close(one.stuck)
				}
				<-one.pipes[0].end
				if n := one.count("stop") - before; n > 1 {
					t.Errorf("the change was sent %d times", n)
				}
				s.mu.Lock()
				s.reset() // and the connection to the second host
				s.mu.Unlock()
				time.Sleep(time.Hour)
			})
		})
	}
}
