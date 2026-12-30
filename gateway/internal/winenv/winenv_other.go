//go:build !windows

package winenv

import "os"

// UserVars returns an empty map on non-Windows hosts (no HKCU\Environment registry).
func UserVars() map[string]string {
	return map[string]string{}
}

// Merged returns os.Environ() unchanged on non-Windows hosts.
func Merged() []string {
	return os.Environ()
}
