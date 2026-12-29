package scene

import (
	"image"
	"math"
	"reflect"
	"testing"
)

// TestDamageOfNestedTransformedClip checks that a clip under a
// transform that turns it, nested in a rounded one, changes all the
// rounded one cuts as it comes and goes: the GPU's renderers then cut the
// outer clip with a mask rather than in the shader, at its edges a unit in
// the last place apart. A clip only moved changes nothing around it, as
// the renderers cut it as any other.
func TestDamageOfNestedTransformedClip(t *testing.T) {
	outer := Op{Kind: OpPushClip, Rect: Rect{X: 10, Y: 10, W: 150, H: 150}, Radii: Uniform(8)}
	corner := Op{Kind: OpFill, Rect: Rect{X: 10, Y: 10, W: 20, H: 20}, Color: Color{R: 255, A: 255}}
	nested := []Op{
		{Kind: OpPushClip, Rect: Rect{W: 40, H: 40}, Transform: Translation(100, 100).Mul(Rotation(10))},
		{Kind: OpFill, Rect: Rect{X: 100, Y: 100, W: 20, H: 20}, Color: Color{G: 255, A: 255}},
		{Kind: OpPopClip},
	}
	without := &Scene{Width: 200, Height: 200, Ops: []Op{outer, corner, {Kind: OpPopClip}}}
	with := &Scene{Width: 200, Height: 200, Ops: append(append([]Op{outer, corner}, nested...), Op{Kind: OpPopClip})}
	for _, frames := range [][2]*Scene{{without, with}, {with, without}} {
		d := Differ{Reach: 2}
		d.Diff(frames[0])
		d.Remember(frames[0])
		damage, ok := d.Diff(frames[1])
		if !ok {
			t.Fatal("no damage found")
		}
		// The fill in the outer clip's corner, which the inner clip
		// does not reach.
		at := image.Rect(10, 10, 30, 30)
		hit := false
		for _, r := range damage {
			hit = hit || at.In(r)
		}
		if !hit {
			t.Errorf("%d to %d ops: damage %v misses %v", len(frames[0].Ops), len(frames[1].Ops), damage, at)
		}
	}
	nested[0].Transform = Translation(100.5, 100.25)
	with.Ops = append(append([]Op{outer, corner}, nested...), Op{Kind: OpPopClip})
	d := Differ{Reach: 2}
	d.Diff(without)
	d.Remember(without)
	damage, _ := d.Diff(with)
	for _, r := range damage {
		if r.Overlaps(image.Rect(10, 10, 30, 30)) {
			t.Errorf("a clip only moved coming: damage %v reaches the outer clip's corner", damage)
		}
	}
}

// TestDamageOfClipInRoundedCorners checks that a clip reaching into the
// corners of a rounded one changes all the rounded one cuts as it comes
// and goes, which the GPU's renderers then cut with a mask (#1418), and
// that one away from them changes only what it cuts.
func TestDamageOfClipInRoundedCorners(t *testing.T) {
	outer := Op{Kind: OpPushClip, Rect: Rect{X: 10, Y: 10, W: 150, H: 150}, Radii: Uniform(8)}
	corner := Op{Kind: OpFill, Rect: Rect{X: 10, Y: 10, W: 20, H: 20}, Color: Color{R: 255, A: 255}}
	nested := func(r Rect) []Op {
		return []Op{{Kind: OpPushClip, Rect: r}, {Kind: OpFill, Rect: r, Color: Color{G: 255, A: 255}}, {Kind: OpPopClip}}
	}
	without := &Scene{Width: 200, Height: 200, Ops: []Op{outer, corner, {Kind: OpPopClip}}}
	at := image.Rect(10, 10, 30, 30)
	for _, c := range []struct {
		r       Rect
		corners bool
	}{{Rect{X: 10, Y: 120, W: 150, H: 40}, true}, {Rect{X: 60, Y: 60, W: 40, H: 40}, false}} {
		with := &Scene{Width: 200, Height: 200, Ops: append(append([]Op{outer, corner}, nested(c.r)...), Op{Kind: OpPopClip})}
		for _, frames := range [][2]*Scene{{without, with}, {with, without}} {
			d := Differ{Reach: 2}
			d.Diff(frames[0])
			d.Remember(frames[0])
			damage, ok := d.Diff(frames[1])
			if !ok {
				t.Fatal("no damage found")
			}
			hit := false
			for _, r := range damage {
				hit = hit || r.Overlaps(at)
			}
			if hit != c.corners {
				t.Errorf("clip %v, %d to %d ops: damage %v reaches %v: %v", c.r, len(frames[0].Ops), len(frames[1].Ops), damage, at, hit)
			}
		}
	}
}

