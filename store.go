package main

// What Mercury remembers: saved servers, looks, and the identity of servers it has met.
// Everything is in one folder (%AppData%\Mercury). Passwords are only kept when asked to, and then
// locked to this Windows account (protect in win_windows.go).

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type Server struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Host   string   `json:"host"`
	Port   int      `json:"port"`
	User   string   `json:"user"`
	Auth   string   `json:"auth"` // "password", "key" or "agent"
	Key    string   `json:"key"`  // path of the key file
	Dir    string   `json:"dir"`  // folder to open first on the server
	PCDir  string   `json:"pcDir"`
	Color  string   `json:"color"`
	Marks  []string `json:"marks"`  // favourite folders on the server
	Secret string   `json:"secret"` // the locked password or key passphrase
}

type disk struct {
	Servers  []*Server           `json:"servers"`
	Settings json.RawMessage     `json:"settings"` // the look; the window decides what's in it
	Known    map[string][]string `json:"known"`    // "host:port" to its public keys
	PCMarks  []string            `json:"pcMarks"`
}

type Store struct {
	mu   sync.Mutex
	dir  string
	d    disk
	werr error
}

func openStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	s.d.Known = map[string][]string{}
	b, err := os.ReadFile(s.file())
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.d); err != nil {
		// keep the damaged file so nothing is lost for good, and start fresh
		os.Rename(s.file(), s.file()+".damaged")
		s.d = disk{}
	}
	if s.d.Known == nil {
		s.d.Known = map[string][]string{}
	}
	return s, nil
}

func (s *Store) file() string { return filepath.Join(s.dir, "mercury.json") }

// save writes everything out; the caller holds the lock.
func (s *Store) save() error {
	b, err := json.MarshalIndent(s.d, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.file() + ".new"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.file())
}

func (s *Store) server(id string) *Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.d.Servers {
		if v.ID == id {
			c := *v
			return &c
		}
	}
	return nil
}

func (s *Store) edit(fn func(d *disk)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.d)
	return s.save()
}

func lockSecret(p string) string {
	if p == "" {
		return ""
	}
	b, err := protect([]byte(p))
	if err != nil {
		return "" // never saved in the open
	}
	return base64.StdEncoding.EncodeToString(b)
}

func unlockSecret(s string) string {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) == 0 {
		return ""
	}
	p, err := unprotect(b)
	if err != nil {
		return ""
	}
	return string(p)
}

func newID(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}
