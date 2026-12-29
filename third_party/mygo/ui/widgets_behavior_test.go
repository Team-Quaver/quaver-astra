package ui

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Typing that swaps the options for as many others highlights the first
// of the new ones, which Enter chooses.
func TestComboboxSameCountFilter(t *testing.T) {
	sel := NewSignal("")
	opts := []string{"ax", "ay", "az", "bx", "by", "bz"}
	tt := NewTester(func() {
		Combobox(sel, opts).Label("Pick")
	}, 400, 400)
	tt.Focus("Pick")
	tt.Type("a")
	tt.Frame()
	tt.Key(Cmd, KeyA)
	tt.Type("b")
	tt.Frame()
	tt.Key(0, KeyEnter)
	if sel.Peek() != "bx" {
		t.Errorf("Enter chose %q, want bx", sel.Peek())
	}
}

// A bitmap that never changes forgets the Images showing it as they go.
func TestStaticBitmapForgetsImages(t *testing.T) {
	bmp := NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	on := NewSignal(true)
	tt := NewTester(func() {
		Show(on, func() { Image(bmp) })
	}, 100, 100)
	for range 3 {
		on.Set(false)
		tt.Frame()
		on.Set(true)
		tt.Frame()
	}
	if len(bmp.views) != 1 {
		t.Errorf("the bitmap holds %d views, want 1", len(bmp.views))
	}
	on.Set(false)
	if len(bmp.views) != 0 {
		t.Errorf("the bitmap holds %d views with none shown", len(bmp.views))
	}
}

// A page replaced slides away as the new one comes, and the window keeps
// no inert root of a page gone.
func TestRouterReplaceSlides(t *testing.T) {
	r := NewRouter("/a")
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/a"):
				Text("Page a")
			case rt.Match("/a/b"):
				Text("Page b")
			}
		})
	}, 400, 300)
	r.Replace("/a/b")
	tt.Frame()
	if !tt.HasText("Page a") || !tt.HasText("Page b") {
		t.Errorf("mid-way, %q: the page replaced does not slide away", tt.Texts())
	}
	for _, id := range tt.e.inertRoots {
		if tt.e.n(id).flags&flagRemoved != 0 {
			t.Errorf("inert root %d is gone", id)
		}
	}
	tt.Advance(2 * time.Second)
	if tt.HasText("Page a") || len(tt.e.inertRoots) != 0 {
		t.Errorf("settled: %q, inert roots %v", tt.Texts(), tt.e.inertRoots)
	}
}

// Items a menu's popup makes after it opened, as a Show's, choose and
// close it as the others do, take their place among the keys' stops,
// and go from them as they go.
func TestMenuBaseDynamicItems(t *testing.T) {
	open := NewSignal(false)
	late := NewSignal(false)
	var did []string
	var m *MenuParts
	tt := NewTester(func() {
		m = MenuBase(open)
		m.Trigger.Label("Actions").Children(func() { Text("Actions") })
		m.Popup(func(panel Element) {
			m.Item().Label("First").OnClick(func() { did = append(did, "First") }).Children(func() { Text("First") })
			Show(late, func() {
				m.Item().Label("Late").OnClick(func() { did = append(did, "Late") }).Children(func() { Text("Late") })
			})
			m.Item().Label("Last").OnClick(func() { did = append(did, "Last") }).Children(func() { Text("Last") })
		})
	}, 400, 400)
	open.Set(true)
	tt.Frame()
	late.Set(true)
	tt.Frame()
	tt.Focus("First")
	tt.Key(0, KeyDown)
	if !tt.Focused("Late") {
		t.Error("Down from First does not reach Late")
	}
	tt.Key(0, KeyEnter)
	tt.Frame()
	if len(did) != 1 || did[0] != "Late" || open.Peek() {
		t.Errorf("chose %v, open %v: want Late, closed", did, open.Peek())
	}
	open.Set(true)
	tt.Frame()
	late.Set(true)
	tt.Frame()
	late.Set(false)
	tt.Frame()
	if n := len(m.p.items); n != 2 {
		t.Errorf("%d items after Late went, want 2", n)
	}
}

// A theme's colors may name others, of the palette or LightDark pairs,
// which resolve to what they name; a cycle resolves to nothing.
func TestThemeResolvesTokensInFields(t *testing.T) {
	th := LightTheme()
	th.Surface = style.LightDark(style.RGB(1, 2, 3), style.RGB(4, 5, 6))
	th.SurfaceHover = style.Palette.Accent
	th.Border = style.Palette.Border
	if c := th.Resolve(style.Palette.Surface); c != style.RGB(1, 2, 3) {
		t.Errorf("Surface resolves to %v", c)
	}
	if c := th.Resolve(style.Palette.SurfaceHover); c != th.Accent {
		t.Errorf("SurfaceHover resolves to %v, want %v", c, th.Accent)
	}
	if c := th.Resolve(style.Palette.Border); c.IsSet() {
		t.Errorf("a cycle resolves to %v", c)
	}
}

