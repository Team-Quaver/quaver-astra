package ui

import (
	"bytes"
	"image"
	"log"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"

	"github.com/egoist/mygo/style"
)

// drawing is a white window of w×h DIPs that draw paints, and the
// element drawing, to Repaint as what draw reads changes. Its text system
// is its own, its atlases as cold as a new window's, whatever tests drew
// before.
func drawing(w, h float32, draw func(p *Painter, r Rect)) (*Tester, Element) {
	var el Element
	watchGraph()
	th := &testHost{native: true}
	e := newEngine(th)
	e.text = text.New()
	e.setSize(w, h, e.scale)
	tt := &Tester{e: e, h: th, now: time.Unix(1_000_000, 0), from: len(untrackedReads), writesFrom: len(ownedWrites), staticFrom: len(staticEffects)}
	th.clock = tt.now
	e.mount(func() {
		el = Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(draw)
	})
	tt.Frame()
	return tt, el
}

func TestColdAtlasPathsReturnToOneMask(t *testing.T) {
	const paths, samples = 6, 6001
	frame, show := 0, false
	point := func(path, i int) [2]float32 {
		return [2]float32{
			10 + (760+float32(frame)*0.37)*float32(i)/(samples-1),
			30 + float32(path)*60 + 20*float32(math.Sin(float64(i)*0.03+float64(frame)*0.02)),
		}
	}
	points := make([][2]float32, samples)
	tt, el := drawing(800, 360, func(p *Painter, r Rect) {
		// A small mask first keeps the atlas from growing on its first allocation.
		var small Path
		small.MoveTo(2, 2).LineTo(5, 2).LineTo(5, 5).Close()
		p.FillPath(&small, style.RGB(20, 60, 230))
		if !show {
			return
		}
		for path := range paths {
			for i := range points {
				points[i] = point(path, i)
			}
			p.StrokePolyline(points, 1.625, style.RGB(20, 60, 230))
		}
	})
	tt.SetScale(2)
	before := tt.e.text.MaskAtlas.W * tt.e.text.MaskAtlas.H
	if before != 256*256 {
		t.Fatalf("the fixture did not start with a cold atlas: area %d", before)
	}
	show = true
	el.Repaint()
	for ; frame < 6; frame++ {
		el.Repaint()
		tt.Frame()
		if tt.e.text.Full() {
			t.Fatalf("frame %d left masks out after making room", frame)
		}
		if n := len(tt.scene().Glyphs); n != paths+1 {
			t.Fatalf("frame %d: %d paths draw from %d masks after growth; want one each", frame, paths+1, n)
		}
		img := tt.Image()
		for path := range paths {
			for _, i := range []int{0, 1500, 3000, 4500, 6000} {
				at, found := point(path, i), false
				for dy := -2; dy <= 2 && !found; dy++ {
					for dx := -2; dx <= 2 && !found; dx++ {
						c := img.RGBAAt(int(2*at[0])+dx, int(2*at[1])+dy)
						found = c.B > 150 && c.R < 120
					}
				}
				if !found {
					t.Errorf("frame %d: path %d is missing sample %d", frame, path, i)
				}
			}
		}
	}
	if after := tt.e.text.MaskAtlas.W * tt.e.text.MaskAtlas.H; after <= before {
		t.Fatal("the fixture did not exercise atlas growth")
	}
}

// Clipping makes these paths' tiles cheap, although their whole masks
// would crowd even the largest atlas. Trying whole masks after every
// growth can consume both recovery paints before the last path draws.
func TestColdAtlasCrowdedPathsRemainVisible(t *testing.T) {
	show := false
	tt, el := drawing(200, 200, func(p *Painter, r Rect) {
		if !show {
			return
		}
		p.Clip(r, 0, func() {
			var small Path
			small.MoveTo(0, 0).LineTo(1022, 0).LineTo(1022, 12).LineTo(0, 12).Close()
			p.FillPath(&small, style.RGB(20, 60, 230))
			for i := range 11 {
				y := float32(20 + i*15)
				var line Path
				line.MoveTo(1, 1).LineTo(1, 351)
				line.MoveTo(1, y).LineTo(200, y).LineTo(3801, 351)
				p.StrokePath(&line, 2, style.RGB(20, 60, 230))
			}
		})
	})
	if a := tt.e.text.MaskAtlas; a.W != 256 || a.H != 256 {
		t.Fatalf("the fixture did not start with a cold atlas: %dx%d", a.W, a.H)
	}
	show = true
	el.Repaint()
	tt.Frame()
	img := tt.Image()
	for i := range 11 {
		if c := img.RGBAAt(100, 20+i*15); c.B < 150 || c.R > 120 {
			t.Errorf("the first frame is missing clipped path %d: %v", i, c)
		}
	}
}

