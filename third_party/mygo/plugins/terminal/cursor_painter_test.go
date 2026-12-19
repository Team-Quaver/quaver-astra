package terminal

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A CursorPainter paints the cursor in both layers, following it as it
// moves, in place of the view's own; DrawText shows the text under a
// block it paints, and nil gives the cursor back to the view (#3118).
func TestCursorPainter(t *testing.T) {
	loadLib(t)
	th := &Theme{Foreground: style.Hex("#c0c0c0"), Background: style.Hex("#000000"), Cursor: style.Hex("#ff0000")}
	var calls []CursorPaint
	painter := func(p *ui.Painter, c CursorPaint) {
		calls = append(calls, c)
		if c.Layer == CursorUnder && c.Shown {
			// A block a cell to the right of the cursor, in blue.
			r := c.Cell
			r.X += c.CellSize.Width
			p.Fill(r, style.RGB(0, 0, 255), 0)
		}
		if c.Layer == CursorOver && c.Shown {
			r := c.Cell
			r.X += c.CellSize.Width
			c.DrawText(p, r, style.RGB(0, 255, 0))
		}
	}
	term, err := New(Options{Conn: newPipe(), Theme: th, NoBlink: true, CursorPainter: painter})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { show(term) }, 400, 200)
	tt.Frame()
	at := func(col, row int) [3]uint8 {
		x, y := cellCenter(term, col, row)
		s := term.v.scale
		c := tt.Image().RGBAAt(int(x*s), int(y*s))
		return [3]uint8{c.R, c.G, c.B}
	}
	layers := map[CursorLayer]bool{}
	for _, c := range calls {
		layers[c.Layer] = true
	}
	if !layers[CursorUnder] || !layers[CursorOver] {
		t.Fatalf("layers painted: %v", layers)
	}
	last := calls[len(calls)-1]
	if !last.Shown || last.Color != th.Cursor || last.Style != CursorBlock {
		t.Errorf("cursor %+v", last)
	}
	if got := at(0, 0); got[0] > 40 {
		t.Errorf("the view painted its own cursor: %v", got)
	}
	if got := at(1, 0); got != [3]uint8{0, 0, 255} {
		t.Errorf("the painter's block is %v", got)
	}
	// It follows the cursor, and DrawText shows the letter under it.
	term.Feed([]byte("abc\x1b[2G"))
	tt.Frame()
	if got := at(2, 0); got[2] < 200 {
		t.Errorf("the painter's block did not follow the cursor: %v", got)
	}
	var green bool
	x, y := cellCenter(term, 2, 0)
	s := term.v.scale
	img := tt.Image()
	cw, ch := term.v.cellW, term.v.cellH
	for py := int(y*s) - ch/2; py < int(y*s)+ch/2; py++ {
		for px := int(x*s) - cw/2; px < int(x*s)+cw/2; px++ {
			if c := img.RGBAAt(px, py); c.G > 200 && c.R < 80 {
				green = true
			}
		}
	}
	if !green {
		t.Error("DrawText drew no letter under the block")
	}
	// A bar fills a thin part of its cell.
	term.Feed([]byte("\x1b[6 q"))
	tt.Frame()
	if c := calls[len(calls)-1]; c.Style != CursorBar || c.Rect.W >= c.Cell.W {
		t.Errorf("a bar: %+v", c)
	}
	// A hidden cursor still says its cell.
	term.Feed([]byte("\x1b[?25l"))
	tt.Frame()
	if c := calls[len(calls)-1]; c.Shown || c.Cell.W == 0 {
		t.Errorf("a hidden cursor: %+v", c)
	}
	term.Feed([]byte("\x1b[?25h\x1b[2 q\x1b[6G"))
	term.SetCursorPainter(nil)
	tt.Frame()
	if got := at(5, 0); got != [3]uint8{255, 0, 0} {
		t.Errorf("the view's own cursor is %v without a painter", got)
	}
}
