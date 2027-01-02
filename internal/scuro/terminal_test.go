package scuro

import (
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// fakeTerminal is scuro terminal -json of a test.
type fakeTerminal struct {
	*fakeStream
	typed strings.Builder
}

// terminalSession has a machine dev that allows SSH and a shell. Each terminal arrives
// in the channel.
func terminalSession(t *testing.T) (s *Session, h *fakeHost, dev string, opened chan *fakeTerminal) {
	s, h = local(t, fakeVM{Name: "dev", Label: "Tools", State: "running", Instance: "boot", Definition: "def", Ports: []int{22}, Exec: "ready"})
	h.features = []string{watchJSON, execTerminal, terminalScreen}
	h.before = func(args []string) *result {
		if args[0] != "exec" {
			return nil
		}
		r := reply(object{"schema_version": 1, "name": "dev", "ready": true})
		return &r
	}
	opened = make(chan *fakeTerminal, 9)
	s.stream = func(stop context.Context, argv []string, use streamUser) result {
		in, out := io.Pipe()
		f := &fakeTerminal{fakeStream: &fakeStream{args: argv[1:], stop: stop, out: out, end: make(chan result, 1)}}
		defer context.AfterFunc(stop, func() { out.Close() })()
		opened <- f
		use(in, &f.typed)
		in.Close()
		select {
		case r := <-f.end:
			return r
		default:
			return result{exit: 130}
		}
	}
	return s, h, ref(t, s, "dev"), opened
}

func screen(cols, rows int, lines ...string) string {
	all := []object{}
	for i, l := range lines {
		if l != "" {
			all = append(all, object{"row": i, "runs": []object{{"text": l, "cols": len(l), "fg": "2", "bold": true}}})
		}
	}
	return screenOf(object{"cols": cols, "rows": rows, "lines": all})
}

func screenOf(parts object) string {
	out := object{"schema_version": 1, "record": "screen", "cursor": object{"row": 0, "col": 1, "visible": true}, "history": 7, "back": 0, "full_screen": false}
	for k, v := range parts {
		out[k] = v
	}
	b, _ := json.Marshal(out)
	return string(b) + "\n"
}

func TestEmbeddedTerminal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _, dev, opened := terminalSession(t)
		start := s.StartTerminal(dev, false, 80, 9999)
		if start.Error != "" || start.ID == "" {
			t.Fatalf("%+v", start)
		}
		f := <-opened
		if got := strings.Join(f.args, " "); got != "terminal -json -instance boot -cols 80 -rows 200 @dev" {
			t.Fatal(got)
		}
		view := func(cursor string) TerminalView { synctest.Wait(); return s.Terminal(start.ID, cursor) }
		v := view("")
		if v.State != terminalOpening || v.Error != nil || len(v.Lines) != 0 {
			t.Fatalf("%+v", v)
		}
		f.print(screen(20, 3, "one", "two", "three"))
		v = view(v.Cursor)
		if v.State != terminalOpen || v.Cols != 20 || v.Rows != 3 || len(v.Lines) != 3 || v.At != (terminalPoint{0, 1, true}) || v.History != 7 ||
			!slices.Equal(v.Lines[2].Runs, []TerminalRun{{Text: "three", Cols: 5, FG: "2", Bold: true}}) {
			t.Fatalf("%+v", v)
		}
		// A page that was away gets each line once, in its newest form.
		f.print(screen(20, 3, "", "2a"))
		f.print(screen(20, 3, "1b", "2b"))
		next := view(v.Cursor)
		if len(next.Lines) != 2 || next.Lines[0].Runs[0].Text != "1b" || next.Lines[1].Runs[0].Text != "2b" {
			t.Fatalf("%+v", next)
		}
		if all := view(""); len(all.Lines) != 3 || all.Cursor != next.Cursor {
			t.Fatalf("%+v", all)
		}
		began := time.Now()
		if quiet := view(next.Cursor); quiet.Cursor != next.Cursor || len(quiet.Lines) != 0 || time.Since(began) != liveAnswer {
			t.Fatalf("%+v after %v", quiet, time.Since(began))
		}
		f.print(screen(10, 2, "a", "b"))
		if v = view(next.Cursor); v.Cols != 10 || v.Rows != 2 || len(v.Lines) != 2 {
			t.Fatalf("%+v", v)
		}

		// The input keeps its order, and Scuro gets only what it knows.
		for _, input := range [][]TerminalInput{
			{{Text: "ls <a> & \"b\""}, {Key: "Enter"}, {Key: "c", Ctrl: true}},
			{{Paste: "one\ntwo"}, {Scroll: -3}, {Size: &terminalSize{0, 1000}}},
		} {
			if problem := s.TypeInTerminal(start.ID, input); problem != "" {
				t.Fatal(problem)
			}
		}
		want := `{"text":"ls <a> & \"b\""}` + "\n" + `{"key":"Enter"}` + "\n" + `{"key":"c","ctrl":true}` + "\n" +
			`{"paste":"one\ntwo"}` + "\n" + `{"scroll":-3}` + "\n" + `{"size":{"cols":1,"rows":200}}` + "\n"
		if got := f.typed.String(); got != want {
			t.Errorf("got %s", got)
		}
		if problem := s.TypeInTerminal(start.ID, []TerminalInput{{Paste: strings.Repeat("x", inputLimit)}}); !strings.Contains(problem, "longer than 1024 KiB") || f.typed.String() != want {
			t.Errorf("%q", problem)
		}
		if c := s.Closing(); c.Terminal != "Tools" || c.Empty() || !s.CanEnd() {
			t.Errorf("%+v", c)
		}

		f.print(`{"schema_version":1,"record":"end","exit":3}` + "\n")
		time.Sleep(time.Second)
		v = view(v.Cursor)
		if v.State != terminalEnded || v.Message != "The shell in Tools ended with status 3." {
			t.Errorf("%+v", v)
		}
		if s.TypeInTerminal(start.ID, []TerminalInput{{Text: "x"}}) == "" || !s.Closing().Empty() {
			t.Error("an ended terminal still runs")
		}
		if again := s.Terminal(start.ID, ""); again.State != terminalEnded || len(again.Lines) != 2 {
			t.Errorf("%+v", again)
		}
		s.EndTerminal(start.ID)
		if s.Terminal(start.ID, "").Error == nil || s.terminal != nil {
			t.Error("the terminal is still there")
		}
	})
}

func TestTerminalCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, h, dev, opened := terminalSession(t)
		first := s.StartTerminal(dev, true, 80, 24)
		a := <-opened
		if !slices.Contains(a.args, "-ssh") {
			t.Fatal(a.args)
		}
		waits := make(chan TerminalView)
		go func() { waits <- s.Terminal(first.ID, s.Terminal(first.ID, "").Cursor) }()
		synctest.Wait()
		// Another one takes its place.
		second := s.StartTerminal(dev, false, 80, 24)
		b := <-opened
		if v := <-waits; v.Error == nil || a.stop.Err() == nil {
			t.Fatalf("%+v", v)
		}
		s.EndTerminal(first.ID)
		if s.TypeInTerminal(first.ID, nil) == "" || b.stop.Err() != nil {
			t.Fatal("a request for the first one acts on the second")
		}
		s.EndTerminal(second.ID)
		if b.stop.Err() == nil {
			t.Fatal("the second one goes on")
		}
		// Another host ends it, and so does nothing else, such as a hidden window.
		third := s.StartTerminal(dev, false, 80, 24)
		c := <-opened
		time.Sleep(time.Hour)
		if c.stop.Err() != nil || s.Terminal(third.ID, "").Error != nil {
			t.Fatal("the terminal ended by itself")
		}
		s.mu.Lock()
		s.reset()
		s.mu.Unlock()
		if c.stop.Err() == nil || s.Terminal(third.ID, "").Error == nil {
			t.Fatal("the terminal goes on with another host")
		}

		s, h, dev, _ = terminalSession(t)
		h.before = func(args []string) *result {
			if args[0] != "exec" {
				return nil
			}
			r := reply(object{"schema_version": 1, "name": "dev", "ready": false, "reason": "not_allowed"})
			r.exit = 1
			return &r
		}
		if r := s.StartTerminal(dev, false, 80, 24); r.ID != "" || !strings.Contains(r.Error, "turn on host commands") {
			t.Errorf("%+v", r)
		}
		h.set(func() { h.features = []string{watchJSON, execTerminal} })
		if r := s.StartTerminal(ref(t, s, "dev"), true, 80, 24); r.ID != "" || !strings.Contains(r.Error, "v0.1.0-alpha.5") {
			t.Errorf("%+v", r)
		}
	})
}

