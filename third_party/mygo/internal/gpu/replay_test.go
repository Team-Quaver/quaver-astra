package gpu

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// replayConfigs are the settings of the builders the replay tests build
// with: as renderers set them, and with each option that changes what an
// op's instances are.
var replayConfigs = []struct {
	name string
	set  func(b *Builder)
}{
	{"plain", func(b *Builder) {}},
	{"metal", func(b *Builder) { b.Classes, b.ClipSkip, b.Opaque = true, true, true; b.SplitCorners() }},
	{"d3d11", func(b *Builder) { b.Classes = true }},
	{"apart", func(b *Builder) { b.Classes, b.NoJoin = true, true }},
	{"no splits", func(b *Builder) { b.Classes, b.NoShadowSplit, b.NoRingSplit, b.NoFold = true, true, true, true }},
	{"wide", func(b *Builder) { b.Classes, b.Wide = true, true }},
}

// requireSameBuild fails unless b built what whole, built anew, did.
func requireSameBuild(t *testing.T, what string, b, whole *Builder) {
	t.Helper()
	switch {
	case !slices.Equal(b.Instances, whole.Instances):
		i := 0
		for i < min(len(b.Instances), len(whole.Instances)) && b.Instances[i] == whole.Instances[i] {
			i++
		}
		t.Fatalf("%s: %d instances, %d built whole, the first apart at %d", what, len(b.Instances), len(whole.Instances), i)
	case !reflect.DeepEqual(b.Batches, whole.Batches):
		t.Fatalf("%s: batches %+v, built whole %+v", what, b.Batches, whole.Batches)
	case !slices.Equal(b.OpStart, whole.OpStart):
		t.Fatalf("%s: OpStart %v, built whole %v", what, b.OpStart, whole.OpStart)
	case !slices.Equal(b.Stops, whole.Stops) || !slices.Equal(b.Backdrops, whole.Backdrops):
		t.Fatalf("%s: stops or backdrops differ from those built whole", what)
	case b.OpaqueCores != whole.OpaqueCores || b.Culled != whole.Culled:
		t.Fatalf("%s: %d opaque cores and %d culled, built whole %d and %d", what, b.OpaqueCores, b.Culled, whole.OpaqueCores, whole.Culled)
	}
}

// textures returns a function giving each image, at each version, a
// texture of its own, numbered in the order a builder asks for them, as a
// renderer's do: an instance or a batch kept with an image's or a mask's
// old texture is told apart. Each builder has its own, as its clips'
// masks are images of its own.
func textures() func(*scene.Image) uintptr {
	type key struct {
		img     *scene.Image
		version uint64
	}
	ids := map[key]uintptr{}
	return func(img *scene.Image) uintptr {
		k := key{img, img.Version()}
		if ids[k] == 0 {
			ids[k] = uintptr(len(ids) + 1)
		}
		return ids[k]
	}
}

// replayFrames builds the frames of s, changed by change before each but
// the first, with a builder replaying the ops a Differ finds unchanged and
// with one building them whole, requires the same, and returns how many
// ops replayed.
func replayFrames(t *testing.T, s *scene.Scene, set func(b *Builder), frames int, change func(step int) string) (replayed int) {
	t.Helper()
	d := &scene.Differ{Reach: 2, Wide: true}
	b, whole := &Builder{Differ: d}, &Builder{}
	set(b)
	set(whole)
	image, wholeImage := textures(), textures()
	for step := range frames {
		what := "first"
		if step > 0 {
			what = change(step)
		}
		d.Diff(s)
		b.Build(s, image)
		whole.Build(s, wholeImage)
		requireSameBuild(t, fmt.Sprintf("step %d (%s)", step, what), b, whole)
		replayed += b.Replayed
		d.Remember(s)
	}
	return replayed
}

