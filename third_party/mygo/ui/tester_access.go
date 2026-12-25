package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// AccessInfo is what assistive technology reads of an element of the
// window (Tester.AccessNamed, AccessByRole, AccessAll): its role, name,
// value and states, as the accessibility tree gives them to screen
// readers.
type AccessInfo struct {
	// ID identifies the element's node for as long as the element lasts,
	// the same from frame to frame.
	ID uint64
	// ParentID is the ID of the node holding this one, 0 for a root.
	ParentID uint64
	// Role is the element's role as the platforms read it: a list box's
	// is RoleList, its options RoleListItem, which are Selectable.
	Role AccessRole
	// Name is the accessible name: the Label, or the text inside the
	// element. Value is its value, as a text field's text, or what a
	// slider reads (Element.Value). Description is read after the name,
	// as a tooltip or a field's error, and Placeholder is what an empty
	// text field shows.
	Name, Value, Description, Placeholder string
	// RoleDescription is what the app calls the role in its place
	// (Element.RoleDescription); "" for the platform's name of Role.
	RoleDescription string
	// Bounds is what shows of the element's box in the window, in DIPs:
	// Find's, cut as paint cuts it: by the scroll containers and clips
	// around it, by its ClipInset and theirs, as it or an element around
	// it collapses, and to none of a face turned away (BackfaceHidden);
	// its W and H 0 where none of it shows (Offscreen).
	Bounds Rect
	// UnclippedBounds is the element's box before those cuts: where the
	// layout and the poses around it put it in the window, in DIPs, also
	// where a scroll container or a clip hides it, or the window's edges
	// cut it. Bounds is what shows of it.
	UnclippedBounds Rect
	// Checked is set on a check box, switch, radio button or menu item
	// that is on, and on a toggle button pressed; Mixed in its place on
	// one partly on.
	Checked, Mixed bool
	// Expanded is set while what the element opens shows; Expandable on
	// an item of a tree with children.
	Expanded, Expandable bool
	// Selected is set on what is chosen among others that are
	// Selectable; Multiselectable on a list, a table or a grid choosing
	// several.
	Selected, Selectable, Multiselectable bool
	// Busy is set while the element's content is about to change.
	Busy bool
	// Disabled is set on an element that takes no input, Invalid on one
	// whose value is not valid, as a field with an error.
	Disabled, Invalid bool
	// Focusable is set on an element that takes the keyboard focus, and
	// Focused on the one assistive technology has the focus on: the
	// element with it, or its active descendant (ActiveDescendant).
	Focusable, Focused bool
	// ReadOnly, Multiline, Password and Search tell of a text field.
	ReadOnly, Multiline, Password, Search bool
	// Sort is the order a table's rows are sorted in by the column whose
	// header the element is, SortNone for others.
	Sort SortDirection
	// HasPopup is the kind of popup the element opens, PopupNone for
	// none.
	HasPopup Popup
	// Controls are the accessible names of the elements the element
	// controls (Controls), DescribedBy those of the elements describing
	// it, and ErrorMessage those holding its error, in the order given.
	Controls, DescribedBy, ErrorMessage []string
	// Vertical is set on a slider going up, a separator running up and
	// down, and an element told it is vertical (Orientation); Horizontal
	// on one told it runs across. Segment is set on a segment of a
	// segmented control or a group of toggles.
	Vertical, Horizontal, Segment bool
	// Offscreen is set on an element made out of view.
	Offscreen bool
	// Current is the item the element is the current one of
	// (Element.Current), CurrentNone for none.
	Current AccessCurrent
	// AutoComplete is what the suggestions of a text field complete as
	// the user types, AutoCompleteNone for none.
	AutoComplete AutoComplete
	// KeyShortcuts are the keys that press or focus the element, as the
	// platform's menus write them, separated by spaces.
	KeyShortcuts string
	// Level is the rank of a heading, or how deep an item of a tree is,
	// from 1; 0 for other elements.
	Level int
	// PosInSet is the place of an item in its set, from 1, and SetSize
	// the size of the set; 0 when not given.
	PosInSet, SetSize int
	// RowCount and ColumnCount are how many rows and columns a table or
	// a grid has, RowIndex and ColumnIndex the place of a row or a cell
	// among them, from 1, and RowSpan and ColumnSpan how many a cell
	// covers; 0 when not given.
	RowCount, ColumnCount, RowIndex, ColumnIndex, RowSpan, ColumnSpan int
	// Min, Max and Now are the range and the value of a slider, progress
	// bar, meter or stepper; Step is how far the keys move it, 0 for
	// none.
	Min, Max, Now, Step float64
	// SelStart and SelEnd are the selection of a text field, in runes of
	// Value, the caret where they are equal (AccessText).
	SelStart, SelEnd int
	// TextRuns are the formats of the runs of a text field's Value, and
	// Lines where its lines show, their Bounds in the window, in DIPs, as
	// Bounds (AccessText). Empty for none.
	TextRuns []AccessTextRun
	Lines    []AccessTextLine
}

