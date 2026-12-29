package ui

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
)

// AccessRole is what an element is to assistive technology. Its methods
// tell what nodes of a role hold:
//
//	Tabular() bool                     rows of cells: tables, grids and tree grids
//	Ranged() bool                      a value in a range (Min, Max and Now)
//	Live() (live string, atomic bool)  the aria-live and aria-atomic of a live region's role
type AccessRole = platform.AccessRole

// Roles.
const (
	RoleGroup     = platform.RoleGroup
	RoleText      = platform.RoleText
	RoleButton    = platform.RoleButton
	RoleLink      = platform.RoleLink
	RoleCheckBox  = platform.RoleCheckBox
	RoleSwitch    = platform.RoleSwitch
	RoleSlider    = platform.RoleSlider
	RoleProgress  = platform.RoleProgress
	RoleTextField = platform.RoleTextField
	RoleImage     = platform.RoleImage
	RoleList      = platform.RoleList
	RoleListItem  = platform.RoleListItem
	RoleScroll    = platform.RoleScroll
	RoleDialog    = platform.RoleDialog

	RoleAlertDialog      = platform.RoleAlertDialog
	RolePopup            = platform.RolePopup
	RoleTooltip          = platform.RoleTooltip
	RoleMenu             = platform.RoleMenu
	RoleMenuItem         = platform.RoleMenuItem
	RoleMenuItemCheckBox = platform.RoleMenuItemCheckBox
	RoleMenuItemRadio    = platform.RoleMenuItemRadio
	RoleMenuButton       = platform.RoleMenuButton
	RolePopUpButton      = platform.RolePopUpButton
	RoleComboBox         = platform.RoleComboBox
	RoleSeparator        = platform.RoleSeparator
	RoleStatus           = platform.RoleStatus
	RoleTable            = platform.RoleTable
	RoleRow              = platform.RoleRow
	RoleCell             = platform.RoleCell
	RoleColumnHeader     = platform.RoleColumnHeader
	RoleTree             = platform.RoleTree
	RoleTreeItem         = platform.RoleTreeItem
	RoleGrid             = platform.RoleGrid
	// The roles of navigation and structure.
	RoleTabList    = platform.RoleTabList
	RoleTab        = platform.RoleTab
	RoleTabPanel   = platform.RoleTabPanel
	RoleRadioGroup = platform.RoleRadioGroup
	RoleRadio      = platform.RoleRadio
	// RoleToggleButton is a button that stays pressed, as a Toggle.
	RoleToggleButton = platform.RoleToggleButton
	RoleSplitter     = platform.RoleSplitter
	RoleToolbar      = platform.RoleToolbar
	RoleDisclosure   = platform.RoleDisclosure
	RoleNavigation   = platform.RoleNavigation
	RoleMeter        = platform.RoleMeter
	RoleStepper      = platform.RoleStepper
	RoleColorWell    = platform.RoleColorWell
	// RoleDeletion and RoleInsertion hold content removed from or added
	// to a document, as a diff's lines or a price struck out.
	RoleDeletion  = platform.RoleDeletion
	RoleInsertion = platform.RoleInsertion
	// RoleHeading is the title of a section; RoleRegion a landmark with a
	// name, as a panel screen readers list and jump to.
	RoleHeading = platform.RoleHeading
	RoleRegion  = platform.RoleRegion
	// RoleMenuBar holds the menus' titles along a window.
	RoleMenuBar = platform.RoleMenuBar
	// RoleLog, RoleTimer and RoleAlert are live regions: what is added
	// to a log is read out, an alert as it shows, at once.
	RoleLog   = platform.RoleLog
	RoleTimer = platform.RoleTimer
	RoleAlert = platform.RoleAlert
	// RoleRowHeader is the cell of a table's row naming the row.
	RoleRowHeader = platform.RoleRowHeader
	// RoleTreeGrid is a grid whose rows open and close as a tree's items.
	RoleTreeGrid = platform.RoleTreeGrid
	// Landmarks: what searches, a self-contained piece of content, the
	// main content, the top bar, what tells of the content (a footer), what
	// completes it (an aside), and a form.
	RoleSearch        = platform.RoleSearch
	RoleArticle       = platform.RoleArticle
	RoleMain          = platform.RoleMain
	RoleBanner        = platform.RoleBanner
	RoleContentInfo   = platform.RoleContentInfo
	RoleComplementary = platform.RoleComplementary
	RoleForm          = platform.RoleForm
)

// RoleListBox is a list of options to choose from, as ARIA's listbox, and
// RoleOption one of its options, selected while Checked, as ARIA's
// aria-selected: what a list of your own offers, as suggestions at a
// text area's caret. Assistive technology reads them as a list whose
// items are chosen; the popups of SelectBase and ComboboxBase are list
// boxes.
const (
	RoleListBox AccessRole = 0xFE - iota
	RoleOption
)

// platformRole returns the role assistive technology reads for r, and the
// states it adds: a list box's are a list's, its options selectable list
// items.
func platformRole(r AccessRole, checked bool) (platform.AccessRole, platform.AccessStates) {
	switch r {
	case RoleListBox:
		// Choosing its options, as ARIA's listbox.
		return platform.RoleList, platform.AccessSelectable
	case RoleOption:
		if checked {
			return platform.RoleListItem, platform.AccessSelectable | platform.AccessSelected
		}
		return platform.RoleListItem, platform.AccessSelectable
	}
	return r, 0
}

