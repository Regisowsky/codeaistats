// Package machine reads the identifier the operating system gives a computer. It survives a change of the computer name.
package machine

import "strings"

// platformUUID picks the hardware UUID out of the output of ioreg on macOS.
func platformUUID(output string) string {
	for line := range strings.Lines(output) {
		if key, value, ok := strings.Cut(line, "="); ok && strings.Contains(key, `"IOPlatformUUID"`) {
			return strings.Trim(strings.TrimSpace(value), `"`)
		}
	}
	return ""
}
