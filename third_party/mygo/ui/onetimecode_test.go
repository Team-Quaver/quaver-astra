package ui

import (
	"slices"
	"testing"
	"unicode"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// codeTester shows a OneTimeCodeInput of v, named "code", with the focus,
// and what OnComplete was given.
func codeTester(t *testing.T, v *Signal[string], more func(*OneTimeCodeElement)) (*Tester, *codeInput, *[]string) {
	t.Helper()
	var done []string
	var in *OneTimeCodeElement
	tt := NewTester(func() {
		in = OneTimeCodeInput(v).OnComplete(func(code string) { done = append(done, code) })
		if more != nil {
			more(in)
		}
		in.Label("code").AutoFocus()
	}, 500, 200)
	tt.Frame()
	return tt, in.code, &done
}

// Typing fills the boxes from the left, leaving out what the code does
// not take; OnComplete runs once as the last fills, and typing on
// replaces the last.
func TestOneTimeCodeTyping(t *testing.T) {
	v := NewSignal("")
	tt, o, done := codeTester(t, v, nil)
	tt.Type("1")
	tt.Type("a")
	tt.Type(" ")
	tt.Type("2")
	if v.Peek() != "12" || o.ed.caret != 2 {
		t.Fatalf("typed %q, caret %d; want \"12\" at 2", v.Peek(), o.ed.caret)
	}
	for _, r := range "3456" {
		tt.Type(string(r))
	}
	if v.Peek() != "123456" || !slices.Equal(*done, []string{"123456"}) {
		t.Fatalf("full: %q, OnComplete %q", v.Peek(), *done)
	}
	tt.Type("7")
	if v.Peek() != "123457" || len(*done) != 1 {
		t.Fatalf("typed on a full code: %q, OnComplete %q; want the last replaced, no second run", v.Peek(), *done)
	}
	// Emptied and filled again, it is complete again.
	tt.Key(0, KeyBackspace)
	tt.Type("8")
	if v.Peek() != "123458" || len(*done) != 2 {
		t.Fatalf("refilled: %q, OnComplete %q", v.Peek(), *done)
	}
}

// Backspace deletes the character before the caret, Delete the one at
// it; the arrows move from box to box, and typing over a box that holds
// a character replaces it.
func TestOneTimeCodeKeys(t *testing.T) {
	v := NewSignal("123456")
	tt, o, done := codeTester(t, v, nil)
	ed := o.ed
	if ed.caret != 6 {
		t.Fatalf("caret %d, want at the end", ed.caret)
	}
	tt.Key(0, KeyBackspace)
	if v.Peek() != "12345" {
		t.Fatalf("Backspace at the end: %q", v.Peek())
	}
	tt.Key(0, KeyLeft)
	tt.Key(0, KeyLeft)
	if ed.caret != 3 {
		t.Fatalf("two Lefts: caret %d, want 3", ed.caret)
	}
	tt.Type("9")
	if v.Peek() != "12395" || ed.caret != 4 {
		t.Fatalf("typed over the box: %q, caret %d", v.Peek(), ed.caret)
	}
	tt.Key(0, KeyBackspace)
	if v.Peek() != "1235" || ed.caret != 3 {
		t.Fatalf("Backspace in the middle: %q, caret %d", v.Peek(), ed.caret)
	}
	tt.Key(0, KeyDelete)
	if v.Peek() != "123" || ed.caret != 3 {
		t.Fatalf("Delete: %q, caret %d", v.Peek(), ed.caret)
	}
	tt.Key(0, KeyRight)
	if ed.caret != 3 {
		t.Fatalf("Right past the text: caret %d", ed.caret)
	}
	// Full, Left goes from the last box to the one before it.
	tt.Type("456")
	if len(*done) != 1 {
		t.Fatalf("OnComplete %q", *done)
	}
	tt.Key(0, KeyLeft)
	if ed.caret != 4 {
		t.Fatalf("Left in a full code: caret %d, want 4", ed.caret)
	}
	tt.Key(0, KeyHome)
	tt.Key(Shift, KeyRight)
	tt.Key(Shift, KeyRight)
	if a, b := ed.sel(); a != 0 || b != 2 {
		t.Fatalf("Shift+Right selected %d-%d", a, b)
	}
	tt.Key(0, KeyRight)
	if a, b := ed.sel(); a != 2 || b != 2 {
		t.Fatalf("Right on a selection: %d-%d, want its end", a, b)
	}
	tt.Command("selectAll")
	tt.Type("7")
	if v.Peek() != "7" {
		t.Fatalf("typed over all: %q", v.Peek())
	}
	tt.Key(Cmd, KeyZ)
	if v.Peek() != "123456" {
		t.Fatalf("undone: %q", v.Peek())
	}
}

// A paste leaves out spaces, dashes and what the code does not take; a
// whole code replaces the value wherever the caret is, and runs
// OnComplete, even over a full one.
func TestOneTimeCodePaste(t *testing.T) {
	v := NewSignal("")
	tt, o, done := codeTester(t, v, nil)
	tt.SetClipboard("1-2 3")
	tt.Command("paste")
	if v.Peek() != "123" || len(*done) != 0 {
		t.Fatalf("pasted %q, OnComplete %q", v.Peek(), *done)
	}
	tt.SetClipboard("abc")
	tt.Command("paste")
	if v.Peek() != "123" {
		t.Fatalf("pasted letters: %q", v.Peek())
	}
	tt.Key(0, KeyHome)
	tt.SetClipboard("Your code: 654 321.")
	tt.Command("paste")
	if v.Peek() != "654321" || !slices.Equal(*done, []string{"654321"}) || o.ed.caret != 6 {
		t.Fatalf("pasted a code: %q, OnComplete %q, caret %d", v.Peek(), *done, o.ed.caret)
	}
	tt.SetClipboard("111 222 333")
	tt.Command("paste")
	if v.Peek() != "111222" || len(*done) != 2 {
		t.Fatalf("pasted over a full code: %q, OnComplete %q", v.Peek(), *done)
	}
	// Into the middle of a part: over the boxes after the caret, as many
	// as fit.
	v.Set("1234")
	tt.Frame()
	o.ed.setSelection(2, 2)
	tt.SetClipboard("99")
	tt.Command("paste")
	if v.Peek() != "1299" {
		t.Fatalf("pasted at 2: %q", v.Peek())
	}
}

// An input method composes in the box at the caret, full-width digits
// commit as ASCII, and it finds the box where the caret is.
func TestOneTimeCodeComposition(t *testing.T) {
	v := NewSignal("12")
	tt, o, _ := codeTester(t, v, nil)
	r, _ := tt.Find("code")
	box := o.box(2)
	st := tt.TextInputState()
	if !st.Active || st.Caret.X != float64(r.X+box.X) || st.Caret.H != float64(box.H) {
		t.Fatalf("the input method finds the caret at %+v, want box 2 at x %v, %v high", st.Caret, r.X+box.X, box.H)
	}
	if st.Traits.Autofill != AutofillOneTimeCode || st.Traits.Keyboard != KeyboardNumber {
		t.Fatalf("traits %+v", st.Traits)
	}
	tt.Compose("３", 1)
	if v.Peek() != "12" || o.ed.composing != "３" {
		t.Fatalf("composing: %q, composing %q", v.Peek(), o.ed.composing)
	}
	tt.Type("３")
	if v.Peek() != "123" {
		t.Fatalf("committed %q, want the digit", v.Peek())
	}
	// Through the client, as macOS's input methods type.
	c := tt.TextInputState().Client
	c.SetMarkedText(nil, "4", TextInputRange{Start: 1, End: 1})
	b, _, ok := c.BoundsForRange(TextInputRange{Start: 3, End: 4})
	if want := o.box(3); !ok || b.X != float64(r.X+want.X) || b.W != float64(want.W) {
		t.Fatalf("the composition's bounds %+v, want box 3 %+v", b, want)
	}
	if i, _ := c.IndexForPoint(float64(r.X+o.box(1).X+2), float64(r.Y+5)); i != 1 {
		t.Fatalf("the index at box 1 is %d", i)
	}
	c.ReplaceText(nil, "4")
	tt.Frame()
	if v.Peek() != "1234" {
		t.Fatalf("committed through the client: %q", v.Peek())
	}
	// A composition of letters commits nothing.
	tt.Compose("あ", 1)
	tt.Type("あ")
	if v.Peek() != "1234" || o.ed.composing != "" {
		t.Fatalf("letters committed: %q", v.Peek())
	}
}

// A click goes to the box clicked, or after the last character.
func TestOneTimeCodePointer(t *testing.T) {
	v := NewSignal("12")
	tt, o, _ := codeTester(t, v, nil)
	r, _ := tt.Find("code")
	at := func(j int) Point { b := o.box(j); return Point{r.X + b.X + b.W/2, r.Y + b.H/2} }
	tt.ClickAt(at(4))
	if o.ed.caret != 2 {
		t.Fatalf("clicked an empty box: caret %d, want 2", o.ed.caret)
	}
	v.Set("123456")
	tt.Frame()
	tt.ClickAt(at(1))
	tt.Type("0")
	if v.Peek() != "103456" {
		t.Fatalf("typed in the box clicked: %q", v.Peek())
	}
}

// Assistive technology sees one text field: its name, the code, and what
// it holds while empty; a masked code is a password.
func TestOneTimeCodeAccess(t *testing.T) {
	v := NewSignal("123")
	masked := NewSignal(false)
	tt := NewTester(func() {
		OneTimeCodeInput(v).Label("Verification code")
		OneTimeCodeInput(NewSignal("")).Length(4).Masked(masked)
		OneTimeCodeInput(NewSignal("")).Groups(4, 4).Alphanumeric()
	}, 500, 300)
	tt.UseScreenReader()
	tt.Frame()
	a, ok := tt.AccessNamed("Verification code")
	if !ok || a.Role != RoleTextField || a.Value != "123" || a.Placeholder != "6-digit code" || !a.Focusable {
		t.Fatalf("the field: %+v", a)
	}
	pin, ok := tt.AccessNamed("4-digit code")
	if !ok || pin.Password {
		t.Fatalf("an unnamed field: %+v, %v", pin, ok)
	}
	if _, ok := tt.AccessNamed("8-character code"); !ok {
		t.Fatal("no field named 8-character code")
	}
	masked.Set(true)
	tt.Frame()
	if pin, _ = tt.AccessNamed("4-digit code"); !pin.Password || pin.Value != "" {
		t.Fatalf("masked: %+v", pin)
	}
	// Set by assistive technology, as a code autofilled.
	node := accessNode(t, tt.h.access, RoleTextField, "Verification code")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: node.ID, Action: platform.AccessSetValue, Text: "98 76 54"})
	if v.Peek() != "987654" {
		t.Fatalf("set by assistive technology: %q", v.Peek())
	}
	tt.SetLocale("ja")
	tt.Frame()
	if _, ok := tt.AccessNamed("6 桁のコード"); ok {
		t.Fatal("a named field took the placeholder as its name")
	}
	if a, _ := tt.AccessNamed("Verification code"); a.Placeholder != "6 桁のコード" {
		t.Fatalf("in Japanese: %q", a.Placeholder)
	}
}