// accessTree describes the window to assistive technology: the nodes
// that say something, in tree order.
func (e *engine) accessTree() *platform.AccessTree {
	t := new(platform.AccessTree)
	e.accessTreeIn(t, false)
	return t
}

// accessTreeIn makes the tree accessTree returns in t, reusing the memory
// of its nodes; with reuse, the tree told next, taking what did not change
// from the one told last (accessReuse).
func (e *engine) accessTreeIn(t *platform.AccessTree, tell bool) {
	// A tree to tell records where its nodes are, for the next to take
	// them (record), and takes them from the last, unless what the whole
	// tree depends on changed (reuse).
	record := tell
	reuse := tell && e.startAccessReuse()
	e.accessDerivedNew = e.accessDerivedNew[:0]
	*t = platform.AccessTree{Nodes: t.Nodes[:0], Focus: uint64(e.focused)}
	if x := e.ext[e.focused]; x != nil {
		// The child it has assistive technology focus, as a calendar's
		// day, or the row of a list the keys move from.
		h, ok := x.acc.rel.(activeHolder)
		if !ok {
			h, ok = x.scroll.virt.(activeHolder)
		}
		if !ok {
			// A widget's, as a sidebar's item chosen.
			h, ok = x.widget.(activeHolder)
		}
		if ok {
			if id := h.activeNode(); id != 0 && e.shown(id) {
				t.Focus = uint64(id)
			}
		}
	}
	if len(e.announcing) > 0 || len(e.saidNow) > 0 {
		// What the app announced, and the titles of pages as they show.
		t.Announcements = append(slices.Clone(e.saidNow), e.announcing...)
	}
	// off says the node is unavailable (AccessDisabled), gone that it is
	// disabled, scrolled that a scroll container holds it, and inText
	// that it is inside a text, in its lines (inline.go): the text reads
	// its words, which it then does not again.
	// shown notes what of box shows inside clip as node i's Visible, and
	// says whether none of it shows though it has room, as a row a list
	// made past its edges (AccessOffscreen).
	shown := func(i int, box, clip Rect) bool {
		v := box.Intersect(clip)
		if v.Empty() {
			v = Rect{box.X, box.Y, 0, 0}
		}
		t.Nodes[i].Visible = rectF(v)
		return v.Empty() && !box.Empty()
	}
	// clip is what the window shows of the content around the node: the
	// boxes, inside their borders, of the ancestors that clip, and the
	// parts of the ancestors that paint (paintedPart), which the node
	// cuts by its own.
	// walk describes id and what is inside it, under the node at parent,
	// and reports whether what it described depends on more than the
	// nodes marked (volatile, accessReuse). rolesSame tells that the
	// nodes around it have the roles they had in the tree told last.
	var walk func(id nodeID, parent int, off, gone, scrolled, inText, rolesSame bool, clip Rect) bool
	walk = func(id nodeID, parent int, off, gone, scrolled, inText, rolesSame bool, clip Rect) (volatile bool) {
		n := e.n(id)
		if n.flags&(flagHidden|flagExiting) != 0 || e.style(id).Invisible || e.inertRoot(id) {
			// Nor is what is going, as a page a Router leaves.
			return false
		}
		if n.deferred {
			e.realize(id)
			n = e.n(id)
		}
		// What is in a disabled element is too.
		gone = gone || n.flags&flagDisabled != 0
		off = off || gone
		x := e.ext[id]
		if x != nil {
			if x.accessHidden {
				return false
			}
			off = off || x.accessDisabled
		}
		if n.kind != kindGroup {
			if n.lifted {
				// Flying, it paints in the window's clip (paintLifted).
				clip = Rect{0, 0, e.width, e.height}
			}
			if part, ok := e.paintedPart(id); ok {
				clip = clip.Intersect(part)
			}
		}
		// The clip it is entered under, as accessReuse compares it: not
		// yet cut by its own overflow.
		entry, entered := accessEntry(off, gone, scrolled, inText), clip
		if reuse && rolesSame && e.accessReuse(t, id, n, parent, entry, clip) {
			return false
		}
		if record {
			n.dirty &^= dirtyAccess | dirtyAccess<<16
		}
		start := len(t.Nodes)
		// What reads more than its node's state: the app's Access
		// function, a TextInputClient whose text and selection live
		// outside the node, nodes it names (relations, Controls), nodes
		// added (accessIn), and its parent's node standing for it (fold).
		isClient := false
		if x != nil {
			_, isClient = x.widget.(*clientEditor)
		}
		volatile = x != nil && (x.acc.access != nil || x.acc.rel != nil || len(x.acc.controls) > 0 || x.acc.accessIn != nil || x.accessFold || isClient)
		childRoles := rolesSame
		at := parent
		leaf := false
		if n.kind != kindGroup && e.says(id) && !(inText && e.plainText(id)) {
			// Made in its place in the tree, which keeps its memory from
			// frame to frame (tellAccess): a node of its own would be one
			// more allocation a node a frame, as the describers take it.
			t.Nodes = append(t.Nodes, platform.AccessNode{ID: uint64(id), Parent: parent, Bounds: rectF(e.shownBox(id))})
			e.accessDerivedNew = append(e.accessDerivedNew, false)
			an := &t.Nodes[len(t.Nodes)-1]
			if x != nil {
				an.Role, an.Label, an.Value = x.role, x.label, x.acc.value
				an.Min, an.Max, an.Now = x.acc.min, x.acc.max, x.acc.now
				an.Description = x.acc.desc
				an.PosInSet, an.SetSize, an.Level = x.acc.posInSet, x.acc.setSize, x.acc.level
				if an.PosInSet == 0 && an.SetSize == 0 && n.parent != 0 && e.n(n.parent).flags&flagVirtual != 0 {
					if px := e.ext[n.parent]; px != nil {
						if rp, ok := px.scroll.virt.(virtualRowHost); ok {
							an.PosInSet, an.SetSize = rp.rowPosition(id)
						}
					}
				}
				an.States |= x.states
				if (x.role == platform.RoleTab || x.role == platform.RoleTreeItem) && !e.focusesAsRow(id) {
					// A tab or an item of a tree told it is selected
					// (AccessSelected) is, but is not chosen among others,
					// as a row, a cell or an option is: but for the rows
					// of a tree choosing them.
					an.States &^= platform.AccessSelectable
				}
				for _, c := range x.acc.controls {
					if cid := c.node(); cid != 0 {
						an.Controls = append(an.Controls, uint64(cid))
					}
				}
			}
			if n.kind == kindText {
				// A text is read as text unless given a role, as a cell
				// or an alert.
				if an.Role == platform.RoleGroup {
					an.Role = platform.RoleText
				}
				if an.Label == "" {
					an.Label = e.readText(id)
				}
			}
			if (n.flags&flagFocusable != 0 || e.focusesAsRow(id)) && n.flags&flagDisabled == 0 && !e.inert(id) {
				an.States |= platform.AccessFocusable
			}
			if off {
				an.States |= platform.AccessDisabled
			}
			if n.state&stateChecked != 0 {
				an.States |= platform.AccessChecked
			}
			if an.Role >= RoleOption {
				var st platform.AccessStates
				selected := n.state&stateChecked != 0
				if an.States&platform.AccessSelectable != 0 {
					// AccessSelected says which is selected.
					selected = an.States&platform.AccessSelected != 0
				}
				an.Role, st = platformRole(an.Role, selected)
				an.States = an.States&^(platform.AccessChecked|platform.AccessSelected) | st
			}
			if an.Role == platform.RoleMenuButton {
				// It opens a menu as it is pressed (aria-haspopup="menu"),
				// unless its widget or the app (HasPopup) says otherwise.
				an.HasPopup = platform.PopupMenu
			}
			if x != nil {
				if d, ok := x.widget.(accessDescriber); ok {
					d.describe(an)
				}
				if x.acc.rel != nil {
					// What names, describes and invalidates it (form.go).
					x.acc.rel.describe(an)
				}
				if x.acc.props != nil {
					// What the app told of it (access_props.go), keeping read-only,
					// multiline and placeholder only on roles that have them.
					before := an.States
					beforePlaceholder := an.Placeholder
					x.acc.props.describe(an)
					const own = platform.AccessReadOnly | platform.AccessMultiline
					keep := platform.AccessStates(0)
					if !e.toldReadOnly(t, x, an) || isClient && before&platform.AccessReadOnly != 0 {
						keep |= platform.AccessReadOnly
					}
					if an.Role != platform.RoleTextField || editsText(x) {
						keep |= platform.AccessMultiline
						if an.Role != platform.RoleComboBox || editsText(x) {
							an.Placeholder = beforePlaceholder
						}
					}
					an.States = an.States&^(own&keep) | before&own&keep
				}
			}
			if cellRole(an.Role) {
				// A cell covering several columns or rows of its table, as
				// its grid lays it out (aria-colspan, aria-rowspan).
				an.ColSpan, an.RowSpan = e.cellSpan(id)
			}
			if !gone {
				an.Actions |= e.accessActions(id, an, scrolled)
			}
			if x != nil && x.acc.access != nil {
				e.handle(func() { x.acc.access(an) })
			}
			if an.Role == platform.RoleSeparator && an.States&(platform.AccessVertical|platform.AccessHorizontal) == 0 && n.h > n.w {
				// A rule taller than wide runs up and down, unless told,
				// by Orientation or Access.
				an.States |= platform.AccessVertical
			}
			// What shows of it, of the box the app may have made its own
			// (Access), as a split's divider as wide as its handle.
			if b := an.Bounds; shown(len(t.Nodes)-1, Rect{float32(b.X), float32(b.Y), float32(b.W), float32(b.H)}, clip) {
				an.States |= platform.AccessOffscreen
			}
			if an.States&platform.AccessMultiselectable != 0 && (an.Role.Tabular() || an.Role == platform.RoleList || an.Role == platform.RoleTree) {
				// Choosing several of its rows, it chooses them.
				an.States |= platform.AccessSelectable
			}
			if an.Role == RoleNone {
				// Read as a group where it takes the focus, as ARIA has it.
				an.Role = platform.RoleGroup
			}
			// The children of a button, a check box or a slider are
			// presentational: it reads alone, named by what is inside it.
			if leaf = n.kind != kindText && presentational(an.Role); leaf && an.Label == "" {
				an.Label = e.innerText(id)
			} else if an.Label == "" && n.kind != kindText && namedByContent(an.Role) {
				// Rows, items, headers, headings, links and statuses are
				// named by their content too, and show what is inside
				// them, as a toast's button or a header's sort button.
				an.Label = e.innerText(id)
			}
			if n.flags&flagTip != 0 && x != nil && x.acc.desc != "" && x.acc.desc == an.Label {
				// A tip repeating the name would be read twice (as HTML-AAM
				// has it of title).
				an.Description = dropLines(an.Description, x.acc.desc)
			}
			if (an.Role == platform.RoleRegion || an.Role == platform.RoleForm) && an.Label == "" {
				// Only a region or a form with a name is a landmark.
				an.Role = platform.RoleGroup
			}
			if x != nil && x.accessFold && parent >= 0 {
				// Its parent's node stands for it.
				p := &t.Nodes[parent]
				p.States |= an.States & (platform.AccessFocusable | platform.AccessSelectable | platform.AccessMultiselectable)
				if p.SetSize == 0 {
					p.SetSize = an.SetSize
				}
				if t.Focus == uint64(id) {
					t.Focus = p.ID
				}
				*an = platform.AccessNode{}
				t.Nodes = t.Nodes[:len(t.Nodes)-1]
				e.accessDerivedNew = e.accessDerivedNew[:len(e.accessDerivedNew)-1]
			} else {
				at = len(t.Nodes) - 1
				if reuse {
					childRoles = rolesSame && e.accessRoleWas(id, an.Role)
				}
			}
		}
		if st := e.style(id); n.kind != kindGroup && st.clips() {
			clip = clip.Intersect(st.clipTo(e.innerBox(id)))
		}
		if x != nil && x.acc.accessIn != nil {
			// The nodes it adds show inside it.
			from := len(t.Nodes)
			x.acc.accessIn(t, at)
			for len(e.accessDerivedNew) < len(t.Nodes) {
				e.accessDerivedNew = append(e.accessDerivedNew, false)
			}
			for i := from; i < len(t.Nodes); i++ {
				b := t.Nodes[i].Bounds
				if shown(i, Rect{float32(b.X), float32(b.Y), float32(b.W), float32(b.H)}, clip) {
					t.Nodes[i].States |= platform.AccessOffscreen
				}
			}
		}
		if leaf {
			if record {
				e.recordAccess(id, n, start, len(t.Nodes), entry, entered, volatile)
			}
			return volatile
		}
		if x != nil && (x.scroll.virt != nil || x.scroll.contentH != 0 || x.scroll.contentW != 0) {
			scrolled = true
		}
		inText = inText || n.kind == kindText
		for c := n.first; c != 0; c = e.n(c).next {
			if walk(c, at, off, gone, scrolled, inText, childRoles, clip) {
				volatile = true
			}
		}
		if record {
			e.recordAccess(id, n, start, len(t.Nodes), entry, entered, volatile)
		}
		return volatile
	}
	window := Rect{0, 0, e.width, e.height}
	// What a modal layer covers is not seen.
	start := 0
	if m := e.topModal(); m >= 0 {
		start = m
	} else {
		walk(e.root, -1, false, false, false, false, true, window)
	}
	for _, l := range e.layers[start:] {
		walk(l.root, -1, false, false, false, false, true, window)
	}
	e.gridChoice(t)
	setPositions(t, e.accessDerivedNew)
}

