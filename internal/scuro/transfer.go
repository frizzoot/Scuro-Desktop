package scuro

import (
	"archive/tar"
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// spareDisk is what stays free on this computer when files of a host arrive.
	spareDisk = 1 << 30
	// maxPadding is what can follow the end of an archive.
	maxPadding = 1 << 20
	// stopLimit is for a host that does not end a copy that failed here.
	stopLimit = 10 * time.Second
)

// errNoEnd is an archive that goes on after its end.
var errNoEnd = errors.New("the archive has no end")

// outgoing is a set of files of this computer where a command on the host finds
// them. Call remove after the command. With a problem there are no files.
type outgoing struct {
	paths   []string
	remove  func()
	problem string
}

// incoming is a folder on the host in place of a folder of this computer. A
// command writes there, and then fetch brings what it wrote. Call remove at the end.
type incoming struct {
	path string
	// fetch refuses every name but this one, unless it is "".
	fetch   func(ctx context.Context, only string) (problem string)
	remove  func()
	problem string
}

// shared are the files of a computer that the host can read itself. One dialog
// returns files of one folder, so the folder needs one translation for all of them.
func shared(paths []string, at func(folder string) (string, bool), missing string) outgoing {
	folders := map[string]string{}
	out := make([]string, len(paths))
	size := 0
	for i, p := range paths {
		dir, name := filepath.Split(p)
		if _, known := folders[dir]; !known {
			folder, ok := at(dir)
			if !ok {
				return outgoing{problem: missing}
			}
			folders[dir] = folder
		}
		out[i] = path.Join(folders[dir], name)
		if !usablePath(out[i]) {
			return outgoing{problem: missing}
		}
		size += len(out[i]) + 3
	}
	if size > maxNames {
		return outgoing{problem: tooManyNames}
	}
	return outgoing{paths: out, remove: func() {}}
}

const tooManyNames = "These are too many files for one copy. Put them in a folder and choose the folder."

// sharedFolder is the same for a folder that a command writes to.
func sharedFolder(folder string, at func(folder string) (string, bool), missing string) incoming {
	path, ok := at(folder)
	if !ok {
		return incoming{problem: missing}
	}
	return incoming{path: path, fetch: func(context.Context, string) string { return "" }, remove: func() {}}
}

// send copies the files to a private folder on the host. They have a connection of
// their own, so the reads do not wait for them.
func (r *remote) send(ctx context.Context, files []string, size int64) outgoing {
	folder, remove, problem := r.folder(ctx)
	if problem != "" {
		return outgoing{problem: problem}
	}
	out := outgoing{remove: remove}
	names := 0
	for _, f := range files {
		at := path.Join(folder, filepath.Base(f))
		if !usablePath(at) {
			remove()
			return outgoing{problem: "Scuro cannot use the name " + line(filepath.Base(f)) + ". Rename it without quotation marks, backslashes or control characters."}
		}
		out.paths = append(out.paths, at)
		names += len(at) + 3
	}
	if names > maxNames {
		remove()
		return outgoing{problem: tooManyNames}
	}
	var unread error
	problem = r.carry(ctx, scuro("session", "-unpack", folder, "-bytes", strconv.FormatInt(size, 10)), func(in io.WriteCloser, _ io.Reader) error {
		defer in.Close()
		unread = pack(in, files)
		return unread
	})
	if problem != "" {
		remove()
		if local := (*fs.PathError)(nil); errors.As(unread, &local) {
			problem = "Desktop cannot read " + line(filepath.Base(local.Path)) + "."
		}
		return outgoing{problem: problem}
	}
	return out
}

func (r *remote) receive(ctx context.Context, folder string) incoming {
	at, remove, problem := r.folder(ctx)
	if problem != "" {
		return incoming{problem: problem}
	}
	return incoming{path: at, remove: remove, fetch: func(ctx context.Context, only string) string {
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		refused := ""
		problem := r.carry(ctx, scuro("session", "-pack", at), func(in io.WriteCloser, out io.Reader) error {
			in.Close()
			err := unpack(folder, only, out)
			local := (*fs.PathError)(nil)
			switch {
			case errors.As(err, &local):
				refused = "Desktop cannot save " + line(filepath.Base(local.Path)) + " on this computer. " + line(local.Err.Error())
			case errors.Is(err, errNoEnd), errors.Is(err, tar.ErrHeader):
				refused = r.target.Name + " sent a copy that Desktop cannot read."
			default:
				return err // the host can have the reason
			}
			stop() // it can still be sending
			return err
		})
		return cmp.Or(refused, problem)
	}}
}

// folder makes an empty private folder on the host. It is gone with the connection.
func (r *remote) folder(ctx context.Context) (path string, remove func(), problem string) {
	l, separate, problem := r.connect(ctx)
	switch {
	case separate:
		return "", nil, "This version of Scuro cannot copy files for another computer. Update Scuro on " + r.target.Name + "."
	case l == nil:
		return "", nil, problem
	}
	path, remove, problem = l.store(ctx, sessionRequest{Folder: true})
	if problem != "" {
		return "", nil, "Scuro could not make a directory for the copy on " + r.target.Name + ". " + problem
	}
	return path, remove, ""
}

