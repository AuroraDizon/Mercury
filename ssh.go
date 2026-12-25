package main

// Connections: signing in, checking the server is the same one as last time, and terminals.

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kayrus/putty"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

type Conn struct {
	ID     string `json:"id"`
	Server string `json:"server"`
	Name   string `json:"name"`
	Addr   string `json:"addr"`
	User   string `json:"user"`
	Host   string `json:"host"`
	Color  string `json:"color"`
	Home   string `json:"home"`
	NoFile string `json:"noFiles,omitempty"` // why files aren't available
	Dead   string `json:"dead,omitempty"`    // why the connection ended
	PC     bool   `json:"pc,omitempty"`      // not a server: this PC, for PowerShell

	cli   *ssh.Client
	files *sftp.Client // browsing
	bulk  *sftp.Client // copying, so browsing stays quick meanwhile
	names struct {
		sync.Once
		user, group map[uint32]string
	}
}

type signIn struct {
	Server     string            `json:"server"`
	Password   string            `json:"password"`
	Passphrase string            `json:"passphrase"`
	Remember   bool              `json:"remember"`
	Trust      string            `json:"trust"` // fingerprint the person agreed to
	Answers    map[string]string `json:"answers"`
}

// need is what the window has to ask before connecting can go on.
type need struct {
	Need    string   `json:"need"` // password, passphrase, trust, changed, answers
	Why     string   `json:"why,omitempty"`
	Print   string   `json:"print,omitempty"`
	Kind    string   `json:"kind,omitempty"`
	Prompts []prompt `json:"prompts,omitempty"`
}
type prompt struct {
	Text string `json:"text"`
	Echo bool   `json:"echo"`
}

func (n *need) Error() string { return "need " + n.Need }

func loadKey(path, pass string) (ssh.Signer, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("Couldn't open the key file %s.", path)
	}
	if bytes.HasPrefix(b, []byte("PuTTY-User-Key-File-")) {
		k, err := putty.New(b)
		if err != nil {
			return nil, errors.New("Couldn't read that PuTTY key file.")
		}
		if k.Encryption != "none" && pass == "" {
			return nil, &need{Need: "passphrase"}
		}
		raw, err := k.ParseRawPrivateKey([]byte(pass))
		if err != nil {
			if k.Encryption != "none" {
				return nil, &need{Need: "passphrase", Why: "That passphrase didn't open the key."}
			}
			return nil, errors.New("Couldn't read that PuTTY key file.")
		}
		return ssh.NewSignerFromKey(raw)
	}
	if bytes.HasPrefix(b, []byte("ssh-")) || bytes.HasPrefix(b, []byte("ecdsa-")) {
		return nil, errors.New("That's the public half of the key. Pick the file without .pub at the end.")
	}
	s, err := ssh.ParsePrivateKey(b)
	var miss *ssh.PassphraseMissingError
	if errors.As(err, &miss) {
		if pass == "" {
			return nil, &need{Need: "passphrase"}
		}
		if s, err = ssh.ParsePrivateKeyWithPassphrase(b, []byte(pass)); err != nil {
			return nil, &need{Need: "passphrase", Why: "That passphrase didn't open the key."}
		}
	}
	if err != nil {
		return nil, errors.New("That file isn't a private key Mercury can read.")
	}
	return s, nil
}

