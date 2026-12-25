package audio

import (
	"encoding/binary"
	"errors"
	"io"
)

// ReadWAVLoop returns the first forward, infinite, whole-frame sampler
// loop in the RIFF/WAVE file at offset 0 of r. The range is [start, end)
// in source frames, as SetLoopFrames takes. A file with no matching loop
// returns 0, 0, nil. It reads metadata, including chunks after the audio
// data, without reading samples or moving r's position.
func ReadWAVLoop(r io.ReaderAt) (start, end int64, err error) {
	var header [12]byte
	if _, err := r.ReadAt(header[:], 0); err != nil {
		return 0, 0, errWAV
	}
	switch {
	case string(header[8:]) != "WAVE":
		return 0, 0, errWAV
	case string(header[:4]) == "RF64" || string(header[:4]) == "BW64":
		return 0, 0, nil // sizes in a ds64 chunk: no loop read from these
	case string(header[:4]) != "RIFF":
		return 0, 0, errWAV
	}
	size := binary.LittleEndian.Uint32(header[4:])
	if size == 0 || size == 0xffffffff {
		return 0, 0, nil // the end of a streaming RIFF is unknown
	}
	if size < 4 {
		return 0, 0, errWAV
	}
	limit := 8 + int64(size)
	file := io.NewSectionReader(r, 0, limit)
	d, err := newWAV(file)
	if err != nil {
		return 0, 0, err
	}
	if d.length <= 0 {
		return 0, 0, nil
	}

	// The metadata is optional: a file cut short, or whose last chunk
	// misses its padding, plays, so it has no loop rather than an error.
	var chunk [8]byte
	for off := int64(len(header)); off+int64(len(chunk)) <= limit; {
		if _, err := file.ReadAt(chunk[:], off); err != nil {
			return 0, 0, endOfMetadata(err)
		}
		n := int64(binary.LittleEndian.Uint32(chunk[4:]))
		data := off + int64(len(chunk))
		if string(chunk[:4]) == "smpl" {
			start, end, err := readSamplerLoop(io.NewSectionReader(file, data, n), d.length)
			if end != 0 || err != nil {
				return start, end, endOfMetadata(err)
			}
		}
		off = data + n + (n & 1) // RIFF chunks are padded to even byte counts
	}
	return 0, 0, nil
}

// endOfMetadata is nil for a file that ends before its RIFF size says.
func endOfMetadata(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	return err
}

func readSamplerLoop(chunk *io.SectionReader, frames int64) (start, end int64, err error) {
	var header [36]byte
	if _, err := io.ReadFull(chunk, header[:]); err != nil {
		return 0, 0, err
	}
	var loop [24]byte
	count := int64(binary.LittleEndian.Uint32(header[28:]))
	if count > (chunk.Size()-int64(len(header)))/int64(len(loop)) {
		return 0, 0, errWAV
	}
	for range count {
		if _, err := io.ReadFull(chunk, loop[:]); err != nil {
			return 0, 0, err
		}
		if binary.LittleEndian.Uint32(loop[4:]) != 0 || // loop type
			binary.LittleEndian.Uint32(loop[16:]) != 0 || // fraction
			binary.LittleEndian.Uint32(loop[20:]) != 0 { // play count
			continue
		}
		start := int64(binary.LittleEndian.Uint32(loop[8:]))
		end := 1 + int64(binary.LittleEndian.Uint32(loop[12:])) // WAV includes its end frame
		if start < end && end <= frames {
			return start, end, nil
		}
	}
	return 0, 0, nil
}
