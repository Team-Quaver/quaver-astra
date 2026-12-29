package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestWidgetHandlersAreNotOverwritten(t *testing.T) {
	t.Run("Combobox OnFocus keeps blur close and invalid text revert", func(t *testing.T) {
		sel := NewSignal("Apple")
		var cb *TextInputElement
		var events []bool
		var textOnBlur string

		tt := NewTester(func() {
			Row().Style(style.Gap(16), style.Padding(8), style.Align(style.Start)).Children(func() {
				cb = Combobox(sel, []string{"Apple", "Banana", "Cherry"})
				cb.Label("Fruit").Style(style.Width(140)).OnFocus(func(in bool) {
					events = append(events, in)
					if !in {
						textOnBlur = cb.ed.text
					}
				})
				Button("Other").Style(style.Width(80), style.Height(30))
			})
		}, 320, 260)
		defer tt.Close()

		if err := tt.Click("Fruit"); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText("Banana") {
			t.Fatalf("combobox popup did not open on click: %q", tt.Texts())
		}
		tt.Type("Ban")
		tt.Frame()
		if !tt.HasText("Banana") {
			t.Fatalf("combobox popup should stay open while matching: %q", tt.Texts())
		}

		tt.Key(0, KeyTab)
		tt.Frame()

		if tt.HasText("Banana") {
			t.Fatal("combobox popup stayed open after blur when app attached OnFocus")
		}
		if got := cb.ed.text; got != "Apple" {
			t.Fatalf("combobox text after blur = %q, want reverted %q", got, "Apple")
		}
		if textOnBlur != "Apple" {
			t.Fatalf("app OnFocus(false) saw %q, want reverted %q", textOnBlur, "Apple")
		}
		want := []bool{true, false}
		if !slices.Equal(events, want) {
			t.Fatalf("app OnFocus events = %v, want %v", events, want)
		}
	})

	t.Run("SelectBase Item OnHover and OnFocus keep hover focus and active option tracking", func(t *testing.T) {
		sel := NewSignal("a")
		var hovered, focused []bool
		var itemB Element
		var selParts *SelectParts[string]

		tt := NewTester(func() {
			Column().Style(style.Padding(8)).Children(func() {
				s := SelectBase(sel)
				selParts = s
				s.Trigger.Label("Pick").Style(style.Width(120), style.Height(30))
				s.Popup(func(panel Element) {
					panel.Style(style.Width(120), style.Background(style.RGB(255, 255, 255)))
					s.Item("a").Label("OptA").Style(style.Height(28))
					itemB = s.Item("b").Label("OptB").Style(style.Height(28)).
						OnHover(func(in bool) { hovered = append(hovered, in) }).
						OnFocus(func(in bool) { focused = append(focused, in) })
				})
			})
		}, 300, 260)
		defer tt.Close()
		tt.UseScreenReader()

		if err := tt.Click("Pick"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		b := itemB.Bounds()
		tt.MoveTo(Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		tt.Frame()

		if tt.e.focused != itemB.id {
			t.Fatalf("hovered SelectBase item did not receive focus (focused=%d, want %d)", tt.e.focused, itemB.id)
		}
		if selParts.hi.Peek() != itemB.id {
			t.Fatalf("SelectBase active option hi = %d, want %d", selParts.hi.Peek(), itemB.id)
		}
		if info, ok := tt.AccessNamed("OptB"); !ok || !info.Selected {
			t.Fatalf("SelectBase item AccessSelected lost: ok=%v selected=%v", ok, info.Selected)
		}
		if len(hovered) == 0 || !hovered[len(hovered)-1] {
			t.Fatalf("app OnHover did not fire true: %v", hovered)
		}
		if len(focused) == 0 || !focused[len(focused)-1] {
			t.Fatalf("app OnFocus did not fire true: %v", focused)
		}
	})

	t.Run("MenuBase Item OnHover keeps hover focus", func(t *testing.T) {
		open := NewSignal(true)
		var hovered []bool
		var item Element

		tt := NewTester(func() {
			Column().Style(style.Padding(8)).Children(func() {
				m := MenuBase(open)
				m.Trigger.Label("Menu").Style(style.Width(100), style.Height(30))
				m.Popup(func(panel Element) {
					panel.Style(style.Width(120), style.Background(style.RGB(255, 255, 255)))
					m.Item().Label("First").Style(style.Height(28))
					item = m.Item().Label("Second").Style(style.Height(28)).
						OnHover(func(in bool) { hovered = append(hovered, in) })
				})
			})
		}, 300, 260)
		defer tt.Close()

		tt.Frame()
		b := item.Bounds()
		tt.MoveTo(Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		tt.Frame()

		if tt.e.focused != item.id {
			t.Fatalf("hovered MenuBase item did not receive focus (focused=%d, want %d)", tt.e.focused, item.id)
		}
		if len(hovered) == 0 || !hovered[len(hovered)-1] {
			t.Fatalf("app OnHover did not fire true: %v", hovered)
		}
	})

	t.Run("Text OnHover and OnFocus before Selectable are preserved alongside selection behavior", func(t *testing.T) {
		var txt, other Element
		var hovers, focuses []bool
		var keys int

		tt := NewTester(func() {
			Column().Style(style.Gap(12), style.Padding(8)).Children(func() {
				txt = Text("hello world").Style(style.Width(160), style.Height(28)).
					OnHover(func(in bool) { hovers = append(hovers, in) }).
					OnFocus(func(in bool) { focuses = append(focuses, in) }).
					OnKey(func(k KeyEvent) bool {
						if k.Key == KeyK {
							keys++
							return true
						}
						return false
					}).
					Selectable().
					Selectable()
				other = Button("Other").Style(style.Width(80), style.Height(30))
			})
		}, 300, 200)
		defer tt.Close()

		tt.Frame()
		b := txt.Bounds()
		tt.MoveTo(Point{X: b.X + 10, Y: b.Y + b.H/2})
		tt.Frame()
		if len(hovers) == 0 || !hovers[len(hovers)-1] {
			t.Fatalf("app OnHover before Selectable was overwritten: %v", hovers)
		}

		// Drag to select text, press KeyK, then blur to Other and confirm selection clears.
		tt.Drag(Point{X: b.X + 4, Y: b.Y + b.H/2}, Point{X: b.X + 60, Y: b.Y + b.H/2})
		tt.Frame()
		if len(focuses) == 0 || !focuses[len(focuses)-1] {
			t.Fatalf("app OnFocus before Selectable was overwritten: %v", focuses)
		}
		tn := tt.e.ext[txt.id].widget.(*textNode)
		if tn.anchor == tn.caret {
			t.Fatal("Selectable text did not select on drag")
		}
		tt.Key(0, KeyK)
		if keys != 1 {
			t.Fatalf("app OnKey before Selectable was overwritten: keys=%d, want 1", keys)
		}
		other.Focus()
		tt.Frame()
		if tn.anchor != tn.caret {
			t.Fatalf("Selectable text did not clear selection on blur: anchor=%d caret=%d", tn.anchor, tn.caret)
		}
		if len(focuses) < 2 || focuses[len(focuses)-1] {
			t.Fatalf("app OnFocus(false) did not run on blur: %v", focuses)
		}
	})

	t.Run("Box OnFocus before Selectable is preserved", func(t *testing.T) {
		var box, other Element
		var focuses []bool

		tt := NewTester(func() {
			Column().Style(style.Gap(12), style.Padding(8)).Children(func() {
				box = Column().Style(style.Width(160), style.Height(40)).
					OnFocus(func(in bool) { focuses = append(focuses, in) }).
					Selectable().
					Children(func() {
						Text("selectable inside box")
					})
				other = Button("Other").Style(style.Width(80), style.Height(30))
			})
		}, 300, 200)
		defer tt.Close()

		box.Focus()
		tt.Frame()
		other.Focus()
		tt.Frame()

		want := []bool{true, false}
		if !slices.Equal(focuses, want) {
			t.Fatalf("Box OnFocus before Selectable was overwritten: %v, want %v", focuses, want)
		}
	})

	t.Run("chaining OnHover, OnFocus, OnPress, and OnPointerMove runs in order and ignores nil", func(t *testing.T) {
		var el, other Element
		var order []string

		tt := NewTester(func() {
			Column().Style(style.Gap(8), style.Padding(8)).Children(func() {
				el = Button("Target").Style(style.Width(120), style.Height(32)).
					OnHover(func(in bool) {
						if in {
							order = append(order, "hover1")
						}
					}).
					OnHover(nil).
					OnHover(func(in bool) {
						if in {
							order = append(order, "hover2")
						}
					}).
					OnPointerMove(func(float32, float32) { order = append(order, "move1") }).
					OnPointerMove(nil).
					OnPointerMove(func(float32, float32) { order = append(order, "move2") }).
					OnPress(func(down bool) {
						if down {
							order = append(order, "press1")
						}
					}).
					OnPress(nil).
					OnPress(func(down bool) {
						if down {
							order = append(order, "press2")
						}
					}).
					OnFocus(func(in bool) {
						if in {
							order = append(order, "focus1")
						}
					}).
					OnFocus(nil).
					OnFocus(func(in bool) {
						if in {
							order = append(order, "focus2")
						}
					})
				other = Button("Other").Style(style.Width(80), style.Height(30))
			})
		}, 300, 200)
		defer tt.Close()

		other.Focus()
		tt.Frame()
		order = nil

		b := el.Bounds()
		pt := Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
		tt.MoveTo(pt)
		wantMove := []string{"hover1", "hover2", "move1", "move2"}
		if !slices.Equal(order, wantMove) {
			t.Fatalf("chained hover/move order = %v, want %v", order, wantMove)
		}
		order = nil
		tt.PressButton(pt, 0, 1)
		tt.ReleaseButton(pt, 0)
		tt.Frame()

		wantPress := []string{"move1", "move2", "focus1", "focus2", "press1", "press2"}
		if !slices.Equal(order, wantPress) {
			t.Fatalf("chained focus/press order = %v, want %v", order, wantPress)
		}
	})
}