// A masked clip changes all it cuts when its mask changes: the stops of
// its gradient, or the pixels of its image; and nothing when they are the
// same, in another frame's scene.
func TestDamageOfMaskedClip(t *testing.T) {
	img := NewImageRGBA(4, 4, make([]byte, 64))
	build := func(alpha uint8) *Scene {
		return &Scene{Width: 100, Height: 100, Images: []*Image{img}, Stops: []Stop{{Color: Color{A: alpha}}, {Color: Color{}, At: 1}}, Ops: []Op{
			{Kind: OpPushClip, Rect: Rect{X: 10, Y: 10, W: 40, H: 40}, Paint: PaintLinearStops, Gradient: [4]float32{10, 10, 50, 10}, Stops: [2]int32{0, 2}},
			{Kind: OpFill, Rect: Rect{X: 10, Y: 10, W: 40, H: 40}, Color: Color{R: 255, A: 255}},
			{Kind: OpPopClip},
			{Kind: OpPushClip, Rect: Rect{X: 60, Y: 60, W: 4, H: 4}, ImageIdx: 1, Src: Rect{W: 4, H: 4}},
			{Kind: OpFill, Rect: Rect{X: 60, Y: 60, W: 4, H: 4}, Color: Color{G: 255, A: 255}},
			{Kind: OpPopClip},
		}}
	}
	d := Differ{Reach: 1}
	d.Diff(build(255))
	d.Remember(build(255))
	if damage, ok := d.Diff(build(255)); !ok || len(damage) != 0 {
		t.Fatalf("the same masks: damage %v, %v", damage, ok)
	}
	d.Remember(build(255))
	if damage, ok := d.Diff(build(128)); !ok || len(damage) != 1 || !image.Rect(10, 10, 50, 50).In(damage[0]) {
		t.Errorf("other stops: damage %v, %v", damage, ok)
	}
	d.Remember(build(128))
	img.Changed()
	if damage, ok := d.Diff(build(128)); !ok || len(damage) != 1 || !image.Rect(60, 60, 64, 64).In(damage[0]) {
		t.Errorf("the image changed: damage %v, %v", damage, ok)
	}
}

// An effect painting quads (EffectOp.Instances) damages where it paints
// when a quad's data changes, though the scene reuses its words next
// frame (Words), and nothing when the quads stay the same.
func TestDamageOfInstances(t *testing.T) {
	fx := &Effect{Name: "quads"}
	words := make([]uint32, 2*(InstanceHead+1))
	build := func(data float32) *Scene {
		for i, q := range []Rect{{X: 10, Y: 10, W: 20, H: 20}, {X: 50, Y: 40, W: 20, H: 20}} {
			w := words[i*(InstanceHead+1):]
			for k, v := range []float32{q.X, q.Y, q.W, q.H, q.W, q.H, data} {
				w[k] = math.Float32bits(v)
			}
		}
		return &Scene{Width: 100, Height: 100, Words: words,
			Ops:     []Op{{Kind: OpEffect, Rect: Rect{X: 10, Y: 10, W: 60, H: 50}}},
			Effects: []EffectOp{{Effect: fx, Instances: words, InstanceWords: InstanceHead + 1}}}
	}
	d := Differ{Reach: 1}
	d.Diff(build(1))
	d.Remember(build(1))
	if damage, ok := d.Diff(build(1)); !ok || len(damage) != 0 {
		t.Fatalf("the same quads: damage %v, %v", damage, ok)
	}
	d.Remember(build(1))
	if damage, ok := d.Diff(build(2)); !ok || len(damage) != 1 || !image.Rect(10, 10, 70, 60).In(damage[0]) {
		t.Errorf("other data: damage %v, %v", damage, ok)
	}
}

