//go:build linux && !android

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/egoist/mygo/internal/gpu/vulkan"
)

// compile compiles the shader file within the Vulkan renderer's head and
// tail into SPIR-V, with glslangValidator (the Vulkan SDK's, or the
// distribution's glslang package).
func compile(file string) (compiled string, code []byte, err error) {
	src, err := os.ReadFile(file)
	if err != nil {
		return "", nil, err
	}
	compiled = vulkan.EffectSource(string(src))
	dir, err := os.MkdirTemp("", "mygo-glass")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "effect.frag"), filepath.Join(dir, "effect.spv")
	if err := os.WriteFile(in, []byte(compiled), 0o644); err != nil {
		return "", nil, err
	}
	cmd := exec.Command("glslangValidator", "-V", "--target-env", "vulkan1.1", "-g0", "-o", out, in)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return "", nil, fmt.Errorf("%s: %v\n%s", file, err, msg)
	}
	code, err = os.ReadFile(out)
	return compiled, code, err
}
