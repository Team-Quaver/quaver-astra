package scene

import (
	"image"
	"math"
	"slices"
)

// A Differ finds where the successive scenes of a window differ, so that a
// renderer redraws only there: a blinking caret, a ticking clock or a
// button under the pointer redraws only itself.
//
// It compares the operations of two scenes from both ends, so a change in
// the middle of the display list damages the boxes of the operations that
// changed, clipped as they draw, where they drew before and where they
// draw now. Glyphs whose pixels changed in an atlas, and images whose
// pixels changed, count as changed.
type Differ struct {
	// Reach is how far, in pixels, a renderer draws beyond the geometry of
	// an operation: its antialiased edge, a pixel for the CPU's. Three more
	// are added under a transform, whose quads the GPU's renderers grow by
	// a pixel or two.
	Reach float32
	// Wide compares the colors outside the sRGB gamut (Scene.Wide) too, for
	// a renderer that draws them; others draw their nearest sRGB colors,
	// which the operations hold.
	Wide bool

	// valid tells that the last scene, of w×h pixels, is remembered to
	// compare the next with.
	valid   bool
	w, h    int
	clear   Color
	text    TextParams
	ops     []Op
	glyphs  []Glyph
	stops   []Stop
	effects []EffectOp
	wide    []WideColors
	words   []uint32
	// bounds is where each operation of the last scene drew, next where
	// those of the scene Diff was given draw; versions has the versions of
	// the last scene's images.
	bounds, next []image.Rectangle
	// encloses and encloses2 tell, for each clip of the last scene and of
	// the one Diff was given, that it holds an op drawn under a transform
	// that does more than move it, or a clip reaching into rounded corners
	// (see opBounds).
	encloses, encloses2 []bool
	pushes              []int
	corners             ClipCorners
	versions            []uint64
	mask, color         atlasMark
	damage              []image.Rectangle
	clips               []image.Rectangle
	// pre and suf are how many ops the scenes Diff compared last share at
	// their starts and ends, n and m how many each has (see Match); kept
	// tells, for each op between, that it is the same as the last scene's
	// in its place, when the scenes have as many (see Unchanged).
	pre, suf, n, m int
	kept           []bool
	// diffs and remembers count the calls of Diff and Remember (Counts).
	diffs, remembers uint64

	// frame is the Frame of the last scene, count how many ops it has,
	// and stored tells that its ops are kept to compare the next scene's
	// with: a scene with a Frame is compared by its Kept runs instead
	// (diffKept), which needs none of them. raw and rawNext are where the
	// ops of the last scene and of the one Diff was given draw, before
	// the clips around them.
	frame                  uint64
	count                  int
	stored                 bool
	raw, rawNext           []image.Rectangle
	reshaped, reshapedNext []bool
	// keptMode tells that Diff compared the scene by its Kept runs: from
	// holds, for each of its ops, the op of the last scene it is a copy
	// of, -1 for none, unchanged whether Diff found it as it was, and used
	// marks the ops of the last scene an unchanged op is a copy of.
	keptMode  bool
	from      []int32
	unchanged []bool
	used      []bool
}

// atlasMark is the state of an atlas a scene drew from.
type atlasMark struct {
	atlas        *Atlas
	gen, version uint64
}

// changes returns the rectangles of a that changed since the mark, or
// false when everything may have.
func (m *atlasMark) changes(a *Atlas) ([]image.Rectangle, bool) {
	if a == nil || m.atlas == nil {
		return nil, a == m.atlas
	}
	if a != m.atlas {
		return nil, false
	}
	rects, full := a.Changes(m.gen, m.version)
	return rects, !full
}

func (m *atlasMark) set(a *Atlas) {
	m.atlas = a
	if a != nil {
		m.gen, m.version = a.Generation(), a.Version()
	}
}

// Invalidate makes the next Diff find that everything changed.
func (d *Differ) Invalidate() { d.valid = false }

