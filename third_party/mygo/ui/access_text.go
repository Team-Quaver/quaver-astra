package ui

import (
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// What a widget of your own that keeps its own text tells assistive
// technology of it (Element.AccessText), as a code or rich text editor,
// and the elements it reads inside one that has none of its own
// (Element.AccessChildren), as the lines of a diff: described as the tree
// is read, so that a large document is not flattened every frame. Role,
// Label, Description and the states have their own methods; these are
// what those cannot tell.

// AccessText is what assistive technology reads of the text of an element
// of your own, as a text field (RoleTextField) drawing and editing its own
// text: the text, the selection, what shows while it is empty, the formats
// of its runs and where its lines show. The zero AccessText is an empty
// text with the caret at its start, no placeholder, in one format, its
// lines anywhere in the element. Positions count runes of Value, as
// screen readers count characters.
type AccessText struct {
	// Value is the text. An element with a TextInputClient tells the
	// client's text by itself; AccessText takes its place, as to tell only
	// the lines around the caret of a very large text.
	Value string
	// Start is where Value starts in the text of the element's
	// TextInputClient, in UTF-16 code units, as the client's ranges count:
	// 0 for a Value from the start of the text. What assistive technology
	// selects in Value is selected there, and a value it sets takes the
	// place of Value alone, not of the text around it.
	Start int
	// SelStart and SelEnd are the selection, from rune SelStart to rune
	// SelEnd of Value, the caret where they are equal: where screen
	// readers read from, and what they read as selected.
	SelStart, SelEnd int
	// Placeholder is what the field shows while empty
	// (Element.Placeholder), read in its place.
	Placeholder string
	// Runs are the formats of the runes of Value, as a rich text editor
	// shows them, in order and not overlapping, which screen readers read
	// as bold, italic, links and headings: runes no run holds have the
	// field's own font. Neighbors in the same format are better one run,
	// or screen readers announce a change of format that is not.
	Runs []AccessTextRun
	// Lines are where the lines of Value show, as an editor lays them
	// out, in the order of the lines: assistive technology finds where a
	// range of the text is by them, to show it or to move the pointer
	// there. Empty, the element's box stands for any range.
	Lines []AccessTextLine
}

// AccessTextRun is a run of an AccessText's Value with formats of its own.
// Its zero fields are "as the field's text": its font, weight and colors,
// no lines, no link, no heading.
type AccessTextRun struct {
	// Start and End are the run's runes of Value, End excluded.
	Start, End int
	// Family is the font's family; Size its size in DIPs.
	Family string
	Size   float32
	// Weight is from 100 to 900, as style.Bold.
	Weight                           style.Weight
	Italic, Underline, Strikethrough bool
	// Color and Background are the text's color and the color behind it.
	// Colors of the theme (style.Palette) read as the element's theme
	// shows them.
	Color, Background style.Color
	// Link is the URL the run links to.
	Link string
	// Heading is the rank of the heading the run is in, from 1 for the
	// highest.
	Heading int
}

// AccessTextLine is where a line of an AccessText's Value shows.
type AccessTextLine struct {
	// Line is the line's index in Value, from 0: how many line feeds
	// come before it.
	Line int
	// Count is how many lines from Line the box holds, 0 for one: lines
	// collapsed under one row, as the unchanged lines a diff's separator
	// stands for, or those a fold hides.
	Count int
	// Bounds is the line's box, all its rows where it wraps, in DIPs
	// relative to the element's box.
	Bounds Rect
}

// AccessText has fn tell assistive technology the text of the element,
// a widget of your own keeping its own text, as screen readers read
// the window: fn gets t with what the element's other methods told
// (Value, Placeholder), and fills it in. Give the element a role
// (RoleTextField), a label, and Multiline and ReadOnly where they apply.
// fn runs on the main thread only while assistive technology is reading
// the window, so a large text costs nothing otherwise; mark the element
// with Repaint as what it tells changes. An element with a
// TextInputClient tells the client's text and selection by itself:
// AccessText takes their place. The last call says what is told.
//
//	ui.Box().Draw(ed.draw).Focusable().HandleTextInput(ed).
//		Role(ui.RoleTextField).Label("Notes").Multiline(true).
//		AccessText(func(t *ui.AccessText) {
//			t.Value = ed.String()
//			t.SelStart, t.SelEnd = ed.Selection()
//			t.Runs = ed.boldRuns(t.Runs)
//		})
func (el Element) AccessText(fn func(t *AccessText)) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	return el.access(func(n *platform.AccessNode) {
		t := AccessText{Value: n.Value, Placeholder: n.Placeholder, SelStart: n.SelStart, SelEnd: n.SelEnd}
		fn(&t)
		n.Value, n.Placeholder, n.ValueStart = t.Value, t.Placeholder, max(t.Start, 0)
		count := utf8.RuneCountInString(t.Value)
		clamp := func(i int) int { return min(max(i, 0), count) }
		n.SelStart, n.SelEnd = clamp(t.SelStart), clamp(t.SelEnd)
		if n.SelStart > n.SelEnd {
			n.SelStart, n.SelEnd = n.SelEnd, n.SelStart
		}
		n.TextRuns, n.LineBoxes = nil, nil
		if len(t.Runs) > 0 {
			theme := e.themeOf(id)
			rgba := func(c style.Color) [4]uint8 {
				if !c.IsSet() {
					return [4]uint8{}
				}
				c = theme.Resolve(c)
				return [4]uint8{c.R, c.G, c.B, c.A}
			}
			runs := make([]platform.AccessTextRun, 0, len(t.Runs))
			for _, r := range t.Runs {
				start, end := clamp(r.Start), clamp(r.End)
				if start >= end {
					continue
				}
				runs = append(runs, platform.AccessTextRun{
					Start: start, End: end, Family: r.Family, Size: max(r.Size, 0), Weight: int(r.Weight),
					Italic: r.Italic, Underline: r.Underline, Strikethrough: r.Strikethrough,
					Color: rgba(r.Color), Background: rgba(r.Background), Link: r.Link, Heading: max(r.Heading, 0),
				})
			}
			n.TextRuns = runs
		}
		if len(t.Lines) > 0 {
			box := e.absRect(id)
			lines := make([]platform.AccessLineBox, 0, len(t.Lines))
			for _, l := range t.Lines {
				b := l.Bounds
				lines = append(lines, platform.AccessLineBox{
					Line: max(l.Line, 0), Count: max(l.Count, 0),
					Bounds: rectF(e.posedRect(id, Rect{box.X + b.X, box.Y + b.Y, b.W, b.H})),
				})
			}
			n.LineBoxes = lines
		}
	})
}

