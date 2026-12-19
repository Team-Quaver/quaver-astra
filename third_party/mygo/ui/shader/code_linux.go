//go:build linux && !android && (amd64 || arm64 || loong64)

package shader

import (
	"bytes"
	"log"

	"github.com/egoist/mygo/internal/gpu/vulkan"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/shader"
	"github.com/egoist/mygo/internal/shaderir"
	"github.com/egoist/mygo/internal/shaderir/spirv"
)

// code gives fx p's code for the Vulkan renderer, as an effect's: the
// module package spirv makes of the renderer's stub with p's functions,
// the uniforms in the std140 block ShaderUniforms (set 1, binding 0) and
// the images in T0 to T3 (bindings 1 to 4), and returns where the
// uniforms' lanes lie in the block and its size. Vulkan's y goes down, as
// the position's and images' rows do, so nothing flips. What the shader
// reads of a quad of those one draw draws (DrawInstances) comes from the
// instance drawing it, in the slots of an effect's parameters
// (gpu.Builder). A shader that discards demotes the fragment to a helper
// where the device can, which keeps derivatives defined after it: only
// those ask which device the renderers draw with, which makes it.
func code(p *shaderir.Program, fx *scene.Effect) ([]int, int) {
	stub := vulkan.ShaderEffectStub()
	o := spirv.Options{Instance: shader.InstanceUniform}
	words, err := spirv.Effect(p, stub, o)
	if err == nil {
		o.Demote = true
		if demoted, err := spirv.Effect(p, stub, o); err == nil && !bytes.Equal(spirv.Bytes(demoted), spirv.Bytes(words)) && vulkan.Demote() {
			words = demoted
		}
		fx.SPIRV.Compiled = spirv.Bytes(words)
	} else {
		// The CPU's twin draws the shader.
		log.Printf("mygo: shader: SPIR-V: %v", err)
	}
	return spirv.UniformLanes(p)
}
