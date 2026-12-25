//go:build !js

package mygo

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/internal/fake"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// contentWindow creates a window showing view and draws its first frame.
func contentWindow(t *testing.T, view func()) (*Window, *fake.Window, *fake.Surface) {
	t.Helper()
	w := NewWindow(WindowOptions{Width: 300, Height: 200, Content: ui.View(view)})
	t.Cleanup(w.Destroy)
	fw := fakeWindow(w)
	s := fw.FakeSurface()
	if s == nil {
		t.Fatal("the window has no surface")
	}
	onMain(func() { s.Frame() })
	return w, fw, s
}

// frame has the window's content draw the frame it asked for, after what
// was posted to the main thread ran.
func frame(s *fake.Surface) {
	onMain(func() {})
	onMain(func() { s.Frame() })
}

// TestContentReadyToShow checks that a window showing Content is ready to
// show once it drew its first frame, which also tells mygo dev that a new
// build is up.
func TestContentReadyToShow(t *testing.T) {
	n := ui.NewSignal(0)
	w := NewWindow(WindowOptions{Width: 300, Height: 200, Content: ui.View(func() { ui.Textf("%d", n) })})
	t.Cleanup(w.Destroy)
	ready := make(chan struct{}, 2)
	w.OnReadyToShow(func() { ready <- struct{}{} })
	s := fakeWindow(w).FakeSurface()
	onMain(func() {}) // what the window posted ran
	if len(ready) != 0 {
		t.Fatal("ready before its first frame")
	}
	onMain(func() { s.Frame() })
	select {
	case <-ready:
	case <-time.After(wait.Guard):
		t.Fatal("not ready after its first frame")
	}
	w.Update(func() { n.Set(1) })
	frame(s)
	onMain(func() {})
	if s.Frames() != 2 || len(ready) != 0 {
		t.Errorf("%d frames, ready %d more times", s.Frames(), len(ready))
	}
}

// TestContentViewRunsAfterNewWindow checks that the view of native UI
// first runs once NewWindow returned, so that the view can use the window
// NewWindow returns (#1053). The window shows on the main loop's next
// turn, or once a method acts on it; Hide right after NewWindow keeps it
// from showing, as Hidden does.
func TestContentViewRunsAfterNewWindow(t *testing.T) {
	onMain(func() { fb.FramesOnShow = true })
	t.Cleanup(func() { onMain(func() { fb.FramesOnShow = false }) })
	newWindow := func(opts WindowOptions, titles *[]string) (*Window, *fake.Window) {
		var w *Window
		opts.Content = ui.View(func() {
			if w == nil {
				*titles = append(*titles, "<nil>")
				return
			}
			*titles = append(*titles, w.Title())
			ui.Text(w.Title())
		})
		w = NewWindow(opts)
		t.Cleanup(w.Destroy)
		return w, fakeWindow(w)
	}

	var titles []string
	shows := 0
	var fw *fake.Window
	onMain(func() {
		var w *Window
		w, fw = newWindow(WindowOptions{Title: "Next turn"}, &titles)
		w.OnShow(func() { shows++ })
		if len(titles) != 0 || fw.IsVisible() {
			t.Errorf("in NewWindow: views %q, visible %v", titles, fw.IsVisible())
		}
	})
	onMain(func() {}) // the next turn
	if !slices.Equal(titles, []string{"Next turn"}) || !fw.IsVisible() || shows != 1 {
		t.Errorf("on the next turn: views %q, visible %v, OnShow %d times", titles, fw.IsVisible(), shows)
	}

	// A method acting on the window shows it first, as NewWindow returned
	// it: after NewWindow returned.
	titles = nil
	onMain(func() {
		w, fw := newWindow(WindowOptions{Title: "Method"}, &titles)
		if !w.IsVisible() || !fw.IsVisible() || !slices.Equal(titles, []string{"Method"}) {
			t.Errorf("IsVisible right after NewWindow: %v, views %q", w.IsVisible(), titles)
		}
	})

	// Hide right after NewWindow, and Hidden, keep the window hidden.
	for _, hide := range []bool{true, false} {
		titles = nil
		onMain(func() {
			w, f := newWindow(WindowOptions{Title: "Hidden", Hidden: !hide}, &titles)
			if hide {
				w.Hide()
			}
			fw = f
		})
		onMain(func() {})
		if fw.IsVisible() {
			t.Errorf("hide %v: visible %v", hide, fw.IsVisible())
		}
	}
}

