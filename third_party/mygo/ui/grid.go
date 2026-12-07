package ui

import (
	"github.com/egoist/mygo/internal/gridlayout"
	"github.com/egoist/mygo/style"
)

// A grid's layout (s.Columns and s.Rows) is package gridlayout's,
// which the constructors of tracks link (style.Tracks, style.Repeat). It
// lays out a window's grids through gridState, whose methods only it
// calls: an app whose styles make no grid links neither.

// gridState is what a window's grids lay out with, made by the first:
// stacks of the grids being laid out, a nested grid's after its parent's,
// and what the children of grids asked of their tracks, kept while they
// do not change.
type gridState struct {
	e       *engine
	scratch gridlayout.Scratch
	grids   []gridFrame
	items   []gridlayout.Item
	kids    []nodeID
	area    []float32
	tracks  []gridlayout.Track
	mem     map[nodeID]gridMem
	// w and h are the size of the content box of the grid laid out next,
	// which its children mirror across right to left (w), and of which
	// their insets' percentages are.
	w, h float32
}

// gridFrame is a grid being laid out: its tracks from tracks on the
// stack, its children from kids.
type gridFrame struct {
	g            gridlayout.Grid
	tracks, kids int
	x0, y0       float32
	// w and h are the size of its content box, and rtl says its children
	// are laid out from its right.
	w, h float32
	rtl  bool
}

// gridMem is what a child of a grid asked of tracks fitting their
// content: its least width and its largest, as of a layout pass, at a
// generation of its node.
type gridMem struct {
	pass, gen   uint32
	least, most float32
	has         uint8
}

// layoutGrid lays out the children of grid id in its content box cw×ch
// (inf when unknown), and returns the size its tracks take; with commit
// it gives the children their boxes.
func (e *engine) layoutGrid(id nodeID, cw, ch float32, commit bool) (float32, float32) {
	if e.grid == nil {
		e.grid = &gridState{e: e}
	}
	e.grid.w, e.grid.h = cw, ch
	return gridlayout.Layout(e.grid, uint32(id), cw, ch, commit)
}

func (g *gridState) GridBegin(gid uint32) (*gridlayout.Grid, []gridlayout.Item, int, *gridlayout.Scratch) {
	e, id := g.e, nodeID(gid)
	s := e.style(id)
	// Right to left, the children mirror across the content box: the first
	// column is on the right. A grid scrolling sideways does not.
	f := gridFrame{tracks: len(g.tracks), kids: len(g.kids), w: g.w, h: g.h, rtl: g.w < inf && e.rtlAt(id)}
	for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
		cs := e.style(c)
		if cs.outOfFlow() {
			continue
		}
		it := gridlayout.Item{
			Col: max(int(cs.ColumnStart), 0), Row: max(int(cs.RowStart), 0),
			ColSpan: int(cs.ColumnSpan), RowSpan: int(cs.RowSpan),
			Justify: gridlayout.Align(cs.JustifySelf), Align: gridlayout.Align(cs.AlignSelf),
		}
		if it.Justify == 0 {
			it.Justify = gridlayout.Align(s.JustifyItems)
		}
		if it.Align == 0 {
			it.Align = gridlayout.Align(s.Align)
		}
		if m := &cs.Margin; m.IsSet() {
			// Automatic margins take the room left in the cell, before
			// it is aligned, as CSS's: the item goes to the other side,
			// or in the middle between two. Right to left, the start is
			// at the right.
			ls, le := m.Left, m.Right
			if f.rtl {
				ls, le = le, ls
			}
			if a, ok := autoAlign(ls, le); ok {
				it.Justify = a
			}
			if a, ok := autoAlign(m.Top, m.Bottom); ok {
				it.Align = a
			}
		}
		g.kids = append(g.kids, c)
		g.items = append(g.items, it)
		g.area = append(g.area, 0)
	}
	for _, l := range [2]style.TrackList{s.Columns, s.Rows} {
		for i := range l.Len() {
			kind, v, mn, mc := l.At(i).Spec()
			g.tracks = append(g.tracks, gridlayout.Track{Kind: gridlayout.Kind(kind), V: v, Min: mn, MinContent: mc})
		}
	}
	nc := s.Columns.Len()
	gx, gy := s.gaps()
	f.g = gridlayout.Grid{
		Cols: g.tracks[f.tracks : f.tracks+nc], Rows: g.tracks[f.tracks+nc:],
		GapX: gx, GapY: gy,
		Justify: gridlayout.Align(s.Justify), AlignContent: gridlayout.Align(s.AlignContent),
	}
	f.x0, f.y0, _, _ = s.edges()
	g.grids = append(g.grids, f)
	top := &g.grids[len(g.grids)-1]
	return &top.g, g.items[f.kids:], f.kids, &g.scratch
}

