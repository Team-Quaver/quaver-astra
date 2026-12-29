package text

import (
	"cmp"
	"image"
	"math"
	"slices"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
)

// A Shade is how light the color of text is, from 0 (dark) to Shades-1
// (light). Core Text's font smoothing, which AppKit draws text with,
// emboldens glyphs more the lighter their color is, in four steps of its
// relative luminance: the glyphs of its fonts are rasterized for each.
type Shade uint8

// Shades is the number of shades of text.
const Shades = 4

// Thick is a shade beyond the others, for text drawn thicker: with Core
// Text's font smoothing at its strongest, whatever the text's color and
// the user's setting, as Ghostty's font-thicken draws it. Engines that do
// not thicken glyphs draw them as for other text.
const Thick Shade = Shades

// Flat is a shade beyond the others, for text drawn without font
// smoothing, whatever its color: thinner, as browsers draw text styled
// -webkit-font-smoothing: antialiased on macOS. Engines that do not
// smooth fonts draw it as other text.
const Flat Shade = Shades + 1

// shadeFor returns the shade that glyphs of f for text of shade are drawn
// for.
func (f *Font) shadeFor(shade Shade) Shade {
	switch {
	case shade == Thick && f.thickens:
		return Thick
	case !f.shaded:
		return 0
	case shade == Flat:
		return Flat
	}
	return min(shade, Shades-1)
}

// ShadeOf returns the shade of text of an sRGB color: its relative
// luminance rounded to a quarter, as Core Text rounds it, and at most 3/4.
func ShadeOf(r, g, b uint8) Shade {
	y := 0.2126*linear[r] + 0.7152*linear[g] + 0.0722*linear[b]
	return Shade(min(y*Shades+0.5, Shades-1))
}

// linear maps sRGB values to linear light.
var linear = func() (t [256]float32) {
	for i := range t {
		v := float64(i) / 255
		if v <= 0.04045 {
			v /= 12.92
		} else {
			v = math.Pow((v+0.055)/1.055, 2.4)
		}
		t[i] = float32(v)
	}
	return t
}()

type glyphKey struct {
	font     *Font
	id       uint32
	scale    uint32 // pixels per DIP, in 1/256
	subX     uint8  // the position within a pixel, of placement.n
	shade    Shade
	subpixel bool
	// unhinted tells the outline was drawn as it is, not fitted to the
	// pixel grid (Glyph's hint).
	unhinted bool
	// stroke is the width of a stroke of the glyph's outline in 1/16
	// pixels (StrokeGlyph), 0 for the glyph itself; shadow is 1 + the
	// standard deviation of the blur of its shadow in 1/16 pixels
	// (ShadowGlyph), 0 for none.
	stroke uint16
	shadow uint16
}

// placement is how the system's text stack places glyphs of a font at a
// scale horizontally: at n positions within a pixel, the nearest to their
// pen if round, else the one left of it.
type placement struct {
	n     int
	round bool
}

type placeKey struct {
	font     *Font
	scale    uint32
	subpixel bool
}

// GlyphImage is a rasterized glyph in an atlas.
type GlyphImage struct {
	// OK is false for glyphs without pixels, such as spaces.
	OK bool
	// Colored glyphs are in the color atlas, the others in the mask atlas
	// but Subpixel ones, in the color atlas too, which hold the coverage of
	// each pixel's red, green and blue subpixels.
	Colored, Subpixel bool
	// Thin glyphs are of a font too thin for antialiasing, which renderers
	// give more contrast (scene.Glyph.Thin).
	Thin bool
	// X, Y, W and H are the bitmap's rectangle in its atlas.
	X, Y, W, H uint16
	// Left and Top place the bitmap relative to the glyph's origin on the
	// baseline, in pixels: Top is usually negative.
	Left, Top float32
}

// inColor reports whether the glyph is in the color atlas.
func (g GlyphImage) inColor() bool { return g.Colored || g.Subpixel }

// atlasEntry is a cached glyph or mask.
type atlasEntry struct {
	GlyphImage
	used uint64 // the last frame that drew it
}

// BeginFrame starts painting a frame: the masks drawn for the previous
// frame alone are forgotten.
func (s *System) BeginFrame() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearRetryGlyphs()
	s.MaskAtlas.ResetTransient()
	clear(s.transient)
	s.transientSizes = s.transientSizes[:0]
	s.forgetLeftOut()
	s.rooms = 0
}

// forgetLeftOut forgets what the atlases left out, for a new frame or as they
// have room.
func (s *System) forgetLeftOut() {
	s.full, s.want = [2]bool{}, [2]int{}
	s.wantSize = [2]image.Point{}
	s.wantLasting[0] = s.wantLasting[0][:0]
	s.wantLasting[1] = s.wantLasting[1][:0]
	s.wantTransient = s.wantTransient[:0]
	s.glyphsOut = false
	clear(s.outGlyphs)
	clear(s.outRuns)
	clear(s.outMasks)
}

