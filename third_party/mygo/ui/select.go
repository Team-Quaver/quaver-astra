package ui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// readList returns the items of a ListValue as they are now.
func readList[T any, V ListValue[T]](v V) []T {
	switch x := any(v).(type) {
	case []T:
		return x
	case func() []T:
		return reactive.Untrack(x)
	case *Signal[[]T]:
		return x.Peek()
	case *Memo[[]T]:
		return reactive.Untrack(x.Get)
	default:
		if get, ok := asyncRead(x).(func() []T); ok {
			return reactive.Untrack(get)
		}
	}
	return nil
}

// selectStyle is the look of a select's button.
func selectStyle() style.Attr {
	return style.Of(buttonStyle.get(), style.Justify(style.SpaceBetween), style.MinWidth(140))
}

// Select returns a drop-down choosing one of options into selected: a
// click on it, or Enter, Space, Up or Down while it has the focus, opens
// the options below it, where the arrows, Home, End and the first letters
// of an option move among them and Enter, Space or a click chooses one;
// Escape closes them, and a press outside closes them and goes no
// further, as the system's pop-up menus do. options is a slice, or a
// function, signal or memo giving one, read as the options open.
//
//	ui.Select(plan, []string{"Free", "Pro", "Team"}).Label("Plan")
//
// The options show above the select where there is no room below it,
// scroll when there are more than the window has room for, and give the
// focus back to the select as they close.
func Select[V ListValue[string]](selected *Signal[string], options V) Element {
	return selectWith(cur(), SelectBase(selected), options, nil)
}

// SelectNamed is Select whose options show names of their own rather than
// their values: name(value), which may say a message in the app's
// language, as a setting's values, fixed, show localized names. The
// select shows the name of the value chosen; a name said by a catalog's
// function is said again in place as the language changes, without the
// view being made anew. selected holds a value, as with Select.
//
//	unit := ui.NewSignal("km")
//	ui.SelectNamed(unit, []string{"km", "mi"}, func(v string) string {
//		if v == "mi" {
//			return locales.Miles()
//		}
//		return locales.Kilometers()
//	}).Label(locales.Unit())
func SelectNamed[V ListValue[string]](selected *Signal[string], options V, name func(value string) string) Element {
	return selectWith(cur(), SelectBase(selected), options, name)
}

// SelectOpen is Select whose options show while open is true, a signal the
// caller owns, as SelectBaseOpen's: the app may keep it across the view being
// made anew, so a rebuild while the options are open does not close them and
// leave the press that was choosing an option with no node to land on.
func SelectOpen[V ListValue[string]](selected *Signal[string], open *Signal[bool], options V) Element {
	return selectWith(cur(), SelectBaseOpen(selected, open), options, nil)
}

// SelectOpenNamed is SelectNamed whose options show while open is true, a
// signal the caller owns, as SelectOpen's.
func SelectOpenNamed[V ListValue[string]](selected *Signal[string], open *Signal[bool], options V, name func(value string) string) Element {
	return selectWith(cur(), SelectBaseOpen(selected, open), options, name)
}

// selectWith makes a select of the options options gives, read as the
// options open, each shown as name says, or as it is where name is nil.
func selectWith[V ListValue[string]](c *Context, sel *SelectParts[string], options V, name func(string) string) Element {
	e := c.e
	el := sel.Trigger.baseStyle(selectStyle())
	id := el.id
	shown := func(v string) string {
		if name == nil {
			return v
		}
		return name(v)
	}
	Effect(func() {
		v := shown(sel.selected.Get())
		if e.n(id).flags&flagRemoved == 0 {
			if x := e.x(id); v != "" || x.acc != &emptyAcc {
				x.accOf().value = v
			}
			e.mark(id, dirtyAccess)
		}
	})
	el.Children(func() {
		if name == nil {
			Text(sel.selected).Style(style.SingleLine(true))
		} else {
			Text(func() string { return name(sel.selected.Get()) }).Style(style.SingleLine(true))
		}
		dropArrow(c)
	})
	sel.Popup(func(panel Element) {
		opts := readList[string](options)
		fill := func(o string, item Element) {
			if name == nil {
				item.Label(o)
			} else {
				item.Label(func() string { return name(o) })
			}
			item.baseStyle(optionStyle()).Children(func() {
				Text(func() string {
					if sel.selected.Get() == o {
						return "✓"
					}
					return ""
				}).Style(style.Width(12), style.NoShrink(true))
				if name == nil {
					Text(o)
				} else {
					Text(func() string { return name(o) })
				}
			})
		}
		if len(opts) > virtualOptionThreshold {
			panel.baseStyle(menuPanelStyle(), style.MinWidth(e.n(id).w))
			list := sel.Items(opts, fill)
			if name != nil {
				list.ItemLabel(name)
			}
			return
		}
		panel.baseStyle(menuStyle(), style.MinWidth(e.n(id).w))
		for _, o := range opts {
			fill(o, sel.Item(o))
		}
	})
	return el
}

// MultiSelectElement is a MultiSelect: its button, which Style styles and
// Disabled disables, with Placeholder.
type MultiSelectElement struct {
	Element
	placeholder *Signal[string]
}

