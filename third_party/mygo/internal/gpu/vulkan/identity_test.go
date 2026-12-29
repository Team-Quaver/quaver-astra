//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"bytes"
	"fmt"
	"math"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

func init() {
	// Tests compare the specialized pipelines with the general ones, so
	// frames make the pipelines they need first (TestFramesBeforeThePipelines
	// tests the other way).
	syncPipelines = true
}

// renderRaw draws s whole into a target of BGRA8 or, when wide, float16,
// and returns its bytes as the GPU keeps them.
func renderRaw(t testing.TB, o *Offscreen, s *scene.Scene, wide bool) []byte {
	t.Helper()
	if o.SetWide(wide) != wide {
		t.Fatal("no float16 target")
	}
	o.Partial = false
	return render(t, o, s)
}

// wideOffscreen reports whether o draws float16 targets, logging why not.
func wideOffscreen(t testing.TB, o *Offscreen) bool {
	if !o.r.canWide() {
		t.Log("no float16 target")
		return false
	}
	return true
}

func differing(a, b []byte) (n int) {
	for i := range a {
		if a[i] != b[i] {
			n++
		}
	}
	return n
}

// half converts an IEEE half-precision float.
func half(h uint16) float32 {
	sign := float32(1)
	if h&0x8000 != 0 {
		sign = -1
	}
	e, m := int(h>>10)&0x1f, float32(h&0x3ff)
	switch e {
	case 0:
		return sign * m / 1024 / 16384
	case 31:
		return sign * float32(math.Inf(1))
	}
	return sign * (1 + m/1024) * float32(math.Pow(2, float64(e-15)))
}

// identityCases are the scenes of the identity tests of changes to how
// scenes are drawn, as Metal's.
func identityCases() []gputest.CullCase {
	cases := []gputest.CullCase{{Name: "opaque scene", Scene: gputest.OpaqueScene(900, 700)},
		{Name: "window opaque scene", Scene: gputest.OpaqueScene(3456, 2000)},
		{Name: "odd opaque scene", Scene: gputest.OpaqueScene(2049, 1031)},
		{Name: "window fills", Scene: gputest.FillScene(3456, 2000)}, {Name: "odd window fills", Scene: gputest.FillScene(2049, 1031)},
		{Name: "reference scene", Scene: gputest.Scene()}, {Name: "transformed scene", Scene: gputest.TransformedScene()},
		{Name: "perspective scene", Scene: gputest.PerspectiveScene()}, {Name: "axis clip scene", Scene: gputest.AxisClipScene()},
		{Name: "continuous scene", Scene: gputest.ContinuousScene()},
		{Name: "canvas scene", Scene: gputest.CanvasScene()}}
	cases = append(cases, gputest.CullCases()...)
	for _, c := range gputest.RingCases() {
		cases = append(cases, gputest.CullCase{Name: "ring " + c.Name, Scene: c.Scene})
	}
	for i, c := range gputest.ShadowCases() {
		cases = append(cases, gputest.CullCase{Name: fmt.Sprint("shadow case ", i), Scene: gputest.ShadowPanelScene(c)})
	}
	cases = append(cases, gputest.CullCase{Name: "wide colors", Scene: gputest.WideScene()})
	for _, c := range gputest.MaskedCases() {
		cases = append(cases, gputest.CullCase{Name: c.Name, Scene: c.Scene})
	}
	// Every case again with a transformed op in front, which gives rounded
	// clips masks.
	n := len(cases)
	for _, c := range cases[:n] {
		cases = append(cases, gputest.CullCase{Name: c.Name + " (transformed scene)", Scene: gputest.Transformed(c.Scene)})
	}
	return cases
}

