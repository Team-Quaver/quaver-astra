package ui

import (
	"encoding/binary"
	"hash/maphash"
	"math"
	"slices"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
)

// Mask is a layer of an element's mask (Element.Mask), as one image of
// CSS's mask-image, with its mask-composite and its mask-origin and
// mask-clip.
type Mask struct {
	// Image is what the layer masks by: the alpha of a LinearGradient,
	// RadialGradient or ConicGradient across Box, whatever its colors. A
	// gradient of one color, as LinearGradient{From: black, To: black},
	// shows all of Box.
	Image Gradient
	// Composite is how the layer goes with those after it in the list,
	// which are under it: MaskAdd, by default, shows what either shows.
	// The last layer's is not used.
	Composite MaskComposite
	// Box is the box the image lies across, nothing of the layer showing
	// outside it: the element's border box by default, or its padding box
	// or its content box.
	Box MaskBox
}

// MaskComposite is how a layer of a mask goes with the layers under it,
// as CSS's mask-composite: each point shows as much as the result there.
type MaskComposite uint8

const (
	// MaskAdd shows the layer over those under it: what either shows.
	MaskAdd MaskComposite = iota
	// MaskSubtract shows the layer where those under it do not.
	MaskSubtract
	// MaskIntersect shows the layer where those under it show too.
	MaskIntersect
	// MaskExclude shows the layer and those under it where the other does
	// not: what one of them shows, but not both.
	MaskExclude
)

// MaskBox is the box a layer of a mask lies across (Mask.Box), as CSS's
// mask-origin and mask-clip.
type MaskBox uint8

const (
	// MaskBorderBox is the element's box, its border included.
	MaskBorderBox MaskBox = iota
	// MaskPaddingBox is the box inside its border.
	MaskPaddingBox
	// MaskContentBox is the box inside its border and padding.
	MaskContentBox
)

// Mask masks the element and what is inside it by layers of masks, the
// first on top, each composited with those after it as its Composite
// says, as CSS's mask-image with mask-composite does: each point shows as
// much as the result's alpha there, and nothing shows outside the box (or
// its s.ClipInset). No layers takes the mask off. A list whose rows
// fade out at its top and bottom edges:
//
//	black := s.RGB(0, 0, 0)
//	fade := ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
//		{Color: s.Transparent, At: 0}, {Color: black, At: 0.1},
//		{Color: black, At: 0.9}, {Color: s.Transparent, At: 1},
//	}}
//	list.Mask(ui.Mask{Image: fade})
//
// A ring 1.5 DIPs wide, of a gradient, its middle cut out by a layer over
// the content box:
//
//	solid := ui.LinearGradient{From: black, To: black}
//	ring.Style(s.Radius(20), s.Padding(1.5), ui.GradientFill(rainbow)).Mask(
//		ui.Mask{Image: solid, Box: ui.MaskContentBox, Composite: ui.MaskExclude},
//		ui.Mask{Image: solid},
//	)
//
// Each thing drawn is masked on its own, rather than the element drawn
// into a layer first, as Opacity fades a group: where the mask lets a
// part through, a row's background shows what is under it too. One
// gradient across the border box masks on the GPU as it draws; other
// layers make a mask of their alpha, drawn once for each size the element
// paints at. What the mask hides still takes clicks.
func (el Element) Mask(layers ...Mask) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	x := e.x(id)
	if len(layers) == 0 {
		if x.more != &emptyMore {
			x.more.mask = nil
		}
	} else {
		x.moreOf().mask = &maskState{layers: slices.Clone(layers)}
	}
	e.mark(id, dirtyPaint)
	return el
}

// maskState is an element's mask (Element.Mask).
type maskState struct {
	layers []Mask
}

// masker is a node's mask (nodeExt.mask): an interface, so that apps
// without masks link neither maskState nor what pushes its clip.
type masker interface {
	pushMask(p *Painter, id nodeID, r Rect, radius float32, box Rect)
}

