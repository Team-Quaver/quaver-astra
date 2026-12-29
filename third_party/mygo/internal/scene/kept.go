package scene

import (
	"bytes"
	"unsafe"
)

// KeepSame adds to the Kept runs of s the ops it painted anew that are
// the same as the ones of prev, the scene painted before it, they took
// the place of: between two runs of ops copied, the ops of each scene
// there are compared as a Differ compares scenes, from both ends, and in
// place when there are as many. A node painted anew because something of
// it changed (a field's text, a button's color) paints its other ops as
// they were, which then count as kept, so that only what changed is
// damaged. prev must still hold what it held as s copied from it.
//
// Ops are compared by what they hold, glyphs, stops, effects and wide
// colors included; what lies outside the scenes (the pixels of images and
// atlases, and whether a clip holds a reshaped op) is the Differ's to
// compare.
func (s *Scene) KeepSame(prev *Scene) {
	if s.KeptFrom == 0 || prev == nil || prev.Frame != s.KeptFrom {
		s.Kept = s.Kept[:0]
		return
	}
	runs := s.validKept(len(prev.Ops))
	out := s.keptSpare[:0]
	keep := func(at, from, n int32) {
		if n <= 0 {
			return
		}
		if k := len(out); k > 0 && out[k-1].At+out[k-1].N == at && out[k-1].From+out[k-1].N == from {
			out[k-1].N += n
			return
		}
		out = append(out, KeptRun{at, from, n})
	}
	at, from := int32(0), int32(0)
	end := KeptRun{At: int32(len(s.Ops)), From: int32(len(prev.Ops))}
	for k := 0; k <= len(runs); k++ {
		r := end
		if k < len(runs) {
			r = runs[k]
		}
		// The gap before the run: ops at to r.At here, from to r.From in
		// prev.
		n, m := r.From-from, r.At-at
		pre := int32(0)
		for pre < n && pre < m && sameContent(prev, from+pre, s, at+pre) {
			pre++
		}
		keep(at, from, pre)
		suf := int32(0)
		for suf < n-pre && suf < m-pre && sameContent(prev, r.From-1-suf, s, r.At-1-suf) {
			suf++
		}
		if n == m {
			for i := pre; i < n-suf; i++ {
				if sameContent(prev, from+i, s, at+i) {
					keep(at+i, from+i, 1)
				}
			}
		}
		keep(r.At-suf, r.From-suf, suf)
		keep(r.At, r.From, r.N)
		at, from = r.At+r.N, r.From+r.N
	}
	s.Kept, s.keptSpare = out, s.Kept[:0]
}

// validKept returns the runs of s.Kept that are in order both in s and in
// the scene of prevOps ops they were copied from, within both: a run out
// of order (as rows a list reordered) counts as painted anew.
func (s *Scene) validKept(prevOps int) []KeptRun {
	runs := s.Kept[:0]
	at, from := int32(0), int32(0)
	for _, r := range s.Kept {
		if r.N <= 0 || r.At < at || r.From < from || r.At+r.N > int32(len(s.Ops)) || r.From+r.N > int32(prevOps) {
			continue
		}
		runs = append(runs, r)
		at, from = r.At+r.N, r.From+r.N
	}
	s.Kept = runs
	return runs
}

// SameOp reports whether op i of a holds the same content as op j of b.
func SameOp(a *Scene, i int32, b *Scene, j int32) bool { return sameContent(a, i, b, j) }

//go:noinline
func sameGlyphCore(a, b *Glyph) bool {
	return a.X == b.X && a.Y == b.Y && a.W == b.W && a.H == b.H &&
		a.U == b.U && a.V == b.V && a.UW == b.UW && a.VH == b.VH &&
		a.Color == b.Color &&
		a.Colored == b.Colored && a.Subpixel == b.Subpixel && a.Thin == b.Thin && a.Shape == b.Shape
}

