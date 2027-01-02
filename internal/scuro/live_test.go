package scuro

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// fakeStream is a command that prints until it is stopped.
type fakeStream struct {
	args []string
	stop context.Context
	out  *io.PipeWriter
	end  chan result
}

func (f *fakeStream) print(text string) { io.WriteString(f.out, text) }

func (f *fakeStream) finish(r result) {
	f.end <- r
	f.out.Close()
}

// streams replaces the long commands of a session. Each one arrives in the
// channel of its name.
func streams(s *Session) (watch, logs chan *fakeStream) {
	watch, logs = make(chan *fakeStream, 9), make(chan *fakeStream, 9)
	s.stream = func(stop context.Context, argv []string, use streamUser) result {
		in, out := io.Pipe()
		f := &fakeStream{args: argv[1:], stop: stop, out: out, end: make(chan result, 1)}
		defer context.AfterFunc(stop, func() { out.Close() })()
		map[string]chan *fakeStream{"watch": watch, "logs": logs}[f.args[0]] <- f
		use(in, io.Discard)
		in.Close()
		select {
		case r := <-f.end:
			return r
		default:
			return result{exit: 130}
		}
	}
	return watch, logs
}

func record(kind string, parts object) string {
	out := object{"schema_version": 1, "record": kind, "at": "2026-01-01T00:00:10Z", "name": "dev", "instance": "boot"}
	for k, v := range parts {
		out[k] = v
	}
	b, _ := json.Marshal(out)
	return string(b) + "\n"
}

func open(t *testing.T, vms ...fakeVM) (*Session, *fakeHost, string, chan *fakeStream, chan *fakeStream) {
	s, h := local(t, vms...)
	h.features = []string{watchJSON, netActivity, allowRead}
	watch, logs := streams(s)
	return s, h, ref(t, s, "dev"), watch, logs
}

func TestLive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _, dev, watch, logs := open(t, dev("boot"), stopped("web"))
		for name, want := range map[string]string{ref(t, s, "web"): kindRetry, "other": kindGone} {
			if l := s.Live(name, ""); l.Error == nil || l.Error.Kind != want {
				t.Fatalf("%+v", l)
			}
		}
		l := s.Live(dev, "")
		if l.Error != nil || l.State != liveOpening || l.VM != nil {
			t.Fatalf("%+v", l)
		}
		status, log := <-watch, <-logs
		if !slices.Equal(status.args, []string{"watch", "-json", "-stdin-cancel", "-instance", "boot", "@dev"}) ||
			!slices.Equal(log.args, []string{"logs", "-f", "-stdin-cancel", "-n", "300", "-instance", "boot", "@dev"}) {
			t.Fatalf("%q %q", status.args, log.args)
		}

		// A request waits for news, and it gets all that came in the meantime.
		status.print(record("snapshot", object{"vm": object{"state": "running"}, "controls": object{"network_blocks": nil}}))
		synctest.Wait()
		status.print(record("update", object{"vm": object{"state": "paused"}}))
		synctest.Wait()
		l = s.Live(dev, l.Cursor)
		if l.State != liveOn || l.VM == nil || l.VM.State != "paused" || l.Controls == nil || l.Controls.Blocks == nil || l.Network != nil {
			t.Fatalf("%+v", l)
		}
		go func(status, log *fakeStream) {
			time.Sleep(3 * time.Second)
			status.print(record("heartbeat", nil)) // no news
			time.Sleep(3 * time.Second)
			log.print("hello\n")
		}(status, log)
		start := time.Now()
		next := s.Live(dev, l.Cursor)
		if next.Log == nil || next.Log.Text != "hello\n" || !next.Log.Replace || next.VM != nil || time.Since(start) != 6*time.Second {
			t.Fatalf("%+v after %v", next, time.Since(start))
		}
		// Without news, the answer says only that the view is still there.
		heart := func(stop context.Context, f *fakeStream) {
			for pause(stop, 5*time.Second) {
				f.print(record("heartbeat", nil))
			}
		}
		beat, quiet := context.WithCancel(t.Context())
		go heart(beat, status)
		l, start = s.Live(dev, next.Cursor), time.Now()
		if l.Cursor != next.Cursor || l.State != liveOn || l.Log != nil {
			t.Fatalf("%+v", l)
		}
		// A cursor of another view gets everything.
		if l := s.Live(dev, "9.9.9"); l.VM == nil || l.Log == nil || !l.Log.Replace {
			t.Fatalf("%+v", l)
		}
		log.print("more\n")
		synctest.Wait()
		if l = s.Live(dev, next.Cursor); l.Log == nil || *l.Log != (LiveLog{Text: "more\n"}) {
			t.Fatalf("%+v", l)
		}

		// The page left. The commands end, and a later request opens them again.
		time.Sleep(liveIdle + time.Second)
		quiet()
		if status.stop.Err() == nil || log.stop.Err() == nil {
			t.Fatal("the commands still run")
		}
		if l = s.Live(dev, l.Cursor); l.State != liveOpening {
			t.Fatalf("%+v", l)
		}
		status, log = <-watch, <-logs
		s.EndLive("other")
		if status.stop.Err() != nil {
			t.Fatal("another machine ended the view")
		}
		waiting := make(chan Live)
		go func() { waiting <- s.Live(dev, l.Cursor) }()
		synctest.Wait()
		s.EndLive(dev)
		if l := <-waiting; l.Error == nil {
			t.Fatalf("%+v", l)
		}
		if synctest.Wait(); status.stop.Err() == nil || log.stop.Err() == nil {
			t.Fatal("the commands still run")
		}

		// Another host ends it too.
		s.Live(dev, "")
		status, log = <-watch, <-logs
		s.mu.Lock()
		s.reset()
		s.mu.Unlock()
		if synctest.Wait(); status.stop.Err() == nil || log.stop.Err() == nil || s.live != nil {
			t.Fatal("the commands still run")
		}
	})
}

func TestLiveLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, h, dev, watch, logs := open(t, dev("boot"))
		s.Live(dev, "")
		status, log := <-watch, <-logs
		status.print(record("snapshot", object{"vm": object{"state": "running"}}))
		log.print("one\n")
		synctest.Wait()
		l := s.Live(dev, "")

		lost := result{exit: 1, stderr: "Error: The connection to the Scuro service was lost\n"}
		status.finish(lost)
		log.finish(lost)
		synctest.Wait()
		l = s.Live(dev, l.Cursor)
		if l.State != liveLost || l.Reason != "The connection to the Scuro service was lost" || l.LogProblem != l.Reason || l.At == 0 || l.VM != nil {
			t.Fatalf("%+v", l)
		}
		// Each try waits longer, until one has a record.
		at := time.Now()
		for _, wait := range []time.Duration{1, 2, 4, 8, 15, 15} {
			status = <-watch
			if got := time.Since(at); got != wait*time.Second {
				t.Errorf("%v, want %v s", got, wait)
			}
			at = time.Now()
			status.finish(lost)
			s.Live(dev, "") // the page is still there
		}
		status, log = <-watch, <-logs
		status.print(record("snapshot", object{"vm": object{"state": "running"}}))
		log.print("one\ntwo\n")
		synctest.Wait()
		if l = s.Live(dev, l.Cursor); l.State != liveOn || l.Reason != "" || l.LogProblem != "" || *l.Log != (LiveLog{"one\ntwo\n", true}) {
			t.Fatalf("%+v %+v", l, l.Log)
		}

		// Scuro is silent, then it prints something else, then the machine has a new boot.
		time.Sleep(liveSilence)
		if synctest.Wait(); status.stop.Err() == nil {
			t.Fatal("a silent command goes on")
		}
		if l = s.Live(dev, l.Cursor); l.State != liveLost || l.Reason != "Scuro does not answer." {
			t.Fatalf("%+v", l)
		}
		status = <-watch
		status.print(strings.Replace(record("snapshot", nil), `"boot"`, `"other"`, 1))
		synctest.Wait()
		if l = s.Live(dev, l.Cursor); l.State != liveLost || l.Reason != incompatible {
			t.Fatalf("%+v", l)
		}
		h.set(func() { h.vms[0].Instance = "next" })
		status = <-watch
		status.finish(fail("dev has restarted"))
		synctest.Wait()
		if l = s.Live(dev, l.Cursor); l.State != liveEnded || !l.Again || l.Reason != "" {
			t.Fatalf("%+v", l)
		}
		if log.stop.Err() != nil {
			t.Fatal("the log has no time for its last lines")
		}
		time.Sleep(time.Minute)
		if log.stop.Err() == nil || len(watch) != 0 || len(logs) != 0 {
			t.Fatal("the commands go on after the end")
		}
	})
}

// A log without text prints nothing after a new connection. Its earlier problem
// still ends, but only when the new command has run for some time.
func TestLiveLogWorksAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _, dev, watch, logs := open(t, dev("boot"))
		s.Live(dev, "")
		status := <-watch
		status.print(record("snapshot", object{"vm": object{"state": "running"}}))
		for range 2 {
			(<-logs).finish(result{exit: 1, stderr: "Error: The log cannot be read\n"})
			time.Sleep(liveRetryMost / 4)
			synctest.Wait()
			if l := s.Live(dev, ""); l.LogProblem != "The log cannot be read" || l.State != liveOn {
				t.Fatalf("%+v", l)
			}
		}
		<-logs
		time.Sleep(liveLogWorks)
		synctest.Wait()
		if l := s.Live(dev, ""); l.LogProblem != "" || l.State != liveOn {
			t.Fatalf("%+v", l)
		}
	})
}

