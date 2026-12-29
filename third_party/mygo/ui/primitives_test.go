package ui

import (
	"fmt"
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/vec"
	"github.com/egoist/mygo/style"
)

// Elements of an app's own take the roles, levels, states, values and
// ranges it gives them, and a menu's active descendant has the focus.
func TestAccessStatesOfYourOwn(t *testing.T) {
	mixed := NewSignal(CheckMixed)
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Text("Settings").Role(RoleHeading).Level(2)
			CheckboxStateBase(mixed).Style(style.Width(20), style.Height(20)).Label("All")
			Box().Style(style.Width(20), style.Height(20)).Focusable().Role(RolePopUpButton).Label("Date").Expanded(true).Value("May 4")
			Box().Style(style.Width(80), style.Height(20)).Focusable().Role(RoleSlider).Label("Rating").Range(0, 5, 3.0)
			menu := Column().Focusable().Role(RoleMenu).Label("Edit").AutoFocus()
			menu.Children(func() {
				Text("Cut").Role(RoleMenuItem)
				bold := Text("Bold").Role(RoleMenuItemCheckBox).Checked(true)
				Text("Left").Role(RoleMenuItemRadio).Checked(false)
				menu.ActiveDescendant(bold)
			})
		})
	}, 300, 300)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tree := tt.accessTree()
	if h := accessNode(t, tree, RoleHeading, "Settings"); h.Level != 2 {
		t.Errorf("heading level %d", h.Level)
	}
	if all := accessNode(t, tree, RoleCheckBox, "All"); all.States&platform.AccessMixed == 0 {
		t.Errorf("the check box is not mixed: %b", all.States)
	}
	if date := accessNode(t, tree, RolePopUpButton, "Date"); date.States&platform.AccessExpanded == 0 || date.Value != "May 4" {
		t.Errorf("pop-up button: %+v", date)
	}
	if r := accessNode(t, tree, RoleSlider, "Rating"); r.Min != 0 || r.Max != 5 || r.Now != 3 {
		t.Errorf("slider range %v..%v at %v", r.Min, r.Max, r.Now)
	}
	menu := accessNode(t, tree, RoleMenu, "Edit")
	accessNode(t, tree, RoleMenuItem, "Cut")
	bold := accessNode(t, tree, RoleMenuItemCheckBox, "Bold")
	left := accessNode(t, tree, RoleMenuItemRadio, "Left")
	if bold.States&platform.AccessChecked == 0 || left.States&platform.AccessChecked != 0 {
		t.Errorf("menu items checked: bold %b, left %b", bold.States, left.States)
	}
	// A menu holds its items, which are not folded into its name.
	if bold.Parent < 0 || tree.Nodes[bold.Parent].ID != menu.ID {
		t.Error("the item is not inside the menu")
	}
	if tree.Focus != bold.ID {
		t.Errorf("the focus is on %d, not on the active descendant %d", tree.Focus, bold.ID)
	}
}

// A region busy loading says so, and the items of a landmark which is
// current; loaded, the region has nothing of its own to say.
func TestBusyAndCurrent(t *testing.T) {
	loading := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Column().Busy(loading).Children(func() {
				Text("Inbox")
			})
			Row().Role(RoleNavigation).Label("Steps").Children(func() {
				Text("Cart")
				Text("Payment").Current(CurrentStep)
				Text("Today").Current(CurrentDate)
			})
		})
	}, 400, 300)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tree := tt.accessTree()
	inbox := accessNode(t, tree, RoleText, "Inbox")
	if inbox.Parent < 0 || tree.Nodes[inbox.Parent].Role != platform.RoleGroup || tree.Nodes[inbox.Parent].States&platform.AccessBusy == 0 {
		t.Fatalf("the text is not in a busy group: %+v", inbox)
	}
	region := tree.Nodes[inbox.Parent].ID
	steps := accessNode(t, tree, RoleNavigation, "Steps")
	for _, c := range []struct {
		label string
		want  platform.AccessCurrent
	}{{"Cart", platform.CurrentNone}, {"Payment", platform.CurrentStep}, {"Today", platform.CurrentDate}} {
		n := accessNode(t, tree, RoleText, c.label)
		if n.Current != c.want {
			t.Errorf("%s: current %v, want %v", c.label, n.Current, c.want)
		}
		if n.Parent < 0 || tree.Nodes[n.Parent].ID != steps.ID {
			t.Errorf("%s is not in the landmark", c.label)
		}
	}
	loading.Set(false)
	tt.Frame()
	tree = tt.accessTree()
	for _, n := range tree.Nodes {
		if n.ID == region || n.States&platform.AccessBusy != 0 {
			t.Errorf("still busy: %+v", n)
		}
	}
	if inbox := accessNode(t, tree, RoleText, "Inbox"); inbox.Parent >= 0 && tree.Nodes[inbox.Parent].Role == platform.RoleGroup {
		t.Errorf("the text is still in a group: %+v", tree.Nodes[inbox.Parent])
	}
}

