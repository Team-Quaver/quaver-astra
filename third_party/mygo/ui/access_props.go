package ui

import (
	"strings"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// The states and properties an element of the app's own tells assistive
// technology, as ARIA's states and properties do on the web, beyond its
// role, name and the states the engine knows (Checked, Disabled): what a
// widget says of itself, for one the app draws.

// AccessCurrent is the item an element is the current one of, among
// those around it (Element.Current), as ARIA's aria-current says. Its
// method:
//
//	String() string  the value of aria-current it is, "" for CurrentNone
type AccessCurrent = platform.AccessCurrent

const (
	// CurrentNone is not current.
	CurrentNone = platform.CurrentNone
	// CurrentItem is the current item of a set, aria-current="true".
	CurrentItem = platform.CurrentItem
	// CurrentPage is the page the user is on: the last crumb of a
	// breadcrumb trail, or the link of a navigation bar to the page shown.
	CurrentPage = platform.CurrentPage
	// CurrentStep is the step of a process the user is at, as in a
	// wizard's steps.
	CurrentStep = platform.CurrentStep
	// CurrentLocation is the place shown, as in a flow chart or a map.
	CurrentLocation = platform.CurrentLocation
	// CurrentDate is today in a calendar, and CurrentTime now in a
	// timetable.
	CurrentDate = platform.CurrentDate
	CurrentTime = platform.CurrentTime
)

// Popup is the kind of popup an element opens (Element.HasPopup), as
// ARIA's aria-haspopup says. Its method:
//
//	String() string  the value of aria-haspopup it is, "" for PopupNone
type Popup = platform.AccessPopup

const (
	// PopupNone opens no popup.
	PopupNone = platform.PopupNone
	// PopupMenu opens a menu, aria-haspopup="menu" (or "true").
	PopupMenu = platform.PopupMenu
	// PopupListBox opens a list of options, as a select's.
	PopupListBox = platform.PopupListBox
	// PopupTree opens a tree, PopupGrid a grid, as a date picker's
	// calendar, and PopupDialog a dialog.
	PopupTree   = platform.PopupTree
	PopupGrid   = platform.PopupGrid
	PopupDialog = platform.PopupDialog
)

// RoleNone leaves the element out of what assistive technology reads,
// though not the elements inside it, as ARIA's role="none": a box that
// only lays out or decorates. An element that takes the focus keeps its
// place, as ARIA has it, read as a group.
const RoleNone AccessRole = RoleOption - 1

// accessProps is what an element tells assistive technology through the
// methods of this file, told after what its widget tells, which it wins
// over. Only those methods make one, so that apps without them link none
// of it.
type accessProps struct {
	// set are the states told, on or off as on says.
	set, on platform.AccessStates
	// has says which of the fields below were given.
	has                 uint16
	value               string
	placeholder         string
	min, max, now, step float64
	level               int
	current             AccessCurrent
	roleDescription     string
	popup               Popup
	keys                string
	grid                [4]int
	// place is the element's place in its set and the set's size
	// (PositionInSet), 0 for either not given.
	place [2]int
}

// What an accessProps gives.
const (
	propValue uint16 = 1 << iota
	propPlaceholder
	propRange
	propStep
	propLevel
	propCurrent
	propRoleDescription
	propPopup
	propKeys
	propRowCount
	propColumnCount
	propRowIndex
	propColumnIndex
	propPlace
)

func (a *accessProps) describe(n *platform.AccessNode) {
	n.States = n.States&^a.set | a.on
	if a.has&propValue != 0 {
		n.Value = a.value
	}
	if a.has&propPlaceholder != 0 {
		n.Placeholder = a.placeholder
	}
	if a.has&propRange != 0 {
		n.Min, n.Max, n.Now = a.min, a.max, a.now
	}
	if a.has&propStep != 0 {
		n.Step = a.step
	}
	if a.has&propLevel != 0 {
		n.Level = a.level
	}
	if a.has&propCurrent != 0 {
		n.Current = a.current
	}
	if a.has&propRoleDescription != 0 {
		n.RoleDescription = a.roleDescription
	}
	if a.has&propPopup != 0 {
		n.HasPopup = a.popup
	}
	if a.has&propKeys != 0 {
		n.KeyShortcuts = a.keys
	}
	if a.has&propRowCount != 0 {
		n.RowCount = a.grid[0]
	}
	if a.has&propColumnCount != 0 {
		n.ColCount = a.grid[1]
	}
	if a.has&propRowIndex != 0 {
		n.RowIndex = a.grid[2]
	}
	if a.has&propColumnIndex != 0 {
		n.ColIndex = a.grid[3]
	}
	if a.has&propPlace != 0 {
		// Each wins over the place a widget gives its items, where given.
		if a.place[0] != 0 {
			n.PosInSet = a.place[0]
		}
		if a.place[1] != 0 {
			n.SetSize = a.place[1]
		}
	}
}

// cursor returns the cursor the pointer shows over the element for what
// it tells: CursorProgress while it is busy (Busy), else 0.
func (a *accessProps) cursor() style.CursorShape {
	if a.on&platform.AccessBusy != 0 {
		return style.CursorProgress
	}
	return 0
}

// propsOf returns the accessProps of id, made on first use.
func (e *engine) propsOf(id nodeID) *accessProps {
	x := e.x(id)
	a, _ := x.acc.props.(*accessProps)
	if a == nil {
		a = &accessProps{}
		x.accOf().props = a
	}
	return a
}

// prop changes what the element tells, by fn, and marks it for assistive
// technology.
func (el Element) prop(fn func(a *accessProps)) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		fn(e.propsOf(id))
		e.mark(id, dirtyAccess)
	}
	return el
}

