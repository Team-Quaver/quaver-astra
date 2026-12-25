package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// popupRects returns the boxes of what the open layers of tt hold, closing
// ones included.
func popupRects(tt *Tester) []Rect {
	var out []Rect
	var walk func(id nodeID)
	walk = func(id nodeID) {
		out = append(out, tt.e.absRect(id))
		for c := tt.e.n(id).first; c != 0; c = tt.e.n(c).next {
			walk(c)
		}
	}
	for _, l := range tt.e.layers {
		walk(l.root)
	}
	return out
}

// TestDirectionInPopups opens what elements open above the window from
// inside an element with a direction of its own: it goes where it does in
// a window with that direction.
func TestDirectionInPopups(t *testing.T) {
	for _, tc := range []struct {
		name string
		view func(dir *Direction)
		open func(tt *Tester)
	}{
		{"select", func(*Direction) {
			Select(NewSignal("Two"), []string{"One", "Two", "Number three"}).Label("Pick").Style(style.Width(200))
		}, func(tt *Tester) { tt.Click("Pick") }},
		{"menu button", func(*Direction) {
			MenuButton("Actions", func(m *Menu) {
				m.Item("Rename").Shortcut(Ctrl, KeyR)
				m.Submenu("Share", func(m *Menu) { m.Item("Mail") })
			})
		}, func(tt *Tester) {
			tt.Click("Actions")
			tt.Click("Share")
			if !tt.HasText("Mail") {
				t.Errorf("no submenu: %q", tt.Texts())
			}
		}},
		{"context menu", func(*Direction) {
			Box().Label("canvas").Style(style.Width(300), style.Height(100)).ContextMenu(func(m *Menu) {
				m.Item("Paste").Shortcut(Ctrl, KeyV)
			})
		}, func(tt *Tester) { tt.RightClickAt(Point{200, 60}) }},
		{"popover", func(dir *Direction) {
			open := NewSignal(false)
			b := Button("Open").OnClick(func() { open.Set(true) })
			Popover(b, open, func(p Element) {
				p.Style(style.Width(200))
				Row().Children(func() {
					*dir = Current().Direction()
					Text("Name")
					Button("Close").OnClick(func() { open.Set(false) })
				})
			})
		}, func(tt *Tester) { tt.Click("Open") }},
		{"dialog", func(dir *Direction) {
			open := NewSignal(false)
			Button("Open").OnClick(func() { open.Set(true) })
			Dialog(open, func(p Element) {
				*dir = Current().Direction()
				p.Style(style.Width(200))
				Row().Children(func() { Text("Sure?"); Button("OK") })
			})
		}, func(tt *Tester) { tt.Click("Open") }},
		{"tooltip", func(*Direction) {
			Button("Save").Tooltip("Saves the file, and what it took")
		}, func(tt *Tester) { tt.Hover("Save"); tt.Advance(2 * time.Second) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := func(own bool) (*Tester, *Direction) {
				var dir Direction
				tt := NewTester(func() {
					el := Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start), style.Padding(20))
					if own {
						el.Direction(RightToLeft)
					}
					el.Children(func() { tc.view(&dir) })
				}, 400, 400)
				tt.SetSystemMenus(false)
				if !own {
					tt.SetDirection(RightToLeft)
				}
				tc.open(tt)
				tt.Frame()
				return tt, &dir
			}
			window, wantDir := run(false)
			element, gotDir := run(true)
			want, got := popupRects(window), popupRects(element)
			if len(want) < 2 {
				t.Fatalf("nothing opened: %v", want)
			}
			if !slices.Equal(got, want) {
				t.Errorf("in an element laid out right to left\n%v\nin a window\n%v", got, want)
			}
			if *gotDir != *wantDir {
				t.Errorf("Context.Direction in it is %v, want %v", *gotDir, *wantDir)
			}
		})
	}
}

// TestDirectionInOpenPopup changes the direction of the element an open
// popover was opened from, which it follows, and closes it, in which it
// keeps its layout while it goes to its Exit.
func TestDirectionInOpenPopup(t *testing.T) {
	open := NewSignal(true)
	var outer, name, own Element
	var seen []Direction
	tt := NewTester(func() {
		outer = Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Popover(Button("Open"), open, func(p Element) {
				p.Style(style.Width(200), style.Align(style.Stretch), Animate(&Transition{Animation: Animation{Duration: time.Second}, Opacity: true}), style.Exit(style.Opacity(0)))
				Row().Children(func() { name = Text("Name") })
				Row().Direction(LeftToRight).Children(func() { own = Text("Code") })
				Dynamic(func() { seen = append(seen, Current().Direction()) })
			})
		})
	}, 400, 400)
	at := func(el Element) float32 { return el.Bounds().X - tt.e.absRect(tt.e.layers[0].root).X }
	left, code := at(name), at(own)
	outer.Direction(RightToLeft)
	tt.Frame()
	right := at(name)
	if right <= left+50 {
		t.Errorf("right to left, the text is at %v in the popover, %v before", right, left)
	}
	if got := at(own); got != code {
		t.Errorf("what has its own direction went from %v to %v", code, got)
	}
	if !slices.Equal(seen, []Direction{LeftToRight, RightToLeft}) {
		t.Errorf("Context.Direction in the popover read %v", seen)
	}
	tt.SetDirection(RightToLeft)
	tt.SetDirection(LeftToRight)
	if len(seen) != 2 {
		t.Errorf("the window's direction, not the popover's, made its content anew: %v", seen)
	}
	open.Set(false)
	tt.Advance(100 * time.Millisecond)
	if len(tt.e.layers) != 1 || !tt.e.layers[0].ghost {
		t.Fatalf("the popover is not closing: %d layers", len(tt.e.layers))
	}
	if got := at(name); got != right {
		t.Errorf("closing, the text went from %v to %v", right, got)
	}
}

// TestLangInPopup opens a popover from inside an element with a language:
// its texts are in it too, follow it, and keep it while it closes. What
// has its own language in it keeps that.
func TestLangInPopup(t *testing.T) {
	open, lang := NewSignal(true), NewSignal("ja")
	var text, own, outside Element
	tt := NewTester(func() {
		Column().Lang(lang).Children(func() {
			Popover(Button("Open"), open, func(p Element) {
				p.Style(Animate(&Transition{Animation: Animation{Duration: time.Second}, Opacity: true}), style.Exit(style.Opacity(0)))
				text, own = Text("直"), Text("직").Lang("ko")
			})
		})
		Popover(Button("Other"), open, func(Element) { outside = Text("直") })
	}, 400, 400)
	of := func(el Element) string { return tt.e.textStyleOf(el.id).ts.Lang }
	if of(text) != "ja" || of(own) != "ko" || of(outside) != "" {
		t.Errorf("the popover's text is in %q, its Korean one in %q, another popover's in %q", of(text), of(own), of(outside))
	}
	lang.Set("zh-TW")
	if tt.e.n(text.id).dirty&dirtyText == 0 {
		t.Error("the popover's text is not shaped anew in its new language")
	}
	tt.Frame()
	if of(text) != "zh-TW" || of(own) != "ko" {
		t.Errorf("after the language changed: %q, %q", of(text), of(own))
	}
	open.Set(false)
	tt.Advance(100 * time.Millisecond)
	if n := len(tt.e.layers); n == 0 || !tt.e.layers[0].ghost {
		t.Fatalf("the popover is not closing: %d layers", n)
	}
	if of(text) != "zh-TW" {
		t.Errorf("closing, the text is in %q", of(text))
	}
}
