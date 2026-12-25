// Package videobridge carries video pictures between package ui, which
// defines ui.VideoPicture, and package ui/video, which makes them. A
// picture holds a scene.Surface, which stays internal, so ui keeps the
// picture's fields unexported and registers the function that boxes one
// here, for ui/video's constructors to call.
package videobridge

import "github.com/egoist/mygo/internal/scene"

// A Picture is a frame of video where its engine left it, as a
// ui.VideoPicture holds one.
type Picture struct {
	Surface *scene.Surface
	W, H    int
	// RGBA converts it to premultiplied RGBA, for the CPU renderer,
	// captures and smaller levels, into dst when it has room. Nil for a
	// picture only on the GPU.
	RGBA func(dst []byte) []byte
}

// Box is set by package ui, which returns the ui.VideoPicture that holds
// p as one of its own.
var Box func(p *Picture) any

// New returns the ui.VideoPicture that holds p.
func New(p *Picture) any {
	if Box == nil {
		panic("videobridge: package ui does not link it")
	}
	return Box(p)
}