// Invalidating the differ, or releasing it, makes the next Diff find that
// everything changed.
func TestDifferInvalidateRelease(t *testing.T) {
	build := func() *Scene {
		return &Scene{Width: 100, Height: 100, Ops: []Op{
			{Kind: OpFill, Rect: Rect{X: 10, Y: 10, W: 20, H: 20}, Color: Color{R: 255, A: 255}},
		}}
	}
	d := Differ{Reach: 1}
	d.Diff(build())
	d.Remember(build())
	if damage, ok := d.Diff(build()); !ok || len(damage) != 0 {
		t.Fatalf("the same scene twice: damage %v, %v", damage, ok)
	}
	d.Invalidate()
	if _, ok := d.Diff(build()); ok {
		t.Error("Invalidate left the last scene good")
	}
	d.Diff(build())
	d.Remember(build())
	d.Release()
	if _, ok := d.Diff(build()); ok {
		t.Error("Release left the last scene good")
	}
}

// Match says which of the last scene's ops the scene's ops stand for:
// those the scenes share, and none for what one has alone.
func TestDifferMatch(t *testing.T) {
	op := func(c uint8) Op {
		return Op{Kind: OpFill, Rect: Rect{X: 10, Y: 10, W: 20, H: 20}, Color: Color{R: c, A: 255}}
	}
	last := &Scene{Width: 100, Height: 100, Ops: []Op{op(1), op(2), op(3), op(4), op(5)}}
	next := &Scene{Width: 100, Height: 100, Ops: []Op{op(1), op(2), op(9), op(4), op(5)}}
	d := Differ{Reach: 1}
	d.Diff(last)
	d.Remember(last)
	if _, ok := d.Diff(next); !ok {
		t.Fatal("no damage found")
	}
	// Scenes of as many ops: each op stands for the one in its place.
	for j := range 5 {
		if i, ok := d.Match(j); !ok || i != j {
			t.Errorf("Match(%d) = (%d, %v)", j, i, ok)
		}
	}
	if i, ok := d.Match(5); ok || i != 0 {
		t.Errorf("Match past the end = (%d, %v)", i, ok)
	}

	// An op prepended: the shared tail stands for the same ops, the new
	// one for none.
	prepended := &Scene{Width: 100, Height: 100, Ops: []Op{op(9), op(1), op(2), op(3), op(4), op(5)}}
	d.Remember(last)
	if _, ok := d.Diff(prepended); !ok {
		t.Fatal("no damage found")
	}
	if _, ok := d.Match(0); ok {
		t.Error("the new op stands for one of the last scene's")
	}
	for j := 1; j < 6; j++ {
		if i, ok := d.Match(j); !ok || i != j-1 {
			t.Errorf("Match(%d) = (%d, %v), want (%d, true)", j, i, ok, j-1)
		}
	}
}

// Bounds says where each operation of the scene draws, within the clips
// around it, out to the renderer's reach.
func TestDifferBounds(t *testing.T) {
	s := &Scene{Width: 100, Height: 100, Ops: []Op{
		{Kind: OpFill, Rect: Rect{X: 10, Y: 10, W: 20, H: 20}, Color: Color{R: 255, A: 255}},
		{Kind: OpPushClip, Rect: Rect{X: 10, Y: 10, W: 40, H: 40}},
		{Kind: OpFill, Rect: Rect{X: 0, Y: 0, W: 100, H: 100}, Color: Color{G: 255, A: 255}},
		{Kind: OpPopClip},
	}}
	d := Differ{Reach: 2}
	d.Diff(s)
	bounds := d.Bounds()
	if len(bounds) != 4 {
		t.Fatalf("Bounds = %d rectangles", len(bounds))
	}
	if bounds[0] != image.Rect(8, 8, 32, 32) {
		t.Errorf("the fill's bounds = %v, want (8, 8, 32, 32)", bounds[0])
	}
	if bounds[1] != image.Rect(8, 8, 52, 52) {
		t.Errorf("the clip's bounds = %v, want (8, 8, 52, 52)", bounds[1])
	}
	if bounds[2] != image.Rect(8, 8, 52, 52) {
		t.Errorf("the clipped fill's bounds = %v, want (8, 8, 52, 52)", bounds[2])
	}
	if !bounds[3].Empty() {
		t.Errorf("the pop's bounds = %v, want none", bounds[3])
	}
}

