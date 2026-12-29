package ui

import (
	"fmt"
	"log"
	"reflect"
	"runtime"
	"slices"

	"github.com/egoist/mygo/internal/platform"
)

// IgnoreInput makes the element and those inside it ignore the pointer
// and the keyboard while v is true, though they still show and read to
// assistive technology. The pointer goes through to what is under them:
// hovering, pressing, scrolling and the cursor are those of what is
// under them. Neither Tab nor a press gives them the focus, and they lose
// it as they start ignoring input. Assistive technology still finds them,
// with their roles and names, and presses them; it cannot focus them.
//
// A control a row shows while it is hovered, as a button deleting it,
// stays made and described at rest, without taking a press meant for the
// row:
//
//	hovered := ui.NewSignal(false)
//	ui.Row().OnHover(hovered.Set).Children(func() {
//		ui.Text(item.Title).Style(s.Grow(1))
//		ui.Button("Delete").OnClick(remove).
//			IgnoreInput(func() bool { return !hovered.Get() }).
//			Style(s.Dynamic(func() s.Attr {
//				if hovered.Get() {
//					return s.Attr{}
//				}
//				return s.Opacity(0)
//			}))
//	})
//
// Unlike HTML's inert, it leaves them to assistive technology:
// AccessHidden hides them from it too, and Disabled takes their press
// away.
func (el Element) IgnoreInput[V BoolValue](v V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		bindBool(v, func(on bool) {
			if el.node() == 0 || e.x(id).ignore == on {
				return
			}
			e.x(id).ignore = on
			// What assistive technology reads of it and of what is inside
			// it (focusable, its actions) changes with it.
			e.markTree(id, dirtyAccess)
			if on && e.focused != 0 && e.within(e.focused, id) {
				e.setFocus(0, false)
			}
			if e.n(id).laid {
				e.rehover()
			} else {
				// One made ignoring input is under the pointer only once
				// it laid out: mounting it is no hit test of its own
				// (#3302); the frame rehovers once for them all.
				e.moved++
			}
		})
	}
	return el
}

// AccessHidden leaves the element and those inside it out of what
// assistive technology reads while v is true, though they still show, as
// HTML's aria-hidden does: none of them is in its tree, their text names
// no element around them, and it can neither press, focus nor edit them.
// The pointer and the keyboard still reach them, unless they IgnoreInput
// too, which makes them inert, as HTML's inert does; without it, keep the
// keyboard focus out of them, where assistive technology cannot follow.
//
// What shows but is not there to read is so read once, or not at all: a
// page sliding out beside the one that replaces it, the cards peeking from
// behind the front one of a stack, a copy of a text fading into another.
func (el Element) AccessHidden[V BoolValue](v V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		bindBool(v, func(on bool) {
			if el.node() != 0 {
				e.x(id).accessHidden = on
				e.mark(id, dirtyAccess)
				e.mark(e.root, dirtyAccess)
			}
		})
	}
	return el
}

// AccessDisabled tells assistive technology that the element and those
// inside it are unavailable while v is true, as HTML's aria-disabled
// does, while they keep the keyboard focus, their place in the Tab order,
// the pointer and their look: a screen reader still reaches them and reads
// them, as dimmed or unavailable, with their description (a Tooltip),
// which can say why. It is for what the user must still find while it
// cannot be used, as a menu item whose action is blocked, or a submit
// button while the form is not valid:
//
//	ui.Button("Delete project").AccessDisabled(locked).Tooltip("Unlock the project to delete it").
//		OnClick(func() {
//			if !locked.Peek() {
//				deleteProject()
//			}
//		})
//
// It only tells: presses and keys still reach the element, which its
// handlers ignore while it is unavailable, and it does not dim it.
// Assistive technology focuses it, but neither presses nor edits it.
// Disabled does all of it at once: no presses, no focus, and its Disabled
// style.
func (el Element) AccessDisabled[V BoolValue](v V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		bindBool(v, func(on bool) {
			if el.node() != 0 {
				e.x(id).accessDisabled = on
				e.mark(id, dirtyAccess)
				e.mark(e.root, dirtyAccess)
			}
		})
	}
	return el
}