// TransientUses returns how many times Mask returned a mask drawn for the
// frame being painted alone, since the system started: a scene drawing one
// must not be drawn again after the next frame of any window begins
// (BeginFrame), which draws over it. It takes no lock, for a painter
// that asks around each element it paints.
func (s *System) TransientUses() uint64 { return s.transientUses.Load() }

// Full reports whether an atlas filled up during the frame being painted
// and left out glyphs or masks it draws. MakeRoom then makes room for them.
func (s *System) Full() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.full[0] || s.full[1]
}

// MaskFull reports whether the coverage atlas left out a glyph or mask,
// as distinct from the color atlas. A painter can then release large
// path masks in favor of tiles before making room for the final retry.
func (s *System) MaskFull() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.full[0]
}

// MakeRoom makes room in the atlases that filled up: it keeps what the
// frame being painted drew, and the glyphs recent frames drew
// (keptGlyphFrames), growing the atlas when that and what the frame still
// needs take much of it, or when room made for the frame before did not
// suffice, and forgets everything else. Everything kept moves, so the
// frame must be painted again.
func (s *System) MakeRoom() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rooms++
	for i, color := range [2]bool{false, true} {
		if s.full[i] {
			s.makeRoom(color, s.want[i], s.wantSize[i], s.rooms > 1)
		}
	}
	s.forgetLeftOut()
}

// keptGlyphFrames is how many frames a glyph no frame drew since stays as
// an atlas makes room, and keptAtlasBytes how large an atlas grows to keep
// such glyphs: 4 MB, 2048 pixels a side for the mask atlas and 1024 for
// the color one, as Skia's glyph atlases are at most 2048×2048 of coverage
// and 8 MB of color.
const (
	keptGlyphFrames = 360
	keptAtlasBytes  = 4 << 20
	// KeptGlyphFrames is keptGlyphFrames for callers that schedule a retry
	// once old frames' glyphs have aged out of an oversized atlas.
	KeptGlyphFrames = keptGlyphFrames
)

func (s *System) makeRoom(color bool, want int, size image.Point, grow bool) {
	a := s.MaskAtlas
	i := 0
	if color {
		a = s.ColorAtlas
		i = 1
	}
	wantLasting := s.wantLasting[i]
	var wantTransient []image.Point
	if !color {
		for _, g := range s.transient {
			want += (int(g.W) + 1) * (int(g.H) + 1)
		}
		if len(s.transientSizes) == 0 {
			wantTransient = s.wantTransient
		} else if len(s.wantTransient) == 0 {
			wantTransient = s.transientSizes
		} else {
			wantTransient = make([]image.Point, 0, len(s.transientSizes)+len(s.wantTransient))
			wantTransient = append(wantTransient, s.transientSizes...)
			wantTransient = append(wantTransient, s.wantTransient...)
		}
	}
	// Keep recent glyphs for text scrolled back to or a page shown again,
	// but grow past the budget only for what the current frame draws.
	since := s.frame - min(s.frame, keptGlyphFrames)
	keep, area := s.keptEntries(color, since, s.frame)
	need := want + area
	hasRecent := false
	for _, e := range keep {
		if e.used < s.frame {
			hasRecent = true
			break
		}
	}
	keptSizes := entrySizes(keep)
	if hasRecent {
		budgetArea := max(keptAtlasBytes/a.BPP, a.W*a.H)
		budgetW, budgetH := a.W, a.H
		for budgetW*budgetH < budgetArea && (budgetW < scene.MaxAtlasSize || budgetH < scene.MaxAtlasSize) {
			budgetW, budgetH = min(budgetW*2, scene.MaxAtlasSize), min(budgetH*2, scene.MaxAtlasSize)
		}
		if need*2 > budgetArea || !scene.CanPack(budgetW, budgetH, keptSizes, wantLasting, wantTransient) {
			since = s.frame
			current := keep[:0]
			for _, e := range keep {
				if e.used == s.frame {
					current = append(current, e)
				} else {
					need -= (int(e.W) + 1) * (int(e.H) + 1)
				}
			}
			keep = current
			keptSizes = entrySizes(keep)
		}
	}
	// Shelves waste room: keep the atlas at most half full, and grow until
	// a trial pack of the kept and left-out rectangles actually fits.
	w, h := a.W, a.H
	if grow {
		w, h = min(w*2, scene.MaxAtlasSize), min(h*2, scene.MaxAtlasSize)
	}
	for (w < scene.MaxAtlasSize || h < scene.MaxAtlasSize) &&
		(need*2 > w*h || size.X > w || size.Y > h || !scene.CanPack(w, h, keptSizes, wantLasting, wantTransient)) {
		w, h = min(w*2, scene.MaxAtlasSize), min(h*2, scene.MaxAtlasSize)
	}
	if !repack(a, keep, w, h) {
		a.ResetTo(w, h)
		s.evictBefore(color, s.frame+1, s.frame+1) // the reset kept nothing
		return
	}
	s.evictBefore(color, since, s.frame)
}

