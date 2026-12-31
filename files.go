package main

// Files, the same way on both sides: FS is either this PC or a server over SFTP.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

type FS interface {
	Clean(p string) string // a full, tidy path ("" is where you start)
	Join(dir, name string) string
	Dir(p string) string // the folder above; the same path at the top
	Base(p string) string
	SafeName(name string) string // a name this side can hold
	ReadDir(p string) ([]fs.FileInfo, error)
	Stat(p string) (fs.FileInfo, error)
	Lstat(p string) (fs.FileInfo, error)
	Mkdir(p string) error
	Rename(from, to string) error // never replaces what's there
	Replace(from, to string) error
	Remove(p string) error // one file, link or empty folder, for good
	Trash(p string) error  // the Recycle Bin on the PC; for good on a server
	Open(p string) (io.ReadCloser, error)
	Create(p string) (io.WriteCloser, error)
	Chmod(p string, m fs.FileMode) error
	Chtimes(p string, t time.Time) error
	Real(p string) string
	Owner(fi fs.FileInfo) string
}

func (a *App) fs(id string) (FS, error) { return a.pickFS(id, false) }

func (a *App) pickFS(id string, bulk bool) (FS, error) {
	if id == "pc" {
		return pcFS{}, nil
	}
	c := a.conn(id)
	if c == nil {
		return nil, errors.New("That connection is closed.")
	}
	if c.Dead != "" {
		return nil, errors.New(c.Dead)
	}
	if c.files == nil {
		return nil, errors.New(c.NoFile)
	}
	if bulk {
		return srvFS{c, c.bulk}, nil
	}
	return srvFS{c, c.files}, nil
}

// ---------------------------------------------------------------- this PC

type pcFS struct{}

const drives = "This PC" // the list of drives, above C:\

