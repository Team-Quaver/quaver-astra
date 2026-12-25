package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// glyphOpsInOrder reports the first glyph op of s whose glyphs are not
// its own: each takes the glyphs after the last one's, within s's.
func glyphOpsInOrder(s *scene.Scene) error {
	end := int32(0)
	for i, op := range s.Ops {
		if op.Kind != scene.OpGlyphs {
			continue
		}
		if op.Start < end || op.End < op.Start || op.End > int32(len(s.Glyphs)) {
			return fmt.Errorf("op %d paints glyphs [%d, %d) after %d, of %d", i, op.Start, op.End, end, len(s.Glyphs))
		}
		end = op.End
	}
	return nil
}

// A page that painted flat starts to slide away, its layer tried and let
// go of in the same frame for a hole in it: what is inside it paints
// anew, not the ranges it painted into the layer.
func TestRouterSlideLetsGoOfLayerItTried(t *testing.T) {
	r := NewRouter("/home")
	// The pages wait a while before they move: the first frames of the
	// slide show them where they were.
	r.Animation = &Animation{Duration: 200 * time.Millisecond, Ease: Linear, Delay: 100 * time.Millisecond}
	tt := NewTester(func() {
		Text("Title")
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/home"):
				Column().Style(style.Gap(8), style.Padding(12)).Children(func() {
					for i := range 6 {
						Box().Style(style.Width(300), style.Height(30), style.Background(style.RGB(240, 240, 245))).Children(func() {
							Text(fmt.Sprintf("Row %d", i))
						})
					}
					Box().Style(style.Width(100), style.Height(40)).Draw(func(p *Painter, box Rect) {
						p.s.Ops = append(p.s.Ops, scene.Op{Kind: scene.OpHole, Rect: p.snap(box)})
					})
				})
			case rt.Match("/home/detail"):
				Text("Detail")
			}
		})
		Text("Footer")
	}, 400, 600)
	defer tt.Close()
	tt.Frame()
	r.Push("/home/detail")
	for i := range 6 {
		tt.Advance(16 * time.Millisecond)
		if err := glyphOpsInOrder(tt.scene()); err != nil {
			t.Fatalf("frame %d of the slide: %v", i, err)
		}
	}
}