// autoAlign returns where automatic margins at an item's start and end
// put it in its cell, and false where neither is automatic.
func autoAlign(start, end float32) (gridlayout.Align, bool) {
	as, ae := style.IsAutoMargin(start), style.IsAutoMargin(end)
	switch {
	case as && ae:
		return gridlayout.Align(style.Center), true
	case as:
		return gridlayout.Align(style.End), true
	case ae:
		return gridlayout.Align(style.Start), true
	}
	return 0, false
}

// gridMargins returns the margins of a child of a grid across and down,
// automatic ones none, and those at its left and top.
func gridMargins(cs *cstyle) (mx, my, left, top float32) {
	m := &cs.Margin
	if !m.IsSet() {
		return 0, 0, 0, 0
	}
	left, top = noAuto(m.Left), noAuto(m.Top)
	return left + noAuto(m.Right), top + noAuto(m.Bottom), left, top
}

func (g *gridState) GridEnd(id uint32, base int, commit bool, r gridlayout.Result) {
	f := g.grids[len(g.grids)-1]
	if inspectorBuilt && commit && g.e.insp != nil {
		g.e.insp.gridTracks(nodeID(id), f.x0, f.y0, f.w, f.rtl, r)
	}
	g.grids = g.grids[:len(g.grids)-1]
	g.kids, g.items, g.area, g.tracks = g.kids[:base], g.items[:base], g.area[:base], g.tracks[:f.tracks]
}

func (g *gridState) GridIntrinsic(k int, least bool) float32 {
	e, c := g.e, g.kids[k]
	n := e.n(c)
	if g.mem == nil {
		g.mem = map[nodeID]gridMem{}
	}
	mx, _, _, _ := gridMargins(e.style(c))
	m := g.mem[c]
	if m.gen != n.gen || layoutDirty(n) && m.pass != e.pass {
		m = gridMem{pass: e.pass, gen: n.gen}
	}
	bit := uint8(1)
	if least {
		bit = 2
	}
	if m.has&bit == 0 {
		if least {
			if _, pct := e.style(c).Width.Percent(); pct {
				// A percentage is of the cell the tracks make: until they
				// are sized it is as wide as its content.
				m.least = e.measureWidth(c, inf)
			} else {
				m.least = e.measureWidth(c, 0)
			}
		} else {
			m.most = e.measureWidth(c, inf)
		}
		m.has |= bit
		g.mem[c] = m
	}
	if least {
		return m.least + mx
	}
	return m.most + mx
}

// The sizes the methods below take and return are of the items' margin
// boxes: their boxes with their margins.

func (g *gridState) GridWidth(k int, w float32, stretch bool) float32 {
	e, c := g.e, g.kids[k]
	g.area[k] = w
	cs := e.style(c)
	mx, _, _, _ := gridMargins(cs)
	room := max(w-mx, 0)
	if _, set := cs.Width.Resolve(w); stretch && !set {
		return clampSize(room, cs.MinWidth, cs.MaxWidth, w) + mx
	}
	v := e.measureWidth(c, room)
	return v + mx
}

func (g *gridState) GridHeight(k int, w, ah float32, stretch bool) float32 {
	e, c := g.e, g.kids[k]
	cs := e.style(c)
	mx, my, _, _ := gridMargins(cs)
	room := ah
	if ah < inf {
		room = max(ah-my, 0)
	}
	if _, set := cs.Height.Resolve(ah); stretch && !set && ah < inf {
		return clampSize(room, cs.MinHeight, cs.MaxHeight, ah) + my
	}
	if _, set := cs.Width.Resolve(1); set {
		// Its width is a percentage of its cell, or its own.
		_, v := e.measure(c, max(g.area[k]-mx, 0), room)
		return v + my
	}
	// Its width is the one GridWidth gave it, stretched to its cell or
	// fitting its content: its height is at that width. Measured again to
	// fit, a column whose children are as wide as a share of it, as an
	// image of an aspect ratio a share of its width, would be as narrow as
	// nothing, and as high.
	return e.heightAt(c, max(w-mx, 0), room) + my
}

func (g *gridState) GridArrange(k int, x, y, w, h float32) {
	f := &g.grids[len(g.grids)-1]
	c := g.kids[k]
	if f.rtl {
		x = f.w - x - w
	}
	cs := g.e.style(c)
	mx, my, left, top := gridMargins(cs)
	dx, dy := cs.relative(f.rtl, f.w, f.h)
	g.e.place(c, f.x0+x+left+dx, f.y0+y+top+dy)
	g.e.arrange(c, max(w-mx, 0), max(h-my, 0))
}

func (g *gridState) GridBaseline(k int, w, h float32) float32 {
	e, c := g.e, g.kids[k]
	mx, my, _, top := gridMargins(e.style(c))
	w, h = max(w-mx, 0), max(h-my, 0)
	// Laid out to find it: a child without text lines up its bottom.
	e.arrange(c, w, h)
	b, ok := e.baselineOf(c)
	if !ok {
		b = h
	}
	return top + b
}
