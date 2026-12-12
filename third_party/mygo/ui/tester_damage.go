package ui

import (
	"fmt"
	"os"
	"reflect"
	"slices"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
)

// checkDamage, with MYGO_CHECK_DAMAGE=1, has every Tester draw each frame
// it presents only where it differs from the last (raster.Renderer, by the
// scene's Kept runs and scene.Differ), as renderers do, and compare it
// with the frame drawn whole: a frame whose pixels differ panics, naming
// where. It runs the tests of package ui as tests of what frames damage.
var checkDamage = os.Getenv("MYGO_CHECK_DAMAGE") == "1"

// damageCheck draws the frames a Tester presents in part and whole.
type damageCheck struct {
	part   raster.Renderer
	whole  raster.Image
	frames int
	// diff, replay and built are a GPU renderer's Differ and frame
	// builder, and a builder building each frame whole.
	diff          scene.Differ
	replay, built gpu.Builder
	// textures number the images each builder asks for, at each version,
	// in the order it asks: a builder's clips' masks are images of its own.
	textures [2]map[textureKey]uintptr
}

// textureKey is an image at a version, by its ID: the check must not keep
// the images of what a window let go of.
type textureKey struct{ id, version uint64 }

// texture returns the texture of img the k-th builder draws with.
func (c *damageCheck) texture(k int, img *scene.Image) uintptr {
	if c.textures[k] == nil {
		c.textures[k] = map[textureKey]uintptr{}
	}
	key := textureKey{img.ID(), img.Version()}
	if c.textures[k][key] == 0 {
		c.textures[k][key] = uintptr(len(c.textures[k]) + 1)
	}
	return c.textures[k][key]
}

func (c *damageCheck) present(s *scene.Scene) {
	c.frames++
	c.build(s)
	c.part.Render(s)
	c.whole.Resize(s.Width, s.Height)
	raster.Render(&c.whole, s)
	got, want := c.part.Image, c.whole
	if got.W != want.W || got.H != want.H {
		panic(fmt.Sprintf("MYGO_CHECK_DAMAGE: frame %d drawn in part is %d×%d, whole %d×%d", c.frames, got.W, got.H, want.W, want.H))
	}
	for y := range want.H {
		a, b := got.Pix[y*got.Stride:][:4*want.W], want.Pix[y*want.Stride:][:4*want.W]
		for x := 0; x < len(a); x++ {
			if a[x] != b[x] {
				panic(fmt.Sprintf("MYGO_CHECK_DAMAGE: frame %d (%d ops, %d kept runs) drawn in part differs from it drawn whole at (%d, %d): %v, want %v",
					c.frames, len(s.Ops), len(s.Kept), x/4, y, a[x&^3:x&^3+4], b[x&^3:x&^3+4]))
			}
		}
	}
}

// build builds s replaying what did not change of the last frame, and
// whole, and panics unless they made the same.
func (c *damageCheck) build(s *scene.Scene) {
	for _, b := range []*gpu.Builder{&c.replay, &c.built} {
		b.Classes, b.ClipSkip, b.Opaque = true, true, true
	}
	c.replay.Differ = &c.diff
	c.diff.Reach = 2
	c.diff.Diff(s)
	c.replay.Build(s, func(img *scene.Image) uintptr { return c.texture(0, img) })
	c.built.Build(s, func(img *scene.Image) uintptr { return c.texture(1, img) })
	c.diff.Remember(s)
	a, b := &c.replay, &c.built
	switch {
	case !slices.Equal(a.Instances, b.Instances):
		panic(fmt.Sprintf("MYGO_CHECK_DAMAGE: frame %d replayed (%d ops) makes %d instances apart from %d built whole", c.frames, a.Replayed, len(a.Instances), len(b.Instances)))
	case !reflect.DeepEqual(a.Batches, b.Batches) || !slices.Equal(a.OpStart, b.OpStart) || a.OpaqueCores != b.OpaqueCores:
		k := 0
		for k < min(len(a.Batches), len(b.Batches)) && reflect.DeepEqual(a.Batches[k], b.Batches[k]) {
			k++
		}
		var x, y any
		if k < len(a.Batches) {
			x = a.Batches[k]
		}
		if k < len(b.Batches) {
			y = b.Batches[k]
		}
		panic(fmt.Sprintf("MYGO_CHECK_DAMAGE: frame %d replayed (%d ops) makes other batches than built whole: batch %d %+v, whole %+v", c.frames, a.Replayed, k, x, y))
	}
}
