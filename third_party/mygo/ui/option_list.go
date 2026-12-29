package ui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// virtualOptionThreshold is the option count above which the built-in
// Select, SelectNamed, MultiSelect, Combobox, Autocomplete and
// TokenField virtualize their popup's rows: below it, all rows are
// built so the popup sizes its width to the widest option; above it,
// only the rows in view are made.
const virtualOptionThreshold = 50

// indexedOption pairs an option's value with its position so virtual
// rows keep unique int keys even when options contain duplicate values.
type indexedOption[T comparable] struct {
	i   int
	val T
}

// OptionListElement is a virtualized list of options inside the popup
// (or inline panel) of a SelectBase or ComboboxBase, returned by
// SelectParts.Items and ComboboxParts.Items: only the options in view,
// and a couple beyond each edge, are made, as List does.
//
// Its panel should bound its height (by the window's room, MaxHeight or
// Height) without setting Overflow Scroll of its own, as the option list
// scrolls itself.
type OptionListElement[T comparable] struct {
	Element
	v        *virtual[indexedOption[T], int]
	label    *func(T) string
	disabled *func(T) bool
}

// RowHeight gives every option row the fixed height h, which spares
// measuring them and keeps jumps in very long lists O(1).
func (o *OptionListElement[T]) RowHeight(h float32) *OptionListElement[T] {
	if o == nil || !o.Valid() {
		return o
	}
	o.v.fixed, o.v.spaced = max(h, 0), 0
	o.c.e.mark(o.id, dirtyLayout)
	return o
}

// EstimatedRowHeight is how high the option list takes rows it has not
// measured yet to be, until it has measured some.
func (o *OptionListElement[T]) EstimatedRowHeight(h float32) *OptionListElement[T] {
	if o == nil || !o.Valid() || h <= 0 {
		return o
	}
	o.v.hs.def = float64(h)
	return o
}

// Overscan makes n option rows beyond each edge of the view, 2 by
// default, for assistive technology and smooth scrolling.
func (o *OptionListElement[T]) Overscan(n int) *OptionListElement[T] {
	if o == nil || !o.Valid() {
		return o
	}
	n = max(n, 0)
	if o.v.overscan != n {
		o.v.overscan = n
		o.c.e.mark(o.id, dirtyWindow)
	}
	return o
}

// ItemLabel names each option for type-ahead (including off-screen
// options) and for assistive technology when the row function does not
// call Label on the item element. When T is string, options default to
// their own string value until ItemLabel overrides it.
func (o *OptionListElement[T]) ItemLabel(fn func(T) string) *OptionListElement[T] {
	if o != nil && o.label != nil {
		*o.label = fn
	}
	return o
}

// ItemDisabled reports whether an option cannot be chosen: keyboard
// navigation and type-ahead skip disabled options without mounting them,
// and mounted rows for them are marked Disabled.
func (o *OptionListElement[T]) ItemDisabled(fn func(T) bool) *OptionListElement[T] {
	if o != nil && o.disabled != nil {
		*o.disabled = fn
	}
	return o
}

// defaultOptionLabel returns the string identity label when T is string,
// or nil for other types.
func defaultOptionLabel[T comparable]() func(T) string {
	var zero T
	if _, ok := any(zero).(string); ok {
		return func(v T) string { return any(v).(string) }
	}
	return nil
}

// popupVirtual connects a virtualized option list (SelectParts.Items)
// to its popupBase.
type popupVirtual interface {
	openFocus(start int) bool
	key(k KeyEvent) bool
	releaseHit(h nodeID) nodeID
}

