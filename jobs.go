package main

// Copying and moving, between the PC and a server or within one of them. Each lot is a job that
// carries on by itself and can be stopped.

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type jobAsk struct {
	ID    string   `json:"id"`   // the window picks it, so it knows the job before the first news of it
	From  string   `json:"from"` // "pc" or a connection
	Paths []string `json:"paths"`
	To    string   `json:"to"`
	Dir   string   `json:"dir"`
	Move  bool     `json:"move"`
	Clash string   `json:"clash"` // when a file is already there: "replace", "skip" or "newer"
}

type Job struct {
	mu      sync.Mutex
	id      string
	title   string
	up      bool // towards the server
	state   string
	file    string
	total   int64
	done    int64
	files   int
	filesOK int
	skipped int
	errs    []string
	start   time.Time
	end     time.Time
	speed   float64
	lastAt  time.Time
	lastN   int64
	stop    chan struct{}
	stopped bool
	to, dir string
	from    string
	move    bool
}

type jobView struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Up      bool     `json:"up"`
	State   string   `json:"state"` // counting, copying, done, stopped, failed
	File    string   `json:"file"`
	Total   int64    `json:"total"`
	Done    int64    `json:"done"`
	Files   int      `json:"files"`
	FilesOK int      `json:"filesOK"`
	Skipped int      `json:"skipped"`
	Errors  []string `json:"errors"`
	Speed   float64  `json:"speed"`
	To      string   `json:"to"`
	Dir     string   `json:"dir"`
	From    string   `json:"from"`
	Move    bool     `json:"move"`
}

func (j *Job) view() jobView {
	j.mu.Lock()
	defer j.mu.Unlock()
	return jobView{j.id, j.title, j.up, j.state, j.file, j.total, j.done, j.files, j.filesOK, j.skipped, append([]string{}, j.errs...), j.speed, j.to, j.dir, j.from, j.move}
}

func (j *Job) busy() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.state == "counting" || j.state == "copying"
}

func (j *Job) add(n int64) error {
	j.mu.Lock()
	j.done += n
	if d := time.Since(j.lastAt); d > 700*time.Millisecond {
		now := float64(j.done-j.lastN) / d.Seconds()
		if j.speed == 0 {
			j.speed = now
		} else {
			j.speed = j.speed*.6 + now*.4
		}
		j.lastAt, j.lastN = time.Now(), j.done
	}
	j.mu.Unlock()
	select {
	case <-j.stop:
		return errStopped
	default:
		return nil
	}
}

func (j *Job) fail(s string) {
	j.mu.Lock()
	if len(j.errs) < 200 {
		j.errs = append(j.errs, s)
	}
	j.mu.Unlock()
}

var errStopped = errors.New("stopped")

type counted struct {
	r   io.Reader
	add func(int64) error
}

func (c *counted) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	if e := c.add(int64(n)); e != nil {
		return n, e
	}
	return n, err
}

type countedW struct {
	w   io.Writer
	add func(int64) error
}

func (c *countedW) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	if e := c.add(int64(n)); e != nil {
		return n, e
	}
	return n, err
}

// clashes lists the top-level names that are already where the files are going.
func (a *App) clashes(q *jobAsk) (any, error) {
	dst, err := a.fs(q.To)
	if err != nil {
		return nil, err
	}
	have, err := dst.ReadDir(dst.Clean(q.Dir))
	if err != nil {
		return nil, err
	}
	_, pc := dst.(pcFS)
	key := func(s string) string {
		if pc {
			return strings.ToLower(s)
		}
		return s
	}
	there := map[string]bool{}
	for _, h := range have {
		there[key(h.Name())] = true
	}
	src, err := a.fs(q.From)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, p := range q.Paths {
		if n := dst.SafeName(src.Base(p)); there[key(n)] {
			out[n] = true
		}
	}
	return map[string]any{"names": sortedNames(out)}, nil
}

