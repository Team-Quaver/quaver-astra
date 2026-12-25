package editor

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// GutterIcon is the shape of a GutterMark.
type GutterIcon uint8

const (
	// GutterDot is a plain dot, as of a breakpoint.
	GutterDot GutterIcon = iota
	// GutterError is a disc with a cross, as of an error.
	GutterError
	// GutterWarning is a triangle with an exclamation mark.
	GutterWarning
	// GutterInfo is a disc with an i, as of information.
	GutterInfo
	// GutterBookmark is a ribbon, as of a bookmark. It shares the icon
	// column with the others: beside one on its line it is a small dot.
	GutterBookmark
)

// markKinds reports whether the gutter has bookmarks and icons of the
// other kinds.
func (ed *editor) markKinds() (bookmark, other bool) {
	for _, ms := range [2][]GutterMark{ed.o.gutterMarks, ed.o.outerMarks} {
		for _, m := range ms {
			switch m.Icon {
			case GutterDot:
			case GutterBookmark:
				bookmark = true
			default:
				other = true
			}
		}
	}
	return bookmark, other
}

// markWidth is the width of the gutter's icon column: a little under a line
// tall, as the icons are, wider when a bookmark can sit beside another icon;
// GutterMarkColumn, or a hint that is an icon, keeps it with no icon set.
func (ed *editor) markWidth() float32 {
	bookmark, other := ed.markKinds()
	switch {
	case bookmark && other:
		return ed.view.lineHeight * 1.05
	case bookmark || other || ed.o.markColumn || ed.o.markHint.Icon != GutterDot:
		return ed.view.lineHeight * 0.85
	}
	return 0
}

// markLeft is where the icon column starts in the gutter: right of a
// diff's change bars, which take its left edge.
func (ed *editor) markLeft() float32 {
	if ed.o.decor != nil {
		return 8
	}
	return 3
}

// bookmarkDotZone is where, from the left of the icon column, a bookmark that
// shares its line with another icon is drawn and answers the pointer.
func (ed *editor) bookmarkDotZone() (from, size float32) {
	lh := ed.view.lineHeight
	return lh * 0.70, lh * 0.24
}

// lineHasIconAndBookmark reports whether line has a bookmark and another icon.
func (ed *editor) lineHasIconAndBookmark(line int) bool {
	return iconAndBookmark(ed.o.gutterMarks, line)
}

// iconAndBookmark reports whether line has a bookmark and another icon
// among marks.
func iconAndBookmark(marks []GutterMark, line int) bool {
	var icon, bookmark bool
	for _, m := range marks {
		if m.Line != line {
			continue
		}
		switch m.Icon {
		case GutterBookmark:
			bookmark = true
		case GutterDot:
		default:
			icon = true
		}
	}
	return icon && bookmark
}

// markHintLine reports whether line shows the hint (GutterMarkHint): the
// pointer is in the gutter on it, and it has no mark.
func (ed *editor) markHintLine(line int) bool {
	if ed.o.markHint.Color.A == 0 || !ed.pointerIn || ed.pointer.X >= ed.gutterW || ed.hoverLine != line {
		return false
	}
	return ed.hintFree(line)
}

// hintFree reports whether line has no mark, where the hint offers one.
func (ed *editor) hintFree(line int) bool {
	for _, m := range ed.o.gutterMarks {
		if m.Line == line {
			return false
		}
	}
	return true
}

// paintLineMarks paints the marks of line among marks in the icon column
// at x, in the row at y, and reports whether it had any. Bookmarks go
// first, so another icon on the line draws over a bookmark's room; with
// both, the bookmark is a small dot beside the icon.
func (ed *editor) paintLineMarks(p *ui.Painter, marks []GutterMark, line int, x, y float32) bool {
	lh := ed.view.lineHeight
	both := iconAndBookmark(marks, line)
	painted := false
	for pass := range 2 {
		for _, m := range marks {
			if m.Line != line || (m.Icon == GutterBookmark) != (pass == 0) {
				continue
			}
			if m.Icon == GutterBookmark && both {
				from, size := ed.bookmarkDotZone()
				p.Fill(ui.Rect{X: x + from, Y: y + (lh-size)/2, W: size, H: size}, m.Color, size/2)
			} else {
				paintGutterMark(p, m, x, y, lh, ed.lightTheme())
			}
			painted = true
		}
	}
	return painted
}

