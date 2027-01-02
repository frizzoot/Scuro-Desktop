package scuro

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// A terminal in Live View. "scuro terminal -json" reads the control sequences of
// the machine on the host, and sends lines of text with styles. So the page shows
// text, and the machine cannot do anything else with it. This file checks each
// line and keeps the newest screen. So a page that reads slowly holds nothing up.

// terminalScreen is the feature of a Scuro that has this command.
const terminalScreen = "terminal.screen"

const (
	// The largest terminal of Scuro.
	mostCols = 500
	mostRows = 200
	// screenLimit is for one record: the largest screen, with a color for each cell.
	screenLimit = 16 << 20
	// inputLimit is the longest line that Scuro reads.
	inputLimit = 1 << 20
	// marksLimit is for the combining marks of one cell, in bytes.
	marksLimit = 20
	// shortShell is how long a shell lasts at least when somebody used it. One that
	// ends earlier, and not with status 0, did not start.
	shortShell = 2 * time.Second
)

// The states of a terminal.
const (
	terminalOpening = "opening" // no screen yet
	terminalOpen    = "open"
	terminalEnded   = "ended"
	terminalFailed  = "failed" // it ended, and its last screen can say why
)

// TerminalStart is the result of a request for a terminal in Live View.
type TerminalStart struct {
	ShellLaunch
	ID string `json:"id"`
}

// TerminalView is what changed in a terminal since the cursor of the request.
type TerminalView struct {
	// Error: this terminal is gone.
	Error   *Problem `json:"error"`
	Cursor  string   `json:"cursor"`
	State   string   `json:"state"`
	Message string   `json:"message"` // how it ended
	terminalSize
	// Lines are all lines after a new size, and otherwise those that changed.
	Lines []TerminalLine `json:"lines"`
	At    terminalPoint  `json:"at"` // where the program writes
	terminalScroll
}

type terminalSize struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

type terminalPoint struct {
	Row     int  `json:"row"`
	Col     int  `json:"col"`
	Visible bool `json:"visible"`
}

type terminalScroll struct {
	History    int  `json:"history"`     // the lines above the screen that are kept
	Back       int  `json:"back"`        // how many lines the view is above the newest
	FullScreen bool `json:"full_screen"` // the program uses the whole screen
}

type TerminalLine struct {
	Row   int           `json:"row"`
	Runs  []TerminalRun `json:"runs"`
	Wraps bool          `json:"wraps"` // the text goes on in the next line
}

// TerminalRun is a part of a line with one style.
type TerminalRun struct {
	Text      cellText  `json:"text"`
	Cols      int       `json:"cols"`
	FG        cellColor `json:"fg"`
	BG        cellColor `json:"bg"`
	Bold      bool      `json:"bold,omitempty"`
	Dim       bool      `json:"dim,omitempty"`
	Italic    bool      `json:"italic,omitempty"`
	Underline bool      `json:"underline,omitempty"`
	Inverse   bool      `json:"inverse,omitempty"`
	Strike    bool      `json:"strike,omitempty"`
}

// cellText is text of a machine. Nothing in it can change how the page shows the
// rest of the line.
type cellText string

func (s *cellText) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*s = cellText(strings.Map(func(r rune) rune {
		const joiner = 0x200d // a part of some emoji
		if r != joiner && unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return r
	}, value))
	return nil
}

// cellColor is "" for the color of the page, a number of the terminal palette, or
// #rrggbb.
type cellColor string

var colorForm = regexp.MustCompile(`^(#[0-9a-f]{6}|[0-9]{1,3})?$`)

func (c cellColor) valid() bool {
	n, err := strconv.Atoi(string(c))
	return colorForm.MatchString(string(c)) && (err != nil || n < 256)
}

// terminalRecord is one line of scuro terminal -json.
type terminalRecord struct {
	Schema int    `json:"schema_version"`
	Record string `json:"record"`
	terminalSize
	Lines []TerminalLine `json:"lines"`
	At    *terminalPoint `json:"cursor"`
	terminalScroll

	Exit    *int        `json:"exit"`
	Message displayText `json:"message"`
}

// valid reports whether the record is a screen that fits on the last one.
func (r terminalRecord) valid(last terminalSize) bool {
	if r.Cols < 1 || r.Cols > mostCols || r.Rows < 1 || r.Rows > mostRows || r.At == nil ||
		r.At.Row < 0 || r.At.Row >= r.Rows || r.At.Col < 0 || r.At.Col > r.Cols || r.History < 0 || r.Back < 0 {
		return false
	}
	next := 0
	for _, l := range r.Lines {
		if l.Row < next || l.Row >= r.Rows || l.Row != next && r.terminalSize != last {
			return false
		}
		next = l.Row + 1
		left := r.Cols
		for _, run := range l.Runs {
			if run.Cols < 1 || run.Cols > left || len(run.Text) > run.Cols*(utf8.UTFMax+marksLimit) || !run.FG.valid() || !run.BG.valid() {
				return false
			}
			left -= run.Cols
		}
	}
	return r.terminalSize == last || next == r.Rows
}