// TestReplayBuildsAsWhole builds random scenes changing a little at a time
// (fills, shadows, glyphs, images, effects, clips, transforms, atlas
// pixels) with each builder setting, replaying the ops that did not
// change, and requires what a whole build makes, instance for instance and
// batch for batch.
func TestReplayBuildsAsWhole(t *testing.T) {
	seeds := uint64(80)
	if testing.Short() {
		seeds = 15
	}
	for _, c := range replayConfigs {
		replayed := 0
		for seed := range seeds {
			m := gputest.NewChanging(seed)
			s := m.Scene()
			t.Run(fmt.Sprintf("%s/seed=%d", c.name, seed), func(t *testing.T) {
				replayed += replayFrames(t, s, c.set, 30, func(int) string { return m.Change(s) })
			})
		}
		if replayed == 0 {
			t.Errorf("%s: no op replayed", c.name)
		}
		t.Logf("%s: %d ops replayed", c.name, replayed)
	}
}

// TestReplayLargeScenes changes an op of large scenes (opaque cores,
// rings and shadows split around their cores, bands, rows, transformed
// and clipped content) at a time: a color, a size, an op removed and put
// back, and requires what a whole build makes, while most ops replay.
func TestReplayLargeScenes(t *testing.T) {
	cases := append(gputest.CullCases(),
		gputest.CullCase{Name: "opaque", Scene: gputest.OpaqueScene(900, 700)},
		gputest.CullCase{Name: "rows", Scene: gputest.RowsScene(1200, 800, 60)},
		gputest.CullCase{Name: "boxes", Scene: gputest.BoxesScene(640, 400, 120, false)},
		gputest.CullCase{Name: "translated boxes", Scene: gputest.BoxesScene(640, 400, 120, true)},
		gputest.CullCase{Name: "reference", Scene: gputest.Scene()},
		gputest.CullCase{Name: "transformed", Scene: gputest.TransformedScene()},
	)
	n := len(cases)
	for _, c := range cases[:n] {
		cases = append(cases, gputest.CullCase{Name: c.Name + " (transformed)", Scene: gputest.Transformed(c.Scene)})
	}
	for _, conf := range replayConfigs {
		for _, c := range cases {
			s := c.Scene
			ops := slices.Clone(s.Ops)
			var removed scene.Op
			replayed := replayFrames(t, s, conf.set, 9, func(step int) string {
				i := (step * 7919) % len(s.Ops)
				op := &s.Ops[i]
				switch step % 4 {
				case 0:
					op.Color.R ^= 0x55
					return fmt.Sprintf("op %d's color", i)
				case 1:
					op.Rect.W += 3
					return fmt.Sprintf("op %d's width", i)
				case 2:
					if op.Kind == scene.OpPushClip || op.Kind == scene.OpPopClip {
						op.Rect.X++
						return fmt.Sprintf("op %d moved", i)
					}
					removed = *op
					s.Ops = slices.Delete(s.Ops, i, i+1)
					return fmt.Sprintf("op %d removed", i)
				}
				if removed.Kind != 0 || removed.Rect != (scene.Rect{}) {
					s.Ops = slices.Insert(s.Ops, i, removed)
					removed = scene.Op{}
					return fmt.Sprintf("an op put back at %d", i)
				}
				return "nothing"
			})
			s.Ops = ops
			if replayed == 0 && len(ops) > 4 {
				t.Errorf("%s, %s: no op replayed", conf.name, c.Name)
			}
		}
	}
}