// Diff compares s with the last scene Remember kept, and returns the
// rectangles where they differ, at most eight, apart from each other, or
// false when everything may have: none is kept, s is of another size, or
// starts with another color, or its atlases were reset. It finds where
// each operation of s draws as it goes (Bounds). The rectangles are valid
// until the next Diff.
func (d *Differ) Diff(s *Scene) ([]image.Rectangle, bool) {
	d.diffs++
	// A scene painted from the last one is compared by its Kept runs, and
	// the last scene itself, given again (a frame held, as a video's), op
	// for op in place: the Frame of a scene changes with what it holds.
	again := s.Frame != 0 && s.Frame == d.frame && len(s.Ops) == d.count
	d.keptMode = d.valid && s.Frame != 0 && (s.KeptFrom != 0 && s.KeptFrom == d.frame || again) && len(d.raw) == d.count && len(d.reshaped) == d.count
	if d.keptMode {
		d.mapKept(s, again)
	}
	d.next = d.opBounds(s, d.next[:0])
	d.pre, d.suf, d.n, d.m = 0, 0, 0, len(s.Ops)
	d.kept = d.kept[:0]
	if !d.valid || s.Width != d.w || s.Height != d.h || s.Clear != d.clear || s.Text != d.text {
		d.keptMode = false
		return nil, false
	}
	maskRects, ok := d.mask.changes(s.MaskAtlas)
	if !ok {
		d.keptMode = false
		return nil, false
	}
	colorRects, ok := d.color.changes(s.ColorAtlas)
	if !ok {
		d.keptMode = false
		return nil, false
	}
	if d.keptMode {
		return d.diffKept(s, maskRects, colorRects), true
	}
	if !d.stored {
		// The last scene was compared by its Kept runs, and not kept.
		return nil, false
	}
	same := func(i, j int) bool { return d.same(i, s, j, maskRects, colorRects) }
	n, m := len(d.ops), len(s.Ops)
	pre := 0
	for pre < n && pre < m && same(pre, pre) {
		pre++
	}
	suf := 0
	for suf < n-pre && suf < m-pre && same(n-1-suf, m-1-suf) {
		suf++
	}
	d.pre, d.suf, d.n, d.m = pre, suf, n, m
	d.damage = d.damage[:0]
	if n == m {
		for k := pre; k < n-suf; k++ {
			kept := same(k, k)
			d.kept = append(d.kept, kept)
			if !kept {
				d.damage = addRect(d.damage, d.bounds[k])
				d.damage = addRect(d.damage, d.next[k])
			}
		}
	} else {
		for i := pre; i < n-suf; i++ {
			d.damage = addRect(d.damage, d.bounds[i])
		}
		for j := pre; j < m-suf; j++ {
			d.damage = addRect(d.damage, d.next[j])
		}
	}
	return d.damage, true
}

// Match returns the op of the last scene that op j of the scene Diff was
// given last stands for, and false for none: the rest of the ops in the
// same place, when the scenes have as many, that Diff found the same, and
// those it compared as changed, whose places are in the damage already.
// A renderer drawing an op that Match finds differently from the last
// frame (with another pipeline, say) damages its bounds.
func (d *Differ) Match(j int) (int, bool) {
	if d.keptMode {
		if j < 0 || j >= len(d.from) || d.from[j] < 0 {
			return 0, false
		}
		return int(d.from[j]), true
	}
	switch {
	case j < d.pre:
		return j, true
	case j >= d.m-d.suf && j < d.m:
		return j - d.m + d.n, true
	case d.n == d.m && j < d.m:
		return j, true
	}
	return 0, false
}

// Unchanged returns the op of the last scene that op j of the scene Diff
// was given last is the same as, and false for none: as Match, but only
// the ops Diff found the same, which a renderer may draw as it drew them
// in the last frame.
func (d *Differ) Unchanged(j int) (int, bool) {
	if d.keptMode {
		if j < 0 || j >= len(d.from) || d.from[j] < 0 {
			return 0, false
		}
		return int(d.from[j]), d.unchanged[j]
	}
	switch {
	case j < d.pre:
		return j, true
	case j >= d.m-d.suf && j < d.m:
		return j - d.m + d.n, true
	case d.n == d.m && j < d.m && j-d.pre < len(d.kept):
		return j, d.kept[j-d.pre]
	}
	return 0, false
}

// ByKept reports whether the last Diff compared its scene by its Kept
// runs (Scene.Kept), rather than op by op.
func (d *Differ) ByKept() bool { return d.keptMode }

// Counts returns how many times Diff and Remember were called, which tell
// whether the scene Diff was given last follows the one remembered as a
// renderer drew it.
func (d *Differ) Counts() (diffs, remembers uint64) { return d.diffs, d.remembers }

// Bounds returns where each operation of the scene Diff was given last
// draws, within the clips around it.
func (d *Differ) Bounds() []image.Rectangle { return d.next }