// AddBackdrops grows damage to hold the backdrops of the effects it meets:
// an effect reads its backdrop whole, so what is redrawn around it must
// hold all of it.
func TestDifferAddBackdrops(t *testing.T) {
	fx := &Effect{Name: "glass", Backdrop: true}
	plain := &Effect{Name: "plain"}
	build := func(effects []EffectOp) *Scene {
		return &Scene{Width: 100, Height: 100, Ops: []Op{
			{Kind: OpFill, Rect: Rect{X: 0, Y: 0, W: 100, H: 100}, Color: Color{R: 255, A: 255}},
			{Kind: OpEffect, Rect: Rect{X: 40, Y: 40, W: 20, H: 20}, Start: 0, End: 1},
		}, Effects: effects}
	}
	s := build([]EffectOp{{Effect: fx, Blur: 1}})
	d := Differ{Reach: 1}
	d.Diff(s)

	// Damage overlapping the backdrop grows to hold it, at a blur of 1
	// four pixels around the effect.
	got := d.AddBackdrops(s, []image.Rectangle{image.Rect(48, 48, 52, 52)})
	if len(got) != 1 || !image.Rect(36, 36, 64, 64).In(got[0]) {
		t.Errorf("AddBackdrops = %v, want the backdrop's area", got)
	}
	// Damage apart from it stays as it is.
	if got := d.AddBackdrops(s, []image.Rectangle{image.Rect(0, 0, 10, 10)}); len(got) != 1 || got[0] != (image.Rect(0, 0, 10, 10)) {
		t.Errorf("AddBackdrops apart from the backdrop = %v", got)
	}
	// An effect that reads no backdrop adds nothing.
	s = build([]EffectOp{{Effect: plain}})
	d.Diff(s)
	if got := d.AddBackdrops(s, []image.Rectangle{image.Rect(48, 48, 52, 52)}); len(got) != 1 || got[0] != (image.Rect(48, 48, 52, 52)) {
		t.Errorf("AddBackdrops of a plain effect = %v", got)
	}
	// No effects, or no damage: nothing to add.
	if got := d.AddBackdrops(build(nil), []image.Rectangle{image.Rect(48, 48, 52, 52)}); len(got) != 1 {
		t.Errorf("AddBackdrops without effects = %v", got)
	}
	if got := d.AddBackdrops(s, nil); len(got) != 0 {
		t.Errorf("AddBackdrops without damage = %v", got)
	}
}

// TestOutsetEdges checks the box of pixels an op's edge reaches over.
func TestOutsetEdges(t *testing.T) {
	if r := outsetEdges(10.2, 10.2, 20.7, 20.7, 2); r != (image.Rect(8, 8, 23, 23)) {
		t.Errorf("outsetEdges = %v, want (8, 8, 23, 23)", r)
	}
	if r := outsetEdges(10.5, 10.5, 10.5, 10.5, 0); r != (image.Rect(10, 10, 11, 11)) {
		t.Errorf("outsetEdges of a point = %v, want (10, 10, 11, 11)", r)
	}
}