// sameGlyphBytes compares two equal-length glyph slices byte-for-byte via SIMD
// memequal; callers must check noExtras (no Wide colors or GlyphTransforms).
//go:noinline
func sameGlyphBytes(a, b []Glyph) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 {
		return true
	}
	n := len(a) * int(unsafe.Sizeof(Glyph{}))
	return bytes.Equal(
		unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(a))), n),
		unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(b))), n),
	)
}

// sameContent reports whether op i of a holds what op j of b does: its
// fields, but for where its glyphs, stops, effect, images, glyph transforms
// and wide colors are in its scene's lists, and those.
func sameContent(a *Scene, i int32, b *Scene, j int32) bool {
	p, q := &a.Ops[i], &b.Ops[j]
	if p.Kind != q.Kind || p.Rect != q.Rect || p.Color != q.Color {
		return false
	}
	var gx, gy []Glyph
	switch p.Kind {
	case OpGlyphs:
		if !inRange(p.Start, p.End, len(a.Glyphs)) || !inRange(q.Start, q.End, len(b.Glyphs)) {
			return false
		}
		gx, gy = a.Glyphs[p.Start:p.End], b.Glyphs[q.Start:q.End]
	case OpEffect:
		if int(p.Start) >= len(a.Effects) || int(q.Start) >= len(b.Effects) || p.Start < 0 || q.Start < 0 {
			return false
		}
		ex, ey := &a.Effects[p.Start], &b.Effects[q.Start]
		if !ex.Same(ey) || !inRange(ex.Glyphs[0], ex.Glyphs[1], len(a.Glyphs)) || !inRange(ey.Glyphs[0], ey.Glyphs[1], len(b.Glyphs)) {
			return false
		}
		gx, gy = a.Glyphs[ex.Glyphs[0]:ex.Glyphs[1]], b.Glyphs[ey.Glyphs[0]:ey.Glyphs[1]]
	}
	if !sameAffine(&p.Transform, &q.Transform) || a.ImageOf(p) != b.ImageOf(q) ||
		!sameStops(a.Stops, p.Stops, b.Stops, q.Stops) || !sameWideIn(a, p.Wide, b, q.Wide) {
		return false
	}
	x, y := *p, *q
	x.Start, x.End, y.Start, y.End = 0, 0, 0, 0
	x.Stops, y.Stops = [2]int32{}, [2]int32{}
	x.ImageIdx, y.ImageIdx = 0, 0
	x.Wide, y.Wide = 0, 0
	x.Transform, y.Transform = Affine{}, Affine{}
	if x != y {
		return false
	}
	return sameContentGlyphs(a, gx, b, gy)
}

func sameContentGlyphs(a *Scene, gx []Glyph, b *Scene, gy []Glyph) bool {
	if len(gx) != len(gy) {
		return false
	}
	if len(gx) == 0 {
		return true
	}
	noExtras := len(a.Wide) == 0 && len(b.Wide) == 0 && len(a.GlyphTransforms) == 0 && len(b.GlyphTransforms) == 0
	if noExtras && sameGlyphBytes(gx, gy) {
		return true
	}
	_ = gx[len(gy)-1]
	for k := range gy {
		g, h := &gx[k], &gy[k]
		if !sameGlyphCore(g, h) {
			return false
		}
		if !noExtras {
			if !sameWideIn(a, g.Wide, b, h.Wide) {
				return false
			}
			if g.TransformIdx != 0 || h.TransformIdx != 0 {
				ma, mb := a.GlyphTransform(g), b.GlyphTransform(h)
				if !sameAffine(&ma, &mb) {
					return false
				}
			}
		}
	}
	return true
}

func inRange(start, end int32, n int) bool { return start >= 0 && start <= end && int(end) <= n }

// sameWideIn reports whether the colors outside the sRGB gamut that wa
// points at in a's list are those wb points at in b's.
func sameWideIn(a *Scene, wa uint16, b *Scene, wb uint16) bool {
	if wa == 0 || wb == 0 {
		return wa == wb
	}
	if int(wa) > len(a.Wide) || int(wb) > len(b.Wide) {
		return false
	}
	return a.Wide[wa-1] == b.Wide[wb-1]
}
