package main

// Everything Mercury asks of Windows itself: locking passwords to the account, the Recycle Bin,
// drives, the registry, choosing a file, and its windows.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")

	pEnumWindows    = user32.NewProc("EnumWindows")
	pIsVisible      = user32.NewProc("IsWindowVisible")
	pGetClassName   = user32.NewProc("GetClassNameW")
	pGetWindowText  = user32.NewProc("GetWindowTextW")
	pIsIconic       = user32.NewProc("IsIconic")
	pShowWindow     = user32.NewProc("ShowWindow")
	pSetForeground  = user32.NewProc("SetForegroundWindow")
	pGetForeground  = user32.NewProc("GetForegroundWindow")
	pFileOperation  = shell32.NewProc("SHFileOperationW")
	pPropertyStore  = shell32.NewProc("SHGetPropertyStoreForWindow")
	pGetOpenFile    = comdlg32.NewProc("GetOpenFileNameW")
	pCoInitializeEx = windows.NewLazySystemDLL("ole32.dll").NewProc("CoInitializeEx")
)

// ---- passwords: DPAPI, so what's saved is useless in another account or on another PC

var salt = []byte("Mercury saved sign-in")

func blob(b []byte) *windows.DataBlob {
	if len(b) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
}

func takeBlob(b *windows.DataBlob) []byte {
	out := append([]byte(nil), unsafe.Slice(b.Data, b.Size)...)
	windows.LocalFree(windows.Handle(unsafe.Pointer(b.Data)))
	return out
}

