package ui

import (
	"encoding/binary"
	"hash/maphash"
	"image"
	"image/color"
	_ "image/gif"  // DecodeBitmap
	_ "image/jpeg" // DecodeBitmap
	_ "image/png"  // DecodeBitmap
	"math"
	"slices"
	"sync/atomic"

	"github.com/egoist/mygo/internal/imagesrc"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/svg"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/internal/texture"
	"github.com/egoist/mygo/style"
)

// Bitmap is a raster image to show with Image. Make it once, outside the
// view: converting an image is not free.
type Bitmap struct {
	imageMark
	img       *scene.Image
	w, h      int
	pixelated bool
	// levels are the bitmap halved again and again, made as it shows
	// smaller, for drawing it smoothly: levels[k] is 2^(k+1) times
	// smaller. fresh counts the levels made from the current picture;
	// Update keeps the others to redo in place, so their textures stay
	// too. released says ReleasePixels dropped the pixels of the picture
	// and of the levels, which GPU renderers upload again from remake.
	levels   []*scene.Image
	fresh    int
	released bool
	// views are the Images showing it, which Update paints again;
	// videoPix are the pixels a frame of video was converted into, and
	// chroma the chroma of an I420 frame, interleaved as NV12's
	// (UpdateYUV).
	views    []Element
	videoPix []byte
	chroma   []byte
	// remake makes the pixels again after ReleasePixels: it decodes again
	// the data DecodeBitmap decoded, or converts again the image a bitmap
	// NewBitmap made was made of, once ReleasePixels took it (source), or
	// calls the restore of ReleasePixelsWith. It
	// is nil for canvases' bitmaps and ones Update changed, which keep
	// their pixels. A function, so that apps that decode no bitmap do not
	// link decoding.
	remake func() (*scene.Image, error)
	// kept says Update or a frame of video gave the bitmap a picture of
	// its own, whose pixels it keeps: ReleasePixelsWith leaves them.
	kept bool
	// source returns the image NewBitmap converted while the app keeps
	// it, and nil once it no longer does: a weak reference, which keeps
	// nothing, for ReleasePixels to convert it again from. nil for an
	// image of a type of its own, and other bitmaps.
	source func() image.Image
}

// NewBitmap converts img. The bitmap keeps no reference to img, unless
// ReleasePixels has it convert img again when it needs the pixels.
func NewBitmap(img image.Image) *Bitmap {
	s := scene.NewImage(img)
	return &Bitmap{img: s, w: s.W, h: s.H, source: weakImage(img)}
}

// DecodeBitmap decodes a PNG, JPEG or GIF image (its first frame). A JPEG
// photo shows upright, as its camera's EXIF orientation says. The bitmap
// keeps data, without a copy, to decode it again after ReleasePixels.
func DecodeBitmap(data []byte) (*Bitmap, error) {
	s, err := decodeImage(data)
	if err != nil {
		return nil, err
	}
	return &Bitmap{img: s, w: s.W, h: s.H, remake: func() (*scene.Image, error) { return decodeImage(data) }}, nil
}

// Size returns the bitmap's size in pixels, which Image shows as DIPs.
func (b *Bitmap) Size() (w, h int) { return b.w, b.h }

// Pixelated draws the bitmap's pixels as squares where it shows larger
// than its size, as pixel art draws. Where it shows smaller, it is as
// smooth as any. It returns the bitmap.
func (b *Bitmap) Pixelated() *Bitmap {
	b.pixelated = true
	return b
}

// SVG is a vector image: an icon, a logo, an illustration, sharp at any
// size. Parse it once, outside the view, and show it with Icon, in the
// color of the text, or with Image, in its own colors.
type SVG struct {
	imageMark
	doc  *svg.Doc
	id   uint64
	w, h float32
	// scheme is the color scheme it draws in: the theme's, or the one
	// WithDark fixes.
	scheme svgScheme
}

type svgScheme uint8

const (
	schemeTheme svgScheme = iota
	schemeLight
	schemeDark
)

// WithDark returns the SVG drawn in the dark color scheme when dark, and
// in the light one when not, whatever the theme: its media queries for
// prefers-color-scheme: dark match the dark one. An SVG ParseSVG returns
// follows the theme (Theme.Dark) where Image and Icon show it, and draws
// in the light scheme in SVG.Image. The two share the parsed document.
func (s *SVG) WithDark(dark bool) *SVG {
	if s == nil {
		return nil
	}
	c := *s
	c.scheme = schemeLight
	if dark {
		c.scheme = schemeDark
	}
	return &c
}

