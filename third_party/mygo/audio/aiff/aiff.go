// Package aiff decodes uncompressed AIFF and AIFF-C files for package audio.
// Import it for its side effect:
//
//	import _ "github.com/egoist/mygo/audio/aiff"
package aiff

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/egoist/mygo/audio"
)

func init() {
	open := func(r io.ReadSeeker) (audio.Decoder, error) { return NewDecoder(r) }
	// FORM is also used by other IFF formats. Match the form type as well.
	audio.RegisterFormat("aiff", "FORM????AIFF", open)
	audio.RegisterFormat("aiff", "FORM????AIFC", open)
}

var errInvalid = errors.New("audio/aiff: invalid AIFF file")

type encodingKind uint8

const (
	encodingPCM encodingKind = iota
	encodingFloat32
	encodingFloat64
)

// decoder reads the sound data in an AIFF or AIFF-C SSND chunk.
type decoder struct {
	r         io.ReadSeeker
	dataStart int64
	dataBytes int64
	rate      int
	channels  int
	bits      int
	bytes     int
	kind      encodingKind
	little    bool
	unsigned  bool // 8-bit offset binary, AIFF-C's "raw "
	length    int64
	pos       int64
	buf       []byte
}

// NewDecoder returns a decoder of the AIFF or AIFF-C file r holds.
func NewDecoder(r io.ReadSeeker) (audio.Decoder, error) {
	start, err := r.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, err
	}
	var header [12]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, errInvalid
	}
	if string(header[:4]) != "FORM" || string(header[8:]) != "AIFF" && string(header[8:]) != "AIFC" {
		return nil, errInvalid
	}
	formSize := int64(binary.BigEndian.Uint32(header[4:]))
	if formSize < 4 {
		return nil, errInvalid
	}
	formEnd, ok := addInt64(start+8, formSize)
	if !ok || formEnd < start+12 {
		return nil, errInvalid
	}
	isAIFC := string(header[8:]) == "AIFC"

	d := &decoder{r: r}
	var (
		haveCOMM bool
		haveSSND bool
		frames   uint32
		ssndData int64
		ssndSize int64
	)
	for off := start + 12; off < formEnd; {
		if formEnd-off < 8 {
			return nil, errInvalid
		}
		if _, err := r.Seek(off, io.SeekStart); err != nil {
			return nil, err
		}
		var chunk [8]byte
		if _, err := io.ReadFull(r, chunk[:]); err != nil {
			return nil, errInvalid
		}
		size := int64(binary.BigEndian.Uint32(chunk[4:]))
		payload := off + 8
		end, ok := addInt64(payload, size)
		if !ok || end > formEnd {
			return nil, errInvalid
		}
		next, ok := addInt64(end, size&1)
		if !ok || next > formEnd {
			return nil, errInvalid
		}
		switch string(chunk[:4]) {
		case "COMM":
			if haveCOMM {
				break
			}
			if size < 18 || isAIFC && size < 22 {
				return nil, errInvalid
			}
			if _, err := r.Seek(payload, io.SeekStart); err != nil {
				return nil, err
			}
			var comm [22]byte
			need := 18
			if isAIFC {
				need = 22
			}
			if _, err := io.ReadFull(r, comm[:need]); err != nil {
				return nil, errInvalid
			}
			d.kind = encodingPCM
			d.little, d.unsigned = false, false
			if isAIFC {
				// Apple's own writers name big-endian PCM "twos", "in24"
				// and "in32" rather than "NONE", and unsigned 8-bit "raw ".
				codec := string(comm[18:22])
				switch codec {
				case "NONE", "twos", "in24", "in32":
				case "sowt":
					d.little = true
				case "raw ":
					d.unsigned = true
				case "fl32", "FL32":
					d.kind = encodingFloat32
				case "fl64", "FL64":
					d.kind = encodingFloat64
				default:
					return nil, fmt.Errorf("audio/aiff: compressed AIFC codec %q is unsupported", codec)
				}
			}
			nch := int(int16(binary.BigEndian.Uint16(comm[0:2])))
			if nch <= 0 {
				return nil, errors.New("audio/aiff: COMM has no channels")
			}
			bits := int(int16(binary.BigEndian.Uint16(comm[6:8])))
			if bits <= 0 {
				return nil, errors.New("audio/aiff: COMM has an invalid sample size")
			}
			rate, err := extendedRate(comm[8:18])
			if err != nil {
				return nil, err
			}
			d.channels, d.bits, d.rate = nch, bits, rate
			frames = binary.BigEndian.Uint32(comm[2:6])
			switch d.kind {
			case encodingPCM:
				if bits != 8 && bits != 16 && bits != 24 && bits != 32 {
					return nil, fmt.Errorf("audio/aiff: unsupported PCM sample size %d", bits)
				}
				if d.unsigned && bits != 8 {
					return nil, fmt.Errorf("audio/aiff: raw sample size is %d", bits)
				}
				d.bytes = bits / 8
			case encodingFloat32:
				if bits != 32 {
					return nil, fmt.Errorf("audio/aiff: FL32 sample size is %d", bits)
				}
				d.bytes = 4
			case encodingFloat64:
				if bits != 64 {
					return nil, fmt.Errorf("audio/aiff: FL64 sample size is %d", bits)
				}
				d.bytes = 8
			}
			haveCOMM = true
		case "SSND":
			if haveSSND {
				break
			}
			if size < 8 {
				return nil, errInvalid
			}
			if _, err := r.Seek(payload, io.SeekStart); err != nil {
				return nil, err
			}
			var ssnd [8]byte
			if _, err := io.ReadFull(r, ssnd[:]); err != nil {
				return nil, errInvalid
			}
			offset := int64(binary.BigEndian.Uint32(ssnd[:4]))
			available := size - 8
			if offset > available {
				return nil, errInvalid
			}
			ssndData, ok = addInt64(payload+8, offset)
			if !ok {
				return nil, errInvalid
			}
			ssndSize = available - offset
			haveSSND = true
		}
		off = next
	}
	if !haveCOMM || !haveSSND {
		return nil, errors.New("audio/aiff: missing COMM or SSND chunk")
	}
	if d.channels <= 0 || d.bytes <= 0 {
		return nil, errInvalid
	}
	frameBytes := int64(d.channels * d.bytes)
	if frameBytes <= 0 || int64(d.channels) > math.MaxInt64/int64(d.bytes) {
		return nil, errInvalid
	}
	expected := uint64(frames) * uint64(frameBytes)
	if expected > uint64(math.MaxInt64) || int64(expected) > ssndSize {
		return nil, errors.New("audio/aiff: SSND is truncated")
	}
	// Check the physical end when seeking to it is supported. This catches a
	// file whose SSND chunk claims more bytes than the file contains.
	end, endErr := r.Seek(0, io.SeekEnd)
	if endErr == nil {
		if ssndData < 0 || end < ssndData || expected > uint64(end-ssndData) {
			return nil, errors.New("audio/aiff: SSND is truncated")
		}
		if _, err := r.Seek(ssndData, io.SeekStart); err != nil {
			return nil, err
		}
	} else if _, err := r.Seek(ssndData, io.SeekStart); err != nil {
		return nil, err
	}
	d.dataStart, d.dataBytes, d.length = ssndData, int64(expected), int64(frames)
	return d, nil
}

