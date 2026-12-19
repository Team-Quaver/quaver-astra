// Package gridlayout places the children of a grid in its cells and sizes
// its tracks, as CSS grid does, for package ui's layout. It is reached
// through Layout, which the constructors of tracks (style.Tracks,
// style.Repeat, style.RepeatAutoFill, style.RepeatAutoFit) set with Link:
// apps whose styles make no grid do not link it.
package gridlayout

// Kind is how a track is sized, as style.TrackKind.
type Kind uint8

// The kinds of tracks.
const (
	Fit Kind = iota
	Fixed
	Fr
	Percent
)

// RepeatMode is how a track list repeats to fill available space.
type RepeatMode uint8

const (
	RepeatNone RepeatMode = iota
	RepeatFill
	RepeatFit
)

// Flow is how auto-placed items fill cells, as style.GridFlow.
type Flow uint8

const (
	FlowRow Flow = iota + 1
	FlowColumn
	FlowRowDense
	FlowColumnDense
)

// Track is a column or a row of a grid.
type Track struct {
	Kind Kind
	// V is the size of a Fixed track, the percentage of a Percent track,
	// or the share of an Fr one; Min its least size; Max its upper bound
	// (0 for unbounded). MinContent makes an Fr track no smaller than its
	// items' content.
	V, Min, Max float32
	MinContent  bool
}

// Item is a child of a grid. Col and Row are the lines it starts at, from
// 1, or 0 to be placed; ColSpan and RowSpan how many tracks it spans, 0
// for one, negative for every track to the last the grid sets. Layout
// sets them where it went, from 0, and its spans.
// Justify and Align place it in its cell horizontally and vertically,
// with the values of style.Align: 0 and Stretch stretch it.
// ItemFlags lets a host tell gridlayout about fixed or plainly stretched items
// so layout can resolve their sizes directly without interface calls.
type ItemFlags uint8

const (
	ItemFixedW   ItemFlags = 1 << iota // fixed width, no min/max/margin
	ItemStretchW                       // auto width, no pct/intrinsic/min/max/margin (FixedW holds padL+padR)
	ItemFixedH                         // fixed height, no min/max/margin
	ItemStretchH                       // auto height, no pct/intrinsic/min/max/margin/aspect (FixedH holds padT+padB)
)

type Item struct {
	Col, Row, ColSpan, RowSpan int
	FixedW, FixedH             float32
	Justify, Align             Align
	Flags                      ItemFlags
}

// Box is the finalized placement of one grid item relative to the grid's
// content box origin.
type Box struct {
	X, Y, W, H float32
}

// Host is the grids of a window, which the algorithm lays out: it gives
// a grid's tracks and items as it begins, and measures and places the
// items, each named by its index from base, which Begin returned.
type Host interface {
	// GridBegin returns grid id's tracks and items, on the host's stacks
	// from base, and the scratch they lay out with.
	GridBegin(id uint32) (g *Grid, items []Item, base int, s *Scratch)
	// GridEnd takes grid id's items off the stacks as its layout ends,
	// which committed went as r says.
	GridEnd(id uint32, base int, commit bool, r Result)
	// GridIntrinsic returns the min-content and max-content widths item k asks for.
	GridIntrinsic(k int) (least, most float32)
	// GridWidth returns the width item k takes in an area w wide,
	// stretched to it when stretch and its width is not set.
	GridWidth(k int, w float32, stretch bool) float32
	// GridHeight returns the height item k takes at width w in an area h
	// high (Unbounded as rows are sized), stretched to it when stretch
	// and its height is not set.
	GridHeight(k int, w, h float32, stretch bool) float32
	// GridArrangeAll gives items base..base+len(boxes)-1 their finalized boxes,
	// from the content box's origin.
	GridArrangeAll(base int, boxes []Box)
	// GridBaseline returns how far below its top item k, laid out w×h,
	// has its first baseline, for an item aligned by its baseline.
	GridBaseline(k int, w, h float32) float32
}

// Align places the tracks in the room they leave, with the values of
// style.Align: 0 shares it among the tracks that fit their content.
type Align uint8

const (
	alignStart Align = iota + 1
	alignCenter
	alignEnd
	alignStretch
	alignBetween
	alignAround
	alignEvenly
	// alignBaseline lines up the first baselines of the items of a row
	// that span one row; across rows it is Start.
	alignBaseline
)

// Grid is a grid: its tracks, the gaps between them, and how its tracks
// take the room they leave.
type Grid struct {
	Cols, Rows         []Track
	AutoCols, AutoRows []Track
	ColsRepeat         RepeatMode
	RowsRepeat         RepeatMode
	Flow               Flow
	GapX, GapY         float32
	Justify            Align
	AlignContent       Align
}

// Result is where the tracks went: where each starts, from the content
// box's left or top, and its size, and what they take together.
type Result struct {
	ColAt, Cols, RowAt, Rows []float32
	UsedW, UsedH             float32
}

// Scratch holds what layouts work with, a nested grid's after its
// parent's.
type Scratch struct {
	f      []float32
	occ    []bool
	cs     []contrib
	tracks []Track
	used   []bool
	boxes  []Box
}

// Layout lays out grid id of h in a content box cw×ch (Unbounded when
// unknown), and with commit gives its items their boxes; it returns the
// size its tracks take. Nil until Link.
var Layout func(h Host, id uint32, cw, ch float32, commit bool) (w, ht float32)