// TestMoreScenesDrawAsTheCPURenderer draws the scenes of the other parity
// tests: translated, canvases, video and a frame of a moving transform.
func TestMoreScenesDrawAsTheCPURenderer(t *testing.T) {
	o := offscreen(t)
	for frame := range 3 {
		s := gputest.TransformedScene()
		if frame == 2 {
			s.Ops[0].Transform = scene.Translation(40, 40)
		}
		gputest.Compare(t, "vulkan-affine", render(t, o, s), s.Width*4, s)
	}
	for i, s := range gputest.TranslatedScenes() {
		gputest.Compare(t, "vulkan-translated"+[]string{"", "-between-pixels"}[i], render(t, o, s), s.Width*4, s)
	}
	s := gputest.BoxesScene(400, 300, 60, true)
	moved := render(t, o, s)
	if !bytes.Equal(moved, render(t, o, gputest.BoxesScene(400, 300, 60, false))) {
		t.Error("translated boxes draw other pixels than boxes in their places")
	}
	gputest.Compare(t, "vulkan-translated-boxes", moved, s.Width*4, s)
}

// Canvases draw into images as the CPU renderer draws them into pixels,
// once each: the second frame draws none anew, and shows them the same.
func TestCanvases(t *testing.T) {
	o := offscreen(t)
	s := gputest.CanvasScene()
	for frame := range 2 {
		gputest.Compare(t, "vulkan-canvas", render(t, o, s), s.Width*4, s)
		if frame == 0 {
			s.Canvases = nil // drawn: only shown from now on
		}
	}
	if len(o.r.canvases) != 3 {
		t.Errorf("%d canvas images, want 3", len(o.r.canvases))
	}
}

// A canvas that keeps the bitmaps of its glyphs draws them from its own
// atlases, in the frame that draws it, one that shows it and one that
// draws it anew.
func TestOwnedCanvas(t *testing.T) {
	o := offscreen(t)
	for _, color := range []bool{true, false} {
		s := gputest.OwnedCanvasScene(color)
		for frame := range gputest.OwnedCanvasFrames {
			gputest.Compare(t, "vulkan-owned-canvas", render(t, o, s), s.Width*4, s)
			gputest.OwnedCanvasNext(s, frame)
		}
	}
}

// A transient canvas's image stays while frames draw it, and goes once
// they stop; another canvas's stays until it is collected.
func TestTransientCanvas(t *testing.T) {
	o := offscreen(t)
	layer, kept := scene.NewCanvas(64, 64), scene.NewCanvas(64, 64)
	layer.Transient = true
	s := &scene.Scene{Width: 64, Height: 64}
	s.Canvases = []*scene.Image{layer, kept}
	render(t, o, s)
	r := o.r
	r.sweep()
	if r.canvases[layer.ID()] == nil || r.canvases[kept.ID()] == nil {
		t.Fatal("a sweep after the frame that drew them freed a canvas's image")
	}
	r.frame++ // a frame that draws neither
	r.sweep()
	if r.canvases[layer.ID()] != nil || r.canvases[kept.ID()] == nil {
		t.Errorf("transient canvas kept %v, other kept %v", r.canvases[layer.ID()] != nil, r.canvases[kept.ID()] != nil)
	}
	runtime.KeepAlive(layer)
	runtime.KeepAlive(kept)
}

// TestDrawsVideoAsTheCPURenderer draws frames of video in NV12 from their
// planes, which the shader converts as the CPU renderer does.
func TestDrawsVideoAsTheCPURenderer(t *testing.T) {
	o := offscreen(t)
	s := gputest.VideoScene()
	for range 2 {
		for i := range s.Ops {
			s.ImageOf(&s.Ops[i]).Changed()
		}
		gputest.Compare(t, "vulkan-video", render(t, o, s), s.Width*4, s)
	}
	for i := range s.Ops {
		if tex := o.r.images[s.ImageOf(&s.Ops[i]).ID()]; tex == nil || tex.chroma == nil {
			t.Fatal("a frame of video drew from RGBA, not its planes")
		}
	}
}