func (m *maskState) pushMask(p *Painter, id nodeID, r Rect, radius float32, box Rect) {
	p.pushMask(id, r, radius, box)
}

// clipSelf pushes the clip of the element id, painting, around all it
// paints: its ClipInset, and its mask. It reports whether any of it
// shows; its caller pops the clip either way.
func (p *Painter) clipSelf(id nodeID, box Rect, st *cstyle, xe *nodeExt) bool {
	r, radius := box, float32(0)
	if ci := st.ClipInset; ci.IsSet() {
		in := ci.Edges(box.W, box.H)
		r = Rect{box.X + in[3], box.Y + in[0], max(box.W-in[1]-in[3], 0), max(box.H-in[0]-in[2], 0)}
		radius = max(ci.Radius, 0)
	}
	if r.W <= 0 || r.H <= 0 {
		p.clip = Rect{}
		p.add(scene.Op{Kind: scene.OpPushClip})
		return false
	}
	p.clip = p.clip.Intersect(r)
	if xe != nil && xe.more.mask != nil {
		xe.more.mask.pushMask(p, id, r, radius, box)
	} else {
		p.pushClip(r, radius)
	}
	return !p.clip.Empty()
}

// insetHides reports whether the ClipInset of st hides p, a point in the
// box of its element.
func insetHides(st *cstyle, box Rect, p Point) bool {
	in := st.ClipInset.Edges(box.W, box.H)
	return !(Rect{box.X + in[3], box.Y + in[0], box.W - in[1] - in[3], box.H - in[0] - in[2]}).Contains(p)
}

// pushMask pushes the clip of id to r, its corners rounded by radius,
// within its box, masked by its layers (Element.Mask): one gradient
// across the box by the clip's paint, others by the alpha of a mask they
// draw.
func (p *Painter) pushMask(id nodeID, r Rect, radius float32, box Rect) {
	layers := p.e.ext[id].more.mask.(*maskState).layers
	if len(layers) == 1 && layers[0].Box == MaskBorderBox && layers[0].Image != nil {
		if _, stripes := layers[0].Image.(Stripes); !stripes {
			op := scene.Op{Kind: scene.OpPushClip, Rect: p.snap(box)}
			layers[0].Image.paintOp(p, &op)
			op.Rect, op.Radii, op.Continuous = p.snap(r), p.radii(radius), continuousCorners
			p.add(op)
			return
		}
	}
	p.pushMaskLayers(id, layers, r, radius, box)
}

// maskLayersMax is the largest width and height of the mask of layers,
// in pixels: larger elements are masked by one drawn smaller, stretched.
const maskLayersMax = 4096

