//go:build !mygo_noinspector

package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
)

// What the inspector paints over the content, in a layer of its own that
// takes no input (inspector.go): the element under the pointer in the
// tree or picked, as Chrome does, its content in blue, its padding in
// green and its border in yellow, with a label of its size; the element
// chosen outlined; and the layouts of the containers whose badge is on:
// their padding, the boxes of their children and the room between them
// hatched.

// The colors of the overlay.
var (
	inspContent = style.RGBA(111, 168, 220, 0.55)
	inspPadding = style.RGBA(147, 196, 125, 0.55)
	inspBorder  = style.RGBA(255, 229, 153, 0.66)
	inspOutline = style.RGBA(26, 115, 232, 1)
	inspGap     = style.RGBA(168, 85, 247, 0.28)
	inspGapLine = style.RGBA(168, 85, 247, 0.85)
	inspLabelBg = style.RGBA(32, 33, 36, 0.92)
)

// showsBox reports whether id is in the window with a box to outline.
func (in *inspector) showsBox(id nodeID, gen uint32) bool {
	e := in.e
	return e.alive(id, gen) && e.n(id).kind != kindGroup && e.shown(id) && !in.mine(id)
}

// litPrint fingerprints what the overlay paints: what it outlines and
// where, which it paints again when that changes.
func (in *inspector) litPrint() string {
	e := in.e
	var b strings.Builder
	box := func(id nodeID) {
		fmt.Fprint(&b, id, e.absRect(id), ";")
	}
	if in.hovered != 0 && in.showsBox(in.hovered, in.hovGen) {
		box(in.hovered)
		fmt.Fprint(&b, e.style(in.hovered).Padding, e.style(in.hovered).BorderWidth)
	}
	b.WriteByte('|')
	if id := in.selected(); id != 0 && in.showsBox(id, e.n(id).gen) {
		box(id)
	}
	b.WriteByte('|')
	for id := range in.layoutOn {
		if !in.showsBox(id, e.n(id).gen) {
			continue
		}
		box(id)
		for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
			box(c)
		}
	}
	fmt.Fprint(&b, e.width-e.dock, e.height-e.dockH)
	return b.String()
}

// paintOverlay paints over the content.
func (in *inspector) paintOverlay(p *Painter, _ Rect) {
	e := in.e
	if !in.open {
		return
	}
	p.Clip(Rect{0, 0, e.width - e.dock, e.height - e.dockH}, 0, func() {
		for id := range in.layoutOn {
			if in.showsBox(id, e.n(id).gen) {
				in.paintLayout(p, id)
			}
		}
		if id := in.selected(); id != 0 && in.showsBox(id, e.n(id).gen) && id != in.hovered {
			p.Border(e.absRect(id), inspOutline, 1, 0)
		}
		if in.hovered != 0 && in.showsBox(in.hovered, in.hovGen) {
			in.paintBoxes(p, in.hovered)
			in.paintLabel(p, in.hovered)
		}
	})
}

// ring fills what of outer is not in inner.
func ring(p *Painter, outer, inner Rect, c style.Color) {
	if outer.Empty() {
		return
	}
	if inner.Empty() {
		p.Fill(outer, c, 0)
		return
	}
	p.Fill(Rect{outer.X, outer.Y, outer.W, inner.Y - outer.Y}, c, 0)
	p.Fill(Rect{outer.X, inner.Y + inner.H, outer.W, outer.Y + outer.H - inner.Y - inner.H}, c, 0)
	p.Fill(Rect{outer.X, inner.Y, inner.X - outer.X, inner.H}, c, 0)
	p.Fill(Rect{inner.X + inner.W, inner.Y, outer.X + outer.W - inner.X - inner.W, inner.H}, c, 0)
}

// inset returns r less l, t, rr and b on its sides.
func inset(r Rect, l, t, rr, b float32) Rect {
	return Rect{r.X + l, r.Y + t, max(r.W-l-rr, 0), max(r.H-t-b, 0)}
}

// paintBoxes paints id's border, padding and content.
func (in *inspector) paintBoxes(p *Painter, id nodeID) {
	e := in.e
	r := e.absRect(id)
	st := e.style(id)
	bw := st.BorderWidth
	pb := inset(r, bw, bw, bw, bw)
	cb := inset(pb, st.Padding.Left, st.Padding.Top, st.Padding.Right, st.Padding.Bottom)
	ring(p, r, pb, inspBorder)
	ring(p, pb, cb, inspPadding)
	p.Fill(cb, inspContent, 0)
}