// lightTheme reports whether the window's theme is a light one.
func (ed *editor) lightTheme() bool { return ed.uiTheme != nil && !ed.uiTheme.Dark }

// paintGutterMark draws a mark in the gutter at x, in the row at y that is lh
// high: a dot, or an icon with its glyph in white (dark on a dark theme's
// pale warning).
func paintGutterMark(p *ui.Painter, m GutterMark, x, y, lh float32, light bool) {
	if m.Icon == GutterDot {
		d := lh * 0.45
		p.Fill(ui.Rect{X: x, Y: y + (lh-d)/2, W: d, H: d}, m.Color, d/2)
		return
	}
	d := lh * 0.66
	top := y + (lh-d)/2
	cx, cy := x+d/2, top+d/2
	dark := style.RGBA(0, 0, 0, 0.78)
	if light {
		// The warning's amber is deep on a light theme: a dark mark would vanish in it.
		dark = style.RGBA(255, 255, 255, 0.96)
	}
	white := style.RGBA(255, 255, 255, 0.96)
	stroke := max(d*0.12, 1.3)
	switch m.Icon {
	case GutterBookmark:
		w := d * 0.62
		left := x + (d-w)/2
		ribbon := ui.Path{}
		ribbon.MoveTo(left, top).LineTo(left+w, top).LineTo(left+w, top+d).LineTo(cx, top+d*0.74).LineTo(left, top+d).Close()
		p.FillPath(&ribbon, m.Color)
	case GutterWarning:
		fillTriangle(p, ui.Point{X: cx, Y: top}, ui.Point{X: x + d, Y: top + d*0.92}, ui.Point{X: x, Y: top + d*0.92}, m.Color)
		p.Line(cx, top+d*0.32, cx, top+d*0.60, stroke, dark)
		p.Fill(ui.Rect{X: cx - stroke/2, Y: top + d*0.68, W: stroke, H: stroke}, dark, stroke/2)
	case GutterError:
		p.Fill(ui.Rect{X: x, Y: top, W: d, H: d}, m.Color, d/2)
		k := d * 0.21
		fillSegment(p, ui.Point{X: cx - k, Y: cy - k}, ui.Point{X: cx + k, Y: cy + k}, stroke, white)
		fillSegment(p, ui.Point{X: cx - k, Y: cy + k}, ui.Point{X: cx + k, Y: cy - k}, stroke, white)
	default:
		p.Fill(ui.Rect{X: x, Y: top, W: d, H: d}, m.Color, d/2)
		p.Fill(ui.Rect{X: cx - stroke/2, Y: top + d*0.20, W: stroke, H: stroke}, white, stroke/2)
		p.Line(cx, top+d*0.42, cx, top+d*0.78, stroke, white)
	}
}

// fillSegment fills a straight stroke of the given width from a to b as a
// polygon, so a slanted one is as solid as an upright one.
func fillSegment(p *ui.Painter, a, b ui.Point, width float32, col style.Color) {
	dx, dy := b.X-a.X, b.Y-a.Y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length == 0 {
		return
	}
	nx, ny := -dy/length*width/2, dx/length*width/2
	var path ui.Path
	path.MoveTo(a.X+nx, a.Y+ny).LineTo(b.X+nx, b.Y+ny).LineTo(b.X-nx, b.Y-ny).LineTo(a.X-nx, a.Y-ny).Close()
	p.FillPath(&path, col)
}