// connect signs in to a server. When something must be asked first, the error is a *need.
func (a *App) connect(in signIn) (*Conn, error) {
	sv := a.store.server(in.Server)
	if sv == nil {
		return nil, errors.New("That server isn't saved any more.")
	}
	saved := unlockSecret(sv.Secret)
	var auth []ssh.AuthMethod
	pw, usedSaved := in.Password, false
	switch sv.Auth {
	case "key":
		pass := in.Passphrase
		if pass == "" {
			pass, usedSaved = saved, saved != ""
		}
		k, err := loadKey(sv.Key, pass)
		if err != nil {
			return nil, err
		}
		auth = append(auth, ssh.PublicKeys(k))
	case "agent":
		c, err := dialAgent()
		if err != nil {
			return nil, errors.New("The Windows SSH agent isn't running, so there are no keys to use. Start the \"OpenSSH Authentication Agent\" service, or choose a password or key file for this server.")
		}
		defer c.Close()
		auth = append(auth, ssh.PublicKeysCallback(agent.NewClient(c).Signers))
	default:
		if pw == "" {
			pw, usedSaved = saved, saved != ""
		}
		if pw == "" {
			return nil, &need{Need: "password"}
		}
	}
	if pw != "" {
		auth = append(auth, ssh.Password(pw))
	}
	// servers that ask questions: the password, or a code from a phone
	var ask *need
	pwAsked := false
	auth = append(auth, ssh.KeyboardInteractive(func(_, instr string, qs []string, echo []bool) ([]string, error) {
		out := make([]string, len(qs))
		n := &need{Need: "answers", Why: strings.TrimSpace(instr)}
		for i, q := range qs {
			if ans, ok := in.Answers[q]; ok {
				out[i] = ans
			} else if pw != "" && !pwAsked && !echo[i] && strings.Contains(strings.ToLower(q), "password") {
				out[i], pwAsked = pw, true
			} else if pwAsked && !echo[i] && strings.Contains(strings.ToLower(q), "password") {
				return nil, errors.New("password turned down")
			} else {
				n.Prompts = append(n.Prompts, prompt{strings.TrimSpace(q), echo[i]})
				// the answer comes back under the exact question
				n.Prompts[len(n.Prompts)-1].Text = q
			}
		}
		if len(n.Prompts) > 0 {
			ask = n
			return nil, errors.New("waiting for an answer")
		}
		return out, nil
	}))

	at := net.JoinHostPort(sv.Host, strconv.Itoa(sv.Port))
	a.store.mu.Lock()
	known := append([]string(nil), a.store.d.Known[at]...)
	a.store.mu.Unlock()
	var trust *need
	var newKey string
	cfg := &ssh.ClientConfig{
		User: sv.User, Auth: auth, Timeout: 15 * time.Second, ClientVersion: "SSH-2.0-Mercury",
		HostKeyAlgorithms: algosFor(known),
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			line := key.Type() + " " + base64.StdEncoding.EncodeToString(key.Marshal())
			for _, k := range known {
				if k == line {
					return nil
				}
			}
			fp := ssh.FingerprintSHA256(key)
			if len(known) == 0 && in.Trust == fp {
				newKey = line
				return nil
			}
			trust = &need{Need: "trust", Print: fp, Kind: key.Type()}
			if len(known) > 0 {
				trust.Need = "changed"
			}
			return trust
		},
	}
	raw, err := net.DialTimeout("tcp", at, 15*time.Second)
	if err != nil {
		return nil, errors.New(plainNet(err, sv.Host, sv.Port))
	}
	raw.SetDeadline(time.Now().Add(40 * time.Second))
	sc, chans, reqs, err := ssh.NewClientConn(raw, at, cfg)
	if err != nil {
		raw.Close()
		if trust != nil {
			return nil, trust
		}
		if ask != nil {
			return nil, ask
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			switch sv.Auth {
			case "key", "agent":
				return nil, errors.New("The server didn't accept that key for " + sv.User + ".")
			}
			why := "The server didn't accept that name and password."
			if usedSaved {
				why = "The server didn't accept the saved password."
			}
			return nil, &need{Need: "password", Why: why}
		}
		if strings.Contains(err.Error(), "no matching host key algorithm") {
			return nil, &need{Need: "changed", Kind: "a different kind of key"}
		}
		return nil, errors.New("Couldn't sign in: " + err.Error())
	}
	raw.SetDeadline(time.Time{})
	cli := ssh.NewClient(sc, chans, reqs)
	secret := in.Password
	if sv.Auth == "key" {
		secret = in.Passphrase
	}
	if newKey != "" || (in.Remember && secret != "") {
		a.store.edit(func(d *disk) {
			if newKey != "" {
				d.Known[at] = append(d.Known[at], newKey)
			}
			if in.Remember && secret != "" {
				for _, v := range d.Servers {
					if v.ID == sv.ID {
						v.Secret = lockSecret(secret)
					}
				}
			}
		})
	}
	c := &Conn{ID: newID(6), Server: sv.ID, Name: sv.Name, Addr: at, Host: sv.Host, User: sv.User, Color: sv.Color, cli: cli}
	if c.files, err = sftp.NewClient(cli); err == nil {
		c.bulk, err = sftp.NewClient(cli, sftp.UseConcurrentWrites(true))
	}
	if err != nil {
		c.files, c.bulk = nil, nil
		c.NoFile = "This server doesn't offer file access over SSH (SFTP), so only the terminal works."
	} else if c.Home, err = c.files.Getwd(); err != nil {
		c.Home = "/"
	}
	a.mu.Lock()
	a.conns[c.ID] = c
	a.order = append(a.order, c.ID)
	a.mu.Unlock()
	go a.keepAlive(c)
	a.changed()
	return c, nil
}

