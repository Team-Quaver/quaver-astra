package ui

import (
	"bytes"
	"image"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// spillWires returns the i-th of the wires TestEveryPathDrawsWhenTheAtlasIsFull
// strokes in frame, a cubic curve 2300 pixels wide and 320 tall whose
// shape changes every frame, as a link of a node editor under a zoom
// that changes, and a function returning its point t of the way along.
func spillWires(i, frame int) (p Path, at func(t float32) (float32, float32)) {
	x0, y0 := 10+float32(frame)*0.37, float32(10+i*4)
	x1, y1 := float32(2310)-float32(frame)*0.21, y0+320
	// Each wire's own shape, whose mask no other shares.
	k := float32(i) * 0.37
	pts := [4][2]float32{{x0, y0}, {1160 - k, y0}, {1160 + k, y1}, {x1, y1}}
	p.MoveTo(pts[0][0], pts[0][1]).CubeTo(pts[1][0], pts[1][1], pts[2][0], pts[2][1], pts[3][0], pts[3][1])
	return p, func(t float32) (float32, float32) {
		u := 1 - t
		w := [4]float32{u * u * u, 3 * u * u * t, 3 * u * t * t, t * t * t}
		var x, y float32
		for j, pt := range pts {
			x, y = x+w[j]*pt[0], y+w[j]*pt[1]
		}
		return x, y
	}
}

// TestEveryPathDrawsWhenTheAtlasIsFull strokes 160 translucent wires that
// change shape every frame, 4 pixels apart, each mask 2300×320 pixels:
// together 118 million pixels of masks, and tiles of them, against the
// 16.8 million of the largest atlas, as in #1841 (2000 links of a node
// editor under a changing zoom). Paths that find no room in the atlas,
// even after the engine made room and painted the frame again, draw on
// the CPU into a layer of the frame (pathSpill): in every frame, every
// wire shows all along.
func TestEveryPathDrawsWhenTheAtlasIsFull(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	const n = 160
	frame := 0
	tt, el := drawing(2320, 980, func(p *Painter, r Rect) {
		for i := range n {
			path, _ := spillWires(i, frame)
			p.StrokePath(&path, 1.5, style.RGBA(20, 60, 230, 0.8))
		}
		// Drawn after the wires, over them: what a layer of them
		// draws stays under it.
		p.Fill(Rect{X: 1150, Y: 0, W: 20, H: 1000}, style.RGB(230, 40, 20), 0)
	})
	missing := func(frame int) int {
		img := tt.Image()
		lost := 0
		for i := range n {
			_, at := spillWires(i, frame)
			for _, along := range []float32{0.05, 0.25, 0.4, 0.6, 0.75, 0.95} {
				x, y := at(along)
				found := false
				for dy := -1; dy <= 1 && !found; dy++ {
					for dx := -1; dx <= 1 && !found; dx++ {
						c := img.RGBAAt(int(x)+dx, int(y)+dy)
						found = c.B > 150 && c.R < 150
					}
				}
				if !found {
					if lost < 5 {
						t.Errorf("frame %d: wire %d is missing %v of the way along, at (%.0f, %.0f)", frame, i, along, x, y)
					}
					lost++
				}
			}
			// The fill drawn after the wires covers them.
			if x, y := at(0.5); x > 1151 && x < 1169 {
				if c := img.RGBAAt(int(x), int(y)); c.R < 200 || c.B > 80 {
					t.Errorf("frame %d: wire %d shows %v over the fill drawn after it", frame, i, c)
				}
			}
		}
		return lost
	}
	for frame = 1; frame <= 4; frame++ {
		el.Repaint()
		tt.Frame()
		if lost := missing(frame); lost > 0 {
			t.Errorf("frame %d: %d of %d points along the wires are missing", frame, lost, 6*n)
		}
		// The wires lie apart: none shows darker than one coat of its
		// color, which a wire drawn twice would.
		img := tt.Image()
		for y := 0; y < img.Rect.Dy(); y++ {
			for x := 0; x < img.Rect.Dx(); x++ {
				if c := img.RGBAAt(x, y); c.R < 60 {
					t.Fatalf("frame %d: (%d, %d) is %v, darker than one coat of the wires' blue", frame, x, y, c)
				}
			}
		}
	}
	// It is not one frame painted again for room (System.MakeRoom) but
	// one paint, which draws the masks it has no room for on the CPU.
	paints := tt.e.paints
	el.Repaint()
	tt.Frame()
	if n := tt.e.paints - paints; n != 1 {
		t.Errorf("a frame took %d paints", n)
	}
	// Logged once.
	if n := strings.Count(out.String(), "drawing paths on the CPU"); n != 1 {
		t.Errorf("drawing paths on the CPU was told %d times: %q", n, out.String())
	}
}

// TestSpilledPathsMatchTheAtlas draws paths on the CPU, into layers of the
// frame (spillEveryPath), and again from the atlas: fills by both rules,
// strokes with caps, joins and dashes, translucent ones over others, in
// linear and conic gradients, turned by a transform and cut by a rounded
// clip, with a fill drawn between them. The pixels are the same, within
// two levels of 255 where a layer rounds what it holds to 8 bits.
func TestSpilledPathsMatchTheAtlas(t *testing.T) {
	blue, red := style.RGB(20, 60, 230), style.RGB(230, 40, 20)
	draw := func(p *Painter, r Rect) {
		var star, ring, wave, spike, disc Path
		star.MoveTo(60, 8).LineTo(92, 110).LineTo(8, 46).LineTo(112, 46).LineTo(28, 110).Close()
		p.FillPath(&star, blue)
		ring.Circle(180, 60, 50).Circle(180, 60, 25).FillRule(EvenOdd)
		p.FillPath(&ring, style.RGBA(230, 40, 20, 0.6))
		wave.MoveTo(140, 100).CubeTo(270, -40, 300, 200, 330, 20).QuadTo(380, 140, 250, 30)
		p.StrokePath(&wave, 7.5, style.RGBA(20, 60, 230, 0.5))
		p.StrokePathGradient(&wave, 2, LinearGradient{Angle: 90, From: blue, To: red})
		// A fill between paths: those after it draw over it.
		p.Fill(Rect{X: 200, Y: 120, W: 60, H: 60}, style.RGBA(40, 200, 60, 0.7), 6)
		disc.Circle(240, 170, 35)
		p.FillPathConicGradient(&disc, ConicGradient{Stops: []GradientStop{{red, 0}, {blue, 0.5}, {red, 1}}})
		spike.MoveTo(140, 200).LineTo(170, 150).LineTo(176, 210).LineTo(200, 160)
		p.StrokePath(spike.Cap(SquareCap).Join(MiterJoin).MiterLimit(8).Dash(2, 40, 6), 5, blue)
		p.Transform(Rotation(17).Around(60, 170), func() {
			var box Path
			box.MoveTo(20, 140).LineTo(100, 140).LineTo(100, 200).LineTo(20, 200).Close()
			p.StrokePath(&box, 3, style.RGBA(230, 40, 20, 0.8))
		})
		p.Clip(Rect{X: 290, Y: 100, W: 80, H: 110}, 20, func() {
			var x Path
			x.MoveTo(280, 90).LineTo(380, 220).MoveTo(380, 90).LineTo(280, 220)
			p.StrokePath(&x, 9, style.RGBA(20, 60, 230, 0.7))
		})
	}
	render := func(spill bool) *image.RGBA {
		defer func(was bool) { spillEveryPath = was }(spillEveryPath)
		spillEveryPath = spill
		tt, _ := drawing(380, 220, draw)
		tt.SetScale(2)
		layers, masks := 0, 0
		for _, op := range tt.scene().Ops {
			switch {
			case op.Kind == scene.OpImage && !op.Rect.Empty():
				layers++
			case op.Kind == scene.OpGlyphs:
				masks++
			}
		}
		// The fill and the clip end a layer.
		if spill && (layers != 3 || masks != 0) {
			t.Errorf("spilled, the paths draw in %d layers and %d ops of masks, not 3 layers", layers, masks)
		}
		return tt.Image()
	}
	atlas, spilled := render(false), render(true)
	worst, at := 0, 0
	for i := range atlas.Pix {
		d := int(atlas.Pix[i]) - int(spilled.Pix[i])
		if d = max(d, -d); d > worst {
			worst, at = d, i/4
		}
	}
	if worst > 2 {
		w := atlas.Rect.Dx()
		t.Errorf("spilled paths differ by up to %d levels from paths drawn from the atlas, at (%d, %d): %v and %v",
			worst, at%w, at/w, atlas.RGBAAt(at%w, at/w), spilled.RGBAAt(at%w, at/w))
	}
}

// TestSpilledPathsRepaintInParts strokes the wires of
// TestEveryPathDrawsWhenTheAtlasIsFull in two drawings that move every
// frame (AnimationFrame), with a bar between them, which the frames copy
// rather than paint again: each drawing's wires spill into layers of
// their own, so that the first's show under the bar and the second's over
// it, in every frame, though the frames paint only the drawings anew.
func TestSpilledPathsRepaintInParts(t *testing.T) {
	const n = 160
	start := time.Unix(1_000_000, 0)
	frameAt := func(now time.Time) int { return int(now.Sub(start) / (8 * time.Millisecond)) }
	wires := func(from, to int) func(p *Painter, r Rect) {
		return func(p *Painter, r Rect) {
			p.AnimationFrame()
			frame := frameAt(p.Now())
			for i := from; i < to; i++ {
				path, _ := spillWires(i, frame)
				p.StrokePath(&path, 1.5, style.RGBA(20, 60, 230, 0.8))
			}
		}
	}
	at := func(left float32, w float32) style.Attr {
		return style.Of(style.Position(style.Absolute), style.Left(left), style.Width(w), style.Height(980))
	}
	tt := testerOn(text.New(), func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Children(func() {
			Box().Style(at(0, 2320)).Draw(wires(0, n/2))
			Box().Style(at(1150, 20), style.Background(style.RGB(230, 40, 20)))
			Box().Style(at(0, 2320)).Draw(wires(n/2, n))
		})
	}, 2320, 980)
	for range 6 {
		before := tt.Stats()
		tt.Advance(8 * time.Millisecond)
		if s := tt.Stats(); s.Reused == before.Reused {
			t.Fatal("a frame painted the window anew, the bar too")
		}
		frame := frameAt(tt.now)
		img := tt.Image()
		for i := range n {
			_, at := spillWires(i, frame)
			for _, along := range []float32{0.1, 0.3, 0.7, 0.9} {
				x, y := at(along)
				found := false
				for dy := -1; dy <= 1 && !found; dy++ {
					for dx := -1; dx <= 1 && !found; dx++ {
						c := img.RGBAAt(int(x)+dx, int(y)+dy)
						found = c.B > 150 && c.R < 150
					}
				}
				if !found {
					t.Fatalf("frame %d: wire %d is missing %v of the way along, at (%.0f, %.0f)", frame, i, along, x, y)
				}
			}
			x, y := at(0.5)
			under := i < n/2
			found := false
			for dy := -1; dy <= 1 && !found; dy++ {
				c := img.RGBAAt(int(x), int(y)+dy)
				found = !under && c.B > 150 && c.R < 120
			}
			if c := img.RGBAAt(int(x), int(y)); under && (c.R < 220 || c.B > 30) || !under && !found {
				t.Fatalf("frame %d: wire %d shows %v where it crosses the bar, drawn under it: %v", frame, i, c, under)
			}
		}
	}
}

