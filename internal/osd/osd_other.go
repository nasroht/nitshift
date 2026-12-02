//go:build !windows

package osd

func postAHKMessage(string, uint32, uint32) bool {
	return false
}
