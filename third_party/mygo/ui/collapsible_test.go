package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestCollapsible(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Gap(8)).Children(func() {
			Collapsible("Advanced", open, func() {
				Text("Inside")
				Button("Inner")
			})
			Button("After")
		})
	}, 400, 400)
	if tt.HasText("Inside") {
		t.Fatal("closed, it shows its content")
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleDisclosure, "Advanced"); n.States&platform.AccessExpanded != 0 {
		t.Errorf("closed, the disclosure: %+v", n)
	}
	tt.Click("Advanced")
	if !open.Peek() || !tt.HasText("Inside") {
		t.Fatalf("a click: open %v, shows %q", open.Peek(), tt.Texts())
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleDisclosure, "Advanced"); n.States&platform.AccessExpanded == 0 {
		t.Errorf("open, the disclosure: %+v", n)
	}
	// Tab goes into the content; Space and Enter close and open.
	tt.Key(0, KeyTab)
	if !focused(tt, "Inner") {
		t.Fatal("Tab did not go into the content")
	}
	tt.Key(Shift, KeyTab)
	tt.Key(0, KeySpace)
	if open.Peek() || tt.HasText("Inside") {
		t.Fatal("Space did not close it")
	}
	tt.Key(0, KeyEnter)
	if !open.Peek() {
		t.Fatal("Enter did not open it")
	}
}

// A disclosure whose open state remakes the pane around it keeps the
// keyboard focus where it was, so Space closes it as it opened: a pane
// made anew for the change, as DynamicOn remakes one, must not take the
// focus from the control that changed it.
func TestDynamicKeepsFocusOnDisclosure(t *testing.T) {
	open := NewSignal(false)
	rev := NewSignal(0)
	tt := NewTester(func() {
		Column().Children(func() {
			DynamicOn(rev.Get, func(int) {
				Collapsible("Advanced", open, func() { Text("Inside") })
			})
			Watch(open.Get, func(on, _ bool) {
				if on {
					rev.Set(rev.Peek() + 1)
				}
			})
		})
	}, 300, 200)
	tt.Click("Advanced")
	if !open.Peek() || !tt.Focused("Advanced") {
		t.Fatalf("a click: open %v, Advanced focused %v", open.Peek(), tt.Focused("Advanced"))
	}
	tt.Key(0, KeySpace)
	if open.Peek() || tt.HasText("Inside") {
		t.Fatal("Space did not close the disclosure after the pane was made anew")
	}
	tt.Key(0, KeyEnter)
	if !open.Peek() || !tt.HasText("Inside") || !tt.Focused("Advanced") {
		t.Fatalf("Enter: open %v, shows %q, Advanced focused %v", open.Peek(), tt.Texts(), tt.Focused("Advanced"))
	}
}

// The pane remade around a disclosure may leave with an Exit: the focus
// goes to the disclosure in the pane made anew, not the one leaving,
// whose siblings count for nothing in where the focus was.
func TestDynamicKeepsFocusThroughExit(t *testing.T) {
	open := NewSignal(false)
	rev := NewSignal(0)
	leaving := style.Of(Animate(linear), style.Exit(style.Opacity(0)))
	tt := NewTester(func() {
		Column().Children(func() {
			DynamicOn(rev.Get, func(int) {
				Column().Style(leaving).Children(func() {
					Collapsible("Advanced", open, func() { Text("Inside") })
				})
			})
			Watch(open.Get, func(bool, bool) { rev.Set(rev.Peek() + 1) })
		})
	}, 300, 200)
	tt.Click("Advanced")
	if !open.Peek() || !tt.Focused("Advanced") {
		t.Fatalf("a click: open %v, Advanced focused %v", open.Peek(), tt.Focused("Advanced"))
	}
	tt.Key(0, KeySpace)
	if open.Peek() {
		t.Fatal("Space did not close the disclosure in the pane made anew")
	}
	tt.Advance(time.Second)
	tt.Key(0, KeyEnter)
	if !open.Peek() || !tt.Focused("Advanced") {
		t.Fatalf("Enter: open %v, Advanced focused %v", open.Peek(), tt.Focused("Advanced"))
	}
}

