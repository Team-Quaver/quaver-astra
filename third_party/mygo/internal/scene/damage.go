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
	valid           bool
	w, h            int
	reach           float32
	clear           Color
	text            TextParams
	ops             []Op
	glyphs          []Glyph
	glyphTransforms []Affine
	images          []*Image
	stops           []Stop
	effects         []EffectOp
	wide            []WideColors
	words           []uint32
	// bounds is where each operation of the last scene drew, next where
	// those of the scene Diff was given draw; versions has the versions of
	// the last scene's images when hasVersions is true.
	bounds, next []image.Rectangle
	// encloses and encloses2 tell, for each clip of the last scene and of
	// the one Diff was given, that it holds an op drawn under a transform
	// that does more than move it, or a clip reaching into rounded corners
	// (see opBounds).
	encloses, encloses2 []bool
	hasClips, hasClips2 bool
	pushes              []int
	corners             ClipCorners
	versions            []uint64
	hasVersions         bool
	mask, color         atlasMark
	damage              []image.Rectangle
	clips               []image.Rectangle
	// pre and suf are how many ops the scenes Diff compared last share at
	// their starts and ends, n and m how many each has (see Match); kept
	// tells, for each op between, that it is the same as the last scene's
	// in its place, when the scenes have as many (see Unchanged).
	pre, suf, n, m int
	kept           []bool
	// sameOrder is true when the last Diff compared two scenes of equal op
	// count where every unchanged op mapped to itself (i == j) and at most
	// maxChangedOps ops differed, whose sorted indices are in changedOps.
	sameOrder       bool
	sameStorage     bool
	glyphRangeMoved bool
	changedOps      []int32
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
	clipAt, clipAtNext     []image.Rectangle
	opIsClip, opIsClipNext []bool
	// inPlace tells that the last Diff patched d.bounds/d.raw/d.reshaped in
	// place for <= maxChangedOps unkept ops (rollbackUndo restores them if
	// Remember is not called before the next Diff).
	inPlace      bool
	undoActive   bool
	undoN        int
	undoIdx      [maxChangedOps]int32
	undoBounds   [maxChangedOps]image.Rectangle
	undoRaw      [maxChangedOps]image.Rectangle
	undoReshaped [maxChangedOps]bool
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

const maxChangedOps = 32

func (d *Differ) imageOf(op *Op) *Image {
	if op.ImageIdx <= 0 || int(op.ImageIdx) > len(d.images) {
		return nil
	}
	return d.images[op.ImageIdx-1]
}

func (d *Differ) glyphTransform(g *Glyph) Affine {
	if g.TransformIdx <= 0 || int(g.TransformIdx) > len(d.glyphTransforms) {
		return Affine{}
	}
	return d.glyphTransforms[g.TransformIdx-1]
}

func (d *Differ) rollbackUndo() {
	if !d.undoActive {
		return
	}
	for ci := range d.undoN {
		k := d.undoIdx[ci]
		d.bounds[k] = d.undoBounds[ci]
		d.raw[k] = d.undoRaw[ci]
		d.reshaped[k] = d.undoReshaped[ci]
	}
	d.undoActive = false
	d.undoN = 0
}

// Invalidate makes the next Diff find that everything changed.
func (d *Differ) Invalidate() {
	d.rollbackUndo()
	d.valid = false
	d.inPlace = false
	d.sameOrder = false
	d.sameStorage = false
}