// state tells state, on or off.
func (el Element) state(state platform.AccessStates, on bool) Element {
	return el.prop(func(a *accessProps) {
		a.set |= state
		a.on &^= state
		if on {
			a.on |= state
		}
	})
}

// stateBound tells state while v says, following it.
func stateBound[V BoolValue](el Element, state platform.AccessStates, v V) Element {
	if id := el.node(); id != 0 {
		bindBool(v, func(on bool) {
			if el.node() != 0 {
				el.state(state, on)
			}
		})
	}
	return el
}

// Expanded tells assistive technology whether what the element opens
// shows, while v is true, as ARIA's aria-expanded: the popup of a button,
// the section below a header of your own. It takes a bool, or a function,
// signal or memo giving one, which it follows.
//
//	ui.Button("Details").Expanded(open).OnClick(func() { open.Set(!open.Peek()) })
func (el Element) Expanded[V BoolValue](v V) Element {
	return stateBound(el, platform.AccessExpanded, v)
}

// Busy tells assistive technology that the element's content is about to
// change while v is true, as ARIA's aria-busy: a region loading, or one
// updated in several steps. Screen readers wait until it is no longer
// busy to read what changed in it. The pointer shows CursorProgress over
// it meanwhile, unless what is under the pointer sets a cursor of its
// own. A placeholder standing in for the content, as a spinner, says what
// is happening (a RoleStatus labelled "Loading").
//
//	ui.Column().Busy(loading).Children(results)
func (el Element) Busy[V BoolValue](v V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		bindBool(v, func(on bool) {
			if el.node() == 0 {
				return
			}
			el.state(platform.AccessBusy, on)
			if on {
				// The pointer finds it, to show its cursor.
				if e.n(id).flags&flagHovers == 0 {
					e.n(id).flags |= flagHovers
					e.hitDirty = true
				}
			}
			if e.within(e.hovered, id) {
				e.updateCursor()
			}
		})
	}
	return el
}

// ReadOnly tells assistive technology that the element's value can be
// read but not changed while v is true, as ARIA's aria-readonly: a field,
// a grid or a cell of your own. Text inputs and areas tell it themselves
// (TextInputElement.ReadOnly).
func (el Element) ReadOnly[V BoolValue](v V) Element {
	return stateBound(el, platform.AccessReadOnly, v)
}

// Multiselectable tells assistive technology whether the user chooses
// several of the items of the element, a list, grid, tree or tree grid of
// your own, as ARIA's aria-multiselectable: screen readers offer to choose
// more than one. Its items say which are chosen (AccessSelected). Lists,
// tables and trees choosing many tell it themselves.
func (el Element) Multiselectable[V BoolValue](v V) Element {
	return stateBound(el, platform.AccessMultiselectable, v)
}

// Multiline tells assistive technology that the element, a text field of
// your own, takes several lines, as ARIA's aria-multiline. TextArea tells
// it itself.
func (el Element) Multiline(on bool) Element {
	return el.state(platform.AccessMultiline, on)
}

