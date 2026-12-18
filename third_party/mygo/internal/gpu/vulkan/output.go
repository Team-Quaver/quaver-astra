//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import "github.com/egoist/mygo/internal/scene"

// output is where a window's renderer shows its frames: DMA-BUFs the
// toolkit composites, or pixels in memory (dmabuf.go).
type output interface {
	// frame draws s and shows it.
	frame(s *scene.Scene) error
	// wide reports whether it takes frames of RGBA16Float.
	wide() bool
	// trim frees what it holds but what shows.
	trim()
	release()
	// name says what it is, for FrameInfo.
	name() string
}