// Link links the algorithm.
func Link() {
	if Layout == nil {
		Layout = layout
	}
}

// Unbounded is a size not known.
const Unbounded = float32(1e30)

func finite(v float32) bool { return v < Unbounded }

// contrib is the size an item asks of the tracks it spans.
type contrib struct {
	start, span int
	min, max    float32
}

func layout(h Host, id uint32, cw, ch float32, commit bool) (float32, float32) {
	g, items, base, s := h.GridBegin(id)
	if !commit {
		// Measured, the tracks fitting their content take what it asks,
		// and the room left only as the grid is laid out at its size.
		g.Justify, g.AlignContent = max(g.Justify, alignStart), max(g.AlignContent, alignStart)
	}
	f := len(s.f)
	tr := len(s.tracks)
	u := len(s.used)
	bx := len(s.boxes)
	r := lay(h, s, g, items, base, cw, ch, commit)
	h.GridEnd(id, base, commit, r)
	s.f = s.f[:f]
	s.tracks = s.tracks[:tr]
	s.used = s.used[:u]
	s.boxes = s.boxes[:bx]
	return r.UsedW, r.UsedH
}

// expandRepeat expands an auto-fill or auto-fit template track into the
// number of tracks that fit in avail with gap.
func expandRepeat(s *Scratch, tpl []Track, mode RepeatMode, avail, gap float32) []Track {
	if mode == RepeatNone || len(tpl) == 0 {
		return tpl
	}
	t := tpl[0]
	var step float32
	switch t.Kind {
	case Fixed:
		step = max(t.V, t.Min)
		if t.Max > 0 {
			step = min(step, max(t.Max, t.Min))
		}
	case Percent:
		if finite(avail) {
			step = max(avail*t.V/100, t.Min)
			if t.Max > 0 {
				step = min(step, max(t.Max, t.Min))
			}
		} else {
			step = t.Min
		}
	default:
		step = t.Min
		if step <= 0 {
			step = t.Max
		}
	}
	count := 1
	if finite(avail) && step > 0 {
		count = max(1, int((avail+gap)/(step+gap)))
	}
	at := len(s.tracks)
	for range count {
		s.tracks = append(s.tracks, t)
	}
	return s.tracks[at:]
}

