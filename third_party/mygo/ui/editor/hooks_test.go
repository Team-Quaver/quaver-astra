package editor

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// OnInput sees keys and typed text before the editor: what it takes the
// editor leaves, the rest goes on as without it.
func TestOnInputTakesKeys(t *testing.T) {
	ct := newEditorTest(t, "", "ab|")
	var texts, keys int
	ct.st.OnInput = func(ev InputEvent) bool {
		switch ev.Kind {
		case InputText:
			texts++
			return ev.Text == "x"
		case InputKeyDown:
			keys++
			return ev.Key == ui.KeyBackspace
		}
		return false
	}
	ct.tt.Frame()
	ct.typ("x")
	ct.key(0, ui.KeyBackspace)
	ct.want("ab|")
	ct.typ("y")
	ct.key(0, ui.KeyLeft)
	ct.want("ab|y")
	if texts != 2 || keys != 2 {
		t.Fatalf("OnInput saw %d texts and %d keys, want 2 and 2", texts, keys)
	}
}

// OnInput hears of an event once, even when what it does with one it
// leaves, as edit the buffer, has the editor run its own handling again on
// the text as it is.
func TestOnInputOnce(t *testing.T) {
	ct := newEditorTest(t, "", "ab|")
	calls := 0
	ct.st.OnInput = func(ev InputEvent) bool {
		if ev.Kind == InputText {
			calls++
			ct.st.Buffer.Edit(Edit{Start: 0, End: 0, Text: ">"})
		}
		return false
	}
	ct.tt.Frame()
	ct.typ("y")
	ct.want(">aby|")
	if calls != 1 {
		t.Fatalf("OnInput heard of the text %d times, want once", calls)
	}
}

// VisibleLines are the lines the last frame showed, scrolled or not.
func TestVisibleLines(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat("line\n", 200))
	lh := float64(ct.st.ed.view.lineHeight)
	first, last := ct.st.VisibleLines()
	if want := int(400 / lh); first != 0 || last != want {
		t.Fatalf("visible lines %d to %d, want 0 to %d", first, last, want)
	}
	ct.st.ScrollTo(50)
	ct.tt.Frame()
	first, last = ct.st.VisibleLines()
	if want := 50 + int(400/lh); first != 50 || last != want {
		t.Fatalf("scrolled, visible lines %d to %d, want 50 to %d", first, last, want)
	}
}

// pixel returns the color of the last frame at x, y in DIPs of an
// editor test's window, 600 wide.
func (ct *editorTest) pixel(x, y float32) (r, g, b uint8) {
	img := ct.tt.Image()
	s := float32(img.Bounds().Dx()) / 600
	c := img.RGBAAt(int(x*s), int(y*s))
	return c.R, c.G, c.B
}

// redTheme paints carets red on white, for tests to find them.
var redTheme = &Theme{Background: style.RGB(255, 255, 255), Cursor: style.RGB(255, 0, 0)}

// A block caret covers the character after it, or a space's width at the
// end of a line, in the color of carets made translucent; an underline
// caret underlines it.
func TestCursorShape(t *testing.T) {
	ct := newEditorTest(t, "", "|abc\nab")
	ct.st.Theme, ct.st.NoActiveLine = redTheme, true
	ct.tt.Frame()
	ed := &ct.st.ed
	cw, lh := ed.view.charWidth, ed.view.lineHeight
	red := func(line, col int, y float32) bool {
		r, g, _ := ct.pixel(ed.textX+(float32(col)+0.6)*cw, float32(line)*lh+y)
		return r > 200 && g < 230
	}
	inBlock := func(line, col int) bool { return red(line, col, 2) }
	if inBlock(0, 0) {
		t.Fatal("a bar caret painted a block")
	}
	ct.st.CursorShape = CursorBlock
	ct.tt.Frame()
	if !inBlock(0, 0) || inBlock(0, 1) {
		t.Fatal("the block caret did not cover the first character alone")
	}
	if r, g, b := ct.pixel(ed.textX+0.6*cw, 2); r < 250 || g < 60 || g != b {
		t.Fatalf("the block caret is %d,%d,%d, not translucent red", r, g, b)
	}
	// At the end of a line, a space's width.
	ct.st.Select(7, 7)
	ct.tt.Frame()
	if !inBlock(1, 2) || inBlock(1, 3) || inBlock(0, 0) {
		t.Fatal("the block caret at the end of a line is not a space wide")
	}
	// An underline under the character, not over it.
	ct.st.CursorShape = CursorUnderline
	ct.st.Select(0, 0)
	ct.tt.Frame()
	if !red(0, 0, lh-1) || red(0, 0, 2) || red(0, 1, lh-1) {
		t.Fatal("the underline caret does not underline the first character alone")
	}
	// Without the keyboard, a block is outlined, not filled.
	ct.st.CursorShape = CursorBlock
	ct.tt.SetFocused(false)
	ct.tt.Frame()
	if ct.st.Focused() || inBlock(0, 0) || !red(0, 0, 0.5) || !red(0, 0, lh-0.5) {
		t.Fatal("the block caret of an unfocused editor is not outlined")
	}
}

