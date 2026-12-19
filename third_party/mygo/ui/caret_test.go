package ui

import (
	"bytes"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A caret the app moves, or a value it replaces, in a text input with the
// keyboard shows for a whole blink, as a move by the keys does.
func TestCaretShowsAfterTheAppMovesIt(t *testing.T) {
	for _, change := range []string{"set text selection", "replace text"} {
		t.Run(change, func(t *testing.T) {
			for _, area := range []bool{false, true} {
				for _, wait := range []time.Duration{blinkInterval - 40*time.Millisecond, blinkInterval * 3 / 2} {
					v := NewSignal("hello")
					var setSel func(a, b int)
					tt := NewTester(func() {
						if area {
							in := TextArea(v)
							setSel = func(a, b int) { in.SetTextSelection(a, b) }
							in.Label("input").Style(style.Width(200), style.Height(40)).AutoFocus()
						} else {
							in := TextInput(v)
							setSel = func(a, b int) { in.SetTextSelection(a, b) }
							in.Label("input").Style(style.Width(200), style.Height(40)).AutoFocus()
						}
					}, 300, 100)
					tt.Frame()
					id := tt.find("input")
					tt.Advance(wait)
					tt.e.handle(func() {
						if change == "set text selection" {
							setSel(2, 2)
						} else {
							v.Set("xello")
						}
					})
					tt.Frame()
					if !tt.e.caretShown(id) {
						t.Fatalf("area %v, %v after the first frame: no caret after the app moved it", area, wait)
					}
					tt.Advance(blinkInterval - 40*time.Millisecond)
					if !tt.e.caretShown(id) {
						t.Fatalf("area %v, %v after the first frame: the caret blinks off before a whole blink", area, wait)
					}
					tt.Advance(40 * time.Millisecond)
					if tt.e.caretShown(id) {
						t.Fatalf("area %v, %v after the first frame: the caret does not blink off after a whole blink", area, wait)
					}
				}
			}
		})
	}
}

// A caret that the text's alignment puts against the right of the box
// shows inside the box, as it does where the text scrolls: drawn on the
// edge, the input's clip would cut it away. A text area's too, where a
// paragraph laid out right to left starts at the right.
func TestRightAlignedCaretShows(t *testing.T) {
	for _, test := range []struct {
		name, value string
		align       style.Alignment
		rtl         bool
		area        bool
		key         Key
	}{
		{"end empty", "", style.End, false, false, KeyEnd},
		{"end after text", "abc", style.End, false, false, KeyEnd},
		{"start right to left", "", style.Start, true, false, KeyEnd},
		{"area end empty", "", style.End, false, true, KeyEnd},
		{"area start right to left", "", style.Start, true, true, KeyEnd},
		{"area after left to right text, right to left", "abc", style.Start, true, true, KeyEnd},
		{"area before right to left text", "שלום", style.Start, false, true, KeyHome},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := NewSignal(test.value)
			tt := NewTester(func() {
				Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
					var el Element
					if test.area {
						el = TextArea(v).Element
					} else {
						el = TextInput(v).Element
					}
					if test.rtl {
						el.Direction(RightToLeft)
					}
					el.Style(style.Width(200), style.TextAlign(test.align)).Label("field").AutoFocus()
				})
			}, 260, 120)
			tt.Frame()
			tt.Key(0, test.key)
			box := box(t, tt, "field")
			on := bytes.Clone(tt.Image().Pix)
			stride := tt.Image().Stride
			tt.Advance(blinkInterval)
			off := tt.Image()
			blinked := -1
			for i := range on {
				if on[i] != off.Pix[i] {
					blinked = max(blinked, (i%stride)/4)
				}
			}
			if blinked < 0 {
				t.Fatalf("no caret blinks in %v", box)
			}
			// Inside the box, within its border and padding.
			if right := int(box.X + box.W); blinked >= right || blinked < right-16 {
				t.Errorf("the caret blinks at column %d, not at the right of %v", blinked, box)
			}
		})
	}
}

// caretWidthTest is the view of the caret width tests: a text input or
// area in a magenta caret on a light window, with a neighbor input of the
// default width.
type caretWidthTest struct {
	value    *Signal[string]
	width    *Signal[float32]
	area     bool
	textOnly *Signal[bool]
	neighbor bool
}

