package clipboard

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf16"
)

var errLengthRange = errors.New("length out of uint32 range")

// buildWebCustomData packs a single slack/texty entry into the Chromium
// web-custom-data pickle format that Slack's Electron client reads on paste.
//
// Layout (all little-endian): uint32 payloadSize, then uint32 entryCount,
// then for each entry a string16(key) and string16(value). string16 is
// uint32(codeUnits) followed by UTF-16 data padded to a 4-byte boundary.
func buildWebCustomData(deltaJSON string) ([]byte, error) {
	payload := binary.LittleEndian.AppendUint32(nil, 1)

	payload, err := appendString16(payload, "slack/texty")
	if err != nil {
		return nil, err
	}
	payload, err = appendString16(payload, deltaJSON)
	if err != nil {
		return nil, err
	}

	size, err := toUint32(len(payload))
	if err != nil {
		return nil, err
	}
	return append(le32(size), payload...), nil
}

func appendString16(dst []byte, s string) ([]byte, error) {
	units := utf16.Encode([]rune(s))
	count, err := toUint32(len(units))
	if err != nil {
		return nil, err
	}
	dst = binary.LittleEndian.AppendUint32(dst, count)
	for _, u := range units {
		dst = binary.LittleEndian.AppendUint16(dst, u)
	}
	if pad := (len(units) * 2) % 4; pad != 0 {
		dst = append(dst, make([]byte, 4-pad)...)
	}
	return dst, nil
}

// toUint32 narrows a length to uint32, rejecting out-of-range values so the
// pickle's 32-bit fields can never silently overflow.
func toUint32(n int) (uint32, error) {
	if n < 0 || n > math.MaxUint32 {
		return 0, fmt.Errorf("%w: %d", errLengthRange, n)
	}
	return uint32(n), nil
}

func le32(v uint32) []byte {
	return binary.LittleEndian.AppendUint32(nil, v)
}
