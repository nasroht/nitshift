//go:build windows

// Package instance provides a named single-instance lock for nitshift watch.
package instance

import (
	"fmt"
	"syscall"
	"unsafe"
)

const errorAlreadyExists = 183

var (
	kernel32DLL      = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW = kernel32DLL.NewProc("CreateMutexW")
)

// Guard holds an active OS mutex handle until Release is called.
type Guard struct {
	handle syscall.Handle
}

// AcquireSingleInstance acquires Local\NitshiftWatchMutex, reporting whether this
// process is the unique active watcher instance.
func AcquireSingleInstance(name string) (*Guard, bool, error) {
	utf16Name, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, false, err
	}
	r1, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(utf16Name)))
	if r1 == 0 {
		return nil, false, fmt.Errorf("CreateMutexW: %w", callErr)
	}
	if errno, ok := callErr.(syscall.Errno); ok && errno == errorAlreadyExists {
		_ = syscall.CloseHandle(syscall.Handle(r1))
		return nil, false, nil
	}
	return &Guard{handle: syscall.Handle(r1)}, true, nil
}

// Release releases the mutex handle.
func (g *Guard) Release() {
	if g != nil && g.handle != 0 {
		_ = syscall.CloseHandle(g.handle)
		g.handle = 0
	}
}