// Lang sets the language of the texts of the element, of those inside it
// and of the popovers, menus, tooltips and dialogs opened from there, as
// a BCP 47 tag, as HTML's lang attribute does: the system's text stack
// draws the glyphs of that language, as the Han characters Chinese and
// Japanese draw apart, and falls back to its fonts. Text is in the
// language the app shows (mygo.App.Locale) unless told otherwise: a
// Japanese quote in a Chinese app,
//
//	ui.Text("直").Lang("ja")
//
// Korean text ("ko", "ko-KR") breaks its lines between words, as Korean
// is written. "" takes the language of the elements around it. Browsers
// draw text in the page's language whatever the element's.
func (el Element) Lang[V StringValue](v V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		bindString(v, func(tag string) {
			if el.node() == 0 || e.x(id).acc.lang == tag {
				return
			}
			e.x(id).accOf().lang = tag
			e.langs = true
			e.bumpTextStyle()
			e.markTree(id, dirtyText|dirtyLayout|dirtyPaint)
			e.themedLayers(id, func(root nodeID) { e.markTree(root, dirtyText|dirtyLayout|dirtyPaint) })
		})
	}
	return el
}

// openerLang returns the language around the element that opened the
// layer id is in, directly or through the layers it was opened from, ""
// for none.
func (e *engine) openerLang(id nodeID) string {
	for range 64 { // against layers opened from one another in a cycle
		if id = e.openedFrom(e.topOf(id)); id == 0 {
			break
		}
		for p := id; p != 0; p = e.n(p).parent {
			if x := e.ext[p]; x != nil && x.acc.lang != "" {
				return x.acc.lang
			}
		}
	}
	return ""
}

// Controls tells assistive technology that the element controls the
// content or the presence of target, as ARIA's aria-controls: the region
// a disclosure button opens, the panel of a tab, or the list a filter's
// input narrows. Screen readers offer to move to it. Call it once for
// each element it controls; one that goes is left out.
func (el Element) Controls(target Element) Element {
	if id := el.node(); id != 0 && target.node() != 0 {
		x := el.c.e.x(id)
		if slices.Contains(x.acc.controls, target) {
			return el
		}
		x.accOf().controls = append(x.acc.controls, target)
		el.c.e.mark(id, dirtyAccess)
	}
	return el
}

// inert reports whether id is in an element that ignores input
// (IgnoreInput).
func (e *engine) inert(id nodeID) bool {
	for ; id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil && x.ignore {
			return true
		}
	}
	return false
}

// inertTree reports whether id is inert as HTML's inert makes it: it, or
// an element around it, ignores input (IgnoreInput), and it, or an
// element around it, is hidden from assistive technology (AccessHidden),
// as a popover an app still draws as it closes. A tooltip, which ignores
// input alone to let the pointer through, is not.
func (e *engine) inertTree(id nodeID) bool {
	ignores, hidden := false, false
	for ; id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil {
			ignores, hidden = ignores || x.ignore, hidden || x.accessHidden
			if ignores && hidden {
				return true
			}
		}
	}
	return false
}

// inertRoot reports whether id is an element in sight that is going, as
// a page a Router leaves (engine.inertRoots): it takes no input, and
// assistive technology neither reads it nor names anything by it.
func (e *engine) inertRoot(id nodeID) bool {
	return len(e.inertRoots) > 0 && slices.Contains(e.inertRoots, id)
}

// unread reports whether id is hidden from assistive technology
// (AccessHidden), or unavailable to it (AccessDisabled).
func (e *engine) unread(id nodeID) (hidden, disabled bool) {
	for ; id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil {
			hidden = hidden || x.accessHidden
			disabled = disabled || x.accessDisabled
		}
	}
	return hidden, disabled
}