// Items makes a virtualized list of options inside Popup: only the
// options in view, and a couple beyond each edge, are made, as List
// does, so a select of thousands of options opens and reopens in the
// time of a dozen. options is a slice, or a function, signal or memo
// giving one. row styles, names and fills each item as it comes into
// view; item is already a focusable RoleOption, Checked while chosen,
// and chosen on click, Enter or Space.
//
// Leave Overflow Scroll off the popup's panel when using Items: the
// option list scrolls itself and shrinks to the window's room or the
// panel's MaxHeight.
func (s *SelectParts[T]) Items[V ListValue[T]](options V, row func(value T, item Element)) *OptionListElement[T] {
	c := here()
	e := c.e
	v, el := newVirtual(c, func(o indexedOption[T]) int { return o.i }, listStyle.get())
	v.role = RoleOption
	v.rowStyle = e.styles.styleID(rowBase.get())
	v.same = func(a, b indexedOption[T]) bool { return a.val == b.val }

	vl := &selectOptionList[T]{
		s:         s,
		v:         v,
		label:     defaultOptionLabel[T](),
		wantFocus: -1,
	}
	v.at = func(i int) indexedOption[T] { return indexedOption[T]{i: i, val: vl.items[i]} }
	v.mount = func(r *vrow[indexedOption[T], int]) {
		vl.mountRow(r, row)
	}
	v.placed = func(r *vrow[indexedOption[T], int]) {
		x := e.x(r.node)
		ac := x.accOf()
		ac.posInSet, ac.setSize = r.i+1, v.n
		if vl.label != nil {
			vl.nameRow(r)
		}
		e.mark(r.node, dirtyAccess)
	}
	v.swept = vl.afterLayout

	s.p.virt = vl
	if s.many != nil {
		s.order = func(add func(T)) {
			for _, v := range vl.items {
				add(v)
			}
		}
	}
	OnCleanup(func() {
		if s.p.virt == vl {
			s.p.virt = nil
		}
		if s.many != nil {
			s.order = nil
		}
	})

	bindItems(el.Valid, options, vl.setItems)
	return &OptionListElement[T]{Element: el, v: v, label: &vl.label, disabled: &vl.disabled}
}

type selectOptionList[T comparable] struct {
	s            *SelectParts[T]
	v            *virtual[indexedOption[T], int]
	items        []T
	label        func(T) string
	disabled     func(T) bool
	wantFocus    int
	wantFocusVis bool
	focusSeq     uint64
}

func (vl *selectOptionList[T]) setItems(list []T) {
	if at := vl.focusedIndex(); at >= 0 && (at >= len(list) || list[at] != vl.items[at]) {
		// Its row goes to another option: the panel holds the focus, for
		// the keys, until the option's own row takes it.
		e := vl.v.e
		vl.wantFocus, vl.wantFocusVis = slices.Index(list, vl.items[at]), e.focusVisible
		vl.focusSeq++
		e.setFocus(vl.s.p.panel, e.focusVisible)
	}
	vl.items = list
	vl.v.setItems(len(list))
}

func (vl *selectOptionList[T]) isDisabled(i int) bool {
	if i < 0 || i >= len(vl.items) {
		return true
	}
	if vl.disabled != nil && vl.disabled(vl.items[i]) {
		return true
	}
	if r := vl.mountedRow(i); r != nil && vl.v.e.n(r.node).flags&flagDisabled != 0 {
		return true
	}
	return false
}

func (vl *selectOptionList[T]) mountedRow(i int) *vrow[indexedOption[T], int] {
	r := vl.v.rows[i]
	if r == nil || r.pass != vl.v.pass || r.made != vl.v.gen || r.i != i {
		return nil
	}
	if vl.v.e.n(r.node).flags&flagRemoved != 0 {
		return nil
	}
	return r
}