// AccessNamed returns what assistive technology reads of the first
// element, in the order screen readers read them, whose accessible name
// is name: its Label, or the text it shows. The tree is the one screen
// readers would get, whether or not one reads the window, and reading it
// changes nothing.
func (t *Tester) AccessNamed(name string) (AccessInfo, bool) {
	return t.accessFind(func(n *platform.AccessNode) bool { return n.Label == name })
}

// AccessByRole returns what assistive technology reads of the first
// element with role r and the accessible name name, as Testing Library's
// getByRole(role, {name}) finds it; "" for name finds the first element
// of the role whatever its name. r is the role the platforms read (a list
// box is a RoleList).
func (t *Tester) AccessByRole(r AccessRole, name string) (AccessInfo, bool) {
	return t.accessFind(func(n *platform.AccessNode) bool {
		return n.Role == r && (name == "" || n.Label == name)
	})
}

// AccessAll returns what assistive technology reads of every element of
// the window, in the order screen readers read them: to check what a
// whole view tells, as that every control has a name.
//
//	for _, a := range tt.AccessAll() {
//		if a.Role == ui.RoleButton && a.Name == "" {
//			t.Errorf("a button at %v has no name", a.Bounds)
//		}
//	}
func (t *Tester) AccessAll() []AccessInfo {
	tree, shown := t.accessShown()
	all := make([]AccessInfo, len(tree.Nodes))
	for i := range tree.Nodes {
		all[i] = t.accessInfoAt(tree, shown, i)
	}
	return all
}

// accessFind returns the info of the first node of the tree that match
// takes.
func (t *Tester) accessFind(match func(n *platform.AccessNode) bool) (AccessInfo, bool) {
	tree, shown := t.accessShown()
	for i := range tree.Nodes {
		if match(&tree.Nodes[i]) {
			return t.accessInfoAt(tree, shown, i), true
		}
	}
	return AccessInfo{}, false
}

// accessShown returns the tree assistive technology reads, and what
// shows of each of its nodes.
func (t *Tester) accessShown() (*platform.AccessTree, []Rect) {
	var shown []Rect
	t.e.accessShown = &shown
	defer func() { t.e.accessShown = nil }()
	tree := t.e.accessTree()
	return tree, shown
}

// accessInfoAt describes node i of tree, with shown, what shows of each
// node (accessShown), as its Bounds.
func (t *Tester) accessInfoAt(tree *platform.AccessTree, shown []Rect, i int) AccessInfo {
	a := accessInfo(tree, &tree.Nodes[i])
	a.UnclippedBounds = t.e.windowRect(a.Bounds)
	a.Bounds = shown[i]
	for _, l := range tree.Nodes[i].LineBoxes {
		b := l.Bounds
		a.Lines = append(a.Lines, AccessTextLine{Line: l.Line, Count: l.Count,
			Bounds: t.e.windowRect(Rect{float32(b.X), float32(b.Y), float32(b.W), float32(b.H)})})
	}
	return a
}