// pushMaskLayers pushes the clip to r, its corners rounded by radius,
// within box, masked by the alpha of layers composited.
func (p *Painter) pushMaskLayers(id nodeID, layers []Mask, r Rect, radius float32, box Rect) {
	bp, rp := p.snap(box), p.snap(r.Intersect(box))
	w, h := int(min(bp.W, maskLayersMax)), int(min(bp.H, maskLayersMax))
	if w <= 0 || h <= 0 || rp.W <= 0 || rp.H <= 0 {
		p.clip = Rect{}
		p.add(scene.Op{Kind: scene.OpPushClip})
		return
	}
	kx, ky := float32(w)/bp.W, float32(h)/bp.H
	// The layers' ops in the pixels of the mask, as the painter makes them
	// at that scale, into a scene of their own.
	ps := p.e.pathState()
	if ps.maskScene == nil {
		ps.maskScene = &scene.Scene{}
	}
	s := ps.maskScene
	*s = scene.Scene{Width: w, Height: h, Ops: s.Ops[:0], Stops: s.Stops[:0]}
	savedScene, savedScale := p.s, p.scale
	p.s, p.scale = s, p.scale*kx
	st := p.e.paintStyle(id)
	for _, l := range layers {
		lb, radii := maskBox(st, box, l.Box)
		op := scene.Op{Kind: scene.OpFill, Opacity: 1, Rect: scene.Rect{
			X: (lb.X*savedScale - bp.X) * kx, Y: (lb.Y*savedScale - bp.Y) * ky,
			W: lb.W * savedScale * kx, H: lb.H * savedScale * ky}, Continuous: continuousCorners}
		for i, rr := range radii {
			op.Radii[i] = rr * savedScale * kx
		}
		if l.Image != nil {
			l.Image.paintOp(p, &op)
		} else {
			op.Rect = scene.Rect{} // nothing
		}
		s.Ops = append(s.Ops, op)
	}
	p.s, p.scale = savedScene, savedScale
	key := maskLayersKey(s, layers)
	img := p.e.keptMask(key)
	if img == nil {
		img = drawMaskLayers(s, layers)
		p.e.keepMask(key, img)
	}
	// The part of the mask under the clip.
	src := scene.Rect{X: (rp.X - bp.X) * kx, Y: (rp.Y - bp.Y) * ky, W: rp.W * kx, H: rp.H * ky}
	p.add(scene.Op{Kind: scene.OpPushClip, Rect: rp, Radii: p.radii(radius), Continuous: continuousCorners, ImageIdx: p.s.AddImage(img), Src: src})
}

// maskBox returns the box b of an element of style st whose border box is
// box, and the radii of its corners in DIPs, as CSS rounds the boxes
// inside a border and padding: each corner's radius less the wider of its
// two sides, as the inner edge of a border.
func maskBox(st *cstyle, box Rect, b MaskBox) (Rect, [4]float32) {
	r := scene.Rect{X: box.X, Y: box.Y, W: box.W, H: box.H}
	radii := scene.Corners(r, st.radii(), false)
	if b >= MaskPaddingBox && st.bordered() {
		r, radii = scene.InnerRadii(r, radii, st.borderSides())
	}
	if b >= MaskContentBox {
		pad := st.Padding
		r, radii = scene.InnerRadii(r, radii, [4]float32{pad.Top, pad.Right, pad.Bottom, pad.Left})
	}
	return Rect{r.X, r.Y, max(r.W, 0), max(r.H, 0)}, radii
}

// maskLayersKey returns the key of the mask of the ops of s, one for each
// of layers, by which keepMask keeps it.
func maskLayersKey(s *scene.Scene, layers []Mask) uint64 {
	var hs maphash.Hash
	hs.SetSeed(pathSeed)
	var buf [4]byte
	f := func(v float32) {
		binary.LittleEndian.PutUint32(buf[:], math.Float32bits(v))
		hs.Write(buf[:])
	}
	color := func(c scene.Color) { hs.Write([]byte{c.R, c.G, c.B, c.A}) }
	hs.WriteString("mask layers")
	f(float32(s.Width))
	f(float32(s.Height))
	for i, op := range s.Ops {
		hs.WriteByte(byte(layers[i].Composite))
		hs.WriteByte(byte(op.Paint))
		for _, v := range op.Radii {
			f(v)
		}
		f(op.Rect.X)
		f(op.Rect.Y)
		f(op.Rect.W)
		f(op.Rect.H)
		for _, v := range op.Gradient {
			f(v)
		}
		color(op.Color)
		color(op.Color2)
		for _, st := range s.Stops[op.Stops[0]:op.Stops[1]] {
			color(st.Color)
			f(st.At)
		}
	}
	return hs.Sum64()
}

