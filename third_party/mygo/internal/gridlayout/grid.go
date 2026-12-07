// Package gridlayout places the children of a grid in its cells and sizes
// its tracks, as CSS grid does, for package ui's layout. It is reached
// through Layout, which the constructors of tracks (style.Tracks,
// style.Repeat) set with Link: apps whose styles make no grid do not link
// it.
package gridlayout

// Kind is how a track is sized, as style.TrackKind.
type Kind uint8

// The kinds of tracks.
const (
	Fit Kind = iota
	Fixed
	Fr
)

// Track is a column or a row of a grid.
type Track struct {
	Kind Kind
	// V is the size of a Fixed track, the share of an Fr one; Min its
	// least size. MinContent makes an Fr track no smaller than its items'
	// content.
	V, Min     float32
	MinContent bool
}

// Item is a child of a grid. Col and Row are the lines it starts at, from
// 1, or 0 to be placed; ColSpan and RowSpan how many tracks it spans, 0
// for one, negative for every track to the last the grid sets. Layout
// sets them where it went, from 0, and its spans.
// Justify and Align place it in its cell horizontally and vertically,
// with the values of style.Align: 0 and Stretch stretch it.
type Item struct {
	Col, Row, ColSpan, RowSpan int
	Justify, Align             Align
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
	// GridIntrinsic returns the width item k asks for, its least
	// (min-content) when least, else as wide as its content goes.
	GridIntrinsic(k int, least bool) float32
	// GridWidth returns the width item k takes in an area w wide,
	// stretched to it when stretch and its width is not set.
	GridWidth(k int, w float32, stretch bool) float32
	// GridHeight returns the height item k takes at width w in an area h
	// high (Unbounded as rows are sized), stretched to it when stretch
	// and its height is not set.
	GridHeight(k int, w, h float32, stretch bool) float32
	// GridArrange gives item k its box, from the content box's origin.
	GridArrange(k int, x, y, w, h float32)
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
	Cols, Rows   []Track
	GapX, GapY   float32
	Justify      Align
	AlignContent Align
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
	f   []float32
	occ []bool
	cs  []contrib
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
	r := lay(h, s, g, items, base, cw, ch, commit)
	h.GridEnd(id, base, commit, r)
	s.f = s.f[:f]
	return r.UsedW, r.UsedH
}

func lay(h Host, s *Scratch, g *Grid, items []Item, base int, cw, ch float32, commit bool) Result {
	nc, nr := place(s, g, items)
	cfirst := len(s.cs)
	defer func() { s.cs = s.cs[:cfirst] }()
	at := len(s.f)
	for range 3*nc + 4*nr + 2*len(items) {
		s.f = append(s.f, 0)
	}
	f := s.f[at:]
	cols, climits, colAt := f[:nc], f[nc:2*nc], f[2*nc:3*nc]
	f = f[3*nc:]
	rows, rlimits, rowAt, rowBase := f[:nr], f[nr:2*nr], f[2*nr:3*nr], f[3*nr:4*nr]
	f = f[4*nr:]
	widths, bases := f[:len(items)], f[len(items):2*len(items)]

	// The columns, from what the items ask of those that fit their
	// content.
	for range items {
		s.cs = append(s.cs, contrib{})
	}
	cs := s.cs[cfirst:]
	for i := range items {
		it := &items[i]
		cs[i] = contrib{start: it.Col, span: it.ColSpan}
		if contributes(g.Cols, it.Col, it.ColSpan, cw) {
			cs[i].min = h.GridIntrinsic(base+i, true)
			cs[i].max = max(h.GridIntrinsic(base+i, false), cs[i].min)
		}
	}
	sizeTracks(g.Cols, nc, cw, g.GapX, cs, g.Justify == 0, cols, climits)

	// The rows, from the heights of the items at the widths their columns
	// give them.
	for i := range items {
		it := &items[i]
		area := g.GapX * float32(it.ColSpan-1)
		for k := it.Col; k < it.Col+it.ColSpan; k++ {
			area += cols[k]
		}
		widths[i] = h.GridWidth(base+i, area, stretches(it.Justify))
		v := h.GridHeight(base+i, widths[i], Unbounded, false)
		if byBaseline(it) {
			// How far below the top of its row its baseline is, which
			// the row's highest sets.
			bases[i] = h.GridBaseline(base+i, widths[i], v)
			rowBase[it.Row] = max(rowBase[it.Row], bases[i])
		}
		cs[i] = contrib{start: it.Row, span: it.RowSpan, min: v, max: v}
	}
	// An item aligned by its baseline asks for the room above it that
	// lines its baseline up with its row's.
	for i := range items {
		if it := &items[i]; byBaseline(it) {
			cs[i].min += rowBase[it.Row] - bases[i]
			cs[i].max = cs[i].min
		}
	}
	sizeTracks(g.Rows, nr, ch, g.GapY, cs, g.AlignContent == 0, rows, rlimits)

	r := Result{Cols: cols, Rows: rows, ColAt: colAt, RowAt: rowAt}
	r.UsedW = g.GapX * float32(max(nc-1, 0))
	for _, v := range cols {
		r.UsedW += v
	}
	r.UsedH = g.GapY * float32(max(nr-1, 0))
	for _, v := range rows {
		r.UsedH += v
	}
	var x0, bx, y0, by float32
	if finite(cw) && g.Justify != 0 {
		x0, bx = offsets(g.Justify, max(cw-r.UsedW, 0), nc)
	}
	if finite(ch) && g.AlignContent != 0 {
		y0, by = offsets(g.AlignContent, max(ch-r.UsedH, 0), nr)
	}
	for k, p := 0, x0; k < nc; k++ {
		colAt[k], p = p, p+cols[k]+g.GapX+bx
	}
	for k, p := 0, y0; k < nr; k++ {
		rowAt[k], p = p, p+rows[k]+g.GapY+by
	}
	if !commit {
		return r
	}
	// The items in their cells.
	for i := range items {
		it := &items[i]
		aw := (g.GapX + bx) * float32(it.ColSpan-1)
		for k := it.Col; k < it.Col+it.ColSpan; k++ {
			aw += cols[k]
		}
		ah := (g.GapY + by) * float32(it.RowSpan-1)
		for k := it.Row; k < it.Row+it.RowSpan; k++ {
			ah += rows[k]
		}
		w := widths[i]
		if bx != 0 && it.ColSpan > 1 {
			w = h.GridWidth(base+i, aw, stretches(it.Justify))
		}
		v := h.GridHeight(base+i, w, ah, stretches(it.Align))
		y := rowAt[it.Row] + inCell(it.Align, ah-v)
		if byBaseline(it) {
			y = rowAt[it.Row] + rowBase[it.Row] - bases[i]
		}
		h.GridArrange(base+i, colAt[it.Col]+inCell(it.Justify, aw-w), y, w, v)
	}
	return r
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
	nc = max(len(g.Cols), 1)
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
		nc = max(nc, max(it.Col, 0)+it.ColSpan)
	}
	occFirst := len(s.occ)
	defer func() { s.occ = s.occ[:occFirst] }()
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
			for len(s.occ) < need {
				s.occ = append(s.occ, false)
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
			if it.Col < cc {
				cr++
			}
			cc = it.Col
			for !fits(it, cr, cc) {
				cr++
			}
			mark(it, cr, cc)
			continue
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
	return nc, max(nr, len(g.Rows))
}

