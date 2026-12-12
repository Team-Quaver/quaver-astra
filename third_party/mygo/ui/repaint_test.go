package ui

import (
	"bytes"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// A drawing asking for the next frame paints again in each, where the
// frame's time puts what it draws, without running the view.
func TestRepaintFrames(t *testing.T) {
	blue := style.RGB(0, 0, 255)
	draws, views := 0, 0
	var drawn time.Time
	var c *Context
	tt := NewTester(func() {
		views++
		c = cur()
		Box().Style(style.Width(100), style.Height(20)).Draw(func(p *Painter, r Rect) {
			// A bar moving a DIP a millisecond.
			draws++
			drawn = p.Now()
			p.AnimationFrame()
			p.Fill(Rect{r.X + float32(p.Now().UnixMilli()%50), r.Y, 2, r.H}, blue, 0)
		})
	}, 200, 100)
	at := func(x int) bool {
		r, g, b, _ := tt.Image().At(x, 10).RGBA()
		return r == 0 && g == 0 && b == 0xffff
	}
	for i := range 2 {
		n := draws
		tt.Advance(8 * time.Millisecond)
		x := int(drawn.UnixMilli() % 50)
		if views != 1 || !tt.FrameRequested() || draws != n+1 || !drawn.Equal(c.Now()) || !at(x) || x >= 8 && at(x-8) {
			t.Fatalf("frame %d: views %d, asked for another %v, painted %d times, bar at %d: %v", i, views, tt.FrameRequested(), draws-n, x, at(x))
		}
	}
}

// A drawing scrolled out of view is not painted, nor asks for frames.
func TestRepaintOnlyInView(t *testing.T) {
	draws := 0
	tt := NewTester(func() {
		ScrollView().Style(style.Height(100)).Children(func() {
			Box().Style(style.Height(300), style.NoShrink(true))
			Box().Style(style.Width(100), style.Height(20), style.NoShrink(true)).Draw(func(p *Painter, r Rect) {
				draws++
				p.AnimationFrame()
			})
		})
	}, 200, 100)
	tt.Frame()
	if draws != 0 || tt.FrameRequested() {
		t.Errorf("out of view: painted %d times, asks for a frame %v", draws, tt.FrameRequested())
	}
}

// RepaintAfter paints again when its time comes, asking for no frame
// before; an event asking for no frame leaves it due.
func TestPainterAfter(t *testing.T) {
	draws := 0
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(20)).Draw(func(p *Painter, r Rect) {
			draws++
			p.RepaintAfter(30 * time.Millisecond)
		})
	}, 200, 100)
	if tt.FrameRequested() || tt.Timers() == 0 {
		t.Fatalf("asks for a frame now %v, with %d timers", tt.FrameRequested(), tt.Timers())
	}
	n := draws
	tt.Advance(4 * time.Millisecond) // 20 ms on
	if draws != n {
		t.Fatal("painted before it is due")
	}
	tt.Advance(0) // 36 ms on
	if draws != n+1 || tt.FrameRequested() {
		t.Fatalf("once due: painted %d times, asks for a frame now %v", draws-n, tt.FrameRequested())
	}
	n = draws
	tt.MoveTo(Point{50, 10})
	tt.Advance(20 * time.Millisecond)
	if draws != n+1 {
		t.Errorf("due after the pointer moved: painted %d times", draws-n)
	}
}

// A spinner paints again for its next spoke without asking for frames
// between; a progress bar of unknown length moves as soon as the display
// can show it.
func TestIndicatorsRepaint(t *testing.T) {
	value := NewSignal(0.0)
	tt := NewTester(func() {
		Column().Style(style.Gap(10), style.Padding(10)).Children(func() {
			Spinner()
			ProgressBar(value).Style(style.Width(100))
		})
	}, 200, 100)
	if tt.FrameRequested() {
		t.Error("the spinner alone asks for frames")
	}
	if d, ok := tt.NextTimer(); !ok || d > 75*time.Millisecond {
		t.Errorf("the spinner's next spoke in %v (%v)", d, ok)
	}
	value.Set(-1)
	tt.Frame()
	if !tt.FrameRequested() {
		t.Error("a moving progress bar asks for no frame")
	}
	before := tt.Image()
	tt.Advance(400 * time.Millisecond)
	if bytes.Equal(before.Pix, tt.Image().Pix) {
		t.Error("400 ms later, the frame shows the same")
	}
}

