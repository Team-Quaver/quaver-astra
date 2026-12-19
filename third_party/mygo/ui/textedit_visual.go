package ui

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
)

// visualSel is how the arrows left a selection in text of both
// directions: the visual edges the caret and the anchor are at, and the
// runes the selection covers as it shows, which may be apart in the
// text's order, as "abc אבג def" selected from the middle of its Hebrew
// rightward into "def". It holds while the text, the caret and the anchor
// are those it was made for: anything else that moves them, or edits,
// makes the selection the runes from one to the other again.
type visualSel struct {
	caretAff, anchorAff text.Affinity
	ranges              []text.Range
	root                *rope.Node
	caret, anchor       int
}

// visual returns the selection's visual state, or nil once the text or
// the selection changed under it.
func (ed *textEdit) visual() *visualSel {
	v := &ed.vis
	if v.root == nil || v.root != ed.doc.Root() || v.caret != ed.caret || v.anchor != ed.anchor || ed.composing != "" {
		return nil
	}
	return v
}

// ranges returns the runes selected, in the text's order: those the
// selection covers as it shows, or from its start to its end.
func (ed *textEdit) ranges() []text.Range {
	if v := ed.visual(); v != nil && v.ranges != nil {
		return v.ranges
	}
	a, b := ed.sel()
	if a == b {
		return nil
	}
	return []text.Range{{Start: a, End: b}}
}

// selected returns the text of the runes selected.
func (ed *textEdit) selected() string {
	var b strings.Builder
	for _, r := range ed.ranges() {
		b.WriteString(ed.slice(r.Start, r.End))
	}
	return b.String()
}

// position returns where rune i of the text is as a caret's position in
// its paragraph's layout, and the paragraph's first rune.
func (ed *textEdit) position(i int, aff text.Affinity) (*text.Layout, text.CaretPosition, int) {
	k := ed.paraOf(i)
	a, _ := ed.edges(k)
	return ed.layoutOf(k), text.CaretPosition{Index: i - a, Affinity: aff}, a
}

// affinities returns the visual edges of the caret and the anchor: the
// arrows', or the logical ones.
func (ed *textEdit) affinities() (caret, anchor text.Affinity) {
	if v := ed.visual(); v != nil {
		return v.caretAff, v.anchorAff
	}
	return text.Downstream, text.Downstream
}

// visualNext returns where the caret goes a grapheme left (direction < 0)
// or right as the text shows, into the next paragraph past its line's
// end.
func (ed *textEdit) visualNext(direction int) text.CaretPosition {
	caretAff, _ := ed.affinities()
	l, p, start := ed.position(ed.caret, caretAff)
	if next := l.MoveCaret(p, direction); next != p {
		next.Index += start
		return next
	}
	cur := text.CaretPosition{Index: ed.caret, Affinity: caretAff}
	if !ed.multi {
		return cur
	}
	step := direction
	if len(l.Lines) > 0 && l.Lines[0].RTL {
		step = -step
	}
	k := ed.paraOf(ed.caret) + step
	if k < 0 || k >= len(ed.paras) {
		return cur
	}
	a, b := ed.edges(k)
	if step > 0 {
		return text.CaretPosition{Index: a}
	}
	return text.CaretPosition{Index: b, Affinity: text.Upstream}
}

// collapseVisual returns the edge of the selection on the left (direction
// < 0) or the right as it shows, where an arrow without Shift leaves the
// caret.
func (ed *textEdit) collapseVisual(direction int) text.CaretPosition {
	caretAff, anchorAff := ed.affinities()
	a := text.CaretPosition{Index: ed.anchor, Affinity: anchorAff}
	z := text.CaretPosition{Index: ed.caret, Affinity: caretAff}
	if ed.paraOf(a.Index) != ed.paraOf(z.Index) {
		if (a.Index < z.Index) == (direction < 0) {
			return a
		}
		return z
	}
	l, pa, start := ed.position(a.Index, a.Affinity)
	pz := text.CaretPosition{Index: z.Index - start, Affinity: z.Affinity}
	ax, _, _ := l.CaretAt(pa)
	zx, _, _ := l.CaretAt(pz)
	if (ax < zx) == (direction < 0) {
		return a
	}
	return z
}

// movePosition puts the caret at p, the selection's other end staying
// with extend: the selection covers what shows between them.
func (ed *textEdit) movePosition(p text.CaretPosition, extend bool) {
	_, anchorAff := ed.affinities()
	ed.caret = max(0, min(p.Index, ed.n()))
	if !extend {
		ed.anchor, anchorAff = ed.caret, p.Affinity
	}
	ed.vis = visualSel{caretAff: p.Affinity, anchorAff: anchorAff, root: ed.doc.Root(), caret: ed.caret, anchor: ed.anchor}
	if extend {
		ed.vis.ranges = ed.visualRanges()
	}
	ed.goal = false
	ed.moved()
}

// visualRanges returns the runes between the anchor and the caret as the
// text shows, in the text's order: in a line of both directions, those
// of the runs between them on screen.
func (ed *textEdit) visualRanges() []text.Range {
	a := text.CaretPosition{Index: ed.anchor, Affinity: ed.vis.anchorAff}
	z := text.CaretPosition{Index: ed.caret, Affinity: ed.vis.caretAff}
	ka, kz := ed.paraOf(a.Index), ed.paraOf(z.Index)
	if ka > kz {
		ka, kz, a, z = kz, ka, z, a
	}
	var out []text.Range
	for k := ka; k <= kz; k++ {
		l := ed.layoutOf(k)
		start, end := ed.edges(k)
		from, to := text.CaretPosition{}, text.CaretPosition{Index: len(l.Runes), Affinity: text.Upstream}
		if k == ka {
			from = text.CaretPosition{Index: a.Index - start, Affinity: a.Affinity}
		}
		if k == kz {
			to = text.CaretPosition{Index: z.Index - start, Affinity: z.Affinity}
		}
		for _, r := range l.SelectionRanges(from, to) {
			out = append(out, text.Range{Start: start + r.Start, End: start + r.End})
		}
		if k < kz {
			out = append(out, text.Range{Start: end, End: end + 1})
		}
	}
	slices.SortFunc(out, func(a, b text.Range) int { return a.Start - b.Start })
	merged := out[:0]
	for _, r := range out {
		if r.Start == r.End {
			continue
		}
		if n := len(merged); n > 0 && merged[n-1].End >= r.Start {
			merged[n-1].End = max(merged[n-1].End, r.End)
		} else {
			merged = append(merged, r)
		}
	}
	return merged
}

// editSelection puts s in place of the runes selected, as an edit of
// kind k: of each range the selection covers as it shows, s at the first,
// one step of the history.
func (ed *textEdit) editSelection(s string, k editKind) {
	rs := ed.ranges()
	if len(rs) <= 1 {
		a, b := ed.sel()
		ed.edit(a, b, s, k)
		return
	}
	if ed.readOnly {
		return
	}
	if ed.maxLen > 0 && s != "" {
		if s = ed.fit(rs[0].Start, rs[0].End, s); s == "" {
			ed.changed()
		}
	}
	ed.historyStep(k)
	for i := len(rs) - 1; i >= 1; i-- {
		ed.replace(rs[i].Start, rs[i].End, "")
	}
	ed.replace(rs[0].Start, rs[0].End, s)
	ed.edited(rs[0].Start+utf8.RuneCountInString(s), k)
}
