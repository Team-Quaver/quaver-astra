package mobile

import (
	"errors"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

// quietWindow is a window handler that takes focus and blur silently, as a
// tab's window does while the bar reorders what is in front.
type quietWindow struct{ platform.WindowHandler }

func (quietWindow) Focused() {}
func (quietWindow) Blurred() {}

// TestPushWindowSendsHideTabs verifies that a pushed window's tab-bar option
// reaches the native host.
func TestPushWindowSendsHideTabs(t *testing.T) {
	b, h := startBackend(t)
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op == wire.CallCreateWindow {
			var w wire.Writer
			w.String("")
			w.Int(0)
			return w.Buf
		}
		return nil
	}
	var parent, child *window
	onMain(b, func() {
		var err error
		parent, err = b.newWindow(&platform.WindowOptions{}, quietWindow{})
		if err != nil {
			t.Fatal(err)
		}
		child, err = b.newWindow(&platform.WindowOptions{HideTabsWhenPushed: true}, quietWindow{})
		if err != nil {
			t.Fatal(err)
		}
		b.PushWindow(parent, child, true)
	})
	h.onUI(func() {})

	h.mu.Lock()
	defer h.mu.Unlock()
	for i, op := range h.calls {
		if op != wire.CallPushWindow {
			continue
		}
		r := wire.Reader{Buf: h.msgs[i]}
		r.Uvarint()
		gotParent, gotChild := r.Int(), r.Int()
		gotTitle, gotAnimated, gotHideTabs := r.String(), r.Bool(), r.Bool()
		if gotParent != parent.id || gotChild != child.id || gotTitle != child.title || !gotAnimated || !gotHideTabs {
			t.Errorf("PushWindow = %d/%d %q animated=%t hideTabs=%t, want %d/%d %q animated hideTabs", gotParent, gotChild, gotTitle, gotAnimated, gotHideTabs, parent.id, child.id, child.title)
		}
		return
	}
	t.Fatal("no PushWindow call")
}

// The host gets each screen's flags in stack order.
func TestSetStackSendsScreenFlags(t *testing.T) {
	b, h := startBackend(t)
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op == wire.CallCreateWindow {
			var w wire.Writer
			w.String("")
			w.Int(0)
			return w.Buf
		}
		return nil
	}
	var win *window
	var err error
	onMain(b, func() {
		win, err = b.newWindow(&platform.WindowOptions{Surface: true}, quietWindow{})
	})
	if err != nil {
		t.Fatal(err)
	}
	h.onUI(func() {})

	onMain(b, func() {
		s, ok := win.Surface().(platform.StackSurface)
		if !ok {
			err = errors.New("mygo: the window has no stack surface")
			return
		}
		s.SetStack([]platform.StackScreen{{Key: 1, Title: "one"}, {Key: 2, Title: "two", HideTabs: true}, {Key: 3, Title: "three", PreventPop: true}})
	})
	if err != nil {
		t.Fatal(err)
	}
	h.onUI(func() {})

	h.mu.Lock()
	defer h.mu.Unlock()
	for i, op := range h.calls {
		if op != wire.CallSetStack {
			continue
		}
		r := wire.Reader{Buf: h.msgs[i]}
		r.Uvarint()
		gotID := r.Int()
		titles, keys, hide := r.Strings(), r.Strings(), r.Bools()
		prevent := r.Bools()
		if gotID != win.id || !slices.Equal(titles, []string{"one", "two", "three"}) || !slices.Equal(keys, []string{"1", "2", "3"}) ||
			!slices.Equal(hide, []bool{false, true, false}) || !slices.Equal(prevent, []bool{false, false, true}) {
			t.Errorf("SetStack = id %d titles %q keys %q hide %v prevent %v", gotID, titles, keys, hide, prevent)
		}
		return
	}
	t.Fatal("no SetStack call")
}

