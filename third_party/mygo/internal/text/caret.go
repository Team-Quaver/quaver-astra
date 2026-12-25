package text

import (
	"slices"
	"sort"
)

// Affinity chooses the preceding or following logical text at a boundary.
// The two edges can occupy different positions in bidi text or at a wrap.
type Affinity uint8

const (
	Downstream Affinity = iota
	Upstream
)

type CaretPosition struct {
	Index    int
	Affinity Affinity
}

type Range struct{ Start, End int }

// Hit testing scans every stop, while movement near an edge can find
// its next stop quickly. Their linear-search cutoffs differ.
const (
	indexedHitStops  = 6
	indexedMoveStops = 8
)

type caretStop struct {
	index    int
	x        float32
	affinity Affinity
	// arrival is the visual direction (-1, 0, or 1) from which this edge is reached.
	arrival int8
}

func (s caretStop) position() CaretPosition {
	return CaretPosition{Index: s.index, Affinity: s.affinity}
}

func (l *Layout) visualStops(li int) []caretStop {
	line := &l.Lines[li]
	if line.caret != nil && line.caret.stops != nil {
		return line.caret.stops
	}
	bounds := l.graphemeStarts()
	// Per-offset flags for [line.Start, line.End]: bit 0 marks grapheme
	// boundaries (avoiding per-glyph binary searches in bounds), bit 1 marks
	// offsets emitted by the glyph scan (avoiding rescanning stops below).
	const (
		stopBound uint8 = 1 << iota
		stopSeen
	)
	// A short line needs no heap allocation for these temporary flags.
	n := line.End - line.Start + 1
	var local [64]uint8
	var flags []uint8
	if n >= 0 && n <= len(local) {
		flags = local[:n]
	} else {
		flags = make([]uint8, n)
	}
	first, _ := slices.BinarySearch(bounds, line.Start)
	for k := first; k < len(bounds) && bounds[k] <= line.End; k++ {
		flags[bounds[k]-line.Start] = stopBound
	}
	carets := l.lineCarets(line)
	upstream := slices.Clone(carets)
	line.caret.upstream = upstream
	stops := make([]caretStop, 0, max(2*len(line.Glyphs), 1))
	sorted, searchable := true, true
	var prevX float32
	for i := 0; i < len(line.Glyphs); {
		c, next := l.clusterAt(line, i)
		i = next
		if c.runes <= 0 {
			continue
		}
		for k := 0; k <= c.runes; k++ {
			at := c.start + k
			inRange := at >= line.Start && at <= line.End
			if inRange {
				if flags[at-line.Start]&stopBound == 0 {
					continue
				}
			} else if _, ok := slices.BinarySearch(bounds, at); !ok {
				continue
			}
			x := c.edge(k)
			affinity, arrival := Downstream, int8(0)
			if k == 0 {
				arrival = -1
			}
			if k == c.runes {
				affinity, arrival = Upstream, 1
			}
			if c.rtl {
				arrival = -arrival
			}
			if inRange {
				if affinity == Upstream {
					upstream[at-line.Start] = x
				}
				flags[at-line.Start] |= stopSeen
			}
			if len(stops) > 0 && !(x >= prevX) {
				if x < prevX {
					sorted = false
				} else {
					searchable = false
				}
			}
			prevX = x
			stops = append(stops, caretStop{index: at, x: x, affinity: affinity, arrival: arrival})
		}
	}
	// Keep trimmed spaces and empty lines navigable too. The end of a
	// line that breaks there is its own upstream: hit there, the caret
	// stays on the line rather than going to the start of the next.
	soft := li+1 < len(l.Lines) && l.Lines[li+1].Start == line.End
	for k := first; k < len(bounds) && bounds[k] <= line.End; k++ {
		at := bounds[k]
		if flags[at-line.Start]&stopSeen == 0 {
			affinity := Downstream
			if at == line.End && soft && at > line.Start {
				affinity = Upstream
			}
			x := carets[at-line.Start]
			if len(stops) > 0 && !(x >= prevX) {
				if x < prevX {
					sorted = false
				} else {
					searchable = false
				}
			}
			prevX = x
			stops = append(stops, caretStop{index: at, x: x, affinity: affinity})
		}
	}
	if len(stops) == 0 {
		stops = append(stops, caretStop{index: line.Start, x: line.X, affinity: Downstream})
	}
	if !sorted {
		slices.SortStableFunc(stops, func(a, b caretStop) int {
			if a.x < b.x {
				return -1
			}
			if a.x > b.x {
				return 1
			}
			return 0
		})
	}
	line.caret.stops = stops
	// Unordered comparisons (NaNs) preserve the original sort and search.
	// Otherwise the scan or stable sort has established coordinate order.
	line.caret.indexedStops = len(stops) > indexedHitStops && searchable
	return stops
}

// CaretLine returns the index of the line the caret at p is drawn on: with
// Upstream affinity at a soft line break, the line that ends there.
func (l *Layout) CaretLine(p CaretPosition) int { return l.caretLine(p) }