// A text input made anew in the focus's place goes on where the one
// before left it, when it edits the same value: its caret, its selection
// and its history of edits (#3466).
func TestDynamicKeepsTextInputState(t *testing.T) {
	for _, exit := range []bool{false, true} {
		key := NewSignal(0)
		q, other := NewSignal(""), NewSignal("hello world")
		var in *TextInputElement
		leaving := style.Of()
		if exit {
			leaving = style.Of(Animate(linear), style.Exit(style.Opacity(0)))
		}
		tt := NewTester(func() {
			DynamicOn(key.Get, func(k int) {
				Column().Style(leaving).Children(func() {
					v := q
					if k == 2 {
						v = other
					}
					in = TextInput(v)
					in.Label("Search")
				})
			})
		}, 300, 200)
		tt.Focus("Search")
		tt.Type("hello world")
		for range 3 {
			tt.Key(0, KeyLeft)
		}
		tt.Key(Shift, KeyLeft)
		key.Set(1)
		tt.Frame()
		if a, b := in.TextSelection(); !tt.Focused("Search") || a != 7 || b != 8 {
			t.Fatalf("exit %v: remade, focused %v, selection %d..%d, want 7..8", exit, tt.Focused("Search"), a, b)
		}
		tt.Type("X")
		if q.Peek() != "hello wXrld" {
			t.Fatalf("exit %v: typed over the selection: %q", exit, q.Peek())
		}
		tt.Key(Cmd, KeyZ)
		tt.Key(Cmd, KeyZ)
		if q.Peek() != "" {
			t.Fatalf("exit %v: undo took back the typing before the remake to %q", exit, q.Peek())
		}
		// An input of another value starts anew, its caret at the end.
		tt.Type("hello world")
		tt.Key(0, KeyLeft)
		key.Set(2)
		tt.Advance(time.Second)
		if a, b := in.TextSelection(); a != 11 || b != 11 {
			t.Errorf("exit %v: another value took the selection %d..%d", exit, a, b)
		}
		tt.Close()
	}
}

func TestAccordion(t *testing.T) {
	general, privacy, advanced := NewSignal(true), NewSignal(false), NewSignal(false)
	tt := NewTester(func() {
		Accordion(func() {
			AccordionItem("General", general, func() { Button("Save") })
			AccordionItem("Privacy", privacy, func() { Text("Tracking") })
			AccordionItem("Advanced", advanced, func() { Text("Logs") })
		})
	}, 400, 400)
	if !tt.HasText("Save") || tt.HasText("Tracking") {
		t.Fatalf("shows %q", tt.Texts())
	}
	tt.Click("General")
	if general.Peek() || tt.HasText("Save") || !focused(tt, "General") {
		t.Fatalf("a click: open %v", general.Peek())
	}
	// The arrows, Home and End move between the headers.
	for _, step := range []struct {
		key  Key
		want string
	}{{KeyDown, "Privacy"}, {KeyDown, "Advanced"}, {KeyDown, "Advanced"}, {KeyHome, "General"}, {KeyUp, "General"}, {KeyEnd, "Advanced"}, {KeyUp, "Privacy"}} {
		tt.Key(0, step.key)
		if !focused(tt, step.want) {
			t.Fatalf("%v did not move to %s", step.key, step.want)
		}
	}
	tt.Key(0, KeyEnter)
	if !privacy.Peek() || !tt.HasText("Tracking") {
		t.Fatal("Enter did not open Privacy")
	}
	// Tab goes through the content of the sections open.
	tt.Key(Shift, KeyTab)
	tt.Key(0, KeySpace)
	if !general.Peek() || !tt.HasText("Save") {
		t.Fatal("Space did not open General")
	}
	tt.Key(0, KeyTab)
	if !focused(tt, "Save") {
		t.Fatal("Tab did not go into General's content")
	}
	for _, s := range []struct {
		name string
		open bool
	}{{"General", true}, {"Privacy", true}, {"Advanced", false}} {
		if n := accessNode(t, tt.accessTree(), platform.RoleDisclosure, s.name); (n.States&platform.AccessExpanded != 0) != s.open {
			t.Errorf("%s: %+v", s.name, n)
		}
	}
}

