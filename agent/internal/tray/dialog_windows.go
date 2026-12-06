//go:build windows

package tray

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	mbOK            = 0x00000000
	mbYesNo         = 0x00000004
	mbIconWarning   = 0x00000030
	mbSetForeground = 0x00010000
	mbTopMost       = 0x00040000
	idYes           = 6
)

var (
	user32DLL       = windows.NewLazySystemDLL("user32.dll")
	procMessageBoxW = user32DLL.NewProc("MessageBoxW")
)

func ConfirmExit() bool {
	title, _ := windows.UTF16PtrFromString("Rouse Host")
	text, _ := windows.UTF16PtrFromString("結束後，手機將無法監控與關機（仍可開機）。確定結束？")
	r, _, _ := procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(text)),
		uintptr(unsafe.Pointer(title)),
		mbYesNo|mbIconWarning|mbSetForeground|mbTopMost,
	)
	return r == idYes
}

func ShowWarning(title, message string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(message)
	_, _, _ = procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(m)),
		uintptr(unsafe.Pointer(t)),
		mbOK|mbIconWarning|mbSetForeground|mbTopMost,
	)
}