func entrySizes(keep []*atlasEntry) []image.Point {
	if len(keep) == 0 {
		return nil
	}
	order := make([]int, len(keep))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int {
		return cmp.Or(cmp.Compare(keep[j].H, keep[i].H), cmp.Compare(keep[j].W, keep[i].W))
	})
	sizes := make([]image.Point, len(keep))
	for i, k := range order {
		sizes[i] = image.Pt(int(keep[k].W), int(keep[k].H))
	}
	return sizes
}

// Frames returns how many frames EndFrame has ended.
func (s *System) Frames() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.frame
}

// AtlasOversized reports whether either shared glyph atlas is larger than
// the budget TrimAtlases shrinks toward.
func (s *System) AtlasOversized() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.MaskAtlas.Pix) > keptAtlasBytes || len(s.ColorAtlas.Pix) > keptAtlasBytes
}

// TrimAtlases gives back unused room between frames when a window goes
// idle. Like MakeRoom, it moves glyphs in the atlases every window shares.
func (s *System) TrimAtlases() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range [2]*scene.Atlas{s.MaskAtlas, s.ColorAtlas} {
		if len(a.Pix) > keptAtlasBytes {
			s.trimAtlas(a)
		}
	}
}

func (s *System) trimAtlas(a *scene.Atlas) {
	color := a == s.ColorAtlas
	since := s.frame - min(s.frame, keptGlyphFrames)
	last := s.frame - min(s.frame, 1) // EndFrame already advanced the clock.
	keep, need := s.keptEntries(color, since, last)
	// As in makeRoom, leave half the area for shelves. A long run may
	// still need a wider atlas, so try larger sizes before giving up.
	w, h := a.W, a.H
	for w*h*a.BPP > keptAtlasBytes && need*2 <= (w/2)*(h/2) {
		w, h = w/2, h/2
	}
	for ; w < a.W; w, h = w*2, h*2 {
		if repack(a, keep, w, h) {
			s.evictBefore(color, since, last)
			return
		}
	}
}

// keptEntries returns recent glyphs and runs, the last frame's lasting
// masks and their combined area, including padding.
func (s *System) keptEntries(color bool, since, last uint64) ([]*atlasEntry, int) {
	var keep []*atlasEntry
	for _, e := range s.glyphs {
		if e.OK && e.inColor() == color && e.used >= since {
			keep = append(keep, e)
		}
	}
	for _, e := range s.runs {
		if e.inColor() == color && e.used >= since {
			keep = append(keep, e)
		}
	}
	if !color {
		for _, e := range s.masks {
			if e.used >= last {
				keep = append(keep, e)
			}
		}
	}
	need := 0
	for _, e := range keep {
		need += (int(e.W) + 1) * (int(e.H) + 1)
	}
	return keep, need
}

// repack updates the cached coordinates only if all the bitmaps fit.
func repack(a *scene.Atlas, keep []*atlasEntry, w, h int) bool {
	rects := make([]image.Rectangle, len(keep))
	for i, e := range keep {
		rects[i] = image.Rect(int(e.X), int(e.Y), int(e.X)+int(e.W), int(e.Y)+int(e.H))
	}
	pos, ok := a.Repack(rects, w, h)
	for i, p := range pos {
		keep[i].X, keep[i].Y = uint16(p.X), uint16(p.Y)
	}
	return ok
}

// evictBefore forgets entries left out of the repacked atlas.
func (s *System) evictBefore(color bool, since, last uint64) {
	s.clearFastGlyphs()
	for k, e := range s.glyphs {
		if e.OK && e.inColor() == color && e.used < since {
			delete(s.glyphs, k)
		}
	}
	for k, e := range s.runs {
		if e.inColor() == color && e.used < since {
			delete(s.runs, k)
		}
	}
	if !color {
		clear(s.transient)
		s.transientSizes = s.transientSizes[:0]
		for k, e := range s.masks {
			if e.used < last {
				delete(s.masks, k)
			}
		}
	}
}

// Glyph rasterizes glyph id of a font at scale pixels per DIP whose pen
// is x device pixels from the left, for text of a shade, placed as the
// system's text stack places glyphs: at one of the positions within a
// pixel it draws them at. Left is relative to the pixel x is in. Glyphs on
// opaque backgrounds may be subpixel ones, when the system's settings
// (TextParams) ask for subpixel antialiasing. With hint, the outline fits
// the pixel grid where the system's text stack hints glyphs, as text laid
// out at that scale shows; without, it is drawn as it is, so that glyphs
// a transform scales grow with it rather than by whole pixels.
func (s *System) Glyph(f *Font, id uint32, scale, x float32, shade Shade, opaque, hint bool) GlyphImage {
	return s.glyph(f, id, scale, x, shade, opaque, hint, 0, 0, nil)
}