func (vl *selectOptionList[T]) mountRow(r *vrow[indexedOption[T], int], row func(T, Element)) {
	e := vl.v.e
	id := r.node
	val := r.item.val
	el := r.element()
	el.Focusable().OnClick(func() {})
	if vl.disabled != nil && vl.disabled(val) {
		el.Disabled(true)
	}
	if vl.s.many != nil {
		chosen := func() bool { return slices.Contains(vl.s.many.Get(), val) }
		el.Checked(chosen).AccessSelected(chosen)
	} else {
		el.Checked(func() bool { return vl.s.selected.Get() == val })
		el.OnFocus(func(in bool) {
			if in {
				vl.s.hi.Set(id)
			} else if vl.s.hi.Peek() == id {
				vl.s.hi.Set(0)
			}
		})
		el.AccessSelected(func() bool {
			if vl.s.none.Get() {
				return vl.s.selected.Get() == val
			}
			return vl.s.isHi.Is(id)
		})
		OnCleanup(func() {
			if vl.s.hi.Peek() == id {
				vl.s.hi.Set(0)
			}
		})
	}
	e.x(id).moreOf().choose = func() { vl.chooseItem(id, val) }
	el.OnHover(func(in bool) {
		if in && vl.s.p.rest.moved(e.pointer) && e.n(id).flags&flagDisabled == 0 {
			vl.wantFocus = -1
			vl.focusSeq++
			if e.focused != id {
				e.setFocus(id, false)
			}
		}
	})
	row(val, el)
}

func (vl *selectOptionList[T]) chooseItem(id nodeID, val T) {
	e := vl.v.e
	keepOpen := false
	if id != 0 {
		if x := e.ext[id]; x != nil && x.keepOpen {
			keepOpen = true
		}
	}
	if !keepOpen && !vl.s.p.stays {
		vl.s.p.closeAll()
	}
	if vl.s.many != nil {
		vl.s.toggle(val)
	} else {
		setByUser(e, vl.s.Trigger.id, vl.s.selected, val)
	}
}

func (vl *selectOptionList[T]) nameRow(r *vrow[indexedOption[T], int]) {
	el := r.element()
	if r.named {
		vl.setRowName(el, vl.label(r.item.val))
		return
	}
	r.named = true
	r.owner.Run(func() {
		follow(func() {
			s := vl.label(r.item.val)
			untracked(func() { vl.setRowName(el, s) })
		})
	})
}

func (vl *selectOptionList[T]) setRowName(el Element, s string) {
	id := el.node()
	if id == 0 {
		return
	}
	e := vl.v.e
	if x := e.x(id); x.labelBy == 0 && x.label != s {
		x.label = s
		e.mark(id, dirtyAccess)
	}
}

func (vl *selectOptionList[T]) isChosen(val T) bool {
	if vl.s.many != nil {
		return slices.Contains(vl.s.many.Peek(), val)
	}
	return vl.s.selected.Peek() == val
}

func (vl *selectOptionList[T]) step(i, dir int) int {
	for i += dir; i >= 0 && i < len(vl.items); i += dir {
		if !vl.isDisabled(i) {
			return i
		}
	}
	return -1
}

func (vl *selectOptionList[T]) stepPage(at, dir int) int {
	n := len(vl.items)
	if n == 0 {
		return -1
	}
	if at < 0 {
		if dir > 0 {
			return vl.step(-1, 1)
		}
		return vl.step(n, -1)
	}
	target := vl.v.page(at, dir)
	if !vl.isDisabled(target) {
		return target
	}
	if to := vl.step(target, dir); to >= 0 {
		return to
	}
	return vl.step(target, -dir)
}

func (vl *selectOptionList[T]) focusedIndex() int {
	if vl.wantFocus >= 0 && vl.wantFocus < len(vl.items) {
		return vl.wantFocus
	}
	e := vl.v.e
	if e.focused == 0 {
		return -1
	}
	for id := e.focused; id != 0; id = e.n(id).parent {
		if e.n(id).parent == vl.v.id {
			for _, r := range vl.v.rows {
				if r.node == id && r.i >= 0 && r.i < len(vl.items) {
					return r.i
				}
			}
			return -1
		}
	}
	return -1
}

