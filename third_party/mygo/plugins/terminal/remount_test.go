package terminal

import (
	"bytes"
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

// The old window has output waiting when it closes. Its post will never
// run, so the new window must be able to ask for a frame of its own.
func TestMoveTerminalWithRefreshPending(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	old := newTester(func() { show(term) }, 400, 200)
	before, _ := term.Size()
	term.Feed([]byte("\x1b[?25lstill running"))
	old.Close()

	next := newTester(func() { show(term) }, 800, 400)
	defer next.Close()
	if after, _ := term.Size(); after <= before || len(term.v.lines) == 0 {
		t.Fatalf("width %d to %d, %d rows in the new window", before, after, len(term.v.lines))
	}
	first := clone(next.Image())
	term.Feed([]byte(" in the new window"))
	next.Frame()
	if bytes.Equal(next.Image().Pix, first.Pix) {
		t.Error("the new window did not draw the later output")
	}
}

// The terminal can outlive its last window. No frame will follow Close
// to free the encoders and the selection gesture.
func TestViewReleasesInputOnUnmount(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	for range 2 {
		tt := newTester(func() { show(term) }, 400, 200)
		tt.Key(0, ui.KeyUp)
		term.Feed([]byte("\x1b[?1002l"))
		tt.ClickAt(cellCenter(term, 1, 1))
		term.Feed([]byte("\x1b[?1002h\x1b[?1006h"))
		tt.ClickAt(cellCenter(term, 1, 1))
		v := term.v
		if v.keys == nil || v.mouse == nil || v.gesture == nil {
			t.Fatal("the view did not make all three input helpers")
		}
		tt.Close()
		if v.keys != nil || v.mouse != nil || v.gesture != nil {
			t.Error("the view kept native input state after unmount")
		}
	}
}

// When the new window mounts first, disposing the old rows must not
// detach the new ones from later repaints.
func TestMoveTerminalBeforeOldWindowCloses(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe(), NoBlink: true})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	old := newTester(func() { show(term) }, 400, 200)
	term.Feed([]byte("\x1b[?25lbefore"))
	old.Frame()
	next := newTester(func() { show(term) }, 400, 200)
	defer next.Close()
	old.Close()
	before := clone(next.Image())
	term.Feed([]byte("\rafter"))
	next.Frame()
	if bytes.Equal(next.Image().Pix, before.Pix) {
		t.Error("closing the old window left no row to repaint")
	}
}