func TestContentDrawsAndHandlesInput(t *testing.T) {
	clicks := 0
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 0, 0))).Children(func() {
			ui.Button("Press").Style(style.Position(style.Absolute), style.Left(10), style.Top(10), style.Width(100), style.Height(40)).
				OnClick(func() { clicks++ })
		})
	}
	w, _, s := contentWindow(t, view)
	if s.Frames() != 1 {
		t.Fatalf("%d frames presented", s.Frames())
	}
	if p := s.Pixel(250, 150); p != [4]byte{0, 0, 255, 255} {
		t.Errorf("background pixel %v", p)
	}
	onMain(func() {
		s.Send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 50, Y: 30})
		s.Send(platform.SurfaceEvent{Kind: platform.PointerUp, X: 50, Y: 30})
		s.Frame()
	})
	if clicks != 1 {
		t.Errorf("%d clicks", clicks)
	}

	// The window has no page. The methods of its Page, which only MyGo
	// reaches, report it or do nothing.
	p := w.pg
	if w.Page() != nil {
		t.Error("a window showing Content has a page")
	}
	if _, err := p.Eval("1"); !errors.Is(err, errNoPage) {
		t.Errorf("Eval: %v", err)
	}
	if err := p.LoadURL("https://example.com"); !errors.Is(err, errNoPage) || p.URL() != "" {
		t.Errorf("LoadURL: %v, URL %q", err, p.URL())
	}

	data, err := w.CapturePage()
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 300 || b.Dy() != 200 {
		t.Errorf("capture is %v", b)
	}
	if r, g, b, _ := img.At(250, 150).RGBA(); r>>8 != 255 || g != 0 || b != 0 {
		t.Errorf("captured pixel %d %d %d", r>>8, g>>8, b>>8)
	}
}

func TestContentPointerSamples(t *testing.T) {
	var got []ui.PointerEvent
	_, _, surface := contentWindow(t, func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnPointer(func(ev ui.PointerEvent) {
			got = append(got, ev)
		})
	})
	input := []platform.SurfaceEvent{
		{Kind: platform.PointerDown, X: 10, Y: 20, Clicks: 1, Pointer: platform.PointerPen, Pressure: 0.25, Time: 10.25, TiltX: -20, TiltY: 15, Twist: 90},
		{Kind: platform.PointerMove, X: 12, Y: 22, Pointer: platform.PointerPen, Pressure: 0.5, Time: 10.50, TiltX: -30, TiltY: 20, Twist: 180},
		{Kind: platform.PointerMove, X: 14, Y: 24, Pointer: platform.PointerPen, Pressure: 0.75, Time: 10.75, TiltX: -40, TiltY: 25, Twist: 270},
		{Kind: platform.PointerUp, X: 14, Y: 24, Pointer: platform.PointerPen, Time: 11.00, TiltX: -40, TiltY: 25, Twist: 270},
	}
	onMain(func() {
		for _, ev := range input {
			surface.Send(ev)
		}
	})
	want := []ui.PointerEvent{
		{Kind: ui.PointerPress, X: 10, Y: 20, Window: ui.Point{X: 10, Y: 20}, Clicks: 1, Pointer: ui.PointerPen, Pressure: 0.25, Time: 10.25, TiltX: -20, TiltY: 15, Twist: 90},
		{Kind: ui.PointerMove, X: 12, Y: 22, Window: ui.Point{X: 12, Y: 22}, Pointer: ui.PointerPen, Pressure: 0.5, Time: 10.50, TiltX: -30, TiltY: 20, Twist: 180},
		{Kind: ui.PointerMove, X: 14, Y: 24, Window: ui.Point{X: 14, Y: 24}, Pointer: ui.PointerPen, Pressure: 0.75, Time: 10.75, TiltX: -40, TiltY: 25, Twist: 270},
		{Kind: ui.PointerRelease, X: 14, Y: 24, Window: ui.Point{X: 14, Y: 24}, Clicks: 1, Pointer: ui.PointerPen, Time: 11.00, TiltX: -40, TiltY: 25, Twist: 270},
	}
	if !slices.Equal(got, want) {
		t.Errorf("pointer samples:\n got %+v\nwant %+v", got, want)
	}
}