// innerBox returns id's box in the window inside its border, where it
// clips what it holds, as CSS clips to the padding box.
func (e *engine) innerBox(id nodeID) Rect {
	r := e.shownBox(id)
	t, rr, b, l := e.style(id).borders()
	return Rect{r.X + l, r.Y + t, max(r.W-l-rr, 0), max(r.H-t-b, 0)}
}

// paintedPart returns the part of id's box that paints, of it and of
// what is inside it, as the box bounding it in the window, posed, and
// whether it is not all of it: what its ClipInset leaves of the part
// visiblePart says shows.
func (e *engine) paintedPart(id nodeID) (Rect, bool) {
	st := e.paintStyle(id)
	collapsing := e.n(id).flags&flagMoving != 0 && e.ext[id].more.motion.collapse < 1
	if !collapsing && !st.Collapse && !st.BackfaceHidden && !st.ClipInset.IsSet() {
		return Rect{}, false
	}
	box := e.absRect(id)
	part, cut := e.visiblePart(id, box)
	if st.ClipInset.IsSet() {
		in := st.ClipInset.Edges(box.W, box.H)
		inset := Rect{box.X + in[3], box.Y + in[0], box.W - in[1] - in[3], box.H - in[0] - in[2]}
		if cut {
			inset = inset.Intersect(part)
		}
		part, cut = inset, true
	}
	if !cut {
		return Rect{}, false
	}
	if part.Empty() {
		// Posed, an empty part may bound some room.
		return Rect{}, true
	}
	return e.posedRect(id, part), true
}