// paintLabel paints the tag and size of id beside it.
func (in *inspector) paintLabel(p *Painter, id nodeID) {
	e := in.e
	r := e.absRect(id)
	s := in.tagOf(id) + "  " + fmtNum(r.W) + " × " + fmtNum(r.H)
	l := p.ShapeText(s, style.FontSize(11), inf)
	if l == nil {
		return
	}
	w, h := l.Width+12, l.Height+6
	x := max(min(r.X, e.width-e.dock-w-2), 2)
	y := r.Y + r.H + 4
	if y+h > e.height-e.dockH {
		y = max(r.Y-h-4, 2)
	}
	p.Fill(Rect{x, y, w, h}, inspLabelBg, 3)
	p.Text(l, x+6, y+3, style.RGB(255, 255, 255))
}

// paintLayout paints the layout of the container id: its padding, its
// children's boxes or a grid's tracks, and the room between them.
func (in *inspector) paintLayout(p *Painter, id nodeID) {
	e := in.e
	r := e.absRect(id)
	st := e.style(id)
	cb := contentBox(r, st)
	bw := st.BorderWidth
	ring(p, inset(r, bw, bw, bw, bw), cb, inspPadding.Alpha(0.6))
	p.Border(cb, inspGapLine, 1, 0)
	if t := in.gridOf(id); t != nil {
		in.paintTracks(p, id, r, cb, t)
		return
	}
	for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
		if !e.style(c).outOfFlow() {
			p.Border(e.absRect(c), inspGapLine, 1, 0)
		}
	}
	for _, g := range in.layoutRoom(id) {
		hatch(p, g)
	}
}

// contentBox returns the content box of the box r styled st.
func contentBox(r Rect, st *cstyle) Rect {
	bw := st.BorderWidth
	return inset(r, bw+st.Padding.Left, bw+st.Padding.Top, bw+st.Padding.Right, bw+st.Padding.Bottom)
}

// gridOf returns where the tracks of grid id went, nil when it is no grid
// or told none.
func (in *inspector) gridOf(id nodeID) *inspTracks {
	if t := in.tracks[id]; t != nil && t.gen == in.e.n(id).gen && in.e.style(id).isGrid() {
		return t
	}
	return nil
}

// layoutRoom returns the room the layout of container id leaves, in the
// window, cut to its content box: a grid's gaps between its tracks, as
// tall and as wide as its content; a flex container's gaps and the free
// space its children leave along each line, and between its lines when
// they wrap, as Chrome hatches them. Its children are told by where they
// are, as the layout may reverse, wrap or mirror them, and what scrolls
// out of the container is not shown outside it.
func (in *inspector) layoutRoom(id nodeID) []Rect {
	e := in.e
	r := e.absRect(id)
	st := e.style(id)
	box := contentBox(r, st)
	var room []Rect
	if t := in.gridOf(id); t != nil {
		for i := 1; i < len(t.cols); i++ {
			a, b := t.cols[i-1], t.cols[i]
			room = appendRoom(room, Rect{r.X + a[0] + a[1], box.Y, b[0] - a[0] - a[1], box.H}, box)
		}
		for i := 1; i < len(t.rows); i++ {
			a, b := t.rows[i-1], t.rows[i]
			room = appendRoom(room, Rect{box.X, r.Y + a[0] + a[1], box.W, b[0] - a[0] - a[1]}, box)
		}
		return room
	}
	row := st.Direction == style.Horizontal
	wrap := st.Wrap || st.WrapReverse
	type span struct{ main, mainEnd, cross, crossEnd float32 }
	var items []span
	for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
		cs := e.style(c)
		if cs.outOfFlow() {
			continue
		}
		k := e.absRect(c)
		m := &cs.Margin
		x, y := k.X-noAuto(m.Left), k.Y-noAuto(m.Top)
		w, h := k.W+noAuto(m.Left)+noAuto(m.Right), k.H+noAuto(m.Top)+noAuto(m.Bottom)
		if row {
			items = append(items, span{x, x + w, y, y + h})
		} else {
			items = append(items, span{y, y + h, x, x + w})
		}
	}
	if len(items) == 0 {
		return nil
	}
	// The rectangle of a span of the main axis and one of the cross axis.
	rect := func(main, mainEnd, cross, crossEnd float32) Rect {
		if row {
			return Rect{main, cross, mainEnd - main, crossEnd - cross}
		}
		return Rect{cross, main, crossEnd - cross, mainEnd - main}
	}
	mainStart, mainEnd, crossStart, crossEnd := box.Y, box.Y+box.H, box.X, box.X+box.W
	if row {
		mainStart, mainEnd, crossStart, crossEnd = box.X, box.X+box.W, box.Y, box.Y+box.H
	}
	// Lines, by the cross axis: a child starting past where a line ends
	// starts the next.
	slices.SortStableFunc(items, func(a, b span) int { return cmp.Compare(a.cross, b.cross) })
	lineCrossEnd := crossStart
	for i := 0; i < len(items); {
		cross, end, j := items[i].cross, items[i].crossEnd, i+1
		for ; j < len(items) && (!wrap || items[j].cross < end); j++ {
			end = max(end, items[j].crossEnd)
		}
		// A line that does not wrap takes the container's whole cross
		// axis.
		lineStart, lineEnd := cross, end
		if !wrap {
			lineStart, lineEnd = crossStart, crossEnd
		} else if cross > lineCrossEnd {
			room = appendRoom(room, rect(mainStart, mainEnd, lineCrossEnd, cross), box)
		}
		lineCrossEnd = end
		line := items[i:j]
		slices.SortStableFunc(line, func(a, b span) int { return cmp.Compare(a.main, b.main) })
		at := mainStart
		for _, it := range line {
			room = appendRoom(room, rect(at, it.main, lineStart, lineEnd), box)
			at = max(at, it.mainEnd)
		}
		room = appendRoom(room, rect(at, mainEnd, lineStart, lineEnd), box)
		i = j
	}
	if wrap {
		room = appendRoom(room, rect(mainStart, mainEnd, lineCrossEnd, crossEnd), box)
	}
	return room
}