// Placeholder tells assistive technology what an empty text field of your
// own shows, one with a TextInputClient or RoleTextField, as ARIA's
// aria-placeholder: the field draws it itself. It takes a string, or a
// function, signal or memo giving one, which it follows. On MyGo's own
// fields, as a TextInput or a TokenField, it shows in the field, as their
// own Placeholder does. The last call says what shows, as Label's does.
func (el Element) Placeholder[V StringValue](v V) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	x := el.c.e.x(id)
	set := x.acc.setPlaceholder
	if ed, ok := x.widget.(*textEdit); ok {
		set = ed.setPlaceholder
	}
	if set == nil {
		set = func(s string) {
			el.prop(func(a *accessProps) { a.placeholder, a.has = s, a.has|propPlaceholder })
		}
	}
	bindLastPlaceholder(el, v, set)
	return el
}

// Orientation tells assistive technology which way the element runs, as
// ARIA's aria-orientation: Vertical for a slider, separator, splitter,
// toolbar, tab list or menu of your own going up and down, which screen
// readers then read as vertical, Horizontal for one going across. It only
// tells it: the view lays the element out and handles its keys itself
// (FocusGroup). A slider told neither runs across, a separator up and
// down where it is taller than wide; other elements have no orientation.
// Any other value, as Horizontal|Vertical, takes it back.
//
//	ui.Box().Style(track).Draw(drawTrack).Focusable().
//		Role(ui.RoleSlider).Label("Volume").Range(0, 100, volume).
//		Orientation(ui.Vertical)
func (el Element) Orientation(o Orientation) Element {
	return el.prop(func(a *accessProps) {
		const both = platform.AccessVertical | platform.AccessHorizontal
		a.set |= both
		a.on &^= both
		switch o {
		case Horizontal:
			a.on |= platform.AccessHorizontal
		case Vertical:
			a.on |= platform.AccessVertical
		}
	})
}

// Value sets what assistive technology reads as the element's value, as
// the choice a button opening a popup shows, or the text of a range's
// value beside its number (aria-valuetext), as "3 of 10 steps". It takes
// a string, or a function, signal or memo giving one, which it follows.
func (el Element) Value[V StringValue](v V) Element {
	if id := el.node(); id != 0 {
		bindString(v, func(s string) {
			if el.node() != 0 {
				el.prop(func(a *accessProps) { a.value, a.has = s, a.has|propValue })
			}
		})
	}
	return el
}

// Range tells assistive technology the range and the value of a slider,
// progress bar, meter or stepper of your own: now, from lo to hi, as
// ARIA's aria-valuemin, aria-valuemax and aria-valuenow. now takes a
// number, or a function, signal or memo giving one, which it follows.
// Step tells how far the keys move it.
//
//	ui.Box().Style(gauge).Draw(drawGauge).Role(ui.RoleMeter).Label("Battery").Range(0, 100, level)
func (el Element) Range[V FloatValue](lo, hi float64, now V) Element {
	if id := el.node(); id != 0 {
		// Replacing a widget's reported range changes its units, so its own
		// absolute setter no longer matches what assistive technology sends.
		if x := el.c.e.ext[id]; x != nil {
			x.acc.setRange = nil
		}
		bindFloat(now, func(v float64) {
			if el.node() != 0 {
				el.prop(func(a *accessProps) { a.min, a.max, a.now, a.has = lo, hi, v, a.has|propRange })
			}
		})
	}
	return el
}

// Step tells assistive technology how far the keys move the value of a
// slider or a stepper of your own (Range).
func (el Element) Step(step float64) Element {
	return el.prop(func(a *accessProps) { a.step, a.has = step, a.has|propStep })
}

// Level tells assistive technology the rank of a heading, from 1 for the
// highest, or how deep an item of a tree is, from 1 at the top, as ARIA's
// aria-level.
//
//	ui.Text("Settings").Role(ui.RoleHeading).Level(2)
func (el Element) Level(n int) Element {
	return el.prop(func(a *accessProps) { a.level, a.has = max(n, 0), a.has|propLevel })
}

// Current tells assistive technology that the element is the current one
// of the items around it, as the page the user is on in a breadcrumb
// trail or a navigation bar, which screen readers read with it ("current
// page"), as ARIA's aria-current. CurrentNone takes it back.
func (el Element) Current(kind AccessCurrent) Element {
	return el.prop(func(a *accessProps) { a.current, a.has = kind, a.has|propCurrent })
}

// RoleDescription tells assistive technology what to call the element's
// role, in place of its own, as ARIA's aria-roledescription: "carousel"
// for a group of slides, and "slide" for each. Screen readers read it
// where they would read the role, so give it in the user's language, and
// keep the role, which says how to use the element. "" reads the role.
func (el Element) RoleDescription(s string) Element {
	return el.prop(func(a *accessProps) { a.roleDescription, a.has = s, a.has|propRoleDescription })
}

