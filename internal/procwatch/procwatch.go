// Package procwatch enumerates currently running executable basenames.
package procwatch

// Lister returns a set of lowercase executable basenames currently running.
type Lister interface {
	RunningExes() (map[string]struct{}, error)
}
