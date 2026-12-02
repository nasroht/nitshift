//go:build !windows

package procwatch

import "errors"

// WindowsLister is a stub on non-Windows hosts.
type WindowsLister struct{}

// NewLister returns a stub lister on non-Windows hosts.
func NewLister() *WindowsLister {
	return &WindowsLister{}
}

// RunningExes returns an unsupported error on non-Windows hosts.
func (*WindowsLister) RunningExes() (map[string]struct{}, error) {
	return nil, errors.New("procwatch is only supported on Windows")
}
