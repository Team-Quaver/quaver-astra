package richtext

import (
	"time"

	"github.com/egoist/mygo/internal/platform"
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

// access tells assistive technology the editor's text, its selection,
// and the formats of its runs, which screen readers read as bold,
// italic, links and headings.
func (ed *editor) access(n *platform.AccessNode) {
	ed.sync()
	n.Value = ed.text.String()
	n.SelStart, n.SelEnd = ed.selection()
	n.States |= platform.AccessMultiline
	if ed.opts.ReadOnly {
		n.States |= platform.AccessReadOnly
	}
	if ed.text.Len() == 0 {
		n.Placeholder = ed.opts.Placeholder
	}
	n.TextRuns = ed.accessRuns(n.TextRuns[:0])
}

// accessRuns appends the runs of the text that have formats, as they
// show: their fonts, colors and lines, links, and the headings they are
// in. Neighbors alike are one run, or screen readers would announce a
// change of format that is not.
func (ed *editor) accessRuns(out []platform.AccessTextRun) []platform.AccessTextRun {
	lk := &ed.look
	at := 0
	seqEach(ed.text.seq(), 0, func(_ int, p *richPara) bool {
		st := p.style
		font := lk.paraStyle(st)
		left := p.n
		for _, r := range p.runs {
			if left <= 0 {
				break
			}
			n := min(r.n, left)
			rl, sp := lk.runLookOf(r.a, st)
			run := platform.AccessTextRun{Start: at, End: at + n, Family: sp.Family, Size: sp.Size, Weight: sp.Weight,
				Italic: sp.Italic, Underline: rl.under, Strikethrough: rl.strike, Link: r.a.Link, Heading: st.Heading}
			if run.Family == "" && font.Family != lk.family {
				run.Family = font.Family
			}
			if run.Size == 0 && font.Size != lk.size {
				run.Size = font.Size
			}
			if run.Weight == 0 && font.Weight > 0 {
				run.Weight = font.Weight
			}
			if rl.color.IsSet() {
				c := ed.theme.Resolve(rl.color)
				run.Color = [4]uint8{c.R, c.G, c.B, c.A}
			}
			if rl.bg.IsSet() {
				c := ed.theme.Resolve(rl.bg)
				run.Background = [4]uint8{c.R, c.G, c.B, c.A}
			}
			if run != (platform.AccessTextRun{Start: run.Start, End: run.End}) {
				if k := len(out) - 1; k >= 0 && out[k].End == run.Start && sameFormat(out[k], run) {
					out[k].End = run.End
				} else {
					out = append(out, run)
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
func sameFormat(a, b platform.AccessTextRun) bool {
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