func (vl *selectOptionList[T]) openFocus(start int) bool {
	target := -1
	for i, val := range vl.items {
		if vl.isChosen(val) {
			target = i
			break
		}
	}
	if target >= 0 && vl.isDisabled(target) {
		target = vl.step(-1, 1)
	}
	switch {
	case target >= 0:
	case start > 0:
		target = vl.step(-1, 1)
	case start < 0:
		target = vl.step(len(vl.items), -1)
	}
	if target < 0 {
		return false
	}
	vl.focusIndex(target, start != 0, style.Center)
	return true
}

func (vl *selectOptionList[T]) focusIndex(idx int, keyboard bool, align style.Alignment) {
	if idx < 0 || idx >= len(vl.items) {
		return
	}
	e := vl.v.e
	if r := vl.mountedRow(idx); r != nil {
		if e.n(r.node).flags&flagDisabled != 0 {
			return
		}
		vl.wantFocus = -1
		vl.focusSeq++
		e.setFocus(r.node, keyboard)
		if !vl.v.rowInView(r) {
			vl.v.show(idx, align)
		}
		return
	}
	vl.wantFocus = idx
	vl.wantFocusVis = keyboard
	vl.focusSeq++
	vl.v.show(idx, align)
}

func (vl *selectOptionList[T]) afterLayout() {
	if vl.wantFocus < 0 || vl.wantFocus >= len(vl.items) {
		return
	}
	idx := vl.wantFocus
	e := vl.v.e
	r := vl.v.rows[idx]
	if r == nil || r.pass != vl.v.pass || e.n(r.node).flags&flagRemoved != 0 {
		return
	}
	vl.wantFocus = -1
	if e.n(r.node).flags&flagDisabled != 0 {
		return
	}
	node, gen, vis := r.node, e.n(r.node).gen, vl.wantFocusVis
	vl.focusSeq++
	seq := vl.focusSeq
	e.beforeLayout = append(e.beforeLayout, func() {
		if seq != vl.focusSeq || vl.s.p.panel == 0 || !e.alive(node, gen) || e.n(node).flags&flagDisabled != 0 {
			return
		}
		if e.focused == vl.s.p.panel || e.within(e.focused, vl.s.p.panel) {
			e.setFocus(node, vis)
		}
	})
}

func (vl *selectOptionList[T]) key(k KeyEvent) bool {
	at := vl.focusedIndex()
	to := -1
	switch k.Key {
	case KeyDown:
		to = vl.step(at, 1)
		if to < 0 && at < 0 {
			to = vl.step(-1, 1)
		}
	case KeyUp:
		from := at
		if from < 0 {
			from = len(vl.items)
		}
		to = vl.step(from, -1)
	case KeyHome:
		to = vl.step(-1, 1)
	case KeyEnd:
		to = vl.step(len(vl.items), -1)
	case KeyPageDown:
		to = vl.stepPage(at, 1)
	case KeyPageUp:
		to = vl.stepPage(at, -1)
	case KeyEnter, KeySpace:
		if k.Mods == 0 && vl.wantFocus >= 0 && vl.wantFocus < len(vl.items) && !vl.isDisabled(vl.wantFocus) {
			vl.chooseItem(0, vl.items[vl.wantFocus])
			return true
		}
		return false
	case KeyRight, KeyLeft:
		return true
	default:
		r := keyRune(k.Key)
		if r == 0 || k.Mods != 0 {
			return false
		}
		to = vl.typeAhead(r, at)
		if to < 0 {
			return true
		}
	}
	if to >= 0 {
		vl.s.p.rest.hold(vl.v.e.pointer)
		vl.focusIndex(to, true, 0)
	}
	return true
}

func (vl *selectOptionList[T]) labelOf(i int) string {
	if vl.label != nil {
		return reactive.Untrack(func() string { return vl.label(vl.items[i]) })
	}
	if r := vl.mountedRow(i); r != nil {
		e := vl.v.e
		if lbl := e.x(r.node).label; lbl != "" {
			return lbl
		}
		return e.innerText(r.node)
	}
	return ""
}

