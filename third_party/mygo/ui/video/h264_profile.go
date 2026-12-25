package video

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// unsupportedWindowsH264Profile reports whether an H.264 profile_idc is
// unsupported by Windows Media Foundation's built-in H.264 decoder
// (MSH264DEC / CMSH264DecoderMFT), which only supports 8-bit 4:2:0 profiles
// (Baseline, Main, High). Feeding 10-bit or 4:2:2/4:4:4 streams (such as Sony
// XAVC High 4:2:2 10-bit, avc1.7a...) into IMFSourceReader can stall
// ReadSample indefinitely at 0% CPU.
func unsupportedWindowsH264Profile(profileIDC uint8) (string, bool) {
	switch profileIDC {
	case 44:
		return "CAVLC 4:4:4 Intra", true
	case 110:
		return "High 10", true
	case 122:
		return "High 4:2:2", true
	case 144:
		return "High 4:4:4", true
	case 244:
		return "High 4:4:4 Predictive", true
	default:
		return "", false
	}
}

func errUnsupportedWindowsH264(profile uint32) error {
	if profile == 0 || profile > 255 {
		return nil
	}
	if name, unsupported := unsupportedWindowsH264Profile(uint8(profile)); unsupported {
		return fmt.Errorf("video: H.264 %s profile is not supported by Windows Media Foundation (%w)", name, errors.ErrUnsupported)
	}
	return nil
}

// parseAVCCProfile returns AVCProfileIndication (profile_idc) from an
// ISO/IEC 14496-15 AVCDecoderConfigurationRecord (avcC box body).
func parseAVCCProfile(avcC []byte) (uint8, bool) {
	if len(avcC) < 4 || avcC[0] != 1 || avcC[1] == 0 {
		return 0, false
	}
	return avcC[1], true
}

// h264SequenceHeaderProfile extracts profile_idc from an Annex-B H.264
// sequence header (MF_MT_MPEG_SEQUENCE_HEADER) by locating the first SPS
// NAL unit (nal_unit_type == 7).
func h264SequenceHeaderProfile(data []byte) (uint8, bool) {
	for i := 0; i+4 < len(data); i++ {
		var nalStart int
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
			nalStart = i + 3
		} else if data[i] == 0 && data[i+1] == 0 && data[i+2] == 0 && data[i+3] == 1 {
			nalStart = i + 4
		} else {
			continue
		}
		if nalStart+1 >= len(data) {
			break
		}
		nal := data[nalStart]
		if nal&0x80 == 0 && nal&0x1f == 7 {
			if p := data[nalStart+1]; p != 0 {
				return p, true
			}
		}
		i = nalStart
	}
	return 0, false
}

// mp4H264Profile returns the H.264 profile_idc of the first video track in an
// MP4/MOV file by inspecting its moov/stsd avcC box without reading mdat.
// Returns (0, false) for non-MP4 files or non-H.264 video tracks.
func mp4H264Profile(path string) (uint8, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() < 16 {
		return 0, false
	}
	return mp4H264ProfileReader(f, st.Size())
}

// mp4H264ProfileBytes is mp4H264Profile for an in-memory MP4/MOV buffer.
func mp4H264ProfileBytes(data []byte) (uint8, bool) {
	if len(data) < 16 {
		return 0, false
	}
	return mp4H264ProfileReader(bytes.NewReader(data), int64(len(data)))
}

func mp4H264ProfileReader(r io.ReaderAt, fileSize int64) (uint8, bool) {
	moov, ok := mp4ReadMoovRaw(r, fileSize)
	if !ok {
		return 0, false
	}
	var profile uint8
	var found bool
	mp4WalkBoxes(moov, func(typ string, body []byte) bool {
		if typ != "trak" {
			return true
		}
		mdia := mp4FindBox(body, "mdia")
		if mdia == nil {
			return true
		}
		hdlr := mp4FindBox(mdia, "hdlr")
		if len(hdlr) < 12 || string(hdlr[8:12]) != "vide" {
			return true
		}
		minf := mp4FindBox(mdia, "minf")
		stbl := mp4FindBox(minf, "stbl")
		stsd := mp4FindBox(stbl, "stsd")
		if len(stsd) < 8 {
			return false
		}
		// stsd is a FullBox: 4 bytes version/flags + 4 bytes entry_count,
		// followed by VisualSampleEntry boxes whose 78-byte body precedes
		// child boxes such as avcC.
		mp4WalkBoxes(stsd[8:], func(entryType string, entryBody []byte) bool {
			if (entryType == "avc1" || entryType == "avc3") && len(entryBody) > 78 {
				if avcC := mp4FindBox(entryBody[78:], "avcC"); avcC != nil {
					if p, ok := parseAVCCProfile(avcC); ok {
						profile, found = p, true
						return false
					}
				}
			}
			return true
		})
		return false // stop at first video track
	})
	return profile, found
}

// mp4ReadMoovRaw locates and reads the top-level moov box body from r without
// reading mdat, including fragmented MP4s that contain mvex.
func mp4ReadMoovRaw(r io.ReaderAt, fileSize int64) ([]byte, bool) {
	if fileSize < 16 {
		return nil, false
	}
	var hdr [16]byte
	var moovOff, moovSize int64
	seenFtyp := false
	for off := int64(0); off+8 <= fileSize; {
		if _, err := r.ReadAt(hdr[:8], off); err != nil {
			return nil, false
		}
		sz := int64(binary.BigEndian.Uint32(hdr[0:4]))
		typ := string(hdr[4:8])
		hdrLen := int64(8)
		if sz == 1 {
			if off+16 > fileSize {
				return nil, false
			}
			if _, err := r.ReadAt(hdr[8:16], off+8); err != nil {
				return nil, false
			}
			sz = int64(binary.BigEndian.Uint64(hdr[8:16]))
			hdrLen = 16
		} else if sz == 0 {
			sz = fileSize - off
		}
		if sz < hdrLen || off+sz > fileSize {
			return nil, false
		}
		if typ == "ftyp" || typ == "moov" || typ == "wide" || typ == "mdat" || typ == "free" {
			seenFtyp = true
		} else if off == 0 {
			return nil, false
		}
		if typ == "moov" {
			moovOff = off + hdrLen
			moovSize = sz - hdrLen
			break
		}
		off += sz
	}
	if !seenFtyp || moovSize <= 0 || moovSize > 64<<20 {
		return nil, false
	}
	moov := make([]byte, moovSize)
	if _, err := io.ReadFull(io.NewSectionReader(r, moovOff, moovSize), moov); err != nil {
		return nil, false
	}
	return moov, true
}

func mp4WalkBoxes(data []byte, fn func(typ string, body []byte) bool) {
	for off := 0; off+8 <= len(data); {
		sz := int64(binary.BigEndian.Uint32(data[off : off+4]))
		typ := string(data[off+4 : off+8])
		hdr := int64(8)
		if sz == 1 {
			if off+16 > len(data) {
				return
			}
			sz = int64(binary.BigEndian.Uint64(data[off+8 : off+16]))
			hdr = 16
		} else if sz == 0 {
			sz = int64(len(data) - off)
		}
		if sz < hdr || int64(off)+sz > int64(len(data)) {
			return
		}
		if !fn(typ, data[off+int(hdr):off+int(sz)]) {
			return
		}
		off += int(sz)
	}
}

func mp4FindBox(data []byte, want string) []byte {
	var found []byte
	mp4WalkBoxes(data, func(typ string, body []byte) bool {
		if typ == want {
			found = body
			return false
		}
		return true
	})
	return found
}
