package ui

import (
	"image"
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/style"
)

// collected reports whether what w points to was collected.
func collected[T any](w weak.Pointer[T]) bool {
	runtime.GC()
	runtime.GC()
	return w.Value() == nil
}

// closedTester makes a Tester of view, draws a frame, runs then with it
// and closes it, returning a weak pointer to its engine.
func closedTester(view func(), then func(tt *Tester)) weak.Pointer[engine] {
	tt := NewTester(view, 300, 200)
	tt.Frame()
	if then != nil {
		then(tt)
	}
	w := weak.Make(tt.e)
	tt.Close()
	return w
}

// TestClosedWindowLeavesScrollStates keeps a ScrollState beyond the
// window that bound it, as an app's model kept while its window is made
// anew (#3373): the closed window goes, and the state keeps where it
// was for the next.
func TestClosedWindowLeavesScrollStates(t *testing.T) {
	keep := NewScrollState()
	w := closedTester(func() {
		ScrollView().TrackScroll(keep).Style(style.Height(100)).Children(func() {
			Box().Style(style.Height(1000))
		})
	}, func(tt *Tester) {
		keep.ScrollTo(0, 120)
		tt.Frame()
		tt.Frame()
	})
	if !collected(w) {
		t.Fatal("the closed window is kept by a ScrollState it bound")
	}
	if keep.Y() != 120 {
		t.Fatalf("the state lost where it was: Y %v, want 120", keep.Y())
	}
	// Bound again, in a window made anew, it scrolls there.
	tt := NewTester(func() {
		ScrollView().TrackScroll(keep).Style(style.Height(100)).Children(func() {
			Box().Style(style.Height(1000))
		})
	}, 300, 200)
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	if keep.Y() != 120 {
		t.Fatalf("bound again, Y %v, want 120", keep.Y())
	}
}

// TestScrollStateLeavesItsContainer binds a state to a container that
// then goes while the window stays: the state holds it no more.
func TestScrollStateLeavesItsContainer(t *testing.T) {
	keep := NewScrollState()
	on := NewSignal(true)
	tt := NewTester(func() {
		Show(on.Get, func() { ScrollView().TrackScroll(keep) })
	}, 300, 200)
	defer tt.Close()
	tt.Frame()
	if keep.el.node() == 0 {
		t.Fatal("not bound")
	}
	on.Set(false)
	tt.Frame()
	tt.Frame()
	if keep.el != (Element{}) {
		t.Fatal("the state still holds the container that went")
	}
}

// TestClosedWindowLeavesFrameLoops keeps a FrameLoop made in a handler,
// which belongs to no component: the window closed, it holds the window
// no more, and starts no more (#3374).
func TestClosedWindowLeavesFrameLoops(t *testing.T) {
	var loop *FrameLoop
	w := closedTester(func() { Box() }, func(tt *Tester) {
		tt.e.handle(func() {
			loop = OnFrame(func(Frame) bool { return true })
		})
		tt.Frame()
		if !loop.Running() {
			t.Fatal("the loop does not run")
		}
	})
	if loop.Running() {
		t.Fatal("the loop runs past its window")
	}
	loop.Start()
	if loop.Running() {
		t.Fatal("the loop started again past its window")
	}
	if !collected(w) {
		t.Fatal("the closed window is kept by a FrameLoop it made")
	}
}

// TestClosedEngineLetsGo closes a window: what it holds that grows with
// its life goes with it, for whatever the app still holds of it, as its
// Context (#3374).
func TestClosedEngineLetsGo(t *testing.T) {
	keep := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(keep)
		OnFrame(func(Frame) bool { return true })
		Current().After(time.Hour, func() {})
	}, 300, 200)
	tt.Frame()
	e := tt.e
	tt.Close()
	if e.styles.list != nil || e.loops != nil || e.tracks != nil || e.timers != nil || e.keys != nil || e.inks != nil {
		t.Fatal("the closed engine holds its styles, loops, tracked states or timers")
	}
	if cancel := e.ctx.After(time.Second, func() {}); cancel == nil || len(e.timers) != 0 {
		t.Fatal("a closed window takes timers")
	}
}