// The window gaining or losing the keyboard focus paints only what
// reads it, as a focused text input does for its caret.
func TestFocusChangeFrames(t *testing.T) {
	input := NewSignal(false)
	text := NewSignal("")
	tt := NewTester(func() {
		Text("Hello")
		Show(input.Get, func() { TextInputBase(text).Style(style.Width(100)).Label("name").AutoFocus() })
	}, 200, 100)
	for _, focused := range []bool{false, true} {
		tt.SetFocused(focused)
		if tt.FrameRequested() {
			t.Errorf("focused %v, nothing reading it: asked for a frame", focused)
		}
	}
	input.Set(true)
	tt.Frame()
	tt.Frame()
	for _, focused := range []bool{false, true} {
		paints := tt.Stats().Frames
		tt.SetFocused(focused)
		tt.Frame()
		if tt.Stats().Frames == paints {
			t.Errorf("focused %v, with a focused text input: no frame", focused)
		}
	}
}

// A frame for input, as the pointer coming onto an element with a Hover
// style, does not wait for the lower rate a drawing that moves slowly
// told the display: it is told the display's rate at once, and the
// drawing's again once it painted again.
func TestAnimationFrameRateInput(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(20)).Draw(func(p *Painter, r Rect) { p.AnimationFrameRate(8) })
		Box().Style(style.Width(100), style.Height(20), style.Hover(style.Background(style.RGB(0, 0, 0))))
	}, 200, 100)
	tt.h.hz = 120
	tt.e.markAll(dirtyPaint)
	tt.Frame()
	tt.Frame()
	if tt.h.frameRate != 8 {
		t.Fatalf("pacing at 8 frames a second: told the surface %v", tt.h.frameRate)
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 50, Y: 30})
	if tt.h.frameRate != 0 || !tt.FrameRequested() {
		t.Errorf("the pointer came onto an element with a Hover style: told %v, a frame asked %v, want 0 and true", tt.h.frameRate, tt.FrameRequested())
	}
	tt.Advance(125 * time.Millisecond)
	if tt.h.frameRate != 8 {
		t.Errorf("once the drawing painted again: told the surface %v frames a second, want 8 again", tt.h.frameRate)
	}
}

// Keys typed into a text input while a drawing paints at a low rate
// (#3000) each have a frame at the display's rate, even with the
// drawing's next frame already asked for: what the keys ask for does not
// wait for the display's next refresh at the lower rate.
func TestAnimationFrameRateTyping(t *testing.T) {
	text := NewSignal("")
	tt := NewTester(func() {
		Box().Style(style.Width(16), style.Height(16)).Draw(func(p *Painter, r Rect) { p.AnimationFrameRate(5) })
		TextInput(text).Label("Name")
	}, 300, 100)
	tt.h.hz = 60
	tt.e.markAll(dirtyPaint)
	tt.Frame()
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	for i, k := range "hello" {
		tt.Advance(190 * time.Millisecond) // the drawing's timer asked for its frame
		if tt.h.frameRate != 5 {
			t.Fatalf("key %d: pacing at 5 frames a second: told the surface %v", i, tt.h.frameRate)
		}
		tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: string(k)})
		if tt.h.frameRate != 0 || !tt.FrameRequested() {
			t.Fatalf("key %d typed: told the surface %v, a frame asked %v, want 0 and true", i, tt.h.frameRate, tt.FrameRequested())
		}
		tt.Frame()
	}
	if got := text.Get(); got != "hello" {
		t.Errorf("typed %q, want hello", got)
	}
}

// A wheel's glide in a scroll view has the display refresh at its own
// rate while it moves, though a drawing beside it paints at a low rate
// (#3000), which it is told again once the glide ends.
func TestAnimationFrameRateWheelGlide(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(16), style.Height(16)).Draw(func(p *Painter, r Rect) { p.AnimationFrameRate(5) })
			ScrollView().Style(style.Width(200), style.Height(200)).Children(func() {
				Column().Style(style.Height(1000))
			})
		})
	}, 400, 400)
	tt.h.hz = 60
	tt.e.markAll(dirtyPaint)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if tt.h.frameRate != 5 {
		t.Fatalf("pacing at 5 frames a second: told the surface %v", tt.h.frameRate)
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, DY: 300})
	if tt.h.frameRate != 0 || !tt.FrameRequested() {
		t.Errorf("the wheel turned: told the surface %v, a frame asked %v, want 0 and true", tt.h.frameRate, tt.FrameRequested())
	}
	tt.Frame()
	if len(tt.e.wheels) == 0 {
		t.Fatal("the wheel's lines did not glide")
	}
	for i := 0; len(tt.e.wheels) > 0; i++ {
		if tt.h.frameRate != 0 {
			t.Fatalf("frame %d of the wheel's glide: told the surface %v frames a second, want the display's (0)", i, tt.h.frameRate)
		}
		if i > 120 {
			t.Fatal("the glide did not end")
		}
		tt.Frame()
	}
	tt.Advance(250 * time.Millisecond)
	if tt.h.frameRate != 5 {
		t.Errorf("after the glide: told the surface %v frames a second, want 5 again", tt.h.frameRate)
	}
}