// TestReplayNeedsTheDiffersScene: a builder replays only when its Differ
// compared the scene with the one it built last, remembered: not after a
// frame it built and was not drawn, nor after another scene's build.
func TestReplayNeedsTheDiffersScene(t *testing.T) {
	s := gputest.RowsScene(640, 400, 20)
	d := &scene.Differ{Reach: 2}
	b := &Builder{Differ: d, Classes: true}
	image := func(*scene.Image) uintptr { return 7 }
	frame := func(remember bool) int {
		d.Diff(s)
		b.Build(s, image)
		if remember {
			d.Remember(s)
		}
		return b.Replayed
	}
	if n := frame(true); n != 0 {
		t.Fatalf("the first frame replayed %d ops", n)
	}
	if n := frame(true); n == 0 {
		t.Fatal("the second frame replayed none")
	}
	frame(false) // built, not drawn
	if n := frame(true); n != 0 {
		t.Errorf("a frame after one not remembered replayed %d ops", n)
	}
	if n := frame(true); n == 0 {
		t.Error("replays did not resume")
	}
	// A frame the Differ found unchanged, not built, keeps what it may
	// replay: the scene remembered is the one built.
	d.Diff(s)
	if n := frame(true); n == 0 {
		t.Error("a frame after one compared and not built replayed none")
	}
	b.NoReplay = true
	if n := frame(true); n != 0 {
		t.Errorf("NoReplay replayed %d ops", n)
	}
}

// TestReplayAfterLastInstances replays ops that make no instances, after
// the last of the frame's, which a hole or an effect made: neither notes
// what put it in its batch, as they do not replay.
func TestReplayAfterLastInstances(t *testing.T) {
	for _, last := range []scene.Op{
		{Kind: scene.OpHole, Rect: scene.Rect{X: 50, Y: 50, W: 20, H: 20}},
		{Kind: scene.OpEffect, Rect: scene.Rect{X: 50, Y: 50, W: 20, H: 20}},
	} {
		s := &scene.Scene{Width: 200, Height: 200, Effects: []scene.EffectOp{{Effect: gputest.TintEffect}}}
		for i := range 4 {
			s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: float32(i * 20), W: 10, H: 10}, Color: scene.Color{A: 100}})
		}
		empty := scene.Op{Kind: scene.OpFill, Color: scene.Color{A: 100}}
		s.Ops = append(s.Ops, last, empty, empty)
		for _, c := range replayConfigs {
			replayFrames(t, s, c.set, 6, func(step int) string {
				if s.Ops[0].Color.R++; step == 3 {
					s.Ops = s.Ops[:6] // one alone, not a run
				}
				return "color"
			})
		}
	}
}

// TestRound32AndStraightBitExact checks that round32 and straight match
// math.Round and float32(v)/255 bit-for-bit across boundary values.
func TestRound32AndStraightBitExact(t *testing.T) {
	negZero := float32(0)
	negZero = -negZero
	vals := []float32{
		0, negZero,
		math.Nextafter32(0.5, 0), 0.5, math.Nextafter32(0.5, 1),
		math.Nextafter32(1.5, 0), 1.5, math.Nextafter32(1.5, 2),
		math.Nextafter32(2.5, 0), 2.5,
		100.49999, 100.5, 100.50001,
		math.Nextafter32(float32(1<<23), 0), float32(1 << 23), float32(1<<23) + 1,
		-math.Nextafter32(0.5, 0), -0.5, -1.5, -100.5, -float32(1 << 23),
		float32(math.Inf(1)), float32(math.Inf(-1)),
	}
	for _, x := range vals {
		got := round32(x)
		want := float32(math.Round(float64(x)))
		if math.Float32bits(got) != math.Float32bits(want) {
			t.Errorf("round32(%g) = %g (0x%x), want %g (0x%x)", x, got, math.Float32bits(got), want, math.Float32bits(want))
		}
	}
	if !math.IsNaN(float64(round32(float32(math.NaN())))) {
		t.Error("round32(NaN) is not NaN")
	}
	for v := range 256 {
		b := byte(v)
		got := straight(scene.Color{R: b, G: b, B: b, A: b})
		want := float32(b) / 255
		for i, g := range got {
			if math.Float32bits(g) != math.Float32bits(want) {
				t.Errorf("straight(%d)[%d] = 0x%x, want 0x%x", v, i, math.Float32bits(g), math.Float32bits(want))
			}
		}
	}
	// glyphsVisible fast path must match per-glyph round32(g.X)+g.UW even when
	// float32(g.X)+float32(g.UW) would round up across a .5 boundary.
	belowHalf := math.Nextafter32(0.5, 0)
	gs := &scene.Scene{
		Width:  64,
		Height: 64,
		Glyphs: []scene.Glyph{{X: belowHalf, Y: belowHalf, UW: 10, VH: 12}},
		Ops:    []scene.Op{{Kind: scene.OpGlyphs, Start: 0, End: 1}},
	}
	gotVis := glyphsVisible(gs, &gs.Ops[0], Scissor{0, 0, 64, 64})
	wantVis := Scissor{0, 0, 11, 13}
	if gotVis != wantVis {
		t.Errorf("glyphsVisible(belowHalf) = %v, want %v", gotVis, wantVis)
	}
}

