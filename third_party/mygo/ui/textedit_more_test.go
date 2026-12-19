package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestTextAreaLaysOutParagraphsInView opens, scrolls and types in a text
// of 20,000 paragraphs, laying out only those in view.
func TestTextAreaLaysOutParagraphsInView(t *testing.T) {
	s := NewSignal(strings.Repeat("a paragraph of the text\n", 20000))
	before := Stats{}
	tt := NewTester(func() {
		TextArea(s).Label("area").Style(style.Width(300), style.Height(200))
	}, 400, 300)
	if d := diff(tt.Stats(), before); d.Shaped > 30 {
		t.Fatalf("opening shaped %d paragraphs, want those in view", d.Shaped)
	}
	ed := editOf(t, tt, "area")
	box := box(t, tt, "area")
	mid := Point{box.X + 50, box.Y + 50}
	before = tt.Stats()
	tt.Scroll(mid, 0, 400)
	if d := diff(tt.Stats(), before); d.Shaped == 0 || d.Shaped > 30 {
		t.Fatalf("scrolling 400 DIPs shaped %d paragraphs", d.Shaped)
	}
	if ed.scrollY < 300 {
		t.Fatalf("scrolled to %v", ed.scrollY)
	}
	tt.Focus("area")
	before = tt.Stats()
	tt.Key(Ctrl, KeyEnd)
	if d := diff(tt.Stats(), before); d.Shaped > 30 {
		t.Fatalf("going to the end shaped %d paragraphs", d.Shaped)
	}
	if ed.caret != ed.n() || ed.scrollY+ed.viewH < ed.height()-1 {
		t.Fatalf("the caret at the end is not in view: scroll %v of %v", ed.scrollY, ed.height())
	}
	if ed.laid > maxLaid {
		t.Fatalf("keeps %d layouts", ed.laid)
	}
	before = tt.Stats()
	tt.Type("x")
	if d := diff(tt.Stats(), before); d.Shaped != 1 {
		t.Fatalf("a key typed shaped %d paragraphs", d.Shaped)
	}
	if !strings.HasSuffix(s.Peek(), "text\nx") {
		t.Fatal("typed at the end", s.Peek()[len(s.Peek())-10:])
	}
	// Going back to the start lays the first paragraphs out again.
	tt.Key(Ctrl, KeyHome)
	if ed.caret != 0 || ed.scrollY != 0 {
		t.Fatalf("caret %d, scroll %v", ed.caret, ed.scrollY)
	}
}

// commandEnabled asks, as the Edit menu does before it shows, whether the
// focused element takes a command.
func commandEnabled(tt *Tester, name string) bool {
	return tt.e.event(platform.SurfaceEvent{Kind: platform.SurfaceCommandEnabled, Text: name})
}

func TestTextInputEditCommands(t *testing.T) {
	v := NewSignal("hello world")
	ro := NewSignal("read only")
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(v).Label("field").Style(style.Width(300))
			TextInput(ro).ReadOnly(true).Label("ro").Style(style.Width(300))
		})
	}, 400, 200)
	tt.Focus("field")
	if commandEnabled(tt, "copy") || commandEnabled(tt, "cut") || commandEnabled(tt, "undo") {
		t.Fatal("copy, cut or undo enabled without a selection or an edit")
	}
	if !commandEnabled(tt, "selectAll") {
		t.Fatal("select all disabled")
	}
	tt.SetClipboard("")
	if commandEnabled(tt, "paste") {
		t.Fatal("paste enabled with an empty clipboard")
	}
	if !tt.Command("selectAll") || !tt.Command("copy") || tt.Clipboard() != "hello world" {
		t.Fatal("select all and copy", tt.Clipboard())
	}
	if !commandEnabled(tt, "cut") || !commandEnabled(tt, "paste") || !commandEnabled(tt, "delete") {
		t.Fatal("cut, paste or delete disabled with a selection and a clipboard")
	}
	tt.Command("cut")
	if v.Peek() != "" {
		t.Fatal("cut", v.Peek())
	}
	tt.Command("paste")
	tt.Command("paste")
	if v.Peek() != "hello worldhello world" {
		t.Fatal("paste", v.Peek())
	}
	if !commandEnabled(tt, "undo") {
		t.Fatal("undo disabled after edits")
	}
	tt.Command("undo")
	if v.Peek() != "hello world" {
		t.Fatal("undo", v.Peek())
	}
	tt.Command("redo")
	if v.Peek() != "hello worldhello world" {
		t.Fatal("redo", v.Peek())
	}
	tt.Command("selectAll")
	tt.Command("delete")
	if v.Peek() != "" {
		t.Fatal("delete", v.Peek())
	}
	if tt.Command("bold") {
		t.Fatal("a text input took bold")
	}

	tt.Focus("ro")
	tt.Command("selectAll")
	if !commandEnabled(tt, "copy") || commandEnabled(tt, "cut") || commandEnabled(tt, "paste") || commandEnabled(tt, "delete") {
		t.Fatal("a read-only input takes edits, or does not copy")
	}
	tt.Command("copy")
	if tt.Clipboard() != "read only" {
		t.Fatal("copy from read only", tt.Clipboard())
	}
}

