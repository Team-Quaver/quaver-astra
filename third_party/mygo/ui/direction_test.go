package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// TestDirection lays a window out right to left: rows from the right,
// Start at the right, absolute elements placed from neither side at the
// right, an element given its own direction left to right, and texts
// aligned to the right whatever they read.
func TestDirection(t *testing.T) {
	var dir Direction
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Align(style.Start)).Children(func() {
			Row().Label("row").Style(style.Width(300), style.Gap(10)).Children(func() {
				Box().Label("a").Style(style.Width(50), style.Height(20))
				Box().Label("b").Style(style.Width(50), style.Height(20))
			})
			Row().Label("ltr").Direction(LeftToRight).Style(style.Width(300)).Children(func() {
				dir = cur().Direction()
				Box().Label("c").Style(style.Width(50), style.Height(20))
			})
			Box().Label("narrow").Style(style.Width(80), style.Height(10))
			Text("Hello").Label("hello").Style(style.Width(200))
			Box().Style(style.Width(300), style.Height(50)).Children(func() {
				Box().Label("abs").Style(style.Position(style.Absolute), style.Width(30), style.Height(30))
			})
		})
	}, 400, 300)
	x := func(s string) float32 { return tt.e.absRect(tt.find(s)).X }
	if x("a") != 0 || x("b") != 60 || x("narrow") != 0 {
		t.Fatalf("left to right: a at %v, b at %v, narrow at %v", x("a"), x("b"), x("narrow"))
	}
	tt.SetDirection(RightToLeft)
	// The row is at the right of the column, its children from its right.
	if x("a") != 350 || x("b") != 290 {
		t.Errorf("the row from the right: a at %v, b at %v", x("a"), x("b"))
	}
	if x("narrow") != 320 {
		t.Errorf("Start across a column is the right: %v", x("narrow"))
	}
	if x("c") != 100 || dir != LeftToRight {
		t.Errorf("given left to right: c at %v, %v", x("c"), dir)
	}
	if x("abs") != 370 {
		t.Errorf("placed from neither side: %v", x("abs"))
	}
	if l := tt.e.shape(tt.find("hello"), 200); l.Params.Align != text.Right || !l.Params.RTL {
		t.Errorf("the text aligns %v, RTL %v", l.Params.Align, l.Params.RTL)
	}
	tt.SetDirection(LeftToRight)
	if x("a") != 0 {
		t.Errorf("back left to right: a at %v", x("a"))
	}
}

// TestDirectionScrolls starts scrolling sideways at the right, right to
// left.
func TestDirectionScrolls(t *testing.T) {
	tt := NewTester(func() {
		Row().Label("strip").Style(style.Width(100), style.Height(20), style.Overflow(style.ScrollX)).Children(func() {
			for i := range 5 {
				Box().Label(string(rune('a'+i))).Style(style.Width(50), style.Height(20), style.NoShrink(true))
			}
		})
	}, 200, 100)
	tt.SetDirection(RightToLeft)
	strip := tt.find("strip")
	if sx := tt.e.x(strip).scrollX; sx != 150 {
		t.Errorf("scrolled to %v, not the right end", sx)
	}
	// The strip is at the window's right, its first item at its right.
	if r, s := tt.e.absRect(tt.find("a")), tt.e.absRect(strip); r.X+r.W != s.X+s.W {
		t.Errorf("the first item shows at %v, the strip at %v", r, s)
	}
}

// TestDirectionKeysAndMenus moves along the line with the arrows the way
// they point, and opens menus at the start of what opens them, to the
// left of the pointer.
func TestDirectionKeysAndMenus(t *testing.T) {
	tab := NewSignal(0)
	v := NewSignal(0.5)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Align(style.Start), style.Padding(20)).Children(func() {
			Tabs(tab, "One", "Two", "Three")
			Slider(v, 0, 1).Label("Volume").Style(style.Width(200))
			MenuButton("Actions", func(m *Menu) { m.Item("Rename") })
			Box().Label("canvas").Style(style.Width(300), style.Height(100)).ContextMenu(func(m *Menu) { m.Item("Paste") })
		})
	}, 400, 400)
	tt.SetDirection(RightToLeft)
	tt.Click("One")
	tt.Key(0, KeyLeft)
	if tab.Peek() != 1 {
		t.Errorf("Left chose tab %d", tab.Peek())
	}
	tt.Click("Volume")
	before := v.Peek()
	tt.Key(0, KeyLeft)
	if v.Peek() <= before {
		t.Errorf("Left took the slider from %v to %v", before, v.Peek())
	}
	// The system's menu is told; a drawn one opens to the left.
	tt.SetSystemMenus(true)
	tt.RightClick("canvas")
	if m := tt.SystemMenu(); m == nil || !m.RightToLeft {
		t.Errorf("the system's menu: %+v", m)
	}
	tt.Key(0, KeyEscape)
	tt.h.menu = nil
	tt.SetSystemMenus(false)
	at, _ := tt.Find("canvas")
	tt.RightClickAt(at.Center())
	if r, ok := tt.Find("Paste"); !ok || r.X > at.Center().X {
		t.Errorf("the drawn menu's item at %v, the pointer at %v", r, at.Center())
	}
	tt.Key(0, KeyEscape)
	tt.Click("Actions")
	button, _ := tt.Find("Actions")
	panel := tt.e.n(tt.find("Rename"))
	for panel.parent != 0 {
		panel = tt.e.n(panel.parent)
	}
	if right := panel.x + panel.w; right < button.X+button.W-1 || right > button.X+button.W+1 {
		t.Errorf("the menu ends at %v, the button at %v", right, button.X+button.W)
	}
}

// TestDirectionRouterSlides slides pages in from the left, right to left.
func TestDirectionRouterSlides(t *testing.T) {
	r := NewRouter("/notes")
	tt := transitionTester(r)
	tt.SetDirection(RightToLeft)
	r.Push("/notes/1")
	tt.Advance(50 * time.Millisecond)
	if x := shownX(tt, "Note 1"); x >= 0 {
		t.Errorf("the page comes from the right: %v", x)
	}
}