// partsView is a window of elements painting what does not move, and of
// drawings that move: under a rounded clip that scrolls, at half opacity,
// scaled, one over another painted after it, in a Draw and a DrawOver
// callback. statics counts the calls of the callbacks that do not move.
func partsView(statics, beside *int) func() {
	red, blue, green := style.RGB(220, 40, 40), style.RGB(37, 99, 235), style.RGB(20, 160, 60)
	static := func(p *Painter, r Rect) {
		*statics++
		p.Fill(Rect{r.X + 2, r.Y + 2, r.W - 4, r.H - 4}, green, 4)
	}
	// Beside a moving drawing of the same element, which paints again
	// whole.
	besideMoving := func(p *Painter, r Rect) {
		*beside++
		p.Fill(Rect{r.X + 2, r.Y + 2, r.W - 4, r.H - 4}, green, 4)
	}
	moving := func(p *Painter, r Rect) {
		ms := float32(p.Now().UnixMilli() % 40)
		p.AnimationFrame()
		p.Fill(Rect{r.X + ms, r.Y, 6, r.H}, blue, 3)
		p.Border(Rect{r.X + 40 - ms, r.Y + 2, 16, 16}, red, 1, 8)
	}
	return func() {
		Column().Style(style.Background(style.RGB(250, 250, 250)), style.Padding(4), style.Align(style.Start)).Children(func() {
			Box().Style(style.Width(120), style.Height(20)).Draw(static)
			ScrollView().Style(style.Height(40), style.Radius(10)).Children(func() {
				Box().Style(style.Width(120), style.Height(24), style.NoShrink(true)).Draw(moving)
				Box().Style(style.Width(120), style.Height(24), style.NoShrink(true)).Draw(static)
				Text("ab").Style(style.FontSize(10))
			})
			Row().Children(func() {
				Box().Style(style.Width(60), style.Height(20), style.Opacity(0.5), style.Background(red)).Draw(moving).DrawOver(besideMoving)
				Box().Style(style.Width(60), style.Height(20), style.Pose(style.Transform{ScaleX: 0.8, ScaleY: 1.2})).Draw(besideMoving).DrawOver(func(p *Painter, r Rect) {
					p.RepaintAfter(16 * time.Millisecond)
					p.Fill(Rect{r.X + float32(p.Now().UnixMilli()%30), r.Y, 4, 4}, red, 0)
				})
			})
			Box().Style(style.Width(120), style.Height(20), style.Margin(-30, 0, 0, 0)).Draw(static) // over the row
		})
	}
}

// wholeImage paints tt's window whole, and returns what it shows.
func wholeImage(tt *Tester) *image.RGBA {
	tt.e.markAll(dirtyPaint)
	tt.e.frame(tt.now)
	return tt.Image()
}

// Frames painting again only the drawings that move paint what painting
// the window whole does, without calling the callbacks of the elements
// that do not move (an element paints again whole, its other callbacks
// with the one that moves).
func TestRepaintPartsMatchWhole(t *testing.T) {
	var statics, beside, wholeStatics, wholeBeside int
	parts := NewTester(partsView(&statics, &beside), 200, 100)
	whole := NewTester(partsView(&wholeStatics, &wholeBeside), 200, 100)
	n := statics
	for i := range 12 {
		d := time.Duration(5+i*3) * time.Millisecond
		parts.Advance(d)
		whole.now = whole.now.Add(d + 16*time.Millisecond)
		whole.h.clock = whole.now
		if !bytes.Equal(parts.Image().Pix, wholeImage(whole).Pix) {
			t.Fatalf("frame %d: painted in parts differs from painted whole", i)
		}
	}
	if statics != n {
		t.Errorf("the drawings that do not move were painted %d times again", statics-n)
	}
}

