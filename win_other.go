//go:build !windows

package main

// Only so Mercury can be built and tested away from Windows.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
)

func protect([]byte) ([]byte, error)              { return nil, errors.New("only on Windows") }
func unprotect([]byte) ([]byte, error)            { return nil, errors.New("only on Windows") }
func canProtect() bool                            { return false }
func recycle(p string) error                      { return os.RemoveAll(p) }
func driveList() []fs.FileInfo                    { return nil }
func hiddenOnPC(fs.FileInfo) bool                 { return false }
func pickFile(string) string                      { return "" }
func openInWindows(p string) error                { fmt.Println("open", p); return nil }
func openWindow(url, profile string, _ int) error { fmt.Println(url); return nil }
func nameWindows()                                {}
func bringForward()                               {}
func showError(s string)                          { fmt.Fprintln(os.Stderr, s) }
func regSessions(string) []map[string]string      { return nil }
func dialAgent() (io.ReadWriteCloser, error)      { return net.Dial("unix", os.Getenv("SSH_AUTH_SOCK")) }
