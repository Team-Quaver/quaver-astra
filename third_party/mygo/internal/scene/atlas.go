package scene

import (
	"cmp"
	"image"
	"slices"
	"sync/atomic"
)

// MaxAtlasSize is the largest width and height an Atlas grows to.
const MaxAtlasSize = 4096

// Atlas packs small bitmaps, such as rasterized glyphs, into one larger
// bitmap that renderers keep as a texture. It records which rectangles
// changed so that renderers upload only those. Main thread only.
//
// Lasting bitmaps fill shelves down from the top. Bitmaps a single frame
// draws, such as the masks of animated shapes, fill shelves up from the
// bottom, and ResetTransient frees them all at once, so that they never
// crowd out the lasting ones.
type Atlas struct {
	// BPP is the number of bytes per pixel: 1 for coverage masks, 4 for
	// premultiplied RGBA.
	BPP int
	// W and H are the size in pixels; Pix holds rows of W*BPP bytes.
	W, H int
	Pix  []byte

	gen     uint64
	version uint64
	log     []atlasChange
	// Lasting shelves span rows [0, bottom), transient ones [top, H).
	shelves, transient []shelf
	bottom, top        int
}

type atlasChange struct {
	version uint64
	r       image.Rectangle
}

type shelf struct{ y, h, x int }

// atlasLog is how many changes an atlas remembers; a renderer further
// behind uploads the whole atlas.
const atlasLog = 512

// A renderer can draw scenes with different atlases of the same size
// and version, so generations must be distinct across atlases too.
var lastAtlasGeneration atomic.Uint64

// NewAtlas returns an empty w×h atlas of bpp bytes per pixel.
func NewAtlas(bpp, w, h int) *Atlas {
	return &Atlas{BPP: bpp, W: w, H: h, Pix: make([]byte, w*h*bpp), gen: lastAtlasGeneration.Add(1), top: h}
}

// Generation changes when the atlas is resized, reset or repacked, which
// makes renderers create a new texture and upload all of it.
func (a *Atlas) Generation() uint64 { return a.gen }

// Version increases with every change.
func (a *Atlas) Version() uint64 { return a.version }

// Changes returns the rectangles changed since version, or full when the
// renderer, which last uploaded version of generation gen, must upload
// everything.
func (a *Atlas) Changes(gen, version uint64) (rects []image.Rectangle, full bool) {
	if gen != a.gen {
		return nil, true
	}
	if version == a.version {
		return nil, false
	}
	if len(a.log) == 0 || a.log[0].version > version+1 {
		return nil, true
	}
	var union image.Rectangle
	for _, c := range a.log {
		if c.version > version {
			rects = append(rects, c.r)
			union = union.Union(c.r)
		}
	}
	// Many small uploads cost more than one larger one.
	if len(rects) > 32 {
		return []image.Rectangle{union}, false
	}
	return rects, false
}

// Alloc reserves a lasting w×h rectangle, keeping a pixel of padding to its
// right and below it so that filtering never reads a neighbor. It reports
// false when the atlas is full; the caller then repacks, grows or resets
// it.
func (a *Atlas) Alloc(w, h int) (x, y int, ok bool) {
	return a.alloc(&a.shelves, false, w, h)
}

// AllocTransient is Alloc for a rectangle needed until ResetTransient.
func (a *Atlas) AllocTransient(w, h int) (x, y int, ok bool) {
	return a.alloc(&a.transient, true, w, h)
}

func shelfHeight(ph, avail int) int {
	// A shelf a little taller than its first bitmap takes the next
	// ones, which are often a little taller (larger text, shapes).
	step := max(4, ph/8)
	return min((ph+step-1)/step*step, avail)
}

