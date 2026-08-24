//go:build darwin

package clipboard

/*
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>
#include "pasteboard.h"
*/
import "C"

import "unsafe"

// Write puts the plain-text fallback and the Slack rich Delta on the macOS
// pasteboard so a paste into Slack resolves formatting and mentions.
func Write(plain, deltaJSON string) error {
	web, err := buildWebCustomData(deltaJSON)
	if err != nil {
		return err
	}
	cplain := C.CString(plain)
	defer C.free(unsafe.Pointer(cplain))

	var webPtr unsafe.Pointer
	if len(web) > 0 {
		webPtr = unsafe.Pointer(&web[0])
	}
	C.slackfmt_write_pasteboard(cplain, C.int(len(plain)), webPtr, C.int(len(web)))
	return nil
}

// Read returns the slack/texty Delta currently on the pasteboard. It reports
// ErrNoSlackData when the clipboard holds no Slack rich-text payload, which is
// the normal case for anything not copied out of a Slack message.
func Read() (string, error) {
	var length C.int
	buf := C.slackfmt_read_pasteboard(&length)
	if buf == nil {
		return "", ErrNoSlackData
	}
	defer C.free(buf)

	return parseWebCustomData(C.GoBytes(buf, length))
}
