package mygo

import (
	"errors"
	"math"

	"github.com/egoist/mygo/internal/platform"
)

// TabItem is a tab of Tabs: its title, its icon and the window it shows.
type TabItem struct {
	Title string
	// Symbol names an SF Symbol, as "house" or "gearshape", which iOS
	// draws, filled as the tab is chosen.
	Symbol string
	// Icon is a PNG drawn as a template, its alpha in the bar's colors:
	// Android's icon, and iOS's without a Symbol. About 24 DIPs, at the
	// screen's scale (72×72 pixels draws sharp on every phone).
	Icon []byte
	// Window is what the tab shows, a window of a page or of native UI,
	// which windows pushed over it (Window.Push) cover.
	Window *Window
}

// Tabs is a bar of tabs at the bottom of a phone's screen, the system's
// own: UIKit's tab bar on iOS, Material's bottom navigation on Android.
// Each tab shows a window, and keeps the windows pushed over it as the
// user goes from tab to tab:
//
//	home := mygo.NewWindow(mygo.WindowOptions{Title: "Home", Content: ui.View(app.home), Hidden: true})
//	web := mygo.NewWindow(mygo.WindowOptions{Title: "Web", URL: "/", Hidden: true})
//	tabs, err := mygo.NewTabs(
//		mygo.TabItem{Title: "Home", Symbol: "house", Icon: homePNG, Window: home},
//		mygo.TabItem{Title: "Web", Symbol: "globe", Icon: globePNG, Window: web},
//	)
//
// On desktops, which have no tab bar, the tabs' windows stay windows:
// Select shows and focuses one.
type Tabs struct {
	items    []TabItem
	selected int
	native   platform.TabBar
	onSelect listeners[func(int)]
}

