//go:build darwin && !ios

package e2e

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestAccessHitTestScrolled asks AppKit, as assistive technology does
// (AXUIElementCopyElementAtPosition), for the element at the centre of a
// button above a list, or above a column that scrolls, once they have
// scrolled: the button, not the row scrolled up under their edge whose
// frame still covers it (#4362). Inside what shows of a row cut by the
// edge, it finds the row.
func TestAccessHitTestScrolled(t *testing.T) {
	for _, c := range []struct {
		name     string
		scroll   float32
		covering string // the row whose frame covers the button, scrolled
		shown    string // a row that shows, below the container's top
	}{
		{"List", 130, "Row 1", "Row 1"},
		{"Column", 130, "Row 1", "Row 1"},
		{"Column", 900, "Row 9", "Row 10"},
	} {
		t.Run(fmt.Sprintf("%s%.0f", c.name, c.scroll), func(t *testing.T) {
			var frames atomic.Int32
			var scroll func()
			view := func() {
				ui.Column().Style(style.Grow(1), style.MinHeight(0)).Draw(countFrames(&frames)).Children(func() {
					ui.Row().Style(style.Height(60), style.NoShrink(true), style.Padding(12)).Children(func() {
						ui.Button("Press me")
					})
					row := func(i int) {
						ui.Text(fmt.Sprintf("Row %d", i)).Style(style.Height(90), style.NoShrink(true))
					}
					if c.name == "List" {
						items := make([]int, 200)
						for i := range items {
							items[i] = i
						}
						l := ui.List(items, func(i int) int { return i }, func(i int, _ ui.ListRow) { row(i) }).Style(style.Grow(1), style.MinHeight(0))
						scroll = func() { l.ScrollBy(c.scroll) }
						return
					}
					col := ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Scroll)).Children(func() {
						for i := range 20 {
							row(i)
						}
					})
					scroll = func() { col.ScrollTo(0, c.scroll) }
				})
			}
			w := newWindow(t, mygo.WindowOptions{Title: "Hit test", Width: 480, Height: 480, Content: ui.View(view)})
			eventually(t, "a frame", func() bool { return frames.Load() > 0 })
			// find reads the element named name where assistive technology
			// reads it: a text's name is its value.
			find := func(name string) (n darwin.TestAccessNode, ok bool) {
				mygo.RunOnMain(func() {
					for _, node := range darwin.TestAccessibility(w.NativeHandle()) {
						if (node.Label == name || node.Value == name) && !ok {
							n, ok = node, true
						}
					}
				})
				return n, ok
			}
			eventually(t, "the button", func() bool { _, ok := find("Press me"); return ok })
			afterChange(t, "the scroll", &frames, scroll)
			// The frames are in points of the screen, from the bottom left:
			// a row's frame is all of its box.
			inside := func(f [4]float64, x, y float64) bool {
				return x >= f[0] && y >= f[1] && x < f[0]+f[2] && y < f[1]+f[3]
			}
			var button, covering, shown darwin.TestAccessNode
			var x, y float64
			eventually(t, c.covering+"'s frame scrolled over the button", func() bool {
				var ok [3]bool
				button, ok[0] = find("Press me")
				covering, ok[1] = find(c.covering)
				shown, ok[2] = find(c.shown)
				f := button.Frame
				x, y = f[0]+f[2]/2, f[1]+f[3]/2
				return ok[0] && ok[1] && ok[2] && inside(covering.Frame, x, y)
			})
			hit := func(x, y float64) (role, name string, ok bool) {
				mygo.RunOnMain(func() { role, name, ok = darwin.TestAccessibilityHitTest(w.NativeHandle(), x, y) })
				return role, name, ok
			}
			if role, name, ok := hit(x, y); !ok || role != "AXButton" || name != "Press me" {
				t.Errorf("at the button's centre (%v, %v): %s %q (found %v), want AXButton \"Press me\"", x, y, role, name, ok)
			}
			// 10 points above the bottom of the row, which shows.
			f := shown.Frame
			if role, name, ok := hit(f[0]+f[2]/2, f[1]+10); !ok || role != "AXStaticText" || name != c.shown {
				t.Errorf("inside what shows of %s: %s %q (found %v)", c.shown, role, name, ok)
			}
		})
	}
}
