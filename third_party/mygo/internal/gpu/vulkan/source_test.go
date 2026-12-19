//go:build !js

package vulkan

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/gpu"
)

// TestShadersUpToDate checks that shaders_gen.go was generated from the
// shaders as they are: go generate ./internal/gpu/vulkan.
func TestShadersUpToDate(t *testing.T) {
	if gpu.SourceSum(shaderSource+effectSource) != shaderSum {
		t.Fatal("shader.glsl or effect.glsl changed since shaders_gen.go was generated: go generate ./internal/gpu/vulkan")
	}
}

// TestEffectSource checks the source of effects: the version line, the
// shader with EFFECT defined, the effect's function between the head and
// the tail.
func TestEffectSource(t *testing.T) {
	src := EffectSource("vec4 effect(vec2 p, Effect e) { return vec4(1.0); }")
	if !strings.HasPrefix(src, "#version 450\n#define EFFECT\n") || !strings.Contains(src, "struct Effect {") ||
		strings.Index(src, "return vec4(1.0)") > strings.LastIndex(src, "void main()") {
		t.Fatal("EffectSource puts the effect elsewhere")
	}
	if w := ShaderEffectStub(); len(w) < 5 || w[0] != 0x07230203 {
		t.Fatal("ShaderEffectStub is no SPIR-V")
	}
}
