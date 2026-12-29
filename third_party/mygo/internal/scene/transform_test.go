package scene

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestAffineCompositionInverseAndSingular(t *testing.T) {
	m := Translation(30, 20).Mul(Rotation(90)).Mul(Scaling(2, -3))
	x, y := m.Point(4, 5)
	if math.Abs(float64(x-45)) > 1e-4 || math.Abs(float64(y-28)) > 1e-4 {
		t.Fatalf("composed point %v,%v", x, y)
	}
	i, ok := m.Inverse()
	if !ok {
		t.Fatal("invertible matrix rejected")
	}
	x, y = i.Point(x, y)
	if math.Abs(float64(x-4)) > 1e-4 || math.Abs(float64(y-5)) > 1e-4 {
		t.Fatalf("inverse point %v,%v", x, y)
	}
	if _, ok := Scaling(0, 1).Inverse(); ok {
		t.Fatal("singular matrix inverted")
	}
	b := m.Bounds(Rect{W: 4, H: 5})
	if math.Abs(float64(b.W-15)) > 1e-4 || math.Abs(float64(b.H-8)) > 1e-4 {
		t.Fatalf("bounds %v", b)
	}
	if (Affine{}).Mul(m) != m || m.Mul(Affine{}) != m {
		t.Fatal("zero value is not identity")
	}
}

// Bounds and Mul of maps that only move or scale take shortcuts: they
// must give what the corners and the general product give.
func TestAffineShortcutsMatch(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	v := func() float32 {
		switch r.IntN(4) {
		case 0:
			return 0
		case 1:
			return float32(r.IntN(200) - 100)
		}
		return (r.Float32() - 0.5) * 2000
	}
	for range 100000 {
		m := Matrix(1, 0, 0, 1, v(), v())
		if r.IntN(2) == 0 {
			m = Matrix(v()/100, 0, 0, v()/100, v(), v())
		}
		n := Translation(v(), v())
		rect := Rect{v(), v(), v(), v()}
		got, want := m.Bounds(rect), cornerBounds(m, rect)
		if got != want {
			t.Fatalf("%v.Bounds(%v) = %v, corners give %v", m, rect, got, want)
		}
		if m.moves() && n.Set {
			want := Matrix(m.A*n.A+m.C*n.B, m.B*n.A+m.D*n.B, m.A*n.C+m.C*n.D, m.B*n.C+m.D*n.D,
				m.A*n.X+m.C*n.Y+m.X, m.B*n.X+m.D*n.Y+m.Y)
			if got := m.Mul(n); got != want {
				t.Fatalf("%v.Mul(%v) = %v, want %v", m, n, got, want)
			}
		}
	}
}