// AddBackdrops adds to damage, rectangles to redraw in s after Diff, the
// effects of s that read their backdrops it meets, with those backdrops,
// and returns it: an effect reads its backdrop after drawing the
// operations before it within the area drawn, which must hold all of it
// for the backdrop to hold none of what the frame drew before. So the
// damage becomes rectangles apart from each other.
func (d *Differ) AddBackdrops(s *Scene, damage []image.Rectangle) []image.Rectangle {
	if len(s.Effects) == 0 || len(damage) == 0 {
		return damage
	}
	for changed := true; changed; {
		changed = false
		for i := range s.Ops {
			op := &s.Ops[i]
			if op.Kind != OpEffect || int(op.Start) >= len(s.Effects) || d.next[i].Empty() {
				continue
			}
			fx := &s.Effects[op.Start]
			if fx.Effect == nil || !fx.Effect.Backdrop {
				continue
			}
			need := s.BackdropOf(op.Transform.Bounds(op.Rect), fx.Blur, s.Width, s.Height).Area.Union(d.next[i])
			for _, r := range damage {
				if r.Overlaps(need) && !need.In(r) {
					damage = addRect(damage, need)
					changed = true
					break
				}
			}
		}
		// Rectangles that overlap become one.
		for i := 0; i < len(damage); i++ {
			for j := i + 1; j < len(damage); j++ {
				if damage[i].Overlaps(damage[j]) {
					damage[i] = damage[i].Union(damage[j])
					damage = append(damage[:j], damage[j+1:]...)
					changed = true
					j = i
				}
			}
		}
	}
	return damage
}

// same reports whether operation i of the last scene draws what operation
// j of s does.
func (d *Differ) same(i int, s *Scene, j int, maskRects, colorRects []image.Rectangle) bool {
	a, b := &d.ops[i], &s.Ops[j]
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case OpPopClip:
		return true
	case OpFill:
		if a.Rect != b.Rect || a.Color != b.Color || a.Paint != b.Paint ||
			a.Radii != b.Radii || a.Continuous != b.Continuous ||
			a.Border != b.Border || a.BorderPaint != b.BorderPaint || a.Opacity != b.Opacity ||
			!sameAffine(&a.Transform, &b.Transform) {
			return false
		}
		if a.Paint != PaintSolid {
			if a.Color2 != b.Color2 || a.Gradient != b.Gradient || !sameStops(d.stops, a.Stops, s.Stops, b.Stops) {
				return false
			}
		}
		if a.Border != ([4]float32{}) {
			if a.BorderColor != b.BorderColor || a.Dashed != b.Dashed {
				return false
			}
		}
		return d.sameWide(a.Wide, s, b.Wide)
	case OpGlyphs:
		if a.Paint != b.Paint || a.Opacity != b.Opacity || !sameAffine(&a.Transform, &b.Transform) {
			return false
		}
		if a.Paint != PaintSolid {
			if a.Rect != b.Rect || a.Color != b.Color || a.Color2 != b.Color2 || a.Gradient != b.Gradient ||
				!sameStops(d.stops, a.Stops, s.Stops, b.Stops) || !d.sameWide(a.Wide, s, b.Wide) {
				return false
			}
		}
		return d.sameGlyphs(d.glyphs[a.Start:a.End], s, s.Glyphs[b.Start:b.End], maskRects, colorRects)
	case OpPushClip:
		if d.encloses[i] != d.encloses2[j] ||
			a.Rect != b.Rect || a.Radii != b.Radii || a.Continuous != b.Continuous ||
			a.Paint != b.Paint || a.Image != b.Image || a.Src != b.Src || a.Opacity != b.Opacity ||
			!sameAffine(&a.Transform, &b.Transform) {
			return false
		}
		if a.Paint != PaintSolid {
			if a.Color != b.Color || a.Color2 != b.Color2 || a.Gradient != b.Gradient ||
				!sameStops(d.stops, a.Stops, s.Stops, b.Stops) || !d.sameWide(a.Wide, s, b.Wide) {
				return false
			}
		}
		if b.Image != nil && b.Image.Version() != d.versions[i] {
			return false
		}
		return true
	case OpShadow:
		if a.Rect != b.Rect || a.Radii != b.Radii || a.Continuous != b.Continuous ||
			a.Color != b.Color || a.Inset != b.Inset || a.Blur != b.Blur ||
			a.Cast != b.Cast || a.CastRadii != b.CastRadii || a.Opacity != b.Opacity ||
			!sameAffine(&a.Transform, &b.Transform) {
			return false
		}
		return d.sameWide(a.Wide, s, b.Wide)
	case OpImage:
		if a.Rect != b.Rect || a.Radii != b.Radii || a.Continuous != b.Continuous ||
			a.Color != b.Color || a.Image != b.Image || a.Src != b.Src ||
			a.Blur != b.Blur || a.Grayscale != b.Grayscale || a.Pixelated != b.Pixelated ||
			a.Opacity != b.Opacity || !sameAffine(&a.Transform, &b.Transform) {
			return false
		}
		if !d.sameWide(a.Wide, s, b.Wide) {
			return false
		}
		if b.Image != nil && b.Image.Version() != d.versions[i] {
			return false
		}
		return true
	case OpEffect:
		if a.Rect != b.Rect || a.Radii != b.Radii || a.Continuous != b.Continuous ||
			a.Opacity != b.Opacity || !sameAffine(&a.Transform, &b.Transform) {
			return false
		}
		sa, sb := a.Start, b.Start
		if sa < 0 || sb < 0 || int(sa) >= len(d.effects) || int(sb) >= len(s.Effects) || !d.effects[sa].Same(&s.Effects[sb]) {
			return false
		}
		x, y := d.effects[sa].Glyphs, s.Effects[sb].Glyphs
		return d.sameGlyphs(d.glyphs[x[0]:x[1]], s, s.Glyphs[y[0]:y[1]], maskRects, colorRects)
	case OpHole:
		return a.Rect == b.Rect && a.Radii == b.Radii && a.Continuous == b.Continuous &&
			a.Opacity == b.Opacity && sameAffine(&a.Transform, &b.Transform)
	default:
		// Fallback for any future Op kind.
		av, bv := *a, *b
		av.Start, av.End, bv.Start, bv.End = 0, 0, 0, 0
		if !sameStops(d.stops, av.Stops, s.Stops, bv.Stops) {
			return false
		}
		av.Stops, bv.Stops = [2]int32{}, [2]int32{}
		wa, wb := av.Wide, bv.Wide
		av.Wide, bv.Wide = 0, 0
		return av == bv && d.sameWide(wa, s, wb)
	}
}