// StrokeGlyph returns the coverage mask of a stroke width device pixels
// wide along the outline of the glyph Glyph returns for the same
// arguments, centered on it and round at its corners, placed as that
// glyph is: a mask glyph, for color glyphs too, which strokes the edge of
// their pixels. Text stroked under its fill (CSS's paint-order: stroke
// fill) shows the half outside the glyph.
func (s *System) StrokeGlyph(f *Font, id uint32, scale, x float32, shade Shade, opaque, hint bool, width float32) GlyphImage {
	w := min(max(width*16+0.5, 1), 128*16) // at most 128 pixels
	return s.glyph(f, id, scale, x, shade, opaque, hint, uint16(w), 0, (*System).rasterizeStroke)
}

// ShadowGlyph returns the coverage mask of the glyph Glyph returns for the
// same arguments blurred by a Gaussian of standard deviation sigma device
// pixels, placed as that glyph is, wider by the blur: a mask glyph, for
// color glyphs too, of their pixels' alpha, which a text's shadow (CSS's
// text-shadow) paints in its color.
func (s *System) ShadowGlyph(f *Font, id uint32, scale, x float32, shade Shade, opaque, hint bool, sigma float32) GlyphImage {
	b := min(max(sigma*16+0.5, 0), 64*16) // at most 64 pixels
	return s.glyph(f, id, scale, x, shade, opaque, hint, 0, 1+uint16(b), (*System).rasterizeShadow)
}

// glyph returns the glyph of Glyph, or with stroke the mask of a stroke
// stroke/16 pixels wide along it, or with shadow the mask of it blurred
// by (shadow-1)/16 pixels, which derive rasterizes (StrokeGlyph,
// ShadowGlyph): apps that stroke and shadow no text do not link it.
// glyphFastEntry is a direct-mapped L1 slot in front of System.glyphs.
type glyphFastEntry struct {
	key   glyphKey
	entry *atlasEntry
}

func (s *System) clearFastGlyphs() {
	if s.glyphFast != nil {
		clear(s.glyphFast[:])
	}
	s.lastPlaceKey = placeKey{}
}

func fastGlyphSlot(f *Font, id uint32, q uint8) uint32 {
	h := uint32(uintptr(unsafe.Pointer(f))>>4)*2654435761 ^ id*40503 ^ uint32(q)*101
	return (h ^ (h >> 8)) & 255
}

// glyphMiss resolves a glyph that missed the L1 fast table: from s.glyphs or
// by rasterizing, populating fe when cached in the atlas.
//
//go:noinline
func (s *System) glyphMiss(fe *glyphFastEntry, key glyphKey, scale float32, q, n int, hint bool, derive func(s *System, f *Font, id uint32, scale, dx float32, shade Shade, hint bool, amount float32) GlyphImage) GlyphImage {
	e, ok := s.glyphs[key]
	if !ok {
		if _, out := s.outGlyphs[key]; out {
			return GlyphImage{}
		}
		failed := s.failed
		var g GlyphImage
		switch {
		case key.stroke > 0:
			g = derive(s, key.font, key.id, scale, float32(q)/float32(n), key.shade, hint, float32(key.stroke)/16)
		case key.shadow > 0:
			g = derive(s, key.font, key.id, scale, float32(q)/float32(n), key.shade, hint, float32(key.shadow-1)/16)
		default:
			g = s.rasterize(key, scale, float32(q)/float32(n), hint)
		}
		e = &atlasEntry{g, s.frame}
		if s.failed == failed { // not left out of a full atlas
			s.glyphs[key] = e
		} else {
			if s.outGlyphs == nil {
				s.outGlyphs = map[glyphKey]struct{}{}
			}
			s.outGlyphs[key] = struct{}{}
			return g
		}
	}
	fe.key = key
	fe.entry = e
	e.used = s.frame
	return e.GlyphImage
}

