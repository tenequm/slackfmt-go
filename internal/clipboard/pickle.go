package clipboard

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf16"
)

// slackTextyKey is the web-custom-data entry Slack's Electron client reads and
// writes for rich text.
const slackTextyKey = "slack/texty"

// ErrNoSlackData reports a clipboard that carries no slack/texty payload.
var ErrNoSlackData = errors.New("clipboard holds no slack/texty data")

// Sentinels for a pickle that cannot be trusted. Callers only ever need to
// tell "no Slack data" from "malformed", so one sentinel covers the latter and
// the specifics travel in the wrapped message.
var (
	errLengthRange = errors.New("length out of uint32 range")
	errMalformed   = errors.New("malformed web-custom-data pickle")
)

// buildWebCustomData packs a single slack/texty entry into the Chromium
// web-custom-data pickle format that Slack's Electron client reads on paste.
//
// Layout (all little-endian): uint32 payloadSize, then uint32 entryCount,
// then for each entry a string16(key) and string16(value). string16 is
// uint32(codeUnits) followed by UTF-16 data padded to a 4-byte boundary.
func buildWebCustomData(deltaJSON string) ([]byte, error) {
	payload := binary.LittleEndian.AppendUint32(nil, 1)

	payload, err := appendString16(payload, slackTextyKey)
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

// parseWebCustomData is the inverse of buildWebCustomData: it unpacks the
// Chromium pickle and returns the slack/texty entry's value.
func parseWebCustomData(data []byte) (string, error) {
	if len(data) < 8 {
		return "", ErrNoSlackData
	}
	// int64 throughout: uint32 widens exactly, so neither side can wrap.
	size := int64(binary.LittleEndian.Uint32(data[:4]))
	if avail := int64(len(data)) - 4; size > avail {
		return "", fmt.Errorf("%w: claims %d payload bytes, have %d", errMalformed, size, avail)
	}
	payload := data[4 : 4+size]

	count := binary.LittleEndian.Uint32(payload[:4])
	rest := payload[4:]
	for range count {
		key, next, err := readString16(rest)
		if err != nil {
			return "", err
		}
		value, next, err := readString16(next)
		if err != nil {
			return "", err
		}
		if key == slackTextyKey {
			return value, nil
		}
		rest = next
	}
	return "", ErrNoSlackData
}

// readString16 decodes one uint32-length-prefixed UTF-16 string, returning it
// with the remaining bytes after the 4-byte alignment padding.
func readString16(src []byte) (string, []byte, error) {
	if len(src) < 4 {
		return "", nil, fmt.Errorf("%w: truncated string16 length", errMalformed)
	}
	units := int64(binary.LittleEndian.Uint32(src[:4]))
	byteLen := units * 2
	padded := byteLen
	if pad := padded % 4; pad != 0 {
		padded += 4 - pad
	}
	if avail := int64(len(src)) - 4; avail < padded {
		return "", nil, fmt.Errorf("%w: string16 wants %d bytes, have %d", errMalformed, padded, avail)
	}
	body := src[4 : 4+byteLen]

	decoded := make([]uint16, units)
	for i := range decoded {
		decoded[i] = binary.LittleEndian.Uint16(body[i*2:])
	}
	return string(utf16.Decode(decoded)), src[4+padded:], nil
}