// TestReplaySteadySpanAndCullUpgrade exercises steady-span fast-forwarding
// across multiple frames, joinArea/joinGlyphArea boundary sums, color-glyph
// contrast preservation, and cached first-glyph occlusion subset upgrades.
func TestReplaySteadySpanAndCullUpgrade(t *testing.T) {
	// 1. Multi-frame steady-span replay with edits at start, middle, and end.
	rows := gputest.RowsScene(1200, 800, 60)
	for _, conf := range replayConfigs {
		s := &scene.Scene{
			Width: rows.Width, Height: rows.Height, Clear: rows.Clear,
			MaskAtlas: rows.MaskAtlas, Text: rows.Text,
			Ops: slices.Clone(rows.Ops), Glyphs: slices.Clone(rows.Glyphs),
		}
		replayFrames(t, s, conf.set, 8, func(step int) string {
			switch step {
			case 1:
				s.Ops[0].Color.R ^= 0x11
				return "first row"
			case 2, 3, 4:
				s.Ops[len(s.Ops)/2].Color.G ^= 0x22
				return "middle row repeated"
			case 5:
				s.Ops[len(s.Ops)-2].Color.B ^= 0x33
				return "last row"
			case 6:
				s.Ops = slices.Delete(s.Ops, 2, 3)
				return "delete one op"
			default:
				s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 10, Y: 10, W: 126, H: 126}, Color: scene.Color{R: 1, A: 255}})
				return "boundary joinArea fill"
			}
		})
	}

	// 2. Occluder moving from disjoint -> covering only glyph 0 -> covering all glyphs.
	atlas := scene.NewAtlas(1, 64, 64)
	colorAtlas := scene.NewAtlas(4, 64, 64)
	glyphs := []scene.Glyph{
		{X: 20, Y: 20, W: 10, H: 12, U: 0, V: 0, UW: 10, VH: 12, Color: scene.Color{A: 255}},
		{X: 120, Y: 20, W: 10, H: 12, U: 10, V: 0, UW: 10, VH: 12, Color: scene.Color{A: 255}, Colored: true},
	}
	s := &scene.Scene{
		Width: 300, Height: 200, MaskAtlas: atlas, ColorAtlas: colorAtlas,
		Text:   scene.TextParams{Contrast: 0.5, SubpixelContrast: 1.0},
		Glyphs: glyphs,
		Ops: []scene.Op{
			{Kind: scene.OpGlyphs, Start: 0, End: 2},
			{Kind: scene.OpFill, Rect: scene.Rect{X: 220, Y: 140, W: 60, H: 40}, Color: scene.Color{R: 255, A: 255}},
		},
	}
	for _, conf := range replayConfigs {
		sc := &scene.Scene{
			Width: s.Width, Height: s.Height, MaskAtlas: atlas, ColorAtlas: colorAtlas,
			Text: s.Text, Glyphs: slices.Clone(glyphs), Ops: slices.Clone(s.Ops),
		}
		replayFrames(t, sc, conf.set, 5, func(step int) string {
			switch step {
			case 1:
				sc.Ops[1].Rect = scene.Rect{X: 10, Y: 10, W: 40, H: 40} // covers glyph 0 only
				return "cover glyph 0 only"
			case 2:
				sc.Ops[1].Rect = scene.Rect{X: 0, Y: 0, W: 200, H: 80} // covers both glyphs -> culled
				return "cover whole glyph run"
			case 3:
				sc.Ops[1].Rect = scene.Rect{X: 220, Y: 140, W: 60, H: 40} // uncovered again
				return "uncover glyph run"
			default:
				sc.Ops[1].Color.G = 200
				return "keep cached subset"
			}
		})
	}
}