func (pcFS) Clean(p string) string {
	if p == "" {
		if h, err := os.UserHomeDir(); err == nil {
			return h
		}
	}
	if p == drives && (runtime.GOOS == "windows" || inPhone()) {
		return p
	}
	if len(p) == 2 && p[1] == ':' {
		p += `\`
	}
	if strings.HasPrefix(p, "~") {
		if h, err := os.UserHomeDir(); err == nil {
			p = h + p[1:]
		}
	}
	return filepath.Clean(p)
}
func (pcFS) Join(d, n string) string {
	if d == drives {
		return n
	}
	return filepath.Join(d, n)
}
func (pcFS) Dir(p string) string {
	if p == drives {
		return p
	}
	if inPhone() && phoneRoot(p) {
		return drives
	}
	if d := filepath.Dir(p); d != p {
		return d
	}
	if runtime.GOOS == "windows" {
		return drives
	}
	return p
}
func (pcFS) Base(p string) string { return filepath.Base(p) }

// SafeName turns a server's file name into one Windows allows. It also makes sure a name can
// never lead out of the folder it's put in.
func (pcFS) SafeName(n string) string {
	n = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, n)
	n = strings.TrimRight(n, ". ")
	if n == "" {
		return "_"
	}
	stem, _, _ := strings.Cut(strings.ToUpper(n), ".")
	stem = strings.TrimSpace(stem)
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return "_" + n
	}
	if r := []rune(stem); len(r) == 4 && (string(r[:3]) == "COM" || string(r[:3]) == "LPT") && strings.ContainsRune("0123456789¹²³", r[3]) {
		return "_" + n
	}
	return n
}
func (pcFS) ReadDir(p string) ([]fs.FileInfo, error) {
	if p == drives {
		return driveList(), nil
	}
	ds, err := os.ReadDir(p)
	if err != nil && len(ds) == 0 {
		return nil, err
	}
	out := make([]fs.FileInfo, 0, len(ds))
	for _, d := range ds {
		if i, err := d.Info(); err == nil {
			out = append(out, i)
		}
	}
	return out, nil
}
func (pcFS) Stat(p string) (fs.FileInfo, error)  { return os.Stat(p) }
func (pcFS) Lstat(p string) (fs.FileInfo, error) { return os.Lstat(p) }
func (pcFS) Mkdir(p string) error                { return os.Mkdir(p, 0o755) }
func (pcFS) Rename(from, to string) error {
	if a, err := os.Lstat(to); err == nil {
		// changing only capitals is the same file on Windows
		if b, err := os.Lstat(from); err != nil || !os.SameFile(a, b) {
			return errExists
		}
	}
	return os.Rename(from, to)
}
func (pcFS) Replace(from, to string) error { return os.Rename(from, to) }
func (pcFS) Remove(p string) error         { return os.Remove(p) }
func (pcFS) Trash(p string) error {
	if len(filepath.Clean(p)) < 4 || filepath.Dir(p) == p || phoneRoot(filepath.Clean(p)) {
		return errors.New("That's a whole drive.")
	}
	return recycle(p)
}
func (pcFS) Open(p string) (io.ReadCloser, error)    { return os.Open(p) }
func (pcFS) Create(p string) (io.WriteCloser, error) { return os.Create(p) }
func (pcFS) Chmod(p string, m fs.FileMode) error     { return os.Chmod(p, m) }
func (pcFS) Chtimes(p string, t time.Time) error     { return os.Chtimes(p, t, t) }
func (pcFS) Real(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}
func (pcFS) Owner(fs.FileInfo) string { return "" }

// ---------------------------------------------------------------- a server

type srvFS struct {
	c *Conn
	f *sftp.Client
}

func (s srvFS) Clean(p string) string {
	if p == "" || p == "~" {
		return s.c.Home
	}
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return path.Join(s.c.Home, rest)
	}
	if !path.IsAbs(p) {
		return path.Join(s.c.Home, p)
	}
	return path.Clean(p)
}
func (srvFS) Join(d, n string) string { return path.Join(d, n) }
func (srvFS) Dir(p string) string     { return path.Dir(p) }
func (srvFS) Base(p string) string    { return path.Base(p) }
func (srvFS) SafeName(n string) string {
	n = strings.ReplaceAll(strings.ReplaceAll(n, "/", "_"), "\x00", "_")
	if n == "" || n == "." || n == ".." {
		return "_"
	}
	return n
}
func (s srvFS) ReadDir(p string) ([]fs.FileInfo, error) { return s.f.ReadDir(p) }
func (s srvFS) Stat(p string) (fs.FileInfo, error)      { return s.f.Stat(p) }
func (s srvFS) Lstat(p string) (fs.FileInfo, error)     { return s.f.Lstat(p) }
func (s srvFS) Mkdir(p string) error {
	if _, err := s.f.Lstat(p); err == nil {
		return errExists
	}
	return s.f.Mkdir(p)
}
func (s srvFS) Rename(from, to string) error {
	if _, err := s.f.Lstat(to); err == nil {
		return errExists
	}
	return s.f.Rename(from, to)
}
func (s srvFS) Replace(from, to string) error {
	if _, ok := s.f.HasExtension("posix-rename@openssh.com"); ok {
		return s.f.PosixRename(from, to)
	}
	s.f.Remove(to)
	return s.f.Rename(from, to)
}
func (s srvFS) Remove(p string) error {
	i, err := s.f.Lstat(p)
	if err != nil {
		return err
	}
	if i.IsDir() {
		return s.f.RemoveDirectory(p)
	}
	return s.f.Remove(p)
}
func (s srvFS) Trash(p string) error {
	if p == "/" {
		return errors.New("That's the whole server.")
	}
	i, err := s.f.Lstat(p) // a link to a folder is only a link
	if err != nil {
		return err
	}
	if i.IsDir() {
		kids, err := s.f.ReadDir(p)
		if err != nil {
			return err
		}
		for _, k := range kids {
			if err := s.Trash(path.Join(p, k.Name())); err != nil {
				return err
			}
		}
		return s.f.RemoveDirectory(p)
	}
	return s.f.Remove(p)
}
func (s srvFS) Open(p string) (io.ReadCloser, error) { return s.f.Open(p) }
func (s srvFS) Create(p string) (io.WriteCloser, error) {
	return s.f.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
}
func (s srvFS) Chmod(p string, m fs.FileMode) error { return s.f.Chmod(p, m) }
func (s srvFS) Chtimes(p string, t time.Time) error { return s.f.Chtimes(p, t, t) }
func (s srvFS) Real(p string) string {
	if r, err := s.f.RealPath(p); err == nil {
		return r
	}
	return p
}

// Owner gives names like "wren:users", read once from the server's own lists.
func (s srvFS) Owner(fi fs.FileInfo) string {
	st, ok := fi.Sys().(*sftp.FileStat)
	if !ok {
		return ""
	}
	n := &s.c.names
	n.Do(func() {
		read := func(p string) map[uint32]string {
			out := map[uint32]string{}
			f, err := s.f.Open(p)
			if err != nil {
				return out
			}
			defer f.Close()
			sc := bufio.NewScanner(io.LimitReader(f, 1<<20))
			for sc.Scan() {
				if v := strings.Split(sc.Text(), ":"); len(v) > 2 {
					if id, err := strconv.ParseUint(v[2], 10, 32); err == nil {
						out[uint32(id)] = v[0]
					}
				}
			}
			return out
		}
		n.user, n.group = read("/etc/passwd"), read("/etc/group")
	})
	name := func(m map[uint32]string, id uint32) string {
		if v := m[id]; v != "" {
			return v
		}
		return strconv.FormatUint(uint64(id), 10)
	}
	return name(n.user, st.UID) + ":" + name(n.group, st.GID)
}

// ---------------------------------------------------------------- what the file panes ask for

var errExists = errors.New("Something with that name is already there.")

type entry struct {
	Name   string `json:"name"`
	Dir    bool   `json:"dir"`
	Link   bool   `json:"link,omitempty"`
	Broken bool   `json:"broken,omitempty"`
	Size   int64  `json:"size"`
	Time   int64  `json:"time"`
	Mode   string `json:"mode"` // rwxr-xr-x
	Oct    string `json:"oct"`
	Owner  string `json:"owner,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
	Base   string `json:"base,omitempty"` // what to show when that isn't the name
}
type listing struct {
	Path    string  `json:"path"`
	Up      string  `json:"up"` // empty at the top
	Entries []entry `json:"entries"`
}

func list(f FS, p string) (*listing, error) {
	p = f.Clean(p)
	kids, err := f.ReadDir(p)
	if err != nil {
		return nil, err
	}
	l := &listing{Path: p, Entries: make([]entry, 0, len(kids))}
	if up := f.Dir(p); up != p {
		l.Up = up
	}
	for _, i := range kids {
		e := entry{Name: i.Name(), Dir: i.IsDir(), Size: i.Size(), Time: i.ModTime().Unix(), Mode: modeText(i.Mode()), Oct: octal(i.Mode()), Owner: f.Owner(i),
			Hidden: strings.HasPrefix(i.Name(), ".") || hiddenOnPC(i)}
		if i.Mode()&fs.ModeSymlink != 0 {
			e.Link = true
			if t, err := f.Stat(f.Join(p, i.Name())); err == nil {
				e.Dir, e.Size, e.Time = t.IsDir(), t.Size(), t.ModTime().Unix()
			} else {
				e.Broken = true
			}
		}
		if p == drives && inPhone() {
			e.Base, e.Size = placeName(e.Name), 0
		}
		l.Entries = append(l.Entries, e)
	}
	return l, nil
}

func modeText(m fs.FileMode) string { return m.Perm().String()[1:] }

func octal(m fs.FileMode) string {
	o := uint32(m.Perm())
	if m&fs.ModeSetuid != 0 {
		o |= 0o4000
	}
	if m&fs.ModeSetgid != 0 {
		o |= 0o2000
	}
	if m&fs.ModeSticky != 0 {
		o |= 0o1000
	}
	return strconv.FormatUint(uint64(o), 8)
}

func newFile(f FS, p string) error {
	if _, err := f.Lstat(p); err == nil {
		return errExists
	}
	w, err := f.Create(p)
	if err != nil {
		return err
	}
	return w.Close()
}

func rename(f FS, from, to string) error {
	if within(f, from, to) && from != to {
		return errors.New("A folder can't go inside itself.")
	}
	return f.Rename(from, to)
}

// within says whether p is dir itself or somewhere under it.
func within(f FS, dir, p string) bool {
	for {
		if p == dir {
			return true
		}
		up := f.Dir(p)
		if up == p {
			return false
		}
		p = up
	}
}

func deleteAll(f FS, paths []string) map[string]any {
	done, errs := 0, []string{}
	for _, p := range paths {
		if err := f.Trash(p); err != nil {
			errs = append(errs, f.Base(p)+": "+plain(err))
		} else {
			done++
		}
	}
	return map[string]any{"done": done, "errors": errs}
}

func chmodAll(f FS, paths []string, mode string, deep bool) error {
	n, err := strconv.ParseUint(mode, 8, 32)
	if err != nil || n > 0o7777 {
		return errors.New("Permissions look like 644 or 755.")
	}
	// folders need "x" wherever they have "r", or nobody can open them
	dirN := n | (n&0o444)>>2
	bits := func(n uint64) fs.FileMode {
		m := fs.FileMode(n & 0o777)
		if n&0o4000 != 0 {
			m |= fs.ModeSetuid
		}
		if n&0o2000 != 0 {
			m |= fs.ModeSetgid
		}
		if n&0o1000 != 0 {
			m |= fs.ModeSticky
		}
		return m
	}
	var walk func(p string, top bool) error
	walk = func(p string, top bool) error {
		i, err := f.Lstat(p)
		if err != nil {
			return err
		}
		if i.Mode()&fs.ModeSymlink != 0 && !top {
			return nil
		}
		m := bits(n)
		if i.IsDir() && deep {
			m = bits(dirN)
		}
		if err := f.Chmod(p, m); err != nil {
			return err
		}
		if !i.IsDir() || !deep {
			return nil
		}
		kids, err := f.ReadDir(p)
		if err != nil {
			return err
		}
		for _, k := range kids {
			if err := walk(f.Join(p, k.Name()), false); err != nil {
				return err
			}
		}
		return nil
	}
	for _, p := range paths {
		if err := walk(p, true); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- the editor

const editMax = 4 << 20

type textFile struct {
	Path  string `json:"path"`
	Text  string `json:"text"`
	MTime int64  `json:"mtime"`
	CRLF  bool   `json:"crlf"`
	Not   string `json:"not,omitempty"` // why it can't be edited here
}

func readText(f FS, p string) (*textFile, error) {
	i, err := f.Stat(p)
	if err != nil {
		return nil, err
	}
	if !i.Mode().IsRegular() {
		return nil, errors.New("That isn't an ordinary file.")
	}
	t := &textFile{Path: p, MTime: i.ModTime().Unix()}
	if i.Size() > editMax {
		t.Not = "big"
		return t, nil
	}
	r, err := f.Open(p)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, editMax+1))
	if err != nil {
		return nil, err
	}
	if len(b) > editMax {
		t.Not = "big"
	} else if !utf8.Valid(b) || strings.IndexByte(string(b), 0) >= 0 {
		t.Not = "binary"
	} else {
		t.Text = string(b)
		n := strings.Count(t.Text, "\n")
		t.CRLF = n > 0 && strings.Count(t.Text, "\r\n") == n
	}
	return t, nil
}

func writeText(f FS, p, text string, seen int64, force bool) (any, error) {
	if i, err := f.Stat(p); err == nil && seen != 0 && i.ModTime().Unix() != seen && !force {
		return map[string]bool{"changed": true}, nil
	}
	if err := putFile(f, p, strings.NewReader(text), time.Time{}); err != nil {
		return nil, err
	}
	i, err := f.Stat(p)
	if err != nil {
		return nil, err
	}
	return map[string]int64{"mtime": i.ModTime().Unix()}, nil
}

const partEnd = ".mercury-part"

// putFile writes a file so that a lost connection never leaves half of it: a copy is written
// beside it, then takes its place. Permissions stay as they were. Where that would change who
// owns the file (or the folder doesn't allow new files), it's written over instead.
func putFile(f FS, p string, r io.Reader, mtime time.Time) error {
	if i, err := f.Lstat(p); err == nil && i.Mode()&fs.ModeSymlink != 0 {
		p = f.Real(p) // change what the link points to, not the link
	}
	old, statErr := f.Stat(p)
	exists := statErr == nil
	if exists && old.IsDir() {
		return errors.New("There's a folder with that name.")
	}
	to, over := p+partEnd, false
	w, err := f.Create(to)
	if err != nil && exists {
		over = true
	} else if err != nil {
		return err
	} else if exists {
		if made, err := f.Stat(to); err == nil && f.Owner(made) != f.Owner(old) {
			w.Close()
			f.Remove(to)
			over = true
		}
	}
	if over {
		if w, err = f.Create(p); err != nil {
			return err
		}
		to = p
	}
	err = pour(w, r)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err == nil && !over && exists {
		if _, srv := f.(srvFS); srv {
			err = f.Chmod(to, old.Mode())
		}
	}
	if err == nil && !mtime.IsZero() {
		f.Chtimes(to, mtime) // nice to have
	}
	if err == nil && !over {
		err = f.Replace(to, p)
	}
	if err != nil && !over {
		f.Remove(to)
	}
	return err
}

// pour copies, using many requests at once to a server so distance doesn't slow it down.
func pour(w io.Writer, r io.Reader) error {
	if sf, ok := w.(*sftp.File); ok {
		_, err := sf.ReadFromWithConcurrency(r, 32)
		return err
	}
	if c, ok := r.(*counted); ok {
		if sf, ok := c.r.(*sftp.File); ok {
			_, err := sf.WriteTo(&countedW{w, c.add})
			return err
		}
	}
	_, err := io.CopyBuffer(struct{ io.Writer }{w}, struct{ io.Reader }{r}, make([]byte, 256<<10))
	return err
}

// plain puts an error in everyday words.
func plain(err error) string {
	s := err.Error()
	var pe *fs.PathError
	name := ""
	if errors.As(err, &pe) {
		name = " (" + pe.Path + ")"
	}
	switch {
	case errors.Is(err, fs.ErrPermission), strings.Contains(strings.ToLower(s), "permission denied"), strings.Contains(s, "Access is denied"):
		return "You don't have permission for that" + name + "."
	case errors.Is(err, fs.ErrNotExist):
		return "It isn't there any more" + name + "."
	case strings.Contains(s, "no space left"), strings.Contains(s, "not enough space"):
		return "The disk is full."
	case strings.Contains(s, "used by another process"):
		return "Another program is using it" + name + "."
	case errors.Is(err, sftp.ErrSSHFxFailure), s == "sftp: \"Failure\" (SSH_FX_FAILURE)":
		return "The server refused, without saying why."
	case strings.Contains(s, "connection lost"), errors.Is(err, io.ErrClosedPipe):
		return "The connection was lost."
	}
	return s
}

func hostPort(s *Server) string { return netJoin(s.Host, s.Port) }

func sortedNames(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

var _ = fmt.Sprint
