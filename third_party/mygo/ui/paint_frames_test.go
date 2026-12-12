package ui

import (
	"bytes"
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestAnimatedPathShowsInEveryFrame draws another wave each frame: the
// atlas must not fill up with the old ones and leave a frame without its
// wave, or without its text.
func TestAnimatedPathShowsInEveryFrame(t *testing.T) {
	n := 0
	var wave Element
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Text("Wave")
			wave = Box().Style(style.Grow(1), style.Width(style.Fill)).Draw(func(p *Painter, r Rect) {
				var path Path
				for i := 0; i <= 100; i++ {
					x := r.X + 10 + float32(i)*(r.W-20)/100
					y := r.Y + r.H/2 + float32(math.Sin(float64(i)/8+float64(n)/5))*(r.H/2-20)
					if i == 0 {
						path.MoveTo(x, y)
					} else {
						path.LineTo(x, y)
					}
				}
				p.StrokePath(&path, 3, style.RGB(20, 60, 230))
			})
		})
	}, 600, 400)
	tt.SetScale(2)
	for ; n < 80; n++ {
		wave.Repaint()
		tt.Frame()
		if ink := countBlue(tt.Image()); ink < 2000 {
			t.Fatalf("frame %d shows %d pixels of the wave", n, ink)
		}
		if !tt.HasText("Wave") {
			t.Fatalf("frame %d lost its text", n)
		}
	}
}

// TestFramesStayWholeWhenTheAtlasFills paints 48 different discs,
// together larger than the atlas starts, frame after frame: each frame
// shows all of them, as the first did.
func TestFramesStayWholeWhenTheAtlasFills(t *testing.T) {
	var discs Element
	tt := NewTester(func() {
		discs = Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
			for i := 0; i < 48; i++ {
				var path Path
				cx := r.X + 60 + float32(i%8)*110
				cy := r.Y + 60 + float32(i/8)*110
				path.Circle(cx, cy, 40+float32(i)/4)
				p.FillPath(&path, style.RGB(20, 60, 230))
			}
		})
	}, 900, 700)
	tt.SetScale(2)
	want := bytes.Clone(tt.Image().Pix)
	if n := countBlue(tt.Image()); n < 48*3000 {
		t.Fatalf("the first frame shows %d pixels of discs", n)
	}
	for i := 0; i < 4; i++ {
		discs.Repaint()
		tt.Frame()
		if !bytes.Equal(tt.Image().Pix, want) {
			t.Fatalf("frame %d differs from the first: %d pixels of discs", i+2, countBlue(tt.Image()))
		}
	}
}

// TestFramesRedrawOnlyWhatChanged draws the frames of a small app as a
// window drawing in memory does, only what changed of each, through
// hovering, clicks, typing, the focus moving, scrolling, selecting and the
// theme going dark: each frame is the one drawn whole.
func TestFramesRedrawOnlyWhatChanged(t *testing.T) {
	count, agree, name, sel := NewSignal(0), NewSignal(false), NewSignal(""), NewSignal(-1)
	rows := make([]int, 30)
	for i := range rows {
		rows[i] = i
	}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(12)).Children(func() {
			Text(func() string { return fmt.Sprintf("Clicked %d times", count.Get()) })
			Button("Increment").OnClick(func() { count.Set(count.Get() + 1) })
			Checkbox(agree, "I agree")
			TextInput(name).Label("Name")
			Button("Done")
			List(rows, func(i int) int { return i }, func(i int, r ListRow) {
				Text(fmt.Sprintf("Row %d", i)).Style(style.Padding(6))
			}).Select(sel).Style(style.Height(200), style.Width(style.Fill))
		})
	}, 640, 600)
	tt.SetScale(2)
	var shown partialImage
	check := func(what string) {
		t.Helper()
		if !bytes.Equal(shown.frame(tt), tt.Image().Pix) {
			t.Fatalf("after %s, the frame differs from a whole drawing", what)
		}
	}
	check("the first frame")
	r := box(t, tt, "Increment")
	tt.MoveTo(Point{r.X + 5, r.Y + 5})
	tt.Frame()
	check("hovering a button")
	tt.Click("Increment")
	check("a click")
	tt.Click("I agree")
	check("a check box")
	tt.Click("Name")
	tt.Type("Ada")
	check("typing")
	tt.Key(0, KeyTab)
	check("moving the focus")
	row := box(t, tt, "Row 3")
	tt.Scroll(Point{row.X + 10, row.Y + 10}, 0, 100)
	check("scrolling")
	tt.Click("Row 7")
	check("selecting a row")
	tt.SetDark(true)
	check("going dark")
	if count.Get() != 1 || !agree.Get() || name.Get() != "Ada" || sel.Get() != 7 {
		t.Errorf("count %d, agree %v, name %q, selected %d", count.Get(), agree.Get(), name.Get(), sel.Get())
	}
}
