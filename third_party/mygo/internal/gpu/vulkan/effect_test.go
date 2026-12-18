//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"testing"

	"github.com/egoist/mygo/internal/gpu"
)

// TestEffectVariant checks which code of the effect tail each batch keeps
// (#2955): none for plain instances, and each bit only where an instance
// needs it.
func TestEffectVariant(t *testing.T) {
	plain := gpu.Instance{Radii: [4]float32{8, 8, 8, 8}, Params: [4]float32{6, 0, 1, 1}}
	transformed := plain
	transformed.Transform0[3] = 1
	continuous := plain
	continuous.Radii = [4]float32{-8, -8, -8, -8}
	clipped := plain
	clipped.ClipRadii = [4]float32{0, -4, 0, 0}
	masked := clipped
	masked.Transform1[3] = 1 // the clip's mask cuts it, not the shader
	glyph := plain
	glyph.Params[1] = 1
	for _, c := range []struct {
		name string
		inst []gpu.Instance
		want effectVariant
	}{
		{"plain", []gpu.Instance{plain}, 0},
		{"transformed", []gpu.Instance{plain, transformed}, effectTransformed},
		{"continuous corners", []gpu.Instance{continuous}, effectContinuous},
		{"continuous clip", []gpu.Instance{clipped}, effectContinuous},
		{"continuous clip masked", []gpu.Instance{masked}, 0},
		{"glyphs", []gpu.Instance{glyph, glyph}, effectGlyph},
		{"all", []gpu.Instance{glyph, transformed, continuous}, effectTransformed | effectContinuous | effectGlyph},
	} {
		if got := effectVariantOf(c.inst); got != c.want {
			t.Errorf("%s: variant %03b, want %03b", c.name, got, c.want)
		}
	}
}