// A read-only input takes no typing, deleting, pasting or value from
// assistive technology, and keeps the input method off, but copies; it
// is editable again once it is no longer read-only.
func TestReadOnlyInput(t *testing.T) {
	text, readOnly := NewSignal("hello"), NewSignal(true)
	tt := NewTester(func() {
		TextInputBase(text).ReadOnly(readOnly).Style(style.Width(100)).Label("name")
	}, 200, 50)
	tt.Click("name")
	tt.Key(0, KeyEnd)
	tt.Type("x")
	tt.Key(0, KeyBackspace)
	tt.Command("paste")
	if text.Get() != "hello" {
		t.Fatalf("a read-only input became %q", text.Get())
	}
	if in := tt.TextInputState(); in.Active && !in.NoInputMethod {
		t.Error("a read-only input turned the input method on")
	}
	tt.Key(Cmd, KeyA)
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "hello" {
		t.Errorf("copied %q", got)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	field := accessNode(t, tt.accessTree(), RoleTextField, "name")
	if field.States&platform.AccessReadOnly == 0 || field.Actions&platform.ActionSetValue != 0 {
		t.Errorf("assistive technology sees %+v", field)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessSetValue, Text: "bye"})
	if text.Get() != "hello" {
		t.Fatalf("assistive technology set a read-only input to %q", text.Get())
	}
	readOnly.Set(false)
	tt.Frame()
	tt.Key(0, KeyEnd)
	tt.Type("!")
	if text.Get() != "hello!" {
		t.Errorf("typed into %q", text.Get())
	}
}

// What an input method composes is not the input's text until it
// commits, which does not submit.
func TestComposing(t *testing.T) {
	text := NewSignal("")
	submitted := 0
	tt := NewTester(func() {
		TextInputBase(text).OnSubmit(func() { submitted++ }).Style(style.Width(100)).Label("name")
	}, 200, 50)
	tt.Click("name")
	tt.Compose("ni", 2)
	if text.Get() != "" {
		t.Fatalf("composing, the text is %q", text.Get())
	}
	tt.Type("你")
	if text.Get() != "你" {
		t.Errorf("after the commit, the text is %q", text.Get())
	}
	if submitted != 0 {
		t.Errorf("submitted %d times", submitted)
	}
}

// A press in a popover opened from an element of a popover's panel is
// not outside the panel's popover, and a press in that panel is outside
// the inner one; outside both, a press closes them and goes on to what
// is under it.
func TestPopoverLightDismiss(t *testing.T) {
	open, inner := NewSignal(false), NewSignal(true)
	behind := 0
	tt := NewTester(func() {
		Row().Style(style.Padding(10), style.Gap(100), style.Align(style.Start)).Children(func() {
			more := ButtonBase().Style(style.Width(60), style.Height(20)).Label("more").OnClick(func() { open.Set(!open.Peek()) })
			ButtonBase().Style(style.Width(60), style.Height(20)).Label("behind").OnClick(func() { behind++ })
			PopoverBase(more, open, func(panel Element) {
				ButtonBase().Style(style.Width(80), style.Height(20)).Label("rename")
				sub := ButtonBase().Style(style.Width(80), style.Height(20)).Label("submenu")
				PopoverBase(sub, inner, func(Element) { ButtonBase().Style(style.Width(40), style.Height(20)).Label("deep") })
			})
		})
	}, 400, 300)
	tt.Click("more")
	r, ok := tt.Find("rename")
	if !open.Peek() || !ok || r.X != 10 || r.Y != 30 {
		t.Fatalf("the popover is at %v (%v), open %v", r, ok, open.Peek())
	}
	tt.Click("deep")
	if !open.Peek() || !inner.Peek() {
		t.Fatalf("a press in the inner popover: open %v, inner %v", open.Peek(), inner.Peek())
	}
	tt.Click("rename")
	if !open.Peek() || inner.Peek() {
		t.Fatalf("a press in the panel: open %v, inner %v", open.Peek(), inner.Peek())
	}
	tt.Click("behind")
	if open.Peek() || behind != 1 {
		t.Fatalf("pressing outside: open %v, behind clicked %d times", open.Peek(), behind)
	}
}

// A popover's panel follows its anchor as it scrolls.
func TestPopoverScrollsWithItsAnchor(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Column().Style(style.Height(1000), style.Align(style.Start)).Children(func() {
				Box().Style(style.Height(100))
				b := ButtonBase().Style(style.Width(60), style.Height(20)).Label("anchor")
				PopoverBase(b, open, func(panel Element) { Box().Style(style.Width(40), style.Height(20)).Label("panel") })
			})
		})
	}, 200, 300)
	if r := box(t, tt, "panel"); r.Y != 120 {
		t.Fatalf("the panel is at %v", r)
	}
	tt.Scroll(Point{100, 150}, 0, 50)
	for range 30 {
		tt.Frame()
	}
	a, r := box(t, tt, "anchor"), box(t, tt, "panel")
	if a.Y != 50 || r.Y != 70 {
		t.Errorf("scrolled by 50: the anchor at %v, the panel at %v", a, r)
	}
}

