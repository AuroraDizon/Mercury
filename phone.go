package main

// Mercury inside its own Android app. The app starts this same program and shows its window. They talk
// over the line between them: the app says which servers know the internet's names (Android tells only
// apps that), hands over the key that locks saved passwords, and opens files in other apps. When the app
// is gone the line closes, and this program stops.

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var phone struct {
	sync.Mutex
	on     bool
	lock   cipher.AEAD
	dns    []string
	picked chan string
}

const phoneFiles = "/storage/emulated/0" // the phone's own files, as Android calls them

func inPhone() bool { return phone.on }

// beginPhone waits for the app's first words; gone is called when the app has closed.
func beginPhone(gone func()) {
	phone.on, phone.picked = true, make(chan string, 1)
	os.Setenv("HOME", phoneFiles)
	os.Setenv("SSL_CERT_DIR", "/apex/com.android.conscrypt/cacerts:/system/etc/security/cacerts")
	in, first := bufio.NewScanner(os.Stdin), make(chan bool)
	in.Buffer(nil, 1<<20)
	go func() {
		said := false
		for in.Scan() {
			var m struct {
				Key    []byte
				DNS    []string
				Picked *string
			}
			if json.Unmarshal(in.Bytes(), &m) != nil {
				continue
			}
			phone.Lock()
			if len(m.Key) == 32 {
				if b, err := aes.NewCipher(m.Key); err == nil {
					phone.lock, _ = cipher.NewGCM(b)
				}
			}
			if m.DNS != nil {
				phone.dns = m.DNS
			}
			phone.Unlock()
			if m.Picked != nil {
				select {
				case phone.picked <- *m.Picked:
				default:
				}
			}
			if !said {
				said = true
				close(first)
			}
		}
		if !said {
			close(first)
		}
		gone()
	}()
	<-first
	turn := 0
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		phone.Lock()
		all, from := append([]string{}, phone.dns...), turn
		turn++
		phone.Unlock()
		err := errors.New("this phone isn't on a network")
		for i := range all { // each try starts at the next one, since one that's silent can't be told from one that's slow
			var c net.Conn
			if c, err = (&net.Dialer{Timeout: 4 * time.Second}).DialContext(ctx, network, net.JoinHostPort(all[(from+i)%len(all)], "53")); err == nil {
				return c, nil
			}
		}
		return nil, err
	}}
}

// tellPhone asks the app for something only an Android app can do
func tellPhone(what, with string) {
	b, _ := json.Marshal(map[string]string{"do": what, "with": with})
	fmt.Println("@" + string(b))
}

func phoneProtect(b []byte) ([]byte, error) {
	if phone.lock == nil {
		return nil, errors.New("no key")
	}
	n := make([]byte, phone.lock.NonceSize())
	rand.Read(n)
	return phone.lock.Seal(n, n, b, nil), nil
}

func phoneUnprotect(b []byte) ([]byte, error) {
	if phone.lock == nil || len(b) < phone.lock.NonceSize() {
		return nil, errors.New("no key")
	}
	k := phone.lock.NonceSize()
	return phone.lock.Open(nil, b[:k], b[k:], nil)
}

func phonePick() string {
	select {
	case <-phone.picked: // an old answer
	default:
	}
	tellPhone("pick", "")
	select {
	case p := <-phone.picked:
		return p
	case <-time.After(5 * time.Minute):
		return ""
	}
}

type place struct {
	fs.FileInfo
	path string
}

func (p place) Name() string { return p.path }

var cardName = regexp.MustCompile(`^/storage/[0-9A-F]{4}-[0-9A-F]{4}$`)

func phoneRoot(p string) bool { return p == phoneFiles || cardName.MatchString(p) }

// phonePlaces are the phone's own files and its memory cards
func phonePlaces() (out []fs.FileInfo) {
	cards, _ := filepath.Glob("/storage/*-*")
	for _, p := range append([]string{phoneFiles}, cards...) {
		if i, err := os.Stat(p); err == nil && phoneRoot(p) {
			out = append(out, place{i, p})
		}
	}
	return
}

func placeName(p string) string {
	if p == phoneFiles {
		return "Files on this phone"
	}
	return "Memory card " + strings.TrimPrefix(p, "/storage/")
}
