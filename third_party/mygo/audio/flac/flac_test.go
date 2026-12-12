package flac_test

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/egoist/mygo/audio/flac"
	"github.com/egoist/mygo/audio/internal/audiotest"
)

// tone.flac is 2 s of two chirps at 44.1 kHz, one in each channel, in
// 16 bits: it decodes to exactly that, and a seek lands on the very frame
// asked for, near or far, as far as its last.
func TestDecode(t *testing.T) {
	b := audiotest.Read(t, "testdata/tone.flac")
	d := audiotest.Open(t, b, "flac")
	if d.SampleRate() != 44100 || d.Channels() != 2 || d.Len() != 88200 {
		t.Fatalf("%d Hz, %d channels, %d frames", d.SampleRate(), d.Channels(), d.Len())
	}
	got := audiotest.ReadAll(t, d)
	if len(got) != 88200*2 {
		t.Fatalf("decoded %d samples", len(got))
	}
	if got[2000] == got[2001] {
		t.Error("both channels alike")
	}
	audiotest.SeekLands(t, d, got, 0, 0, 1, 4095, 4096, 50000, 77777, 88199, 1000)
}

// A FLAC file may start with an ID3 tag: it decodes as without one.
func TestID3(t *testing.T) {
	b := audiotest.Read(t, "testdata/tone.flac")
	want := audiotest.ReadAll(t, audiotest.Open(t, b, "flac"))
	for _, size := range []int{128, 138, 10} {
		tag := append([]byte{
			'I', 'D', '3', 4, 0, 0,
			byte((size >> 21) & 0x7f),
			byte((size >> 14) & 0x7f),
			byte((size >> 7) & 0x7f),
			byte(size & 0x7f),
		}, make([]byte, size)...)
		d := audiotest.Open(t, append(tag, b...), "flac")
		got := audiotest.ReadAll(t, d)
		if len(got) != len(want) || audiotest.MaxDiff(got, want) != 0 {
			t.Fatalf("size %d: decoded %d samples, off by up to %g", size, len(got), audiotest.MaxDiff(got, want))
		}
		audiotest.SeekLands(t, d, want, 0, 70000)
	}
}

// Opening a FLAC must not read the bodies of metadata blocks after STREAMINFO.
func TestOpenSkipsLargeMetadata(t *testing.T) {
	b := audiotest.Read(t, "testdata/tone.flac")
	want := audiotest.ReadAll(t, audiotest.Open(t, b, "flac"))

	const paddingSize = 2 << 20
	paddingLength := uint32(paddingSize)
	padded := make([]byte, 0, len(b)+4+paddingSize)
	padded = append(padded, b[:42]...)
	padded = append(padded, 0x01, byte(paddingLength>>16), byte(paddingLength>>8), byte(paddingLength))
	padded = append(padded, make([]byte, paddingSize)...)
	padded = append(padded, b[42:]...)

	r := &countingReadSeeker{ReadSeeker: bytes.NewReader(padded)}
	d, err := flac.NewDecoder(r)
	if err != nil {
		t.Fatal(err)
	}
	if r.read > 64<<10 {
		t.Fatalf("read %d bytes while opening FLAC with %d-byte padding", r.read, paddingSize)
	}
	got := audiotest.ReadAll(t, d)
	if len(got) != len(want) || audiotest.MaxDiff(got, want) != 0 {
		t.Fatalf("decoded %d samples, off by up to %g", len(got), audiotest.MaxDiff(got, want))
	}
}

// Opening a FLAC reports a truncated body in its last metadata block.
func TestOpenTruncatedLastMetadata(t *testing.T) {
	b := audiotest.Read(t, "testdata/tone.flac")
	truncated := b[:96]
	if _, err := flac.NewDecoder(bytes.NewReader(truncated)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("NewDecoder error = %v, want %v", err, io.ErrUnexpectedEOF)
	}
}

type countingReadSeeker struct {
	io.ReadSeeker
	read int64
}

func (r *countingReadSeeker) Read(p []byte) (int, error) {
	n, err := r.ReadSeeker.Read(p)
	r.read += int64(n)
	return n, err
}

// FLAC in a fragmented MP4, as a lossless DASH stream carries it, decodes
// to what the .flac does.
func TestFragmentedMP4(t *testing.T) {
	want := audiotest.ReadAll(t, audiotest.Open(t, audiotest.Read(t, "testdata/tone.flac"), "flac"))
	d := audiotest.Open(t, audiotest.Read(t, "testdata/fragmented.m4a"), "mp4")
	if d.SampleRate() != 44100 || d.Len() != 88200 {
		t.Fatalf("%d Hz, %d frames", d.SampleRate(), d.Len())
	}
	got := audiotest.ReadAll(t, d)
	if len(got) != len(want) || audiotest.MaxDiff(got, want) != 0 {
		t.Fatalf("decoded %d samples, off by up to %g", len(got), audiotest.MaxDiff(got, want))
	}
	audiotest.SeekLands(t, d, want, 0, 0, 1, 4096, 30000, 88199)
}

func TestNotFLAC(t *testing.T) {
	if _, err := flac.NewDecoder(bytes.NewReader([]byte("OggS and more"))); err == nil {
		t.Fatal("decoded what isn't FLAC")
	}
}
