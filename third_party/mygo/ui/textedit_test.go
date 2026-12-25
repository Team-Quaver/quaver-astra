package ui

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// editOf returns the editor of the input labeled s.
func editOf(t *testing.T, tt *Tester, s string) *textEdit {
	t.Helper()
	id := tt.find(s)
	if id == 0 {
		t.Fatalf("no element labeled %q", s)
	}
	ed, ok := tt.e.ext[id].widget.(*textEdit)
	if !ok {
		t.Fatalf("%q is not a text input", s)
	}
	return ed
}

// wordMod is the modifier that moves by words.
func wordMod() Modifiers {
	if platform.MacKeys {
		return Alt
	}
	return Ctrl
}

func TestTextInputBackspaceMarks(t *testing.T) {
	for _, c := range []struct{ s, want string }{
		{"aนี้", "aนี"},
		{"e\u0301", "e"},
		{"❤️", ""},
		{"👍🏽", ""},
		{"🇹🇭", ""},
	} {
		v := NewSignal("")
		tt := NewTester(func() {
			TextInput(v).Label("field").Style(style.Width(400))
		}, 500, 120)
		tt.Focus("field")
		tt.Type(c.s)
		tt.Key(0, KeyBackspace)
		if v.Peek() != c.want {
			t.Errorf("backspace in %q leaves %q, want %q", c.s, v.Peek(), c.want)
		}
	}
}

// TestTextInputWords deletes, moves and selects by words, in Chinese and
// Japanese too, which have no spaces between them: a character at a time.
func TestTextInputWords(t *testing.T) {
	typed := func(s string) (*Tester, *Signal[string]) {
		t.Helper()
		v := NewSignal("")
		tt := NewTester(func() {
			Column().Style(style.Padding(20)).Children(func() {
				TextInput(v).Label("field").Style(style.Width(400))
			})
		}, 500, 120)
		tt.Focus("field")
		tt.Type(s)
		if v.Peek() != s {
			t.Fatalf("typed %q, field has %q", s, v.Peek())
		}
		return tt, v
	}
	for _, c := range []struct{ s, want string }{
		{"hello brave new world", "hello brave new "},
		{"今天天气很好，我们去公园散步", "今天天气很好，我们去公园散"},
		{"한국어 문장", "한국어 "},
		{"Go语言", "Go语"},
	} {
		tt, v := typed(c.s)
		tt.Key(wordMod(), KeyBackspace)
		if v.Peek() != c.want {
			t.Errorf("word backspace in %q leaves %q, want %q", c.s, v.Peek(), c.want)
		}
	}
	for _, c := range []struct{ s, want string }{
		{"hello brave new world", "hello brave new |world"},
		{"我们去公园散步", "我们去公园散|步"},
		{"abc语言", "abc语|言"},
	} {
		tt, v := typed(c.s)
		tt.Key(wordMod(), KeyLeft)
		tt.Type("|")
		if v.Peek() != c.want {
			t.Errorf("word left in %q, then |: %q, want %q", c.s, v.Peek(), c.want)
		}
	}
	tt, v := typed("one two three")
	tt.Key(0, KeyHome)
	tt.Key(wordMod(), KeyRight)
	tt.Key(wordMod()|Shift, KeyRight)
	tt.Key(Cmd, KeyX)
	if v.Peek() != "one three" || tt.Clipboard() != " two" {
		t.Errorf("cut the second word: %q, clipboard %q", v.Peek(), tt.Clipboard())
	}
	// A double click selects one character of Chinese.
	s := "我们去公园散步吧"
	tt, _ = typed(s)
	r := box(t, tt, "field")
	tt.ClickCount(Point{r.X + 9 + 3.5*14, r.Y + r.H/2}, 2)
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); utf8.RuneCountInString(got) != 1 || !strings.Contains(s, got) {
		t.Errorf("double click in %q selects %q, want one character", s, got)
	}
}