// HasPopup tells assistive technology the kind of popup the element
// opens, as a button opening a list of options (PopupListBox) or a menu
// (PopupMenu), which Expanded says shows: screen readers read it with the
// element ("pop-up button", "menu button") and offer to open it.
// PopupNone takes it back. Menu buttons tell PopupMenu themselves;
// HasPopup wins over it.
func (el Element) HasPopup(kind Popup) Element {
	return el.prop(func(a *accessProps) { a.popup, a.has = kind, a.has|propPopup })
}

// KeyShortcuts tells assistive technology a key, with exactly the
// modifiers mods, that presses or focuses the element, as ARIA's
// aria-keyshortcuts: the window's shortcut that runs a toolbar button's
// command, or opens a command palette, which screen readers read with the
// element's name. It is written as the platform's menus write it ("⌘K"
// for Cmd+K on macOS, "Ctrl+K" elsewhere). It only tells the key: handle
// it with Shortcut. Call it once for each key that does.
//
//	ui.Shortcut(ui.Cmd, ui.KeyK, openPalette)
//	ui.Button("Search").OnClick(openPalette).KeyShortcuts(ui.Cmd, ui.KeyK)
func (el Element) KeyShortcuts(mods Modifiers, key Key) Element {
	s := shortcutText(mods, key)
	if s == "" {
		return el
	}
	return el.prop(func(a *accessProps) {
		for k := range strings.FieldsSeq(a.keys) {
			if k == s {
				return
			}
		}
		if a.keys != "" {
			a.keys += " "
		}
		a.keys += s
		a.has |= propKeys
	})
}

// RowCount tells assistive technology how many rows a table, grid or tree
// grid of your own has, made or not, header rows included, as ARIA's
// aria-rowcount: one that makes only the rows in view says how many it
// has, which screen readers read with the rows' RowIndex, as "row 4,121
// of 10,000". -1 says the count is not known.
func (el Element) RowCount(n int) Element {
	return el.prop(func(a *accessProps) { a.grid[0], a.has = max(n, -1), a.has|propRowCount })
}

// ColumnCount tells assistive technology how many columns a table, grid
// or tree grid of your own has, made or not (aria-colcount); -1 says the
// count is not known.
func (el Element) ColumnCount(n int) Element {
	return el.prop(func(a *accessProps) { a.grid[1], a.has = max(n, -1), a.has|propColumnCount })
}

// RowIndex tells assistive technology the place of a row, or of a cell,
// among all the rows of its table, grid or tree grid, from 1 for the
// first, header rows included, as ARIA's aria-rowindex: for one that
// makes only the rows in view, with its RowCount.
func (el Element) RowIndex(i int) Element {
	return el.prop(func(a *accessProps) { a.grid[2], a.has = max(i, 0), a.has|propRowIndex })
}

// ColumnIndex tells assistive technology the place of a cell or a column
// header among all the columns of its table, grid or tree grid, from 1
// (aria-colindex): for one that makes only the columns in view, or leaves
// some out.
func (el Element) ColumnIndex(i int) Element {
	return el.prop(func(a *accessProps) { a.grid[3], a.has = max(i, 0), a.has|propColumnIndex })
}

// Error marks the element's value as not valid while v is not empty, as
// ARIA's aria-invalid with aria-errormessage, for the reason v gives,
// which assistive technology reads first in the element's description,
// and which screen readers read out as it appears or changes. It takes a
// string, or a function, signal or memo giving one, which it follows. The
// element shows its Invalid style meanwhile, as a text input its border
// in the theme's Danger color. On an element holding a control, as a
// NumberInput's row, it marks the control. A Field's Error shows the
// message below its control too.
//
//	ui.TextInput(email).Label("Email").Error(func() string {
//		if touched.Get() && !strings.Contains(email.Get(), "@") {
//			return "Enter an email address"
//		}
//		return ""
//	})
func (el Element) Error[V StringValue](v V) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	r := e.relOf(e.controlOf(id))
	first := true
	bindString(v, func(s string) {
		if s == r.err && !first {
			return
		}
		r.err = s
		r.setInvalid(invalidMsg, s != "")
		if s != "" && !first && e.n(r.id).flags&flagRemoved == 0 {
			// Read out as it appears or changes, not as the view is made.
			e.ctx.Announce(s)
		}
		first = false
	})
	return el
}