// Escape closes the inner of two popovers open, then the outer.
func TestEscapeClosesTheInnerPopover(t *testing.T) {
	outer, inner := NewSignal(true), NewSignal(true)
	tt := NewTester(func() {
		b := ButtonBase().Style(style.Width(60), style.Height(20)).Label("more")
		PopoverBase(b, outer, func(Element) {
			sub := ButtonBase().Style(style.Width(60), style.Height(20)).Label("sub")
			PopoverBase(sub, inner, func(Element) { Box().Style(style.Width(40), style.Height(20)) })
		})
	}, 300, 300)
	tt.Key(0, KeyEscape)
	if !outer.Peek() || inner.Peek() {
		t.Fatalf("one Escape: outer open %v, inner open %v", outer.Peek(), inner.Peek())
	}
	tt.Key(0, KeyEscape)
	if outer.Peek() {
		t.Error("the second Escape left the outer popover open")
	}
}

// A modal overlay of an app's own takes the focus and keeps Tab in it,
// hides what is behind it from assistive technology, and closes on its
// Escape, the focus back where it was.
func TestModalOverlayOfYourOwn(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			ButtonBase().Style(style.Width(60), style.Height(20)).Label("open").OnClick(func() { open.Set(true) })
			ButtonBase().Style(style.Width(60), style.Height(20)).Label("outside")
		})
		Show(open.Get, func() {
			Overlay(func() {
				Column().Style(style.Position(style.Absolute), style.Align(style.Center), style.Justify(style.Center)).
					Modal().OverlayShortcut(0, KeyEscape, func() { open.Set(false) }).Children(func() {
					Row().Role(RoleDialog).Label("Rename").Children(func() {
						ButtonBase().Style(style.Width(60), style.Height(20)).Label("ok")
						ButtonBase().Style(style.Width(60), style.Height(20)).Label("cancel")
					})
				})
			})
		})
	}, 300, 200)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnter)
	tt.Frame()
	if !open.Peek() || !tt.Focused("ok") {
		t.Fatalf("open %v, the focus on ok %v", open.Peek(), tt.Focused("ok"))
	}
	tt.Key(0, KeyTab)
	tt.Key(0, KeyTab)
	if !tt.Focused("ok") {
		t.Error("Tab left the dialog")
	}
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "outside" {
			t.Error("assistive technology sees what is behind the dialog")
		}
	}
	tt.Key(0, KeyEscape)
	tt.Frame()
	if open.Peek() || !tt.Focused("open") {
		t.Errorf("Escape: open %v, the focus back on open %v", open.Peek(), tt.Focused("open"))
	}
}

// A panel attached to an element goes on the side its placement says,
// to the other near the window's edge, and moves along to stay in the
// window.
func TestAttachTo(t *testing.T) {
	place := NewSignal(Placement{Side: SideBottom, Offset: 4})
	left := NewSignal[float32](100)
	tt := NewTester(func() {
		b := ButtonBase().Label("anchor").Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Left(left.Get()), style.Top(100), style.Width(40), style.Height(20))
		}))
		Dynamic(func() {
			AttachTo(b, place.Get(), func(p Element) { p.Label("panel").Style(style.Width(60), style.Height(30)) })
		})
	}, 400, 300)
	tt.Frame()
	if r := box(t, tt, "panel"); r.X != 100 || r.Y != 124 {
		t.Errorf("below: %v", r)
	}
	place.Set(Placement{Side: SideRight, Align: style.Center})
	tt.Frame()
	if r := box(t, tt, "panel"); r.X != 140 || r.Y != 95 {
		t.Errorf("to the right: %v", r)
	}
	// Near the right edge it goes to the left, and the panel below moves
	// along to stay in the window, 4 DIPs from its edge (Placement).
	left.Set(350)
	tt.Frame()
	tt.Frame()
	if r := box(t, tt, "panel"); r.X != 290 {
		t.Errorf("to the right near the edge: %v", r)
	}
	place.Set(Placement{Side: SideBottom, Offset: 4})
	tt.Frame()
	tt.Frame()
	if r := box(t, tt, "panel"); r.X != 336 || r.Y != 124 {
		t.Errorf("below near the right edge: %v", r)
	}
	// Above, where there is no room below, apart by its offset.
	tt.Resize(400, 140)
	tt.Frame()
	tt.Frame()
	if r := box(t, tt, "panel"); r.Y != 66 {
		t.Errorf("above: %v", r)
	}
}