func TestTextInputPasteIsOneLine(t *testing.T) {
	v := NewSignal("")
	tt := NewTester(func() { TextInput(v).Label("field") }, 300, 100)
	tt.Focus("field")
	tt.SetClipboard("a\r\nb\nc")
	tt.Key(Cmd, KeyV)
	if v.Peek() != "a b c" {
		t.Errorf("pasted %q", v.Peek())
	}
}

func TestTextInputComposition(t *testing.T) {
	v := NewSignal("ab")
	tt := NewTester(func() { TextInput(v).Label("field") }, 300, 100)
	tt.Focus("field")
	tt.Key(0, KeyLeft)
	tt.Compose("ni", 2)
	if v.Peek() != "ab" {
		t.Errorf("composing changed the value to %q", v.Peek())
	}
	in := tt.TextInputState()
	if !in.Active || in.Text != "ab" || in.Start != 1 || in.End != 1 {
		t.Errorf("input method sees %+v", in)
	}
	composed := in.Caret.X
	tt.Compose("", 0)
	if tt.TextInputState().Caret.X >= composed {
		t.Errorf("the caret stays after the composition taken back, at %v", tt.TextInputState().Caret.X)
	}
	tt.Compose("ni", 2)
	tt.Type("你")
	if v.Peek() != "a你b" {
		t.Errorf("committed %q", v.Peek())
	}
	tt.Key(Cmd, KeyZ)
	if v.Peek() != "ab" {
		t.Errorf("undo of the composition made %q", v.Peek())
	}
	// The focus going commits a composition.
	tt.Compose("ni", 2)
	ed := editOf(t, tt, "field")
	tt.e.setFocus(0, false)
	tt.Frame()
	if ed.composing != "" || v.Peek() != "anib" {
		t.Errorf("after the focus went: composing %q, value %q", ed.composing, v.Peek())
	}
}

func TestTextInputReadOnly(t *testing.T) {
	v := NewSignal("fixed")
	tt := NewTester(func() { TextInput(v).ReadOnly(true).Label("field") }, 300, 100)
	tt.Focus("field")
	tt.Type("x")
	tt.Key(0, KeyBackspace)
	tt.Key(Cmd, KeyA)
	tt.Key(Cmd, KeyC)
	if v.Peek() != "fixed" || tt.Clipboard() != "fixed" {
		t.Errorf("read only: %q, copied %q", v.Peek(), tt.Clipboard())
	}
}

func TestTextAreaLines(t *testing.T) {
	v := NewSignal("")
	tt := NewTester(func() {
		TextArea(v).Label("notes").Style(style.Width(300))
	}, 400, 400)
	tt.Focus("notes")
	tt.Type("first")
	tt.Key(0, KeyEnter)
	tt.Type("second line")
	tt.Key(0, KeyEnter)
	tt.Type("3")
	if v.Peek() != "first\nsecond line\n3" {
		t.Fatalf("typed %q", v.Peek())
	}
	ed := editOf(t, tt, "notes")
	// Up keeps the x the caret had: from the end of "3" to the start of
	// "second line", then up to "first".
	tt.Key(0, KeyUp)
	if ed.caret != 7 {
		t.Errorf("Up from %q went to %d, want 7", v.Peek(), ed.caret)
	}
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyUp)
	if ed.caret != 5 {
		t.Errorf("Up from the end of a long line went to %d, want the end of the shorter one, 5", ed.caret)
	}
	tt.Key(0, KeyDown)
	if ed.caret != 17 {
		t.Errorf("Down came back to %d, want the end of the long line, 17", ed.caret)
	}
	tt.Key(0, KeyUp)
	tt.Key(0, KeyUp)
	if ed.caret != 0 {
		t.Errorf("Up on the first line went to %d, want its start", ed.caret)
	}
	tt.Key(Ctrl, KeyEnd)
	tt.Key(Shift, KeyUp)
	tt.Key(Shift, KeyHome)
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "second line\n3" {
		t.Errorf("selected %q", tt.Clipboard())
	}
	// Enter replaces the selection.
	tt.Key(0, KeyEnter)
	if v.Peek() != "first\n\n" {
		t.Errorf("Enter over the selection made %q", v.Peek())
	}
}

