package update

import (
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"math/bits"
	"sync"
)

// Binary patches follow Colin Percival's bsdiff: the new file is made of
// blocks, each adding bytes of the old file to difference bytes, which are
// mostly zeros where code moved and its addresses changed, followed by
// extra bytes that are new. A patch is
//
//	the number of blocks, then the lengths of the first two streams (uvarints),
//	the control stream: per block, the lengths of its difference and extra
//	bytes (uvarints) and how far the old position moves after it (a varint),
//	the difference bytes of all blocks, and their extra bytes,
//
// each stream compressed with DEFLATE on its own, as it compresses best
// alone, and read in order: the updater patches from the delta file.

// FlateWriter is the DEFLATE compressor interface used when building deltas.
type FlateWriter interface {
	io.WriteCloser
	Flush() error
	Reset(io.Writer)
}

// NewFlateWriter creates a DEFLATE compressor at the best level.
// The CLI supplies a faster encoder here so apps need only the standard
// library to apply the patches.
var NewFlateWriter = func(w io.Writer) FlateWriter {
	z, _ := flate.NewWriter(w, flate.BestCompression)
	return z
}

const (
	diffKeyBytes  = 8
	diffHashMul   = 0x9e3779b97f4a7c15
	diffMaxChain  = 32
	diffGoodMatch = 512
)

// Limit the number of large indexes alive at once across versions.
const bigDiff = 64 << 20

var (
	bigDiffs  sync.Mutex
	flatePool sync.Pool
)

func getFlateWriter(dst io.Writer) FlateWriter {
	if w, ok := flatePool.Get().(FlateWriter); ok {
		w.Reset(dst)
		return w
	}
	return NewFlateWriter(dst)
}

// Each part is an independent DEFLATE stream up to a byte-aligned flush.
// Only the last writer emits the end-of-stream marker.
func finishDeflate(w FlateWriter, final bool) {
	if final {
		w.Close()
	} else {
		w.Flush()
	}
	w.Reset(io.Discard)
	flatePool.Put(w)
}

type diffBlock struct {
	diff, extra int
	seek        int
}

type hashIndex struct {
	old   []byte
	head  []int32
	prev  []int32
	shift uint
}

func buildHashIndex(old []byte) hashIndex {
	n := len(old)
	if n < diffKeyBytes {
		return hashIndex{old: old}
	}
	// Index every position to catch the short, unaligned matches common in
	// executables. One bucket per one or two positions keeps the index
	// within eight bytes per input byte even at a power-of-two boundary.
	nSlots := n - diffKeyBytes + 1
	bucketBits := bits.Len(uint(nSlots)) - 1
	shift := uint(64 - bucketBits)
	head := make([]int32, 1<<bucketBits)
	prev := make([]int32, nSlots)
	var prevV uint64
	for idx := range nSlots {
		v := binary.LittleEndian.Uint64(old[idx:])
		if idx > 0 && v == prevV {
			// Skip consecutive identical 8-byte words (zero padding, NOP sleds)
			// so repetitive regions do not flood hash chains.
			continue
		}
		prevV = v
		h := (v * diffHashMul) >> shift
		prev[idx] = head[h]
		head[h] = int32(idx + 1)
	}
	return hashIndex{
		old:   old,
		head:  head,
		prev:  prev,
		shift: shift,
	}
}

func (idx *hashIndex) search(b []byte) (bestLen, bestPos int) {
	if len(b) < diffKeyBytes || len(idx.head) == 0 {
		return 0, 0
	}
	old := idx.old
	v := binary.LittleEndian.Uint64(b)
	h := (v * diffHashMul) >> idx.shift
	cur := idx.head[h]
	for steps := 0; cur != 0 && steps < diffMaxChain; steps++ {
		pos := int(cur - 1)
		cur = idx.prev[pos]
		if binary.LittleEndian.Uint64(old[pos:]) != v {
			continue
		}
		if bestLen >= diffKeyBytes && (pos+bestLen >= len(old) || bestLen >= len(b) || old[pos+bestLen] != b[bestLen]) {
			continue
		}
		m := diffKeyBytes + matchLen(old[pos+diffKeyBytes:], b[diffKeyBytes:])
		if m > bestLen {
			bestLen, bestPos = m, pos
			if m >= diffGoodMatch {
				break
			}
		}
	}
	return bestLen, bestPos
}

