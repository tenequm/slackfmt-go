package clipboard

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func TestBuildWebCustomData(t *testing.T) {
	delta := `{"ops":[{"insert":"hi"}]}`
	blob, err := buildWebCustomData(delta)
	if err != nil {
		t.Fatal(err)
	}

	payloadSize := binary.LittleEndian.Uint32(blob[:4])
	if int(payloadSize) != len(blob)-4 {
		t.Fatalf("payload size %d, want %d", payloadSize, len(blob)-4)
	}

	count, rest := binary.LittleEndian.Uint32(blob[4:8]), blob[8:]
	if count != 1 {
		t.Fatalf("entry count %d, want 1", count)
	}

	key, rest := decodeString16(t, rest)
	val, rest := decodeString16(t, rest)
	if key != "slack/texty" {
		t.Fatalf("key = %q, want slack/texty", key)
	}
	if val != delta {
		t.Fatalf("value = %q, want %q", val, delta)
	}
	if len(rest) != 0 {
		t.Fatalf("trailing bytes: %d", len(rest))
	}
}

func TestBuildWebCustomDataAlignment(t *testing.T) {
	blob, err := buildWebCustomData("x")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(blob); n%4 != 0 {
		t.Fatalf("blob length %d not 4-byte aligned", n)
	}
}

// decodeString16 is deliberately an independent implementation, so a bug
// shared with the production parser cannot hide behind it.
func decodeString16(t *testing.T, b []byte) (string, []byte) {
	t.Helper()
	n := int(binary.LittleEndian.Uint32(b[:4]))
	b = b[4:]
	units := make([]uint16, n)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	consumed := n * 2
	if pad := consumed % 4; pad != 0 {
		consumed += 4 - pad
	}
	return string(utf16.Decode(units)), b[consumed:]
}

func TestParseWebCustomDataRoundTrip(t *testing.T) {
	for _, delta := range []string{
		`{"ops":[{"insert":"hi"}]}`,
		`{"ops":[{"insert":"odd length"}]}`,
		`{"ops":[{"insert":"unicode: \u00e9\u4e2d\ud83d\ude00"}]}`,
	} {
		blob, err := buildWebCustomData(delta)
		if err != nil {
			t.Fatal(err)
		}
		got, err := parseWebCustomData(blob)
		if err != nil {
			t.Fatalf("parse %q: %v", delta, err)
		}
		if got != delta {
			t.Fatalf("round trip = %q, want %q", got, delta)
		}
	}
}

func TestParseWebCustomDataRejectsNonSlackPayloads(t *testing.T) {
	for name, blob := range map[string][]byte{
		"empty":     nil,
		"too short": {1, 2, 3},
		"oversized payload size": append(
			binary.LittleEndian.AppendUint32(nil, 9999),
			binary.LittleEndian.AppendUint32(nil, 1)...,
		),
	} {
		if _, err := parseWebCustomData(blob); err == nil {
			t.Fatalf("%s: expected an error", name)
		}
	}
}
