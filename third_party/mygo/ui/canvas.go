package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/scene"
)

// A Canvas is a bitmap that a painter draws, on the GPU where the window
// draws there: render to texture, as SkSurface, LÖVE's Canvas and raylib's
// RenderTexture2D. A view draws what seldom changes into one once, as a
// chart's grid or a map's ground, and shows it every frame for the price
// of an image; a pass of shaders draws into one that the next reads
// (ui/shader's Options.Images); or a drawing at a resolution of its own
// shows scaled, as pixel art scales up crisp (Bitmap.Pixelated).
//
// It keeps what was last drawn into it until Draw draws it anew, and
// shows anywhere a bitmap does, through Bitmap: an Image element, or
// Painter.Image and ImageRegion. Drawing it anew lays out and paints
// nothing else.
type Canvas struct {
	img *scene.Image
	bm  *Bitmap
	// own are the atlases of what Draw drew last (keep).
	own *scene.Owned
}

// NewCanvas returns a canvas of w×h pixels, transparent until drawn.
func NewCanvas(w, h int) *Canvas {
	img := scene.NewCanvas(max(w, 1), max(h, 1))
	return &Canvas{img: img, bm: &Bitmap{img: img, w: img.W, h: img.H}}
}

// Bitmap returns the bitmap the canvas shows as, for Image, Painter.Image
// and Painter.ImageRegion; make it Pixelated to scale pixel art up crisp.
func (cv *Canvas) Bitmap() *Bitmap { return cv.bm }

// Size returns the canvas's size in pixels, the units it is drawn in.
func (cv *Canvas) Size() (w, h int) { return cv.img.W, cv.img.H }

// Draw draws the canvas anew, cleared to transparent, with what fn paints
// with cp in the canvas's pixels, during the frame p paints: a Draw
// function's painter. What fn paints is what any painter paints: shapes,
// paths, text, images, parts of them, other canvases, shaders, under
// transforms and clips. Drawn, the canvas shows it from this frame on,
// wherever it shows: the renderers draw again what shows it, though what
// shows it paints nothing anew.
func (cv *Canvas) Draw(p *Painter, fn func(cp *Painter)) {
	if e := p.e; e.painting {
		e.canvasDraws = append(e.canvasDraws, canvasDraw{cv.img, func() { cv.Draw(&e.painter, fn) }})
	}
	s := cv.img.Scene
	s.Reset(cv.img.W, cv.img.H, scene.Color{})
	s.Scale = 1
	s.MaskAtlas, s.ColorAtlas, s.Text = p.s.MaskAtlas, p.s.ColorAtlas, p.s.Text
	cp := &Painter{e: p.e, s: s, prev: s, scale: 1, opacity: 1, clip: Rect{W: float32(cv.img.W), H: float32(cv.img.H)}}
	fn(cp)
	cv.keep()
	cv.img.Changed()
	// The frame's renderer draws it, before the frame: canvases drawn in
	// this one first, as they finish first.
	top := p.s
	if p.e.painter.s != nil {
		top = p.e.painter.s
	}
	top.Canvases = append(top.Canvases, cv.img)
}

// A canvasDraw is a canvas drawn as a frame paints, and how to draw it
// again (engine.canvasDraws): what the canvas holds points at the atlases
// as the try that drew it left them, which a try that paints again after
// making room in them moves, and masks they had no room for, it lacks.
type canvasDraw struct {
	img   *scene.Image
	again func()
}

// redrawCanvases draws again the canvases the try before drew that this
// one did not (engine.canvasRedo).
func (e *engine) redrawCanvases() {
	for _, d := range e.canvasRedo {
		if !slices.ContainsFunc(e.canvasDraws, func(c canvasDraw) bool { return c.img == d.img }) {
			d.again()
		}
	}
}

// keep has the canvas's scene keep the bitmaps of the glyphs and masks it
// draws, in atlases of its own (scene.Scene.Own). A renderer draws a
// canvas from its scene whenever it has not its texture: one made anew,
// as after the GPU went away, one that freed its textures while the
// window was idle, another window's, or the one a capture draws in
// memory. That may be long after Draw, when the atlases every window
// shares hold other glyphs where the canvas's were, and other masks.
func (cv *Canvas) keep() {
	if cv.own == nil {
		cv.own = &scene.Owned{}
	}
	cv.img.Scene.Own(cv.own)
}

// Accelerated reports whether the frame draws on a GPU: a drawing that
// only a GPU draws fast enough, as shaders over the whole window every
// frame, draws something plainer where it does not. A frame that drew
// otherwise than it was told, as the GPU went away or came back, paints
// again. A Tester's frames draw on the CPU.
func (p *Painter) Accelerated() bool {
	a, ok := p.e.host.(interface{ accelerated() bool })
	return ok && a.accelerated()
}

// accelerated reports whether the frame draws on a GPU (Painter.
// Accelerated). The first frame makes its GPU renderer as it paints
// rather than as it presents, to tell.
func (h *windowHost) accelerated() bool {
	if h.framing && !h.gpuTried && !h.waitGPU() {
		h.makeGPU()
	}
	if !h.rechecking {
		h.rechecking = true
		h.e.framed = append(h.e.framed, h.recheck)
	}
	h.told, h.toldAsked = h.gpu != nil && !software(h.gpu), true
	return h.told
}

// recheck paints the window again when the frame presented draws on a GPU
// and accelerated told its painters otherwise, or the other way round: the
// GPU went away or came back as it presented.
func (h *windowHost) recheck() {
	if h.toldAsked && h.told != (h.gpu != nil && !software(h.gpu)) {
		h.e.markAll(dirtyPaint)
	}
	h.toldAsked = false
}

// software reports whether a renderer draws on the CPU, as Direct3D's WARP.
func software(r gpuRenderer) bool {
	s, ok := r.(interface{ Software() bool })
	return ok && s.Software()
}