// A block caret covers a whole character, with its combining marks.
func TestBlockCaretCombining(t *testing.T) {
	ct := newEditorTest(t, "", "|e\u0301x")
	ct.st.Theme, ct.st.NoActiveLine, ct.st.CursorShape = redTheme, true, CursorBlock
	ct.tt.Frame()
	ed := &ct.st.ed
	l := ed.view.line(0)
	want := ed.view.xOf(l, &l.rows[0], l.toDisp(3, false))
	if w := ed.caretWidth(l, &l.rows[0], 0, ed.view.xOf(l, &l.rows[0], 0)); w != want {
		t.Fatalf("the block caret is %v wide, want %v, that of é", w, want)
	}
}

// An input method replacing text other than the selection, as the accents
// of press and hold replace the letter before the caret, edits the text
// itself: OnInput hears only of text typed at the carets.
func TestOnInputReplacement(t *testing.T) {
	ct := newEditorTest(t, "", "cafe|")
	var typed []string
	ct.st.OnInput = func(ev InputEvent) bool {
		if ev.Kind == InputText {
			typed = append(typed, ev.Text)
		}
		return false
	}
	ct.tt.Frame()
	ct.st.ed.ReplaceText(&ui.TextInputRange{Start: 3, End: 4}, "é")
	ct.want("café|")
	ct.st.ed.ReplaceText(&ui.TextInputRange{Start: 4, End: 4}, "!")
	ct.want("café!|")
	if fmt.Sprint(typed) != "[!]" {
		t.Fatalf("OnInput saw %q, want the text typed at the caret alone", typed)
	}
}

func TestOnInputChord(t *testing.T) {
	ct := newEditorTest(t, "", "ab|")
	var keys []ui.Key
	ct.st.OnInput = func(ev InputEvent) bool {
		if ev.Kind == InputKeyDown {
			keys = append(keys, ev.Key)
		}
		return false
	}
	ct.st.Bindings = []Binding{{Mods: ui.Cmd, Key: ui.KeyK, ThenMods: ui.Cmd, ThenKey: ui.KeyU, Command: Uppercase}}
	ct.tt.Frame()
	ct.st.Select(0, 2)
	ct.key(ui.Cmd, ui.KeyK)
	ct.key(ui.Cmd, ui.KeyU)
	ct.key(0, ui.KeyRight)
	ct.want("AB|")
	if fmt.Sprint(keys) != fmt.Sprint([]ui.Key{ui.KeyK, ui.KeyRight}) {
		t.Fatalf("OnInput saw keys %v, want K and Right", keys)
	}
}

// An on-screen keyboard's cursor (Gboard's space bar swipe, iOS's
// trackpad) moves the selection: typing goes where it put the caret, a
// composition stays in as it was, and Up and Down go from there.
func TestKeyboardMovesSelection(t *testing.T) {
	ct := newEditorTest(t, "", "aaaaaa\naaaaaa\naaaaaa|")
	ct.tt.Frame()
	set, ok := any(&ct.st.ed).(ui.TextInputSelectionSetter)
	if !ok {
		t.Fatal("the editor's selection can't be moved by a keyboard")
	}
	ct.tt.Key(0, ui.KeyUp)
	set.SetTextSelection(ui.TextInputRange{Start: 2, End: 2})
	ct.tt.Type("X")
	ct.want("aaX|aaaa\naaaaaa\naaaaaa")
	ct.tt.Key(0, ui.KeyDown)
	ct.want("aaXaaaa\naaa|aaa\naaaaaa")
	ct.tt.Compose("に", 1)
	ct.tt.Frame()
	set.SetTextSelection(ui.TextInputRange{Start: 0, End: 1})
	ct.tt.Frame()
	if _, marked := ct.st.ed.MarkedRange(); marked {
		t.Fatal("the composition is still marked after the keyboard moved the selection")
	}
	ct.want("[a]aXaaaa\naaaにaaa\naaaaaa")
}

