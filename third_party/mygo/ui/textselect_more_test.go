package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// TestSelectableTripleClickSelectsParagraph checks that a triple click
// selects the paragraph to its newline, not the line it wrapped onto, and
// that its drag extends by paragraphs, in a container and on a Text alone.
func TestSelectableTripleClickSelectsParagraph(t *testing.T) {
	const first = "The first paragraph is long enough to wrap onto lines of its own.\n"
	const s = first + "Second.\nThird one."
	for _, shared := range []bool{true, false} {
		tt := NewTester(func() {
			col := Column().Style(style.Width(160))
			if shared {
				col.Selectable().Children(func() { Text(s) })
			} else {
				col.Children(func() { Text(s).Selectable() })
			}
		}, 300, 400)
		at := strings.Index(first, "lines") // ASCII: bytes are runes
		p := textAt(t, tt, s, at)
		if p.Y <= textAt(t, tt, s, 0).Y {
			t.Fatalf("shared %v: %q did not wrap before %d", shared, first, at)
		}
		tt.PressButton(p, 0, 3)
		tt.ReleaseButton(p, 0)
		if got := copied(tt); got != first {
			t.Fatalf("shared %v: a triple click copied %q, want %q", shared, got, first)
		}
		tt.PressButton(p, 0, 3)
		end := textAt(t, tt, s, len(s)-2)
		tt.MoveTo(end)
		tt.ReleaseButton(end, 0)
		if got := copied(tt); got != s {
			t.Fatalf("shared %v: a triple click's drag copied %q, want %q", shared, got, s)
		}
	}
}

// TestSelectableContainerOrderAndOverlap drags on a text placed over
// another, which takes it, and copies all of them in the order they were
// built, an empty text too.
func TestSelectableContainerOrderAndOverlap(t *testing.T) {
	tt := NewTester(func() {
		Box().Selectable().Style(style.Width(300), style.Height(150)).Children(func() {
			Text("Built first").Style(style.Position(style.Absolute), style.Top(80))
			Text("Underneath").Style(style.Height(30))
			Text("On top").Style(style.Position(style.Absolute), style.Width(250))
			Text("")
		})
	}, 400, 200)
	selectBetween(t, tt, "On top", 0, "On top", 6)
	if got := copied(tt); got != "On top" {
		t.Fatalf("the covered text took the drag: %q", got)
	}
	tt.Key(Cmd, KeyA)
	if got := copied(tt); got != "Built first\nUnderneath\nOn top\n" {
		t.Fatalf("copy lost the order they were built in, or the empty text: %q", got)
	}
}

