package terminal

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestViewMadeAgainKeepsAskingFrames checks that a view made again, as its
// place in the layout changes (one pane, then two side by side), keeps
// asking frames for the terminal's output: the old view's cleanup, which
// runs after the new view took the terminal, must not stop the new one.
func TestViewMadeAgainKeepsAskingFrames(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	split, shown := ui.NewSignal(false), ui.NewSignal(true)
	tt := newTester(func() {
		ui.DynamicOn(func() [2]bool { return [2]bool{shown.Get(), split.Get()} }, func(k [2]bool) {
			two := k[1]
			if !k[0] {
				return
			}
			if !two {
				show(term)
				return
			}
			ui.Row().Style(fill).Children(func() {
				ui.Box().Style(style.Grow(1), style.Height(style.Fill)).Children(func() { show(term) })
				ui.Box().Style(style.Grow(1), style.Height(style.Fill))
			})
		})
	}, 600, 300)
	defer tt.Close()

	split.Set(true)
	tt.Frame()
	if term.draw.Load() == nil {
		t.Fatal("the view made again asks no frames for the terminal's output")
	}
	split.Set(false)
	tt.Frame()
	if term.draw.Load() == nil {
		t.Fatal("the view made again for one pane asks no frames")
	}

	// A view that leaves for good stops asking.
	shown.Set(false)
	tt.Frame()
	if term.draw.Load() != nil {
		t.Fatal("a view gone still asks frames")
	}
}