// darkIn reports whether the SVG draws in the dark color scheme under a
// theme that is dark or not, where that changes what it draws.
func (s *SVG) darkIn(themeDark bool) bool {
	if !s.doc.UsesColorScheme() {
		return false
	}
	return s.scheme == schemeDark || s.scheme == schemeTheme && themeDark
}

var lastSVG atomic.Uint64

// ParseSVG parses an SVG document.
func ParseSVG(data []byte) (*SVG, error) {
	d, err := svg.Parse(data)
	if err != nil {
		return nil, err
	}
	w, h := d.Size()
	return &SVG{doc: d, id: lastSVG.Add(1), w: float32(w), h: float32(h)}, nil
}

// MustParseSVG is ParseSVG for SVGs that are part of the program: it
// panics on one in error.
func MustParseSVG(data []byte) *SVG {
	s, err := ParseSVG(data)
	if err != nil {
		panic("ui: " + err.Error())
	}
	return s
}

// Size returns the size the SVG says it has, which Image shows as DIPs:
// none for a nil SVG.
func (s *SVG) Size() (w, h float32) {
	if s == nil {
		return 0, 0
	}
	return s.w, s.h
}

// Unsupported lists what the SVG has that MyGo leaves out as it draws it:
// nothing for a nil SVG.
func (s *SVG) Unsupported() []string {
	if s == nil {
		return nil
	}
	return s.doc.Unsupported()
}

// Image draws the SVG in its own colors to an image of w by h pixels,
// fitting it in them as its preserveAspectRatio says, with current for
// currentColor, black when nil, in the light color scheme unless
// WithDark says otherwise: for what takes pixels rather than an
// element, as mygo.NewMenuIconSVG draws a menu's icon. Painter.Icon and
// Icon draw it in the window, at the display's scale.
func (s *SVG) Image(w, h int, current color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, max(w, 0), max(h, 0)))
	if s == nil || w <= 0 || h <= 0 {
		return img
	}
	cur := color.NRGBA{A: 255}
	if current != nil {
		cur = color.NRGBAModel.Convert(current).(color.NRGBA)
	}
	s.doc.Draw(img, s.options(cur, s.darkIn(false), text.Shared()))
	return img
}

func (s *SVG) options(current color.NRGBA, dark bool, sys *text.System) svg.Options {
	return svg.Options{Current: current, Dark: dark && s.doc.UsesColorScheme(), Fonts: svgFonts{sys}}
}

// svgFonts lays out and rasterizes the text of SVGs with the system's text
// stack.
type svgFonts struct{ sys *text.System }

func (f svgFonts) line(s string, font svg.Font) *text.Line {
	l := f.sys.Shape(text.Params{Text: s, NoWrap: true, KeepSpaces: true, Style: text.Style{
		Family: font.Family, Size: float32(font.Size), Weight: font.Weight, Italic: font.Italic, LetterSpacing: float32(font.LetterSpacing),
	}})
	if len(l.Lines) == 0 {
		return nil
	}
	return &l.Lines[0]
}

func (f svgFonts) Measure(s string, font svg.Font) (advance, ascent, descent float64) {
	line := f.line(s, font)
	if line == nil {
		return 0, 0, 0
	}
	for _, g := range line.Glyphs {
		advance += float64(g.Advance)
	}
	return advance, float64(line.Ascent), float64(line.Descent)
}

func (f svgFonts) Rasterize(s string, font svg.Font, x, stroke float64) svg.Bitmap {
	line := f.line(s, font)
	if line == nil {
		return svg.Bitmap{}
	}
	type glyph struct {
		r   image.Rectangle
		pix []byte
	}
	var glyphs []glyph
	var bounds image.Rectangle
	for _, g := range line.Glyphs {
		if g.Object || g.Font == nil {
			continue
		}
		pen := x + float64(line.X+g.X)
		ix := math.Floor(pen)
		left, top, w, h, pix := f.sys.GlyphBitmap(g.Font, g.ID, 1, float32(pen-ix), float32(stroke))
		if w <= 0 || h <= 0 {
			continue
		}
		dy := int(math.Round(float64(g.Y - line.Baseline)))
		r := image.Rect(int(ix)+left, top+dy, int(ix)+left+w, top+dy+h)
		glyphs = append(glyphs, glyph{r, pix})
		bounds = bounds.Union(r)
	}
	if bounds.Empty() {
		return svg.Bitmap{}
	}
	w := bounds.Dx()
	pix := make([]byte, w*bounds.Dy())
	for _, g := range glyphs {
		gw := g.r.Dx()
		for y := range g.r.Dy() {
			dst := pix[(g.r.Min.Y-bounds.Min.Y+y)*w+g.r.Min.X-bounds.Min.X:]
			for x, v := range g.pix[y*gw : (y+1)*gw] {
				dst[x] = uint8(min(int(dst[x])+int(v), 255))
			}
		}
	}
	return svg.Bitmap{Left: bounds.Min.X, Top: bounds.Min.Y, W: w, H: bounds.Dy(), Pix: pix}
}

