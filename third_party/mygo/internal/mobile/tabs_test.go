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

// TestSetStackSendsHideTabs verifies that the screens' tab-bar flags reach
// the native host, one flag per screen.
func TestSetStackSendsHideTabs(t *testing.T) {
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
		s.SetStack([]platform.StackScreen{{Key: 1, Title: "one"}, {Key: 2, Title: "two", HideTabs: true}})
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
		if gotID != win.id || !slices.Equal(titles, []string{"one", "two"}) || !slices.Equal(keys, []string{"1", "2"}) || !slices.Equal(hide, []bool{false, true}) {
			t.Errorf("SetStack = id %d titles %q keys %q hide %v, want %d, [one two], [1 2], [false true]", gotID, titles, keys, hide, win.id)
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
		for i := 0; i < 2; i++ {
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