type diffChunkResult struct {
	blocks []diffBlock
	diffC  []byte
	extra  []byte
}

func diffChunk(idx *hashIndex, subNew []byte, isLast bool) diffChunkResult {
	old := idx.old
	blocks := make([]diffBlock, 0, max(16, len(subNew)>>14))
	extra := make([]byte, 0, min(len(subNew)>>4, 256<<10))

	var diffBuf bytes.Buffer
	diffW := getFlateWriter(&diffBuf)
	var scratch [32 << 10]byte

	var scan, pos, length int
	var lastScan, lastPos, lastOffset int

	for scan < len(subNew) {
		oldScore := 0
		scan += length
		scsc := scan
		for scan < len(subNew) {
			// Stay on the previous alignment through long matches and
			// relocations that change up to eight bytes at a time.
			if at := scan + lastOffset; at >= 0 && at+8 <= len(old) && scan+8 <= len(subNew) {
				skip := 0
				if binary.LittleEndian.Uint64(old[at:]) != binary.LittleEndian.Uint64(subNew[scan:]) {
					skip = 8
				}
				if m := matchLen(old[at+skip:], subNew[scan+skip:]); m >= 12 {
					scan += skip
					length, pos, oldScore = m, at+skip, m
					break
				}
			}
			length, pos = idx.search(subNew[scan:])
			for ; scsc < scan+length; scsc++ {
				if oPos := scsc + lastOffset; oPos >= 0 && oPos < len(old) && old[oPos] == subNew[scsc] {
					oldScore++
				}
			}
			if (length == oldScore && length != 0) || length > oldScore+8 {
				break
			}
			if oPos := scan + lastOffset; oPos >= 0 && oPos < len(old) && old[oPos] == subNew[scan] {
				oldScore--
			}
			scan++
		}
		if length == oldScore && scan != len(subNew) {
			continue
		}

		// Extend the previous match forwards and this one backwards, as
		// long as at least half of the bytes match.
		lenF, lenB := 0, 0
		for i, s, best := 0, 0, 0; i < min(scan-lastScan, len(old)-lastPos); i++ {
			if old[lastPos+i] == subNew[lastScan+i] {
				s++
			}
			if s*2-(i+1) > best*2-lenF {
				best, lenF = s, i+1
			}
		}
		if scan < len(subNew) {
			for i, s, best := 1, 0, 0; i <= min(scan-lastScan, pos); i++ {
				if old[pos-i] == subNew[scan-i] {
					s++
				}
				if s*2-i > best*2-lenB {
					best, lenB = s, i
				}
			}
		}
		if overlap := lastScan + lenF - (scan - lenB); overlap > 0 {
			s, best, lenS := 0, 0, 0
			for i := range overlap {
				if subNew[lastScan+lenF-overlap+i] == old[lastPos+lenF-overlap+i] {
					s++
				}
				if subNew[scan-lenB+i] == old[pos-lenB+i] {
					s--
				}
				if s > best {
					best, lenS = s, i+1
				}
			}
			lenF += lenS - overlap
			lenB -= lenS
		}

		for off := 0; off < lenF; {
			n := min(len(scratch), lenF-off)
			for i := range n {
				scratch[i] = subNew[lastScan+off+i] - old[lastPos+off+i]
			}
			diffW.Write(scratch[:n])
			off += n
		}
		extra = append(extra, subNew[lastScan+lenF:scan-lenB]...)
		b := diffBlock{lenF, scan - lenB - (lastScan + lenF), pos - lenB - (lastPos + lenF)}
		if b.diff == 0 && b.extra == 0 && len(blocks) > 0 {
			// Only a move: the previous block makes it, so that every block
			// but the first makes bytes (Patch relies on it).
			blocks[len(blocks)-1].seek += b.seek
		} else {
			blocks = append(blocks, b)
		}
		lastScan, lastPos, lastOffset = scan-lenB, pos-lenB, pos-scan
	}

	finishDeflate(diffW, isLast)
	if !isLast {
		// Each chunk starts at offset zero in old.
		blocks[len(blocks)-1].seek -= lastPos
	}
	return diffChunkResult{blocks, diffBuf.Bytes(), extra}
}