// A text input's placeholder names it until it changes, read-only tells
// assistive technology as it changes, and a composition the focus left
// leaves no step of the history open.
func TestTextEditPlaceholderReadOnlyBlur(t *testing.T) {
	text := NewSignal("")
	ro := NewSignal(false)
	var in *TextInputElement
	tt := NewTester(func() {
		in = TextInput(text).Placeholder("Old").Placeholder("New").ReadOnly(ro)
		Button("Other")
	}, 300, 200)
	info, ok := tt.AccessByRole(RoleTextField, "New")
	if !ok {
		t.Fatalf("no field named New: %v", tt.AccessAll())
	}
	ro.Set(true)
	tt.Frame()
	if info, _ = tt.AccessByRole(RoleTextField, "New"); !info.ReadOnly {
		t.Error("read-only does not reach assistive technology")
	}
	ro.Set(false)
	tt.Frame()
	// A composition replacing the text, through the platform's client,
	// committed as the focus goes.
	text.Set("ab")
	tt.Focus("New")
	in.ed.setSelection(0, 2)
	in.ed.SetMarkedText(nil, "n", TextInputRange{Start: 1, End: 1})
	tt.Frame()
	tt.Focus("Other")
	tt.Focus("New")
	in.ed.ReplaceText(nil, "x")
	tt.Frame()
	tt.Command("undo")
	if text.Peek() != "n" {
		t.Errorf("undo left %q: what was typed after the composition joined its step", text.Peek())
	}
	tt.Command("undo")
	if text.Peek() != "ab" {
		t.Errorf("undo of the composition left %q, want the text it replaced", text.Peek())
	}
}

// Space chooses a drawn menu's item once typing an item's label paused,
// and an Open set with nothing to show goes back to false.
func TestMenuSpaceAfterTypeAheadAndEmptyOpen(t *testing.T) {
	var did []string
	open := NewSignal(false)
	tt := NewTester(func() {
		PopoverMenuButton("Actions", func(m *Menu) {
			m.Item("Copy").OnClick(func() { did = append(did, "Copy") })
			m.Item("Cut").OnClick(func() { did = append(did, "Cut") })
		})
		PopoverMenuButton("Empty", func(*Menu) {}, PopoverMenuButtonOptions{Open: open})
	}, 400, 400)
	tt.Focus("Actions")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyC)
	tt.Advance(2 * time.Second)
	tt.Key(0, KeySpace)
	if len(did) != 1 {
		t.Errorf("Space after a pause chose %v", did)
	}
	open.Set(true)
	tt.Frame()
	if open.Peek() {
		t.Error("an empty menu's Open stays true")
	}
}

// The focus in one toast stops the toasts' time while another closes.
func TestToastFocusOutlivesAnotherClosing(t *testing.T) {
	var ctx *Context
	tt := NewTester(func() { ctx = cur(); Button("Main") }, 400, 300)
	ctx.AddToast(Toast{ID: "a", Title: "a", Action: "Undo a", Timeout: 10 * time.Second})
	ctx.AddToast(Toast{ID: "b", Title: "b", Action: "Undo b", Timeout: 2 * time.Second})
	tt.Frame()
	tt.Focus("Undo a")
	tt.Advance(time.Second)
	ctx.CloseToast("b")
	tt.Advance(30 * time.Second)
	if !tt.HasText("a") {
		t.Error("toast a went while the focus was on its button")
	}
}

// A Popover keeps the EdgeMargin given with no Offset.
func TestPopoverKeepsEdgeMargin(t *testing.T) {
	open := NewSignal(true)
	var panelEl Element
	panelAt := func(margin float32) Rect {
		tt := NewTester(func() {
			Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
				a := Button("Anchor")
				Popover(a, open, func(panel Element) {
					panelEl = panel
					Box().Style(style.Width(200), style.Height(20))
				}, Placement{EdgeMargin: margin})
			})
		}, 400, 300)
		tt.Frame()
		return panelEl.Bounds()
	}
	r := panelAt(30)
	if r.X+r.W > 400-30+0.5 {
		t.Errorf("the panel at %v ends within 30 DIPs of the window's edge", r)
	}
}

