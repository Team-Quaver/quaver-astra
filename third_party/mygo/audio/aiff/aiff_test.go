package aiff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/audio/internal/audiotest"
)

type aiffChunk struct {
	id   string
	data []byte
}

func makeAIFF(form string, channels, bits int, rate float64, frames uint32, codec string, samples []byte, offset int, extra ...aiffChunk) []byte {
	commSize := 18
	if form == "AIFC" {
		commSize = 22
	}
	comm := make([]byte, commSize)
	binary.BigEndian.PutUint16(comm[0:], uint16(channels))
	binary.BigEndian.PutUint32(comm[2:], frames)
	binary.BigEndian.PutUint16(comm[6:], uint16(bits))
	putExtended(comm[8:18], rate)
	if form == "AIFC" {
		copy(comm[18:], codec)
	}
	ssnd := make([]byte, 8+offset+len(samples))
	binary.BigEndian.PutUint32(ssnd, uint32(offset))
	binary.BigEndian.PutUint32(ssnd[4:], 0x12345678)
	copy(ssnd[8+offset:], samples)
	chunks := append([]aiffChunk{}, extra...)
	chunks = append(chunks, aiffChunk{"COMM", comm}, aiffChunk{"SSND", ssnd})
	var body bytes.Buffer
	body.WriteString(form)
	for _, c := range chunks {
		body.WriteString(c.id)
		var size [4]byte
		binary.BigEndian.PutUint32(size[:], uint32(len(c.data)))
		body.Write(size[:])
		body.Write(c.data)
		if len(c.data)&1 != 0 {
			body.WriteByte(0)
		}
	}
	out := make([]byte, 8)
	copy(out, "FORM")
	binary.BigEndian.PutUint32(out[4:], uint32(body.Len()))
	return append(out, body.Bytes()...)
}

func putExtended(dst []byte, value float64) {
	f, exp := math.Frexp(value)
	mant := uint64(math.Ldexp(f, 64))
	binary.BigEndian.PutUint16(dst, uint16(exp-1+16383))
	binary.BigEndian.PutUint64(dst[2:], mant)
}

func readAll(t *testing.T, d audio.Decoder) []float32 {
	t.Helper()
	return audiotest.ReadAll(t, d)
}

func TestDetectionDecodeSoundAndPCM(t *testing.T) {
	tests := []struct {
		bits int
		data []byte
		want []float32
	}{
		{8, []byte{0x80, 0xff, 0x00, 0x7f}, []float32{-1, -1.0 / 128, 0, 127.0 / 128}},
		{16, bytesForBE([]int32{-32768, -1, 0, 32767}, 2), []float32{-1, -1.0 / 32768, 0, 32767.0 / 32768}},
		{24, bytesForBE([]int32{-8388608, -1, 0, 8388607}, 3), []float32{-1, -1.0 / 8388608, 0, 8388607.0 / 8388608}},
		{32, bytesForBE([]int32{math.MinInt32, -1, 0, math.MaxInt32}, 4), []float32{-1, -1.0 / 2147483648, 0, 2147483647.0 / 2147483648}},
	}
	for _, tc := range tests {
		b := makeAIFF("AIFF", 1, tc.bits, 44100, uint32(len(tc.want)), "", tc.data, 0)
		d, name, err := audio.NewDecoder(bytes.NewReader(b))
		if err != nil || name != "aiff" {
			t.Fatalf("bits %d: NewDecoder = %q, %v", tc.bits, name, err)
		}
		got := readAll(t, d)
		if len(got) != len(tc.want) || audiotest.MaxDiff(got, tc.want) > 1e-6 {
			t.Fatalf("bits %d: got %#v, want %#v", tc.bits, got, tc.want)
		}
		s, err := audio.DecodeSound(b)
		if err != nil || s.Duration() == 0 {
			t.Fatalf("bits %d: DecodeSound = %v", tc.bits, err)
		}
	}
}

func bytesForBE(values []int32, width int) []byte {
	out := make([]byte, len(values)*width)
	for i, v := range values {
		for j := 0; j < width; j++ {
			out[i*width+j] = byte(uint32(v) >> uint(8*(width-j-1)))
		}
	}
	return out
}

func bytesForLE(values []int32, width int) []byte {
	out := make([]byte, len(values)*width)
	for i, v := range values {
		for j := 0; j < width; j++ {
			out[i*width+j] = byte(uint32(v) >> uint(8*j))
		}
	}
	return out
}

