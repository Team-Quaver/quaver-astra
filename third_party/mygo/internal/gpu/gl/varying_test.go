//go:build linux && !android && (amd64 || arm64)

package gl

import (
	"regexp"
	"strings"
	"testing"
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
