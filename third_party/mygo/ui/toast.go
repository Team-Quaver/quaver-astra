package ui

import (
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
)

// Toast is a message shown near the bottom of the window for a while, as
// the outcome of what the user just did (Context.AddToast).
type Toast struct {
	// ID names the toast: adding one with the ID of a toast showing
	// changes that toast, where it is, which shows anew. One is made up
	// when empty.
	ID string
	// Title and Description are what it says.
	Title, Description string
	// Type is what kind of toast it is, as "error", which shows in the
	// theme's Danger color.
	Type string
	// Timeout is how long it shows: 4 seconds when zero, until closed
	// when negative.
	Timeout time.Duration
	// Action labels a button running OnAction, which closes the toast.
	Action   string
	OnAction func()
	// OnClose runs as it closes: its time over, or its action or
	// CloseToast closed it.
	OnClose func()
}

// toastTimeout is how long a toast shows unless it says otherwise, and
// toastsShown how many show at once, the newest.
const (
	toastTimeout = 4 * time.Second
	toastsShown  = 3
)

// Toast shows message near the bottom of the window for a few seconds. A
// message already showing shows anew; others stack above it, the newest
// three showing while older ones wait hidden, their time running. Their
// time stops while the pointer rests on them or the focus is in them.
//
//	ui.Button("Save").OnClick(func() {
//		app.save()
//		c.Toast("Saved")
//	})
func (c *Context) Toast(message string) {
	c.AddToast(Toast{ID: message, Title: message})
}

// ToastAction shows message with a button labeled label, which runs
// action and closes the toast, for longer than Toast: as Undo after
// deleting.
func (c *Context) ToastAction(message, label string, action func()) {
	c.AddToast(Toast{ID: message, Title: message, Action: label, OnAction: action, Timeout: 2 * toastTimeout})
}

// AddToast shows t, and returns its ID.
func (c *Context) AddToast(t Toast) string {
	ts := c.toaster()
	if t.ID == "" {
		ts.made++
		t.ID = "toast-" + strconv.Itoa(ts.made)
	}
	ts.add(t)
	return t.ID
}

// CloseToast closes the toast of ID id, or every toast for "".
func (c *Context) CloseToast(id string) {
	ts, _ := c.e.toasts.(*toaster)
	if ts == nil {
		return
	}
	for _, en := range slices.Clone(ts.list.Peek()) {
		if id == "" || en.ID == id {
			ts.close(en)
		}
	}
}

// toaster keeps the window's toasts, shown in a layer over the window.
type toaster struct {
	c    *Context
	list *Signal[[]*toastEntry]
	l    layer
	made int
	// hover says the pointer is in the toasts, which stops their time,
	// as the focus in one of them does (toastEntry.focused).
	hover bool
	// viewport and toast make the toasts' look (ToastViewportBase), nil
	// for the theme's.
	viewport func(v Element)
	toast    func(t ToastParts)
}

// toastEntry is a toast showing, or waiting to show, and its time.
type toastEntry struct {
	Toast
	left   time.Duration
	since  time.Time
	cancel func()
	// focused says the focus is on one of its buttons.
	focused bool
}

func (c *Context) toaster() *toaster {
	e := c.e
	if ts, ok := e.toasts.(*toaster); ok {
		return ts
	}
	ts := &toaster{c: c, list: NewSignalFunc[[]*toastEntry](nil, nil)}
	ts.l = layer{flags: layerFill | layerTop}
	e.toasts = ts
	ts.push()
	return ts
}

// push shows the toasts' layer.
func (ts *toaster) push() {
	ts.c.pushLayer(&ts.l, func(root Element) {
		if ts.viewport != nil {
			root.Children(func() {
				v := Column().OnHover(func(in bool) {
					ts.hover = in
					ts.timers()
				})
				each := ts.custom
				if ts.toast == nil {
					// The theme's toasts, placed by the app (ToastViewport).
					each = ts.row
					v.baseStyle(toastColumn())
				}
				ts.viewport(v)
				v.Children(func() { For(ts.shown, func(t *toastEntry) *toastEntry { return t }, each) })
			})
			return
		}
		root.baseStyle(style.Justify(style.End), style.Align(style.Center), style.Padding(16))
		Column().Style(toastColumn()).OnHover(func(in bool) {
			ts.hover = in
			ts.timers()
		}).Children(func() {
			For(ts.shown, func(t *toastEntry) *toastEntry { return t }, ts.row)
		})
	})
}