func (l *Layout) caretLine(p CaretPosition) int {
	li := l.LineAt(p.Index)
	if p.Affinity == Upstream && li > 0 && l.Lines[li].Start == p.Index && l.Lines[li-1].End == p.Index {
		li--
	}
	return li
}

// CaretAt preserves affinity at bidi boundaries and soft line breaks.
func (l *Layout) CaretAt(p CaretPosition) (x, y, h float32) {
	if len(l.Lines) == 0 {
		return 0, 0, 0
	}
	p.Index = max(0, min(p.Index, len(l.Runes)))
	li := l.caretLine(p)
	l.visualStops(li)
	line := &l.Lines[li]
	return line.caretX(p), line.Y, line.Height
}

func (line *Line) caretX(p CaretPosition) float32 {
	lc := line.caret
	i := max(0, min(p.Index-line.Start, len(lc.carets)-1))
	if p.Affinity == Upstream {
		return lc.upstream[i]
	}
	return lc.carets[i]
}

// PositionAt hit-tests whole graphemes, retaining the visual edge chosen.
func (l *Layout) PositionAt(x, y float32) CaretPosition {
	if len(l.Lines) == 0 {
		return CaretPosition{}
	}
	li := len(l.Lines) - 1
	for i := range l.Lines {
		if y < l.Lines[i].Y+l.Lines[i].Height {
			li = i
			break
		}
	}
	stops := l.visualStops(li)
	// A non-finite query retains the linear scan's comparison behavior.
	if l.Lines[li].caret.indexedStops && x-x == 0 {
		return nearestStop(stops, x)
	}
	best := stops[0]
	distance := abs(best.x - x)
	for _, s := range stops[1:] {
		d := abs(s.x - x)
		// Affinity breaks ties at one offset, not across offsets sharing
		// an edge, such as the positions before and after a trimmed space.
		if d < distance || d == distance && s.index == best.index && s.affinity == Downstream {
			best, distance = s, d
		}
	}
	return best.position()
}

// nearestStop finds the nearest distance on either side of x, then
// starts at the first stop tied at that distance (including rounding
// ties), just as PositionAt's linear scan does.
func nearestStop(stops []caretStop, x float32) CaretPosition {
	at := sort.Search(len(stops), func(i int) bool { return stops[i].x >= x })
	distance := float32(0)
	if at == len(stops) {
		distance = abs(stops[at-1].x - x)
	} else {
		distance = abs(stops[at].x - x)
		if at > 0 {
			distance = min(distance, abs(stops[at-1].x-x))
		}
	}
	first := at
	if first > 0 && abs(stops[first-1].x-x) == distance {
		first--
		if first > 0 && abs(stops[first-1].x-x) == distance {
			first = sort.Search(first, func(i int) bool { return abs(stops[i].x-x) <= distance })
		}
	}
	best := stops[first]
	if best.affinity == Downstream {
		return best.position()
	}
	for i := first + 1; i < len(stops) && abs(stops[i].x-x) == distance; i++ {
		s := stops[i]
		if s.index == best.index && s.affinity == Downstream {
			return s.position()
		}
	}
	return best.position()
}

func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func arriving(stops []caretStop, x float32, direction int) CaretPosition {
	var p CaretPosition
	for _, s := range stops {
		// Native runs can disagree by a few float32 rounding bits at their
		// shared edge, especially when fallback fonts precede a bidi run.
		if abs(s.x-x) > 0.01 {
			continue
		}
		p = s.position()
		if int(s.arrival) == direction {
			return p
		}
	}
	return p
}

// arrivingAt searches backwards from a known target stop only when
// nearby coordinates may share the arrival edge, preserving scan order.
// Compare the rounded distance, rather than a rounded x±tolerance.
func arrivingAt(stops []caretStop, at, direction int, indexed bool) CaretPosition {
	x := stops[at].x
	if !indexed || x-x != 0 {
		return arriving(stops, x, direction)
	}
	first := at
	if first > 0 && abs(stops[first-1].x-x) <= 0.01 {
		first--
		if first > 0 && abs(stops[first-1].x-x) <= 0.01 {
			first = sort.Search(first, func(i int) bool {
				return abs(stops[i].x-x) <= 0.01
			})
		}
	}
	var p CaretPosition
	for _, s := range stops[first:] {
		if abs(s.x-x) > 0.01 {
			break
		}
		p = s.position()
		if int(s.arrival) == direction {
			break
		}
	}
	return p
}

