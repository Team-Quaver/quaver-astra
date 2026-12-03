package audio

import (
	"errors"
	"io"
	"testing"
)

// failAfter is a reader over data whose read at from fails with err after
// giving out n bytes; the reads after it reach the end of data.
type failAfter struct {
	data []byte
	pos  int64
	err  error
	n    int
	done bool
}

func (f *failAfter) Read(b []byte) (int, error) {
	if f.pos >= int64(len(f.data)) {
		return 0, io.EOF
	}
	left := int64(len(f.data)) - f.pos
	if f.done {
		if int64(len(b)) > left {
			b = b[:left]
		}
		n := copy(b, f.data[f.pos:])
		f.pos += int64(n)
		if f.pos >= int64(len(f.data)) {
			return n, io.EOF
		}
		return n, nil
	}
	if int64(len(b)) > int64(f.n) {
		b = b[:f.n]
	}
	if int64(len(b)) > left {
		b = b[:left]
	}
	n := copy(b, f.data[f.pos:])
	f.pos += int64(n)
	f.n -= n
	if f.n <= 0 {
		f.done = true
		return n, f.err
	}
	return n, nil
}

func (f *failAfter) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		f.pos = off
	case io.SeekCurrent:
		f.pos += off
	case io.SeekEnd:
		f.pos = int64(len(f.data)) + off
	}
	return f.pos, nil
}

// A read error after complete samples is not a clean end: ReadSound gets it
// with the samples it had, as the MP3 decoder does.
func TestWAVReadErrorAfterSamples(t *testing.T) {
	data := wav(1, 16, 1, []byte{0, 0, 0, 0, 0, 0, 0, 0})
	start := int64(len(data) - 8)
	failure := errors.New("disk gone")
	r := &failAfter{data: data, err: failure, n: 2}
	// The decoder's buffered reader asks once for the whole data chunk; the
	// failing read gives it one of the two frames.
	if _, err := r.Seek(start, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	d := &wavDecoder{r: r, br: readerOf(r), rate: 22050, channels: 1, bits: 16, start: start, length: 4}
	if _, err := ReadSound(d); !errors.Is(err, failure) {
		t.Fatalf("err = %v, want %v", err, failure)
	}
}
