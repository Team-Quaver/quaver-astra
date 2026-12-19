package mp4

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func testBox(typ string, body ...[]byte) []byte {
	n := 8
	for _, b := range body {
		n += len(b)
	}
	out := make([]byte, 0, n)
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(n))
	out = append(out, size[:]...)
	out = append(out, typ...)
	for _, b := range body {
		out = append(out, b...)
	}
	return out
}

// fragmentedTrack builds a trak with a tkhd of the given version and body
// length, its media header and sample description, and an empty mvex: the
// shape parseTrack reads a track ID from for a fragmented file.
func fragmentedTrack(version byte, tkhdLen int, id uint32) (trak, mdia, mvex []byte) {
	tkhd := make([]byte, tkhdLen)
	if tkhdLen > 0 {
		tkhd[0] = version
	}
	at := 12
	if version == 1 {
		at = 20
	}
	if tkhdLen >= at+4 {
		binary.BigEndian.PutUint32(tkhd[at:], id)
	}
	mdhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mdhd[12:], 44100)
	binary.BigEndian.PutUint32(mdhd[16:], 100)
	hdlr := make([]byte, 12)
	copy(hdlr[8:], "soun")
	stsd := make([]byte, 44)
	binary.BigEndian.PutUint32(stsd[8:], 36)
	copy(stsd[12:], "xxxx")
	mdia = testBox("mdia",
		testBox("mdhd", mdhd),
		testBox("hdlr", hdlr),
		testBox("minf", testBox("stbl", testBox("stsd", stsd))),
	)
	trak = testBox("trak", testBox("tkhd", tkhd), mdia)
	mvex = testBox("mvex")
	return trak, mdia, mvex
}

// Version 1 keeps 64-bit times, so its track ID starts at byte 20 and a
// box shorter than 24 bytes does not hold one. Reading it anyway panics;
// a short box is treated as holding no ID, like a missing tkhd.
func TestParseTrackTkhd(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version byte
		length  int
		id      uint32
		want    uint32
	}{
		{"version 1 short at 16", 1, 16, 7, 0},
		{"version 1 short at 23", 1, 23, 7, 0},
		{"version 1 full", 1, 24, 7, 7},
		{"version 0 full", 0, 16, 9, 9},
		{"version 0 short at 15", 0, 15, 9, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trak, mdia, mvex := fragmentedTrack(tc.version, tc.length, tc.id)
			// parseMoov hands parseTrack the boxes' bodies.
			a, err := parseTrack(trak[8:], mdia[8:], mvex[8:], false)
			if err != nil {
				t.Fatal(err)
			}
			if a.id != tc.want {
				t.Errorf("track ID %d, want %d", a.id, tc.want)
			}
			if !a.Fragmented {
				t.Error("track not fragmented")
			}
		})
	}
}

// The same short version 1 box in a whole file: reading the track
// describes it instead of panicking.
func TestReadTrackShortTkhd(t *testing.T) {
	trak, _, mvex := fragmentedTrack(1, 16, 7)
	b := testBox("moov", trak, mvex)
	file := append(testBox("ftyp", []byte("isom\x00\x00\x00\x00isom")), b...)
	tr, err := ReadTrack(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	if !tr.Fragmented {
		t.Errorf("%+v", tr)
	}
}
