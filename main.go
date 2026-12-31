// Mercury: a starry SSH terminal and file manager for Windows.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const appVersion = "1.2.0"

const firstPort = 47881

type session struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func main() {
	dir := flag.String("data", "", "folder to keep settings in")
	noWindow := flag.Bool("no-window", false, "don't open a window; print its address (for testing)")
	onPhone := flag.Bool("phone", false, "used by the Android app, which runs this program itself")
	okFile := flag.String("updated", "", "written once the window is open (used by updates)")
	flag.Parse()
	if *dir == "" {
		c, err := os.UserConfigDir()
		if err != nil {
			stopWith("Mercury couldn't find where Windows keeps settings. " + err.Error())
		}
		*dir = filepath.Join(c, "Mercury")
	}
	if err := os.MkdirAll(*dir, 0o700); err != nil {
		stopWith("Mercury couldn't make its settings folder. " + err.Error())
	}
	profile := filepath.Join(*dir, "window")
	if c, err := os.UserCacheDir(); err == nil && flag.Lookup("data").Value.String() == "" {
		profile = filepath.Join(c, "Mercury", "window")
	}
	sesFile := filepath.Join(*dir, "session.json")

	// already running? Then bring it forward, or give it a window again.
	if b, err := os.ReadFile(sesFile); err == nil {
		var s session
		if json.Unmarshal(b, &s) == nil && s.Port > 0 {
			req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/ping", s.Port), nil)
			req.Header.Set("X-Mercury", s.Token)
			cl := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}}
			if r, err := cl.Do(req); err == nil {
				var v struct {
					Main bool
					URL  string
				}
				err := json.NewDecoder(r.Body).Decode(&v)
				r.Body.Close()
				if err == nil && r.StatusCode == 200 {
					if v.Main {
						bringForward()
					} else if v.URL != "" && !*noWindow {
						openWindow(v.URL, profile, s.Port)
					}
					return
				}
			}
		}
	}

	if *onPhone {
		beginPhone(func() { os.Remove(sesFile); os.Exit(0) })
	}
	st, err := openStore(*dir)
	if err != nil {
		stopWith("Mercury couldn't read its settings. " + err.Error())
	}
	a := newApp(st)
	a.okFile = *okFile
	var ln net.Listener
	for p := firstPort; p < firstPort+20; p++ {
		if ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			a.port = p
			break
		}
	}
	if ln == nil {
		stopWith("Mercury couldn't start. " + err.Error())
	}
	b, _ := json.Marshal(session{a.port, a.token})
	os.WriteFile(sesFile, b, 0o600)
	web := &http.Server{Handler: a}
	go web.Serve(ln)
	go a.watchUpdates()
	url := a.ticket()
	if *noWindow {
		fmt.Println(url)
	} else {
		if err := openWindow(url, profile, a.port); err != nil {
			stopWith("Mercury couldn't open its window. It needs Microsoft Edge (part of Windows) or Google Chrome.")
		}
		nameWindows()
	}
	// when the last window has been closed for a little while, and nothing is being copied, stop
	next := ""
	for next == "" {
		select {
		case next = <-a.swap:
			continue
		case <-time.After(time.Second):
		}
		a.mu.Lock()
		idle := len(a.windows) == 0 && time.Since(a.seen) > 6*time.Second
		a.mu.Unlock()
		if idle && !*noWindow && !a.working() {
			break
		}
	}
	os.Remove(sesFile)
	a.mu.Lock()
	for _, t := range a.terms {
		if t.PC {
			t.sh.Close()
		}
	}
	for _, c := range a.conns {
		if c.cli != nil {
			c.cli.Close()
		}
	}
	a.mu.Unlock()
	os.RemoveAll(filepath.Join(os.TempDir(), "Mercury"))
	if next == "" {
		return
	}
	a.tell("bye", next) // the windows close themselves
	time.Sleep(1200 * time.Millisecond)
	web.Close() // and every open connection, or the window would go on talking to this copy
	exe, err := ownPath()
	if err != nil {
		stopWith("The update couldn't be put in place. " + err.Error())
	}
	var args []string
	if flag.Lookup("data").Value.String() != "" {
		args = append(args, "-data", *dir)
	}
	if *noWindow {
		args = append(args, "-no-window")
	}
	ok := filepath.Join(*dir, "update-ok")
	if err := swapIn(exe, ok, append(args, "-updated", ok), 60*time.Second); err != nil {
		os.Remove(sesFile)
		exec.Command(exe, args...).Start()
		showError("Mercury " + next + " couldn't start (" + err.Error() + "), so the version you had is back.")
	}
	os.Remove(ok)
}

func stopWith(msg string) {
	showError(msg)
	os.Exit(1)
}
