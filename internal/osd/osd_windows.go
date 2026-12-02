//go:build windows

package osd

import (
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32OSDDLL       = syscall.NewLazyDLL("user32.dll")
	procEnumWindows    = user32OSDDLL.NewProc("EnumWindows")
	procGetClassNameW  = user32OSDDLL.NewProc("GetClassNameW")
	procGetWindowTextW = user32OSDDLL.NewProc("GetWindowTextW")
	procPostMessageW   = user32OSDDLL.NewProc("PostMessageW")
)

func postAHKMessage(titleContains string, messageID uint32, code uint32) bool {
	needle := strings.ToLower(strings.TrimSpace(titleContains))
	if needle == "" || messageID == 0 {
		return false
	}
	var targetHwnd uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var clsBuf [256]uint16
		n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&clsBuf[0])), uintptr(len(clsBuf)))
		if n == 0 || syscall.UTF16ToString(clsBuf[:n]) != "AutoHotkey" {
			return 1
		}
		var titleBuf [512]uint16
		tn, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
		if tn == 0 {
			return 1
		}
		title := syscall.UTF16ToString(titleBuf[:tn])
		if strings.Contains(strings.ToLower(title), needle) {
			targetHwnd = hwnd
			return 0
		}
		return 1
	})

	_, _, _ = procEnumWindows.Call(cb, 0)
	if targetHwnd == 0 {
		return false
	}
	ret, _, _ := procPostMessageW.Call(targetHwnd, uintptr(messageID), uintptr(code), 0)
	return ret != 0
}