func sameAffine(a, b *Affine) bool {
	if a.Set != b.Set {
		return false
	}
	return !a.Set || *a == *b
}

func sameGlyph(a, b *Glyph) bool {
	if a.X != b.X || a.Y != b.Y || a.W != b.W || a.H != b.H ||
		a.U != b.U || a.V != b.V || a.UW != b.UW || a.VH != b.VH ||
		a.Color != b.Color ||
		a.Colored != b.Colored || a.Subpixel != b.Subpixel || a.Thin != b.Thin || a.Shape != b.Shape {
		return false
	}
	if a.Transform.Set != b.Transform.Set {
		return false
	}
	return !a.Transform.Set || a.Transform == b.Transform
}

// sameWide reports whether the colors outside the sRGB gamut that wa
// points at in the last scene are those wb does in s, when they are drawn.
func (d *Differ) sameWide(wa uint16, s *Scene, wb uint16) bool {
	if !d.Wide || wa == 0 && wb == 0 {
		return true
	}
	if wa == 0 || wb == 0 || int(wa) > len(d.wide) || int(wb) > len(s.Wide) {
		return false
	}
	return d.wide[wa-1] == s.Wide[wb-1]
}

// sameStops reports whether stops sa[a[0]:a[1]] of the last scene are
// those sb[b[0]:b[1]] of the new one.
func sameStops(sa []Stop, a [2]int32, sb []Stop, b [2]int32) bool {
	if a[1]-a[0] != b[1]-b[0] {
		return false
	}
	if a[1] <= a[0] {
		return true
	}
	if int(a[1]) > len(sa) || int(b[1]) > len(sb) || a[0] < 0 || b[0] < 0 {
		return false
	}
	for i := range a[1] - a[0] {
		if sa[a[0]+i] != sb[b[0]+i] {
			return false
		}
	}
	return true
}