func TestDifferSameOpAndGlyphFields(t *testing.T) {
	// Guard against adding fields to Op or Glyph without updating Differ.same / sameGlyph.
	if got := reflect.TypeFor[Op]().NumField(); got != 26 {
		t.Fatalf("Op has %d fields, update Differ.same", got)
	}
	if got := reflect.TypeFor[Glyph]().NumField(); got != 15 {
		t.Fatalf("Glyph has %d fields, update sameGlyph", got)
	}
	img := NewImageRGBA(4, 4, make([]byte, 64))
	checkDiff := func(name string, a, b *Scene, wantDamage bool) {
		t.Helper()
		d := Differ{Reach: 1, Wide: true}
		d.Diff(a)
		d.Remember(a)
		damage, ok := d.Diff(b)
		if !ok {
			t.Fatalf("%s: Diff returned ok=false", name)
		}
		if (len(damage) > 0) != wantDamage {
			t.Errorf("%s: damage=%v, wantDamage=%v", name, damage, wantDamage)
		}
	}
	rect := Rect{X: 10, Y: 10, W: 20, H: 20}
	checkDiff("fill opacity",
		&Scene{Width: 100, Height: 100, Ops: []Op{{Kind: OpFill, Rect: rect, Color: Color{R: 255, A: 255}, Opacity: 0.5}}},
		&Scene{Width: 100, Height: 100, Ops: []Op{{Kind: OpFill, Rect: rect, Color: Color{R: 255, A: 255}, Opacity: 0.8}}},
		true)
	checkDiff("fill border dashed",
		&Scene{Width: 100, Height: 100, Ops: []Op{{Kind: OpFill, Rect: rect, Border: Uniform(1), BorderColor: Color{A: 255}}}},
		&Scene{Width: 100, Height: 100, Ops: []Op{{Kind: OpFill, Rect: rect, Border: Uniform(1), BorderColor: Color{A: 255}, Dashed: true}}},
		true)
	checkDiff("fill borderPaint without border",
		&Scene{Width: 100, Height: 100, Ops: []Op{{Kind: OpFill, Rect: rect, Paint: PaintLinear, Color: Color{R: 255, A: 255}, Color2: Color{B: 255, A: 255}, Gradient: [4]float32{10, 10, 30, 10}}}},
		&Scene{Width: 100, Height: 100, Ops: []Op{{Kind: OpFill, Rect: rect, Paint: PaintLinear, Color: Color{R: 255, A: 255}, Color2: Color{B: 255, A: 255}, Gradient: [4]float32{10, 10, 30, 10}, BorderPaint: true}}},
		true)
	checkDiff("shadow blur",
		&Scene{Width: 100, Height: 100, Ops: []Op{{Kind: OpShadow, Rect: rect, Cast: rect, Color: Color{A: 128}, Blur: 4}}},
		&Scene{Width: 100, Height: 100, Ops: []Op{{Kind: OpShadow, Rect: rect, Cast: rect, Color: Color{A: 128}, Blur: 8}}},
		true)
	checkDiff("image pixelated",
		&Scene{Width: 100, Height: 100, Images: []*Image{img}, Ops: []Op{{Kind: OpImage, Rect: rect, ImageIdx: 1, Src: Rect{W: 4, H: 4}}}},
		&Scene{Width: 100, Height: 100, Images: []*Image{img}, Ops: []Op{{Kind: OpImage, Rect: rect, ImageIdx: 1, Src: Rect{W: 4, H: 4}, Pixelated: true}}},
		true)
	checkDiff("hole opacity",
		&Scene{Width: 100, Height: 100, Ops: []Op{{Kind: OpHole, Rect: rect, Opacity: 0.5}}},
		&Scene{Width: 100, Height: 100, Ops: []Op{{Kind: OpHole, Rect: rect, Opacity: 1}}},
		true)
	checkDiff("glyph thin flag",
		&Scene{Width: 100, Height: 100, Glyphs: []Glyph{{X: 10, Y: 10, W: 8, H: 12, UW: 8, VH: 12, Color: Color{A: 255}}}, Ops: []Op{{Kind: OpGlyphs, Start: 0, End: 1}}},
		&Scene{Width: 100, Height: 100, Glyphs: []Glyph{{X: 10, Y: 10, W: 8, H: 12, UW: 8, VH: 12, Color: Color{A: 255}, Thin: true}}, Ops: []Op{{Kind: OpGlyphs, Start: 0, End: 1}}},
		true)
	checkDiff("glyph identical",
		&Scene{Width: 100, Height: 100, Glyphs: []Glyph{{X: 10, Y: 10, W: 8, H: 12, UW: 8, VH: 12, Color: Color{A: 255}}}, Ops: []Op{{Kind: OpGlyphs, Start: 0, End: 1}}},
		&Scene{Width: 100, Height: 100, Glyphs: []Glyph{{X: 10, Y: 10, W: 8, H: 12, UW: 8, VH: 12, Color: Color{A: 255}}}, Ops: []Op{{Kind: OpGlyphs, Start: 0, End: 1}}},
		false)
	// A zero-sized glyph positioned inside a changed atlas region does not overlap it.
	atlas := NewAtlas(1, 32, 32)
	emptyGlyphScene := func() *Scene {
		return &Scene{
			Width:     100,
			Height:    100,
			MaskAtlas: atlas,
			Glyphs:    []Glyph{{X: 10, Y: 10, W: 8, H: 12, U: 4, V: 4, UW: 0, VH: 0, Color: Color{A: 255}}},
			Ops:       []Op{{Kind: OpGlyphs, Start: 0, End: 1}},
		}
	}
	d := Differ{Reach: 1}
	s0 := emptyGlyphScene()
	d.Diff(s0)
	d.Remember(s0)
	atlas.Put(0, 0, 16, 16, make([]byte, 16*16), 16)
	if damage, ok := d.Diff(emptyGlyphScene()); !ok || len(damage) != 0 {
		t.Errorf("zero-sized glyph inside changed atlas rect: damage=%v, ok=%v, want no damage", damage, ok)
	}
}