func lay(h Host, s *Scratch, g *Grid, items []Item, base int, cw, ch float32, commit bool) Result {
	if g.ColsRepeat != RepeatNone {
		g.Cols = expandRepeat(s, g.Cols, g.ColsRepeat, cw, g.GapX)
	}
	if g.RowsRepeat != RepeatNone {
		g.Rows = expandRepeat(s, g.Rows, g.RowsRepeat, ch, g.GapY)
	}

	nc, nr := place(s, g, items)
	cfirst := len(s.cs)
	needF := 3*nc + 4*nr + 2*len(items)
	at := len(s.f)
	if cap(s.f)-at < needF {
		grown := make([]float32, at+needF, max(cap(s.f)*2, at+needF))
		copy(grown, s.f)
		s.f = grown
	} else {
		s.f = s.f[:at+needF]
		clear(s.f[at:])
	}
	f := s.f[at:]
	cols, climits, colAt := f[:nc], f[nc:2*nc], f[2*nc:3*nc]
	f = f[3*nc:]
	rows, rlimits, rowAt, rowBase := f[:nr], f[nr:2*nr], f[2*nr:3*nr], f[3*nr:4*nr]
	f = f[4*nr:]
	nitems := len(items)
	widths, bases := f[:nitems], f[nitems:2*nitems]

	// Auto-fit: mark occupied tracks so empty trailing tracks collapse to 0.
	var colUsed, rowUsed []bool
	if g.ColsRepeat == RepeatFit && nc > 0 {
		u0 := len(s.used)
		for range nc {
			s.used = append(s.used, false)
		}
		colUsed = s.used[u0:]
		for i := range items {
			it := &items[i]
			for k := it.Col; k < it.Col+it.ColSpan && k < nc; k++ {
				colUsed[k] = true
			}
		}
	}
	if g.RowsRepeat == RepeatFit && nr > 0 {
		u0 := len(s.used)
		for range nr {
			s.used = append(s.used, false)
		}
		rowUsed = s.used[u0:]
		for i := range items {
			it := &items[i]
			for k := it.Row; k < it.Row+it.RowSpan && k < nr; k++ {
				rowUsed[k] = true
			}
		}
	}

	// The columns, from what the items ask of those that fit their content.
	if cap(s.cs)-cfirst < nitems {
		grown := make([]contrib, cfirst+nitems, max(cap(s.cs)*2, cfirst+nitems))
		copy(grown, s.cs)
		s.cs = grown
	} else {
		s.cs = s.cs[:cfirst+nitems]
	}
	cs := s.cs[cfirst:]
	// Precompute a 64-bit contribution mask for columns 0..min(nc,64) to avoid
	// repeated trackAt/switch calls in the hot item loop.
	var colContribMask uint64
	limitC := min(nc, 64)
	for c := range limitC {
		if contributes(g.Cols, g.AutoCols, c, 1, cw) {
			colContribMask |= 1 << uint(c)
		}
	}
	for i := range items {
		it := &items[i]
		cs[i] = contrib{start: it.Col, span: it.ColSpan}
		var contribCol bool
		if it.ColSpan == 1 && it.Col < 64 {
			contribCol = colContribMask&(1<<uint(it.Col)) != 0
		} else {
			contribCol = contributes(g.Cols, g.AutoCols, it.Col, it.ColSpan, cw)
		}
		if contribCol {
			var mn, mx float32
			if it.Flags&ItemFixedW != 0 {
				mn, mx = it.FixedW, it.FixedW
			} else {
				mn, mx = h.GridIntrinsic(base + i)
			}
			cs[i].min = mn
			cs[i].max = max(mx, mn)
		}
	}
	sizeTracks(g.Cols, g.AutoCols, nc, cw, g.GapX, cs, g.Justify == 0, colUsed, cols, climits, colAt)

	// The rows, from the heights of the items at the widths their columns
	// give them. Skip measuring item heights when no row track depends on content
	// and no item uses baseline alignment.
	hasBaseline := false
	allAutoRows := len(g.Rows) == 0 && len(g.AutoRows) == 0
	for i := range items {
		it := &items[i]
		var area float32
		if colUsed == nil && it.ColSpan == 1 {
			area = cols[it.Col]
		} else {
			area = trackSpanSize(cols, colUsed, it.Col, it.ColSpan, g.GapX)
		}
		var iw float32
		if it.Flags&ItemFixedW != 0 {
			iw = it.FixedW
		} else if it.Flags&ItemStretchW != 0 && stretches(it.Justify) {
			iw = max(area, it.FixedW)
		} else {
			iw = h.GridWidth(base+i, area, stretches(it.Justify))
		}
		widths[i] = iw
		needRowMeasure := allAutoRows || contributes(g.Rows, g.AutoRows, it.Row, it.RowSpan, ch)
		bl := byBaseline(it)
		var v float32
		if needRowMeasure || bl || !commit {
			if it.Flags&ItemFixedH != 0 {
				v = it.FixedH
			} else {
				v = h.GridHeight(base+i, iw, Unbounded, false)
			}
		}
		if bl {
			hasBaseline = true
			bases[i] = h.GridBaseline(base+i, iw, v)
			rowBase[it.Row] = max(rowBase[it.Row], bases[i])
		}
		cs[i] = contrib{start: it.Row, span: it.RowSpan, min: v, max: v}
	}
	// An item aligned by its baseline asks for the room above it that
	// lines its baseline up with its row's.
	if hasBaseline {
		for i := range items {
			if it := &items[i]; byBaseline(it) {
				cs[i].min += rowBase[it.Row] - bases[i]
				cs[i].max = cs[i].min
			}
		}
	}
	sizeTracks(g.Rows, g.AutoRows, nr, ch, g.GapY, cs, g.AlignContent == 0, rowUsed, rows, rlimits, rowAt)

	r := Result{Cols: cols, Rows: rows, ColAt: colAt, RowAt: rowAt}
	activeCols := placeTracks(cols, colUsed, g.GapX, cw, g.Justify, colAt, &r.UsedW)
	activeRows := placeTracks(rows, rowUsed, g.GapY, ch, g.AlignContent, rowAt, &r.UsedH)
	var bx, by float32
	if finite(cw) && g.Justify != 0 {
		_, bx = offsets(g.Justify, max(cw-r.UsedW, 0), activeCols)
	}
	if finite(ch) && g.AlignContent != 0 {
		_, by = offsets(g.AlignContent, max(ch-r.UsedH, 0), activeRows)
	}
	if !commit {
		s.cs = s.cs[:cfirst]
		return r
	}
	// The items in their cells, batched into one GridArrangeAll call.
	bx0 := len(s.boxes)
	if cap(s.boxes)-bx0 < nitems {
		grown := make([]Box, bx0+nitems, max(cap(s.boxes)*2, bx0+nitems))
		copy(grown, s.boxes)
		s.boxes = grown
	} else {
		s.boxes = s.boxes[:bx0+nitems]
	}
	boxes := s.boxes[bx0 : bx0+nitems]
	for i := range items {
		it := &items[i]
		var aw, ah float32
		if colUsed == nil && it.ColSpan == 1 {
			aw = cols[it.Col]
		} else {
			aw = trackSpanSize(cols, colUsed, it.Col, it.ColSpan, g.GapX+bx)
		}
		if rowUsed == nil && it.RowSpan == 1 {
			ah = rows[it.Row]
		} else {
			ah = trackSpanSize(rows, rowUsed, it.Row, it.RowSpan, g.GapY+by)
		}
		w := widths[i]
		if bx != 0 && it.ColSpan > 1 {
			if it.Flags&ItemFixedW != 0 {
				w = it.FixedW
			} else if it.Flags&ItemStretchW != 0 && stretches(it.Justify) {
				w = max(aw, it.FixedW)
			} else {
				w = h.GridWidth(base+i, aw, stretches(it.Justify))
			}
		}
		var v float32
		if it.Flags&ItemFixedH != 0 {
			v = it.FixedH
		} else if it.Flags&ItemStretchH != 0 && stretches(it.Align) && finite(ah) {
			v = max(ah, it.FixedH)
		} else {
			v = h.GridHeight(base+i, w, ah, stretches(it.Align))
		}
		y := rowAt[it.Row] + inCell(it.Align, ah-v)
		if byBaseline(it) {
			y = rowAt[it.Row] + rowBase[it.Row] - bases[i]
		}
		boxes[i] = Box{X: colAt[it.Col] + inCell(it.Justify, aw-w), Y: y, W: w, H: v}
	}
	s.cs = s.cs[:cfirst]
	h.GridArrangeAll(base, boxes)
	return r
}