func newCaretWidthTester(c *caretWidthTest, scale float32) *Tester {
	if c.value == nil {
		c.value = NewSignal("")
	}
	if c.width == nil {
		c.width = NewSignal[float32](0)
	}
	if c.textOnly == nil {
		c.textOnly = NewSignal(false)
	}
	neighbor := NewSignal("")
	magenta := style.RGB(255, 0, 220)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(12), style.Align(style.Start), style.FontSize(20),
			style.Background(style.RGB(245, 245, 245)), style.TextColor(style.RGB(15, 15, 15)), style.SelectionColor(style.RGB(80, 150, 240))).Children(func() {
			look := func() style.Attr {
				return style.Of(style.Width(240), style.Height(60), style.Padding(8), style.NoShrink(true), style.CaretColor(magenta), style.CaretWidth(c.width.Get()))
			}
			Show(func() bool { return c.textOnly.Get() }, func() {
				Text(c.value).Label("caret target").Style(style.Dynamic(look))
			}, func() {
				if c.area {
					TextArea(c.value).Label("caret target").Style(style.Dynamic(look)).AutoFocus()
				} else {
					TextInput(c.value).Label("caret target").Style(style.Dynamic(look)).AutoFocus()
				}
			})
			if c.neighbor {
				TextInput(neighbor).Label("caret neighbor").Style(style.Width(240), style.Height(30), style.Padding(4), style.NoShrink(true), style.CaretColor(magenta))
			}
			Text("Ordinary label")
		})
	}, 320, 180)
	tt.SetScale(scale)
	tt.Frame()
	return tt
}

// caretPixels returns how many device pixels wide the magenta caret is.
func caretPixels(tt *Tester) int {
	img := tt.Image()
	var ink image.Rectangle
	found := false
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			p := img.RGBAAt(x, y)
			if p.R < 240 || p.G > 20 || p.B < 200 {
				continue
			}
			cell := image.Rect(x, y, x+1, y+1)
			if found {
				ink = ink.Union(cell)
			} else {
				ink, found = cell, true
			}
		}
	}
	return ink.Dx()
}

func wantCaretPixels(t *testing.T, tt *Tester, want int) {
	t.Helper()
	if got := caretPixels(tt); got != want {
		t.Fatalf("caret %d device pixels wide, want %d", got, want)
	}
}

// Style.CaretWidth is in DIPs, painted on whole device pixels as the caret
// of the system's fields is: rounded, at least one pixel; a negative one
// hides the caret alone.
func TestCaretWidthRasterizesDIPsForInputAndArea(t *testing.T) {
	for _, area := range []bool{false, true} {
		for i, scale := range []float32{1, 2} {
			for _, test := range []struct {
				name   string
				width  float32
				pixels [2]int
			}{
				{"default one DIP", 0, [2]int{1, 2}},
				{"two DIPs", 2, [2]int{2, 4}},
				{"fraction rounds in device pixels", 1.5, [2]int{2, 3}},
				{"positive fraction keeps one device pixel", .1, [2]int{1, 1}},
				{"negative hides only the caret", -3, [2]int{0, 0}},
			} {
				c := &caretWidthTest{area: area, width: NewSignal(test.width)}
				tt := newCaretWidthTester(c, scale)
				if got := caretPixels(tt); got != test.pixels[i] {
					t.Errorf("area %v, scale %v, %s: caret %d device pixels wide, want %d", area, scale, test.name, got, test.pixels[i])
				}
				if !tt.Focused("caret target") || !tt.TextInputState().Active {
					t.Errorf("area %v, %s: the width changed the focus or the input method", area, test.name)
				}
			}
		}
	}
}

// A wider caret blinks on the window's clock as any, and goes back to the
// default width as the style does, the text and focus untouched.
func TestCaretWidthRemovalAndBlinkUseTheFrameClock(t *testing.T) {
	for _, area := range []bool{false, true} {
		c := &caretWidthTest{area: area, width: NewSignal[float32](2), value: NewSignal("ab")}
		tt := newCaretWidthTester(c, 2)
		wantCaretPixels(t, tt, 4)
		tt.Advance(blinkInterval)
		wantCaretPixels(t, tt, 0)
		tt.Advance(blinkInterval)
		wantCaretPixels(t, tt, 4)
		tt.Advance(blinkInterval)
		wantCaretPixels(t, tt, 0)
		tt.Key(0, KeyLeft)
		wantCaretPixels(t, tt, 4)
		c.width.Set(0)
		tt.Frame()
		wantCaretPixels(t, tt, 2)
		if c.value.Peek() != "ab" || !tt.Focused("caret target") {
			t.Fatal("the caret's width changed the text or the focus")
		}
	}
}