func TestContentPointerSampleCancel(t *testing.T) {
	for _, ending := range []platform.SurfaceEvent{
		{Kind: platform.PointerCancel},
		{Kind: platform.SurfaceBlur},
		{Kind: platform.PointerUp, Canceled: true, Pointer: platform.PointerPen, Time: 12.5, TiltX: 30, TiltY: -15, Twist: 270},
	} {
		t.Run(fmt.Sprint(ending.Kind), func(t *testing.T) {
			var got []ui.PointerEvent
			_, _, surface := contentWindow(t, func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnPointer(func(ev ui.PointerEvent) {
					got = append(got, ev)
				})
			})
			onMain(func() {
				surface.Send(platform.SurfaceEvent{Kind: platform.PointerDown, Clicks: 1, Pointer: platform.PointerPen,
					Pressure: 0.75, Time: 10.25, TiltX: -20, TiltY: 15, Twist: 90})
				surface.Send(ending)
				surface.Send(platform.SurfaceEvent{Kind: platform.PointerDown, Clicks: 1})
				surface.Send(platform.SurfaceEvent{Kind: platform.PointerUp})
			})
			if len(got) != 4 {
				t.Fatalf("got %d pointer events, want press, cancel, mouse press, mouse release: %+v", len(got), got)
			}
			if ev := got[1]; ev.Kind != ui.PointerCancel || ev.Pointer != ui.PointerPen || ev.Pressure != 0 ||
				ev.Time != 0 || ev.TiltX != 0 || ev.TiltY != 0 || ev.Twist != 0 {
				t.Errorf("cancel retained a stale pen sample: %+v", ev)
			}
			if ev := got[2]; ev.Pointer != ui.PointerMouse || ev.Pressure != 0.5 || ev.Time != 0 || ev.TiltX != 0 || ev.TiltY != 0 || ev.Twist != 0 {
				t.Errorf("mouse press retained a stale pen sample: %+v", ev)
			}
		})
	}
}

// Update changes what the view shows, in one frame; Invalidate with
// nothing changed asks for a frame that draws nothing new.
func TestContentInvalidateAndUpdate(t *testing.T) {
	n := ui.NewSignal(0)
	view := func() { ui.Textf("n = %d", n) }
	w, _, s := contentWindow(t, view)
	before := s.Frames()
	w.Update(func() { n.Set(5) })
	frame(s)
	if s.Frames() != before+1 {
		t.Errorf("Update drew %d frames", s.Frames()-before)
	}
	w.Invalidate()
	w.Invalidate()
	frame(s)
	if s.Frames() > before+2 {
		t.Errorf("two Invalidate calls drew %d frames", s.Frames()-before-1)
	}
}

// TestContentUpdateIsAHandler checks that Update runs its function as an
// event handler of the Content: with the window's context current, which
// panicked, and its writes batched, so that an effect reading two signals
// it sets runs once, not once for each.
func TestContentUpdateIsAHandler(t *testing.T) {
	x, y := ui.NewSignal(0), ui.NewSignal(0)
	runs := 0
	view := func() {
		ui.Effect(func() {
			x.Get()
			y.Get()
			runs++
		})
		ui.Text("x")
	}
	w, _, s := contentWindow(t, view)
	before := runs
	current := make(chan bool, 1)
	w.Update(func() {
		x.Set(1)
		y.Set(1)
		current <- ui.Current() != nil
	})
	frame(s)
	if !<-current {
		t.Error("no context current in Update")
	}
	if runs-before != 1 {
		t.Errorf("the effect ran %d times for one Update", runs-before)
	}
}

// TestContentTitleBar checks that native UI gets the room the window
// controls of a hidden title bar take, and a frame when it changes.
func TestContentTitleBar(t *testing.T) {
	for _, style := range []TitleBarStyle{TitleBarHidden, TitleBarHiddenInset} {
		t.Run(string(style), func(t *testing.T) { testContentTitleBar(t, style) })
	}
}

// A native UI window has no webview. On Linux, even the function that
// reads its zoom is nil until the first webview is created.
type contentTitleBarWindow struct {
	platform.Window
	t *testing.T
}

func (w *contentTitleBarWindow) Zoom() float64 {
	w.t.Error("queried webview zoom for a native UI window")
	return 1
}