// An ended machine keeps its last values until the page leaves.
func TestLiveEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _, dev, watch, logs := open(t, dev("boot"))
		s.Live(dev, "")
		status, log := <-watch, <-logs
		status.print(record("snapshot", object{"vm": object{"state": "running"}}))
		status.print(record("end", object{"vm": object{"state": "stopped"}, "end": object{"reason": "stopped"}}))
		log.print("Power down\n")
		log.finish(result{})
		synctest.Wait()
		l := s.Live(dev, "")
		if l.State != liveEnded || l.Again || l.VM.State != "stopped" || l.Log.Text != "Power down\n" || l.LogProblem != "" {
			t.Fatalf("%+v", l)
		}
		if again := s.Live(dev, l.Cursor); again.State != liveEnded || again.Cursor != l.Cursor {
			t.Fatalf("%+v", again)
		}
		if len(watch) != 0 || len(logs) != 0 {
			t.Fatal("a command started again")
		}
	})
}

func TestLiveNetwork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _, dev, watch, _ := open(t, dev("boot"))
		s.Live(dev, "")
		status := <-watch
		at := "2026-01-01T00:00:10Z"
		network := func(sites ...string) object {
			entries := []object{}
			for _, host := range sites {
				entries = append(entries, object{"host": host, "port": 443, "kind": "refused", "code": "no_rule", "count": 1, "last_seen": at, "can_allow_read": true})
			}
			entries = append(entries, object{"host": "api.example.com", "port": 443, "kind": "opened", "code": "opened", "count": 1, "last_seen": at})
			return object{"network": object{"instance": "boot", "since": at, "entries": entries, "refused": []object{
				{"code": "denied", "kind": "egress", "at": 9, "dest": "files.example.org:443", "reason": "No rule"},
				{"code": "denied", "kind": "route", "at": 9, "dest": "db:5432", "reason": "No route to this VM"},
				{"code": "connect_failed", "kind": "route", "at": 8, "dest": "web:80", "reason": "No answer"},
				{"code": "denied", "kind": "route", "at": 7, "dest": "db:5432", "reason": "No route to this VM"},
			}}}
		}
		status.print(record("snapshot", network("files.example.org")))
		synctest.Wait()
		rows := s.Live(dev, "").Network.Rows
		if len(rows) != 4 || !rows[0].Read || rows[1].Block || rows[1].Tone != "ok" ||
			rows[2] != (NetworkActivityRow{Dest: "db:5432", Result: "No route to this VM", Tone: "warning", Count: 2, Last: 9}) || rows[3].Tone != "error" {
			t.Fatalf("%+v", rows)
		}
		stale := "no longer current"
		review := func(r NetworkActivityRow) bool { return !strings.Contains(s.ReviewRule(r.Site, "read").Error, stale) }
		if !review(rows[0]) || review(rows[1]) || review(rows[2]) {
			t.Fatal("only a blocked site has a review")
		}
		// The page can keep a row on screen that Scuro has removed since.
		status.print(record("update", network("other.example.org")))
		synctest.Wait()
		if !review(rows[0]) {
			t.Fatal("the review of a row on screen is gone")
		}
		many := make([]string, sitesKept)
		for i := range many {
			many[i] = fmt.Sprintf("host-%d.example.org", i)
		}
		status.print(record("update", network(many...)))
		synctest.Wait()
		if review(rows[0]) || len(s.live.sites) > sitesKept+1 {
			t.Fatalf("%d sites are kept", len(s.live.sites))
		}
		s.EndLive(dev)
	})
}

