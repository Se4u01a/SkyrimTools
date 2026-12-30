// Package winenv builds the environment for backends from the user's registry variables on Windows,
// so a daemon started by a client with a stale environment still sees the current values.
package winenv

import "strings"

// Lookup finds a variable in an environment list (case-insensitive, as on Windows).
func Lookup(env []string, name string) string {
	p := strings.ToUpper(name) + "="
	for _, kv := range env {
		if strings.HasPrefix(strings.ToUpper(kv), p) {
			return kv[len(p):]
		}
	}
	return ""
}
