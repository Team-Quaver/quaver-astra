package mobile

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

// A stack a router tells before its window has a place on screen, as one
// made with the window's content does, reaches the host again once the
// window has one: Android's window has no page to show it on before, and
// the router tells it only when it changes (#4190).
func TestSetStackBeforePlaceToldAgain(t *testing.T) {
	places := []struct {
		name  string
		place func(b *Backend, w, other *window)
		op    uint64
	}{
		{"show", func(b *Backend, w, other *window) { w.Show() }, wire.CallShowWindow},
		{"push", func(b *Backend, w, other *window) { b.PushWindow(other, w, false) }, wire.CallPushWindow},
		{"tab", func(b *Backend, w, other *window) {
			if _, err := b.NewTabs([]platform.Tab{{Window: w, Title: "a"}, {Window: other, Title: "b"}}, nil); err != nil {
				t.Fatal(err)
			}
		}, wire.CallAddTab},
		{"sheet", func(b *Backend, w, other *window) {
			b.PresentSheet(other, w, platform.SheetOptions{}, false, nil)
		}, wire.CallPresentSheet},
	}
	for _, p := range places {
		t.Run(p.name, func(t *testing.T) {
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
			var w, other *window
			onMain(b, func() {
				var err error
				if w, err = b.newWindow(&platform.WindowOptions{Surface: true}, quietWindow{}); err != nil {
					t.Fatal(err)
				}
				if other, err = b.newWindow(&platform.WindowOptions{Surface: true}, quietWindow{}); err != nil {
					t.Fatal(err)
				}
				s := w.Surface().(platform.StackSurface)
				s.SetStack([]platform.StackScreen{{Key: 1, Title: "first"}})
				s.SetStack([]platform.StackScreen{{Key: 1, Title: "Home"}, {Key: 2, Title: "Deeper"}})
				p.place(b, w, other)
				// Placed once: hiding and showing again tells nothing more.
				w.Hide()
				w.Show()
			})
			h.onUI(func() {})

			h.mu.Lock()
			defer h.mu.Unlock()
			placed := -1
			var after [][]string
			for i, op := range h.calls {
				r := wire.Reader{Buf: h.msgs[i]}
				r.Uvarint()
				switch {
				case op == p.op && placed < 0:
					if p.op == wire.CallPushWindow || p.op == wire.CallPresentSheet {
						r.Int() // the parent
					} else if p.op == wire.CallAddTab {
						r.Int() // the tabs
					}
					if r.Int() == w.id {
						placed = i
					}
				case op == wire.CallSetStack && placed >= 0:
					if id := r.Int(); id != w.id {
						t.Errorf("SetStack to window %d, want %d", id, w.id)
					}
					after = append(after, r.Strings())
				}
			}
			if placed < 0 {
				t.Fatalf("the window was not placed (op %d)", p.op)
			}
			if len(after) != 1 || !slices.Equal(after[0], []string{"Home", "Deeper"}) {
				t.Errorf("SetStack after the window has a place = %q, want the last stack once", after)
			}
		})
	}
}

// A router gone before its window has a place leaves nothing to tell again.
func TestEmptyStackBeforePlaceNotToldAgain(t *testing.T) {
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
	onMain(b, func() {
		w, err := b.newWindow(&platform.WindowOptions{Surface: true}, quietWindow{})
		if err != nil {
			t.Fatal(err)
		}
		s := w.Surface().(platform.StackSurface)
		s.SetStack([]platform.StackScreen{{Key: 1, Title: "Home"}})
		s.SetStack(nil)
		w.Show()
	})
	h.onUI(func() {})

	h.mu.Lock()
	defer h.mu.Unlock()
	shown := slices.Index(h.calls, wire.CallShowWindow)
	if shown < 0 {
		t.Fatal("no ShowWindow call")
	}
	if slices.Contains(h.calls[shown:], wire.CallSetStack) {
		t.Error("SetStack after ShowWindow, want none: the router told no screens last")
	}
}
