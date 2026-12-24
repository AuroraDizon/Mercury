package main

import (
	"os"
	"path/filepath"
	"testing"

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