// TestClosedEngineLetsBitmapsGo checks that a closed engine drops its
// painter's scene and bitmaps' pixels even while something still holds the
// engine (such as a retained Context or a stopped runtime timer).
func TestClosedEngineLetsBitmapsGo(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 128, 128))
	pix := weak.Make(&src.Pix[0])
	bmp := NewBitmap(src)
	bitmap := weak.Make(bmp)
	src = nil
	tt := NewTester(func() {
		Box().Style(style.Width(128), style.Height(128)).Draw(func(p *Painter, r Rect) {
			p.Image(bmp, r, FillBox)
		})
	}, 128, 128)
	tt.Frame()
	ctx := tt.e.ctx
	bmp = nil
	tt.Close()
	if !collected(bitmap) || !collected(pix) {
		t.Fatalf("after close with Context kept: bitmap kept %v, pixels kept %v",
			bitmap.Value() != nil, pix.Value() != nil)
	}
	runtime.KeepAlive(ctx)
}

// TestClosedWindowStopsItsTimers sets a timer far off in a window and
// closes it: the runtime's timer is stopped, and the window goes at once,
// not when it would have fired (#3376). A timer cancelled stops it too.
func TestClosedWindowStopsItsTimers(t *testing.T) {
	newHost := func() *windowHost {
		h := &windowHost{conn: &surface.Conn{Surface: &testSurface{}, Post: func(func()) {}}}
		h.e = newEngine(h)
		return h
	}
	h := newHost()
	cancel := h.e.ctx.After(time.Hour, func() {})
	h.later(time.Hour, func() {})
	if len(h.timers) != 2 {
		t.Fatalf("%d timers, want 2", len(h.timers))
	}
	cancel()
	if len(h.timers) != 1 {
		t.Fatalf("cancelled, %d timers, want 1", len(h.timers))
	}
	h.detach()
	if h.timers != nil {
		t.Fatal("detached, the window keeps its timers")
	}

	// Keep an earlier timer ahead in this P's timer heap so stopped timers
	// stay heaped as zombies until swept: neither the host nor its timers'
	// closures may be pinned by them.
	head := time.AfterFunc(time.Minute, func() {})
	defer head.Stop()

	w, bigRef := func() (weak.Pointer[engine], weak.Pointer[byte]) {
		h := newHost()
		big := make([]byte, 1<<20)
		ref := weak.Make(&big[0])
		h.armIdle(time.Hour)
		h.e.ctx.After(time.Hour, func() { _ = big })
		h.later(time.Hour, func() { _ = big })
		h.detach()
		return weak.Make(h.e), ref
	}()
	if !collected(w) || !collected(bigRef) {
		t.Fatalf("the closed window is kept by its timers: engine kept %v, closure kept %v",
			w.Value() != nil, bigRef.Value() != nil)
	}
}

// A retained text handle after its window closes does nothing, like an
// element's methods: a completion landing late, a cleanup path or a
// signal a bound ReadOnly follows may still call it (#3374: the closed
// window lets go of what handles hold).
func TestClosedWindowTextHandles(t *testing.T) {
	var in *TextInputElement
	var area *TextAreaElement
	ro := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			in = TextInput(NewSignal("hello"))
			area = TextArea(NewSignal("world"))
			TextInput(NewSignal("again")).ReadOnly(ro)
		})
	}, 300, 200)
	tt.Frame()
	tt.Close()
	calls := map[string]func(){
		"SetTextSelection":          func() { in.SetTextSelection(0, 1) },
		"ReplaceText":               func() { in.ReplaceText(0, 1, "x") },
		"ReadOnly":                  func() { in.ReadOnly(true) },
		"Password":                  func() { in.Password(true) },
		"Search":                    func() { in.Search() },
		"AutoComplete":              func() { in.AutoComplete(AutoCompleteList) },
		"ReadOnly signal":           func() { ro.Set(true) },
		"TextArea.Lines":            func() { area.Lines(1, 8) },
		"TextArea.SetTextSelection": func() { area.SetTextSelection(0, 1) },
		"TextArea.ScrollTo":         func() { area.ScrollTo(0, 100) },
		"TextArea.ReplaceText":      func() { area.ReplaceText(0, 1, "x") },
		"TextArea.ReadOnly":         func() { area.ReadOnly(true) },
		"TextRanges":                func() { in.TextRanges([]TextRange{{Start: 0, End: 2}}) },
		"TextRanges func":           func() { in.TextRanges(func() []TextRange { return nil }) },
		"TrackLines":                func() { area.TrackLines() },
	}
	for name, fn := range calls {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s after close panicked: %v", name, r)
				}
			}()
			fn()
		}()
	}
}