// Fit says how an image fills its element.
type Fit uint8

const (
	// Contain scales the image to fit inside the element, keeping its
	// aspect ratio.
	Contain Fit = iota
	// Cover scales the image to cover the element, cropping it.
	Cover
	// FillBox stretches the image to the element.
	FillBox
	// ScaleDown shows the image at its own size, or as Contain where that
	// is smaller.
	ScaleDown
	// NaturalSize shows the image at its own size, centered and cropped.
	NaturalSize
)

// ImageSource is what Image shows: a *Bitmap, an *SVG in its own colors,
// or a *native.Texture, which a native module draws into on the GPU.
type ImageSource interface{ imagesrc.Source }

// imageMark makes the types embedding it ImageSources.
type imageMark = imagesrc.Mark

// imageState is what an Image element shows.
type imageState struct {
	e    *engine
	el   Element
	id   nodeID
	src  ImageSource
	fit  Fit
	gray bool
	// pos is where ObjectPosition places the picture, from the middle of
	// the room around it.
	pos [2]float32
	// sized says the element has its picture's size as its own.
	sized bool
	// changed and paint are its ContentTransition's, nil without one:
	// changed starts it as the source changes from old, and paint paints
	// it in r, while it moves.
	changed func(old ImageSource)
	paint   func(p *Painter, r Rect) bool
}

func (st *imageState) contentTransition(cm *contentMotion) {
	e, id := st.e, st.id
	st.changed = func(old ImageSource) { cm.changePicture(e, id, old) }
	st.paint = func(p *Painter, r Rect) bool {
		_, v, ok := e.contentMoving(id)
		if ok {
			cm.paintImage(p, v, st.src, r, st.fit)
		}
		return ok
	}
}

// ImageValue is what Image takes: a *Bitmap, an *SVG or a
// *native.Texture, or a function, signal, memo or Async giving an
// ImageSource, which it follows.
type ImageValue interface {
	*Bitmap | *SVG | *texture.Texture | func() ImageSource | *Signal[ImageSource] | *Memo[ImageSource] | *Async[ImageSource]
}

// Image returns an element showing a bitmap, an SVG in its own colors or
// the frames a native module draws into a texture, at its own size in
// DIPs unless its style sizes it, fitted as Fit says (Contain by
// default). A texture's size is its last frame's, in pixels, as a
// bitmap's: size its Image with its style, as it has none before its
// first frame.
//
// Given a function, signal or memo of its source, it follows it, at the
// size of the picture it shows unless its style sizes it, and a
// ContentTransition fades from one picture to the next:
//
//	ui.Image(func() ui.ImageSource { return photos[shown.Get()] }).ContentTransition(ui.ContentTransition{})
func Image[V ImageValue](src V) *ImageElement {
	switch x := any(src).(type) {
	case *Bitmap:
		return bitmapImage(x)
	case *SVG:
		return svgImage(x)
	}
	return boundImage(any(src))
}

// bitmapImage, svgImage and boundImage are Image of a bitmap, of an SVG
// and of a function, signal or memo: apart, so that apps that show only
// pictures of their own do not link following them.
func bitmapImage(b *Bitmap) *ImageElement {
	st := newImage()
	if b != nil {
		st.src = b
	}
	return st.made()
}

func svgImage(s *SVG) *ImageElement {
	st := newImage()
	if s != nil {
		st.src = s
	}
	return st.made()
}

func boundImage(src any) *ImageElement {
	st := newImage()
	var get func() ImageSource
	switch x := src.(type) {
	case func() ImageSource:
		get = x
	case interface{ Get() ImageSource }:
		get = x.Get
	case ImageSource: // a texture, which shows its frames as they come
		st.src = x
		return st.made()
	}
	follow(func() { src := get(); untracked(func() { st.set(src) }) })
	return st.made()
}

