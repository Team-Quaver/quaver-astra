package ui

import (
	"image/color"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// The rows in view keep their pixels while a row out of view grows, as the
// newest message of a chat does while its reader looks at older ones: the
// average height that stands in for the rows not measured yet changes, and
// where the view is in the content with it, but not where the rows are.
func TestListRowsStayStillWhileAnotherGrows(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		last := NewSignal[float32](40)
		var l *ListElement[int, int]
		tt := NewTester(func() {
			l = List(ints(60), self, func(i int, r ListRow) {
				height := func() float32 { return 33.3 }
				if i == 59 {
					height = last.Get
				}
				Box().Style(style.Width(150), style.Height(height), style.Background(style.RGB(uint8(40+i*3), 90, 200)))
			}).FollowEnd().Style(laFlat, style.Height(style.Fill)).RowStyle(laFlat)
		}, 200, 200)
		tt.SetScale(scale)
		tt.Frame()
		l.ScrollBy(-60.4) // the last row is just below the view, and still made
		tt.Frame()
		// A column of the rows' pixels, beside the scroll bar, which moves.
		pixels := func() (column []color.RGBA) {
			img := tt.Image()
			for y := range img.Rect.Dy() {
				column = append(column, img.RGBAAt(int(75*scale), y))
			}
			return column
		}
		want := pixels()
		if want[0].B != 200 {
			t.Fatalf("at scale %v no row shows: %v", scale, want[0])
		}
		for range 40 {
			last.Set(last.Peek() + 21.7)
			tt.Frame()
			if !slices.Equal(pixels(), want) {
				t.Errorf("at scale %v the rows in view moved as the last one grew to %v", scale, last.Peek())
				break
			}
		}
	}
}
