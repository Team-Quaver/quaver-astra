package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
	"testing/synctest"
)

// withWAVSampler inserts a sampler chunk before or after the data. An
// intervening odd-length chunk tests that a scanner skips the padding.
func withWAVSampler(wav, sampler []byte, beforeData bool) []byte {
	add := func(dst []byte) []byte {
		dst = append(dst, "JUNK"...)
		dst = binary.LittleEndian.AppendUint32(dst, 1)
		dst = append(dst, 0, 0)
		dst = append(dst, "smpl"...)
		dst = binary.LittleEndian.AppendUint32(dst, uint32(len(sampler)))
		dst = append(dst, sampler...)
		if len(sampler)%2 != 0 {
			dst = append(dst, 0)
		}
		return dst
	}
	var out []byte
	if beforeData {
		out = add(append(out, wav[:wavHeaderSize-8]...))
		out = append(out, wav[wavHeaderSize-8:]...)
	} else {
		out = add(append(out, wav...))
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out
}

func samplerLoops(loops ...[6]uint32) []byte {
	b := make([]byte, 36)
	binary.LittleEndian.PutUint32(b[28:], uint32(len(loops)))
	for _, loop := range loops {
		for _, field := range loop {
			b = binary.LittleEndian.AppendUint32(b, field)
		}
	}
	return b
}

type wavMetadataReader struct {
	*bytes.Reader
	dataFrom, dataTo int64
}

func (r wavMetadataReader) ReadAt(dst []byte, off int64) (int, error) {
	if off < r.dataTo && off+int64(len(dst)) > r.dataFrom {
		return 0, errors.New("read of the PCM data")
	}
	return r.Reader.ReadAt(dst, off)
}

func TestReadWAVLoop(t *testing.T) {
	wav := wavBytes(t, NewSound(44100, 2, make([]float32, 200)))
	smpl := samplerLoops(
		[6]uint32{1, 1, 2, 34, 0, 0},  // alternating
		[6]uint32{2, 0, 4, 40, 0, 2},  // finite
		[6]uint32{3, 0, 5, 40, 1, 0},  // fractional
		[6]uint32{4, 0, 9, 100, 0, 0}, // beyond the data
		[6]uint32{5, 0, 15, 79, 0, 0}, // first matching loop
		[6]uint32{6, 0, 16, 85, 0, 0},
	)
	for _, beforeData := range []bool{true, false} {
		file := withWAVSampler(wav, smpl, beforeData)
		dataFrom := int64(wavHeaderSize)
		if beforeData {
			dataFrom += int64(len(file) - len(wav))
		}
		r := wavMetadataReader{bytes.NewReader(file), dataFrom, dataFrom + int64(len(wav)-wavHeaderSize)}
		if _, err := r.Seek(7, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		start, end, err := ReadWAVLoop(r)
		if err != nil || start != 15 || end != 80 {
			t.Fatalf("beforeData=%v: loop = [%d, %d), %v, want [15, 80)", beforeData, start, end, err)
		}
		if pos, err := r.Seek(0, io.SeekCurrent); err != nil || pos != 7 {
			t.Fatalf("the read moved the input to %d, %v", pos, err)
		}
	}
}

func TestReadWAVLoopMissingOrInvalid(t *testing.T) {
	wav := wavBytes(t, NewSound(44100, 1, make([]float32, 8)))
	outsideRIFF := withWAVSampler(wav, samplerLoops([6]uint32{1, 0, 0, 4, 0, 0}), false)
	copy(outsideRIFF[4:8], wav[4:8])
	for _, file := range [][]byte{wav, outsideRIFF, withWAVSampler(wav, samplerLoops([6]uint32{1, 0, 5, 3, 0, 0}), false)} {
		if start, end, err := ReadWAVLoop(bytes.NewReader(file)); err != nil || start != 0 || end != 0 {
			t.Fatalf("without a matching loop: got [%d, %d), %v", start, end, err)
		}
	}
	shortTable := samplerLoops([6]uint32{1, 0, 0, 4, 0, 0})[:36]
	if _, _, err := ReadWAVLoop(bytes.NewReader(withWAVSampler(wav, shortTable, false))); err == nil {
		t.Fatal("a short sampler table has no error")
	}
	// A file that plays has no loop rather than an error: its sampler
	// chunk cut off, or its last chunk missing its padding byte.
	cut := withWAVSampler(wav, samplerLoops([6]uint32{1, 0, 0, 4, 0, 0}), false)
	unpadded := append(append([]byte{}, wav...), "LIST\x03\x00\x00\x00abc"...)
	binary.LittleEndian.PutUint32(unpadded[4:], uint32(len(unpadded)-8))
	for _, file := range [][]byte{cut[:len(cut)-10], cut[:len(cut)-30], unpadded} {
		if _, err := DecodeSound(file); err != nil {
			t.Fatal(err)
		}
		if start, end, err := ReadWAVLoop(bytes.NewReader(file)); err != nil || start != 0 || end != 0 {
			t.Fatalf("a truncated or unpadded file: got [%d, %d), %v", start, end, err)
		}
	}
	for _, file := range [][]byte{nil, []byte("RIFF"), []byte("not a WAV file at all")} {
		if _, _, err := ReadWAVLoop(bytes.NewReader(file)); err != errWAV {
			t.Fatalf("%q: err = %v, want errWAV", file, err)
		}
	}
	oneFrame := withWAVSampler(wav, samplerLoops([6]uint32{1, 0, 7, 7, 0, 0}), false)
	if start, end, err := ReadWAVLoop(bytes.NewReader(oneFrame)); err != nil || start != 7 || end != 8 {
		t.Fatalf("single frame at EOF = [%d, %d), %v, want [7, 8)", start, end, err)
	}
}

func TestPlayWAVSamplerLoop(t *testing.T) {
	const start, end = 17, 61
	samples := ramp(100)
	wav := withWAVSampler(wavBytes(t, NewSound(sampleRate, 1, samples)),
		samplerLoops([6]uint32{1, 0, start, end - 1, 0, 0}), false)
	lo, hi, err := ReadWAVLoop(bytes.NewReader(wav))
	if err != nil || lo != start || hi != end {
		t.Fatalf("loop = [%d, %d), %v; want [%d, %d)", lo, hi, err, start, end)
	}
	for _, mode := range []string{"sound", "stream"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				setup(t)
				var p *Player
				var err error
				if mode == "stream" {
					p, err = OpenStream(bytes.NewReader(wav))
				} else {
					s, decodeErr := DecodeSound(wav)
					err = decodeErr
					if err == nil {
						p = s.NewPlayer()
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				defer p.Close()
				p.SetLoopFrames(lo, hi)
				p.Seek(0) // discard any frames decoded before setting the loop
				synctest.Wait()
				p.Play()
				out := render(200)
				for frame := range 200 {
					want := frame
					if frame >= end {
						want = start + (frame-end)%(end-start)
					}
					if got := out[frame*channels]; !near(got, samples[want]) {
						t.Fatalf("output frame %d = %g, want source frame %d (%g)", frame, got, want, samples[want])
					}
				}
			})
		})
	}
}