// A modifier pressed and let go on its own between the keys of a chord,
// as Cmd held again for the second, leaves the chord waiting.
func TestChordOverModifierKey(t *testing.T) {
	ct := newEditorTest(t, "", "ab|")
	ct.st.Bindings = []Binding{{Mods: ui.Cmd, Key: ui.KeyK, ThenMods: ui.Cmd, ThenKey: ui.KeyU, Command: Uppercase}}
	ct.tt.Frame()
	ct.st.Select(0, 2)
	ct.key(ui.Cmd, ui.KeyK)
	// Cmd let go and pressed again, which the window tells as the
	// modifiers changing.
	ct.tt.HoldModifiers(0)
	ct.tt.HoldModifiers(ui.Cmd)
	ct.key(ui.Cmd, ui.KeyU)
	ct.tt.HoldModifiers(0)
	ct.key(0, ui.KeyRight)
	ct.want("AB|")
}

// textCaret returns where input methods compose, and whether one would:
// not while the editor turned them off.
func textCaret(tt *tester) (ui.Rect, bool) {
	s := tt.TextInputState()
	c := s.Caret
	return ui.Rect{X: float32(c.X), Y: float32(c.Y), W: float32(c.W), H: float32(c.H)}, s.Active && !s.NoInputMethod
}

// CursorNone paints no caret, focused or not, and wakes for no blink,
// while the carets' places stay where they were: for the app's rects
// and input methods.
func TestCursorNone(t *testing.T) {
	ct := newEditorTest(t, "", "|abc\nab")
	ct.st.Theme, ct.st.NoActiveLine = redTheme, true
	ct.tt.Frame()
	ed := &ct.st.ed
	cw, lh := ed.view.charWidth, ed.view.lineHeight

	barRect0, ok := ct.st.Rect(0)
	if !ok {
		t.Fatal("Rect(0) failed with CursorBar")
	}
	barRect5, ok := ct.st.Rect(5)
	if !ok {
		t.Fatal("Rect(5) failed with CursorBar")
	}
	barIME, ok := textCaret(ct.tt)
	if !ok {
		t.Fatal("TextCaret failed with CursorBar")
	}

	hasRedAround := func(r ui.Rect) bool {
		img := ct.tt.Image()
		b := img.Bounds()
		for y := max(0, int(ed.r.Y+r.Y)); y < min(b.Max.Y, int(ed.r.Y+r.Y+r.H)); y++ {
			for x := max(0, int(ed.r.X+r.X-2)); x <= min(b.Max.X-1, int(ed.r.X+r.X+cw+2)); x++ {
				c := img.RGBAAt(x, y)
				if c.R > 200 && int(c.R)-int(c.G) > 50 && int(c.R)-int(c.B) > 50 {
					return true
				}
			}
		}
		return false
	}
	if !hasRedAround(barRect0) {
		t.Fatal("expected bar caret to paint red pixels")
	}
	// What a frame shows without carets: the bars' frame while they blink
	// off, or while the editor is unfocused. Compared whole, as glyphs'
	// subpixel fringes (ClearType on Windows) can look red.
	snapshot := func() []byte { return slices.Clone(ct.tt.Image().Pix) }
	ct.st.SetSelections(Selection{Anchor: 0, Head: 0}, Selection{Anchor: 5, Head: 5})
	ct.tt.Frame()
	ct.tt.Advance(blinkInterval)
	barsOff := snapshot()
	ct.tt.SetFocused(false)
	ct.tt.Frame()
	barsUnfocused := snapshot()
	ct.tt.SetFocused(true)

	ct.st.CursorShape = CursorNone
	ct.tt.Frame()
	if !ct.st.Focused() {
		t.Fatal("expected editor to stay focused")
	}
	if got, ok := ct.st.Rect(0); !ok || got != barRect0 {
		t.Fatalf("Rect(0) = %+v (%v), want %+v", got, ok, barRect0)
	}
	if got, ok := ct.st.Rect(5); !ok || got != barRect5 {
		t.Fatalf("Rect(5) = %+v (%v), want %+v", got, ok, barRect5)
	}
	if got, ok := textCaret(ct.tt); !ok || got.H != lh {
		t.Fatalf("TextCaret = %+v (%v), want row height %v", got, ok, lh)
	}
	ct.st.Select(0, 0)
	ct.tt.Frame()
	if got, ok := textCaret(ct.tt); !ok || got != barIME {
		t.Fatalf("TextCaret = %+v (%v), want %+v", got, ok, barIME)
	}
	ct.st.SetSelections(Selection{Anchor: 0, Head: 0}, Selection{Anchor: 5, Head: 5})
	ct.tt.Frame()

	if !bytes.Equal(snapshot(), barsOff) {
		t.Fatal("focused CursorNone painted caret pixels")
	}

	if ct.tt.FramePending() {
		t.Fatal("focused CursorNone left a frame pending")
	}
	painted := ct.tt.Stats().Painted
	ct.tt.Advance(5 * blinkInterval)
	if got := ct.tt.Stats().Painted; got != painted || ct.tt.FramePending() {
		t.Fatalf("focused CursorNone painted %d nodes during idle Advance (pending %v)", got-painted, ct.tt.FramePending())
	}

	ct.key(0, ui.KeyRight)
	painted = ct.tt.Stats().Painted
	ct.tt.Advance(5 * blinkInterval)
	if got := ct.tt.Stats().Painted; got != painted || ct.tt.FramePending() {
		t.Fatalf("focused CursorNone armed a blink timer after caret move (painted %d, pending %v)", got-painted, ct.tt.FramePending())
	}

	ct.st.SetSelections(Selection{Anchor: 0, Head: 0}, Selection{Anchor: 5, Head: 5})
	ct.tt.SetFocused(false)
	ct.tt.Frame()
	if !bytes.Equal(snapshot(), barsUnfocused) {
		t.Fatal("unfocused CursorNone painted caret pixels")
	}

	ct.tt.SetFocused(true)
	ct.st.CursorShape = CursorBar
	ct.tt.Frame()
	painted = ct.tt.Stats().Painted
	ct.tt.Advance(blinkInterval)
	if ct.tt.Stats().Painted == painted {
		t.Fatal("CursorBar did not wake for blink after switching back from CursorNone")
	}
}

