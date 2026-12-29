package mobile

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// mouse drags with the primary button from one point to another in steps,
// a frame each, and lets go after it rested.
func mouse(tt *ui.Tester, from, to ui.Point) {
	tt.MoveTo(from)
	tt.PressButton(from, 0, 1)
	const n = 8
	for i := 1; i <= n; i++ {
		f := float32(i) / n
		tt.MoveTo(ui.Point{X: from.X + (to.X-from.X)*f, Y: from.Y + (to.Y-from.Y)*f})
		tt.Advance(16 * time.Millisecond)
	}
	advance(tt, 200*time.Millisecond) // at rest: no throw
	tt.ReleaseButton(to, 0)
	advance(tt, 2*time.Second)
}

// A mouse swipes a row by what it holds that takes clicks, which hears
// none; a click with a shaky hand still clicks it, and a drag across the
// row's way neither swipes it nor stops the click.
func TestMouseSwipesRow(t *testing.T) {
	for _, look := range []Look{Cupertino, Material} {
		prev := Current()
		SetLook(look)
		var s SwipeState
		taps := 0
		tt := ui.NewTester(func() {
			SwipeRow(&s, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete", Destructive: true}}}, func() {
				ListRow(RowOptions{Title: "Item"}).OnClick(func() { taps++ })
			})
		}, 300, 200)
		mouse(tt, ui.Point{X: 280, Y: 25}, ui.Point{X: 285, Y: 27})
		if taps != 1 || ui.Untrack(s.Open) {
			t.Errorf("look %v, a click: %d taps, open %v", look, taps, ui.Untrack(s.Open))
		}
		mouse(tt, ui.Point{X: 280, Y: 5}, ui.Point{X: 278, Y: 38})
		if taps != 2 || ui.Untrack(s.Open) {
			t.Errorf("look %v, dragged down: %d taps, open %v", look, taps, ui.Untrack(s.Open))
		}
		mouse(tt, ui.Point{X: 280, Y: 25}, ui.Point{X: 170, Y: 25})
		if taps != 2 || !ui.Untrack(s.Open) {
			t.Errorf("look %v, swiped: %d taps, open %v", look, taps, ui.Untrack(s.Open))
		}
		// Nor does the row need to hear clicks.
		s = SwipeState{}
		tt = ui.NewTester(func() {
			SwipeRow(&s, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete", Destructive: true}}}, func() {
				ListRow(RowOptions{Title: "Item"})
			})
		}, 300, 200)
		mouse(tt, ui.Point{X: 280, Y: 25}, ui.Point{X: 170, Y: 25})
		if !ui.Untrack(s.Open) {
			t.Errorf("look %v, a row without OnClick stayed closed", look)
		}
		SetLook(prev)
	}
}

// Text to select, a text input and what draws under the pointer keep the
// mouse in a row.
func TestMouseKeepsTextAndCanvasInRow(t *testing.T) {
	moves := 0
	text := ui.NewSignal("some words to select with the mouse")
	size := style.Of(style.Width(style.Fill), style.Height(50))
	for name, content := range map[string]func(){
		"selectable": func() { ui.Text(text.Peek()).Selectable().Style(size) },
		"input":      func() { ui.TextInput(text).Style(size) },
		"canvas": func() {
			ui.Box().Style(size).OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerMove {
					moves++
				}
			})
		},
	} {
		var s SwipeState
		tt := ui.NewTester(func() {
			SwipeRow(&s, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete", Destructive: true}}}, content)
		}, 300, 100)
		mouse(tt, ui.Point{X: 200, Y: 25}, ui.Point{X: 80, Y: 25})
		if ui.Untrack(s.Open) {
			t.Errorf("%s: the row took the mouse", name)
		}
	}
	if moves < 8 {
		t.Errorf("the canvas heard %d moves", moves)
	}
}

// What follows the pointer itself in a row keeps the mouse.
func TestMouseKeepsSliderInRow(t *testing.T) {
	var s SwipeState
	val := ui.NewSignal(0.0)
	tt := ui.NewTester(func() {
		SwipeRow(&s, SwipeOptions{Trailing: []SwipeAction{{Label: "Delete", Destructive: true}}}, func() {
			ui.Box().Style(style.Padding(10)).Children(func() {
				ui.Slider(val, 0, 100).Style(style.Width(260))
			})
		})
	}, 300, 100)
	mouse(tt, ui.Point{X: 200, Y: 20}, ui.Point{X: 80, Y: 20})
	if ui.Untrack(s.Open) || val.Peek() <= 0 || val.Peek() >= 40 {
		t.Errorf("open %v, slider at %v", ui.Untrack(s.Open), val.Peek())
	}
}

// A mouse turns pages and drags a sheet away by rows that take clicks.
func TestMouseDragsPagesAndSheets(t *testing.T) {
	taps := 0
	row := func() { ListRow(RowOptions{Title: "Item"}).OnClick(func() { taps++ }) }

	page := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		PageView(page, 3, func(int) { row() }).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 300, 200)
	mouse(tt, ui.Point{X: 280, Y: 20}, ui.Point{X: 40, Y: 20})
	if page.Peek() != 1 || taps != 0 {
		t.Errorf("pages: at %d, %d taps", page.Peek(), taps)
	}

	open := ui.NewSignal(true)
	tt = ui.NewTester(func() {
		Sheet(open, SheetOptions{Detents: []float32{0.5}}, row)
	}, 400, 800)
	advance(tt, 2*time.Second)
	mouse(tt, ui.Point{X: 200, Y: 440}, ui.Point{X: 200, Y: 790})
	if open.Peek() || taps != 0 {
		t.Errorf("sheet: open %v, %d taps", open.Peek(), taps)
	}
}