func addInt64(a, b int64) (int64, bool) {
	if b < 0 || a > math.MaxInt64-b {
		return 0, false
	}
	return a + b, true
}

// extendedRate converts an IEEE 754 80-bit extended value. AIFF sample rates
// must be positive normal finite values. Subnormals, zeros, infinities and NaNs
// are rejected because they cannot describe a usable frame rate.
func extendedRate(b []byte) (int, error) {
	if len(b) != 10 {
		return 0, errInvalid
	}
	bits := binary.BigEndian.Uint16(b)
	exp := bits & 0x7fff
	mant := binary.BigEndian.Uint64(b[2:])
	if bits&0x8000 != 0 || exp == 0 || exp == 0x7fff || mant&(uint64(1)<<63) == 0 {
		return 0, errors.New("audio/aiff: invalid sample rate")
	}
	v := math.Ldexp(float64(mant), int(exp)-16383-63)
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0, errors.New("audio/aiff: invalid sample rate")
	}
	maxInt := int(^uint(0) >> 1)
	if v >= float64(maxInt) {
		return 0, errors.New("audio/aiff: sample rate is too large")
	}
	rate := int(math.Round(v))
	if rate <= 0 {
		return 0, errors.New("audio/aiff: invalid sample rate")
	}
	return rate, nil
}

func (d *decoder) SampleRate() int { return d.rate }
func (d *decoder) Channels() int   { return d.channels }
func (d *decoder) Len() int64      { return d.length }

func (d *decoder) Read(dst []float32) (int, error) {
	frames := len(dst) / d.channels
	if frames <= 0 || d.pos >= d.length {
		return 0, io.EOF
	}
	if remaining := d.length - d.pos; int64(frames) > remaining {
		frames = int(remaining)
	}
	need := frames * d.channels * d.bytes
	if cap(d.buf) < need {
		d.buf = make([]byte, need)
	}
	b := d.buf[:need]
	got, err := io.ReadFull(d.r, b)
	gotFrames := got / (d.channels * d.bytes)
	for i := 0; i < gotFrames*d.channels; i++ {
		dst[i] = d.sample(b[i*d.bytes:])
	}
	if gotFrames > 0 {
		d.pos += int64(gotFrames)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return gotFrames * d.channels, err
		}
		return gotFrames * d.channels, nil
	}
	if err == io.ErrUnexpectedEOF {
		err = io.EOF
	}
	return 0, err
}

func (d *decoder) sample(b []byte) float32 {
	switch d.kind {
	case encodingFloat32:
		return math.Float32frombits(binary.BigEndian.Uint32(b))
	case encodingFloat64:
		return float32(math.Float64frombits(binary.BigEndian.Uint64(b)))
	}
	switch d.bits {
	case 8:
		if d.unsigned {
			return (float32(b[0]) - 128) / (1 << 7)
		}
		return float32(int8(b[0])) / (1 << 7)
	case 16:
		var u uint16
		if d.little {
			u = binary.LittleEndian.Uint16(b)
		} else {
			u = binary.BigEndian.Uint16(b)
		}
		return float32(int16(u)) / (1 << 15)
	case 24:
		var u uint32
		if d.little {
			u = uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16
		} else {
			u = uint32(b[2]) | uint32(b[1])<<8 | uint32(b[0])<<16
		}
		return float32(int32(u<<8)) / (1 << 31)
	default:
		var u uint32
		if d.little {
			u = binary.LittleEndian.Uint32(b)
		} else {
			u = binary.BigEndian.Uint32(b)
		}
		return float32(int32(u)) / (1 << 31)
	}
}

func (d *decoder) SetPosition(frame int64) error {
	if frame < 0 || frame > d.length {
		return errors.New("audio: seek out of range")
	}
	off := d.dataStart + frame*int64(d.channels*d.bytes)
	if _, err := d.r.Seek(off, io.SeekStart); err != nil {
		return err
	}
	d.pos = frame
	return nil
}
