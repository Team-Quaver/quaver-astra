//go:build !darwin && !windows && !(linux && !android && (amd64 || arm64 || loong64))

package shader

import (
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/shaderir"
)

// code gives fx p's code for the OpenGL and WebGL 2 renderer (glslCode).
func code(p *shaderir.Program, fx *scene.Effect) ([]int, int) { return glslCode(p, fx) }
