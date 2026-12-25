package markdown

import (
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// The ground of code within text is rounded and hugs its glyphs, as it
// did before 1.0 (#2968): a line-tall square ground made the grounds of
// two lines touch.
func TestCodeSpanGroundRounded(t *testing.T) {
	red := style.RGB(255, 0, 0)
	o := &Options{Theme: &Theme{CodeBackground: red, LineHeight: 2}}
	var v *ViewElement
	tt := ui.NewTester(func() { v = View("The files `session.go` and `chat.go` went away.", o) }, 700, 200)
	tt.Frame()
	var code *ui.Span
	spans := rvRow(t, v.st, 1).para.spans
	for i := range spans {
		if spans[i].Text == "session.go" {
			code = &spans[i]
		}
	}
	if code == nil {
		t.Fatal("no span of the code")
	}
	r := style.Resolve(code.Style)
	if r.Radius() < 3 {
		t.Errorf("the code's ground has a radius of %v, want at least 3", r.Radius())
	}

	// Drawn: the ground is shorter than the line and its corners are cut.
	img := tt.Image()
	box := redBox(img)
	if box.Empty() {
		t.Fatal("no ground drawn")
	}
	para, ok := tt.Find("The files session.go and chat.go went away.")
	if !ok {
		t.Fatalf("no paragraph among %q", tt.Texts())
	}
	if h := float32(box.Dy()); h >= para.H-2 {
		t.Errorf("the ground is %.1f DIPs tall in a line %.1f tall: it fills the line instead of hugging the code", h, para.H)
	}
	if isRed(img, box.Min.X, box.Min.Y) {
		t.Errorf("the ground's top-left corner at %v is filled: it is square", box.Min)
	}
}

// redBox returns the bounds of the pure red pixels of img: the first
// code span's ground, to the right edge of the last.
func redBox(img *image.RGBA) image.Rectangle {
	var box image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if isRed(img, x, y) {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
		if !box.Empty() && y > box.Max.Y+4 {
			break
		}
	}
	// The first span's alone: up to the first column with no red.
	for x := box.Min.X; x < box.Max.X; x++ {
		col := false
		for y := box.Min.Y; y < box.Max.Y; y++ {
			col = col || isRed(img, x, y)
		}
		if !col {
			box.Max.X = x
			break
		}
	}
	return box
}

func isRed(img *image.RGBA, x, y int) bool {
	c := img.RGBAAt(x, y)
	return c.R > 240 && c.G < 20 && c.B < 20
}

// A table measures a cell as it is drawn, code in its own font and size
// (#2969): a cell holding code stays on one line where the table has
// room.
func TestTableCellWithCodeStaysOnOneLine(t *testing.T) {
	const table = "| N | Iterative (`fibIter`) | Notes |\n|---|---|---|\n| 10 | 55 | The same in both |\n"
	check := func(name string, o *Options) {
		t.Helper()
		tt := ui.NewTester(func() { View(table, o) }, 900, 300)
		tt.Frame()
		head, ok1 := tt.Find("Iterative (fibIter)")
		body, ok2 := tt.Find("55")
		if !ok1 || !ok2 {
			t.Fatalf("%s: a cell was not found among %q", name, tt.Texts())
		}
		// A code span larger than the body's text (InlineCodeSize > 1) can
		// grow its single line past the body's line height when the monospace
		// font's natural height exceeds LineHeight; compare against the cell's
		// own single-line height plus the row's padding.
		ref := ui.NewTester(func() { View("**Iterative (`fibIter`)**\n\n55\n", o) }, 900, 300)
		ref.Frame()
		single, _ := ref.Find("Iterative (fibIter)")
		plain, _ := ref.Find("55")
		want := body.H + max(0, single.H-plain.H)
		if head.H > want+1 {
			t.Errorf("%s: the header cell is %.1f DIPs tall, want at most %.1f (body %.1f, single line %.1f): the cell with code wrapped",
				name, head.H, want, body.H, single.H)
		}
	}
	// A code font wider than the text's.
	check("wide code font", &Options{Theme: &Theme{CodeFont: "monospace", InlineCodeSize: 1.2}})
	// And with the stock theme, as reported.
	check("stock theme", nil)
}

// A table makes a column as wide as the objects its cells draw, as math.
func TestTableCellMeasuresObjects(t *testing.T) {
	const table = "| a | b |\n|---|---|\n| $x$ | y |\n"
	o := &Options{Extensions: parser.Default | parser.ExtDollarMath, InlineMath: func(tex string, size float32) (InlineObject, bool) {
		return InlineObject{Width: 150, Height: 10, Draw: func(p *ui.Painter, r ui.Rect) {}}, true
	}}
	tt := ui.NewTester(func() { View(table, o) }, 900, 300)
	tt.Frame()
	head, ok := tt.Find("a")
	if !ok {
		t.Fatalf("no header cell among %q", tt.Texts())
	}
	if head.W < 150 {
		t.Errorf("the column of the math is %.1f DIPs wide, narrower than its 150 DIPs object", head.W)
	}
}

// Code within text keeps room between its ground and the text beside it
// (#3429), as CSS's text-autospace spaces ideographs from Latin letters:
// its ground's reach and Theme.InlineCodeMargin past it beside letters
// and ideographs, the ground's reach alone beside punctuation, none
// beside a space, and only at the ends of code split into spans.
func TestCodeSpanMargin(t *testing.T) {
	margins := func(src string, th *Theme) map[string][2]float32 {
		t.Helper()
		var v *ViewElement
		tt := ui.NewTester(func() { v = View(src, &Options{Theme: th}) }, 700, 200)
		tt.Frame()
		out := map[string][2]float32{}
		for _, sp := range rvRow(t, v.st, 1).para.spans {
			m := style.Resolve(sp.Style).Margin()
			out[sp.Text] = [2]float32{m.Left, m.Right}
		}
		return out
	}
	th := &Theme{FontSize: 16}
	size := 16 * float32(0.875) // CodeSize
	hug, gap := size*codeHug, float32(16*0.125)
	check := func(src, span string, want [2]float32) {
		t.Helper()
		got := margins(src, th)[span]
		if math.Abs(float64(got[0]-want[0])) > 1e-3 || math.Abs(float64(got[1]-want[1])) > 1e-3 {
			t.Errorf("%q: %q has margins %v, want %v", src, span, got, want)
		}
	}
	check("工作区只多了`package.json`和`package-lock.json`两个版本文件", "package.json", [2]float32{hug + gap, hug + gap})
	check("工作区只多了`package.json`和`package-lock.json`两个版本文件", "package-lock.json", [2]float32{hug + gap, hug + gap})
	check("The files `session.go` and more", "session.go", [2]float32{})
	check("Call (`f`), then", "f", [2]float32{hug, hug})
	check("请看`a`", "a", [2]float32{hug + gap, 0})
	check("`a`就好", "a", [2]float32{0, hug + gap})
	// Full-width punctuation draws its ink in one half of its cell, the
	// other blank: the margin on the side its ink faces the code (#4086).
	check("白底`Download for Windows`、深灰底`Read documentation`。", "Download for Windows", [2]float32{hug + gap, hug + gap})
	check("白底`Download for Windows`、深灰底`Read documentation`。", "Read documentation", [2]float32{hug + gap, hug + gap})
	check("甲、`b`。", "b", [2]float32{hug, hug + gap})
	check("见（`a`）与「`b`」", "a", [2]float32{hug + gap, hug + gap})
	check("见「`b`」", "b", [2]float32{hug + gap, hug + gap})
	check("如下：`a`，", "a", [2]float32{hug, hug + gap})
	check("`a`（注）", "a", [2]float32{0, hug})
	check("等待`a`〜", "a", [2]float32{hug + gap, hug + gap})
	check("イ・`a`・ロ", "a", [2]float32{hug, hug})
	// Code split into spans, by HTML within it: one ground, with margins
	// at its ends alone.
	split := margins("看<code>ab<b>cd</b></code>吧", th)
	if got := split["ab"]; got != [2]float32{hug + gap, 0} {
		t.Errorf("the code's first span has margins %v", got)
	}
	if got := split["cd"]; got != [2]float32{0, hug + gap} {
		t.Errorf("the code's last span has margins %v", got)
	}
	// None, as before.
	if got := margins("请看`a`吧", &Theme{FontSize: 16, InlineCodeMargin: -1})["a"]; got != [2]float32{} {
		t.Errorf("with InlineCodeMargin -1, margins %v", got)
	}
}