// Letters with Alphanumeric, and what Accept maps; full-width letters
// come as ASCII.
func TestOneTimeCodeCharacters(t *testing.T) {
	v := NewSignal("")
	tt, o, _ := codeTester(t, v, func(in *OneTimeCodeElement) { in.Alphanumeric() })
	tt.Type("a")
	tt.Type("Ｂ")
	tt.Type("-")
	tt.Type("3")
	if v.Peek() != "aB3" || tt.TextInputState().Traits.Keyboard != KeyboardDefault {
		t.Fatalf("alphanumeric %q, keyboard %v", v.Peek(), tt.TextInputState().Traits.Keyboard)
	}
	_ = o
	upper := func(r rune) (rune, bool) {
		r = unicode.ToUpper(r)
		return r, r >= 'A' && r <= 'Z'
	}
	w := NewSignal("")
	tt, _, _ = codeTester(t, w, func(in *OneTimeCodeElement) { in.Length(4).Accept(upper) })
	tt.SetClipboard("ab-1c d")
	tt.Command("paste")
	if w.Peek() != "ABCD" {
		t.Fatalf("accepted %q", w.Peek())
	}
}

// The boxes stay left to right in a right-to-left window, at its start
// when the field is wider than they are; given a width, they fill it.
func TestOneTimeCodeRTL(t *testing.T) {
	v := NewSignal("12")
	var o, wide *codeInput
	tt := NewTester(func() {
		Column().Style(style.Width(500)).Children(func() {
			in := OneTimeCodeInput(v)
			in.Label("code")
			o = in.code
			w := OneTimeCodeInput(NewSignal(""))
			w.Label("wide").Style(style.Width(480))
			wide = w.code
		})
	}, 500, 300)
	tt.SetDirection(RightToLeft)
	tt.Frame()
	c := o.content()
	if b0, b5 := o.box(0), o.box(5); b0.X >= b5.X || b5.X+b5.W != c.W {
		t.Fatalf("boxes 0 %+v and 5 %+v in %v wide, want left to right at the right", b0, b5, c.W)
	}
	if b0, b5 := wide.box(0), wide.box(5); b0.X != 0 || abs32(b5.X+b5.W-wide.content().W) > 0.01 {
		t.Fatalf("a field given a width: boxes %+v, %+v", b0, b5)
	}
	tt.Focus("code")
	tt.Key(0, KeyLeft)
	if o.ed.caret != 1 {
		t.Fatalf("Left in a right-to-left window: caret %d, want 1", o.ed.caret)
	}
}

