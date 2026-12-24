package main

// Opening a server's file in a PC program: a copy is opened, and whenever that copy is saved it
// goes back to the server.

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type openCopy struct{ path string }

func netJoin(h string, p int) string { return net.JoinHostPort(h, strconv.Itoa(p)) }

// programs a double-click would run rather than show
var runs = map[string]bool{}

func init() {
	for _, e := range strings.Fields(".exe .com .bat .cmd .msi .msp .scr .pif .ps1 .psm1 .vbs .vbe .js .jse .wsf .wsh .wsc .hta .cpl .lnk .url .reg .jar .inf .scf .msc .appx .msix .appinstaller .application .gadget .chm .hlp .settingcontent-ms .library-ms .search-ms .iso .img .vhd .vhdx .py .pyw .pyz .rb .pl .xll .diagcab .theme .themepack .appref-ms .website .rdp") {
		runs[e] = true
	}
}

func (a *App) openOnPC(id string, f FS, p string) (any, error) {
	name := pcFS{}.SafeName(f.Base(p))
	if runs[strings.ToLower(filepath.Ext(name))] {
		return nil, errors.New("Windows would run that file rather than show it, so Mercury won't open it. Copy it to this PC if you want it.")
	}
	if id == "pc" {
		return map[string]bool{"ok": true}, openInWindows(p)
	}
	i, err := f.Stat(p)
	if err != nil {
		return nil, err
	}
	if i.Size() > 500<<20 {
		return nil, errors.New("That's a big file. Copy it to this PC first, then open it there.")
	}
	dir := filepath.Join(os.TempDir(), "Mercury", newID(5))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	local := filepath.Join(dir, name)
	r, err := f.Open(p)
	if err != nil {
		return nil, err
	}
	err = putFile(pcFS{}, local, &counted{r, func(int64) error { return nil }}, i.ModTime())
	r.Close()
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(local)
	if err != nil {
		return nil, err
	}
	if err := openInWindows(local); err != nil {
		return nil, errors.New("Windows has no program for that kind of file.")
	}
	o := &openCopy{path: local}
	a.mu.Lock()
	a.opened[local] = o
	a.mu.Unlock()
	go a.watchCopy(id, f, p, local, st.ModTime(), st.Size(), i.ModTime())
	return map[string]bool{"watching": true}, nil
}

func (a *App) watchCopy(id string, f FS, p, local string, at time.Time, size int64, server time.Time) {
	for {
		time.Sleep(1200 * time.Millisecond)
		c := a.conn(id)
		if c == nil || c.Dead != "" {
			return
		}
		i, err := os.Stat(local)
		if err != nil || (i.ModTime().Equal(at) && i.Size() == size) {
			continue // some programs take the file away for a moment while saving
		}
		time.Sleep(400 * time.Millisecond)
		if n, err := os.Stat(local); err != nil || n.Size() != i.Size() || !n.ModTime().Equal(i.ModTime()) {
			continue // still being written
		}
		at, size = i.ModTime(), i.Size()
		if now, err := f.Stat(p); err == nil && !now.ModTime().Equal(server) {
			a.tell("toast", map[string]any{"bad": true, "text": f.Base(p) + " changed on the server while you had it open, so your version wasn't sent. It's still at " + local})
			return
		}
		r, err := os.Open(local)
		if err == nil {
			err = putFile(f, p, r, time.Time{})
			r.Close()
		}
		if err != nil {
			a.tell("toast", map[string]any{"bad": true, "text": "Couldn't save " + f.Base(p) + " back to the server. " + plain(err)})
			continue
		}
		if now, err := f.Stat(p); err == nil {
			server = now.ModTime()
		}
		a.tell("toast", map[string]any{"text": "Saved " + f.Base(p) + " to the server."})
		a.tell("refresh", map[string]string{"fs": id, "dir": f.Dir(p)})
	}
}
