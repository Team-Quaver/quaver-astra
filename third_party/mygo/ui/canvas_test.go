package ui

import (
	"bytes"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
)

// A canvas of 8×4 pixels, drawn once, shows scaled up 4 times, pixelated:
// red and blue halves, each pixel a block of 4×4; frames after keep what
// it holds without drawing it anew.
func TestCanvas(t *testing.T) {
	cv := NewCanvas(8, 4)
	cv.Bitmap().Pixelated()
	draws := 0
	tt := NewTester(func() {
		Box().Style(style.Width(s(32)), style.Height(s(16))).Draw(func(p *Painter, r Rect) {
			if draws == 0 {
				draws++
				cv.Draw(p, func(cp *Painter) {
					cp.Fill(Rect{W: 4, H: 4}, style.RGB(255, 0, 0), 0)
					cp.Fill(Rect{X: 4, W: 4, H: 4}, style.RGB(0, 0, 255), 0)
					// A pixel of green, which pixelated scaling keeps whole.
					cp.Fill(Rect{X: 1, Y: 1, W: 1, H: 1}, style.RGB(0, 255, 0), 0)
				})
			}
			p.Image(cv.Bitmap(), r, FillBox)
		})
	}, 32, 16)
	img := tt.Image()
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{
		{2, 2, color.RGBA{255, 0, 0, 255}},
		{6, 6, color.RGBA{0, 255, 0, 255}},
		{9, 9, color.RGBA{255, 0, 0, 255}},
		{20, 8, color.RGBA{0, 0, 255, 255}},
		{31, 15, color.RGBA{0, 0, 255, 255}},
	} {
		if got := img.RGBAAt(c.x, c.y); got != c.want {
			t.Errorf("pixel %d,%d = %v, want %v", c.x, c.y, got, c.want)
		}
	}
	tt.Frame()
	if draws != 1 || tt.Image().RGBAAt(20, 8) != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("after another frame: %d draws", draws)
	}
}

// A canvas shows another, drawn in the same frame, and text; an Image
// element shows a canvas, and a canvas drawn anew shows anew there with
// nothing laid out or painted but the drawing that drew it.
func TestNestedCanvasAndImage(t *testing.T) {
	inner, outer, text := NewCanvas(4, 4), NewCanvas(8, 8), NewCanvas(60, 20)
	shade := uint8(200)
	var drawer Element
	tt := NewTester(func() {
		Row().Children(func() {
			drawer = Box().Style(style.Width(s(80)), style.Height(s(40))).Draw(func(p *Painter, r Rect) {
				outer.Draw(p, func(op *Painter) {
					inner.Draw(p, func(ip *Painter) { ip.Fill(Rect{W: 4, H: 4}, style.RGB(0, shade, 0), 0) })
					op.Image(inner.Bitmap(), Rect{X: 2, Y: 2, W: 4, H: 4}, FillBox)
				})
				p.Image(outer.Bitmap(), Rect{X: r.X, Y: r.Y, W: 8, H: 8}, FillBox)
				text.Draw(p, func(tp *Painter) {
					tp.Text(tp.ShapeText("Hi", style.FontSize(14), 0), 2, 2, style.RGB(0, 0, 0))
				})
				p.Image(text.Bitmap(), Rect{X: r.X + 10, Y: r.Y, W: 60, H: 20}, FillBox)
			})
			Image(outer.Bitmap()).Style(style.Width(s(8)), style.Height(s(8)))
		})
	}, 100, 40)
	img := tt.Image()
	if got := img.RGBAAt(4, 4); got != (color.RGBA{0, 200, 0, 255}) {
		t.Errorf("inner canvas in outer: %v", got)
	}
	if got := img.RGBAAt(84, 20); got != (color.RGBA{0, 200, 0, 255}) {
		t.Errorf("the Image of the outer canvas: %v", got)
	}
	dark := 0
	for y := range 20 {
		for x := 10; x < 70; x++ {
			if c := img.RGBAAt(x, y); c.R < 100 && c.G < 100 && c.B < 100 {
				dark++
			}
		}
	}
	if dark < 10 {
		t.Errorf("the canvas of text shows %d dark pixels", dark)
	}
	shade = 100
	before := tt.Stats()
	drawer.Repaint()
	tt.Frame()
	d := diff(tt.Stats(), before)
	if d.Measured != 0 || d.Arranged != 0 || d.Painted > 3 || d.Bindings != 0 {
		t.Errorf("drawing the canvases anew measured %d, arranged %d and painted %d nodes", d.Measured, d.Arranged, d.Painted)
	}
	img = tt.Image()
	if got := img.RGBAAt(84, 20); got != (color.RGBA{0, 100, 0, 255}) {
		t.Errorf("drawn anew, the Image of the outer canvas shows %v", got)
	}
}

