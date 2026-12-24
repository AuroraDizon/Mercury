package main

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (a *App) saveServer(in *Server, forget bool) (any, error) {
	if in == nil {
		return nil, errors.New("Nothing to save.")
	}
	in.Host, in.User, in.Name = strings.TrimSpace(in.Host), strings.TrimSpace(in.User), strings.TrimSpace(in.Name)
	if u, h, ok := strings.Cut(in.Host, "@"); ok { // typed as name@machine
		in.Host = h
		if in.User == "" {
			in.User = u
		}
	}
	if in.Host == "" || in.User == "" {
		return nil, errors.New("Mercury needs the machine's name or address, and your user name on it.")
	}
	if in.Port == 0 {
		in.Port = 22
	}
	if in.Port < 1 || in.Port > 65535 {
		return nil, errors.New("The port is a number from 1 to 65535.")
	}
	if in.Name == "" {
		in.Name = in.Host
	}
	if in.Auth == "key" && in.Key == "" {
		return nil, errors.New("Choose the key file.")
	}
	in.Secret = ""
	err := a.store.edit(func(d *disk) {
		for i, s := range d.Servers {
			if s.ID == in.ID && in.ID != "" {
				// a saved password only ever goes to the machine and name it was saved for
				if !forget && s.Host == in.Host && s.Port == in.Port && s.User == in.User && s.Auth == in.Auth && s.Key == in.Key {
					in.Secret = s.Secret
				}
				in.Marks = s.Marks
				d.Servers[i] = in
				return
			}
		}
		in.ID = newID(6)
		d.Servers = append(d.Servers, in)
	})
	return map[string]string{"id": in.ID}, err
}

// importable finds servers already set up in WinSCP, PuTTY or Windows' own ssh. Never passwords.
func (a *App) importable() []map[string]any {
	have := map[string]bool{}
	a.store.mu.Lock()
	for _, s := range a.store.d.Servers {
		have[strings.ToLower(s.User+"@"+hostPort(s))] = true
	}
	a.store.mu.Unlock()
	out := []map[string]any{}
	add := func(from string, s Server) {
		if u, h, ok := strings.Cut(s.Host, "@"); ok {
			s.Host = h
			if s.User == "" {
				s.User = u
			}
		}
		if s.Port == 0 {
			s.Port = 22
		}
		k := strings.ToLower(s.User + "@" + hostPort(&s))
		if s.Host == "" || have[k] {
			return
		}
		have[k] = true
		s.Auth = "password"
		if s.Key != "" {
			s.Auth = "key"
		}
		out = append(out, map[string]any{"from": from, "s": s})
	}
	for _, p := range regSessions(`Software\Martin Prikryl\WinSCP 2\Sessions`) {
		key, _ := url.PathUnescape(p["PublicKeyFile"])
		host, _ := url.PathUnescape(p["HostName"])
		user, _ := url.PathUnescape(p["UserName"])
		name := p["name"]
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		port, _ := strconv.Atoi(p["PortNumber"])
		add("WinSCP", Server{Name: name, Host: host, User: user, Port: port, Key: key})
	}
	for _, p := range regSessions(`Software\SimonTatham\PuTTY\Sessions`) {
		if p["Protocol"] != "" && p["Protocol"] != "ssh" {
			continue
		}
		port, _ := strconv.Atoi(p["PortNumber"])
		add("PuTTY", Server{Name: p["name"], Host: p["HostName"], User: p["UserName"], Port: port, Key: p["PublicKeyFile"]})
	}
	if home, err := os.UserHomeDir(); err == nil {
		if b, err := os.ReadFile(filepath.Join(home, ".ssh", "config")); err == nil {
			for _, s := range sshConfig(string(b), home) {
				add("SSH settings", s)
			}
		}
	}
	return out
}

func sshConfig(text, home string) []Server {
	var out []Server
	var cur *Server
	flush := func() {
		if cur != nil && cur.Name != "" {
			if cur.Host == "" {
				cur.Host = cur.Name
			}
			out = append(out, *cur)
		}
		cur = nil
	}
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || l[0] == '#' {
			continue
		}
		i := strings.IndexAny(l, " \t=")
		if i < 0 {
			continue
		}
		k, v := strings.ToLower(l[:i]), strings.Trim(strings.TrimLeft(l[i:], " \t="), `"`)
		switch {
		case k == "host" || k == "match":
			flush()
			if n := strings.Fields(v); k == "host" && len(n) > 0 && !strings.ContainsAny(n[0], "*?!") {
				cur = &Server{Name: n[0]}
			}
		case cur == nil:
		case k == "hostname":
			cur.Host = strings.ReplaceAll(v, "%h", cur.Name)
		case k == "user":
			cur.User = v
		case k == "port":
			cur.Port, _ = strconv.Atoi(v)
		case k == "identityfile" && cur.Key == "":
			if strings.HasPrefix(v, "~") {
				v = home + v[1:]
			}
			cur.Key = filepath.FromSlash(v)
		}
	}
	flush()
	return out
}
