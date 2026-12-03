package mp3

import (
	"bytes"
	"io"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
)

// tone.mp3 is 0.5 s of a 440 Hz sine at 44.1 kHz, in mono, which decodes
// to stereo with the encoder's padding.
func TestDecode(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	d, name, err := audio.NewDecoder(bytes.NewReader(data))
	if err != nil || name != "mp3" {
		t.Fatal(name, err)
	}
	if d.SampleRate() != 44100 || d.Channels() != 2 {
		t.Fatalf("%d Hz, %d channels", d.SampleRate(), d.Channels())
	}
	// go-mp3 keeps the encoder's delay and padding, a few frames of 1152.
	if n := d.Len(); n < 22050 || n > 22050+4*1152 {
		t.Errorf("Len = %d", n)
	}
	s, err := audio.DecodeSound(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Duration(); got < 500*time.Millisecond || got > 610*time.Millisecond {
		t.Errorf("Duration = %v", got)
	}
	if err := d.SetPosition(10000); err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, 2*8820)
	n := 0
	for n < len(buf) {
		m, err := d.Read(buf[n:])
		n += m
		if err != nil {
			break
		}
	}
	zc := 0
	for i := 2; i < n; i += 2 {
		if (buf[i-2] < 0) != (buf[i] < 0) {
			zc++
		}
	}
	if f := float64(zc) / 2 / (float64(n/2) / 44100); math.Abs(f-440) > 5 {
		t.Errorf("decoded %v Hz from frame 10000", f)
	}
}

func TestDamagedAfterDecodedFrame(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	// A Layer II header after a valid frame makes go-mp3 return a decoding
	// error after it has already produced samples for the earlier frame.
	badFrame := []byte{0xff, 0xfd, 0x90, 0x00}
	for name, input := range map[string][]byte{
		"at end":    append(append([]byte{}, data[:252]...), badFrame...),
		"in middle": append(append(append([]byte{}, data[:252]...), badFrame...), data[252:]...),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := audio.DecodeSound(input); err == nil {
				t.Fatal("decoded damaged audio without reporting the frame error")
			}
		})
	}
}

// A read that decoded samples before a bad frame reports the error with
// them, rather than reporting the samples as a complete decode.
func TestPartialReadKeepsTheError(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	// A Layer II header after a valid frame fails the read that had already
	// decoded that frame's samples.
	badFrame := []byte{0xff, 0xfd, 0x90, 0x00}
	d, name, err := audio.NewDecoder(bytes.NewReader(append(append([]byte{}, data[:252]...), badFrame...)))
	if err != nil || name != "mp3" {
		t.Fatal(name, err)
	}
	buf := make([]float32, 4096)
	n, err := d.Read(buf)
	if n == 0 {
		t.Fatalf("read %d samples with the error: %v", n, err)
	}
	if err == nil {
		t.Fatal("a read that ended in a bad frame reported no error")
	}
	if err == io.EOF {
		t.Fatalf("the bad frame read as a clean end: %v", err)
	}
}

// An ordinary end of the file is still reported on the next read, not as
// an error with the last samples.
func TestEndAfterSamplesIsDeferred(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	d, name, err := audio.NewDecoder(bytes.NewReader(data))
	if err != nil || name != "mp3" {
		t.Fatal(name, err)
	}
	// A buffer that holds the whole file, so that its read ends at the end
	// of the file.
	buf := make([]float32, 1<<20)
	n, err := d.Read(buf)
	if err != nil {
		t.Fatalf("the read that decoded the whole file reported %v", err)
	}
	if n == 0 {
		t.Fatal("decoded no samples")
	}
	if _, err := d.Read(buf); err != io.EOF {
		t.Fatalf("the read after the end of the file reported %v", err)
	}
}

// A damaged frame, on which go-mp3 indexes out of range, is an error, not
// a panic of the app.
func TestDamaged(t *testing.T) {
	data := []byte("\xff\xf30000000000000001\xa0" + strings.Repeat("0", 115))
	if _, err := audio.DecodeSound(data); err == nil {
		t.Fatal("decoded a damaged file")
	}
}