// The arrows, Home and End pass over the headers that are disabled, and
// scroll to the one that gets the focus.
func TestAccordionDisabledAndScroll(t *testing.T) {
	shut := NewSignal(false)
	tt := NewTester(func() {
		Accordion(func() {
			AccordionItem("One", shut, func() {})
			AccordionItem("Two", shut, func() {}).Disabled(true)
			AccordionItem("Three", shut, func() {})
		})
	}, 200, 200)
	tt.Click("Two")
	if shut.Peek() {
		t.Error("a disabled section opened")
	}
	tt.Click("One")
	tt.Key(0, KeyDown)
	if !focused(tt, "Three") {
		t.Fatal("Down did not pass over the disabled item")
	}
	var opens [20]*Signal[bool]
	var sc Element
	tt = NewTester(func() {
		sc = ScrollView().Style(style.Height(100), style.Width(200)).Children(func() {
			Accordion(func() {
				for i := range opens {
					opens[i] = NewSignal(false)
					AccordionItem(fmt.Sprintf("Section %c", 'A'+i), opens[i], func() {})
				}
			})
		})
	}, 200, 200)
	tt.Click("Section A")
	tt.Key(0, KeyEnd)
	if !focused(tt, "Section T") || tt.e.x(sc.id).scroll.scrollY == 0 {
		t.Errorf("End: scrolled to %v", tt.e.x(sc.id).scroll.scrollY)
	}
	tt.Key(0, KeyHome)
	if !focused(tt, "Section A") || tt.e.x(sc.id).scroll.scrollY > 1 {
		t.Errorf("Home: scrolled to %v", tt.e.x(sc.id).scroll.scrollY)
	}
}

func TestToolbar(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Column().Children(func() {
			Toolbar(func() {
				Button("Bold").OnClick(func() { clicks++ })
				Button("Italic")
				Spacer()
				Button("Share").Style(style.Background(style.Palette.Accent))
			}).Label("Format").Style(style.Width(style.Fill))
			Button("After")
		})
	}, 500, 200)
	tt.Click("Bold")
	if clicks != 1 || !focused(tt, "Bold") {
		t.Fatal("a click")
	}
	for _, step := range []struct {
		key  Key
		want string
	}{{KeyRight, "Italic"}, {KeyRight, "Share"}, {KeyRight, "Share"}, {KeyHome, "Bold"}, {KeyEnd, "Share"}, {KeyLeft, "Italic"}} {
		tt.Key(0, step.key)
		if !focused(tt, step.want) {
			t.Fatalf("%v did not move to %s", step.key, step.want)
		}
	}
	// One stop of Tab.
	tt.Key(0, KeyTab)
	if !focused(tt, "After") {
		t.Fatal("Tab did not leave the toolbar")
	}
	// Its buttons take no face until hovered, but those the app styled.
	tt.MoveTo(Point{250, 190})
	bold := tt.e.style(tt.find("Bold"))
	if tt.e.theme.Resolve(bold.Background).A != 0 {
		t.Errorf("a toolbar's button has a face: %+v", bold.Background)
	}
	if tt.e.style(tt.find("Share")).Background != style.Palette.Accent {
		t.Error("the app's style of a button was lost")
	}
	accessNode(t, tt.accessTree(), platform.RoleToolbar, "Format")
}

// TestCollapsibleMoves opens and closes the panel over 200 ms, what is
// below it moving down and back up, at once with less motion.
func TestCollapsibleMoves(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Collapsible("Advanced", open, func() {
				Box().Style(style.Height(100))
			})
			Button("After")
		})
	}, 400, 400)
	y := func() float32 { r, _ := tt.Find("After"); return r.Y }
	closed := y()
	open.Set(true)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	mid := y()
	tt.Advance(200 * time.Millisecond)
	full := y()
	if !(closed < mid && mid < full) || full-closed < 100 {
		t.Fatalf("opening, After at %v, %v, %v", closed, mid, full)
	}
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() {
		t.Error("frames are asked for once open")
	}
	open.Set(false)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	if m := y(); !(closed < m && m < full) {
		t.Errorf("closing, After at %v", m)
	}
	tt.Advance(200 * time.Millisecond)
	if y() != closed {
		t.Errorf("closed, After at %v, not %v", y(), closed)
	}
	tt.SetReduceMotion(true)
	open.Set(true)
	tt.Frame()
	if y() != full {
		t.Errorf("with less motion, After at %v, not %v", y(), full)
	}
}