// TestWideColors draws colors beyond sRGB into a float16 target, which
// keeps them, and into a BGRA8 one, which draws their sRGB colors.
func TestWideColors(t *testing.T) {
	o := offscreen(t)
	if !wideOffscreen(t, o) {
		t.Skip()
	}
	s := &scene.Scene{}
	s.Reset(32, 16, scene.Color{})
	green, red := [4]float32{-0.25, 1.1, -0.1, 1}, [4]float32{1.15, -0.2, -0.1, 1}
	s.Wide = []scene.WideColors{{Color: green, Set: scene.WideColor}, {Color: green, Color2: red, Set: scene.WideColor | scene.WideColor2}}
	srgbGreen, srgbRed := scene.Color{G: 255, A: 255}, scene.Color{R: 255, A: 255}
	s.Ops = append(s.Ops,
		scene.Op{Kind: scene.OpFill, Rect: scene.Rect{W: 32, H: 8}, Color: srgbGreen, Wide: 1},
		scene.Op{Kind: scene.OpFill, Rect: scene.Rect{Y: 8, W: 32, H: 8}, Paint: scene.PaintOklab, Gradient: [4]float32{0, 0, 32, 0},
			Color: srgbGreen, Color2: srgbRed, Wide: 2})
	for i := range s.Ops {
		s.Ops[i].Transform = scene.Scaling(1.1, 1)
	}
	raw := renderRaw(t, o, s, true)
	at := func(x, y int) (c [4]float32) {
		for i := range c {
			k := ((y*s.Width+x)*4 + i) * 2
			c[i] = half(uint16(raw[k]) | uint16(raw[k+1])<<8)
		}
		return c
	}
	for i, want := range green {
		if d := at(4, 2)[i] - want; d > 0.01 || d < -0.01 {
			t.Errorf("solid wide color: component %d is %v, want %v", i, at(4, 2)[i], want)
		}
	}
	if m := at(16, 12); !(m[0] < 0 || m[0] > 1 || m[1] < 0 || m[1] > 1 || m[2] < 0 || m[2] > 1) {
		t.Errorf("gradient midpoint %v is inside sRGB", m)
	}
	pix := renderRaw(t, o, s, false)
	if p := pix[(2*s.Width+4)*4:][:4]; p[0] != 0 || p[1] != 255 || p[2] != 0 || p[3] != 255 {
		t.Errorf("BGRA8 target: %v, want the sRGB green", p)
	}
}

// TestCullDrawsTheSamePixels draws scenes with the ops that later opaque
// fills cover left out and with all of them, and requires the same bytes,
// and the CPU renderer's pixels.
func TestCullDrawsTheSamePixels(t *testing.T) {
	o := offscreen(t)
	b := &o.r.b
	defer func() { b.NoCull = false }()
	cases := append(gputest.CullCases(), gputest.CullCase{Name: "reference scene", Scene: gputest.Scene(), Culled: -1})
	for _, wide := range []bool{false, true} {
		if wide && !wideOffscreen(t, o) {
			continue
		}
		for _, c := range cases {
			b.NoCull = false
			culled := renderRaw(t, o, c.Scene, wide)
			n, instances := b.Culled, len(b.Instances)
			b.NoCull = true
			whole := renderRaw(t, o, c.Scene, wide)
			if c.Culled >= 0 && n != c.Culled {
				t.Errorf("%s wide=%v: %d ops left out, want %d", c.Name, wide, n, c.Culled)
			}
			if n > 0 && instances >= len(b.Instances) {
				t.Errorf("%s wide=%v: %d instances with the cull, %d without", c.Name, wide, instances, len(b.Instances))
			}
			if d := differing(culled, whole); d != 0 {
				t.Errorf("%s wide=%v: %d bytes differ between culled and whole", c.Name, wide, d)
			}
			if !wide {
				gputest.Compare(t, "vulkan-cull-"+c.Name, culled, c.Scene.Width*4, c.Scene)
			}
		}
	}
}

