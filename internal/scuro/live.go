package scuro

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Live View shows one boot of a machine while it changes. Two commands of Scuro
// supply it: scuro watch -json and scuro logs -f. Each runs once, for as long
// as the view is open. This file keeps the newest of each part and the end of
// the log. So a page that reads slowly holds nothing up, and it misses no state.

// watchJSON is the feature of a Scuro with a live status.
const watchJSON = "watch.json"

const (
	// liveAnswer is how long a request of the page waits for news.
	liveAnswer = 20 * time.Second
	// liveIdle ends a view that the page does not ask for any more.
	liveIdle = 30 * time.Second
	// liveSilence is the longest time without a record. Scuro sends one each
	// five seconds, also when nothing changes.
	liveSilence = 20 * time.Second
	// The wait before a command that ended runs again. It doubles each time.
	liveRetry     = time.Second
	liveRetryMost = 15 * time.Second
	// liveLastLines is how long the log goes on after the machine has ended.
	liveLastLines = 3 * time.Second
	// liveLogWorks is how long a new log command must run before an earlier
	// problem with the log counts as solved, also if the log has no new text.
	liveLogWorks = 5 * time.Second

	recordLimit = 1 << 20   // of one record
	logKeep     = 128 << 10 // the most text of the log
	logBegin    = "300"     // the lines to begin with
	sitesKept   = 512       // the destinations that ReviewRule can still review
)

// The states of Live View.
const (
	liveOpening = "opening" // no record yet
	liveOn      = "live"
	liveLost    = "lost" // the connection ended, and Desktop tries again
	liveEnded   = "ended"
)

// Live is what changed since the cursor of the request. A part that did not
// change is null, and the page keeps the one that it has.
type Live struct {
	// Error: there is no live status for this machine.
	Error  *Problem `json:"error"`
	Cursor string   `json:"cursor"`
	State  string   `json:"state"`
	Reason string   `json:"reason"` // why the connection is lost
	At     int64    `json:"at"`     // the time of the last record
	// Again: this boot ended, and the machine has started again since.
	Again bool `json:"again"`

	VM       *LiveVM          `json:"vm"`
	Use      *LiveUse         `json:"use"`
	Network  *NetworkActivity `json:"network"`
	Budget   *LiveBudget      `json:"budget"`
	Controls *LiveControls    `json:"controls"`
	Log      *LiveLog         `json:"log"`
	// LogProblem says why the log does not go on.
	LogProblem string `json:"log_problem"`
}

// LiveVM is the state of the machine. It has more states than the list:
// stopping, and unavailable with a reason.
type LiveVM struct {
	State  displayText `json:"state"`
	Reason displayText `json:"reason"`
	Health displayText `json:"health"`
}

// LiveUse is what the machine has from its policy, and what its guest measured.
// Used is null without a measurement, and Reason is the word of Scuro for why.
type LiveUse struct {
	Allocated struct {
		CPUs    int `json:"vcpus"`
		Memory  int `json:"memory_mib"`
		Scratch int `json:"scratch_mib"`
		Vault   int `json:"vault_mib"`
	} `json:"allocated"`
	Used *struct {
		CPU          *int  `json:"cpu_percent"` // of all CPUs together
		Memory       int64 `json:"memory_mib"`
		MemoryTotal  int64 `json:"memory_total_mib"`
		Scratch      int64 `json:"scratch_mib"`
		ScratchTotal int64 `json:"scratch_total_mib"`
		Vault        int64 `json:"vault_mib"`
		VaultTotal   int64 `json:"vault_total_mib"`
	} `json:"used"`
	Reason displayText `json:"reason"`
}

// LiveBudget is the data budget and its use in this period.
type LiveBudget struct {
	Limited  bool          `json:"limited"` // false: the policy has none
	State    displayText   `json:"state"`   // ok, near, spent or unknown
	ResetsAt *time.Time    `json:"resets_at"`
	Counters []LiveCounter `json:"counters"`
	More     int           `json:"more"` // destinations that are not in Counters
}

// LiveCounter is one limit. Used is null when Scuro does not know the use. That
// is not zero: the traffic stays blocked until the budget begins again.
type LiveCounter struct {
	Scope     displayText `json:"scope"`
	Direction displayText `json:"direction"`
	Used      *uint64     `json:"used_bytes"`
	Limit     uint64      `json:"limit_bytes"`
}

