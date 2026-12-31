package main

// One-click updates. Each release on GitHub carries Mercury-update.json (its version and the
// SHA-256 of the program) and Mercury-update.json.sig, signed with the project's private update key
// (tools/signrelease). Mercury only installs what that key signed. A fork puts its own project name
// and public key here.
//
// Installing: the new program is downloaded beside this one and checked, this one is renamed to
// Mercury.exe.old (Windows allows that while it runs), and the new one takes its name and starts. If
// its window doesn't open, the old one is put back.

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	project      = "AuroraDizon/Mercury"
	updateKey    = "ZDUMbcuKJRLX/jCm0so7ho1HKsR1spIL+yZUpUQDdLs="
	updateAsset  = "Mercury.exe"
	updateList   = "Mercury-update.json"
	updateMaxExe = 200 << 20
	githubAPI    = "https://api.github.com"
)

var updateAPI = githubAPI // another address only in tests (-ldflags "-X main.updateAPI=...")

type update struct {
	Version string `json:"version"`
	Page    string `json:"page"`
	Easy    bool   `json:"easy"` // can be installed with one click
	Stage   string `json:"stage,omitempty"`
	Percent int    `json:"percent"`
	Err     string `json:"error,omitempty"`
	exe     string
	list    string
	sig     string
}

// newer compares versions like 1.2.10.
func newer(a, b string) bool {
	parts := func(s string) [3]int {
		var out [3]int
		for i, p := range strings.SplitN(strings.TrimPrefix(s, "v"), ".", 3) {
			n, err := strconv.Atoi(p)
			if err != nil {
				return [3]int{-1}
			}
			out[i] = n
		}
		return out
	}
	x, y := parts(a), parts(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func fetch(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mercury/"+appVersion)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("GitHub couldn't be reached.")
	}
	if r.StatusCode != 200 {
		r.Body.Close()
		return nil, fmt.Errorf("GitHub answered %d.", r.StatusCode)
	}
	return r, nil
}

func fetchSmall(url string) ([]byte, error) {
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	r, err := fetch(ctx, url)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, 1<<20))
}

// wantsUpdates: on unless switched off in Mercury's settings
func (a *App) wantsUpdates() bool {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	var s struct{ Updates *bool }
	json.Unmarshal(a.store.d.Settings, &s)
	return s.Updates == nil || *s.Updates
}

// watchUpdates looks every 12 hours; windowSocket also looks when a window opens, because
// Mercury keeps running for a moment after its last window closes.
func (a *App) watchUpdates() {
	for {
		time.Sleep(12 * time.Hour)
		a.lookAgain()
	}
}

// lookAgain looks for a new version, unless that's switched off or was done just now.
func (a *App) lookAgain() {
	a.mu.Lock()
	soon := time.Since(a.looked) < 2*time.Minute
	if !soon {
		a.looked = time.Now()
	}
	a.mu.Unlock()
	if !soon && a.wantsUpdates() {
		a.lookForUpdate(updateAPI)
	}
}