// TestTextAreaGrows checks that a text area grows with its lines, and
// scrolls them past its MaxHeight.
func TestTextAreaGrows(t *testing.T) {
	v := NewSignal("")
	tt := NewTester(func() {
		TextArea(v).Label("notes").Style(style.Width(300), style.MaxHeight(200))
	}, 400, 600)
	h0 := box(t, tt, "notes").H
	if h0 != 80 {
		t.Errorf("an empty text area is %v high, want its MinHeight 80", h0)
	}
	v.Set(strings.Repeat("line\n", 6))
	tt.Frame()
	h1 := box(t, tt, "notes").H
	if h1 <= h0 {
		t.Errorf("7 lines are %v high, want more than %v", h1, h0)
	}
	v.Set(strings.Repeat("line\n", 60))
	tt.Frame()
	if h := box(t, tt, "notes").H; h != 200 {
		t.Errorf("61 lines are %v high, want MaxHeight 200", h)
	}
}

func TestTextAreaUndo(t *testing.T) {
	s := NewSignal("first line\nsecond line\nthird")
	tt := NewTester(func() { TextArea(s).Label("area").Style(style.Width(style.Fill), style.Height(style.Fill)) }, 400, 300)
	tt.Focus("area")
	ed := editOf(t, tt, "area")
	rng := rand.New(rand.NewPCG(5, 6))
	// The text before each step of undo.
	texts := []string{s.Peek()}
	keys := []Key{KeyLeft, KeyRight, KeyUp, KeyDown, KeyHome, KeyEnd}
	for range 60 {
		switch rng.IntN(4) {
		case 0:
			tt.Key(0, keys[rng.IntN(len(keys))])
			continue
		case 1:
			tt.Type("xy\nz")
		case 2:
			tt.Key(0, KeyBackspace)
		case 3:
			tt.Key(Shift, KeyLeft)
			tt.Key(Shift, KeyUp)
			tt.Type("é")
		}
		// Typing in a row makes one step: end it.
		tt.Key(0, KeyLeft)
		tt.Key(0, KeyRight)
		for len(texts) <= len(ed.hist.undo) {
			texts = append(texts, s.Peek())
		}
	}
	final := s.Peek()
	for i := len(ed.hist.undo) - 1; i >= 0; i-- {
		tt.Key(Cmd, KeyZ)
		if s.Peek() != texts[i] {
			t.Fatalf("undo to step %d: %q, want %q", i, s.Peek(), texts[i])
		}
	}
	for range len(texts) - 1 {
		tt.Key(Cmd|Shift, KeyZ)
	}
	if s.Peek() != final {
		t.Errorf("redoing everything made %q, want %q", s.Peek(), final)
	}
}

// TestTextAreaTypingJoins checks that typing in a row is undone at once,
// and that a move of the caret starts another step.
func TestTextAreaTypingJoins(t *testing.T) {
	s := NewSignal("")
	tt := NewTester(func() { TextArea(s).Label("area") }, 400, 300)
	tt.Focus("area")
	for _, r := range "hello" {
		tt.Type(string(r))
	}
	tt.Key(0, KeyLeft)
	tt.Type("!")
	tt.Key(Cmd, KeyZ)
	if s.Peek() != "hello" {
		t.Errorf("undo made %q, want hello", s.Peek())
	}
	tt.Key(Cmd, KeyZ)
	if s.Peek() != "" {
		t.Errorf("undo again made %q, want nothing", s.Peek())
	}
}