// Right to left, a split's handle goes where its divider is as the size
// changes, with no frame after to move it there.
func TestSplitGripRightToLeft(t *testing.T) {
	size := NewSignal[float32](100)
	var sp *SplitElement
	tt := NewTester(func() {
		sp = Split(size, func() { Text("A") }, func() { Text("B") })
		sp.Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 400, 200)
	tt.SetDirection(RightToLeft)
	tt.Frame()
	size.Set(150)
	tt.Frame()
	if tt.FrameRequested() {
		t.Error("the frame after the size changed asked for another")
	}
	e, s := tt.e, sp.s
	div := e.absRect(s.div)
	for _, x := range []float32{div.X - 2, div.X + div.W/2, div.X + div.W + 2} {
		if h := e.hit(Point{x, 100}); h != s.grip {
			t.Errorf("at %v, beside the divider at %v, the pointer finds %v, not the handle", x, div, h)
		}
	}
}

// Draggable: an offset OnDragEnd sets wins, one the app sets as the
// element flies keeps its speed, and unmounted mid-drag it says it no
// longer drags.
func TestDraggableEndOrderVelocityUnmount(t *testing.T) {
	offset := NewSignal(Point{})
	clicks := 0
	tt := dragTester(offset, DraggableOptions{OnDragEnd: func(Point) { offset.Set(Point{}) }}, &clicks)
	tt.PressButton(Point{25, 25}, 0, 1)
	tt.MoveTo(Point{40, 25})
	tt.MoveTo(Point{75, 25})
	tt.Advance(200 * time.Millisecond)
	tt.ReleaseButton(Point{75, 25}, 0)
	tt.Advance(2 * time.Second)
	if offset.Peek() != (Point{}) {
		t.Errorf("OnDragEnd set the offset to 0, it is %v", offset.Peek())
	}

	offset2 := NewSignal(Point{})
	tt2 := dragTester(offset2, DraggableOptions{Snap: Nearest(Point{}, Point{X: 300})}, &clicks)
	tt2.PressButton(Point{25, 25}, 0, 1)
	for x := float32(30); x <= 120; x += 15 {
		tt2.MoveTo(Point{x, 25})
	}
	tt2.ReleaseButton(Point{120, 25}, 0)
	card := tt2.find("card")
	tr := tt2.e.ext[card].more.motion.tracks[propDrag]
	if tr == nil || tr.velocity[0] == 0 {
		t.Fatal("no throw to follow")
	}
	offset2.Set(Point{200, 0})
	if tr = tt2.e.ext[card].more.motion.tracks[propDrag]; tr == nil || tr.velocity[0] == 0 {
		t.Error("an offset set as it flies stopped it dead")
	}

	on := NewSignal(true)
	dragging := NewSignal(false)
	tt3 := NewTester(func() {
		Show(on, func() {
			Box().Label("card").Style(style.Width(50), style.Height(50)).Draggable(NewSignal(Point{}), DraggableOptions{Dragging: dragging})
		})
	}, 400, 200)
	tt3.PressButton(Point{25, 25}, 0, 1)
	tt3.MoveTo(Point{60, 25})
	if !dragging.Peek() {
		t.Fatal("not dragging")
	}
	on.Set(false)
	tt3.Frame()
	if dragging.Peek() {
		t.Error("unmounted mid-drag, Dragging stays true")
	}
}

// Sliders: assistive technology's increment raises the value right to
// left too; Page Up and Down move by a fifth; a button but the primary
// one sets nothing; SliderBase reads its keys right to left and leaves
// those with modifiers; a range's knob snaps within the other.
func TestSliderKeysButtonsAndRTL(t *testing.T) {
	v := NewSignal(50.0)
	b := NewSignal(50.0)
	low, high := NewSignal(0.0), NewSignal(13.0)
	tt := NewTester(func() {
		StepSlider(v, 0, 100, 1).Label("Level").Style(style.Width(200))
		SliderBase(b, 0, 100).Label("Base").Style(style.Width(200), style.Height(20))
		RangeSlider(low, high, 0, 100, 5).Style(style.Width(200))
	}, 400, 300)
	tt.SetDirection(RightToLeft)
	tree := accessOn(tt)
	level := accessNode(t, tree, RoleSlider, "Level")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: level.ID, Action: platform.AccessIncrement})
	if v.Peek() != 51 {
		t.Errorf("incremented right to left, the value is %v", v.Peek())
	}
	tt.Key(0, KeyPageUp)
	if v.Peek() != 71 {
		t.Errorf("Page Up made it %v, want 71", v.Peek())
	}
	r, _ := tt.Find("Level")
	tt.PressButton(Point{r.X + 20, r.Y + 10}, 1, 1)
	tt.ReleaseButton(Point{r.X + 20, r.Y + 10}, 1)
	if v.Peek() != 71 {
		t.Errorf("a secondary press set it to %v", v.Peek())
	}
	tt.Focus("Base")
	tt.Key(0, KeyRight)
	if b.Peek() != 49 {
		t.Errorf("Right, right to left, made SliderBase %v, want 49", b.Peek())
	}
	tt.Key(Cmd, KeyRight)
	if b.Peek() != 49 {
		t.Errorf("Cmd-Right moved SliderBase to %v", b.Peek())
	}
	tt.Focus("minimum")
	tt.Key(0, KeyEnd)
	if low.Peek() > high.Peek() {
		t.Errorf("the low knob went to %v, past the high one at %v", low.Peek(), high.Peek())
	}
}