// newImage makes an Image's element, which made finishes once it has its
// source: apart from Image, so that each type it takes does not make a
// copy of them.
func newImage() *imageState {
	c := here()
	el := c.add(kindBox).Role(RoleImage)
	st := &imageState{e: c.e, el: el, id: el.id}
	c.e.x(el.id).widget = st
	return st
}

func (st *imageState) made() *ImageElement {
	e, el, id := st.e, st.el, st.id
	// Its picture's size is the element's.
	el.baseStyle(imageSize(st.src))
	st.sized = true
	st.view(st.src)
	// The bitmap it shows, which may outlive it, forgets it as it goes.
	OnCleanup(func() { st.unview(st.src) })
	el.Draw(func(p *Painter, r Rect) {
		// The style's corners round the picture, where it shows.
		// An SVG's currentColor is the element's text color, as an Icon's.
		p.imageRadii, p.imageGray, p.imageCurrent, p.imagePos = e.style(id).radii(), st.gray, e.textStyleOf(id).color, st.pos
		if st.paint == nil || !st.paint(p, r) {
			p.Image(st.src, r, st.fit)
		}
		p.imageRadii, p.imageGray, p.imageCurrent, p.imagePos = [4]float32{}, false, style.Color{}, [2]float32{}
	})
	return &ImageElement{Element: el, st: st}
}

// set shows src, which a function, signal or memo gave.
func (st *imageState) set(src ImageSource) {
	if b, ok := src.(*Bitmap); ok && b == nil {
		src = nil
	} else if s, ok := src.(*SVG); ok && s == nil {
		src = nil
	}
	if src == st.src {
		return
	}
	old := st.src
	e := st.e
	if st.changed != nil {
		st.changed(old)
	}
	st.src = src
	st.unview(old)
	st.view(src)
	if st.sized && sizeOf(old) != sizeOf(src) {
		st.resize(src)
	}
	e.mark(st.id, dirtyPaint)
}

// imageSize returns the style of an Image showing src: its size.
func imageSize(src ImageSource) style.Attr {
	s := sizeOf(src)
	return style.Of(style.Width(style.Length(max(s[0], 0.01))), style.Height(style.Length(max(s[1], 0.01))), naturalAttr(true))
}

// resize has the element take the size of src, as its own: but where
// its style sizes it.
func (st *imageState) resize(src ImageSource) {
	e, id := st.e, st.id
	n := e.n(id)
	n.base = e.styles.with(n.base, imageSize(src))
	e.setStyle(id, e.composeStyle(id))
}

// view has Bitmap.Update paint the image again, while it shows src.
func (st *imageState) view(src ImageSource) {
	if b, ok := src.(*Bitmap); ok && b != nil {
		if slices.Contains(b.views, st.el) {
			return
		}
		b.views = append(b.views, st.el)
	}
}

// unview has Bitmap.Update paint the image no more, as it shows src no
// longer.
func (st *imageState) unview(src ImageSource) {
	if b, ok := src.(*Bitmap); ok && b != nil {
		b.views = slices.DeleteFunc(b.views, func(el Element) bool { return el == st.el })
	}
}

// displaySize fits video with non-square pixels without changing the
// source rectangle in the decoded image.
func (b *Bitmap) displaySize() [2]float32 {
	if b.img != nil && b.img.Surface != nil {
		if d := b.img.Surface.DisplaySize; d[0] > 0 && d[1] > 0 {
			return d
		}
	}
	return [2]float32{float32(b.w), float32(b.h)}
}

// sizeOf returns the size of src, none for nil.
func sizeOf(src ImageSource) [2]float32 {
	switch s := src.(type) {
	case *Bitmap:
		if s != nil {
			return s.displaySize()
		}
	case *SVG:
		if s != nil {
			return [2]float32{s.w, s.h}
		}
	case nil:
	default:
		if t := textureOn.Load(); t != nil {
			return t.size(src)
		}
	}
	return [2]float32{}
}

// ImageElement is an Image.
type ImageElement struct {
	Element
	st *imageState
}

// Fit sets how the image fills the element.
func (i *ImageElement) Fit(f Fit) *ImageElement {
	i.st.fit = f
	i.Repaint()
	return i
}