// TestSpilledDashesStrokeOnlyNearEachTile strokes a long dashed wire,
// 2000 pixels of 200 dashes, as a layer of spilled paths draws it, in
// tiles of spillTile pixels (#3433): each tile strokes the dashes that
// reach it, not every dash of the wire, so that a frame of such wires
// whose dashes move costs what their ink does.
func TestSpilledDashesStrokeOnlyNearEachTile(t *testing.T) {
	defer func(was bool) { spillEveryPath = was }(spillEveryPath)
	spillEveryPath = true
	phase := float32(0)
	tt, el := drawing(2100, 200, func(p *Painter, r Rect) {
		var wire Path
		wire.MoveTo(50, 100).LineTo(2050, 100).Cap(ButtCap).Dash(phase, 6, 4)
		p.StrokePath(&wire, 2, style.RGB(20, 60, 230))
	})
	for frame := 1; frame <= 3; frame++ {
		phase += 1.5
		before := tt.e.paths.stroke.stroked
		el.Repaint()
		tt.Frame()
		stroked := tt.e.paths.stroke.stroked - before
		// The tiles along it are 16; the dashes of one straddle two.
		if stroked == 0 || stroked > 240 {
			t.Errorf("frame %d: the wire's 200 dashes were stroked %d times", frame, stroked)
		}
		img := tt.Image()
		for _, x := range []int{60, 1000, 2040} {
			ink := false
			for dx := range 10 {
				if c := img.RGBAAt(x+dx, 100); c.B > 150 && c.R < 120 {
					ink = true
				}
			}
			if !ink {
				t.Errorf("frame %d: no dash shows from x=%d", frame, x)
			}
		}
	}
}