// toastColumn is the look of the column of the theme's toasts.
func toastColumn() style.Attr { return style.Of(style.Gap(8), style.Align(style.Center)) }

// shown returns the toasts that show: the newest.
func (ts *toaster) shown() []*toastEntry {
	l := ts.list.Get()
	return l[max(len(l)-toastsShown, 0):]
}

// ToastViewportBase shows the window's toasts (Context.Toast, AddToast)
// without a look, in place of the theme's: viewport gets the column
// holding them in a layer over the window, to style and place, and toast
// makes each toast that shows, the newest three, oldest first, filling
// its parts. Call it in the view, before the toasts show; their time
// stops while the pointer is over the viewport or the focus is on an
// ActionButton or a CloseButton.
//
//	ui.ToastViewportBase(func(v ui.Element) {
//		v.Style(s.Position(s.Absolute), s.Top(12), s.Right(12), s.Gap(8))
//	}, func(t ui.ToastParts) {
//		t.Root.Style(s.Padding(10), s.Radius(10), s.Background(s.Palette.Surface))
//		ui.Text(t.Title)
//		if t.Action != "" {
//			t.ActionButton().Children(func() { ui.Text(t.Action) })
//		}
//	})
func ToastViewportBase(viewport func(v Element), toast func(t ToastParts)) {
	if toast == nil {
		panic("ui: ToastViewportBase without a toast: ToastViewport places the theme's")
	}
	toastViewport(viewport, toast)
}

// ToastViewport places the window's toasts (Context.Toast, AddToast), in
// the theme's look: viewport gets the column holding them, in a layer over
// the window, to place as the app wants rather than near the bottom, as in
// the middle of the window or at its top. Call it in the view, before the
// toasts show.
//
//	ui.ToastViewport(func(v ui.Element) { v.Style(s.Margin(s.AutoMargin)) }) // in the middle
//	ui.ToastViewport(func(v ui.Element) {
//		v.Style(s.AlignSelf(s.Center), s.Margin(16, 0, 0, 0)) // at the top
//	})
func ToastViewport(viewport func(v Element)) { toastViewport(viewport, nil) }

func toastViewport(viewport func(v Element), toast func(t ToastParts)) {
	c := cur()
	e := c.e
	if ts, ok := e.toasts.(*toaster); ok {
		ts.viewport, ts.toast = viewport, toast
		e.popLayer(&ts.l)
		ts.push()
		return
	}
	ts := &toaster{c: c, list: NewSignalFunc[[]*toastEntry](nil, nil), viewport: viewport, toast: toast}
	ts.l = layer{flags: layerFill | layerTop}
	e.toasts = ts
	ts.push()
}

// ToastParts are a toast as ToastViewportBase's toast makes it: what it
// says, and its parts.
type ToastParts struct {
	Toast
	// Root is the toast's element, which toast fills: assistive
	// technology sees it as a status, named by its Title. Escape, while
	// the focus is in it, closes it.
	Root Element
	ts   *toaster
	en   *toastEntry
}

// ActionButton makes a ButtonBase running the toast's OnAction and closing
// it, named by its Action.
func (t ToastParts) ActionButton() Element {
	b := t.button().Label(t.Action)
	b.OnClick(func() {
		t.ts.close(t.en)
		if t.OnAction != nil {
			t.OnAction()
		}
	})
	return b
}

// CloseButton makes a ButtonBase closing the toast, which Label names.
func (t ToastParts) CloseButton() Element {
	return t.button().OnClick(t.Dismiss)
}

// Dismiss closes the toast.
func (t ToastParts) Dismiss() { t.ts.close(t.en) }

// button makes a button of the toast, whose focus stops its time.
func (t ToastParts) button() Element {
	ts := t.ts
	en := t.en
	return ButtonBase().OnFocus(func(in bool) {
		en.focused = in
		ts.timers()
	})
}

