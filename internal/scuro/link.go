package scuro

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"sync"
	"time"
)

// link is one connection to a host, on which "scuro session -json" runs many
// commands of Scuro at the same time. Each request names a command and its
// arguments, so no shell of the host reads them.
type link struct {
	p *pipe

	mu      sync.Mutex
	more    *sync.Cond // for queue, calls and closing
	queue   []message  // for write, which is the only writer of p.in
	last    int64
	calls   map[int64]*call
	closing bool          // no new requests
	ended   chan struct{} // closed when the connection has ended
}

// message is one line for the host. The first one of a call starts it.
type message struct {
	c     *call
	line  []byte
	first bool
	final bool // the host has to answer with the end of the call
}

// pipe is a program that talks on its standard input and output.
type pipe struct {
	in   io.WriteCloser
	out  io.Reader
	wait func() (diag string, exit int) // after the end of out
	kill func()
}

// sessionRequest and sessionRecord are the lines of scuro session.
type sessionRequest struct {
	ID     int64        `json:"id"`
	Run    []string     `json:"run,omitempty"`
	File   *sessionFile `json:"file,omitempty"`
	Folder bool         `json:"folder,omitempty"`
	Input  bool         `json:"input,omitempty"` // standard input stays open until Close
	Data   []byte       `json:"data,omitempty"`  // for the standard input
	Keep   bool         `json:"keep,omitempty"`  // the command, or the file, outlasts the connection
	Close  bool         `json:"close,omitempty"`
	Kill   bool         `json:"kill,omitempty"`
}

type sessionFile struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

type sessionRecord struct {
	Schema int    `json:"schema_version"`
	Kind   string `json:"record"`
	User   string `json:"user"`
	UID    *int   `json:"uid"`
	ID     int64  `json:"id"`
	Path   string `json:"path"`
	Stdout []byte `json:"stdout"`
	Stderr []byte `json:"stderr"`
	Exit   *int   `json:"exit"`
	Error  string `json:"error"`
}

const (
	lineLimit  = 1 << 20
	replyLimit = 4 << 20
	// noiseLimit is how much a login script can print before the first record.
	noiseLimit = 64 << 10
	// queueLimit is how many requests can wait until the host reads them.
	queueLimit = 64
	writeSize  = 32 << 10
	// linkGrace is how long the host has to read a part of a request, and to end
	// what it was asked to end. After it, the connection is of no more use.
	linkGrace = 20 * time.Second
)

// connectLink waits for the first record, which names the account. Without one,
// the program has ended, and p.wait says why.
func connectLink(p *pipe) (*link, sessionRecord, bool) {
	lines := bufio.NewScanner(p.out)
	lines.Buffer(nil, lineLimit)
	for noise := 0; noise < noiseLimit && lines.Scan(); noise += len(lines.Bytes()) {
		var r sessionRecord
		if json.Unmarshal(lines.Bytes(), &r) == nil && r.Schema == 1 && r.Kind == "ready" && r.UID != nil {
			l := &link{p: p, calls: map[int64]*call{}, ended: make(chan struct{})}
			l.more = sync.NewCond(&l.mu)
			go l.read(lines)
			go l.write()
			return l, r, true
		}
	}
	return nil, sessionRecord{}, false
}

// call is one command, one file or one folder, with its ID on the link.
type call struct {
	id     int64
	keep   bool // the command finishes, so the connection waits for it
	sent   bool // the host can have some of it
	output func([]byte)
	diag   limitBuffer
	stored chan string // the path of a file or a folder
	done   chan struct{}

	// These are for after done.
	exit    int
	problem string // the host did not start it
	lost    bool   // the connection ended first, or the host does not answer
}

// end is for a call that gets no record of its end. l.mu is locked.
func (l *link) end(c *call) {
	delete(l.calls, c.id)
	l.more.Broadcast()
	c.lost = true
	close(c.done)
}

func (l *link) read(lines *bufio.Scanner) {
	for lines.Scan() {
		var r sessionRecord
		if json.Unmarshal(lines.Bytes(), &r) != nil || r.Schema != 1 {
			break // nothing after this can be trusted
		}
		l.mu.Lock()
		c := l.calls[r.ID]
		if r.Kind == "end" {
			delete(l.calls, r.ID)
			l.more.Broadcast()
		}
		l.mu.Unlock()
		switch {
		case c == nil:
		case r.Kind == "output":
			if len(r.Stdout) > 0 {
				c.output(r.Stdout)
			}
			c.diag.Write(r.Stderr)
		case r.Kind == "stored":
			select {
			case c.stored <- r.Path:
			default: // the host said it before
			}
		case r.Kind == "end":
			if c.exit, c.problem = -1, line(r.Error); r.Exit != nil {
				c.exit = *r.Exit
			} else if c.problem == "" && c.stored == nil {
				c.problem = incompatible
			}
			close(c.done)
		}
	}
	l.fail() // the host can have sent something that is not a record
	l.mu.Lock()
	for _, c := range l.calls {
		l.end(c)
	}
	l.queue = nil
	l.mu.Unlock()
	_, _ = io.Copy(io.Discard, l.p.out)
	l.p.wait()
	close(l.ended)
}

