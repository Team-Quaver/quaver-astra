package ui

// What Element.TruncateMiddle, TruncateStart and PreserveSpaces set of a
// text (nodeExt.textCut).
const (
	cutMiddle uint8 = 1 << iota
	cutStart
	keepSpaces
)

// TruncateMiddle puts the ellipsis of a text that its style's MaxLines
// cuts in the middle of its last line rather than at its end, so that it
// keeps both its start and its end, about as wide each, in the room
// layout gives it: a list of files shows "src/components/…/picker.go",
// whose folder and file's name both show. TruncateStart, with it, cuts
// the start instead.
func (el Element) TruncateMiddle() Element {
	if el.node() != 0 {
		el.c.e.text.UseTruncateMiddle()
		el.setTextCut(cutMiddle)
	}
	return el
}

// TruncateStart puts the ellipsis of a text that its style's MaxLines
// cuts at the start of its last line rather than at its end, so that it
// keeps as much of its end as fits the room layout gives it: a list of
// files shows "…/theme/picker.go", whose file's name and nearest folders
// show where its start does not matter. With TruncateMiddle too, the
// start is cut.
func (el Element) TruncateStart() Element {
	if el.node() != 0 {
		el.c.e.text.UseTruncateStart()
		el.setTextCut(cutStart)
	}
	return el
}

// PreserveSpaces keeps the spaces the element's text ends its lines with,
// and a text of only spaces, with their advance, as CSS's white-space:
// break-spaces does: a gap made of spaces between two texts in a row, or
// the padding a monospaced column is aligned with. Without it spaces
// ending a line take no room, as with white-space: normal.
func (el Element) PreserveSpaces() Element {
	if el.node() != 0 {
		el.setTextCut(keepSpaces)
	}
	return el
}

func (el Element) setTextCut(f uint8) {
	id, e := el.node(), el.c.e
	x := e.x(id)
	if x.more.textCut&f != 0 {
		return
	}
	x.moreOf().textCut |= f
	e.tcache[id].ok = false
	delete(e.widest, id)
	e.mark(id, dirtyText|dirtyLayout|dirtyPaint)
}
