package scuro

import (
	"context"
	"io"
	"time"
)

// route is the way from Desktop to the computer that runs Scuro, for one account
// on it. Only a route knows how a program starts there, how a file of this
// computer gets there and what to call it in a sentence. The rest of Desktop
// names programs, arguments and paths as the host has to see them.
//
// A route lasts as long as the host is selected. A command that changes something
// can outlast it, because its context has no end.
type route interface {
	// run starts a program on the host and waits for its end. It stops waiting
	// at the limit or when ctx ends.
	run(ctx context.Context, limit time.Duration, argv []string) result
	// held runs a program that ends by itself when its standard input closes. That
	// happens when stop ends, and also when Desktop ends for any reason.
	held(stop context.Context, limit time.Duration, argv []string) result
	// stream is held for a program that prints until it is stopped. use gets the
	// output while the program runs, and can write to its standard input.
	stream(stop context.Context, argv []string, use streamUser) result
	// open starts a program of the host in a terminal on this computer.
	open(argv []string) error

	// path is where the host finds a file or a folder of this computer.
	path(ctx context.Context, file string) (string, bool)
	// vaultPath is path for the files of a vault job. Those can be on the host.
	vaultPath(ctx context.Context, file string) (string, bool)
	// keeps reports whether a file is on a file system of the host itself. Only
	// there do the permissions of a private key have a meaning.
	keeps(file string) bool
	// send makes files of this computer available on the host, with this many bytes,
	// and receive is a folder there for what comes back.
	send(ctx context.Context, files []string, size int64) outgoing
	receive(ctx context.Context, folder string) incoming
	// stage writes a text to a new private file that the host can read. Call
	// remove when no command needs it. A problem comes without a file.
	stage(ctx context.Context, what staged, text []byte) (path string, remove func(), problem string)

	// first is the limit for the first read, which can have to start the host.
	first() time.Duration
	// intact reports whether a text arrives on the host without a change.
	intact(text string) bool
	// kind is the name of this route for a script on the host.
	kind() string
	phrases() phrases
}

// streamUser works with a program while it runs. An error of in says only that the
// program does not read any more. The end of out says it too.
type streamUser func(out io.Reader, in io.Writer)

// phrases are the sentences that depend on the route.
type phrases struct {
	noScuro    string // Scuro did not start
	noTerminal string // what to do with a command without a terminal
	noFile     string // the host cannot use the file that the user picked
	noFiles    string // the same for files to copy
	noPlace    string // the same for the name and the folder of a new file
	noFolder   string // the same for a folder that receives a copy
	noKey      string // keeps said no
	noVault    string // Desktop cannot back up or verify a vault there, or ""
}

// sleeper is a route to a host that stops by itself, and its machines with it,
// soon after the last command on it ends.
type sleeper interface {
	route
	// awake runs until ctx or Desktop ends. The host does not stop before.
	awake(ctx context.Context)
	// leave keeps the host running without Desktop until its last machine stops.
	leave() error
	// sleeps reports whether the host stops by itself with its present settings.
	sleeps() bool
}

// to returns the route to a target. All requests of one selection share it. Call
// it with the mutex held.
func (s *Session) to(target Target) route {
	if s.way == nil || s.wayTo != target {
		s.leaveRoute()
		s.way, s.wayTo = s.newRoute(target), target
	}
	return s.way
}

// closer is a route with a connection of its own.
type closer interface {
	route
	close()
}

// leaveRoute ends the connection of a host that is no longer selected. Call it
// with the mutex held.
func (s *Session) leaveRoute() {
	if old, ok := s.way.(closer); ok {
		old.close()
	}
	s.way = nil
}

func (s *Session) newRoute(target Target) route {
	switch target.Kind {
	case kindSSH:
		return newRemote(s, target)
	case kindWSL:
		return &distribution{s: s, target: target}
	}
	return here{s}
}

// scuro is the command line of Scuro on any host.
func scuro(args ...string) []string { return append([]string{"scuro"}, args...) }

// stay keeps the window of a command open that prints and ends. It has no
// quotation mark and no backslash, which wsl.exe can change. The command
// arrives in $@, and none of its arguments has a space.
const stay = `$@; echo; echo Press Enter to close this window.; read -r _`

// staying is scuro in a shell that waits before it ends.
func staying(args ...string) []string {
	return append([]string{"sh", "-c", stay, "sh", "scuro"}, args...)
}