// Cached masks drawn after newly visible paths must be released when a
// recovery paint switches to tiles. Cached tiles also need to go: their
// lasting shelves otherwise take room that transient tiles cannot use.
func TestAtlasGrowthReleasesCachedMasks(t *testing.T) {
	for _, cached := range []string{"whole", "tiles"} {
		t.Run(cached, func(t *testing.T) {
			const paths = 56
			show := false
			tt, el := drawing(200, 200, func(p *Painter, r Rect) {
				p.Clip(r, 0, func() {
					if show {
						for i := range paths {
							y := float32(4 + i*3)
							var line Path
							line.MoveTo(1, 1).LineTo(1, 3999)
							line.MoveTo(1, y).LineTo(200, y).LineTo(2999, 3999)
							p.StrokePath(&line, 2, style.RGB(20, 60, 230))
						}
					}
					var warm Path
					warm.MoveTo(1, 1).LineTo(1, 509)
					warm.MoveTo(1, 190).LineTo(200, 190).LineTo(899, 509)
					p.StrokePath(&warm, 2, style.RGB(230, 20, 60))
					if cached == "tiles" {
						var tiled Path
						tiled.MoveTo(1, 1).LineTo(1, 4997)
						tiled.MoveTo(1, 180).LineTo(200, 180).LineTo(998, 4997)
						p.StrokePath(&tiled, 2, style.RGB(60, 230, 20))
					}
				})
			})
			want := 1
			if cached == "tiles" {
				el.Repaint()
				tt.Frame()
				want = 2
			} else {
				// Let the initial tiled mode, if any, expire and cache the whole mask.
				for range 6 {
					el.Repaint()
					tt.Frame()
				}
			}
			if n := len(tt.scene().Glyphs); n != want {
				t.Fatalf("warm paths draw %d masks; want %d", n, want)
			}
			show = true
			el.Repaint()
			tt.Frame()
			img := tt.Image()
			for i := range paths {
				if c := img.RGBAAt(100, 4+i*3); c.B < 150 || c.R > 120 {
					t.Errorf("path %d missing: %v", i, c)
				}
			}
			if cached == "tiles" {
				if c := img.RGBAAt(100, 180); c.G < 150 || c.B > 120 {
					t.Errorf("cached tile missing: %v", c)
				}
			}
			if c := img.RGBAAt(100, 190); c.R < 150 || c.B > 120 {
				t.Errorf("warm path missing: %v", c)
			}
		})
	}
}

// A whole mask can fill a shelf as tall as the largest atlas after it
// grows. Failed tiles or icons must then release it too, although no
// whole path mask failed in that paint.
func TestAtlasGrowthLeavesRoomForTilesAndIcons(t *testing.T) {
	for _, kind := range []string{"tiles", "icon"} {
		t.Run(kind, func(t *testing.T) {
			show := false
			icon := MustParseSVG([]byte(`<svg viewBox="0 0 20 20"><path d="M0 0H20V20H0Z"/></svg>`))
			tt, el := drawing(200, 200, func(p *Painter, r Rect) {
				if !show {
					return
				}
				p.Clip(r, 0, func() {
					draw := func(x, y float32) {
						var line Path
						line.MoveTo(1, 1).LineTo(1, 3999)
						line.MoveTo(1, y).LineTo(200, y).LineTo(x, 3999)
						p.StrokePath(&line, 2, style.RGB(20, 60, 230))
					}
					draw(2999, 60)
					if kind == "tiles" {
						draw(4999, 120)
					} else {
						p.Icon(icon, Rect{90, 110, 20, 20}, style.RGB(20, 60, 230))
					}
				})
			})
			show = true
			el.Repaint()
			tt.Frame()
			img := tt.Image()
			for _, y := range []int{60, 120} {
				if c := img.RGBAAt(100, y); c.B < 150 || c.R > 120 {
					t.Errorf("drawing at y=%d is missing: %v", y, c)
				}
			}
		})
	}
}