func (a *App) startJob(q *jobAsk) (any, error) {
	src, err := a.pickFS(q.From, true)
	if err != nil {
		return nil, err
	}
	dst, err := a.pickFS(q.To, true)
	if err != nil {
		return nil, err
	}
	if len(q.Paths) == 0 {
		return nil, errors.New("Pick something first.")
	}
	dir := dst.Clean(q.Dir)
	if dir == drives {
		return nil, errors.New("Open a drive or folder first.")
	}
	if i, err := dst.Stat(dir); err != nil || !i.IsDir() {
		return nil, errors.New("That folder isn't there any more.")
	}
	if q.From == q.To {
		for _, p := range q.Paths {
			if within(src, p, dir) {
				return nil, errors.New("A folder can't go inside itself.")
			}
			if q.Move && src.Dir(p) == dir {
				return nil, errors.New("It's already there.")
			}
		}
	}
	title := src.Base(q.Paths[0])
	if n := len(q.Paths) - 1; n > 0 {
		title += " and " + strconv.Itoa(n) + " more"
	}
	id := q.ID
	if len(id) < 6 || len(id) > 40 {
		id = newID(6)
	}
	j := &Job{id: id, title: title, up: q.To != "pc", state: "counting", start: time.Now(), lastAt: time.Now(), stop: make(chan struct{}), to: q.To, dir: dir, from: q.From, move: q.Move}
	a.mu.Lock()
	a.jobs = append(a.jobs, j)
	a.mu.Unlock()
	go func() {
		tick := time.NewTicker(250 * time.Millisecond)
		fin := make(chan bool)
		go func() {
			a.runJob(j, src, dst, q, dir)
			close(fin)
		}()
		for {
			select {
			case <-tick.C:
				a.tell("job", j.view())
			case <-fin:
				tick.Stop()
				a.tell("job", j.view())
				return
			}
		}
	}()
	return map[string]string{"id": j.id}, nil
}

type copyItem struct {
	from, to string
	size     int64
	time     time.Time
}

func (a *App) runJob(j *Job, src, dst FS, q *jobAsk, dir string) {
	stopped := func() bool {
		select {
		case <-j.stop:
			return true
		default:
			return false
		}
	}
	// moving within the same place is only a new name, when nothing's in the way
	paths := q.Paths
	if q.Move && q.From == q.To {
		paths = nil
		for _, p := range q.Paths {
			if src.Rename(p, dst.Join(dir, src.Base(p))) == nil {
				j.mu.Lock()
				j.files++
				j.filesOK++
				j.mu.Unlock()
			} else {
				paths = append(paths, p)
			}
		}
	}
	var items []copyItem
	var dirs []string // folders copied from, deepest last, to clear away after a move
	used := map[string]bool{}
	_, pc := dst.(pcFS)
	place := func(d, name string) string {
		n := dst.SafeName(name)
		stem, ext := n, filepath.Ext(n)
		stem = strings.TrimSuffix(n, ext)
		for i := 2; ; i++ {
			p := dst.Join(d, n)
			k := p
			if pc {
				k = strings.ToLower(p) // Windows can't tell readme from README
			}
			if !used[k] {
				used[k] = true
				return p
			}
			n = stem + " (" + strconv.Itoa(i) + ")" + ext
		}
	}
	var scan func(from, to string, top bool)
	scan = func(from, to string, top bool) {
		if stopped() {
			return
		}
		i, err := src.Lstat(from)
		link := err == nil && i.Mode()&fs.ModeSymlink != 0
		if link {
			i, err = src.Stat(from)
		}
		if err != nil {
			j.fail(src.Base(from) + ": " + plain(err))
			return
		}
		if link && i.IsDir() && !top {
			j.fail(src.Base(from) + ": left out, because it's a link to another folder.")
			return
		}
		if !i.IsDir() {
			if !i.Mode().IsRegular() {
				j.fail(src.Base(from) + ": left out, because it isn't an ordinary file.")
				return
			}
			items = append(items, copyItem{from, to, i.Size(), i.ModTime()})
			j.mu.Lock()
			j.files++
			j.total += i.Size()
			j.mu.Unlock()
			return
		}
		if d, err := dst.Stat(to); err == nil && !d.IsDir() {
			j.fail(src.Base(from) + ": there's a file with that name.")
			return
		} else if err != nil {
			if err := dst.Mkdir(to); err != nil {
				j.fail(src.Base(from) + ": " + plain(err))
				return
			}
		}
		if !link {
			dirs = append(dirs, from)
		}
		kids, err := src.ReadDir(from)
		if err != nil {
			j.fail(src.Base(from) + ": " + plain(err))
			return
		}
		for _, k := range kids {
			scan(src.Join(from, k.Name()), place(to, k.Name()), false)
		}
	}
	for _, p := range paths {
		to := place(dir, src.Base(p))
		if q.From == q.To && to == p { // a copy next to itself
			ext := filepath.Ext(src.Base(p))
			stem := strings.TrimSuffix(src.Base(p), ext)
			for i := 1; ; i++ {
				n := stem + " - copy"
				if i > 1 {
					n += " " + strconv.Itoa(i)
				}
				to = dst.Join(dir, n+ext)
				if _, err := dst.Lstat(to); err != nil {
					break
				}
			}
		}
		scan(p, to, true)
	}
	j.mu.Lock()
	j.state, j.lastAt, j.lastN = "copying", time.Now(), 0
	j.mu.Unlock()

	next := make(chan copyItem)
	var wg sync.WaitGroup
	for range 4 { // several small files at once
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range next {
				if stopped() {
					continue
				}
				a.copyOne(j, src, dst, it, q)
			}
		}()
	}
	for _, it := range items {
		next <- it
	}
	close(next)
	wg.Wait()
	if q.Move && !stopped() {
		sort.Slice(dirs, func(x, y int) bool { return len(dirs[x]) > len(dirs[y]) })
		for _, d := range dirs {
			src.Remove(d) // only goes if it's empty, so anything skipped stays
		}
	}
	j.mu.Lock()
	j.end, j.file = time.Now(), ""
	switch {
	case j.stopped:
		j.state = "stopped"
	case len(j.errs) > 0:
		j.state = "failed"
	default:
		j.state = "done"
	}
	j.mu.Unlock()
}