// TestTextAfterSpilledPathsDrawsFromTheAtlas paints text after paths that
// spill (#3433): only paths draw into a layer of spilled paths, and text
// painted after it draws from the glyph atlas, in ops of the scene after
// the layer's, as it does on a GPU.
func TestTextAfterSpilledPathsDrawsFromTheAtlas(t *testing.T) {
	defer func(was bool) { spillEveryPath = was }(spillEveryPath)
	spillEveryPath = true
	tt, _ := drawing(400, 200, func(p *Painter, r Rect) {
		for i := range 5 {
			var wire Path
			wire.MoveTo(10, float32(20+30*i)).CubeTo(200, float32(20+30*i), 200, 180, 390, 180).Dash(0, 6, 4)
			p.StrokePath(&wire, 2, style.RGB(20, 60, 230))
		}
		p.Text(p.ShapeText("node 1", style.FontSize(14), 0), 20, 160, style.RGB(0, 0, 0))
	})
	s := tt.scene()
	layer, text := -1, -1
	for i, op := range s.Ops {
		switch op.Kind {
		case scene.OpImage:
			if layer < 0 {
				layer = i
			}
		case scene.OpGlyphs:
			text = i
		}
	}
	if layer < 0 {
		t.Fatal("the paths did not spill")
	}
	if text < layer {
		t.Fatalf("the text's glyphs are op %d, not after the layer's, op %d", text, layer)
	}
	if op := s.Ops[text]; op.End <= op.Start {
		t.Fatal("the text draws no glyphs from the atlas")
	}
	for _, l := range tt.e.paths.spill.layers {
		if l.s == s && l.spillSheet != nil {
			t.Errorf("the layer still holds %d ops", len(l.mini.Ops))
		}
	}
}

