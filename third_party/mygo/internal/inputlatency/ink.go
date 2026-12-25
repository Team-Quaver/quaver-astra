package main

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const inkTileSize = 512

type inkTileKey struct{ x, y int }

type inkBounds struct{ x0, y0, x1, y1 float32 }

func (b inkBounds) intersects(o inkBounds) bool {
	return b.x0 <= o.x1 && b.x1 >= o.x0 && b.y0 <= o.y1 && b.y1 >= o.y0
}

type inkStroke struct {
	pts         [][2]float32
	width       float32
	color       style.Color
	highlighter bool
	bounds      inkBounds
}

func makeInkBounds(pts [][2]float32, width float32) inkBounds {
	if len(pts) == 0 {
		return inkBounds{}
	}
	pad := width/2 + 2
	b := inkBounds{pts[0][0], pts[0][1], pts[0][0], pts[0][1]}
	for _, p := range pts[1:] {
		b.x0, b.y0 = min(b.x0, p[0]), min(b.y0, p[1])
		b.x1, b.y1 = max(b.x1, p[0]), max(b.y1, p[1])
	}
	return inkBounds{b.x0 - pad, b.y0 - pad, b.x1 + pad, b.y1 + pad}
}

type inkTile struct {
	canvas   *ui.Canvas
	strokes  []int
	dirty    bool
	rebuilds int
}

type inkBench struct {
	dryEl, wetEl ui.Element
	strokes      []inkStroke
	tiles        map[inkTileKey]*inkTile
	density      float32
	wet          inkStroke
	wetCanvas    *ui.Canvas
	wetW, wetH   int
	strokeIndex  int
	drawing      bool
}

var (
	inkStrokes int
	inkState   *inkBench
)

func seedInkBench(count int, w, h float32) *inkBench {
	if w <= 0 {
		w = 800
	}
	if h <= 0 {
		h = 600
	}
	ib := &inkBench{
		tiles:   make(map[inkTileKey]*inkTile),
		density: 1,
	}
	palette := [4]style.Color{
		style.RGB(24, 34, 52),
		style.RGB(37, 99, 235),
		style.RGB(220, 45, 65),
		style.RGB(22, 101, 52),
	}
	var seed uint64 = 0x5eed1234
	next := func() float32 {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		return float32(seed%10000) / 10000
	}
	for i := range count {
		x0 := 12 + next()*(w-96)
		y0 := 12 + next()*(h-72)
		dx := 24 + next()*72
		dy := (next() - 0.5) * 48
		amp := 4 + next()*18
		const segs = 12
		pts := make([][2]float32, segs)
		for j := range segs {
			u := float32(j) / float32(segs-1)
			pts[j] = [2]float32{
				x0 + dx*u,
				y0 + dy*u + float32(math.Sin(float64(u)*math.Pi*2))*amp,
			}
		}
		hl := i%12 == 0
		col := palette[i%len(palette)]
		width := float32(2 + next()*4)
		if hl {
			col = style.RGBA(255, 205, 40, 0.35)
			width = 16
		}
		s := inkStroke{
			pts:         pts,
			width:       width,
			color:       col,
			highlighter: hl,
			bounds:      makeInkBounds(pts, width),
		}
		ib.addStroke(s)
	}
	return ib
}

func (ib *inkBench) tileFor(key inkTileKey) *inkTile {
	t := ib.tiles[key]
	if t == nil {
		t = &inkTile{dirty: true}
		ib.tiles[key] = t
	}
	return t
}

func (ib *inkBench) addStroke(s inkStroke) {
	idx := len(ib.strokes)
	ib.strokes = append(ib.strokes, s)
	tx0 := int(math.Floor(float64(s.bounds.x0) / inkTileSize))
	ty0 := int(math.Floor(float64(s.bounds.y0) / inkTileSize))
	tx1 := int(math.Floor(float64(s.bounds.x1) / inkTileSize))
	ty1 := int(math.Floor(float64(s.bounds.y1) / inkTileSize))
	for ty := ty0; ty <= ty1; ty++ {
		for tx := tx0; tx <= tx1; tx++ {
			t := ib.tileFor(inkTileKey{tx, ty})
			t.strokes = append(t.strokes, idx)
			t.dirty = true
		}
	}
}

func (ib *inkBench) ensureTiles(w, h float32) {
	cols := max(1, int(math.Ceil(float64(w)/inkTileSize)))
	rows := max(1, int(math.Ceil(float64(h)/inkTileSize)))
	for ty := range rows {
		for tx := range cols {
			ib.tileFor(inkTileKey{tx, ty})
		}
	}
}

