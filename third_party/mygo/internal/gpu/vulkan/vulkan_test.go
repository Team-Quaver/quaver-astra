//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/gpu"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// offscreen returns an Offscreen on the device, or skips t where there is
// none.
func offscreen(t testing.TB) *Offscreen {
	t.Helper()
	compileTestEffects(t)
	o, err := NewOffscreen()
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(o.Release)
	return o
}

// render draws s with o and returns its pixels.
func render(t testing.TB, o *Offscreen, s *scene.Scene) []byte {
	t.Helper()
	pix, err := o.Render(s)
	if err != nil {
		t.Fatal(err)
	}
	return pix
}

func TestDrawsAsTheCPURenderer(t *testing.T) {
	o := offscreen(t)
	t.Log(o.Info())
	for _, c := range []struct {
		name string
		s    *scene.Scene
	}{
		{"vulkan", gputest.Scene()},
		{"vulkan-affine", gputest.TransformedScene()},
		{"vulkan-perspective", gputest.PerspectiveScene()},
		{"vulkan-behind", gputest.BehindOriginScene()},
		{"vulkan-axis-clip", gputest.AxisClipScene()},
		{"vulkan-continuous", gputest.ContinuousScene()},
		{"vulkan-corner-clip", gputest.CornerClipScene()},
		{"vulkan-continuous-corner-clip", gputest.ContinuousCornerClipScene()},
		{"vulkan-masked-clip", gputest.MaskedClipScene()},
	} {
		// Twice: the second frame updates what the first uploaded.
		for range 2 {
			gputest.Compare(t, c.name, render(t, o, c.s), c.s.Width*4, c.s)
		}
	}
}

// compiled holds the test effects' SPIR-V once compiled.
var compiled struct {
	once sync.Once
	err  error
}

// compileTestEffects compiles the GLSL of gputest's effects into their
// SPIR-V modules with glslangValidator, as packages defining effects do
// with go generate, or skips t without it.
func compileTestEffects(t testing.TB) {
	t.Helper()
	compiled.once.Do(func() {
		if _, err := exec.LookPath("glslangValidator"); err != nil {
			compiled.err = err
			return
		}
		dir, err := os.MkdirTemp("", "mygo-vulkan-test")
		if err != nil {
			compiled.err = err
			return
		}
		defer os.RemoveAll(dir)
		for _, e := range []*scene.Effect{gputest.LensEffect, gputest.TintEffect} {
			code, err := compileGLSL(dir, EffectSource(e.GLSL))
			if err != nil {
				compiled.err = err
				return
			}
			e.SPIRV = scene.EffectCode{Source: e.GLSL, Compiled: code, Sum: gpu.SourceSum(EffectSource(e.GLSL))}
		}
	})
	if compiled.err != nil {
		t.Skipf("no SPIR-V of the test effects: %v", compiled.err)
	}
}

// compileGLSL compiles a fragment shader's source with glslangValidator.
func compileGLSL(dir, src string) ([]byte, error) {
	in, out := filepath.Join(dir, "effect.frag"), filepath.Join(dir, "effect.spv")
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		return nil, err
	}
	if msg, err := exec.Command("glslangValidator", "-V", "--target-env", "vulkan1.1", "-o", out, in).CombinedOutput(); err != nil {
		return nil, &compileError{err, string(msg)}
	}
	return os.ReadFile(out)
}

type compileError struct {
	err error
	msg string
}

func (e *compileError) Error() string { return e.err.Error() + ": " + e.msg }

// An image larger than images can be shows scaled down to fit (#3343).
func TestImageLargerThanTextures(t *testing.T) {
	o := offscreen(t)
	limit := o.r.d.maxImage
	defer func() { o.r.d.maxImage = limit }()
	o.r.d.maxImage = 16
	gputest.LargeImage(t, 64, func(s *scene.Scene) []byte { return render(t, o, s) })
}