// TestTryPatchPaths verifies Builder.tryPatch across 0-change frames, Path 2A
// (exact in-place overwrite), Path 2B (instance/run count splice with steady
// span rebuild), clip/occluder bail-outs, and fallback to full replay.
func TestTryPatchPaths(t *testing.T) {
	rows := gputest.RowsScene(1200, 800, 40)
	for _, conf := range replayConfigs {
		s := &scene.Scene{
			Width: rows.Width, Height: rows.Height, Clear: rows.Clear,
			MaskAtlas: rows.MaskAtlas, Text: rows.Text,
			Ops: slices.Clone(rows.Ops), Glyphs: slices.Clone(rows.Glyphs),
		}
		// Find first glyph op for instance-count splice tests.
		gOp := -1
		for i := range s.Ops {
			if s.Ops[i].Kind == scene.OpGlyphs && s.Ops[i].End-s.Ops[i].Start >= 3 {
				gOp = i
				break
			}
		}
		if gOp < 0 {
			t.Fatal("RowsScene has no glyph op with >= 3 glyphs")
		}
		origEnd := s.Ops[gOp].End
		replayFrames(t, s, conf.set, 12, func(step int) string {
			switch step {
			case 1:
				return "0-change"
			case 2:
				// Path 2A: single fill color edit in place.
				s.Ops[len(s.Ops)/2].Color.R ^= 0x33
				return "path2a single"
			case 3:
				// Path 2A: two ops edited in place.
				s.Ops[len(s.Ops)/2].Color.G ^= 0x44
				s.Ops[len(s.Ops)-2].Color.B ^= 0x55
				return "path2a multi"
			case 4:
				// Path 2B: shrink glyph op instance count.
				s.Ops[gOp].End = origEnd - 2
				return "path2b shrink single"
			case 5:
				// Path 2B: grow glyph op + edit a second op simultaneously.
				s.Ops[gOp].End = origEnd
				s.Ops[gOp+1].Color.R ^= 0x77
				return "path2b grow multi"
			case 6:
				// Path 2B: net-zero instance delta across two ops.
				s.Ops[gOp].End = origEnd - 1
				s.Ops[len(s.Ops)-2].Color.R ^= 0x11
				return "path2b edit multi 2"
			case 7:
				// Restore glyph op.
				s.Ops[gOp].End = origEnd
				return "path2b restore"
			case 8:
				// Bail-out: op becomes a giant occluder covering earlier ops.
				s.Ops[len(s.Ops)-2] = scene.Op{Kind: scene.OpFill, Rect: scene.Rect{W: 1200, H: 800}, Color: scene.Color{R: 10, G: 20, B: 30, A: 255}}
				return "bailout occluder"
			case 9:
				// Path 2A after occluder bailout: edit an op after occluder.
				s.Ops[len(s.Ops)-1].Color.G ^= 0x22
				return "after occluder"
			case 10:
				// Structural op delete forces full replay after tryPatch frames.
				s.Ops = slices.Delete(s.Ops, 1, 2)
				return "structural delete"
			default:
				s.Ops[0].Color.B ^= 0x66
				return "post-delete patch"
			}
		})
	}
}