// A panel attached to a link inside a text goes below the link's words.
func TestAttachToInlineText(t *testing.T) {
	var link Element
	tt := NewTester(func() {
		RichText(func() {
			Text("Read the ")
			link = Link("guide", "https://example.com")
			Text(" first.")
		}).Style(style.Width(300))
		AttachTo(link, Placement{Side: SideBottom, EdgeMargin: -1}, func(p Element) {
			p.Label("card").Style(style.Width(80), style.Height(40))
		})
	}, 400, 200)
	tt.Frame()
	l := link.Bounds()
	card := box(t, tt, "card")
	if l.W <= 0 || card.X != l.X || card.Y != l.Y+l.H {
		t.Errorf("the link at %v, the card at %v", l, card)
	}
}

// A disabled stepper steps for no press and no key.
func TestDisabledStepper(t *testing.T) {
	v := NewSignal(5.0)
	tt := NewTester(func() {
		Stepper(v, 0, 10, 1).Label("count").Disabled(true)
	}, 100, 100)
	r := box(t, tt, "count")
	tt.ClickAt(Point{r.X + r.W/2, r.Y + 4})
	tt.Key(0, KeyTab)
	tt.Key(0, KeyUp)
	if v.Peek() != 5 {
		t.Errorf("a disabled stepper stepped to %v", v.Peek())
	}
}

// The option an app focuses in an open select is the one Enter chooses
// (SelectParts.Highlight is gone: the highlighted option is the focused
// one, docs/ui/migration.md).
func TestSelectHighlight(t *testing.T) {
	size := NewSignal("S")
	var large Element
	tt := NewTester(func() {
		sel := SelectBase(size)
		sel.Trigger.Style(style.Width(60), style.Height(20)).Label("size")
		sel.Popup(func(panel Element) {
			for _, s := range []string{"S", "M", "L"} {
				it := sel.Item(s).Style(style.Width(60), style.Height(20)).Children(func() { Text(s) })
				if s == "L" {
					large = it
				}
			}
		})
	}, 200, 200)
	tt.Click("size")
	large.Focus()
	tt.Frame()
	tt.Key(0, KeyEnter)
	if size.Peek() != "L" {
		t.Errorf("chose %q", size.Peek())
	}
}

// A select's long list of options stays in the window, near the top of
// it or lower, and End and Home scroll to its ends.
func TestSelectLongListScrolls(t *testing.T) {
	options := make([]string, 60)
	for i := range options {
		options[i] = fmt.Sprintf("Option %02d", i)
	}
	for _, top := range []float32{20, 200} {
		value := NewSignal(options[30])
		tt := NewTester(func() {
			Column().Style(style.Padding(top, 20)).Children(func() {
				Select(value, options).Label("Choice")
			})
		}, 400, 300)
		tt.Click("Choice")
		for _, end := range []struct {
			key    Key
			option string
		}{{KeyEnd, "Option 59"}, {KeyHome, "Option 00"}} {
			tt.Key(0, end.key)
			tt.Frame()
			if r, ok := tt.Find(end.option); !ok || r.H == 0 || r.Y < 0 || r.Y+r.H > 300 {
				t.Fatalf("at %v: %s at %+v, out of the window", top, end.option, r)
			}
		}
		tt.Click("Option 00")
		if value.Peek() != "Option 00" {
			t.Errorf("at %v: a click on Option 00 chose %q", top, value.Peek())
		}
	}
}

// A SliderBase runs up when vertical, snaps to its steps, and moves for
// nothing while disabled.
func TestSliderBaseSettings(t *testing.T) {
	v, h := NewSignal(0.0), NewSignal(0.0)
	disabled := NewSignal(false)
	tt := NewTester(func() {
		Row().Style(style.Gap(20), style.Align(style.Start)).Children(func() {
			SliderBase(v, 0, 100, SliderOptions{Orientation: Vertical, Step: 10}).Style(style.Width(20), style.Height(100)).Label("v")
			SliderBase(h, 0, 100, SliderOptions{Step: 25}).Style(style.Width(100), style.Height(20)).Label("h").Disabled(disabled)
		})
	}, 300, 200)
	r := box(t, tt, "v")
	tt.Press(Point{r.X + 10, r.Y + r.H*0.3}, 0)
	tt.Release(Point{r.X + 10, r.Y + r.H*0.3})
	if v.Peek() != 70 {
		t.Errorf("pressing 30%% down a vertical slider: %v", v.Peek())
	}
	tt.Key(0, KeyUp)
	if v.Peek() != 80 {
		t.Errorf("Up: %v", v.Peek())
	}
	tt.Click("h")
	if h.Peek() != 50 {
		t.Errorf("pressing the middle: %v", h.Peek())
	}
	tt.Key(0, KeyRight)
	tt.Key(0, KeyPageUp)
	if h.Peek() != 100 {
		t.Errorf("Right and Page Up by steps of 25 from 50: %v", h.Peek())
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleSlider, "v"); n.States&platform.AccessVertical == 0 {
		t.Error("the vertical slider is not vertical to assistive technology")
	}
	disabled.Set(true)
	tt.Frame()
	hr := box(t, tt, "h")
	tt.Press(Point{hr.X + 1, hr.Y + 10}, 0)
	tt.Release(Point{hr.X + 1, hr.Y + 10})
	tt.Key(0, KeyLeft)
	if h.Peek() != 100 {
		t.Errorf("a disabled slider moved to %v", h.Peek())
	}
}