// setPositions gives the options of a list box, the items of a menu and
// the tabs of a tab list their places among their siblings of the kind,
// where the app gave none (PositionInSet), as browsers do for ARIA's:
// screen readers read the option the arrows are on as "2 of 5".
func setPositions(t *platform.AccessTree, derived []bool) {
	if len(derived) == len(t.Nodes) {
		// The places it gave in the last tree, of the nodes taken from
		// it, it gives again: the sets may have changed around them.
		for i, d := range derived {
			if d {
				t.Nodes[i].PosInSet, t.Nodes[i].SetSize = 0, 0
				derived[i] = false
			}
		}
	} else {
		derived = nil
	}
	var sizes map[int]int
	member := func(i int) (parent int, ok bool) {
		n := &t.Nodes[i]
		if n.Parent < 0 {
			return 0, false
		}
		p := &t.Nodes[n.Parent]
		switch n.Role {
		case platform.RoleListItem:
			ok = p.Role == platform.RoleList && p.States&platform.AccessSelectable != 0
		case platform.RoleMenuItem, platform.RoleMenuItemCheckBox, platform.RoleMenuItemRadio:
			ok = p.Role == platform.RoleMenu || p.Role == platform.RoleMenuBar
			if p.Role == platform.RoleGroup && p.Parent >= 0 {
				// A group of a menu's items (MenuParts.Group), which
				// count on their own.
				r := t.Nodes[p.Parent].Role
				ok = r == platform.RoleMenu || r == platform.RoleMenuBar
			}
		case platform.RoleTab:
			ok = p.Role == platform.RoleTabList
		}
		return n.Parent, ok
	}
	for i := range t.Nodes {
		if p, ok := member(i); ok {
			if sizes == nil {
				sizes = map[int]int{}
			}
			sizes[p]++
		}
	}
	if sizes == nil {
		return
	}
	at := map[int]int{}
	for i := range t.Nodes {
		if p, ok := member(i); ok {
			at[p]++
			if n := &t.Nodes[i]; n.PosInSet == 0 && n.SetSize == 0 {
				n.PosInSet, n.SetSize = at[p], sizes[p]
				if derived != nil {
					derived[i] = true
				}
			}
		}
	}
}

