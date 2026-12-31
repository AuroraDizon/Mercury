package main

// Searching a folder and everything under it, on this PC or on a server. Several folders are read at
// once, and what's found is sent to the window as it comes.

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const findMax = 5000 // more than anyone reads; the search says so when it stops there

type findHit struct {
	Path string `json:"path"`
	In   string `json:"in"` // the folder it's in; entry has "dir" already
	entry
}

type findScan struct {
	mu     sync.Mutex
	id     string
	state  string // looking, done, stopped
	dirs   int
	unread int
	full   bool
	fresh  []findHit // found since the last time the window was told
	found  int
	stop   chan struct{}
	once   sync.Once
}

func (s *findScan) cancel() { s.once.Do(func() { close(s.stop) }) }
func (s *findScan) stopped() bool {
	select {
	case <-s.stop:
		return true
	default:
		return false
	}
}

// view gives what's new since the last view
func (s *findScan) view() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	hits := s.fresh
	if hits == nil {
		hits = []findHit{}
	}
	s.fresh = nil
	return map[string]any{"id": s.id, "state": s.state, "dirs": s.dirs, "unread": s.unread, "full": s.full, "found": s.found, "hits": hits}
}

// matcher: every word has to be in the name, in any order. With * or ? it's a pattern, like *.mkv.
func matcher(text string) func(string) bool {
	text = strings.ToLower(strings.TrimSpace(text))
	if strings.ContainsAny(text, "*?") {
		return func(n string) bool { ok, _ := filepath.Match(text, strings.ToLower(n)); return ok }
	}
	words := strings.Fields(text)
	return func(n string) bool {
		n = strings.ToLower(n)
		for _, w := range words {
			if !strings.Contains(n, w) {
				return false
			}
		}
		return len(words) > 0
	}
}

func (a *App) findStart(name, id, dir, text string, hidden bool) (any, error) {
	f, err := a.pickFS(id, true)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("Type something to look for.")
	}
	s := &findScan{id: name, state: "looking", stop: make(chan struct{})}
	a.mu.Lock()
	if a.find != nil {
		a.find.cancel()
	}
	a.find = s
	a.mu.Unlock()
	go func() {
		fin := make(chan bool)
		go func() { s.run(f, f.Clean(dir), matcher(text), hidden); close(fin) }()
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				a.tell("find", s.view())
			case <-fin:
				a.tell("find", s.view())
				return
			}
		}
	}()
	return map[string]string{"id": s.id}, nil
}

func (a *App) findStop(name string) {
	a.mu.Lock()
	s := a.find
	a.mu.Unlock()
	if s != nil && s.id == name {
		s.cancel()
	}
}

func (s *findScan) run(f FS, top string, match func(string) bool, hidden bool) {
	workers := 16
	if _, pc := f.(pcFS); !pc {
		workers = 6
	}
	var mu sync.Mutex
	cond := sync.NewCond(&mu)
	todo, busy := []string{top}, 0
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				for len(todo) == 0 && busy > 0 {
					cond.Wait()
				}
				if len(todo) == 0 || s.stopped() {
					todo = nil
					mu.Unlock()
					cond.Broadcast()
					return
				}
				dir := todo[len(todo)-1]
				todo = todo[:len(todo)-1]
				busy++
				mu.Unlock()
				more := s.folder(f, dir, match, hidden)
				mu.Lock()
				busy--
				todo = append(todo, more...)
				mu.Unlock()
				cond.Broadcast()
			}
		}()
	}
	wg.Wait()
	s.mu.Lock()
	s.state = "done"
	if s.stopped() && !s.full {
		s.state = "stopped"
	}
	s.mu.Unlock()
}

// folder looks at what's in one folder, and gives the folders in it to look in next. Links aren't followed.
func (s *findScan) folder(f FS, dir string, match func(string) bool, hidden bool) (more []string) {
	kids, err := f.ReadDir(dir)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dirs++
	if err != nil {
		s.unread++
		return nil
	}
	for _, i := range kids {
		n, hid := i.Name(), strings.HasPrefix(i.Name(), ".") || dir != drives && hiddenOnPC(i)
		if hid && !hidden || strings.EqualFold(n, "$RECYCLE.BIN") {
			continue
		}
		p := f.Join(dir, n)
		if i.IsDir() {
			if dir == drives {
				p = f.Clean(n)
			}
			more = append(more, p)
		}
		if dir == drives || !match(n) {
			continue
		}
		if s.found >= findMax {
			s.full = true
			s.cancel()
			return nil
		}
		s.found++
		s.fresh = append(s.fresh, findHit{p, dir, entry{Name: n, Dir: i.IsDir(), Link: i.Mode()&fs.ModeSymlink != 0, Size: i.Size(), Time: i.ModTime().Unix(), Mode: modeText(i.Mode()), Oct: octal(i.Mode()), Owner: f.Owner(i), Hidden: hid}})
	}
	return more
}