// TestCanvasKeepsGlyphs checks that a canvas drawn once shows its text and
// its shapes when a renderer first draws it after the glyph atlases every
// window shares made room (System.MakeRoom), which moves or forgets what
// the frames after do not draw: without atlases of its own, the canvas's
// scene would draw what took their places.
func TestCanvasKeepsGlyphs(t *testing.T) {
	for name, draw := range map[string]func(cp *Painter){
		"text": func(cp *Painter) {
			cp.Text(cp.ShapeText("Hello, world", style.FontSize(20), 0), 4, 30, style.RGB(0, 0, 0))
		},
		"shape": func(cp *Painter) {
			var path Path
			path.MoveTo(10, 10).CubeTo(60, 90, 120, -20, 190, 80).LineTo(10, 80).Close()
			cp.FillPath(&path, style.RGB(200, 0, 0))
		},
	} {
		t.Run(name, func(t *testing.T) {
			cv := NewCanvas(200, 100)
			drawn := false
			size := NewSignal(float32(40))
			tt := NewTester(func() {
				Box().Style(style.Width(s(200)), style.Height(s(100)), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
					if !drawn {
						drawn = true
						cv.Draw(p, draw)
					}
					p.Image(cv.Bitmap(), r, FillBox)
				})
				// Other text, of new sizes each frame, which fills the
				// atlases.
				Box().Style(style.Width(s(200)), style.Height(s(100))).Draw(func(p *Painter, r Rect) {
					sz := size.Peek()
					for c := '!'; c <= '~'; c++ {
						p.Text(p.ShapeText(string(c), style.FontSize(sz), 0), r.X, r.Y, style.RGB(0, 0, 0))
					}
				})
			}, 200, 200)
			want := tt.Image().Pix[:4*200*100]
			want = bytes.Clone(want)
			gen := tt.e.text.MaskAtlas.Generation()
			for range 40 {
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
			// The renderer has not the canvas's pixels: it draws it from its
			// scene.
			cv.img.Pix, cv.img.PixVersion = nil, 0
			if got := tt.Image().Pix[:4*200*100]; !bytes.Equal(got, want) {
				t.Error("drawn after the atlases moved, the canvas shows something else")
			}
		})
	}
}

// canvasArcs makes each arc canvasArc strokes a little wider than the one
// before, so that no two share a mask.
var canvasArcs int

// canvasArc strokes an arc from (x0, y) to (x1, y) through (cx, cy).
func canvasArc(p *Painter, x0, x1, y, cx, cy, width float32, c style.Color) {
	canvasArcs++
	var path Path
	p.StrokePath(path.MoveTo(x0, y).QuadTo(cx, 2*cy-y, x1, y), width+float32(canvasArcs)/65536, c)
}