// accessActions returns what assistive technology may do to the node an
// describes, which the platforms offer it (VoiceOver's press, UIA's
// patterns, ATK's actions): focus it where it takes the focus, press
// what takes presses, step sliders and steppers, open and close what
// opens, set the value of a text it edits, and scroll into view what a
// scroll container holds. What is unavailable (AccessDisabled, as ARIA's
// aria-disabled) is focused and scrolled to, but not operated; a
// disabled element takes none of them, nor what is read-only a new value.
func (e *engine) accessActions(id nodeID, an *platform.AccessNode, scrolled bool) platform.AccessActions {
	n := e.n(id)
	var a platform.AccessActions
	if scrolled {
		a |= platform.ActionScrollIntoView
	}
	if an.States&platform.AccessFocusable != 0 {
		a |= platform.ActionFocus
	}
	if n.flags&flagClickable != 0 && !e.pointerOnly(id) || an.Role == platform.RoleLink && an.States&platform.AccessFocusable != 0 {
		a |= platform.ActionPress
	}
	if an.Role == platform.RoleSlider || an.Role == platform.RoleStepper {
		a |= platform.ActionIncrement | platform.ActionDecrement
	}
	if an.States&platform.AccessExpandable != 0 {
		a |= platform.ActionExpand
	}
	if x := e.ext[id]; x != nil {
		if _, ok := x.widget.(accessEditor); ok || x.acc.setRange != nil {
			a |= platform.ActionSetValue
		}
	}
	if an.States&platform.AccessReadOnly != 0 {
		a &^= platform.ActionSetValue | platform.ActionIncrement | platform.ActionDecrement
	}
	if an.States&platform.AccessDisabled != 0 {
		a &= platform.ActionFocus | platform.ActionScrollIntoView
	}
	return a
}

// pointerOnly reports whether the presses of id are a gesture of the
// pointer alone (nodeExt.pointerOnly).
func (e *engine) pointerOnly(id nodeID) bool {
	x := e.ext[id]
	return x != nil && x.pointerOnly
}

// gridChoice makes a table or a grid whose rows or cells say whether they
// are chosen (AccessSelected) one that chooses them, as ARIA's grid holds
// its gridcells' aria-selected, and gives the word for a chosen cell
// while one says so.
func (e *engine) gridChoice(t *platform.AccessTree) {
	for i := range t.Nodes {
		n := &t.Nodes[i]
		cell := cellRole(n.Role)
		if !cell && n.Role != platform.RoleRow || n.States&platform.AccessSelectable == 0 {
			continue
		}
		if cell && t.Selected == "" {
			t.Selected = l10n.In((&Context{e: e}).Locale()).Selected()
		}
		for p := n.Parent; p >= 0; p = t.Nodes[p].Parent {
			if r := t.Nodes[p].Role; r == platform.RoleTable || r == platform.RoleGrid || r == platform.RoleTreeGrid {
				t.Nodes[p].States |= platform.AccessSelectable
				break
			}
		}
	}
}

// toldReadOnly reports whether the element x describes as an, of the
// tree t made so far, tells assistive technology the read-only state the
// app gives it (ReadOnly): the roles ARIA's aria-readonly is supported
// on, with the cells, row headers and column headers of a grid or a tree
// grid, which a table's do not have. A control of MyGo's own, with its
// behavior, decides for itself, as a text field with an editor of
// MyGo's does.
func (e *engine) toldReadOnly(t *platform.AccessTree, x *nodeExt, an *platform.AccessNode) bool {
	if an.Role == platform.RoleTextField {
		return !editsText(x)
	}
	if x.control || editsText(x) {
		return false
	}
	switch an.Role {
	case platform.RoleComboBox, platform.RoleCheckBox, platform.RoleSwitch, platform.RoleSlider, platform.RoleStepper,
		platform.RoleRadioGroup, platform.RoleGrid, platform.RoleTreeGrid:
		return true
	case platform.RoleList:
		return x.role == RoleListBox
	}
	if cellRole(an.Role) {
		// A cell of a table is only a cell; of a grid, a grid cell.
		for p := an.Parent; p >= 0; p = t.Nodes[p].Parent {
			if r := t.Nodes[p].Role; r.Tabular() {
				return r != platform.RoleTable
			}
		}
	}
	return false
}