// Interleaved wide and narrow tiles fit once cached masks are compacted.
// Evicting that cache on every recovery repeats the same fragmentation.
func TestAtlasGrowthKeepsTilesPacked(t *testing.T) {
	full, narrow, short := [2]int{1024, 1024}, [2]int{256, 1024}, [2]int{1024, 251}
	sizes := [][2]int{short}
	for range 6 {
		sizes = append(sizes, narrow)
		for range 7 {
			sizes = append(sizes, full)
		}
	}
	for range 5 {
		sizes = append(sizes, narrow)
	}
	for range 6 {
		sizes = append(sizes, full)
	}
	show := false
	tt, el := drawing(200, 200, func(p *Painter, r Rect) {
		p.Clip(r, 0, func() {
			for i, size := range sizes {
				if !show && i != 10 { // warm one path before the others appear
					continue
				}
				y := float32(3 + i*3)
				var line Path
				line.MoveTo(1, 1).LineTo(1, float32(size[1]))
				line.MoveTo(1, y).LineTo(200, y).LineTo(float32(size[0]), float32(size[1]))
				p.StrokePath(&line, 2, style.RGB(20, 60, 230))
			}
		})
	})
	for range 2 {
		el.Repaint()
		tt.Frame()
	}
	show = true
	el.Repaint()
	tt.Frame()
	for frame := range 3 {
		el.Repaint()
		tt.Frame()
		img := tt.Image()
		for i := range sizes {
			if c := img.RGBAAt(100, 3+i*3); c.B < 150 || c.R > 120 {
				t.Errorf("frame %d: path %d is missing after compaction: %v", frame, i, c)
			}
		}
		if tt.e.text.Full() {
			t.Errorf("frame %d: the compacted tiles still leave masks out", frame)
		}
	}
}

// One small mask shares a lasting shelf with a cached tile. When the
// tile is released for recovery, it must still be able to share that
// shelf: the other 56 tiles need the atlas's seven remaining rows.
func TestAtlasGrowthReusesSharedLastingShelf(t *testing.T) {
	show := false
	tt, el := drawing(200, 200, func(p *Painter, r Rect) {
		p.Clip(r, 0, func() {
			draw := func(i int, width, height float32) {
				y := float32(3 + i*3)
				var path Path
				path.MoveTo(1, 1).LineTo(1, height)
				path.MoveTo(1, y).LineTo(200, y).LineTo(width, height)
				p.StrokePath(&path, 2, style.RGB(20, 60, 230))
			}
			draw(0, 255, 509)   // 257×511: a small mask, kept during recovery.
			draw(1, 5000, 5000) // One visible 511×511 tile, cached too.
			if show {
				for i := 2; i < 58; i++ {
					draw(i, 1024, 1024)
				}
			}
		})
	})
	for range 2 {
		el.Repaint()
		tt.Frame()
	}
	show = true
	el.Repaint()
	tt.Frame()
	img := tt.Image()
	for i := range 58 {
		if c := img.RGBAAt(100, 3+i*3); c.B < 150 || c.R > 120 {
			t.Errorf("path %d disappeared during recovery: %v", i, c)
		}
	}
	if tt.e.text.Full() {
		t.Error("recovery left out a mask although all 58 masks fit")
	}
}

// TestPathsTheAtlasHoldsDrawFromOneMask draws a path 3000 pixels wide, as
// it is and under a transform off the pixel grid: the atlas holds its
// mask, so it draws from one, as before tiles.
func TestPathsTheAtlasHoldsDrawFromOneMask(t *testing.T) {
	for _, moved := range []bool{false, true} {
		tt, _ := drawing(1600, 100, func(p *Painter, r Rect) {
			draw := func() {
				var band Path
				band.MoveTo(0, 10).LineTo(1500, 10).LineTo(1500, 60).LineTo(0, 60).Close()
				p.FillPath(&band, style.RGB(20, 60, 230))
			}
			if moved {
				p.Transform(Translation(0.3, 0), draw)
			} else {
				draw()
			}
		})
		tt.SetScale(2)
		if n := len(tt.scene().Glyphs); n != 1 {
			t.Errorf("transformed %v, the path draws %d masks", moved, n)
		}
	}
}