// sameGlyphs reports whether glyphs ga of the last scene draw what gb of
// s do, none of them in an area of the atlases that changed.
func (d *Differ) sameGlyphs(ga []Glyph, s *Scene, gb []Glyph, maskRects, colorRects []image.Rectangle) bool {
	if len(ga) != len(gb) {
		return false
	}
	if len(gb) == 0 {
		return true
	}
	if len(maskRects) == 0 && len(colorRects) == 0 && !d.Wide {
		_ = ga[len(gb)-1]
		for k := range gb {
			a, b := &ga[k], &gb[k]
			if a.X != b.X || a.Y != b.Y || a.W != b.W || a.H != b.H ||
				a.U != b.U || a.V != b.V || a.UW != b.UW || a.VH != b.VH ||
				a.Color != b.Color ||
				a.Colored != b.Colored || a.Subpixel != b.Subpixel || a.Thin != b.Thin || a.Shape != b.Shape ||
				a.Transform.Set != b.Transform.Set || (a.Transform.Set && a.Transform != b.Transform) {
				return false
			}
		}
		return true
	}
	checkAtlas := len(maskRects) > 0 || len(colorRects) > 0
	for k := range gb {
		a, g := &ga[k], &gb[k]
		if !sameGlyph(a, g) {
			return false
		}
		if d.Wide && !d.sameWide(a.Wide, s, g.Wide) {
			return false
		}
		if checkAtlas {
			rects := maskRects
			if g.Colored {
				rects = colorRects
			}
			if len(rects) > 0 && g.UW > 0 && g.VH > 0 {
				x0, y0 := int(g.U), int(g.V)
				x1, y1 := x0+int(g.UW), y0+int(g.VH)
				for _, c := range rects {
					if !c.Empty() && x0 < c.Max.X && c.Min.X < x1 && y0 < c.Max.Y && c.Min.Y < y1 {
						return false
					}
				}
			}
		}
	}
	return true
}

// addRect adds a rectangle to damage, merged with one it touches.
func addRect(damage []image.Rectangle, b image.Rectangle) []image.Rectangle {
	if b.Empty() {
		return damage
	}
	for i, d := range damage {
		if d.Inset(-8).Overlaps(b) {
			damage[i] = d.Union(b)
			return damage
		}
	}
	damage = append(damage, b)
	if len(damage) > 8 {
		u := damage[0]
		for _, d := range damage[1:] {
			u = u.Union(d)
		}
		damage = append(damage[:0], u)
	}
	return damage
}