// With NoInputMethod, input methods are kept out: keys type the
// keyboard's characters, which OnInput hears, and nothing is composed;
// back on, they compose in the text.
func TestNoInputMethod(t *testing.T) {
	ct := newEditorTest(t, "", "ab|")
	ct.st.NoInputMethod = true
	var typed []string
	ct.st.OnInput = func(ev InputEvent) bool {
		if ev.Kind == InputText {
			typed = append(typed, ev.Text)
			return true
		}
		return false
	}
	ct.tt.Frame()
	if s := ct.tt.TextInputState(); !s.Active || !s.NoInputMethod {
		t.Fatalf("text input %v, input methods off %v; want on, off", s.Active, s.NoInputMethod)
	}
	ct.tt.Compose("に", 1)
	ct.tt.Frame()
	ct.want("ab|")
	ct.tt.Key(0, ui.KeyJ)
	ct.tt.Type("j")
	ct.tt.Frame()
	ct.want("ab|")
	if fmt.Sprint(typed) != "[j]" {
		t.Fatalf("OnInput saw %q", typed)
	}
	// Back on, input methods compose in the text.
	ct.st.NoInputMethod = false
	ct.tt.Frame()
	if s := ct.tt.TextInputState(); !s.Active || s.NoInputMethod {
		t.Fatalf("text input %v, input methods off %v; want on, on", s.Active, s.NoInputMethod)
	}
	ct.tt.Compose("に", 1)
	ct.tt.Frame()
	ct.want("abに|")
}

// A keyboard that sets the selection it already has while composing, as
// WeType's voice input does between its partial results on Android, keeps
// the composition: the next result replaces it rather than following it.
func TestKeyboardKeepsCompositionAtItsSelection(t *testing.T) {
	ct := newEditorTest(t, "", "|")
	ed := &ct.st.ed
	for _, s := range []string{"语", "语音", "语音输入", "语音输入。"} {
		n := len([]rune(s))
		ed.SetMarkedText(nil, s, ui.TextInputRange{Start: n, End: n})
		ed.SetTextSelection(ed.Selection().Range)
		ct.tt.Frame()
	}
	ed.ReplaceText(nil, "语音输入。")
	ct.tt.Frame()
	ct.want("语音输入。|")
}