// accessInfo describes n, a node of tree.
func accessInfo(tree *platform.AccessTree, n *platform.AccessNode) AccessInfo {
	s := n.States
	on := func(st platform.AccessStates) bool { return s&st != 0 }
	names := func(ids []uint64) []string {
		var out []string
		for _, id := range ids {
			for i := range tree.Nodes {
				if tree.Nodes[i].ID == id {
					out = append(out, tree.Nodes[i].Label)
					break
				}
			}
		}
		return out
	}
	sort := SortNone
	switch {
	case on(platform.AccessSortAscending):
		sort = SortAscending
	case on(platform.AccessSortDescending):
		sort = SortDescending
	case on(platform.AccessSortOther):
		sort = SortOther
	}
	// The choice among tabs, a tree's items, the rows of a list and the
	// cells of a grid is AccessChecked as the platforms read it: it is
	// Selected, not Checked.
	chosen := false
	switch n.Role {
	case platform.RoleTab, platform.RoleTreeItem, platform.RoleRow, platform.RoleListItem, platform.RoleCell, platform.RoleColumnHeader, platform.RoleRowHeader:
		chosen = on(platform.AccessChecked)
	}
	var parentID uint64
	if n.Parent >= 0 && n.Parent < len(tree.Nodes) {
		parentID = tree.Nodes[n.Parent].ID
	}
	b := n.Bounds
	return AccessInfo{
		ID: n.ID, ParentID: parentID,
		Role: n.Role, Name: n.Label, Value: n.Value, Description: n.Description, Placeholder: n.Placeholder,
		RoleDescription: n.RoleDescription,
		Bounds:          Rect{float32(b.X), float32(b.Y), float32(b.W), float32(b.H)},
		Checked:         on(platform.AccessChecked) && !chosen, Mixed: on(platform.AccessMixed),
		Expanded: on(platform.AccessExpanded), Expandable: on(platform.AccessExpandable),
		Selected: on(platform.AccessSelected) || chosen, Selectable: on(platform.AccessSelectable),
		Multiselectable: on(platform.AccessMultiselectable),
		Busy:            on(platform.AccessBusy),
		Disabled:        on(platform.AccessDisabled), Invalid: on(platform.AccessInvalid),
		Focusable: on(platform.AccessFocusable), Focused: tree.Focus == n.ID,
		ReadOnly: on(platform.AccessReadOnly), Multiline: on(platform.AccessMultiline),
		Password: on(platform.AccessPassword), Search: on(platform.AccessSearch),
		Sort: sort, HasPopup: n.HasPopup,
		Controls: names(n.Controls), DescribedBy: names(n.DescribedBy), ErrorMessage: names(n.ErrorMessage),
		Vertical: on(platform.AccessVertical), Horizontal: on(platform.AccessHorizontal),
		Segment: on(platform.AccessSegment), Offscreen: on(platform.AccessOffscreen),
		Current: n.Current, AutoComplete: n.AutoComplete, KeyShortcuts: n.KeyShortcuts,
		Level: n.Level, PosInSet: n.PosInSet, SetSize: n.SetSize,
		RowCount: n.RowCount, ColumnCount: n.ColCount, RowIndex: n.RowIndex, ColumnIndex: n.ColIndex,
		RowSpan: n.RowSpan, ColumnSpan: n.ColSpan,
		Min: n.Min, Max: n.Max, Now: n.Now, Step: n.Step,
		SelStart: n.SelStart, SelEnd: n.SelEnd, TextRuns: accessRuns(n.TextRuns),
	}
}

// accessRuns returns runs as an AccessText tells them.
func accessRuns(runs []platform.AccessTextRun) []AccessTextRun {
	if len(runs) == 0 {
		return nil
	}
	color := func(c [4]uint8) style.Color {
		if c == ([4]uint8{}) {
			return style.Color{}
		}
		return style.RGBA(c[0], c[1], c[2], float32(c[3])/255)
	}
	out := make([]AccessTextRun, len(runs))
	for i, r := range runs {
		out[i] = AccessTextRun{Start: r.Start, End: r.End, Family: r.Family, Size: r.Size, Weight: style.Weight(r.Weight),
			Italic: r.Italic, Underline: r.Underline, Strikethrough: r.Strikethrough,
			Color: color(r.Color), Background: color(r.Background), Link: r.Link, Heading: r.Heading}
	}
	return out
}
