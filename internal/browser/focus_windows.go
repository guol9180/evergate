//go:build windows

package browser

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows         = user32.NewProc("EnumWindows")
	procGetWindowTextW      = user32.NewProc("GetWindowTextW")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
)

const swRestore = 9

// focusExistingAdminWindow focuses a visible browser window whose title is the
// EverGate admin page. Browsers do not expose a vendor-neutral tab-focus API;
// this deliberately only restores/focuses a matching top-level window.
func focusExistingAdminWindow() bool {
	var found windows.Handle
	callback := windows.NewCallback(func(hwnd windows.Handle, _ uintptr) uintptr {
		if hwnd == 0 {
			return 1
		}
		visible, _, _ := procIsWindowVisible.Call(uintptr(hwnd))
		if visible == 0 {
			return 1
		}
		title := windowTitle(hwnd)
		if !isBrowserAdminTitle(title) {
			return 1
		}
		found = hwnd
		return 0
	})
	_, _, _ = procEnumWindows.Call(callback, 0)
	if found == 0 {
		return false
	}
	_, _, _ = procShowWindow.Call(uintptr(found), swRestore)
	_, _, _ = procSetForegroundWindow.Call(uintptr(found))
	return true
}

func windowTitle(hwnd windows.Handle) string {
	var buf [512]uint16
	n, _, _ := procGetWindowTextW.Call(
		uintptr(hwnd),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}