func TestTextInputContextMenu(t *testing.T) {
	v := NewSignal("hello world")
	tt := NewTester(func() {
		Column().Style(style.Padding(10)).Children(func() {
			TextInput(v).Label("field").Style(style.Width(300))
			TextArea(NewSignal("")).Label("custom").ContextMenu(func(m *Menu) {
				m.Item("Mine")
				m.Separator()
				m.EditItems()
			})
		})
	}, 400, 300)
	tt.SetClipboard("")
	if err := tt.RightClick("field"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("field") {
		t.Fatal("a right click did not focus the input")
	}
	got := tt.Menu()
	for _, want := range []string{"Cut", "Copy", "Paste", "Select All"} {
		if !slices.Contains(got, want) {
			t.Fatalf("the menu %q has no %q", got, want)
		}
	}
	if err := tt.ChooseMenuItem("Copy"); err == nil {
		t.Fatal("copy enabled without a selection")
	}
	if err := tt.ChooseMenuItem("Select All"); err != nil {
		t.Fatal(err)
	}
	if a, b := editOf(t, tt, "field").sel(); a != 0 || b != 11 {
		t.Fatal("select all", a, b)
	}
	// A right click within the selection keeps it, and copy is enabled.
	tt.RightClick("field")
	if err := tt.ChooseMenuItem("Cut"); err != nil {
		t.Fatal(err)
	}
	if v.Peek() != "" || tt.Clipboard() != "hello world" {
		t.Fatal("cut from the menu", v.Peek(), tt.Clipboard())
	}
	tt.RightClick("field")
	tt.ChooseMenuItem("Paste")
	if v.Peek() != "hello world" {
		t.Fatal("paste from the menu", v.Peek())
	}

	// A menu of the app's own, with the editing commands after its item.
	tt.RightClick("custom")
	got = tt.Menu()
	if len(got) < 3 || got[0] != "Mine" || got[1] != "-" || !slices.Contains(got, "Paste") {
		t.Fatalf("custom menu %q", got)
	}
	tt.ChooseMenuItem("Paste")
	if editOf(t, tt, "custom").whole() != "hello world" {
		t.Fatal("paste into the area")
	}
}

func TestOnTextKey(t *testing.T) {
	draft := NewSignal("")
	var sent []string
	var tabs int
	tt := NewTester(func() {
		TextArea(draft).OnTextKey(func(k TextKey) bool {
			switch {
			case k.Key == KeyEnter && k.Mods == 0:
				sent = append(sent, k.Text())
				k.SetText("")
				return true
			case k.Key == KeyTab:
				tabs++
				return true
			}
			return false
		}).Label("composer").Style(style.Width(300))
	}, 400, 300)
	tt.Focus("composer")
	tt.Type("hi")
	tt.Key(Shift, KeyEnter)
	tt.Type("there")
	if draft.Peek() != "hi\nthere" {
		t.Fatal("Shift+Enter breaks the line", draft.Peek())
	}
	tt.Key(0, KeyEnter)
	if !slices.Equal(sent, []string{"hi\nthere"}) || draft.Peek() != "" {
		t.Fatal("Enter sends", sent, draft.Peek())
	}
	tt.Key(0, KeyTab)
	if tabs != 1 || !tt.Focused("composer") || draft.Peek() != "" {
		t.Fatal("Tab taken", tabs, draft.Peek())
	}
	// Keys an input method composes with are its own.
	tt.Compose("に", 1)
	tt.Key(0, KeyEnter)
	if len(sent) != 1 {
		t.Fatal("Enter while composing reached OnTextKey")
	}
	// A TextKey kept is not valid after its function.
	var kept TextKey
	tt2 := NewTester(func() {
		TextInput(NewSignal("x")).OnTextKey(func(k TextKey) bool { kept = k; return false }).Label("f")
	}, 300, 100)
	tt2.Focus("f")
	tt2.Key(0, KeyLeft)
	defer func() {
		if recover() == nil {
			t.Fatal("a kept TextKey did not panic")
		}
	}()
	kept.Text()
}

// TestCaretBlinks blinks the caret on the window's clock, and asks for no
// frames while the window is in the background.
func TestCaretBlinks(t *testing.T) {
	v := NewSignal("text")
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(v).Label("field").Style(style.Width(300))
			Button("other")
		})
	}, 400, 200)
	tt.Focus("field")
	id := editOf(t, tt, "field").id
	if !tt.e.caretShown(id) {
		t.Fatal("no caret after focus")
	}
	// Each frame of the Tester takes 16ms of its clock too.
	tt.Advance(blinkInterval - 40*time.Millisecond)
	if !tt.e.caretShown(id) {
		t.Fatal("the caret hid early")
	}
	before := tt.Stats()
	tt.Advance(40 * time.Millisecond)
	if tt.e.caretShown(id) {
		t.Fatal("the caret did not blink")
	}
	if d := diff(tt.Stats(), before); d.Painted > 3 || d.Measured != 0 || d.Shaped != 0 {
		t.Fatalf("a blink painted %d, measured %d, shaped %d", d.Painted, d.Measured, d.Shaped)
	}
	tt.Advance(blinkInterval)
	if !tt.e.caretShown(id) {
		t.Fatal("the caret did not show again")
	}
	// Typing shows it for a whole blink.
	tt.Advance(blinkInterval)
	if tt.e.caretShown(id) {
		t.Fatal("the caret did not hide")
	}
	tt.Type("x")
	if !tt.e.caretShown(id) {
		t.Fatal("typing did not show the caret")
	}
	tt.Advance(blinkInterval - 40*time.Millisecond)
	if !tt.e.caretShown(id) {
		t.Fatal("the caret hid within a blink of typing")
	}
	// In the background: no caret, no timer, no frames.
	tt.SetFocused(false)
	if tt.e.blink.cancel != nil {
		t.Fatal("blinking in the background")
	}
	before = tt.Stats()
	tt.Advance(10 * blinkInterval)
	if d := diff(tt.Stats(), before); d.Painted != 0 {
		t.Fatalf("painted %d nodes in the background", d.Painted)
	}
	tt.SetFocused(true)
	if !tt.Focused("field") || !tt.e.caretShown(id) || tt.e.blink.cancel == nil {
		t.Fatal("the caret did not come back with the window")
	}
	// Another element focused: no blinking.
	tt.Focus("other")
	tt.Advance(blinkInterval)
	if tt.e.blink.cancel != nil {
		t.Fatal("blinking without a text input focused")
	}
}