func TestAIFCCodecs(t *testing.T) {
	tests := []struct {
		codec string
		bits  int
		data  []byte
		want  []float32
	}{
		{"NONE", 16, bytesForBE([]int32{-32768, 16384}, 2), []float32{-1, 0.5}},
		{"twos", 8, bytesForBE([]int32{-128, 64}, 1), []float32{-1, 0.5}},
		{"twos", 16, bytesForBE([]int32{-32768, 16384}, 2), []float32{-1, 0.5}},
		{"in24", 24, bytesForBE([]int32{-8388608, 4194304}, 3), []float32{-1, 0.5}},
		{"in32", 32, bytesForBE([]int32{math.MinInt32, 1073741824}, 4), []float32{-1, 0.5}},
		{"raw ", 8, []byte{0, 192}, []float32{-1, 0.5}},
		{"sowt", 16, bytesForLE([]int32{-32768, 16384}, 2), []float32{-1, 0.5}},
		{"sowt", 24, bytesForLE([]int32{-8388608, 4194304}, 3), []float32{-1, 0.5}},
		{"sowt", 32, bytesForLE([]int32{math.MinInt32, 1073741824}, 4), []float32{-1, 0.5}},
		{"fl32", 32, float32Bytes([]float32{-1.25, 0.75}), []float32{-1.25, 0.75}},
		{"FL32", 32, float32Bytes([]float32{-1.25, 0.75}), []float32{-1.25, 0.75}},
		{"fl64", 64, float64Bytes([]float64{-1.25, 0.75}), []float32{-1.25, 0.75}},
		{"FL64", 64, float64Bytes([]float64{-1.25, 0.75}), []float32{-1.25, 0.75}},
	}
	for _, tc := range tests {
		b := makeAIFF("AIFC", 1, tc.bits, 48000, uint32(len(tc.want)), tc.codec, tc.data, 0)
		d := audiotest.Open(t, b, "aiff")
		got := readAll(t, d)
		if audiotest.MaxDiff(got, tc.want) > 1e-6 {
			t.Errorf("%s/%d: got %#v, want %#v", tc.codec, tc.bits, got, tc.want)
		}
		if _, err := audio.DecodeSound(b); err != nil {
			t.Errorf("%s/%d: DecodeSound: %v", tc.codec, tc.bits, err)
		}
	}
}

func float32Bytes(values []float32) []byte {
	out := make([]byte, len(values)*4)
	for i, v := range values {
		binary.BigEndian.PutUint32(out[i*4:], math.Float32bits(v))
	}
	return out
}

func float64Bytes(values []float64) []byte {
	out := make([]byte, len(values)*8)
	for i, v := range values {
		binary.BigEndian.PutUint64(out[i*8:], math.Float64bits(v))
	}
	return out
}

