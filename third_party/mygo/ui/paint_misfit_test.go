package ui

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// TestPaintMisfitPaintsWhole: a scene painted from the last one whose
// glyph ops point past its glyphs, as a node copied with a glyph range
// that no longer holds all its ops' glyphs makes, is painted again whole,
// so the renderers never read past the scene's lists.
func TestPaintMisfitPaintsWhole(t *testing.T) {
	dark := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(80), style.Height(20), style.Background(func() style.Color {
				if dark.Get() {
					return style.Hex("#000000")
				}
				return style.Hex("#ffffff")
			}))
			Text("The last text paints the last glyphs")
		})
	}, 400, 200)
	tt.Frame()
	if bad := sceneMisfit(tt.scene()); bad != "" {
		t.Fatalf("the first scene does not fit: %s", bad)
	}
	// The text's range of glyphs, short of its last glyph, as a range
	// gone stale would be.
	var text *node
	for i := range tt.e.nodes {
		if n := &tt.e.nodes[i]; n.kind == kindText && n.painted && n.glN > 1 {
			text = n
		}
	}
	if text == nil {
		t.Fatal("no text painted with glyphs")
	}
	text.glN--
	// The box changes: the next scene is painted from the last one, the
	// text copied from it.
	dark.Set(true)
	tt.Frame()
	s := tt.scene()
	if bad := sceneMisfit(s); bad != "" {
		t.Fatalf("the scene painted from the last one does not fit: %s", bad)
	}
	if s.KeptFrom != 0 {
		t.Errorf("the scene was kept from the last one (%d), not painted whole", s.KeptFrom)
	}
}

// TestPaintClipInsetEmptyDoesNotCopyStale: an element clipped to nothing on
// one frame does not let its children copy stale ranges from prev when the
// clip opens again (they were not painted into prev).
func TestPaintClipInsetEmptyDoesNotCopyStale(t *testing.T) {
	clipped := NewSignal(false)
	showLong := NewSignal(true)
	view := func() {
		Column().Children(func() {
			Box().Style(
				style.Width(100), style.Height(60),
				style.Background(style.Hex("#eeeeee")),
				style.ClipInset(func() style.Inset {
					if clipped.Get() {
						return style.Inset{Top: 50, Bottom: 50, Percent: true}
					}
					return style.Inset{}
				}),
			).Children(func() {
				Text("a")
				Text("b")
				Text("c")
			})
			Box().Style(style.Width(10), style.Height(10), style.Background(style.Hex("#cccccc")))
			Text(func() string {
				if showLong.Get() {
					return "a much longer sibling text after the clipped box that has many glyphs"
				}
				return "x"
			})
		})
	}
	tt := NewTester(view, 400, 200)
	tt.Frame()
	if bad := sceneMisfit(tt.scene()); bad != "" {
		t.Fatalf("frame 1 misfit: %s", bad)
	}

	clipped.Set(true)
	tt.Frame()
	if bad := sceneMisfit(tt.scene()); bad != "" {
		t.Fatalf("frame 2 misfit: %s", bad)
	}

	clipped.Set(false)
	showLong.Set(false)
	tt.Frame()
	s := tt.scene()
	if bad := sceneMisfit(s); bad != "" {
		t.Fatalf("frame 3 misfit: %s", bad)
	}
	if s.KeptFrom == 0 {
		t.Errorf("frame 3 fell back to full paint instead of fixing stale child reuse")
	}

	fresh := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(100), style.Height(60), style.Background(style.Hex("#eeeeee"))).Children(func() {
				Text("a")
				Text("b")
				Text("c")
			})
			Box().Style(style.Width(10), style.Height(10), style.Background(style.Hex("#cccccc")))
			Text("x")
		})
	}, 400, 200)
	fresh.Frame()
	if !bytes.Equal(tt.Image().Pix, fresh.Image().Pix) {
		t.Errorf("frame 3 pixels differ from fresh render")
	}
}