// TestCullTransformedShadows covers transformed shadows with opaque fills
// over them, which the cull must keep wherever they show.
func TestCullTransformedShadows(t *testing.T) {
	o := offscreen(t)
	b := &o.r.b
	defer func() { b.NoCull = false }()
	cases := []struct {
		name string
		m    scene.Affine
		rect scene.Rect
		blur float32
		cast bool
	}{
		{"scale4", scene.Scaling(4, 4), scene.Rect{X: 50, Y: 50, W: 40, H: 40}, 20, false},
		{"scale4cast", scene.Scaling(4, 4), scene.Rect{X: 50, Y: 50, W: 40, H: 40}, 20, true},
		{"nonuniform", scene.Scaling(4, 1.5), scene.Rect{X: 50, Y: 150, W: 40, H: 40}, 20, false},
		{"rotate30x3", scene.Translation(320, 320).Mul(scene.Rotation(30)).Mul(scene.Scaling(3, 3)).Mul(scene.Translation(-20, -20)), scene.Rect{W: 40, H: 40}, 16, false},
		{"scale1.5", scene.Scaling(1.5, 1.5), scene.Rect{X: 150, Y: 150, W: 60, H: 60}, 60, false},
		{"perspective", scene.Projective(2, 0, 0, 2, 100, 100, 0.0008, 0), scene.Rect{X: 50, Y: 50, W: 60, H: 60}, 20, false},
	}
	for _, c := range cases {
		bb := c.m.Bounds(c.rect)
		g := 2*c.blur + 3 + 1 + 2
		x0, y0 := float32(math.Floor(float64(bb.X-g))), float32(math.Floor(float64(bb.Y-g)))
		x1, y1 := float32(math.Ceil(float64(bb.X+bb.W+g))), float32(math.Ceil(float64(bb.Y+bb.H+g)))
		sh := scene.Op{Kind: scene.OpShadow, Rect: c.rect, Color: scene.Color{A: 255}, Blur: c.blur, Transform: c.m}
		if c.cast {
			sh.Cast = scene.Rect{X: c.rect.X + 4, Y: c.rect.Y + 4, W: c.rect.W - 8, H: c.rect.H - 8}
		}
		s := &scene.Scene{Width: 640, Height: 640, Clear: scene.Color{R: 255, G: 255, B: 255, A: 255}}
		s.Ops = []scene.Op{sh, {Kind: scene.OpFill, Rect: scene.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, Color: scene.Color{R: 180, G: 180, B: 180, A: 255}}}
		b.NoCull = false
		got := renderRaw(t, o, s, false)
		culled := b.Culled
		b.NoCull = true
		if d := differing(got, renderRaw(t, o, s, false)); d != 0 {
			t.Errorf("%s: culled %d op(s), %d bytes differ", c.name, culled, d)
		}
	}
	for _, inset := range []bool{false, true} {
		shadow := scene.Op{Kind: scene.OpShadow, Rect: scene.Rect{X: 10, Y: 10, W: 100, H: 100}, Color: scene.Color{A: 255}, Blur: -10}
		if inset {
			shadow.Inset, shadow.Cast, shadow.Rect = true, shadow.Rect, scene.Rect{X: 20, Y: 20, W: 80, H: 80}
		}
		s := &scene.Scene{Width: 120, Height: 120, Clear: scene.Color{R: 255, G: 255, B: 255, A: 255}, Ops: []scene.Op{shadow,
			{Kind: scene.OpFill, Rect: scene.Rect{X: 25, Y: 25, W: 70, H: 70}, Color: scene.Color{R: 180, G: 180, B: 180, A: 255}}}}
		b.NoCull = false
		got := renderRaw(t, o, s, false)
		b.NoCull = true
		if d := differing(got, renderRaw(t, o, s, false)); d != 0 {
			t.Errorf("hard shadow inset=%v: %d bytes differ", inset, d)
		}
	}
}

// TestSplitsDrawTheSamePixels draws every identity case with the shadow
// and ring splits and without them, in BGRA8 and float16, and requires
// the same bytes.
func TestSplitsDrawTheSamePixels(t *testing.T) {
	o := offscreen(t)
	b := &o.r.b
	defer func() { b.NoRingSplit, b.NoShadowSplit = false, false }()
	pieces := 0
	for _, wide := range []bool{false, true} {
		if wide && !wideOffscreen(t, o) {
			continue
		}
		for _, c := range identityCases() {
			b.NoRingSplit, b.NoShadowSplit = false, false
			split := renderRaw(t, o, c.Scene, wide)
			n := len(b.Instances)
			b.NoRingSplit, b.NoShadowSplit = true, true
			whole := renderRaw(t, o, c.Scene, wide)
			pieces += n - len(b.Instances)
			if d := differing(split, whole); d != 0 {
				t.Errorf("%s wide=%v: %d bytes differ between split and whole", c.Name, wide, d)
			}
		}
	}
	if pieces == 0 {
		t.Error("nothing was split")
	}
}