// Snapping to steps of a decimal keeps the step's decimals, not the
// float's error.
func TestSnapToTheStepsDecimals(t *testing.T) {
	for _, c := range []struct{ v, lo, hi, step, want float64 }{
		{0.30000000000000004, 0, 1, 0.1, 0.3},
		{5.2e-12, 0, 1, 1e-12, 5e-12},
		{1234567.8914, 0, 1e7, 0.001, 1234567.891},
		{3.4, 0, 10, 2.5, 2.5},
	} {
		if got := snap(c.v, c.lo, c.hi, c.step); got != c.want {
			t.Errorf("snap(%v, %v, %v, %v) = %v, want %v", c.v, c.lo, c.hi, c.step, got, c.want)
		}
	}
}

// Assistive technology learns how far the keys move the value of each
// kind of range.
func TestRangeSteps(t *testing.T) {
	a, b, s, low, high := NewSignal(50.0), NewSignal(50.0), NewSignal(5.0), NewSignal(10.0), NewSignal(90.0)
	stars := NewSignal(3)
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Slider(a, 0, 200).Label("plain")
			SliderBase(b, 0, 100, SliderOptions{Step: 5}).Style(style.Width(100), style.Height(20)).Label("stepped")
			Stepper(s, 0, 10, 0.5).Label("stepper")
			RangeSlider(low, high, 0, 100, 10).Label("price")
			Rating(stars, 5).Label("stars")
			Box().Style(style.Width(80), style.Height(20)).Focusable().Role(RoleSlider).Label("custom").Range(0, 1, 0.5).Step(0.25)
			ProgressBar(0.5).Label("progress")
		})
	}, 400, 400)
	tree := tt.accessTree()
	for _, c := range []struct {
		role  platform.AccessRole
		label string
		step  float64
	}{
		{platform.RoleSlider, "plain", 10}, // a twentieth of the range (Slider)
		{platform.RoleSlider, "stepped", 5},
		{platform.RoleStepper, "stepper", 0.5},
		{platform.RoleSlider, "price minimum", 10},
		{platform.RoleSlider, "stars", 1},
		{platform.RoleSlider, "custom", 0.25},
		{platform.RoleProgress, "progress", 0},
	} {
		if n := accessNode(t, tree, c.role, c.label); n.Step != c.step {
			t.Errorf("%s: step %v, want %v", c.label, n.Step, c.step)
		}
	}
	for _, c := range []struct {
		role         platform.AccessRole
		label, value string
	}{{RoleSlider, "plain", "32.75"}, {RoleStepper, "stepper", "8.4"}, {RoleSlider, "stars", "4.8"}} {
		n := accessNode(t, tree, c.role, c.label)
		tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessSetValue, Text: c.value})
	}
	if a.Peek() != 32.75 || s.Peek() != 8.5 || stars.Peek() != 5 {
		t.Errorf("slider %v, stepper %v, stars %d", a.Peek(), s.Peek(), stars.Peek())
	}
}

// A path looks the same wherever it lands in the atlas of masks, after
// other paths or alone.
func TestPathsLookTheSameWhateverDrewBefore(t *testing.T) {
	shape := func(p *Painter, x, y float32) {
		var path Path
		path.MoveTo(x, y).LineTo(x+13.3, y+2.7).LineTo(x+5.9, y+11.1).Close()
		p.FillPath(&path, style.RGB(0, 0, 0))
	}
	render := func(before bool) *image.RGBA {
		return Render(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
				if before {
					shape(p, 3.1, 3.1)
				}
				shape(p, 30.05, 3.05)
			})
		}, 60, 20, 1)
	}
	alone, after := render(false), render(true)
	for y := range 20 {
		for x := 28; x < 60; x++ {
			if a, b := alone.RGBAAt(x, y), after.RGBAAt(x, y); a != b {
				t.Fatalf("(%d, %d) is %v alone, %v after another path", x, y, a, b)
			}
		}
	}
}

