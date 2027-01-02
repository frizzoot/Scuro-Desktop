package scuro

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestPackAndUnpack(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	deep := filepath.Join("tree", strings.Repeat("long", 20), strings.Repeat("name", 30)+" é")
	for name, text := range map[string]string{"one file": "text", filepath.Join("tree", "empty"): "", deep: "deep"} {
		write(t, filepath.Join(from, name), text)
	}
	var archive bytes.Buffer
	if err := pack(&archive, []string{filepath.Join(from, "one file"), filepath.Join(from, "tree")}); err != nil {
		t.Fatal(err)
	}
	text := archive.Bytes()
	if err := unpack(to, "", bytes.NewReader(text)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one file", deep} {
		want, _ := os.ReadFile(filepath.Join(from, name))
		got, err := os.ReadFile(filepath.Join(to, name))
		if err != nil || string(got) != string(want) {
			t.Error(name, err)
		}
	}
	if err := unpack(to, "", bytes.NewReader(text)); err == nil {
		t.Error("replaced a file")
	}
	if err := unpack(t.TempDir(), "", bytes.NewReader(text[:len(text)/2])); err == nil {
		t.Error("half of an archive is complete")
	}
	if err := unpack(t.TempDir(), "one file", bytes.NewReader(text)); err == nil || !strings.Contains(err.Error(), "did not make this file") {
		t.Error(err)
	}
	if err := pack(io.Discard, []string{filepath.Join(from, "gone")}); err == nil {
		t.Error("a file that is gone was sent")
	}
}

// An archive comes from another host, so it cannot make anything outside the folder.
// The files that arrived before a failure stay. The one that did not arrive
// completely does not, and nothing that was there before changes.
func TestUnpackIncomplete(t *testing.T) {
	archive := func(names ...string) []byte {
		var b bytes.Buffer
		w := tar.NewWriter(&b)
		for _, name := range names {
			if err := w.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o600, Size: 2000, ModTime: time.Unix(1700000000, 0)}); err != nil {
				t.Fatal(err)
			}
			w.Write(bytes.Repeat([]byte("x"), 2000))
		}
		w.Flush()
		return b.Bytes()
	}
	files := func(folder string) map[string]int64 {
		all := map[string]int64{}
		entries, _ := os.ReadDir(folder)
		for _, e := range entries {
			info, _ := e.Info()
			all[e.Name()] = info.Size()
		}
		return all
	}
	whole := archive("notes.txt", "report.txt")
	for name, in := range map[string]io.Reader{
		"a short stream":   bytes.NewReader(whole[:len(whole)-1500]),
		"a cancelled copy": io.MultiReader(bytes.NewReader(whole[:len(whole)-1500]), iotest.ErrReader(io.ErrClosedPipe)),
	} {
		folder := t.TempDir()
		if err := unpack(folder, "", in); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if left := files(folder); !maps.Equal(left, map[string]int64{"notes.txt": 2000}) {
			t.Errorf("%s: %v", name, left)
		}
	}

	folder := t.TempDir()
	write(t, filepath.Join(folder, "report.txt"), "mine")
	if err := unpack(folder, "", bytes.NewReader(whole)); !errors.Is(err, fs.ErrExist) {
		t.Errorf("a file with this name: %v", err)
	}
	if left := files(folder); !maps.Equal(left, map[string]int64{"notes.txt": 2000, "report.txt": 4}) {
		t.Errorf("a file with this name: %v", left)
	}

	// What cannot be removed has a name in the message.
	if onWindows {
		return
	}
	folder = t.TempDir()
	stays := readerFunc(func([]byte) (int, error) {
		os.Remove(filepath.Join(folder, "report.txt"))
		os.MkdirAll(filepath.Join(folder, "report.txt", "in the way"), 0o700)
		return 0, io.ErrUnexpectedEOF
	})
	err := unpack(folder, "", io.MultiReader(bytes.NewReader(whole[:len(whole)-1500]), stays))
	if at := (*fs.PathError)(nil); !errors.As(err, &at) || at.Path != "report.txt" || !strings.Contains(at.Error(), "incomplete") {
		t.Errorf("a file that stays: %v", err)
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(b []byte) (int, error) { return f(b) }

func TestUnpackRefuses(t *testing.T) {
	for name, headers := range map[string][]tar.Header{
		"parent":       {{Name: "../out", Typeflag: tar.TypeReg}},
		"inner parent": {{Name: "a/../../out", Typeflag: tar.TypeReg}},
		"absolute":     {{Name: "/tmp/out", Typeflag: tar.TypeReg}},
		"itself":       {{Name: "./", Typeflag: tar.TypeDir}},
		"link":         {{Name: "a", Typeflag: tar.TypeSymlink, Linkname: "/etc"}},
		"hard link":    {{Name: "a", Typeflag: tar.TypeLink, Linkname: "/etc/passwd"}},
		"device":       {{Name: "a", Typeflag: tar.TypeChar}},
		"twice":        {{Name: "a", Typeflag: tar.TypeReg}, {Name: "a", Typeflag: tar.TypeReg}},
	} {
		var archive bytes.Buffer
		w := tar.NewWriter(&archive)
		for _, h := range headers {
			if err := w.WriteHeader(&h); err != nil {
				t.Fatal(name, err)
			}
		}
		w.Close()
		parent := t.TempDir()
		folder := filepath.Join(parent, "in")
		os.Mkdir(folder, 0o700)
		if err := unpack(folder, "", &archive); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if left, _ := os.ReadDir(parent); len(left) != 1 {
			t.Errorf("%s: %v", name, left)
		}
	}
}

// Another computer cannot fill the disk of this one, with a size that is true or not.
func TestUnpackLeavesRoom(t *testing.T) {
	old := freeDisk
	t.Cleanup(func() { freeDisk = old })
	var archive bytes.Buffer
	w := tar.NewWriter(&archive)
	if err := w.WriteHeader(&tar.Header{Name: "a", Typeflag: tar.TypeReg, Size: 4}); err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("text"))
	w.Close()
	for free, fits := range map[uint64]bool{0: false, spareDisk + 3: false, spareDisk + 4: true} {
		freeDisk = func(string) (uint64, error) { return free, nil }
		folder := t.TempDir()
		err := unpack(folder, "", bytes.NewReader(archive.Bytes()))
		left, _ := os.ReadDir(folder)
		if (err == nil) != fits || (len(left) == 1) != fits || !fits && !strings.Contains(err.Error(), "no space") {
			t.Errorf("%d free: %v %v", free, err, left)
		}
	}
	freeDisk = old
	if free, err := freeDisk(t.TempDir()); err != nil || free == 0 {
		t.Error(free, err)
	}
	// What follows the archive has a limit too.
	if err := unpack(t.TempDir(), "", io.MultiReader(&archive, endless{})); err == nil {
		t.Error("read without an end")
	}
}

type endless struct{}

func (endless) Read(b []byte) (int, error) { clear(b); return len(b), nil }