// cornerBounds is Bounds from the corners, for maps without perspective.
func cornerBounds(m Affine, r Rect) Rect {
	if !m.Set {
		return r
	}
	corners := [4][2]float32{{r.X, r.Y}, {r.X + r.W, r.Y}, {r.X, r.Y + r.H}, {r.X + r.W, r.Y + r.H}}
	x0, y0 := m.Point(r.X, r.Y)
	x1, y1 := x0, y0
	for _, p := range corners[1:] {
		x, y := m.Point(p[0], p[1])
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

func TestMovedClip(t *testing.T) {
	r := Rect{X: 10, Y: 20, W: 100, H: 50}
	if got, m := MovedClip(r, Translation(5, -8)); got != (Rect{X: 15, Y: 12, W: 100, H: 50}) || m.Set {
		t.Errorf("moved: %v, left %v", got, m)
	}
	if got, m := MovedClip(r, Affine{}); got != r || m.Set {
		t.Errorf("untransformed: %v, left %v", got, m)
	}
	for _, m := range []Affine{Scaling(2, 2), Rotation(10), Translation(5, 5).Mul(Scaling(1.5, 1))} {
		if got, left := MovedClip(r, m); got != r || left != m {
			t.Errorf("%v: %v, left %v, want the clip as it was", m, got, left)
		}
	}
}

// TestScaledClipFolds checks that a clip nothing masks, scaled along its
// axes and moved, is the rectangle of the frame it is mapped to, its
// corners scaled with it, and that the transforms a rectangle with
// corners cannot take stay with the clip (#3340).
func TestScaledClipFolds(t *testing.T) {
	r4 := func(v float32) [4]float32 { return [4]float32{v, v, v, v} }
	card := Rect{X: 10, Y: 20, W: 100, H: 50}
	// A card scaled around its corner, as an animation shrinks it.
	m := Translation(10, 20).Mul(Scaling(0.75, 0.75)).Mul(Translation(-10, -20))
	o := MovedClipOp(&Op{Kind: OpPushClip, Rect: card, Radii: r4(12), Continuous: true, Transform: m})
	if o.Transform.Set || o.Rect != m.Bounds(card) || o.Rect != (Rect{X: 10, Y: 20, W: 75, H: 37.5}) || o.Radii != r4(9) || !o.Continuous {
		t.Errorf("a rounded clip scaled uniformly: %+v", o)
	}
	// A square one scaled along one axis only, as an overscroll stretches.
	o = MovedClipOp(&Op{Kind: OpPushClip, Rect: card, Transform: Translation(3, 4).Mul(Scaling(1, 1.25))})
	if o.Transform.Set || o.Rect != (Rect{X: 13, Y: 29, W: 100, H: 62.5}) {
		t.Errorf("a square clip stretched: %+v", o)
	}
	for _, c := range []struct {
		name string
		op   Op
	}{
		{"rounded, stretched", Op{Rect: card, Radii: [4]float32{0, 0, 4, 0}, Transform: Scaling(1, 1.25)}},
		{"flipped", Op{Rect: card, Transform: Scaling(-1, 1)}},
		{"turned", Op{Rect: card, Transform: Rotation(180)}},
		{"skewed", Op{Rect: card, Transform: Matrix(1, 0, 0.2, 1, 0, 0)}},
		{"in perspective", Op{Rect: card, Transform: Projective(0.5, 0, 0, 0.5, 0, 0, 0.001, 0)}},
		{"masked by a gradient", Op{Rect: card, Transform: Scaling(2, 2), Paint: PaintRadial}},
		{"masked by an image", Op{Rect: card, Transform: Scaling(2, 2), ImageIdx: 1}},
	} {
		c.op.Kind = OpPushClip
		if o := MovedClipOp(&c.op); o.Rect != c.op.Rect || o.Radii != c.op.Radii || o.Transform != c.op.Transform {
			t.Errorf("%s: %+v, want the clip as it was", c.name, o)
		}
	}
	// A clip folded reshapes none around it; one not folded does.
	s := &Scene{}
	if Reshaped(s, &Op{Kind: OpPushClip, Rect: card, Radii: r4(12), Transform: m}) {
		t.Error("a clip scaled uniformly reshapes those around it")
	}
	if !Reshaped(s, &Op{Kind: OpPushClip, Rect: card, Radii: r4(12), Transform: Scaling(1, 2)}) {
		t.Error("a rounded clip stretched reshapes none around it")
	}
	if !Reshaped(s, &Op{Kind: OpFill, Rect: card, Transform: m}) {
		t.Error("a fill scaled reshapes none around it")
	}
}

// A plane turned in perspective around a point far from its origin can
// have the origin behind the viewer, past the horizon, while what is
// drawn around that point is in front (#1406). Moving the turn there
// keeps the sign of the divisor: what is in front stays in front, under
// the map and under its inverse, and its bounds are its own.
func TestAffineKeepsWhatIsInFront(t *testing.T) {
	// Turned 75 degrees about the horizontal axis, its top toward the
	// viewer, seen from 600: w = 1 + y·sin(75°)/600 around the turn's own
	// origin, which (62, 650) moves to (0, 0) and back.
	s, c := math.Sincos(-75 * math.Pi / 180)
	turn := Projective(1, 0, 0, float32(c), 0, 0, 0, float32(-s/600))
	m := Translation(62, 650).Mul(turn).Mul(Translation(-62, -650))
	if !m.Behind || m.W(0, 0) >= 0 {
		t.Fatalf("the origin, behind the viewer, has w %v (%+v)", m.W(0, 0), m)
	}
	card := Rect{X: 24, Y: 612, W: 76, H: 76}
	for _, p := range [][2]float32{{24, 612}, {100, 612}, {24, 688}, {100, 688}, {62, 650}} {
		if w := m.W(p[0], p[1]); w <= 0 {
			t.Errorf("(%v, %v) of the card is behind the viewer: w %v", p[0], p[1], w)
		}
		// Where it shows: as the turn has it around its own origin.
		x, y := m.Point(p[0], p[1])
		wx, wy := turn.Point(p[0]-62, p[1]-650)
		if math.Abs(float64(x-wx-62)) > 1e-3 || math.Abs(float64(y-wy-650)) > 1e-3 {
			t.Errorf("(%v, %v) shows at %v, %v, not %v, %v", p[0], p[1], x, y, wx+62, wy+650)
		}
	}
	if b := m.Bounds(card); b.W > 2*card.W || b.H > card.H || b.X < card.X-card.W || b.Y < card.Y {
		t.Errorf("the card shows within %+v", b)
	}
	inv, ok := m.Inverse()
	if !ok {
		t.Fatal("no inverse")
	}
	x, y := m.Point(80, 640)
	if w := inv.W(x, y); w <= 0 {
		t.Errorf("the inverse puts what the card shows behind the viewer: w %v", w)
	}
	if lx, ly := inv.Point(x, y); math.Abs(float64(lx-80)) > 1e-2 || math.Abs(float64(ly-640)) > 1e-2 {
		t.Errorf("there and back, (80, 640) is %v, %v", lx, ly)
	}
	// Composed with more, the sign holds: scaled, and in pixels.
	if p := Scaling(2, 2).Mul(m); !p.Behind || p.W(62, 650) <= 0 {
		t.Errorf("scaled, the card's center has w %v", p.W(62, 650))
	}
	if p := m.Pixels(2); !p.Behind || p.W(124, 1300) <= 0 {
		t.Errorf("in pixels, the card's center has w %v", p.W(124, 1300))
	}
	// Moved back to its own origin, the origin is in front again.
	if back := Translation(-62, -650).Mul(m).Mul(Translation(62, 650)); back.Behind || math.Abs(float64(back.H-turn.H)) > 1e-6 {
		t.Errorf("moved back, %+v, not %+v", back, turn)
	}
	// All of a plane behind the viewer, w = -1 everywhere: nothing shows.
	near := Projective(1, 0, 0, 1, 0, 0, 0, 0.001)
	if p := near.Mul(Projective(1, 0, 0, 1, 0, -2000, 0, -0.001)); p != singular {
		t.Errorf("all behind the viewer, %+v", p)
	}
}

// Reshaped tells drawing a transform only moves from drawing it scales or
// turns, its own transform or its glyphs', as of an effect masked by
// glyphs, which draws them with their transforms too.
func TestReshaped(t *testing.T) {
	s := &Scene{
		Glyphs:          []Glyph{{W: 8, H: 12}, {W: 8, H: 12, TransformIdx: 1}, {W: 8, H: 12, TransformIdx: 2}},
		GlyphTransforms: []Affine{Rotation(3), Translation(0.5, 0.25)},
		Effects:         []EffectOp{{Glyphs: [2]int32{0, 1}}, {Glyphs: [2]int32{1, 2}}, {Glyphs: [2]int32{2, 3}}},
	}
	for _, c := range []struct {
		name string
		op   Op
		want bool
	}{
		{"fill moved", Op{Kind: OpFill, Transform: Translation(0, -1.27)}, false},
		{"fill turned", Op{Kind: OpFill, Transform: Rotation(3)}, true},
		{"fill scaled", Op{Kind: OpFill, Transform: Matrix(2, 0, 0, 2, 0, 0)}, true},
		{"glyphs moved", Op{Kind: OpGlyphs, Start: 0, End: 1, Transform: Translation(0, -2.54)}, false},
		{"glyph moved", Op{Kind: OpGlyphs, Start: 2, End: 3}, false},
		{"glyph turned", Op{Kind: OpGlyphs, Start: 0, End: 2, Transform: Translation(0, -2.54)}, true},
		{"effect moved", Op{Kind: OpEffect, Start: 0, Transform: Translation(0.5, 0)}, false},
		{"effect's glyph moved", Op{Kind: OpEffect, Start: 2, Transform: Translation(0.5, 0)}, false},
		{"effect's glyph turned", Op{Kind: OpEffect, Start: 1, Transform: Translation(0.5, 0)}, true},
	} {
		if got := Reshaped(s, &c.op); got != c.want {
			t.Errorf("%s: Reshaped %v, want %v", c.name, got, c.want)
		}
	}
}

// TestAffineVectorAt checks how far a map moves a vector: as the linear
// part of an affine map, and as the difference of two points of a
// projective one.
func TestAffineVectorAt(t *testing.T) {
	if x, y := (Affine{}).VectorAt(0, 0, 3, 4); x != 3 || y != 4 {
		t.Errorf("VectorAt of nothing = (%v, %v)", x, y)
	}
	// An affine map's vector ignores its translation.
	if x, y := Translation(10, 20).Mul(Scaling(2, 3)).VectorAt(5, 5, 3, 4); x != 6 || y != 12 {
		t.Errorf("VectorAt of an affine map = (%v, %v), want (6, 12)", x, y)
	}
	// A projective one moves each vector by where it lands.
	m := Projective(1, 0, 0, 1, 0, 0, 0.5, 0)
	x, y := m.VectorAt(0, 0, 1, 0)
	if math.Abs(float64(x-2.0/3)) > 1e-4 || y != 0 {
		t.Errorf("VectorAt of a projective map = (%v, %v), want (0.667, 0)", x, y)
	}
}

// TestClipShapeOf checks what a clip op becomes: its rectangle as MovedClip
// moves it, its gradient and stops, and its image mask.
func TestClipShapeOf(t *testing.T) {
	stops := []Stop{{Color{10, 0, 0, 255}, 0.1}, {Color{20, 0, 0, 255}, 0.5}, {Color{30, 0, 0, 255}, 0.9}}

	// A plain clip.
	op := &Op{Kind: OpPushClip, Rect: Rect{X: 1, Y: 2, W: 10, H: 10}}
	if c := ClipShapeOf(op, stops, nil); c.Rect != op.Rect || c.Paint != PaintSolid || c.Masks() || len(c.Stops) != 0 {
		t.Errorf("ClipShapeOf of a plain clip = %+v", c)
	}

	// A transform that only moves the clip moves its rectangle.
	op = &Op{Kind: OpPushClip, Rect: Rect{X: 0, Y: 0, W: 10, H: 10}, Transform: Translation(5, 7)}
	if c := ClipShapeOf(op, stops, nil); c.Rect != (Rect{X: 5, Y: 7, W: 10, H: 10}) || c.Transform.Set {
		t.Errorf("ClipShapeOf of a moved clip = %+v", c)
	}
	// One that scales it is folded into its rectangle (MovedClipOp).
	op = &Op{Kind: OpPushClip, Rect: Rect{X: 0, Y: 0, W: 10, H: 10}, Transform: Scaling(2, 2)}
	if c := ClipShapeOf(op, stops, nil); c.Rect != (Rect{W: 20, H: 20}) || c.Transform.Set {
		t.Errorf("ClipShapeOf of a scaled clip = %+v", c)
	}
	// Unless a gradient masks it: that stays with the clip.
	op = &Op{Kind: OpPushClip, Rect: Rect{X: 0, Y: 0, W: 10, H: 10}, Transform: Scaling(2, 2), Paint: PaintLinear}
	if c := ClipShapeOf(op, stops, nil); c.Rect != op.Rect || !c.Transform.Set {
		t.Errorf("ClipShapeOf of a scaled gradient clip = %+v", c)
	}

	// A gradient of stops takes its part of the scene's stops.
	op = &Op{Kind: OpPushClip, Rect: Rect{X: 0, Y: 0, W: 10, H: 10},
		Paint: PaintLinearStops, Color: Color{1, 2, 3, 255}, Color2: Color{4, 5, 6, 255}, Stops: [2]int32{1, 3}}
	c := ClipShapeOf(op, stops, nil)
	if c.Paint != PaintLinearStops || c.Color != op.Color || c.Color2 != op.Color2 || len(c.Stops) != 2 ||
		c.Stops[0].At != 0.5 || c.Stops[1].At != 0.9 {
		t.Errorf("ClipShapeOf of a gradient = %+v", c)
	}
	// A range past the stops, or backwards, masks nothing.
	op.Stops = [2]int32{1, 100}
	if c := ClipShapeOf(op, stops, nil); len(c.Stops) != 0 {
		t.Errorf("ClipShapeOf of stops past the end = %+v", c)
	}
	op.Stops = [2]int32{2, 1}
	if c := ClipShapeOf(op, stops, nil); len(c.Stops) != 0 {
		t.Errorf("ClipShapeOf of backwards stops = %+v", c)
	}

	// An image masks the clip as it was.
	img := &Image{}
	op = &Op{Kind: OpPushClip, Rect: Rect{X: 0, Y: 0, W: 10, H: 10}, ImageIdx: 1, Src: Rect{X: 1, Y: 2, W: 3, H: 4}}
	if c := ClipShapeOf(op, nil, []*Image{img}); c.Mask != img || c.MaskSrc != op.Src || !c.Masks() {
		t.Errorf("ClipShapeOf of a masked clip = %+v", c)
	}
}

// TestClipShapeSame checks what makes two clips the same: every field,
// the stops by what they hold.
func TestClipShapeSame(t *testing.T) {
	base := ClipShape{
		Rect: Rect{X: 1, Y: 2, W: 3, H: 4}, Radii: [4]float32{1, 2, 3, 4},
		Transform: Translation(5, 6), Continuous: true,
		Paint: PaintLinearStops, Gradient: [4]float32{1, 2, 3, 4},
		Color: Color{1, 2, 3, 255}, Color2: Color{4, 5, 6, 255},
		Stops: []Stop{{Color{7, 8, 9, 255}, 0.5}},
	}
	same := base
	same.Stops = append([]Stop(nil), base.Stops...)
	if !base.Same(&same) {
		t.Error("the same clip is not the same")
	}
	// Each field apart makes it another.
	for name, mutate := range map[string]func(*ClipShape){
		"rect":       func(c *ClipShape) { c.Rect.X++ },
		"radii":      func(c *ClipShape) { c.Radii[0]++ },
		"transform":  func(c *ClipShape) { c.Transform = Scaling(2, 2) },
		"continuous": func(c *ClipShape) { c.Continuous = false },
		"paint":      func(c *ClipShape) { c.Paint = PaintSolid },
		"gradient":   func(c *ClipShape) { c.Gradient[0]++ },
		"color":      func(c *ClipShape) { c.Color.R++ },
		"color2":     func(c *ClipShape) { c.Color2.R++ },
		"stops":      func(c *ClipShape) { c.Stops[0].At = 0.6 },
		"mask":       func(c *ClipShape) { c.Mask = &Image{} },
	} {
		c := base
		c.Stops = append([]Stop(nil), base.Stops...)
		mutate(&c)
		if base.Same(&c) {
			t.Errorf("a clip with another %s is the same", name)
		}
	}
}
