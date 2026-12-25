package ui

import (
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// DragRows lets the user drag rows out of the list, to drop them
// elsewhere, as files into a folder: the rows chosen, when the row
// dragged is one of them, else that row, which fn gets in order, drag the
// value fn returns, which OnDrop and OnDragOver take as they take any
// value dragged. The list itself takes nothing and shows no line between
// its rows, so a target inside it, as a folder's row, or around it, gets
// the value wherever the pointer is. Return nil for rows that do not
// drag. A list cannot both Reorder and DragRows. Set it before the list
// shows.
//
//	ui.List(app.files, File.Key, fileRow).SelectMany(app.chosen).
//		DragRows(func(rows []int) any { return app.pathsOf(rows) }) // []string
func (l *ListElement[T, K]) DragRows(fn func(rows []int) any) *ListElement[T, K] {
	if l.reorder != nil {
		panic("ui: a list cannot both Reorder and DragRows")
	}
	l.out = fn
	return l
}

// DragLabel names the rows dragged out of the list (DragRows), as
// "report.pdf": while they are dragged within the window, the name
// follows below and to the right of the pointer in place of a copy of the
// row, which would cover the row they are dragged onto, as in a tree of
// folders. Several rows show their number on its corner. Return "" for
// rows that keep the copy.
func (l *ListElement[T, K]) DragLabel(fn func(rows []int) string) *ListElement[T, K] {
	l.outLabel = fn
	return l
}

// dragOutRow makes row r drag the rows out of the list.
func (l *ListElement[T, K]) dragOutRow(r *vrow[T, K]) {
	r.element().DragFrom(func() any {
		rows := l.dragged(r)
		if rows == nil {
			return nil
		}
		v := l.out(rows)
		if v == nil {
			return nil
		}
		label := ""
		if l.outLabel != nil {
			label = l.outLabel(rows)
		}
		if len(rows) < 2 && label == "" {
			return v
		}
		return &shownValue{value: v, shower: &outDrag{e: l.c.e, n: len(rows), label: label, p: l.c.e.pointer}}
	})
}

// outDrag shows rows a list drags out (DragRows): their number, and their
// label (DragLabel) in place of the copy of the row.
type outDrag struct {
	e     *engine
	n     int
	label string
	p     Point
}

func (d *outDrag) dragMove(p Point) { d.p = p }
func (d *outDrag) dragEnd()         {}
func (d *outDrag) noCopy() bool     { return d.label != "" }

// dragPaint paints the label below and to the right of the pointer,
// clear of its arrow, so that it hides neither the row under the pointer
// nor its name: on one line, as wide as a tooltip at most. Near the
// window's right or bottom edge it goes to the other side of the pointer,
// as a tooltip does.
func (d *outDrag) dragPaint(p *Painter) {
	if d.label == "" {
		paintDragCount(p, d.p, d.n, nil)
		return
	}
	e := d.e
	const padX, padY, radius = 8, 5, 5
	w := max(min(320, e.width-2*padX), 40)
	// On one line, aligned to the left of its box, which is as wide as
	// the text: right to left text would align to the right of the width
	// it wraps at, outside the box.
	l := e.text.Layout(text.Params{Text: d.label, Style: shapeStyle(cstyle{}, e.theme.Font, 12), Width: w, MaxLines: 1, Align: text.Left})
	lw := min(l.Width, w)
	r := Rect{d.p.X + 14, d.p.Y + 10, lw + 2*padX, l.Height + 2*padY}
	if r.X+r.W > e.width {
		r.X = d.p.X - 14 - r.W
	}
	if r.Y+r.H > e.height {
		r.Y = d.p.Y - 10 - r.H
	}
	r.X, r.Y = max(r.X, 0), max(r.Y, 0)
	p.Shadow(r, radius, 0, 2, 8, 0, style.RGBA(0, 0, 0, 0.2))
	p.Fill(r, style.Palette.Surface, radius)
	p.Border(r, style.Palette.Border, 1, radius)
	p.Clip(Rect{r.X + padX, r.Y, lw, r.H}, 0, func() { p.Text(l, r.X+padX, r.Y+padY, style.Palette.Text) })
	paintDragCount(p, d.p, d.n, &r)
}