func TestChunksOffsetChannelsAndSeek(t *testing.T) {
	// An odd metadata chunk exercises IFF's one-byte chunk padding. Three
	// channels also checks that reads and positions remain frame aligned.
	data := bytesForBE([]int32{1 << 30, -1 << 30, 0, 0, 1 << 29, -1 << 29}, 4)
	b := makeAIFF("AIFF", 3, 32, 44100, 2, "", data, 5, aiffChunk{"JUNK", []byte{1}})
	d := audiotest.Open(t, b, "aiff")
	want := []float32{0.5, -0.5, 0, 0, 0.25, -0.25}
	got := readAll(t, d)
	if audiotest.MaxDiff(got, want) > 1e-6 {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	audiotest.SeekLands(t, d, want, 0, 0, 1, 2)
	for _, frame := range []int64{-1, 3} {
		if err := d.SetPosition(frame); err == nil {
			t.Errorf("SetPosition(%d) succeeded", frame)
		}
	}
}

func TestErrorsAndNonAIFFDetection(t *testing.T) {
	nonAIFF := []byte("FORM\x00\x00\x00\x04ILBM")
	if _, name, err := audio.NewDecoder(bytes.NewReader(nonAIFF)); !errors.Is(err, audio.ErrFormat) || name != "" {
		t.Fatalf("non-AIFF FORM detected as %q, %v", name, err)
	}
	for _, c := range []struct {
		codec string
		bits  int
	}{{"ulaw", 16}, {"MAC3", 16}, {"ima4", 0}} { // Apple writes ima4 with no sample size
		b := makeAIFF("AIFC", 1, c.bits, 44100, 0, c.codec, nil, 0)
		if _, err := NewDecoder(bytes.NewReader(b)); err == nil || !bytes.Contains([]byte(err.Error()), []byte("unsupported")) {
			t.Errorf("codec %q error = %v", c.codec, err)
		}
	}
	if _, err := NewDecoder(bytes.NewReader(makeAIFF("AIFC", 1, 16, 44100, 0, "raw ", nil, 0))); err == nil {
		t.Error("16-bit raw accepted")
	}
	valid := makeAIFF("AIFF", 1, 16, 44100, 1, "", []byte{0, 0}, 0)
	cases := []struct {
		name string
		data []byte
	}{
		{"truncated", valid[:len(valid)-1]},
		{"missing COMM", makeForm("AIFF", aiffChunk{"SSND", make([]byte, 8)})},
		{"missing SSND", makeForm("AIFF", aiffChunk{"COMM", validComm(1, 16, 44100, 0)})},
		{"zero channels", makeAIFF("AIFF", 0, 16, 44100, 0, "", nil, 0)},
	}
	for _, tc := range cases {
		if _, err := NewDecoder(bytes.NewReader(tc.data)); err == nil {
			t.Errorf("%s accepted invalid file", tc.name)
		}
	}
	for _, rate := range []func([]byte){func(b []byte) { binary.BigEndian.PutUint16(b, 0) }, func(b []byte) { binary.BigEndian.PutUint16(b, 0x7fff); binary.BigEndian.PutUint64(b[2:], 1<<63) }, func(b []byte) { binary.BigEndian.PutUint16(b, 0xffff); binary.BigEndian.PutUint64(b[2:], 1<<63) }} {
		b := makeAIFF("AIFF", 1, 16, 44100, 0, "", nil, 0)
		rate(b[28:38])
		if _, err := NewDecoder(bytes.NewReader(b)); err == nil || !bytes.Contains([]byte(err.Error()), []byte("sample rate")) {
			t.Errorf("invalid rate error = %v", err)
		}
	}
}

func validComm(channels, bits int, rate float64, frames uint32) []byte {
	b := make([]byte, 18)
	binary.BigEndian.PutUint16(b, uint16(channels))
	binary.BigEndian.PutUint32(b[2:], frames)
	binary.BigEndian.PutUint16(b[6:], uint16(bits))
	putExtended(b[8:], rate)
	return b
}

func makeForm(form string, chunks ...aiffChunk) []byte {
	var body bytes.Buffer
	body.WriteString(form)
	for _, c := range chunks {
		body.WriteString(c.id)
		var size [4]byte
		binary.BigEndian.PutUint32(size[:], uint32(len(c.data)))
		body.Write(size[:])
		body.Write(c.data)
		if len(c.data)&1 != 0 {
			body.WriteByte(0)
		}
	}
	out := make([]byte, 8)
	copy(out, "FORM")
	binary.BigEndian.PutUint32(out[4:], uint32(body.Len()))
	return append(out, body.Bytes()...)
}

type failingReader struct {
	*bytes.Reader
	failAt int64
	err    error
}

func (r *failingReader) Read(p []byte) (int, error) {
	pos, _ := r.Seek(0, io.SeekCurrent)
	if pos >= r.failAt {
		return 0, r.err
	}
	if max := r.failAt - pos; int64(len(p)) > max {
		p = p[:max]
	}
	return r.Reader.Read(p)
}

func TestReadPreservesUnderlyingErrorAfterPartialFrameData(t *testing.T) {
	data := bytesForBE([]int32{0, 1 << 30, -1 << 30}, 4)
	b := makeAIFF("AIFF", 1, 32, 44100, 3, "", data, 0)
	base := bytes.NewReader(b)
	d0, err := NewDecoder(base)
	if err != nil {
		t.Fatal(err)
	}
	d := d0.(*decoder)
	const readErr = "synthetic read failure"
	fr := &failingReader{Reader: bytes.NewReader(b), failAt: d.dataStart + 4 + 1, err: errors.New(readErr)}
	if _, err := fr.Seek(d.dataStart, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	d.r = fr
	if n, err := d.Read(make([]float32, 3)); n != 1 || err == nil || err.Error() != readErr {
		t.Fatalf("Read = %d, %v, want one frame and %q", n, err, readErr)
	}
}