// A window shows the same text after another window made room in the
// glyph atlases they share: its text painted again in parts kept the
// places its glyphs had before, which then held the other window's
// glyphs and masks, as black boxes where text was.
func TestRepaintPartsAfterAtlasMoved(t *testing.T) {
	// The windows share a text system of their own, as cold as a new
	// app's, whatever tests drew in the shared one before.
	sys := text.New()
	a := testerOn(sys, func() {
		Text("Hello, world").Style(style.FontSize(20))
		Box().Style(style.Width(20), style.Height(20)).Draw(func(p *Painter, r Rect) { p.AnimationFrame() })
	}, 200, 100)
	a.Frame()
	want := bytes.Clone(a.Image().Pix)
	// Latin letters at many sizes, which every system's fonts have: CJK
	// glyphs would all be the one missing glyph without a CJK font, as on
	// CI's Linux.
	var latin []rune
	for r := '!'; r <= '~'; r++ {
		latin = append(latin, r)
	}
	testerOn(sys, func() {
		for size := 24; size <= 120; size += 2 {
			Text(string(latin)).Style(style.FontSize(float32(size)), style.Width(8000))
		}
	}, 8000, 100)
	// In the mask atlas, or the color one, which holds subpixel glyphs
	// (ClearType).
	if !a.e.atlasesMoved() {
		t.Fatal("the other window made no room in the atlases")
	}
	a.Frame()
	if !bytes.Equal(a.Image().Pix, want) {
		t.Error("the window's text changed after another window made room in the atlas")
	}
}

// A window shows the same shape after another window drew a shape of its
// own for the first time, in the room of the atlas that masks lasting a
// frame alone took.
func TestRepaintPartsAfterTransientMasks(t *testing.T) {
	show := false
	var el Element
	a := NewTester(func() {
		el = Box().Style(style.Width(200), style.Height(50), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			if !show {
				return
			}
			var tri Path
			tri.MoveTo(r.X+13, r.Y+7).LineTo(r.X+41, r.Y+29).LineTo(r.X+9, r.Y+43).Close()
			p.FillPath(&tri, style.RGB(0, 0, 0))
		})
		Box().Style(style.Width(20), style.Height(20)).Draw(func(p *Painter, r Rect) { p.AnimationFrame() })
	}, 200, 100)
	show = true
	el.Repaint()
	a.Frame()
	want := bytes.Clone(a.Image().Pix)
	b := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100)).Draw(func(p *Painter, r Rect) {
			var square Path
			square.MoveTo(r.X+3, r.Y+3).LineTo(r.X+67, r.Y+3).LineTo(r.X+67, r.Y+71).LineTo(r.X+3, r.Y+71).Close()
			p.FillPath(&square, style.RGB(0, 0, 0))
		})
	}, 200, 100)
	b.Frame()
	for range 3 {
		a.Frame()
		if !bytes.Equal(a.Image().Pix, want) {
			t.Fatal("the window's shape changed after another window drew its own")
		}
	}
}

// A text's content changing beside a drawing that moves paints as the
// window painted whole does through the transition.
func TestRepaintPartsContentTransition(t *testing.T) {
	label := NewSignal("Connect")
	view := func() {
		Column().Style(style.Background(style.RGB(250, 250, 250)), style.Align(style.Start)).Children(func() {
			Text(label).Style(style.FontSize(20)).ContentTransition(ContentTransition{Animation: Animation{Duration: 100 * time.Millisecond, Ease: Linear}})
			Box().Style(style.Width(120), style.Height(20)).Draw(func(p *Painter, r Rect) {
				p.AnimationFrame()
				p.Fill(Rect{r.X + float32(p.Now().UnixMilli()%50), r.Y, 6, r.H}, style.RGB(0, 0, 255), 0)
			})
		})
	}
	parts := NewTester(view, 200, 100)
	whole := NewTester(view, 200, 100)
	label.Set("Disconnect")
	for i := range 10 {
		parts.Frame()
		whole.now = whole.now.Add(16 * time.Millisecond)
		whole.h.clock = whole.now
		if !bytes.Equal(parts.Image().Pix, wholeImage(whole).Pix) {
			t.Fatalf("frame %d, %v into the transition: painted in parts differs from painted whole", i, time.Duration(i+1)*16*time.Millisecond)
		}
	}
}

// testerOn is NewTester with the window's text system sys.
func testerOn(sys *text.System, view func(), width, height float32) *Tester {
	watchGraph()
	h := &testHost{native: true}
	e := newEngine(h)
	e.text = sys
	e.setSize(width, height, e.scale)
	t := &Tester{e: e, h: h, now: time.Unix(1_000_000, 0), from: len(untrackedReads), writesFrom: len(ownedWrites), staticFrom: len(staticEffects)}
	h.clock = t.now
	e.mount(view)
	t.Frame()
	return t
}
