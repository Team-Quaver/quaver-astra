package mobile

import (
	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

// The navigation of phones (platform.NavigationBackend): the host's tab
// bar, each tab a window, and stacks of windows pushed over others, under
// the host's navigation bar.

type tabBar struct {
	b  *Backend
	id int
	n  int // how many tabs it has
	h  platform.TabsHandler
}

func (b *Backend) NewTabs(tabs []platform.Tab, h platform.TabsHandler) (platform.TabBar, error) {
	b.nextID++
	t := &tabBar{b: b, id: b.nextID, n: len(tabs), h: h}
	b.call(&wire.CreateTabs{ID: t.id}, nil)
	old := b.front()
	for i, tab := range tabs {
		w := tab.Window.(*window)
		w.visible = true
		w.tabs, w.tabIndex = t, i
		b.unshow(w)
		b.shown = append(b.shown, w)
		b.call(&wire.AddTab{ID: t.id, Window: w.id, Title: tab.Title, Symbol: tab.Symbol, Icon: tab.Icon}, nil)
		w.place()
	}
	// The first tab is in front.
	first := tabs[0].Window.(*window)
	b.unshow(first)
	b.shown = append(b.shown, first)
	b.tabs[t.id] = t
	b.call(&wire.ShowTabs{ID: t.id}, nil)
	b.refocus(old)
	return t, nil
}

func (t *tabBar) Select(i int) {
	t.fronted(i)
	t.b.call(&wire.SelectTab{ID: t.id, Index: i}, nil)
}

// fronted makes the windows of tab i those in front, in the order they were.
func (t *tabBar) fronted(i int) {
	b := t.b
	old := b.front()
	var mine, rest []*window
	for _, w := range b.shown {
		if w.tabs == t && w.tabIndex == i {
			mine = append(mine, w)
		} else {
			rest = append(rest, w)
		}
	}
	b.shown = append(rest, mine...)
	b.refocus(old)
}

func (t *tabBar) SetBadge(i int, badge string) {
	t.b.call(&wire.SetTabBadge{ID: t.id, Index: i, Badge: badge}, nil)
}

func (t *tabBar) SetTitle(i int, title string) {
	if i < 0 || i >= t.n {
		return
	}
	t.b.call(&wire.SetTabTitle{ID: t.id, Index: i, Title: title}, nil)
}

func (t *tabBar) Close() {
	delete(t.b.tabs, t.id)
	t.b.call(&wire.CloseTabs{ID: t.id}, nil)
}

func (b *Backend) PushWindow(parent, child platform.Window, animated bool) {
	p, c := parent.(*window), child.(*window)
	c.tabs, c.tabIndex = p.tabs, p.tabIndex
	old := b.front()
	c.visible = true
	b.unshow(c)
	b.shown = append(b.shown, c)
	b.call(&wire.PushWindow{Parent: p.id, Child: c.id, Title: c.title, Animated: animated, HideTabs: c.opts.HideTabsWhenPushed}, nil)
	c.place()
	b.refocus(old)
}

func (b *Backend) PopWindow(w platform.Window, animated bool) {
	b.call(&wire.PopWindow{ID: w.(*window).id, Animated: animated}, nil)
}

func (b *Backend) PresentSheet(parent, child platform.Window, opts platform.SheetOptions, animated bool, h platform.SheetHandler) {
	p, c := parent.(*window), child.(*window)
	old := b.front()
	c.visible = true
	c.sheet = true
	c.sheetDetents = len(opts.Detents)
	c.sheetH = h
	b.unshow(c)
	b.shown = append(b.shown, c)
	b.call(&wire.PresentSheet{
		Parent: p.id, Child: c.id, Detents: opts.Detents,
		NoGrabber: opts.NoGrabber, NoDismiss: opts.NoDismiss,
		CornerRadius: opts.CornerRadius, UndimmedUpTo: opts.UndimmedUpTo,
		Animated: animated,
	}, nil)
	c.place()
	b.refocus(old)
}

func (b *Backend) DismissSheet(w platform.Window, animated bool) {
	win := w.(*window)
	if !win.sheet {
		win.Close()
		return
	}
	b.call(&wire.DismissSheet{ID: win.id, Animated: animated}, nil)
}

func (b *Backend) SetSheetDetent(w platform.Window, index int, animated bool) {
	win := w.(*window)
	if !win.sheet || index < 0 || index >= win.sheetDetents {
		return
	}
	b.call(&wire.SetSheetDetent{ID: win.id, Index: index, Animated: animated}, nil)
}

// handleNavigation handles the events of navigation, and reports whether
// op was one.
func (b *Backend) handleNavigation(op uint64, r *wire.Reader) bool {
	switch op {
	case wire.EventTabSelected:
		var e wire.TabSelectedEvent
		e.Decode(r)
		if t := b.tabs[e.ID]; t != nil {
			t.fronted(e.Index)
			t.h.TabSelected(e.Index)
		}
	case wire.EventBarItemClicked:
		var e wire.BarItemClickedEvent
		e.Decode(r)
		if w := b.windows[e.ID]; w != nil && e.Index >= 0 && e.Index < len(w.barItems) {
			if fn := w.barItems[e.Index].OnClick; fn != nil {
				fn()
			}
		}
	case wire.EventPopped:
		var e wire.PoppedEvent
		e.Decode(r)
		if w := b.windows[e.ID]; w != nil {
			if h, ok := w.h.(platform.NavigationHandler); ok {
				h.Popped()
			} else {
				w.Close()
			}
		}
	case wire.EventSheetDismissed:
		var e wire.SheetDismissedEvent
		e.Decode(r)
		if w := b.windows[e.ID]; w != nil {
			w.sheet = false
			h := w.sheetH
			w.sheetH = nil
			if h != nil {
				h.SheetDismissed()
			} else {
				w.Close()
			}
		}
	case wire.EventSheetDetent:
		var e wire.SheetDetentEvent
		e.Decode(r)
		if w := b.windows[e.ID]; w != nil && w.sheetH != nil {
			w.sheetH.SheetDetent(e.Index)
		}
	default:
		return false
	}
	return true
}