// TestPaintSlideLayerBlockerDoesNotCopyStale: a slide layer that paints its
// children into the layer's scene and then falls back to painting flat because
// of a layer blocker (backdrop effect / web view) forgets the layer-scene
// ranges before painting flat in the same frame.
func TestPaintSlideLayerBlockerDoesNotCopyStale(t *testing.T) {
	var pageBox Element
	backdropFx := &scene.Effect{Backdrop: true}
	changed := NewSignal(false)
	showLong := NewSignal(true)
	tt := NewTester(func() {
		Column().Children(func() {
			pageBox = Column().Style(style.Width(200), style.Height(100), style.Background(style.Hex("#ffffff"))).Children(func() {
				Box().Style(style.Width(40), style.Height(20), style.Background(func() style.Color {
					if changed.Get() {
						return style.Hex("#ff0000")
					}
					return style.Transparent
				})).Draw(func(p *Painter, r Rect) {
					p.ShaderEffect(backdropFx, r, 0, ShaderInput{})
				})
				Text("short")
			})
			Text(func() string {
				if showLong.Get() {
					return "a much longer sibling text after the page with way more glyphs"
				}
				return "x"
			})
		})
	}, 400, 200)
	tt.Frame()
	if bad := sceneMisfit(tt.scene()); bad != "" {
		t.Fatalf("frame 1 misfit: %s", bad)
	}

	changed.Set(true)
	showLong.Set(false)
	tt.e.setSlideLayer(pageBox.id, true, false)
	tt.Frame()
	s := tt.scene()
	if bad := sceneMisfit(s); bad != "" {
		t.Fatalf("frame 2 misfit: %s", bad)
	}
	if s.KeptFrom == 0 {
		t.Errorf("frame 2 fell back to full paint instead of forgetting layer ranges")
	}
}

// TestPaintBlurMovingToZeroDoesNotCopyStale: an element with s.Blur whose
// transition tracks are moving paints its children anew when blur drops to 0.
func TestPaintBlurMovingToZeroDoesNotCopyStale(t *testing.T) {
	blur := NewSignal[float32](4)
	colorToggle := NewSignal(false)
	showLong := NewSignal(true)
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(
				style.Dynamic(func() style.Attr {
					c := style.Hex("#eeeeee")
					if colorToggle.Get() {
						c = style.Hex("#cccccc")
					}
					return style.Of(style.Background(c), style.Blur(blur.Get()))
				}),
				Animate(&Transition{
					Colors:    true,
					Animation: Animation{Duration: 200 * time.Millisecond},
				}),
			).Children(func() {
				Text("first")
				Text("second")
			})
			Box().Style(style.Width(10), style.Height(10), style.Background(style.Hex("#aaaaaa")))
			Text(func() string {
				if showLong.Get() {
					return "a much longer sibling text after the blurred box with way more glyphs"
				}
				return "x"
			})
		})
	}, 400, 200)
	tt.Frame()
	colorToggle.Set(true)
	tt.Advance(50 * time.Millisecond)

	blur.Set(0)
	showLong.Set(false)
	tt.Frame()
	s := tt.scene()
	if bad := sceneMisfit(s); bad != "" {
		t.Fatalf("unblur frame misfit: %s", bad)
	}
	if s.KeptFrom == 0 {
		t.Errorf("unblur frame fell back to full paint instead of repainting children")
	}
	tt.Advance(200 * time.Millisecond)
	if bad := sceneMisfit(tt.scene()); bad != "" {
		t.Fatalf("settled frame misfit: %s", bad)
	}
}

// TestPaintGroupTakeBackUnkeeps: checkGroup promoting a flat faded group with
// reused children to a layer removes the taken-back Kept runs and does not
// mark children as painted into the main scene.
func TestPaintGroupTakeBackUnkeeps(t *testing.T) {
	overlap := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(200), style.Height(100), style.Opacity(0.5)).Children(func() {
				Text("kept child")
				Box().Style(style.Dynamic(func() style.Attr {
					if overlap.Get() {
						return style.Of(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(80), style.Height(40), style.Background(style.Hex("#ff0000")))
					}
					return style.Of(style.Width(80), style.Height(40), style.Background(style.Hex("#00ff00")))
				}))
			})
		})
	}, 300, 200)
	tt.Frame()
	overlap.Set(true)
	tt.Frame()
	s := tt.scene()
	if bad := sceneMisfit(s); bad != "" {
		t.Fatalf("promoted group misfit: %s", bad)
	}
	for _, r := range s.Kept {
		if int(r.At+r.N) > len(s.Ops) {
			t.Fatalf("stale Kept run %+v past ops len %d", r, len(s.Ops))
		}
	}
}
