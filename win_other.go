//go:build !windows

package main

// For the Android app (phone.go), and so Mercury can be built and tested away from Windows.

import (
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
)

func protect(b []byte) ([]byte, error)            { return phoneProtect(b) }
func unprotect(b []byte) ([]byte, error)          { return phoneUnprotect(b) }
func canProtect() bool                            { return phone.lock != nil }
func recycle(p string) error                      { return os.RemoveAll(p) }
func driveList() []fs.FileInfo                    { return phonePlaces() }
func hiddenOnPC(fs.FileInfo) bool                 { return false }
func pickFile(string) string                      { return phonePick() }
func openInWindows(p string) error                { tellPhone("open", p); return nil }
func openWindow(url, profile string, _ int) error { fmt.Println(url); return nil }
func nameWindows()                                {}
func bringForward()                               {}
func showError(s string)                          { fmt.Fprintln(os.Stderr, s) }
func regSessions(string) []map[string]string      { return nil }
func dialAgent() (io.ReadWriteCloser, error)      { return net.Dial("unix", os.Getenv("SSH_AUTH_SOCK")) }
func winBuild() uint32                            { return 0 }
func pcUser() string                              { return os.Getenv("USER") }

// a stand-in for PowerShell: the usual shell, in a terminal that util-linux's script makes
type otherShell struct {
	io.Reader
	io.Writer
	cmd *exec.Cmd
}

func (s otherShell) Resize(int, int) {}
func (s otherShell) Close() error    { s.cmd.Process.Kill(); return nil }

func startLocalShell(dir string, _, _ int) (localShell, error) {
	c := exec.Command("script", "-qfc", "bash", "/dev/null")
	c.Dir = dir
	in, _ := c.StdinPipe()
	out, _ := c.StdoutPipe()
	return otherShell{out, in, c}, c.Start()
}
