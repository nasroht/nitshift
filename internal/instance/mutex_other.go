//go:build !windows

// Package instance provides a no-op single-instance lock on non-Windows hosts.
package instance

// Guard holds a single-instance lock.
type Guard struct{}

// AcquireSingleInstance succeeds as a no-op outside Windows.
func AcquireSingleInstance(string) (*Guard, bool, error) {
	return &Guard{}, true, nil
}

// Release is a no-op outside Windows.
func (*Guard) Release() {}