// ObjectPosition places the picture in the element where Fit leaves room
// around it, or crops it, as CSS's object-position: x and y are fractions
// of that room across and down, 0 by the left or top edge, 1 by the right
// or bottom one, and 0.5, as by default, in the middle. An avatar's face,
// near the top of its photo, stays in view with
//
//	ui.Image(photo).Fit(ui.Cover).ObjectPosition(0.5, 0.15)
//
// as object-position: 50% 15%. Values beyond 0 and 1 move the picture
// further, past the element's edges.
func (i *ImageElement) ObjectPosition(x, y float32) *ImageElement {
	if x != x || y != y || math.IsInf(float64(x), 0) || math.IsInf(float64(y), 0) {
		panic("ui: ObjectPosition of a number that is not finite")
	}
	i.st.pos = [2]float32{x - 0.5, y - 0.5}
	i.Repaint()
	return i
}

// Grayscale shows the image in shades of gray while v is true, as a
// picture of something unavailable.
func (i *ImageElement) Grayscale[V BoolValue](v V) *ImageElement {
	st, el := i.st, i.Element
	bindBool(v, func(on bool) {
		st.gray = on
		el.Repaint()
	})
	return i
}

// SVGValue is what Icon takes: an *SVG, or a function, signal, memo or
// Async giving one, which it follows.
type SVGValue interface {
	*SVG | func() *SVG | *Signal[*SVG] | *Memo[*SVG] | *Async[*SVG]
}

// Icon returns an element showing an SVG's shapes in the color of the
// text, which it inherits as text does, whatever colors the SVG has. It is
// as high as the font size, keeping the SVG's aspect ratio, unless its
// style sizes it.
//
// Given a function, signal or memo of its SVG, it follows it; a
// ContentTransition has the old icon shrink away as the new one grows
// in, as SwiftUI's replace symbol effect:
//
//	ui.Icon(func() *ui.SVG {
//		if playing.Get() {
//			return pauseIcon
//		}
//		return playIcon
//	}).ContentTransition(ui.ContentTransition{})
func Icon[V SVGValue](v V) Element {
	if s, ok := any(v).(*SVG); ok {
		st := newIcon()
		st.s = s
		return st.el
	}
	return boundIcon(any(v))
}

// boundIcon is Icon of a function, signal or memo, apart as boundImage.
func boundIcon(v any) Element {
	st := newIcon()
	var get func() *SVG
	switch x := v.(type) {
	case func() *SVG:
		get = x
	case interface{ Get() *SVG }:
		get = x.Get
	}
	follow(func() { s := get(); untracked(func() { st.set(s) }) })
	return st.el
}

// newIcon makes an Icon's element, apart from Icon as newImage.
func newIcon() *iconState {
	c := here()
	el := c.add(kindBox)
	e, id := c.e, el.id
	st := &iconState{e: e, el: el, id: id}
	e.x(id).widget = st
	// Assistive technology reads one with a Label as an image, and skips
	// one without, which only decorates.
	el.Role(RoleImage)
	el.baseStyle(style.AlignSelf(style.Center))
	el.Draw(func(p *Painter, r Rect) {
		c := e.textStyleOf(id).color
		if st.paint == nil || !st.paint(p, r, c) {
			p.Icon(st.s, r, c)
		}
	})
	return st
}

// iconState is an Icon's SVG, which sizes it: as high as its font size,
// which its style may set, keeping the SVG's aspect ratio.
type iconState struct {
	e  *engine
	el Element
	id nodeID
	s  *SVG
	// changed and paint are its ContentTransition's, as an Image's.
	changed func(old *SVG)
	paint   func(p *Painter, r Rect, c style.Color) bool
}

func (st *iconState) contentTransition(cm *contentMotion) {
	e, id := st.e, st.id
	st.changed = func(old *SVG) {
		var o ImageSource
		if old != nil {
			o = old
		}
		cm.changePicture(e, id, o)
	}
	st.paint = func(p *Painter, r Rect, c style.Color) bool {
		_, v, ok := e.contentMoving(id)
		if ok {
			cm.paintIcon(p, v, st.s, r, c)
		}
		return ok
	}
}

// set shows s, which a function, signal or memo gave.
func (st *iconState) set(s *SVG) {
	if s == st.s {
		return
	}
	old, e := st.s, st.e
	if st.changed != nil {
		st.changed(old)
	}
	st.s = s
	if old == nil || s == nil || old.w*s.h != s.w*old.h {
		e.mark(st.id, dirtyLayout|dirtyPaint)
	} else {
		e.mark(st.id, dirtyPaint)
	}
}