// editsText reports whether x is a text MyGo's editor edits, which tells
// whether it is read-only and takes several lines itself; a
// TextInputClient's is the app's to tell.
func editsText(x *nodeExt) bool {
	if _, ok := x.widget.(*clientEditor); ok {
		return false
	}
	_, ok := x.widget.(accessEditor)
	return ok
}

// control marks the element a control of MyGo's own, which tells
// assistive technology whether it is read-only itself (toldReadOnly).
func (el Element) control() Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).control = true
	}
	return el
}

// cellSpan returns how many columns and rows element id spans, as its
// s.ColumnSpan and s.RowSpan set them, 0 for one: a span to the last
// line counts those its parent's grid sets, and is 0 outside one.
func (e *engine) cellSpan(id nodeID) (cols, rows int) {
	cs := e.style(id)
	if cs.ColumnSpan == 0 && cs.RowSpan == 0 {
		return 0, 0
	}
	var nc, nr int
	p := e.n(id).parent
	for p != 0 && e.n(p).kind == kindGroup {
		p = e.n(p).parent
	}
	if p != 0 {
		ps := e.style(p)
		nc, nr = ps.Columns.Len(), ps.Rows.Len()
	}
	span := func(n, start int16, lines int) int {
		v := int(n)
		if v < 0 {
			v = lines - max(int(start)-1, 0) // as layout places it
		}
		if v <= 1 {
			return 0
		}
		return v
	}
	return span(cs.ColumnSpan, cs.ColumnStart, nc), span(cs.RowSpan, cs.RowStart, nr)
}

// cellRole reports whether nodes of role r are cells of a table, headers
// included.
func cellRole(r platform.AccessRole) bool {
	return r == platform.RoleCell || r == platform.RoleColumnHeader || r == platform.RoleRowHeader
}

// platformChoice says the choice among rows, items, tabs and cells as the
// platforms read it: AccessChecked where AccessSelected says it.
func platformChoice(t *platform.AccessTree) {
	for i := range t.Nodes {
		n := &t.Nodes[i]
		if n.States&platform.AccessSelected == 0 {
			continue
		}
		switch n.Role {
		case platform.RoleTab, platform.RoleTreeItem, platform.RoleRow, platform.RoleListItem,
			platform.RoleCell, platform.RoleColumnHeader, platform.RoleRowHeader:
			n.States = n.States&^platform.AccessSelected | platform.AccessChecked
		}
	}
}

// namedByContent reports whether an element of role r without a Label is
// named by the texts inside it, as ARIA names rows, list items, headers,
// headings, links, statuses and tooltips from their content, while it
// shows what is inside it too.
func namedByContent(r platform.AccessRole) bool {
	switch r {
	case platform.RoleListItem, platform.RoleRow, platform.RoleTreeItem,
		platform.RoleColumnHeader, platform.RoleRowHeader, platform.RoleHeading, platform.RoleLink, platform.RoleStatus, platform.RoleTooltip:
		return true
	}
	return false
}

// says reports whether a node has something to tell assistive
// technology: a role, a name, a text or the focus.
func (e *engine) says(id nodeID) bool {
	n := e.n(id)
	if n.kind == kindText {
		// A text is what it reads, whatever its role.
		return true
	}
	x := e.ext[id]
	if x != nil && x.role == RoleNone {
		// Left out, clickable too, but where it takes the focus, as
		// ARIA has it.
		return n.flags&flagFocusable != 0
	}
	if n.flags&(flagFocusable|flagClickable) != 0 {
		return true
	}
	if x != nil && x.role == RoleImage && x.label == "" && !propsSay(x.acc.props) {
		// An image or an icon without a name only decorates.
		return false
	}
	return x != nil && (x.role != 0 || x.label != "" || propsSay(x.acc.props))
}

// propsSay reports whether p tells assistive technology something: not
// states that are all off, as a region's Busy once it loaded.
func propsSay(p propsTeller) bool {
	if a, ok := p.(*accessProps); ok {
		return a.on != 0 || a.has != 0
	}
	return p != nil
}

// readText returns what assistive technology reads of text id: its
// text, with the elements in its lines as their names (inline.go).
func (e *engine) readText(id nodeID) string {
	if e.inline != nil && e.n(id).first != 0 {
		return e.inline.label(id)
	}
	return e.texts[id]
}

// plainText reports whether id is a text and no more: no control, and
// read as text.
func (e *engine) plainText(id nodeID) bool {
	n := e.n(id)
	x := e.ext[id]
	return n.kind == kindText && n.flags&(flagFocusable|flagClickable) == 0 && (x == nil || x.role == 0 && x.acc.props == nil)
}

func rectF(r Rect) platform.RectF {
	return platform.RectF{X: float64(r.X), Y: float64(r.Y), W: float64(r.W), H: float64(r.H)}
}

