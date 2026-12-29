// Package ogg tells Ogg audio formats apart by their first packet.
package ogg

import (
	"errors"
	"io"

	"github.com/egoist/mygo/audio"
)

// Register registers an Ogg format whose first packet starts with magic.
func Register(name, magic string, open func(io.ReadSeeker) (audio.Decoder, error)) {
	audio.RegisterFormat(name, "OggS", func(r io.ReadSeeker) (audio.Decoder, error) {
		start, err := r.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, err
		}
		var h [28]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return nil, err
		}
		// NewDecoder matches past an ID3 tag but hands us the tag too.
		if string(h[:3]) == "ID3" {
			size := int64(h[6]&0x7f)<<21 | int64(h[7]&0x7f)<<14 | int64(h[8]&0x7f)<<7 | int64(h[9]&0x7f)
			start += 10 + size
			if _, err := r.Seek(start, io.SeekStart); err != nil {
				return nil, err
			}
			if _, err := io.ReadFull(r, h[:]); err != nil {
				return nil, err
			}
		}
		// The 27-byte header ends with the number of lacing bytes.
		// We read the first too: don't match across a packet boundary.
		n := int(h[26])
		if n == 0 || h[5]&1 != 0 || int(h[27]) < len(magic) {
			return nil, audio.ErrFormat
		}
		b := make([]byte, n-1+len(magic))
		if _, err := io.ReadFull(r, b); err != nil {
			return nil, err
		}
		if string(b[n-1:]) != magic {
			return nil, audio.ErrFormat
		}
		if _, err := r.Seek(start, io.SeekStart); err != nil {
			return nil, err
		}
		if start != 0 {
			r = stream{r, start}
		}
		return open(r)
	})
}

var errNegativeSeek = errors.New("ogg: negative position")

// A decoder such as oggvorbis seeks to byte zero to read the headers.
type stream struct {
	io.ReadSeeker
	start int64
}

func (s stream) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		if off < 0 {
			return 0, errNegativeSeek
		}
		pos, err := s.ReadSeeker.Seek(s.start+off, io.SeekStart)
		if err != nil {
			return 0, err
		}
		return pos - s.start, nil
	case io.SeekCurrent:
		cur, err := s.ReadSeeker.Seek(0, io.SeekCurrent)
		if err != nil {
			return 0, err
		}
		if off == 0 {
			return cur - s.start, nil
		}
		if off < s.start-cur {
			return 0, errNegativeSeek
		}
		pos, err := s.ReadSeeker.Seek(off, io.SeekCurrent)
		if err != nil {
			return 0, err
		}
		return pos - s.start, nil
	case io.SeekEnd:
		cur, err := s.ReadSeeker.Seek(0, io.SeekCurrent)
		if err != nil {
			return 0, err
		}
		pos, err := s.ReadSeeker.Seek(off, io.SeekEnd)
		if err != nil {
			return 0, err
		}
		if pos < s.start {
			_, _ = s.ReadSeeker.Seek(cur, io.SeekStart)
			return 0, errNegativeSeek
		}
		return pos - s.start, nil
	default:
		pos, err := s.ReadSeeker.Seek(off, whence)
		if err != nil {
			return 0, err
		}
		return pos - s.start, nil
	}
}