func (vl *selectOptionList[T]) typeAhead(r rune, at int) int {
	p := vl.s.p
	now := vl.v.e.clock()
	if now.Sub(p.typedAt) > typePause {
		p.typed = ""
	}
	p.typedAt = now
	s := string(r)
	from := max(at, 0)
	if strings.Trim(p.typed, s) == "" {
		p.typed += s
		from++
	} else {
		p.typed += s
		s = p.typed
	}
	n := len(vl.items)
	for k := range n {
		i := (from + k) % n
		if vl.isDisabled(i) {
			continue
		}
		if strings.HasPrefix(strings.ToLower(vl.labelOf(i)), s) {
			return i
		}
	}
	return -1
}

func (vl *selectOptionList[T]) releaseHit(h nodeID) nodeID {
	e := vl.v.e
	for id := h; id != 0; id = e.n(id).parent {
		if e.n(id).parent == vl.v.id {
			if e.n(id).flags&flagDisabled != 0 {
				return 0
			}
			return id
		}
	}
	return 0
}

// comboVirtual connects a virtualized option list (ComboboxParts.Items)
// to its ComboboxParts.
type comboVirtual interface {
	count() int
	highlight(at int)
	syncHighlight()
	step(dir int)
	highlighted() (string, bool)
	activate() bool
}

// Items makes a virtualized list of options inside Popup or Inline: only
// the options in view, and a couple beyond each edge, are made, as List
// does, so a combobox or autocomplete of thousands of options opens and
// filters in the time of a dozen. options is a slice, or a function,
// signal or memo giving one. row styles, names and fills each item as it
// comes into view; item is already a RoleOption, Checked while
// highlighted, and choosing it on click or Enter sets the input's text
// and runs its OnClick.
//
// Leave Overflow Scroll off the panel when using Items: the option list
// scrolls itself and shrinks to the window's room or the panel's
// Height/MaxHeight.
func (cb *ComboboxParts) Items[V ListValue[string]](options V, row func(value string, item Element)) *OptionListElement[string] {
	c := here()
	e := c.e
	v, el := newVirtual(c, func(o indexedOption[string]) int { return o.i }, listStyle.get())
	v.role = RoleOption
	v.rowStyle = e.styles.styleID(rowBase.get())
	v.same = func(a, b indexedOption[string]) bool { return a.val == b.val }

	hiIdx := NewSignal(-1).OwnedWrite()
	vl := &comboOptionList{
		cb:     cb,
		v:      v,
		label:  func(s string) string { return s },
		hiIdx:  hiIdx,
		hiSel:  NewSelector[int](hiIdx),
		wantHi: -1,
	}
	v.at = func(i int) indexedOption[string] { return indexedOption[string]{i: i, val: vl.items[i]} }
	v.mount = func(r *vrow[indexedOption[string], int]) {
		vl.mountRow(r, row)
	}
	v.placed = func(r *vrow[indexedOption[string], int]) {
		x := e.x(r.node)
		ac := x.accOf()
		ac.posInSet, ac.setSize = r.i+1, v.n
		if vl.label != nil {
			vl.nameRow(r)
		}
		e.mark(r.node, dirtyAccess)
	}
	v.swept = vl.afterLayout

	cb.virt = vl
	OnCleanup(func() {
		if cb.virt == vl {
			cb.virt = nil
			cb.syncCount()
		}
	})

	bindItems(el.Valid, options, vl.setItems)
	return &OptionListElement[string]{Element: el, v: v, label: &vl.label, disabled: &vl.disabled}
}

type comboOptionList struct {
	cb       *ComboboxParts
	v        *virtual[indexedOption[string], int]
	items    []string
	label    func(string) string
	disabled func(string) bool
	hiIdx    *Signal[int]
	hiSel    *Selector[int]
	hiVal    string
	wantHi   int
	hiSeq    uint64
}

