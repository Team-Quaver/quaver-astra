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
	inkStrokes = 3000
	for _, m := range []string{"type", "scroll", "drag", "anim", "heavy", "ink"} {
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
		case "ink":
			if inkState == nil || len(inkState.strokes) != 3000 {
				t.Fatalf("ink: expected 3000 seeded dry strokes, got %v", inkState)
			}
			tt.Frame()
			rebuilds := func() int {
				sum := 0
				for _, tile := range inkState.tiles {
					sum += tile.rebuilds
				}
				return sum
			}
			beforeRebuilds := rebuilds()
			beforeStats := tt.Stats()
			tt.Press(ui.Point{X: 40, Y: 40}, 0)
			tt.MoveTo(ui.Point{X: 100, Y: 55})
			tt.MoveTo(ui.Point{X: 160, Y: 70})
			tt.Frame()
			if made := tt.Stats().Made - beforeStats.Made; made != 0 {
				t.Errorf("ink: wet moves made %d nodes, want 0", made)
			}
			if got := rebuilds(); got != beforeRebuilds {
				t.Errorf("ink: wet moves rebuilt dry tiles: before=%d after=%d", beforeRebuilds, got)
			}
			tt.Release(ui.Point{X: 180, Y: 80})
			tt.Frame()
			if len(inkState.strokes) != 3001 {
				t.Errorf("ink: pen-up committed %d strokes, want 3001", len(inkState.strokes))
			}
			if len(inkState.wet.pts) != 0 {
				t.Errorf("ink: wet stroke not cleared on pen-up: %d pts", len(inkState.wet.pts))
			}
			if delta := rebuilds() - beforeRebuilds; delta != 1 {
				t.Errorf("ink: pen-up inside tile (0,0) rebuilt %d tiles, want 1", delta)
			}
			// Exercise strokes 2, 3, and 4 (highlighter wet-canvas path).
			for i := range 3 {
				beforeHL := rebuilds()
				beforeHLStats := tt.Stats()
				tt.Press(ui.Point{X: 40, Y: 60 + float32(i*10)}, 0)
				tt.MoveTo(ui.Point{X: 120, Y: 70 + float32(i*10)})
				tt.Frame()
				if made := tt.Stats().Made - beforeHLStats.Made; made != 0 {
					t.Errorf("ink: stroke %d wet move made %d nodes, want 0", i+2, made)
				}
				if got := rebuilds(); got != beforeHL {
					t.Errorf("ink: stroke %d wet move rebuilt dry tiles: before=%d after=%d", i+2, beforeHL, got)
				}
				tt.Release(ui.Point{X: 180, Y: 80 + float32(i*10)})
				tt.Frame()
			}
			if inkState.wetCanvas == nil || inkState.wetW != 800 || inkState.wetH != 600 {
				t.Errorf("ink: expected 800x600 highlighter wetCanvas, got canvas=%v size=%dx%d", inkState.wetCanvas != nil, inkState.wetW, inkState.wetH)
			}
			if len(inkState.strokes) != 3004 || !inkState.strokes[3003].highlighter {
				t.Errorf("ink: expected 4th stroke to be committed as highlighter, len=%d", len(inkState.strokes))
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