// SetTextSelection schedules a relayout and notifies reactive bindings right
// away, as touch selection handles and on-screen keyboards move the selection,
// while keeping a composition unchanged when called with its current range.
func TestSetTextSelectionRefreshesViewAndBindings(t *testing.T) {
	st := &State{Buffer: NewBuffer("hello world\nsecond line")}
	var (
		gotText string
		gotPos  Pos
		gotSels []Selection
		runs    int
	)
	tt := ui.NewTester(func() {
		focus(View(st).Style(fillStyle))
		ui.Effect(func() {
			runs++
			gotText = st.SelectedText()
			gotPos = st.CursorPos()
			gotSels = st.Selections()
		})
	}, 600, 400)
	if tt.FrameRequested() {
		tt.Frame()
	}
	if tt.FrameRequested() {
		t.Fatal("editor did not settle before SetTextSelection")
	}

	set, ok := any(&st.ed).(ui.TextInputSelectionSetter)
	if !ok {
		t.Fatal("editor does not implement ui.TextInputSelectionSetter")
	}

	// Moving the selection through the IME interface must notify bindings and
	// schedule a relayout immediately, before any extra Frame call.
	set.SetTextSelection(ui.TextInputRange{Start: 6, End: 11})
	if gotText != "world" {
		t.Fatalf("SelectedText effect = %q before Frame, want %q", gotText, "world")
	}
	if gotPos != (Pos{Line: 0, Col: 11}) {
		t.Fatalf("CursorPos effect = %+v before Frame, want %+v", gotPos, Pos{Line: 0, Col: 11})
	}
	if want := []Selection{{Anchor: 6, Head: 11}}; !slices.Equal(gotSels, want) {
		t.Fatalf("Selections effect = %+v before Frame, want %+v", gotSels, want)
	}
	if !tt.FrameRequested() {
		t.Fatal("SetTextSelection did not request a frame for relayout/repaint")
	}
	paintedBefore := tt.Stats().Painted
	tt.Frame()
	if tt.Stats().Painted <= paintedBefore {
		t.Fatalf("Frame after SetTextSelection painted %d nodes, want > 0", tt.Stats().Painted-paintedBefore)
	}
	if tt.FrameRequested() {
		t.Fatal("frame remained pending after Frame")
	}

	// Cross-line selection updates CursorPos, Selections and SelectedText too.
	set.SetTextSelection(ui.TextInputRange{Start: 12, End: 18})
	if gotText != "second" {
		t.Fatalf("SelectedText effect on line 2 = %q before Frame, want %q", gotText, "second")
	}
	if gotPos != (Pos{Line: 1, Col: 6}) {
		t.Fatalf("CursorPos effect on line 2 = %+v before Frame, want %+v", gotPos, Pos{Line: 1, Col: 6})
	}
	if want := []Selection{{Anchor: 12, Head: 18}}; !slices.Equal(gotSels, want) {
		t.Fatalf("Selections effect on line 2 = %+v before Frame, want %+v", gotSels, want)
	}
	if !tt.FrameRequested() {
		t.Fatal("cross-line SetTextSelection did not request a frame")
	}
	tt.Frame()

	// While composing, setting the exact current selection range keeps the
	// composition and takes the early return without triggering extra refreshes.
	st.ed.SetMarkedText(nil, "语", ui.TextInputRange{Start: 1, End: 1})
	tt.Frame()
	if _, marked := st.ed.MarkedRange(); !marked {
		t.Fatal("expected active composition after SetMarkedText")
	}
	if tt.FrameRequested() {
		t.Fatal("editor did not settle after SetMarkedText Frame")
	}
	runsBefore := runs
	set.SetTextSelection(st.ed.Selection().Range)
	if _, marked := st.ed.MarkedRange(); !marked {
		t.Fatal("same-range SetTextSelection cleared active composition")
	}
	if runs != runsBefore {
		t.Fatalf("same-range SetTextSelection while composing re-ran effect %d times, want 0", runs-runsBefore)
	}
	if tt.FrameRequested() {
		t.Fatal("same-range SetTextSelection while composing requested a frame")
	}

	// Moving the selection away from the composition unmarks it and refreshes
	// immediately before Frame.
	set.SetTextSelection(ui.TextInputRange{Start: 0, End: 5})
	if _, marked := st.ed.MarkedRange(); marked {
		t.Fatal("SetTextSelection to a new range did not unmark composition")
	}
	if gotText != "hello" {
		t.Fatalf("SelectedText effect after unmark = %q before Frame, want %q", gotText, "hello")
	}
	if gotPos != (Pos{Line: 0, Col: 5}) {
		t.Fatalf("CursorPos effect after unmark = %+v before Frame, want %+v", gotPos, Pos{Line: 0, Col: 5})
	}
	if want := []Selection{{Anchor: 0, Head: 5}}; !slices.Equal(gotSels, want) {
		t.Fatalf("Selections effect after unmark = %+v before Frame, want %+v", gotSels, want)
	}
	if !tt.FrameRequested() {
		t.Fatal("SetTextSelection leaving composition did not request a frame")
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("SetTextSelection reported owned writes: %v", w)
	}
}