func (a *Atlas) alloc(shelves *[]shelf, up bool, w, h int) (x, y int, ok bool) {
	pw, ph := w+1, h+1
	if pw > a.W || ph > a.H {
		return 0, 0, false
	}
	// Tall narrow bitmaps (such as thin vertical rules) share an existing
	// taller shelf rather than opening another full-width shelf of their own.
	maxH := ph + ph/4 + 2
	if ph >= 32 && pw*4 <= ph {
		maxH = ph * 4
	}
	best := -1
	for i, s := range *shelves {
		if s.h >= ph && s.h <= maxH && a.W-s.x >= pw && (best < 0 || s.h < (*shelves)[best].h) {
			best = i
		}
	}
	if best < 0 && a.bottom+ph <= a.top {
		sh := shelfHeight(ph, a.top-a.bottom)
		y := a.bottom
		if up {
			a.top -= sh
			y = a.top
		} else {
			a.bottom += sh
		}
		*shelves = append(*shelves, shelf{y: y, h: sh})
		best = len(*shelves) - 1
	}
	if best < 0 {
		// No vertical space remains for a new shelf: reuse the unused right
		// side of the shortest existing shelf in this zone that fits (pw, ph),
		// splitting it horizontally when meaningful height remains so short
		// bitmaps (such as glyphs) can pack beside a tall narrow mask.
		for i, s := range *shelves {
			if s.h >= ph && a.W-s.x >= pw &&
				(best < 0 || s.h < (*shelves)[best].h || s.h == (*shelves)[best].h && s.x < (*shelves)[best].x) {
				best = i
			}
		}
		if best >= 0 {
			s := &(*shelves)[best]
			sh := shelfHeight(ph, s.h)
			if s.h-sh >= 4 {
				x, y = s.x, s.y
				s.y += sh
				s.h -= sh
				*shelves = append(*shelves, shelf{y: y, h: sh, x: x + pw})
				return x, y, true
			}
		}
	}
	if best < 0 {
		// Extend a frontier shelf into the unallocated middle when taller
		// bitmaps arrive after shorter ones.
		for i := range *shelves {
			s := &(*shelves)[i]
			frontier := (!up && s.y+s.h == a.bottom) || (up && s.y == a.top)
			if !frontier || s.h >= ph || a.W-s.x < pw || a.top-a.bottom < ph-s.h {
				continue
			}
			sh := shelfHeight(ph, s.h+(a.top-a.bottom))
			delta := sh - s.h
			if up {
				s.y -= delta
				a.top -= delta
			} else {
				a.bottom += delta
			}
			s.h = sh
			best = i
			break
		}
	}
	if best < 0 {
		return 0, 0, false
	}
	s := &(*shelves)[best]
	x, y = s.x, s.y
	s.x += pw
	return x, y, true
}

// CanPack reports whether an atlas of w×h pixels can hold kept lasting
// rectangles (packed tallest-first, as Repack places them) together with
// additional lasting and transient rectangles allocated afterward.
func CanPack(w, h int, kept, lasting, transient []image.Point) bool {
	plan := Atlas{W: w, H: h, top: h}
	if len(kept) > 0 {
		sorted := true
		for i := 1; i < len(kept); i++ {
			a, b := kept[i-1], kept[i]
			if a.Y < b.Y || a.Y == b.Y && a.X < b.X {
				sorted = false
				break
			}
		}
		if sorted {
			for _, r := range kept {
				if _, _, ok := plan.Alloc(r.X, r.Y); !ok {
					return false
				}
			}
		} else {
			order := make([]int, len(kept))
			for i := range order {
				order[i] = i
			}
			slices.SortFunc(order, func(i, j int) int {
				return cmp.Or(cmp.Compare(kept[j].Y, kept[i].Y), cmp.Compare(kept[j].X, kept[i].X))
			})
			for _, i := range order {
				if _, _, ok := plan.Alloc(kept[i].X, kept[i].Y); !ok {
					return false
				}
			}
		}
	}
	for _, r := range lasting {
		if _, _, ok := plan.Alloc(r.X, r.Y); !ok {
			return false
		}
	}
	for _, r := range transient {
		if _, _, ok := plan.AllocTransient(r.X, r.Y); !ok {
			return false
		}
	}
	return true
}

// ResetTransient frees the rectangles AllocTransient reserved.
func (a *Atlas) ResetTransient() {
	a.transient = a.transient[:0]
	a.top = a.H
}

// Put copies a w×h bitmap with rows of stride bytes to (x, y), and clears
// the padding after it, which may hold an earlier bitmap's pixels.
func (a *Atlas) Put(x, y, w, h int, src []byte, stride int) {
	bpp := a.BPP
	row := w * bpp
	for j := range h {
		i := ((y+j)*a.W + x) * bpp
		copy(a.Pix[i:][:row], src[j*stride:][:row])
		if x+w < a.W {
			clear(a.Pix[i+row:][:bpp])
		}
	}
	r := image.Rect(x, y, min(x+w+1, a.W), min(y+h+1, a.H))
	if y+h < a.H {
		i := ((y+h)*a.W + x) * bpp
		clear(a.Pix[i:][:r.Dx()*bpp])
	}
	a.version++
	a.log = append(a.log, atlasChange{a.version, r})
	if len(a.log) > atlasLog {
		a.log = append(a.log[:0], a.log[len(a.log)-atlasLog/2:]...)
	}
}

