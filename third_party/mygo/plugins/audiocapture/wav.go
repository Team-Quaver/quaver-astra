package audiocapture

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"time"
)

// WAVEncoding selects the sample encoding written by [WAVWriter] and [RecordToWAV].
type WAVEncoding int

const (
	// WAVPCM16 writes 16-bit signed integer PCM (the universal default).
	WAVPCM16 WAVEncoding = iota
	// WAVPCM24 writes 24-bit signed integer PCM (studio quality).
	WAVPCM24
	// WAVFloat32 writes 32-bit IEEE float PCM (lossless float32 capture,
	// including the standard RIFF fact chunk required for non-PCM encodings).
	WAVFloat32
)

const (
	wavPCMHeaderLen   = 44 // RIFF(12) + fmt(24) + data(8)
	wavFloatHeaderLen = 58 // RIFF(12) + fmt(26 with cbSize=0) + fact(12) + data(8)
)

// WAVWriter streams float32 audio samples into a standard RIFF/WAVE file with
// constant memory usage and zero allocations per WriteFloat32 call. Call Close
// when done to seek back and write the final RIFF, fact (for float32), and
// data chunk sizes (plus even-byte padding for odd-length PCM24 data).
type WAVWriter struct {
	mu          sync.Mutex
	w           io.WriteSeeker
	startOffset int64
	headerLen   int
	format      Format
	encoding    WAVEncoding
	bytesPerSmp int
	dataBytes   uint64
	padByte     uint64
	frames      int64
	scratch     []byte
	stickyErr   error
	closed      bool
}

// NewWAVWriter initializes a streaming WAV writer on w (such as an *os.File).
func NewWAVWriter(w io.WriteSeeker, format Format, encoding WAVEncoding) (*WAVWriter, error) {
	f, err := format.normalize()
	if err != nil {
		return nil, err
	}
	var bps, hdrLen int
	switch encoding {
	case WAVPCM16:
		bps = 2
		hdrLen = wavPCMHeaderLen
	case WAVPCM24:
		bps = 3
		hdrLen = wavPCMHeaderLen
	case WAVFloat32:
		bps = 4
		hdrLen = wavFloatHeaderLen
	default:
		return nil, fmt.Errorf("audiocapture: unknown WAV encoding %d", encoding)
	}
	start, err := w.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, err
	}
	ww := &WAVWriter{
		w:           w,
		startOffset: start,
		headerLen:   hdrLen,
		format:      f,
		encoding:    encoding,
		bytesPerSmp: bps,
		scratch:     make([]byte, 4096*bps),
	}
	var hdr [wavFloatHeaderLen]byte
	ww.buildHeader(hdr[:hdrLen], 0, 0, 0)
	if err := writeFull(w, hdr[:hdrLen]); err != nil {
		return nil, err
	}
	return ww, nil
}

// WriteFloat32 encodes and appends interleaved float32 samples to the WAV stream.
// Safe from any goroutine. Zero allocations once warmed up.
func (ww *WAVWriter) WriteFloat32(samples []float32) error {
	ww.mu.Lock()
	defer ww.mu.Unlock()
	if ww.closed {
		return ErrClosed
	}
	if ww.stickyErr != nil {
		return ww.stickyErr
	}
	ch := ww.format.Channels
	frames := len(samples) / ch
	if frames == 0 {
		return nil
	}
	samples = samples[:frames*ch]
	addBytes := uint64(len(samples)) * uint64(ww.bytesPerSmp)
	// Reserve 1 byte in case odd-length data requires RIFF even padding on Close.
	maxData := uint64(math.MaxUint32) - uint64(ww.headerLen-8) - 1
	if ww.dataBytes+addBytes > maxData {
		return errors.New("audiocapture: WAV file exceeds 4 GB RIFF limit")
	}

	const chunkSamples = 4096
	for off := 0; off < len(samples); off += chunkSamples {
		end := min(off+chunkSamples, len(samples))
		sub := samples[off:end]
		need := len(sub) * ww.bytesPerSmp
		if cap(ww.scratch) < need {
			ww.scratch = make([]byte, need)
		}
		buf := ww.scratch[:need]
		switch ww.encoding {
		case WAVPCM16:
			Float32ToPCM16(buf, sub)
		case WAVPCM24:
			Float32ToPCM24(buf, sub)
		case WAVFloat32:
			for i, v := range sub {
				if v != v {
					v = 0
				}
				binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
			}
		}
		if err := writeFull(ww.w, buf); err != nil {
			ww.stickyErr = err
			return err
		}
		ww.dataBytes += uint64(len(buf))
		ww.frames += int64(len(sub) / ch)
	}
	return nil
}