// TestCanvasKeepsMasks checks that a canvas drawn once shows its shapes
// when a renderer first draws it some frames later. A mask drawn for the
// first time lasts for its frame alone (System.Mask), and the masks of the
// frames since took its place: the canvas's scene would draw those.
func TestCanvasKeepsMasks(t *testing.T) {
	cv := NewCanvas(200, 100)
	drawn, n := false, 0
	var drawer Element
	tt := NewTester(func() {
		drawer = Box().Style(style.Width(s(200)), style.Height(s(100)), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			if !drawn {
				drawn = true
				cv.Draw(p, func(cp *Painter) { canvasArc(cp, 30, 90, 50, 60, 35, 20, style.RGB(200, 0, 0)) })
			}
			p.Image(cv.Bitmap(), r, FillBox)
			if n > 0 {
				// A larger arc, another each frame, beside the canvas's.
				canvasArc(p, 110, 190, 80, 150, 30, 30, style.RGB(0, 0, 200))
			}
		})
	}, 200, 100)
	for n = 1; n < 4; n++ {
		uses := tt.e.text.TransientUses()
		drawer.Repaint()
		tt.Frame()
		if tt.e.text.TransientUses() == uses {
			t.Fatalf("frame %d: its arc was not drawn as a mask of its frame alone", n)
		}
	}
	// The renderer has not the canvas's pixels: it draws it from its
	// scene.
	cv.img.Pix, cv.img.PixVersion = nil, 0
	img := tt.Image()
	white := color.RGBA{255, 255, 255, 255}
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{
		{60, 35, color.RGBA{200, 0, 0, 255}}, // the middle of the canvas's arc
		{34, 46, color.RGBA{200, 0, 0, 255}}, // near its end
		{60, 54, white},                      // under it, within its mask
		{24, 30, white},
	} {
		if got := img.RGBAAt(c.x, c.y); got != c.want {
			t.Errorf("drawn some frames later, pixel %d,%d = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

// TestCanvasDrawnOnceAsAtlasesMakeRoom checks that a canvas drawn once
// shows its shapes and text when the frame that draws it fills the glyph
// atlases every window shares: the engine makes room and paints the frame
// again (engine.paint), which draws the canvas again though its Draw
// function draws it only the first time. Its arc and text are new to the
// atlases, which the first try has no room for.
func TestCanvasDrawnOnceAsAtlasesMakeRoom(t *testing.T) {
	canvasArcs++
	width, size := 12+float32(canvasArcs)/65536, 24+float32(canvasArcs)/64
	draw := func(cp *Painter) {
		var path Path
		cp.StrokePath(path.MoveTo(20, 70).QuadTo(100, -30, 180, 70), width, style.RGB(200, 0, 0))
		cp.Text(cp.ShapeText("Hello", style.FontSize(size), 0), 10, 90, style.RGB(0, 0, 0))
	}
	white := style.Background(style.RGB(255, 255, 255))

	cv := NewCanvas(200, 100)
	drawn, fill := false, false
	fillSize := float32(40)
	var drawer, filler Element
	tt := NewTester(func() {
		// Text of new sizes, which fills the atlases in the frame that
		// draws the canvas, before the canvas draws.
		filler = Box().Style(style.Width(s(200)), style.Height(s(100))).Draw(func(p *Painter, r Rect) {
			if !fill {
				return
			}
			for range 3 {
				fillSize += 23
				for c := '!'; c <= '~'; c++ {
					p.Text(p.ShapeText(string(c), style.FontSize(fillSize), 0), r.X, r.Y, style.RGB(0, 0, 0))
				}
			}
		})
		drawer = Box().Style(style.Width(s(200)), style.Height(s(100)), white).Draw(func(p *Painter, r Rect) {
			if fill && !drawn {
				drawn = true
				cv.Draw(p, draw)
			}
			p.Image(cv.Bitmap(), r, FillBox)
		})
	}, 200, 200)
	gen := tt.e.text.MaskAtlas.Generation()
	fill = true
	drawer.Repaint()
	filler.Repaint()
	tt.Frame()
	if tt.e.text.MaskAtlas.Generation() == gen {
		t.Skip("the atlases never made room")
	}
	got := bytes.Clone(tt.Image().Pix[4*200*100:])

	// The canvas as it shows when drawn whenever its frame paints.
	refCanvas := NewCanvas(200, 100)
	ref := NewTester(func() {
		Box().Style(style.Width(s(200)), style.Height(s(100)), white).Draw(func(p *Painter, r Rect) {
			refCanvas.Draw(p, draw)
			p.Image(refCanvas.Bitmap(), r, FillBox)
		})
	}, 200, 100)
	if !bytes.Equal(got, ref.Image().Pix) {
		t.Error("drawn as the atlases made room, the canvas shows something else")
	}
}
