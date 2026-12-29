package ui

import (
	"github.com/egoist/mygo/internal/gridlayout"
	"github.com/egoist/mygo/style"
)

// A grid's layout (s.Columns and s.Rows) is package gridlayout's,
// which the constructors of tracks link (style.Tracks, style.Repeat,
// style.RepeatAutoFill, style.RepeatAutoFit). It lays out a window's grids
// through gridState, whose methods only it calls: an app whose styles make
// no grid links neither.

// gridState is what a window's grids lay out with, made by the first:
// stacks of the grids being laid out, a nested grid's after its parent's.
type gridState struct {
	e       *engine
	scratch gridlayout.Scratch
	grids   []gridFrame
	items   []gridlayout.Item
	kids    []nodeID
	orders  []int16
	area    []float32
	tracks  []gridlayout.Track
	// w and h are the size of the content box of the grid laid out next,
	// which its children mirror across right to left (w), and of which
	// their insets' percentages are.
	w, h float32
	// commit says whether it gives its children their boxes, rather than
	// only measures them.
	commit     bool
	lastHasOOF bool
	lastOver   bool
}

// gridFrame is a grid being laid out: its tracks from tracks on the
// stack, its children from kids.
type gridFrame struct {
	id           nodeID
	g            gridlayout.Grid
	tracks, kids int
	x0, y0       float32
	// w and h are the size of its content box, nw and nh the node's box,
	// and rtl says its children are laid out from its right.
	w, h, nw, nh     float32
	rtl              bool
	commit           bool
	hasOOF           bool
	over             bool
	parentPaintDirty bool
}

// layoutGrid lays out the children of grid id in its content box cw×ch
// (inf when unknown), and returns the size its tracks take; with commit
// it gives the children their boxes.
func (e *engine) layoutGrid(id nodeID, cw, ch float32, commit bool) (float32, float32) {
	if e.grid == nil {
		e.grid = &gridState{e: e}
	}
	e.grid.w, e.grid.h, e.grid.commit = cw, ch, commit
	return gridlayout.Layout(e.grid, uint32(id), cw, ch, commit)
}

func (g *gridState) appendTracks(l style.TrackList) []gridlayout.Track {
	n := l.Len()
	if n == 0 {
		return nil
	}
	at := len(g.tracks)
	for i := range n {
		tr := l.At(i)
		kind, v, mn, mc := tr.Spec()
		g.tracks = append(g.tracks, gridlayout.Track{
			Kind:       gridlayout.Kind(kind),
			V:          v,
			Min:        mn,
			Max:        tr.MaxSize(),
			MinContent: mc,
		})
	}
	return g.tracks[at:]
}