// A ContextMenu on a Selectable container replaces its text's Copy and
// Select All, and EditItems puts them back where the menu wants them: its
// own item reaches its function, Copy copies the selection. Text without a
// ContextMenu keeps its own menu, and an element around the container
// keeps its menu beside the text.
func TestSelectableTextContextMenu(t *testing.T) {
	replied := 0
	tt := NewTester(func() {
		Column().ContextMenu(func(m *Menu) { m.Item("Bubble") }).Style(style.Padding(20), style.Gap(10)).Children(func() {
			Column().Selectable().ContextMenu(func(m *Menu) {
				m.Item("Reply").OnClick(func() { replied++ })
				m.Separator()
				m.EditItems()
				m.Separator()
				m.Item("After")
			}).Style(style.Gap(10)).Children(func() {
				Text("Alpha")
				Text("Beta")
			})
			Column().Selectable().Children(func() { Text("Gamma") })
		})
	}, 300, 200)
	selectBetween(t, tt, "Alpha", 0, "Beta", 4)
	p := textAt(t, tt, "Beta", 2)
	tt.RightClickAt(p)
	if want := []string{"Reply", "-", "Copy", "-", "Select All", "-", "After"}; !slices.Equal(tt.Menu(), want) {
		t.Fatalf("menu %q, want %q", tt.Menu(), want)
	}
	if err := tt.ChooseMenuItem("Reply"); err != nil {
		t.Fatal(err)
	}
	if replied != 1 {
		t.Errorf("Reply reached the menu's function %d times", replied)
	}
	tt.RightClickAt(p)
	tt.SetClipboard("")
	if err := tt.ChooseMenuItem("Copy"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "Alpha\nBeta" || replied != 1 {
		t.Errorf("Copy copied %q; Reply ran %d times", got, replied)
	}
	// Select All from the custom menu selects the container's text.
	tt.ClickAt(textAt(t, tt, "Alpha", 1))
	tt.RightClickAt(p)
	if err := tt.ChooseMenuItem("Select All"); err != nil {
		t.Fatal(err)
	}
	if got := copied(tt); got != "Alpha\nBeta" {
		t.Errorf("after Select All, copied %q", got)
	}
	tt.RightClickAt(textAt(t, tt, "Gamma", 2))
	if want := []string{"Copy", "-", "Select All"}; !slices.Equal(tt.Menu(), want) {
		t.Errorf("menu of text without one %q, want %q", tt.Menu(), want)
	}
	tt.CloseMenu()
	tt.RightClickAt(Point{5, 5})
	if want := []string{"Bubble"}; !slices.Equal(tt.Menu(), want) {
		t.Errorf("menu beside the text %q, want %q", tt.Menu(), want)
	}
}

// The selection of a text input shows over its TextBackground.
func TestInputSelectionShowsOverTextBackground(t *testing.T) {
	highlight, background := style.RGB(255, 200, 0), style.RGB(80, 80, 80)
	for _, multiline := range []bool{false, true} {
		value := NewSignal("test.go")
		var input Element
		tt := NewTester(func() {
			st := style.Of(style.Grow(1), style.TextBackground(background), style.SelectionColor(highlight))
			if multiline {
				input = TextArea(value).Style(st).AutoFocus()
			} else {
				input = TextInput(value).Style(st).AutoFocus()
			}
		}, 200, 100)
		for _, sel := range [][2]int{{1, 6}, {0, 7}} {
			tt.Key(Cmd, KeyA)
			tt.Key(0, KeyLeft)
			for range sel[0] {
				tt.Key(0, KeyRight)
			}
			for range sel[1] - sel[0] {
				tt.Key(Shift, KeyRight)
			}
			if selectionPixels(tt, highlight, input.Bounds()) == 0 {
				t.Errorf("multiline %v: the background covers the selection %v", multiline, sel)
			}
		}
	}
}

// A composition's underline and the caret stay above a text input's
// TextBackground and glyphs.
func TestInputBackgroundPreservesCompositionAndCaret(t *testing.T) {
	ink, caretColor := style.RGB(220, 0, 0), style.RGB(0, 180, 0)
	for _, multiline := range []bool{false, true} {
		value := NewSignal("ab")
		tt := NewTester(func() {
			st := style.Of(style.Grow(1), style.TextBackground(style.RGB(80, 80, 80)), style.TextColor(ink), style.CaretColor(caretColor))
			if multiline {
				TextArea(value).Style(st).AutoFocus()
			} else {
				TextInput(value).Style(st).AutoFocus()
			}
		}, 200, 100)
		tt.Compose("xy", 2)
		glyphs, underline, caret := -1, -1, -1
		for i, op := range tt.scene().Ops {
			if op.Kind == scene.OpGlyphs {
				glyphs = i
			}
			if op.Kind != scene.OpFill {
				continue
			}
			if op.Rect.H <= 2 && op.Rect.W > 2 && underline < 0 {
				underline = i
			}
			if op.Color == sceneColor(caretColor) && op.Rect.H > 2 {
				caret = i
			}
		}
		if glyphs < 0 || underline <= glyphs || caret <= underline {
			t.Errorf("multiline %v: glyphs %d, composition underline %d, caret %d", multiline, glyphs, underline, caret)
		}
	}
}