// TestSharedClipsDrawTheSamePixels draws every identity case, and the
// cards of nested clips of #3404, with what the shader cuts by its clip
// alone within the frame's scissor rectangle (gpu.Builder.NoShareClips)
// and within its clip's, in BGRA8 and float16, and requires the same
// bytes.
func TestSharedClipsDrawTheSamePixels(t *testing.T) {
	o := offscreen(t)
	b := &o.r.b
	defer func() { b.NoShareClips = false }()
	cases := identityCases()
	for _, c := range gputest.NestedClipsCases() {
		cases = append(cases, gputest.CullCase{Name: c.Name, Scene: c.Scene},
			gputest.CullCase{Name: c.Name + " (transformed scene)", Scene: gputest.Transformed(c.Scene)})
	}
	fewer := 0
	for _, wide := range []bool{false, true} {
		if wide && !wideOffscreen(t, o) {
			continue
		}
		for _, c := range cases {
			b.NoShareClips = false
			shared := renderRaw(t, o, c.Scene, wide)
			n := len(b.Batches)
			b.NoShareClips = true
			kept := renderRaw(t, o, c.Scene, wide)
			fewer += len(b.Batches) - n
			if d := differing(shared, kept); d != 0 {
				t.Errorf("%s wide=%v: %d bytes differ between the frame's scissor rectangle and the clips'", c.Name, wide, d)
			}
		}
	}
	if fewer <= 0 {
		t.Errorf("sharing the frame's scissor rectangle saved %d batches", fewer)
	}
}

// TestCornerSplitDrawsTheSamePixels draws shapes of continuous corners as
// nine-patches and whole, and requires the same bytes, and of the cards,
// the CPU renderer's pixels.
func TestCornerSplitDrawsTheSamePixels(t *testing.T) {
	o := offscreen(t)
	b := &o.r.b
	defer func() { b.NoCornerSplit = false }()
	cases := []gputest.CullCase{{Name: "cards", Scene: gputest.CardsScene(1400, 900)},
		{Name: "odd cards", Scene: gputest.CardsScene(1001, 777)}, {Name: "retina cards", Scene: gputest.CardsScene(2560, 1600)}}
	for _, c := range identityCases() {
		cases = append(cases, c, gputest.CullCase{Name: c.Name + " (continuous)", Scene: gputest.Continuously(c.Scene)})
	}
	pieces := 0
	for _, wide := range []bool{false, true} {
		if wide && !wideOffscreen(t, o) {
			continue
		}
		for _, c := range cases {
			b.NoCornerSplit = false
			split := renderRaw(t, o, c.Scene, wide)
			n := len(b.Instances)
			b.NoCornerSplit = true
			whole := renderRaw(t, o, c.Scene, wide)
			pieces += n - len(b.Instances)
			if d := differing(split, whole); d != 0 {
				t.Errorf("%s wide=%v: %d bytes differ between nine-patches and whole shapes", c.Name, wide, d)
			}
			if !wide && strings.HasSuffix(c.Name, "cards") {
				b.NoCornerSplit = false
				gputest.Compare(t, "vulkan-"+strings.ReplaceAll(c.Name, " ", "-"), renderRaw(t, o, c.Scene, false), c.Scene.Width*4, c.Scene)
			}
		}
	}
	if pieces == 0 {
		t.Error("nothing was drawn in pieces")
	}
}

// TestOpaqueCoreDrawsTheSamePixels draws fills as opaque cores, drawn
// without blending, with blended edges around them, and whole and blended,
// with and without culling, and requires the same bytes.
func TestOpaqueCoreDrawsTheSamePixels(t *testing.T) {
	o := offscreen(t)
	b := &o.r.b
	defer func() { b.NoCull, b.Opaque = false, true }()
	cores := 0
	for _, wide := range []bool{false, true} {
		if wide && !wideOffscreen(t, o) {
			continue
		}
		for _, noCull := range []bool{false, true} {
			b.NoCull = noCull
			for _, c := range identityCases() {
				b.Opaque = true
				core := renderRaw(t, o, c.Scene, wide)
				n, opaque := b.OpaqueCores, 0
				for _, bt := range b.Batches {
					if bt.Opaque {
						opaque++
					}
				}
				b.Opaque = false
				blended := renderRaw(t, o, c.Scene, wide)
				if n > 0 && opaque == 0 {
					t.Errorf("%s: %d cores, no opaque batch", c.Name, n)
				}
				cores += n
				if d := differing(core, blended); d != 0 {
					t.Errorf("%s wide=%v noCull=%v: %d bytes differ between opaque cores and blended fills", c.Name, wide, noCull, d)
				}
			}
		}
	}
	if cores == 0 {
		t.Error("no fill was drawn as an opaque core")
	}
}

