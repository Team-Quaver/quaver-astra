package ui

import (
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// ThemeValue is what Themed takes: a *Theme, a function returning one, or
// a signal, memo or Async of one.
type ThemeValue interface {
	*Theme | func() *Theme | *Signal[*Theme] | *Memo[*Theme] | *Async[*Theme]
}

// Themed returns a column whose elements show in the theme t rather than
// the window's: their colors of the Palette resolve in t, their text
// takes t's Font, FontSize and Text color, the widgets' metrics follow
// its Spacing, Context.Theme returns t while they are made and
// Painter.Theme while they paint, and the popovers, menus, tooltips,
// dialogs and popups they open take t too. The column
// paints t's Background, unless styled otherwise (a Transparent
// Background keeps what is behind it). The window, and what is made
// outside the column, keep the window's theme. Light beside dark, as a
// theme picker previews them:
//
//	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
//		for _, t := range []*ui.Theme{ui.LightTheme(), ui.DarkTheme()} {
//			ui.Themed(t).Style(s.Grow(1), s.Padding(16), s.Gap(8)).Children(func() {
//				ui.Text("Preview")
//				ui.Button("OK")
//			})
//		}
//	})
//
// It takes a *Theme, or a function, signal or memo giving one, which it
// then follows: a change paints its elements anew in the theme, and lays
// them out again when the theme's font changes. A nil theme takes the
// theme around it.
func Themed[V ThemeValue](t V) Element {
	el := here().add(kindBox).baseStyle(style.Background(style.Palette.Background))
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	set := func(t *Theme) {
		if el.node() == 0 {
			return
		}
		x := e.x(id)
		if x.more.theme == t {
			return
		}
		old := e.themeOf(id)
		x.moreOf().theme = t
		e.themed = true
		now := e.themeOf(id)
		if old == now {
			return
		}
		bits := dirtyPaint
		if old.Font != now.Font || old.FontSize != now.FontSize {
			bits |= dirtyText | dirtyLayout
		}
		if old.Space(1) != now.Space(1) || old.Radius != now.Radius {
			// The widgets' metrics follow its Spacing, and their corners
			// its Radius (composeStyle): its own, what it holds (nothing
			// yet as it is made) and the layers opened from inside it.
			e.restyleTree(id)
			e.themedLayers(id, e.restyleTree)
			bits |= dirtyLayout
		}
		// What it holds, and the layers opened from inside it: not the
		// rest of the window, whose theme is not id's (#3301).
		e.markTree(id, bits)
		e.themedLayers(id, func(root nodeID) { e.markTree(root, bits) })
		if bits&dirtyLayout != 0 && e.n(id).first != 0 {
			e.changed(e.themeSig) // what it holds and reads the theme's sizes
		}
	}
	switch x := any(t).(type) {
	case *Theme:
		set(x)
	case func() *Theme:
		reactive.Bind(x, set)
	case *Signal[*Theme]:
		reactive.Bind(x.Get, set)
	case *Memo[*Theme]:
		reactive.Bind(x.Get, set)
	default:
		bindAsync(x, set)
	}
	return el
}

// fontSize returns the FontSize of the theme el shows in, a Themed's or
// the window's, also when a binding, memo or effect reading it runs again
// as the theme changes, where Context.Theme is the window's.
func (el Element) fontSize() float32 {
	e := el.c.e
	readChanges(&e.themeSig)
	return e.themeOf(el.id).FontSize
}

// fontStyle sets a widget's own style (baseStyle), whose sizes look makes
// from the FontSize of the theme el shows in, again as that changes.
func (el Element) fontStyle(look func(size float32) style.Attr) Element {
	reactive.Bind(el.fontSize, func(size float32) { el.baseStyle(look(size)) })
	return el
}

// themedLayers runs fn for the root of every layer whose theme follows
// id's: opened from an element inside id, or from one inside such a
// layer, as a submenu is from its menu (themeOf).
func (e *engine) themedLayers(id nodeID, fn func(root nodeID)) {
	for _, l := range e.layers {
		if e.openedInside(l.root, id) {
			fn(l.root)
		}
	}
}

// openedInside reports whether the layer whose root is root was opened
// from an element inside id, directly or through the layers it was
// opened from, as scopedTheme follows them.
func (e *engine) openedInside(root, id nodeID) bool {
	for range 64 { // against layers opened from one another in a cycle
		from := e.openedFrom(root)
		if from == 0 {
			return false
		}
		if e.within(from, id) {
			return true
		}
		root = e.topOf(from)
	}
	return false
}

// restyleTree composes the style of id and every element inside it
// again, as restyleAll does the window's.
func (e *engine) restyleTree(id nodeID) {
	if n := e.n(id); n.flags&flagRemoved == 0 && n.base != 0 {
		e.setStyle(id, e.composeStyle(id))
	}
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		e.restyleTree(c)
	}
}

// themeOf returns the theme id shows in: that of the innermost Themed
// around it, or around the element its layer was opened from, else the
// window's; in a window not drawn active, its copy with the accent faded
// to its InactiveAccent, as the window's own theme is.
func (e *engine) themeOf(id nodeID) *Theme {
	if e.themed {
		if t := e.scopedTheme(id); t != nil {
			return e.drawnScoped(t)
		}
	}
	return e.theme
}

// scopedTheme returns the theme of the innermost Themed around id, or
// around the element its layer was opened from, nil for none.
func (e *engine) scopedTheme(id nodeID) *Theme {
	for range 64 { // against layers opened from one another in a cycle
		top := id
		for ; id != 0; id = e.n(id).parent {
			if x := e.ext[id]; x != nil && x.more.theme != nil {
				return x.more.theme
			}
			top = id
		}
		if id = e.openedFrom(top); id == 0 {
			break
		}
	}
	return nil
}

// openedFrom returns the element the layer whose root is root was opened
// from, or is placed by, 0 for none.
func (e *engine) openedFrom(root nodeID) nodeID {
	for _, l := range e.layers {
		if l.root != root {
			continue
		}
		if e.alive(l.anchor, l.anchorGen) {
			return l.anchor
		}
		if e.alive(l.from, l.fromGen) {
			return l.from
		}
		return 0
	}
	return 0
}

// withTheme runs fn with the window's theme being id's, as painting a
// Themed's elements does.
func (e *engine) withTheme(id nodeID, fn func()) {
	if !e.themed {
		fn()
		return
	}
	saved := e.theme
	e.theme = e.themeOf(id)
	defer func() { e.theme = saved }()
	fn()
}
