package ui

import (
	"math/bits"
	"slices"
)

// heightBlock is how many rows' heights a block of rowHeights holds.
const heightBlock = 64

// rowHeights holds the heights measured of a virtual list's rows, in
// blocks of heightBlock rows made as rows are measured, so that its memory
// follows the rows measured rather than the rows, and estimates the others
// as their average. The offset of a row sums the totals of the blocks
// before it, summed in order once they change, and its block's heights.
type rowHeights struct {
	n int
	// ids are the indexes of the blocks with measured rows, in order.
	ids    []int
	blocks []*heights
	// def is the typical row height EstimatedRowHeight set, if any.
	def float64
	// hasDef reports that EstimatedRowHeight set def.
	hasDef bool
	// psum and pcount sum the heights and the counts of measured rows of
	// the blocks before each, up to date unless dirty.
	psum   []float64
	pcount []int
	dirty  bool
}

type heights struct {
	h     [heightBlock]float32
	known uint64
	sum   float64
	// gen and width stamp per row when its height was measured:
	// items generation and view width. Recorded heights from another
	// epoch still serve top() estimates, but only a current stamp
	// counts as measured.
	gen   [heightBlock]uint32
	width [heightBlock]float32
}

// block returns where block b is or would go among the blocks, and
// whether it is there.
func (hs *rowHeights) block(b int) (int, bool) { return slices.BinarySearch(hs.ids, b) }

func (hs *rowHeights) index() {
	if !hs.dirty && len(hs.psum) == len(hs.blocks)+1 {
		return
	}
	m := len(hs.blocks)
	hs.psum = slices.Grow(hs.psum[:0], m+1)[:m+1]
	hs.pcount = slices.Grow(hs.pcount[:0], m+1)[:m+1]
	hs.psum[0], hs.pcount[0] = 0, 0
	for k, blk := range hs.blocks {
		hs.psum[k+1] = hs.psum[k] + blk.sum
		hs.pcount[k+1] = hs.pcount[k] + bits.OnesCount64(blk.known)
	}
	hs.dirty = false
}

// estimate returns the height of rows not measured.
func (hs *rowHeights) estimate() float64 {
	hs.index()
	if k := hs.pcount[len(hs.blocks)]; k > 0 {
		return hs.psum[len(hs.blocks)] / float64(k)
	}
	return hs.def
}

// localEstimate returns the average height of the measured rows near
// row i (within sixteen blocks either side), or the global estimate
// where none are measured nearby. A walk stepping through a bulk of
// one height reads that bulk's height, not the whole list's average.
func (hs *rowHeights) localEstimate(i int) float64 {
	hs.index()
	b := i / heightBlock
	lo, _ := hs.block(b - 16)
	hi, _ := hs.block(b + 16)
	sum, count := 0.0, 0
	for k := lo; k < hi && k < len(hs.blocks); k++ {
		sum += hs.blocks[k].sum
		count += bits.OnesCount64(hs.blocks[k].known)
	}
	if count > 0 {
		return sum / float64(count)
	}
	return hs.estimate()
}

// knownHeight returns row i's measured height, if it was measured
// under the given items generation and width.
func (hs *rowHeights) knownHeight(i int, gen uint32, width float32) (float64, bool) {
	if k, ok := hs.block(i / heightBlock); ok {
		if blk := hs.blocks[k]; blk.known&(1<<(i%heightBlock)) != 0 && blk.gen[i%heightBlock] == gen && blk.width[i%heightBlock] == width {
			return float64(blk.h[i%heightBlock]), true
		}
	}
	return 0, false
}

// height returns the height of row i, measured or estimated.
func (hs *rowHeights) height(i int) float64 {
	return hs.heightWith(i, hs.estimate())
}

// heightWith returns row i's measured height, or est when it is not measured.
func (hs *rowHeights) heightWith(i int, est float64) float64 {
	if k, ok := hs.block(i / heightBlock); ok {
		if blk := hs.blocks[k]; blk.known&(1<<(i%heightBlock)) != 0 {
			return float64(blk.h[i%heightBlock])
		}
	}
	return est
}

// top returns how far below the top of row 0 row i starts, with gap
// between rows.
func (hs *rowHeights) top(i int, gap float64) float64 {
	return hs.topWith(i, gap, hs.estimate())
}

// topWith returns where row i starts like top, taking each row not measured
// to be est high.
func (hs *rowHeights) topWith(i int, gap, est float64) float64 {
	hs.index()
	i = max(0, min(i, hs.n))
	b, j := i/heightBlock, i%heightBlock
	k, ok := hs.block(b)
	y := hs.psum[k] + float64(b*heightBlock-hs.pcount[k])*est
	if ok {
		blk := hs.blocks[k]
		for at := range j {
			if blk.known&(1<<at) != 0 {
				y += float64(blk.h[at])
			} else {
				y += est
			}
		}
	} else {
		y += float64(j) * est
	}
	return y + float64(i)*gap
}

