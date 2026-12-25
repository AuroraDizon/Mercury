package main

// A Windows terminal for PowerShell (ConPTY, in Windows 10 since version 1809).

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

type winShell struct {
	mu      sync.Mutex // the console mustn't be resized once it's closed
	con     windows.Handle
	in, out *os.File
}

// powerShell is PowerShell 7 when it's installed, else the one that comes with Windows.
func powerShell() string {
	if p, err := exec.LookPath("pwsh.exe"); err == nil && filepath.IsAbs(p) {
		return p
	}
	if p := filepath.Join(os.Getenv("ProgramFiles"), "PowerShell", "7", "pwsh.exe"); isFile(p) {
		return p
	}
	sys, _ := windows.GetSystemDirectory()
	return filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe")
}

func isFile(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }

func startLocalShell(dir string, cols, rows int) (localShell, error) {
	return startConsole(`"`+powerShell()+`" -NoLogo`, dir, cols, rows)
}

func startConsole(command, dir string, cols, rows int) (*winShell, error) {
	if windows.NewLazySystemDLL("kernel32.dll").NewProc("CreatePseudoConsole").Find() != nil {
		return nil, errors.New("this needs Windows 10 version 1809 or newer.")
	}
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		windows.CloseHandle(inR)
		windows.CloseHandle(inW)
		return nil, err
	}
	s := &winShell{in: os.NewFile(uintptr(inW), "in"), out: os.NewFile(uintptr(outR), "out")}
	err := windows.CreatePseudoConsole(size(cols, rows), inR, outW, 0, &s.con)
	windows.CloseHandle(inR) // the console has its own copies
	windows.CloseHandle(outW)
	if err != nil {
		s.con = 0
		s.in.Close()
		s.out.Close()
		return nil, err
	}
	pi, err := s.run(command, dir)
	if err != nil {
		go s.out.WriteTo(discard{})
		s.Close()
		return nil, err
	}
	windows.CloseHandle(pi.Thread)
	go func() {
		windows.WaitForSingleObject(pi.Process, windows.INFINITE)
		windows.CloseHandle(pi.Process)
		s.Close() // only then does reading reach its end
	}()
	return s, nil
}

func (s *winShell) run(command, dir string) (*windows.ProcessInformation, error) {
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	// this attribute takes the console itself, not the address of a variable holding it
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&s.con)), unsafe.Sizeof(s.con)); err != nil {
		return nil, err
	}
	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.Flags = windows.STARTF_USESTDHANDLES // while giving none: it then takes the console's, never Mercury's own
	cmd, err := windows.UTF16PtrFromString(command)
	if err != nil {
		return nil, err
	}
	at, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	pi := &windows.ProcessInformation{}
	return pi, windows.CreateProcess(nil, cmd, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT, nil, at, &si.StartupInfo, pi)
}

type discard struct{}

func (discard) Write(b []byte) (int, error) { return len(b), nil }

func size(cols, rows int) windows.Coord {
	return windows.Coord{X: int16(min(cols, 2000)), Y: int16(min(rows, 2000))}
}

func (s *winShell) Read(b []byte) (int, error)  { return s.out.Read(b) }
func (s *winShell) Write(b []byte) (int, error) { return s.in.Write(b) }

func (s *winShell) Resize(cols, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.con != 0 {
		windows.ResizePseudoConsole(s.con, size(cols, rows))
	}
}

// Close ends PowerShell and what it runs. Older Windows waits here until the last output has been
// read, so it happens on the side.
func (s *winShell) Close() error {
	s.mu.Lock()
	con := s.con
	s.con = 0
	s.mu.Unlock()
	if con != 0 {
		s.in.Close()
		go windows.ClosePseudoConsole(con)
	}
	return nil
}
