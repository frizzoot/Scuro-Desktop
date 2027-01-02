package scuro

import (
	"context"
	"io"
	"os/user"
	"strconv"
	"time"
)

// here is the route to this computer, for a Scuro on the Linux that runs Desktop.
type here struct{ s *Session }

func (h here) run(ctx context.Context, limit time.Duration, argv []string) result {
	return h.s.exec(ctx, limit, argv)
}

func (h here) held(stop context.Context, limit time.Duration, argv []string) result {
	return h.s.held(stop, limit, argv)
}

func (h here) stream(stop context.Context, argv []string, read func(io.Reader)) result {
	return h.s.stream(stop, argv, read)
}

func (h here) open(argv []string) error { return h.s.open(argv) }

func (here) path(_ context.Context, file string) (string, bool)          { return file, usablePath(file) }
func (h here) vaultPath(ctx context.Context, file string) (string, bool) { return h.path(ctx, file) }
func (here) keeps(string) bool                                           { return true }

func (h here) stage(ctx context.Context, what staged, text []byte) (string, func(), string) {
	return h.s.stage(what, text, func(file string) (string, bool) { return h.path(ctx, file) })
}

func (here) first() time.Duration { return readLimit }
func (here) intact(string) bool   { return true }
func (here) kind() string         { return "linux" }

func (here) phrases() phrases {
	const noFile = "Desktop cannot pass this file name to Scuro. Rename the file without quotation marks, backslashes or control characters."
	return phrases{
		noScuro:    missing,
		noTerminal: "Run this command in a terminal on this host.",
		noFile:     noFile,
		noFiles:    noFile,
		noPlace:    "Use a name and a folder without quotation marks, backslashes or control characters.",
	}
}

// thisAccount is the target for Scuro on this computer.
func thisAccount() (*Target, *Problem) {
	u, err := user.Current()
	if err != nil {
		return nil, &Problem{kindRetry, "Desktop could not identify the current account."}
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return nil, &Problem{kindRetry, "Desktop could not identify the current account."}
	}
	return &Target{User: line(u.Username), UID: uid}, nil
}
