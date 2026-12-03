package audio

import (
	"bytes"
	"errors"
	"io"
	"math"
	"slices"
	"testing"
)

func TestReadPeaksWAV(t *testing.T) {
	sound := NewSound(8000, 2, []float32{
		0.25, -0.75,
		0.5, -0.125,
		0.125, 0.25,
		0.375, 0.5,
		-0.5, -0.25,
	})
	data := wavBytes(t, sound)
	for _, tc := range []struct {
		name  string
		start int64
		want  []Peak
	}{
		{"entire clip", 0, []Peak{{-0.75, 0.5}, {0.125, 0.5}, {-0.5, -0.25}}},
		{"after seeking", 1, []Peak{{-0.125, 0.5}, {-0.5, 0.5}}},
		{"empty", 5, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, _, err := NewDecoder(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if tc.start != 0 {
				if err := d.SetPosition(tc.start); err != nil {
					t.Fatal(err)
				}
			}
			got, frames, err := ReadPeaks(d, 2)
			if !slices.Equal(got, tc.want) || frames != 5-tc.start || err != nil {
				t.Fatalf("ReadPeaks = %v, %d frames, %v, want %v and %d frames", got, frames, err, tc.want, 5-tc.start)
			}
		})
	}
}

type peakTestDecoder struct {
	genDecoder
	read func([]float32) (int, error)
}

func (d *peakTestDecoder) Read(buf []float32) (int, error) { return d.read(buf) }

func TestReadPeaksAcrossReads(t *testing.T) {
	chunks := [][]float32{
		{0.25, -0.25},
		{0.875, -0.875, 0.125, 0.25, 0.25, 0.375},
		{0.25, -1.25, 1.25, 0.25, -0.25, -0.5},
		{float32(math.NaN()), float32(math.NaN())},
	}
	d := &peakTestDecoder{genDecoder: genDecoder{ch: 2, length: -1}}
	d.read = func(buf []float32) (int, error) {
		n := copy(buf, chunks[0])
		chunks = chunks[1:]
		if len(chunks) == 0 {
			return n, io.EOF
		}
		return n, nil
	}
	got, frames, err := ReadPeaks(d, 3)
	want := []Peak{{-0.875, 0.875}, {-1, 1}, {-0.5, 0}}
	if !slices.Equal(got, want) || frames != 8 || err != nil {
		t.Fatalf("ReadPeaks = %v, %d frames, %v, want %v and 8 frames", got, frames, err, want)
	}
	if d.closed.Load() {
		t.Error("ReadPeaks closed the decoder")
	}
}

func TestReadPeaksPlayedChannels(t *testing.T) {
	// Four channels: players play the first two, so the others don't count.
	samples := []float32{0.25, -0.5, 1, -1, 0.125, 0.5, -1, 1}
	d := &peakTestDecoder{genDecoder: genDecoder{ch: 4, length: -1}}
	d.read = func(buf []float32) (int, error) {
		n := copy(buf, samples)
		samples = samples[n:]
		return n, io.EOF
	}
	got, frames, err := ReadPeaks(d, 2)
	if want := []Peak{{-0.5, 0.5}}; !slices.Equal(got, want) || frames != 2 || err != nil {
		t.Fatalf("ReadPeaks = %v, %d frames, %v, want %v and 2 frames", got, frames, err, want)
	}
}

func TestReadPeaksErrors(t *testing.T) {
	failure := errors.New("read failure")
	for _, tc := range []struct {
		name     string
		group    int
		channels int
		read     func([]float32) (int, error)
		want     error
	}{
		{"invalid group", 0, 1, nil, nil},
		{"invalid channel count", 1, 0, nil, nil},
		{"partial frame", 1, 2, func([]float32) (int, error) { return 1, io.EOF }, nil},
		{"count past buffer", 1, 1, func(buf []float32) (int, error) { return len(buf) + 1, nil }, nil},
		{"no progress", 1, 1, func([]float32) (int, error) { return 0, nil }, io.ErrNoProgress},
		{"read failure", 1, 1, func([]float32) (int, error) { return 1, failure }, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &peakTestDecoder{genDecoder: genDecoder{ch: tc.channels, length: -1}, read: tc.read}
			peaks, frames, err := ReadPeaks(d, tc.group)
			if peaks != nil || frames != 0 || err == nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("ReadPeaks = %v, %d, %v, want no data and error %v", peaks, frames, err, tc.want)
			}
		})
	}
}

func BenchmarkWaveform(b *testing.B) {
	const frames = 10 * sampleRate
	const channels = 2
	b.Run("ReadPeaks", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, _, err := ReadPeaks(&genDecoder{ch: channels, length: frames}, sampleRate/100); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ReadSound", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := ReadSound(&genDecoder{ch: channels, length: frames}); err != nil {
				b.Fatal(err)
			}
		}
	})
}
