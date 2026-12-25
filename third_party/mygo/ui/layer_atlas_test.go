package ui

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A layer rendered in a frame whose glyphs filled the atlases renders
// again as the frame paints again after they made room: its glyphs moved
// or were left out of them.
func TestLayerAfterAtlasMadeRoom(t *testing.T) {
	for name, layer := range map[string]func(Element) Element{
		"cache": func(el Element) Element { return el.Cache() },
		"blur":  func(el Element) Element { return el.Blur(0.01) },
	} {
		t.Run(name, func(t *testing.T) {
			label := NewSignal("Hello 0")
			size := NewSignal(float32(40))
			tt := NewTester(func() {
				Column().Style(style.Background(gWhite)).Children(func() {
					layer(Box().Style(style.Width(s(200)), style.Height(s(50)), style.Background(gWhite)).Children(func() {
						Text(label.Get).Style(style.FontSize(20), style.TextColor(style.RGB(0, 0, 0)))
					}))
					// Other text, of new sizes each frame, which fills the
					// atlases.
					Box().Style(style.Width(s(200)), style.Height(s(150))).Draw(func(p *Painter, r Rect) {
						sz := size.Peek()
						for c := '!'; c <= '~'; c++ {
							p.Text(p.ShapeText(string(c), style.FontSize(sz), 0), r.X, r.Y, style.RGB(0, 0, 0))
						}
					})
				})
			}, 200, 200)
			gen := tt.e.text.MaskAtlas.Generation()
			i := 0
			for ; i < 40; i++ {
				label.Set(fmt.Sprintf("Hello %d", i+1))
				size.Set(size.Peek() + 37)
				tt.e.markAll(dirtyPaint)
				tt.Frame()
				if tt.e.text.MaskAtlas.Generation() != gen {
					break
				}
			}
			if tt.e.text.MaskAtlas.Generation() == gen {
				t.Skip("the atlases never made room")
			}
			got := bytes.Clone(tt.Image().Pix[:4*200*50])
			fresh := NewTester(func() {
				Column().Style(style.Background(gWhite)).Children(func() {
					layer(Box().Style(style.Width(s(200)), style.Height(s(50)), style.Background(gWhite)).Children(func() {
						Text(fmt.Sprintf("Hello %d", i+1)).Style(style.FontSize(20), style.TextColor(style.RGB(0, 0, 0)))
					}))
				})
			}, 200, 200)
			if !bytes.Equal(got, fresh.Image().Pix[:4*200*50]) {
				t.Errorf("the layer drawn as the atlases made room shows something else")
			}
		})
	}
}

// A layer drawn again later than the frame that painted it, as Metal draws
// one whose texture it freed while the window was idle, shows its own
// masks. Those a frame draws for the first time last for it alone
// (System.Mask), and the next frame's take their place.
func TestLayerDrawnLateKeepsMasks(t *testing.T) {
	arc := func(x1, y, cy float32) *Path {
		canvasArcs++ // a mask of its own, new to the atlas
		return new(Path).MoveTo(10, y).QuadTo(x1/2, cy, x1, y+float32(canvasArcs)/65536)
	}
	for name, layer := range map[string]func(Element) Element{
		"opacity": func(el Element) Element { return el.Style(style.Opacity(0.5)) },
		"cache":   func(el Element) Element { return el.Cache() },
		"blur":    func(el Element) Element { return el.Blur(0.01) },
		"flat":    func(el Element) Element { return el },
	} {
		t.Run(name, func(t *testing.T) {
			own, others := arc(90, 40, -20), []*Path{arc(150, 80, 190), arc(160, 180, 80)}
			draw := func(late bool) []byte {
				n := 0
				var other Element
				tt := NewTester(func() {
					Column().Style(style.Background(gWhite)).Children(func() {
						layer(Box().Style(style.Width(s(100)), style.Height(s(50)), style.Background(style.RGB(32, 64, 128)))).Children(func() {
							Box().Style(style.Width(s(100)), style.Height(s(50))).Draw(func(p *Painter, r Rect) {
								p.StrokePath(own, 6, style.RGB(255, 255, 255))
							})
						})
						other = Box().Style(style.Width(s(200)), style.Height(s(100))).Draw(func(p *Painter, r Rect) {
							for _, o := range others[:n] {
								p.StrokePath(o, 9, style.RGB(0, 0, 0))
							}
						})
					})
				}, 200, 200)
				defer tt.Close()
				if late {
					for i := range others {
						uses := tt.e.text.TransientUses()
						n = i + 1
						other.Repaint()
						tt.Frame()
						if tt.e.text.TransientUses() == uses {
							t.Fatal("no mask was drawn for its frame alone")
						}
					}
				}
				// The first to draw the layer.
				return bytes.Clone(tt.Image().Pix[:4*200*50])
			}
			if !bytes.Equal(draw(true), draw(false)) {
				t.Error("drawn some frames later, the layer shows something else")
			}
		})
	}
}

// The layer of a scroll view stretched past its edge keeps its masks as
// other layers do (TestLayerDrawnLateKeepsMasks).
func TestStretchLayerDrawnLateKeepsMasks(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	arc := func(x1, y, cy float32) *Path {
		canvasArcs++ // a mask of its own, new to the atlas
		return new(Path).MoveTo(10, y).QuadTo(x1/2, cy, x1, y+float32(canvasArcs)/65536)
	}
	own, others := arc(90, 60, 0), []*Path{arc(150, 180, 290), arc(160, 280, 180)}
	draw := func(late bool) []byte {
		shown, n := false, 0
		var sv, content, other Element
		tt := NewTester(func() {
			Column().Style(style.Background(gWhite)).Children(func() {
				sv = ScrollView().Style(style.Width(200), style.Height(150)).Children(func() {
					content = Box().Style(style.Width(s(200)), style.Height(s(600))).Draw(func(p *Painter, r Rect) {
						if shown {
							p.StrokePath(own, 6, style.RGB(0, 0, 0))
						}
					})
				})
				other = Box().Style(style.Width(s(200)), style.Height(s(150))).Draw(func(p *Painter, r Rect) {
					for _, o := range others[:n] {
						p.StrokePath(o, 9, style.RGB(0, 0, 0))
					}
				})
			})
		}, 200, 300)
		defer tt.Close()
		tt.FingerDown(Point{100, 40})
		tt.Advance(time.Millisecond)
		tt.FingerMove(Point{100, 50})
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{100, 130})
		tt.Frame()
		if o := tt.e.touch.(*fingers).overOf(sv.id); o == nil || o.layer == nil || !o.layer.drawn {
			t.Fatal("the scroll view is not stretched")
		}
		// New in the layer, while the finger rests.
		shown = true
		content.Repaint()
		tt.Frame()
		if late {
			for i := range others {
				uses := tt.e.text.TransientUses()
				n = i + 1
				other.Repaint()
				tt.Frame()
				if tt.e.text.TransientUses() == uses {
					t.Fatal("no mask was drawn for its frame alone")
				}
			}
		}
		// The first to draw the layer.
		return bytes.Clone(tt.Image().Pix[:4*200*150])
	}
	if !bytes.Equal(draw(true), draw(false)) {
		t.Error("drawn some frames later, the layer shows something else")
	}
}