// algosFor asks the server for the kind of key we already know, so a server with several keys
// isn't mistaken for a changed one.
func algosFor(known []string) []string {
	var out []string
	for _, k := range known {
		t, _, _ := strings.Cut(k, " ")
		if t == ssh.KeyAlgoRSA {
			out = append(out, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256)
		}
		out = append(out, t)
	}
	return out
}

func plainNet(err error, host string, port int) string {
	var dns *net.DNSError
	var to net.Error
	s := err.Error()
	switch {
	case errors.As(err, &dns):
		return "Couldn't find a machine called " + host + "."
	case errors.As(err, &to) && to.Timeout():
		return host + " didn't answer. Is it on, and on the same network?"
	case strings.Contains(s, "refused"):
		return fmt.Sprintf("%s is there, but nothing answers SSH on port %d.", host, port)
	}
	return "Couldn't reach " + host + ": " + s
}

// keepAlive notices when the connection is gone, and keeps quiet ones open.
func (a *App) keepAlive(c *Conn) {
	gone := make(chan error, 1)
	go func() { gone <- c.cli.Wait() }()
	missed := make(chan bool, 1)
	go func() {
		for {
			time.Sleep(20 * time.Second)
			done := make(chan error, 1)
			go func() { _, _, err := c.cli.SendRequest("keepalive@openssh.com", true, nil); done <- err }()
			select {
			case err := <-done:
				if err != nil {
					return
				}
			case <-time.After(25 * time.Second):
				missed <- true
				return
			}
		}
	}()
	select {
	case <-gone:
	case <-missed:
	}
	c.cli.Close()
	a.mu.Lock()
	if _, on := a.conns[c.ID]; on && c.Dead == "" {
		c.Dead = "The connection to " + c.Name + " was lost."
	}
	a.mu.Unlock()
	a.changed()
}

func (a *App) disconnect(id string) {
	var end []*Term
	a.mu.Lock()
	c := a.conns[id]
	delete(a.conns, id)
	for i, o := range a.order {
		if o == id {
			a.order = append(a.order[:i:i], a.order[i+1:]...)
			break
		}
	}
	for tid, t := range a.terms {
		if t.Conn == id {
			delete(a.terms, tid)
			end = append(end, t)
		}
	}
	for k := range a.popped {
		if strings.HasSuffix(k, ":"+id) {
			delete(a.popped, k)
		}
	}
	a.mu.Unlock()
	for _, t := range end {
		t.finish("Disconnected.")
	}
	if c != nil && c.cli != nil {
		c.cli.Close()
	}
	a.changed()
}

// ---------------------------------------------------------------- terminals

const (
	termKeep = 1 << 20   // how much of the screen's past is kept for a window that joins later
	termLag  = 512 << 10 // how far behind a window may fall before the server is made to wait
)

