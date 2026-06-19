//go:build !darwin

package clipboard

import "errors"

// Write is unsupported off macOS; the Slack rich clipboard format depends on
// the AppKit pasteboard.
func Write(plain, deltaJSON string) error {
	return errors.New("clipboard write is only supported on macOS")
}