func trackSpanSize(sizes []float32, used []bool, start, span int, gap float32) float32 {
	if used == nil {
		sum := gap * float32(span-1)
		for k := start; k < start+span; k++ {
			sum += sizes[k]
		}
		return sum
	}
	var sum float32
	active := 0
	for k := start; k < start+span; k++ {
		if used[k] {
			sum += sizes[k]
			active++
		}
	}
	if active > 1 {
		sum += gap * float32(active-1)
	}
	return sum
}

func placeTracks(sizes []float32, used []bool, gap, avail float32, align Align, at []float32, total *float32) int {
	n := len(sizes)
	if used == nil {
		sum := gap * float32(max(n-1, 0))
		for _, v := range sizes {
			sum += v
		}
		*total = sum
		var p0, between float32
		if finite(avail) && align != 0 {
			p0, between = offsets(align, max(avail-sum, 0), n)
		}
		step := gap + between
		for k, p := 0, p0; k < n; k++ {
			at[k], p = p, p+sizes[k]+step
		}
		return n
	}
	active := 0
	var sum float32
	for k, v := range sizes {
		if used[k] {
			sum += v
			active++
		}
	}
	if active > 1 {
		sum += gap * float32(active-1)
	}
	*total = sum
	var p0, between float32
	if finite(avail) && align != 0 && active > 0 {
		p0, between = offsets(align, max(avail-sum, 0), active)
	}
	step := gap + between
	p := p0
	for k := range n {
		at[k] = p
		if used[k] {
			p += sizes[k] + step
		}
	}
	return active
}

func stretches(a Align) bool { return a == 0 || a == alignStretch }

// byBaseline reports whether an item lines up its baseline with its
// row's: aligned by it, in one row.
func byBaseline(it *Item) bool { return it.Align == alignBaseline && it.RowSpan == 1 }

// inCell returns where an item goes in its cell, with free room left.
func inCell(a Align, free float32) float32 {
	switch a {
	case alignCenter:
		return free / 2
	case alignEnd:
		return free
	}
	return 0
}

// offsets returns where the first of n tracks goes in room free and the
// room added between them.
func offsets(a Align, free float32, n int) (start, between float32) {
	switch a {
	case alignCenter:
		return free / 2, 0
	case alignEnd:
		return free, 0
	case alignBetween:
		if n > 1 {
			return 0, free / float32(n-1)
		}
	case alignAround:
		return free / float32(n) / 2, free / float32(n)
	case alignEvenly:
		return free / float32(n+1), free / float32(n+1)
	}
	return 0, 0
}

// place places the items in the grid's cells and returns how many columns
// and rows there are.
func place(s *Scratch, g *Grid, items []Item) (nc, nr int) {
	colFlow := g.Flow == FlowColumn || g.Flow == FlowColumnDense
	dense := g.Flow == FlowRowDense || g.Flow == FlowColumnDense

	nc = max(len(g.Cols), 1)
	nr = max(len(g.Rows), 1)
	simpleRow := !colFlow && !dense
	for i := range items {
		it := &items[i]
		it.Col--
		it.Row--
		switch {
		case it.ColSpan < 0:
			it.ColSpan = max(len(g.Cols)-max(it.Col, 0), 1)
		case it.ColSpan == 0:
			it.ColSpan = 1
		}
		switch {
		case it.RowSpan < 0:
			it.RowSpan = max(len(g.Rows)-max(it.Row, 0), 1)
		case it.RowSpan == 0:
			it.RowSpan = 1
		}
		if it.Col >= 0 || it.Row >= 0 || it.RowSpan > 1 {
			simpleRow = false
		}
		nc = max(nc, max(it.Col, 0)+it.ColSpan)
		nr = max(nr, max(it.Row, 0)+it.RowSpan)
	}

	// Fast path: row-major flow with no explicit coordinates and no row spans.
	// Runs in O(N) with zero occupancy array allocations or scans.
	if simpleRow {
		cr, cc := 0, 0
		maxR := 0
		for i := range items {
			it := &items[i]
			if cc > 0 && cc+it.ColSpan > nc {
				cr++
				cc = 0
			}
			it.Row, it.Col = cr, cc
			cc += it.ColSpan
			if cr+1 > maxR {
				maxR = cr + 1
			}
		}
		return nc, max(maxR, len(g.Rows))
	}

	if colFlow {
		return placeColumn(s, g, items, nc, nr, dense)
	}

	nr = 0
	occFirst := len(s.occ)
	occupied := func(r, c int) bool {
		i := occFirst + r*nc + c
		return i < len(s.occ) && s.occ[i]
	}
	fits := func(it *Item, r, c int) bool {
		for rr := r; rr < r+it.RowSpan; rr++ {
			for cc := c; cc < c+it.ColSpan; cc++ {
				if occupied(rr, cc) {
					return false
				}
			}
		}
		return true
	}
	mark := func(it *Item, r, c int) {
		it.Row, it.Col = r, c
		if need := occFirst + (r+it.RowSpan)*nc; need > len(s.occ) {
			if cap(s.occ) < need {
				grown := make([]bool, need, max(cap(s.occ)*2, need))
				copy(grown, s.occ)
				s.occ = grown
			} else {
				old := len(s.occ)
				s.occ = s.occ[:need]
				clear(s.occ[old:])
			}
		}
		for rr := r; rr < r+it.RowSpan; rr++ {
			for cc := c; cc < c+it.ColSpan; cc++ {
				s.occ[occFirst+rr*nc+cc] = true
			}
		}
		nr = max(nr, r+it.RowSpan)
	}
	// As CSS places them: the items placed in both directions, then those
	// in a given row, then the others in order, with a cursor going row
	// by row.
	for i := range items {
		if it := &items[i]; it.Row >= 0 && it.Col >= 0 {
			mark(it, it.Row, it.Col)
		}
	}
	for i := range items {
		it := &items[i]
		if it.Row < 0 || it.Col >= 0 {
			continue
		}
		c := 0
		for c+it.ColSpan < nc && !fits(it, it.Row, c) {
			c++
		}
		mark(it, it.Row, c)
	}
	cr, cc := 0, 0
	for i := range items {
		it := &items[i]
		if it.Row >= 0 {
			continue
		}
		if it.Col >= 0 {
			r := cr
			if dense {
				r = 0
			} else if it.Col < cc {
				r++
			}
			for !fits(it, r, it.Col) {
				r++
			}
			mark(it, r, it.Col)
			if !dense {
				cr, cc = r, it.Col
			}
			continue
		}
		if dense {
			cr, cc = 0, 0
		}
		for {
			for cc+it.ColSpan <= nc && !fits(it, cr, cc) {
				cc++
			}
			if cc+it.ColSpan <= nc {
				break
			}
			cr, cc = cr+1, 0
		}
		mark(it, cr, cc)
		cc += it.ColSpan
	}
	s.occ = s.occ[:occFirst]
	return nc, max(nr, len(g.Rows))
}