// Groups put a dash's room between them; a value the app sets is not cut
// to the length; a disabled field takes nothing.
func TestOneTimeCodeEdges(t *testing.T) {
	v := NewSignal("")
	disabled := NewSignal(false)
	invalid := NewSignal(false)
	var o *codeInput
	tt := NewTester(func() {
		TextInput(NewSignal("")).Label("before")
		in := OneTimeCodeInput(v).Groups(3, 3)
		in.Label("code").Disabled(disabled).Invalid(invalid)
		o = in.code
	}, 500, 300)
	tt.Frame()
	if o.n != 6 || o.box(3).X-(o.box(2).X+o.box(2).W) <= o.box(2).X-(o.box(1).X+o.box(1).W) {
		t.Fatalf("groups: %d boxes, %+v %+v %+v", o.n, o.box(1), o.box(2), o.box(3))
	}
	v.Set("1234567")
	tt.Frame()
	if v.Peek() != "1234567" {
		t.Fatalf("the app's value cut to %q", v.Peek())
	}
	v.Set("12")
	tt.Focus("before")
	tt.Key(0, KeyTab)
	if !tt.Focused("code") || o.ed.caret != 2 || o.ed.anchor != 2 {
		t.Fatalf("Tab into the field: caret %d-%d", o.ed.anchor, o.ed.caret)
	}
	invalid.Set(true)
	tt.Frame()
	if a, _ := tt.AccessNamed("code"); !a.Invalid {
		t.Fatal("not invalid")
	}
	disabled.Set(true)
	tt.Frame()
	tt.Type("3")
	if v.Peek() != "12" || tt.Focused("code") {
		t.Fatalf("disabled: %q", v.Peek())
	}
	tt.Image() // paints every state without trouble
}

func TestOneTimeCodeAutofill(t *testing.T) {
	v := NewSignal("")
	tt, _, _ := codeTester(t, v, nil)
	if got := tt.TextInputState().Traits.Autofill; got != AutofillOneTimeCode {
		t.Fatalf("default Autofill = %v, want AutofillOneTimeCode", got)
	}
	for _, masked := range []bool{false, true} {
		v := NewSignal("")
		tt, _, _ := codeTester(t, v, func(el *OneTimeCodeElement) {
			el.Autofill(AutofillNone)
			if masked {
				el.Masked(true)
			}
		})
		if got := tt.TextInputState().Traits.Autofill; got != AutofillNone {
			t.Fatalf("masked=%v: Autofill = %v, want AutofillNone", masked, got)
		}
	}
}