// Term is one shell. It lives here rather than in a window, so it can move between windows.
type Term struct {
	ID    string `json:"id"`
	Conn  string `json:"conn"`
	Title string `json:"title"`
	Ended string `json:"ended,omitempty"`
	PC    bool   `json:"pc,omitempty"` // PowerShell on this PC

	mu   sync.Mutex
	cond *sync.Cond
	buf  []byte
	base int64 // where buf starts, counted from the first byte ever
	subs map[*termSub]bool
	in   io.Writer
	sh   shell
}
type termSub struct{ acked int64 }

func newTerm(conn string, in io.Writer, sh shell) *Term {
	t := &Term{ID: newID(6), Conn: conn, subs: map[*termSub]bool{}, in: in, sh: sh}
	t.cond = sync.NewCond(&t.mu)
	return t
}

func (a *App) openTerm(conn, dir string, cols, rows int) (*Term, error) {
	c := a.conn(conn)
	if c == nil || c.Dead != "" || c.cli == nil {
		return nil, errors.New("That connection is closed.")
	}
	ses, err := c.cli.NewSession()
	if err != nil {
		return nil, errors.New("The server didn't allow another terminal: " + err.Error())
	}
	ses.Setenv("COLORTERM", "truecolor") // most servers ignore this, which is fine
	if err := ses.RequestPty("xterm-256color", max(rows, 2), max(cols, 2), ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 115200, ssh.TTY_OP_OSPEED: 115200}); err != nil {
		ses.Close()
		return nil, errors.New("The server didn't open a terminal: " + err.Error())
	}
	in, _ := ses.StdinPipe()
	out, _ := ses.StdoutPipe()
	if dir == "" {
		err = ses.Shell()
	} else {
		err = ses.Start("cd '" + strings.ReplaceAll(dir, "'", `'\''`) + `'; exec "$SHELL" -l`)
	}
	if err != nil {
		ses.Close()
		return nil, errors.New("The server didn't start a shell: " + err.Error())
	}
	t := newTerm(conn, in, sshShell{ses})
	a.runTerm(t, "Terminal", out, "The session ended.", func() { ses.Wait() })
	return t, nil
}

// runTerm numbers a terminal, puts it on the list, and keeps what it says until it ends.
func (a *App) runTerm(t *Term, name string, out io.Reader, ended string, wait func()) {
	a.mu.Lock()
	n := 1
	for used := true; used; {
		used = false
		for _, o := range a.terms {
			if o.Conn == t.Conn && o.Title == name+" "+strconv.Itoa(n) {
				used = true
				n++
				break
			}
		}
	}
	t.Title = name + " " + strconv.Itoa(n)
	a.terms[t.ID] = t
	a.termOrder = append(a.termOrder, t.ID)
	a.mu.Unlock()
	go func() {
		b := make([]byte, 32<<10)
		for {
			n, err := out.Read(b)
			if n > 0 {
				t.add(b[:n])
			}
			if err != nil {
				break
			}
		}
		wait()
		t.finish(ended)
		a.changed()
	}()
	a.changed()
}

func (t *Term) add(b []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, b...)
	if over := len(t.buf) - termKeep; over > termKeep/2 { // trimmed now and then, not every time
		t.buf = append([]byte(nil), t.buf[over:]...)
		t.base += int64(over)
	}
	t.cond.Broadcast()
	for t.Ended == "" && t.lag() > termLag {
		t.cond.Wait()
	}
}

func (t *Term) lag() int64 {
	end, worst := t.base+int64(len(t.buf)), int64(0)
	for s := range t.subs {
		worst = max(worst, end-s.acked)
	}
	return worst
}

func (t *Term) finish(why string) {
	t.mu.Lock()
	if t.Ended == "" {
		t.Ended = why
	}
	t.cond.Broadcast()
	t.mu.Unlock()
	t.sh.Close()
}

func (a *App) closeTerm(id string) {
	a.mu.Lock()
	t := a.terms[id]
	delete(a.terms, id)
	a.mu.Unlock()
	if t != nil {
		t.finish("Closed.")
	}
	a.changed()
}