// placeColumn places items in column-major order (FlowColumn / FlowColumnDense).
func placeColumn(s *Scratch, g *Grid, items []Item, minCols, nr int, dense bool) (int, int) {
	nc := 0
	occFirst := len(s.occ)
	// Indexed as c*nr + r so columns can grow without re-striding.
	occupied := func(r, c int) bool {
		if r >= nr {
			return false
		}
		i := occFirst + c*nr + r
		return i < len(s.occ) && s.occ[i]
	}
	fits := func(it *Item, r, c int) bool {
		for cc := c; cc < c+it.ColSpan; cc++ {
			for rr := r; rr < r+it.RowSpan; rr++ {
				if occupied(rr, cc) {
					return false
				}
			}
		}
		return true
	}
	growRows := func(needNR int) {
		if needNR <= nr {
			return
		}
		cols := (len(s.occ) - occFirst) / nr
		newLen := occFirst + cols*needNR
		if cap(s.occ) < newLen {
			grown := make([]bool, newLen, max(cap(s.occ)*2, newLen))
			copy(grown[:occFirst], s.occ[:occFirst])
			for c := range cols {
				copy(grown[occFirst+c*needNR:occFirst+c*needNR+nr], s.occ[occFirst+c*nr:occFirst+(c+1)*nr])
			}
			s.occ = grown
		} else {
			oldLen := len(s.occ)
			s.occ = s.occ[:newLen]
			if newLen > oldLen {
				clear(s.occ[oldLen:])
			}
			for c := cols - 1; c >= 0; c-- {
				dst := occFirst + c*needNR
				src := occFirst + c*nr
				copy(s.occ[dst:dst+nr], s.occ[src:src+nr])
				clear(s.occ[dst+nr : dst+needNR])
				if c > 0 && src < dst {
					clear(s.occ[src:min(src+nr, dst)])
				}
			}
		}
		nr = needNR
	}
	mark := func(it *Item, r, c int) {
		it.Row, it.Col = r, c
		growRows(r + it.RowSpan)
		if need := occFirst + (c+it.ColSpan)*nr; need > len(s.occ) {
			if cap(s.occ) < need {
				grown := make([]bool, need, max(cap(s.occ)*2, need))
				copy(grown, s.occ)
				s.occ = grown
			} else {
				old := len(s.occ)
				s.occ = s.occ[:need]
				clear(s.occ[old:])
			}
		}
		for cc := c; cc < c+it.ColSpan; cc++ {
			for rr := r; rr < r+it.RowSpan; rr++ {
				s.occ[occFirst+cc*nr+rr] = true
			}
		}
		nc = max(nc, c+it.ColSpan)
	}
	// 1. Definite row and column.
	for i := range items {
		if it := &items[i]; it.Row >= 0 && it.Col >= 0 {
			mark(it, it.Row, it.Col)
		}
	}
	// 2. Definite column only: scan rows from 0, adding implicit rows if needed.
	for i := range items {
		it := &items[i]
		if it.Col < 0 || it.Row >= 0 {
			continue
		}
		r := 0
		for !fits(it, r, it.Col) {
			r++
		}
		mark(it, r, it.Col)
	}
	// 3. Definite row or fully auto-placed: fill column by column.
	cc, cr := 0, 0
	for i := range items {
		it := &items[i]
		if it.Col >= 0 {
			continue
		}
		if it.Row >= 0 {
			c := cc
			if dense {
				c = 0
			} else if it.Row < cr {
				c++
			}
			for !fits(it, it.Row, c) {
				c++
			}
			mark(it, it.Row, c)
			if !dense {
				cc, cr = c, it.Row
			}
			continue
		}
		if dense {
			cc, cr = 0, 0
		}
		for {
			for cr+it.RowSpan <= nr && !fits(it, cr, cc) {
				cr++
			}
			if cr+it.RowSpan <= nr {
				break
			}
			cc, cr = cc+1, 0
		}
		mark(it, cr, cc)
		cr += it.RowSpan
	}
	s.occ = s.occ[:occFirst]
	return max(nc, minCols), max(nr, len(g.Rows))
}

