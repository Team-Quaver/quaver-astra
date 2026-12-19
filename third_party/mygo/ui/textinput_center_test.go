package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A text input taller than its line centers the line, its caret and its
// placeholder, as it did before 1.0: the rewrite drew them at the top.
func TestTextInputCentersItsLine(t *testing.T) {
	q := NewSignal("")
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			TextInput(q).Placeholder("Search").Label("in").Style(style.Width(200), style.Height(60), style.FontSize(13))
		})
	}, 300, 100)
	r, _ := tt.Find("in")
	mid := func() float32 {
		g := tt.scene().Glyphs
		if len(g) == 0 {
			t.Fatal("nothing drawn")
		}
		lo, hi := g[0].Y, g[0].Y
		for _, gl := range g {
			lo, hi = min(lo, gl.Y), max(hi, gl.Y)
		}
		return (lo + hi) / 2
	}
	// The placeholder, and then the text, sit in the middle, not at the top.
	if m := mid(); m < r.Y+r.H/3 || m > r.Y+2*r.H/3 {
		t.Fatalf("placeholder at %v in %+v", m, r)
	}
	tt.Click("in")
	tt.Type("hello")
	tt.Frame()
	if m := mid(); m < r.Y+r.H/3 || m > r.Y+2*r.H/3 {
		t.Fatalf("text at %v in %+v", m, r)
	}
	// The caret the IME places its window by goes with it.
	c := tt.TextInputState().Caret
	if m := float32(c.Y + c.H/2); m < r.Y+r.H/3 || m > r.Y+2*r.H/3 {
		t.Fatalf("caret %+v in %+v", c, r)
	}
	// A click anywhere in it still places the caret by x.
	tt.ClickAt(Point{r.X + r.W - 4, r.Y + r.H - 4})
	tt.Type("!")
	if q.Peek() != "hello!" {
		t.Fatalf("typed %q", q.Peek())
	}
}