func (z *iconState) measureContent(maxW, maxH float32) (float32, float32) {
	size := z.e.theme.FontSize
	if st := z.e.textStyleOf(z.id); st.ts.Size > 0 {
		size = st.ts.Size
	}
	w := size
	if z.s != nil && z.s.h > 0 {
		w = size * z.s.w / z.s.h
	}
	return w, size
}

// fitted returns where an image w×h DIPs shows in box as fit says,
// placed as the Image element painting it says (imagePos).
func (p *Painter) fitted(box Rect, w, h float32, fit Fit) Rect {
	r := fitIn(box, w, h, fit)
	if pos := p.imagePos; pos != [2]float32{} && r != box {
		r.X, r.Y = box.X+(box.W-r.W)*(0.5+pos[0]), box.Y+(box.H-r.H)*(0.5+pos[1])
	}
	return r
}

// fitIn returns where an image w×h DIPs shows in box as fit says.
func fitIn(box Rect, w, h float32, fit Fit) Rect {
	if w <= 0 || h <= 0 || fit == FillBox {
		return box
	}
	scale := float32(1)
	switch fit {
	case Contain:
		scale = min(box.W/w, box.H/h)
	case Cover:
		scale = max(box.W/w, box.H/h)
	case ScaleDown:
		scale = min(box.W/w, box.H/h, 1)
	}
	w, h = w*scale, h*scale
	return Rect{box.X + (box.W-w)/2, box.Y + (box.H-h)/2, w, h}
}

// Image paints a bitmap, an SVG in its own colors or a texture's last
// frame in box, fitted as fit says.
func (p *Painter) Image(src ImageSource, box Rect, fit Fit) {
	switch s := src.(type) {
	case nil:
	default:
		if t := textureOn.Load(); t != nil {
			t.paint(p, src, box, fit)
		}
	case *Bitmap:
		if s == nil || s.w == 0 || s.h == 0 {
			return
		}
		iw, ih := float32(s.w), float32(s.h)
		size := s.displaySize()
		dst := p.fitted(box, size[0], size[1], fit)
		img, pixelated := s.img, s.pixelated
		if d := p.snap(dst); d.W > 0 && d.H > 0 {
			// Far smaller than its pixels, a level of it, as smooth; any
			// smaller than its pixels, smooth, not pixelated.
			shrink := p.shrink(iw, ih, dst)
			if shrink > 1 {
				pixelated = false
			}
			if shrink >= 2 {
				img = s.smaller(shrink)
				iw *= float32(img.W) / float32(s.img.W)
				ih *= float32(img.H) / float32(s.img.H)
			}
		}
		p.image(img, box, dst, iw, ih, pixelated)
	case *SVG:
		if s == nil || s.w <= 0 || s.h <= 0 {
			return
		}
		dst := p.fitted(box, s.w, s.h, fit)
		d := p.snap(dst)
		w, h := int(d.W), int(d.H)
		if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
			return
		}
		current := color.NRGBA{A: 255}
		if s.doc.UsesCurrentColor() && p.imageCurrent != (style.Color{}) {
			c := p.e.theme.Resolve(p.imageCurrent)
			current = color.NRGBA{c.R, c.G, c.B, c.A}
		}
		img := p.e.picture(s, pictureKey{doc: s.doc, w: w, h: h, dark: s.darkIn(p.e.theme.Dark), stretch: fit == FillBox, current: current}, p.at)
		p.image(img, box, dst, float32(w), float32(h), false)
	}
}

// shrink returns how many times smaller than its w×h pixels a picture shows
// at dst: by dst's size alone, whose snapped one is a pixel more or less as
// it moves, without what float32's rounding leaves 4 times short of 4.
func (p *Painter) shrink(w, h float32, dst Rect) float32 {
	return round(min(w/(dst.W*p.scale), h/(dst.H*p.scale))*1024) / 1024
}

// image paints img, iw×ih in its pixels, at dst, clipped to box.
func (p *Painter) image(img *scene.Image, box, dst Rect, iw, ih float32, pixelated bool) {
	d := p.snap(dst)
	b := p.snap(box)
	shown := scene.Rect{X: max(d.X, b.X), Y: max(d.Y, b.Y)}
	shown.W = min(d.X+d.W, b.X+b.W) - shown.X
	shown.H = min(d.Y+d.H, b.Y+b.H) - shown.Y
	if shown.W <= 0 || shown.H <= 0 || d.W <= 0 || d.H <= 0 {
		return
	}
	sx, sy := iw/d.W, ih/d.H
	src := scene.Rect{X: (shown.X - d.X) * sx, Y: (shown.Y - d.Y) * sy, W: shown.W * sx, H: shown.H * sy}
	op := scene.Op{Kind: scene.OpImage, Rect: shown, ImageIdx: p.s.AddImage(img), Src: src, Pixelated: pixelated, Grayscale: p.imageGray}
	if p.imageRadii != [4]float32{} {
		op.Radii, op.Continuous = p.pixelRadii(p.imageRadii), continuousCorners
	}
	p.add(op)
}