// trackAt returns track i of an axis, cycling through auto for implicit
// tracks past explicit, or Fit when auto is empty.
func trackAt(tracks, auto []Track, i int) Track {
	if i < len(tracks) {
		return tracks[i]
	}
	if len(auto) > 0 {
		return auto[(i-len(tracks))%len(auto)]
	}
	return Track{}
}

// contributes reports whether sizing the tracks along an axis reads what
// an item spanning span of them from start asks: of those spanning a
// FitContent track, a Percent track when room is not known, a MinContent
// Fr track, or an Fr track when room is not known.
func contributes(tracks, auto []Track, start, span int, avail float32) bool {
	for i := start; i < start+span; i++ {
		switch t := trackAt(tracks, auto, i); t.Kind {
		case Fit:
			return true
		case Percent:
			if !finite(avail) {
				return true
			}
		case Fr:
			if t.MinContent || !finite(avail) {
				return true
			}
		}
	}
	return false
}

// sizeFr distributes space across the Fr tracks of n tracks, honoring each
// track's minimum (sizes[i]) and optional Max cap without leaving room unused
// when some tracks hit Min and others hit Max. frozen is caller scratch of len n.
func sizeFr(tracks, auto []Track, n int, space float32, sizes, frozen []float32, used []bool) {
	var f float32
	for i := range n {
		frozen[i] = 0
		if used != nil && !used[i] {
			continue
		}
		if t := trackAt(tracks, auto, i); t.Kind == Fr {
			f += t.V
		} else {
			space -= sizes[i]
		}
	}
	// Violation-sign freezing (CSS Flexbox §9.7 / CSS Grid §12.7.1): on each
	// pass freeze only the tracks violating in the dominant direction so that
	// capping one track frees space for tracks that had provisionally hit Min.
	for range n + 1 {
		if f <= 0 {
			return
		}
		unit := max(space, 0) / max(f, 1)
		var viol float32
		for i := range n {
			if frozen[i] != 0 || (used != nil && !used[i]) {
				continue
			}
			if t := trackAt(tracks, auto, i); t.Kind == Fr {
				raw := unit * t.V
				lo := sizes[i]
				sz := max(raw, lo)
				if t.Max > 0 {
					sz = min(sz, max(t.Max, lo))
				}
				viol += sz - raw
			}
		}
		if viol == 0 || (viol > -1e-4 && viol < 1e-4) {
			for i := range n {
				if frozen[i] != 0 || (used != nil && !used[i]) {
					continue
				}
				if t := trackAt(tracks, auto, i); t.Kind == Fr {
					sz := max(unit*t.V, sizes[i])
					if t.Max > 0 {
						sz = min(sz, max(t.Max, sizes[i]))
					}
					sizes[i] = sz
				}
			}
			return
		}
		frozeAny := false
		if viol > 0 {
			for i := range n {
				if frozen[i] != 0 || (used != nil && !used[i]) {
					continue
				}
				if t := trackAt(tracks, auto, i); t.Kind == Fr && unit*t.V < sizes[i] {
					frozen[i] = 1
					space -= sizes[i]
					f -= t.V
					frozeAny = true
				}
			}
		} else {
			for i := range n {
				if frozen[i] != 0 || (used != nil && !used[i]) {
					continue
				}
				if t := trackAt(tracks, auto, i); t.Kind == Fr && t.Max > 0 {
					capV := max(t.Max, sizes[i])
					if unit*t.V > capV {
						sizes[i] = capV
						frozen[i] = 1
						space -= capV
						f -= t.V
						frozeAny = true
					}
				}
			}
		}
		if !frozeAny {
			for i := range n {
				if frozen[i] != 0 || (used != nil && !used[i]) {
					continue
				}
				if t := trackAt(tracks, auto, i); t.Kind == Fr {
					sz := max(unit*t.V, sizes[i])
					if t.Max > 0 {
						sz = min(sz, max(t.Max, sizes[i]))
					}
					sizes[i] = sz
				}
			}
			return
		}
	}
}

