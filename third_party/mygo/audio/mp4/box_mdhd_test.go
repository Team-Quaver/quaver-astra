package mp4

import (
	"encoding/binary"
	"strings"
	"testing"
)

// A version 1 mdhd shorter than the version 1 layout holds no
// timescale: reading it with version 0 offsets would invent one
// from the 64-bit times. Full version 1 and version 0 headers keep
// theirs (the track then fails later, on its empty sample table).
func TestMDHDVersions(t *testing.T) {
	box := func(typ string, payload []byte) []byte {
		b := make([]byte, 8, 8+len(payload))
		binary.BigEndian.PutUint32(b, uint32(8+len(payload)))
		copy(b[4:], typ)
		return append(b, payload...)
	}
	timescale := func(payload []byte) error {
		_, err := parseTrack(nil, box("mdhd", payload), nil, false)
		return err
	}
	short := make([]byte, 24)
	short[0] = 1
	binary.BigEndian.PutUint32(short[12:], 44100)
	binary.BigEndian.PutUint32(short[16:], 1000)
	if err := timescale(short); err == nil || !strings.Contains(err.Error(), "no timescale") {
		t.Errorf("short version 1 mdhd: %v, want no timescale", err)
	}
	v1 := make([]byte, 32)
	v1[0] = 1
	binary.BigEndian.PutUint32(v1[20:], 44100)
	binary.BigEndian.PutUint64(v1[24:], 88200)
	if err := timescale(v1); err != nil && strings.Contains(err.Error(), "no timescale") {
		t.Errorf("version 1 mdhd refused: %v", err)
	}
	v0 := make([]byte, 24)
	binary.BigEndian.PutUint32(v0[12:], 44100)
	binary.BigEndian.PutUint32(v0[16:], 1000)
	if err := timescale(v0); err != nil && strings.Contains(err.Error(), "no timescale") {
		t.Errorf("version 0 mdhd refused: %v", err)
	}
}
