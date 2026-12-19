package ui

import (
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestTextAreaLaysOutAsWholeText checks that a text area laid out a
// paragraph at a time puts its carets where the text laid out whole has
// them, and is as high.
func TestTextAreaLaysOutAsWholeText(t *testing.T) {
	s := strings.Repeat("A paragraph long enough to wrap in the text area, twice over at least, with words.\n\nshort\n", 4)
	tt := NewTester(func() {
		TextArea(NewSignal(s)).Label("area").Style(style.Width(300), style.Height(2000))
	}, 400, 2100)
	ed := editOf(t, tt, "area")
	whole := ShapeText(s, style.Attr{}, ed.width)
	for i := 0; i <= ed.n(); i++ {
		x, y, h := ed.caretXY(i)
		wx, wy, wh := whole.Caret(i)
		if x != wx || y != wy || h != wh {
			t.Fatalf("caret %d at %v, %v, %v; laid out whole, at %v, %v, %v", i, x, y, h, wx, wy, wh)
		}
	}
	if got := ed.hs.top(len(ed.paras), 0); float32(got) != whole.Height {
		t.Errorf("the text is %v high, laid out whole %v", got, whole.Height)
	}
}

// A drag let go of before a frame draws selects as far as with frames,
// and a key pressed after it acts on that selection, the drag over.
func TestTextAreaDragReleaseBeforeFrame(t *testing.T) {
	v := NewSignal("a line of text to select by dragging")
	tt := NewTester(func() {
		TextArea(v).Label("area").Style(style.Grow(1))
	}, 400, 300)
	ed := editOf(t, tt, "area")
	move := func(x float32) {
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(x), Y: 15})
	}
	tt.Press(Point{20, 15}, 0)
	tt.MoveTo(Point{80, 15})
	tt.MoveTo(Point{140, 15})
	tt.Release(Point{140, 15})
	want := ed.caret
	tt.Advance(time.Second)
	tt.Press(Point{20, 15}, 0)
	tt.MoveTo(Point{80, 15})
	move(110)
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 140, Y: 15})
	move(60)
	rest(tt)
	if ed.caret != want {
		t.Errorf("let go before a frame: selected to %d, want %d as with frames", ed.caret, want)
	}
	// Right, pressed after the release before a frame, collapses the
	// selection where the drag ended, and the drag selects no more.
	tt.Advance(time.Second)
	tt.Press(Point{20, 15}, 0)
	tt.MoveTo(Point{80, 15})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 140, Y: 15})
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyRight, PhysicalKey: platform.KeyRight})
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.KeyRight, PhysicalKey: platform.KeyRight})
	tt.Frame()
	if ed.anchor != want || ed.caret != want {
		t.Errorf("Right after letting go before a frame: selected %d to %d, want the caret at %d", ed.anchor, ed.caret, want)
	}
}

// TestTextAreaUndoAppLog checks that the last step of undo stays one
// however often the app sets the text after it, as a log does, and that
// undoing it takes the app's texts back.
func TestTextAreaUndoAppLog(t *testing.T) {
	v := NewSignal("")
	tt := NewTester(func() {
		TextArea(v).Label("area").Style(style.Grow(1)).AutoFocus()
	}, 400, 300)
	ed := editOf(t, tt, "area")
	tt.Type("x")
	steps := len(ed.hist.undo)
	for range 100 {
		v.Set(v.Peek() + "a line of the log\n")
		tt.Frame()
	}
	if n := len(ed.hist.undo); n != steps {
		t.Errorf("the app's texts made %d steps of undo, want %d", n, steps)
	}
	tt.Key(Cmd, KeyZ)
	if v.Peek() != "" {
		t.Errorf("undo made %q", v.Peek())
	}
}

