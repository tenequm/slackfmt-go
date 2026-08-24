//go:build !darwin

package clipboard

import "errors"

var errUnsupported = errors.New("the Slack rich clipboard format is only supported on macOS")

// Write is unsupported off macOS; the Slack rich clipboard format depends on
// the AppKit pasteboard.
func Write(plain, deltaJSON string) error { return errUnsupported }

// Read is unsupported off macOS for the same reason as Write.
func Read() (string, error) { return "", errUnsupported }
