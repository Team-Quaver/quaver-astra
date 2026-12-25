package video

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//go:embed testdata/h264_422_10bit.mp4
var h26442210BitMP4 []byte

func mp4Box(typ string, body ...[]byte) []byte {
	n := 8
	for _, b := range body {
		n += len(b)
	}
	out := make([]byte, 8, n)
	binary.BigEndian.PutUint32(out[0:4], uint32(n))
	copy(out[4:8], typ)
	for _, b := range body {
		out = append(out, b...)
	}
	return out
}

func syntheticMP4(sampleEntry string, profileIDC uint8, moovAtEnd, fragmented, withExtraTracks bool) []byte {
	ftyp := mp4Box("ftyp", []byte("XAVC\x00\x00\x00\x00XAVCmp42"))
	mdat := mp4Box("mdat", make([]byte, 64))

	// VisualSampleEntry: 78-byte fixed header followed by child boxes.
	var entryBody []byte
	entryBody = append(entryBody, make([]byte, 78)...)
	if sampleEntry == "avc1" || sampleEntry == "avc3" {
		avcC := mp4Box("avcC", []byte{1, profileIDC, 0x00, 0x2a, 0xff, 0xe0, 0x00})
		entryBody = append(entryBody, avcC...)
	} else {
		entryBody = append(entryBody, mp4Box("hvcC", []byte{1, 0x02, 0x00, 0x00})...)
	}
	stsdHeader := make([]byte, 8)
	binary.BigEndian.PutUint32(stsdHeader[4:8], 1) // entry_count = 1
	stsd := mp4Box("stsd", stsdHeader, mp4Box(sampleEntry, entryBody))
	stbl := mp4Box("stbl", stsd)
	minf := mp4Box("minf", stbl)
	hdlrBody := make([]byte, 12)
	copy(hdlrBody[8:12], "vide")
	mdia := mp4Box("mdia", mp4Box("hdlr", hdlrBody), minf)
	videTrak := mp4Box("trak", mdia)

	var moovChildren [][]byte
	if withExtraTracks {
		audHdlr := make([]byte, 12)
		copy(audHdlr[8:12], "soun")
		moovChildren = append(moovChildren, mp4Box("trak", mp4Box("mdia", mp4Box("hdlr", audHdlr))))
		metaHdlr := make([]byte, 12)
		copy(metaHdlr[8:12], "meta")
		moovChildren = append(moovChildren, mp4Box("trak", mp4Box("mdia", mp4Box("hdlr", metaHdlr))))
	}
	moovChildren = append(moovChildren, videTrak)
	if fragmented {
		moovChildren = append(moovChildren, mp4Box("mvex", make([]byte, 8)))
	}
	moov := mp4Box("moov", moovChildren...)

	var file []byte
	file = append(file, ftyp...)
	if moovAtEnd {
		file = append(file, mdat...)
		file = append(file, moov...)
	} else {
		file = append(file, moov...)
		file = append(file, mdat...)
	}
	return file
}

func TestMP4H264ProfileFixtures(t *testing.T) {
	p, ok := mp4H264ProfileBytes(h26442210BitMP4)
	if !ok || p != 122 {
		t.Fatalf("h264_422_10bit.mp4: profile=%d ok=%v, want 122 true", p, ok)
	}
	err := errUnsupportedWindowsH264(uint32(p))
	if !errors.Is(err, errors.ErrUnsupported) || !strings.Contains(err.Error(), "High 4:2:2") {
		t.Fatalf("errUnsupportedWindowsH264(122) = %v, want errors.ErrUnsupported mentioning High 4:2:2", err)
	}

	// Standard 8-bit 4:2:0 H.264 fixture must remain supported.
	p, ok = mp4H264ProfileBytes(framesMP4)
	if !ok {
		t.Fatalf("frames.mp4: expected H.264 profile, got ok=false")
	}
	if err := errUnsupportedWindowsH264(uint32(p)); err != nil {
		t.Fatalf("frames.mp4 profile %d unexpectedly rejected: %v", p, err)
	}

	// Also exercise file-path reading.
	path := filepath.Join(t.TempDir(), "xavc.mp4")
	if err := os.WriteFile(path, h26442210BitMP4, 0o644); err != nil {
		t.Fatal(err)
	}
	if p, ok := mp4H264Profile(path); !ok || p != 122 {
		t.Fatalf("mp4H264Profile(%s) = (%d, %v), want (122, true)", path, p, ok)
	}
}

func TestMP4H264ProfileSynthetic(t *testing.T) {
	for _, tc := range []struct {
		name        string
		entry       string
		profile     uint8
		moovAtEnd   bool
		fragmented  bool
		extraTracks bool
		wantOK      bool
		wantProfile uint8
		wantUnsup   bool
	}{
		{"baseline", "avc1", 66, false, false, false, true, 66, false},
		{"main", "avc1", 77, false, false, false, true, 77, false},
		{"high_8bit", "avc1", 100, false, false, false, true, 100, false},
		{"high_10", "avc1", 110, false, false, false, true, 110, true},
		{"xavc_high_422_moov_end", "avc1", 122, true, false, true, true, 122, true},
		{"avc3_high_444_fragmented", "avc3", 244, false, true, true, true, 244, true},
		{"cavlc_444", "avc1", 44, false, false, false, true, 44, true},
		{"hevc_10bit_not_h264", "hvc1", 0, false, false, false, false, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := syntheticMP4(tc.entry, tc.profile, tc.moovAtEnd, tc.fragmented, tc.extraTracks)
			got, ok := mp4H264ProfileBytes(data)
			if ok != tc.wantOK || got != tc.wantProfile {
				t.Fatalf("mp4H264ProfileBytes = (%d, %v), want (%d, %v)", got, ok, tc.wantProfile, tc.wantOK)
			}
			err := errUnsupportedWindowsH264(uint32(got))
			if tc.wantUnsup && !errors.Is(err, errors.ErrUnsupported) {
				t.Fatalf("expected errors.ErrUnsupported for profile %d, got %v", got, err)
			}
			if !tc.wantUnsup && err != nil {
				t.Fatalf("unexpected error for profile %d: %v", got, err)
			}
		})
	}

	if p, ok := mp4H264ProfileBytes([]byte("not an mp4 file at all")); ok || p != 0 {
		t.Fatalf("non-MP4 returned (%d, %v), want (0, false)", p, ok)
	}
}

func TestH264SequenceHeaderProfile(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		want uint8
		ok   bool
	}{
		{"4byte_start_code_high422", []byte{0, 0, 0, 1, 0x67, 0x7a, 0x00, 0x2a}, 122, true},
		{"3byte_start_code_high10", []byte{0, 0, 1, 0x67, 0x6e, 0x00, 0x28}, 110, true},
		{"aud_before_sps", []byte{0, 0, 0, 1, 0x09, 0xf0, 0, 0, 0, 1, 0x67, 0x7a, 0x00, 0x2a}, 122, true},
		{"no_sps", []byte{0, 0, 0, 1, 0x68, 0xee, 0x3c, 0x80}, 0, false},
		{"empty", nil, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := h264SequenceHeaderProfile(tc.data)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("h264SequenceHeaderProfile = (%d, %v), want (%d, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}