func (vl *comboOptionList) count() int { return len(vl.items) }

func (vl *comboOptionList) setItems(list []string) {
	vl.items = list
	vl.v.setItems(len(list))
	vl.cb.syncCount()
	vl.cb.changes.Set(vl.cb.changes.Peek() + 1)
}

func (vl *comboOptionList) isDisabled(i int) bool {
	if i < 0 || i >= len(vl.items) {
		return true
	}
	if vl.disabled != nil && vl.disabled(vl.items[i]) {
		return true
	}
	if r := vl.mountedRow(i); r != nil && vl.v.e.n(r.node).flags&flagDisabled != 0 {
		return true
	}
	return false
}

func (vl *comboOptionList) mountedRow(i int) *vrow[indexedOption[string], int] {
	r := vl.v.rows[i]
	if r == nil || r.pass != vl.v.pass || r.made != vl.v.gen || r.i != i {
		return nil
	}
	if vl.v.e.n(r.node).flags&flagRemoved != 0 {
		return nil
	}
	return r
}

func (vl *comboOptionList) mountRow(r *vrow[indexedOption[string], int], row func(string, Element)) {
	e := vl.v.e
	id := r.node
	val := r.item.val
	idx := r.i
	el := r.element()
	e.x(id).keepFocus = true
	if vl.disabled != nil && vl.disabled(val) {
		el.Disabled(true)
	}
	el.Checked(func() bool { return vl.hiSel.Is(idx) })
	el.OnHover(func(in bool) {
		if in && vl.cb.rest.moved(e.pointer) && e.n(id).flags&flagDisabled == 0 {
			vl.cb.start = 0
			vl.wantHi = -1
			vl.hiSeq++
			vl.hiVal = val
			vl.hiIdx.Set(idx)
			vl.cb.hi.Set(id)
		}
	})
	el.OnClick(func() {})
	e.x(id).moreOf().choose = func() { vl.cb.chooseValue(val) }
	OnCleanup(func() {
		if vl.cb.hi.Peek() == id {
			vl.cb.hi.Set(0)
		}
	})
	row(val, el)
}

func (vl *comboOptionList) nameRow(r *vrow[indexedOption[string], int]) {
	el := r.element()
	if r.named {
		vl.setRowName(el, vl.label(r.item.val))
		return
	}
	r.named = true
	r.owner.Run(func() {
		follow(func() {
			s := vl.label(r.item.val)
			untracked(func() { vl.setRowName(el, s) })
		})
	})
}

func (vl *comboOptionList) setRowName(el Element, s string) {
	id := el.node()
	if id == 0 {
		return
	}
	e := vl.v.e
	if x := e.x(id); x.labelBy == 0 && x.label != s {
		x.label = s
		e.mark(id, dirtyAccess)
	}
}

func (vl *comboOptionList) stepFrom(i, dir int) int {
	for i += dir; i >= 0 && i < len(vl.items); i += dir {
		if !vl.isDisabled(i) {
			return i
		}
	}
	return -1
}

func (vl *comboOptionList) highlight(at int) {
	target := -1
	align := style.Alignment(0)
	switch {
	case len(vl.items) == 0:
	case at >= 0 && vl.cb.current != nil && !vl.cb.typed.Peek():
		cur := vl.cb.current()
		for i, v := range vl.items {
			if v == cur && !vl.isDisabled(i) {
				target = i
			}
		}
		if target >= 0 {
			align = style.Center
		} else if at > 0 {
			target = vl.stepFrom(-1, 1)
			align = style.Start
		}
	case at > 0:
		target = vl.stepFrom(-1, 1)
		align = style.Start
	case at < 0:
		target = vl.stepFrom(len(vl.items), -1)
		align = style.End
	}
	vl.setHighlight(target, align)
}