// Grow doubles the atlas up to MaxAtlasSize, keeping its lasting bitmaps
// where they are; it frees the transient ones. It reports false when the
// atlas is already at its largest.
func (a *Atlas) Grow() bool {
	if a.W >= MaxAtlasSize && a.H >= MaxAtlasSize {
		return false
	}
	w, h := min(a.W*2, MaxAtlasSize), min(a.H*2, MaxAtlasSize)
	pix := make([]byte, w*h*a.BPP)
	for j := 0; j < a.bottom; j++ {
		copy(pix[j*w*a.BPP:], a.Pix[j*a.W*a.BPP:(j+1)*a.W*a.BPP])
	}
	a.W, a.H, a.Pix = w, h, pix
	a.ResetTransient()
	a.changedAll()
	return true
}

// Repack allocates rects, lasting rectangles of the atlas, again in w×h
// pixels, tallest first. It returns where each went, or false, changing
// nothing, when they do not fit.
func (a *Atlas) Repack(rects []image.Rectangle, w, h int) ([]image.Point, bool) {
	order := make([]int, len(rects))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int {
		return cmp.Or(cmp.Compare(rects[j].Dy(), rects[i].Dy()), cmp.Compare(rects[j].Dx(), rects[i].Dx()))
	})
	plan := Atlas{W: w, H: h, top: h}
	pos := make([]image.Point, len(rects))
	for _, i := range order {
		x, y, ok := plan.Alloc(rects[i].Dx(), rects[i].Dy())
		if !ok {
			return nil, false
		}
		pos[i] = image.Pt(x, y)
	}
	if w == a.W && h == a.H {
		a.move(rects, pos)
	} else {
		// Copy straight into the new bitmap, releasing the old one.
		pix := make([]byte, w*h*a.BPP)
		for i, r := range rects {
			row := r.Dx() * a.BPP
			for j := range r.Dy() {
				dst := ((pos[i].Y+j)*w + pos[i].X) * a.BPP
				src := ((r.Min.Y+j)*a.W + r.Min.X) * a.BPP
				copy(pix[dst:][:row], a.Pix[src:][:row])
			}
		}
		a.W, a.H, a.Pix = w, h, pix
	}
	a.shelves, a.bottom = plan.shelves, plan.bottom
	a.ResetTransient()
	a.changedAll()
	return pos, true
}

// move repacks in place, saving the rectangles before overwriting them.
func (a *Atlas) move(rects []image.Rectangle, pos []image.Point) {
	saved := make([][]byte, len(rects))
	for i, r := range rects {
		row := r.Dx() * a.BPP
		b := make([]byte, row*r.Dy())
		for j := 0; j < r.Dy(); j++ {
			copy(b[j*row:][:row], a.Pix[((r.Min.Y+j)*a.W+r.Min.X)*a.BPP:][:row])
		}
		saved[i] = b
	}
	clear(a.Pix)
	for i, r := range rects {
		row := r.Dx() * a.BPP
		for j := 0; j < r.Dy(); j++ {
			copy(a.Pix[((pos[i].Y+j)*a.W+pos[i].X)*a.BPP:][:row], saved[i][j*row:][:row])
		}
	}
}

// Reset empties the atlas: every allocation becomes invalid.
func (a *Atlas) Reset() {
	clear(a.Pix)
	a.shelves = a.shelves[:0]
	a.bottom = 0
	a.ResetTransient()
	a.changedAll()
}

// ResetTo empties the atlas and resizes it to w×h: every allocation becomes
// invalid, and any larger backing buffer is let go.
func (a *Atlas) ResetTo(w, h int) {
	if a.W != w || a.H != h {
		a.W, a.H = w, h
		a.Pix = make([]byte, w*h*a.BPP)
	} else {
		clear(a.Pix)
	}
	a.shelves = nil
	a.transient = nil
	a.bottom = 0
	a.top = h
	a.log = nil
	a.changedAll()
}

// changedAll makes renderers upload the whole atlas.
func (a *Atlas) changedAll() {
	a.gen = lastAtlasGeneration.Add(1)
	a.version++
	a.log = a.log[:0]
}