// A stroke inks as much as a band as wide as asked along the path.
func TestStrokesAreAsWideAsAsked(t *testing.T) {
	ink := func(path *Path, width, scale float32) float64 {
		var f flatPath
		path.flatten(&f, scale)
		var z vec.Rasterizer
		var bufs strokeBufs
		n := int(50 * scale)
		z.Reset(n, n)
		strokeInto(&z, &bufs, &f, width*scale/2, 0, 0)
		pix := make([]byte, n*n)
		z.Mask(pix, n)
		var sum float64
		for _, v := range pix {
			sum += float64(v) / 255
		}
		return sum / float64(scale*scale)
	}
	for _, scale := range []float32{1, 2} {
		for _, w := range []float32{1, 2} {
			var circle, square Path
			circle.Circle(25.2, 25.3, 10)
			square.MoveTo(10.3, 10.3).LineTo(40.3, 10.3).LineTo(40.3, 40.3).LineTo(10.3, 40.3).Close()
			for _, c := range []struct {
				name string
				path *Path
				area float64
			}{
				{"circle", &circle, 2 * math.Pi * 10 * float64(w)},
				{"square", &square, 4*30*float64(w) - (4-math.Pi)*float64(w*w)/4},
			} {
				if got := ink(c.path, w, scale); math.Abs(got/c.area-1) > 0.02 {
					t.Errorf("a %s stroked %v wide at scale %v has ink %.1f, want %.1f", c.name, w, scale, got, c.area)
				}
			}
		}
	}
}

// A paste lands though a frame runs while the clipboard is read.
func TestPasteDuringFrame(t *testing.T) {
	text := NewSignal("")
	tt := NewTester(func() {
		TextInputBase(text).Style(style.Width(100)).Label("name")
	}, 200, 50)
	tt.Click("name")
	tt.SetClipboard("ab")
	tt.h.clip.reading = func() { tt.Frame() }
	tt.Command("paste")
	if text.Peek() != "ab" {
		t.Fatalf("pasted %q", text.Peek())
	}
}

// typeChar presses key with mods typing text, as a keyboard's key that
// types a character.
func typeChar(tt *Tester, mods Modifiers, key Key, text string) {
	tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(key), Mods: platform.Modifiers(mods)})
	tt.send(platform.SurfaceEvent{Kind: platform.TextInput, Text: text})
	tt.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.Key(key), Mods: platform.Modifiers(mods)})
}

// A composer sends its draft for Enter and clears it, in a TextArea of a
// signal or of a TextBuffer, the text typed with the Enter before a
// frame included, and edits on after; a TextKey kept past its function
// panics rather than change anything.
func TestOnTextKeyComposer(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		draft, buffer := NewSignal(""), NewTextBuffer("")
		var sent []string
		var kept TextKey
		tt := NewTester(func() {
			var composer *TextAreaElement
			if buffered {
				composer = TextAreaBuffer(buffer)
			} else {
				composer = TextArea(draft)
			}
			composer.OnTextKey(func(k TextKey) bool {
				if k.Key != KeyEnter || k.Mods != 0 {
					return false
				}
				sent = append(sent, k.Text())
				k.SetText("")
				kept = k
				return true
			}).Label("draft")
		}, 200, 80)
		text := func() string {
			if buffered {
				return buffer.String()
			}
			return draft.Peek()
		}
		tt.Click("draft")
		tt.Type("hello")
		tt.Key(Shift, KeyEnter) // breaks the line
		tt.Type("world")
		tt.Key(0, KeyEnter)
		if len(sent) != 1 || sent[0] != "hello\nworld" || text() != "" {
			t.Fatalf("buffered %v: sent %q, text %q; want the draft sent and cleared", buffered, sent, text())
		}
		tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "again"})
		tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(KeyEnter)})
		tt.Frame()
		if len(sent) != 2 || sent[1] != "again" || text() != "" {
			t.Fatalf("buffered %v: sent %q, text %q; want the typed text sent", buffered, sent, text())
		}
		tt.Type("next")
		for _, use := range []func(){func() { kept.SetText("stale") }, func() { kept.Text() }} {
			func() {
				defer func() {
					if recover() == nil {
						t.Fatalf("buffered %v: a kept TextKey did not panic", buffered)
					}
				}()
				use()
			}()
		}
		tt.Frame()
		if text() != "next" {
			t.Fatalf("buffered %v: text %q after a kept TextKey", buffered, text())
		}
	}
}

