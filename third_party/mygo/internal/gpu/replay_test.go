package gpu

import (
	"fmt"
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