// opBounds appends where each operation of s draws, within the clips
// around it.
func (d *Differ) opBounds(s *Scene, out []image.Rectangle) []image.Rectangle {
	clip := image.Rect(0, 0, s.Width, s.Height)
	d.clips, d.pushes = d.clips[:0], d.pushes[:0]
	d.corners.Reset()
	nOps := len(s.Ops)
	d.encloses2 = slices.Grow(d.encloses2[:0], nOps)[:nOps]
	clear(d.encloses2)
	rawNext := slices.Grow(d.rawNext[:0], nOps)[:nOps]
	reshapedNext := slices.Grow(d.reshapedNext[:0], nOps)[:nOps]
	out = slices.Grow(out[:0], nOps)[:nOps]
	keptMode := d.keptMode
	from, rawPrev, reshapedPrev := d.from, d.raw, d.reshaped
	dReach := d.Reach
	reach := func(m Affine) float32 {
		if m.Set {
			return dReach + 3
		}
		return dReach
	}
	for i := range s.Ops {
		op := &s.Ops[i]
		if op.Kind == OpPopClip {
			if len(d.clips) > 0 {
				clip = d.clips[len(d.clips)-1]
				d.clips = d.clips[:len(d.clips)-1]
				d.pushes = d.pushes[:len(d.pushes)-1]
				d.corners.Pop()
			}
			rawNext[i] = image.Rectangle{}
			reshapedNext[i] = false
			out[i] = image.Rectangle{}
			continue
		}
		var b image.Rectangle
		corners := false
		reshaped := false
		if keptMode && op.Kind != OpPushClip && from[i] >= 0 {
			fi := from[i]
			b = rawPrev[fi]
			reshaped = reshapedPrev[fi]
		} else {
			switch op.Kind {
			case OpFill, OpImage, OpHole:
				if !op.Transform.Set {
					b = outset(op.Rect, dReach)
				} else {
					b = outset(op.Transform.Bounds(op.Rect), dReach+3)
					reshaped = !op.Transform.moves()
				}
			case OpEffect:
				if !op.Transform.Set {
					b = outset(op.Rect, dReach)
				} else {
					b = outset(op.Transform.Bounds(op.Rect), dReach+3)
				}
				reshaped = Reshaped(s, op)
			case OpShadow:
				if op.Inset {
					if !op.Transform.Set {
						b = outset(op.Cast, dReach)
					} else {
						b = outset(op.Transform.Bounds(op.Cast), dReach+3)
						reshaped = !op.Transform.moves()
					}
				} else {
					e := 1.5*op.Blur + 1
					box := Rect{X: op.Rect.X - e, Y: op.Rect.Y - e, W: op.Rect.W + 2*e, H: op.Rect.H + 2*e}
					if !op.Transform.Set {
						b = outset(box, dReach)
					} else {
						b = outset(op.Transform.Bounds(box), dReach+3)
						reshaped = !op.Transform.moves()
					}
				}
			case OpGlyphs:
				// The glyphs without transforms of their own as one box, which
				// the op's transform maps, the others each.
				reshaped = op.Transform.Set && !op.Transform.moves()
				gs := s.Glyphs[op.Start:op.End]
				if len(gs) > 0 {
					x0, y0, x1, y1 := float32(math.MaxFloat32), float32(math.MaxFloat32), float32(-math.MaxFloat32), float32(-math.MaxFloat32)
					hasTransformed := false
					for gi := range gs {
						g := &gs[gi]
						// The GPU's renderers draw the bitmap's own size, at a
						// whole pixel.
						w := g.W
						if uw := float32(g.UW); uw > w {
							w = uw
						}
						h := g.H
						if vh := float32(g.VH); vh > h {
							h = vh
						}
						if !g.Transform.Set {
							if g.X < x0 {
								x0 = g.X
							}
							if g.Y < y0 {
								y0 = g.Y
							}
							if gx1 := g.X + w; gx1 > x1 {
								x1 = gx1
							}
							if gy1 := g.Y + h; gy1 > y1 {
								y1 = gy1
							}
							continue
						}
						hasTransformed = true
						if !reshaped && !g.Transform.moves() {
							reshaped = true
						}
						m := op.Transform.Mul(g.Transform)
						b = b.Union(outset(m.Bounds(Rect{X: g.X, Y: g.Y, W: w, H: h}), reach(m)))
					}
					if x0 <= x1 {
						var gb image.Rectangle
						if op.Transform.Set {
							gb = outset(op.Transform.Bounds(Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}), dReach+3)
						} else {
							gb = outsetEdges(x0, y0, x1, y1, dReach)
						}
						if hasTransformed {
							b = b.Union(gb)
						} else {
							b = gb
						}
					}
				}
			case OpPushClip:
				// A clip that changes changes everything it cuts.
				if !op.Transform.Set {
					b = outset(op.Rect, dReach)
				} else {
					b = outset(op.Transform.Bounds(op.Rect), dReach+3)
					reshaped = Reshaped(s, op)
				}
				d.clips = append(d.clips, clip)
				d.pushes = append(d.pushes, i)
				clip = clip.Intersect(b)
				corners = d.corners.Push(op) >= 0
			}
		}
		// The GPU's renderers cut what a clip holds with a mask once an op
		// in it is drawn under a transform that does more than move it
		// (Reshaped), and in the shader otherwise, which differ at its
		// edge by a unit in the last place: a clip that starts or stops
		// holding one changes all it cuts. A clip pushed under such a
		// transform is one for the clips around it, not for itself, which
		// it was pushed onto already (as gpu.Builder.markEnclosing has it).
		// So does a clip that starts or stops holding one that reaches
		// into its rounded corners, or those of a clip it is in
		// (ClipCorners).
		if len(d.pushes) > 0 {
			j := len(d.pushes) - 1
			if op.Kind == OpPushClip {
				j--
			}
			if j >= 0 && !d.encloses2[d.pushes[j]] && (corners || reshaped) {
				for ; j >= 0 && !d.encloses2[d.pushes[j]]; j-- {
					d.encloses2[d.pushes[j]] = true
				}
			}
		}
		rawNext[i] = b
		reshapedNext[i] = reshaped
		out[i] = b.Intersect(clip)
	}
	d.rawNext = rawNext
	d.reshapedNext = reshapedNext
	return out
}

// mapKept sets d.from, from the Kept runs of s, the scene Diff is given,
// or each op to itself for the last scene given again.
func (d *Differ) mapKept(s *Scene, again bool) {
	m := len(s.Ops)
	if cap(d.from) < m {
		d.from = make([]int32, m)
	}
	d.from = d.from[:m]
	if again {
		for j := range d.from {
			d.from[j] = int32(j)
		}
		return
	}
	for j := range d.from {
		d.from[j] = -1
	}
	at, from := int32(0), int32(0)
	for _, r := range s.Kept {
		// A run out of order counts as painted anew, as do its ops.
		if r.N <= 0 || r.At < at || r.From < from || r.At+r.N > int32(m) || r.From+r.N > int32(d.count) {
			continue
		}
		for k := range r.N {
			d.from[r.At+k] = r.From + k
		}
		at, from = r.At+r.N, r.From+r.N
	}
}

