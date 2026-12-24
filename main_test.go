package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{"notes.txt": "notes.txt", `..\..\evil.exe`: ".._.._evil.exe", "..": "_", "a:b": "a_b", "con.txt": "_con.txt", "NUL": "_NUL", "com1": "_com1", "trail. ": "trail", "x/y": "x_y", "COM10": "COM10", "é": "é"} {
		if got := (pcFS{}).SafeName(in); got != want {
			t.Errorf("%q became %q, not %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"..": "_", "../x": ".._x", "ok": "ok"} {
		if got := (srvFS{}).SafeName(in); got != want {
			t.Errorf("%q became %q, not %q", in, got, want)
		}
	}
}

func TestSSHConfig(t *testing.T) {
	got := sshConfig("Host *\n User x\nHost homeserver j\n  HostName 192.168.1.5\n  User wren\n  Port 2200\n  IdentityFile ~/.ssh/id\nHost plain\n", "/home/a")
	if len(got) != 2 || got[0].Host != "192.168.1.5" || got[0].Port != 2200 || got[0].User != "wren" || got[1].Host != "plain" {
		t.Fatalf("%+v", got)
	}
}

// a server that wants a password and then a code, and shows whichever key it's given
func codeServer(t *testing.T, key ssh.Signer) (string, int) {
	cfg := &ssh.ServerConfig{KeyboardInteractiveCallback: func(_ ssh.ConnMetadata, ask ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
		a, err := ask("", "", []string{"Password: "}, []bool{false})
		if err != nil || a[0] != "starlight" {
			return nil, errors.New("no")
		}
		a, err = ask("", "Two steps", []string{"Code: "}, []bool{true})
		if err != nil || a[0] != "123456" {
			return nil, errors.New("no")
		}
		return nil, nil
	}}
	cfg.AddHostKey(key)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				_, ch, rq, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(rq)
				for n := range ch {
					n.Reject(ssh.Prohibited, "no")
				}
			}()
		}
	}()
	a := ln.Addr().(*net.TCPAddr)
	return a.IP.String(), a.Port
}

func newKey(t *testing.T) ssh.Signer {
	_, k, _ := ed25519.GenerateKey(rand.Reader)
	s, err := ssh.NewSignerFromKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSignInSteps(t *testing.T) {
	st, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(st)
	host, port := codeServer(t, newKey(t))
	v, err := a.saveServer(&Server{Host: host, Port: port, User: "wren", Auth: "password"}, false)
	if err != nil {
		t.Fatal(err)
	}
	in := signIn{Server: v.(map[string]string)["id"]}
	needs := func(want string) *need {
		t.Helper()
		_, err := a.connect(in)
		var n *need
		if !errors.As(err, &n) || n.Need != want {
			t.Fatalf("wanted %s, got %v %+v", want, err, n)
		}
		return n
	}
	needs("password")
	in.Password = "starlight"
	in.Trust = needs("trust").Print
	n := needs("answers")
	in.Answers = map[string]string{n.Prompts[0].Text: "123456"}
	c, err := a.connect(in)
	if err != nil || c.NoFile == "" {
		t.Fatal(err, c)
	}
	// the same address with another key: refused, even though the old fingerprint was agreed to
	_, port2 := codeServer(t, newKey(t))
	st.edit(func(d *disk) {
		d.Known[netJoin(host, port2)] = d.Known[netJoin(host, port)]
		d.Servers[0].Port = port2
	})
	n = needs("changed")
	in.Trust = n.Print
	needs("changed")
}

func TestOnlyItsOwnWindow(t *testing.T) {
	st, _ := openStore(t.TempDir())
	a := newApp(st)
	a.port = 47881
	try := func(host, origin, cookie string) int {
		r := httptest.NewRequest("POST", "/api/import", strings.NewReader("{}"))
		r.Host = host
		r.Header.Set("Origin", origin)
		r.AddCookie(&http.Cookie{Name: a.cookie(), Value: cookie})
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w.Code
	}
	h, o := "127.0.0.1:47881", "http://127.0.0.1:47881"
	if c := try(h, o, a.token); c != 200 {
		t.Error("own window:", c)
	}
	if try("evil.example:47881", o, a.token) == 200 || try(h, "http://127.0.0.1:47901", a.token) == 200 || try(h, "", a.token) == 200 || try(h, o, "guess") == 200 {
		t.Error("let in something else")
	}
	// a ticket works once
	u := strings.TrimPrefix(a.ticket(), a.origin())
	for i, want := range []bool{true, false} {
		r := httptest.NewRequest("GET", u, nil)
		r.Host = h
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if (w.Header().Get("Set-Cookie") != "") != want {
			t.Error("ticket use", i+1)
		}
	}
}

func TestSavedPasswordStaysWithItsServer(t *testing.T) {
	st, _ := openStore(t.TempDir())
	a := newApp(st)
	v, _ := a.saveServer(&Server{Host: "home", User: "a", Auth: "password"}, false)
	id := v.(map[string]string)["id"]
	st.edit(func(d *disk) { d.Servers[0].Secret = "x" })
	a.saveServer(&Server{ID: id, Host: "home", User: "a", Auth: "password", Name: "new name"}, false)
	if st.server(id).Secret != "x" {
		t.Error("lost by renaming")
	}
	a.saveServer(&Server{ID: id, Host: "elsewhere", User: "a", Auth: "password"}, false)
	if st.server(id).Secret != "" {
		t.Error("would be sent to another machine")
	}
}

func TestNewer(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{{"v1.0.1", "1.0.0", true}, {"1.0.10", "1.0.9", true}, {"1.0.0", "1.0.0", false}, {"0.9.9", "1.0.0", false}, {"nightly", "1.0.0", false}} {
		if newer(x.a, x.b) != x.want {
			t.Error(x)
		}
	}
}

func TestSignedList(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	key := base64.StdEncoding.EncodeToString(pub)
	list := []byte(`{"app":"mercury","version":"99.0.0","files":{"Mercury.exe":"abc"}}`)
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, list)))
	if h, err := checkList(list, sig, key, "99.0.0"); err != nil || h != "abc" {
		t.Error(h, err)
	}
	if _, err := checkList(append(list, ' '), sig, key, "99.0.0"); err == nil {
		t.Error("changed list was accepted")
	}
	if _, err := checkList(list, sig, updateKey, "99.0.0"); err == nil {
		t.Error("another key was accepted")
	}
	if _, err := checkList(list, sig, key, "98.0.0"); err == nil {
		t.Error("a list for another version was accepted")
	}
}

func TestOpensAgainWithNothingChanged(t *testing.T) {
	dir := t.TempDir()
	st, _ := openStore(dir)
	newApp(st).saveServer(&Server{Host: "home", User: "a", Auth: "password"}, false)
	again, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(newApp(again).state()["settings"]); string(b) != "{}" {
		t.Fatal("settings came back as", string(b))
	}
}