func TestTail(t *testing.T) {
	read := func(chunks ...string) string {
		var l tail
		for _, c := range chunks {
			l.add([]byte(c))
		}
		return string(l.text)
	}
	for text, want := range map[string]string{
		"one\r\ntwo\r\r\n":                          "one\ntwo\n",
		"\x1b[1;32mok\x1b[0m done\x1b[K\n":          "ok done\n",
		"\x1b]0;title\aafter\n":                     "after\n",
		"\x1b]8;;https://x.example\x1b\\link\n":     "link\n",
		"\x1bPq hidden \x1b\\shown \x1b(B\x1b=x\n":  "shown x\n",
		"\x1b]never closed\nthe next line\n":        "\nthe next line\n",
		" 10%\r 20%\rdone\n":                        " 10%\n 20%\ndone\n",
		"a\x00b\x07c\x7f\u009b1mtab\tend\u202eno\n": "abc1mtab\tend no\n",
		"bad \xff byte\n":                           "bad \ufffd byte\n",
	} {
		if got := read(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
		// A read can end anywhere.
		var single []string
		for i := range len(text) {
			single = append(single, text[i:i+1])
		}
		if got := read(single...); got != want {
			t.Errorf("%q in single bytes: %q, want %q", text, got, want)
		}
	}

	var l tail
	if l.since(-1) != nil {
		t.Error("text without a log")
	}
	l.add([]byte("first\n"))
	at := l.end
	for i := range 20000 {
		l.add(fmt.Appendf(nil, "line %d é\n", i))
	}
	if text := string(l.text); len(text) > logKeep || len(text) < logKeep/4 || !strings.HasPrefix(text, "line ") || !strings.HasSuffix(text, "line 19999 é\n") {
		t.Errorf("%d bytes: %.20q", len(l.text), l.text)
	}
	if r := l.since(at); r == nil || !r.Replace {
		t.Error("text is missing, but the page does not know it")
	}
	at = l.end
	l.add([]byte("last\n"))
	if r := l.since(at); r == nil || r.Replace || r.Text != "last\n" {
		t.Errorf("%+v", r)
	}
	at = l.end
	l.restart()
	l.add([]byte("again\n"))
	if r := l.since(at); r == nil || !r.Replace || r.Text != "again\n" {
		t.Errorf("%+v", r)
	}
	l.add([]byte(strings.Repeat("é", logKeep)))
	if len(l.text) > logKeep || bytes.ContainsRune(l.text, '\ufffd') {
		t.Errorf("one long line: %d bytes", len(l.text))
	}
}

// streamExample is a real reply of Scuro that comes line by line.
type streamExample struct {
	Command []string
	Lines   []string
}

func readStream(t *testing.T, name string) (e streamExample) {
	t.Helper()
	var file struct {
		Command []string          `json:"command"`
		Lines   []json.RawMessage `json:"lines"`
	}
	b, err := os.ReadFile(filepath.Join("testdata", "scuro", name+".json"))
	if err != nil || json.Unmarshal(b, &file) != nil {
		t.Fatal(name, err)
	}
	e.Command = file.Command
	for _, l := range file.Lines {
		var one bytes.Buffer
		if err := json.Compact(&one, l); err != nil {
			t.Fatal(name, err)
		}
		e.Lines = append(e.Lines, one.String())
	}
	return e
}

func TestLiveScuro(t *testing.T) {
	example := readStream(t, "watch")
	s, _ := onExamples(t)
	web := machineRef(t, s.Overview(), "web")
	lines := make(chan string, len(example.Lines))
	s.stream = func(stop context.Context, argv []string, use streamUser) result {
		if argv[1] == "watch" {
			if problems := differ(example.Command[1:], argv[1:]); !slices.Equal(problems, []string{"new -stdin-cancel"}) {
				t.Error(problems)
			}
			in, out := io.Pipe()
			go func() {
				for l := range lines {
					io.WriteString(out, l+"\n")
				}
				out.Close()
			}()
			use(in, io.Discard)
			return result{}
		}
		<-stop.Done()
		return result{exit: 130}
	}
	l := s.Live(web, "")
	next := func(i int) Live {
		lines <- example.Lines[i]
		for cursor := l.Cursor; cursor == l.Cursor; {
			l = s.Live(web, cursor)
		}
		return l
	}
	if next(0); l.Error != nil || l.State != liveOn || l.Use.Used != nil || l.Use.Reason != "waiting" || len(l.Network.Rows) != 4 || *l.Budget.Counters[0].Used != 12582912 {
		t.Fatalf("%+v", l)
	}
	allSet(t, *l.Network, "NetworkActivity.Error", "NetworkActivity.Missing", "NetworkActivityRow.Request", "NetworkActivityRow.Full", "NetworkActivityRow.Block")
	allSet(t, *l.Budget)
	if c := s.ReviewRule(l.Network.Rows[0].Site, "read"); c.Error != "" || c.Rule != "files.example.org:443" {
		t.Errorf("%+v", c)
	}
	if next(1); l.VM.Health != "ok" || l.Network != nil {
		t.Errorf("%+v", l)
	}
	allSet(t, *l.Use, "LiveUse.Reason")
	if next(2); l.VM.State != "unavailable" || l.VM.Reason == "" || l.Budget.State != "unknown" || l.Budget.Counters[0].Used != nil || !slices.Contains(l.Controls.Blocks, "vm") {
		t.Errorf("%+v", l)
	}
	allSet(t, *l.Controls)
	lines <- example.Lines[3]
	if next(4); l.State != liveEnded || !l.Again {
		t.Errorf("%+v", l)
	}
	close(lines)
}