// TestTextAreaUndoAppChanges checks that what the app sets joins the last
// step, which undo takes back with it, as a log appended to.
func TestTextAreaUndoAppChanges(t *testing.T) {
	s := NewSignal("")
	tt := NewTester(func() {
		TextArea(s).Label("area")
		Watch(s.Get, func(v, _ string) { s.Set(strings.ToUpper(v)) })
	}, 400, 300)
	tt.Focus("area")
	tt.Type("ab")
	if s.Peek() != "AB" {
		t.Fatalf("typed %q", s.Peek())
	}
	for range 10 {
		s.Set(s.Peek() + "\nLOG")
		tt.Frame()
	}
	tt.Key(Ctrl, KeyEnd)
	tt.Type("y")
	tt.Key(Cmd, KeyZ)
	if want := "AB" + strings.Repeat("\nLOG", 10); s.Peek() != want {
		t.Errorf("undo of typing after the app's text made %q", s.Peek())
	}
	tt.Key(Cmd, KeyZ)
	if s.Peek() != "" {
		t.Errorf("undo made %q", s.Peek())
	}
}

// TestTextAreaSelectsAsWholeText checks that the selection painted a
// paragraph at a time covers what it covers in the text laid out whole,
// selected newlines and empty lines included.
func TestTextAreaSelectsAsWholeText(t *testing.T) {
	s := "A paragraph long enough to wrap in the text area, twice over.\n\nshort\n\nlast one"
	v := NewSignal(s)
	tt := NewTester(func() { TextArea(v).Label("area").Style(style.Width(style.Fill)) }, 260, 2000)
	ed := editOf(t, tt, "area")
	whole := tt.e.text.Layout(ed.params(s))
	n := utf8.RuneCountInString(s)
	last := len(ed.paras) - 1
	for from := 0; from <= n; from++ {
		for to := from + 1; to <= n; to++ {
			want := whole.Selection(from, to)
			var got []Rect
			for i := range ed.paras {
				start, end := ed.edges(i)
				if from > end || to < start || to == start && i > 0 && from < start {
					continue
				}
				for _, r := range ed.layoutOf(i).SelectionOn(max(from, start)-start, min(to, end)-start, to > end && i < last) {
					got = append(got, Rect{r.X, r.Y + ed.paraTop(i), r.W, r.H})
				}
			}
			if len(got) != len(want) {
				t.Fatalf("selection %d-%d: %v, laid out whole %v", from, to, got, want)
			}
			for k := range got {
				if w := want[k]; got[k] != (Rect{w.X, w.Y, w.W, w.H}) {
					t.Fatalf("selection %d-%d: %v, laid out whole %v", from, to, got, want)
				}
			}
		}
	}
}

// TestTextAreaScrolls scrolls a long text area with the wheel, and keeps
// the caret in view as it moves.
func TestTextAreaScrolls(t *testing.T) {
	var b strings.Builder
	for i := range 2000 {
		b.WriteString("line ")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteByte('\n')
	}
	s := NewSignal(b.String())
	tt := NewTester(func() { TextArea(s).Label("area").Style(style.Width(style.Fill), style.Height(style.Fill)) }, 400, 300)
	ed := editOf(t, tt, "area")
	tt.Focus("area")
	inView := func(what string) {
		t.Helper()
		_, y, h := ed.caretXY(ed.caret)
		if y < ed.scrollY || y+h > ed.scrollY+ed.viewH+0.5 {
			t.Errorf("%s: the caret is at %v, the view from %v, %v high", what, y, ed.scrollY, ed.viewH)
		}
	}
	tt.Key(Ctrl, KeyHome)
	inView("Ctrl+Home")
	tt.Scroll(Point{100, 100}, 0, 5000)
	if ed.scrollY < 4000 {
		t.Fatalf("the wheel scrolled to %v", ed.scrollY)
	}
	// The view stays where the wheel put it.
	tt.Frame()
	if ed.scrollY < 4000 {
		t.Fatalf("the view went back to %v", ed.scrollY)
	}
	tt.Key(0, KeyDown)
	inView("Down")
	tt.Key(Ctrl, KeyEnd)
	if ed.caret != ed.n() {
		t.Errorf("Ctrl+End went to %d, want %d", ed.caret, ed.n())
	}
	inView("Ctrl+End")
	tt.Key(0, KeyPageUp)
	inView("Page Up")
	// The wheel past the end stops there.
	tt.Scroll(Point{100, 100}, 0, 1e6)
	if want := ed.height() - ed.viewH; ed.scrollY != want {
		t.Errorf("scrolled to %v, want the end, %v", ed.scrollY, want)
	}
}