// appendRoom adds what of r is in box, unless it is too thin to see:
// layouts leave fractions of a DIP between children that touch.
func appendRoom(room []Rect, r, box Rect) []Rect {
	x0, y0 := max(r.X, box.X), max(r.Y, box.Y)
	x1, y1 := min(r.X+r.W, box.X+box.W), min(r.Y+r.H, box.Y+box.H)
	if x1-x0 < 0.5 || y1-y0 < 0.5 {
		return room
	}
	return append(room, Rect{x0, y0, x1 - x0, y1 - y0})
}

// hatch fills r with stripes.
func hatch(p *Painter, r Rect) {
	if r.W < 0.5 || r.H < 0.5 {
		return
	}
	p.Fill(r, inspGap, 0)
	p.Clip(r, 0, func() {
		for d := float32(0); d < r.W+r.H; d += 6 {
			p.Line(r.X+d, r.Y, r.X+d-r.H, r.Y+r.H, 1, inspGapLine)
		}
	})
}

// paintTracks paints a grid's tracks, as its layout placed them in its box
// r: the lines along their edges, numbered from 1 as ColumnStart and
// RowStart count them, and the gaps between them hatched.
func (in *inspector) paintTracks(p *Painter, id nodeID, r, cb Rect, t *inspTracks) {
	if len(t.cols) == 0 || len(t.rows) == 0 {
		return
	}
	for _, g := range in.layoutRoom(id) {
		hatch(p, g)
	}
	for i, c := range t.cols {
		x := r.X + c[0]
		p.Line(x, cb.Y, x, cb.Y+cb.H, 1, inspGapLine)
		p.Line(x+c[1], cb.Y, x+c[1], cb.Y+cb.H, 1, inspGapLine)
		n := i + 1
		if t.rtl {
			// The first column is the rightmost.
			n = len(t.cols) - i
		}
		in.lineNumber(p, n, x, cb.Y-12)
	}
	for i, rw := range t.rows {
		y := r.Y + rw[0]
		p.Line(cb.X, y, cb.X+cb.W, y, 1, inspGapLine)
		p.Line(cb.X, y+rw[1], cb.X+cb.W, y+rw[1], 1, inspGapLine)
		in.lineNumber(p, i+1, cb.X-12, y)
	}
}

// lineNumber paints the number of a grid's line at (x, y).
func (in *inspector) lineNumber(p *Painter, n int, x, y float32) {
	l := p.ShapeText(fmt.Sprint(n), style.FontSize(9), inf)
	if l == nil {
		return
	}
	p.Fill(Rect{x, y, l.Width + 4, l.Height}, inspGapLine, 2)
	p.Text(l, x+2, y, style.RGB(255, 255, 255))
}