// glyphLocked looks up or rasterizes a glyph with s.mu already held.
func (s *System) glyphLocked(f *Font, id uint32, scale, x float32, shade Shade, opaque, hint bool, stroke, shadow uint16, derive func(s *System, f *Font, id uint32, scale, dx float32, shade Shade, hint bool, amount float32) GlyphImage) GlyphImage {
	if f == nil {
		return GlyphImage{}
	}
	shade = f.shadeFor(shade)
	subpixel := opaque && s.subpixel
	hint = !s.unhinted(hint)
	q, n, carry := s.place(f, scale, subpixel, x)
	key := glyphKey{font: f, id: id, scale: uint32(scale*256 + 0.5), subX: uint8(q), shade: shade, subpixel: subpixel, stroke: stroke, shadow: shadow, unhinted: !hint}
	if s.glyphFast == nil {
		s.glyphFast = new([256]glyphFastEntry)
	}
	fe := &s.glyphFast[fastGlyphSlot(f, id, uint8(q))]
	var g GlyphImage
	if fe.entry != nil && fe.key == key {
		fe.entry.used = s.frame
		g = fe.entry.GlyphImage
	} else {
		g = s.glyphMiss(fe, key, scale, q, n, hint, derive)
	}
	g.Left += carry
	return g
}

func (s *System) glyph(f *Font, id uint32, scale, x float32, shade Shade, opaque, hint bool, stroke, shadow uint16, derive func(s *System, f *Font, id uint32, scale, dx float32, shade Shade, hint bool, amount float32) GlyphImage) GlyphImage {
	s.mu.Lock()
	g := s.glyphLocked(f, id, scale, x, shade, opaque, hint, stroke, shadow, derive)
	s.mu.Unlock()
	return g
}

// AppendGlyphs appends the scene glyphs of a layout's visible lines under
// a single lock acquisition, avoiding per-glyph mutex and map overhead.
func (s *System) AppendGlyphs(dst []scene.Glyph, l *Layout, x, y, scale, dx, dy, clipY0, clipY1 float32, shade Shade, opaque, hint bool, gc scene.Color, gw uint16) ([]scene.Glyph, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	eng := s.engine()
	unhint := s.unhinted(hint)
	useHint := !unhint
	subpixel := opaque && s.subpixel
	scaleKey := uint32(scale*256 + 0.5)
	if s.glyphFast == nil {
		s.glyphFast = new([256]glyphFastEntry)
	}
	fast := s.glyphFast
	culls := 0
	for li := range l.Lines {
		line := &l.Lines[li]
		if y+line.Y > clipY1 || y+line.Y+line.Height < clipY0 {
			culls++
			continue
		}
		baseline := eng.baseline((y+line.Baseline)*scale + dy)
		for i := range line.Glyphs {
			g := &line.Glyphs[i]
			if g.Object {
				continue
			}
			f := g.Font
			if f == nil {
				continue
			}
			pen := (x+g.X)*scale + dx
			fshade := f.shadeFor(shade)
			q, n, carry := s.placeScaled(f, scaleKey, scale, subpixel, pen)
			key := glyphKey{font: f, id: g.ID, scale: scaleKey, subX: uint8(q), shade: fshade, subpixel: subpixel, unhinted: unhint}
			fe := &fast[fastGlyphSlot(f, g.ID, uint8(q))]
			var gi GlyphImage
			if fe.entry != nil && fe.key == key {
				fe.entry.used = s.frame
				gi = fe.entry.GlyphImage
			} else {
				gi = s.glyphMiss(fe, key, scale, q, n, useHint, nil)
			}
			if !gi.OK {
				continue
			}
			gb := baseline
			if g.Y != line.Baseline {
				gb = eng.baseline((y+g.Y)*scale + dy)
			}
			dst = append(dst, scene.Glyph{
				X: float32(math.Floor(float64(pen))) + gi.Left + carry, Y: gb + gi.Top, W: float32(gi.W), H: float32(gi.H),
				U: gi.X, V: gi.Y, UW: gi.W, VH: gi.H,
				Color: gc, Wide: gw, Colored: gi.Colored, Subpixel: gi.Subpixel, Thin: gi.Thin,
			})
		}
	}
	return dst, culls
}

// Origin returns where Glyph puts the origin of a glyph of f whose pen is
// x device pixels from the left: at the position within a pixel the
// system's text stack draws it at.
func (s *System) Origin(f *Font, scale, x float32, opaque bool) float32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f == nil {
		return x
	}
	q, n, carry := s.place(f, scale, opaque && s.subpixel, x)
	return float32(math.Floor(float64(x))) + carry + float32(q)/float32(n)
}

// place returns where the system's text stack draws a glyph of f whose pen
// is at x: at position q of the n within a pixel, carry pixels right of
// the pixel x is in.
//
//go:noinline
func (s *System) place(f *Font, scale float32, subpixel bool, x float32) (q, n int, carry float32) {
	return s.placeScaled(f, uint32(scale*256+0.5), scale, subpixel, x)
}

//go:noinline
func (s *System) loadPlace(pk placeKey, scale float32) placement {
	pl, ok := s.places[pk]
	if !ok {
		pl.n, pl.round = s.engine().positions(pk.font, scale, pk.subpixel)
		pl.n = max(pl.n, 1)
		s.places[pk] = pl
	}
	s.lastPlaceKey, s.lastPlace = pk, pl
	return pl
}