// drawMaskLayers draws the ops of s, one for each of layers, each on its
// own, and returns their alphas composited from the last up as their
// Composite says, as an image's alpha.
func drawMaskLayers(s *scene.Scene, layers []Mask) *scene.Image {
	w, h := s.Width, s.Height
	n := w * h
	acc := make([]float32, n)
	dst := raster.NewImage(w, h)
	ops := s.Ops
	defer func() { s.Ops = ops }()
	for i := len(ops) - 1; i >= 0; i-- {
		clear(dst.Pix)
		s.Ops = ops[i : i+1]
		raster.Render(dst, s)
		bottom := i == len(ops)-1
		op := layers[i].Composite
		for j := range acc {
			src, d := float32(dst.Pix[4*j+3])/255, acc[j]
			switch {
			case bottom:
				d = src
			case op == MaskSubtract:
				d = src * (1 - d)
			case op == MaskIntersect:
				d = src * d
			case op == MaskExclude:
				d = src*(1-d) + d*(1-src)
			default:
				d = src + d*(1-src)
			}
			acc[j] = d
		}
	}
	pix := make([]byte, 4*n)
	for j, a := range acc {
		pix[4*j+3] = byte(max(0, min(a*255+0.5, 255)))
	}
	return scene.NewImageRGBA(w, h, pix)
}

// ClipPath restricts what fn draws to the inside of a path, by its
// FillRule (as SVG's clip-rule), its edges smoothed: a drawing cut to a
// polygon or to any outline, as CSS's and SVG's clip-path. Clips nest
// with those of Clip, and turn with a transform:
//
//	var star ui.Path
//	star.MoveTo(50, 0).LineTo(61, 35).LineTo(98, 35).LineTo(68, 57).LineTo(79, 91).
//		LineTo(50, 70).LineTo(21, 91).LineTo(32, 57).LineTo(2, 35).LineTo(39, 35).Close()
//	p.ClipPath(&star, func() {
//		p.FillGradient(r, ui.LinearGradient{From: gold, To: orange, Angle: 135}, 0)
//	})
//
// The clip is a mask of the path's coverage, made once for each shape and
// size it is drawn at.
func (p *Painter) ClipPath(path *Path, fn func()) {
	saved := p.clip
	f := &p.e.pathState().flat
	path.flatten(f, p.scale)
	p.pushPathClip(f)
	fn()
	p.popClip()
	p.clip = saved
}

// pathClipMax is the largest width and height of a path's clip mask, in
// device pixels: what a transform shows of a path larger still is cut.
const pathClipMax = 8192

// pushPathClip pushes a clip to the inside of the flattened path f, with
// a mask of its coverage, cached by its shape (engine.clipMask).
func (p *Painter) pushPathClip(f *flatPath) {
	if f.polys() == 0 {
		p.clip = Rect{}
		p.add(scene.Op{Kind: scene.OpPushClip})
		return
	}
	minX, minY := float32(math.MaxFloat32), float32(math.MaxFloat32)
	maxX, maxY := float32(-math.MaxFloat32), float32(-math.MaxFloat32)
	for _, pt := range f.pts {
		minX, maxX = min(minX, pt[0]), max(maxX, pt[0])
		minY, maxY = min(minY, pt[1]), max(maxY, pt[1])
	}
	// The points move to quarters of a pixel from the pixel grid, as
	// drawPath moves them, so that a path filled where it clips meets
	// its edges.
	gx, gy := float32(math.Floor(float64(minX))), float32(math.Floor(float64(minY)))
	for i, pt := range f.pts {
		f.pts[i] = [2]float32{gx + round((pt[0]-gx)*4)/4, gy + round((pt[1]-gy)*4)/4}
	}
	// A pixel of room around the path, transparent, which sampling the
	// mask between its pixels reaches; within what may show.
	x0, y0 := float64(gx-1), float64(gy-1)
	x1, y1 := math.Ceil(float64(maxX))+1, math.Ceil(float64(maxY))+1
	s := float64(p.scale)
	if v := p.clip; v != unbounded {
		// What shows, in the space the path is in, as the painter's clip
		// is, posed or not.
		x0, y0 = max(x0, math.Floor(float64(v.X)*s)-1), max(y0, math.Floor(float64(v.Y)*s)-1)
		x1, y1 = min(x1, math.Ceil(float64(v.X+v.W)*s)+1), min(y1, math.Ceil(float64(v.Y+v.H)*s)+1)
	}
	w, h := int(min(x1-x0, pathClipMax)), int(min(y1-y0, pathClipMax))
	if w <= 0 || h <= 0 {
		p.clip = Rect{}
		p.add(scene.Op{Kind: scene.OpPushClip})
		return
	}
	ox, oy := float32(x0), float32(y0)
	img := p.e.clipMask(f, ox, oy, w, h)
	r := scene.Rect{X: ox, Y: oy, W: float32(w), H: float32(h)}
	p.clip = p.clip.Intersect(Rect{ox / p.scale, oy / p.scale, float32(w) / p.scale, float32(h) / p.scale})
	p.add(scene.Op{Kind: scene.OpPushClip, Rect: r, ImageIdx: p.s.AddImage(img), Src: scene.Rect{W: float32(w), H: float32(h)}})
}

