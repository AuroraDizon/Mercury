package main

// The window's side of things: a small web server only this computer can reach, only with the
// key handed to Mercury's own window.

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

//go:embed web
var webFS embed.FS

type App struct {
	store *Store
	port  int
	token string

	mu        sync.Mutex
	conns     map[string]*Conn
	order     []string
	terms     map[string]*Term
	termOrder []string
	find      *findScan
	popped    map[string]string // "term:<conn>" or "files:<conn>" to the window showing it
	jobs      []*Job
	opened    map[string]*openCopy
	tickets   map[string]time.Time
	windows   map[*window]bool
	seen      time.Time // when the last window left (or the app started)
	update    *update
	looked    time.Time   // when Mercury last looked for a new version
	swap      chan string // an update is ready to take over
	okFile    string      // written when a window has opened, for the version before this one
	count     int         // goes up with every state sent, so a late one can be told apart
}

type window struct {
	role string
	out  chan []byte
}

func newApp(st *Store) *App {
	return &App{store: st, token: newID(24), conns: map[string]*Conn{}, terms: map[string]*Term{}, popped: map[string]string{},
		opened: map[string]*openCopy{}, tickets: map[string]time.Time{}, windows: map[*window]bool{}, seen: time.Now().Add(time.Minute), swap: make(chan string, 1)}
}

func (a *App) conn(id string) *Conn {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.conns[id]
}

func (a *App) origin() string { return fmt.Sprintf("http://127.0.0.1:%d", a.port) }
func (a *App) cookie() string { return fmt.Sprintf("mercury_%d", a.port) }

// ticket makes an address that lets one window in, once.
func (a *App) ticket() string {
	t := newID(20)
	a.mu.Lock()
	a.tickets[t] = time.Now()
	a.mu.Unlock()
	return a.origin() + "/enter?t=" + t
}