func (ib *inkBench) drawDry(p *ui.Painter, box ui.Rect) {
	scale := max(float32(1), p.Scale())
	if scale != ib.density {
		ib.density = scale
		for _, t := range ib.tiles {
			t.canvas = nil
			t.dirty = true
		}
	}
	ib.ensureTiles(box.W, box.H)
	px := int(math.Ceil(float64(inkTileSize * ib.density)))
	cols := max(1, int(math.Ceil(float64(box.W)/inkTileSize)))
	rows := max(1, int(math.Ceil(float64(box.H)/inkTileSize)))
	full := ui.Rect{W: float32(px), H: float32(px)}
	p.Clip(box, 0, func() {
		for ty := range rows {
			for tx := range cols {
				key := inkTileKey{tx, ty}
				t := ib.tileFor(key)
				if t.dirty || t.canvas == nil {
					if t.canvas == nil {
						t.canvas = ui.NewCanvas(px, px)
					}
					ox, oy := float32(tx*inkTileSize), float32(ty*inkTileSize)
					t.canvas.Draw(p, func(cp *ui.Painter) {
						var line [][2]float32
						for _, idx := range t.strokes {
							s := ib.strokes[idx]
							line = line[:0]
							for _, pt := range s.pts {
								line = append(line, [2]float32{(pt[0] - ox) * ib.density, (pt[1] - oy) * ib.density})
							}
							if len(line) >= 2 {
								cp.StrokePolyline(line, s.width*ib.density, s.color)
							}
						}
					})
					t.dirty = false
					t.rebuilds++
				}
				dst := ui.Rect{
					X: box.X + float32(tx*inkTileSize),
					Y: box.Y + float32(ty*inkTileSize),
					W: inkTileSize,
					H: inkTileSize,
				}
				p.ImageRegion(t.canvas.Bitmap(), full, dst)
			}
		}
	})
}

func (ib *inkBench) drawWet(p *ui.Painter, box ui.Rect) {
	if len(ib.wet.pts) < 2 {
		return
	}
	if !ib.wet.highlighter {
		line := make([][2]float32, len(ib.wet.pts))
		for i, pt := range ib.wet.pts {
			line[i] = [2]float32{box.X + pt[0], box.Y + pt[1]}
		}
		p.StrokePolyline(line, ib.wet.width, ib.wet.color)
		return
	}
	// Translucent highlighter pattern from #3770: paint opaque into a wet
	// canvas and composite with opacity so self-overlaps do not darken.
	scale := max(float32(1), p.Scale())
	pw := max(1, int(math.Ceil(float64(box.W*scale))))
	ph := max(1, int(math.Ceil(float64(box.H*scale))))
	if ib.wetCanvas == nil || ib.wetW != pw || ib.wetH != ph {
		ib.wetCanvas = ui.NewCanvas(pw, ph)
		ib.wetW, ib.wetH = pw, ph
	}
	opaque := style.RGB(ib.wet.color.R, ib.wet.color.G, ib.wet.color.B)
	ib.wetCanvas.Draw(p, func(cp *ui.Painter) {
		line := make([][2]float32, len(ib.wet.pts))
		for i, pt := range ib.wet.pts {
			line[i] = [2]float32{pt[0] * scale, pt[1] * scale}
		}
		cp.StrokePolyline(line, ib.wet.width*scale, opaque)
	})
	src := ui.Rect{W: float32(pw), H: float32(ph)}
	p.ImageRegion(ib.wetCanvas.Bitmap(), src, box, ui.ImageOptions{Tint: style.RGBA(255, 255, 255, float32(ib.wet.color.A)/255)})
}

func inkContent() {
	count := inkStrokes
	if count <= 0 {
		count = 3000
	}
	ib := seedInkBench(count, 800, 600)
	inkState = ib
	root := ui.Box().Label("Ink").Style(fill, style.Background(style.RGB(255, 255, 255)))
	root.Children(func() {
		layer := func() ui.Element {
			return ui.Box().PassThrough(true).Style(style.Position(style.Absolute), style.Insets(0))
		}
		ib.dryEl = layer().Draw(ib.drawDry)
		ib.wetEl = layer().Draw(ib.drawWet)
	})
	root.OnPointer(func(ev ui.PointerEvent) {
		pt := [2]float32{ev.X, ev.Y}
		switch ev.Kind {
		case ui.PointerPress:
			ib.drawing = true
			if ib.strokeIndex%4 == 3 {
				ib.wet = inkStroke{
					pts:         [][2]float32{pt},
					width:       16,
					color:       style.RGBA(255, 205, 40, 0.35),
					highlighter: true,
				}
			} else {
				ib.wet = inkStroke{
					pts:   [][2]float32{pt},
					width: 4,
					color: style.RGB(24, 34, 52),
				}
			}
			ib.strokeIndex++
			ib.wetEl.Repaint()
		case ui.PointerMove:
			if !ib.drawing {
				return
			}
			ib.wet.pts = append(ib.wet.pts, pt)
			ib.wetEl.Repaint()
		case ui.PointerRelease:
			if !ib.drawing {
				return
			}
			ib.drawing = false
			ib.wet.pts = append(ib.wet.pts, pt)
			if len(ib.wet.pts) >= 2 {
				ib.wet.bounds = makeInkBounds(ib.wet.pts, ib.wet.width)
				ib.addStroke(ib.wet)
			}
			ib.wet = inkStroke{}
			ib.dryEl.Repaint()
			ib.wetEl.Repaint()
		case ui.PointerCancel:
			if !ib.drawing {
				return
			}
			ib.drawing = false
			ib.wet = inkStroke{}
			ib.wetEl.Repaint()
		}
	})
}