// diffKept returns where s, whose Kept runs tell which of its ops are the
// last scene's, differs from it: where the ops not kept draw, and the ops
// of the last scene no op kept is, drew; and the kept ops whose pixels
// changed nonetheless (their clip, a clip's holding a reshaped op, their
// image's or atlas's pixels). A scene the same as the last, op for op in
// place, becomes the last, which its renderer need not remember: the
// next scene's runs point at its ops, as at the last one's.
func (d *Differ) diffKept(s *Scene, maskRects, colorRects []image.Rectangle) []image.Rectangle {
	m := len(s.Ops)
	if cap(d.unchanged) < m {
		d.unchanged = make([]bool, m)
	}
	d.unchanged = d.unchanged[:m]
	if cap(d.used) < d.count {
		d.used = make([]bool, d.count)
	}
	d.used = d.used[:d.count]
	clear(d.used)
	d.damage = d.damage[:0]
	identity := m == d.count
	usedCount := 0
	if m > 0 {
		from, next, bounds, unchanged, used := d.from, d.next, d.bounds, d.unchanged, d.used
		_ = from[m-1]
		_ = next[m-1]
		_ = unchanged[m-1]
		if len(maskRects) == 0 && len(colorRects) == 0 {
			ops := s.Ops
			for j := range ops {
				i := from[j]
				ok := i >= 0 && next[j] == bounds[i]
				if ok {
					k := ops[j].Kind
					if k == OpPushClip {
						if d.encloses[i] != d.encloses2[j] || (ops[j].Image != nil && ops[j].Image.Version() != d.versions[i]) {
							ok = false
						}
					} else if k == OpImage {
						if ops[j].Image != nil && ops[j].Image.Version() != d.versions[i] {
							ok = false
						}
					}
				}
				unchanged[j] = ok
				if ok {
					if !used[i] {
						used[i] = true
						usedCount++
					}
				} else {
					d.damage = addRect(d.damage, next[j])
				}
				identity = identity && ok && int(i) == j
			}
		} else {
			for j := range s.Ops {
				i := from[j]
				ok := i >= 0 && next[j] == bounds[i] && d.keptSame(s, j, int(i), maskRects, colorRects)
				unchanged[j] = ok
				if ok {
					if !used[i] {
						used[i] = true
						usedCount++
					}
				} else {
					d.damage = addRect(d.damage, next[j])
				}
				identity = identity && ok && int(i) == j
			}
		}
	}
	if usedCount < d.count {
		for i, u := range d.used {
			if !u {
				d.damage = addRect(d.damage, d.bounds[i])
			}
		}
	}
	if identity {
		d.frame = s.Frame
	}
	return d.damage
}

// keptSame reports whether op j of s, a copy of op i of the last scene,
// draws what that did, as far as what lies outside the scenes goes.
func (d *Differ) keptSame(s *Scene, j, i int, maskRects, colorRects []image.Rectangle) bool {
	op := &s.Ops[j]
	switch op.Kind {
	case OpPushClip:
		if d.encloses[i] != d.encloses2[j] {
			return false
		}
		if op.Image != nil && op.Image.Version() != d.versions[i] {
			return false
		}
	case OpImage:
		if op.Image != nil && op.Image.Version() != d.versions[i] {
			return false
		}
	case OpGlyphs:
		if len(maskRects)+len(colorRects) > 0 && !glyphsUntouched(s.Glyphs[op.Start:op.End], maskRects, colorRects) {
			return false
		}
	case OpEffect:
		if len(maskRects)+len(colorRects) > 0 && int(op.Start) < len(s.Effects) {
			if g := s.Effects[op.Start].Glyphs; g[1] > g[0] && !glyphsUntouched(s.Glyphs[g[0]:g[1]], maskRects, colorRects) {
				return false
			}
		}
	}
	return true
}

// glyphsUntouched reports whether none of glyphs lies where their atlas
// changed (maskRects, or colorRects for colored glyphs).
func glyphsUntouched(glyphs []Glyph, maskRects, colorRects []image.Rectangle) bool {
	for k := range glyphs {
		g := &glyphs[k]
		rects := maskRects
		if g.Colored {
			rects = colorRects
		}
		at := image.Rect(int(g.U), int(g.V), int(g.U)+int(g.UW), int(g.V)+int(g.VH))
		for _, c := range rects {
			if c.Overlaps(at) {
				return false
			}
		}
	}
	return true
}