// TestClassesDrawTheSamePixels draws every scene with a pipeline
// specialized for each batch's classes, small batches joined and apart,
// and with the general one, in BGRA8 and float16, and requires the same
// bytes.
func TestClassesDrawTheSamePixels(t *testing.T) {
	o := offscreen(t)
	r, b := o.r, &o.r.b
	defer func() { b.NoClasses, b.NoJoin = false, false }()
	var seen [gpu.NumClasses]int
	joined := map[uint32]int{}
	for _, wide := range []bool{false, true} {
		if wide && !wideOffscreen(t, o) {
			continue
		}
		cases := append(identityCases(), gputest.CullCase{Name: "pixelated sprites", Scene: gputest.SpriteScene(320, 240, 1.5, 2, 30)},
			gputest.CullCase{Name: "boxes", Scene: gputest.BoxesScene(640, 400, 120, false)},
			gputest.CullCase{Name: "translated boxes", Scene: gputest.BoxesScene(640, 400, 120, true)},
			gputest.CullCase{Name: "rows", Scene: gputest.RowsScene(640, 400, 30)})
		for _, c := range cases {
			b.NoClasses = true
			general := renderRaw(t, o, c.Scene, wide)
			for _, apart := range []bool{false, true} {
				b.NoClasses, b.NoJoin = false, apart
				c.Scene.EachCanvas(func(c *scene.Image) { c.Changed() })
				special := renderRaw(t, o, c.Scene, wide)
				if r.fallbacks != 0 {
					t.Fatalf("%s: %d batches drew with the general pipeline in place of a specialized one", c.Name, r.fallbacks)
				}
				var classes [gpu.NumClasses]int
				for _, bt := range b.Batches {
					classes[bt.Class]++
					if bt.Joined != 0 {
						joined[bt.Joined]++
					}
				}
				for k, n := range classes {
					seen[k] += n
				}
				if d := differing(special, general); d != 0 {
					t.Errorf("%s wide=%v apart=%v: %d bytes differ between specialized and general pipelines (classes %v)", c.Name, wide, apart, d, classes)
				}
			}
		}
	}
	made := func(set uint32) bool {
		r.d.mu.Lock()
		defer r.d.mu.Unlock()
		for _, cont := range []bool{false, true} {
			if r.d.pipelines[pipeKey{formatB8G8R8A8Unorm, set, cont, blendOver}] != 0 {
				return true
			}
		}
		return false
	}
	for k, n := range seen {
		if n == 0 {
			t.Errorf("no batch of class %d was drawn", k)
		}
		// The test proves nothing if a specialized pipeline failed and
		// the frames drew with the general one in its place.
		cl := gpu.Class(k)
		if cl != gpu.ClassGeneral && specializable(formatB8G8R8A8Unorm, 1<<cl, blendOver) && !made(1<<cl) {
			t.Errorf("class %d drew with no specialized pipeline", k)
		}
	}
	for _, set := range []uint32{1<<gpu.ClassShadow | 1<<gpu.ClassPlain, 1<<gpu.ClassPlain | 1<<gpu.ClassGlyph} {
		if joined[set] == 0 {
			t.Errorf("no batch joined the classes %b", set)
		}
		if !made(set) {
			t.Errorf("the classes %b drew with no specialized pipeline", set)
		}
	}
	if built, failed := r.d.pipelineCounts(); failed != 0 || built == 0 {
		t.Errorf("%d specialized pipelines built, %d failed", built, failed)
	}
}

