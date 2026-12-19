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

type noEndSeeker struct {
	*bytes.Reader
}

func (r noEndSeeker) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekEnd {
		return 0, io.ErrClosedPipe
	}
	return r.Reader.Seek(offset, whence)
}

func TestStreamingReader(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	// Start after the Info tag so the length is only available through a
	// SeekEnd probe, which this reader deliberately rejects.
	d, err := NewDecoder(noEndSeeker{bytes.NewReader(data[252:])})
	if err != nil {
		t.Fatal(err)
	}
	if d.Len() != -1 {
		t.Fatalf("Len = %d, want -1 for an unknown streaming length", d.Len())
	}
	buf := make([]float32, 4096)
	total := 0
	for {
		n, err := d.Read(buf)
		total += n
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if total == 0 {
		t.Fatal("decoded no samples from a reader that rejects SeekEnd")
	}
}

// MPEG-2.5 Layer III uses the ff e3 sync word registered by this package.
// The frame is a minimal 32 kbps, 8 kHz mono frame with zeroed side data.
func TestMPEG25(t *testing.T) {
	data := make([]byte, 288)
	copy(data, []byte{0xff, 0xe3, 0x48, 0xc0})
	if _, err := NewDecoder(bytes.NewReader(data)); err != nil {
		t.Fatalf("MPEG-2.5 frame was rejected: %v", err)
	}
}

// tone.mp3 is 0.5 s of a 440 Hz sine at 44.1 kHz, in mono, with a gapless
// encoder tag.
func TestDecode(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	d, name, err := audio.NewDecoder(bytes.NewReader(data))
	if err != nil || name != "mp3" {
		t.Fatal(name, err)
	}
	if d.SampleRate() != 44100 || d.Channels() != 1 {
		t.Fatalf("%d Hz, %d channels", d.SampleRate(), d.Channels())
	}
	if n := d.Len(); n != 22050 {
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
	buf := make([]float32, 8820)
	n := 0
	for n < len(buf) {
		m, err := d.Read(buf[n:])
		n += m
		if err != nil {
			break
		}
	}
	zc := 0
	for i := 1; i < n; i++ {
		if (buf[i-1] < 0) != (buf[i] < 0) {
			zc++
		}
	}
	if f := float64(zc) / 2 / (float64(n) / 44100); math.Abs(f-440) > 5 {
		t.Errorf("decoded %v Hz from frame 10000", f)
	}
}

func TestDamagedAfterDecodedFrame(t *testing.T) {
	data, err := os.ReadFile("testdata/tone.mp3")
	if err != nil {
		t.Fatal(err)
	}
	// The first frame at offset 44 is an Info tag, so include the first audio
	// frame at offset 252 before the damaged header.
	badFrame := []byte{0xff, 0xfd, 0x90, 0x00}
	for name, input := range map[string][]byte{
		"at end":    append(append([]byte{}, data[:433]...), badFrame...),
		"in middle": append(append(append([]byte{}, data[:544]...), badFrame...), data[544:]...),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := audio.DecodeSound(input)
			if name == "at end" && err == nil {
				t.Fatal("decoded a truncated damaged frame without reporting an error")
			}
			if name == "in middle" && err != nil {
				t.Fatalf("failed to resync after a damaged frame: %v", err)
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
	// A truncated frame after decoded audio fails the read that had already
	// decoded the earlier samples.
	badFrame := []byte{0xff, 0xfd, 0x90, 0x00}
	d, name, err := audio.NewDecoder(bytes.NewReader(append(append([]byte{}, data[:544]...), badFrame...)))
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

// A damaged frame is an error, not a panic of the app.
func TestDamaged(t *testing.T) {
	data := []byte("\xff\xf30000000000000001\xa0" + strings.Repeat("0", 115))
	if _, err := audio.DecodeSound(data); err == nil {
		t.Fatal("decoded a damaged file")
	}
}

// stereo.mp3 is 0.25 s at 44.1 kHz, stereo: 440 Hz on left, 880 Hz on right.
// Regression test for Read computing byte length as len(dst)/channels*4 instead
// of (len(dst)/channels)*channels*4, which returned half-sized/odd-sample reads
// and stalled callers looping for a full buffer once 1 sample remained.
func TestDecodeStereo(t *testing.T) {
	data, err := os.ReadFile("testdata/stereo.mp3")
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

	// Reading fewer samples than one frame returns (0, nil) without advancing.
	if n, err := d.Read(make([]float32, 1)); n != 0 || err != nil {
		t.Fatalf("short dst read = (%d, %v), want (0, nil)", n, err)
	}

	// Odd frame counts and single-frame reads must fill the full slice in whole
	// stereo frames without returning odd sample counts or stalling.
	const wantFrames = 8821 // ~0.2 s, odd frame count, shorter than 0.25 s file
	buf := make([]float32, wantFrames*2)
	steps := []int{2, 6, 10, 14, 1002, 2002, 4096}
	got := 0
	for i := 0; got < len(buf); i++ {
		end := min(len(buf), got+steps[i%len(steps)])
		n, err := d.Read(buf[got:end])
		if err != nil {
			t.Fatalf("read %d (want %d): %v", i, end-got, err)
		}
		if n != end-got {
			t.Fatalf("read %d returned %d samples, want %d", i, n, end-got)
		}
		if n%2 != 0 {
			t.Fatalf("read %d returned odd sample count %d", i, n)
		}
		got += n
	}

	// Verify channel separation is preserved across all odd-sized reads:
	// left channel ~440 Hz, right channel ~880 Hz.
	var zcL, zcR int
	for f := 1; f < wantFrames; f++ {
		if (buf[2*(f-1)] < 0) != (buf[2*f] < 0) {
			zcL++
		}
		if (buf[2*(f-1)+1] < 0) != (buf[2*f+1] < 0) {
			zcR++
		}
	}
	dur := float64(wantFrames) / 44100
	freqL := float64(zcL) / 2 / dur
	freqR := float64(zcR) / 2 / dur
	if math.Abs(freqL-440) > 10 || math.Abs(freqR-880) > 10 {
		t.Errorf("decoded L=%.1f Hz R=%.1f Hz, want ~440 Hz and ~880 Hz", freqL, freqR)
	}
}