// checkNow is the "Check for updates" link: it gives the new version, or "" when this is the newest.
func (a *App) checkNow() (string, error) {
	if err := a.lookForUpdate(updateAPI); err != nil {
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.update == nil {
		return "", nil
	}
	return a.update.Version, nil
}

func (a *App) lookForUpdate(api string) error {
	b, err := fetchSmall(api + "/repos/" + project + "/releases/latest")
	if err != nil {
		return err
	}
	var rel struct {
		Tag    string `json:"tag_name"`
		Page   string `json:"html_url"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if json.Unmarshal(b, &rel) != nil || !newer(rel.Tag, appVersion) {
		return nil
	}
	u := &update{Version: strings.TrimPrefix(rel.Tag, "v"), Page: rel.Page}
	app := false
	for _, x := range rel.Assets {
		app = app || strings.HasSuffix(x.Name, ".apk")
		if !strings.HasPrefix(x.URL, "https://github.com/"+project+"/releases/download/") && api == githubAPI {
			continue
		}
		switch x.Name {
		case updateAsset:
			u.exe = x.URL
		case updateList:
			u.list = x.URL
		case updateList + ".sig":
			u.sig = x.URL
		}
	}
	u.Easy = u.exe != "" && u.list != "" && u.sig != ""
	if inPhone() { // Android installs apps itself; the page has the new one, when this release has an app at all
		if u.Easy = false; !app {
			return nil
		}
	}
	a.mu.Lock()
	if a.update == nil || a.update.Stage == "" || a.update.Stage == "error" {
		a.update = u
	}
	a.mu.Unlock()
	a.changed()
	return nil
}

// checkList reads the release's signed list and gives the program's SHA-256.
func checkList(list, sig []byte, key, version string) (string, error) {
	pub, err := base64.StdEncoding.DecodeString(key)
	s, err2 := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || err2 != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, list, s) {
		return "", errors.New("The update's signature doesn't match, so it wasn't installed.")
	}
	var m struct {
		App, Version string
		Files        map[string]string
	}
	if json.Unmarshal(list, &m) != nil || m.App != "mercury" || m.Version != version || !newer(m.Version, appVersion) || m.Files[updateAsset] == "" {
		return "", errors.New("The update's list doesn't match this release, so it wasn't installed.")
	}
	return m.Files[updateAsset], nil
}

func ownPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if e, err := filepath.EvalSymlinks(exe); err == nil {
		exe = e
	}
	return exe, nil
}

func (a *App) startUpdate() error {
	if a.working() {
		return errors.New("Files are still being copied. Update when that's done.")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	u := a.update
	if u == nil || !u.Easy {
		return errors.New("There's no update to install.")
	}
	if u.Stage == "getting" || u.Stage == "swapping" {
		return nil
	}
	u.Stage, u.Err, u.Percent = "getting", "", 0
	go func() {
		err := a.getUpdate(u, updateKey)
		if err != nil {
			a.mu.Lock()
			u.Stage, u.Err = "error", plain(err)
			a.mu.Unlock()
			a.changed()
			return
		}
		a.swap <- u.Version
	}()
	go a.changed()
	return nil
}

// getUpdate downloads the new program beside this one, and checks it.
func (a *App) getUpdate(u *update, key string) error {
	list, err := fetchSmall(u.list)
	if err != nil {
		return err
	}
	sig, err := fetchSmall(u.sig)
	if err != nil {
		return err
	}
	want, err := checkList(list, sig, key, u.Version)
	if err != nil {
		return err
	}
	exe, err := ownPath()
	if err != nil {
		return err
	}
	f, err := os.OpenFile(exe+".new", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return errors.New("Mercury can't change the folder it's in (" + filepath.Dir(exe) + "). Move Mercury to a folder of your own, or get the update from its page.")
	}
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Minute)
	defer stop()
	r, err := fetch(ctx, u.exe)
	if err == nil {
		h, got, last := sha256.New(), int64(0), -1
		_, err = io.Copy(io.MultiWriter(f, h), &counted{io.LimitReader(r.Body, updateMaxExe), func(n int64) error {
			got += n
			if p := int(got * 100 / max(r.ContentLength, 1)); r.ContentLength > 0 && p != last {
				last = p
				a.mu.Lock()
				u.Percent = p
				a.mu.Unlock()
				a.changed()
			}
			return nil
		}})
		r.Body.Close()
		if err != nil {
			err = errors.New("The download stopped part way. Try again.")
		} else if hex.EncodeToString(h.Sum(nil)) != want {
			err = errors.New("The downloaded file isn't the one that was signed, so it wasn't installed.")
		}
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(exe + ".new")
	}
	return err
}

// swapIn puts the new program in place and starts it. It runs when the windows are closed and the
// port is free. ok is the file the new one writes once its window is open.
func swapIn(exe, ok string, args []string, wait time.Duration) error {
	old := exe + ".old"
	os.Remove(ok)
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(exe+".new", exe); err != nil {
		os.Rename(old, exe)
		return err
	}
	c := exec.Command(exe, args...)
	err := c.Start()
	if err == nil {
		gone := make(chan bool)
		go func() { c.Wait(); close(gone) }()
		end := time.After(wait)
		for err == nil {
			select {
			case <-gone:
				err = errors.New("it closed again")
			case <-end:
				c.Process.Kill()
				<-gone
				err = errors.New("its window didn't open")
			case <-time.After(300 * time.Millisecond):
				if _, e := os.Stat(ok); e == nil {
					return nil
				}
			}
		}
	}
	os.Remove(exe + ".failed")
	os.Rename(exe, exe+".failed")
	os.Rename(old, exe)
	return err
}