func protect(b []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptProtectData(blob(b), nil, blob(salt), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return takeBlob(&out), nil
}

func unprotect(b []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(blob(b), nil, blob(salt), 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	return takeBlob(&out), nil
}

func canProtect() bool { return true }

// ---- files

type shFileOp struct {
	hwnd     uintptr
	wFunc    uint32
	pFrom    *uint16
	pTo      *uint16
	fFlags   uint16
	aborted  int32
	mappings uintptr
	title    *uint16
}

// recycle puts a file or folder in the Recycle Bin. On drives without one, Windows asks first.
func recycle(path string) error {
	p, err := syscall.UTF16FromString(path)
	if err != nil {
		return err
	}
	p = append(p, 0) // a list of names, ended by an empty one
	const foDelete, silent, noConfirm, allowUndo, noErrorUI, warnNuke = 3, 0x4, 0x10, 0x40, 0x400, 0x4000
	op := shFileOp{wFunc: foDelete, pFrom: &p[0], fFlags: silent | noConfirm | allowUndo | noErrorUI | warnNuke}
	r, _, _ := pFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	runtime.KeepAlive(p)
	if op.aborted != 0 {
		return errors.New("Kept, because you said no.")
	}
	if r != 0 {
		if _, err := os.Lstat(path); err != nil {
			return err
		}
		return errors.New("Windows couldn't delete it. It may be open in another program, or protected.")
	}
	return nil
}

type drive struct{ name string }

func (d drive) Name() string     { return d.name }
func (drive) Size() int64        { return 0 }
func (drive) Mode() fs.FileMode  { return fs.ModeDir | 0o777 }
func (drive) ModTime() time.Time { return time.Unix(0, 0) }
func (drive) IsDir() bool        { return true }
func (drive) Sys() any           { return nil }

func driveList() []fs.FileInfo {
	var out []fs.FileInfo
	mask, _ := windows.GetLogicalDrives()
	for i := 0; i < 26; i++ {
		if mask&(1<<i) != 0 {
			out = append(out, drive{string(rune('A'+i)) + `:\`})
		}
	}
	return out
}

func hiddenOnPC(i fs.FileInfo) bool {
	d, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0
}

func openInWindows(target string) error {
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("open")
	return windows.ShellExecute(0, verb, t, nil, nil, windows.SW_SHOWNORMAL)
}

type openFileName struct {
	size            uint32
	owner, instance uintptr
	filter          *uint16
	custom          *uint16
	maxCustom       uint32
	filterIndex     uint32
	file            *uint16
	maxFile         uint32
	fileTitle       *uint16
	maxFileTitle    uint32
	initialDir      *uint16
	title           *uint16
	flags           uint32
	offset, ext     uint16
	defExt          *uint16
	custData, hook  uintptr
	template        *uint16
	reserved1       uintptr
	reserved2       uint32
	flagsEx         uint32
}

func pickFile(title string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pCoInitializeEx.Call(0, 2)
	buf := make([]uint16, 4096)
	t, _ := windows.UTF16PtrFromString(title)
	o := openFileName{file: &buf[0], maxFile: uint32(len(buf)), title: t, flags: 0x1000 | 0x800 | 0x8 | 0x80000 | 0x10000000} // must exist, keep folder, show hidden
	if h, err := os.UserHomeDir(); err == nil {
		d := filepath.Join(h, ".ssh")
		if _, err := os.Stat(d); err != nil {
			d = h
		}
		o.initialDir, _ = windows.UTF16PtrFromString(d)
	}
	o.owner, _, _ = pGetForeground.Call()
	o.size = uint32(unsafe.Sizeof(o))
	r, _, _ := pGetOpenFile.Call(uintptr(unsafe.Pointer(&o)))
	if r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// ---- what WinSCP and PuTTY have saved

func regSessions(path string) []map[string]string {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.READ)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	var out []map[string]string
	for _, n := range names {
		s, err := registry.OpenKey(k, n, registry.READ)
		if err != nil {
			continue
		}
		name, err := url.PathUnescape(n)
		if err != nil {
			name = n
		}
		if name == "Default Settings" {
			s.Close()
			continue
		}
		m := map[string]string{"name": name}
		for _, v := range []string{"HostName", "UserName", "PublicKeyFile", "Protocol"} {
			if x, _, err := s.GetStringValue(v); err == nil {
				m[v] = x
			}
		}
		if p, _, err := s.GetIntegerValue("PortNumber"); err == nil {
			m["PortNumber"] = strconv.FormatUint(p, 10)
		}
		s.Close()
		out = append(out, m)
	}
	return out
}

// dialAgent reaches Windows' own OpenSSH agent.
func dialAgent() (io.ReadWriteCloser, error) {
	return os.OpenFile(`\\.\pipe\openssh-ssh-agent`, os.O_RDWR, 0)
}

// ---- windows: Edge (or Chrome) without its toolbars, with a profile of its own

func openWindow(address, profile string, port int) error {
	allowClipboard(profile, port)
	for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
		for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			p := filepath.Join(base, rel)
			if _, err := os.Stat(p); base == "" || err != nil {
				continue
			}
			cmd := exec.Command(p, "--app="+address, "--user-data-dir="+profile, "--no-first-run", "--no-default-browser-check",
				"--disable-sync", "--window-size=1440,920", "--disable-extensions", "--disable-default-apps", "--no-pings", "--disable-breakpad", "--disable-component-update", "--disable-background-networking", "--disable-domain-reliability", "--disable-component-extensions-with-background-pages", "--disable-background-mode",
				"--disable-background-timer-throttling", "--disable-renderer-backgrounding",
				"--disable-features=SpareRendererForSitePerProcess,MediaRouter,Translate,OptimizationHints,AutofillServerCommunication,msEdgeShopping,msUndersideButton,EdgeCollections,msEdgeSidebarV2")
			if cmd.Start() == nil {
				go cmd.Wait()
				return nil
			}
		}
	}
	return errors.New("no browser")
}

// allowClipboard lets Mercury's own page (and only that) paste, so the browser never asks.
func allowClipboard(profile string, port int) {
	file := filepath.Join(profile, "Default", "Preferences")
	prefs := map[string]any{}
	if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &prefs) != nil {
		return
	}
	at := prefs
	for _, k := range []string{"profile", "content_settings", "exceptions", "clipboard"} {
		next, ok := at[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			at[k] = next
		}
		at = next
	}
	key := fmt.Sprintf("http://127.0.0.1:%d,*", port)
	if e, ok := at[key].(map[string]any); ok {
		if s, _ := e["setting"].(float64); s == 1 {
			return
		}
	}
	at[key] = map[string]any{"last_modified": strconv.FormatInt(time.Now().UnixMicro()+11644473600000000, 10), "setting": 1}
	b, err := json.Marshal(prefs)
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(file), 0o700)
	if tmp := file + ".new"; os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, file)
	}
}

func showError(msg string) {
	m, _ := windows.UTF16PtrFromString(msg)
	t, _ := windows.UTF16PtrFromString("Mercury")
	windows.MessageBox(0, m, t, windows.MB_ICONERROR)
}

// One shared callback: Windows only allows a program so many of them.
var (
	enumMu    sync.Mutex
	enumVisit func(uintptr)
	enumCB    = syscall.NewCallback(func(h, _ uintptr) uintptr { enumVisit(h); return 1 })
)

// eachWindow visits Mercury's own windows.
func eachWindow(fn func(hwnd uintptr, title string)) {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumVisit = func(h uintptr) {
		if v, _, _ := pIsVisible.Call(h); v == 0 {
			return
		}
		b := make([]uint16, 512)
		pGetClassName.Call(h, uintptr(unsafe.Pointer(&b[0])), 64)
		if windows.UTF16ToString(b) != "Chrome_WidgetWin_1" {
			return
		}
		n, _, _ := pGetWindowText.Call(h, uintptr(unsafe.Pointer(&b[0])), 512)
		if t := windows.UTF16ToString(b[:n]); t == "Mercury" || strings.HasSuffix(t, " · Mercury") {
			fn(h, t)
		}
	}
	pEnumWindows.Call(enumCB, 0)
}

func bringForward() {
	eachWindow(func(h uintptr, title string) {
		if strings.HasPrefix(title, "Terminal · ") || strings.HasPrefix(title, "Files · ") {
			return // a popped-out panel
		}
		if r, _, _ := pIsIconic.Call(h); r != 0 {
			pShowWindow.Call(h, 9)
		}
		pSetForeground.Call(h)
	})
}

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}
type propKey struct {
	set guid
	id  uint32
}
type propVariant struct {
	vt         uint16
	r1, r2, r3 uint16
	val, pad   uintptr
}

var (
	iidPropertyStore = guid{0x886d8eeb, 0x8cf2, 0x4446, [8]byte{0x8d, 0x02, 0xcd, 0xba, 0x1d, 0xbd, 0xcf, 0x99}}
	fmtAppUserModel  = guid{0x9F4C2855, 0x9F79, 0x4B39, [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}}
)

// nameWindows gives Mercury's windows their own taskbar button and icon; otherwise Windows would
// count them as Edge, or group them with another app made the same way.
func nameWindows() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	go func() {
		runtime.LockOSThread()
		pCoInitializeEx.Call(0, 2)
		fixPins(pinPlaces(), exe, iconPlace(exe))
		done := map[uintptr]bool{}
		for i := 0; ; i++ {
			eachWindow(func(h uintptr, _ string) {
				giveIcon(h, !done[h], i%5 == 0)
				if !done[h] && tag(h, exe) {
					done[h] = true
				}
			})
			if i%200 == 199 {
				done = map[uintptr]bool{} // forget closed ones
			}
			time.Sleep(time.Second)
		}
	}()
}

func tag(h uintptr, exe string) bool {
	var obj *struct{ vtbl *[8]uintptr }
	if r, _, _ := pPropertyStore.Call(h, uintptr(unsafe.Pointer(&iidPropertyStore)), uintptr(unsafe.Pointer(&obj))); r != 0 || obj == nil {
		return false
	}
	vt, self := obj.vtbl, uintptr(unsafe.Pointer(obj))
	defer syscall.SyscallN(vt[2], self) // Release
	set := func(id uint32, s string) {
		p, _ := windows.UTF16PtrFromString(s)
		k, v := propKey{fmtAppUserModel, id}, propVariant{vt: 31, val: uintptr(unsafe.Pointer(p))}
		syscall.SyscallN(vt[6], self, uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&v)))
		runtime.KeepAlive(p)
	}
	set(2, `"`+exe+`"`) // the name, command and icon first: Windows reads them when the ID changes
	set(4, "Mercury")
	set(3, iconPlace(exe)+",0")
	set(5, "Mercury.Desktop")
	return true
}

func winBuild() uint32 { return windows.RtlGetVersion().BuildNumber }
func pcUser() string   { return os.Getenv("USERNAME") }