// runChunks splits b at fixed offsets so scheduling and the number of
// available CPUs have no effect on the patch. The caller bounds n.
func runChunks(b []byte, n int, run func(i int, part []byte)) {
	if n == 1 {
		run(0, b)
		return
	}
	size := (len(b) + n - 1) / n
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { run(i, b[i*size:min((i+1)*size, len(b))]) })
	}
	wg.Wait()
}

// Diff returns the patch that turns old into new.
func Diff(old, new []byte) []byte {
	if len(new) == 0 {
		old = nil
	}
	if len(old) > bigDiff {
		bigDiffs.Lock()
		defer bigDiffs.Unlock()
	}
	idx := buildHashIndex(old)
	n := min(16, max(1, len(new)/(512<<10)))
	results := make([]diffChunkResult, n)
	runChunks(new, n, func(i int, part []byte) {
		results[i] = diffChunk(&idx, part, i == n-1)
	})

	// Merge a leading seek into the previous chunk's last block. Patch
	// allows only the very first block to produce no bytes.
	var stitched []diffBlock
	diffParts := make([][]byte, n)
	extraParts := make([][]byte, n)
	for i, r := range results {
		bs := r.blocks
		if i > 0 && bs[0].diff == 0 && bs[0].extra == 0 {
			stitched[len(stitched)-1].seek += bs[0].seek
			bs = bs[1:]
		}
		stitched = append(stitched, bs...)
		diffParts[i], extraParts[i] = r.diffC, r.extra
	}

	ctrlRaw := make([]byte, 0, len(stitched)*8)
	for _, b := range stitched {
		ctrlRaw = binary.AppendUvarint(ctrlRaw, uint64(b.diff))
		ctrlRaw = binary.AppendUvarint(ctrlRaw, uint64(b.extra))
		ctrlRaw = binary.AppendVarint(ctrlRaw, int64(b.seek))
	}
	extraRaw := bytes.Join(extraParts, nil)
	var ctrlC []byte
	var wg sync.WaitGroup
	wg.Go(func() { ctrlC = deflateChunk(ctrlRaw, true) })
	extraC := deflateParallel(extraRaw, true)
	wg.Wait()
	diffC := bytes.Join(diffParts, nil)

	patch := binary.AppendUvarint(nil, uint64(len(stitched)))
	patch = binary.AppendUvarint(patch, uint64(len(ctrlC)))
	patch = binary.AppendUvarint(patch, uint64(len(diffC)))
	return bytes.Join([][]byte{patch, ctrlC, diffC, extraC}, nil)
}

