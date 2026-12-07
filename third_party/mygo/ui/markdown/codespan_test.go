package markdown

import (
	"image"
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
	// A code font wider than the text's.
	o := &Options{Theme: &Theme{CodeFont: "monospace", InlineCodeSize: 1.2}}
	tt := ui.NewTester(func() { View(table, o) }, 900, 300)
	tt.Frame()
	head, ok1 := tt.Find("Iterative (fibIter)")
	body, ok2 := tt.Find("55")
	if !ok1 || !ok2 {
		t.Fatalf("a cell was not found among %q", tt.Texts())
	}
	if head.H > body.H+1 {
		t.Errorf("the header cell is %.1f DIPs tall and the one under it %.1f: the cell with code wrapped", head.H, body.H)
	}
	// And with the stock theme, as reported.
	tt = ui.NewTester(func() { View(table, nil) }, 900, 300)
	tt.Frame()
	head, _ = tt.Find("Iterative (fibIter)")
	body, _ = tt.Find("55")
	if head.H > body.H+1 {
		t.Errorf("stock theme: the header cell is %.1f DIPs tall and the one under it %.1f", head.H, body.H)
	}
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
