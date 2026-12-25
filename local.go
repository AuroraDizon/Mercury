package main

// PowerShell on this PC, as one more terminal: beside a server's, or in a tab of its own.

import (
	"errors"
	"io"
	"os"

	"golang.org/x/crypto/ssh"
)

// shell is what a terminal needs from whatever runs in it: a server's shell, or PowerShell here.
type shell interface {
	Resize(cols, rows int)
	Close() error
}

type sshShell struct{ *ssh.Session }

func (s sshShell) Resize(cols, rows int) { s.WindowChange(rows, cols) }

// localShell is PowerShell running on this PC (see pty_windows.go).
type localShell interface {
	shell
	io.ReadWriter
}

// openHere gives the "This PC" tab, making it if it isn't there.
func (a *App) openHere() string {
	a.mu.Lock()
	for _, c := range a.conns {
		if c.PC {
			a.mu.Unlock()
			return c.ID
		}
	}
	host, _ := os.Hostname()
	c := &Conn{ID: newID(6), PC: true, Name: "This PC", Host: host, Addr: host, User: pcUser(), NoFile: "Open a server to copy files between it and this PC."}
	a.conns[c.ID] = c
	a.order = append(a.order, c.ID)
	a.mu.Unlock()
	a.changed()
	return c.ID
}

// openLocalTerm starts PowerShell in a folder of this PC, in the terminals of any tab.
func (a *App) openLocalTerm(conn, dir string, cols, rows int) (*Term, error) {
	if a.conn(conn) == nil {
		return nil, errors.New("That tab is closed.")
	}
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, errors.New("PowerShell can't open in that folder.")
	}
	sh, err := startLocalShell(dir, max(cols, 2), max(rows, 2))
	if err != nil {
		return nil, errors.New("PowerShell didn't start: " + err.Error())
	}
	t := newTerm(conn, sh, sh)
	t.PC = true
	a.runTerm(t, "PowerShell", sh, "PowerShell ended.", func() {})
	return t, nil
}