// Label names the select, which assistive technology reads.
func (m *MultiSelectElement) Label(s string) *MultiSelectElement {
	m.Element.Label(s)
	return m
}

// Placeholder shows s in the select while nothing is chosen, as "Any
// status" for a filter.
func (m *MultiSelectElement) Placeholder(s string) *MultiSelectElement {
	m.placeholder.Set(s)
	return m
}

// MultiSelect returns a drop-down choosing several of options into
// selected, as the tags, statuses or people a list is filtered by: it
// opens as Select does, and Enter, Space or a click on an option adds it
// to selected, or takes it out, a check mark beside each chosen, while
// the options stay open; Escape, Tab or a press outside close them.
// selected holds the choices in the order of options, and the select
// shows them joined as the language lists them, cut short with "…" where
// they do not fit, or the Placeholder while there are none.
//
//	labels := ui.NewSignalFunc([]string{"Bug"}, slices.Equal[[]string])
//	ui.MultiSelect(labels, []string{"Bug", "Docs", "Feature"}).Label("Labels").Placeholder("Any label")
//
// The options open on the first chosen. Assistive technology sees a
// pop-up button whose value is what it shows, and a list box choosing
// several, its options selected while chosen.
func MultiSelect[V ListValue[string]](selected *Signal[[]string], options V) *MultiSelectElement {
	c := cur()
	e := c.e
	sel := SelectBaseMultiple(selected)
	el := sel.Trigger.baseStyle(selectStyle(), style.MaxWidth(280))
	id := el.id
	// The placeholder is the select's own, set as it is made.
	m := &MultiSelectElement{Element: el, placeholder: NewSignal("").OwnedWrite()}
	e.x(id).accOf().setPlaceholder = m.placeholder.Set
	shown := func() string {
		if v := selected.Get(); len(v) > 0 {
			return strings.Join(v, l10n.In(c.Locale()).ListSeparator())
		}
		return m.placeholder.Get()
	}
	Effect(func() {
		v := shown()
		if e.n(id).flags&flagRemoved == 0 {
			if x := e.x(id); v != "" || x.acc != &emptyAcc {
				x.accOf().value = v
			}
			e.mark(id, dirtyAccess)
		}
	})
	el.Children(func() {
		Text(shown).Style(style.SingleLine(true), style.Dynamic(func() style.Attr {
			if len(selected.Get()) == 0 {
				return style.TextColor(style.Palette.TextMuted)
			}
			return style.Of()
		}))
		dropArrow(c)
	})
	sel.Popup(func(panel Element) {
		opts := readList[string](options)
		fill := func(o string, item Element) {
			item.Label(o).baseStyle(optionStyle()).Children(func() {
				Text(func() string {
					if slices.Contains(selected.Get(), o) {
						return "✓"
					}
					return ""
				}).Style(style.Width(12), style.NoShrink(true))
				Text(o)
			})
		}
		if len(opts) > virtualOptionThreshold {
			panel.baseStyle(menuPanelStyle(), style.MinWidth(e.n(id).w))
			sel.Items(opts, fill)
			return
		}
		panel.baseStyle(menuStyle(), style.MinWidth(e.n(id).w))
		for _, o := range opts {
			fill(o, sel.Item(o))
		}
	})
	return m
}

// optionStyle is the look of a select's option: a drawn menu's item,
// highlighted while it has the focus.
func optionStyle() style.Attr {
	hi := menuHiStyle()
	return style.Of(menuRowStyle(), style.Focused(hi))
}

// Combobox returns a field choosing selected among options, as typing
// filters them: the field shows the choice, and what is typed in it shows
// the options matching it below it, those starting with it first; a
// click on the field or Down shows them all, the choice highlighted, and
// the click selects the text for typing to replace it. Up and Down move
// among them, Enter or a click chooses one, Escape closes them, and the
// field shows the choice again as it loses the focus. The field keeps the
// focus while the user types and chooses. options is a slice, or a
// function, signal or memo giving one, which the options follow.
//
//	ui.Combobox(font, fonts).Label("Font")
//
// Assistive technology sees a combo box whose options complete what is
// typed, and reads the option highlighted as the focus is on it.
func Combobox[V ListValue[string]](selected *Signal[string], options V) *TextInputElement {
	c := cur()
	text := NewSignal(selected.Peek())
	input := TextInput(text)
	cb := newCombobox(c, text, input)
	cb.anchorTo(input.Element)
	cb.first, cb.selectAll = true, true
	cb.current = selected.Peek
	input.AutoComplete(AutoCompleteList)
	// What is typed filters the options; the choice is the change.
	input.ed.ownText = true
	cb.chose = func(v string) {
		setByUser(c.e, input.id, selected, v)
		cb.setText(v)
	}
	cb.left = func() { cb.setText(selected.Peek()) }
	cb.themedOptions(func() []string {
		all := readListNow[string](options)
		if f := cb.Filter(); f != "" {
			return matching(all, f)
		}
		return all
	})
	// The choice changed elsewhere shows in the field, unless the user is
	// typing in it to filter, whose text stays until the field loses the
	// focus.
	Watch(selected.Get, func(s, _ string) {
		if cb.typed.Peek() && c.e.focused == input.id {
			return
		}
		cb.setText(s)
	})
	return input
}