// glideEstimate is the height a smooth ScrollTo takes rows it has not
// measured to be: the one EstimatedRowHeight set when it was set, rather than
// the average of measured rows, which one tall row such as a header skews;
// else the average.
func (hs *rowHeights) glideEstimate() float64 {
	if hs.hasDef && hs.def > 0 {
		return hs.def
	}
	return hs.estimate()
}

// rowAt returns the row at y below the top of row 0, with its gap.
func (hs *rowHeights) rowAt(y, gap float64) int {
	if hs.n == 0 {
		return 0
	}
	lo, hi := 0, (hs.n-1)/heightBlock
	for lo < hi {
		if mid := (lo + hi + 1) / 2; hs.top(mid*heightBlock, gap) <= y {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	i := lo * heightBlock
	end := min(hs.n, i+heightBlock)
	for at := hs.top(i, gap); i < end-1; i++ {
		if at += hs.height(i) + gap; at > y {
			break
		}
	}
	return i
}

// set records that row i measured h under no epoch: knownHeight
// never trusts it as current (its stamp is a sentinel no generation
// or width reaches in practice).
func (hs *rowHeights) set(i int, h float32) { hs.setE(i, h, ^uint32(0), 0) }

// setE records that row i measured h under items generation gen at
// view width width.
func (hs *rowHeights) setE(i int, h float32, gen uint32, width float32) {
	if i < 0 || i >= hs.n {
		return
	}
	b, j := i/heightBlock, i%heightBlock
	k, ok := hs.block(b)
	if !ok {
		hs.ids = slices.Insert(hs.ids, k, b)
		hs.blocks = slices.Insert(hs.blocks, k, new(heights))
	}
	blk := hs.blocks[k]
	bit := uint64(1) << j
	if blk.known&bit != 0 && blk.h[j] == h && blk.gen[j] == gen && blk.width[j] == width {
		return
	}
	blk.known |= bit
	blk.h[j] = h
	blk.gen[j], blk.width[j] = gen, width
	blk.total()
	hs.dirty = true
}

func (blk *heights) total() {
	blk.sum = 0
	for k := range heightBlock {
		if blk.known&(1<<k) != 0 {
			blk.sum += float64(blk.h[k])
		}
	}
}

// resize makes it n rows, forgetting those past them.
func (hs *rowHeights) resize(n int) {
	nb := (n + heightBlock - 1) / heightBlock
	k, _ := hs.block(nb)
	clear(hs.blocks[k:])
	hs.ids, hs.blocks = hs.ids[:k], hs.blocks[:k]
	if k, ok := hs.block(nb - 1); ok && n%heightBlock > 0 {
		blk := hs.blocks[k]
		blk.known &= 1<<(n%heightBlock) - 1
		blk.total()
	}
	hs.n = n
	hs.dirty = true
}

// shift moves the heights known d rows down (up below 0), as rows came
// or went above them, forgetting those that go past the ends.
func (hs *rowHeights) shift(d int) {
	ids, blocks := hs.ids, hs.blocks
	hs.ids = make([]int, 0, len(ids)+1)
	hs.blocks = make([]*heights, 0, len(ids)+1)
	// A uniform shift preserves order. Append blocks as we reach them,
	// accumulating each total in row order, just as total does.
	var dst *heights
	free := blocks[:0]
	for k, src := range blocks {
		values, mask := src.h, src.known
		// Only reuse blocks whose heights we have already read.
		free = append(free, src)
		for ; mask != 0; mask &= mask - 1 {
			at := bits.TrailingZeros64(mask)
			i := ids[k]*heightBlock + at + d
			if i < 0 || i >= hs.n {
				continue
			}
			b, j := i/heightBlock, i%heightBlock
			if dst == nil || hs.ids[len(hs.ids)-1] != b {
				if n := len(free); n > 0 {
					dst, free = free[n-1], free[:n-1]
					*dst = heights{}
				} else {
					dst = new(heights)
				}
				hs.ids = append(hs.ids, b)
				hs.blocks = append(hs.blocks, dst)
			}
			dst.known |= 1 << j
			dst.h[j] = values[at]
			dst.gen[j] = ^uint32(0) // estimate only, as in set
			dst.sum += float64(values[at])
		}
	}
	hs.dirty = true
}

// clear forgets every height.
func (hs *rowHeights) clear() {
	clear(hs.blocks)
	hs.ids, hs.blocks = hs.ids[:0], hs.blocks[:0]
	hs.dirty = true
}

// measured returns how many blocks hold heights, which tests read to see
// that memory follows the rows measured.
func (hs *rowHeights) measured() int { return len(hs.blocks) }