func testContentTitleBar(t *testing.T, style TitleBarStyle) {
	t.Helper()
	var bar ui.TitleBar
	view := func() {
		c := ui.Current()
		b := c.TitleBar()
		ui.Effect(func() { bar = b.Get() })
	}
	w := NewWindow(WindowOptions{Width: 300, Height: 200, TitleBarStyle: style, TitleBarHeight: 52, Content: ui.View(view)})
	t.Cleanup(w.Destroy)
	fw := fakeWindow(w)
	s := fw.FakeSurface()
	onMain(func() {
		w.native = &contentTitleBarWindow{Window: w.native, t: t}
		s.Frame()
	})
	if bar != (ui.TitleBar{Height: 52, Right: 138, Bottom: 52}) {
		t.Errorf("TitleBar = %+v", bar)
	}
	onMain(func() {
		// The traffic lights, 14 high, 16 below the top edge.
		fw.TitleBarRoom = platform.TitleBar{Height: 46, Left: 80, Bottom: 30}
		fw.H.TitleBarChanged()
		s.Frame()
	})
	if bar != (ui.TitleBar{Height: 46, Left: 80, Bottom: 30}) {
		t.Errorf("after a change: TitleBar = %+v", bar)
	}
	// Full screen removes the controls, and leaving it restores them.
	// Native UI must hear both changes without queuing events for a page
	// that does not exist (or asking the backend for its webview's zoom).
	for _, room := range []platform.TitleBar{{}, {Height: 46, Left: 80, Bottom: 30}} {
		onMain(func() {
			fw.TitleBarRoom = room
			fw.H.TitleBarChanged()
			s.Frame()
		})
		if bar != (ui.TitleBar{Height: float32(room.Height), Left: float32(room.Left), Right: float32(room.Right), Bottom: float32(room.Bottom)}) {
			t.Errorf("after a full screen change: TitleBar = %+v, want %+v", bar, room)
		}
	}
	w.outMu.Lock()
	queued := len(w.held) + len(w.outbox)
	w.outMu.Unlock()
	if queued != 0 || len(fw.Scripts()) != 0 {
		t.Errorf("title bar changes reached a page: %d queued events, scripts %q", queued, fw.Scripts())
	}

	// A window with its title bar has no room to keep clear of.
	contentWindow(t, view)
	if bar != (ui.TitleBar{}) {
		t.Errorf("TitleBar of a window with a title bar = %+v", bar)
	}
}

// TestContentFileDrop checks that files dropped on native UI go to the
// element that takes them, and the others to OnFileDrop, when it has
// listeners, while passive OnFileDragHover observes without accepting.
func TestContentFileDrop(t *testing.T) {
	var zone []string
	var hovered bool
	view := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).
			OnFileDragHover(func(over bool) { hovered = over }).
			Children(func() {
				ui.Box().Style(style.Width(100), style.Height(50)).OnFileDrop(func(files []string) { zone = files })
			})
	}
	w, _, s := contentWindow(t, view)
	send := func(ev platform.SurfaceEvent) (taken bool) {
		onMain(func() {
			taken = s.Send(ev)
			s.Frame()
		})
		return taken
	}
	if send(platform.SurfaceEvent{Kind: platform.FileDragOver, X: 200, Y: 150}) {
		t.Error("a window without OnFileDrop listeners took files outside of its drop zone")
	}
	if !hovered {
		t.Error("the passive observer missed the drag outside the drop zone")
	}
	if !send(platform.SurfaceEvent{Kind: platform.FileDragOver, X: 20, Y: 20}) {
		t.Error("the drop zone did not take files")
	}
	var events []*FileDropEvent
	w.OnFileDrop(func(e *FileDropEvent) { events = append(events, e) })
	if !send(platform.SurfaceEvent{Kind: platform.FileDragOver, X: 200, Y: 150}) {
		t.Error("a window with OnFileDrop listeners did not take files")
	}
	if !send(platform.SurfaceEvent{Kind: platform.FileDrop, X: 200, Y: 150, Files: []string{"/a"}}) || len(events) != 1 ||
		events[0].Paths[0] != "/a" || events[0].X != 200 || events[0].Y != 150 || zone != nil {
		t.Errorf("dropped outside of the zone: events %+v, zone %q", events, zone)
	}
	if hovered {
		t.Error("the passive observer stayed hovered after the drop")
	}
	if !send(platform.SurfaceEvent{Kind: platform.FileDrop, X: 20, Y: 20, Files: []string{"/b"}}) || len(events) != 1 || len(zone) != 1 || zone[0] != "/b" {
		t.Errorf("dropped on the zone: events %d, zone %q", len(events), zone)
	}
}

