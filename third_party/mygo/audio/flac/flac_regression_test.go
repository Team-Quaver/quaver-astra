package flac

import (
	"bytes"
	"io"
	"os"
	"testing"

	mewkizflac "github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

// TestFrameAtLastFixedBlock locks the start sample that was miscomputed for a shortened final frame.
func TestFrameAtLastFixedBlock(t *testing.T) {
	data := readTestFile(t, "testdata/tone.flac")
	d, err := NewDecoder(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	dec := d.(*decoder)

	r := bytes.NewReader(data)
	lastOff, want := lastFrame(t, r, dec.info)
	got, ok := dec.frameAt(lastOff)
	if !ok {
		t.Fatal("frameAt rejected the last frame")
	}
	if got != want {
		t.Fatalf("last frame starts at sample %d, frameAt returned %d", want, got)
	}
}

// TestSetPositionLastFixedBlock locks seeking that previously skipped a shortened final frame.
func TestSetPositionLastFixedBlock(t *testing.T) {
	data := fixedBlockFixture(t)
	d, err := NewDecoder(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	if err := d.SetPosition(30); err != nil {
		t.Fatal(err)
	}
	got := make([]float32, 2)
	n, err := d.Read(got)
	if n != 2 || err != nil {
		t.Fatalf("Read after SetPosition returned %d samples and %v", n, err)
	}
}

func readTestFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func lastFrame(t *testing.T, r *bytes.Reader, info *meta.StreamInfo) (int64, int64) {
	t.Helper()
	start, err := dataStart(r, 0, r.Size())
	if err != nil {
		t.Fatal(err)
	}
	off := start
	want := int64(0)
	for off < int64(r.Size()) {
		if _, err := r.Seek(off, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		f, err := parse(r, info)
		if err != nil {
			t.Fatal(err)
		}
		lastOff := off
		off = r.Size() - int64(r.Len())
		want += int64(f.BlockSize)
		if off == r.Size() {
			return lastOff, want - int64(f.BlockSize)
		}
	}
	t.Fatal("no FLAC frames")
	return 0, 0
}

func fixedBlockFixture(t *testing.T) []byte {
	t.Helper()
	const (
		blockSize  = 16
		nsamples   = 42
		sampleRate = 1
	)
	info := &meta.StreamInfo{
		BlockSizeMin:  blockSize,
		BlockSizeMax:  blockSize,
		SampleRate:    sampleRate,
		NChannels:     2,
		BitsPerSample: 16,
		NSamples:      nsamples,
	}
	var out bytes.Buffer
	enc, err := mewkizflac.NewEncoder(&out, info)
	if err != nil {
		t.Fatal(err)
	}
	enc.EnablePredictionAnalysis(false)
	for offset := 0; offset < nsamples; offset += blockSize {
		n := blockSize
		if nsamples-offset < n {
			n = nsamples - offset
		}
		f := &frame.Frame{
			Header: frame.Header{
				HasFixedBlockSize: true,
				BlockSize:         uint16(n),
				SampleRate:        sampleRate,
				Channels:          frame.ChannelsLR,
				BitsPerSample:     16,
			},
			Subframes: []*frame.Subframe{
				{SubHeader: frame.SubHeader{Pred: frame.PredVerbatim}, Samples: make([]int32, n), NSamples: n},
				{SubHeader: frame.SubHeader{Pred: frame.PredVerbatim}, Samples: make([]int32, n), NSamples: n},
			},
		}
		for i := range f.Subframes {
			for j := range f.Subframes[i].Samples {
				f.Subframes[i].Samples[j] = int32(offset + j + 1)
			}
		}
		if err := enc.WriteFrame(f); err != nil {
			t.Fatal(err)
		}
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