// LiveControls is what holds the network of the machine: host, user or vm.
type LiveControls struct {
	Blocks  []displayText `json:"network_blocks"`
	Actions []displayText `json:"actions"`
}

// LiveLog is the text of the console log since the last answer.
type LiveLog struct {
	Text string `json:"text"`
	// Replace: the text takes the place of all earlier text.
	Replace bool `json:"replace"`
}

// liveRecord is one line of scuro watch -json.
type liveRecord struct {
	Schema   int       `json:"schema_version"`
	Record   string    `json:"record"`
	At       time.Time `json:"at"`
	Name     string    `json:"name"`
	Instance string    `json:"instance"`

	VM      *LiveVM  `json:"vm"`
	Use     *LiveUse `json:"resources"`
	Network *struct {
		netRecord
		Refused []struct {
			Code   string      `json:"code"`
			Kind   string      `json:"kind"`
			At     int64       `json:"at"`
			Dest   displayText `json:"dest"`
			Reason displayText `json:"reason"`
		} `json:"refused"`
	} `json:"network"`
	Budget   *LiveBudget   `json:"budget"`
	Controls *LiveControls `json:"controls"`
	End      *struct {
		Reason string `json:"reason"`
	} `json:"end"`
}

// news counts the changes of something that the page follows, and wakes the
// requests that wait for the next one. The mutex of the session guards it.
type news struct {
	rev     int
	changed chan struct{} // closed with the next change
}

func newNews() news { return news{rev: 1, changed: make(chan struct{})} }

func (n *news) next() {
	n.rev++
	close(n.changed)
	n.changed = make(chan struct{})
}

// await calls look with the mutex held, now and after each change, until look
// returns true or the page had to wait too long. It returns false if ctx ended.
// Call it with the mutex held.
func (s *Session) await(ctx context.Context, n *news, look func() bool) bool {
	limit := time.NewTimer(liveAnswer)
	defer limit.Stop()
	for !look() {
		changed, over := n.changed, false
		s.mu.Unlock()
		select {
		case <-changed:
		case <-limit.C:
			over = true
		case <-ctx.Done():
		}
		s.mu.Lock()
		if over {
			return true
		}
		if ctx.Err() != nil {
			return false
		}
	}
	return true
}

// part is one part of the view with the change that it came with.
type part[T any] struct {
	rev   int
	value *T
}

func (p part[T]) since(rev int) *T {
	if p.rev > rev {
		return p.value
	}
	return nil
}

func (p *part[T]) set(rev int, value *T) {
	if value != nil {
		p.rev, p.value = rev, value
	}
}

// live is an open Live View. The mutex of the session guards the fields from news
// on.
type live struct {
	num  int // tells the cursors of two views apart
	c    scope
	id   identity
	ctx  context.Context
	stop context.CancelFunc

	news    news
	waiting int // requests of the page
	idle    *time.Timer

	state    string
	reason   string
	at       time.Time
	again    bool
	vm       part[LiveVM]
	use      part[LiveUse]
	network  part[NetworkActivity]
	budget   part[LiveBudget]
	controls part[LiveControls]
	log      tail
	logError string
	sites    map[string]site
}

// Live returns what changed in Live View since the cursor. It waits for news,
// and it opens the view if this machine has none. An empty cursor asks for
// everything. Nothing in the machine or on the host changes.
func (s *Session) Live(ref, cursor string) Live {
	s.mu.Lock()
	w := s.live
	if w == nil || w.id.ref != ref {
		id, ok := s.ids[ref]
		c, problem := s.selected()
		switch {
		case problem != nil:
		case !ok:
			problem = &Problem{kindGone, "This machine changed since the last read. Review it again."}
		case !slices.Contains(id.actions, Watch):
			problem = &Problem{kindRetry, "Live View needs a running machine, and Scuro v0.1.0-alpha.5 on the host."}
		}
		if problem != nil {
			s.mu.Unlock()
			return Live{Error: problem}
		}
		w = s.watch(c, id)
	}
	defer s.mu.Unlock()
	w.idle.Stop()
	w.waiting++
	defer func() {
		if w.waiting--; w.waiting == 0 {
			w.idle.Reset(liveIdle)
		}
	}()
	var out Live
	open := s.await(w.ctx, &w.news, func() (changed bool) {
		out, changed = w.since(cursor)
		return changed
	})
	if !open {
		return Live{Error: &Problem{kindGone, "Live View is closed."}}
	}
	return out
}

