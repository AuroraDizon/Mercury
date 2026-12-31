package main

// The taskbar button's picture. Windows draws the button with the picture its shortcut names, also the
// shortcut Windows makes by itself, whatever icon the window has. That shortcut keeps pointing at the
// program it was made with, so a newer Mercury in another folder would show an old logo.

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed mercury.ico
var logo []byte

var (
	pCoCreate     = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	pChangeNotify = shell32.NewProc("SHChangeNotify")
	pSendMessage  = user32.NewProc("SendMessageTimeoutW")
	pPostMessage  = user32.NewProc("PostMessageW")
	pLoadImage    = user32.NewProc("LoadImageW")
	pGetDpi       = user32.NewProc("GetDpiForWindow")

	clsidShellLink = guid{0x00021401, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLink   = guid{0x000214F9, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = guid{0x0000010B, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// logoFile keeps the logo in a place that stays when the program's folder is replaced. Its name changes
// with the picture, so that Windows can't show an older one it remembers.
func logoFile() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(logo)
	p := filepath.Join(dir, "Mercury", "logo-"+hex.EncodeToString(sum[:4])+".ico")
	if i, err := os.Stat(p); err == nil && i.Size() == int64(len(logo)) {
		return p
	}
	if os.MkdirAll(filepath.Dir(p), 0o700) != nil || os.WriteFile(p+".new", logo, 0o600) != nil || os.Rename(p+".new", p) != nil {
		return ""
	}
	return p
}

// iconPlace is what windows and shortcuts name as their icon.
func iconPlace(exe string) string {
	if p := logoFile(); p != "" {
		return p
	}
	return exe
}

var ownProgram = regexp.MustCompile(`(?i)^mercury( ?\(\d+\)| - copy( \(\d+\))?)?\.exe$`)

// pinPlaces are the folders with shortcuts of the taskbar, the Start menu and the desktop.
func pinPlaces() (dirs []string) {
	if d, err := windows.KnownFolderPath(windows.FOLDERID_RoamingAppData, 0); err == nil {
		q := filepath.Join(d, `Microsoft\Internet Explorer\Quick Launch\User Pinned`)
		dirs = append(dirs, filepath.Join(q, "TaskBar"), filepath.Join(q, "StartMenu"))
		more, _ := filepath.Glob(filepath.Join(q, `ImplicitAppShortcuts\*`)) // the ones Windows makes by itself
		dirs = append(dirs, more...)
	}
	for _, f := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_Desktop} {
		if d, err := windows.KnownFolderPath(f, 0); err == nil {
			dirs = append(dirs, d)
		}
	}
	return
}

// fixPins makes Mercury's own shortcuts in these folders open this copy and show its logo. One that opens
// a newer version, or another program called Mercury, is left alone (1.0.0 gave Mercury as its maker). The thread must be ready for COM.
func fixPins(dirs []string, exe, icon string) {
	changed := false
	for _, d := range dirs {
		files, _ := filepath.Glob(filepath.Join(d, "*.lnk"))
		for _, f := range files {
			l, ok := readLink(f)
			if !ok || !ownProgram.MatchString(filepath.Base(l.path)) || l.args != "" {
				continue
			}
			if strings.EqualFold(l.path, exe) && strings.EqualFold(l.icon, icon) && l.index == 0 {
				continue
			}
			if _, err := os.Stat(l.path); err == nil {
				if maker, name, v := about(l.path); maker != "Solless" && maker != "Mercury" || name != "Mercury" || newer(v, appVersion) {
					continue
				}
			}
			if pointLink(f, exe, icon) {
				changed = true
				notifyFile(f)
			}
		}
	}
	if changed {
		pChangeNotify.Call(0x08000000, 0, 0, 0) // forget the icons you remember
	}
}

func notifyFile(path string) {
	if p, err := windows.UTF16PtrFromString(path); err == nil {
		pChangeNotify.Call(0x2000, 0x5, uintptr(unsafe.Pointer(p)), 0) // this file has changed
		runtime.KeepAlive(p)
	}
}

// about gives who made a program, its name and its version, as its file says.
func about(path string) (maker, name, version string) {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || size == 0 {
		return
	}
	b := make([]byte, size)
	if windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&b[0])) != nil {
		return
	}
	get := func(what string) string {
		var p *uint16
		var n uint32
		if windows.VerQueryValue(unsafe.Pointer(&b[0]), `\StringFileInfo\040904B0\`+what, unsafe.Pointer(&p), &n) != nil || n == 0 {
			return ""
		}
		return windows.UTF16ToString(unsafe.Slice(p, n))
	}
	maker, name, version = get("CompanyName"), get("ProductName"), get("ProductVersion")
	runtime.KeepAlive(b)
	return
}

// ---- shortcuts

// com is an object of Windows'; call uses its nth function.
type com struct{ vtbl *[32]uintptr }

//
//go:uintptrescapes
func (c *com) call(n int, args ...uintptr) bool {
	r, _, _ := syscall.SyscallN(c.vtbl[n], append([]uintptr{uintptr(unsafe.Pointer(c))}, args...)...)
	return int32(r) >= 0
}
func (c *com) release() { c.call(2) }

// newLink gives an empty shortcut and what reads and writes its file.
func newLink() (sl, pf *com) {
	if r, _, _ := pCoCreate.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1, uintptr(unsafe.Pointer(&iidShellLink)), uintptr(unsafe.Pointer(&sl))); int32(r) < 0 || sl == nil {
		return nil, nil
	}
	if !sl.call(0, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&pf))) || pf == nil {
		sl.release()
		return nil, nil
	}
	return
}

type link struct {
	path, args, icon string
	index            int32
}

func readLink(file string) (l link, ok bool) {
	sl, pf := newLink()
	if sl == nil {
		return
	}
	defer sl.release()
	defer pf.release()
	name, err := windows.UTF16PtrFromString(file)
	if err != nil || !pf.call(5, uintptr(unsafe.Pointer(name)), 0) {
		return
	}
	b := make([]uint16, 4096)
	text := func(n int, third unsafe.Pointer) string {
		b[0] = 0
		if !sl.call(n, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(third), 0) {
			return ""
		}
		return windows.UTF16ToString(b)
	}
	l.path, l.args, l.icon = text(3, nil), text(10, nil), text(16, unsafe.Pointer(&l.index))
	return l, true
}

// pointLink changes what a shortcut opens and shows; the rest of it stays.
func pointLink(file, exe, icon string) bool {
	sl, pf := newLink()
	if sl == nil {
		return false
	}
	defer sl.release()
	defer pf.release()
	name, err1 := windows.UTF16PtrFromString(file)
	to, err2 := windows.UTF16PtrFromString(exe)
	dir, err3 := windows.UTF16PtrFromString(filepath.Dir(exe))
	pic, err4 := windows.UTF16PtrFromString(icon)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return false
	}
	return pf.call(5, uintptr(unsafe.Pointer(name)), 2) && // to read and write
		sl.call(20, uintptr(unsafe.Pointer(to))) && sl.call(9, uintptr(unsafe.Pointer(dir))) && sl.call(17, uintptr(unsafe.Pointer(pic)), 0) &&
		pf.call(6, uintptr(unsafe.Pointer(name)), 1)
}

// ---- the window's own icon

var icons = map[int]uintptr{} // by size; only nameWindows uses it

// giveIcon puts Mercury's own icon on its window and taskbar button. The browser would show the one it
// remembers for the page, which can be an older one, and may put that back later. When the window doesn't
// say which icon it has, it's only set again if unsure is true.
func giveIcon(h uintptr, first, unsure bool) {
	const getIcon, setIcon = 0x7F, 0x80
	dpi := 96
	if pGetDpi.Find() == nil {
		if d, _, _ := pGetDpi.Call(h); d != 0 {
			dpi = int(d)
		}
	}
	for which, size := range []int{16, 32} { // the small one, then the big one
		size = size * dpi / 96
		icon := icons[size]
		if icon == 0 {
			var self windows.Handle
			windows.GetModuleHandleEx(0, nil, &self)
			icon, _, _ = pLoadImage.Call(uintptr(self), 1, 1, uintptr(size), uintptr(size), 0)
			if icon == 0 {
				return
			}
			icons[size] = icon
		}
		var now uintptr
		ok, _, _ := pSendMessage.Call(h, getIcon, uintptr(which), 0, 0, 200, uintptr(unsafe.Pointer(&now)))
		if first || ok == 0 && unsure || ok != 0 && uint32(now) != uint32(icon) {
			pPostMessage.Call(h, setIcon, uintptr(which), icon)
		}
	}
}