// TestTextAreaLineEnds checks End and Home on a paragraph that wraps: they
// stay on the line pressed on.
func TestTextAreaLineEnds(t *testing.T) {
	s := NewSignal("the quick brown fox jumps over the lazy dog and keeps running")
	tt := NewTester(func() {
		TextArea(s).Label("area").Style(style.Width(160))
	}, 200, 400)
	ed := editOf(t, tt, "area")
	l := ed.paras[0].l
	if len(l.Lines) < 2 {
		t.Fatalf("the paragraph is on %d line, want it wrapped", len(l.Lines))
	}
	first := l.Lines[0]
	area := box(t, tt, "area")
	tt.ClickAt(Point{area.X + 40, area.Y + 10})
	_, y0, _ := ed.caretXY(ed.caret)
	tt.Key(0, KeyEnd)
	if _, y, _ := ed.caretXY(ed.caret); ed.caret < first.End-1 || ed.caret > first.End || y != y0 {
		t.Errorf("End went to %d on the line at %v, want %d on the first line, at %v", ed.caret, y, first.End, y0)
	}
	tt.Key(0, KeyHome)
	if ed.caret != first.Start {
		t.Errorf("Home went to %d, want %d", ed.caret, first.Start)
	}
}

func TestTextAreaPointer(t *testing.T) {
	s := NewSignal("alpha beta gamma\nsecond paragraph here")
	tt := NewTester(func() {
		TextArea(s).Label("area").Style(style.Width(300))
	}, 400, 300)
	ed := editOf(t, tt, "area")
	r := box(t, tt, "area")
	l, top, _, _ := tt.e.style(ed.id).edges()
	at := func(i int) Point {
		x, y, h := ed.caretXY(i)
		return Point{r.X + l + x, r.Y + top + y + h/2}
	}
	// A double click on "beta" selects it, and dragging on goes by words.
	tt.ClickCount(at(8), 2)
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "beta" {
		t.Errorf("double click selected %q", tt.Clipboard())
	}
	// A triple click selects the paragraph.
	tt.ClickCount(at(20), 3)
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "second paragraph here" {
		t.Errorf("triple click selected %q", tt.Clipboard())
	}
	// A drag selects from where it pressed to where it let go.
	tt.Drag(at(6), at(24))
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "beta gamma\nsecond " {
		t.Errorf("dragged over %q", tt.Clipboard())
	}
	// Shift and a click extend it.
	tt.ClickAt(at(0))
	e := tt.e
	e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(at(5).X), Y: float64(at(5).Y), Clicks: 1, Mods: platform.Modifiers(Shift)})
	e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(at(5).X), Y: float64(at(5).Y)})
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "alpha" {
		t.Errorf("shift click selected %q", tt.Clipboard())
	}
}