// terminal is the terminal in Live View. There is one at a time, and it ends with
// the view. The mutex of the session guards the fields from news on.
type terminal struct {
	num  int
	c    scope
	id   identity
	ssh  bool
	ctx  context.Context
	stop context.CancelFunc

	ready   chan struct{} // closed when in is there, or never comes
	writing sync.Mutex    // for in, so that the input keeps its order
	in      io.Writer

	news    news
	state   string
	message string
	opened  time.Time // the first screen
	size    terminalSize
	lines   []part[TerminalLine]
	at      terminalPoint
	scroll  terminalScroll
}

// runs reports whether programs of a terminal can run. Call it with the mutex held.
func (t *terminal) runs() bool {
	return t != nil && (t.state == terminalOpening || t.state == terminalOpen)
}

// StartTerminal opens a terminal in this boot for Live View: a shell through the
// guest agent, or a login with SSH. Desktop never uses one in place of the other.
// The terminal takes the place of the last one.
func (s *Session) StartTerminal(ref string, ssh bool, cols, rows int) TerminalStart {
	c, id, problem := s.lookup(ref)
	if problem != nil {
		return TerminalStart{ShellLaunch: noShell(problem.Message)}
	}
	switch {
	case !slices.Contains(id.actions, Embed):
		return TerminalStart{ShellLaunch: noShell("A terminal in Live View needs a running machine, and Scuro v0.1.0-alpha.5 on the host.")}
	case ssh && !slices.Contains(id.actions, Terminal):
		return TerminalStart{ShellLaunch: noShell("SSH is not available for " + id.label + ".")}
	case !ssh:
		if answer := c.askShell(id); answer.Error != "" {
			return TerminalStart{ShellLaunch: answer}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen != c.gen {
		return TerminalStart{ShellLaunch: noShell(anotherHost().Message)}
	}
	if s.terminal != nil {
		s.terminal.stop()
	}
	s.terminals++
	t := &terminal{num: s.terminals, c: c, id: id, ssh: ssh, ready: make(chan struct{}), news: newNews(), state: terminalOpening}
	t.ctx, t.stop = context.WithCancel(c.ctx)
	s.terminal = t
	go t.run(terminalSize{min(max(cols, 1), mostCols), min(max(rows, 1), mostRows)})
	return TerminalStart{ID: strconv.Itoa(t.num)}
}

// terminalOf returns the terminal with this ID, or nil. Call it with the mutex held.
func (s *Session) terminalOf(id string) *terminal {
	if t := s.terminal; t != nil && strconv.Itoa(t.num) == id {
		return t
	}
	return nil
}

// Terminal returns what changed on the screen since the cursor, and waits for it.
// An empty cursor asks for everything.
func (s *Session) Terminal(id, cursor string) TerminalView {
	gone := TerminalView{Error: &Problem{kindGone, "This terminal is closed."}}
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.terminalOf(id)
	if t == nil {
		return gone
	}
	var out TerminalView
	open := s.await(t.ctx, &t.news, func() (changed bool) {
		out, changed = t.since(cursor)
		return changed
	})
	if !open {
		return gone
	}
	return out
}

// EndTerminal closes the terminal, which ends its programs.
func (s *Session) EndTerminal(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.terminalOf(id); t != nil {
		t.stop()
		s.terminal = nil
	}
}

func (t *terminal) since(cursor string) (TerminalView, bool) {
	rev, _ := strconv.Atoi(cursor)
	out := TerminalView{Cursor: strconv.Itoa(t.news.rev), State: t.state, Message: t.message, terminalSize: t.size, Lines: []TerminalLine{}, At: t.at, terminalScroll: t.scroll}
	for _, l := range t.lines {
		if line := l.since(rev); line != nil {
			out.Lines = append(out.Lines, *line)
		}
	}
	return out, rev != t.news.rev
}

func (t *terminal) update(change func(rev int)) {
	t.c.s.mu.Lock()
	defer t.c.s.mu.Unlock()
	change(t.news.rev + 1)
	t.news.next()
}

// run follows the terminal until its program or Live View ends. Nothing starts a
// program again.
func (t *terminal) run(size terminalSize) {
	args := []string{"terminal", "-json", "-instance", t.id.boot, "-cols", strconv.Itoa(size.Cols), "-rows", strconv.Itoa(size.Rows)}
	if t.ssh {
		args = append(args, "-ssh")
	}
	var end *terminalRecord
	bad := false
	r := t.c.route.stream(t.ctx, scuro(append(args, "@"+t.id.name)...), func(out io.Reader, in io.Writer) {
		t.in = in
		close(t.ready)
		lines := bufio.NewScanner(out)
		lines.Buffer(nil, screenLimit)
		for end == nil && lines.Scan() {
			var rec terminalRecord
			bad = json.Unmarshal(lines.Bytes(), &rec) != nil || rec.Schema != 1
			switch {
			case bad:
			case rec.Record == "end":
				end = &rec
			default:
				bad = rec.Record != "screen" || !t.show(rec)
			}
			if bad {
				return
			}
		}
		bad = lines.Err() != nil && t.ctx.Err() == nil
	})
	if t.in == nil {
		close(t.ready)
	}
	if t.ctx.Err() != nil {
		return
	}
	t.update(func(int) {
		t.state, t.message = t.ended(r, end, bad)
	})
}

// show puts a record on the screen.
func (t *terminal) show(rec terminalRecord) bool {
	ok := true
	t.update(func(rev int) {
		if ok = rec.valid(t.size); !ok {
			return
		}
		if t.state == terminalOpening {
			t.state, t.opened = terminalOpen, time.Now()
		}
		if t.size != rec.terminalSize {
			t.size, t.lines = rec.terminalSize, make([]part[TerminalLine], rec.Rows)
		}
		for _, l := range rec.Lines {
			if l.Runs == nil {
				l.Runs = []TerminalRun{}
			}
			t.lines[l.Row].set(rev, &l)
		}
		t.at, t.scroll = *rec.At, rec.terminalScroll
	})
	return ok
}

// ended says how the terminal ended. It is a failure if the last screen or the
// message can have something that the user has to know. Call it with the mutex held.
func (t *terminal) ended(r result, end *terminalRecord, bad bool) (state, message string) {
	const stopped = " The programs in this terminal stop. Desktop cannot confirm that they have."
	name := t.id.label
	sentence := func(text string) string {
		if text == "" || strings.ContainsAny(text[len(text)-1:], ".:?!") {
			return text
		}
		return text + "."
	}
	switch {
	case bad:
		return terminalFailed, incompatible
	case end == nil && r.problem == lostLink:
		return terminalFailed, "The connection to the host ended." + stopped
	case end == nil && t.state == terminalOpening:
		return terminalFailed, "The terminal of " + name + " did not open. " + sentence(r.failure())
	case end == nil:
		return terminalFailed, "The terminal of " + name + " ended. " + sentence(r.failure()) + stopped
	case end.Exit == nil:
		return terminalFailed, "The terminal of " + name + " ended. " + sentence(string(end.Message))
	}
	message = "The shell in " + name + " ended"
	if t.ssh {
		message = "The SSH login to " + name + " ended"
	}
	if exit := *end.Exit; exit != 0 {
		message += " with status " + strconv.Itoa(exit)
		if t.ssh && exit == 255 || time.Since(t.opened) < shortShell {
			return terminalFailed, message + "."
		}
	}
	return terminalEnded, message + "."
}

// TerminalInput is one action of the user. Only one of its parts is used. Scuro
// turns it into what the program in the terminal expects.
type TerminalInput struct {
	Text  string `json:"text,omitempty"`
	Paste string `json:"paste,omitempty"`

	Key   string `json:"key,omitempty"` // as in the key events of a browser
	Ctrl  bool   `json:"ctrl,omitempty"`
	Alt   bool   `json:"alt,omitempty"`
	Shift bool   `json:"shift,omitempty"`

	Scroll int           `json:"scroll,omitempty"` // to earlier lines, or to later ones if negative
	Size   *terminalSize `json:"size,omitempty"`
}

// TypeInTerminal sends what the user did, in this order. It returns why not, or "".
// The page sends the next input after this one, because calls can overtake each other.
func (s *Session) TypeInTerminal(id string, input []TerminalInput) string {
	s.mu.Lock()
	t := s.terminalOf(id)
	if !t.runs() {
		s.mu.Unlock()
		return "This terminal is closed."
	}
	s.mu.Unlock()
	var lines bytes.Buffer
	enc := json.NewEncoder(&lines)
	enc.SetEscapeHTML(false) // these characters would need more room
	for _, i := range input {
		if i.Size != nil {
			i.Size = &terminalSize{min(max(i.Size.Cols, 1), mostCols), min(max(i.Size.Rows, 1), mostRows)}
		}
		at := lines.Len()
		if enc.Encode(i) != nil || lines.Len()-at > inputLimit {
			return fmt.Sprintf("The text is longer than %d KiB. Nothing was sent.", inputLimit>>10)
		}
	}
	select {
	case <-t.ready:
	case <-t.ctx.Done():
		return "This terminal is closed."
	}
	t.writing.Lock()
	defer t.writing.Unlock()
	if t.in == nil {
		return "This terminal is closed."
	}
	if _, err := t.in.Write(lines.Bytes()); err != nil {
		return "This terminal is closed." // run says why
	}
	return ""
}