// EndLive closes Live View. The machine keeps running.
func (s *Session) EndLive(ref string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live != nil && s.live.id.ref == ref {
		s.live.close()
	}
}

// watchable adds Live View, and the block of the network of one machine, to the
// running machines of this account.
func watchable(vms []Machine, ids []identity, features []string) {
	for i, id := range ids {
		if !runs(id) || !slices.Contains(id.actions, Logs) {
			continue
		}
		if slices.Contains(features, watchJSON) {
			id.actions = append(id.actions, Watch)
			if slices.Contains(features, terminalScreen) {
				id.actions = append(id.actions, Embed)
			}
		}
		if slices.Contains(features, vmNetwork) {
			id.actions = append(id.actions, map[bool]Action{false: BlockNetwork, true: RestoreNetwork}[slices.Contains(vms[i].Blocks, "vm")])
		}
		ids[i].actions, vms[i].Actions = id.actions, id.actions
	}
}

func runs(id identity) bool {
	return (id.state == "running" || id.state == "paused") && machineID.MatchString(id.boot)
}

// watch opens a view in place of the last one. Call it with the mutex held, and
// so the methods below that do not say anything else.
func (s *Session) watch(c scope, id identity) *live {
	if s.live != nil {
		s.live.close()
	}
	s.lives++
	w := &live{num: s.lives, c: c, id: id, news: newNews(), state: liveOpening, sites: map[string]site{}}
	w.ctx, w.stop = context.WithCancel(c.ctx)
	w.idle = time.AfterFunc(liveIdle, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if w.waiting == 0 {
			w.close()
		}
	})
	s.live = w
	logs, last := context.WithCancel(w.ctx)
	go w.follow(logs)
	go func() {
		w.run()
		time.AfterFunc(liveLastLines, last)
	}()
	return w
}

func (w *live) close() {
	w.stop()
	w.idle.Stop()
	if w.c.s.live == w {
		w.c.s.live = nil
	}
}

// since returns what the page does not have yet.
func (w *live) since(cursor string) (Live, bool) {
	num, rev, at := 0, 0, 0
	if n, _ := fmt.Sscanf(cursor, "%d.%d.%d", &num, &rev, &at); n != 3 || num != w.num {
		rev, at = 0, -1
	}
	out := Live{Cursor: fmt.Sprintf("%d.%d.%d", w.num, w.news.rev, w.log.end), State: w.state, Reason: w.reason, Again: w.again, LogProblem: w.logError,
		VM: w.vm.since(rev), Use: w.use.since(rev), Network: w.network.since(rev), Budget: w.budget.since(rev), Controls: w.controls.since(rev), Log: w.log.since(at)}
	if !w.at.IsZero() {
		out.At = w.at.Unix()
	}
	return out, rev != w.news.rev
}

// update makes one change and tells the page. Call it without the mutex.
func (w *live) update(change func(rev int)) {
	w.c.s.mu.Lock()
	defer w.c.s.mu.Unlock()
	change(w.news.rev + 1)
	w.news.next()
}

