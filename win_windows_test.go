package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestLockedPasswords(t *testing.T) {
	s := lockSecret("starlight é")
	if s == "" || unlockSecret(s) != "starlight é" {
		t.Fatal("didn't come back the same")
	}
	if unlockSecret("AAAA") != "" {
		t.Fatal("nonsense opened")
	}
}

func TestRecycle(t *testing.T) {
	p := filepath.Join(t.TempDir(), "old letter.txt")
	os.WriteFile(p, []byte("x"), 0o600)
	if err := recycle(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err == nil {
		t.Fatal("still there")
	}
}

func TestBringIn(t *testing.T) {
	const at = `Software\Martin Prikryl\WinSCP 2\Sessions\my%20server`
	k, _, err := registry.CreateKey(registry.CURRENT_USER, at, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.DeleteKey(registry.CURRENT_USER, at)
	k.SetStringValue("HostName", "192.168.1.9")
	k.SetStringValue("UserName", "wren")
	k.SetStringValue("PublicKeyFile", `C:%5Ckeys%5Cid.ppk`)
	k.SetDWordValue("PortNumber", 2200)
	k.Close()
	st, _ := openStore(t.TempDir())
	for _, x := range newApp(st).importable() {
		if s := x["s"].(Server); s.Name == "my server" {
			if s.Host != "192.168.1.9" || s.Port != 2200 || s.Key != `C:\keys\id.ppk` || s.Auth != "key" {
				t.Fatalf("%+v", s)
			}
			return
		}
	}
	t.Fatal("not found")
}

func TestDrives(t *testing.T) {
	f := pcFS{}
	if len(driveList()) == 0 || f.Dir(`C:\`) != drives || f.Clean("C:") != `C:\` || f.Join(drives, `C:\`) != `C:\` {
		t.Fatal(driveList(), f.Dir(`C:\`), f.Clean("C:"))
	}
}

// A real Windows console: typing, answers, its size, its folder, and noticing the end.
func TestConsole(t *testing.T) {
	command := "cmd.exe"
	if windows.NewLazySystemDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil {
		command = `cmd.exe /c "cmd.exe <CON >CON 2>&1"` // Wine doesn't hand a program its console by itself
	}
	dir := t.TempDir()
	s, err := startConsole(command, dir, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got strings.Builder
	end := make(chan bool)
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := s.Read(b)
			mu.Lock()
			got.Write(b[:n])
			mu.Unlock()
			if err != nil {
				close(end)
				return
			}
		}
	}()
	see := func(want string) {
		for i := 0; i < 100; i++ {
			mu.Lock()
			ok := strings.Contains(got.String(), want)
			mu.Unlock()
			if ok {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("no %q in %q", want, got.String())
	}
	see(filepath.Base(dir))
	s.Write([]byte("set /a 6*7*1000\r"))
	see("42000")
	s.Resize(100, 30)
	s.Write([]byte("exit\r"))
	select {
	case <-end:
	case <-time.After(5 * time.Second):
		t.Fatal("the end wasn't noticed")
	}
	s.Resize(90, 20) // too late, and harmless
	s.Close()
}