// TestTextAreaInputMethodClient reads and edits a text area as the
// system's input methods do, beyond the caret's paragraph.
func TestTextAreaInputMethodClient(t *testing.T) {
	s := NewSignal("one\ntwo😀\nthree")
	tt := NewTester(func() {
		TextArea(s).Label("area").Style(style.Width(300), style.Height(200))
	}, 400, 300)
	tt.Focus("area")
	c := tt.TextInputState().Client
	if c == nil {
		t.Fatal("no client")
	}
	all, r := c.TextForRange(TextInputRange{Start: 0, End: 1000})
	if all != "one\ntwo😀\nthree" || r.End != 15 {
		t.Fatal("whole text", all, r)
	}
	// The bounds of a rune of another paragraph, below the caret's first.
	b0, _, ok0 := c.BoundsForRange(TextInputRange{Start: 0, End: 1})
	b2, actual, ok2 := c.BoundsForRange(TextInputRange{Start: 10, End: 11})
	if !ok0 || !ok2 || b2.Y <= b0.Y || b2.W <= 0 || actual != (TextInputRange{Start: 10, End: 11}) {
		t.Fatal("bounds", b0, b2, actual)
	}
	// A surrogate pair's bounds take the whole rune.
	if _, a, _ := c.BoundsForRange(TextInputRange{Start: 7, End: 8}); a != (TextInputRange{Start: 7, End: 9}) {
		t.Fatal("bounds of a rune", a)
	}
	if i, ok := c.IndexForPoint(b2.X+1, b2.Y+b2.H/2); !ok || i != 10 {
		t.Fatal("index for point", i)
	}
	// An on-screen keyboard selects, and the input follows.
	c.(platform.TextSelectionSetter).SetTextSelection(TextInputRange{Start: 4, End: 7})
	tt.Frame()
	if a, b := editOf(t, tt, "area").sel(); a != 4 || b != 7 {
		t.Fatal("set selection", a, b)
	}
	if sel := c.Selection(); sel.Range != (TextInputRange{Start: 4, End: 7}) {
		t.Fatal("selection", sel)
	}
	// A composition in the first paragraph, while the caret was in the
	// second: one step of the history.
	c.SetMarkedText(&TextInputRange{Start: 0, End: 3}, "o", TextInputRange{Start: 1, End: 1})
	c.SetMarkedText(nil, "on", TextInputRange{Start: 2, End: 2})
	tt.Frame()
	if m, ok := c.MarkedRange(); !ok || m != (TextInputRange{Start: 0, End: 2}) || s.Peek() != "\ntwo😀\nthree" {
		t.Fatal("marked", m, s.Peek())
	}
	if all, _ := c.TextForRange(TextInputRange{Start: 0, End: 1000}); all != "on\ntwo😀\nthree" {
		t.Fatal("document while composing", all)
	}
	c.UnmarkText()
	c.ReplaceText(nil, "ONE")
	tt.Frame()
	if s.Peek() != "ONE\ntwo😀\nthree" && s.Peek() != "onONE\ntwo😀\nthree" {
		t.Fatal("commit", s.Peek())
	}
	tt.Key(Cmd, KeyZ)
	if s.Peek() != "one\ntwo😀\nthree" {
		t.Fatal("the composition is not one step", s.Peek())
	}
}
