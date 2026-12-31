package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	d := t.TempDir()
	for _, n := range []string{"a/b/c/Moon Landing.mkv", "a/moon.txt", "x/landing on the moon.txt", "x/.hidden/moon landing.txt", "Moon landing/none.txt"} {
		p := filepath.Join(d, filepath.FromSlash(n))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("x"), 0o600)
	}
	look := func(text string, hidden bool) int {
		s := &findScan{stop: make(chan struct{})}
		s.run(pcFS{}, d, matcher(text), hidden)
		if s.state != "done" {
			t.Fatal(s.state)
		}
		return len(s.view()["hits"].([]findHit))
	}
	for _, c := range []struct {
		text   string
		hidden bool
		want   int
	}{{"landing moon", false, 3}, {"landing moon", true, 4}, {"*.mkv", false, 1}, {"mars", true, 0}} {
		if n := look(c.text, c.hidden); n != c.want {
			t.Errorf("%q found %d, not %d", c.text, n, c.want)
		}
	}
	s := &findScan{stop: make(chan struct{})}
	s.cancel()
	s.run(pcFS{}, d, matcher("moon"), true)
	if s.state != "stopped" {
		t.Error(s.state)
	}
}

func TestBugPage(t *testing.T) {
	u, err := url.Parse(bugPage("It broke & stopped", `in C:\Users\wren\Films on 192.168.1.20 `+strings.Repeat("x", 9000)))
	if err != nil || u.Host != "github.com" {
		t.Fatal(u, err)
	}
	b := u.Query().Get("body")
	if u.Query().Get("title") != "It broke & stopped" || strings.Contains(b, "wren") || strings.Contains(b, "192.168") || !strings.Contains(b, appVersion) || len(u.String()) > 7500 {
		t.Error(b, len(u.String()))
	}
}