func (s *System) placeScaled(f *Font, scaleKey uint32, scale float32, subpixel bool, x float32) (q, n int, carry float32) {
	pk := placeKey{f, scaleKey, subpixel}
	var pl placement
	if pk == s.lastPlaceKey {
		pl = s.lastPlace
	} else {
		pl = s.loadPlace(pk, scale)
	}
	frac := float64(x) - math.Floor(float64(x))
	if pl.round {
		if q = int(math.Floor(frac*float64(pl.n) + 0.5)); q == pl.n {
			return 0, pl.n, 1
		}
		return q, pl.n, 0
	}
	return min(int(frac*float64(pl.n)), pl.n-1), pl.n, 0
}

// Baseline returns where the system's text stack draws a baseline that is
// y device pixels from the top: on a whole pixel.
func (s *System) Baseline(y float32) float32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.engine().baseline(y)
}

// unhinting is an engine that fits glyphs' outlines to the pixel grid,
// which can draw them as they are too (Glyph's hint).
type unhinting interface {
	// unhintedGlyph is glyph without hinting.
	unhintedGlyph(f *Font, id uint32, scale, dx float32, shade Shade, subpixel bool) bitmap
}

// unhinted reports whether a glyph Glyph rasterizes without hint differs
// from the hinted one: where the engine hints glyphs.
func (s *System) unhinted(hint bool) bool {
	if hint {
		return false
	}
	_, ok := s.engine().(unhinting)
	return ok
}

// engineGlyph rasterizes a glyph with the engine, hinted if hint and the
// engine hints.
func (s *System) engineGlyph(f *Font, id uint32, scale, dx float32, shade Shade, subpixel, hint bool) bitmap {
	if u, ok := s.engine().(unhinting); ok && !hint {
		return u.unhintedGlyph(f, id, scale, dx, shade, subpixel)
	}
	return s.engine().glyph(f, id, scale, dx, shade, subpixel)
}

func (s *System) clearRetryGlyphs() {
	s.retryGlyphs = nil
	s.retryBytes = 0
}

func (s *System) rasterize(key glyphKey, scale, dx float32, hint bool) GlyphImage {
	var b bitmap
	var cached bool
	if s.rooms != 0 {
		b, cached = s.retryGlyphs[key]
	}
	if !cached {
		b = s.engineGlyph(key.font, key.id, scale, dx, key.shade, key.subpixel, hint)
	}
	if b.w <= 0 || b.h <= 0 || b.w > 2048 || b.h > 2048 {
		return GlyphImage{}
	}
	inColor := b.color || b.subpixel
	x, y, ok := s.alloc(inColor, b.w, b.h)
	if !ok {
		// The next paint needs the same pixels, but the engine may
		// reuse them on its next call. Bound both the copies and the
		// number of keys, even for a frame that never fits.
		if !cached && len(s.retryGlyphs) < 1024 && len(b.pix) <= 512<<10-s.retryBytes {
			if s.retryGlyphs == nil {
				s.retryGlyphs = make(map[glyphKey]bitmap)
			}
			b.pix = slices.Clone(b.pix)
			s.retryGlyphs[key] = b
			s.retryBytes += len(b.pix)
		}
		return GlyphImage{}
	}
	if inColor {
		s.ColorAtlas.Put(x, y, b.w, b.h, b.pix, 4*b.w)
	} else {
		s.MaskAtlas.Put(x, y, b.w, b.h, b.pix, b.w)
	}
	return GlyphImage{OK: true, Colored: b.color, Subpixel: b.subpixel, Thin: key.font.thin && !b.color,
		X: uint16(x), Y: uint16(y), W: uint16(b.w), H: uint16(b.h), Left: float32(b.left), Top: float32(b.top)}
}

// rasterizeStroke puts the mask of a stroke width pixels wide along the
// outline of a glyph into the mask atlas (StrokeGlyph).
func (s *System) rasterizeStroke(f *Font, id uint32, scale, dx float32, shade Shade, hint bool, width float32) GlyphImage {
	b := s.engineGlyph(f, id, scale, dx, shade, false, hint)
	if b.w <= 0 || b.h <= 0 || b.w > 2048 || b.h > 2048 {
		return GlyphImage{}
	}
	b = strokeBitmap(b, width/2)
	if b.w > 2048 || b.h > 2048 {
		return GlyphImage{}
	}
	x, y, ok := s.alloc(false, b.w, b.h)
	if !ok {
		return GlyphImage{}
	}
	s.MaskAtlas.Put(x, y, b.w, b.h, b.pix, b.w)
	return GlyphImage{OK: true, X: uint16(x), Y: uint16(y), W: uint16(b.w), H: uint16(b.h), Left: float32(b.left), Top: float32(b.top)}
}

