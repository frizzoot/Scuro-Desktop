package scuro

import (
	"context"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// recorded is a session that records each program that a route starts, in place
// of starting it. The function that it returns checks the last one.
func recorded(t *testing.T) (*Session, func(what string, argv ...string)) {
	s := NewSession(t.Context())
	s.temp = filepath.Join(t.TempDir(), "edits")
	var got [][]string
	note := func(what string, argv []string) { got = append(got, append([]string{what}, argv...)) }
	s.exec = func(_ context.Context, limit time.Duration, argv []string) result {
		note("run "+limit.String(), argv)
		return result{stdout: []byte("/mnt/c/Files\n")}
	}
	s.held = func(_ context.Context, limit time.Duration, argv []string) result {
		note("held "+limit.String(), argv)
		return result{}
	}
	s.stream = func(_ context.Context, argv []string, use streamUser) result {
		note("stream", argv)
		use(strings.NewReader("record"), io.Discard)
		return result{}
	}
	s.open = func(argv []string) error { note("open", argv); return nil }
	s.leave = func(argv []string) error { note("leave", argv); return nil }
	s.idle = func(_ context.Context, argv []string) { note("idle", argv) }
	return s, func(what string, argv ...string) {
		t.Helper()
		if want := append([]string{what}, argv...); len(got) != 1 || !slices.Equal(got[0], want) {
			t.Errorf("got %q, want %q", got, want)
		}
		got = nil
	}
}

// Each route starts exactly these programs. Both got their own file in alpha 5,
// and the commands stayed as they were.
func TestRoutesStart(t *testing.T) {
	ubuntu := []string{"--distribution", "Ubuntu", "--user", "dev", "--exec"}
	for _, x := range []struct {
		target Target
		before []string // the program
		first  time.Duration
		kind   string
		sleeps bool
	}{
		{Target{Kind: kindHere, User: "dev", UID: 1000}, nil, readLimit, "linux", false},
		{Target{Kind: kindWSL, Distribution: "Ubuntu", User: "dev", UID: 1000}, ubuntu, probeLimit, "wsl", true},
	} {
		t.Run(x.kind, func(t *testing.T) {
			s, started := recorded(t)
			s.target = &x.target
			c, problem := s.scope()
			if problem != nil {
				t.Fatal(problem)
			}
			on := func(argv ...string) []string { return slices.Concat(x.before, argv) }

			c.read("version", "-json")
			started("run "+x.first.String(), on("scuro", "version", "-json")...)
			c.read("report", "-json")
			started("run 12s", on("scuro", "report", "-json")...)
			c.plan("info", "-json", "@dev")
			started("run 40s", on("scuro", "info", "-json", "@dev")...)
			c.write("start", "--", "@dev")
			started("run "+writeLimit.String(), on("scuro", "start", "--", "@dev")...)
			c.route.held(c.ctx, math.MaxInt64, []string{"sh", "-c", "a 'script'", "sh", c.route.kind()})
			started("held "+time.Duration(math.MaxInt64).String(), on("sh", "-c", "a 'script'", "sh", x.kind)...)
			text := ""
			c.route.stream(c.ctx, scuro("watch", "-json"), func(r io.Reader, _ io.Writer) {
				b, _ := io.ReadAll(r)
				text = string(b)
			})
			if started("stream", on("scuro", "watch", "-json")...); text != "record" {
				t.Errorf("read %q", text)
			}
			c.launch("ssh", "@dev")
			started("open", on("scuro", "ssh", "@dev")...)
			c.opened(staying("upgrade", "-y"), nil)
			started("open", on("sh", "-c", stay, "sh", "scuro", "upgrade", "-y")...)

			host, sleeps := c.route.(sleeper)
			if sleeps != x.sleeps {
				t.Fatalf("stops by itself: %v", sleeps)
			}
			if sleeps {
				host.awake(c.ctx)
				started("idle", on("cat")...)
				host.leave()
				started("leave", on("sh", "-c", whileRunning)...)
			}
		})
	}
}

func TestRoutesTakeFiles(t *testing.T) {
	const key = `\\wsl.localhost\Ubuntu\home\dev\a.key`
	s, started := recorded(t)
	linux := s.newRoute(Target{Kind: kindHere, User: "dev"})
	for file, want := range map[string]bool{"/home/dev/a.json": true, `/a\b`: false, `C:\a`: false, "a": false, "/a\nb": false} {
		if at, ok := linux.path(t.Context(), file); ok != want || ok && at != file {
			t.Errorf("%q is %q, %v", file, at, ok)
		}
	}
	if at, ok := linux.vaultPath(t.Context(), "/a.key"); !ok || at != "/a.key" || !linux.keeps("/a.key") {
		t.Errorf("a key is at %q, %v", at, ok)
	}

	wsl := s.newRoute(Target{Kind: kindWSL, Distribution: "Ubuntu", User: "dev"})
	asked := func(file string) {
		t.Helper()
		started("run 40s", "--distribution", "Ubuntu", "--user", "dev", "--exec", "wslpath", "-a", "-u", file)
	}
	if at, ok := wsl.path(t.Context(), `C:\Files`); !ok || at != "/mnt/c/Files" {
		t.Errorf("a file is at %q, %v", at, ok)
	}
	asked("C:/Files")
	if at, ok := wsl.vaultPath(t.Context(), `C:\Files`); !ok || at != "/mnt/c/Files" || wsl.keeps(`C:\Files`) {
		t.Errorf("an archive is at %q, %v", at, ok)
	}
	asked("C:/Files")
	wsl.path(t.Context(), key)
	asked("//wsl.localhost/Ubuntu/home/dev/a.key")
	if at, ok := wsl.vaultPath(t.Context(), key); !ok || at != "/home/dev/a.key" || !wsl.keeps(key) {
		t.Errorf("a key is at %q, %v", at, ok)
	}
	if other := s.newRoute(Target{Kind: kindWSL, Distribution: "Debian", User: "dev"}); other.keeps(key) {
		t.Error("a key of another distribution")
	}

	// The next file in the same folder needs no second question.
	for i, what := range []staged{stagedPolicy, stagedSpec} {
		at, remove, problem := wsl.stage(t.Context(), what, []byte("{}"))
		if problem != "" || !strings.HasPrefix(at, "/mnt/c/Files/"+string(what)+"-") {
			t.Fatalf("%q, %s", at, problem)
		}
		if i == 0 {
			asked(strings.ReplaceAll(s.temp, `\`, "/"))
		}
		here := filepath.Join(s.temp, filepath.Base(at))
		if text, err := os.ReadFile(here); err != nil || string(text) != "{}" {
			t.Errorf("%q, %v", text, err)
		}
		remove()
		if _, err := os.Stat(here); err == nil {
			t.Error("the file stayed")
		}
	}
	if !linux.intact(`a "b" \c`) || wsl.intact(`a "b"`) || wsl.intact(`a\b`) || !wsl.intact("a b'é") {
		t.Error("texts")
	}
}

func TestRoutePhrases(t *testing.T) {
	s, _ := recorded(t)
	linux, wsl := s.newRoute(Target{Kind: kindHere, User: "dev"}).phrases(), s.newRoute(Target{Kind: kindWSL, Distribution: "Ubuntu", User: "dev"}).phrases()
	for text, want := range map[string]string{
		linux.noScuro:    missing,
		linux.noTerminal: "in a terminal on this host.",
		wsl.noScuro:      "in Ubuntu. Check that Scuro is installed for the account dev.",
		wsl.noTerminal:   "in Ubuntu as dev.",
		wsl.noFile:       "from Ubuntu.",
		wsl.noFiles:      "from Ubuntu.",
		wsl.noPlace:      "from Ubuntu.",
		wsl.noKey:        "WSL distribution",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%q has no %q", text, want)
		}
	}
}

// A request keeps the route that it began with. Another host gets a route of its own.
func TestRouteFollowsTheHost(t *testing.T) {
	s, _ := recorded(t)
	s.target = &Target{Kind: kindWSL, Distribution: "Ubuntu", User: "dev", UID: 1000}
	first, _ := s.scope()
	if second, _ := s.scope(); second.route != first.route {
		t.Error("one host has two routes")
	}
	s.mu.Lock()
	s.reset()
	s.target = &Target{Kind: kindWSL, Distribution: "Ubuntu", User: "dev", UID: 1000}
	s.mu.Unlock()
	if again, _ := s.scope(); again.route == first.route {
		t.Error("a new selection has the old route")
	}
	if late := s.bind(first.gen, first.ctx, first.target); late.route == s.to(*s.target) {
		t.Error("an old request has the new route")
	}
}

// Only a route starts programs, and only it knows what kind of host it reaches.
// transfer.go is a part of remote, and hosts.go is for a host that has no route yet.
func TestOnlyRoutesKnowTheHost(t *testing.T) {
	inside := regexp.MustCompile(`\b(s|d\.s|c\.s|h\.s|r\.s)\.(exec|held|stream|open|idle|leave|dial)\(|\.wsl\(|\bwslpath\b|\.Distribution\s*(==|!=)\s*""`)
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || slices.Contains([]string{"here.go", "wsl.go", "remote.go", "transfer.go", "hosts.go", "route.go"}, name) {
			continue
		}
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if found := inside.FindAllString(string(text), -1); found != nil {
			t.Errorf("%s has %q", name, found)
		}
	}
}
