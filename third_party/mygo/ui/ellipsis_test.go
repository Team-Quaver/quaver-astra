package ui

import (
	"fmt"
	"image"
	"testing"

	"github.com/egoist/mygo/style"
)

// A text cut with an ellipsis that is given no room, or almost none,
// shows nothing, keeps the height of its line and paints nothing outside
// its box, however it is cut, selectable or not.
func TestEllipsisZeroAndNarrowWidth(t *testing.T) {
	const path = "src/components/settings/appearance/theme/picker.go"
	bg, fg := style.RGB(255, 255, 255), style.RGB(220, 20, 20)
	var full Element
	NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			full = Text(path).Style(style.FontSize(14), style.MaxLines(1))
		})
	}, 600, 60)
	wantH := full.Bounds().H
	if wantH <= 0 {
		t.Fatalf("the line is %v high", wantH)
	}
	cut := style.Of(style.FontSize(14), style.TextColor(fg), style.MaxLines(1), style.MinWidth(0))
	modes := []struct {
		name     string
		maxLines int
		make     func() Element
	}{
		{"shrink", 1, func() Element { return Text(path).Style(cut) }},
		{"grow from zero", 1, func() Element {
			return Text(path).Style(cut, style.Width(0), style.Grow(1))
		}},
		{"middle", 1, func() Element { return Text(path).Style(cut).TruncateMiddle() }},
		{"start", 1, func() Element { return Text(path).Style(cut).TruncateStart() }},
		{"selectable", 1, func() Element { return Text(path).Style(cut).Selectable() }},
		{"two lines", 2, func() Element { return Text(path).Style(cut, style.MaxLines(2)) }},
	}
	pure := func(t *testing.T, img *image.RGBA, x0, x1, y0, y1 int) {
		t.Helper()
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if got := img.RGBAAt(x, y); got.R != bg.R || got.G != bg.G || got.B != bg.B {
					t.Fatalf("pixel (%d,%d) outside the text's box is %v", x, y, got)
				}
			}
		}
	}
	for _, mode := range modes {
		for _, room := range []int{0, 3} {
			t.Run(fmt.Sprintf("%s/room %d", mode.name, room), func(t *testing.T) {
				w := float32(100 + room + 50)
				var label Element
				tt := NewTester(func() {
					Box().Style(style.Background(bg), style.Width(w), style.Height(60)).Children(func() {
						Row().Style(style.Width(w), style.Align(style.Start)).Children(func() {
							Box().Style(style.Width(100), style.Height(24), style.NoShrink(true))
							label = mode.make()
							label.Label("label")
							// The sibling is transparent, for text running
							// over it to show on the background.
							Box().Style(style.Width(50), style.Height(40), style.NoShrink(true))
						})
					})
				}, w, 60)
				b := label.Bounds()
				if b.W != float32(room) {
					t.Fatalf("the label is %v wide, want %d", b.W, room)
				}
				if mode.maxLines == 1 {
					if b.H != wantH {
						t.Errorf("the label is %v high, want %v", b.H, wantH)
					}
					l := layoutOf(t, tt, "label")
					shown := 0
					for _, g := range l.Lines[0].Glyphs {
						if g.Runes > 0 {
							shown++
						}
					}
					if !l.Truncated || len(l.Lines) != 1 || shown != 0 {
						t.Errorf("truncated %v, %d lines, %d glyphs of the text", l.Truncated, len(l.Lines), shown)
					}
				}
				if mode.name == "selectable" {
					tt.ClickAt(Point{100, 10})
					tt.Press(Point{100, 10}, 0)
					tt.MoveTo(Point{110, 10})
					tt.Release(Point{110, 10})
				}
				img := tt.Image()
				pure(t, img, 100+room, 100+room+50, 0, 40)
				if room == 0 {
					pure(t, img, 90, 100, 0, 40)
				}
			})
		}
	}
}
