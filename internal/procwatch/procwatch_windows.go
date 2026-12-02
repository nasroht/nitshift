//go:build windows

package procwatch

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

// WindowsLister enumerates active processes via Toolhelp32Snapshot.
type WindowsLister struct{}

// NewLister returns a Windows process lister.
func NewLister() *WindowsLister {
	return &WindowsLister{}
}

// RunningExes returns a set of lowercase executable names currently running.
func (*WindowsLister) RunningExes() (map[string]struct{}, error) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("CreateToolhelp32Snapshot: %w", err)
	}
	defer syscall.CloseHandle(snap)

	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	if err := syscall.Process32First(snap, &entry); err != nil {
		return nil, fmt.Errorf("Process32First: %w", err)
	}

	exes := make(map[string]struct{}, 128)
	for {
		name := strings.ToLower(strings.TrimSpace(syscall.UTF16ToString(entry.ExeFile[:])))
		if name != "" {
			exes[name] = struct{}{}
		}
		if err := syscall.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return exes, nil
}