func (g *gridState) GridBegin(gid uint32) (*gridlayout.Grid, []gridlayout.Item, int, *gridlayout.Scratch) {
	e, id := g.e, nodeID(gid)
	s := e.style(id)
	n := &e.nodes[id]
	// Right to left, the children mirror across the content box: the first
	// column is on the right. A grid scrolling sideways does not.
	f := gridFrame{
		id: id, tracks: len(g.tracks), kids: len(g.kids),
		w: g.w, h: g.h, nw: n.w, nh: n.h,
		rtl: g.w < inf && e.rtlAt(id), commit: g.commit,
	}
	defJustify := gridlayout.Align(s.JustifyItems)
	defAlign := gridlayout.Align(s.Align)
	hasGroups := false
	nodes := e.nodes
	for raw := n.first; raw != 0; raw = nodes[raw].next {
		if nodes[raw].kind == kindGroup {
			hasGroups = true
			break
		}
	}
	hasOrder := false
	metas := e.styles.meta
	styles := e.styles.list
	var c nodeID
	if hasGroups {
		c = e.firstKid(id)
	} else {
		c = n.first
	}
	for c != 0 {
		var nextC nodeID
		if hasGroups {
			nextC = e.nextKid(c, id)
		} else {
			nextC = nodes[c].next
		}
		cn := &nodes[c]
		if !hasGroups && skipInFlow(cn.flags) {
			c = nextC
			continue
		}
		slot := cn.rstyle & styleSlotMask
		cm := &metas[slot]
		if cm.flags&lmOutOfFlow != 0 {
			f.hasOOF = true
			c = nextC
			continue
		}
		var it gridlayout.Item
		var ord int16
		if cm.extra&lmeGridItem == 0 && cm.flags&(lmHasAutoMargin|lmHasOrder) == 0 {
			it.Justify = defJustify
			it.Align = defAlign
		} else {
			cs := &styles[slot]
			it = gridlayout.Item{
				Col: max(int(cs.ColumnStart), 0), Row: max(int(cs.RowStart), 0),
				ColSpan: int(cs.ColumnSpan), RowSpan: int(cs.RowSpan),
				Justify: gridlayout.Align(cs.JustifySelf), Align: gridlayout.Align(cs.AlignSelf),
			}
			if it.Justify == 0 {
				it.Justify = defJustify
			}
			if it.Align == 0 {
				it.Align = defAlign
			}
			if cm.flags&lmHasAutoMargin != 0 {
				m := &cs.Margin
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
			ord = cs.Order
			if ord != 0 {
				hasOrder = true
			}
		}
		if cm.flags&(lmFixedW|lmHasMinMaxW|lmHasMargin) == lmFixedW {
			it.Flags |= gridlayout.ItemFixedW
			it.FixedW = cm.w
		} else if cm.flags&(lmFixedW|lmPctW|lmIntrinsicW|lmHasMinMaxW|lmHasMargin) == 0 {
			it.Flags |= gridlayout.ItemStretchW
			it.FixedW = cm.padL + cm.padR
		}
		if cm.flags&(lmFixedH|lmHasMinMaxH|lmHasMargin) == lmFixedH {
			it.Flags |= gridlayout.ItemFixedH
			it.FixedH = cm.h
		} else if cm.flags&(lmFixedH|lmPctH|lmIntrinsicH|lmHasMinMaxH|lmHasMargin|lmHasAspect) == 0 {
			it.Flags |= gridlayout.ItemStretchH
			it.FixedH = cm.padT + cm.padB
		}
		g.kids = append(g.kids, c)
		g.items = append(g.items, it)
		if hasOrder {
			if len(g.orders) < len(g.kids)-1 {
				need := len(g.kids) - 1
				if cap(g.orders) < need {
					g.orders = append(g.orders, make([]int16, need-len(g.orders))...)
				} else {
					prev := len(g.orders)
					g.orders = g.orders[:need]
					clear(g.orders[prev:])
				}
			}
			g.orders = append(g.orders, ord)
		}
		c = nextC
	}
	if hasOrder && len(g.kids)-f.kids > 1 {
		kids := g.kids[f.kids:]
		items := g.items[f.kids:]
		orders := g.orders[f.kids:]
		for i := 1; i < len(kids); i++ {
			k, it, ord := kids[i], items[i], orders[i]
			j := i
			for ; j > 0 && orders[j-1] > ord; j-- {
				kids[j], items[j], orders[j] = kids[j-1], items[j-1], orders[j-1]
			}
			kids[j], items[j], orders[j] = k, it, ord
		}
	}
	cols := g.appendTracks(s.Columns)
	rows := g.appendTracks(s.Rows)
	autoCols := g.appendTracks(s.AutoColumns)
	autoRows := g.appendTracks(s.AutoRows)
	gx, gy := s.gaps()
	f.g = gridlayout.Grid{
		Cols:         cols,
		Rows:         rows,
		AutoCols:     autoCols,
		AutoRows:     autoRows,
		ColsRepeat:   gridlayout.RepeatMode(s.Columns.AutoRepeat()),
		RowsRepeat:   gridlayout.RepeatMode(s.Rows.AutoRepeat()),
		Flow:         gridlayout.Flow(s.AutoFlow),
		GapX:         gx,
		GapY:         gy,
		Justify:      gridlayout.Align(s.Justify),
		AlignContent: gridlayout.Align(s.AlignContent),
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
	if commit {
		if f.parentPaintDirty {
			g.e.markPaintFast(nodeID(id))
		}
		g.lastHasOOF = f.hasOOF
		g.lastOver = f.over
		if inspectorBuilt && g.e.insp != nil {
			g.e.insp.gridTracks(nodeID(id), f.x0, f.y0, f.w, f.rtl, r)
		}
	}
	g.grids = g.grids[:len(g.grids)-1]
	g.kids, g.items, g.tracks = g.kids[:base], g.items[:base], g.tracks[:f.tracks]
	if len(g.orders) > base {
		g.orders = g.orders[:base]
	}
	if len(g.area) > base {
		g.area = g.area[:base]
	}
}

func (g *gridState) GridIntrinsic(k int) (least, most float32) {
	e, c := g.e, g.kids[k]
	cm := e.meta(c)
	if cm.flags&(lmFixedW|lmHasMinMaxW|lmHasMargin|lmPctW) == lmFixedW {
		return cm.w, cm.w
	}
	cs := e.style(c)
	mx, _, _, _ := gridMargins(cs)
	if cm.flags&lmPctW != 0 {
		// A percentage is of the cell the tracks make: until they are sized
		// it is as wide as its content.
		w := e.measureWidth(c, inf) + mx
		return w, w
	}
	if cm.flags&lmHasAspect != 0 || (e.ext[c] != nil && e.measurer(c) != nil) {
		most := e.fitWidth(c, inf, inf)
		least := most
		if cm.flags&lmPctW == 0 {
			least = e.fitWidth(c, 0, inf)
		}
		return least + mx, most + mx
	}
	hi, lo := e.intrinsicPair(c)
	if cm.flags&lmHasMinMaxW != 0 {
		// Re-clamp with 0 available for percentage min/max if needed.
		lo = e.fitWidth(c, 0, 0)
	}
	return lo + mx, hi + mx
}

// The sizes the methods below take and return are of the items' margin
// boxes: their boxes with their margins.

func (g *gridState) GridWidth(k int, w float32, stretch bool) float32 {
	e, c := g.e, g.kids[k]
	if len(g.area) <= k {
		if cap(g.area) <= k {
			grown := make([]float32, k+1, max(cap(g.area)*2, k+1))
			copy(grown, g.area)
			g.area = grown
		} else {
			g.area = g.area[:k+1]
		}
	}
	g.area[k] = w
	cm := e.meta(c)
	if cm.flags&(lmFixedW|lmHasMinMaxW|lmHasMargin) == lmFixedW {
		return cm.w
	}
	if cm.flags&(lmFixedW|lmPctW|lmIntrinsicW|lmHasMinMaxW|lmHasMargin) == 0 && stretch {
		return max(w, cm.padL+cm.padR)
	}
	cs := e.style(c)
	mx, _, _, _ := gridMargins(cs)
	room := max(w-mx, 0)
	if _, set := cs.Width.Resolve(w); stretch && !set && !cs.Width.IsIntrinsic() {
		return e.clampWFor(c, cs, room, w) + mx
	}
	v := e.measureWidth(c, room)
	return v + mx
}

func (g *gridState) GridHeight(k int, w, ah float32, stretch bool) float32 {
	e, c := g.e, g.kids[k]
	cm := e.meta(c)
	if cm.flags&(lmFixedH|lmHasMinMaxH|lmHasMargin) == lmFixedH {
		return cm.h
	}
	if cm.flags&(lmFixedH|lmPctH|lmIntrinsicH|lmHasMinMaxH|lmHasMargin|lmHasAspect) == 0 && stretch && ah < inf {
		return max(ah, cm.padT+cm.padB)
	}
	cs := e.style(c)
	mx, my, _, _ := gridMargins(cs)
	room := ah
	if ah < inf {
		room = max(ah-my, 0)
	}
	if _, set := cs.Height.Resolve(ah); stretch && !set && !cs.Height.IsIntrinsic() && ah < inf && cs.AspectRatio == 0 {
		return e.clampHFor(c, cs, room, max(w-mx, 0), ah) + my
	}
	if _, set := cs.Width.Resolve(1); set {
		// Its width is a percentage of its cell, or its own.
		aw := w
		if k < len(g.area) && g.area[k] > 0 {
			aw = g.area[k]
		}
		_, v := e.measure(c, max(aw-mx, 0), room)
		return v + my
	}
	// Its width is the one GridWidth gave it, stretched to its cell or
	// fitting its content: its height is at that width.
	return e.heightAt(c, max(w-mx, 0), room) + my
}

func (g *gridState) GridArrangeAll(base int, boxes []gridlayout.Box) {
	fIdx := len(g.grids) - 1
	f := &g.grids[fIdx]
	e := g.e
	gid := f.id
	rtl := f.rtl
	x0, y0, fw, fh, nw, nh := f.x0, f.y0, f.w, f.h, f.nw, f.nh
	nodes := e.nodes
	metas := e.styles.meta
	ext := e.ext
	noMotion := e.motion == nil
	noAccessPaint := !e.access && !e.painting
	over := f.over
	parentPaintDirty := f.parentPaintDirty
	for i := range boxes {
		b := boxes[i]
		x, y, w, h := b.X, b.Y, b.W, b.H
		if rtl {
			x = fw - x - w
		}
		c := g.kids[base+i]
		kn := &nodes[c]
		cm := &metas[kn.rstyle&styleSlotMask]
		if cm.flags&(lmHasMargin|lmRelative) == 0 {
			px, py := x0+x, y0+y
			if kn.parent == gid && kn.kind == kindBox && kn.first == 0 && kn.flags&(flagVirtual|flagMoving|flagEntering|flagPosed) == 0 &&
				ext[c] == nil && cm.flags&(lmGrid|lmScrollX|lmScrollY) == 0 && noMotion {
				posChanged := !kn.laid || kn.x != px || kn.y != py
				sizeChanged := !kn.laid || kn.w != w || kn.h != h
				if posChanged || sizeChanged {
					e.stats.Arranged++
					e.moved++
					kn.x, kn.y, kn.w, kn.h, kn.laid, kn.deferred = px, py, w, h, true, false
					kn.dirty &^= dirtyLayout | dirtyLayout<<16
					kn.dirtyKid = 0
					kn.flags &^= flagOverflows
					kn.tight = false
					if noAccessPaint {
						kn.dirty |= dirtyPaint
						e.paintDirty = paintDirtyMany
					} else {
						e.mark(c, dirtyPaint)
					}
					parentPaintDirty = true
				} else if layoutDirty(kn) || kn.deferred {
					e.stats.Arranged++
					kn.deferred = false
					kn.dirty &^= dirtyLayout | dirtyLayout<<16
					kn.dirtyKid = 0
					kn.flags &^= flagOverflows
					kn.tight = false
				} else {
					kn.tight = false
				}
				if px < 0 || py < 0 || px+w > nw || py+h > nh {
					over = true
				}
				continue
			}
			e.place(c, px, py)
			e.arrange(c, w, h)
			nodes = e.nodes
			metas = e.styles.meta
			ext = e.ext
			kn = &nodes[c]
			kn.tight = false
			if px < 0 || py < 0 || px+w > nw || py+h > nh || kn.flags&(flagOverflows|flagPosed|flagMoving) != 0 {
				over = true
			}
			continue
		}
		cs := e.style(c)
		mx, my, left, top := gridMargins(cs)
		dx, dy := cs.relative(rtl, fw, fh)
		px, py := x0+x+left+dx, y0+y+top+dy
		cw, ch := max(w-mx, 0), max(h-my, 0)
		e.place(c, px, py)
		e.arrange(c, cw, ch)
		nodes = e.nodes
		metas = e.styles.meta
		ext = e.ext
		kn = &nodes[c]
		kn.tight = false
		if px < 0 || py < 0 || px+cw > nw || py+ch > nh || kn.flags&(flagOverflows|flagPosed|flagMoving) != 0 {
			over = true
		}
	}
	f = &g.grids[fIdx]
	f.over = over
	f.parentPaintDirty = parentPaintDirty
}

func (g *gridState) GridBaseline(k int, w, h float32) float32 {
	e, c := g.e, g.kids[k]
	mx, my, _, top := gridMargins(e.style(c))
	w, h = max(w-mx, 0), max(h-my, 0)
	// Laid out to find it: a child without text lines up its bottom.
	if n, f := e.n(c), &g.grids[len(g.grids)-1]; !f.commit && n.laid && (n.w != w || n.h != h) {
		// At another size than its grid gives it: the grid lays out again
		// to give it back, as a row does.
		e.relaid(f.id)
	}
	e.arrange(c, w, h)
	b, ok := e.baselineOf(c)
	if !ok {
		b = h
	}
	return top + b
}