// track returns track i of an axis, past the explicit ones FitContent.
func track(tracks []Track, i int) Track {
	if i < len(tracks) {
		return tracks[i]
	}
	return Track{}
}

// contributes reports whether sizing the tracks along an axis reads what
// an item spanning span of them from start asks: of those spanning a
// FitContent track or a MinContent Fr track, and, where the room is not
// known, of those spanning an Fr track, as large as the content asks. The
// others take no part, as CSS's minmax(0, 1fr) tracks with room known
// measure no items, and are not measured.
func contributes(tracks []Track, start, span int, avail float32) bool {
	for i := start; i < start+span; i++ {
		switch t := track(tracks, i); t.Kind {
		case Fit:
			return true
		case Fr:
			if t.MinContent || !finite(avail) {
				return true
			}
		}
	}
	return false
}

// frSize finds the size of an fr over n tracks of sizes sizes, filling
// space, as CSS Grid's "find the size of an fr" does: the room the tracks
// other than Fr ones leave, shared by the Fr tracks in proportion to their
// factors, less the Fr tracks whose sizes so far, their minimums, are more
// than their shares, which keep those sizes instead.
func frSize(tracks []Track, n int, space float32, sizes []float32) float32 {
	var fr float32
	for i := range n {
		if t := track(tracks, i); t.Kind == Fr {
			fr += t.V
		} else {
			space -= sizes[i]
		}
	}
	unit := max(space, 0) / max(fr, 1)
	// Setting a track aside makes the size smaller, so that the tracks set
	// aside stay so, and each pass sets aside more or ends.
	for aside := 0; ; {
		left, f, k := space, float32(0), 0
		for i := range n {
			if t := track(tracks, i); t.Kind == Fr {
				if sizes[i] > unit*t.V {
					left -= sizes[i]
					k++
				} else {
					f += t.V
				}
			}
		}
		if k <= aside {
			return unit
		}
		aside, unit = k, max(left, 0)/max(f, 1)
	}
}

