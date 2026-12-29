package ui

import (
	"math"
	"slices"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

const (
	macKeys          = platform.MacKeys
	accessSelectable = platform.AccessSelectable
	accessSelected   = platform.AccessSelected

	accessMultiselectable = platform.AccessMultiselectable
	accessSegment         = platform.AccessSegment
)

// Set is a set of keys whose readers follow only the keys they ask
// about: Has(k) follows whether k is in it, so that choosing a row wakes
// that row alone. It holds the rows chosen of a list whose user chooses
// several (SelectMany), and the items open in a tree (Expanded).
//
// Its methods (go doc github.com/egoist/mygo/internal/reactive.Set tells more):
//
//	Has(k K) bool           whether k is in it, following that answer alone
//	Keys() []K              its keys, in no order, following the whole set
//	Len() int               how many keys it holds, following the whole set
//	PeekHas(k K) bool       Has, subscribing nothing
//	PeekKeys() []K          Keys, subscribing nothing
//	PeekLen() int           Len, subscribing nothing
//	Add(k K)                puts k in it
//	Delete(k K)             takes k out
//	Toggle(k K)             puts k in or takes it out
//	Set(k K, in bool) bool  puts k in or takes it out, reporting whether that changed it
//	Replace(keys ...K)      makes keys its only keys
//	Clear() bool            takes every key out, reporting whether it held any
type Set[K comparable] = reactive.Set[K]

// NewSet returns a set holding keys.
func NewSet[K comparable](keys ...K) *Set[K] { return reactive.NewSet(keys...) }

// The look of lists' rows, under the app's RowStyle. As before 1.0, a
// list is not padded, and a row is a plain box stacking what the row
// function makes, as wide as the list, rounded as it shows chosen.
var (
	listStyle    = &lazyStyle{make: func() style.Attr { return style.Overflow(style.Scroll) }}
	listRowStyle = &lazyStyle{make: func() style.Attr { return themedRadius(6) }}
	// Chosen in a collection without the focus, and with it.
	chosenDim   = &lazyStyle{make: func() style.Attr { return style.Background(style.Palette.SurfacePressed) }}
	chosenFocus = &lazyStyle{make: func() style.Attr {
		return style.Of(style.Background(style.Palette.Accent), style.TextColor(style.Palette.AccentText))
	}}
)

// ListRow is a row of a List, as its row function makes it: what it shows
// may follow the row's index and whether it is chosen.
type ListRow struct{ r rowHandle }

type rowHandle interface {
	index() int
	selected() bool
	focused() bool
	element() Element
}

// Index returns the index of the row's item among the items, which
// changes as items come and go above it: a binding reading it follows it.
func (r ListRow) Index() int { return r.r.index() }

// Selected reports whether the row is chosen, and a binding reading it
// follows that alone.
func (r ListRow) Selected() bool { return r.r.selected() }

// Focused reports whether the keys are on the row while the list has the
// keyboard focus, as a row draws its own focus ring: the row the arrows
// move from, which is the chosen one in a list choosing one (Select), and
// may be any in a list choosing several (SelectMany). A list choosing no
// rows has none. A binding reading it follows it.
func (r ListRow) Focused() bool { return r.r.focused() }

// Element returns the row's element, to give it handlers or a label.
// Style the rows with the list's RowStyle: the style of a chosen row is
// the list's.
func (r ListRow) Element() Element { return r.r.element() }

// ListElement is a List.
type ListElement[T any, K comparable] struct {
	Element
	v  *virtual[T, K]
	ch *choice[K]
	// items are the items shown.
	items []T
	// label names an item, for assistive technology and typing.
	label func(T) string
	// toggles makes a click on a row toggle it in or out of the choice,
	// as a Cmd-click, and toggleAt one where it reports true
	// (Toggles, ToggleAt).
	toggles  bool
	toggleAt func(item T, at Point) bool
	focus    *Signal[bool]
	// keep shows the chosen rows in the accent without the focus too
	// (KeepAccent).
	keep bool
	// rowStyle is the list's own row style (a tree's Prefix changes it),
	// and rows RowStyle's over it, which the rows keep as either changes.
	rowStyle, rows style.Attr
	// selBg and selText color the rows chosen in place of the accent
	// (SelectionColor, SelectionTextColor).
	selBg, selText style.Color
	activate       func(T)
	// reorder moves rows dragged (Reorder); held is a press on a row
	// chosen among several, which chooses it alone as it is released;
	// tapped is a finger's press, which chooses as it lifts so swipes pan
	// without running selection side effects first.
	reorder func(rows []int, to int)
	held    bool
	tapped  bool
	// out drags rows out of the list (DragRows), named by outLabel
	// (DragLabel).
	out      func(rows []int) any
	outLabel func(rows []int) string
	// ownLook says the rows show they are chosen by what holds the list,
	// as a table choosing cells, not by their styles.
	ownLook bool
	// drag is a drag choosing rows (DragSelect), and across what it does
	// sideways, choosing a table's cells (CellSelect).
	drag   *dragSel
	across *dragAcross
	// editors are the EditableTexts of rows, by row, in the order made;
	// rename cancels editing the text of a chosen row clicked, due after
	// renameDelay. pickEditor chooses among a row's the one the keys
	// edit, as a table's cursor cell's (CellSelect); without it, the
	// first.
	editors    map[nodeID][]*rowEditor
	rename     func()
	pickEditor func(row nodeID, eds []*rowEditor) *rowEditor
	// choiceEffects are the list-level selection/focus watchers owned by
	// v.owner (replacing per-row bindChosen/Selector allocations).
	choiceEffects []*reactive.Effect
}

func (l *ListElement[T, K]) addEditor(row nodeID, ed *rowEditor) func() {
	if l.editors == nil {
		l.editors = map[nodeID][]*rowEditor{}
	}
	l.editors[row] = append(l.editors[row], ed)
	return func() {
		eds := l.editors[row]
		if i := slices.Index(eds, ed); i >= 0 {
			eds = slices.Delete(eds, i, i+1)
			if len(eds) == 0 {
				delete(l.editors, row)
			} else {
				l.editors[row] = eds
			}
		}
	}
}

func (l *ListElement[T, K]) editDone() { l.c.e.setFocus(l.id, true) }

// chosenEditor returns the EditableText the keys edit: of the row
// chosen, and in a table choosing cells, of the cursor's cell.
func (l *ListElement[T, K]) chosenEditor() *rowEditor {
	i, ok := l.ch.cursor()
	if !ok || len(l.editors) == 0 {
		return nil
	}
	r := l.v.rows[l.ch.key(i)]
	if r == nil {
		return nil
	}
	eds := l.editors[r.node]
	switch {
	case len(eds) == 0:
		return nil
	case l.pickEditor != nil:
		return l.pickEditor(r.node, eds)
	}
	return eds[0]
}

// editChosen edits the text of the row chosen, reporting whether it has
// one.
func (l *ListElement[T, K]) editChosen() bool {
	ed := l.chosenEditor()
	return ed != nil && ed.start()
}

// EditChosen starts editing the EditableText of the row chosen, in a
// table choosing cells (CellSelect) that of the cursor's cell, as F2
// does, and reports whether there is one to edit: for an app's own
// gesture, as a double click (OnActivate) editing a cell.
func (l *ListElement[T, K]) EditChosen() bool {
	if !l.Valid() {
		return false
	}
	var ok bool
	l.c.e.handle(func() { ok = l.editChosen() })
	return ok
}

// pressEdit follows a press on row r for its EditableText: a click on the
// text of the row chosen edits it after renameDelay, unless another press
// comes first, as Finder renames.
func (l *ListElement[T, K]) pressEdit(r *vrow[T, K], ev PointerEvent, chosen bool) {
	if l.rename != nil {
		l.rename()
		l.rename = nil
	}
	e := l.c.e
	if !chosen || ev.Clicks != 1 || ev.Mods != 0 {
		return
	}
	var ed *rowEditor
	for _, x := range l.editors[r.node] {
		if e.absRect(x.text).Contains(e.unpose(x.text, ev.Window)) {
			ed = x
		}
	}
	if ed == nil {
		return
	}
	key := r.key
	l.rename = e.schedule(renameDelay, func() {
		l.rename = nil
		if !l.Valid() || !l.ch.peekChosen(key) {
			return
		}
		if i, ok := l.ch.cursor(); ok && l.ch.key(i) == key {
			if slices.Contains(l.editors[r.node], ed) && l.v.rows[key] == r {
				ed.start()
			}
		}
	})
}

// List returns a vertical list of items, a row for each made with row,
// keyed by key: only the rows in view, and a couple beyond each edge, are
// made, as the list scrolls, so a list of a million items costs as much as
// one of a hundred. A row is made once while it shows: as the items
// change, the rows of the keys that stay are kept, and a row whose item
// changed under its key is made anew, as For does (keep what changes of an
// item in signals of its own to change only what shows it). Keys must be
// unique.
//
// Rows are measured, unless RowHeight gives them all one height, which is
// cheaper for lists of millions. With Select a click or the arrow keys
// choose a row, with SelectMany several; OnActivate hears Enter and
// double clicks. A list choosing rows is one stop of Tab; one choosing
// none takes no focus.
//
// It is as high as its rows, and scrolls where its parent has less room:
// Grow it to fill the room its parent leaves. Give it a parent that
// bounds it, not a ScrollView, where it would be as high as all its rows
// and make them all, up to 4,096 (but those MadeWhileShown leaves to what
// the ScrollView shows).
//
//	ui.List(app.files, func(f File) int { return f.ID }, func(f File, r ui.ListRow) {
//		ui.Text(f.Name)
//	}).Select(app.chosen).RowLabel(func(f File) string { return f.Name })
func List[T any, K comparable, V ListValue[T]](items V, key func(T) K, row func(item T, r ListRow)) *ListElement[T, K] {
	c := cur()
	l := newList(c, key, listStyle.get(), listRowStyle.get())
	l.v.mount = func(r *vrow[T, K]) {
		l.mountRow(r)
		row(r.item, ListRow{r})
	}
	l.Role(RoleList)
	l.ch.rangeTracked = itemsHaveRevision[T](items)
	bindItems(l.Valid, items, l.setItems)
	return l
}

// newList makes a list without its rows' content.
func newList[T any, K comparable](c *Context, key func(T) K, style, rowStyle style.Attr) *ListElement[T, K] {
	key = hashableKey(key)
	v, el := newVirtual(c, key, style)
	// focus is the list's own state, which it writes as it is set up
	// (KeepAccent, KeepFocus) as well as when the focus moves.
	l := &ListElement[T, K]{Element: el, v: v, focus: NewSignal(false).OwnedWrite(), rowStyle: rowStyle}
	v.same = sameItem[T]()
	v.at = func(i int) T { return l.items[i] }
	l.ch = &choice[K]{
		e:     c.e,
		owner: el.id,
		scope: v.owner,
		count: func() int { return len(l.items) },
		key:   func(i int) K { return key(l.items[i]) },
		gen:   func() uint32 { return v.gen },
		show: func(i int) {
			v.show(i, 0)
			v.noteUser()
		},
	}
	l.ch.step = stepList(l.ch.count, v.page)
	v.selected, v.focused = l.ch.chosen, l.ch.focused
	v.peekSelected, v.peekFocused = l.ch.peekChosen, l.ch.peekFocused
	v.rowPtr = l.handleRowPointer
	v.takesRowPtr = func() bool {
		return (l.takesPresses() || len(l.editors) > 0) && l.reorder == nil && l.out == nil && l.across == nil
	}
	v.cursor = l.ch.cursor
	v.choose = func(i int) bool {
		if v.header != nil && v.header(i) || l.ch.sel == nil && l.ch.set == nil {
			return false
		}
		c.e.setFocus(l.id, true)
		c.e.handle(func() { l.ch.click(i, 0) })
		return true
	}
	v.placed = func(r *vrow[T, K]) {
		if l.label != nil {
			l.nameRow(r)
		}
		c.e.mark(r.node, dirtyAccess)
	}
	l.setRowStyle()
	// Handle right-clicks on rows once at the list instead of allocating a
	// menuPress closure for every mounted row.
	c.e.x(el.id).moreOf().menuPress = func(target nodeID) {
		r := l.v.rowOfNode(target)
		if r == nil {
			return
		}
		// The list takes the keyboard focus, as Finder's and Explorer's
		// do, so the keys act on the rows the menu acts on, as the paste
		// key on what the menu cut.
		if e := c.e; !e.x(el.id).keepFocusIn && !e.within(e.focused, el.id) {
			e.setFocus(el.id, false)
		}
		if rx := c.e.ext[r.node]; rx != nil && rx.more.menuPress != nil {
			return
		}
		i, ok := l.v.current(r)
		switch {
		case !ok:
			c.e.menuGone = true
		case l.v.header == nil || !l.v.header(i):
			l.ch.menuPress(i)
		}
	}
	// The accent stays while the focus is in a row, or in a menu opened
	// from one.
	c.e.followFocusOwned(el.id, func(on bool) {
		l.ch.focusIn(on)
		l.focus.Set(on || l.keep)
		if l.keep && l.ch.sel != nil {
			if r := l.v.rows[l.ch.sel.Peek()]; r != nil {
				l.syncRowChoice(r)
			}
		}
	})
	el.OnKey(func(k KeyEvent) bool {
		if c.e.focused != el.id && c.e.editor() != nil || c.e.clicksInside(el.id, k) {
			return false
		}
		if k.Mods == 0 && (k.Key == KeyF2 || k.Key == KeyEnter && macKeys) && l.editChosen() {
			return true
		}
		return l.ch.keyDown(k) || v.pageKeys(k)
	})
	c.e.x(el.id).widget = rowEditHost(l)
	if c.e.rowMenu == nil {
		c.e.rowMenu = chosenRowMenu
	}
	return l
}

// menuRower is a collection whose row chosen takes the menu key.
type menuRower interface{ menuRow() nodeID }

// menuRow returns the row chosen that the keys move from, if it is made.
func (l *ListElement[T, K]) menuRow() nodeID {
	i, ok := l.ch.cursor()
	if !ok || i >= l.v.n {
		return 0
	}
	k := l.ch.key(i)
	if r := l.v.rows[k]; r != nil && l.ch.peekChosen(k) {
		return r.node
	}
	return 0
}

// chosenRowMenu is the engine's rowMenu: in the focused list, the
// outermost element with a context menu in the row chosen, and below
// the row, where its menu opens.
func chosenRowMenu(e *engine, focused nodeID) (nodeID, Point) {
	x := e.ext[focused]
	if x == nil {
		return 0, Point{}
	}
	mr, ok := x.widget.(menuRower)
	if !ok {
		return 0, Point{}
	}
	row := mr.menuRow()
	if row == 0 {
		return 0, Point{}
	}
	// Breadth first, for the outermost.
	level := []nodeID{row}
	for len(level) > 0 {
		var next []nodeID
		for _, at := range level {
			if e.n(at).flags&(flagDisabled|flagRemoved|flagHidden) != 0 {
				continue
			}
			if x := e.ext[at]; x != nil && x.more.onMenu != nil {
				r := e.absRect(row)
				p := Point{r.X, r.Y + r.H}
				if e.rtlAt(row) {
					p.X += r.W
				}
				return at, p
			}
			for c := e.n(at).first; c != 0; c = e.n(c).next {
				next = append(next, c)
			}
		}
		level = next
	}
	return 0, Point{}
}

// setRowStyle sets the styles of the rows, chosen or not: RowStyle's
// over the list's own.
func (l *ListElement[T, K]) setRowStyle() {
	s := style.Of(l.rowStyle, l.rows)
	t := &l.c.e.styles
	dim, focus := selectionStyles(l.selBg, l.selText)
	l.v.chosen = chosenStyles{t.styleID(s), t.styleID(s, dim), t.styleID(s, focus)}
	l.v.rowStyle = l.v.chosen[0]
	if len(l.v.rows) > 0 {
		for _, r := range l.v.rows {
			r.chosenState = 255
			if (l.ch.sel != nil || l.ch.set != nil) && !l.ownLook {
				l.syncRowChoice(r)
			} else {
				l.c.e.setBase(r.node, l.v.rowStyle)
			}
		}
	}
}

// syncRowChoice updates r's selection/focus signals and visual highlight in
// place without allocating per-row Selector entries or chosenBind effects.
func (l *ListElement[T, K]) syncRowChoice(r *vrow[T, K]) {
	chosen := l.ch.peekChosen(r.key)
	if r.selSig != nil {
		r.selSig.Set(chosen)
	}
	if r.focSig != nil {
		r.focSig.Set(l.ch.peekFocused(r.key))
	}
	if (l.ch.sel == nil && l.ch.set == nil) || l.ownLook {
		return
	}
	var s uint8
	if chosen {
		if l.focus.Peek() {
			s = 2
		} else {
			s = 1
		}
	}
	if s == r.chosenState {
		return
	}
	e, id := l.c.e, r.node
	if e.n(id).flags&flagRemoved != 0 {
		return
	}
	e.setBase(id, l.v.chosen[s])
	e.setState(id, stateChecked, s > 0)
	x := e.x(id)
	x.states |= accessSelectable
	if s > 0 {
		x.states |= accessSelected
	} else {
		x.states &^= accessSelected
	}
	e.mark(id, dirtyAccess)
	r.chosenState = s
}

// watchChoice installs list-level watchers on selection and focus owned by
// v.owner (lower depth than row owners) so selection changes update only the
// affected mounted rows with zero per-row Selector churn.
func (l *ListElement[T, K]) watchChoice() {
	for _, ef := range l.choiceEffects {
		ef.Dispose()
	}
	l.choiceEffects = l.choiceEffects[:0]
	if l.ch.sel == nil && l.ch.set == nil {
		l.ch.onLead = nil
		return
	}
	l.ch.onLead = func() {
		if r := l.v.rows[l.ch.atKey]; r != nil {
			l.syncRowChoice(r)
		}
	}
	l.v.owner.Run(func() {
		if sel := l.ch.sel; sel != nil {
			var prev K
			hasPrev := false
			l.choiceEffects = append(l.choiceEffects, reactive.NewEffect(func() {
				cur := sel.Get()
				untracked(func() {
					if hasPrev && prev != cur {
						if r := l.v.rows[prev]; r != nil {
							l.syncRowChoice(r)
						}
					}
					prev, hasPrev = cur, true
					if r := l.v.rows[cur]; r != nil {
						l.syncRowChoice(r)
					}
				})
			}))
		}
		if set := l.ch.set; set != nil {
			l.choiceEffects = append(l.choiceEffects, reactive.NewEffect(func() {
				set.Len()
				untracked(func() {
					for _, r := range l.v.rows {
						l.syncRowChoice(r)
					}
				})
			}))
		}
		l.choiceEffects = append(l.choiceEffects, reactive.NewEffect(func() {
			l.focus.Get()
			untracked(func() {
				if l.ch.set != nil {
					for _, r := range l.v.rows {
						l.syncRowChoice(r)
					}
				} else if l.ch.sel != nil {
					if r := l.v.rows[l.ch.sel.Peek()]; r != nil {
						l.syncRowChoice(r)
					}
				}
			})
		}))
	})
	if len(l.v.rows) > 0 {
		for _, r := range l.v.rows {
			if !l.ownLook {
				l.c.e.x(r.node).states |= accessSelectable
			}
			r.chosenState = 255
			l.syncRowChoice(r)
		}
	}
}

// handleRowPointer processes a pointer event on row r.
func (l *ListElement[T, K]) handleRowPointer(r *vrow[T, K], ev PointerEvent) {
	e := l.c.e
	x := e.x(r.node)
	// The items may have changed since the rows were placed: the row
	// is its item's, wherever it went.
	i, ok := l.v.current(r)
	if ev.Kind == PointerPress && ev.Button == 0 {
		l.held, l.tapped = false, false
	}
	if !ok && ev.Kind == PointerPress {
		return
	}
	finger := e.byFinger && x.fingerPans
	if !finger && l.drag != nil && l.reorder == nil && l.out == nil && l.ch.set != nil && (ev.Button == 0 || ev.Kind != PointerPress) {
		// Rows that drag to reorder take a drag from them: a drag
		// chooses rows only in a list that does not reorder.
		l.dragPointer(i, ev)
	}
	if ev.Button != 0 {
		return
	}
	switch ev.Kind {
	case PointerRelease:
		if l.tapped {
			l.tapped = false
			if ok && (l.v.header == nil || !l.v.header(i)) {
				l.choosePress(r, i, ev)
			}
			return
		}
		if l.held {
			l.held = false
			if ok {
				reactive.Batch(func() {
					l.ch.click(i, 0)
					if l.across != nil && l.across.commit != nil {
						l.across.commit()
					}
				})
			} else if l.across != nil && l.across.clear != nil {
				l.across.clear()
			}
		}
		return
	case PointerCancel:
		l.held, l.tapped = false, false
		if l.across != nil && l.across.clear != nil {
			l.across.clear()
		}
		return
	case PointerPress:
	default:
		return
	}
	if l.v.header != nil && l.v.header(i) {
		return
	}
	if finger {
		// A finger chooses as it lifts within the slop, not as it goes
		// down, so a swipe starting on a row pans what scrolls around
		// it without running selection side effects first.
		l.tapped = true
		return
	}
	if (l.reorder != nil || l.out != nil || l.drag != nil) && l.clickMods(r.item, ev) == 0 && ev.Clicks < 2 && l.ch.set != nil {
		hold := l.ch.set.PeekLen() > 1 && l.ch.set.PeekHas(r.key)
		if l.across != nil && l.across.chosen != nil && l.reorder == nil && l.out == nil {
			// A drag over the cells chooses them: the press
			// waits only inside the block. Rows that drag out
			// or reorder keep all those chosen for the drag.
			hold = l.across.chosen(l.ch.set.PeekHas(r.key), ev.Window)
		}
		if hold {
			// Dragging the rows chosen keeps them; a click on one of them
			// chooses it alone as the pointer goes up.
			l.held = true
			return
		}
	}
	l.choosePress(r, i, ev)
}

// takesPresses reports whether the list's rows do something with a press:
// choose (which editing a chosen row's text needs too), activate or drag.
// Otherwise, as before 1.0, they take none, and it goes to what is around
// them, as the list's own OnPointer.
func (l *ListElement[T, K]) takesPresses() bool {
	return l.ch.sel != nil || l.ch.set != nil || l.ch.activate != nil || l.drag != nil ||
		l.reorder != nil || l.out != nil
}

// mountRow gives a row being made what makes it a row of the list: its
// handlers and whether it is chosen.
func (l *ListElement[T, K]) mountRow(r *vrow[T, K]) {
	e := l.c.e
	id := r.node
	if l.takesPresses() {
		e.n(id).flags |= flagClickable
	}
	if l.takesPresses() || l.editors != nil {
		x := e.x(id)
		x.fingerPans = true
		if l.reorder != nil || l.out != nil || l.across != nil {
			x.moreOf().onPointer = func(ev PointerEvent) { l.handleRowPointer(r, ev) }
		}
	}
	if (l.ch.sel != nil || l.ch.set != nil) && !l.ownLook {
		e.x(id).states |= accessSelectable
		l.syncRowChoice(r)
	}
	switch {
	case l.reorder != nil:
		l.reorderRow(r)
	case l.out != nil:
		l.dragOutRow(r)
	}
}

// choosePress chooses row i on a primary press (or a finger's release),
// arming inline rename when already chosen and activating on a double click.
func (l *ListElement[T, K]) choosePress(r *vrow[T, K], i int, ev PointerEvent) {
	if l.editors != nil {
		l.pressEdit(r, ev, l.ch.peekChosen(r.key))
	}
	l.ch.click(i, l.clickMods(r.item, ev))
	if ev.Clicks == 2 && l.ch.activate != nil {
		l.ch.activate(i)
	}
}

// setItems shows list.
func (l *ListElement[T, K]) setItems(list []T) {
	l.items = list
	l.v.setItems(len(list))
	x := l.c.e.x(l.id)
	x.accOf().setSize = len(list)
}

// itemsHaveRevision reports whether the collection's items are supplied
// through a reactive value. A plain slice or an arbitrary callback may
// expose edits the collection has not observed.
func itemsHaveRevision[T any, V ListValue[T]](items V) bool {
	switch any(items).(type) {
	case *Signal[[]T], *Memo[[]T]:
		return true
	default:
		return false
	}
}

// bindItems calls set with items now and as they change: every time
// what gives them runs, as a slice changed in place is the same slice.
// Once alive reports the element they show in gone, it stops: the
// element's id may be another's by then (#3045).
func bindItems[T any, V ListValue[T]](alive func() bool, items V, set func([]T)) {
	var get func() []T
	switch x := any(items).(type) {
	case []T:
		set(x)
		return
	case func() []T:
		get = x
	case *Signal[[]T]:
		get = x.Get
	case *Memo[[]T]:
		get = x.Get
	default:
		get, _ = asyncRead(x).(func() []T)
	}
	watchWhile(alive, get, func(list, _ []T) { set(list) }, nil)
}

// RowHeight gives every row the height h, which spares measuring them:
// the way to show millions of rows.
func (l *ListElement[T, K]) RowHeight(h float32) *ListElement[T, K] {
	l.v.fixed, l.v.spaced = max(h, 0), 0
	l.c.e.mark(l.id, dirtyLayout)
	return l
}

// MoveAnimation makes the rows in view glide to their places as the
// items change, as a, rather than jump there: a row whose place changed,
// as rows came, went or moved above it, shows where it showed, and goes
// on from there. Scrolling is not animated, and rows coming into view
// show at their places. Rows go to their places at once where the desktop
// asks for less motion.
func (l *ListElement[T, K]) MoveAnimation(a Animation) *ListElement[T, K] {
	if a.Duration == 0 {
		a.Spring.physics() // panics now for invalid options
	}
	if e := l.c.e; e.motion == nil {
		e.motion = motionCode{}
	}
	l.v.move = &a
	return l
}

// EstimatedRowHeight is how high the list takes rows it has not measured
// to be, until it has measured some: the height of a typical row.
func (l *ListElement[T, K]) EstimatedRowHeight(h float32) *ListElement[T, K] {
	l.v.hs.def, l.v.hs.hasDef = float64(h), h > 0
	return l
}

// Overscan makes n rows beyond each edge of the view, 2 by default, for
// Tab to reach and assistive technology to read.
func (l *ListElement[T, K]) Overscan(n int) *ListElement[T, K] {
	n = max(n, 0)
	if l.Valid() && l.v.overscan != n {
		l.v.overscan = n
		l.c.e.mark(l.id, dirtyWindow)
	}
	return l
}

// MadeWhileShown makes the rows of the items for which fn reports true
// only while they show inside the scroll containers and clips around the
// list, or are within a screen of it, rather than whenever they are in
// its own view: costly rows of a list as high as its rows, or higher
// than what shows of it, in a page that scrolls as a whole, as the cards
// of an editor as tall as its text. Out of what shows, such a row takes
// the height it had when last made, or the estimate. The list places its
// rows again as the containers around it scroll by half a screen.
func (l *ListElement[T, K]) MadeWhileShown(fn func(item T) bool) *ListElement[T, K] {
	v := l.v
	v.whileShown = func(i int) bool { return fn(v.at(i)) }
	if v.coverFor == nil {
		// Set here, so that apps without it do not link following what
		// shows.
		v.shownH = map[K]float32{}
		var at Rect
		follows := false
		v.coverFor = func(top float32) {
			e := v.e
			if !follows {
				follows = true
				e.followShown(v.id, v, func(r Rect) bool {
					if r.Empty() || at.Empty() {
						return r.Empty() != at.Empty()
					}
					m := at.H / 2
					return abs32(r.Y-at.Y) > m || abs32(r.Y+r.H-at.Y-at.H) > m
				})
			}
			at = e.shownPart(v.id)
			if at.Empty() {
				v.cover = [2]float64{math.Inf(1), math.Inf(-1)}
				return
			}
			// A screen beyond each edge of what shows: the rows are made
			// before they come into it.
			m := float64(at.H)
			v.cover = [2]float64{float64(at.Y-top) - m, float64(at.Y+at.H-top) + m}
		}
	}
	v.e.mark(v.id, dirtyWindow)
	return l
}

// RowStyle styles the rows, over the list's own row style. Chosen rows
// show the theme's accent over it while the list has the focus, and a
// gray otherwise. Set it before the list shows.
func (l *ListElement[T, K]) RowStyle(s style.Attr) *ListElement[T, K] {
	l.rows = s
	l.setRowStyle()
	return l
}

// RowLabel names the items: assistive technology reads a row's name, and
// typing the first letters of a name while the list has the focus chooses
// its row. A row's name follows the signals fn reads, as a Label given a
// function does; a row the row function names with Label keeps its own.
func (l *ListElement[T, K]) RowLabel(fn func(T) string) *ListElement[T, K] {
	l.label = fn
	l.ch.label = func(i int) string { return fn(l.items[i]) }
	return l
}

// nameRow names row r with RowLabel's function as it is placed. The first
// time, it binds the name to what the function reads, for as long as the
// row lasts; after, the item may be another under the same key, so it is
// read again. A row the app named with Label keeps that name.
func (l *ListElement[T, K]) nameRow(r *vrow[T, K]) {
	el := r.element()
	if r.named {
		l.setRowName(el, l.label(r.item))
		return
	}
	r.named = true
	r.owner.Run(func() {
		follow(func() {
			s := l.label(r.item)
			untracked(func() { l.setRowName(el, s) })
		})
	})
}

// setRowName names row el s, unless the app named it with Label.
func (l *ListElement[T, K]) setRowName(el Element, s string) {
	id := el.node()
	if id == 0 {
		return
	}
	e := l.c.e
	if x := e.x(id); x.labelBy == 0 && x.label != s {
		x.label = s
		e.mark(id, dirtyAccess)
	}
}

// Select lets the user choose a row: a click, or Up, Down, Home and End
// (and Page Up and Page Down but on macOS, where they scroll) while the
// list has the focus. sel holds the key of the row chosen, which the app
// may set too: a key no row has chooses none. With SelectMany, it is the
// row the keys move from and Shift chooses from.
func (l *ListElement[T, K]) Select(sel *Signal[K]) *ListElement[T, K] {
	l.ch.sel, l.ch.appSel, l.ch.keyRow = sel, true, nil
	if l.ch.set == nil {
		l.ch.selector = nil
	}
	l.watchChoice()
	// Choosing rows, it takes the focus, for the keys, unless another
	// control keeps it (KeepFocus); and assistive technology sees a list
	// choosing its rows.
	if !l.c.e.x(l.id).keepFocusIn {
		l.Focusable()
	}
	l.c.e.x(l.id).states |= platform.AccessSelectable
	return l
}

// SelectMany lets the user choose several rows, held by their keys in
// set: a click chooses one, Cmd-click (Ctrl-click on Linux and Windows)
// adds a row or takes it out, Shift-click and Shift with the keys choose
// those from the row last chosen, and Cmd+A all of them. On Linux and
// Windows, Ctrl with the keys moves without choosing, and Ctrl+Space
// chooses the row there or takes it out.
func (l *ListElement[T, K]) SelectMany(set *Set[K]) *ListElement[T, K] {
	l.ch.set, l.ch.selector = set, nil
	if l.ch.sel == nil {
		var zero K
		l.ch.sel = reactive.NewSignal(zero)
	}
	l.watchChoice()
	x := l.c.e.x(l.id)
	if !x.keepFocusIn {
		l.Focusable()
	}
	x.states |= platform.AccessSelectable | platform.AccessMultiselectable
	return l
}

// MenuKeepsSelection leaves the rows chosen as they are when a right-click
// opens a context menu on a row. Without it, a list choosing several rows
// (SelectMany) chooses the row clicked, alone, unless it is chosen, for
// the menu to act on the rows chosen.
func (l *ListElement[T, K]) MenuKeepsSelection() *ListElement[T, K] {
	l.ch.keepOnMenu = true
	return l
}

// Toggles makes a click on a row of a list choosing several rows
// (SelectMany) take it into the choice or out of it, as a Cmd-click
// (Ctrl-click on Linux and Windows) does, with no key held, as a list
// whose rows have check boxes does. Shift-clicks still extend the choice.
func (l *ListElement[T, K]) Toggles() *ListElement[T, K] {
	l.toggles = true
	return l
}

// ToggleAt makes a click on a row toggle it as Toggles does only where fn
// reports true, given the row's item and where the click is in the row's
// box: on a check box drawn at the row's start, while a click past it
// chooses the row alone.
//
//	ui.List(files, key, row).SelectMany(chosen).ToggleAt(func(f File, at ui.Point) bool {
//		return at.X < 32
//	})
func (l *ListElement[T, K]) ToggleAt(fn func(item T, at Point) bool) *ListElement[T, K] {
	l.toggleAt = fn
	return l
}

// clickMods returns the modifiers a click on the row of item at (x, y)
// in its box chooses with: Cmd's too where the row toggles.
func (l *ListElement[T, K]) clickMods(item T, ev PointerEvent) Modifiers {
	mods := ev.Mods
	if l.ch.set != nil && mods&Shift == 0 && (l.toggles || l.toggleAt != nil && l.toggleAt(item, Point{ev.X, ev.Y})) {
		mods |= Cmd
	}
	return mods
}

// ExtendTo chooses the rows from the one Shift extends from to row i, as
// a Shift-click on it does, and makes it the row the keys move from: for
// keys of the app's own, as one that extends the choice to the last row.
// It does nothing without SelectMany.
func (l *ListElement[T, K]) ExtendTo(i int) {
	if !l.Valid() || l.ch.set == nil || i < 0 || i >= l.ch.count() || l.v.header != nil && l.v.header(i) {
		return
	}
	l.ch.extend(i, false)
}

// OnActivate runs fn with the item of a row double clicked, or chosen
// when Enter is pressed.
func (l *ListElement[T, K]) OnActivate(fn func(item T)) *ListElement[T, K] {
	l.activate = fn
	l.ch.activate = func(i int) { fn(l.items[i]) }
	return l
}

// ScrollTo scrolls the list to show the row of index i at align: Start
// at the top, End at the bottom, Center in the middle, and 0 as little as
// shows it whole. Given an Animation, it glides there, in frames that
// only paint, the wheel or a finger taking over: to where the heights
// known put the row, as rows not measured yet are estimated, and the row
// lands in place as the glide ends. While the desktop asks for less
// motion, it scrolls at once.
//
//	list.ScrollTo(0, s.Start, ui.Smooth) // back to the top
func (l *ListElement[T, K]) ScrollTo(i int, align style.Alignment, a ...Animation) {
	if l.Valid() {
		l.v.glideTo(i, align, a)
	}
}

// Reveal scrolls the list as little as shows the part of the row of
// index i from y down, h high, in DIPs from the row's top: a caret in a
// row taller than the list. The point HoldRow holds, as the caret it
// moves, is held from where this leaves it.
func (l *ListElement[T, K]) Reveal(i int, y, h float32) {
	if l.Valid() {
		v := l.v
		v.held = nil
		v.takeOver()
		v.want, v.wantPart, v.wantY, v.wantH, v.wantFrames = i, true, y, h, 0
		v.e.mark(v.id, dirtyWindow|dirtyPaint|dirtyAccess)
	}
}

// ScrollBy scrolls the list by dy DIPs, down for a positive dy, as the
// wheel does, as far as its rows go, and reports whether it moved: a view
// that scrolls on its own, as a feed following what comes in.
func (l *ListElement[T, K]) ScrollBy(dy float32) bool {
	if !l.Valid() {
		return false
	}
	l.v.takeOver()
	return l.v.scrollBy(float64(dy))
}

// KeepOffset keeps the list where it is scrolled as its items change,
// while v is true, rather than with the item at its top: for rows sorted
// again as they change, as a process monitor's, which the list would
// otherwise scroll along with the item at its top, or for a list showing
// the newest first, kept at its top as new items come above. The state
// of a row, the choice and the row Shift chooses from still follow their
// items. v is read as the items change: a signal true only while the
// list shows its top keeps it there.
func (l *ListElement[T, K]) KeepOffset[V BoolValue](v V) *ListElement[T, K] {
	bindBool(v, func(keep bool) { l.v.keepOffset = keep })
	return l
}

// Keep makes the rows of the indexes rows returns, and keeps them, whether
// they are in view or not, where they would be: a row of an element that
// keeps state, as a video playing or a form half filled, keeps it while
// the list scrolls away, and its height, so that the rows around it keep
// their places as it changes. It is asked at each layout, as the list
// lays out; keep the indexes found rather than looking for them each
// time.
func (l *ListElement[T, K]) Keep(rows func() []int) *ListElement[T, K] {
	l.v.keep = rows
	l.c.e.mark(l.id, dirtyWindow|dirtyPaint)
	return l
}

// HoldRow keeps a point of a row where it is in the view as the rows
// above it change height, rather than the top of the first row in view:
// fn returns the row, by its index, and how far below its top the point
// is, or false for none. An editor holds the line of its caret while
// paragraphs above it grow, as browsers hold the focused element. The
// view's top holds still while the view is scrolled to it, and fn is
// asked as the list lays out, after the row is measured again.
func (l *ListElement[T, K]) HoldRow(fn func() (i int, y float32, ok bool)) *ListElement[T, K] {
	l.v.hold = fn
	return l
}

// OnWidth tells fn the width of the list's view, which its rows are as
// wide as, as it first lays out and whenever it changes, before it makes
// the rows in view: a row made then knows how wide it is to be, as an
// editor's block makes an element for the text's width.
func (l *ListElement[T, K]) OnWidth(fn func(w float32)) *ListElement[T, K] {
	prev := l.v.sized
	l.v.sized = func(w float32) {
		if prev != nil {
			prev(w)
		}
		fn(w)
	}
	return l
}

// ContentHeight returns how tall the list's rows are together, with the
// gaps between them, as its last layout found them: the rows measured at
// their heights, the others estimated. An app that sizes the list to its
// rows, in a scroll container of its own, reads it. It is 0 before the
// list was laid out.
func (l *ListElement[T, K]) ContentHeight() float32 {
	if !l.Valid() {
		return 0
	}
	return float32(l.v.content)
}

// FollowEnd starts the list at its end, and keeps the end in view as rows
// are added or grow while it shows it, as a chat or a log does: scrolling
// away from the end stops following it, and scrolling back to it follows
// again.
func (l *ListElement[T, K]) FollowEnd() *ListElement[T, K] {
	l.v.follow, l.v.following = true, true
	l.c.e.mark(l.id, dirtyWindow|dirtyPaint)
	return l
}

// FollowAnimation makes a list following its end (FollowEnd) glide to it
// as rows are added or grow, as a says (Smooth, a spring or a curve),
// rather than show it at once: what is added comes up from below, as chat
// apps scroll. The rows that stay show where they were in the frame the
// rows change, and glide to their places from there, down as well as the
// last row shrinks or goes, in a list its rows fit as Justify puts them.
// A glide on its way goes on from where it is as more comes; the user
// scrolling toward the end brings it nearer, and away stops it. Where the desktop asks for less motion
// the end shows at once.
func (l *ListElement[T, K]) FollowAnimation(a Animation) *ListElement[T, K] {
	l.v.glide, l.v.glideFor = &a, 0
	return l
}

// HoldPlace keeps a list following its end (FollowEnd) where it is in its
// next layout, rather than following the end, as a fold opening in the
// last message of a chat does, for the line clicked to stay under the
// pointer: call it as the rows change. The list follows its end again
// once it shows it, as when the user scrolls back to it.
func (l *ListElement[T, K]) HoldPlace() {
	if l.Valid() {
		l.v.following, l.v.lagFrom = false, 0
		// For the next layout, which follows on if nothing grew.
		l.c.e.mark(l.id, dirtyWindow)
	}
}

// AtEnd reports whether the list showed its end in its last frame: a
// binding reading it follows it, as a button to the latest message shown
// while the list is scrolled away from it.
func (l *ListElement[T, K]) AtEnd() bool {
	v := l.v
	if v.atEndSig == nil {
		v.atEndSig = reactive.NewSignal(v.atEnd)
	}
	return v.atEndSig.Get()
}

// ScrollToEnd scrolls the list to its end, as the rows are next placed:
// rows added after the call, as in the handler that adds a message, are
// included. A list with FollowEnd follows it again.
func (l *ListElement[T, K]) ScrollToEnd() {
	if !l.Valid() || l.v.n == 0 {
		return
	}
	v := l.v
	v.following, v.lagFrom = true, 0
	v.show(v.n-1, style.End)
	// The end as the rows are next placed, rows added since included.
	v.wantEnd = true
}

// Header says which items head sections: the header of the section at the
// top of the list stays there while the rows of its section scroll under
// it, until the next header pushes it away, as the days of a chat. Give
// headers a background. Headers are not chosen: clicks pass them, and the
// keys move over them.
func (l *ListElement[T, K]) Header(fn func(item T) bool) *ListElement[T, K] {
	isHeader := func(i int) bool { return fn(l.items[i]) }
	l.v.header = isHeader
	l.ch.skip = isHeader
	step := l.ch.step
	l.ch.step = func(i int, k Key) int {
		j := step(i, k)
		n := l.ch.count()
		if j < 0 || j >= n {
			return j
		}
		d := 1
		if k == KeyEnd || j < i && k != KeyHome {
			d = -1
		}
		if i >= 0 && (k == KeyPageUp || k == KeyPageDown) {
			// A page ends before the header, if that moves at all.
			to := j
			for to != i && isHeader(to) {
				to -= d
			}
			if to != i {
				return to
			}
		}
		for j >= 0 && j < n && isHeader(j) {
			j += d
		}
		if j < 0 || j >= n {
			// Only headers that way: where it was.
			return i
		}
		return j
	}
	l.c.e.mark(l.id, dirtyWindow|dirtyPaint)
	return l
}

// Visible returns the rows the list showed in its last frame, from first
// up to last, not included.
func (l *ListElement[T, K]) Visible() (first, last int) { return l.v.first, l.v.last }

// Style sets the list's style, as Element.Style does.
func (l *ListElement[T, K]) Style(attrs ...style.Attr) *ListElement[T, K] {
	l.Element.Style(attrs...)
	return l
}

// Role sets the role assistive technology sees the list in, as
// Element.Role does: a list shown as a grid or a table (RoleGrid,
// RoleTable, RoleTreeGrid), as a spreadsheet's or a file browser's, has
// rows (RoleRow), which the app gives cells (RoleCell), in place of list
// items.
func (l *ListElement[T, K]) Role(r AccessRole) *ListElement[T, K] {
	l.Element.Role(r)
	if l.v.role != RoleListItem && l.v.role != RoleRow {
		return l // a tree's items
	}
	row := RoleListItem
	switch r {
	case RoleGrid, RoleTable, platform.RoleTreeGrid:
		row = RoleRow
	}
	if l.v.role != row {
		l.v.role = row
		e := l.c.e
		for _, rw := range l.v.rows {
			e.x(rw.node).role = row
			e.mark(rw.node, dirtyAccess)
		}
	}
	return l
}

// Label names the list for assistive technology, as Element.Label does.
func (l *ListElement[T, K]) Label[V StringValue](v V) *ListElement[T, K] {
	l.Element.Label(v)
	return l
}