// TestTextAreaHeightCountsParagraphs (pre-1.0's inputHeight, at
// 53e31139c): a text area is a line high for each paragraph of its text,
// three at least, however they wrap; its theme's MinHeight holds it
// higher, and a MaxHeight bounds it.
func TestTextAreaHeightCountsParagraphs(t *testing.T) {
	draft := NewSignal("")
	tt := NewTester(func() {
		Column().Style(style.Width(200)).Children(func() {
			TextAreaBase(draft).Label("Base")
			TextArea(draft).Label("Themed")
			TextArea(draft).Label("Bounded").Style(style.MaxHeight(120))
		})
	}, 400, 2000)
	lineH := editOf(t, tt, "Base").lineH
	heights := func() (base, themed, bounded float32) {
		return box(t, tt, "Base").H, box(t, tt, "Themed").H, box(t, tt, "Bounded").H
	}
	_, top, _, bottom := tt.e.style(tt.find("Themed")).edges()
	themedOf := func(lines int) float32 { return max(float32(lines)*lineH+top+bottom, 80) }
	for _, c := range []struct {
		what  string
		text  string
		lines int
	}{
		{"empty", "", 3},
		{"one line", "one line", 3},
		{"a paragraph wrapping many times", strings.Repeat("word ", 60), 3},
		{"five paragraphs", strings.Repeat("line\n", 4) + "line", 5},
		{"ten paragraphs", strings.Repeat("line\n", 9) + "line", 10},
	} {
		draft.Set(c.text)
		tt.Frame()
		base, themed, bounded := heights()
		if math.Abs(float64(base-float32(c.lines)*lineH)) > 0.01 {
			t.Errorf("%s: the base is %v high, want %d lines, %v", c.what, base, c.lines, float32(c.lines)*lineH)
		}
		if want := themedOf(c.lines); math.Abs(float64(themed-want)) > 0.01 {
			t.Errorf("%s: the text area is %v high, want %v", c.what, themed, want)
		}
		if want := min(themedOf(c.lines), 120); math.Abs(float64(bounded-want)) > 0.01 {
			t.Errorf("%s: the bounded text area is %v high, want %v", c.what, bounded, want)
		}
	}
}

// The app reads and sets the selection of a text area; typing follows
// it, and a selection past the end stops at it.
func TestTextSelection(t *testing.T) {
	draft := NewSignal("hello world")
	var input *TextAreaElement
	tt := NewTester(func() {
		input = TextArea(draft)
		input.Label("Draft")
	}, 400, 300)
	if err := tt.Click("Draft"); err != nil {
		t.Fatal(err)
	}
	tt.e.handle(func() { input.SetTextSelection(5, 5) })
	if start, end := input.TextSelection(); start != 5 || end != 5 {
		t.Fatalf("caret at %d–%d, want 5", start, end)
	}
	tt.Type(",")
	if draft.Peek() != "hello, world" {
		t.Fatalf("typed into %q", draft.Peek())
	}
	if start, end := input.TextSelection(); start != 6 || end != 6 {
		t.Errorf("caret at %d–%d after typing, want 6", start, end)
	}
	tt.e.handle(func() { input.SetTextSelection(0, 99) })
	if start, end := input.TextSelection(); start != 0 || end != utf8.RuneCountInString(draft.Peek()) {
		t.Errorf("selection %d–%d, want the whole text", start, end)
	}
	// From its end back: Shift and an arrow move the end set last, the
	// caret, and keep the anchor.
	tt.e.handle(func() { input.SetTextSelection(5, 2) })
	tt.Key(Shift, KeyLeft)
	if start, end := input.TextSelection(); start != 1 || end != 5 {
		t.Errorf("selection %d–%d after Shift-Left, want 1–5", start, end)
	}
}

// inked returns the first and last columns of the box of the element
// labeled name with pixels darker than dark in them.
func inked(t *testing.T, tt *Tester, name string, dark uint8) (first, last int, r Rect) {
	t.Helper()
	img := tt.Image()
	r = box(t, tt, name)
	first, last = -1, -1
	for x := int(r.X); x < int(r.X+r.W); x++ {
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			if px := img.RGBAAt(x, y); px.R < dark && px.G < dark && px.B < dark {
				if first < 0 {
					first = x
				}
				last = x
				break
			}
		}
	}
	return first, last, r
}

// A placeholder shows in the lines of its input, whose line height is
// fixed or not.
func TestPlaceholderWithFixedLineHeight(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(10)).Children(func() {
			TextArea(NewSignal("")).Placeholder("Area").Label("A").Style(style.Width(200), style.FixedLineHeight(19))
			TextInput(NewSignal("")).Placeholder("Input").Label("B").Style(style.Width(200), style.FixedLineHeight(19))
		})
	}, 300, 120)
	for _, name := range []string{"A", "B"} {
		if first, _, r := inked(t, tt, name, 200); first < 0 {
			t.Errorf("the placeholder of %s draws nothing in %v", name, r)
		}
	}
}