// sizeTracks sizes n tracks along an axis, of which tracks are explicit,
// with room avail (Unbounded when unknown) and gap between them, from what
// the items ask. Stretch spreads room left over FitContent tracks, when
// there are no Fr ones. It writes the sizes in sizes, using limits as
// scratch.
func sizeTracks(tracks []Track, n int, avail, gap float32, cs []contrib, stretch bool, sizes, limits []float32) {
	autoFr := false
	for i := range n {
		t := track(tracks, i)
		sizes[i], limits[i] = t.Min, 0
		if t.Kind == Fixed {
			sizes[i] = max(t.V, t.Min)
			limits[i] = sizes[i]
		}
		autoFr = autoFr || t.MinContent
	}
	spans := func(c contrib, kind Kind) int {
		k := 0
		for i := c.start; i < c.start+c.span; i++ {
			if track(tracks, i).Kind == kind {
				k++
			}
		}
		return k
	}
	// What items ask of the FitContent tracks they span, and of the
	// MinContent Fr ones, those spanning one first.
	for _, c := range cs {
		if c.span != 1 {
			continue
		}
		switch t := track(tracks, c.start); {
		case t.Kind == Fit:
			sizes[c.start] = max(sizes[c.start], c.min)
			limits[c.start] = max(limits[c.start], c.max)
		case t.MinContent:
			sizes[c.start] = max(sizes[c.start], c.min)
		}
	}
	for _, c := range cs {
		if c.span == 1 || spans(c, Fr) > 0 {
			continue
		}
		fits := spans(c, Fit)
		if fits == 0 {
			continue
		}
		var sum, lim float32
		for i := c.start; i < c.start+c.span; i++ {
			sum += sizes[i]
			lim += max(limits[i], sizes[i])
		}
		sum += gap * float32(c.span-1)
		lim += gap * float32(c.span-1)
		for i := c.start; i < c.start+c.span; i++ {
			if track(tracks, i).Kind != Fit {
				continue
			}
			if c.min > sum {
				sizes[i] += (c.min - sum) / float32(fits)
			}
			if c.max > lim {
				limits[i] = max(limits[i], sizes[i]) + (c.max-lim)/float32(fits)
			}
		}
	}
	// Then what items spanning MinContent Fr tracks ask of them, in
	// proportion to their factors, as CSS considers them all together: each
	// track grows by the most any item asks of it (in limits until then).
	if autoFr {
		for _, c := range cs {
			if c.span == 1 {
				continue
			}
			extra := c.min - gap*float32(c.span-1)
			var fr float32
			k := 0
			for i := c.start; i < c.start+c.span; i++ {
				extra -= sizes[i]
				if t := track(tracks, i); t.MinContent {
					fr += t.V
					k++
				}
			}
			if k == 0 || extra <= 0 {
				continue
			}
			// By their factors, and where they add up to less than 1,
			// the rest equally.
			for i := c.start; i < c.start+c.span; i++ {
				if t := track(tracks, i); t.MinContent {
					limits[i] = max(limits[i], extra*(t.V/max(fr, 1)+max(1-fr, 0)/float32(k)))
				}
			}
		}
		for i := range n {
			if track(tracks, i).MinContent {
				sizes[i] += limits[i]
				limits[i] = 0
			}
		}
	}
	var frSum float32
	floors := false // Fr tracks with a minimum
	for i := range n {
		limits[i] = max(limits[i], sizes[i])
		if t := track(tracks, i); t.Kind == Fr {
			frSum += t.V
			floors = floors || sizes[i] > 0
		}
	}
	gaps := gap * float32(max(n-1, 0))
	if !finite(avail) {
		// As large as the content asks: FitContent tracks at their limits,
		// Fr tracks by the largest share any item asks, or that any of
		// their minimums is, as CSS finds the size of an fr without room
		// known.
		var unit float32
		for _, c := range cs {
			var fr, other float32
			for i := c.start; i < c.start+c.span; i++ {
				if t := track(tracks, i); t.Kind == Fr {
					fr += t.V
				} else {
					other += limits[i]
				}
			}
			if fr > 0 {
				unit = max(unit, (c.max-other-gap*float32(c.span-1))/fr)
			}
		}
		for i := 0; floors && i < n; i++ {
			if t := track(tracks, i); t.Kind == Fr {
				unit = max(unit, sizes[i]/max(t.V, 1))
			}
		}
		for i := range n {
			if t := track(tracks, i); t.Kind == Fr {
				sizes[i] = max(sizes[i], unit*t.V)
			} else {
				sizes[i] = limits[i]
			}
		}
		return
	}
	// FitContent tracks grow to their limits with the room there is,
	// equally.
	free := avail - gaps
	for i := range n {
		free -= sizes[i]
	}
	for free > 0.01 {
		growing := 0
		for i := range n {
			if track(tracks, i).Kind == Fit && sizes[i] < limits[i] {
				growing++
			}
		}
		if growing == 0 {
			break
		}
		share := free / float32(growing)
		for i := range n {
			if track(tracks, i).Kind == Fit && sizes[i] < limits[i] {
				d := min(share, limits[i]-sizes[i])
				sizes[i] += d
				free -= d
			}
		}
	}
	free = max(free, 0)
	if frSum > 0 {
		unit := free / max(frSum, 1)
		if floors {
			unit = frSize(tracks, n, avail-gaps, sizes)
		}
		for i := range n {
			if t := track(tracks, i); t.Kind == Fr {
				sizes[i] = max(sizes[i], unit*t.V)
			}
		}
		return
	}
	if stretch && free > 0 {
		fits := 0
		for i := range n {
			if track(tracks, i).Kind == Fit {
				fits++
			}
		}
		for i := range n {
			if fits > 0 && track(tracks, i).Kind == Fit {
				sizes[i] += free / float32(fits)
			}
		}
	}
}