// Close appends any required RIFF even-alignment pad byte and seeks back to the
// beginning of the WAV header to write the final chunk lengths. Close does not
// close the underlying io.WriteSeeker.
func (ww *WAVWriter) Close() error {
	ww.mu.Lock()
	defer ww.mu.Unlock()
	if ww.closed {
		return ww.stickyErr
	}
	ww.closed = true
	if ww.stickyErr != nil {
		return ww.stickyErr
	}
	// RIFF chunks must be word-aligned (even byte length); odd-length mono
	// 24-bit PCM data requires a trailing 0 pad byte included in RIFF size
	// but excluded from the data chunk's ckSize.
	var pad uint32
	if ww.dataBytes&1 != 0 {
		var zero [1]byte
		if err := writeFull(ww.w, zero[:]); err != nil {
			ww.stickyErr = err
			return err
		}
		pad = 1
		ww.padByte = 1
	}
	if _, err := ww.w.Seek(ww.startOffset, io.SeekStart); err != nil {
		ww.stickyErr = err
		return err
	}
	var hdr [wavFloatHeaderLen]byte
	ww.buildHeader(hdr[:ww.headerLen], uint32(ww.dataBytes), pad, uint32(min(ww.frames, math.MaxUint32)))
	if err := writeFull(ww.w, hdr[:ww.headerLen]); err != nil {
		ww.stickyErr = err
		return err
	}
	_, err := ww.w.Seek(ww.startOffset+int64(ww.headerLen)+int64(ww.dataBytes)+int64(pad), io.SeekStart)
	if err != nil {
		ww.stickyErr = err
	}
	return err
}

// FramesWritten returns the total number of audio frames written so far.
func (ww *WAVWriter) FramesWritten() int64 {
	ww.mu.Lock()
	defer ww.mu.Unlock()
	return ww.frames
}

// BytesWritten returns the total WAV size in bytes (header + PCM payload + any pad byte).
func (ww *WAVWriter) BytesWritten() int64 {
	ww.mu.Lock()
	defer ww.mu.Unlock()
	return int64(ww.headerLen) + int64(ww.dataBytes) + int64(ww.padByte)
}

// Duration returns the duration of audio written so far.
func (ww *WAVWriter) Duration() time.Duration {
	ww.mu.Lock()
	defer ww.mu.Unlock()
	return ww.format.DurationForFrames(ww.frames)
}

func (ww *WAVWriter) buildHeader(h []byte, dataSize, pad, frames uint32) {
	le := binary.LittleEndian
	blockAlign := uint16(ww.format.Channels * ww.bytesPerSmp)
	byteRate := uint32(ww.format.SampleRate) * uint32(blockAlign)
	bits := uint16(ww.bytesPerSmp * 8)

	copy(h[0:4], "RIFF")
	le.PutUint32(h[4:8], uint32(ww.headerLen-8)+dataSize+pad)
	copy(h[8:12], "WAVE")
	copy(h[12:16], "fmt ")

	if ww.encoding == WAVFloat32 {
		le.PutUint32(h[16:20], 18) // fmt chunk size with cbSize=0
		le.PutUint16(h[20:22], 3)  // IEEE float
		le.PutUint16(h[22:24], uint16(ww.format.Channels))
		le.PutUint32(h[24:28], uint32(ww.format.SampleRate))
		le.PutUint32(h[28:32], byteRate)
		le.PutUint16(h[32:34], blockAlign)
		le.PutUint16(h[34:36], bits)
		le.PutUint16(h[36:38], 0) // cbSize
		copy(h[38:42], "fact")
		le.PutUint32(h[42:46], 4)      // fact chunk size
		le.PutUint32(h[46:50], frames) // dwSampleLength (per-channel frames)
		copy(h[50:54], "data")
		le.PutUint32(h[54:58], dataSize)
		return
	}

	le.PutUint32(h[16:20], 16)
	le.PutUint16(h[20:22], 1) // PCM
	le.PutUint16(h[22:24], uint16(ww.format.Channels))
	le.PutUint32(h[24:28], uint32(ww.format.SampleRate))
	le.PutUint32(h[28:32], byteRate)
	le.PutUint16(h[32:34], blockAlign)
	le.PutUint16(h[34:36], bits)
	copy(h[36:40], "data")
	le.PutUint32(h[40:44], dataSize)
}

func writeFull(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, err := w.Write(b)
		b = b[n:]
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}