// A terminal that fails keeps its last screen and says why. Nothing starts again.
func TestTerminalFails(t *testing.T) {
	const ready = `{"schema_version":1,"record":"end","exit":`
	good := screen(4, 2, "ab", "cd")
	line := func(runs ...object) string {
		return screenOf(object{"cols": 4, "rows": 2, "lines": []object{{"row": 1, "runs": runs}}})
	}
	for name, c := range map[string]struct {
		print string
		end   result
		ssh   bool
		says  string
	}{
		"not valid JSON":     {print: good + "Warning: no\n", says: incompatible},
		"another version":    {print: good + `{"schema_version":2,"record":"end","exit":0}` + "\n", says: incompatible},
		"another record":     {print: good + `{"schema_version":1,"record":"clipboard"}` + "\n", says: incompatible},
		"a line is missing":  {print: screen(4, 2, "ab"), says: incompatible},
		"new size, no lines": {print: good + screen(5, 2, "ab"), says: incompatible},
		"too large":          {print: screen(4, 201, "ab"), says: incompatible},
		"row outside":        {print: good + screen(4, 2, "", "", "x"), says: incompatible},
		"line too long":      {print: good + line(object{"text": "abcde", "cols": 5}), says: incompatible},
		"two runs too long":  {print: good + line(object{"text": "abc", "cols": 3}, object{"text": "de", "cols": 2}), says: incompatible},
		"no width":           {print: good + line(object{"text": "a", "cols": 0}), says: incompatible},
		"text in one cell":   {print: good + line(object{"text": strings.Repeat("a", 99), "cols": 1}), says: incompatible},
		"color":              {print: good + line(object{"text": "a", "cols": 1, "fg": "red"}), says: incompatible},
		"color number":       {print: good + line(object{"text": "a", "cols": 1, "bg": "256"}), says: incompatible},
		"color code":         {print: good + line(object{"text": "a", "cols": 1, "bg": "#12345g"}), says: incompatible},
		"cursor outside":     {print: screenOf(object{"cols": 4, "rows": 2, "lines": []object{{"row": 0}, {"row": 1}}, "cursor": object{"row": 2, "col": 0}}), says: incompatible},

		"refused":       {end: result{exit: 1, stderr: "Error: SSH is not installed\n"}, says: "The terminal of Tools did not open. SSH is not installed."},
		"lost":          {print: good, end: result{problem: lostLink}, says: "The connection to the host ended. The programs in this terminal stop."},
		"stopped":       {print: good, end: result{problem: interrupted}, says: "The terminal of Tools ended. Scuro was stopped before it replied. The programs"},
		"the VM ended":  {print: good + `{"schema_version":1,"record":"end","message":"The connection to the VM ended"}` + "\n", says: "The terminal of Tools ended. The connection to the VM ended."},
		"no shell":      {print: good + ready + "127}\n", says: "The shell in Tools ended with status 127."},
		"no connection": {print: good + ready + "255}\n", ssh: true, says: "The SSH login to Tools ended with status 255."},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s, _, dev, opened := terminalSession(t)
				start := s.StartTerminal(dev, c.ssh, 4, 2)
				f := <-opened
				go func() {
					f.print(c.print)
					f.finish(c.end)
				}()
				synctest.Wait()
				if v := s.Terminal(start.ID, ""); v.State != terminalFailed || !strings.HasPrefix(v.Message, c.says) {
					t.Errorf("%s %q", v.State, v.Message)
				}
				if len(opened) > 0 {
					t.Error("it started again")
				}
			})
		})
	}
}

// Text of the machine cannot change how the rest of a line looks.
func TestTerminalText(t *testing.T) {
	for text, want := range map[string]string{
		"a b  ":                        "a b  ",
		"\x1b[31mred\x07\n":            "[31mred",
		"\u202eevil\u2066\u200b\u2028": "evil",
		"👩\u200d💻é e\u0301":            "👩\u200d💻é e\u0301",
	} {
		b, _ := json.Marshal(text)
		var got cellText
		if err := json.Unmarshal(b, &got); err != nil || string(got) != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

func TestTerminalScuro(t *testing.T) {
	for name, want := range map[string]string{"terminal": terminalEnded, "terminal-lost": terminalFailed} {
		example := readStream(t, name)
		s, _ := onExamples(t)
		web := machineRef(t, s.Overview(), "web")
		more := make(chan string)
		s.stream = func(_ context.Context, argv []string, use streamUser) result {
			if problems := differ(example.Command[1:], argv[1:]); len(problems) > 0 {
				t.Error(name, problems)
			}
			in, out := io.Pipe()
			go func() {
				for l := range more {
					io.WriteString(out, l+"\n")
				}
				out.Close()
			}()
			use(in, io.Discard)
			return result{}
		}
		start := s.StartTerminal(web, false, 30, 3)
		if start.Error != "" {
			t.Fatal(name, start.Error)
		}
		var all []TerminalView
		v := s.Terminal(start.ID, "")
		for _, l := range example.Lines {
			more <- l
			for cursor := v.Cursor; cursor == v.Cursor; {
				v = s.Terminal(start.ID, cursor)
			}
			all = append(all, v)
		}
		close(more)
		if v.State != want || v.Message == "" {
			t.Errorf("%s: %+v", name, v)
		}
		if text := all[1].Lines[0]; !text.Wraps || text.Runs[0].Text != "ann@web" || text.Runs[0].BG != "#010203" || text.Runs[4].Text != "日" || text.Runs[4].Cols != 2 {
			t.Errorf("%s: %+v", name, text)
		}
		allSet(t, all[:2], "TerminalView.Error", "TerminalView.Message", "terminalScroll.History", "terminalScroll.Back", "terminalScroll.FullScreen")
	}
}