// NewTabs shows a bar of tabs, over the windows shown before, with the
// first tab chosen. Call it once the app is ready (App.WhenReady), with
// windows made Hidden: the tabs show them.
func NewTabs(items ...TabItem) (*Tabs, error) {
	needsApp("NewTabs")
	if len(items) == 0 {
		return nil, errors.New("mygo: NewTabs needs a tab")
	}
	for _, it := range items {
		if it.Window == nil {
			return nil, errors.New("mygo: a tab needs a window")
		}
	}
	t := &Tabs{items: append([]TabItem(nil), items...)}
	var err error
	onMain(func() {
		nb, ok := backend().(platform.NavigationBackend)
		if !ok {
			// Desktops: the windows are windows; the first shows.
			t.items[0].Window.Show()
			return
		}
		tabs := make([]platform.Tab, len(t.items))
		for i, it := range t.items {
			if it.Window.native == nil {
				err = errors.New("mygo: a tab's window is closed")
				return
			}
			tabs[i] = platform.Tab{Title: it.Title, Symbol: it.Symbol, Icon: it.Icon, Window: it.Window.native}
			it.Window.shown = true
		}
		t.native, err = nb.NewTabs(tabs, tabsHandler{t})
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

type tabsHandler struct{ t *Tabs }

func (h tabsHandler) TabSelected(i int) {
	if i == h.t.selected {
		return
	}
	h.t.selected = i
	fire1(&h.t.onSelect, i)
}

// Selected returns the index of the tab chosen.
func (t *Tabs) Selected() int { return onMainValue(func() int { return t.selected }) }

// Select chooses tab i, as the user would, though without OnSelect.
func (t *Tabs) Select(i int) {
	onMain(func() {
		if i < 0 || i >= len(t.items) {
			return
		}
		t.selected = i
		if t.native != nil {
			t.native.Select(i)
		} else {
			t.items[i].Window.Show()
		}
	})
}

// SetBadge shows text on tab i, as a count of what is new there; "" takes
// it away.
func (t *Tabs) SetBadge(i int, text string) {
	onMain(func() {
		if t.native != nil && i >= 0 && i < len(t.items) {
			t.native.SetBadge(i, text)
		}
	})
}

// SetTitle changes the title of tab i, which the tab bar shows and
// assistive technology reads. While the tab's window is at the root of
// its stack it also retitles the bar at the top of the page: a title
// coming to an untitled tab shows that bar, as at NewTabs, and "" takes
// it away. In both it overrides an earlier Window.SetTitle on the tab's
// window. On Android a title of "" takes the bar's Window.SetBarItems
// buttons with it, as an untitled tab has no bar for them. On desktops
// it changes nothing: a tab's window has a title of its own
// (Window.SetTitle).
func (t *Tabs) SetTitle(i int, title string) {
	onMain(func() {
		if i < 0 || i >= len(t.items) {
			return
		}
		t.items[i].Title = title
		if t.native != nil {
			t.native.SetTitle(i, title)
		}
	})
}

// OnSelect calls fn on the main thread when the user chooses another tab,
// with its index.
func (t *Tabs) OnSelect(fn func(i int)) (off func()) { return t.onSelect.add(fn, false) }

// Push shows child over w, as phones go deeper into an app: the system's
// stack of screens, with a bar at the top holding child's title and a
// back button (and on iOS a swipe from the left edge) that takes it away
// again, which closes it. child is made Hidden. Set child's
// WindowOptions.HideTabsWhenPushed to hide the bar of tabs meanwhile.
// On desktops, which have no such stack, child shows as a window.
func (w *Window) Push(child *Window) {
	onMain(func() {
		if w.native == nil || child.native == nil {
			return
		}
		nb, ok := backend().(platform.NavigationBackend)
		if !ok {
			child.native.Show()
			child.shown = true
			return
		}
		child.shown = true
		nb.PushWindow(w.native, child.native, true)
	})
}

// Pop takes a window Push showed off its stack, as its back button does,
// which closes it.
func (w *Window) Pop() {
	onMain(func() {
		if w.native == nil {
			return
		}
		if nb, ok := backend().(platform.NavigationBackend); ok {
			nb.PopWindow(w.native, true)
			return
		}
		w.destroy()
	})
}

// Popped closes a window the user took off its stack.
func (h *windowHandler) Popped() { h.w.destroy() }

// SheetOptions configures PresentSheet.
type SheetOptions struct {
	// Detents are the heights the sheet rests at, as fractions of the
	// available height in (0, 1], in any order: for example []float64{0.5, 1}
	// for half and full height (UIKit's medium and large). The sheet opens
	// at the first; when empty, it opens at full height ({1}).
	//
	// Android's Material bottom sheet supports up to three detents
	// (collapsed, half-expanded and expanded); if more are given, the
	// smallest, middle and largest are used.
	Detents []float64
	// NoGrabber hides the drag indicator at the top of the sheet.
	NoGrabber bool
	// NoDismiss keeps the user from dismissing the sheet by dragging it
	// down, tapping outside it, or pressing back. Sheet.Dismiss and
	// Window.Close still close it.
	NoDismiss bool
	// CornerRadius is the radius of the sheet's top corners in DIPs; 0 uses
	// the system's default.
	CornerRadius float64
	// UndimmedUpTo leaves the content behind the sheet interactive (not
	// dimmed) while the sheet rests at or below this detent fraction, as
	// Maps's half sheet: 0 dims at every detent. On iOS this sets
	// UISheetPresentationController.largestUndimmedDetentIdentifier;
	// Android's modal bottom sheet always dims behind the sheet.
	UndimmedUpTo float64
}

// Sheet is a window presented modally as a native bottom sheet on phones
// (UIKit's UISheetPresentationController on iOS, Material's
// BottomSheetDialog on Android). Create one with PresentSheet.
type Sheet struct {
	win      *Window
	detents  int
	detent   int
	onDetent listeners[func(int)]
}

func normalizeSheetDetents(in []float64) []float64 {
	var out []float64
	for _, d := range in {
		if math.IsNaN(d) || math.IsInf(d, 0) || d <= 0 {
			continue
		}
		if d > 1 {
			d = 1
		}
		out = append(out, d)
	}
	if len(out) == 0 {
		return []float64{1}
	}
	return out
}

func clampSheetFloat(v, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// PresentSheet shows child modally over parent as a native bottom sheet on
// phones: UIKit's UISheetPresentationController on iOS and Material's
// bottom sheet on Android. child is made Hidden; it can show native UI or a
// web page, and can push screens of its own with Window.Push or a ui.Router
// with SystemStack. Dismissing the sheet (by dragging it down, tapping
// outside it, pressing back, or calling Sheet.Dismiss) closes child.
//
// On desktops, which have no such sheet, child shows as a window (or a
// sheet of parent on macOS when child was made with Parent: parent and
// Modal: true).
func PresentSheet(parent, child *Window, opts SheetOptions) *Sheet {
	po := platform.SheetOptions{
		Detents:      normalizeSheetDetents(opts.Detents),
		NoGrabber:    opts.NoGrabber,
		NoDismiss:    opts.NoDismiss,
		CornerRadius: clampSheetFloat(opts.CornerRadius, 0, math.MaxFloat64),
		UndimmedUpTo: clampSheetFloat(opts.UndimmedUpTo, 0, 1),
	}
	s := &Sheet{win: child, detents: len(po.Detents)}
	onMain(func() {
		if parent == nil || parent.native == nil || child == nil || child.native == nil {
			return
		}
		nb, ok := backend().(platform.NavigationBackend)
		if !ok {
			child.native.Show()
			child.shown = true
			return
		}
		child.shown = true
		nb.PresentSheet(parent.native, child.native, po, true, sheetHandler{s})
	})
	return s
}

// Window returns the window presented in the sheet.
func (s *Sheet) Window() *Window { return s.win }

// Dismiss takes the sheet away, with animation, which closes its window.
func (s *Sheet) Dismiss() {
	onMain(func() {
		if s == nil || s.win == nil || s.win.native == nil {
			return
		}
		if nb, ok := backend().(platform.NavigationBackend); ok {
			nb.DismissSheet(s.win.native, true)
			return
		}
		s.win.destroy()
	})
}

// Detent returns the index of the detent the sheet currently rests at.
func (s *Sheet) Detent() int { return onMainValue(func() int { return s.detent }) }

// SetDetent animates the sheet to Detents[index]. Out-of-range indices and
// calls on desktops do nothing.
func (s *Sheet) SetDetent(index int) {
	onMain(func() {
		if s == nil || s.win == nil || s.win.native == nil || index < 0 || index >= s.detents {
			return
		}
		s.detent = index
		if nb, ok := backend().(platform.NavigationBackend); ok {
			nb.SetSheetDetent(s.win.native, index, true)
		}
	})
}

// OnDetent calls fn on the main thread when the user drags the sheet to
// another detent, with its index in SheetOptions.Detents.
func (s *Sheet) OnDetent(fn func(index int)) (off func()) { return s.onDetent.add(fn, false) }

type sheetHandler struct{ s *Sheet }

// SheetDismissed closes the sheet's window once dismissed.
func (h sheetHandler) SheetDismissed() { h.s.win.destroy() }

// SheetDetent reports that the user moved the sheet to detent i.
func (h sheetHandler) SheetDetent(i int) {
	if i == h.s.detent {
		return
	}
	h.s.detent = i
	fire1(&h.s.onDetent, i)
}
