package aac

import (
	"encoding/binary"
	"math"
	"testing"
	"unsafe"
)

func TestParseASC(t *testing.T) {
	config, err := parseASC([]byte{0x12, 0x10})
	if err != nil || config.rate != 44100 || config.channels != 2 {
		t.Fatalf("config=%+v err=%v", config, err)
	}
	if _, err := parseASC([]byte{0x2b, 0x12, 0x08}); err == nil {
		t.Fatal("HE-AAC was accepted")
	}
	if _, err := parseASC([]byte{0x12}); err == nil {
		t.Fatal("truncated ASC was accepted")
	}
}

func TestParseASCExplicitRateAndBounds(t *testing.T) {
	if _, err := parseASC([]byte{0xff, 0xff, 0xff, 0xff, 0xff}); err == nil {
		t.Fatal("truncated escape object type and explicit rate were accepted")
	}
	asc := packASC(2, 15, 48000, 2)
	config, err := parseASC(asc)
	if err != nil || config.rate != 48000 || config.channels != 2 {
		t.Fatalf("config=%+v err=%v", config, err)
	}
}

func TestParseASCChannelConfigurationSevenIsEightChannels(t *testing.T) {
	config, err := parseASC(packASC(2, 4, 44100, 7))
	if err != nil || config.channels != 8 {
		t.Fatalf("config=%+v err=%v", config, err)
	}
}

func TestAppendStereoFloat32(t *testing.T) {
	encode := func(values ...float32) []byte {
		pcm := make([]byte, len(values)*4)
		for i, value := range values {
			binary.LittleEndian.PutUint32(pcm[i*4:], math.Float32bits(value))
		}
		return pcm
	}
	tests := []struct {
		name     string
		channels int
		pcm      []byte
		want     []float32
	}{
		{name: "mono", channels: 1, pcm: encode(1, 2), want: []float32{1, 1, 2, 2}},
		{name: "stereo", channels: 2, pcm: encode(1, 10, 2, 20), want: []float32{1, 10, 2, 20}},
		{name: "5.1", channels: 6, pcm: encode(1, 10, 3, 4, 5, 6, 2, 20, 30, 40, 50, 60), want: []float32{1, 10, 2, 20}},
		{name: "7.1", channels: 8, pcm: encode(1, 10, 3, 4, 5, 6, 7, 8, 2, 20, 30, 40, 50, 60, 70, 80), want: []float32{1, 10, 2, 20}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := appendStereoFloat32(nil, test.pcm, test.channels); !float32SlicesEqual(got, test.want) {
				t.Fatalf("appendStereoFloat32() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestAppendStereoInt16(t *testing.T) {
	encode := func(values ...int16) []byte {
		pcm := make([]byte, len(values)*2)
		for i, value := range values {
			binary.LittleEndian.PutUint16(pcm[i*2:], uint16(value))
		}
		return pcm
	}
	tests := []struct {
		name     string
		channels int
		pcm      []byte
		want     []float32
	}{
		{name: "mono", channels: 1, pcm: encode(32767, -32768), want: []float32{32767.0 / 32768.0, 32767.0 / 32768.0, -1, -1}},
		{name: "stereo", channels: 2, pcm: encode(32767, -32768, 16384, -16384), want: []float32{32767.0 / 32768.0, -1, 0.5, -0.5}},
		{name: "5.1", channels: 6, pcm: encode(32767, -32768, 3, 4, 5, 6, 16384, -16384, 7, 8, 9, 10), want: []float32{32767.0 / 32768.0, -1, 0.5, -0.5}},
		{name: "7.1", channels: 8, pcm: encode(32767, -32768, 3, 4, 5, 6, 7, 8, 16384, -16384, 9, 10, 11, 12, 13, 14), want: []float32{32767.0 / 32768.0, -1, 0.5, -0.5}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := appendStereoInt16(nil, test.pcm, test.channels)
			if !float32SlicesEqual(got, test.want) {
				t.Fatalf("appendStereoInt16() = %v, want %v", got, test.want)
			}
		})
	}
}

func float32SlicesEqual(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestParseASCRejectsHEAAC(t *testing.T) {
	for _, objectType := range []int{5, 29} {
		if _, err := parseASC(packASC(objectType, 4, 44100, 2)); err == nil {
			t.Fatalf("HE-AAC object type %d was accepted", objectType)
		}
	}
	bits := []uint32{2, 4, 2, 0, 0, 0, 0x2b7, 5, 1, 3}
	widths := []int{5, 4, 4, 1, 1, 1, 11, 5, 1, 4}
	asc := packBits(bits, widths)
	if _, err := parseASC(asc); err == nil {
		t.Fatal("AAC-LC with an SBR sync extension was accepted")
	}
}

func packASC(objectType, index, rate, channels int) []byte {
	bits := []uint32{uint32(objectType), uint32(index), uint32(channels)}
	widths := []int{5, 4, 4}
	if index == 15 {
		bits = []uint32{uint32(objectType), uint32(index), uint32(rate), uint32(channels)}
		widths = []int{5, 4, 24, 4}
	}
	return packBits(bits, widths)
}

func packBits(values []uint32, widths []int) []byte {
	total := 0
	for _, width := range widths {
		total += width
	}
	data := make([]byte, (total+7)/8)
	pos := 0
	for i, value := range values {
		for bit := widths[i] - 1; bit >= 0; bit-- {
			if value&(1<<uint(bit)) != 0 {
				data[pos/8] |= 1 << uint(7-pos%8)
			}
			pos++
		}
	}
	return data
}

func TestADTSHeaderBuildsASC(t *testing.T) {
	// MPEG-4 AAC-LC, 44.1 kHz, stereo, no CRC, with a 7-byte header.
	h := []byte{0xff, 0xf1, 0x50, 0x80, 0x02, 0x3f, 0xfc}
	length, rate, asc, ok := adtsHeader(h)
	if !ok || length != 17 || rate != 44100 || asc != [2]byte{0x12, 0x10} {
		t.Fatalf("length=%d rate=%d asc=%x ok=%v", length, rate, asc, ok)
	}
}

func TestAACUserDataHeaderSize(t *testing.T) {
	// Keep the native Media Foundation helper's fixed header layout stable.
	if unsafe.Sizeof(heaacWaveInfo{}) != 12 {
		t.Fatalf("HEAACWAVEINFO size %d", unsafe.Sizeof(heaacWaveInfo{}))
	}
}