// TestFastFillDrawsTheSamePixels draws plain fills along the shader's
// fast path, with the clip's coverage skipped where the builder found it
// to be 1, and along its general path, and requires the same bytes.
func TestFastFillDrawsTheSamePixels(t *testing.T) {
	o := offscreen(t)
	b := &o.r.b
	defer func() { b.GeneralFill, b.NoClipSkip = false, false }()
	cases := append([]gputest.CullCase{{Name: "reference scene", Scene: gputest.Scene()}, {Name: "small fills", Scene: gputest.FillScene(900, 700)},
		{Name: "window fills", Scene: gputest.FillScene(3456, 2000)}, {Name: "odd window fills", Scene: gputest.FillScene(2049, 1031)}},
		gputest.CullCases()...)
	for _, wide := range []bool{false, true} {
		if wide && !wideOffscreen(t, o) {
			continue
		}
		for _, c := range cases {
			b.GeneralFill, b.NoClipSkip = false, false
			fast := renderRaw(t, o, c.Scene, wide)
			plain, unclipped := 0, 0
			for _, in := range b.Instances {
				if in.Params[0] == 0 && in.Params[2] == 0 && in.UV == [4]float32{} {
					plain++
				}
				if in.Transform1[3] == 3 {
					unclipped++
				}
			}
			b.GeneralFill, b.NoClipSkip = true, true
			general := renderRaw(t, o, c.Scene, wide)
			if c.Name == "window fills" && (plain == 0 || unclipped == 0) {
				t.Errorf("%s: %d plain fills, %d without clip coverage", c.Name, plain, unclipped)
			}
			if d := differing(fast, general); d != 0 {
				t.Errorf("%s wide=%v: %d bytes differ between the fast and the general path", c.Name, wide, d)
			}
		}
	}
}

// TestBorderedCardDrawsAsTheCPURenderer draws the card of #531 with each
// way the builder can split it, and requires the CPU renderer's pixels
// along its straight edges, exactly, in BGRA8 and float16.
func TestBorderedCardDrawsAsTheCPURenderer(t *testing.T) {
	o := offscreen(t)
	b := &o.r.b
	reset := func() {
		b.Opaque, b.NoCornerSplit, b.NoRingSplit, b.NoCull = true, false, false, false
		b.NoClasses, b.GeneralFill, b.NoClipSkip, b.NoJoin = false, false, false, false
	}
	defer reset()
	wide := wideOffscreen(t, o)
	ways := []struct {
		name string
		set  func()
	}{
		{"", func() {}},
		{"-blended", func() { b.Opaque = false }},
		{"-whole-corners", func() { b.NoCornerSplit = true }},
		{"-blended-whole-corners", func() { b.Opaque, b.NoCornerSplit = false, true }},
		{"-no-cull", func() { b.NoCull, b.NoRingSplit = true, true }},
		{"-general", func() { b.NoClasses, b.GeneralFill, b.NoClipSkip = true, true, true }},
	}
	for _, continuous := range []bool{true, false} {
		s := gputest.BorderedCardScene(continuous)
		name := "vulkan-bordered-card"
		if !continuous {
			name += "-round"
		}
		for _, w := range ways {
			reset()
			w.set()
			for range 2 {
				gputest.CompareStraightEdges(t, name+w.name, renderRaw(t, o, s, false), s.Width*4, s)
			}
			if !wide {
				continue
			}
			raw := renderRaw(t, o, s, true)
			pix := make([]byte, s.Width*s.Height*4)
			for i := range s.Width * s.Height {
				for c, from := range [4]int{2, 1, 0, 3} { // RGBA to BGRA
					v := half(uint16(raw[8*i+2*from]) | uint16(raw[8*i+2*from+1])<<8)
					pix[4*i+c] = byte(math.Round(float64(min(max(v, 0), 1) * 255)))
				}
			}
			gputest.CompareStraightEdges(t, name+w.name+"-float16", pix, s.Width*4, s)
		}
	}
}

// TestNoSuchDevice checks that a device MYGO_GPU_DEVICE names but Vulkan
// has none of fails to be made, as the renderer then draws on the CPU,
// rather than panicking as it frees what it made.
func TestNoSuchDevice(t *testing.T) {
	if err := load(); err != nil {
		t.Skip("no Vulkan:", err)
	}
	t.Setenv("MYGO_GPU_DEVICE", "no such device")
	if d, err := newDevice(true, "", nil); err == nil {
		d.destroy()
		t.Fatal("made a device MYGO_GPU_DEVICE names none of")
	}
}