// TestLongStrokesDrawWhenTheAtlasIsCrowded strokes eight long wires,
// 3540×706 pixels across, that change shape every frame, as wires to a
// node dragged across a canvas: each mask would take a shelf of the atlas
// of its own, and the largest atlas holds five of them. Every wire draws
// in every frame, as tiles once the atlas is crowded.
func TestLongStrokesDrawWhenTheAtlasIsCrowded(t *testing.T) {
	const n = 8
	wire := func(i, frame int) (p Path, at func(t float32) (float32, float32)) {
		x0, y0 := 10+float32(frame)*0.37, float32(10+i*12)
		k := float32(i) * 3.1
		pts := [4][2]float32{{x0, y0}, {900 - k, y0}, {900 + k, y0 + 353}, {1780, y0 + 353}}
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
	frame, wires := 0, n
	tt, el := drawing(1800, 560, func(p *Painter, r Rect) {
		for i := range wires {
			path, _ := wire(i, frame)
			p.StrokePath(&path, 2, style.RGB(20, 60, 230))
		}
	})
	tt.SetScale(2)
	for frame = 1; frame <= 2; frame++ {
		el.Repaint()
		tt.Frame()
		img := tt.Image()
		for i := range n {
			_, at := wire(i, frame)
			for _, along := range []float32{0.1, 0.3, 0.5, 0.7, 0.9} {
				x, y := at(along)
				found := false
				for dy := -2; dy <= 2 && !found; dy++ {
					for dx := -2; dx <= 2 && !found; dx++ {
						c := img.RGBAAt(int(2*x)+dx, int(2*y)+dy)
						found = c.B > 150 && c.R < 120
					}
				}
				if !found {
					t.Errorf("frame %d: wire %d is missing %v of the way along, at (%.0f, %.0f) pixels", frame, i, along, 2*x, 2*y)
				}
			}
		}
	}
	if g := len(tt.scene().Glyphs); g <= n {
		t.Errorf("crowded, %d wires draw from %d masks, not as tiles", n, g)
	}
}

// TestCrowdedPathsDrawAsTilesForAWhile strokes a wire 1160×280 pixels
// across and a short one after the atlas was crowded: the long one draws
// as tiles, with the pixels of its mask within a level of 255, and from
// one mask once pathCrowdedPaints paints have gone by; the short one, no
// larger than a tile, from one mask throughout.
func TestCrowdedPathsDrawAsTilesForAWhile(t *testing.T) {
	tt, el := drawing(600, 200, func(p *Painter, r Rect) {
		var long, short Path
		long.MoveTo(10.3, 10).CubeTo(300, 10, 300, 150, 590, 150)
		p.StrokePath(&long, 2, style.RGB(20, 60, 230))
		short.MoveTo(10, 180).LineTo(100, 190)
		p.StrokePath(&short, 2, style.RGB(230, 40, 20))
	})
	tt.SetScale(2)
	// The masks of the frame last painted, and its pixels as masks are
	// rasterized (coverage).
	masks := func() (long, short int) {
		for _, g := range tt.scene().Glyphs {
			if g.Color.R > 200 {
				short++
			} else {
				long++
			}
		}
		return long, short
	}
	pixels := func() []byte {
		s := *tt.scene()
		s.Text = scene.TextParams{}
		var r raster.Renderer
		r.Render(&s)
		return r.Image.RGBA()
	}
	if long, short := masks(); long != 1 || short != 1 {
		t.Fatalf("before crowding, the long wire draws from %d masks, the short one from %d", long, short)
	}
	whole := pixels()
	tt.e.paths.crowded = tt.e.paints + pathCrowdedPaints
	el.Repaint()
	tt.Frame()
	if long, short := masks(); long != 3 || short != 1 {
		t.Errorf("crowded, the long wire draws from %d masks, the short one from %d", long, short)
	}
	worst := 0
	for i, v := range pixels() {
		d := int(v) - int(whole[i])
		worst = max(worst, d, -d)
	}
	if worst > 1 {
		t.Errorf("the tiles differ by up to %d levels from one mask", worst)
	}
	tt.e.paints = tt.e.paths.crowded
	el.Repaint()
	tt.Frame()
	if long, short := masks(); long != 1 || short != 1 {
		t.Errorf("with room again, the long wire draws from %d masks, the short one from %d", long, short)
	}
}

// TestWiresDrawInTheFrameTheAtlasFills strokes nine long wires that stay
// as they are, 3545×405 pixels across, which the largest atlas keeps in
// one mask each, filling it, then has a tenth as long, which changes shape
// every frame, as a wire to a node dragged across a canvas: its mask finds
// no room, and in that frame and those after, every wire draws, as tiles,
// though the first paint of the frame drew the others' masks, which the
// atlas making room for it would keep, as the frame drew them, leaving
// the tiles no room.
func TestWiresDrawInTheFrameTheAtlasFills(t *testing.T) {
	const n = 9
	frame, long := 0, false
	wire := func(i int) (p Path, at func(t float32) (float32, float32)) {
		x0, y0, x1, y1 := float32(10), float32(10+i*12), float32(1780), float32(10+i*12+200)
		if i == n {
			// Dragged: short until it is long, and moving.
			x0, y0, x1, y1 = 10+float32(frame)*0.37, float32(10+i*12), 200, float32(10+i*12+20)
			if long {
				x1, y1 = 1780, y0+200
			}
		}
		k := float32(i) * 3.1
		pts := [4][2]float32{{x0, y0}, {(x0+x1)/2 - k, y0}, {(x0+x1)/2 + k, y1}, {x1, y1}}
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
	empty := true
	tt, el := drawing(1800, 360, func(p *Painter, r Rect) {
		if empty {
			// A line whose mask, 4093 pixels tall, only an empty atlas
			// of the largest holds: the atlas grows to it, and lets go
			// of what earlier tests drew.
			var line Path
			line.MoveTo(2, 1).LineTo(2, 2045)
			p.StrokePath(&line, 2, style.RGB(20, 60, 230))
			return
		}
		for i := range n + 1 {
			path, _ := wire(i)
			p.StrokePath(&path, 2, style.RGB(20, 60, 230))
		}
	})
	// At twice the pixels, the line tries one mask, not tiles, though the
	// first frame's did not fit the atlas then.
	tt.e.paths.crowded = 0
	tt.SetScale(2)
	empty, tt.e.paths.crowded = false, 0
	// Until the wires that stay draw from one mask each, which the atlas
	// keeps.
	for frame = 1; frame <= 3; frame++ {
		el.Repaint()
		tt.Frame()
	}
	if g := len(tt.scene().Glyphs); g != n+1 {
		t.Fatalf("with room, %d wires draw from %d masks", n+1, g)
	}
	long = true
	for end := frame + 3; frame < end; frame++ {
		el.Repaint()
		tt.Frame()
		img := tt.Image()
		for i := range n + 1 {
			_, at := wire(i)
			for _, along := range []float32{0.1, 0.3, 0.5, 0.7, 0.9} {
				x, y := at(along)
				found := false
				for dy := -2; dy <= 2 && !found; dy++ {
					for dx := -2; dx <= 2 && !found; dx++ {
						c := img.RGBAAt(int(2*x)+dx, int(2*y)+dy)
						found = c.B > 150 && c.R < 120
					}
				}
				if !found {
					t.Errorf("frame %d: wire %d is missing %v of the way along, at (%.0f, %.0f) pixels", frame, i, along, 2*x, 2*y)
				}
			}
		}
	}
}

// TestPathsNotDrawnAreLogged strokes a line too long to place its points
// in float32 (pathSpanMax), frame after frame: that it is not drawn is
// logged, once.
func TestPathsNotDrawnAreLogged(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	tt, el := drawing(200, 100, func(p *Painter, r Rect) {
		var line Path
		line.MoveTo(0, 10).LineTo(1e7, 10)
		p.StrokePath(&line, 2, style.RGB(20, 60, 230))
		p.StrokePath(&line, 3, style.RGB(20, 60, 230))
	})
	el.Repaint()
	tt.Frame()
	if n := strings.Count(out.String(), "a path was not drawn"); n != 1 {
		t.Errorf("a path not drawn was told %d times: %q", n, out.String())
	}
}

// TestTallThinStaticRulesStayOnGPU checks that static tall thin paths (such as
// dashed 1-DIP vertical rules) pack compactly in the mask atlas and never
// spill to CPU rendering, whether drawn tallest-first, shortest-first, many
// heights at once, or alongside text (#4393).
func TestTallThinStaticRulesStayOnGPU(t *testing.T) {
	run := func(view func()) (spilled bool, atlasW, atlasH int, img *image.RGBA) {
		var out bytes.Buffer
		log.SetOutput(&out)
		defer log.SetOutput(os.Stderr)
		tt := NewTester(view, 1400, 3000)
		defer tt.Close()
		tt.SetScale(2)
		for range 5 {
			tt.Advance(16 * time.Millisecond)
		}
		a := tt.e.text.MaskAtlas
		hasLayers := tt.e.paths != nil && len(tt.e.paths.spill.layers) > 0
		return strings.Contains(out.String(), "drawing paths on the CPU") || hasLayers, a.W, a.H, tt.Image()
	}
	rules := func(h float32, ascending bool) {
		Box().Style(style.Width(200), style.Height(h)).Draw(func(pt *Painter, r Rect) {
			for k := range 3 {
				i := k
				if ascending {
					i = 2 - k
				}
				x := r.X + 20 + float32(i)*40
				p := (&Path{}).MoveTo(x, r.Y).LineTo(x, r.Y+h-float32(i)*h/4).Cap(ButtCap).Dash(0, 3, 3)
				pt.StrokePath(p, 1, style.RGB(80, 80, 80))
			}
		})
	}

	for _, asc := range []bool{false, true} {
		spilled, w, h, img := run(func() { rules(250, asc) })
		if spilled {
			t.Errorf("ascending=%v: three static dashed rules spilled to CPU (atlas %dx%d)", asc, w, h)
		}
		if w > 512 || h > 512 {
			t.Errorf("ascending=%v: mask atlas grew to %dx%d for three thin rules, want <= 512×512", asc, w, h)
		}
		// Verify all three rules drew pixels.
		for i := range 3 {
			x := int((20 + float32(i)*40) * 2)
			ink := false
			for y := 0; y < 40 && !ink; y++ {
				if c := img.RGBAAt(x, y); c.R < 150 && c.G < 150 && c.B < 150 {
					ink = true
				}
			}
			if !ink {
				t.Errorf("ascending=%v: rule %d drew no ink near x=%d", asc, i, x)
			}
		}
	}

	// Fifteen distinct-height thin rules (<= pathTile): without shelf sharing
	// their shelves exceed even MaxAtlasSize (4096) and spill forever.
	spilled, w, h, _ := run(func() {
		Box().Style(style.Width(600), style.Height(260)).Draw(func(pt *Painter, r Rect) {
			for i := range 15 {
				x := r.X + 20 + float32(i)*30
				rh := float32(250 - i*15)
				p := (&Path{}).MoveTo(x, r.Y).LineTo(x, r.Y+rh).Cap(ButtCap).Dash(0, 3, 3)
				pt.StrokePath(p, 1, style.RGB(80, 80, 80))
			}
		})
	})
	if spilled {
		t.Errorf("15 static thin rules spilled to CPU (atlas %dx%d)", w, h)
	}
	if w > 512 || h > 512 {
		t.Errorf("15 static thin rules grew atlas to %dx%d, want <= 512×512", w, h)
	}

	// Text at multiple sizes together with tall rules (both orders, with
	// non-opaque text so glyphs share the coverage mask atlas on every OS).
	const pangrams = "The quick brown fox jumps over the lazy dog. Pack my box with five dozen liquor jugs. 0123456789 Sphinx of black quartz, judge my vow."
	for _, n := range []int{5, 15} {
		spilled, w, h, _ := run(func() {
			Column().Style(style.Align(style.Start), style.Opacity(0.95)).Children(func() {
				for i := range n {
					Text(pangrams).Style(style.FontSize(11.25 + float32(i)*0.5))
				}
				rules(400, false)
			})
		})
		if spilled {
			t.Errorf("text(%d)+rules(400) spilled to CPU (atlas %dx%d)", n, w, h)
		}
	}
	spilled, w, h, _ = run(func() {
		Column().Style(style.Align(style.Start), style.Opacity(0.95)).Children(func() {
			rules(400, false)
			for i := range 10 {
				Text(pangrams).Style(style.FontSize(11.25 + float32(i)*0.5))
			}
		})
	})
	if spilled {
		t.Errorf("rules(400)+text(10) spilled to CPU (atlas %dx%d)", w, h)
	}
}