// SetTitle sends SetTabTitle for a tab in range, nothing for one out of
// range, as the public Tabs bounds the index.
func TestSetTabTitle(t *testing.T) {
	b, h := startBackend(t)
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op == wire.CallCreateWindow {
			var w wire.Writer
			w.String("")
			w.Int(0)
			return w.Buf
		}
		return nil
	}
	var tb *tabBar
	onMain(b, func() {
		for range 2 {
			if _, err := b.newWindow(&platform.WindowOptions{Title: "t"}, quietWindow{}); err != nil {
				t.Fatal(err)
			}
		}
		w1, w2 := b.windows[1], b.windows[2]
		bar, err := b.NewTabs([]platform.Tab{
			{Title: "one", Window: w1},
			{Title: "two", Window: w2},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		tb = bar.(*tabBar)
	})
	h.onUI(func() {})
	h.mu.Lock()
	h.calls = nil
	h.msgs = nil
	h.mu.Unlock()

	onMain(b, func() { tb.SetTitle(1, "two again") })
	h.onUI(func() {}) // drain the call the transport queued
	var got struct {
		id, index int
		title     string
	}
	var found bool
	h.mu.Lock()
	for i, c := range h.calls {
		if c == wire.CallSetTabTitle {
			r := wire.Reader{Buf: h.msgs[i]}
			r.Uvarint()
			got.id, got.index, got.title = r.Int(), r.Int(), r.String()
			found = true
		}
	}
	h.mu.Unlock()
	if !found {
		t.Fatal("no SetTabTitle call")
	}
	if got.id != tb.id || got.index != 1 || got.title != "two again" {
		t.Errorf("SetTabTitle = id %d index %d title %q, want %d/1/\"two again\"", got.id, got.index, got.title, tb.id)
	}

	// Out-of-range indexes send nothing.
	h.mu.Lock()
	h.calls = nil
	h.msgs = nil
	h.mu.Unlock()
	onMain(b, func() {
		tb.SetTitle(-1, "x")
		tb.SetTitle(2, "x")
	})
	h.onUI(func() {})
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, c := range h.calls {
		if c == wire.CallSetTabTitle {
			t.Error("out-of-range SetTitle reached the host")
		}
	}
}

// sheetWindow records sheet callbacks and surface events for native sheet tests.
type sheetWindow struct {
	quietWindow
	dismissed int
	detents   []int
	scrollFn  func(ev platform.SurfaceEvent) bool
}

func (s *sheetWindow) SheetDismissed()   { s.dismissed++ }
func (s *sheetWindow) SheetDetent(i int) { s.detents = append(s.detents, i) }
func (s *sheetWindow) SurfaceEvent(ev platform.SurfaceEvent) bool {
	if s.scrollFn != nil {
		return s.scrollFn(ev)
	}
	return false
}
func (s *sheetWindow) Closed() {}

// TestPresentSheetAndDetent verifies the mobile backend's native sheet wire
// calls and events: PresentSheet, SetSheetDetent (with bounds checks),
// SheetDetent, DismissSheet, SheetDismissed, and DismissSheet on a non-sheet.
func TestPresentSheetAndDetent(t *testing.T) {
	b, h := startBackend(t)
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op == wire.CallCreateWindow {
			var w wire.Writer
			w.String("")
			w.Int(0)
			return w.Buf
		}
		return nil
	}
	sh := &sheetWindow{}
	var parent, child, plain *window
	onMain(b, func() {
		var err error
		parent, err = b.newWindow(&platform.WindowOptions{}, quietWindow{})
		if err != nil {
			t.Fatal(err)
		}
		child, err = b.newWindow(&platform.WindowOptions{Title: "Filters"}, sh)
		if err != nil {
			t.Fatal(err)
		}
		plain, err = b.newWindow(&platform.WindowOptions{Title: "Plain"}, &sheetWindow{})
		if err != nil {
			t.Fatal(err)
		}
		b.PresentSheet(parent, child, platform.SheetOptions{
			Detents:      []float64{0.5, 1},
			NoGrabber:    true,
			NoDismiss:    true,
			CornerRadius: 24,
			UndimmedUpTo: 0.5,
		}, true, sh)
	})
	h.onUI(func() {})

	var foundPresent bool
	h.mu.Lock()
	for i, op := range h.calls {
		if op != wire.CallPresentSheet {
			continue
		}
		r := wire.Reader{Buf: h.msgs[i]}
		r.Uvarint()
		gotParent, gotChild := r.Int(), r.Int()
		gotDetents := r.Floats()
		gotNoGrabber, gotNoDismiss := r.Bool(), r.Bool()
		gotRadius, gotUndimmed := r.Float(), r.Float()
		gotAnimated := r.Bool()
		if gotParent != parent.id || gotChild != child.id || !slices.Equal(gotDetents, []float64{0.5, 1}) ||
			!gotNoGrabber || !gotNoDismiss || gotRadius != 24 || gotUndimmed != 0.5 || !gotAnimated {
			t.Errorf("PresentSheet = %d/%d detents=%v noGrabber=%t noDismiss=%t r=%v undimmed=%v anim=%t",
				gotParent, gotChild, gotDetents, gotNoGrabber, gotNoDismiss, gotRadius, gotUndimmed, gotAnimated)
		}
		foundPresent = true
	}
	h.calls, h.msgs = nil, nil
	h.mu.Unlock()
	if !foundPresent {
		t.Fatal("no PresentSheet call")
	}

	// Valid detent reaches host; out-of-range indices are ignored.
	onMain(b, func() {
		b.SetSheetDetent(child, -1, true)
		b.SetSheetDetent(child, 2, true)
		b.SetSheetDetent(child, 1, true)
	})
	h.onUI(func() {})
	var detentCalls int
	h.mu.Lock()
	for i, op := range h.calls {
		if op == wire.CallSetSheetDetent {
			detentCalls++
			r := wire.Reader{Buf: h.msgs[i]}
			r.Uvarint()
			id, idx, anim := r.Int(), r.Int(), r.Bool()
			if id != child.id || idx != 1 || !anim {
				t.Errorf("SetSheetDetent = id %d idx %d anim %t, want %d/1/true", id, idx, anim, child.id)
			}
		}
	}
	h.calls, h.msgs = nil, nil
	h.mu.Unlock()
	if detentCalls != 1 {
		t.Fatalf("SetSheetDetent calls = %d, want 1", detentCalls)
	}

	// Host notifies detent change and dismissal.
	deliver(encodeEvent(func(w *wire.Writer) {
		w.Uvarint(wire.EventSheetDetent)
		w.Int(child.id)
		w.Int(1)
	}), false)
	settle(h)
	if !slices.Equal(sh.detents, []int{1}) {
		t.Errorf("SheetDetent events = %v, want [1]", sh.detents)
	}

	onMain(b, func() { b.DismissSheet(child, true) })
	h.onUI(func() {})
	var foundDismiss bool
	h.mu.Lock()
	for i, op := range h.calls {
		if op == wire.CallDismissSheet {
			r := wire.Reader{Buf: h.msgs[i]}
			r.Uvarint()
			if id, anim := r.Int(), r.Bool(); id == child.id && anim {
				foundDismiss = true
			}
		}
	}
	h.calls, h.msgs = nil, nil
	h.mu.Unlock()
	if !foundDismiss {
		t.Fatal("no DismissSheet call")
	}

	deliver(encodeEvent(func(w *wire.Writer) {
		w.Uvarint(wire.EventSheetDismissed)
		w.Int(child.id)
	}), false)
	settle(h)
	if sh.dismissed != 1 {
		t.Errorf("SheetDismissed count = %d, want 1", sh.dismissed)
	}

	// DismissSheet on a non-sheet window closes it directly.
	onMain(b, func() { b.DismissSheet(plain, true) })
	h.onUI(func() {})
	var foundClose bool
	h.mu.Lock()
	for i, op := range h.calls {
		if op == wire.CallCloseWindow {
			r := wire.Reader{Buf: h.msgs[i]}
			r.Uvarint()
			if r.Int() == plain.id {
				foundClose = true
			}
		}
	}
	h.mu.Unlock()
	if !foundClose {
		t.Fatal("DismissSheet on non-sheet did not close it")
	}
}

