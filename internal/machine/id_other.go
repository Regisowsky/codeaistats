//go:build !windows && !darwin

package machine

import (
	"os"
	"strings"
)

// ID returns the identifier of this computer, or "" when it cannot be read.
func ID() string {
	for _, path := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		if raw, err := os.ReadFile(path); err == nil {
			if id := strings.TrimSpace(string(raw)); id != "" {
				return id
			}
		}
	}
	return ""
}