func (a *App) copyOne(j *Job, src, dst FS, it copyItem, q *jobAsk) {
	name := src.Base(it.from)
	j.mu.Lock()
	j.file = name
	j.mu.Unlock()
	if have, err := dst.Stat(it.to); err == nil {
		if q.Clash == "skip" || q.Clash == "none" || (q.Clash == "newer" && !it.time.Truncate(time.Second).After(have.ModTime())) || q.Clash == "" {
			j.mu.Lock()
			j.skipped++
			j.total -= it.size
			j.mu.Unlock()
			return
		}
	}
	r, err := src.Open(it.from)
	if err == nil {
		var here int64
		err = putFile(dst, it.to, &counted{r, func(n int64) error {
			j.mu.Lock()
			here += n
			j.mu.Unlock()
			return j.add(n)
		}}, it.time)
		r.Close()
		if err == nil && here != it.size { // it grew or shrank meanwhile, like a log does
			j.mu.Lock()
			j.total += here - it.size
			j.mu.Unlock()
		}
	}
	if err == nil && q.Move {
		if err = src.Remove(it.from); err != nil {
			err = errors.New("copied, but the original couldn't be removed. " + plain(err))
		}
	}
	if err != nil {
		if !errors.Is(err, errStopped) {
			select {
			case <-j.stop:
			default:
				j.fail(name + ": " + plain(err))
			}
		}
		return
	}
	j.mu.Lock()
	j.filesOK++
	j.mu.Unlock()
}

func (a *App) cancelJob(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, j := range a.jobs {
		if j.id == id {
			j.mu.Lock()
			if !j.stopped && (j.state == "counting" || j.state == "copying") {
				j.stopped = true
				close(j.stop)
			}
			j.mu.Unlock()
		}
	}
}

func (a *App) clearJobs() {
	a.mu.Lock()
	keep := a.jobs[:0:0]
	for _, j := range a.jobs {
		if j.busy() {
			keep = append(keep, j)
		}
	}
	a.jobs = keep
	a.mu.Unlock()
	a.changed()
}

func (a *App) working() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, j := range a.jobs {
		if j.busy() {
			return true
		}
	}
	return false
}

// upload takes one file dropped on the window from Windows. rel is its path under dir, since a
// dropped folder arrives file by file.
func (a *App) upload(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f, err := a.pickFS(q.Get("fs"), true)
	if err != nil {
		failCode(w, 400, plain(err))
		return
	}
	rel, _ := url.PathUnescape(q.Get("rel"))
	dir := f.Clean(q.Get("dir"))
	parts := strings.Split(rel, "/")
	for _, d := range parts[:len(parts)-1] {
		dir = f.Join(dir, f.SafeName(d))
		if i, err := f.Stat(dir); err == nil && i.IsDir() {
			continue
		}
		if err := f.Mkdir(dir); err != nil && !errors.Is(err, errExists) {
			failCode(w, 400, plain(err))
			return
		}
	}
	if q.Get("folder") == "1" { // an empty folder: rel ends in "/"
		reply(w, map[string]bool{"ok": true})
		return
	}
	to := f.Join(dir, f.SafeName(parts[len(parts)-1]))
	ms, _ := strconv.ParseInt(q.Get("time"), 10, 64)
	mtime := time.Time{}
	if ms > 0 {
		mtime = time.UnixMilli(ms)
	}
	if have, err := f.Stat(to); err == nil {
		c := q.Get("clash")
		if c != "replace" && !(c == "newer" && mtime.Truncate(time.Second).After(have.ModTime())) {
			reply(w, map[string]bool{"skipped": true})
			return
		}
	}
	if err := putFile(f, to, r.Body, mtime); err != nil {
		failCode(w, 400, plain(err))
		return
	}
	reply(w, map[string]bool{"ok": true})
}