// pause waits before the next try. It reports false when the view is closed.
func pause(ctx context.Context, wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// run keeps the status going until the boot or the view ends.
func (w *live) run() {
	for wait := liveRetry; ; wait = min(wait*2, liveRetryMost) {
		records, over, reason := w.status()
		if over || w.ctx.Err() != nil {
			return
		}
		if records {
			wait = liveRetry
		}
		// A service that does not answer says nothing about the machine, so ask
		// for the list before this boot counts as ended.
		now, _, unread := w.c.find(w.id.name)
		ended := unread == "" && (now == nil || now.boot != w.id.boot || !runs(*now))
		w.update(func(int) {
			if ended {
				w.state, w.reason, w.again = liveEnded, "", now != nil && runs(*now)
				return
			}
			w.state, w.reason = liveLost, reason
		})
		if ended || !pause(w.ctx, wait) {
			return
		}
	}
}

// status reads one stream to its end. over says that the boot has ended.
func (w *live) status() (records, over bool, reason string) {
	ctx, cancel := context.WithCancel(w.ctx)
	defer cancel()
	// The first record can need the start of an idle distribution.
	quiet := time.AfterFunc(probeLimit, cancel)
	defer quiet.Stop()
	bad := false
	r := w.c.route.stream(ctx, scuro("watch", "-json", "-stdin-cancel", "-instance", w.id.boot, "@"+w.id.name), func(out io.Reader, _ io.Writer) {
		lines := bufio.NewScanner(out)
		lines.Buffer(nil, recordLimit)
		for lines.Scan() {
			var rec liveRecord
			if json.Unmarshal(lines.Bytes(), &rec) != nil || rec.Schema != 1 || rec.Name != w.id.name || rec.Instance != w.id.boot {
				bad = true
				return
			}
			quiet.Reset(liveSilence)
			records = true
			if over = w.add(rec); over {
				return
			}
		}
		bad = lines.Err() != nil && ctx.Err() == nil
	})
	switch {
	case bad:
		reason = incompatible
	case r.problem == "" && r.exit == 0: // it ended without its last record
		reason = "Scuro ended the live status."
	case ctx.Err() != nil && w.ctx.Err() == nil:
		reason = "Scuro does not answer."
	default:
		reason = r.failure()
	}
	return records, over, reason
}

// add puts the parts of a record in place of the earlier ones. It reports the
// last record.
func (w *live) add(rec liveRecord) (over bool) {
	over = rec.Record == "end"
	var network *NetworkActivity
	var sites map[string]site
	if rec.Network != nil {
		a, found := w.c.activity(rec.Network.netRecord, w.id)
		// A row offers only read-only access here. The other changes need the
		// active rules, which Network Activity reads.
		for i := range a.Rows {
			r := &a.Rows[i]
			r.Full, r.Block = false, false
			if at, ok := found[r.Site]; ok {
				at.read = at.read || r.Read
				found[r.Site] = at
			}
		}
		refused := map[string]int{}
		// Refusals for other machines, paired hosts and services of this host
		// are in no row, and no rule for a site can allow them.
		for _, d := range rec.Network.Refused {
			if d.Kind == "egress" || d.Kind == "inspection" {
				continue
			}
			key := string(d.Dest + "\n" + d.Reason)
			if i, ok := refused[key]; ok {
				a.Rows[i].Count++
				a.Rows[i].Last = max(a.Rows[i].Last, d.At)
				continue
			}
			row := NetworkActivityRow{Dest: d.Dest, Result: string(d.Reason), Tone: "warning", Count: 1, Last: d.At}
			if slices.Contains([]string{"resolve_failed", "connect_failed", "service_unavailable", "unconfirmed"}, d.Code) {
				row.Tone = "error"
			}
			refused[key] = len(a.Rows)
			a.Rows = append(a.Rows, row)
		}
		network, sites = &a, found
	}
	if b := rec.Budget; b != nil && b.Counters == nil {
		b.Counters = []LiveCounter{}
	}
	if c := rec.Controls; c != nil && c.Blocks == nil {
		c.Blocks = []displayText{}
	}
	if rec.Record == "heartbeat" {
		w.c.s.mu.Lock()
		w.at = rec.At
		same := w.state == liveOn
		w.c.s.mu.Unlock()
		if same {
			return false // no news for the page
		}
	}
	w.update(func(rev int) {
		w.state, w.reason, w.at = liveOn, "", rec.At
		if over {
			w.state, w.again = liveEnded, rec.End != nil && rec.End.Reason == "replaced"
		}
		w.vm.set(rev, rec.VM)
		w.use.set(rev, rec.Use)
		w.network.set(rev, network)
		w.budget.set(rev, rec.Budget)
		w.controls.set(rev, rec.Controls)
		// The page can hold a row that is not in the record any more.
		if len(w.sites)+len(sites) > sitesKept {
			w.sites = map[string]site{}
		}
		maps.Copy(w.sites, sites)
	})
	return over
}

// follow keeps the log going until ctx ends. Scuro ends it with the boot.
func (w *live) follow(ctx context.Context) {
	for wait := liveRetry; ; wait = min(wait*2, liveRetryMost) {
		first := true
		// A log without text prints nothing. So a command that keeps running
		// also shows that the log can be read again.
		works := time.AfterFunc(liveLogWorks, func() {
			w.c.s.mu.Lock()
			had := w.logError != ""
			w.c.s.mu.Unlock()
			if had {
				w.update(func(int) { w.logError = "" })
			}
		})
		r := w.c.route.stream(ctx, scuro("logs", "-f", "-stdin-cancel", "-n", logBegin, "-instance", w.id.boot, "@"+w.id.name), func(out io.Reader, _ io.Writer) {
			buffer := make([]byte, 32<<10)
			for {
				n, err := out.Read(buffer)
				if n > 0 {
					w.update(func(int) {
						if first {
							w.log.restart()
						}
						w.log.add(buffer[:n])
						w.logError = ""
					})
					first, wait = false, liveRetry
				}
				if err != nil {
					return
				}
			}
		})
		works.Stop()
		if ctx.Err() != nil || r.problem == "" && r.exit == 0 {
			return
		}
		w.update(func(int) { w.logError = r.failure() })
		if !pause(ctx, wait) {
			return
		}
	}
}

// tail is the end of a console log as plain text. The machine chose the text,
// so nothing of a terminal stays in it: no colors, no titles, no moves of the
// cursor.
type tail struct {
	text []byte
	end  int // the position after the text. It only grows
	rest []byte
	mode byte // of the escape sequence that the last text ended in
	line bool // the line has text
	cr   bool // a carriage return came last
}

// restart makes room for a new reading of the log. No earlier position is then
// in the text.
func (t *tail) restart() { *t = tail{end: t.end + 1} }

// since returns the text after a position, or nil if there is none.
func (t *tail) since(at int) *LiveLog {
	start := t.end - len(t.text)
	switch {
	case len(t.text) == 0 || at == t.end:
		return nil
	case at < start || at > t.end:
		return &LiveLog{Text: string(t.text), Replace: true}
	}
	return &LiveLog{Text: string(t.text[at-start:])}
}

// Where the filter is in an escape sequence.
const (
	inText      = iota
	inEscape    // after ESC
	inControl   // ESC [, until its last letter
	inString    // a title or other text for the terminal
	inStringEnd // ESC in such text
)

func (t *tail) add(chunk []byte) {
	size := len(t.text)
	put := func(r rune) {
		if t.cr && r != '\n' && t.line { // a program writes the line again
			t.text = append(t.text, '\n')
		}
		t.cr, t.line = false, r != '\n'
		t.text = utf8.AppendRune(t.text, r)
	}
	chunk = append(t.rest, chunk...)
	t.rest = nil
	for len(chunk) > 0 {
		if !utf8.FullRune(chunk) {
			t.rest = bytes.Clone(chunk)
			break
		}
		r, n := utf8.DecodeRune(chunk)
		chunk = chunk[n:]
		if r == '\n' { // also ends a sequence, so none can hide the next lines
			t.mode = inText
			put(r)
			continue
		}
		switch t.mode {
		case inEscape:
			switch {
			case r == '[':
				t.mode = inControl
			case strings.ContainsRune("]PX^_", r):
				t.mode = inString
			case r < ' ' || r > '/':
				t.mode = inText
			}
			continue
		case inControl:
			if r >= '@' && r <= '~' {
				t.mode = inText
			}
			continue
		case inString, inStringEnd:
			switch {
			case r == '\a' || t.mode == inStringEnd && r == '\\':
				t.mode = inText
			case r == 0x1b:
				t.mode = inStringEnd
			default:
				t.mode = inString
			}
			continue
		}
		switch {
		case r == 0x1b:
			t.mode = inEscape
		case r == '\r':
			t.cr = true
		case r == '\t':
			put(r)
		case unicode.IsControl(r):
		case unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp):
			put(' ')
		default:
			put(r)
		}
	}
	t.end += len(t.text) - size
	if len(t.text) <= logKeep {
		return
	}
	// Begin with a complete line if there is one. The text can use half of its
	// limit, so that a busy log is not moved with each line.
	cut := len(t.text) - logKeep/2
	if i := bytes.IndexByte(t.text[cut:], '\n'); i >= 0 && i < logKeep/4 {
		cut += i + 1
	}
	for !utf8.RuneStart(t.text[cut]) {
		cut++
	}
	t.text = append([]byte(nil), t.text[cut:]...)
}
