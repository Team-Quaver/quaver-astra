package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A Hidden element takes no room: its siblings close up, with one gap
// between them, in rows, columns and grids, and what sizes itself by its
// content does not count it.
func TestHiddenTakesNoRoom(t *testing.T) {
	hide := NewSignal(true)
	sized := func(label string, w, h float32) Element {
		return Box().Label(label).Style(style.Width(w), style.Height(h))
	}
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Row().Label("row").Style(style.Gap(10)).Children(func() {
				sized("a", 20, 20)
				sized("", 30, 30).Hidden(hide).Children(func() {
					sized("inside", 5, 5)
				})
				sized("c", 20, 20)
			})
			Column().Style(style.Gap(10)).Children(func() {
				sized("d", 20, 20)
				sized("", 30, 30).Hidden(hide)
				sized("f", 20, 20)
			})
			Row().Style(style.Width(100), style.Justify(style.SpaceBetween)).Children(func() {
				sized("g", 20, 20)
				sized("", 20, 20).Hidden(hide)
				sized("i", 20, 20)
			})
			Box().Style(style.Columns(style.Repeat(2, style.FitContent())), style.Gap(10)).Children(func() {
				sized("j", 20, 20)
				sized("", 20, 20).Hidden(hide)
				sized("l", 20, 20)
			})
		})
	}, 300, 300)
	b := func(label string) Rect { t.Helper(); return box(t, tt, label) }
	check := func() {
		t.Helper()
		if a, c := b("a"), b("c"); c.X != a.X+30 {
			t.Errorf("row: c at %v, a at %v: the hidden element took room or a gap", c.X, a.X)
		}
		if r := b("row"); r.W != 50 || r.H != 20 {
			t.Errorf("row sized by its content: %v, want 50×20", r)
		}
		if d, f := b("d"), b("f"); f.Y != d.Y+30 {
			t.Errorf("column: f at %v, d at %v", f.Y, d.Y)
		}
		if g, i := b("g"), b("i"); i.X != g.X+80 || i.Y != g.Y {
			t.Errorf("space between two, not three: g %v, i %v", g, i)
		}
		if j, l := b("j"), b("l"); l.X != j.X+30 || l.Y != j.Y {
			t.Errorf("grid: l at %v, j at %v: the hidden item took a cell", l, j)
		}
		if _, ok := tt.Find("inside"); ok {
			t.Error("an element inside a hidden one is found")
		}
	}
	check()
	// Shown, it takes its room again; hidden once more, it gives it up.
	hide.Set(false)
	tt.Frame()
	if a, c := b("a"), b("c"); c.X != a.X+70 {
		t.Errorf("shown: c at %v, a at %v", c.X, a.X)
	}
	if r := b("inside"); r.W != 5 {
		t.Errorf("shown: inside %v", r)
	}
	hide.Set(true)
	tt.Frame()
	check()
	tt.Frame()
	check()
}

// A Hidden element neither paints nor takes the pointer, Tab passes it,
// and the focus leaves it as it hides.
func TestHiddenInput(t *testing.T) {
	hideB, hideC := NewSignal(true), NewSignal(false)
	clicked := map[string]int{}
	painted := 0
	tt := NewTester(func() {
		Row().Children(func() {
			for _, l := range []string{"a", "b", "c"} {
				el := ButtonBase().Label(l).Style(style.Width(40), style.Height(20), style.Background(style.RGB(255, 0, 0))).
					OnClick(func() { clicked[l]++ })
				switch l {
				case "b":
					el.Hidden(hideB).Draw(func(p *Painter, r Rect) {
						painted++
						p.AnimationFrame()
					})
				case "c":
					el.Hidden(hideC)
				}
			}
		})
	}, 200, 100)
	if painted != 0 {
		t.Error("a hidden element painted")
	}
	if tt.FrameRequested() || tt.Animating() {
		t.Error("a hidden element's drawing asks for frames")
	}
	if c := tt.Image().RGBAAt(80+10, 10); c.R == 255 && c.G == 0 {
		t.Error("something shows where the hidden button would be after a and c")
	}
	// c is where b would be.
	tt.ClickAt(Point{50, 10})
	if clicked["b"] != 0 || clicked["c"] != 1 {
		t.Errorf("clicks %v: want c clicked, in b's place", clicked)
	}
	tt.Focus("a")
	tt.Key(0, KeyTab)
	if !tt.Focused("c") {
		t.Error("Tab did not pass the hidden button")
	}
	hideC.Set(true)
	tt.Frame()
	if tt.Focused("c") || tt.e.focused != 0 {
		t.Error("the focus stayed in an element that hid")
	}
	tt.Key(0, KeyEnter)
	if clicked["c"] != 1 {
		t.Error("Enter pressed a hidden button")
	}
}

