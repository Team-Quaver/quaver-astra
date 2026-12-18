//go:build linux && !android && (amd64 || arm64 || loong64)

package ui

import (
	"errors"

	"github.com/egoist/mygo/internal/gpu/vulkan"
	"github.com/egoist/mygo/internal/platform"
)

// Making the device takes tens of milliseconds, which the first frame
// of a window then does not wait out.
func init() {
	prepareGPU = func(s platform.Surface, ready func()) bool {
		var p platform.DMABUFPresenter
		if s != nil {
			p = s.Native().DMABUF
		}
		return vulkan.Prepare(p, ready)
	}
}

// newGPURenderer returns a Vulkan renderer for a surface showing frames
// as DMA-BUFs (GTK 4's), which draws them into memory the surface shows
// where GTK takes none of the device's. Surfaces draw on the CPU where
// they show no DMA-BUF, or Vulkan has no device on a GPU.
func newGPURenderer(n platform.SurfaceNative) (gpuRenderer, error) {
	if n.DMABUF == nil {
		return nil, nil
	}
	r, err := vulkan.New(n.DMABUF)
	if errors.Is(err, vulkan.ErrNoGPU) {
		return nil, nil
	}
	return r, err
}
