package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Each mode's window runs headlessly: what the measurements send it
// changes it, and the animations ask for frames.
func TestModes(t *testing.T) {
	boxes = 30
	for _, m := range []string{"type", "scroll", "drag", "anim", "heavy"} {
		mode = m
		tt := ui.NewTester(view, 800, 600)
		switch m {
		case "type":
			before := tt.Stats()
			tt.Type("x")
			if after := tt.Stats(); after.Made-before.Made != 0 || !tt.Focused("Text") {
				t.Errorf("type: a key made %d nodes, focused %v", after.Made-before.Made, tt.Focused("Text"))
			}
		case "scroll":
			tt.Scroll(ui.Point{X: 400, Y: 300}, 0, 400)
			if tt.HasText("Row 0") || !tt.HasText("Row 20") {
				t.Errorf("scroll: texts %q", tt.Texts()[:4])
			}
		case "drag":
			tt.Drag(ui.Point{X: 40, Y: 40}, ui.Point{X: 100, Y: 70})
			if o := offset.Peek(); o != (ui.Point{X: 60, Y: 30}) {
				t.Errorf("drag: the box moved by %v", o)
			}
		case "anim", "heavy":
			tt.Advance(16 * time.Millisecond)
			if !tt.FrameRequested() {
				t.Errorf("%s: no frame asked for", m)
			}
		}
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("%s: signals read once, outside any binding, at %v", m, u)
		}
	}
}
