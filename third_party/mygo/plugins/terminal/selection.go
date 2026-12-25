package terminal

import "github.com/egoist/mygo/ui"

// Selection is a snapshot of the terminal selection, not a clipboard item.
// The zero value is no selection and no pointer gesture in progress.
type Selection struct {
	// Text is the text Copy would use: soft wraps are joined and trailing
	// spaces trimmed, and concealed text left out with CopyVisibleOnly. An
	// empty string is not copyable.
	Text string
	SelectionState
}

// SelectionState describes the selection without formatting its text. The
// zero value is no selection and no pointer gesture in progress.
type SelectionState struct {
	// Selected says the terminal has a selection. A selection of blanks may
	// format as empty text.
	Selected bool
	// End is the moving end's cell in DIPs relative to the mounted view,
	// including the grid's padding, even for a drag backwards. It is the
	// zero rectangle if that cell is outside the viewport, the terminal has
	// no mounted view, or there is no selection (W and H are zero).
	End ui.Rect
	// FromPointer says the selection was made with the pointer in the
	// current view. Select All and a selection left by a cancelled gesture
	// do not set it.
	FromPointer bool
	// Selecting says the primary button is still extending a selection.
	// It can be true before the gesture has selected any text. An overlay
	// for a completed pointer selection should check FromPointer and
	// !Selecting, and that Text and End are not empty.
	Selecting bool
}

// Selection reads the current selection without changing it or touching a
// clipboard, from any goroutine. End uses the most recent view layout.
func (t *Terminal) Selection() Selection {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := Selection{SelectionState: t.selectionStateLocked()}
	if out.Selected {
		out.Text, _ = t.selectionTextLocked()
	}
	return out
}

// ClearSelection lets go of the selection and stops a drag in progress. It
// repaints the view without changing scroll position, terminal input or the
// copy/paste clipboard.
func (t *Terminal) ClearSelection() {
	t.mu.Lock()
	t.clearSelectionLocked()
	t.mu.Unlock()
	t.redraw()
}

func (t *Terminal) clearSelectionLocked() {
	if t.term != nil {
		t.term.SetSelection(nil)
	}
	t.selectionPointer, t.selectionDrag = false, false
}

// selectionGrid is the last mounted layout, protected by t.mu so a reader
// never has to touch the view's main-thread-only state.
type selectionGrid struct {
	ox, oy, cellW, cellH float32
	cols, rows           int
}

func (t *Terminal) selectionStateLocked() SelectionState {
	out := SelectionState{Selecting: t.selectionDrag}
	if t.term == nil {
		return SelectionState{}
	}
	selection, ok := t.term.Selection()
	if !ok {
		return out
	}
	out.Selected = true
	out.FromPointer = t.selectionPointer
	g := t.selectionGrid
	if g.cellW <= 0 || g.cellH <= 0 {
		return out
	}
	_, end := selection.Ends()
	x, y, visible := t.term.ViewportPoint(end)
	if visible && x >= 0 && x < g.cols && y >= 0 && y < g.rows {
		out.End = ui.Rect{X: g.ox + float32(x)*g.cellW, Y: g.oy + float32(y)*g.cellH, W: g.cellW, H: g.cellH}
	}
	return out
}

func (v *view) selectionLayout() selectionGrid {
	if v.scale <= 0 {
		return selectionGrid{}
	}
	return selectionGrid{
		ox: float32(v.ox) / v.scale, oy: float32(v.oy) / v.scale,
		cellW: float32(v.cellW) / v.scale, cellH: float32(v.cellH) / v.scale,
		cols: v.cols, rows: v.rows,
	}
}

// reportSelection calls application code without t.mu or t.rmu: handlers
// may read or clear the selection, or close the terminal.
func (v *view) reportSelection(selection SelectionState) {
	if on := v.t.opts.OnSelectionChange; on != nil && selection != v.reportedSelection {
		v.reportedSelection = selection
		on(selection)
	}
}

// cancelSelectionDrag drops the view's side of a drag cleared off-thread,
// before its next autoscroll or pointer event could revive the selection.
func (v *view) cancelSelectionDrag() {
	if !v.selecting || v.t.selectionDrag {
		return
	}
	v.selecting, v.extending, v.ticking = false, false, false
	if v.gesture != nil && v.t.term != nil {
		v.gesture.Reset(v.t.term)
	}
}