// Assistive technology does not read a Hidden element, nor what is inside
// it.
func TestHiddenAccessibility(t *testing.T) {
	tt := NewTester(func() {
		ButtonBase().Label("shown").Style(style.Width(40), style.Height(20))
		Column().Hidden(true).Children(func() {
			ButtonBase().Label("gone").Style(style.Width(40), style.Height(20))
			Text("a hidden text")
		})
	}, 200, 100)
	tree := accessOn(tt)
	accessNode(t, tree, RoleButton, "shown")
	for _, n := range tree.Nodes {
		if n.Label == "gone" || n.Label == "a hidden text" {
			t.Errorf("a hidden element is in the tree: %+v", n)
		}
	}
}

// What is inside a Hidden element is kept, so its state lives on while it
// hides: a scroll offset, a signal.
func TestHiddenKeepsState(t *testing.T) {
	hide := NewSignal(false)
	var sc Element
	var made []*Signal[int]
	tt := NewTester(func() {
		Column().Hidden(hide).Children(func() {
			sc = ScrollView().Label("scroll").Style(style.Width(100), style.Height(100)).Children(func() {
				Box().Style(style.Width(100), style.Height(400))
			})
			made = append(made, NewSignal(1))
		})
	}, 200, 200)
	tt.Scroll(Point{50, 50}, 0, 120)
	before := tt.e.x(sc.node()).scroll.scrollY
	if before != 120 {
		t.Fatalf("scrolled to %v", before)
	}
	stats := tt.Stats()
	hide.Set(true)
	for range 3 {
		tt.Frame()
	}
	if _, ok := tt.Find("scroll"); ok {
		t.Error("the hidden scroll container is found")
	}
	if !sc.Valid() || tt.e.x(sc.node()).scroll.scrollY != before {
		t.Fatalf("hidden, the scroll container lost its offset")
	}
	hide.Set(false)
	tt.Frame()
	if y := tt.e.x(sc.node()).scroll.scrollY; y != before {
		t.Errorf("shown again at %v, want %v", y, before)
	}
	if d := diff(tt.Stats(), stats); d.Made != 0 || len(made) != 1 {
		t.Errorf("hidden and shown, %d elements and %d signals made again", d.Made, len(made)-1)
	}
}

// What is attached to a Hidden element hides with it.
func TestHiddenPopover(t *testing.T) {
	hide := NewSignal(false)
	tt := NewTester(func() {
		Row().Hidden(hide).Children(func() {
			b := ButtonBase().Label("anchor").Style(style.Width(40), style.Height(20))
			AttachTo(b, Placement{}, func(panel Element) {
				ButtonBase().Label("panel").Style(style.Width(60), style.Height(30))
			})
		})
	}, 200, 200)
	if _, ok := tt.Find("panel"); !ok {
		t.Fatal("no panel")
	}
	hide.Set(true)
	tt.Frame()
	if r, ok := tt.Find("panel"); ok && r.W > 0 {
		t.Errorf("a panel attached to a hidden element shows at %v", r)
	}
	if _, ok := tt.AccessNamed("panel"); ok {
		t.Error("assistive technology reads a panel attached to a hidden element")
	}
}

// A Hidden text inside a paragraph leaves it.
func TestHiddenInline(t *testing.T) {
	tt := NewTester(func() {
		RichText(func() {
			Text("Hello")
			Text(" cruel").Hidden(true)
			Text(" world")
		})
	}, 300, 100)
	if !tt.HasText("Hello world") || tt.HasText("cruel") {
		t.Errorf("texts %q", tt.Texts())
	}
}

// A Hidden dialog keeps neither the focus nor the window's elements to
// itself.
func TestHiddenDialog(t *testing.T) {
	hide := NewSignal(true)
	tt := NewTester(func() {
		ButtonBase().Label("outside").Style(style.Width(40), style.Height(20))
		Overlay(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Hidden(hide).Modal().Children(func() {
				ButtonBase().Label("inside").Style(style.Width(40), style.Height(20))
			})
		})
	}, 200, 200)
	tt.Key(0, KeyTab)
	if !tt.Focused("outside") {
		t.Error("a hidden dialog kept the focus from the window")
	}
	hide.Set(false)
	tt.Frame()
	if !tt.Focused("inside") {
		t.Error("the dialog shown did not take the focus")
	}
}

// An element turning Invisible gives up the focus, as a Hidden one does:
// Enter presses it no more.
func TestInvisibleGivesUpTheFocus(t *testing.T) {
	hide, clicks := NewSignal(false), 0
	tt := NewTester(func() {
		ButtonBase().Label("b").Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(40), style.Height(20), style.Invisible(hide.Get())) })).
			OnClick(func() { clicks++ })
	}, 100, 100)
	tt.Key(0, KeyTab)
	if !tt.Focused("b") {
		t.Fatal("Tab did not focus the button")
	}
	hide.Set(true)
	tt.Frame()
	if tt.e.focused != 0 {
		t.Error("the focus stayed in an element that turned invisible")
	}
	tt.Key(0, KeyEnter)
	if clicks != 0 {
		t.Error("Enter pressed an invisible button")
	}
}