// MoveCaret advances one visual grapheme, preserving the edge arrived at.
func (l *Layout) MoveCaret(p CaretPosition, direction int) CaretPosition {
	if len(l.Lines) == 0 || direction == 0 {
		return p
	}
	if direction < 0 {
		direction = -1
	} else {
		direction = 1
	}
	li := l.caretLine(p)
	var x float32
	// The out-of-range case retains CaretAt's clamping and line choice.
	if p.Index < 0 || p.Index > len(l.Runes) {
		x, _, _ = l.CaretAt(p)
	}
	stops := l.visualStops(li)
	if p.Index >= 0 && p.Index <= len(l.Runes) {
		x = l.Lines[li].caretX(p)
	}
	// A rightward move at the beginning can already finish both scans
	// within the first few stops. Leave that path linear.
	if len(stops) > indexedMoveStops && l.Lines[li].caret.indexedStops && x-x == 0 &&
		(direction < 0 || x+0.001 >= stops[indexedMoveStops].x) {
		i := 0
		if direction > 0 {
			i = sort.Search(len(stops), func(i int) bool { return stops[i].x > x+0.001 })
		} else {
			i = sort.Search(len(stops), func(i int) bool { return stops[i].x >= x-0.001 }) - 1
		}
		if i >= 0 && i < len(stops) {
			return arrivingAt(stops, i, direction, true)
		}
	} else if direction > 0 {
		for _, s := range stops {
			if s.x > x+0.001 {
				return arriving(stops, s.x, direction)
			}
		}
	} else {
		for i := len(stops) - 1; i >= 0; i-- {
			if stops[i].x < x-0.001 {
				return arriving(stops, stops[i].x, direction)
			}
		}
	}
	next := li + direction
	if l.Lines[li].RTL {
		next = li - direction
	}
	if next < 0 || next >= len(l.Lines) {
		return p
	}
	stops = l.visualStops(next)
	i := 0
	if direction < 0 {
		i = len(stops) - 1
	}
	return arrivingAt(stops, i, direction, len(stops) > indexedMoveStops && l.Lines[next].caret.indexedStops)
}

// SelectionRanges returns logical ranges covered by a visual gesture.
// A gesture through mixed-direction text can cover discontiguous ranges.
func (l *Layout) SelectionRanges(a, b CaretPosition) []Range {
	if len(l.Lines) == 0 {
		return nil
	}
	ai, bi := l.caretLine(a), l.caretLine(b)
	ax, _, _ := l.CaretAt(a)
	bx, _, _ := l.CaretAt(b)
	aPos := a
	if ai > bi {
		ai, bi, ax, bx, aPos = bi, ai, bx, ax, b
	}
	var ranges []Range
	for li := ai; li <= bi; li++ {
		line := &l.Lines[li]
		lo, hi := line.X, line.X+line.Width
		if ai == bi {
			lo, hi = min(ax, bx), max(ax, bx)
		} else {
			if li == ai {
				if line.RTL {
					hi = ax
				} else {
					lo = ax
				}
			}
			if li == bi {
				if line.RTL {
					lo = bx
				} else {
					hi = bx
				}
			}
		}
		l.visualStops(li)
		bounds := l.graphemeStarts()
		first, _ := slices.BinarySearch(bounds, line.Start)
		for k := first; k+1 < len(bounds) && bounds[k] < line.End; k++ {
			start, end := bounds[k], bounds[k+1]
			if start < line.Start || end > line.End {
				continue
			}
			x0, _, _ := l.CaretAt(CaretPosition{start, Downstream})
			x1, _, _ := l.CaretAt(CaretPosition{end, Upstream})
			left, right := min(x0, x1), max(x0, x1)
			if right > left && left >= lo-0.01 && right <= hi+0.01 {
				ranges = append(ranges, Range{start, end})
			}
		}
		if li < bi && li+1 < len(l.Lines) {
			trim := line.End
			if !l.Params.KeepSpaces {
				for trim > line.Start && hangs(l.Runes[trim-1]) {
					trim--
				}
			}
			if li == ai && aPos.Index > trim && aPos.Index <= line.End {
				trim = aPos.Index
			}
			if trim < l.Lines[li+1].Start {
				ranges = append(ranges, Range{trim, l.Lines[li+1].Start})
			}
		}
	}
	slices.SortFunc(ranges, func(a, b Range) int { return a.Start - b.Start })
	out := ranges[:0]
	for _, r := range ranges {
		if n := len(out); n > 0 && out[n-1].End >= r.Start {
			out[n-1].End = max(out[n-1].End, r.End)
		} else {
			out = append(out, r)
		}
	}
	return out
}

// graphemeStarts returns the start of every grapheme of the text, then
// len(Runes), finding them once.
func (l *Layout) graphemeStarts() []int {
	ex := l.getExtra()
	if ex.boundaries == nil {
		var b Boundaries
		b.Reset(l.Runes)
		ex.boundaries = b.GraphemeOffsets()
	}
	return ex.boundaries
}

// PreviousBoundary returns the grapheme boundary before rune index, 0 at
// the start, and NextBoundary the one after it, len(Runes) at the end:
// where a custom text control's Backspace and Delete stop, or its caret
// moves in the text's order, never inside a cluster of runes.
func (l *Layout) PreviousBoundary(index int) int {
	b := l.graphemeStarts()
	i, _ := slices.BinarySearch(b, index)
	if i == 0 {
		return 0
	}
	return b[i-1]
}

// NextBoundary returns the grapheme boundary after rune index (see
// PreviousBoundary).
func (l *Layout) NextBoundary(index int) int {
	b := l.graphemeStarts()
	i, found := slices.BinarySearch(b, index)
	if found {
		i++
	}
	if i >= len(b) {
		return len(l.Runes)
	}
	return b[i]
}