// custom makes a toast of ToastViewportBase.
func (ts *toaster) custom(t *toastEntry) {
	root := Column().Role(RoleStatus).Label(t.Title)
	root.OnKey(func(k KeyEvent) bool {
		if k.Key == KeyEscape && k.Mods == 0 {
			ts.close(t)
			return true
		}
		return false
	})
	root.Children(func() { ts.toast(ToastParts{Toast: t.Toast, Root: root, ts: ts, en: t}) })
}

// row makes a toast.
func (ts *toaster) row(t *toastEntry) {
	var errorLook style.Attr
	if t.Type == "error" {
		errorLook = style.Of(style.Background(style.Palette.Danger), style.TextColor(style.Palette.AccentText))
	}
	Row().Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(12), style.Padding(8, 14), style.Radius(8), style.MaxWidth(480),
		style.Background(style.Palette.Inverse), style.TextColor(style.Palette.InverseText),
		style.Shadow(style.BoxShadow{Y: 4, Blur: 16, Color: style.RGBA(0, 0, 0, 0.2)}), errorLook).Role(RoleStatus).Label(t.Title).Children(func() {
		Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
			Text(t.Title).Style(style.FontWeight(style.Medium))
			if t.Description != "" {
				Text(t.Description).Style(style.Opacity(0.75))
			}
		})
		if t.Action != "" {
			b := Button(t.Action).Style(
				style.Background(style.RGBA(255, 255, 255, 0.15)), style.BorderColor(style.RGBA(255, 255, 255, 0.3)), style.TextColor(style.Palette.InverseText),
				style.Hover(style.Background(style.RGBA(255, 255, 255, 0.25))), style.Pressed(style.Background(style.RGBA(255, 255, 255, 0.3))),
			)
			b.OnClick(func() {
				ts.close(t)
				if t.OnAction != nil {
					t.OnAction()
				}
			})
			b.OnFocus(func(in bool) {
				t.focused = in
				ts.timers()
			})
			b.OnKey(func(k KeyEvent) bool {
				if k.Key == KeyEscape && k.Mods == 0 {
					ts.close(t)
					return true
				}
				return false
			})
		}
	})
}

// add shows t, in place of the toast with its ID.
func (ts *toaster) add(t Toast) {
	list := slices.Clone(ts.list.Peek())
	en := &toastEntry{Toast: t, left: t.Timeout}
	if en.left == 0 {
		en.left = toastTimeout
	}
	if i := slices.IndexFunc(list, func(o *toastEntry) bool { return o.ID == t.ID }); i >= 0 {
		// Changed where it is, its time anew.
		if list[i].cancel != nil {
			list[i].cancel()
		}
		list[i] = en
	} else {
		list = append(list, en)
	}
	ts.list.Set(list)
	ts.timers()
	// Screen readers read it out, as ARIA's status role, after what they
	// are reading.
	say := t.Title
	if t.Description != "" {
		say += ". " + t.Description
	}
	ts.c.Announce(say)
}

// close closes a toast.
func (ts *toaster) close(en *toastEntry) {
	list := ts.list.Peek()
	i := slices.Index(list, en)
	if i < 0 {
		return
	}
	if en.cancel != nil {
		en.cancel()
		en.cancel = nil
	}
	ts.list.Set(slices.Delete(slices.Clone(list), i, i+1))
	if en.OnClose != nil {
		en.OnClose()
	}
	ts.timers()
}

// timers runs the toasts' time, or stops it while the pointer or the
// focus is in them.
func (ts *toaster) timers() {
	e := ts.c.e
	now := e.clock()
	list := ts.list.Peek()
	// The focus in the toast it closed, as it went, no longer counts:
	// in another, it does.
	paused := ts.hover || slices.ContainsFunc(list, func(en *toastEntry) bool { return en.focused })
	for _, en := range list {
		if en.left < 0 {
			continue
		}
		switch {
		case paused && en.cancel != nil:
			en.cancel()
			en.cancel = nil
			// What was due as it paused is left due, not without end.
			en.left = max(en.left-now.Sub(en.since), 0)
		case !paused && en.cancel == nil:
			en.since = now
			en.cancel = e.schedule(en.left, func() {
				en.cancel = nil
				ts.close(en)
			})
		}
	}
}