// TestContentFileDragHoverRevealsFileDrop exercises the desktop DataDragOver
// and DataDrop fallback to FileDragOver and FileDrop in WindowHandler so a
// drawer opened by OnFileDragHover stays open long enough for its OnFileDrop
// child to receive the files.
func TestContentFileDragHoverRevealsFileDrop(t *testing.T) {
	open := ui.NewSignal(false)
	var dropped []string
	view := func() {
		ui.Column().
			Style(style.Height(160), style.Dynamic(func() style.Attr {
				if open.Get() {
					return style.Width(160)
				}
				return style.Width(12)
			})).
			OnFileDragHover(open.Set).
			Children(func() {
				ui.Show(open, func() {
					ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).
						OnFileDrop(func(files []string) { dropped = append(dropped, files...) })
				})
			})
	}
	_, _, s := contentWindow(t, view)
	send := func(ev platform.SurfaceEvent) (taken bool) {
		onMain(func() {
			taken = s.Send(ev)
			s.Frame()
		})
		return taken
	}
	over := &platform.DataDragEvent{
		HasFiles: true,
		Offer:    transfer.Offer{Formats: []transfer.Format{transfer.URIList}, Operations: transfer.Copy},
	}
	if send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: 6, Y: 60, Drag: over}) {
		t.Fatal("collapsed passive observer accepted the file drag")
	}
	if !over.TrackHover || over.Operation != transfer.None || len(over.Formats) != 0 {
		t.Fatalf("collapsed drag: track=%v op=%v formats=%v", over.TrackHover, over.Operation, over.Formats)
	}
	if !onMainValue(open.Peek) {
		t.Fatal("passive hover did not open the drawer")
	}
	over2 := &platform.DataDragEvent{
		HasFiles: true,
		Offer:    transfer.Offer{Formats: []transfer.Format{transfer.URIList}, Operations: transfer.Copy},
	}
	if !send(platform.SurfaceEvent{Kind: platform.DataDragOver, X: 80, Y: 60, Drag: over2}) || over2.Operation != transfer.Copy {
		t.Fatalf("revealed drop zone did not accept files: op=%v", over2.Operation)
	}
	drop := &platform.DataDragEvent{
		HasFiles: true,
		Offer:    transfer.Offer{Formats: []transfer.Format{transfer.URIList}, Operations: transfer.Copy},
	}
	if !send(platform.SurfaceEvent{Kind: platform.DataDrop, X: 80, Y: 60, Drag: drop, Files: []string{"/tmp/example.txt"}}) {
		t.Fatal("DataDrop fallback did not deliver files to the revealed OnFileDrop target")
	}
	if len(dropped) != 1 || dropped[0] != "/tmp/example.txt" {
		t.Fatalf("dropped files %q, want [/tmp/example.txt]", dropped)
	}
	if onMainValue(open.Peek) {
		t.Fatal("drawer stayed open after file delivery")
	}
}

func TestContentTextInputTurnsOnIME(t *testing.T) {
	name := ui.NewSignal("")
	view := func() {
		ui.TextInput(name).Style(style.Position(style.Absolute), style.Left(10), style.Top(10), style.Width(200))
	}
	_, _, s := contentWindow(t, view)
	onMain(func() {
		s.Send(platform.SurfaceEvent{Kind: platform.PointerMove, X: 30, Y: 25})
		s.Send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 30, Y: 25})
		s.Send(platform.SurfaceEvent{Kind: platform.PointerUp, X: 30, Y: 25})
		s.Frame()
		s.Send(platform.SurfaceEvent{Kind: platform.TextInput, Text: "héllo"})
		s.Frame()
	})
	if got := onMainValue(name.Peek); got != "héllo" {
		t.Errorf("typed %q", got)
	}
	if on, caret := s.TextInput(); !on || caret.X < 10 || caret.H <= 0 {
		t.Errorf("text input %v at %+v", on, caret)
	}
	if c := s.Cursor(); c != platform.CursorText {
		t.Errorf("cursor %v over the input", c)
	}
}

// HideWindowButtons leaves native UI the whole title bar: the controls it
// draws itself take no room of the system's.
func TestContentHiddenWindowButtons(t *testing.T) {
	var bar ui.TitleBar
	view := func() {
		c := ui.Current()
		bar = c.TitleBar().Peek()
	}
	w := NewWindow(WindowOptions{Width: 300, Height: 200, TitleBarStyle: TitleBarHidden, HideWindowButtons: true, Content: ui.View(view)})
	t.Cleanup(w.Destroy)
	fw := fakeWindow(w)
	if !fw.Opts.HideWindowButtons {
		t.Error("the backend was not told to hide the window buttons")
	}
	s := fw.FakeSurface()
	onMain(func() {
		w.native = &contentTitleBarWindow{Window: w.native, t: t}
		s.Frame()
	})
	if bar != (ui.TitleBar{}) {
		t.Errorf("TitleBar = %+v, want none", bar)
	}
}