// write sends the queue, so a host that does not read holds up no caller. After
// the last request of a connection, it closes the input of the host.
func (l *link) write() {
	for {
		l.mu.Lock()
		for len(l.queue) == 0 && !l.closing {
			l.more.Wait()
		}
		if len(l.queue) == 0 {
			l.mu.Unlock()
			l.p.in.Close()
			return
		}
		m := l.queue[0]
		l.queue = l.queue[1:]
		l.more.Broadcast()
		m.c.sent = true
		l.mu.Unlock()
		for part := range slices.Chunk(m.line, writeSize) {
			stalled := time.AfterFunc(linkGrace, l.fail)
			_, err := l.p.in.Write(part)
			if stalled.Stop(); err != nil {
				l.fail()
				return
			}
		}
		if m.final {
			time.AfterFunc(linkGrace, func() { l.giveUp(m.c) })
		}
	}
}

// fail ends the connection at once.
func (l *link) fail() {
	l.mu.Lock()
	l.closing = true
	l.more.Broadcast()
	l.mu.Unlock()
	l.p.kill()
	l.p.in.Close()
}

// giveUp ends a call that the host was asked to end, and did not. The next request
// makes a new connection.
func (l *link) giveUp(c *call) {
	l.mu.Lock()
	waits := l.calls[c.id] == c
	if waits {
		l.end(c)
	}
	l.mu.Unlock()
	if waits {
		l.hangUp()
	}
}

func (l *link) alive() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return !l.closing
}

// begin queues a request with a new ID. Without a call, the problem says why the
// host does not get it.
func (l *link) begin(q sessionRequest, output func([]byte)) (c *call, problem string) {
	c = &call{keep: q.Keep && len(q.Run) > 0, output: output, diag: limitBuffer{limit: 16 << 10}, done: make(chan struct{})}
	if q.File != nil || q.Folder {
		c.stored = make(chan string, 1)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.closing:
		return nil, unsentLink
	case len(l.queue) >= queueLimit:
		return nil, "The host does not answer. Wait, then try again."
	}
	l.last++
	c.id, q.ID = l.last, l.last
	l.calls[c.id] = c
	l.put(message{c: c, first: true}, q)
	return c, ""
}

// put is for a locked l.mu.
func (l *link) put(m message, q sessionRequest) {
	b, err := json.Marshal(q)
	if err != nil {
		return // no request has a value that JSON cannot have
	}
	m.line = append(b, '\n')
	l.queue = append(l.queue, m)
	l.more.Broadcast()
}

// leave ends a call. A request that still waits never reaches the host. For any
// other one, q asks the host to end it, and sent is true.
func (l *link) leave(c *call, q sessionRequest) (sent bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.calls[c.id] != c {
		return c.sent // it has ended
	}
	if at := slices.IndexFunc(l.queue, func(m message) bool { return m.c == c && m.first }); at >= 0 {
		l.queue = slices.Delete(l.queue, at, at+1)
		l.end(c)
		return false
	}
	final := q.Kill || c.stored != nil
	switch {
	case !l.closing:
		q.ID = c.id
		l.put(message{c: c, final: final}, q)
	case final: // the host cannot be asked any more
		l.end(c)
	}
	return true
}

func (l *link) close(c *call)            { l.leave(c, sessionRequest{Close: true}) }
func (l *link) kill(c *call) (sent bool) { return l.leave(c, sessionRequest{Kill: true}) }

// hangUp asks the host to end the session. Commands that were kept still finish
// and reply. The connection ends after the last one.
func (l *link) hangUp() {
	l.mu.Lock()
	first := !l.closing
	l.closing = true
	l.more.Broadcast()
	l.mu.Unlock()
	if first {
		l.retire()
	}
}

// retire ends a connection that the host does not end by itself.
func (l *link) retire() {
	time.AfterFunc(linkGrace, func() {
		kept := false
		l.mu.Lock()
		for _, c := range l.calls {
			kept = kept || c.keep
		}
		l.mu.Unlock()
		select {
		case <-l.ended:
		default:
			if kept {
				l.retire()
			} else {
				l.fail()
			}
		}
	})
}

const (
	lostLink   = "The connection to the host ended before Scuro replied."
	unsentLink = "The connection to the host ended before it got the request."
)

// gone is the result of a call without an end.
func (c *call) gone() result {
	if !c.sent {
		return result{problem: unsentLink, unstarted: true}
	}
	return result{problem: lostLink}
}

// run is like the function with this name for a program on this computer.
func (l *link) run(ctx context.Context, limit time.Duration, args []string, keep bool) result {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	return l.collect(ctx, sessionRequest{Run: args, Keep: keep}, nil)
}

func (l *link) held(stop context.Context, limit time.Duration, args []string) result {
	ctx, kill := context.WithTimeout(context.WithoutCancel(stop), limit)
	defer kill()
	return l.collect(ctx, sessionRequest{Run: args, Input: true}, func(c *call) func() bool {
		return context.AfterFunc(stop, func() {
			l.close(c)
			time.AfterFunc(stopWait, kill)
		})
	})
}