// OnTextKey sees the keys that type no text: Tab, which stays in the
// input when taken, Cmd chords, Up, and Escape, which goes on to a
// shortcut when left (OnTextKey's docs), but not the keys typing
// characters.
func TestOnTextKeySeesKeysThatTypeNoText(t *testing.T) {
	draft, other := NewSignal(""), NewSignal("")
	var seen []TextKey
	take := map[Key]bool{}
	escapes := 0
	tt := NewTester(func() {
		Column().Children(func() {
			TextInputBase(draft).OnTextKey(func(k TextKey) bool {
				seen = append(seen, TextKey{Key: k.Key, Mods: k.Mods})
				if k.Key == KeyUp {
					if take[KeyUp] && k.Text() == "" {
						k.SetText("last message") // Up edits the last message
						return true
					}
					return false
				}
				return take[k.Key]
			}).Style(style.Width(100)).Label("draft")
			TextInputBase(other).Style(style.Width(100)).Label("other")
			Shortcut(0, KeyEscape, func() { escapes++ })
		})
	}, 200, 100)
	tt.Click("draft")
	typeChar(tt, 0, KeyA, "a")
	typeChar(tt, Shift, KeyB, "B")
	if len(seen) != 0 {
		t.Fatalf("keys that type text reached fn: %v", seen)
	}
	take[KeyTab] = true
	tt.Key(0, KeyTab)
	if len(seen) != 1 || seen[0].Key != KeyTab || draft.Peek() != "aB" {
		t.Fatalf("saw %v, draft %q", seen, draft.Peek())
	}
	tt.Type("c")
	if draft.Peek() != "aBc" {
		t.Fatalf("a taken Tab moved the focus: draft %q, other %q", draft.Peek(), other.Peek())
	}
	take[KeyTab] = false
	tt.Key(0, KeyTab)
	tt.Type("x")
	if other.Peek() != "x" {
		t.Fatalf("a Tab left did not move the focus: draft %q, other %q", draft.Peek(), other.Peek())
	}
	tt.Click("draft")
	seen = nil
	tt.Key(Cmd, KeyEnter)
	tt.Key(0, KeyEscape)
	if len(seen) != 2 || seen[0].Key != KeyEnter || seen[0].Mods != Cmd || seen[1].Key != KeyEscape || escapes != 1 {
		t.Fatalf("saw %v and %d escapes, want Cmd+Enter, Escape, and the shortcut's Escape", seen, escapes)
	}
	take[KeyUp] = true
	tt.Key(0, KeyUp)
	if draft.Peek() != "aBc" {
		t.Fatalf("Up with a draft: %q", draft.Peek())
	}
	tt.Key(Cmd, KeyA)
	tt.Key(0, KeyBackspace)
	tt.Key(0, KeyUp)
	if draft.Peek() != "last message" {
		t.Fatalf("Up in an empty input: %q, want the last message", draft.Peek())
	}
}

// OnTextKey sees Enter's modifiers, and what it takes changes nothing;
// what it leaves goes to the editor.
func TestOnTextKeySeesModifiersAndHolds(t *testing.T) {
	text := NewSignal("")
	var seen []Modifiers
	armed := true
	tt := NewTester(func() {
		TextAreaBase(text).OnTextKey(func(k TextKey) bool {
			if armed && k.Key == KeyEnter {
				seen = append(seen, k.Mods)
				return true
			}
			return false
		}).Style(style.Width(100)).Label("draft")
	}, 200, 80)
	tt.Click("draft")
	tt.Key(0, KeyEnter)
	tt.Key(Shift, KeyEnter)
	if len(seen) != 2 || seen[0] != 0 || seen[1] != Shift {
		t.Fatalf("saw mods %v, want [0 Shift]", seen)
	}
	if text.Peek() != "" {
		t.Fatalf("taken Enters changed nothing, text %q", text.Peek())
	}
	armed = false
	tt.Key(0, KeyEnter)
	if text.Peek() != "\n" {
		t.Fatalf("an Enter left: text %q, want a newline", text.Peek())
	}
}

// An Enter OnTextKey takes neither breaks a line of a text area nor
// submits a text input, and the draft edits on after.
func TestOnTextKeyTakesEnterByModifier(t *testing.T) {
	for _, multiline := range []bool{false, true} {
		text := NewSignal("")
		submits, takes := 0, false
		sent, sends := "", 0
		fn := func(k TextKey) bool {
			if takes && k.Key == KeyEnter {
				sends++
				sent = k.Text()
				if !multiline {
					k.SetText("") // a composer clears the draft it sent
				}
				return true
			}
			return false
		}
		tt := NewTester(func() {
			if multiline {
				TextAreaBase(text).OnTextKey(fn).Style(style.Width(100)).Label("draft")
			} else {
				TextInputBase(text).OnTextKey(fn).OnSubmit(func() { submits++ }).Style(style.Width(100)).Label("draft")
			}
		}, 200, 50)
		tt.Click("draft")
		tt.Type("hello")
		tt.Key(0, KeyEnter)
		if multiline {
			if text.Peek() != "hello\n" {
				t.Fatalf("multiline: text %q, want a newline", text.Peek())
			}
		} else if submits != 1 {
			t.Fatalf("single-line: submitted %d times, want 1", submits)
		}
		takes = true
		tt.Key(Shift, KeyEnter)
		if sends != 1 || sent != "hello" && sent != "hello\n" {
			t.Fatalf("taken Enter: sent %q %d times, want the draft once", sent, sends)
		}
		if multiline {
			if text.Peek() != "hello\n" {
				t.Fatalf("taken Shift+Enter: text %q, want the newline kept", text.Peek())
			}
		} else {
			if submits != 1 {
				t.Fatalf("taken Enter: submitted %d times, want still 1", submits)
			}
			if text.Peek() != "" {
				t.Fatalf("taken Enter: text %q, want the draft cleared", text.Peek())
			}
		}
		tt.Type("x")
		if multiline {
			if text.Peek() != "hello\nx" {
				t.Fatalf("multiline after take: text %q, want hello\nx", text.Peek())
			}
		} else if text.Peek() != "x" {
			t.Fatalf("single-line after clear: text %q, want x", text.Peek())
		}
	}
}