// TestTextAreaTypingShapesOneParagraph is the budget of a key typed in a
// long text area: the paragraph typed in is laid out again, alone, and
// the window lays out the text area and its ancestors.
func TestTextAreaTypingShapesOneParagraph(t *testing.T) {
	s := NewSignal(strings.Repeat("a paragraph of the text\n", 300))
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8)).Children(func() {
			Box().Style(style.Height(20), style.Background(style.Palette.Surface))
			TextArea(s).Label("area").Style(style.Width(style.Fill), style.Height(300))
		})
	}, 400, 500)
	tt.Focus("area")
	tt.Key(Ctrl, KeyHome)
	for range 3 {
		before := tt.Stats()
		tt.Type("x")
		d := diff(tt.Stats(), before)
		if d.Shaped != 1 {
			t.Errorf("a key typed shaped %d paragraphs, want 1", d.Shaped)
		}
		// The text area and its ancestors, its sibling measured as the
		// column measures and then arranges it.
		if d.Measured > 5 || d.Arranged > 3 {
			t.Errorf("a key typed measured %d and arranged %d nodes", d.Measured, d.Arranged)
		}
		if d.Painted > 3 {
			t.Errorf("a key typed painted %d nodes", d.Painted)
		}
	}
	// Moving the caret shapes and lays out nothing.
	before := tt.Stats()
	tt.Key(0, KeyDown)
	tt.Key(0, KeyRight)
	if d := diff(tt.Stats(), before); d.Shaped != 0 || d.Measured != 0 {
		t.Errorf("moving the caret shaped %d and measured %d", d.Shaped, d.Measured)
	}
}

// TestTextInputTypingBudget is the budget of a key typed in a one-line
// input: its own node, and no layout.
func TestTextInputTypingBudget(t *testing.T) {
	s := NewSignal("")
	tt := NewTester(func() {
		Column().Children(func() {
			for range 20 {
				Text("label")
			}
			TextInput(s).Label("field")
		})
	}, 400, 800)
	tt.Focus("field")
	before := tt.Stats()
	tt.Type("x")
	d := diff(tt.Stats(), before)
	if d.Measured != 0 || d.Arranged != 0 || d.Shaped != 1 {
		t.Errorf("a key typed measured %d, arranged %d, shaped %d", d.Measured, d.Arranged, d.Shaped)
	}
	if d.Painted > 3 {
		t.Errorf("a key typed painted %d nodes", d.Painted)
	}
}

func TestTextAreaIME(t *testing.T) {
	s := NewSignal("one\ntwo")
	tt := NewTester(func() { TextArea(s).Label("area") }, 400, 300)
	tt.Focus("area")
	in := tt.TextInputState()
	if !in.Active || in.Text != "two" || in.Start != 3 || !in.Traits.Multiline {
		t.Errorf("input method sees %+v, want the paragraph with the caret", in)
	}
	// An input method replacing what it typed before, in the paragraph.
	tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "ö", Replace: true, From: 2, To: 3})
	tt.Frame()
	if s.Peek() != "one\ntwö" {
		t.Errorf("replaced to %q", s.Peek())
	}
	tt.Compose("か", 1)
	if s.Peek() != "one\ntwö" {
		t.Errorf("composing set %q", s.Peek())
	}
	tt.Type("か")
	if s.Peek() != "one\ntwöか" {
		t.Errorf("committed %q", s.Peek())
	}
}

func TestTextInputASCIIKeyboard(t *testing.T) {
	s := NewSignal("")
	tt := NewTester(func() { TextInput(s).Keyboard(KeyboardASCII).Label("username") }, 400, 300)
	tt.Focus("username")
	if in := tt.TextInputState(); !in.Active || in.Traits.Keyboard != KeyboardASCII {
		t.Errorf("input state %+v, want an active ASCII input", in)
	}
}

// TestTextAreaTraits: an area tells the system its keyboard, its return
// key and what to fill it with, as an input does.
func TestTextAreaTraits(t *testing.T) {
	s := NewSignal("")
	tt := NewTester(func() {
		TextArea(s).Keyboard(KeyboardEmail).ReturnKey(ReturnSend).Autofill(AutofillAddress).
			Capitalize(CapitalizeNone).Autocorrect(false).Label("area")
	}, 400, 300)
	tt.Focus("area")
	tr := tt.TextInputState().Traits
	if tr.Keyboard != KeyboardEmail || tr.ReturnKey != ReturnSend || tr.Autofill != AutofillAddress ||
		tr.Capitalize != CapitalizeNone || tr.Autocorrect != platform.AutocorrectOff || !tr.Multiline {
		t.Errorf("traits %+v", tr)
	}
}
