package scuro

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

// The machine chooses what its console prints. Only text arrives in the page, and a
// read can end anywhere in it.
func FuzzTail(f *testing.F) {
	f.Add([]byte("one\r\ntwo\r 10%\x1b[1;32mok\x1b[0m\n"), 3)
	f.Add([]byte("\x1b]0;title\x1b\\x\x1bPq\x1b[\n\u202e\u2028\u009b1m\xff\xc3"), 1)
	f.Fuzz(func(t *testing.T, in []byte, size int) {
		size = min(max(size, 1), len(in)+1)
		var whole, parts tail
		whole.add(in)
		seen := ""
		for rest := in; len(rest) > 0; {
			n := min(size, len(rest))
			at := parts.end
			parts.add(rest[:n])
			if news := parts.since(at); news != nil {
				if news.Replace {
					seen = ""
				}
				seen += news.Text
			}
			rest = rest[n:]
		}
		if len(in) <= logKeep && (string(whole.text) != string(parts.text) || seen != string(whole.text)) {
			t.Fatalf("%q at once, %q in parts of %d, %q in the page", whole.text, parts.text, size, seen)
		}
		if len(whole.text) > logKeep || !utf8.Valid(whole.text) || strings.ContainsFunc(string(whole.text), func(r rune) bool {
			return r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r))
		}) {
			t.Fatalf("%d bytes: %q", len(whole.text), whole.text)
		}
	})
}

// The names in an archive come from a machine. Nothing leaves the folder, and what
// was there stays as it was.
func FuzzUnpack(f *testing.F) {
	f.Add([]byte("0\x04a\n5\x00b\n0\x04b/c\n0\x08a"), "")
	f.Add([]byte("0\x04../out\n0\x04/etc/x\n0\x04b/../../a\n2\x00link\n0\x04link/a"), "")
	f.Add([]byte("0\x04mine\n0\x04link/a\n5\x00link"), "")
	f.Add([]byte("0\x04backup\n0\x04other"), "backup")
	f.Fuzz(func(t *testing.T, script []byte, only string) {
		if len(script) > 4<<10 {
			t.Skip()
		}
		var archive bytes.Buffer
		w := tar.NewWriter(&archive)
		for _, line := range bytes.Split(script, []byte("\n")) {
			if len(line) < 3 {
				continue
			}
			h := &tar.Header{Format: tar.FormatPAX, Typeflag: line[0], Name: string(line[2:]), Mode: 0o7777, ModTime: time.Unix(0, 0)}
			switch line[0] {
			case tar.TypeReg:
				h.Size = int64(line[1])
			case tar.TypeSymlink, tar.TypeLink:
				h.Linkname = "../outside"
			}
			if w.WriteHeader(h) == nil {
				w.Write(bytes.Repeat([]byte{'x'}, int(h.Size)))
			}
		}
		w.Close()
		parent := t.TempDir()
		outside, folder := filepath.Join(parent, "outside"), filepath.Join(parent, "folder")
		write(t, filepath.Join(outside, "keep"), "keep")
		write(t, filepath.Join(folder, "mine"), "mine")
		if !onWindows {
			if err := os.Symlink("../outside", filepath.Join(folder, "link")); err != nil {
				t.Fatal(err)
			}
		}
		_ = unpack(folder, only, &archive)
		for path, want := range map[string]string{filepath.Join(outside, "keep"): "keep", filepath.Join(folder, "mine"): "mine"} {
			if got, err := os.ReadFile(path); err != nil || string(got) != want {
				t.Fatalf("%s: %q, %v", path, got, err)
			}
		}
		for path, most := range map[string]int{parent: 2, outside: 1} {
			if all, err := os.ReadDir(path); err != nil || len(all) != most {
				t.Fatalf("%s has %v, %v", path, all, err)
			}
		}
		if all, _ := os.ReadDir(folder); only != "" && len(all) > 3 {
			t.Fatalf("more than the one file %q: %v", only, all)
		}
		if err := filepath.WalkDir(folder, func(path string, e os.DirEntry, err error) error {
			if err == nil && !e.IsDir() && !e.Type().IsRegular() && e.Name() != "link" {
				t.Errorf("%s is %v", path, e.Type())
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	})
}

// No record of the host can break the screen that the page gets.
func FuzzTerminalRecords(f *testing.F) {
	f.Add([]byte(screen(20, 3, "one", "two", "three") + screen(20, 3, "", "2a") + screen(10, 2, "a", "b")))
	f.Add([]byte(screenOf(object{"cols": 2, "rows": 1, "lines": []object{{"row": 0, "runs": []object{{"text": "é\u0301\u202e", "cols": 2, "fg": "#00ff00", "bg": "256"}}}}})))
	f.Fuzz(func(t *testing.T, in []byte) {
		s := &Session{}
		term := &terminal{c: scope{s: s}, news: newNews(), state: terminalOpening}
		for line := range bytes.Lines(in) {
			var rec terminalRecord
			if json.Unmarshal(line, &rec) != nil || !term.show(rec) {
				continue
			}
			v, _ := term.since("")
			if v.Cols < 1 || v.Cols > mostCols || v.Rows < 1 || v.Rows > mostRows || len(v.Lines) != v.Rows || v.At.Row >= v.Rows {
				t.Fatalf("%+v", v)
			}
			for i, l := range v.Lines {
				cols := 0
				for _, r := range l.Runs {
					cols += r.Cols
					if !r.FG.valid() || !r.BG.valid() || strings.ContainsFunc(string(r.Text), unicode.IsControl) {
						t.Fatalf("%+v", r)
					}
				}
				if l.Row != i || l.Runs == nil || cols > v.Cols {
					t.Fatalf("%+v", l)
				}
			}
		}
	})
}

// A shell on the host gives a command each argument as it was.
func FuzzShellCommand(f *testing.F) {
	if onWindows {
		f.Skip("needs a shell of Linux")
	}
	f.Add("it's $HOME `id` \\ ! \"x\" *", "-n")
	f.Add("", "é\n\t;&|<>(){}[]#~")
	f.Fuzz(func(t *testing.T, one, two string) {
		if !utf8.ValidString(one) || !utf8.ValidString(two) || strings.Contains(one+two, "\x00") || len(one+two) > 4<<10 {
			t.Skip()
		}
		out, err := exec.Command("sh", "-c", shellCommand([]string{"printf", "%s\\0", one, two})).Output()
		if err != nil || string(out) != one+"\x00"+two+"\x00" {
			t.Fatalf("%q, %v", out, err)
		}
	})
}