// An inert popover, which ignores input and is hidden from assistive
// technology, as one an app still draws as it closes, takes no Escape, nor
// does an element inside an inert overlay: the overlay under them does.
// One that only ignores input, as a tooltip, or is only hidden, still
// takes it.
func TestEscapePassesInertOverlays(t *testing.T) {
	sheet, pop, boxed := NewSignal(true), NewSignal(true), NewSignal(false)
	ignores, hidden := NewSignal(false), NewSignal(false)
	inner := 0
	tt := NewTester(func() {
		Show(sheet.Get, func() {
			Overlay(func() {
				Box().Style(style.Of(style.Position(style.Absolute), style.Left(0), style.Top(100), style.Width(200), style.Height(100))).
					OverlayShortcut(0, KeyEscape, func() { sheet.Set(false) })
			})
		})
		b := ButtonBase().Style(style.Width(60), style.Height(20)).Label("status")
		PopoverBase(b, pop, func(panel Element) {
			panel.Style(style.Width(80), style.Height(40)).IgnoreInput(ignores).AccessHidden(hidden)
		})
		Show(boxed.Get, func() {
			Overlay(func() {
				Box().Style(style.Of(style.Position(style.Absolute), style.Left(100), style.Width(40), style.Height(40))).
					IgnoreInput(true).AccessHidden(true).Children(func() {
					Box().Style(style.Width(20), style.Height(20)).OverlayShortcut(0, KeyEscape, func() { inner++ })
				})
			})
		})
	}, 300, 300)
	tt.Key(0, KeyEscape)
	if pop.Peek() || !sheet.Peek() {
		t.Fatalf("Escape over a popover taking input: the popover open %v, the sheet %v", pop.Peek(), sheet.Peek())
	}
	for _, alone := range []struct{ ignores, hidden bool }{{true, false}, {false, true}} {
		pop.Set(true)
		ignores.Set(alone.ignores)
		hidden.Set(alone.hidden)
		tt.Frame()
		tt.Key(0, KeyEscape)
		if pop.Peek() || !sheet.Peek() {
			t.Fatalf("Escape over a popover ignoring input %v, hidden %v: the popover open %v, the sheet %v", alone.ignores, alone.hidden, pop.Peek(), sheet.Peek())
		}
	}
	pop.Set(true)
	ignores.Set(true)
	hidden.Set(true)
	tt.Frame()
	tt.Key(0, KeyEscape)
	if !pop.Peek() || sheet.Peek() {
		t.Errorf("Escape over an inert popover: the popover open %v, the sheet %v", pop.Peek(), sheet.Peek())
	}
	pop.Set(false)
	sheet.Set(true)
	boxed.Set(true)
	tt.Frame()
	tt.Key(0, KeyEscape)
	if sheet.Peek() || inner != 0 {
		t.Errorf("Escape over an inert overlay: the sheet %v, the element inside it took %d", sheet.Peek(), inner)
	}
}

// A closing overlay stays mounted, but its window shortcut yields to the
// one underneath while the overlay is inert.
func TestShortcutPassesInertOverlay(t *testing.T) {
	ignores, hidden := NewSignal(false), NewSignal(false)
	var got string
	tt := NewTester(func() {
		Shortcut(Cmd, KeyK, func() { got += "window" })
		Overlay(func() {
			Box().IgnoreInput(ignores).AccessHidden(hidden).Children(func() {
				Shortcut(Cmd, KeyK, func() { got += "overlay" })
			})
		})
	}, 300, 200)
	defer tt.Close()
	for _, tc := range []struct {
		ignore, hide bool
		want         string
	}{
		{false, false, "overlay"},
		{true, false, "overlay"},
		{true, true, "window"},
		{false, true, "overlay"},
	} {
		ignores.Set(tc.ignore)
		hidden.Set(tc.hide)
		tt.Frame()
		got = ""
		tt.Key(Cmd, KeyK)
		if got != tc.want {
			t.Errorf("IgnoreInput(%v) AccessHidden(%v): got %q, want %q", tc.ignore, tc.hide, got, tc.want)
		}
	}
}