// gutterMarkTip returns the tooltip of the mark under x, y, in the
// editor's coordinates, or of the hint (GutterMarkHint) on a line
// without such a mark, and the box of the mark on its row, which the
// tooltip's anchor covers.
func (ed *editor) gutterMarkTip(x, y float32) (string, ui.Rect) {
	if len(ed.o.gutterMarks) == 0 && len(ed.o.outerMarks) == 0 && ed.o.markHint.Tooltip == "" || x < 0 || x > ed.gutterW || y < 0 || y >= ed.viewH {
		return "", ui.Rect{}
	}
	_, cy := ed.toContent(x, y)
	line := ed.view.heights.lineAt(cy)
	g := ed.view.heights.geometry(line)
	if cy < g.rows || cy >= g.below {
		// A deleted line of a unified diff, in a block.
		if s, ok := ed.o.decor.(*diffSide); ok && s.unified && len(ed.o.outerMarks) > 0 {
			if old, top, ok := s.deletedLineAt(ed, cy); ok {
				return ed.markTipOn(ed.o.outerMarks, old, x, top, false)
			}
		}
		return "", ui.Rect{}
	}
	return ed.markTipOn(ed.o.gutterMarks, line, x, float32(g.rows-ed.scrollY), true)
}

// markTipOn returns the tooltip of the mark of line among marks under x,
// on the row at y, or of the hint when hint and the line has no mark, and
// the box of the mark on its row.
func (ed *editor) markTipOn(marks []GutterMark, line int, x, y float32, hint bool) (string, ui.Rect) {
	lh := ed.view.lineHeight
	w := ed.markLeft() + 3 + lh*0.66
	if mw := ed.markWidth(); mw > 0 {
		w = ed.markLeft() + mw + 3
	}
	w = min(w, ed.gutterW)
	if x > w {
		return "", ui.Rect{}
	}
	row := ui.Rect{Y: y, W: w, H: lh}
	// With a bookmark beside another icon, each answers on its side.
	if iconAndBookmark(marks, line) {
		from, _ := ed.bookmarkDotZone()
		split := ed.markLeft() + from - 2
		onDot := x >= split
		if onDot {
			row.X, row.W = split, w-split
		} else {
			row.W = split
		}
		for _, m := range marks {
			if m.Line == line && m.Tooltip != "" && onDot == (m.Icon == GutterBookmark) {
				return m.Tooltip, row
			}
		}
		return "", ui.Rect{}
	}
	for _, m := range marks {
		if m.Line == line && m.Tooltip != "" {
			return m.Tooltip, row
		}
	}
	if h := ed.o.markHint; hint && h.Tooltip != "" && ed.hintFree(line) {
		return h.Tooltip, row
	}
	return "", ui.Rect{}
}

// hoverGutterMark follows the pointer over the gutter's marks, for the
// anchor of their tooltips: it reports whether the mark under it
// changed, which places the anchor again.
func (ed *editor) hoverGutterMark() bool {
	tip, at := "", ui.Rect{}
	if ed.pointerIn {
		tip, at = ed.gutterMarkTip(ed.pointer.X, ed.pointer.Y)
	}
	if tip == ed.markTip && at == ed.markTipAt {
		return false
	}
	ed.markTip, ed.markTipAt = tip, at
	return true
}

// placeMarkTip places the anchor of the marks' tooltips over the mark
// under the pointer, whose Tooltip it shows as any element's
// (ui.Element.Tooltip): after the theme's delay, in its look, and to
// assistive technology. Away from marks it waits outside the editor.
func (ed *editor) placeMarkTip() {
	p := &ed.parts
	if !p.markAnchor.Valid() {
		return
	}
	ed.hoverGutterMark()
	if ed.markTip == "" {
		p.markAnchor.Place(-10, -10, 1, 1)
		return
	}
	p.markTipText.Set(ed.markTip)
	r := ed.markTipAt
	p.markAnchor.Place(r.X, r.Y, r.W, r.H)
}