// TestPathsDoNotYieldBeforeAtlasReachesMaxSize checks that glyphs missing
// while the mask atlas is still smaller than scene.MaxAtlasSize does not
// lock large paths into CPU spilling once MakeRoom grows the atlas enough
// to hold both the paths and the text.
func TestPathsDoNotYieldBeforeAtlasReachesMaxSize(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)

	strokeBox := func(p *Painter, w, h float32) {
		var box Path
		box.MoveTo(10, 10).LineTo(10+w, 10).LineTo(10+w, 10+h).LineTo(10, 10+h).Close()
		p.StrokePath(&box, 2, style.RGBA(20, 60, 230, 0.5))
	}

	stage := 0
	tt, el := drawing(1000, 600, func(p *Painter, r Rect) {
		switch stage {
		case 0:
			// Grow empty atlas from 256×256 to 1024×1024.
			strokeBox(p, 520, 2)
		case 1:
			// Stage p0 as transient in 1024×1024.
			strokeBox(p, 950, 400)
		case 2:
			// Promote p0 to lasting (y=0..405), stage p1 as transient.
			strokeBox(p, 950, 400)
			strokeBox(p, 950, 290)
		case 3:
			// Promote p1 to lasting (y=405..700), stage p2 as transient.
			strokeBox(p, 950, 290)
			strokeBox(p, 950, 210)
		case 4:
			// Promote p2 to lasting (y=700..915).
			strokeBox(p, 950, 210)
		case 5:
			// On try 0 (1024×1024): p0, p1, p2 hit lasting masks (y=0..915);
			// p3 (520×130) misses, sets crowded, and unkeeps p0..p2 so MakeRoom
			// sees only p3 and keeps the atlas at 1024×1024.
			// On try 1 (still 1024×1024): p0..p2 tile into 3 shelves (y=0..915,
			// width 956), leaving no room for the 160px text glyphs before
			// MakeRoom grows the atlas to 2048×2048.
			strokeBox(p, 950, 400)
			strokeBox(p, 950, 290)
			strokeBox(p, 950, 210)
			strokeBox(p, 520, 130)
			p.Text(p.ShapeText("WWWW", style.FontSize(160), 0), 20, 420, style.RGB(0, 0, 0))
		}
	})
	for s := 1; s <= 4; s++ {
		stage = s
		el.Repaint()
		tt.Frame()
	}
	if a := tt.e.text.MaskAtlas; a.W >= scene.MaxAtlasSize || a.H >= scene.MaxAtlasSize {
		t.Fatalf("warmup already reached max atlas size: %dx%d", a.W, a.H)
	}
	stage = 5
	el.Repaint()
	tt.Frame()
	if tt.e.paths.spill.yield >= tt.e.paints {
		t.Errorf("paths yielded to CPU while atlas had not yet grown to max before lastRoom: atlas=%dx%d yield=%d paints=%d",
			tt.e.text.MaskAtlas.W, tt.e.text.MaskAtlas.H, tt.e.paths.spill.yield, tt.e.paints)
	}
	if tt.e.paths.spill.drawn > 0 {
		t.Errorf("paths spilled to CPU (%d drawn) even though atlas (%dx%d) had room after MakeRoom: log=%q",
			tt.e.paths.spill.drawn, tt.e.text.MaskAtlas.W, tt.e.text.MaskAtlas.H, out.String())
	}
	// Verify both the paths and the text rendered cleanly from the atlas.
	img := tt.Image()
	dark := 0
	for y := 420; y < 580; y++ {
		for x := 20; x < 700; x++ {
			if c := img.RGBAAt(x, y); c.R < 50 && c.G < 50 && c.B < 50 {
				dark++
			}
		}
	}
	if dark == 0 {
		t.Errorf("text after paths rendered no dark pixels on stage 5")
	}
	// Next frame must also paint without spilling.
	el.Repaint()
	tt.Frame()
	if tt.e.paths.spill.drawn > 0 {
		t.Errorf("following frame spilled paths to CPU (%d drawn) with atlas %dx%d",
			tt.e.paths.spill.drawn, tt.e.text.MaskAtlas.W, tt.e.text.MaskAtlas.H)
	}
}