// TestScrollsAt verifies that EventScrollsAt queries platform.SurfaceScrollsAt
// on the target surface and returns whether the content takes the drag.
func TestScrollsAt(t *testing.T) {
	b, h := startBackend(t)
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op == wire.CallCreateWindow {
			var w wire.Writer
			w.String("")
			w.Int(0)
			return w.Buf
		}
		return nil
	}
	var got platform.SurfaceEvent
	wantTaken := true
	sh := &sheetWindow{scrollFn: func(ev platform.SurfaceEvent) bool {
		if ev.Kind == platform.SurfaceScrollsAt {
			got = ev
			return wantTaken
		}
		return false
	}}
	var win *window
	onMain(b, func() {
		var err error
		win, err = b.newWindow(&platform.WindowOptions{Surface: true}, sh)
		if err != nil {
			t.Fatal(err)
		}
	})
	h.onUI(func() {})

	ask := func(x, y, dy float64) bool {
		var reply []byte
		h.onUI(func() {
			reply = deliver(encodeEvent(func(w *wire.Writer) {
				w.Uvarint(wire.EventScrollsAt)
				w.Int(win.id)
				w.Float(x)
				w.Float(y)
				w.Float(dy)
			}), true)
		})
		r := wire.Reader{Buf: reply}
		return r.Bool()
	}
	if !ask(40, 120, -25) {
		t.Fatal("ScrollsAt = false, want true")
	}
	if got.Kind != platform.SurfaceScrollsAt || got.X != 40 || got.Y != 120 || got.DY != -25 {
		t.Errorf("SurfaceEvent = %+v, want SurfaceScrollsAt(40, 120, -25)", got)
	}
	wantTaken = false
	if ask(40, 120, 25) {
		t.Fatal("ScrollsAt = true, want false")
	}
}