// The caret's width paints: it changes no editing, no input method's
// geometry, and nothing else painted.
func TestCaretWidthDoesNotChangeEditingIMEOrCandidateGeometry(t *testing.T) {
	for _, area := range []bool{false, true} {
		plainC := &caretWidthTest{area: area, value: NewSignal("ab")}
		wideC := &caretWidthTest{area: area, value: NewSignal("ab"), width: NewSignal[float32](2)}
		plain, wide := newCaretWidthTester(plainC, 2), newCaretWidthTester(wideC, 2)
		both := func(fn func(tt *Tester)) {
			fn(plain)
			fn(wide)
		}
		same := func(step string) {
			t.Helper()
			a, b := editOf(t, plain, "caret target"), editOf(t, wide, "caret target")
			if a.text != b.text || a.anchor != b.anchor || a.caret != b.caret || a.composing != b.composing {
				t.Fatalf("area %v, %s: the width changed the editing: %q %d,%d %q and %q %d,%d %q", area, step,
					a.text, a.anchor, a.caret, a.composing, b.text, b.anchor, b.caret, b.composing)
			}
			if p, w := plain.TextInputState(), wide.TextInputState(); p.Caret != w.Caret || p.Active != w.Active {
				t.Fatalf("area %v, %s: the width moved what input methods see: %+v and %+v", area, step, p.Caret, w.Caret)
			}
		}
		same("first")
		both(func(tt *Tester) { tt.Key(Shift, KeyLeft) })
		same("selecting")
		if ed := editOf(t, plain, "caret target"); ed.anchor != 2 || ed.caret != 1 {
			t.Fatalf("selected %d,%d", ed.anchor, ed.caret)
		}
		both(func(tt *Tester) { tt.Advance(blinkInterval) })
		if !bytes.Equal(plain.Image().Pix, wide.Image().Pix) {
			t.Fatal("the width changed the text or the selection painted while the caret blinked off")
		}
		both(func(tt *Tester) { tt.Type("Z") })
		same("typed")
		if plainC.value.Peek() != "aZ" {
			t.Fatalf("typed over the selection: %q", plainC.value.Peek())
		}
		both(func(tt *Tester) { tt.Command("undo") })
		same("undone")
		if ed := editOf(t, plain, "caret target"); plainC.value.Peek() != "ab" || ed.anchor != 2 || ed.caret != 1 {
			t.Fatalf("undone to %q selecting %d,%d", plainC.value.Peek(), ed.anchor, ed.caret)
		}
		both(func(tt *Tester) { tt.Compose("中文", 1) })
		same("composing")
		if ed := editOf(t, plain, "caret target"); ed.composing == "" {
			t.Fatal("not composing")
		}
		both(func(tt *Tester) { tt.Advance(blinkInterval) })
		if !bytes.Equal(plain.Image().Pix, wide.Image().Pix) {
			t.Fatal("the width changed what an input method composes or its underline")
		}
		both(func(tt *Tester) { tt.Type("中文") })
		same("committed")
		if plainC.value.Peek() != "a中文" {
			t.Fatalf("committed %q", plainC.value.Peek())
		}
		both(func(tt *Tester) { tt.Command("undo") })
		same("commit undone")
		if plainC.value.Peek() != "ab" {
			t.Fatalf("undone the commit to %q", plainC.value.Peek())
		}
	}
}

// A width set on one input is not its neighbor's, nor another window's.
func TestCaretWidthOverrideDoesNotAffectNeighborOrAnotherWindow(t *testing.T) {
	wideC := &caretWidthTest{width: NewSignal[float32](3), neighbor: true}
	wide := newCaretWidthTester(wideC, 1)
	wantCaretPixels(t, wide, 3)
	if err := wide.Click("caret neighbor"); err != nil {
		t.Fatal(err)
	}
	wantCaretPixels(t, wide, 1)
	if err := wide.Click("caret target"); err != nil {
		t.Fatal(err)
	}
	wantCaretPixels(t, wide, 3)
	plain := newCaretWidthTester(&caretWidthTest{}, 1)
	wantCaretPixels(t, plain, 1)
	wideC.width.Set(-1)
	wide.Frame()
	plain.Frame()
	wantCaretPixels(t, wide, 0)
	wantCaretPixels(t, plain, 1)
	wideC.width.Set(0)
	wide.Frame()
	wantCaretPixels(t, wide, 1)
}

// A plain text with the style of an input's wide caret paints as one
// without it: it has no caret.
func TestCaretWidthIgnoresNonEditableText(t *testing.T) {
	c := &caretWidthTest{width: NewSignal[float32](3), value: NewSignal("Same text")}
	tt := newCaretWidthTester(c, 1)
	wantCaretPixels(t, tt, 3)
	c.textOnly.Set(true)
	tt.Frame()
	plain := newCaretWidthTester(&caretWidthTest{value: NewSignal("Same text"), textOnly: NewSignal(true)}, 1)
	if !bytes.Equal(tt.Image().Pix, plain.Image().Pix) {
		t.Fatal("CaretWidth changed a plain Text")
	}
	c.textOnly.Set(false)
	c.width.Set(0)
	tt.Frame()
	if err := tt.Click("caret target"); err != nil {
		t.Fatal(err)
	}
	wantCaretPixels(t, tt, 1)
	if c.value.Peek() != "Same text" {
		t.Fatalf("the input's value changed to %q", c.value.Peek())
	}
}
