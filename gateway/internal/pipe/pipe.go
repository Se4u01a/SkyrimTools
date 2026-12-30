// Package pipe is the shim <-> daemon transport: a per-user named pipe on Windows,
// or a user-private Unix domain socket on non-Windows hosts (tests and dev).
package pipe

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

var (
	invalidChars = regexp.MustCompile(`[^A-Za-z0-9_.-]`)
	validName    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
)

// DefaultName is per user, so two accounts on one machine get two daemons.
func DefaultName() string {
	u := os.Getenv("USERNAME")
	if u == "" {
		u = os.Getenv("USER")
	}
	if u == "" {
		u = "user"
	}
	u = strings.ToLower(invalidChars.ReplaceAllString(u, "_"))
	if len(u) > 64 {
		u = u[:64]
	}
	return "skyrim-gateway-" + u
}

// ValidateName rejects empty, traversal, separator, control, or overly long pipe names.
func ValidateName(name string) error {
	clean := stripPrefix(name)
	if clean == "" {
		return fmt.Errorf("pipe name must not be empty")
	}
	if strings.Contains(clean, "..") || strings.ContainsAny(clean, `/\`) {
		return fmt.Errorf("invalid pipe name %q: separators and '..' are not allowed", name)
	}
	if !validName.MatchString(clean) {
		return fmt.Errorf("invalid pipe name %q: must match %s", name, validName.String())
	}
	return nil
}

func stripPrefix(name string) string {
	return strings.TrimPrefix(name, `\\.\pipe\`)
}