// presentational reports whether the children of an element of role r
// are presentational to assistive technology, as ARIA's buttons', check
// boxes' and sliders' are: the element is read alone, named by the texts
// inside it when it has no Label, so that a button reads as one button,
// not a button and a text. A text field's are not, as in ARIA: a code
// editor's find bar and the elements over its text show.
func presentational(r platform.AccessRole) bool {
	switch r {
	case platform.RoleButton, platform.RoleCheckBox, platform.RoleRadio, platform.RoleSwitch,
		platform.RoleSlider, platform.RoleProgress, platform.RoleImage,
		platform.RolePopUpButton, platform.RoleTab, platform.RoleMenuButton, platform.RoleToggleButton,
		platform.RoleDisclosure, platform.RoleMeter, platform.RoleStepper, platform.RoleColorWell,
		platform.RoleMenuItem, platform.RoleMenuItemCheckBox, platform.RoleMenuItemRadio, platform.RoleSeparator,
		platform.RoleText, platform.RoleTreeItem:
		return true
	}
	return false
}

// innerText returns the texts inside id, joined by spaces: an element
// with a Label gives its label in place of its texts, as a name from
// content takes a descendant's aria-label on the web, and one hidden
// (AccessHidden) gives nothing.
func (e *engine) innerText(id nodeID) string {
	// The texts go into memory the engine keeps, which a text read
	// meanwhile (an inline's label) does not share, and one text alone is
	// returned as it is: the names of the rows of a tree told each frame
	// make a string each, at most.
	in := e.inner
	e.inner = innerTexts{}
	in.b, in.one, in.pieces = in.b[:0], "", 0
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		e.innerWalk(&in, c)
	}
	s := in.one
	if in.pieces > 1 {
		s = string(in.b)
	}
	in.one = ""
	e.inner = in
	return s
}

// innerTexts is innerText's memory: the texts joined, the first, and how
// many there are.
type innerTexts struct {
	b      []byte
	one    string
	pieces int
}

func (e *engine) innerWalk(in *innerTexts, id nodeID) {
	n := e.n(id)
	if n.flags&(flagHidden|flagExiting) != 0 || e.inertRoot(id) {
		return
	}
	x := e.ext[id]
	if x != nil && x.accessHidden {
		return
	}
	s := ""
	switch {
	case x != nil && x.label != "":
		s = x.label
	case n.kind == kindText:
		s = e.readText(id)
	default:
		for c := n.first; c != 0; c = e.n(c).next {
			e.innerWalk(in, c)
		}
		return
	}
	if s == "" {
		return
	}
	if in.pieces == 0 {
		in.one = s
	} else {
		in.b = append(in.b, ' ')
	}
	in.b = append(in.b, s...)
	in.pieces++
}

// keyGivenTwice tells that an element was given the key k under a parent
// in which another has it, logging where the second was given:
// automation finds no more than one of them.
func (e *engine) keyGivenTwice(k any, skip int) {
	at := "an unknown place"
	if _, file, line, ok := runtime.Caller(skip + 1); ok {
		at = fmt.Sprintf("%s:%d", file, line)
	}
	log.Printf("ui: key %v given twice under one parent, the second at %s", k, at)
}

// sameKey reports whether two keys are equal, keys of types == cannot
// compare being equal only to themselves as the same value.
func sameKey(a, b any) bool {
	if a == nil || b == nil {
		return false
	}
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	if ta != tb || !ta.Comparable() {
		return false
	}
	return a == b
}

// siblingKeyed reports whether a node other than id under id's parent,
// through groups, has the key k.
func (e *engine) siblingKeyed(id nodeID, k any) bool {
	p := e.n(id).parent
	for p != 0 && e.n(p).kind == kindGroup && e.ext[p] == nil && e.nodeKey(p) == nil {
		p = e.n(p).parent
	}
	found := false
	var walk func(nodeID)
	walk = func(c nodeID) {
		for ; c != 0 && !found; c = e.n(c).next {
			if c == id || e.n(c).flags&(flagRemoved|flagExiting) != 0 {
				continue
			}
			if e.replacing != 0 && e.n(c).parent == e.replacing && c != e.building {
				continue // what a Dynamic making its elements anew replaces
			}
			if ck := e.nodeKey(c); ck != nil && sameKey(ck, k) {
				found = true
				return
			}
			if e.n(c).kind == kindGroup && e.ext[c] == nil && e.nodeKey(c) == nil {
				walk(e.n(c).first)
			}
		}
	}
	if p != 0 {
		walk(e.n(p).first)
	}
	return found
}

