package editor

import "github.com/egoist/mygo/style"

// ScrollMark colors the range of lines [Start, End) on a State's vertical
// scroll bar. Lines are numbered from zero. Ranges are clipped to the
// buffer, and a range within a fold marks the fold's position.
type ScrollMark struct {
	Start, End int
	Color      style.Color
}

// DiffScrollMark colors the range of lines [Start, End) on a DiffState's
// vertical scroll bar. Lines are numbered from zero on Side. Ranges are
// clipped to the side's lines. A collapsed range marks its separator.
type DiffScrollMark struct {
	Side       DiffSide
	Start, End int
	Color      style.Color
}

// Limit the paint work per frame for long files, as for diagnostics.
const maxScrollMarks = 2000

// paintDiffScrollMarks paints each hunk once, using the union of its
// rows on both sides. In a unified diff this includes the old rows
// displayed above their replacements, even if the new side is empty.
func (d *DiffState) paintDiffScrollMarks(ct *Theme, mark func(float64, float64, style.Color)) {
	// Find the last shown new line once. In unified mode each deletion
	// needs it to tell whether its block is above or below its anchor.
	newLines := d.shownLines(d.eds[1].view.text, false)
	for _, h := range d.model.hunks[:min(len(d.model.hunks), maxScrollMarks)] {
		if h.A0 == h.A1 {
			top, bottom := d.scrollMarkRows(DiffNew, h.B0, h.B1, newLines)
			mark(top, bottom, ct.Added)
			continue
		}
		top, bottom := d.scrollMarkRows(DiffOld, h.A0, h.A1, newLines)
		if h.B0 == h.B1 {
			mark(top, bottom, ct.Deleted)
			continue
		}
		newTop, newBottom := d.scrollMarkRows(DiffNew, h.B0, h.B1, newLines)
		mark(min(top, newTop), max(bottom, newBottom), ct.Modified)
	}
}

func (d *DiffState) paintAppScrollMarks(mark func(float64, float64, style.Color)) {
	old := &d.eds[0].view
	if d.Layout == DiffUnified {
		old = &d.oldView
	}
	count := [2]int{d.shownLines(old.text, true), d.shownLines(d.eds[1].view.text, false)}
	for _, m := range d.ScrollMarks[:min(len(d.ScrollMarks), maxScrollMarks)] {
		if m.Side > DiffNew {
			continue
		}
		start, end := max(0, m.Start), min(count[m.Side], m.End)
		if start < end {
			top, bottom := d.scrollMarkRows(m.Side, start, end, count[DiffNew])
			mark(top, bottom, m.Color)
		}
	}
}

func (d *DiffState) scrollMarkRows(side DiffSide, start, end, newLines int) (float64, float64) {
	top, bottom := d.scrollMarkRow(side, start, newLines)
	if end > start+1 {
		_, bottom = d.scrollMarkRow(side, end-1, newLines)
	}
	return top, bottom
}

// scrollMarkRow uses the same laid-out geometry as LineTop, and adds
// the end of the last wrapped row. A hidden line marks its separator
// without filling the separator's height.
func (d *DiffState) scrollMarkRow(side DiffSide, line, newLines int) (float64, float64) {
	h := &d.eds[1].view.heights
	if side == DiffOld {
		if d.Layout != DiffUnified {
			h = &d.eds[0].view.heights
		} else if newLine, ok := d.model.newLineOf(line); ok {
			line = newLine
		} else {
			return d.deletedLineRows(line, newLines)
		}
	}
	g := h.geometry(line)
	if g.hidden {
		y := rowsTop(h, line)
		return y, y
	}
	return g.rows, g.below
}
