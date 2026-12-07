package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// A row wider than its room measures as arranging it lays it out: its
// children shrink to the room, and a text in it wraps at its narrower
// width, taller; so a list's row holding one is as high as what it
// shows.
func TestMeasureRowThatShrinks(t *testing.T) {
	long := strings.Repeat("word and more words ", 40)
	row := func() Element {
		return Row().Style(style.Direction(style.Horizontal), style.Gap(12)).Children(func() {
			Box().Style(style.Width(s(30)), style.Height(s(30)))
			Text(long).Style(style.FontSize(15), style.LineHeight(1.5), style.Grow(1))
		})
	}
	var plain, listed Element
	tt := NewTester(func() {
		Row().Style(style.Direction(style.Horizontal), style.Height(style.Fill)).Children(func() {
			Column().Style(style.Width(s(400))).Children(func() { plain = row() })
			List([]int{1}, func(i int) int { return i }, func(int, ListRow) { listed = row() }).Style(style.Width(s(400)))
		})
	}, 800, 600)
	tt.Frame()
	if w, h := plain.MeasureWithin(400, 1e9); w != 400 || h != plain.Bounds().H {
		t.Errorf("measured %v×%v, laid out %+v", w, h, plain.Bounds())
	}
	text, _ := tt.Find(long)
	b := listed.Bounds()
	if text.H <= 30 || text.Y+text.H > b.Y+b.H+0.5 || text.Y < b.Y-0.5 {
		t.Errorf("the list's row %+v, its text %+v", b, text)
	}
}

// An element with a widest measures what is inside it within that, as
// arranging it lays it out: a text in it wraps there.
func TestMeasureWithinMaxWidth(t *testing.T) {
	long := strings.Repeat("word and more words ", 20)
	var col, filled, text Element
	tt := NewTester(func() {
		col = Column().Style(style.MaxWidth(s(200))).Children(func() { Text(long) })
		filled = Column().Style(style.Width(style.Fill), style.MaxWidth(s(200))).Children(func() { Text(long) })
		text = Text(long).Style(style.MaxWidth(s(200)))
	}, 800, 900)
	tt.Frame()
	for _, el := range []Element{col, filled, text} {
		if _, h := el.MeasureWithin(800, 1e9); h != el.Bounds().H {
			t.Errorf("measured %v high, laid out %+v", h, el.Bounds())
		}
	}
}
