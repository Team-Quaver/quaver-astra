package editor

import (
	"sort"

	"github.com/egoist/mygo/internal/diff"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// diffBridgeWidth is the width in DIPs of the column a split view leaves
// between its sides when Connectors is set: the bands joining each change
// of the old side to its place on the new one are drawn in it.
const diffBridgeWidth = 56

// gapW is the width of what lies between the sides: 1 DIP for the line,
// or the bridge.
func (s *diffSplit) gapW() float32 {
	if s.gap < 1 {
		return 1
	}
	return s.gap
}

// bridgeGap is the gap the options ask for between the sides.
func (d *DiffState) bridgeGap() float32 {
	if d.unaligned() {
		return diffBridgeWidth
	}
	return 1
}

// unaligned reports whether the sides of the split view are laid out as an
// IDE's diff does, each as high as its own lines, with the bands between
// them: Connectors in a split layout. The sides scroll together by the
// same distance, the bands following their lines.
func (d *DiffState) unaligned() bool { return d.Connectors && d.Layout == DiffSplit }

// sideSpan returns the top and the bottom, in the content of h, of the
// lines a0 up to a1 of a side with the blocks under the last, as
// annotations, and whether it has any. A side with none has a point, where
// the lines would go: the top of the line after, or the bottom of the last.
func sideSpan(h *heights, a0, a1 int) (top, bot float64, ok bool) {
	if a1 > a0 && a0 >= 0 && a0 < h.n {
		a1 = min(a1, h.n)
		return h.geometry(a0).rows, h.geometry(a1 - 1).bottom, true
	}
	var y float64
	switch {
	case h.n == 0:
	case a0 >= h.n:
		y = h.geometry(h.n - 1).below
	default:
		y = h.geometry(a0).rows
	}
	return y, y, false
}

// paintBridge paints in r, the column between the sides, a band for each
// change in view from the lines it spans on the old side to those it
// spans on the new, easing from one height to the other: a wedge for lines
// added or deleted, whose other end is a point, blue for lines modified.
func (d *DiffState) paintBridge(p *ui.Painter, r ui.Rect) {
	ed0, ed1 := &d.eds[0], &d.eds[1]
	if ed0.theme == nil || ed1.theme == nil {
		return
	}
	dc := ed0.theme.diff(isDark(ed0.theme.Background))
	hOld, hNew := &ed0.view.heights, &ed1.view.heights
	originO, originN := float64(r.Y)-ed0.scrollY, float64(r.Y)-ed1.scrollY
	xl, xr := r.X, r.X+r.W
	p.Clip(r, 0, func() {
		for _, h := range d.model.hunks {
			ot, ob, okO := sideSpan(hOld, h.A0, h.A1)
			nt, nb, okN := sideSpan(hNew, h.B0, h.B1)
			if !okO && !okN {
				continue
			}
			yl0, yl1 := float32(originO+ot), float32(originO+ob)
			yr0, yr1 := float32(originN+nt), float32(originN+nb)
			if max(yl1, yr1) < r.Y || min(yl0, yr0) > r.Y+r.H {
				continue
			}
			// One color for the change, that the lines on both sides are
			// tinted with, so the band reads as one with them.
			col := dc.modified
			switch {
			case !okO:
				col = dc.added
			case !okN:
				col = dc.deleted
			}
			// The edges ease from one side's height to the other's: a
			// smoothstep, as points, which fill alike where they are flat.
			var fill ui.Path
			const steps = 24
			at := func(i int) float32 { return xl + (xr-xl)*float32(i)/steps }
			ease := func(i int, from, to float32) float32 {
				u := float32(i) / steps
				return from + (to-from)*u*u*(3-2*u)
			}
			fill.MoveTo(xl, yl0)
			for i := 1; i <= steps; i++ {
				fill.LineTo(at(i), ease(i, yl0, yr0))
			}
			for i := steps; i >= 0; i-- {
				fill.LineTo(at(i), ease(i, yl1, yr1))
			}
			fill.Close()
			line, _ := bridgeTints(ed0.theme, col)
			p.FillPath(&fill, line)
		}
	})
}

// bridgeTints returns the tints of a changed line's background and gutter
// in color, as the diff's added and deleted lines have theirs.
func bridgeTints(ct *Theme, color style.Color) (line, gutter style.Color) {
	l, g := float32(0.12), float32(0.09)
	if isDark(ct.Background) {
		l, g = 0.2, 0.15
	}
	bg := ct.baseBackground()
	return ct.tint(mixLab(bg, color, l)), ct.tint(mixLab(bg, color, g))
}

// edges marks line with the lines across where the other side has lines of
// a change this side lacks: above it, where they would go before it, or
// below it, for those after the last line. The band between the sides
// leads to them.
func (s *diffSide) edges(st *lineLook, line int, ed *editor) {
	hs := s.d.model.hunks
	dc := s.colors(ed)
	color, start, end := dc.added, func(h *diff.Hunk) int { return h.A0 }, func(h *diff.Hunk) int { return h.A1 }
	// The lines shown: a text with a final newline has no line after it.
	n := s.d.shownLines(ed.view.text, s.old)
	if !s.old {
		color, start, end = dc.deleted, func(h *diff.Hunk) int { return h.B0 }, func(h *diff.Hunk) int { return h.B1 }
	}
	// The hunks are in order on both sides: the first at or after line.
	i := sort.Search(len(hs), func(i int) bool { return start(&hs[i]) >= line })
	for ; i < len(hs) && start(&hs[i]) == line; i++ {
		if end(&hs[i]) == line {
			st.edgeTop = color
		}
	}
	if line == n-1 {
		for i := sort.Search(len(hs), func(i int) bool { return start(&hs[i]) >= n }); i < len(hs); i++ {
			if end(&hs[i]) == start(&hs[i]) {
				st.edgeBottom = color
			}
		}
	}
}

// bridgeKey is what the bridge between the sides painted of.
type bridgeKey struct {
	on         bool
	y0, y1     float64
	h0, h1     float64
	h          float32
	blocks     int
	version    uint64
	background style.Color
	// transparent is Theme.Transparent.
	transparent bool
}

// mountBridge makes the column between the sides of a split view where
// the bands of Connectors are painted, under the line between them.
func (d *DiffState) mountBridge() ui.Element {
	return ui.Box().Draw(func(p *ui.Painter, r ui.Rect) {
		if !d.unaligned() {
			return
		}
		if ct := d.eds[1].theme; ct != nil {
			if !ct.Transparent {
				bg := ct.Background
				if bg.A == 0 {
					bg = p.Theme().Background
				}
				p.Fill(r, bg, 0)
			}
		} else {
			p.Fill(r, p.Theme().Background, 0)
		}
		d.paintBridge(p, r)
	})
}

// placeBridge has the bridge between the sides paint again when the bands
// it shows moved.
func (d *DiffState) placeBridge() {
	if d.Layout == DiffUnified || !d.bridge.Valid() {
		return
	}
	ed0, ed1 := &d.eds[0], &d.eds[1]
	k := bridgeKey{on: d.unaligned(), h: d.height, blocks: d.blocksV}
	if k.on && ed1.theme != nil {
		k.y0, k.y1 = ed0.scrollY, ed1.scrollY
		k.h0, k.h1 = ed0.view.heights.total(), ed1.view.heights.total()
		k.version = uint64(d.model.version)
		k.background, k.transparent = ed1.theme.Background, ed1.theme.Transparent
	}
	if k != d.bridged {
		d.bridged = k
		d.bridge.Repaint()
	}
	if d.bridgeOn != nil {
		d.bridgeOn.Set(k.on)
	}
}