func (vl *comboOptionList) syncHighlight() {
	hi := vl.hiIdx.Peek()
	if hi < 0 {
		return
	}
	if hi >= len(vl.items) || vl.items[hi] != vl.hiVal {
		// Others came or went before it: the highlight goes along with it,
		// in view, as only the rows there are made.
		if hi = slices.Index(vl.items, vl.hiVal); !vl.isDisabled(hi) {
			vl.setHighlight(hi, 0)
			return
		}
	}
	if vl.isDisabled(hi) {
		vl.setHighlight(-1, 0)
		return
	}
	if r := vl.mountedRow(hi); r != nil {
		vl.cb.hi.Set(r.node)
	} else {
		vl.wantHi = hi
		vl.cb.hi.Set(0)
	}
}

func (vl *comboOptionList) step(dir int) {
	if len(vl.items) == 0 {
		return
	}
	at := vl.hiIdx.Peek()
	var to int
	switch {
	case at < 0 && dir > 0:
		to = vl.stepFrom(-1, 1)
	case at < 0:
		to = vl.stepFrom(len(vl.items), -1)
	default:
		to = vl.stepFrom(at, dir)
		if to < 0 {
			to = at
		}
	}
	if to >= 0 {
		vl.setHighlight(to, 0)
	}
}

func (vl *comboOptionList) setHighlight(idx int, align style.Alignment) {
	vl.wantHi = -1
	vl.hiSeq++
	if idx < 0 || idx >= len(vl.items) {
		vl.hiVal = ""
		vl.hiIdx.Set(-1)
		vl.cb.hi.Set(0)
		return
	}
	vl.hiVal = vl.items[idx]
	vl.hiIdx.Set(idx)
	if r := vl.mountedRow(idx); r != nil {
		vl.cb.hi.Set(r.node)
		if !vl.v.rowInView(r) {
			vl.v.show(idx, align)
		}
		return
	}
	vl.wantHi = idx
	vl.cb.hi.Set(0)
	vl.v.show(idx, align)
}

func (vl *comboOptionList) afterLayout() {
	idx := vl.wantHi
	if idx < 0 {
		if hi := vl.hiIdx.Peek(); hi >= 0 && vl.cb.hi.Peek() == 0 {
			idx = hi
		}
	}
	if idx < 0 || idx >= len(vl.items) {
		return
	}
	e := vl.v.e
	r := vl.v.rows[idx]
	if r == nil || r.pass != vl.v.pass || e.n(r.node).flags&flagRemoved != 0 {
		return
	}
	vl.wantHi = -1
	if e.n(r.node).flags&flagDisabled != 0 {
		return
	}
	node, gen := r.node, e.n(r.node).gen
	vl.hiSeq++
	seq := vl.hiSeq
	e.beforeLayout = append(e.beforeLayout, func() {
		if seq != vl.hiSeq || vl.cb.panel == 0 || !e.alive(node, gen) {
			return
		}
		vl.cb.hi.Set(node)
	})
}

func (vl *comboOptionList) highlighted() (string, bool) {
	idx := vl.hiIdx.Get()
	if idx < 0 || idx >= len(vl.items) {
		return "", false
	}
	return vl.items[idx], true
}

func (vl *comboOptionList) activate() bool {
	idx := vl.hiIdx.Peek()
	if idx < 0 || idx >= len(vl.items) {
		return false
	}
	if r := vl.mountedRow(idx); r != nil {
		if vl.v.e.n(r.node).flags&flagDisabled != 0 {
			return false
		}
		vl.v.e.activate(r.node)
		return true
	}
	if vl.isDisabled(idx) {
		return false
	}
	vl.cb.chooseValue(vl.items[idx])
	return true
}

// rowInView reports whether row r is completely within v's visible viewport.
func (v *virtual[T, K]) rowInView(r *vrow[T, K]) bool {
	if !v.laid {
		return false
	}
	n := v.e.n(r.node)
	_, t, _, _ := v.e.style(v.id).edges()
	return n.y >= t-0.5 && n.y+n.h <= t+v.h+0.5
}
