//go:build linux && !android && (amd64 || arm64 || loong64)

package gl

import (
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/gpu"
)

// TestShaderFitsGLES3Varyings checks the fragment shader's inputs fit in
// the 60 components every OpenGL ES 3.0 device has, with room for the
// few some drivers count of their own (Mali's Bifrost three, #3061):
// drivers that have no more fail to link the shader (#2687), and phones
// then show nothing.
func TestShaderFitsGLES3Varyings(t *testing.T) {
	const budget = 60 - 4
	sizes := map[string]int{"float": 1, "int": 1, "uint": 1, "vec2": 2, "vec3": 3, "vec4": 4}
	in := regexp.MustCompile(`(?m)^\s*(?:flat\s+)?in\s+(?:(?:highp|mediump|lowp)\s+)?(\w+)\s+(\w+)\s*;`)
	n := 0
	var decls []string
	for _, m := range in.FindAllStringSubmatch(EffectSource(""), -1) {
		size, ok := sizes[m[1]]
		if !ok {
			t.Fatalf("input %s has type %s, which the test doesn't count", m[2], m[1])
		}
		n += size
		decls = append(decls, m[1]+" "+m[2])
	}
	if n == 0 {
		t.Fatal("found no inputs of the fragment shader")
	}
	if n > budget {
		t.Errorf("the fragment shader's inputs take %d components, more than the %d that fit OpenGL ES 3.0's 60 with drivers' own: %s", n, budget, strings.Join(decls, ", "))
	}
	t.Logf("%d components: %s", n, strings.Join(decls, ", "))
}

// TestClassShadersFitGLES3Varyings checks that each specialized class shader's
// fragment inputs stay compact and well under OpenGL ES 3.0's varying budget.
func TestClassShadersFitGLES3Varyings(t *testing.T) {
	const budget = 60 - 4
	count := func(cl uint32) int {
		plain := cl>>gpu.ClassPlain&1 != 0
		fill := cl>>gpu.ClassFill&1 != 0
		shadow := cl>>gpu.ClassShadow&1 != 0
		glyph := cl>>gpu.ClassGlyph&1 != 0
		subpixel := cl>>gpu.ClassSubpixel&1 != 0
		img := cl>>gpu.ClassImage&1 != 0
		n := 0
		if glyph || subpixel || img {
			n += 4 // vec4 vPoint
		} else {
			n += 2 // vec2 vPoint
		}
		if plain || fill || shadow || img {
			n += 4 // vRect
		}
		n += 4 // vRadii
		if fill || shadow || glyph || subpixel {
			n += 4 // vInner
		}
		n += 4 // vColor
		if fill {
			n += 12 // vColor2, vBorder, vGrad
		}
		if fill || shadow || img {
			n += 4 // vWidths
		}
		n += 8 // vClip, vClipRadii
		if fill || shadow || img {
			n += 1 // vParam
		}
		if cl != 1<<gpu.ClassPlain {
			n += 1 // vOpacity
		}
		n += 1 // vFlags
		return n
	}
	checks := []struct {
		name string
		cl   uint32
		max  int
	}{
		{"plain", 1 << gpu.ClassPlain, 24},
		{"glyph", 1 << gpu.ClassGlyph, 28},
		{"plain+glyph", 1<<gpu.ClassPlain | 1<<gpu.ClassGlyph, 32},
		{"image", 1 << gpu.ClassImage, 32},
		{"shadow", 1 << gpu.ClassShadow, 34},
		{"subpixel", 1 << gpu.ClassSubpixel, 28},
		{"fill", 1 << gpu.ClassFill, 46},
		{"all", 1<<gpu.ClassFill | 1<<gpu.ClassShadow | 1<<gpu.ClassGlyph | 1<<gpu.ClassSubpixel | 1<<gpu.ClassImage, 48},
	}
	for _, c := range checks {
		n := count(c.cl)
		if n > c.max || n > budget {
			t.Errorf("%s: %d varying components, want <= %d (budget %d)", c.name, n, c.max, budget)
		}
		t.Logf("%s: %d components", c.name, n)
	}

	// Verify the standalone image fragment shaders (BLIT, BLIT_CLIP, XF_IMAGE)
	// directly from classes.glsl so their varying counts stay minimal.
	sizes := map[string]int{"float": 1, "int": 1, "uint": 1, "vec2": 2, "vec3": 3, "vec4": 4}
	inRe := regexp.MustCompile(`(?m)^\s*(?:flat\s+)?in\s+(?:(?:highp|mediump|lowp)\s+)?(\w+)\s+(\w+)\s*;`)
	for _, spec := range []struct {
		tag string
		max int
	}{
		{"OPAQUE_FRAGMENT", 4},
		{"BLIT_FRAGMENT", 6},
		{"BLIT_CLIP_FRAGMENT", 22},
		{"XF_IMAGE_FRAGMENT", 32},
	} {
		start := "#ifdef " + spec.tag
		_, after, ok := strings.Cut(classSource, start)
		if !ok {
			t.Fatalf("classes.glsl missing %s", start)
		}
		block, _, ok := strings.Cut(after, "\n#endif")
		if !ok {
			t.Fatalf("classes.glsl missing #endif for %s", start)
		}
		n := 0
		for _, m := range inRe.FindAllStringSubmatch(block, -1) {
			n += sizes[m[1]]
		}
		if n == 0 || n > spec.max || n > budget {
			t.Errorf("%s: %d varying components, want 1..%d (budget %d)", spec.tag, n, spec.max, budget)
		}
		t.Logf("%s: %d components", spec.tag, n)
	}
}

// TestTextureSizesOfUniforms checks that the shaders take the sizes of
// uniforms alone, never of a sampler a function was passed: SwiftShader 4,
// which draws the Android emulator's OpenGL ES without a GPU, then reads
// the size of another texture, so that images show as one color, or
// crashes (#4470).
func TestTextureSizesOfUniforms(t *testing.T) {
	src := EffectSource("") + classSource
	uniforms := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s*uniform\s+sampler2D\s+(\w+)\s*;`).FindAllStringSubmatch(src, -1) {
		uniforms[m[1]] = true
	}
	calls := regexp.MustCompile(`textureSize\(\s*(\w+)`).FindAllStringSubmatch(src, -1)
	if len(calls) == 0 {
		t.Fatal("found no textureSize in the shaders")
	}
	for _, m := range calls {
		if !uniforms[m[1]] {
			t.Errorf("a shader takes the size of %s, which is not a uniform", m[1])
		}
	}
}