// TestSpilledLayersShareOneBitmap draws many runs of large paths, each
// after a fill, into a canvas and into the window. Each run is a layer of
// its own, but they draw into one bitmap of the scene's size, one after
// the other: the canvas keeps what its layers show, not a bitmap of its
// size for each (some hundred megabytes for a map of a few thousand
// paths).
func TestSpilledLayersShareOneBitmap(t *testing.T) {
	defer func(was bool) { spillEveryPath = was }(spillEveryPath)
	spillEveryPath = true
	const n = 12
	runs := func(p *Painter) {
		for i := range n {
			var path Path
			x := float32(20 + 30*i)
			path.MoveTo(x, 20).LineTo(x+20, 20).LineTo(x+20, 40).LineTo(x, 40).Close()
			p.FillPath(&path, style.RGB(20, 60, 230))
			p.Fill(Rect{X: x, Y: 60, W: 20, H: 20}, style.RGB(230, 40, 20), 0)
		}
	}
	canvas := NewCanvas(800, 600)
	drawn := false
	tt, el := drawing(800, 600, func(p *Painter, r Rect) {
		if !drawn {
			drawn = true
			canvas.Draw(p, runs)
		}
		p.ImageRegion(canvas.Bitmap(), Rect{W: 800, H: 600}, r, ImageOptions{})
	})
	check := func(when string, most int) {
		t.Helper()
		sp := &tt.e.paths.spill
		if len(sp.layers) != n {
			t.Errorf("%s: %d layers, want %d", when, len(sp.layers), n)
		}
		for i, l := range sp.layers {
			if l.spillSheet != nil {
				t.Errorf("%s: layer %d keeps what it drew with", when, i)
			}
		}
		if len(sp.sheets) > most {
			t.Errorf("%s: %d bitmaps to draw into, want at most %d", when, len(sp.sheets), most)
		}
		img := tt.Image()
		for i := range n {
			if c := img.RGBAAt(30+30*i, 30); c.B < 200 || c.R > 60 {
				t.Errorf("%s: path %d shows %v", when, i, c)
			}
		}
	}
	check("drawn", 1)
	// Unused for a while, the last one goes too; what the canvas shows stays.
	for range 2*pathCrowdedPaints + 2 {
		el.Repaint()
		tt.Frame()
	}
	check("later", 0)
}
