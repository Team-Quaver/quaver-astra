//go:build (windows || (linux && !android)) && (amd64 || arm64 || loong64)

package video

import (
	"encoding/binary"
	"io"
	"os"
	"slices"
	"sort"
	"time"
)

func mp4ReadMoov(path string) ([]byte, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() < 16 {
		return nil, false
	}
	fileSize := st.Size()

	// Locate top-level moov without reading mdat.
	var hdr [16]byte
	var moovOff, moovSize int64
	seenFtyp := false
	for off := int64(0); off+8 <= fileSize; {
		if _, err := f.ReadAt(hdr[:8], off); err != nil {
			return nil, false
		}
		sz := int64(binary.BigEndian.Uint32(hdr[0:4]))
		typ := string(hdr[4:8])
		hdrLen := int64(8)
		if sz == 1 {
			if off+16 > fileSize {
				return nil, false
			}
			if _, err := f.ReadAt(hdr[8:16], off+8); err != nil {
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
	if _, err := io.ReadFull(io.NewSectionReader(f, moovOff, moovSize), moov); err != nil {
		return nil, false
	}
	if mp4FindBox(moov, "mvex") != nil {
		return nil, false
	}
	return moov, true
}

// mp4VideoDuration reads the first video track's duration from an MP4/MOV moov
// box, avoiding audio encoder priming padding that extends mvhd past the video
// track. Returns (0, false) for non-MP4, fragmented, or edit-list-trimmed files.
func mp4VideoDuration(path string) (time.Duration, bool) {
	moov, ok := mp4ReadMoov(path)
	if !ok {
		return 0, false
	}
	var dur time.Duration
	found := false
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
		if edts := mp4FindBox(body, "edts"); edts != nil {
			if elst := mp4FindBox(edts, "elst"); elst != nil {
				if _, simple := mp4SimpleElst(elst); !simple {
					return false
				}
			}
		}
		mdhd := mp4FindBox(mdia, "mdhd")
		if len(mdhd) < 4 {
			return false
		}
		var ts, d uint64
		switch mdhd[0] {
		case 0:
			if len(mdhd) < 20 {
				return false
			}
			ts = uint64(binary.BigEndian.Uint32(mdhd[12:16]))
			d = uint64(binary.BigEndian.Uint32(mdhd[16:20]))
		case 1:
			if len(mdhd) < 32 {
				return false
			}
			ts = uint64(binary.BigEndian.Uint32(mdhd[20:24]))
			d = binary.BigEndian.Uint64(mdhd[24:32])
		default:
			return false
		}
		if ts > 0 && d > 0 {
			dur = time.Duration(float64(d) / float64(ts) * float64(time.Second))
			found = dur > 0
		}
		return false
	})
	return dur, found
}

// mp4Keyframes parses an MP4/QuickTime file's moov atom to extract the
// presentation timestamps (relative to the first picture) of all video
// keyframes without reading mdat payload bytes. Returns (nil, false) for
// non-MP4 files, fragmented MP4s, trimmed or multi-segment edit lists, or
// tracks without an explicit stss table so callers fall back to the
// platform media framework.
func mp4Keyframes(path string) ([]time.Duration, bool) {
	moov, ok := mp4ReadMoov(path)
	if !ok {
		return nil, false
	}

	var result []time.Duration
	ok = false
	mp4WalkBoxes(moov, func(typ string, body []byte) bool {
		if typ != "trak" {
			return true
		}
		// Reject complex or trimmed edit lists so the media framework handles them.
		var elstMediaTime int64 = -1
		if edts := mp4FindBox(body, "edts"); edts != nil {
			if elst := mp4FindBox(edts, "elst"); elst != nil {
				mt, simple := mp4SimpleElst(elst)
				if !simple {
					return false
				}
				elstMediaTime = mt
			}
		}
		mdia := mp4FindBox(body, "mdia")
		if mdia == nil {
			return true
		}
		hdlr := mp4FindBox(mdia, "hdlr")
		if len(hdlr) < 12 || string(hdlr[8:12]) != "vide" {
			return true
		}
		timescale := mp4Timescale(mp4FindBox(mdia, "mdhd"))
		if timescale == 0 {
			return false
		}
		minf := mp4FindBox(mdia, "minf")
		stbl := mp4FindBox(minf, "stbl")
		if stbl == nil {
			return false
		}
		stts := mp4FindBox(stbl, "stts")
		stss := mp4FindBox(stbl, "stss")
		if stts == nil || stss == nil {
			return false
		}
		keys, parsed := mp4ParseSyncTimes(stts, mp4FindBox(stbl, "ctts"), stss, timescale, elstMediaTime)
		if parsed {
			result, ok = keys, true
		}
		return false // stop at first video track
	})
	return result, ok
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

// mp4SimpleElst reports whether elst has at most one non-empty edit entry
// and returns its media_time (-1 when elst has no entries).
func mp4SimpleElst(elst []byte) (int64, bool) {
	if len(elst) < 8 {
		return 0, false
	}
	ver := elst[0]
	count := binary.BigEndian.Uint32(elst[4:8])
	if count == 0 {
		return -1, true
	}
	if count > 1 {
		return 0, false
	}
	if ver == 0 {
		if len(elst) < 20 {
			return 0, false
		}
		mediaTime := int32(binary.BigEndian.Uint32(elst[12:16]))
		return int64(mediaTime), mediaTime >= 0
	}
	if len(elst) < 28 {
		return 0, false
	}
	mediaTime := int64(binary.BigEndian.Uint64(elst[16:24]))
	return mediaTime, mediaTime >= 0
}

func mp4Timescale(mdhd []byte) uint32 {
	if len(mdhd) < 20 {
		return 0
	}
	if mdhd[0] == 1 {
		if len(mdhd) < 24 {
			return 0
		}
		return binary.BigEndian.Uint32(mdhd[20:24])
	}
	return binary.BigEndian.Uint32(mdhd[12:16])
}

func mp4ParseSyncTimes(stts, ctts, stss []byte, timescale uint32, elstMediaTime int64) ([]time.Duration, bool) {
	if len(stts) < 8 || len(stss) < 8 {
		return nil, false
	}
	stssCount := int(binary.BigEndian.Uint32(stss[4:8]))
	if stssCount == 0 || len(stss) < 8+stssCount*4 {
		return nil, false
	}
	syncIdx := make([]uint32, stssCount)
	for i := range stssCount {
		idx := binary.BigEndian.Uint32(stss[8+i*4 : 12+i*4])
		if idx == 0 {
			return nil, false
		}
		syncIdx[i] = idx - 1 // 0-based sample index
	}
	if !sort.SliceIsSorted(syncIdx, func(i, j int) bool { return syncIdx[i] < syncIdx[j] }) {
		slices.Sort(syncIdx)
	}

	type run struct {
		count uint32
		val   int64
	}
	sttsN := int(binary.BigEndian.Uint32(stts[4:8]))
	if sttsN == 0 || len(stts) < 8+sttsN*8 {
		return nil, false
	}
	dtsRuns := make([]run, sttsN)
	for i := range sttsN {
		dtsRuns[i] = run{
			count: binary.BigEndian.Uint32(stts[8+i*8 : 12+i*8]),
			val:   int64(binary.BigEndian.Uint32(stts[12+i*8 : 16+i*8])),
		}
	}

	var cttsRuns []run
	if len(ctts) >= 8 {
		cttsVer := ctts[0]
		cttsN := int(binary.BigEndian.Uint32(ctts[4:8]))
		if len(ctts) >= 8+cttsN*8 {
			cttsRuns = make([]run, cttsN)
			for i := range cttsN {
				raw := binary.BigEndian.Uint32(ctts[12+i*8 : 16+i*8])
				var off int64
				if cttsVer == 1 {
					off = int64(int32(raw))
				} else {
					off = int64(raw)
				}
				cttsRuns[i] = run{
					count: binary.BigEndian.Uint32(ctts[8+i*8 : 12+i*8]),
					val:   off,
				}
			}
		}
	}

	// Cursor helpers to advance through stts and ctts in O(runs + keyframes).
	var dtsPos uint32
	var dtsCur int64
	dtsRunIdx := 0
	dtsAt := func(sample uint32) (int64, bool) {
		for dtsRunIdx < len(dtsRuns) {
			r := dtsRuns[dtsRunIdx]
			if sample < dtsPos+r.count {
				return dtsCur + int64(sample-dtsPos)*r.val, true
			}
			dtsCur += int64(r.count) * r.val
			dtsPos += r.count
			dtsRunIdx++
		}
		return 0, false
	}

	var cttsPos uint32
	cttsRunIdx := 0
	cttsAt := func(sample uint32) int64 {
		for cttsRunIdx < len(cttsRuns) {
			r := cttsRuns[cttsRunIdx]
			if sample < cttsPos+r.count {
				return r.val
			}
			cttsPos += r.count
			cttsRunIdx++
		}
		return 0
	}

	// First sample's PTS is the reference origin.
	firstDTS, ok := dtsAt(0)
	if !ok {
		return nil, false
	}
	firstPTS := firstDTS + cttsAt(0)
	// If an edit list trims past the first sample (not just B-frame reorder
	// alignment), let the media framework resolve the edit list instead.
	if elstMediaTime > 0 && elstMediaTime != firstPTS {
		return nil, false
	}

	keys := make([]time.Duration, 0, len(syncIdx))
	ts := int64(timescale)
	for _, sIdx := range syncIdx {
		dts, ok := dtsAt(sIdx)
		if !ok {
			break
		}
		pts := max(dts+cttsAt(sIdx)-firstPTS, 0)
		// Compute (pts * 1e9) / timescale avoiding int64 overflow on long videos.
		sec := pts / ts
		rem := pts % ts
		dur := time.Duration(sec)*time.Second + time.Duration(rem*int64(time.Second)/ts)
		if n := len(keys); n == 0 || dur > keys[n-1] {
			keys = append(keys, dur)
		}
	}
	return keys, len(keys) > 0
}

// lastKeyAtOrBefore returns the largest keyframe PTS <= t, or -1 if none.
func lastKeyAtOrBefore(keys []time.Duration, t time.Duration) time.Duration {
	lo, hi := 0, len(keys)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if keys[mid] <= t {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo == 0 {
		return -1
	}
	return keys[lo-1]
}
