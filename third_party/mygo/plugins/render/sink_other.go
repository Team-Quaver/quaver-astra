//go:build !(darwin && !ios) && !windows && !(linux && !android && (amd64 || arm64 || loong64))

package render

import (
	"context"
	"errors"
	"fmt"
)

// newVideoSink returns none: the system has no media framework MyGo
// encodes video with.
func newVideoSink(_ context.Context, spec videoSpec, d drawer) (sink, error) {
	return nil, fmt.Errorf("render: %w: no video encoder on this system: encode with Options{Encoder: render.FFmpeg}", errors.ErrUnsupported)
}