// The view tells the backend where it shows the maximize button, and that
// it shows none once the button goes.
func TestContentMaximizeButton(t *testing.T) {
	shown := ui.NewSignal(true)
	view := func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			ui.Spacer()
			ui.Show(shown, func() {
				ui.Box().Style(style.Width(40), style.Height(30)).Label("Maximize").OnClick(func() {}).MaximizeButton()
			})
		})
	}
	w := NewWindow(WindowOptions{Width: 300, Height: 200, TitleBarStyle: TitleBarHidden, HideWindowButtons: true, Content: ui.View(view)})
	t.Cleanup(w.Destroy)
	fw := fakeWindow(w)
	s := fw.FakeSurface()
	onMain(func() {
		w.native = &contentTitleBarWindow{Window: w.native, t: t}
		s.Frame()
	})
	if want := (platform.RectF{X: 260, Y: 0, W: 40, H: 30}); fw.MaximizeButton != want {
		t.Errorf("maximize button at %+v, want %+v", fw.MaximizeButton, want)
	}
	w.Update(func() { shown.Set(false) })
	frame(s)
	if fw.MaximizeButton != (platform.RectF{}) {
		t.Errorf("maximize button at %+v after it went", fw.MaximizeButton)
	}
}

// TestContentClosedWindowLetsItsBitmapsGo checks issue #1281: once a
// window of native UI closes, nothing of it keeps its view, the bitmaps
// its last frame drew, or that frame, though the app keeps the window, as
// apps that stay open between windows do, whether the app or the view
// closed it.
func TestContentClosedWindowLetsItsBitmapsGo(t *testing.T) {
	for _, fromView := range []bool{false, true} {
		t.Run(fmt.Sprint("fromView=", fromView), func(t *testing.T) {
			// An *image.RGBA from the origin is the bitmap's pixels as it
			// is, without a copy: a weak pointer to them tells when they go.
			src := image.NewRGBA(image.Rect(0, 0, 512, 512))
			for i := range src.Pix {
				src.Pix[i] = 0xff
			}
			pix := weak.Make(&src.Pix[0])
			st := &shotState{bitmap: ui.NewBitmap(src)}
			bitmap, state := weak.Make(st.bitmap), weak.Make(st)
			src = nil
			w, _, s := contentWindow(t, st.view)
			if p := s.Pixel(150, 100); p != [4]byte{255, 255, 255, 255} {
				t.Fatalf("the bitmap did not draw: %v", p)
			}
			if fromView {
				onMain(func() {
					st.win = w
					s.Send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 5, Y: 5, Clicks: 1})
					s.Send(platform.SurfaceEvent{Kind: platform.PointerUp, X: 5, Y: 5})
				})
			} else {
				w.Close()
			}
			if !w.IsDestroyed() {
				t.Fatal("the window did not close")
			}
			st = nil // the app lets go of its state, and keeps the window
			onMain(func() {})
			for range 3 {
				runtime.GC()
			}
			if state.Value() != nil || bitmap.Value() != nil || pix.Value() != nil {
				t.Errorf("after the window closed: view's state kept %v, bitmap kept %v, pixels kept %v",
					state.Value() != nil, bitmap.Value() != nil, pix.Value() != nil)
			}
			runtime.KeepAlive(w)
		})
	}
}

// shotState is an app's state that its view shows, a capture.
type shotState struct {
	bitmap *ui.Bitmap
	// win is the window, which a press on the capture closes.
	win *Window
}

func (st *shotState) view() {
	ui.Box().Style(style.Width(300), style.Height(200)).
		OnClick(func() { st.win.Close() }).
		Draw(func(p *ui.Painter, r ui.Rect) { p.Image(st.bitmap, r, ui.FillBox) })
}

