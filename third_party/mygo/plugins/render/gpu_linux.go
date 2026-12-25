//go:build linux && !android && (amd64 || arm64 || loong64)

package render

import (
	"errors"

	"github.com/egoist/mygo/internal/gpu/vulkan"
	"github.com/egoist/mygo/internal/scene"
)

// vkDrawer draws frames with Vulkan, without a window, and reads them
// back directly from mapped host-cached memory (zero extra CPU copy).
type vkDrawer struct {
	f    *vulkan.Frames
	w, h int
}

// newGPUDrawer returns a Vulkan drawer. Where Vulkan has no device on a
// GPU, Mesa's lavapipe draws on the CPU, slower than MyGo's own CPU
// renderer, which redraws only what changed: Auto takes that instead, GPU
// takes lavapipe.
func newGPUDrawer(w, h int, required bool) (drawer, error) {
	f, err := vulkan.NewFrames(w, h, required)
	if errors.Is(err, vulkan.ErrNoGPU) && !required {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if f.Software() && !required {
		f.Release()
		return nil, nil
	}
	return &vkDrawer{f: f, w: w, h: h}, nil
}

func (d *vkDrawer) submit(s *scene.Scene) error { return d.f.Draw(s) }
func (d *vkDrawer) pixels() ([]byte, error)     { return d.f.Pixels() }
func (d *vkDrawer) pixelsPrev() ([]byte, error) { return d.f.PixelsPrev() }

func (d *vkDrawer) name() string { return "Vulkan (" + d.f.Name() + ")" }
func (d *vkDrawer) release()     { d.f.Release() }