// outsetEdges returns the pixels the box from x0, y0 to x1, y1 grown by d
// touches.
func outsetEdges(x0, y0, x1, y1, d float32) image.Rectangle {
	return image.Rect(int(math.Floor(float64(x0-d))), int(math.Floor(float64(y0-d))),
		int(math.Ceil(float64(x1+d))), int(math.Ceil(float64(y1+d))))
}

func outset(rc Rect, d float32) image.Rectangle {
	return image.Rect(int(math.Floor(float64(rc.X-d))), int(math.Floor(float64(rc.Y-d))),
		int(math.Ceil(float64(rc.X+rc.W+d))), int(math.Ceil(float64(rc.Y+rc.H+d))))
}

// Remember keeps what Diff needs of s, which Diff was given last, to
// compare the next scene with.
func (d *Differ) Remember(s *Scene) {
	d.remembers++
	d.valid = true
	d.w, d.h = s.Width, s.Height
	d.clear, d.text = s.Clear, s.Text
	d.frame, d.count = s.Frame, len(s.Ops)
	d.raw, d.rawNext = d.rawNext, d.raw
	d.reshaped, d.reshapedNext = d.reshapedNext, d.reshaped
	// A scene painted from the last one (KeptFrom) is followed by one
	// painted from it, as a window paints, which is compared by its Kept
	// runs: no op of it needs keeping, but where they draw (bounds, raw),
	// whether its clips hold reshaped ops (encloses) and its images'
	// versions. A scene painted whole, as a Recorder's are, is kept to
	// compare op by op.
	d.stored = s.Frame == 0 || s.KeptFrom == 0
	if !d.stored {
		clear(d.ops)
		d.ops = d.ops[:0]
		clear(d.effects)
		d.effects = d.effects[:0]
		d.glyphs, d.stops, d.wide, d.words = d.glyphs[:0], d.stops[:0], d.wide[:0], d.words[:0]
		d.bounds, d.next = d.next, d.bounds
		d.encloses, d.encloses2 = d.encloses2, d.encloses
		d.rememberVersions(s)
		d.mask.set(s.MaskAtlas)
		d.color.set(s.ColorAtlas)
		return
	}
	if len(d.ops) > len(s.Ops) {
		clear(d.ops[len(s.Ops):])
	}
	d.ops = append(d.ops[:0], s.Ops...)
	d.glyphs = append(d.glyphs[:0], s.Glyphs...)
	d.stops = append(d.stops[:0], s.Stops...)
	d.wide = d.wide[:0]
	if d.Wide {
		d.wide = append(d.wide, s.Wide...)
	}
	if len(d.effects) > len(s.Effects) {
		clear(d.effects[len(s.Effects):])
	}
	d.effects = append(d.effects[:0], s.Effects...)
	// The uniforms' and the quads' words, which the scene reuses next
	// frame (Words), kept apart.
	d.words = d.words[:0]
	for i := range d.effects {
		d.words = append(d.words, d.effects[i].Uniforms...)
		d.words = append(d.words, d.effects[i].WideUniforms...)
		d.words = append(d.words, d.effects[i].Instances...)
	}
	at := 0
	for i := range d.effects {
		fx := &d.effects[i]
		n, w, q := len(fx.Uniforms), len(fx.WideUniforms), len(fx.Instances)
		fx.Uniforms = d.words[at : at+n : at+n]
		if fx.WideUniforms != nil {
			fx.WideUniforms = d.words[at+n : at+n+w : at+n+w]
		}
		if fx.Instances != nil {
			fx.Instances = d.words[at+n+w : at+n+w+q : at+n+w+q]
		}
		at += n + w + q
	}
	d.bounds, d.next = d.next, d.bounds
	d.encloses, d.encloses2 = d.encloses2, d.encloses
	d.rememberVersions(s)
	d.mask.set(s.MaskAtlas)
	d.color.set(s.ColorAtlas)
}

// rememberVersions keeps the versions of the images of the ops of s.
func (d *Differ) rememberVersions(s *Scene) {
	n := len(s.Ops)
	if cap(d.versions) < n {
		d.versions = make([]uint64, n)
	}
	v := d.versions[:n]
	d.versions = v
	for i := range s.Ops {
		if img := s.Ops[i].Image; img != nil {
			v[i] = img.Version()
		} else {
			v[i] = 0
		}
	}
}

// Release forgets the last scene and lets go of what it kept.
func (d *Differ) Release() {
	reach, wide, diffs, remembers := d.Reach, d.Wide, d.diffs, d.remembers
	*d = Differ{Reach: reach, Wide: wide, diffs: diffs + 1, remembers: remembers + 1}
}
