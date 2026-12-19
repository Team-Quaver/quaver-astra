package vulkan

import (
	_ "embed"
	"strings"
	"unsafe"
)

// The shaders are GLSL 4.50 for Vulkan (shader.glsl, effect.glsl),
// compiled ahead of time to SPIR-V by go generate, with glslangValidator,
// into shaders_gen.go: the renderer compiles none at run time, and apps
// carry no compiler. The sources build on every system, so that the tools
// compiling effects (plugins/glass) and the shaders of package ui/shader
// for Linux run anywhere.
//
//go:generate go run gen.go

//go:embed shader.glsl
var shaderSource string

// effectSource is the head and the tail of an effect's fragment shader,
// around the line "// effect" (see EffectSource).
//
//go:embed effect.glsl
var effectSource string

// header starts every shader: GLSL 4.50, as glslangValidator compiles for
// Vulkan.
const header = "#version 450\n"

// EffectSource returns the whole source of an effect's fragment shader,
// from src, the effect's GLSL (scene.Effect.SPIRV.Source): the version
// line, shader.glsl with EFFECT defined, the head of effect.glsl, src, and
// the tail, which draws the effect's instances with it. Compiled with
// glslangValidator -V, it is the module an effect gives in
// scene.Effect.SPIRV.Compiled, with gpu.SourceSum of this source in Sum:
// the renderer compiles nothing, and draws an effect whose sum differs
// (compiled from older sources) as it draws one with none, not at all.
//
// src defines the effect's function, vec4 effect(vec2 p, Effect e), which
// returns the premultiplied color at p, the point of the instance's quad
// in pixels, of the shape whose instance e holds (the struct and helpers
// of internal/gpu/gl's effect.glsl, the same in both). It reads the
// effect's backdrop with sampleBackdrop.
func EffectSource(src string) string {
	head, tail, _ := strings.Cut(effectSource, "\n// effect\n")
	return header + "#define EFFECT\n" + shaderSource + "\n" + head + "\n" + src + "\n" + tail
}

// ShaderEffectStub returns the SPIR-V of an effect's fragment shader whose
// effect function returns transparent black: EffectSource of
//
//	vec4 effect(vec2 p, Effect e) { return vec4(0.0); }
//
// compiled by glslangValidator -V without optimizing, its names kept. The
// shaders of package ui/shader are this module with their code spliced
// in: they replace the function named effect, and add what they read,
// which the renderer binds in descriptor set 1:
//
//   - binding 0: the uniform block ShaderUniforms (std140), of
//     scene.ShaderLayout.Size bytes, which the renderer fills with
//     Shader.Pack of the op's Uniforms (its WideUniforms in a target
//     keeping wide colors);
//   - bindings 1 to 4: the combined image samplers T0 to T3
//     (scene.EffectOp.Images), linear and clamping to their edges, their
//     rows going down: canvases' too, which nothing flips.
//
// The module is returned in scene.Effect.SPIRV.Compiled, with no Source
// nor Sum: the renderer takes it as it is. Set 0 is the scene's (its
// instances, the atlases, the backdrop, the stops) and set 2 the batch's
// (the clip mask): a shader declares neither.
func ShaderEffectStub() []uint32 { return words(effectStubSPIRV) }

// words returns SPIR-V's words, from their bytes in the machine's order.
func words(b []byte) []uint32 {
	w := make([]uint32, len(b)/4)
	copy(unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(w))), len(w)*4), b)
	return w
}