// TestBackgroundShowsWindowsInactive checks an app `mygo dev
// -background` launched: its windows, of native UI or pages, those
// NewWindow shows and one made Hidden that the app shows itself, show
// without the focus, which would bring the app to the front, until a
// window of the app takes the focus, as the user clicks it; then as
// before.
func TestBackgroundShowsWindowsInactive(t *testing.T) {
	last := func() *fake.Window { wins := fb.Windows(); return wins[len(wins)-1] }
	show := func(content bool, title string) *fake.Window {
		var fw *fake.Window
		onMain(func() {
			opts := WindowOptions{Title: title}
			if content {
				opts.Content = ui.View(func() { ui.Text(title) })
			}
			w := NewWindow(opts)
			t.Cleanup(w.Destroy)
			fw = last()
		})
		onMain(func() {}) // the next turn shows a window of native UI
		return fw
	}
	for _, content := range []bool{true, false} {
		onMain(func() { backgroundShow = true })
		first, second := show(content, "First"), show(content, "Second")
		var shown *fake.Window
		onMain(func() {
			w := NewWindow(WindowOptions{Title: "Shown", Hidden: true})
			t.Cleanup(w.Destroy)
			shown = last()
			w.Show()
		})
		for _, fw := range []*fake.Window{first, second, shown} {
			if !fw.IsVisible() || fw.IsFocused() {
				t.Errorf("content %v: %s visible %v, focused %v; want shown without the focus", content, fw.Opts.Title, fw.IsVisible(), fw.IsFocused())
			}
		}
		// The user clicks one.
		onMain(func() { first.Focus() })
		if third := show(content, "Third"); !third.IsVisible() || !third.IsFocused() {
			t.Errorf("content %v: after a window took the focus, a new one visible %v, focused %v; want shown focused", content, third.IsVisible(), third.IsFocused())
		}
	}
}

// TestContentFirstFrameWaits checks that the window shows when its view,
// run for its first frame, waits on the main thread, handling events
// meanwhile, as Secrets.Get does: the show NewWindow left to the next turn
// runs within that frame, and must not be lost.
func TestContentFirstFrameWaits(t *testing.T) {
	runs := 0
	var fw *fake.Window
	onMain(func() {
		w := NewWindow(WindowOptions{Title: "Waits", Content: ui.View(func() {
			runs++
			// A read that returns once what the main loop queued before
			// it has run, as a keychain read of some milliseconds does.
			release := make(chan struct{})
			postMain(func() { close(release) })
			offMain(func() int { <-release; return 0 })
			ui.Text("hello")
		})})
		t.Cleanup(w.Destroy)
		fw = fakeWindow(w)
		// The system draws the first frame on NewWindow's turn.
		fw.FakeSurface().Frame()
	})
	for range 3 {
		onMain(func() {})
	}
	if runs != 1 || !fw.IsVisible() {
		t.Errorf("after a first frame that waits: the view ran %d times, visible %v", runs, fw.IsVisible())
	}
}

// TestContentFollowsPreferences checks that native UI follows the
// desktop's settings: less motion, which a drawing reads as it paints
// next, the accent the default theme takes, the scale of text, the
// pointer and hover.
func TestContentFollowsPreferences(t *testing.T) {
	var reduce bool
	var prefs ui.Preferences
	var accent style.Color
	var box ui.Element
	w, _, s := contentWindow(t, func() {
		c := ui.Current()
		box = ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, _ ui.Rect) {
			reduce, prefs, accent = p.ReduceMotion(), c.Preferences(), c.Theme().Accent
		})
	})
	t.Cleanup(func() { onMain(func() { fb.SetPreferences(platform.Preferences{}) }) })
	onMain(func() {
		fb.SetPreferences(platform.Preferences{Accent: platform.Color{R: 255, G: 128, A: 255}, ReduceMotion: true,
			AlwaysShowScrollbars: true, TextScale: 1.25,
			Pointer: platform.PointerCoarse, NoHover: true})
	})
	w.Update(func() { box.Repaint() })
	frame(s)
	if !reduce {
		t.Error("the content does not see less motion asked for")
	}
	if !prefs.AlwaysShowScrollbars || prefs.TextScale != 1.25 || accent != style.RGB(255, 128, 0) ||
		prefs.Pointer != ui.PointerCoarse || prefs.AnyPointer != ui.PointerFine || prefs.Hover() || !prefs.AnyHover() {
		t.Errorf("the content sees %+v, accent %v", prefs, accent)
	}
}