// Key names the element for plugins/automation, whose clients find it by
// it (key=add) across runs, as they find the rows of For and of the
// collections by theirs. Keys are compared as JSON writes them.
//
// Two elements under one parent given one key are told with where the
// second was given, which the log tells.
func (el Element) Key(k any) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		if e.siblingKeyed(id, k) {
			e.keyGivenTwice(k, 1)
		}
		e.setNodeKey(id, k)
	}
	return el
}

// accessExpander is a widget whose element assistive technology expands
// and collapses, as a tree's row.
type accessExpander interface{ accessExpand(open bool) }

// accessEditor is a widget whose text assistive technology edits: a text
// input's editor, reached through this interface so that apps without
// one link none of it.
type accessEditor interface {
	// accessEdit selects (AccessSelectText), replaces (AccessSetValue) or
	// types (AccessInsertText) as ev asks.
	accessEdit(ev platform.SurfaceEvent)
}

// accessFocuser is a widget that takes assistive technology's focus its own
// way, as a sidebar's item, which its sidebar chooses: accessFocus reports
// whether it did.
type accessFocuser interface {
	accessFocus(e *engine, id nodeID) bool
}

// accessFolder is the widget of an element whose node stands for one
// inside it that takes the focus (nodeExt.accessFold): assistive
// technology focusing it focuses that one.
type accessFolder struct{ inner nodeID }

func (f accessFolder) accessFocus(e *engine, id nodeID) bool {
	e.setFocus(f.inner, true)
	e.reveal(id)
	return true
}

// rowFocuser is a list whose rows assistive technology's focus chooses,
// as the keys moving to them do: focusRow reports whether it chose row
// id.
type rowFocuser interface {
	focusRow(id nodeID) bool
	// choosesRows reports whether focusing a row chooses it.
	choosesRows() bool
}

// focusesAsRow reports whether node id is a row of a list that assistive
// technology's focus chooses, which takes it as the keys moving to it
// do, though the list keeps the keyboard's focus.
func (e *engine) focusesAsRow(id nodeID) bool {
	px := e.ext[e.n(id).parent]
	if px == nil || px.keepFocusIn {
		// A list whose rows another control chooses (KeepFocus).
		return false
	}
	f, ok := px.scroll.virt.(rowFocuser)
	return ok && f.choosesRows()
}

// accessAction does what assistive technology, or plugins/automation,
// asked of a node, as the pointer or keyboard would.
func (e *engine) accessAction(ev platform.SurfaceEvent) {
	if ev.ID&linkNodeID != 0 && ev.ID&pageNodeID == 0 {
		// A link of a RichText.
		if spanLinkAction != nil {
			spanLinkAction(e, ev)
		}
		return
	}
	id := nodeID(ev.ID)
	if int(id) >= len(e.nodes) || id == 0 || e.n(id).flags&flagRemoved != 0 {
		return
	}
	n := e.n(id)
	hidden, unavailable := e.unread(id)
	if hidden {
		// What assistive technology does not see, it does not act on.
		return
	}
	if unavailable || e.disabledIn(id, 0) {
		// What is unavailable takes the focus, is scrolled to and has its
		// text selected, but is neither pressed nor edited.
		switch ev.Action {
		case platform.AccessFocus, platform.AccessScrollIntoView, platform.AccessSelectText:
		default:
			return
		}
	}
	x := e.ext[id]
	var ed accessEditor
	if x != nil {
		ed, _ = x.widget.(accessEditor)
	}
	switch ev.Action {
	case platform.AccessFocus:
		if x != nil {
			if f, ok := x.widget.(accessFocuser); ok && f.accessFocus(e, id) {
				return
			}
		}
		if px := e.ext[n.parent]; px != nil {
			if f, ok := px.scroll.virt.(rowFocuser); ok && f.focusRow(id) {
				return
			}
		}
		e.setFocus(id, true)
		e.reveal(id)
	case platform.AccessScrollIntoView:
		e.reveal(id)
	case platform.AccessIncrement, platform.AccessDecrement:
		// Sliders step right and left, steppers and vertical sliders up
		// and down, as their keys do while they have the focus.
		e.setFocus(id, true)
		// Right to left, Left raises a slider, as its keys read
		// (lineKey).
		up, down := e.lineKey(id, KeyRight), e.lineKey(id, KeyLeft)
		if x != nil && (x.role == platform.RoleStepper || e.toldVertical(x)) {
			// Steppers, and sliders going up, up and down.
			up, down = KeyUp, KeyDown
		}
		k := up
		if ev.Action == platform.AccessDecrement {
			k = down
		}
		e.key(KeyEvent{Key: k})
	case platform.AccessExpand, platform.AccessCollapse:
		if x == nil {
			return
		}
		// What it tells of itself, as the tree does.
		an := platform.AccessNode{States: x.states}
		if d, ok := x.widget.(accessDescriber); ok {
			d.describe(&an)
		}
		if x.acc.props != nil {
			x.acc.props.describe(&an)
		}
		if x.acc.access != nil {
			e.handle(func() { x.acc.access(&an) })
		}
		open := ev.Action == platform.AccessExpand
		if (an.States&platform.AccessExpanded != 0) == open {
			return
		}
		if ex, ok := x.widget.(accessExpander); ok {
			// A tree's row opens and closes its item, leaving the choice.
			e.handle(func() { ex.accessExpand(open) })
			return
		}
		if e.activate(id) || x.role != platform.RoleTreeItem {
			return
		}
		// A tree opens and closes its items by the arrows.
		e.setFocus(id, true)
		k := KeyLeft
		if open {
			k = KeyRight
		}
		e.key(KeyEvent{Key: k})
	case platform.AccessSelectText:
		if ed != nil {
			e.handle(func() { ed.accessEdit(ev) })
		}
	case platform.AccessSetValue, platform.AccessInsertText:
		if x != nil && x.acc.setRange != nil {
			if ev.Action != platform.AccessSetValue {
				return
			}
			// The bounds may have changed since the platform read them.
			v, err := strconv.ParseFloat(ev.Text, 64)
			if err == nil && v >= x.acc.min && v <= x.acc.max && !math.IsInf(v, 0) {
				e.handle(func() { x.acc.setRange(v) })
			}
			return
		}
		if ed == nil {
			e.activate(id)
			return
		}
		e.setFocus(id, true)
		e.handle(func() { ed.accessEdit(ev) })
	default:
		if x != nil && x.onClick == nil && !e.disabledIn(id, 0) {
			fn := x.more.onPointer
			rp := e.virtualRowPointer(id)
			if fn != nil || rp != nil {
				// What takes clicks only as pointer events, as a row of a
				// collection, is clicked in its middle, as platforms press a
				// control of their own.
				r := e.absRect(id)
				ev := PointerEvent{Kind: PointerPress, X: n.w / 2, Y: n.h / 2, Window: Point{r.X + r.W/2, r.Y + r.H/2}, Clicks: 1, Pressure: 0.5}
				e.handle(func() {
					if fn != nil {
						fn(ev)
					}
					if rp != nil {
						rp.rowPointer(id, ev)
					}
					ev.Kind, ev.Pressure = PointerRelease, 0
					if fn != nil {
						fn(ev)
					}
					if rp != nil {
						rp.rowPointer(id, ev)
					}
				})
				return
			}
		}
		if !e.activate(id) && n.flags&(flagFocusable|flagTextInput) != 0 {
			e.setFocus(id, true)
		}
	}
}