// Diff compares s with the last scene Remember kept, and returns the
// rectangles where they differ, at most eight, apart from each other, or
// false when everything may have: none is kept, s is of another size, or
// starts with another color, or its atlases were reset. It finds where
// each operation of s draws as it goes (Bounds). The rectangles are valid
// until the next Diff.
func (d *Differ) Diff(s *Scene) ([]image.Rectangle, bool) {
	d.rollbackUndo()
	d.diffs++
	d.inPlace = false
	d.sameOrder = false
	d.sameStorage = false
	d.glyphRangeMoved = false
	d.changedOps = d.changedOps[:0]
	// A scene painted from the last one is compared by its Kept runs, and
	// the last scene itself, given again (a frame held, as a video's), op
	// for op in place: the Frame of a scene changes with what it holds.
	again := s.Frame != 0 && s.Frame == d.frame && len(s.Ops) == d.count
	d.keptMode = d.valid && s.Frame != 0 && (s.KeptFrom != 0 && s.KeptFrom == d.frame || again) && len(d.raw) == d.count && len(d.reshaped) == d.count
	sameFrame := d.valid && s.Width == d.w && s.Height == d.h && s.Clear == d.clear && s.Text == d.text
	var maskRects, colorRects []image.Rectangle
	atlasesOK := false
	if sameFrame {
		var ok1, ok2 bool
		maskRects, ok1 = d.mask.changes(s.MaskAtlas)
		if ok1 {
			colorRects, ok2 = d.color.changes(s.ColorAtlas)
			atlasesOK = ok2
		}
	}
	if !sameFrame || !atlasesOK {
		d.keptMode = false
	}
	if d.keptMode {
		if dmg, ok := d.tryDiffKeptInPlace(s, again, maskRects, colorRects); ok {
			return dmg, true
		}
		d.mapKept(s, again)
	}
	noGlyphExtras := (!d.Wide || (len(d.wide) == 0 && len(s.Wide) == 0)) && len(d.glyphTransforms) == 0 && len(s.GlyphTransforms) == 0
	storedReuse := sameFrame && atlasesOK && !d.keptMode && d.stored && d.reach == d.Reach && len(d.raw) == len(d.ops) && len(d.reshaped) == len(d.ops)
	allGlyphsSame := storedReuse && noGlyphExtras && len(maskRects) == 0 && len(colorRects) == 0 &&
		sameGlyphBytes(d.glyphs, s.Glyphs)
	d.next = d.opBounds(s, d.next[:0], storedReuse, noGlyphExtras, allGlyphsSame)
	d.pre, d.suf, d.n, d.m = 0, 0, 0, len(s.Ops)
	d.kept = d.kept[:0]
	if !sameFrame || !atlasesOK {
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
	n, m := len(d.ops), len(s.Ops)
	pre := 0
	for pre < n && pre < m && d.same(pre, s, pre, maskRects, colorRects, noGlyphExtras, allGlyphsSame) {
		pre++
	}
	suf := 0
	for suf < n-pre && suf < m-pre && d.same(n-1-suf, s, m-1-suf, maskRects, colorRects, noGlyphExtras, allGlyphsSame) {
		suf++
	}
	d.pre, d.suf, d.n, d.m = pre, suf, n, m
	d.damage = d.damage[:0]
	if n == m {
		sameOrder := true
		for k := pre; k < n-suf; k++ {
			kept := d.same(k, s, k, maskRects, colorRects, noGlyphExtras, allGlyphsSame)
			d.kept = append(d.kept, kept)
			if !kept {
				d.damage = addRect(d.damage, d.bounds[k])
				d.damage = addRect(d.damage, d.next[k])
				if sameOrder {
					if len(d.changedOps) < maxChangedOps {
						d.changedOps = append(d.changedOps, int32(k))
					} else {
						sameOrder = false
					}
				}
			}
		}
		d.sameOrder = sameOrder
		if sameOrder && allGlyphsSame && !d.glyphRangeMoved &&
			len(d.stops) == 0 && len(s.Stops) == 0 &&
			len(d.images) == 0 && len(s.Images) == 0 &&
			len(d.effects) == 0 && len(s.Effects) == 0 &&
			len(d.wide) == 0 && len(s.Wide) == 0 {
			d.sameStorage = true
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

// SameOrderChanged reports whether the last Diff found that s has the same
// op count as the remembered scene with every unchanged op at its same index
// and at most maxChangedOps changed ops, returning their sorted indices.
func (d *Differ) SameOrderChanged() (changed []int32, ok bool) {
	if !d.sameOrder {
		return nil, false
	}
	return d.changedOps, true
}

// Match returns the op of the last scene that op j of the scene Diff was
// given last stands for, and false for none: the rest of the ops in the
// same place, when the scenes have as many, that Diff found the same, and
// those it compared as changed, whose places are in the damage already.
// A renderer drawing an op that Match finds differently from the last
// frame (with another pipeline, say) damages its bounds.
func (d *Differ) Match(j int) (int, bool) {
	if d.inPlace {
		if j < 0 || j >= d.count {
			return 0, false
		}
		return j, true
	}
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
	if d.inPlace {
		if j < 0 || j >= d.count {
			return 0, false
		}
		for _, c := range d.changedOps {
			if int(c) == j {
				return j, false
			}
		}
		return j, true
	}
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
func (d *Differ) Bounds() []image.Rectangle {
	if d.inPlace {
		return d.bounds
	}
	return d.next
}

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
func (d *Differ) same(i int, s *Scene, j int, maskRects, colorRects []image.Rectangle, noGlyphExtras, allGlyphsSame bool) bool {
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
		if allGlyphsSame && a.Start == b.Start && a.End == b.End {
			return true
		}
		if a.Start != b.Start || a.End != b.End {
			d.glyphRangeMoved = true
		}
		return d.sameGlyphs(d.glyphs[a.Start:a.End], s, s.Glyphs[b.Start:b.End], maskRects, colorRects, noGlyphExtras)
	default:
		if a.Kind == OpPushClip && d.encloses[i] != d.encloses2[j] {
			return false
		}
		imgA, imgB := d.imageOf(a), s.ImageOf(b)
		if imgA != imgB {
			return false
		}
		if imgB != nil && (!d.hasVersions || i >= len(d.versions) || imgB.Version() != d.versions[i]) {
			return false
		}
		if a.Kind == OpEffect {
			sa, sb := a.Start, b.Start
			if sa < 0 || sb < 0 || int(sa) >= len(d.effects) || int(sb) >= len(s.Effects) || !d.effects[sa].Same(&s.Effects[sb]) {
				return false
			}
			x, y := d.effects[sa].Glyphs, s.Effects[sb].Glyphs
			if !(allGlyphsSame && x == y) && !d.sameGlyphs(d.glyphs[x[0]:x[1]], s, s.Glyphs[y[0]:y[1]], maskRects, colorRects, noGlyphExtras) {
				return false
			}
		}
		if !sameAffine(&a.Transform, &b.Transform) || !sameStops(d.stops, a.Stops, s.Stops, b.Stops) || !d.sameWide(a.Wide, s, b.Wide) {
			return false
		}
		av, bv := *a, *b
		av.Start, av.End, bv.Start, bv.End = 0, 0, 0, 0
		av.ImageIdx, bv.ImageIdx = 0, 0
		av.Stops, bv.Stops = [2]int32{}, [2]int32{}
		av.Wide, bv.Wide = 0, 0
		av.Transform, bv.Transform = Affine{}, Affine{}
		return av == bv
	}
}

func sameAffine(a, b *Affine) bool {
	if a.Set != b.Set {
		return false
	}
	return !a.Set || *a == *b
}

func (d *Differ) sameGlyph(a *Glyph, s *Scene, b *Glyph) bool {
	if !sameGlyphCore(a, b) {
		return false
	}
	if a.TransformIdx == 0 && b.TransformIdx == 0 {
		return true
	}
	ma, mb := d.glyphTransform(a), s.GlyphTransform(b)
	return sameAffine(&ma, &mb)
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
func (d *Differ) sameGlyphs(ga []Glyph, s *Scene, gb []Glyph, maskRects, colorRects []image.Rectangle, noGlyphExtras bool) bool {
	if len(ga) != len(gb) {
		return false
	}
	if len(gb) == 0 {
		return true
	}
	if len(maskRects) == 0 && len(colorRects) == 0 {
		if noGlyphExtras && sameGlyphBytes(ga, gb) {
			return true
		}
		if !d.Wide {
			_ = ga[len(gb)-1]
			for k := range gb {
				if !d.sameGlyph(&ga[k], s, &gb[k]) {
					return false
				}
			}
			return true
		}
	}
	checkAtlas := len(maskRects) > 0 || len(colorRects) > 0
	for k := range gb {
		a, g := &ga[k], &gb[k]
		if !d.sameGlyph(a, s, g) {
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
func (d *Differ) opBounds(s *Scene, out []image.Rectangle, storedReuse, noGlyphExtras, allGlyphsSame bool) []image.Rectangle {
	clip := image.Rect(0, 0, s.Width, s.Height)
	d.clips, d.pushes = d.clips[:0], d.pushes[:0]
	d.corners.Reset()
	d.hasClips2 = false
	nOps := len(s.Ops)
	d.encloses2 = slices.Grow(d.encloses2[:0], nOps)[:nOps]
	clear(d.encloses2)
	rawNext := slices.Grow(d.rawNext[:0], nOps)[:nOps]
	reshapedNext := slices.Grow(d.reshapedNext[:0], nOps)[:nOps]
	clipAtNext := slices.Grow(d.clipAtNext[:0], nOps)[:nOps]
	opIsClipNext := slices.Grow(d.opIsClipNext[:0], nOps)[:nOps]
	out = slices.Grow(out[:0], nOps)[:nOps]
	keptMode := d.keptMode
	from, rawPrev, reshapedPrev := d.from, d.raw, d.reshaped
	prevOps := d.ops
	prevOpsLen := len(prevOps)
	dReach := d.Reach
	hasGlyphXF := len(s.GlyphTransforms) > 0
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
			clipAtNext[i] = image.Rectangle{}
			opIsClipNext[i] = true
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
			reused := false
			if storedReuse && i < prevOpsLen && op.Kind != OpPushClip {
				a := &prevOps[i]
				if a.Kind == op.Kind && sameAffine(&a.Transform, &op.Transform) {
					switch op.Kind {
					case OpFill, OpImage, OpHole:
						if a.Rect == op.Rect {
							b, reshaped, reused = rawPrev[i], reshapedPrev[i], true
						}
					case OpShadow:
						if a.Inset == op.Inset && a.Rect == op.Rect && a.Cast == op.Cast && a.Blur == op.Blur {
							b, reshaped, reused = rawPrev[i], reshapedPrev[i], true
						}
					case OpGlyphs:
						if a.Start == op.Start && a.End == op.End && (allGlyphsSame ||
							(noGlyphExtras && inRange(a.Start, a.End, len(d.glyphs)) && inRange(op.Start, op.End, len(s.Glyphs)) &&
								sameGlyphBytes(d.glyphs[a.Start:a.End], s.Glyphs[op.Start:op.End]))) {
							b, reshaped, reused = rawPrev[i], reshapedPrev[i], true
						}
					}
				}
			}
			if !reused {
				if op.Kind == OpPushClip {
					d.hasClips2 = true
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
				} else {
					b, reshaped = opRawBounds(s, op, dReach, hasGlyphXF)
				}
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
		if (corners || reshaped) && len(d.pushes) > 0 {
			j := len(d.pushes) - 1
			if op.Kind == OpPushClip {
				j--
			}
			if j >= 0 && !d.encloses2[d.pushes[j]] {
				for ; j >= 0 && !d.encloses2[d.pushes[j]]; j-- {
					d.encloses2[d.pushes[j]] = true
				}
			}
		}
		rawNext[i] = b
		reshapedNext[i] = reshaped
		clipAtNext[i] = clip
		opIsClipNext[i] = op.Kind == OpPushClip
		out[i] = b.Intersect(clip)
	}
	d.rawNext = rawNext
	d.reshapedNext = reshapedNext
	d.clipAtNext = clipAtNext
	d.opIsClipNext = opIsClipNext
	return out
}

// tryDiffKeptInPlace handles keptMode scenes of the same op count where all
// Kept runs are identity runs and at most maxChangedOps non-clip ops changed,
// updating d.bounds/d.raw/d.reshaped in place in O(len(Kept) + changed) time.
func (d *Differ) tryDiffKeptInPlace(s *Scene, again bool, maskRects, colorRects []image.Rectangle) ([]image.Rectangle, bool) {
	m := len(s.Ops)
	if m != d.count || d.reach != d.Reach ||
		len(maskRects) > 0 || len(colorRects) > 0 ||
		len(s.Images) > 0 || d.hasVersions || len(s.Effects) > 0 ||
		len(d.bounds) != m || len(d.clipAt) != m || len(d.opIsClip) != m {
		return nil, false
	}
	if !again {
		at := int32(0)
		for _, r := range s.Kept {
			if r.N <= 0 || r.At != r.From || r.At < at || r.At+r.N > int32(m) {
				d.changedOps = d.changedOps[:0]
				return nil, false
			}
			for k := at; k < r.At; k++ {
				if len(d.changedOps) >= maxChangedOps {
					d.changedOps = d.changedOps[:0]
					return nil, false
				}
				d.changedOps = append(d.changedOps, k)
			}
			at = r.At + r.N
		}
		for k := at; k < int32(m); k++ {
			if len(d.changedOps) >= maxChangedOps {
				d.changedOps = d.changedOps[:0]
				return nil, false
			}
			d.changedOps = append(d.changedOps, k)
		}
	}
	var newRaw [maxChangedOps]image.Rectangle
	var newBounds [maxChangedOps]image.Rectangle
	var newReshaped [maxChangedOps]bool
	dReach := d.Reach
	hasGlyphXF := len(s.GlyphTransforms) > 0
	for ci, k := range d.changedOps {
		if d.opIsClip[k] {
			d.changedOps = d.changedOps[:0]
			return nil, false
		}
		op := &s.Ops[k]
		if op.Kind == OpPushClip || op.Kind == OpPopClip {
			d.changedOps = d.changedOps[:0]
			return nil, false
		}
		b, reshaped := opRawBounds(s, op, dReach, hasGlyphXF)
		if d.hasClips && reshaped != d.reshaped[k] {
			d.changedOps = d.changedOps[:0]
			return nil, false
		}
		newRaw[ci] = b
		newReshaped[ci] = reshaped
		newBounds[ci] = b.Intersect(d.clipAt[k])
	}
	d.damage = d.damage[:0]
	for ci := range d.changedOps {
		d.damage = addRect(d.damage, newBounds[ci])
	}
	d.undoN = len(d.changedOps)
	for ci, k := range d.changedOps {
		oldB := d.bounds[k]
		d.damage = addRect(d.damage, oldB)
		d.undoIdx[ci] = k
		d.undoBounds[ci] = oldB
		d.undoRaw[ci] = d.raw[k]
		d.undoReshaped[ci] = d.reshaped[k]
		d.bounds[k] = newBounds[ci]
		d.raw[k] = newRaw[ci]
		d.reshaped[k] = newReshaped[ci]
	}
	d.undoActive = d.undoN > 0
	d.inPlace = true
	d.sameOrder = true
	d.pre, d.suf, d.n, d.m = 0, 0, 0, m
	d.kept = d.kept[:0]
	if len(d.changedOps) == 0 {
		d.frame = s.Frame
	}
	return d.damage, true
}

// opRawBounds returns the unclipped bounds and reshaped flag of a non-clip op.
func opRawBounds(s *Scene, op *Op, dReach float32, hasGlyphXF bool) (image.Rectangle, bool) {
	var b image.Rectangle
	var reshaped bool
	switch op.Kind {
	case OpFill, OpImage, OpHole, OpEffect, OpShadow:
		box := op.Rect
		if op.Kind == OpShadow {
			if op.Inset {
				box = op.Cast
			} else {
				e := 1.5*op.Blur + 1
				box = Rect{X: box.X - e, Y: box.Y - e, W: box.W + 2*e, H: box.H + 2*e}
			}
		}
		pad := dReach
		if op.Transform.Set {
			box = op.Transform.Bounds(box)
			pad += 3
			if op.Kind != OpEffect {
				reshaped = !op.Transform.moves()
			}
		}
		if op.Kind == OpEffect {
			reshaped = Reshaped(s, op)
		}
		return outset(box, pad), reshaped
	case OpGlyphs:
		reshaped = op.Transform.Set && !op.Transform.moves()
		gs := s.Glyphs[op.Start:op.End]
		if len(gs) > 0 {
			x0, y0, x1, y1 := float32(math.MaxFloat32), float32(math.MaxFloat32), float32(-math.MaxFloat32), float32(-math.MaxFloat32)
			hasTransformed := false
			for gi := range gs {
				g := &gs[gi]
				w := g.W
				if uw := float32(g.UW); uw > w {
					w = uw
				}
				h := g.H
				if vh := float32(g.VH); vh > h {
					h = vh
				}
				var gm Affine
				if hasGlyphXF && g.TransformIdx != 0 {
					gm = s.GlyphTransform(g)
				}
				if !gm.Set {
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
				if !reshaped && !gm.moves() {
					reshaped = true
				}
				m := op.Transform.Mul(gm)
				r := dReach
				if m.Set {
					r += 3
				}
				b = b.Union(outset(m.Bounds(Rect{X: g.X, Y: g.Y, W: w, H: h}), r))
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
	}
	return b, reshaped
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
	sameOrder := m == d.count
	usedCount := 0
	hasImgs := len(s.Images) > 0
	hasClips := d.hasClips || d.hasClips2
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
				if ok && (hasClips || hasImgs) {
					k := ops[j].Kind
					if k == OpPushClip {
						img := s.ImageOf(&ops[j])
						if d.encloses[i] != d.encloses2[j] || (img != nil && (!d.hasVersions || int(i) >= len(d.versions) || img.Version() != d.versions[i])) {
							ok = false
						}
					} else if k == OpImage && hasImgs {
						if img := s.ImageOf(&ops[j]); img != nil && (!d.hasVersions || int(i) >= len(d.versions) || img.Version() != d.versions[i]) {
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
					if int(i) != j {
						identity = false
						sameOrder = false
					}
				} else {
					d.damage = addRect(d.damage, next[j])
					identity = false
					if sameOrder {
						if len(d.changedOps) < maxChangedOps {
							d.changedOps = append(d.changedOps, int32(j))
						} else {
							sameOrder = false
						}
					}
				}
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
					if int(i) != j {
						identity = false
						sameOrder = false
					}
				} else {
					d.damage = addRect(d.damage, next[j])
					identity = false
					if sameOrder {
						if len(d.changedOps) < maxChangedOps {
							d.changedOps = append(d.changedOps, int32(j))
						} else {
							sameOrder = false
						}
					}
				}
			}
		}
	}
	d.sameOrder = sameOrder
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
		if img := s.ImageOf(op); img != nil && (!d.hasVersions || i >= len(d.versions) || img.Version() != d.versions[i]) {
			return false
		}
	case OpImage:
		if img := s.ImageOf(op); img != nil && (!d.hasVersions || i >= len(d.versions) || img.Version() != d.versions[i]) {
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
//go:noinline
func outsetEdges(x0, y0, x1, y1, d float32) image.Rectangle {
	return image.Rect(int(math.Floor(float64(x0-d))), int(math.Floor(float64(y0-d))),
		int(math.Ceil(float64(x1+d))), int(math.Ceil(float64(y1+d))))
}

func outset(rc Rect, d float32) image.Rectangle {
	return outsetEdges(rc.X, rc.Y, rc.X+rc.W, rc.Y+rc.H, d)
}

//go:noinline
func (d *Differ) clearStored() {
	d.sameStorage = false
	d.ops = d.ops[:0]
	clear(d.images)
	d.images = d.images[:0]
	clear(d.effects)
	d.effects = d.effects[:0]
	d.glyphs, d.glyphTransforms, d.stops, d.wide, d.words = d.glyphs[:0], d.glyphTransforms[:0], d.stops[:0], d.wide[:0], d.words[:0]
}

// Remember keeps what Diff needs of s, which Diff was given last, to
// compare the next scene with.
func (d *Differ) Remember(s *Scene) {
	if d.inPlace {
		d.remembers++
		d.undoActive = false
		d.undoN = 0
		d.frame = s.Frame
		if s.Frame != 0 && s.KeptFrom != 0 && d.stored {
			d.stored = false
			d.clearStored()
		}
		d.mask.set(s.MaskAtlas)
		d.color.set(s.ColorAtlas)
		return
	}
	d.remembers++
	d.valid = true
	d.w, d.h, d.reach = s.Width, s.Height, d.Reach
	d.clear, d.text = s.Clear, s.Text
	d.frame, d.count = s.Frame, len(s.Ops)
	d.raw, d.rawNext = d.rawNext, d.raw
	d.reshaped, d.reshapedNext = d.reshapedNext, d.reshaped
	d.clipAt, d.clipAtNext = d.clipAtNext, d.clipAt
	d.opIsClip, d.opIsClipNext = d.opIsClipNext, d.opIsClip
	d.hasClips = d.hasClips2
	// A scene painted from the last one (KeptFrom) is followed by one
	// painted from it, as a window paints, which is compared by its Kept
	// runs: no op of it needs keeping, but where they draw (bounds, raw),
	// whether its clips hold reshaped ops (encloses) and its images'
	// versions. A scene painted whole, as a Recorder's are, is kept to
	// compare op by op.
	d.stored = s.Frame == 0 || s.KeptFrom == 0
	if !d.stored {
		d.clearStored()
		d.bounds, d.next = d.next, d.bounds
		d.encloses, d.encloses2 = d.encloses2, d.encloses
		d.rememberVersions(s)
		d.mask.set(s.MaskAtlas)
		d.color.set(s.ColorAtlas)
		return
	}
	if d.sameStorage && len(d.ops) == len(s.Ops) && len(d.glyphs) == len(s.Glyphs) &&
		len(s.Stops) == 0 && len(s.Images) == 0 && len(s.Effects) == 0 &&
		(!d.Wide || len(s.Wide) == 0) && len(s.GlyphTransforms) == 0 {
		for _, idx := range d.changedOps {
			d.ops[idx] = s.Ops[idx]
		}
		d.sameStorage = false
		d.bounds, d.next = d.next, d.bounds
		d.encloses, d.encloses2 = d.encloses2, d.encloses
		d.hasVersions = false
		d.versions = d.versions[:0]
		d.mask.set(s.MaskAtlas)
		d.color.set(s.ColorAtlas)
		return
	}
	d.sameStorage = false
	d.ops = append(d.ops[:0], s.Ops...)
	d.glyphs = append(d.glyphs[:0], s.Glyphs...)
	d.glyphTransforms = append(d.glyphTransforms[:0], s.GlyphTransforms...)
	if len(d.images) > len(s.Images) {
		clear(d.images[len(s.Images):])
	}
	d.images = append(d.images[:0], s.Images...)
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
	if len(s.Images) == 0 {
		d.hasVersions = false
		d.versions = d.versions[:0]
		return
	}
	d.hasVersions = true
	n := len(s.Ops)
	if cap(d.versions) < n {
		d.versions = make([]uint64, n)
	}
	v := d.versions[:n]
	d.versions = v
	for i := range s.Ops {
		if img := s.ImageOf(&s.Ops[i]); img != nil {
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
