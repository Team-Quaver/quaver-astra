package editor

import (
	"sort"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// What assistive technology reads of an editor besides its text
// (accessText): where its lines in view are, by which it finds a range
// of the text (AccessText.Lines), and for a side of a diff, a child for
// each line in view (accessLines), added, deleted or unchanged, with its
// number. Both are of the lines the last frame painted, so their cost
// is that of the view, whatever the size of the text.

// accessView returns the part of the content the last frame showed, and
// false when it did not paint the editor as built, as one out of view.
func (ed *editor) accessView() (y0, y1 float64, ok bool) {
	if ed.r.W <= 0 || ed.r.H <= 0 {
		return 0, 0, false
	}
	if ed.o.fitContent {
		return ed.shownY[0], ed.shownY[1], true
	}
	return ed.scrollY, ed.scrollY + float64(ed.r.H), true
}

// accessBox returns where a part of the content from top, height high,
// shows in the editor's box, across the text right of the gutter, and
// false when it is out of the view, y0 to y1.
func (ed *editor) accessBox(top, height, y0, y1 float64) (ui.Rect, bool) {
	if height <= 0 || top+height <= y0 || top >= y1 {
		return ui.Rect{}, false
	}
	return ui.Rect{X: ed.gutterW, Y: float32(top - ed.scrollY), W: max(ed.r.W-ed.gutterW, 0), H: float32(height)}, true
}

// lineBoxes returns the boxes of the lines in view from first to last,
// numbered from first, as the lines of a Value starting at first. A run of
// lines collapsed has one box: the separator of a diff standing for it,
// or the line a fold hides it under, so that a range in it shows where
// it is folded rather than as the whole editor.
func (ed *editor) lineBoxes(first, last int) []ui.AccessTextLine {
	y0, y1, ok := ed.accessView()
	if !ok {
		return nil
	}
	h := &ed.view.heights
	var out []ui.AccessTextLine
	// add adds the box of lines from to to, those of Value alone.
	add := func(from, to int, b ui.Rect) {
		from, to = max(from, first), min(to, last)
		if from > to {
			return
		}
		if k := len(out) - 1; k >= 0 && out[k].Line+max(out[k].Count, 1) > from-first {
			return // already in a box
		}
		bx := ui.AccessTextLine{Line: from - first, Bounds: b}
		if to > from {
			bx.Count = to - from + 1
		}
		out = append(out, bx)
	}
	// separators adds the boxes of the separators among blks, whose top
	// is at top: the lines each collapses.
	separators := func(blks []block, top float64) {
		for i := range blks {
			if b := &blks[i]; b.kind == blockSeparator && b.to > b.from {
				if box, ok := ed.accessBox(top, float64(b.height), y0, y1); ok {
					add(b.from, b.to-1, box)
				}
			}
			top += float64(blks[i].height)
		}
	}
	var folded *lineSpan // lines hidden with no separator yet
	var prev ui.Rect
	for line := ed.shown[0]; line <= min(ed.shown[1], h.n-1); {
		g := h.geometry(line)
		if g.hidden {
			sp := h.hiddenSpan(line)
			folded = &sp
			line = sp.to + 1
			continue
		}
		above, below := h.blocksOf(line)
		separators(above, g.top)
		if folded != nil && prev.H > 0 {
			// Hidden under the line before them, as by a fold.
			add(folded.from, folded.to, prev)
		}
		folded = nil
		prev = ui.Rect{}
		if box, ok := ed.accessBox(g.rows, g.below-g.rows, y0, y1); ok {
			add(line, line, box)
			prev = box
		}
		separators(below, g.below)
		line++
	}
	return out
}

// accessLines adds a child inside the text field of a side of a diff for
// each line in view, in the order they show: an insertion for a line
// added, a deletion for one deleted, as the old side's changed lines and
// the deleted lines a unified view shows between the new text's, and a
// text for one unchanged, named by its text and described by its number,
// so that screen readers read every line of the diff as what it is.
func (ed *editor) accessLines(add func(ui.AccessChild)) {
	s, ok := ed.o.decor.(*diffSide)
	if !ok {
		return
	}
	y0, y1, ok := ed.accessView()
	if !ok {
		return
	}
	d := s.d
	h := &ed.view.heights
	tx := ed.texts
	blocks := func(blks []block, top float64) {
		for i := range blks {
			b := &blks[i]
			if b.kind == blockDeleted && b.hunk < len(d.deletedTops) {
				ed.accessDeleted(s, b, top, y0, y1, add)
			}
			top += float64(b.height)
		}
	}
	own := !s.empty()
	for line := ed.shown[0]; line <= min(ed.shown[1], h.n-1); line++ {
		g := h.geometry(line)
		if g.hidden {
			// Collapsed: the separator over them is an element of its own,
			// and the deleted lines standing on them, as without context
			// lines or on a file deleted, whose empty text shows no line,
			// are read as on a line shown.
			span := h.hiddenSpan(line)
			i := sort.Search(len(h.blocks), func(i int) bool { return h.blocks[i].line >= span.from })
			for i < len(h.blocks) && h.blocks[i].line <= span.to {
				at := h.blocks[i].line
				above, below := h.blocksOf(at)
				ag := h.geometry(at)
				blocks(above, ag.top)
				blocks(below, ag.below)
				for i < len(h.blocks) && h.blocks[i].line == at {
					i++
				}
			}
			line = span.to
			continue
		}
		above, below := h.blocksOf(line)
		blocks(above, g.top)
		if own && !g.hidden {
			if box, ok := ed.accessBox(g.rows, g.below-g.rows, y0, y1); ok {
				role := ui.RoleText
				if s.hunkOf(line) >= 0 {
					role = ui.RoleInsertion
					if s.old {
						role = ui.RoleDeletion
					}
				}
				add(ui.AccessChild{
					Key: lineKey(false, line), Role: role, Bounds: box,
					Label: ed.view.text.Line(line), Description: tx.Line(s.number(line)),
				})
			}
		}
		blocks(below, g.below)
	}
}

// accessDeleted adds the nodes of the deleted lines of block b, whose top
// is at top in the content, that show between y0 and y1, described by
// their old numbers ("Old line 12"), as the new line after one may have
// the same number: those from the
// first whose top is in view, found by halves, as a run as long as a file
// deleted is not walked from its first line.
func (ed *editor) accessDeleted(s *diffSide, b *block, top, y0, y1 float64, add func(ui.AccessChild)) {
	d := s.d
	tops := d.deletedTops[b.hunk]
	if len(tops) < b.to-b.from {
		return
	}
	lh := float64(ed.view.lineHeight)
	first := b.from + max(0, sort.Search(b.to-b.from, func(i int) bool { return top+tops[i] > y0 })-1)
	for line := first; line < b.to && top+tops[line-b.from] < y1; line++ {
		box, ok := ed.accessBox(top+tops[line-b.from], float64(d.oldView.heights.wraps.rows(line))*lh, y0, y1)
		if !ok {
			continue
		}
		n := line + 1
		if pt := d.partial; pt != nil {
			n = pt.fileLine(true, line) + 1
		}
		add(ui.AccessChild{
			Key: lineKey(true, line), Role: ui.RoleDeletion, Bounds: box,
			Label: d.oldView.text.Line(line), Description: ed.texts.OldLine(n),
		})
	}
}

// lineKey returns the key of the child of a line of the text field
// (AccessChild.Key), or of a deleted line it shows of the other text.
func lineKey(deleted bool, line int) uint64 {
	k := uint64(line) << 1
	if deleted {
		k |= 1
	}
	return k
}

// accessFullBytes is the length of the texts told whole to assistive
// technology; of a longer one it gets the lines from the first in view.
const accessFullBytes = 4 << 20

// accessText describes the text of the editor to assistive technology,
// while it reads the window: its text, the newest selection in runes, and
// where its lines in view are.
func (ed *editor) accessText(t *ui.AccessText) {
	r := &ed.view.text
	from := 0
	if r.Len() > accessFullBytes {
		// Assistive technology gets the lines in view of a very large text.
		last := min(r.LineCount()-1, ed.anchorLine+200)
		from = r.LineStart(ed.anchorLine)
		t.Value, t.Start = ed.slice(from, r.LineEnd(last)), r.UTF16(from)
		t.Lines = ed.lineBoxes(ed.anchorLine, last)
	} else {
		t.Value = r.String()
		t.Lines = ed.lineBoxes(0, r.LineCount()-1)
	}
	p := ed.primary()
	a, z := min(max(p.start()-from, 0), len(t.Value)), min(max(p.end()-from, 0), len(t.Value))
	t.SelStart = utf8.RuneCountInString(t.Value[:a])
	t.SelEnd = t.SelStart + utf8.RuneCountInString(t.Value[a:z])
	if t.Placeholder == "" {
		t.Placeholder = ed.o.placeholder
	}
}