// toldVertical reports whether the app told assistive technology that the
// element runs up and down (Element.Orientation), as a vertical
// SliderBase.
func (e *engine) toldVertical(x *nodeExt) bool {
	if x.acc.props == nil {
		return false
	}
	var an platform.AccessNode
	x.acc.props.describe(&an)
	return an.States&platform.AccessVertical != 0
}

// accessPreparer is a host that makes a tree its platform's before it is
// told it (windowHost.prepareAccess).
type accessPreparer interface{ prepareAccess(t *platform.AccessTree) }

// retellAccess has the next frame tell assistive technology the whole
// tree, as one starts reading the window.
func (e *engine) retellAccess() {
	e.accessTold = nil
	e.mark(e.root, dirtyAccess)
}

// sameAccess reports whether tree b tells assistive technology what a
// told: then nothing changed for it.
func sameAccess(a, b *platform.AccessTree) bool {
	if a.Focus != b.Focus || a.Selected != b.Selected || len(a.Nodes) != len(b.Nodes) ||
		len(b.Announcements) > 0 || len(b.Alerts) > 0 {
		return false
	}
	for i := range b.Nodes {
		if !sameAccessNode(&a.Nodes[i], &b.Nodes[i]) {
			return false
		}
	}
	return true
}

// sameAccessNode reports whether nodes a and b are the same, field by
// field (TestSameAccessNodeFields checks it compares every one).
func sameAccessNode(a, b *platform.AccessNode) bool {
	return a.ID == b.ID && a.Parent == b.Parent && a.Role == b.Role && a.Label == b.Label && a.Value == b.Value && a.ValueStart == b.ValueStart &&
		a.Bounds == b.Bounds && a.Visible == b.Visible && a.States == b.States && a.Min == b.Min && a.Max == b.Max && a.Now == b.Now && a.Step == b.Step &&
		a.SelStart == b.SelStart && a.SelEnd == b.SelEnd && a.Placeholder == b.Placeholder && a.Description == b.Description &&
		a.KeyShortcuts == b.KeyShortcuts && a.Level == b.Level && a.Current == b.Current && a.AutoComplete == b.AutoComplete &&
		a.PosInSet == b.PosInSet && a.SetSize == b.SetSize && a.RowCount == b.RowCount && a.ColCount == b.ColCount &&
		a.RowIndex == b.RowIndex && a.ColIndex == b.ColIndex && a.RowSpan == b.RowSpan && a.ColSpan == b.ColSpan &&
		a.Actions == b.Actions && a.RoleDescription == b.RoleDescription && a.HasPopup == b.HasPopup && a.WebView == b.WebView &&
		slices.Equal(a.Controls, b.Controls) && slices.Equal(a.DescribedBy, b.DescribedBy) && slices.Equal(a.ErrorMessage, b.ErrorMessage) &&
		slices.Equal(a.TextRuns, b.TextRuns) && slices.Equal(a.LineBoxes, b.LineBoxes)
}

// dropLines returns s without the first whole lines of it that read drop.
func dropLines(s, drop string) string {
	all := "\n" + s + "\n"
	before, after, ok := strings.Cut(all, "\n"+drop+"\n")
	if !ok {
		return s
	}
	return strings.Trim(before+"\n"+after, "\n")
}
