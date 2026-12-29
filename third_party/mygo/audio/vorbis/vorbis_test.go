package vorbis

import (
	"bytes"
	"errors"
	"math"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
)

// With only Vorbis registered, Ogg Opus should report an unknown format.
func TestOtherOgg(t *testing.T) {
	// The first page of a mono stream written by ffmpeg with libopus.
	b := []byte("OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00\x9f\x33\x72\xbe\x00\x00\x00\x00" +
		"\xb4\xd4\xc9\x2c\x01\x13OpusHead\x01\x01\x38\x01\x80\xbb\x00\x00\x00\x00\x00")
	if _, name, err := audio.NewDecoder(bytes.NewReader(b)); name != "" || !errors.Is(err, audio.ErrFormat) {
		t.Fatalf("Ogg Opus: got %q, %v", name, err)
	}
}

func TestOggPacketBoundary(t *testing.T) {
	// The signature follows both lacing bytes. In the first case it
	// straddles two packets, in the second it's a damaged Vorbis header.
	b := make([]byte, 27)
	copy(b, "OggS")
	b[5], b[26] = 2, 2
	b = append(b, 1, 7)
	b = append(b, "\x01vorbis!"...)
	if _, name, err := audio.NewDecoder(bytes.NewReader(b)); name != "" || err != audio.ErrFormat {
		t.Fatalf("split signature: got %q, %v", name, err)
	}
	b[27], b[28] = 7, 1
	if _, name, err := audio.NewDecoder(bytes.NewReader(b)); name != "vorbis" || err == nil || err == audio.ErrFormat {
		t.Fatalf("damaged Vorbis: got %q, %v", name, err)
	}
}

func TestAfterTag(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.ogg")
	if err != nil {
		t.Fatal(err)
	}
	plain, _, err := audio.NewDecoder(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	tag := []byte("ID3\x04\x00\x00\x00\x00\x00\x03abc")
	d, name, err := audio.NewDecoder(bytes.NewReader(append(tag, data...)))
	if err != nil || name != "vorbis" {
		t.Fatal(name, err)
	}
	if d.Len() != plain.Len() {
		t.Fatalf("Len = %d, want %d", d.Len(), plain.Len())
	}
	if err := d.SetPosition(100); err != nil {
		t.Fatal(err)
	}

	// An ID3 tag larger than oggvorbis's maxPageSize (65307) must not let
	// Seek(-maxPageSize, io.SeekEnd) scan back into the tag.
	const bodySize = 70000
	big := make([]byte, 10+bodySize)
	copy(big, "ID3\x04\x00\x00")
	big[6] = byte((bodySize >> 21) & 0x7f)
	big[7] = byte((bodySize >> 14) & 0x7f)
	big[8] = byte((bodySize >> 7) & 0x7f)
	big[9] = byte(bodySize & 0x7f)
	copy(big[20000:], "OggS\x00\x04\x01\x00\x00\x00\x00\x00\x00\x00")
	d, name, err = audio.NewDecoder(bytes.NewReader(append(big, data...)))
	if err != nil || name != "vorbis" {
		t.Fatal(name, err)
	}
	if d.Len() != plain.Len() {
		t.Fatalf("large tag Len = %d, want %d", d.Len(), plain.Len())
	}
	if err := d.SetPosition(100); err != nil {
		t.Fatal(err)
	}
}

// tone.ogg is 0.5 s of a 440 Hz sine at 22.05 kHz, in stereo.
func TestDecode(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.ogg")
	if err != nil {
		t.Fatal(err)
	}
	d, name, err := audio.NewDecoder(bytes.NewReader(data))
	if err != nil || name != "vorbis" {
		t.Fatal(name, err)
	}
	if d.SampleRate() != 22050 || d.Channels() != 2 || d.Len() < 11025 || d.Len() > 11025+128 {
		t.Fatalf("%d Hz, %d channels, %d frames", d.SampleRate(), d.Channels(), d.Len())
	}
	buf := make([]float32, 2*d.Len())
	n := 0
	for n < len(buf) {
		m, err := d.Read(buf[n:])
		n += m
		if err != nil {
			break
		}
	}
	if n != len(buf) {
		t.Fatalf("decoded %d samples", n)
	}
	// Zero crossings of the left channel, 2 a period.
	zc := 0
	for i := 2; i < n; i += 2 {
		if (buf[i-2] < 0) != (buf[i] < 0) {
			zc++
		}
	}
	if f := float64(zc) / 2 / (float64(n/2) / 22050); math.Abs(f-440) > 5 {
		t.Errorf("decoded %v Hz", f)
	}
	s, err := audio.DecodeSound(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Duration(); got < 500*time.Millisecond || got > 510*time.Millisecond {
		t.Errorf("Duration = %v", got)
	}
	if err := d.SetPosition(5000); err != nil {
		t.Error(err)
	}
}

// A page of no segments, as a damaged or cut file may hold, is an error,
// not a panic of the app (oggvorbis before 1.0.6).
func TestDamaged(t *testing.T) {
	data := []byte("OggS\x00000000000000000000000\x000")
	if _, err := audio.DecodeSound(data); err == nil {
		t.Fatal("decoded a damaged file")
	}
}