// pictureKey identifies the picture of an SVG drawn w×h pixels, with
// current for its currentColor: of its document, which the copies
// WithDark makes share, in a scheme.
type pictureKey struct {
	doc           *svg.Doc
	w, h          int
	dark, stretch bool
	current       color.NRGBA
}

// picture is the picture of an SVG at a size in a color, the element
// that drew it, and whether others show it too.
type picture struct {
	img    *scene.Image
	by     nodeID
	shared bool
	// used is the frame that last painted it (sweepPictures).
	used uint64
}

// pictureOf is an element's picture of an SVG at a size, in whatever
// color: its key's current is zero.
type pictureOf struct {
	k  pictureKey
	by nodeID
}

// picture returns the picture of SVG s at a size in a color for element
// by, drawing it once. By's own picture in another color, which no other
// element shows, is drawn again in its texture; one others show stays as
// it is, as frames may copy them without drawing them again.
func (e *engine) picture(s *SVG, k pictureKey, by nodeID) *scene.Image {
	if e.pictures == nil {
		e.pictures = map[pictureKey]*picture{}
		e.picturesBy = map[pictureOf]pictureKey{}
	}
	now := uint64(e.stats.Frames)
	if pic, ok := e.pictures[k]; ok {
		if pic.by != by {
			pic.shared = true
		}
		pic.used = now
		return pic.img
	}
	e.sweepPictures(now)
	of := pictureOf{k, by}
	of.k.current = color.NRGBA{}
	pic := &picture{by: by, used: now}
	if old, ok := e.picturesBy[of]; ok && e.pictures[old] != nil && e.pictures[old].by == by && !e.pictures[old].shared {
		pic = e.pictures[old]
		delete(e.pictures, old)
		clear(pic.img.Pix)
	} else {
		pic.img = scene.NewImageRGBA(k.w, k.h, make([]byte, k.w*k.h*4))
	}
	e.pictures[k], e.picturesBy[of] = pic, k
	o := s.options(k.current, k.dark, e.text)
	o.Stretch = k.stretch
	k.doc.Draw(&image.RGBA{Pix: pic.img.Pix, Stride: k.w * 4, Rect: image.Rect(0, 0, k.w, k.h)}, o)
	pic.img.Changed()
	return pic.img
}

// sweepPictures forgets the pictures no frame painted lately, as the
// colors a color's transition went through, once there are many: those
// an element still shows stay in its scene, and are drawn again if it
// paints again.
func (e *engine) sweepPictures(now uint64) {
	if len(e.pictures) < e.picturesMax {
		return
	}
	for k, pic := range e.pictures {
		if pic.used+2 < now {
			delete(e.pictures, k)
		}
	}
	for of, k := range e.picturesBy {
		if pic := e.pictures[k]; pic == nil || pic.by != of.by {
			delete(e.picturesBy, of)
		}
	}
	e.picturesMax = max(2*len(e.pictures), 32)
}

var svgSeed = maphash.MakeSeed()

// Icon paints an SVG's shapes fitted in r, in c, from a mask the text
// system keeps in its atlas: once there, the GPU draws it in any color
// without drawing its shapes again.
func (p *Painter) Icon(s *SVG, r Rect, c style.Color) {
	c = p.e.theme.Resolve(c)
	if s == nil || c.A == 0 {
		return
	}
	d := p.snap(fitIn(r, s.w, s.h, Contain))
	w, h := int(d.W), int(d.H)
	if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
		return
	}
	dark := s.darkIn(p.e.theme.Dark)
	var buf [17]byte
	buf[0] = 's'
	if dark {
		buf[0] = 'S'
	}
	binary.LittleEndian.PutUint64(buf[1:], s.id)
	binary.LittleEndian.PutUint32(buf[9:], uint32(w))
	binary.LittleEndian.PutUint32(buf[13:], uint32(h))
	sys := p.e.text
	gi := sys.Mask(maphash.Bytes(svgSeed, buf[:]), func() (int, int, []byte) {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		s.doc.Draw(img, s.options(color.NRGBA{A: 255}, dark, sys))
		mask := make([]byte, w*h)
		for i := range mask {
			mask[i] = img.Pix[i*4+3]
		}
		return w, h, mask
	})
	if !gi.OK {
		return
	}
	start := int32(len(p.s.Glyphs))
	c = c.Alpha(p.opacity)
	p.s.Glyphs = append(p.s.Glyphs, scene.Glyph{X: d.X, Y: d.Y, W: float32(gi.W), H: float32(gi.H), U: gi.X, V: gi.Y, UW: gi.W, VH: gi.H, Color: sceneColor(c), Shape: true})
	p.s.Ops = append(p.s.Ops, scene.Op{Kind: scene.OpGlyphs, Start: start, End: start + 1, Transform: p.xf})
}