// TestDifferKeptReshapedMovesIntoClip verifies that kept non-clip ops carry
// their reshaped bit across frames even when they were unclipped on the frame
// they were first measured, then kept inside a rounded clip on a later frame.
func TestDifferKeptReshapedMovesIntoClip(t *testing.T) {
	atlas := NewAtlas(1, 32, 32)
	rot := Rotation(15)
	glyphOp := Op{Kind: OpGlyphs, Start: 0, End: 1}
	glyph := Glyph{X: 40, Y: 40, W: 10, H: 10, UW: 10, VH: 10, Color: Color{A: 255}, TransformIdx: 1}
	fillOp := Op{Kind: OpFill, Rect: Rect{X: 40, Y: 40, W: 20, H: 20}, Color: Color{R: 255, A: 255}, Transform: rot}
	clip := Op{Kind: OpPushClip, Rect: Rect{X: 10, Y: 10, W: 150, H: 150}, Radii: Uniform(8)}

	for _, tc := range []struct {
		name string
		op   Op
	}{{"fill", fillOp}, {"glyphs", glyphOp}} {
		t.Run(tc.name, func(t *testing.T) {
			s1 := &Scene{Width: 200, Height: 200, Frame: 1, MaskAtlas: atlas, Glyphs: []Glyph{glyph}, GlyphTransforms: []Affine{rot}, Ops: []Op{tc.op}}
			s2 := &Scene{Width: 200, Height: 200, Frame: 2, KeptFrom: 1, MaskAtlas: atlas, Glyphs: []Glyph{glyph}, GlyphTransforms: []Affine{rot},
				Ops:  []Op{clip, tc.op, {Kind: OpPopClip}},
				Kept: []KeptRun{{At: 1, From: 0, N: 1}}}
			s3 := &Scene{Width: 200, Height: 200, Frame: 3, KeptFrom: 2, MaskAtlas: atlas, Glyphs: []Glyph{glyph}, GlyphTransforms: []Affine{rot},
				Ops:  []Op{clip, {Kind: OpPopClip}},
				Kept: []KeptRun{{At: 0, From: 0, N: 1}}}

			// Kept path
			dk := Differ{Reach: 2}
			dk.Diff(s1)
			dk.Remember(s1)
			dk.Diff(s2)
			if !dk.ByKept() {
				t.Fatal("expected kept mode on frame 2")
			}
			dk.Remember(s2)
			got, ok := dk.Diff(s3)
			if !ok {
				t.Fatal("kept Diff returned ok=false")
			}

			// Cold (non-kept) reference path
			dc := Differ{Reach: 2}
			s2Cold := *s2
			s2Cold.Frame, s2Cold.KeptFrom, s2Cold.Kept = 0, 0, nil
			s3Cold := *s3
			s3Cold.Frame, s3Cold.KeptFrom, s3Cold.Kept = 0, 0, nil
			dc.Diff(&s2Cold)
			dc.Remember(&s2Cold)
			want, ok := dc.Diff(&s3Cold)
			if !ok {
				t.Fatal("cold Diff returned ok=false")
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("damage = %v, want %v (clip enclosing reshaped kept op must match cold diff)", got, want)
			}
		})
	}
}
