package main

import (
	"strings"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// mode is what the window does, boxes how many boxes heavy draws, and
// offset where drag moved its box.
var (
	mode   string
	boxes  int
	offset = ui.NewSignal(ui.Point{})
)

var (
	fill    = style.Of(style.Width(style.Fill), style.Height(style.Fill))
	padded  = style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16))
	area    = style.Of(style.Grow(1), style.Height(0))
	row     = style.Of(style.Direction(style.Horizontal), style.Gap(8), style.Padding(4))
	grow    = style.Grow(1)
	muted   = style.TextColor(style.Palette.TextMuted)
	box     = style.Of(style.Position(style.Absolute), style.Width(80), style.Height(80), style.Background(style.Palette.Accent), style.Cursor(style.CursorGrab))
	heights = [3]style.Attr{style.Of(row, style.Height(28)), style.Of(row, style.Height(36)), style.Of(row, style.Height(44))}
)

// rows are the list's items, a million of them.
var rows = func() []int {
	r := make([]int, 1_000_000)
	for i := range r {
		r[i] = i
	}
	return r
}()

// onGlass puts the content on a pane of the system's glass (-glass),
// whose material leaves a hole in the frames where it shows.
var onGlass bool

func view() {
	if onGlass {
		ui.Column().Style(padded).Children(func() {
			ui.Column().Style(area, style.Radius(16)).Material(glass.Glass{Native: true}).Children(content)
		})
		return
	}
	content()
}

func content() {
	switch mode {
	case "type":
		text := ui.NewSignal(strings.Repeat("The quick brown fox jumps over the lazy dog. ", 40))
		ui.Column().Style(padded).Children(func() {
			ui.TextArea(text).Label("Text").Style(area).Focus()
		})
	case "scroll":
		ui.List(rows, func(i int) int { return i }, func(i int, _ ui.ListRow) {
			ui.Row().Style(heights[i%3]).Children(func() {
				ui.Textf("Row %d", i).Style(grow)
				ui.Text("detail").Style(muted)
			})
		}).Label("Rows").Style(grow)
	case "anim":
		ui.Box().Style(fill).Draw(func(p *ui.Painter, r ui.Rect) {
			// A box crossing the window every second, a frame each refresh.
			x := float32(p.Now().UnixNano()%1e9) / 1e9 * (r.W - 80)
			p.Fill(ui.Rect{X: r.X + x, Y: r.Y + 100, W: 80, H: 80}, p.Theme().Accent, 8)
			p.AnimationFrame()
		})
	case "heavy":
		ui.Box().Style(fill).Draw(func(p *ui.Painter, r ui.Rect) {
			// The same with large boxes casting wide shadows, which keep
			// the GPU busy several milliseconds a frame.
			t := float32(p.Now().UnixNano()%1e9) / 1e9
			for i := range boxes {
				x := float32(i%20)*36 + t*80
				y := float32(i/20)*50 + 20
				p.Shadow(ui.Rect{X: r.X + x, Y: r.Y + y, W: 160, H: 120}, 16, 0, 8, 48, 0, style.RGBA(0, 0, 0, 0.3))
				p.Fill(ui.Rect{X: r.X + x, Y: r.Y + y, W: 160, H: 120}, p.Theme().Accent, 16)
			}
			p.AnimationFrame()
		})
	case "ink":
		inkContent()
	case "drag":
		// The box follows the pointer that presses it by its pose, which
		// moves what it paints without laying anything out.
		var from, at ui.Point
		ui.Box().Style(fill).Children(func() {
			ui.Column().Style(fill).Children(func() {
				for i := range 30 {
					ui.Textf("Row %d of the content under the box", i)
				}
			})
			ui.Box().Label("Box").Style(style.Dynamic(func() style.Attr {
				o := offset.Get()
				return style.Of(box, style.Translate(o.X, o.Y))
			})).OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					from, at = ev.Window, offset.Peek()
				case ui.PointerMove:
					offset.Set(ui.Point{X: at.X + ev.Window.X - from.X, Y: at.Y + ev.Window.Y - from.Y})
				}
			})
		})
	}
}
