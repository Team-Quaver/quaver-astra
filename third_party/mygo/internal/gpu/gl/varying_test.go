//go:build linux && !android && (amd64 || arm64)

package gl

import (
	"regexp"
	"strings"
	"testing"
)

// TestShaderFitsGLES3Varyings checks the fragment shader's inputs fit in
// the 60 components (15 vectors) every OpenGL ES 3.0 device has: drivers
// that have no more fail to link the shader (#2687), and phones then show
// nothing.
func TestShaderFitsGLES3Varyings(t *testing.T) {
	sizes := map[string]int{"float": 1, "vec2": 2, "vec3": 3, "vec4": 4}
	in := regexp.MustCompile(`(?m)^\s*(?:flat\s+)?in\s+(\w+)\s+(\w+)\s*;`)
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
	if n > 60 {
		t.Errorf("the fragment shader's inputs take %d components, more than OpenGL ES 3.0's 60: %s", n, strings.Join(decls, ", "))
	}
}