// rasterizeShadow puts the mask of a glyph blurred by sigma pixels into
// the mask atlas (ShadowGlyph).
func (s *System) rasterizeShadow(f *Font, id uint32, scale, dx float32, shade Shade, hint bool, sigma float32) GlyphImage {
	b := s.engineGlyph(f, id, scale, dx, shade, false, hint)
	if b.w <= 0 || b.h <= 0 || b.w > 2048 || b.h > 2048 {
		return GlyphImage{}
	}
	b = blurBitmap(b, sigma)
	if b.w > 2048 || b.h > 2048 {
		return GlyphImage{}
	}
	x, y, ok := s.alloc(false, b.w, b.h)
	if !ok {
		return GlyphImage{}
	}
	s.MaskAtlas.Put(x, y, b.w, b.h, b.pix, b.w)
	return GlyphImage{OK: true, X: uint16(x), Y: uint16(y), W: uint16(b.w), H: uint16(b.h), Left: float32(b.left), Top: float32(b.top)}
}

// TextParams returns how renderers correct the coverage of glyphs, as
// the system's settings say, for the frame being painted, and has glyphs
// on opaque backgrounds take subpixel antialiasing if they ask for it.
func (s *System) TextParams() scene.TextParams {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, subpixel := s.engine().textParams()
	s.subpixel = subpixel
	return p
}

// GlyphsLeftOut reports whether the coverage atlas left out glyphs of text
// during the frame being painted, rather than masks alone: the mask of a
// path the atlas has no room for can draw on the CPU instead, but a glyph
// shows nothing, its advance kept, until the atlas has room for it.
func (s *System) GlyphsLeftOut() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.glyphsOut
}

// alloc finds lasting room in an atlas for a glyph, or a run of them, or
// records that it is full.
func (s *System) alloc(color bool, w, h int) (int, int, bool) {
	a := s.MaskAtlas
	if color {
		a = s.ColorAtlas
	}
	// The first bitmap can size an empty atlas without invalidating any
	// glyphs already painted. In particular, the color atlas starts with
	// one transparent texel and needs no repaint to show its first emoji.
	// Where the system asks for subpixel glyphs (ClearType, LCD), the text
	// on opaque backgrounds goes there, all of a window's but what is over
	// its material: it starts as large as the mask atlas then. Sized to its
	// first glyph alone, the next glyphs fill it, and the frame paints
	// everything again once it makes room, as would each frame showing new
	// glyphs until it grew, at most half full (makeRoom), as large.
	if a.Version() == 0 {
		least := 1
		if color && s.subpixel {
			least = firstAtlasSize
		}
		for (w+1 > a.W || h+1 > a.H || a.W < least || a.H < least) && a.Grow() {
		}
	}
	if x, y, ok := a.Alloc(w, h); ok {
		return x, y, true
	}
	s.leftOut(color, w, h)
	s.glyphsOut = s.glyphsOut || !color
	return 0, 0, false
}

func (s *System) leftOut(color bool, w, h int) {
	s.recordLeftOut(color, false, w, h)
}

func (s *System) recordLeftOut(color, transient bool, w, h int) {
	i := 0
	if color {
		i = 1
	}
	s.full[i] = true
	s.want[i] += (w + 1) * (h + 1)
	s.wantSize[i].X = max(s.wantSize[i].X, w+1)
	s.wantSize[i].Y = max(s.wantSize[i].Y, h+1)
	if transient && !color {
		s.wantTransient = append(s.wantTransient, image.Pt(w, h))
	} else {
		s.wantLasting[i] = append(s.wantLasting[i], image.Pt(w, h))
	}
	s.failed++
}

// Mask returns a coverage mask cached under key in the mask atlas,
// drawing it when it is not: draw returns its size and one byte per pixel.
// Icons and other vector shapes use it.
// If the dimensions cannot fit the current atlas, draw may return nil
// pixels: the miss records that size for MakeRoom without rasterizing it.
//
// A mask a frame draws for the first time may be one frame of an
// animation, never drawn again: it lasts for that frame only, in the
// atlas's transient room. Later frames try to cache it in lasting room,
// requesting MakeRoom when that is full. A recovery paint can fall back
// to transient room if lasting room is still full.
func (s *System) Mask(key uint64, draw func() (w, h int, pix []byte)) GlyphImage {
	return s.mask(key, draw, true)
}

// TryMask is Mask without asking for room: a mask that finds none is not
// left out of the frame, which then neither reports Full nor has MakeRoom
// make room for it, for a caller that draws it another way.
func (s *System) TryMask(key uint64, draw func() (w, h int, pix []byte)) GlyphImage {
	return s.mask(key, draw, false)
}