// AccessChild is an element assistive technology reads inside an element
// of yours that has none of its own (Element.AccessChildren), as a line
// of a diff the editor draws: screen readers read it and move to it as
// any element.
type AccessChild struct {
	// Key identifies it among the children of its element, the same from
	// frame to frame, as a line's number: assistive technology keeps its
	// place on it as the others change.
	Key uint64
	// Role is what it is, RoleText for a run of text.
	Role AccessRole
	// Label names it, Value is its value, and Description tells more of
	// it, read after its name, as an element's methods of the same names.
	Label, Value, Description string
	// Bounds is its box, in DIPs relative to the element's.
	Bounds Rect
}

// AccessChildren has fn add children to the element for assistive
// technology beyond its own, with add, in the order screen readers read
// them: what a widget of your own draws as parts with no element of
// their own, as the lines of a diff in view, each read as what it is
// (RoleInsertion, RoleDeletion). They are read after the element's
// children. fn runs on the main thread only while assistive technology is
// reading the window: add only what shows, and mark the element with
// Repaint as it changes. The last call says what is added.
//
//	diff.AccessChildren(func(add func(ui.AccessChild)) {
//		for _, l := range shownLines() {
//			add(ui.AccessChild{Key: uint64(l.number), Role: ui.RoleInsertion, Label: l.text, Bounds: l.box})
//		}
//	})
func (el Element) AccessChildren(fn func(add func(c AccessChild))) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	e.x(id).accOf().accessIn = func(t *platform.AccessTree, parent int) {
		if parent < 0 {
			return
		}
		pid, box := t.Nodes[parent].ID, e.absRect(id)
		e.handle(func() {
			fn(func(c AccessChild) {
				role, states := platformRole(c.Role, false)
				if role == RoleNone {
					role = platform.RoleGroup
				}
				b := c.Bounds
				t.Nodes = append(t.Nodes, platform.AccessNode{
					ID: childAccessID(pid, c.Key), Parent: parent, Role: role, States: states,
					Label: c.Label, Value: c.Value, Description: c.Description,
					Bounds: rectF(e.posedRect(id, Rect{box.X + b.X, box.Y + b.Y, b.W, b.H})),
				})
			})
		})
	}
	return el
}

// childAccessID returns the ID of the child keyed key of the node parent
// (AccessChildren): a mix of them, as no element's (splitmix64's
// finalizer), the same from frame to frame.
func childAccessID(parent, key uint64) uint64 {
	x := parent ^ (key+1)*0x9e3779b97f4a7c15
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	// The engine's IDs are small: the high bit keeps the two apart.
	return x | 1<<63
}