// A single-line input's text goes where TextAlign puts it while it fits.
func TestInputTextAlign(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Width(200)).Children(func() {
			TextInput(NewSignal("abc")).Label("Left")
			TextInput(NewSignal("abc")).Label("Right").Style(style.TextAlign(style.End))
		})
	}, 300, 100)
	l0, _, _ := inked(t, tt, "Left", 128)
	r0, r1, r := inked(t, tt, "Right", 128)
	if l0 < 0 || r0 < 0 {
		t.Fatalf("no text drawn: %d, %d", l0, r0)
	}
	if r0 <= l0+50 || float32(r1) < r.X+r.W-16 {
		t.Errorf("right-aligned text spans %d–%d in %v; left-aligned starts at %d", r0, r1, r, l0)
	}
}

// A single-line input's placeholder stays on its line, cut off at the
// box, where a text area's wraps.
func TestInputPlaceholderStaysOnItsLine(t *testing.T) {
	const long = "mmmm mmmm mmmm mmmm mmmm mmmm"
	tt := NewTester(func() {
		TextInput(NewSignal("")).Placeholder(long).Label("Field").Style(style.Width(120))
		TextArea(NewSignal("")).Placeholder(long).Label("Area").Style(style.Width(120))
	}, 300, 200)
	field, area := box(t, tt, "Field"), box(t, tt, "Area")
	if field.H > area.H/1.5 {
		t.Errorf("the input is %v high, the text area with its placeholder wrapped %v", field.H, area.H)
	}
	if _, last, _ := inked(t, tt, "Field", 160); float32(last) > field.X+field.W {
		t.Errorf("the input's placeholder runs to %d, out of its box %v", last, field)
	}
}

// TestTextAreaClipsToCorners keeps the text of a text area scrolled to
// show part of a line at the top and the bottom inside its border's
// rounded corners.
func TestTextAreaClipsToCorners(t *testing.T) {
	red := style.RGB(255, 0, 0)
	s := strings.Repeat("overflow text ", 200)
	const border, radius = 1, 20
	tt := NewTester(func() {
		Column().Style(style.Padding(100, 20)).Children(func() {
			// Padding of a DIP brings the text into the corners.
			TextArea(NewSignal(s)).Style(style.Padding(1), style.TextColor(red), style.Width(300), style.Height(120),
				style.BorderWidth(border), style.BorderColor(style.RGB(0, 0, 0)), style.Radius(radius))
		})
	}, 400, 300)
	tt.SetScale(2)
	// Part of a line shows at the top and at the bottom.
	tt.Scroll(Point{150, 150}, 0, 157)
	img := tt.Image()
	sc := img.Bounds().Dx() / 400
	// out returns how far the point (x, y) is outside the box the text may
	// show in, in DIPs: inside the border, with the corners inside it
	// rounded.
	x0, y0, x1, y1 := float32(20+border), float32(100+border), float32(320-border), float32(220-border)
	r := float32(radius - border)
	out := func(x, y float32) float32 {
		dx := max(x0+r-x, x-(x1-r), 0)
		dy := max(y0+r-y, y-(y1-r), 0)
		if dx > 0 && dy > 0 {
			return float32(math.Hypot(float64(dx), float64(dy))) - r
		}
		return max(x0-x, x-x1, y0-y, y-y1)
	}
	inside, outside := 0, 0
	for y := 0; y < 300*sc; y++ {
		for x := 0; x < 400*sc; x++ {
			if c := img.RGBAAt(x, y); c.R > 150 && c.G < 100 && c.B < 100 {
				if out((float32(x)+0.5)/float32(sc), (float32(y)+0.5)/float32(sc)) > 0.5/float32(sc) {
					outside++
				} else {
					inside++
				}
			}
		}
	}
	if inside == 0 {
		t.Fatal("no text shows in the text area")
	}
	if outside > 0 {
		t.Fatalf("%d pixels of text outside the rounded box", outside)
	}
}