// pathClip is a mask a clip was cut to (Painter.ClipPath, Element.Mask),
// and the last paint that used it.
type pathClip struct {
	img  *scene.Image
	used uint64
}

// clipMask returns the w×h mask of the coverage of the path f from (x0,
// y0), in device pixels, as an image's alpha: the one made for the same
// shape lately, or a new one (keptMask).
func (e *engine) clipMask(f *flatPath, x0, y0 float32, w, h int) *scene.Image {
	var buf [8]byte
	var hs maphash.Hash
	hs.SetSeed(pathSeed)
	binary.LittleEndian.PutUint32(buf[:4], uint32(w))
	binary.LittleEndian.PutUint32(buf[4:], uint32(h))
	hs.Write(buf[:])
	for i := range f.polys() {
		for _, pt := range f.poly(i) {
			binary.LittleEndian.PutUint32(buf[:4], math.Float32bits(pt[0]-x0))
			binary.LittleEndian.PutUint32(buf[4:], math.Float32bits(pt[1]-y0))
			hs.Write(buf[:])
		}
		hs.WriteByte(0xff)
	}
	if f.evenOdd {
		hs.WriteByte(0xfe)
	}
	key := hs.Sum64()
	if img := e.keptMask(key); img != nil {
		return img
	}
	ps := e.pathState()
	z := &ps.raster
	z.Reset(w, h)
	fillInto(z, f, x0, y0)
	n := w * h
	if cap(ps.pix) < n {
		ps.pix = make([]byte, n)
	}
	cov := ps.pix[:n]
	fillMask(z, f, cov, w)
	pix := make([]byte, 4*n)
	for i, a := range cov {
		pix[4*i+3] = a
	}
	img := scene.NewImageRGBA(w, h, pix)
	e.keepMask(key, img)
	return img
}

// keptMask returns the mask of a clip kept by key (keepMask), made
// lately, or nil, which forgets the masks no paint used since the one
// before; the scenes that drew them keep them as long as they need.
func (e *engine) keptMask(key uint64) *scene.Image {
	ps := e.pathState()
	if c, ok := ps.clips[key]; ok {
		c.used = e.paints
		return c.img
	}
	// Sweep stale masks at most once a paint: entries made or used
	// in this paint carry used == e.paints, so rescanning between
	// their creations deletes nothing new, and N distinct masks in
	// one paint would otherwise scan O(N^2) entries.
	if ps.swept < e.paints {
		ps.swept = e.paints
		for k, c := range ps.clips {
			if c.used+1 < e.paints {
				delete(ps.clips, k)
			}
		}
	}
	return nil
}

// keepMask keeps img, the mask of a clip, by key, for keptMask.
func (e *engine) keepMask(key uint64, img *scene.Image) {
	ps := e.pathState()
	if ps.clips == nil {
		ps.clips = map[uint64]*pathClip{}
	}
	ps.clips[key] = &pathClip{img: img, used: e.paints}
}
