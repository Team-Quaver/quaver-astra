// Package mp3 decodes MP3 files for package audio, with
// github.com/tphakala/go-mp3. Import it for its side effect:
//
//	import _ "github.com/egoist/mygo/audio/mp3"
package mp3

import (
	"encoding/binary"
	"errors"
	"io"
	"math"

	"github.com/egoist/mygo/audio"
	gomp3 "github.com/tphakala/go-mp3/pcm"
)

func init() {
	open := func(r io.ReadSeeker) (audio.Decoder, error) { return NewDecoder(r) }
	// An ID3 tag, or the sync word of a frame of MPEG-1 or 2 layer III.
	audio.RegisterFormat("mp3", "ID3", open)
	for _, b := range []string{"\xff\xfb", "\xff\xfa", "\xff\xf3", "\xff\xf2", "\xff\xe3", "\xff\xe2"} {
		audio.RegisterFormat("mp3", b, open)
	}
}

// NewDecoder returns a decoder of the MP3 file r.
func NewDecoder(r io.ReadSeeker) (_ audio.Decoder, err error) {
	defer bad(&err)
	d, err := gomp3.NewDecoder(r, gomp3.WithF32())
	if err != nil {
		return nil, err
	}
	return &decoder{d: d, channels: d.Info().Channels}, nil
}

// go-mp3's float32 output uses 4 bytes per sample.
const sampleBytes = 4

type decoder struct {
	d        *gomp3.Decoder
	channels int
	buf      []byte
}

func (d *decoder) SampleRate() int { return d.d.Info().SampleRate }
func (d *decoder) Channels() int   { return d.channels }

func (d *decoder) Len() int64 {
	if n := d.d.Info().TotalSamples; n > 0 && n <= uint64(math.MaxInt64) {
		return int64(n)
	}
	return -1
}

func (d *decoder) Read(dst []float32) (int, error) {
	frameBytes := d.channels * sampleBytes
	n := (len(dst) / d.channels) * frameBytes
	if n == 0 {
		return 0, nil
	}
	if cap(d.buf) < n {
		d.buf = make([]byte, n)
	}
	b := d.buf[:n]
	got, err := d.read(b)
	got -= got % frameBytes
	for i := 0; i < got/sampleBytes; i++ {
		dst[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[sampleBytes*i:]))
	}
	if got > 0 {
		// A read can decode frames and then fail on a corrupt frame or on
		// the input. Keep the samples decoded so far, and report the
		// failure with them. An ordinary end of the file stays deferred,
		// so that the next read reports it.
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return got / sampleBytes, err
		}
		return got / sampleBytes, nil
	}
	if err == io.ErrUnexpectedEOF {
		err = io.EOF
	}
	return 0, err
}

func (d *decoder) SetPosition(frame int64) (err error) {
	defer bad(&err)
	_, err = d.d.SeekToSample(frame)
	return err
}

// read fills b, as io.ReadFull does.
func (d *decoder) read(b []byte) (n int, err error) {
	defer bad(&err)
	return io.ReadFull(d.d, b)
}

// errBadFrame is what a damaged file reads as: go-mp3 may panic on bytes
// that only look like a frame.
var errBadFrame = errors.New("mp3: bad frame")

// bad turns a panic of go-mp3 into errBadFrame, in err.
func bad(err *error) {
	if recover() != nil {
		*err = errBadFrame
	}
}