// growSpanned grows the Fit tracks, sizes and limits, to what the items
// spanning several tracks ask, as CSS does: those spanning fewer first, and
// of those spanning as many, what asks most of each track, so that the
// items' order does not count. Those spanning an Fr track ask nothing here.
// grow is scratch of len n.
func growSpanned(n int, gap float32, cs []contrib, kind func(i int) Kind, used []bool, sizes, limits, grow []float32) {
	fit := func(i int) bool { return (used == nil || used[i]) && kind(i) == Fit }
	// asked returns how many Fit tracks c grows, 0 for none.
	asked := func(c contrib) (fits int) {
		for i := c.start; i < c.start+c.span; i++ {
			if fit(i) {
				fits++
			} else if (used == nil || used[i]) && kind(i) == Fr {
				return 0
			}
		}
		return fits
	}
	// A track that no item is in alone has no limit yet: it grows before
	// those that have one.
	for _, c := range cs {
		if c.span == 1 {
			grow[c.start] = 1
		}
	}
	for i := range n {
		if fit(i) {
			if limits[i] = max(limits[i], sizes[i]); grow[i] == 0 {
				limits[i] = Unbounded
			}
		}
		grow[i] = 0
	}
	for span := 2; span > 0; {
		next := 0
		// What they need at least: the tracks grow equally, each to its
		// limit, then all past it.
		for _, c := range cs {
			if c.span > span && (next == 0 || c.span < next) {
				next = c.span
			}
			if c.span != span {
				continue
			}
			left := c.min - trackSpanSize(sizes, used, c.start, c.span, gap)
			if left <= 0 {
				continue
			}
			fits := asked(c)
			var share, past float32
			for range fits + 1 {
				growing, step := 0, left
				for i := c.start; i < c.start+c.span; i++ {
					if room := limits[i] - sizes[i] - share; fit(i) && room > 0 {
						growing++
						step = min(step, room)
					}
				}
				if growing == 0 {
					past = left / float32(fits)
					break
				}
				step = min(step, left/float32(growing))
				share += step
				left -= step * float32(growing)
			}
			for i := c.start; fits > 0 && i < c.start+c.span; i++ {
				if fit(i) {
					grow[i] = max(grow[i], min(share, limits[i]-sizes[i])+past)
				}
			}
		}
		for i := range n {
			if grow[i] > 0 {
				sizes[i] += grow[i]
				limits[i] = max(limits[i], sizes[i])
			}
			grow[i] = -1 // not asked
		}
		// Then what they ask at most: the limits grow equally, only those
		// of the tracks without one where there are some.
		for _, c := range cs {
			if c.span != span {
				continue
			}
			fits := asked(c)
			if fits == 0 {
				continue
			}
			left, free := c.max-trackSpanSize(sizes, used, c.start, c.span, gap), 0
			for i := c.start; i < c.start+c.span; i++ {
				if finite(limits[i]) {
					left -= limits[i] - sizes[i]
				} else {
					free++
				}
			}
			if free > 0 {
				fits = free
			}
			for i := c.start; i < c.start+c.span; i++ {
				if fit(i) && (free == 0 || !finite(limits[i])) {
					grow[i] = max(grow[i], left/float32(fits), 0)
				}
			}
		}
		for i := range n {
			if grow[i] >= 0 {
				if !finite(limits[i]) {
					limits[i] = sizes[i]
				}
				limits[i] += grow[i]
			}
			grow[i] = 0
		}
		span = next
	}
	for i := range n {
		if !finite(limits[i]) {
			limits[i] = sizes[i]
		}
	}
}

