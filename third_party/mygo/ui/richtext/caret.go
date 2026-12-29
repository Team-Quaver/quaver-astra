package richtext

import (
	"github.com/egoist/mygo/internal/rope"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// blinkInterval is how long the caret shows, and then hides, as it
// blinks: AppKit's, as ui's text inputs blink.
const blinkInterval = 530 * time.Millisecond

// blinkFor is how long the caret blinks after a key typed, a move of the
// caret or the focus coming, as ui's text inputs: then it stays shown, and
// the window sleeps.
const blinkFor = 30 * time.Second

// restartBlink shows the caret for a whole blink from now, as after a key
// typed or a move of the caret, and blinks it on the window's clock while
// the editor has the focus in a window drawn active: the timer sleeps
// between turns, and no frame is asked for in between, nor at all while
// the window is in the background. The caller paints the change.
func (ed *editor) restartBlink() {
	ed.stopBlink()
	ed.blinkOn = true
	ed.blinkSince = ed.c.Now()
	if ed.blinks() {
		ed.blinkCancel = ed.c.After(blinkInterval, ed.blinkTurn)
	}
}

// blinks reports whether the caret blinks: the editor has the focus, can
// be edited, and its window is drawn active.
func (ed *editor) blinks() bool {
	return ed.focused && !ed.opts.ReadOnly && ed.active != nil && ed.active.Peek()
}

// blinkTurn shows or hides the caret, and waits for the next turn.
func (ed *editor) blinkTurn() {
	ed.blinkCancel = nil
	if !ed.blinks() {
		ed.blinkOn = true
		return
	}
	// A drag selecting shows the caret where it goes; after blinkFor it
	// stays shown, asking for no frames until a key or a move.
	done := ed.c.Now().Sub(ed.blinkSince) >= blinkFor
	on := !ed.blinkOn || ed.dragging || done
	if on != ed.blinkOn {
		ed.blinkOn = on
		if pv := ed.rows[seqAt(ed.text.seq(), ed.caretPara()).id]; pv != nil && pv.el.Valid() {
			pv.el.Repaint()
		}
	}
	if !done {
		ed.blinkCancel = ed.c.After(blinkInterval, ed.blinkTurn)
	}
}

// stopBlink stops the caret's timer.
func (ed *editor) stopBlink() {
	if ed.blinkCancel != nil {
		ed.blinkCancel()
		ed.blinkCancel = nil
	}
}

// dragStepEvery is how often a drag past the editor's edge scrolls it.
const dragStepEvery = 16 * time.Millisecond

// dragScroll scrolls the text while a drag selecting holds the pointer
// above or below the editor, as NSTextView does, faster the further out
// the pointer is, extending the selection as the text moves under it.
// It steps on the window's clock and stops as the drag ends, the pointer
// comes back, or the text can go no further.
func (ed *editor) dragScroll() {
	if !ed.dragging || ed.scrollCancel != nil || ed.pastEdge() == 0 {
		return
	}
	ed.dragLast = time.Time{}
	ed.scrollCancel = ed.c.After(dragStepEvery, ed.dragStep)
}

// dragStep scrolls by one step, and extends the selection to the pointer
// over the text that came into view.
func (ed *editor) dragStep() {
	ed.scrollCancel = nil
	d := ed.pastEdge()
	if !ed.dragging || d == 0 {
		return
	}
	// DIPs a second, as far out as the pointer is, for the time since the
	// last step: a frame late scrolls as far.
	now := ed.c.Now()
	dt := float32(dragStepEvery.Seconds())
	if !ed.dragLast.IsZero() {
		dt = min(max(float32(now.Sub(ed.dragLast).Seconds()), 0), 0.1)
	}
	ed.dragLast = now
	step := min(max(abs32(d)*30, 120), 3600) * dt
	if d < 0 {
		step = -step
	}
	if !ed.list.ScrollBy(step) {
		return
	}
	ed.c.After(0, func() {
		// Once the frame laid out what came into view.
		if ed.dragging {
			ed.dragTo(ed.dragAt)
		}
	})
	ed.scrollCancel = ed.c.After(dragStepEvery, ed.dragStep)
}

// pastEdge returns how far the pointer of a drag is above the editor's
// top (negative) or below its bottom (positive), 0 within.
func (ed *editor) pastEdge() float32 {
	b := ed.el.LayoutBounds()
	switch y := ed.dragAt.Y; {
	case y < b.Y:
		return y - b.Y
	case y > b.Y+b.H:
		return y - (b.Y + b.H)
	}
	return 0
}

// stopDrag ends a drag selecting, and its scrolling.
func (ed *editor) stopDrag() {
	ed.dragging = false
	if ed.scrollCancel != nil {
		ed.scrollCancel()
		ed.scrollCancel = nil
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// A large document gives assistive technology a window of its text around
// the paragraphs in view and the caret, as AccessText allows and Monaco
// does (its accessibilityPageSize), rather than all of it at each change:
// one of more than accessFullRunes runes or accessFullParagraphs
// paragraphs. The window spans the paragraphs in view and up to
// accessWindowParas on either side, at most accessWindowRunes runes, or
// accessParaRunes around the caret in a paragraph longer than that.
const (
	accessFullRunes      = 64 << 10
	accessFullParagraphs = 512
	accessWindowRunes    = 16 << 10
	accessParaRunes      = 4 << 10
	accessWindowParas    = 8
)

// access tells assistive technology the editor's text, its selection,
// and the formats of its runs, which screen readers read as bold,
// italic, links and headings.
// Its client tells whether it is read-only (ReadOnly).
func (ed *editor) access(t *ui.AccessText) {
	ed.sync()
	if total := ed.text.Len(); total > accessFullRunes || ed.text.ParagraphCount() > accessFullParagraphs {
		start, end := ed.accessWindow()
		a := rope.ByteOfRune(ed.text.text, start)
		t.Value = rope.TextOf(ed.text.text).Slice(a, rope.ByteAfterRunes(ed.text.text, a, end-start))
		s, e := ed.selection()
		t.Start = ed.units(start)
		t.SelStart, t.SelEnd = min(max(s-start, 0), end-start), min(max(e-start, 0), end-start)
		t.Runs = ed.accessRuns(t.Runs[:0], start, end)
		return
	}
	t.Value = ed.text.String()
	t.SelStart, t.SelEnd = ed.selection()
	if ed.text.Len() == 0 {
		t.Placeholder = ed.opts.Placeholder
	}
	t.Runs = ed.accessRuns(t.Runs[:0], 0, ed.text.Len())
}

// accessWindow returns the runes of the text a large document tells
// assistive technology: around the paragraphs in view, and the caret.
func (ed *editor) accessWindow() (start, end int) {
	s := ed.text.seq()
	paras := ed.text.ParagraphCount()
	runesOf := func(p int) int { return seqAt(s, p).n }
	caretPara := ed.text.paraAt(ed.caret)
	from, to := -1, -1
	for _, pv := range ed.rows {
		if i, ok := ed.index(pv.id); ok && pv.el.Valid() {
			if from < 0 || i < from {
				from = i
			}
			to = max(to, i)
		}
	}
	if from < 0 || to >= paras {
		from, to = caretPara, caretPara
	}
	inParagraph := func(p, center int) (int, int) {
		ps := ed.text.paraStart(p)
		pe := ps + runesOf(p)
		a := max(ps, center-accessParaRunes/2)
		z := min(pe, a+accessParaRunes)
		return max(ps, z-accessParaRunes), z
	}
	caretInView := caretPara >= from && caretPara <= to
	switch {
	case caretInView && runesOf(caretPara) > accessParaRunes:
		return inParagraph(caretPara, ed.caret)
	case !caretInView && runesOf(from) > accessParaRunes:
		return inParagraph(from, ed.text.paraStart(from))
	}
	for k := 0; k < accessWindowParas && from > 0 && runesOf(from-1) <= accessParaRunes; k++ {
		from--
	}
	for k := 0; k < accessWindowParas && to+1 < paras && runesOf(to+1) <= accessParaRunes; k++ {
		to++
	}
	start = ed.text.paraStart(from)
	end = min(ed.text.Len(), ed.text.paraStart(to)+runesOf(to))
	if end-start > accessWindowRunes {
		if caretInView && ed.caret >= start+accessWindowRunes {
			start = min(ed.text.paraStart(caretPara), max(start, ed.caret-accessWindowRunes/2))
		}
		end = min(end, start+accessWindowRunes)
	}
	return start, end
}

// accessRuns appends the runs of the text from rune from to rune to that
// have formats, as they show: their fonts, colors and lines, links, and
// the headings they are in, from and to from. Neighbors alike are one
// run, or screen readers would announce a change of format that is not.
func (ed *editor) accessRuns(out []ui.AccessTextRun, from, to int) []ui.AccessTextRun {
	if from >= to {
		return out
	}
	lk := &ed.look
	p := ed.text.paraAt(from)
	at := ed.text.paraStart(p)
	seqEach(ed.text.seq(), p, func(_ int, para *richPara) bool {
		if at >= to {
			return false
		}
		st := para.style
		font := lk.paraStyle(st)
		left := para.n
		for r := range eachRun(para.runs) {
			if left <= 0 || at >= to {
				break
			}
			n := min(r.n, left)
			if a, z := max(at, from), min(at+n, to); a < z {
				rl, sp := lk.runLookOf(r.a, st)
				run := ui.AccessTextRun{Start: a - from, End: z - from, Family: sp.Family, Size: sp.Size, Weight: style.Weight(sp.Weight),
					Italic: sp.Italic, Underline: rl.under, Strikethrough: rl.strike, Link: r.a.Link, Heading: st.Heading}
				if run.Family == "" && font.Family != lk.family {
					run.Family = font.Family
				}
				if run.Size == 0 && font.Size != lk.size {
					run.Size = font.Size
				}
				if run.Weight == 0 && font.Weight > 0 {
					run.Weight = style.Weight(font.Weight)
				}
				if rl.color.IsSet() {
					run.Color = ed.theme.Resolve(rl.color)
				}
				if rl.bg.IsSet() {
					run.Background = ed.theme.Resolve(rl.bg)
				}
				if run != (ui.AccessTextRun{Start: run.Start, End: run.End}) {
					if k := len(out) - 1; k >= 0 && out[k].End == run.Start && sameFormat(out[k], run) {
						out[k].End = run.End
					} else {
						out = append(out, run)
					}
				}
			}
			at += n
			left -= n
		}
		at += left + 1 // what no run holds, and the newline
		return true
	})
	return out
}

// sameFormat reports whether two runs have the same formats.
func sameFormat(a, b ui.AccessTextRun) bool {
	a.Start, a.End, b.Start, b.End = 0, 0, 0, 0
	return a == b
}

// ScrollBy scrolls the editor showing the document by dy DIPs, down when
// dy is positive, as far as its text goes, and reports whether it moved:
// an app that drags something of its own over the text (a block, by a
// handle beside it) scrolls the editor near its top and bottom edges, as
// the editor does while the user drags a selection there, and stops at
// an end. VisibleParagraphs and CaretRect give where it scrolled to after
// the next frame, for which it asks. Before an editor showed the
// document, it does nothing.
func (d *Document) ScrollBy(dy float32) bool {
	ed := d.shown
	if ed == nil {
		return false
	}
	ed.sync()
	return ed.list.ScrollBy(dy)
}

// ContentHeight returns how tall the text is in the editor showing the
// document, in DIPs, with the room around it: the paragraphs laid out
// measured, the others estimated. An app that sizes an editor to its
// text, in a scroll container of its own, sizes it to this. ok is false
// until an editor showed the document and laid it out, as in the first
// frame.
func (d *Document) ContentHeight() (h float32, ok bool) {
	ed := d.shown
	if ed == nil || ed.width <= 0 {
		return 0, false
	}
	ed.sync()
	return ed.list.ContentHeight() + ed.padY, true
}