func matchLen(a, b []byte) int {
	n := min(len(a), len(b))
	i := 0
	for ; i+8 <= n; i += 8 {
		if d := binary.LittleEndian.Uint64(a[i:]) ^ binary.LittleEndian.Uint64(b[i:]); d != 0 {
			return i + bits.TrailingZeros64(d)>>3
		}
	}
	for ; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

func deflateChunk(b []byte, final bool) []byte {
	var buf bytes.Buffer
	w := getFlateWriter(&buf)
	w.Write(b)
	finishDeflate(w, final)
	return buf.Bytes()
}

// deflateParallel compresses b in up to four independent parts.
func deflateParallel(b []byte, final bool) []byte {
	if len(b) < 256<<10 {
		return deflateChunk(b, final)
	}
	n := min(4, max(2, len(b)/(256<<10)))
	parts := make([][]byte, n)
	runChunks(b, n, func(i int, part []byte) {
		parts[i] = deflateChunk(part, final && i == n-1)
	})
	return bytes.Join(parts, nil)
}

var errDamagedPatch = errors.New("damaged patch")

// Patch writes to w the file of size bytes that patch makes of old, a file
// of oldSize bytes. Patches come from signed updates, but a damaged one
// fails cleanly: it cannot make more than size bytes, bytes read out of
// old count as zeros, as in bspatch, and the caller checks the file made.
func Patch(w io.Writer, size int64, old io.ReaderAt, oldSize int64, patch io.ReaderAt, patchSize int64) error {
	if size < 0 || oldSize < 0 || patchSize < 0 {
		return errDamagedPatch
	}
	var head [3 * binary.MaxVarintLen64]byte
	n, _ := patch.ReadAt(head[:min(patchSize, int64(len(head)))], 0)
	var blocks, ctrlLen, diffLen uint64
	start, ok := uvarints(head[:n], &blocks, &ctrlLen, &diffLen)
	if !ok || blocks > uint64(size)+1 ||
		ctrlLen > uint64(patchSize-start) || diffLen > uint64(patchSize-start)-ctrlLen {
		return errDamagedPatch
	}
	extraStart := start + int64(ctrlLen) + int64(diffLen)
	ctrl := bufio.NewReader(flate.NewReader(io.NewSectionReader(patch, start, int64(ctrlLen))))
	diff := flate.NewReader(io.NewSectionReader(patch, start+int64(ctrlLen), int64(diffLen)))
	extra := flate.NewReader(io.NewSectionReader(patch, extraStart, patchSize-extraStart))

	buf := make([]byte, 32<<10)
	oldBuf := make([]byte, len(buf))
	var oldPos, left int64 = 0, size
	for range blocks {
		d, err1 := binary.ReadUvarint(ctrl)
		e, err2 := binary.ReadUvarint(ctrl)
		seek, err3 := binary.ReadVarint(ctrl)
		if err1 != nil || err2 != nil || err3 != nil || d > uint64(left) || e > uint64(left)-d {
			return errDamagedPatch
		}
		left -= int64(d + e)
		for d > 0 {
			n := int(min(d, uint64(len(buf))))
			if _, err := io.ReadFull(diff, buf[:n]); err != nil {
				return errDamagedPatch
			}
			clear(oldBuf[:n])
			// Only the part of the block inside old is read.
			if from, to := max(oldPos, 0), min(oldPos+int64(n), oldSize); from < to {
				dst := oldBuf[from-oldPos : to-oldPos]
				if r, err := old.ReadAt(dst, from); err != nil && !(err == io.EOF && r == len(dst)) {
					return err
				}
			}
			for i := range n {
				buf[i] += oldBuf[i]
			}
			if _, err := w.Write(buf[:n]); err != nil {
				return err
			}
			oldPos += int64(n)
			d -= uint64(n)
		}
		if n, err := io.CopyN(w, extra, int64(e)); n != int64(e) {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				return errDamagedPatch
			}
			return err
		}
		if (seek > 0 && oldPos > math.MaxInt64-seek) || (seek < 0 && oldPos < math.MinInt64-seek) {
			return errDamagedPatch
		}
		oldPos += seek
		if oldPos < -(1<<40) || oldPos > 1<<40 {
			return errDamagedPatch
		}
	}
	if left != 0 {
		return errDamagedPatch
	}
	return nil
}

// uvarints decodes uvarints from the start of b into vs and returns how
// many bytes they take.
func uvarints(b []byte, vs ...*uint64) (int64, bool) {
	n := 0
	for _, v := range vs {
		x, k := binary.Uvarint(b[n:])
		if k <= 0 {
			return 0, false
		}
		*v, n = x, n+k
	}
	return int64(n), true
}