// Announce asks screen readers to read text out once, after what they are
// reading: news the focus does not bring, as a task done or a file saved.
// A toast announces its title and description so. It does nothing while
// no assistive technology reads the window.
//
//	ui.Button("Export").OnClick(func() {
//		app.export()
//		c.Announce("Exported 12 photos")
//	})
func (c *Context) Announce(text string) {
	if text == "" {
		return
	}
	e := c.e
	e.announcing = append(e.announcing, text)
	e.mark(e.root, dirtyAccess)
}

// AccessSelected tells assistive technology that the element is selected
// while v is true, as ARIA's aria-selected: an option of a list box, a
// tab, an item of a tree, a row or a cell that shows its choice its own
// way; an option, a row or a cell is then chosen among others
// (selectable).
// On an option (RoleOption) it says which is selected in place of
// Checked, as the option highlighted in a select's open list, which
// screen readers read as selected while the one chosen stays checked
// for its look. A table or a grid (RoleTable, RoleGrid, RoleTreeGrid)
// whose rows or cells tell it chooses them, as ARIA's grid holds its
// gridcells' aria-selected.
func (el Element) AccessSelected[V BoolValue](v V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		bindBool(v, func(on bool) {
			if el.node() == 0 {
				return
			}
			x := e.x(id)
			x.states = x.states&^platform.AccessSelected | platform.AccessSelectable
			if on {
				x.states |= platform.AccessSelected
			}
			e.mark(id, dirtyAccess)
		})
	}
	return el
}

// AccessMixed tells assistive technology that the element, a check box
// or a toggle, is partly on while v is true, as ARIA's aria-checked or
// aria-pressed "mixed": a box of a group whose boxes differ, drawn its own
// way. CheckboxStateBase says it of CheckMixed.
func (el Element) AccessMixed[V BoolValue](v V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		bindBool(v, func(on bool) {
			if el.node() == 0 {
				return
			}
			x := e.x(id)
			x.states &^= platform.AccessMixed
			if on {
				x.states |= platform.AccessMixed
			}
			e.mark(id, dirtyAccess)
		})
	}
	return el
}

// ActiveDescendant tells assistive technology that child, inside the
// element or a popup it controls, has its focus while the element has
// the keyboard's, as ARIA's aria-activedescendant: the option highlighted
// in a list below a field that keeps the focus, as a command palette's,
// which screen readers then read as the user moves among the options.
// Element{} for none; a child that leaves the window is none. Set it as
// the highlight moves, from a handler or an Effect:
//
//	ui.Effect(func() {
//		if row.Selected() {
//			field.ActiveDescendant(row.Element())
//		}
//	})
//
// ComboboxBase sets it itself.
func (el Element) ActiveDescendant(child Element) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.relOf(id).active = child
		e.mark(id, dirtyAccess)
	}
	return el
}

// PositionInSet tells assistive technology that the element is the pos-th
// of size, counting from 1, as ARIA's aria-posinset and aria-setsize: an
// option or a row of a list that makes only those in view, which screen
// readers read as "12 of 50". size -1 says the set's size is not known.
// Either at 0, or less (size less than -1), is not given. The options of
// a list box, the items of a menu and the tabs of a tab list without one
// are counted among their siblings of the kind, as browsers do. It wins
// over the place a Tree, a GridView or a base gives its items, which
// counts those it makes, as for a combobox showing the first 50 of 1,000
// results.
func (el Element) PositionInSet(pos, size int) Element {
	if size < -1 {
		size = 0
	}
	return el.prop(func(a *accessProps) {
		a.place, a.has = [2]int{max(pos, 0), size}, a.has|propPlace
	})
}