// carry runs a command on a connection of its own, and talks with it.
func (r *remote) carry(ctx context.Context, argv []string, talk func(io.WriteCloser, io.Reader) error) (problem string) {
	args, problem := r.ssh(false, argv)
	if problem != "" {
		return problem
	}
	p, err := r.s.dial(args)
	if err != nil {
		return noSSHClient
	}
	defer context.AfterFunc(ctx, p.kill)()
	failed := talk(p.in, p.out)
	if failed != nil {
		p.in.Close()
		// The host can have a reason, but it cannot go on sending.
		defer time.AfterFunc(stopLimit, p.kill).Stop()
	}
	_, _ = io.Copy(io.Discard, p.out)
	diag, exit := p.wait()
	switch {
	case ctx.Err() != nil:
		return "The copy was cancelled."
	case exit == 255:
		return sshFailure(r.target.Name, r.login(), diag)
	case exit != 0:
		return result{exit: exit, stderr: diag}.failure()
	case failed != nil:
		return "The connection to " + r.target.Name + " ended before the copy was complete."
	}
	return ""
}

// pack writes files and folders with all that is in them, each under its own name.
// A file that changes its size now ends the copy.
func pack(out io.Writer, paths []string) error {
	w := tar.NewWriter(out)
	for _, picked := range paths {
		parent := filepath.Dir(picked)
		err := filepath.WalkDir(picked, func(at string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			name, err := filepath.Rel(parent, at)
			if err != nil {
				return err
			}
			if !plain(at, info.Mode()) {
				return &fs.PathError{Op: "copy", Path: at, Err: errors.New("a link or a special file")}
			}
			h := &tar.Header{Format: tar.FormatPAX, Name: filepath.ToSlash(name), Mode: int64(info.Mode().Perm()), ModTime: info.ModTime()}
			if entry.IsDir() {
				h.Typeflag = tar.TypeDir
				return w.WriteHeader(h)
			}
			f, err := os.Open(at)
			if err != nil {
				return err
			}
			defer f.Close()
			h.Typeflag, h.Size = tar.TypeReg, info.Size()
			if err := w.WriteHeader(h); err != nil {
				return err
			}
			_, err = io.CopyN(w, f, h.Size)
			if errors.Is(err, io.EOF) {
				return &fs.PathError{Op: "copy", Path: at, Err: err}
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	return w.Close()
}

// unpack makes the files and folders of an archive in folder. The names come from a
// machine, so none of them can lead out of the folder, and nothing is replaced.
// only is the one name that is allowed, or "".
func unpack(folder, only string, in io.Reader) error {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer root.Close()
	r := tar.NewReader(in)
	for n := 0; ; n++ {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			// Programs fill the last block of an archive. Nothing else comes after it.
			if n, err := io.Copy(io.Discard, io.LimitReader(in, maxPadding+1)); err != nil || n <= maxPadding {
				return err
			}
			return errNoEnd
		}
		if err != nil {
			return err
		}
		refuse := func(why string) error { return &fs.PathError{Op: "copy", Path: h.Name, Err: errors.New(why)} }
		name := filepath.FromSlash(path.Clean(h.Name))
		switch {
		case n >= maxFiles:
			return refuse("The copy has too many files.")
		case name == "." || !filepath.IsLocal(name) || onWindows && strings.ContainsAny(h.Name, `\:*?"<>|`):
			return refuse("This name is not possible on this computer.")
		case only != "" && (name != only || h.Typeflag != tar.TypeReg):
			return refuse("Scuro did not make this file.")
		case !hasRoom(folder, h.Size):
			return refuse("The disk has no space for it.")
		case h.Typeflag == tar.TypeDir:
			err = root.Mkdir(name, 0o777)
		case h.Typeflag == tar.TypeReg:
			err = unpackFile(root, name, h, r)
		default:
			return refuse("It is a link or a special file.")
		}
		if err != nil {
			return err
		}
	}
}

// hasRoom reports whether the disk of a folder can take size more bytes. The size comes
// from another computer, which must not fill this one.
func hasRoom(folder string, size int64) bool {
	free, err := freeDisk(folder)
	return err != nil || size >= 0 && free >= spareDisk && uint64(size) <= free-spareDisk
}

// unpackFile makes one file. A file that does not arrive completely is removed, so
// that what stays is complete.
func unpackFile(root *os.Root, name string, h *tar.Header, r io.Reader) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666|fs.FileMode(h.Mode&0o111))
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = root.Chtimes(name, h.ModTime, h.ModTime)
	}
	if err != nil {
		if left := root.Remove(name); left != nil && !errors.Is(left, fs.ErrNotExist) {
			return &fs.PathError{Op: "copy", Path: name, Err: errors.New("The file there is incomplete. Remove it.")}
		}
	}
	return err
}