func same(x, y string) bool { return subtle.ConstantTimeCompare([]byte(x), []byte(y)) == 1 }

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' ws://127.0.0.1:"+fmt.Sprint(a.port)+"; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	// a web page somewhere else can't reach in under another name
	if r.Host != fmt.Sprintf("127.0.0.1:%d", a.port) {
		http.Error(w, "Mercury only answers on this computer.", 403)
		return
	}
	switch p := r.URL.Path; {
	case p == "/ping":
		// a second start of Mercury asks the first one to open up
		if !same(r.Header.Get("X-Mercury"), a.token) {
			http.Error(w, "no", 403)
			return
		}
		a.mu.Lock()
		main := false
		for win := range a.windows {
			main = main || win.role == "main"
		}
		a.mu.Unlock()
		out := map[string]any{"main": main}
		if !main {
			out["url"] = a.ticket()
		}
		reply(w, out)
	case p == "/enter":
		t := r.URL.Query().Get("t")
		a.mu.Lock()
		at, ok := a.tickets[t]
		delete(a.tickets, t)
		a.mu.Unlock()
		if ok && time.Since(at) < 2*time.Minute {
			http.SetCookie(w, &http.Cookie{Name: a.cookie(), Value: a.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		http.Redirect(w, r, "/", http.StatusFound)
	case strings.HasPrefix(p, "/api/"), strings.HasPrefix(p, "/ws/"):
		c, err := r.Cookie(a.cookie())
		if err != nil || !same(c.Value, a.token) {
			failCode(w, 401, "Open Mercury from its icon to get in.")
			return
		}
		// other programs on this computer have pages too (same address, other port): only ours may ask
		if o := r.Header.Get("Origin"); o != a.origin() && !(o == "" && r.Header.Get("Sec-Fetch-Site") == "same-origin") {
			failCode(w, 403, "Not from Mercury's window.")
			return
		}
		a.api(w, r, p)
	default:
		static(w, r)
	}
}

func static(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	b, err := fs.ReadFile(webFS, "web/"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct := map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".html": "text/html; charset=utf-8",
		".svg": "image/svg+xml", ".woff2": "font/woff2", ".ico": "image/x-icon", ".png": "image/png"}[path.Ext(name)] // not from the PC's registry, which can be wrong
	if ct == "" {
		ct = mime.TypeByExtension(path.Ext(name))
	}
	w.Header().Set("Content-Type", ct)
	if strings.HasPrefix(name, "fonts/") {
		w.Header().Set("Cache-Control", "max-age=86400")
	}
	w.Write(b)
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func failCode(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// state is everything the windows show, apart from files and terminal text.
func (a *App) state() map[string]any {
	a.store.mu.Lock()
	servers := []map[string]any{}
	for _, s := range a.store.d.Servers {
		c := *s
		c.Secret = ""
		c.Marks = append([]string{}, s.Marks...)
		servers = append(servers, map[string]any{"s": c, "saved": s.Secret != ""})
	}
	settings := a.store.d.Settings
	marks := append([]string{}, a.store.d.PCMarks...)
	a.store.mu.Unlock()
	if len(settings) == 0 || string(settings) == "null" { // nothing changed yet
		settings = json.RawMessage("{}")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	conns, terms, jobs := []Conn{}, []map[string]any{}, []jobView{}
	for _, id := range a.order {
		if c := a.conns[id]; c != nil {
			conns = append(conns, Conn{ID: c.ID, Server: c.Server, Name: c.Name, Addr: c.Addr, User: c.User, Host: c.Host, Color: c.Color, Home: c.Home, NoFile: c.NoFile, Dead: c.Dead, PC: c.PC})
		}
	}
	keep := a.termOrder[:0:0]
	for _, id := range a.termOrder {
		if t := a.terms[id]; t != nil {
			keep = append(keep, id)
			t.mu.Lock()
			terms = append(terms, map[string]any{"id": t.ID, "conn": t.Conn, "title": t.Title, "ended": t.Ended, "pc": t.PC})
			t.mu.Unlock()
		}
	}
	a.termOrder = keep
	for _, j := range a.jobs {
		jobs = append(jobs, j.view())
	}
	popped := map[string]bool{}
	for k := range a.popped {
		popped[k] = true
	}
	a.count++
	var up *update
	if a.update != nil {
		c := *a.update
		up = &c
	}
	mains := 0
	for w := range a.windows {
		if w.role == "main" {
			mains++
		}
	}
	return map[string]any{"n": a.count, "update": up, "mains": mains, "servers": servers, "settings": settings, "pcMarks": marks, "conns": conns, "terms": terms, "jobs": jobs,
		"popped": popped, "version": appVersion, "winBuild": winBuild(), "canSave": canProtect()}
}

func (a *App) tell(kind string, v any) {
	b, _ := json.Marshal(map[string]any{"type": kind, "data": v})
	a.mu.Lock()
	defer a.mu.Unlock()
	for w := range a.windows {
		select {
		case w.out <- b:
		default: // a stuck window; it asks again when it wakes
		}
	}
}
func (a *App) changed() { a.tell("state", a.state()) }

func (a *App) windowSocket(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	win := &window{role: r.URL.Query().Get("role"), out: make(chan []byte, 256)}
	a.mu.Lock()
	a.windows[win] = true
	if a.okFile != "" {
		os.WriteFile(a.okFile, []byte(appVersion), 0o600)
		a.okFile = ""
	}
	a.mu.Unlock()
	pop := win.role != "main"
	if !pop {
		go a.lookAgain()
	}
	if pop {
		a.mu.Lock()
		_, cid, _ := strings.Cut(win.role, ":")
		if a.conns[cid] != nil {
			a.popped[win.role] = "open"
		}
		a.mu.Unlock()
	}
	a.changed()
	ctx := ws.CloseRead(context.Background())
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	defer func() {
		a.mu.Lock()
		delete(a.windows, win)
		others := false
		for o := range a.windows {
			others = others || o.role == win.role
		}
		if pop && !others {
			delete(a.popped, win.role) // closed: its panel goes home
		}
		a.seen = time.Now()
		a.mu.Unlock()
		a.changed()
	}()
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case b := <-win.out:
			c, stop := context.WithTimeout(ctx, 20*time.Second)
			err = ws.Write(c, websocket.MessageText, b)
			stop()
		case <-ping.C:
			err = ws.Ping(ctx)
		}
		if err != nil {
			return
		}
	}
}

// termSocket shows a terminal in a window: what's there already, then whatever comes.
func (a *App) termSocket(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	t := a.terms[r.URL.Query().Get("id")]
	a.mu.Unlock()
	if t == nil {
		failCode(w, 404, "That terminal is closed.")
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(8 << 20)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	sub := &termSub{}
	t.mu.Lock()
	at := t.base
	sub.acked = t.base + int64(len(t.buf)) // the replay doesn't count as falling behind
	replay := len(t.buf)
	t.subs[sub] = true
	t.mu.Unlock()
	defer func() { t.mu.Lock(); delete(t.subs, sub); t.cond.Broadcast(); t.mu.Unlock() }()
	base := at
	b, _ := json.Marshal(map[string]any{"replay": replay})
	ws.Write(ctx, websocket.MessageText, b)
	go func() {
		defer stop()
		defer func() { t.mu.Lock(); t.cond.Broadcast(); t.mu.Unlock() }()
		for {
			typ, b, err := ws.Read(ctx)
			if err != nil {
				return
			}
			if typ == websocket.MessageBinary {
				if _, err := t.in.Write(b); err != nil {
					continue
				}
				continue
			}
			var m struct {
				Cols, Rows int
				Ack        int64
			}
			if json.Unmarshal(b, &m) != nil {
				continue
			}
			if m.Cols > 1 && m.Rows > 0 && m.Cols < 2000 && m.Rows < 2000 {
				t.sh.Resize(m.Cols, m.Rows)
			}
			if m.Ack > 0 {
				t.mu.Lock()
				sub.acked = max(sub.acked, base+m.Ack)
				t.cond.Broadcast()
				t.mu.Unlock()
			}
		}
	}()
	for {
		t.mu.Lock()
		for at >= t.base+int64(len(t.buf)) && t.Ended == "" && ctx.Err() == nil {
			t.cond.Wait()
		}
		if ctx.Err() != nil {
			t.mu.Unlock()
			return
		}
		at = max(at, t.base)
		chunk := append([]byte(nil), t.buf[at-t.base:min(int64(len(t.buf)), at-t.base+64<<10)]...)
		ended := t.Ended
		t.mu.Unlock()
		if len(chunk) == 0 && ended != "" {
			b, _ := json.Marshal(map[string]any{"ended": ended})
			ws.Write(ctx, websocket.MessageText, b)
			ws.Close(websocket.StatusNormalClosure, "")
			return
		}
		at += int64(len(chunk))
		if ws.Write(ctx, websocket.MessageBinary, chunk) != nil {
			return
		}
	}
}

func (a *App) api(w http.ResponseWriter, r *http.Request, p string) {
	switch p {
	case "/ws/window":
		a.windowSocket(w, r)
		return
	case "/ws/term":
		a.termSocket(w, r)
		return
	case "/api/upload":
		if r.Method == "POST" {
			a.upload(w, r)
		}
		return
	case "/api/state":
		reply(w, a.state())
		return
	}
	if r.Method != "POST" {
		failCode(w, 405, "POST only")
		return
	}
	var q struct {
		ID, Conn, Role, FS, Path, From, To, Text, Mode string
		Cols, Rows                                     int
		Paths, Marks                                   []string
		MTime                                          int64
		Recursive, Forget, Force, PC, Hidden           bool
		Server                                         *Server
		Settings                                       json.RawMessage
		SignIn                                         *signIn
		Job                                            *jobAsk
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20)).Decode(&q); err != nil {
		failCode(w, 400, "Mercury's window sent something unreadable.")
		return
	}
	var out any = map[string]bool{"ok": true}
	var err error
	switch p {
	case "/api/settings":
		err = a.store.edit(func(d *disk) { d.Settings = q.Settings })
		a.tell("settings", q.Settings)
	case "/api/server/save":
		out, err = a.saveServer(q.Server, q.Forget)
		a.changed()
	case "/api/server/delete":
		err = a.store.edit(func(d *disk) {
			for i, s := range d.Servers {
				if s.ID == q.ID {
					d.Servers = append(d.Servers[:i:i], d.Servers[i+1:]...)
					break
				}
			}
		})
		a.changed()
	case "/api/server/forgetkey":
		if s := a.store.server(q.ID); s != nil {
			err = a.store.edit(func(d *disk) { delete(d.Known, hostPort(s)) })
		}
	case "/api/marks":
		err = a.store.edit(func(d *disk) {
			if q.ID == "pc" {
				d.PCMarks = q.Marks
				return
			}
			for _, s := range d.Servers {
				if s.ID == q.ID {
					s.Marks = q.Marks
				}
			}
		})
		a.changed()
	case "/api/import":
		out = a.importable()
	case "/api/link": // a web link, in the browser Windows normally uses
		if u, e := url.Parse(q.Path); e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			err = errors.New("That isn't a web link.")
		} else {
			err = openInWindows(u.String())
		}
	case "/api/update":
		err = a.startUpdate()
	case "/api/update/check":
		var v string
		v, err = a.checkNow()
		out = map[string]string{"version": v}
	case "/api/pickkey":
		out = map[string]string{"path": pickFile("Choose your private key")}
	case "/api/connect":
		var c *Conn
		if q.SignIn == nil {
			err = errors.New("Nothing to connect to.")
			break
		}
		c, err = a.connect(*q.SignIn)
		var n *need
		if errors.As(err, &n) {
			reply(w, n)
			return
		}
		if err == nil {
			out = map[string]string{"id": c.ID}
		}
	case "/api/here": // a tab for PowerShell alone
		out = map[string]string{"id": a.openHere()}
	case "/api/disconnect":
		a.disconnect(q.ID)
	case "/api/term/open":
		var t *Term
		open := a.openTerm
		if q.PC {
			open = a.openLocalTerm
		}
		if t, err = open(q.Conn, q.Path, q.Cols, q.Rows); err == nil {
			out = map[string]string{"id": t.ID}
		}
	case "/api/term/close":
		a.closeTerm(q.ID)
	case "/api/pop/home": // a panel that was popped out comes back
		a.tell("close", q.Role)
	case "/api/find/start":
		out, err = a.findStart(q.ID, q.FS, q.Path, q.Text, q.Hidden)
	case "/api/find/stop":
		a.findStop(q.ID)
	case "/api/bug": // opens the report on GitHub, filled in; it's only sent when they press the button there
		err = openInWindows(bugPage(q.Text, q.Path))
	case "/api/job/check":
		if q.Job != nil {
			out, err = a.clashes(q.Job)
		}
	case "/api/job/start":
		if q.Job != nil {
			out, err = a.startJob(q.Job)
		}
	case "/api/job/cancel":
		a.cancelJob(q.ID)
	case "/api/job/clear":
		a.clearJobs()
	default:
		if !strings.HasPrefix(p, "/api/fs/") {
			failCode(w, 404, "Unknown request.")
			return
		}
		var f FS
		if f, err = a.fs(q.FS); err != nil {
			break
		}
		switch p {
		case "/api/fs/list":
			out, err = list(f, q.Path)
		case "/api/fs/mkdir":
			err = f.Mkdir(q.Path)
		case "/api/fs/newfile":
			err = newFile(f, q.Path)
		case "/api/fs/rename":
			err = rename(f, q.From, q.To)
		case "/api/fs/delete":
			out = deleteAll(f, q.Paths)
		case "/api/fs/chmod":
			err = chmodAll(f, q.Paths, q.Mode, q.Recursive)
		case "/api/fs/read":
			out, err = readText(f, q.Path)
		case "/api/fs/write":
			out, err = writeText(f, q.Path, q.Text, q.MTime, q.Force)
		case "/api/fs/open":
			out, err = a.openOnPC(q.FS, f, q.Path)
		default:
			failCode(w, 404, "Unknown request.")
			return
		}
	}
	if err != nil {
		failCode(w, 400, plain(err))
		return
	}
	reply(w, out)
}