// sizeTracks sizes n tracks along an axis, of which tracks are explicit and
// auto are implicit, with room avail (Unbounded when unknown) and gap between
// them, from what the items ask. Stretch spreads room left over FitContent
// tracks, when there are no Fr ones. used, if non-nil (auto-fit), marks active
// tracks; unused tracks collapse to 0.
func sizeTracks(tracks, auto []Track, n int, avail, gap float32, cs []contrib, stretch bool, used []bool, sizes, limits, grow []float32) {
	autoFr := false
	hasCaps := false
	activeCount := 0
	for i := range n {
		if used != nil && !used[i] {
			sizes[i], limits[i] = 0, 0
			continue
		}
		activeCount++
		t := trackAt(tracks, auto, i)
		sizes[i], limits[i] = t.Min, 0
		switch t.Kind {
		case Fixed:
			sz := max(t.V, t.Min)
			if t.Max > 0 {
				sz = min(sz, max(t.Max, t.Min))
			}
			sizes[i], limits[i] = sz, sz
		case Percent:
			if finite(avail) {
				sz := max(avail*t.V/100, t.Min)
				if t.Max > 0 {
					sz = min(sz, max(t.Max, t.Min))
				}
				sizes[i], limits[i] = sz, sz
			}
		}
		autoFr = autoFr || t.MinContent
		hasCaps = hasCaps || t.Max > 0
	}
	effKind := func(t Track) Kind {
		if t.Kind == Percent {
			if finite(avail) {
				return Fixed
			}
			return Fit
		}
		return t.Kind
	}
	// What items ask of the FitContent tracks they span, and of the
	// MinContent Fr ones, those spanning one first.
	hasMultiSpan := false
	allImplicitFit := len(tracks) == 0 && len(auto) == 0 && used == nil
	if allImplicitFit {
		for _, c := range cs {
			if c.span != 1 {
				hasMultiSpan = true
				continue
			}
			if c.min > sizes[c.start] {
				sizes[c.start] = c.min
			}
			if c.max > limits[c.start] {
				limits[c.start] = c.max
			}
		}
		if !hasMultiSpan {
			if !finite(avail) {
				for i := range n {
					if limits[i] > sizes[i] {
						sizes[i] = limits[i]
					}
				}
				return
			}
			usedSpace := gap * float32(max(n-1, 0))
			for i := range n {
				usedSpace += sizes[i]
			}
			if usedSpace >= avail {
				return
			}
		}
	} else {
		for _, c := range cs {
			if c.span != 1 {
				hasMultiSpan = true
				continue
			}
			if used != nil && !used[c.start] {
				continue
			}
			t := trackAt(tracks, auto, c.start)
			switch {
			case effKind(t) == Fit:
				sizes[c.start] = max(sizes[c.start], c.min)
				limits[c.start] = max(limits[c.start], c.max)
			case t.MinContent:
				sizes[c.start] = max(sizes[c.start], c.min)
			}
		}
	}
	if hasMultiSpan {
		growSpanned(n, gap, cs, func(i int) Kind { return effKind(trackAt(tracks, auto, i)) }, used, sizes, limits, grow)
	}
	// Then what items spanning MinContent Fr tracks ask of them, in
	// proportion to their factors.
	if autoFr {
		for _, c := range cs {
			if c.span == 1 {
				continue
			}
			active := 0
			for i := c.start; i < c.start+c.span; i++ {
				if used == nil || used[i] {
					active++
				}
			}
			extra := c.min - gap*float32(max(active-1, 0))
			var fr float32
			k := 0
			for i := c.start; i < c.start+c.span; i++ {
				if used != nil && !used[i] {
					continue
				}
				extra -= sizes[i]
				if t := trackAt(tracks, auto, i); t.MinContent {
					fr += t.V
					k++
				}
			}
			if k == 0 || extra <= 0 {
				continue
			}
			for i := c.start; i < c.start+c.span; i++ {
				if used != nil && !used[i] {
					continue
				}
				if t := trackAt(tracks, auto, i); t.MinContent {
					limits[i] = max(limits[i], extra*(t.V/max(fr, 1)+max(1-fr, 0)/float32(k)))
				}
			}
		}
		for i := range n {
			if used != nil && !used[i] {
				continue
			}
			if trackAt(tracks, auto, i).MinContent {
				sizes[i] += limits[i]
				limits[i] = 0
			}
		}
	}
	var frSum float32
	floors := false // Fr tracks with a minimum or maximum cap
	for i := range n {
		if used != nil && !used[i] {
			continue
		}
		t := trackAt(tracks, auto, i)
		if t.Max > 0 && effKind(t) == Fit {
			capV := max(t.Max, t.Min)
			limits[i] = min(limits[i], capV)
		}
		limits[i] = max(limits[i], sizes[i])
		if t.Kind == Fr {
			frSum += t.V
			floors = floors || sizes[i] > 0 || t.Max > 0
		}
	}
	gaps := gap * float32(max(activeCount-1, 0))
	if !finite(avail) {
		var unit float32
		for _, c := range cs {
			var fr, other float32
			active := 0
			for i := c.start; i < c.start+c.span; i++ {
				if used != nil && !used[i] {
					continue
				}
				active++
				if t := trackAt(tracks, auto, i); t.Kind == Fr {
					fr += t.V
				} else {
					other += limits[i]
				}
			}
			if fr > 0 {
				unit = max(unit, (c.max-other-gap*float32(max(active-1, 0)))/fr)
			}
		}
		for i := 0; floors && i < n; i++ {
			if used != nil && !used[i] {
				continue
			}
			if t := trackAt(tracks, auto, i); t.Kind == Fr {
				unit = max(unit, sizes[i]/max(t.V, 1))
			}
		}
		for i := range n {
			if used != nil && !used[i] {
				continue
			}
			if t := trackAt(tracks, auto, i); t.Kind == Fr {
				sz := max(sizes[i], unit*t.V)
				if t.Max > 0 {
					sz = min(sz, max(t.Max, sizes[i]))
				}
				sizes[i] = sz
			} else {
				sizes[i] = limits[i]
			}
		}
		return
	}
	// FitContent tracks grow to their limits with the room there is, equally.
	free := avail - gaps
	for i := range n {
		free -= sizes[i]
	}
	for free > 0.01 {
		growing := 0
		for i := range n {
			if used != nil && !used[i] {
				continue
			}
			if effKind(trackAt(tracks, auto, i)) == Fit && sizes[i] < limits[i] {
				growing++
			}
		}
		if growing == 0 {
			break
		}
		share := free / float32(growing)
		for i := range n {
			if used != nil && !used[i] {
				continue
			}
			if effKind(trackAt(tracks, auto, i)) == Fit && sizes[i] < limits[i] {
				d := min(share, limits[i]-sizes[i])
				sizes[i] += d
				free -= d
			}
		}
	}
	free = max(free, 0)
	if frSum > 0 {
		if floors {
			sizeFr(tracks, auto, n, avail-gaps, sizes, limits, used)
			return
		}
		unit := free / max(frSum, 1)
		for i := range n {
			if used != nil && !used[i] {
				continue
			}
			if t := trackAt(tracks, auto, i); t.Kind == Fr {
				sizes[i] = unit * t.V
			}
		}
		return
	}
	if stretch && free > 0 {
		for free > 0.01 {
			fits := 0
			for i := range n {
				if used != nil && !used[i] {
					continue
				}
				t := trackAt(tracks, auto, i)
				if effKind(t) == Fit && (t.Max <= 0 || sizes[i] < max(t.Max, t.Min)) {
					fits++
				}
			}
			if fits == 0 {
				break
			}
			share := free / float32(fits)
			for i := range n {
				if used != nil && !used[i] {
					continue
				}
				t := trackAt(tracks, auto, i)
				if effKind(t) != Fit {
					continue
				}
				d := share
				if t.Max > 0 {
					capV := max(t.Max, t.Min)
					if sizes[i] >= capV {
						continue
					}
					d = min(d, capV-sizes[i])
				}
				sizes[i] += d
				free -= d
			}
			if !hasCaps {
				break
			}
		}
	}
}
