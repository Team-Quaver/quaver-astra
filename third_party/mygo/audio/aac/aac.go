// Package aac decodes AAC-LC for package audio, using AudioToolbox on macOS,
// Media Foundation on Windows, GStreamer on Linux, and github.com/tphakala/go-aac
// elsewhere. It decodes MP4 (.m4a, and fragmented .m4s as DASH streams it),
// through package audio/mp4, and ADTS (.aac). Import it for its side effect:
//
//	import _ "github.com/egoist/mygo/audio/aac"
//
// HE-AAC (AAC+, with SBR) and HE-AAC v2 it does not decode: their files
// fail to open, and mp4.Track's Decodable says so of them.
//
// The desktop native backends use only the operating system's decoder and
// have no LGPL dependency. iOS, Android, and other targets use go-aac, which is
// under the LGPL 2.1 or later.
package aac

import (
	"errors"
	"io"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/audio/mp4"
)

func init() {
	mp4.RegisterCodec("mp4a", func(config []byte) (mp4.Codec, error) { return NewCodec(config) })
	open := func(r io.ReadSeeker) (audio.Decoder, error) { return NewADTSDecoder(r) }
	// The sync word of an ADTS header, of MPEG-4 or MPEG-2, with a CRC or
	// without; MP3's differ in their layer.
	for _, b := range []string{"\xff\xf1", "\xff\xf0", "\xff\xf9", "\xff\xf8"} {
		audio.RegisterFormat("aac", b, open)
	}
}

// FrameLength is how many frames each AAC packet decodes to.
const FrameLength = 1024

// adtsHeader reads an ADTS frame's header: its length in bytes, and its
// sample rate.
func adtsHeader(h []byte) (length, rate int, asc [2]byte, ok bool) {
	if len(h) < 7 || h[0] != 0xff || h[1]&0xf6 != 0xf0 {
		return 0, 0, asc, false
	}
	i := int(h[2] >> 2 & 15)
	length = int(h[3]&3)<<11 | int(h[4])<<3 | int(h[5]>>5)
	header := 7
	if h[1]&1 == 0 {
		header = 9
	}
	if i >= len(adtsRates) || length < header || int(h[2]>>6&3) == 3 {
		return 0, 0, asc, false
	}
	profile := h[2] >> 6
	channels := (h[2]&1)<<2 | h[3]>>6
	if channels == 0 {
		return 0, 0, asc, false
	}
	asc = [2]byte{(profile+1)<<3 | byte(i>>1), byte(i&1)<<7 | channels<<3}
	return length, adtsRates[i], asc, true
}

// adts decodes AAC in ADTS frames, each with a header saying how long it
// is, which it finds all of as it opens, for the length and to seek.
type adts struct {
	r       io.ReadSeeker
	c       mp4.Codec
	rate    int
	offs    []int64
	sizes   []int
	next    int   // the packet decoded next
	skip    int64 // frames to drop before the frame Read returns next
	buf     []byte
	out     []float32
	pend    []float32
	drained bool
}

// NewADTSDecoder returns a decoder of the AAC in ADTS frames r holds, as
// an .aac file, after an ID3 tag if one is first. It decodes to stereo.
func NewADTSDecoder(r io.ReadSeeker) (audio.Decoder, error) {
	start, err := skipID3(r)
	if err != nil {
		return nil, err
	}
	d := &adts{r: r}
	var h [7]byte
	var asc [2]byte
	for off := start; ; {
		if _, err := r.Seek(off, io.SeekStart); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(r, h[:]); err != nil {
			break
		}
		length, rate, frameASC, ok := adtsHeader(h[:])
		if !ok {
			break
		}
		if d.rate == 0 {
			d.rate = rate
			asc = frameASC
		} else if frameASC != asc {
			return nil, errors.New("aac: ADTS parameters changed")
		}
		d.offs = append(d.offs, off)
		d.sizes = append(d.sizes, length)
		off += int64(length)
	}
	if len(d.offs) == 0 {
		return nil, errors.New("aac: not an ADTS stream")
	}
	d.c, err = NewCodec(asc[:])
	if err != nil {
		return nil, err
	}
	return d, d.SetPosition(0)
}

// skipID3 returns where r's audio starts: after an ID3 tag, if r starts
// with one.
func skipID3(r io.ReadSeeker) (int64, error) {
	var b [10]byte
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	if _, err := io.ReadFull(r, b[:]); err != nil || string(b[:3]) != "ID3" {
		return 0, nil
	}
	size := int64(b[6]&0x7f)<<21 | int64(b[7]&0x7f)<<14 | int64(b[8]&0x7f)<<7 | int64(b[9]&0x7f)
	return 10 + size, nil
}

func (d *adts) SampleRate() int { return d.rate }
func (d *adts) Channels() int   { return 2 }
func (d *adts) Len() int64      { return int64(len(d.offs)) * FrameLength }

func (d *adts) Read(dst []float32) (int, error) {
	for len(d.pend) == 0 {
		if d.next >= len(d.offs) {
			if !d.drained {
				d.drained = true
				if dr, ok := d.c.(interface {
					Drain([]float32) ([]float32, error)
				}); ok {
					out, err := dr.Drain(d.out[:0])
					d.out = out
					if err != nil {
						return 0, err
					}
					drop := min(d.skip, int64(len(out)/2))
					d.skip -= drop
					d.pend = out[drop*2:]
					if len(d.pend) > 0 {
						continue
					}
				}
			}
			return 0, io.EOF
		}
		size := d.sizes[d.next]
		if cap(d.buf) < size {
			d.buf = make([]byte, size)
		}
		d.buf = d.buf[:size]
		if _, err := d.r.Seek(d.offs[d.next], io.SeekStart); err != nil {
			return 0, err
		}
		if _, err := io.ReadFull(d.r, d.buf); err != nil {
			if err == io.ErrUnexpectedEOF {
				err = io.EOF
			}
			return 0, err
		}
		d.next++
		header := 7
		if d.buf[1]&1 == 0 {
			header = 9
		}
		out, err := d.c.Decode(d.out[:0], d.buf[header:])
		d.out = out
		if err != nil {
			continue // a packet gone bad: on to the next
		}
		drop := min(d.skip, int64(len(out)/2))
		d.skip -= drop
		d.pend = out[drop*2:]
	}
	n := copy(dst[:len(dst)/2*2], d.pend)
	d.pend = d.pend[n:]
	return n, nil
}

// SetPosition goes to the packet holding frame, from the one before, whose
// sound overlaps it, and drops what comes before frame.
func (d *adts) SetPosition(frame int64) error {
	frame = min(max(frame, 0), d.Len())
	i := int(frame / FrameLength)
	start := max(0, i-1)
	d.c.Reset()
	d.next = start
	d.skip = frame - int64(start)*FrameLength
	d.pend = nil
	d.drained = false
	return nil
}