func TestContentMenuRoles(t *testing.T) {
	name := ui.NewSignal("Ada")
	view := func() {
		ui.TextInput(name).Style(style.Position(style.Absolute), style.Left(10), style.Top(10), style.Width(200))
	}
	w, fw, s := contentWindow(t, view)
	onMain(func() {
		s.Send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 30, Y: 25})
		s.Send(platform.SurfaceEvent{Kind: platform.PointerUp, X: 30, Y: 25})
		s.Frame()
		// The page roles find no page.
		for _, role := range []MenuRole{RoleReload, RoleForceReload, RoleToggleDevTools, RoleZoomIn, RoleResetZoom} {
			performRole(role, w)
		}
	})
	if fw.IsDevToolsOpened() || len(fw.Scripts()) != 0 {
		t.Errorf("page roles reached the window: devtools %v, scripts %q", fw.IsDevToolsOpened(), fw.Scripts())
	}
	// The edit roles edit the input.
	onMain(func() {
		performRole(RoleSelectAll, w)
		s.Frame()
		performRole(RoleCut, w)
		s.Frame()
	})
	if fw.IsDevToolsOpened() || len(fw.Scripts()) != 0 {
		t.Errorf("page roles reached the window: devtools %v, scripts %q", fw.IsDevToolsOpened(), fw.Scripts())
	}
	if got := onMainValue(name.Peek); got != "" {
		t.Errorf("Select All and Cut left %q", got)
	}
	if text := Clipboard.ReadText(); text != "Ada" {
		t.Errorf("the clipboard has %q", text)
	}
}

// TestContentDuplicateKeyTellsWhere checks that two elements given the
// same key log where the second was made.
func TestContentDuplicateKeyTellsWhere(t *testing.T) {
	view := func() {
		ui.Row().Key(1)
		ui.Row().Key(1)
	}
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	_, _, _ = contentWindow(t, view)
	if s := out.String(); !strings.Contains(s, "key 1") || !strings.Contains(s, "content_test.go:") {
		t.Errorf("a duplicate key logs %q", s)
	}
}

// TestContentMenuRightToLeft shows the context menu of an element laid
// out right to left right to left, and others left to right.
func TestContentMenuRightToLeft(t *testing.T) {
	view := func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Box().Style(style.Width(100), style.Height(100)).ContextMenu(func(m *ui.Menu) { m.Item("Left to right") })
			ui.Row().Direction(ui.RightToLeft).Style(style.Width(100), style.Height(100)).ContextMenu(func(m *ui.Menu) { m.Item("Right to left") })
		})
	}
	_, fw, s := contentWindow(t, view)
	for _, x := range []float64{50, 150} {
		onMain(func() {
			s.Send(platform.SurfaceEvent{Kind: platform.PointerDown, X: x, Y: 50, Button: 1})
			s.Send(platform.SurfaceEvent{Kind: platform.PointerUp, X: x, Y: 50, Button: 1})
			s.Frame()
		})
		onMain(func() {}) // the menu, posted
	}
	var got []string
	for _, p := range fb.WindowPopups(fw) {
		got = append(got, fmt.Sprintf("%s %v", p.Menu.Items[0].Label, p.Menu.RightToLeft))
	}
	if want := []string{"Left to right false", "Right to left true"}; !slices.Equal(got, want) {
		t.Errorf("the menus shown are %q, want %q", got, want)
	}
}

// TestCurrentWindow checks that CurrentWindow finds the window of the
// native UI that runs, in its view and its handlers, whichever window is
// focused, a flyout's own, and nil outside native UI and off the main
// thread (#3632).
func TestCurrentWindow(t *testing.T) {
	type seen struct{ view, click *Window }
	press := func(s *fake.Surface) {
		onMain(func() {
			s.Send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 50, Y: 30})
			s.Send(platform.SurfaceEvent{Kind: platform.PointerUp, X: 50, Y: 30})
			s.Frame()
		})
	}
	view := func(got *seen) func() {
		return func() {
			got.view = CurrentWindow()
			ui.Button("Press").Style(style.Position(style.Absolute), style.Left(10), style.Top(10), style.Width(100), style.Height(40)).
				OnClick(func() { got.click = CurrentWindow() })
		}
	}
	var a, b seen
	wa, _, sa := contentWindow(t, view(&a))
	wb, _, sb := contentWindow(t, view(&b))
	wb.Focus()
	press(sa)
	press(sb)
	if a.view != wa || a.click != wa || b.view != wb || b.click != wb {
		t.Errorf("window a saw %p, %p, want %p; window b saw %p, %p, want %p", a.view, a.click, wa, b.view, b.click, wb)
	}

	var f seen
	fl, fw := testFlyout(t, FlyoutOptions{Parent: wa, Width: 150, Height: 100, Content: ui.View(view(&f))})
	onMain(func() {})
	frame(fw.FakeSurface())
	press(fw.FakeSurface())
	if f.view != fl || f.click != fl {
		t.Errorf("the flyout saw %p, %p, want %p", f.view, f.click, fl)
	}

	var outside *Window
	onMain(func() { outside = CurrentWindow() })
	if outside != nil || CurrentWindow() != nil {
		t.Errorf("outside native UI: %p on the main thread, %p off it", outside, CurrentWindow())
	}
}