// ImageRegion paints the part src of a bitmap, in its pixels (empty for
// all of it), stretched over dst, in DIPs: a tile of a larger image, as a
// terminal places an image's part in a cell. A dst out of view paints
// nothing.
//
// Options flip the part and tint it, as a sprite facing the other way or
// fading:
//
//	p.ImageRegion(sheet, frame, dst, ui.ImageOptions{FlipX: left, Tint: s.RGBA(255, 255, 255, 0.5)})
func (p *Painter) ImageRegion(b *Bitmap, src, dst Rect, opts ...ImageOptions) {
	if b == nil || b.w == 0 || b.h == 0 {
		return
	}
	if src.W <= 0 || src.H <= 0 {
		src = Rect{W: float32(b.w), H: float32(b.h)}
	}
	d := p.snap(dst)
	if d.W <= 0 || d.H <= 0 || p.outOfView(d) {
		return
	}
	// Far smaller than its pixels, a level of the bitmap, as smooth.
	img, pixelated := b.img, b.pixelated
	sr := scene.Rect{X: src.X, Y: src.Y, W: src.W, H: src.H}
	if shrink := p.shrink(src.W, src.H, dst); shrink > 1 {
		pixelated = false
		if shrink >= 2 {
			img = b.smaller(shrink)
			// Pixels of the bitmap to those of the level shown.
			kx, ky := float32(img.W)/float32(b.img.W), float32(img.H)/float32(b.img.H)
			sr = scene.Rect{X: src.X * kx, Y: src.Y * ky, W: src.W * kx, H: src.H * ky}
		}
	}
	var tint scene.Color
	if len(opts) > 0 {
		o := opts[0]
		if o.FlipX {
			sr.X, sr.W = sr.X+sr.W, -sr.W
		}
		if o.FlipY {
			sr.Y, sr.H = sr.Y+sr.H, -sr.H
		}
		if o.Tint.IsSet() {
			tint = sceneColor(p.e.theme.Resolve(o.Tint))
		}
	}
	p.add(scene.Op{Kind: scene.OpImage, Rect: d, ImageIdx: p.s.AddImage(img), Src: sr, Color: tint, Pixelated: pixelated})
}

// outOfView reports whether d, in device pixels before the painter's
// transform, shows nowhere: outside what shows of the window, or, under a
// transform, the scene. What it leaves out counts as culled. (A turn in
// perspective is let through: its bounds may be behind the viewer.)
func (p *Painter) outOfView(d scene.Rect) bool {
	b, view := d, p.clip
	view = Rect{X: view.X * p.scale, Y: view.Y * p.scale, W: view.W * p.scale, H: view.H * p.scale}
	if p.xf.Set {
		if p.xf.Perspective() || p.s.Width <= 0 || p.s.Height <= 0 {
			return false
		}
		b = p.xf.Bounds(d)
		view = Rect{W: float32(p.s.Width), H: float32(p.s.Height)}
	}
	if b.X < view.X+view.W && view.X < b.X+b.W && b.Y < view.Y+view.H && view.Y < b.Y+b.H {
		return false
	}
	p.culls++
	return true
}

// ImageOptions say how ImageRegion draws a part of a bitmap.
type ImageOptions struct {
	// FlipX mirrors the part left to right, FlipY top to bottom.
	FlipX, FlipY bool
	// Tint multiplies its colors and alpha, as a colored filter would:
	// RGBA(255, 255, 255, 0.5) fades it to half, RGBA(0, 0, 0, 0.5) makes a
	// silhouette of it. Unset for none.
	Tint style.Color
}