// collect runs a command until its end or the end of ctx. during can watch it.
func (l *link) collect(ctx context.Context, q sessionRequest, during func(*call) func() bool) result {
	out := limitBuffer{limit: replyLimit}
	full := make(chan struct{})
	c, problem := l.begin(q, func(b []byte) {
		if was := out.overflow; !was {
			if out.Write(b); out.overflow {
				close(full)
			}
		}
	})
	if c == nil {
		return result{problem: problem, unstarted: true}
	}
	if during != nil {
		defer during(c)()
	}
	select {
	case <-c.done:
	case <-full:
		l.kill(c)
		return result{problem: "The reply is too large to display. Check the host in a terminal."}
	case <-ctx.Done():
		unstarted := !l.kill(c)
		if errors.Is(ctx.Err(), context.Canceled) {
			return result{problem: "The read was cancelled.", unstarted: unstarted}
		}
		return result{problem: "Scuro did not respond in time. Refresh to try again.", unstarted: unstarted}
	}
	switch {
	case c.lost:
		return c.gone()
	case c.problem != "":
		return result{problem: "The host could not run Scuro. " + c.problem, unstarted: true}
	case c.exit < 0:
		return result{problem: interrupted}
	case out.overflow:
		return result{problem: "The reply is too large to display. Check the host in a terminal."}
	}
	return result{stdout: out.data.Bytes(), stderr: decodeText(c.diag.data.Bytes()), exit: c.exit}
}

// stream is like the function with this name for a program on this computer.
func (l *link) stream(stop context.Context, args []string, use streamUser) result {
	out := newFeed()
	c, problem := l.begin(sessionRequest{Run: args, Input: true}, out.add)
	if c == nil {
		return result{problem: problem, unstarted: true}
	}
	go func() {
		<-c.done
		out.end()
	}()
	var once sync.Once
	end := func() {
		once.Do(func() {
			l.close(c)
			late := time.AfterFunc(stopWait, func() { l.kill(c) })
			go func() {
				<-c.done
				late.Stop()
			}()
		})
	}
	defer context.AfterFunc(stop, end)()
	use(out, callInput{l, c})
	out.end()
	end()
	<-c.done
	switch {
	case c.lost:
		return c.gone()
	case c.problem != "":
		return result{problem: "The host could not run Scuro. " + c.problem, unstarted: true}
	case c.exit < 0:
		return result{problem: interrupted}
	}
	return result{stderr: decodeText(c.diag.data.Bytes()), exit: c.exit}
}

// callInput is the standard input of a command on the link.
type callInput struct {
	l *link
	c *call
}

// dataPart is less than the longest line of scuro session, also as base64.
const dataPart = 1 << 20

func (in callInput) Write(b []byte) (int, error) {
	n := 0
	for part := range slices.Chunk(b, dataPart) {
		if !in.l.feed(in.c, part) {
			return n, io.ErrClosedPipe
		}
		n += len(part)
	}
	return n, nil
}

// feed queues a part of the standard input of a command. It waits for a place in the
// queue, and reports false if the command or the connection ends first.
func (l *link) feed(c *call, data []byte) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	open := func() bool { return !l.closing && l.calls[c.id] == c }
	for open() && len(l.queue) >= queueLimit {
		l.more.Wait()
	}
	if !open() {
		return false
	}
	l.put(message{c: c}, sessionRequest{ID: c.id, Data: data})
	return true
}

// store makes a file or a folder on the host. It is there until remove, or until the
// connection ends. A file with Keep stays until the command that reads it has ended. A
// problem comes without a path.
func (l *link) store(ctx context.Context, q sessionRequest) (path string, remove func(), problem string) {
	c, problem := l.begin(q, func([]byte) {})
	if c == nil {
		return "", nil, problem
	}
	ctx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()
	remove = func() { l.close(c) }
	select {
	case path = <-c.stored:
		if usablePath(path) {
			return path, remove, ""
		}
		remove()
		return "", nil, incompatible
	case <-c.done:
		if c.lost {
			return "", nil, lostLink
		}
		return "", nil, "The host says: " + c.problem + "."
	case <-ctx.Done():
		remove()
	}
	return "", nil, "The host does not answer. Wait, then try again."
}

// feed holds the output of a command until its reader takes it, so that a slow
// reader does not stop the other commands of the link.
type feed struct {
	mu   sync.Mutex
	more *sync.Cond
	data bytes.Buffer
	over bool
}

func newFeed() *feed {
	f := &feed{}
	f.more = sync.NewCond(&f.mu)
	return f
}

// add ends the feed when the reader is too far behind.
func (f *feed) add(b []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.over = f.over || f.data.Len()+len(b) > replyLimit; !f.over {
		f.data.Write(b)
	}
	f.more.Signal()
}

func (f *feed) end() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.over = true
	f.more.Signal()
}

func (f *feed) Read(b []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for f.data.Len() == 0 && !f.over {
		f.more.Wait()
	}
	return f.data.Read(b) // io.EOF without data
}