func (s *System) mask(key uint64, draw func() (w, h int, pix []byte), ask bool) GlyphImage {
	s.mu.Lock()
	if g, ok := s.cachedMask(key); ok {
		s.mu.Unlock()
		return g
	}
	// Draw without the mutex: draw may lay out or rasterize text with this
	// system itself, as an SVG with <text> does through ui's fonts, which
	// would deadlock on it.
	s.mu.Unlock()
	w, h, pix := draw()
	s.mu.Lock()
	defer s.mu.Unlock()
	if g, ok := s.cachedMask(key); ok {
		return g
	}
	if w <= 0 || h <= 0 {
		return GlyphImage{}
	}
	last, seen := s.recent[key]
	lasting := seen && last != s.frame
	// Remember repeated requests through recovery paints, even when they
	// fail or can only use transient room. A later attempt may find space
	// in a lasting shelf that has since been compacted.
	seenAt := s.frame
	if lasting {
		seenAt--
	}
	var x, y int
	var ok bool
	if pix != nil {
		if lasting {
			x, y, ok = s.MaskAtlas.Alloc(w, h)
			// Let the first miss reclaim stale lasting masks. Otherwise
			// a repeated mask can stay transient and be drawn anew forever.
			if !ok && s.rooms > 0 {
				x, y, ok = s.MaskAtlas.AllocTransient(w, h)
				if ok {
					lasting = false
				}
			}
		} else {
			x, y, ok = s.MaskAtlas.AllocTransient(w, h)
		}
	}
	if !ok {
		s.recent[key] = seenAt
		if !ask {
			return GlyphImage{}
		}
		s.recordLeftOut(false, !lasting, w, h)
		if s.outMasks == nil {
			s.outMasks = map[uint64]struct{}{}
		}
		s.outMasks[key] = struct{}{}
		return GlyphImage{}
	}
	s.MaskAtlas.Put(x, y, w, h, pix, w)
	g := GlyphImage{OK: true, X: uint16(x), Y: uint16(y), W: uint16(w), H: uint16(h)}
	if lasting {
		delete(s.recent, key)
		s.masks[key] = &atlasEntry{g, s.frame}
	} else {
		s.transient[key] = g
		s.transientSizes = append(s.transientSizes, image.Pt(w, h))
		s.recent[key] = seenAt
		s.transientUses.Add(1)
	}
	return g
}

// cachedMask is the mask cached under key, or GlyphImage{} with true for
// one the frame left out, holding the mutex.
func (s *System) cachedMask(key uint64) (GlyphImage, bool) {
	if e, ok := s.masks[key]; ok {
		e.used = s.frame
		return e.GlyphImage, true
	}
	if g, ok := s.transient[key]; ok {
		s.transientUses.Add(1)
		return g, true
	}
	if _, out := s.outMasks[key]; out {
		return GlyphImage{}, true
	}
	return GlyphImage{}, false
}

// Unkeep lets the masks cached under keys go as the atlas makes room for
// the frame being painted (MakeRoom), unless it draws them again first:
// masks it drew that the frame painted again draws otherwise, which the
// room made would keep but no paint draws.
func (s *System) Unkeep(keys []uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range keys {
		if e, ok := s.masks[k]; ok && e.used == s.frame {
			e.used = s.frame - 1
			// If a recovery paint needs it again, it is still a repeated
			// request and may share the room left in lasting shelves.
			s.recent[k] = s.frame - 1
		}
	}
}

// GlyphBitmap rasterizes a glyph of f for drawing on the CPU, as the text
// of SVG documents is drawn, and keeps it nowhere: at scale pixels per
// DIP, its origin dx pixels right of the left edge of a pixel (0 ≤ dx <
// 1), unshaded, or with stroke > 0 the stroke of its outline stroke
// pixels wide (StrokeGlyph). It returns w×h bytes of coverage, color
// glyphs' alpha, placed left and top pixels from the glyph's origin.
func (s *System) GlyphBitmap(f *Font, id uint32, scale, dx, stroke float32) (left, top, w, h int, pix []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f == nil {
		return
	}
	b := s.engine().glyph(f, id, scale, dx, f.shadeFor(Flat), false)
	if b.w <= 0 || b.h <= 0 || b.w > 2048 || b.h > 2048 {
		return
	}
	if stroke > 0 {
		b = strokeBitmap(b, min(stroke, 128)/2)
		return b.left, b.top, b.w, b.h, b.pix
	}
	// A copy: engines may draw the next glyph into the same memory.
	cov := make([]byte, b.w*b.h)
	for i := range cov {
		switch {
		case b.color:
			cov[i] = b.pix[4*i+3]
		case b.subpixel:
			cov[i] = max(b.pix[4*i], b.pix[4*i+1], b.pix[4*i+2])
		default:
			cov[i] = b.pix[i]
		}
	}
	return b.left, b.top, b.w, b.h, cov
}
