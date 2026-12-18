package ui

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
)

// paddingInk returns the pixels img differs in from blank, the same field
// with no text, in the strips of the field's padding beside its content
// box, which spans x0 to x1: those of text painted there.
func paddingInk(img, blank *image.RGBA, f Rect, x0, x1 int) (left, right int) {
	for y := int(f.Y) + 2; y < int(f.Y+f.H)-2; y++ {
		for x := int(f.X) + 2; x < int(f.X+f.W)-2; x++ {
			if img.RGBAAt(x, y) == blank.RGBAAt(x, y) {
				continue
			}
			if x < x0 {
				left++
			} else if x >= x1 {
				right++
			}
		}
	}
	return left, right
}

// TestTextInputClipsToContent checks that text longer than a field is cut
// at its content box, at either side it runs past, with its selection and
// its placeholder: SearchField's icons are in its padding.
func TestTextInputClipsToContent(t *testing.T) {
	const long = "a_long_file_name_that_scrolls.svg"
	const pad = 24
	shot := func(value, placeholder string, dir Direction, act func(tt *Tester)) (*image.RGBA, Rect) {
		var f *TextInputElement
		tt := NewTester(func() {
			Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
				f = TextInput(NewSignal(value))
				f.Placeholder(placeholder).Label("field").Style(style.Width(120), style.PaddingX(pad), style.CaretWidth(-1))
			})
		}, 200, 60)
		tt.SetDirection(dir)
		if err := tt.Focus("field"); err != nil {
			t.Fatal(err)
		}
		if act != nil {
			act(tt)
		}
		tt.Frame()
		return snapshot(tt.Image()), f.Bounds()
	}
	for _, dir := range []struct {
		name string
		v    Direction
	}{{"left to right", LeftToRight}, {"right to left", RightToLeft}} {
		blank, f := shot("", "", dir.v, nil)
		// The border's width is in the content box's edges.
		x0, x1 := int(f.X)+pad+1, int(f.X+f.W)-pad-1
		for _, c := range []struct {
			name, value, placeholder string
			act                      func(tt *Tester)
		}{
			{"at the end", long, "", func(tt *Tester) { tt.Key(0, KeyEnd) }},
			{"at the start", long, "", func(tt *Tester) { tt.Key(0, KeyHome) }},
			{"in the middle", long, "", func(tt *Tester) {
				tt.Key(0, KeyEnd)
				for range 16 {
					tt.Key(0, KeyLeft)
				}
			}},
			{"selected", long, "", func(tt *Tester) { tt.Key(Cmd, KeyA) }},
			{"placeholder", "", long, nil},
		} {
			img, _ := shot(c.value, c.placeholder, dir.v, c.act)
			if l, r := paddingInk(img, blank, f, x0, x1); l != 0 || r != 0 {
				t.Errorf("%s, %s: %d pixels painted in the left padding, %d in the right", dir.name, c.name, l, r)
			}
			if identicalImages(img, blank) {
				t.Errorf("%s, %s: no text shows", dir.name, c.name)
			}
		}
	}
}

// TestSearchFieldTextKeepsOffIcons checks that a search field's long text
// keeps off its magnifying glass and its clear button.
func TestSearchFieldTextKeepsOffIcons(t *testing.T) {
	shot := func(value string, key Key) (*image.RGBA, Rect) {
		var f *TextInputElement
		tt := NewTester(func() {
			Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
				f = SearchField(NewSignal(value))
				f.Label("field").Style(style.Width(120), style.CaretWidth(-1))
			})
		}, 200, 60)
		if err := tt.Focus("field"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, key)
		tt.Frame()
		return snapshot(tt.Image()), f.Bounds()
	}
	// A space shows the clear button, and no ink.
	blank, f := shot(" ", KeyEnd)
	for _, key := range []Key{KeyEnd, KeyHome} {
		img, _ := shot("a_long_file_name_that_scrolls.svg", key)
		if l, r := paddingInk(img, blank, f, int(f.X)+28, int(f.X+f.W)-26); l != 0 || r != 0 {
			t.Errorf("%v: %d pixels painted over the magnifying glass's side, %d over the clear button's", key, l, r)
		}
	}
}

// TestTextInputCaretUncut checks that the caret at the end of a long
// text shows as wide as in an empty field, at scales that round it past
// the content box.
func TestTextInputCaretUncut(t *testing.T) {
	red := style.RGB(255, 0, 0)
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, width := range []float32{120, 120.5, 121, 121.3} {
			wide := func(value string) int {
				tt := NewTester(func() {
					Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
						TextInput(NewSignal(value)).Label("field").Style(style.Width(width), style.CaretColor(red))
					})
				}, 200, 60)
				tt.SetScale(scale)
				if err := tt.Focus("field"); err != nil {
					t.Fatal(err)
				}
				tt.Key(0, KeyEnd)
				tt.Frame()
				img, n := tt.Image(), 0
				for x := range img.Rect.Dx() {
					for y := range img.Rect.Dy() {
						if c := img.RGBAAt(x, y); c.R == 255 && c.G == 0 && c.B == 0 {
							n++
							break
						}
					}
				}
				return n
			}
			if a, b := wide(""), wide("a_long_file_name_that_scrolls.svg"); a == 0 || a != b {
				t.Errorf("scale %v, width %v: the caret is %d pixels wide after a long text, %d in an empty field", scale, width, b, a)
			}
		}
	}
}
