package ui

import (
	"unsafe"

	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// layMeta is a compact, single-cache-line (64-byte) precomputed layout and
// restyle summary for a style slot in styleTable. Computing it once on style
// creation lets hot layout, restyle, absolute-positioning, and flow-indexing
// paths avoid touching the ~850-byte cstyle and eliminates cache-line straddling.
type layMeta struct {
	flags                  uint32
	padL, padT, padR, padB float32
	gapX, gapY             float32
	w, h, grow             float32
	absL, absT             float32
	restyle                uint16
	align, justify         style.Alignment
	extra                  uint8
	_                      [11]byte
}

// Compile-time check that layMeta stays exactly one 64-byte cache line.
var _ [64]byte = [unsafe.Sizeof(layMeta{})]byte{}

// Restyle summary flags (in layMeta.restyle), letting engine.restyle and
// styleTable.resolve skip scattered cstyle reads on common updates.
const (
	rfHasHover uint16 = 1 << iota
	rfHasCursor
	rfHasTransition
	rfHasExit
	rfHasZIndex
	rfHasPosition
	rfHasShadow
	rfHasBlur
	rfHasPosed
	rfHasInvisible
	rfHasOpacity
	rfHasStates
	rfHasLogical
	rfHasHitShape
)

// Extra metadata flags (in layMeta.extra).
const (
	lmeStickyOrZ         uint8 = 1 << iota
	lmeHasInk                  // Shadow, Shadows, or Blur > 0
	lmeClipBoth                // Overflow == Clip
	lmeClipX                   // Overflow == ClipX
	lmeGridItem                // ColumnStart/RowStart/ColumnSpan/RowSpan/JustifySelf/AlignSelf set
	lmeSimpleAbs               // out-of-flow, Attach==0, Right==0, Bottom==0, fixed/unset Left & Top
	lmeAlignSelfBaseline       // AlignSelf == style.Baseline
)

// Layout metadata flags (32 bits).
const (
	lmRow uint32 = 1 << iota
	lmStacked
	lmGrid
	lmWrap
	lmReverse
	lmScrollX
	lmScrollY
	lmClips
	lmOutOfFlow
	lmRelative
	lmFixedW
	lmFixedH
	lmPctW
	lmPctH
	lmIntrinsicW
	lmIntrinsicH
	lmHasMinMaxW
	lmHasMinMaxH
	lmHasMargin
	lmHasAutoMargin
	lmHasGrow
	lmHasBasis
	lmNoShrink
	lmCustomShrink
	lmHasAspect
	lmHasCollapse
	lmHasAlignSelf
	lmBaseline
	lmHasOrder
	lmYieldGrow
	lmHasAlignContent
	lmHasPad
)

// lmComplexContainer marks any container flag that prevents flexFast's non-wrap paths.
const lmComplexContainer = lmGrid | lmStacked | lmWrap | lmReverse | lmBaseline | lmHasAlignContent

// updateMeta recomputes the precomputed layout summary for slot.
func (t *styleTable) updateMeta(slot uint32) {
	s := &t.list[slot]
	var f uint32
	var ex uint8
	if s.Direction == style.Horizontal {
		f |= lmRow
	} else if s.Direction == style.Stacked {
		f |= lmStacked
	}
	if s.Columns.Len() > 0 || s.Rows.Len() > 0 {
		f |= lmGrid
	}
	if s.Wrap || s.WrapReverse {
		f |= lmWrap
	}
	if s.Reverse {
		f |= lmReverse
	}
	sx, sy := s.scrolls()
	if sx {
		f |= lmScrollX
	}
	if sy {
		f |= lmScrollY
	}
	if s.clips() {
		f |= lmClips
		switch s.Overflow {
		case style.Clip:
			ex |= lmeClipBoth
		case style.ClipX:
			ex |= lmeClipX
		}
	}
	if s.ColumnStart != 0 || s.RowStart != 0 || s.ColumnSpan != 0 || s.RowSpan != 0 || s.JustifySelf != 0 || s.AlignSelf != 0 {
		ex |= lmeGridItem
	}
	if h := &s.HitSlop; h.IsSet() {
		t.slop = max(t.slop, h.Top, h.Right, h.Bottom, h.Left)
	}
	var absL, absT float32
	if s.outOfFlow() {
		f |= lmOutOfFlow
		if s.Attach == 0 && s.Right == 0 && s.Bottom == 0 {
			lv, lok := s.Left.Resolve(inf)
			tv, tok := s.Top.Resolve(inf)
			if (s.Left == 0 || lok) && (s.Top == 0 || tok) {
				absL, absT = lv, tv
				ex |= lmeSimpleAbs
			}
		}
	} else if s.Position <= style.Relative && (s.Left != 0 || s.Right != 0 || s.Top != 0 || s.Bottom != 0) {
		f |= lmRelative
	}
	if s.Position == style.Sticky || s.ZIndex != 0 {
		ex |= lmeStickyOrZ
	}
	if s.Shadow.Color.IsSet() || s.Shadows != nil || s.Blur > 0 {
		ex |= lmeHasInk
	}
	l, top, r, b := s.edges()
	if l != 0 || top != 0 || r != 0 || b != 0 {
		f |= lmHasPad
	}
	var w, h float32
	if v, ok := s.Width.Resolve(inf); ok {
		f |= lmFixedW
		w = v
	} else if _, ok := s.Width.Percent(); ok {
		f |= lmPctW
	} else if s.Width.IsIntrinsic() {
		f |= lmIntrinsicW
	}
	if v, ok := s.Height.Resolve(inf); ok {
		f |= lmFixedH
		h = v
	} else if _, ok := s.Height.Percent(); ok {
		f |= lmPctH
	} else if s.Height.IsIntrinsic() {
		f |= lmIntrinsicH
	}
	if s.MinWidth != 0 || s.MaxWidth != 0 {
		f |= lmHasMinMaxW
	} else if f&lmFixedW != 0 && w < l+r {
		w = l + r
	}
	if s.MinHeight != 0 || s.MaxHeight != 0 {
		f |= lmHasMinMaxH
	} else if f&lmFixedH != 0 && h < top+b {
		h = top + b
	}
	if m := &s.Margin; m.IsSet() {
		f |= lmHasMargin
		if style.IsAutoMargin(m.Top) || style.IsAutoMargin(m.Right) || style.IsAutoMargin(m.Bottom) || style.IsAutoMargin(m.Left) {
			f |= lmHasAutoMargin
		}
	}
	if s.Grow > 0 {
		f |= lmHasGrow
	}
	if s.yieldGrow != 0 {
		f |= lmYieldGrow
	}
	if s.Basis != 0 {
		f |= lmHasBasis
	}
	if s.has(sa.UShrink) {
		f |= lmCustomShrink
	}
	if s.NoShrink || (f&lmCustomShrink != 0 && s.Shrink <= 0) {
		f |= lmNoShrink
	}
	if s.AspectRatio > 0 {
		f |= lmHasAspect
	}
	if s.Collapse {
		f |= lmHasCollapse
	}
	if s.AlignSelf != 0 {
		f |= lmHasAlignSelf
		if s.AlignSelf == style.Baseline {
			ex |= lmeAlignSelfBaseline
		}
	}
	if s.Align == style.Baseline {
		f |= lmBaseline
	}
	if s.Order != 0 {
		f |= lmHasOrder
	}
	if s.AlignContent != 0 {
		f |= lmHasAlignContent
	}
	var rf uint16
	if s.Hover != nil {
		rf |= rfHasHover
	}
	if s.Cursor != 0 {
		rf |= rfHasCursor
	}
	if s.Transition != nil {
		rf |= rfHasTransition
	}
	if s.Exit != nil {
		rf |= rfHasExit
	}
	if s.ZIndex != 0 {
		rf |= rfHasZIndex
	}
	if s.Position != 0 {
		rf |= rfHasPosition
	}
	if s.Shadow != (style.BoxShadow{}) || s.Shadows != nil {
		rf |= rfHasShadow
	}
	if s.Blur != 0 {
		rf |= rfHasBlur
	}
	if s.posed() {
		rf |= rfHasPosed
	}
	if s.Invisible {
		rf |= rfHasInvisible
	}
	if s.Opacity != (style.Fraction{}) {
		rf |= rfHasOpacity
	}
	if sa.HasStates(s.p()) {
		rf |= rfHasStates
	}
	if s.anyLogical() {
		rf |= rfHasLogical
	}
	if s.ClipInset != (style.Inset{}) || s.BackfaceHidden || s.HitSlop.IsSet() {
		rf |= rfHasHitShape
	}
	gx, gy := s.gaps()
	t.meta[slot] = layMeta{
		flags: f,
		padL:  l, padT: top, padR: r, padB: b,
		gapX: gx, gapY: gy,
		w: w, h: h, grow: s.Grow,
		absL: absL, absT: absT,
		restyle: rf,
		align:   s.Align, justify: s.Justify,
		extra: ex,
	}
}

// meta returns the precomputed layout summary for id's resolved style.
func (e *engine) meta(id nodeID) *layMeta { return &e.styles.meta[e.nodes[id].rstyle&styleSlotMask] }

// clipsX reports whether a node with meta m clips or scrolls horizontally
// (so its content sets no min-width floor in a flex row).
func clipsX(n *node, m *layMeta) bool {
	return m.flags&(lmScrollX|lmScrollY) != 0 || n.flags&flagVirtual != 0 || m.extra&(lmeClipBoth|lmeClipX) != 0
}

// clipsY reports whether a node with meta m clips or scrolls vertically
// (so its content sets no min-height floor in a flex column).
func clipsY(n *node, m *layMeta) bool {
	return m.flags&(lmScrollX|lmScrollY) != 0 || n.flags&flagVirtual != 0 || m.extra&lmeClipBoth != 0
}

// markPaintFast marks id dirtyPaint without climbing ancestors if the parent
// already knows it or a descendant needs painting. Sized to inline.
func (e *engine) markPaintFast(id nodeID) {
	if !e.access && !e.painting {
		n := &e.nodes[id]
		n.dirty |= dirtyPaint
		e.notePaintDirty(id)
		if p := n.parent; p != 0 && e.nodes[p].dirty&(dirtyPaint|dirtyPaint<<16) != 0 && e.nodes[p].kind != kindGroup {
			return
		}
	}
	e.mark(id, dirtyPaint)
}

// arrangeClipped arranges child c, placed at x, y in its parent, at w×h
// under the clip of an enclosing scroll container (layClip, in the
// parent's space). A box more than deferMargin out of the clip that can
// wait (canDefer) takes its size alone: its children are arranged when it
// shows or is asked where they are (realize).
func (e *engine) arrangeClipped(c nodeID, x, y, w, h float32) {
	const deferMargin = 128
	if (x+w <= e.layClip.X-deferMargin || x >= e.layClip.X+e.layClip.W+deferMargin ||
		y+h <= e.layClip.Y-deferMargin || y >= e.layClip.Y+e.layClip.H+deferMargin) && e.canDefer(c) {
		kn := &e.nodes[c]
		if !kn.laid || kn.w != w || kn.h != h || layoutDirty(kn) {
			resized := kn.laid && (kn.w != w || kn.h != h)
			kn.w, kn.h, kn.laid, kn.deferred = w, h, true, true
			kn.tight = false
			if resized {
				e.moved++
				kn.painted = false
				e.markPaintFast(c)
			}
		}
		return
	}
	e.layClip.X -= x
	e.layClip.Y -= y
	e.arrange(c, w, h)
	e.layClip.X += x
	e.layClip.Y += y
}

// clearLeafDirty clears cached intrinsic/height measurements on a dirty leaf.
//
//go:noinline
func (e *engine) clearLeafDirty(cid nodeID, kn *node) {
	if kn.ipass != e.pass {
		kn.ipass = 0
	}
	if kn.hpass != e.pass {
		kn.hpass = 0
		kn.hConst = false
	}
	if e.altHeight != nil {
		if ah, ok := e.altHeight[cid]; ok && ah.pass != e.pass {
			delete(e.altHeight, cid)
		}
	}
}

// skipInFlow reports whether a non-group child is skipped by flow layout
// (matching flowFrom: hidden nodes, and exiting nodes that are not collapsing).
func skipInFlow(flags uint16) bool {
	return flags&flagHidden != 0 || flags&(flagExiting|flagCollapsing) == flagExiting
}

// lmTightReject holds child style flags that disqualify a node from acting as
// a relayout boundary (matching isTightBoundary: grids, stacks, scrollers,
// baseline alignment, collapse, aspect ratio).
const lmTightReject = lmGrid | lmStacked | lmScrollX | lmScrollY | lmBaseline | lmHasCollapse | lmHasAspect

// setTight sets cn.tight when c is eligible to act as a relayout boundary
// given that both its width and height in its parent were independent of c's content.
func (e *engine) setTight(c nodeID, cn *node, cm *layMeta, wIndep, hIndep bool) {
	if !wIndep || !hIndep || e.insets.Bottom > 0 || cn.kind != kindBox || cn.deferred ||
		cn.flags&(flagVirtual|flagHidden|flagExiting|flagMoving|flagEntering|flagCollapsing) != 0 ||
		cm.flags&lmTightReject != 0 || cm.extra&lmeAlignSelfBaseline != 0 {
		cn.tight = false
		return
	}
	if x := e.ext[c]; x != nil && (x.widget != nil || x.scroll.snap != nil) {
		cn.tight = false
		return
	}
	cn.tight = true
}

// placeArrangeLeaf attempts to place and arrange a leaf box directly without
// recursing into arrange, avoiding defer/noteOverflow/mark overhead.
// Returns (handled, movedOrResized, overflowsParent).
func (e *engine) placeArrangeLeaf(cid nodeID, px, py, w, h, pw, ph float32, isTight bool) (handled, changed, over bool) {
	kn := &e.nodes[cid]
	if kn.kind != kindBox || kn.first != 0 ||
		kn.flags&(flagVirtual|flagMoving|flagEntering|flagPosed) != 0 ||
		e.ext[cid] != nil || (kn.parent != 0 && e.nodes[kn.parent].kind == kindGroup) {
		return false, false, false
	}
	cm := &e.styles.meta[kn.rstyle&styleSlotMask]
	if cm.flags&(lmGrid|lmScrollX|lmScrollY) != 0 {
		return false, false, false
	}
	tight := isTight && e.insets.Bottom == 0 && cm.flags&lmTightReject == 0 && cm.extra&lmeAlignSelfBaseline == 0 &&
		kn.flags&(flagHidden|flagExiting|flagCollapsing) == 0
	posChanged := !kn.laid || kn.x != px || kn.y != py
	sizeChanged := !kn.laid || kn.w != w || kn.h != h
	if !posChanged && !sizeChanged && !layoutDirty(kn) && !kn.deferred {
		kn.tight = tight
		over = px < 0 || py < 0 || px+w > pw || py+h > ph
		return true, false, over
	}
	if e.motion != nil && (kn.laid && sizeChanged || kn.flags&flagEntering != 0 || kn.laid && posChanged && !e.resized) {
		return false, false, false
	}
	e.stats.Arranged++
	if sizeChanged || posChanged {
		e.moved++
	}
	kn.x, kn.y, kn.w, kn.h, kn.laid, kn.deferred = px, py, w, h, true, false
	if layoutDirty(kn) {
		e.clearLeafDirty(cid, kn)
	}
	kn.dirty &^= dirtyLayout | dirtyLayout<<16
	kn.dirtyKid = 0
	kn.flags &^= flagOverflows
	kn.tight = tight
	if sizeChanged || posChanged {
		if e.access || e.painting {
			e.mark(cid, dirtyPaint)
		} else {
			kn.dirty |= dirtyPaint
		}
		changed = true
	}
	over = px < 0 || py < 0 || px+w > pw || py+h > ph
	return true, changed, over
}

// contentHeightFast computes the content height of a non-wrapping, non-grid,
// non-stacked flex container in a single pass without touching kidsBuf/linesBuf
// when possible, and reports whether that height is independent of width cw.
func (e *engine) contentHeightFast(id nodeID, m *layMeta, cw float32) (h float32, constH bool, ok bool) {
	if m.flags&(lmWrap|lmGrid|lmStacked|lmBaseline) != 0 || e.motion != nil {
		return 0, false, false
	}
	sx := m.flags&lmScrollX != 0
	if sx {
		if e.hasScrollBound(id, true) {
			return 0, false, false
		}
		cw = inf
	}
	if m.flags&lmRow == 0 {
		gap := m.gapY
		align := m.align
		if align == 0 {
			align = style.Stretch
		}
		constH = true
		var usedH float32
		count := 0
		for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
			cn := &e.nodes[c]
			cm := &e.styles.meta[cn.rstyle&styleSlotMask]
			if cm.flags&lmOutOfFlow != 0 {
				continue
			}
			if cm.flags&lmHasCollapse != 0 {
				return 0, false, false
			}
			var mt, mb, ml, mr float32
			autoX := false
			if cm.flags&lmHasMargin != 0 {
				mg := &e.styles.list[cn.rstyle&styleSlotMask].Margin
				if cm.flags&lmHasAutoMargin != 0 {
					autoX = style.IsAutoMargin(mg.Left) || style.IsAutoMargin(mg.Right)
					mt, mb, ml, mr = noAuto(mg.Top), noAuto(mg.Bottom), noAuto(mg.Left), noAuto(mg.Right)
				} else {
					mt, mb, ml, mr = mg.Top, mg.Bottom, mg.Left, mg.Right
				}
			}
			var chVal float32
			if cm.flags&(lmFixedH|lmHasMinMaxH|lmHasBasis|lmHasAspect|lmHasGrow|lmYieldGrow) == lmFixedH {
				chVal = cm.h
			} else {
				cs := &e.styles.list[cn.rstyle&styleSlotMask]
				al := align
				if cm.flags&lmHasAlignSelf != 0 {
					al = cs.AlignSelf
				}
				var cross float32
				if cm.flags&lmFixedW != 0 && cm.flags&lmHasMinMaxW == 0 {
					cross = cm.w
				} else if v, rok := cs.Width.Resolve(cw); rok {
					cross = e.clampWFor(c, cs, v, cw)
				} else if al == style.Stretch && !autoX && cw < inf && cm.flags&lmIntrinsicW == 0 && !e.isIcon(c) {
					cross = e.clampWFor(c, cs, cw-ml-mr, cw)
				} else {
					cross = e.fitWidthIn(c, cw-ml-mr, cw, inf)
				}
				var base float32
				hasBasis := false
				bLen := cs.basis(false)
				if v, rok := bLen.Resolve(inf); rok {
					base, hasBasis = v, true
				} else if bLen.IsIntrinsic() {
					var cConst bool
					base, cConst = e.naturalHeightConst(c, cs, cm, cross, inf)
					if !cConst {
						constH = false
					}
					hasBasis = true
				} else if cm.flags&lmFixedH != 0 {
					base = cm.h
					if cm.flags&lmHasMinMaxH != 0 {
						base, _ = cs.Height.Resolve(inf)
					}
				} else {
					var cConst bool
					base, cConst = e.naturalHeightConst(c, cs, cm, cross, inf)
					if !cConst {
						constH = false
					}
				}
				pad := cm.padT + cm.padB
				minMain, maxMain := float32(0), inf
				if cm.flags&lmHasMinMaxH != 0 {
					if v, rok := e.resolveHeightBound(c, cs, cs.MaxHeight, cross, inf); rok {
						maxMain = v
					}
					if v, rok := e.resolveHeightBound(c, cs, cs.MinHeight, cross, inf); rok {
						minMain = v
					} else if !e.clipsContent(c, cs, false) && cs.growIn(false) == 0 {
						var mh float32
						if !hasBasis {
							mh = e.clampHFor(c, cs, base, cross, inf)
						} else {
							mh = e.heightAt(c, cross, inf)
							if !e.nodes[c].hConst && cm.flags&lmFixedH == 0 {
								constH = false
							}
						}
						minMain = min(mh, maxMain)
						if own, owns := cs.Height.Resolve(inf); owns {
							minMain = min(minMain, own)
						}
					}
				} else if !e.clipsContent(c, cs, false) && cs.growIn(false) == 0 {
					mh := base
					if hasBasis {
						mh, _ = e.naturalHeightConst(c, cs, cm, cross, inf)
						if !e.nodes[c].hConst && cm.flags&lmFixedH == 0 {
							constH = false
						}
					}
					mh = max(mh, pad)
					minMain = min(mh, maxMain)
					if own, owns := cs.Height.Resolve(inf); owns {
						minMain = min(minMain, own)
					}
				}
				base = max(base, pad)
				minMain, maxMain = max(minMain, pad), max(maxMain, pad)
				chVal = max(minMain, min(base, maxMain))
			}
			if count > 0 {
				usedH += gap
			}
			usedH += chVal + mt + mb
			count++
		}
		return usedH, constH, true
	}

	// Non-wrapping Row with ch == inf: if every in-flow child has a width-
	// independent height, the row's height is max(childH + mt + mb) in ONE pass!
	var maxH float32
	for c := e.firstKid(id); c != 0; c = e.nextKid(c, id) {
		cn := &e.nodes[c]
		cm := &e.styles.meta[cn.rstyle&styleSlotMask]
		if cm.flags&lmOutOfFlow != 0 {
			continue
		}
		if cm.flags&(lmHasAspect|lmHasCollapse) != 0 {
			return 0, false, false
		}
		if cm.flags&lmHasAlignSelf != 0 && e.styles.list[cn.rstyle&styleSlotMask].AlignSelf == style.Baseline {
			return 0, false, false
		}
		var mt, mb float32
		if cm.flags&lmHasMargin != 0 {
			mg := &e.styles.list[cn.rstyle&styleSlotMask].Margin
			if cm.flags&lmHasAutoMargin != 0 {
				mt, mb = noAuto(mg.Top), noAuto(mg.Bottom)
			} else {
				mt, mb = mg.Top, mg.Bottom
			}
		}
		var chVal float32
		if cm.flags&lmFixedH != 0 {
			if cm.flags&lmHasMinMaxH == 0 {
				chVal = cm.h
			} else {
				cs := &e.styles.list[cn.rstyle&styleSlotMask]
				if cs.MinHeight.IsIntrinsic() || cs.MaxHeight.IsIntrinsic() {
					return 0, false, false
				}
				chVal = clampH(cs, cm.h, inf)
			}
		} else if cn.hpass != 0 && cn.hConst && cm.flags&lmHasMinMaxH == 0 {
			chVal = cn.hh
		} else {
			if cm.flags&lmHasMinMaxH != 0 {
				return 0, false, false
			}
			cs := &e.styles.list[cn.rstyle&styleSlotMask]
			hv, cConst := e.naturalHeightConst(c, cs, cm, inf, inf)
			if !cConst {
				return 0, false, false
			}
			chVal = max(hv, cm.padT+cm.padB)
		}
		if chVal+mt+mb > maxH {
			maxH = chVal + mt + mb
		}
	}
	return maxH, true, true
}

// naturalHeightConst is naturalHeight returning whether the computed height is
// independent of width w.
func (e *engine) naturalHeightConst(id nodeID, s *cstyle, m *layMeta, w, cb float32) (float32, bool) {
	if m.flags&lmFixedH != 0 {
		return m.h, true
	}
	if m.flags&lmPctH != 0 {
		if v, ok := s.Height.Resolve(cb); ok {
			return v, true
		}
	}
	if m.flags&lmHasAspect != 0 {
		return w / s.AspectRatio, false
	}
	n := &e.nodes[id]
	if n.kind == kindBox && n.first == 0 && n.flags&flagVirtual == 0 && m.flags&lmGrid == 0 && (e.ext[id] == nil || e.measurer(id) == nil) {
		return m.padT + m.padB, true
	}
	if n.hpass != 0 && (n.hw == w || n.hConst) {
		return n.hh, n.hConst
	}
	if e.altHeight != nil {
		if ah, has := e.altHeight[id]; has && ah.pass != 0 && ah.w == w {
			return ah.h, false
		}
	}
	e.stats.Measured++
	ch, cConst := e.contentHeightWithConst(id, s, m, max(w-m.padL-m.padR, 0))
	h := ch + m.padT + m.padB
	n = &e.nodes[id]
	if !cConst && n.hpass != 0 {
		if e.altHeight == nil {
			e.altHeight = map[nodeID]altHeight{}
		}
		e.altHeight[id] = altHeight{w: n.hw, h: n.hh, pass: n.hpass}
	} else if e.altHeight != nil {
		delete(e.altHeight, id)
	}
	n.hw, n.hh, n.hpass, n.hConst = w, h, e.pass, cConst
	return h, cConst
}

// contentHeightWithConst computes id's content height at content width cw and
// reports whether that height is independent of cw.
func (e *engine) contentHeightWithConst(id nodeID, s *cstyle, m *layMeta, cw float32) (float32, bool) {
	n := &e.nodes[id]
	switch {
	case n.kind == kindText:
		e.textReady(id)
		h := e.textHeight(id, max(cw, 1))
		return h, e.textHeightConst(id, max(cw, 1))
	case n.flags&flagVirtual != 0:
		_, h := e.ext[id].scroll.virt.contentSize()
		return h, false
	}
	if meas := e.measurer(id); meas != nil {
		_, h := meas.measureContent(cw, inf)
		_, icon := meas.(*iconState)
		return h, icon
	}
	if m.flags&lmGrid != 0 {
		return e.contentHeight(id, s, cw), false
	}
	if m.flags&lmStacked != 0 {
		_, h, _, _ := e.layoutStack(id, s, cw, inf, false, m.flags&lmScrollX != 0, false, 0, 0)
		return h, false
	}
	if h, constH, ok := e.contentHeightFast(id, m, cw); ok {
		return h, constH
	}
	_, h, _, _ := e.flex(id, s, cw, inf, false, m.flags&lmScrollX != 0, false, 0, 0)
	return h, false
}

// textHeightConst reports whether text id is as high at every width, laid
// out at width. A line that MaxLines or SingleLine cuts is as high as what of
// it shows: its height is the same wherever it is cut if nothing in it, as a
// larger span or a word in another font, is taller than its own font's line.
func (e *engine) textHeightConst(id nodeID, width float32) bool {
	ts := e.textStyleOf(id)
	if ts.noWrap {
		return true
	}
	if !ts.single && ts.maxLines != 1 {
		return false
	}
	l := e.tcache[id].l
	if !e.tcache[id].fits(width) || l.Truncated {
		p, _ := e.textParams(id, inf)
		l = e.text.LayoutFrom(l, p)
	}
	_, _, lh := e.text.Metrics(ts.ts)
	return len(l.Lines) == 0 || l.Height == lh
}

// flexFast handles common commit==true flex containers using precomputed
// layMeta, engine.fkBuf scratch slices, single-pass streaming for unbounded
// Columns and wrapping chip Rows, inline leaf box placement, inline overflow
// tracking, and out-of-flow collection. Returns handled==false to fall back
// to general flex.
func (e *engine) flexFast(id nodeID, m *layMeta, iw, ih float32, rtl, sx, sy bool, l, t float32) (usedW, usedH, spanX float32, oofStart int, over, handled bool) {
	if e.motion != nil || rtl || sx {
		return 0, 0, 0, len(e.oofBuf), false, false
	}
	row := m.flags&lmRow != 0
	align := m.align
	if align == 0 {
		align = style.Stretch
	}
	justify := m.justify
	nw, nh := e.nodes[id].w, e.nodes[id].h
	oofStart = len(e.oofBuf)

	// Fast wrapping Row path (e.g. chip/tag clouds, responsive wrapping bars).
	if m.flags&lmWrap != 0 {
		if row && m.flags&(lmGrid|lmStacked|lmReverse|lmBaseline|lmHasAlignContent) == 0 &&
			(justify == 0 || justify == style.Start) && (align == style.Start || align == style.Stretch) &&
			!sy && iw < inf && !e.styles.list[e.nodes[id].rstyle&styleSlotMask].WrapReverse {
			if uw, uh, ov, ok := e.fastWrapRow(id, m, iw, ih, l, t, nw, nh, oofStart); ok {
				return uw, uh, iw, oofStart, ov, true
			}
			e.oofBuf = e.oofBuf[:oofStart]
		}
		return 0, 0, 0, oofStart, false, false
	}

	if m.flags&lmComplexContainer != 0 {
		return 0, 0, 0, oofStart, false, false
	}
	cw, ch := iw, ih
	if sy {
		ch = inf
	}

	// Fast Row path for simple non-wrapping LTR rows.
	if row {
		if cw < inf && ch < inf {
			if justify == 0 || justify == style.Start {
				if uw, uh, ov, ok := e.fastSimpleRow(id, m, align, cw, ch, l, t, nw, nh); ok {
					return uw, uh, cw, oofStart, ov, true
				}
			}
			if uw, uh, ov, ok := e.fastRow(id, m, align, justify, cw, ch, l, t, nw, nh, oofStart); ok {
				return uw, uh, cw, oofStart, ov, true
			}
			e.oofBuf = e.oofBuf[:oofStart]
		}
		return 0, 0, 0, oofStart, false, false
	}

	// Unbounded Column (e.g. ScrollView): main size is inf so items never grow or shrink.
	if (justify == 0 || justify == style.Start) && ch >= inf {
		if uw, uh, ov, ok := e.streamColumn(id, m, align, cw, l, t, nw, nh, oofStart); ok {
			return uw, uh, cw, oofStart, ov, true
		}
		e.oofBuf = e.oofBuf[:oofStart]
	}

	// Bounded Column: fastCol handles Grow, Shrink, fixed-H, and any child count.
	if cw < inf && ch < inf {
		if uw, uh, ov, ok := e.fastCol(id, m, align, justify, cw, ch, l, t, nw, nh, oofStart); ok {
			return uw, uh, cw, oofStart, ov, true
		}
		e.oofBuf = e.oofBuf[:oofStart]
	}

	return 0, 0, 0, oofStart, false, false
}

// finishFlowIndex commits or invalidates id's vertical flow index built inline
// by streamColumn or fastCol.
func (e *engine) finishFlowIndex(id nodeID, fi *flowIndex, spans []flowSpan, maxPad, crossMin, crossMax float32, trackFlow, hasGroups bool, inFlow int, zOk bool) {
	if trackFlow && len(spans) >= flowIndexMin {
		if fi == nil {
			fi = &flowIndex{}
			e.x(id).moreOf().flow = fi
		}
		fi.spans = spans
		fi.row = false
		fi.pad = max(maxPad, 32)
		fi.crossMin, fi.crossMax = crossMin, crossMax
		if e.nodes[id].painted {
			fi.visA, fi.visB = 0, len(spans)
		} else {
			fi.visA, fi.visB = 0, 0
		}
		fi.valid = true
		e.hasFlow = true
	} else if hasGroups && inFlow >= flowIndexMin {
		e.updateFlowIndex(id, false, zOk)
	} else if e.hasFlow {
		e.invalidateNodeFlow(id)
	}
}

// fastWrapRow lays out a wrapping LTR Row (align Start or Stretch) whose
// children are simple fixed-size non-growing boxes in a single streaming pass
// with inline leaf placement.
func (e *engine) fastWrapRow(id nodeID, m *layMeta, cw, ch, l, t, nw, nh float32, oofStart int) (usedW, usedH float32, over, ok bool) {
	nodes := e.nodes
	metas := e.styles.meta
	ext := e.ext
	// Quick eligibility check: verify direct children are simple fixed-size
	// non-growing items without margins, groups, order, aspect ratio, etc.
	const rejectWrap = lmHasGrow | lmHasMargin | lmHasMinMaxW | lmHasMinMaxH | lmHasBasis |
		lmHasAspect | lmHasCollapse | lmHasAlignSelf | lmHasOrder | lmRelative | lmIntrinsicW | lmIntrinsicH
	for c := nodes[id].first; c != 0; c = nodes[c].next {
		cn := &nodes[c]
		if cn.kind == kindGroup {
			return 0, 0, false, false
		}
		if skipInFlow(cn.flags) {
			continue
		}
		cm := &metas[cn.rstyle&styleSlotMask]
		if cm.flags&lmOutOfFlow != 0 {
			continue
		}
		if cm.flags&(lmFixedW|lmFixedH) != (lmFixedW|lmFixedH) || cm.flags&rejectWrap != 0 || cm.w > cw {
			return 0, 0, false, false
		}
	}
	gapX, gapY := m.gapX, m.gapY
	parentPaintDirty := false
	clipped := e.layClipped
	noAccessPaint := !e.access && !e.painting
	noBottomInset := e.insets.Bottom == 0
	prevWI, prevHI := e.layWIndep, e.layHIndep

	var lineW, lineH, crossPos float32
	lineCount := 0
	xPos := l
	for c := nodes[id].first; c != 0; c = nodes[c].next {
		cn := &nodes[c]
		if skipInFlow(cn.flags) {
			continue
		}
		cm := &metas[cn.rstyle&styleSlotMask]
		if cm.flags&lmOutOfFlow != 0 {
			e.oofBuf = append(e.oofBuf, c)
			continue
		}
		w, h := cm.w, cm.h
		if lineCount > 0 && lineW+gapX+w > cw {
			if lineW > usedW {
				usedW = lineW
			}
			if usedH > 0 {
				usedH += gapY
			}
			usedH += lineH
			crossPos = usedH + gapY
			lineW, lineH, lineCount = 0, 0, 0
			xPos = l
		}
		if lineCount == 0 {
			lineW = w
			lineH = h
		} else {
			xPos += gapX
			lineW += gapX + w
			if h > lineH {
				lineH = h
			}
		}
		lineCount++
		py := t + crossPos
		if cn.kind == kindBox && cn.first == 0 && cn.flags&(flagVirtual|flagMoving|flagEntering|flagPosed) == 0 &&
			ext[c] == nil && cm.flags&(lmGrid|lmScrollX|lmScrollY) == 0 {
			isTight := noBottomInset && cm.flags&lmTightReject == 0 && cm.extra&lmeAlignSelfBaseline == 0 &&
				cn.flags&(flagHidden|flagExiting|flagCollapsing) == 0
			posChanged := !cn.laid || cn.x != xPos || cn.y != py
			sizeChanged := !cn.laid || cn.w != w || cn.h != h
			if posChanged || sizeChanged {
				e.stats.Arranged++
				e.moved++
				if layoutDirty(cn) {
					e.clearLeafDirty(c, cn)
				}
				cn.x, cn.y, cn.w, cn.h, cn.laid, cn.deferred = xPos, py, w, h, true, false
				cn.dirty &^= dirtyLayout | dirtyLayout<<16
				cn.dirtyKid = 0
				cn.flags &^= flagOverflows
				cn.tight = isTight
				if noAccessPaint {
					cn.dirty |= dirtyPaint
				} else {
					e.mark(c, dirtyPaint)
				}
				parentPaintDirty = true
			} else if layoutDirty(cn) || cn.deferred {
				e.stats.Arranged++
				e.clearLeafDirty(c, cn)
				cn.deferred = false
				cn.dirty &^= dirtyLayout | dirtyLayout<<16
				cn.dirtyKid = 0
				cn.flags &^= flagOverflows
				cn.tight = isTight
			} else {
				cn.tight = isTight
			}
			if xPos < 0 || py < 0 || xPos+w > nw || py+h > nh {
				over = true
			}
		} else {
			e.place(c, xPos, py)
			e.layWIndep, e.layHIndep = true, true
			if clipped {
				e.arrangeClipped(c, xPos, py, w, h)
			} else {
				e.arrange(c, w, h)
			}
			e.layWIndep, e.layHIndep = prevWI, prevHI
			kn := &e.nodes[c]
			e.setTight(c, kn, &e.styles.meta[kn.rstyle&styleSlotMask], true, true)
			if xPos < 0 || py < 0 || xPos+w > nw || py+h > nh || kn.flags&(flagOverflows|flagPosed|flagMoving) != 0 {
				over = true
			}
		}
		xPos += w
	}
	if lineCount > 0 {
		if lineW > usedW {
			usedW = lineW
		}
		if usedH > 0 {
			usedH += gapY
		}
		usedH += lineH
	}
	if parentPaintDirty {
		e.markPaintFast(id)
	}
	if e.hasFlow {
		e.updateFlowIndex(id, true, false)
	}
	return usedW, usedH, over, true
}

// streamColumn lays out an unbounded (ch == inf, e.g. ScrollView) vertical
// non-wrapping LTR column with Justify Start in ONE streaming pass without
// buffering kids when no child sets Order, Collapse, or auto margins.
func (e *engine) streamColumn(id nodeID, m *layMeta, align style.Alignment, cw, l, t, nw, nh float32, oofStart int) (usedW, usedH float32, over, ok bool) {
	gap := m.gapY
	pos := float32(0)
	inFlow := 0
	parentPaintDirty := false
	nodes := e.nodes
	metas := e.styles.meta
	clipped := e.layClipped
	prevWI, prevHI := e.layWIndep, e.layHIndep

	hasGroups := false
	for raw := nodes[id].first; raw != 0; raw = nodes[raw].next {
		if nodes[raw].kind == kindGroup {
			hasGroups = true
			break
		}
	}
	// Pre-scan for unsupported child features before placing any child so we
	// never partially commit positions and return ok=false.
	for sc := func() nodeID {
		if hasGroups {
			return e.firstKid(id)
		}
		return nodes[id].first
	}(); sc != 0; {
		sn := &nodes[sc]
		if hasGroups || !skipInFlow(sn.flags) {
			sm := &metas[sn.rstyle&styleSlotMask]
			if sm.flags&lmOutOfFlow == 0 && sm.flags&(lmHasOrder|lmHasCollapse|lmHasAutoMargin) != 0 {
				return 0, 0, false, false
			}
			// A minimum or maximum height in percent is of the scrollport
			// here, which flex resolves.
			if sm.flags&(lmOutOfFlow|lmHasMinMaxH) == lmHasMinMaxH && m.flags&lmScrollY != 0 {
				if cs := &e.styles.list[sn.rstyle&styleSlotMask]; hasPercent(cs.MinHeight) || hasPercent(cs.MaxHeight) {
					return 0, 0, false, false
				}
			}
		}
		if hasGroups {
			sc = e.nextKid(sc, id)
		} else {
			sc = sn.next
		}
	}

	visH := max(nh-m.padT-m.padB, 0)
	zOk := !e.zUsed || !e.zOrdered(id)
	var fi *flowIndex
	var spans []flowSpan
	var maxPad, crossMin, crossMax float32
	trackFlow := zOk && !hasGroups
	if trackFlow {
		if x := e.ext[id]; x != nil && x.more.flow != nil {
			fi = x.more.flow
			fi.valid = false
			spans = fi.spans[:0]
		}
	}
	var c nodeID
	if hasGroups {
		c = e.firstKidCommit(id)
	} else {
		c = nodes[id].first
	}
	for c != 0 {
		var nextC nodeID
		if hasGroups {
			nextC = e.nextKidCommit(c, id)
		} else {
			nextC = nodes[c].next
		}
		cn := &e.nodes[c]
		if !hasGroups && skipInFlow(cn.flags) {
			c = nextC
			continue
		}
		cm := &e.styles.meta[cn.rstyle&styleSlotMask]
		if cm.flags&lmOutOfFlow != 0 {
			e.oofBuf = append(e.oofBuf, c)
			trackFlow = false
			c = nextC
			continue
		}
		var mt, mb, ml, mr float32
		if cm.flags&lmHasMargin != 0 {
			mg := &e.styles.list[cn.rstyle&styleSlotMask].Margin
			mt, mb, ml, mr = mg.Top, mg.Bottom, mg.Left, mg.Right
		}
		al := align
		if cm.flags&lmHasAlignSelf != 0 {
			al = e.styles.list[cn.rstyle&styleSlotMask].AlignSelf
		}
		var w float32
		wIndep := false
		if cm.flags&lmFixedW != 0 && cm.flags&lmHasMinMaxW == 0 {
			w, wIndep = cm.w, true
		} else if cm.flags&(lmFixedW|lmPctW|lmIntrinsicW|lmHasMinMaxW) == 0 && al == style.Stretch && cw < inf && (e.ext[c] == nil || !e.isIcon(c)) {
			w = max(cw-ml-mr, cm.padL+cm.padR)
			wIndep = prevWI
		} else {
			cs := &e.styles.list[cn.rstyle&styleSlotMask]
			noIntMinMax := !cs.MinWidth.IsIntrinsic() && !cs.MaxWidth.IsIntrinsic()
			if v, rok := cs.Width.Resolve(cw); rok {
				w = e.clampWFor(c, cs, v, cw)
				wIndep = noIntMinMax && (cm.flags&lmFixedW != 0 || prevWI)
			} else if al == style.Stretch && cw < inf && cm.flags&lmIntrinsicW == 0 && !e.isIcon(c) {
				w, wIndep = e.clampWFor(c, cs, cw-ml-mr, cw), prevWI && noIntMinMax
			} else {
				w = e.fitWidthIn(c, cw-ml-mr, cw, inf)
			}
		}
		var h float32
		hIndep := false
		if cm.flags&(lmFixedH|lmHasMinMaxH|lmHasBasis|lmHasAspect|lmHasGrow|lmYieldGrow) == lmFixedH {
			h, hIndep = cm.h, true
		} else if cm.flags&(lmFixedH|lmPctH|lmHasMinMaxH|lmHasBasis|lmHasAspect|lmHasGrow|lmYieldGrow) == 0 &&
			cn.hpass != 0 && (cn.hw == w || cn.hConst) {
			// Inline hConst / cached naturalHeight hit — ZERO function calls!
			h = max(cn.hh, cm.padT+cm.padB)
		} else {
			cs := &e.styles.list[cn.rstyle&styleSlotMask]
			var base float32
			hasBasis := false
			bLen := cs.basis(false)
			if v, rok := bLen.Resolve(inf); rok {
				base, hasBasis = v, true
				hIndep = true
			} else if bLen.IsIntrinsic() {
				base, _ = e.naturalHeightConst(c, cs, cm, w, inf)
				hasBasis = true
			} else if cm.flags&lmFixedH != 0 {
				base = cm.h
				if cm.flags&lmHasMinMaxH != 0 {
					base, _ = cs.Height.Resolve(inf)
				}
				hIndep = true
			} else {
				base, _ = e.naturalHeightConst(c, cs, cm, w, inf)
			}
			pad := cm.padT + cm.padB
			minMain, maxMain := float32(0), inf
			if cm.flags&lmHasMinMaxH != 0 {
				if cs.MinHeight.IsIntrinsic() || cs.MaxHeight.IsIntrinsic() {
					hIndep = false
				}
				if v, rok := e.resolveHeightBound(c, cs, cs.MaxHeight, w, inf); rok {
					maxMain = v
				}
				if v, rok := e.resolveHeightBound(c, cs, cs.MinHeight, w, inf); rok {
					minMain = v
				} else if !e.clipsContent(c, cs, false) && cs.growIn(false) == 0 {
					var mh float32
					if !hasBasis {
						mh = e.clampHFor(c, cs, base, w, inf)
					} else {
						mh = e.heightAt(c, w, inf)
						hIndep = false
					}
					minMain = min(mh, maxMain)
					if own, owns := cs.Height.Resolve(inf); owns {
						minMain = min(minMain, own)
					}
				}
			} else if !e.clipsContent(c, cs, false) && cs.growIn(false) == 0 {
				mh := base
				if hasBasis {
					mh, _ = e.naturalHeightConst(c, cs, cm, w, inf)
					hIndep = false
				}
				minMain = min(max(mh, pad), maxMain)
				if own, owns := cs.Height.Resolve(inf); owns {
					minMain = min(minMain, own)
				}
			}
			base = max(base, pad)
			minMain, maxMain = max(minMain, pad), max(maxMain, pad)
			h = max(minMain, min(base, maxMain))
		}
		if inFlow > 0 {
			pos += gap
		}
		var crossOff float32
		room := cw - w - ml - mr
		switch al {
		case style.Center:
			crossOff = room / 2
		case style.End:
			crossOff = room
		}
		px, py := l+crossOff+ml, t+pos+mt
		if cm.flags&lmRelative != 0 {
			dx, dy := e.styles.list[cn.rstyle&styleSlotMask].relative(false, cw, visH)
			px, py = px+dx, py+dy
		}
		if w+ml+mr > usedW {
			usedW = w + ml + mr
		}
		if handled, chg, ov := e.placeArrangeLeaf(c, px, py, w, h, nw, nh, wIndep && hIndep); handled {
			if chg {
				parentPaintDirty = true
			}
			if ov {
				over = true
			}
		} else {
			e.place(c, px, py)
			if clipped {
				e.layWIndep, e.layHIndep = wIndep, hIndep
				e.arrangeClipped(c, px, py, w, h)
				e.layWIndep, e.layHIndep = prevWI, prevHI
				kn := &e.nodes[c]
				e.setTight(c, kn, &e.styles.meta[kn.rstyle&styleSlotMask], wIndep, hIndep)
			} else {
				e.layWIndep, e.layHIndep = wIndep, hIndep
				e.arrange(c, w, h)
				e.layWIndep, e.layHIndep = prevWI, prevHI
				kn := &e.nodes[c]
				e.setTight(c, kn, &e.styles.meta[kn.rstyle&styleSlotMask], wIndep, hIndep)
			}
			kn := &e.nodes[c]
			if px < 0 || py < 0 || px+w > nw || py+h > nh || kn.flags&(flagOverflows|flagPosed|flagMoving) != 0 {
				over = true
			}
		}
		if trackFlow {
			kn := &e.nodes[c]
			if kn.flags&(flagExiting|flagPosed|flagMoving|flagEntering|flagCollapsing|flagOverflows) != 0 || kn.lifted || cm.extra&lmeStickyOrZ != 0 {
				trackFlow = false
			} else if tx := e.ext[c]; tx != nil && (tx.more.draw != nil || tx.more.drawOver != nil || tx.more.fx != nil || tx.more.rules != nil && tx.more.rules.debug) {
				trackFlow = false
			} else {
				s0, e0 := py, py+h
				if len(spans) > 0 {
					prev := spans[len(spans)-1]
					if s0 < prev.start || e0 < prev.end {
						trackFlow = false
					} else {
						if px < crossMin {
							crossMin = px
						}
						if px+w > crossMax {
							crossMax = px + w
						}
					}
				} else {
					crossMin, crossMax = px, px+w
				}
				if trackFlow {
					if cm.extra&lmeHasInk != 0 {
						cs := &e.styles.list[kn.rstyle&styleSlotMask]
						if im := e.reach(c, false) + 3*max(cs.Blur, 0) + 16; im > maxPad {
							maxPad = im
						}
					}
					spans = append(spans, flowSpan{id: c, start: s0, end: e0})
				}
			}
		}
		pos += mt + h + mb
		inFlow++
		c = nextC
	}
	if parentPaintDirty {
		e.markPaintFast(id)
	}
	e.finishFlowIndex(id, fi, spans, maxPad, crossMin, crossMax, trackFlow, hasGroups, inFlow, zOk)
	return usedW, pos, over, true
}

// fastKid is a compact 40-byte per-child record stored in engine.fkBuf for
// non-wrapping flex containers of any size (zero stack zeroing).
type fastKid struct {
	id               nodeID
	base, hyp, main  float32
	minMain, maxMain float32
	cross            float32
	grow, shrink     float32
	flags            uint16
	align            style.Alignment
}

const (
	fkCrossKnown uint16 = 1 << iota
	fkStretch
	fkWIndep
	fkHIndep
	fkFrozen
	fkUp
	fkDown
	fkEmptyLeaf
	fkCanTight
)

const (
	lmFastReject = lmHasMargin | lmHasCollapse | lmHasOrder | lmHasAspect | lmIntrinsicW | lmIntrinsicH | lmYieldGrow | lmRelative
	lmFastPlain  = lmOutOfFlow | lmFastReject | lmHasAlignSelf | lmHasMinMaxW | lmHasMinMaxH | lmHasBasis | lmPctW | lmPctH | lmCustomShrink
)

// clearGroupDirty clears layout dirty bits on non-hidden kindGroup descendants
// directly flattened into id's flow (matching firstKidCommit/nextKidCommit).
func (e *engine) clearGroupDirty(id nodeID) {
	for c := e.nodes[id].first; c != 0; c = e.nodes[c].next {
		cn := &e.nodes[c]
		if cn.kind == kindGroup && cn.flags&flagHidden == 0 {
			if cn.dirtyKid == dirtyKidSome {
				e.dropDirtyKids(c)
			}
			cn.dirty &^= dirtyLayout | dirtyLayout<<16
			cn.dirtyKid = 0
			if cn.first != 0 {
				e.clearGroupDirty(c)
			}
		}
	}
}

// fastSimpleRow lays out a non-wrapping LTR Row with Justify Start whose
// children are all plain fixed-width or zero-pad Grow leaf boxes in two tight
// register-resident passes over e.nodes with zero fkBuf writes/reads.
func (e *engine) fastSimpleRow(id nodeID, m *layMeta, align style.Alignment, cw, ch, l, t, nw, nh float32) (usedW, usedH float32, over, ok bool) {
	nodes := e.nodes
	metas := e.styles.meta
	ext := e.ext
	first := nodes[id].first
	if first == 0 {
		if e.hasFlow && ext[id] != nil {
			e.invalidateNodeFlow(id)
		}
		return 0, 0, false, true
	}
	// O(1) fast reject for mixed rows (e.g. Row{Box, Text} or nested containers)
	// so falling back to fastRow never double-scans their children.
	last := nodes[id].last
	if nodes[first].kind != kindBox || nodes[first].first != 0 || nodes[last].kind != kindBox || nodes[last].first != 0 {
		return 0, 0, false, false
	}
	const rejectLeaf = flagHidden | flagExiting | flagVirtual | flagMoving | flagEntering | flagPosed | flagCollapsing
	const rejectMeta = lmFastPlain | lmGrid | lmScrollX | lmScrollY
	var fixedSum, totalGrow float32
	count := 0
	for c := first; c != 0; c = nodes[c].next {
		cn := &nodes[c]
		if cn.kind != kindBox || cn.first != 0 || cn.flags&rejectLeaf != 0 || ext[c] != nil {
			return 0, 0, false, false
		}
		cm := &metas[cn.rstyle&styleSlotMask]
		if cm.flags&rejectMeta != 0 {
			return 0, 0, false, false
		}
		if cm.flags&lmFixedH == 0 && align != style.Stretch {
			return 0, 0, false, false
		}
		if cm.flags&lmHasGrow != 0 {
			if cm.flags&lmFixedW != 0 || cm.padL+cm.padR != 0 {
				return 0, 0, false, false
			}
			totalGrow += cm.grow
		} else if cm.flags&lmFixedW != 0 {
			fixedSum += cm.w
		} else {
			return 0, 0, false, false
		}
		count++
	}
	gap := m.gapX
	gaps := gap * float32(count-1)
	space := cw - gaps
	if fixedSum > space {
		return 0, 0, false, false
	}
	var growUnit float64
	usedMain := fixedSum + gaps
	if totalGrow > 0 {
		growUnit = float64(space-fixedSum) / float64(totalGrow)
		usedMain = cw
	}
	pos := float32(0)
	var usedCross float32
	parentPaintDirty := false
	noAccessPaint := !e.access && !e.painting
	noBottomInset := e.insets.Bottom == 0
	prevHI := e.layHIndep
	prevWI := e.layWIndep
	for c := first; c != 0; c = nodes[c].next {
		cn := &nodes[c]
		cm := &metas[cn.rstyle&styleSlotMask]
		var w float32
		var wIndep bool
		if cm.flags&lmHasGrow != 0 {
			w = float32(growUnit * float64(cm.grow))
			wIndep = prevWI && clipsX(cn, cm)
		} else {
			w = cm.w
			wIndep = true
		}
		var h float32
		hIndep := true
		if cm.flags&lmFixedH != 0 {
			h = cm.h
		} else {
			h = max(ch, cm.padT+cm.padB)
			hIndep = prevHI
		}
		if h > usedCross {
			usedCross = h
		}
		var crossOff float32
		switch align {
		case style.Center:
			crossOff = (ch - h) / 2
		case style.End:
			crossOff = ch - h
		}
		px, py := l+pos, t+crossOff
		isTight := wIndep && hIndep && noBottomInset && cm.flags&lmTightReject == 0
		if !cn.laid || cn.x != px || cn.y != py || cn.w != w || cn.h != h {
			e.stats.Arranged++
			e.moved++
			if layoutDirty(cn) {
				e.clearLeafDirty(c, cn)
			}
			cn.x, cn.y, cn.w, cn.h, cn.laid, cn.deferred = px, py, w, h, true, false
			cn.dirty &^= dirtyLayout | dirtyLayout<<16
			cn.dirtyKid = 0
			cn.flags &^= flagOverflows
			cn.tight = isTight
			if noAccessPaint {
				cn.dirty |= dirtyPaint
			} else {
				e.mark(c, dirtyPaint)
			}
			parentPaintDirty = true
		} else if layoutDirty(cn) || cn.deferred {
			e.stats.Arranged++
			e.clearLeafDirty(c, cn)
			cn.deferred = false
			cn.dirty &^= dirtyLayout | dirtyLayout<<16
			cn.dirtyKid = 0
			cn.flags &^= flagOverflows
			cn.tight = isTight
		} else {
			cn.tight = isTight
		}
		if px < 0 || py < 0 || px+w > nw || py+h > nh {
			over = true
		}
		pos += w + gap
	}
	if parentPaintDirty {
		e.markPaintFast(id)
	}
	if count >= flowIndexMin {
		e.updateFlowIndex(id, true, !e.zUsed || !e.zOrdered(id))
	} else if e.hasFlow && ext[id] != nil {
		e.invalidateNodeFlow(id)
	}
	return usedMain, usedCross, over, true
}

// fastRow lays out a simple non-wrapping LTR Row of any size using layMeta and
// engine.fkBuf (never touching cstyle for simple children), inline kindGroup
// flattening, single-pass flex growth, and inline leaf placement.
func (e *engine) fastRow(id nodeID, m *layMeta, align, justify style.Alignment, cw, ch, l, t, nw, nh float32, oofStart int) (usedW, usedH float32, over, ok bool) {
	start := len(e.fkBuf)
	gap := m.gapX
	var sumHyp, totalGrow, totalShrink float32
	var freeBase, gsum float64
	growMayClamp := false
	canShrinkAny := false
	needCrossMeasure := false
	prevWI, prevHI := e.layWIndep, e.layHIndep
	nodes := e.nodes
	styles := e.styles.list
	metas := e.styles.meta
	ext := e.ext
	hasGroups := false
	for c := nodes[id].first; c != 0; {
		cn := &nodes[c]
		if cn.kind == kindGroup {
			hasGroups = true
			c = e.flowFrom(c, id, false)
			if c == 0 {
				break
			}
			cn = &nodes[c]
		}
		var nextC nodeID
		if hasGroups {
			nextC = e.nextKid(c, id)
		} else {
			nextC = cn.next
			if skipInFlow(cn.flags) {
				c = nextC
				continue
			}
		}
		cm := &metas[cn.rstyle&styleSlotMask]
		if cm.flags&lmOutOfFlow != 0 {
			e.oofBuf = append(e.oofBuf, c)
			c = nextC
			continue
		}
		if cm.flags&lmFastReject != 0 {
			e.fkBuf = e.fkBuf[:start]
			return 0, 0, false, false
		}
		al := align
		if cm.flags&lmHasAlignSelf != 0 {
			al = styles[cn.rstyle&styleSlotMask].AlignSelf
			if al == style.Baseline {
				e.fkBuf = e.fkBuf[:start]
				return 0, 0, false, false
			}
		}
		var fk fastKid
		fk.id = c
		fk.align = al
		// Cross height.
		if cm.flags&lmFixedH != 0 && cm.flags&lmHasMinMaxH == 0 {
			fk.cross = cm.h
			fk.flags |= fkCrossKnown | fkHIndep
		} else if cm.flags&(lmFixedH|lmPctH) != 0 {
			cs := &styles[cn.rstyle&styleSlotMask]
			if cs.MinHeight.IsIntrinsic() || cs.MaxHeight.IsIntrinsic() {
				e.fkBuf = e.fkBuf[:start]
				return 0, 0, false, false
			}
			if v, rok := cs.Height.Resolve(ch); rok {
				fk.cross = clampH(cs, v, ch)
				fk.flags |= fkCrossKnown
				if cm.flags&lmFixedH != 0 || prevHI {
					fk.flags |= fkHIndep
				}
			} else {
				needCrossMeasure = true
			}
		} else if al == style.Stretch && (ext[c] == nil || !e.isIcon(c)) {
			fk.flags |= fkStretch | fkCrossKnown
			if cm.flags&lmHasMinMaxH == 0 {
				fk.cross = max(ch, cm.padT+cm.padB)
				if prevHI {
					fk.flags |= fkHIndep
				}
			} else {
				cs := &styles[cn.rstyle&styleSlotMask]
				if cs.MinHeight.IsIntrinsic() || cs.MaxHeight.IsIntrinsic() {
					e.fkBuf = e.fkBuf[:start]
					return 0, 0, false, false
				}
				fk.cross = clampH(cs, ch, ch)
				if prevHI {
					fk.flags |= fkHIndep
				}
			}
		} else {
			needCrossMeasure = true
		}
		// Grow & flex base width.
		grow := cm.grow
		if grow > 0 {
			fk.grow = grow
			totalGrow += grow
		}
		var own float32
		var owns, hasBasis bool
		if cm.flags&lmFixedW != 0 {
			own, owns = cm.w, true
			if cm.flags&lmHasMinMaxW != 0 {
				own, _ = styles[cn.rstyle&styleSlotMask].Width.Resolve(cw)
			}
		} else if cm.flags&lmPctW != 0 {
			own, owns = styles[cn.rstyle&styleSlotMask].Width.Resolve(cw)
		}
		if cm.flags&lmHasBasis != 0 {
			b := styles[cn.rstyle&styleSlotMask].Basis
			if b.IsIntrinsic() {
				e.fkBuf = e.fkBuf[:start]
				return 0, 0, false, false
			}
			if v, rok := b.Resolve(cw); rok {
				fk.base, hasBasis = v, true
			}
		} else if grow > 0 {
			fk.base, hasBasis = 0, true
		}
		pad := cm.padL + cm.padR
		isEmptyLeaf := cn.kind == kindBox && cn.first == 0 && cn.flags&flagVirtual == 0 && ext[c] == nil && cm.flags&lmGrid == 0
		if !hasBasis {
			if owns {
				fk.base = own
			} else if isEmptyLeaf {
				fk.base = pad
			} else {
				fk.base, _ = e.contentWidths(c)
			}
		}
		// Min / max main width.
		fk.maxMain = inf
		wIndep := false
		minFromContent := false
		if cm.flags&lmHasMinMaxW != 0 {
			cs := &styles[cn.rstyle&styleSlotMask]
			if cs.MinWidth.IsIntrinsic() || cs.MaxWidth.IsIntrinsic() {
				e.fkBuf = e.fkBuf[:start]
				return 0, 0, false, false
			}
			if v, rok := cs.MaxWidth.Resolve(cw); rok {
				fk.maxMain = v
			}
			if v, rok := cs.MinWidth.Resolve(cw); rok {
				fk.minMain = v
				wIndep = hasBasis || owns
			} else if !clipsX(cn, cm) {
				var mn float32
				if isEmptyLeaf {
					mn = pad
				} else {
					mn = e.intrinsic(c, false)
				}
				fk.minMain = min(mn, fk.maxMain)
				if owns {
					fk.minMain = min(fk.minMain, own)
				}
				minFromContent = true
			} else {
				wIndep = hasBasis || owns
			}
		} else if !clipsX(cn, cm) {
			if cm.flags&lmFixedW != 0 {
				fk.minMain = cm.w
			} else if isEmptyLeaf {
				fk.minMain = pad
				minFromContent = true
			} else if cn.ipass != 0 {
				// Inline contentWidths cache hit!
				fk.minMain = max(cn.imin, pad)
				if owns {
					fk.minMain = min(fk.minMain, own)
				}
				minFromContent = true
			} else {
				_, mn := e.contentWidths(c)
				fk.minMain = max(mn, pad)
				if owns {
					fk.minMain = min(fk.minMain, own)
				}
				minFromContent = true
			}
		} else {
			wIndep = hasBasis || owns
		}
		if fk.base < pad {
			fk.base = pad
		}
		if fk.minMain < pad {
			fk.minMain = pad
		}
		if fk.maxMain < pad {
			fk.maxMain = pad
		}
		fk.hyp = max(fk.minMain, min(fk.base, fk.maxMain))
		fk.main = fk.hyp
		if cm.flags&lmNoShrink == 0 {
			sf := float32(1)
			if cm.flags&lmCustomShrink != 0 {
				sf = max(styles[cn.rstyle&styleSlotMask].Shrink, 0)
			}
			fk.shrink = sf * max(fk.base-pad, 0)
			totalShrink += fk.shrink
			if fk.shrink > 0 && fk.base > fk.minMain {
				canShrinkAny = true
			}
		}
		fixedMain := cm.flags&lmFixedW != 0 && !hasBasis && grow == 0
		if (wIndep || (!minFromContent && (hasBasis || owns))) && (fixedMain || prevWI) {
			fk.flags |= fkWIndep
		}
		if isEmptyLeaf && cn.flags&(flagMoving|flagEntering|flagPosed) == 0 && cm.flags&(lmScrollX|lmScrollY) == 0 {
			fk.flags |= fkEmptyLeaf
			if cm.flags&lmTightReject == 0 && cm.extra&lmeAlignSelfBaseline == 0 && cn.flags&(flagHidden|flagExiting|flagCollapsing) == 0 {
				fk.flags |= fkCanTight
			}
		}
		sumHyp += fk.hyp
		if fk.grow > 0 && fk.base <= fk.hyp {
			freeBase += float64(fk.base)
			gsum += float64(fk.grow)
			if fk.minMain > 0 || fk.maxMain < inf {
				growMayClamp = true
			}
		} else {
			freeBase += float64(fk.hyp)
		}
		e.fkBuf = append(e.fkBuf, fk)
		c = nextC
	}
	if hasGroups {
		e.clearGroupDirty(id)
	}
	n := len(e.fkBuf) - start
	if n == 0 {
		return 0, 0, false, true
	}
	buf := e.fkBuf[start:]
	gaps := gap * float32(n-1)
	space := cw - gaps
	growing := sumHyp < space
	var usedMain float32
	lineShrunk := false
	inlineGrow := false
	var growScale float64
	switch {
	case growing && totalGrow == 0:
		usedMain = sumHyp + gaps
	case !growing && (totalShrink == 0 || !canShrinkAny):
		usedMain = sumHyp + gaps
	case growing:
		if gsum == 0 {
			usedMain = sumHyp + gaps
		} else if freeGrow := float64(space) - freeBase; !growMayClamp && freeGrow >= 0 {
			growScale = freeGrow / gsum
			usedMain = cw
			if needCrossMeasure {
				for i := range n {
					k := &buf[i]
					if k.grow > 0 && k.base <= k.hyp {
						k.main = float32(float64(k.base) + growScale*float64(k.grow))
					}
				}
			} else {
				inlineGrow = true
			}
		} else {
			clampedAny := false
			usedMain = gaps
			invSum := freeGrow / gsum
			for i := range n {
				k := &buf[i]
				if k.grow > 0 && k.base <= k.hyp {
					v := float32(float64(k.base) + invSum*float64(k.grow))
					if v < k.minMain || v > k.maxMain {
						clampedAny = true
						break
					}
					k.main = v
				}
				usedMain += k.main
			}
			if clampedAny {
				usedMain = resolveFastFlexible(buf, space, true, gaps)
			}
		}
	default:
		lineShrunk = true
		usedMain = resolveFastFlexible(buf, space, false, gaps)
	}
	lineCross := ch
	var usedCross float32
	if needCrossMeasure {
		for i := range n {
			k := &e.fkBuf[start+i]
			if k.flags&fkCrossKnown == 0 {
				k.cross = e.heightAt(k.id, k.main, ch)
				k = &e.fkBuf[start+i]
			}
			if k.cross > usedCross {
				usedCross = k.cross
			}
		}
		buf = e.fkBuf[start:]
		nodes = e.nodes
	}
	free := max(cw-usedMain, 0)
	pos, between := spread(justify, free, n)
	parentPaintDirty := false
	clipped := e.layClipped
	noAccessPaint := !e.access && !e.painting && !hasGroups
	noBottomInset := e.insets.Bottom == 0
	for i := range n {
		k := &buf[i]
		if !needCrossMeasure && k.cross > usedCross {
			usedCross = k.cross
		}
		if i > 0 {
			pos += gap + between
		}
		var crossOff float32
		switch k.align {
		case style.Center:
			crossOff = (lineCross - k.cross) / 2
		case style.End:
			crossOff = lineCross - k.cross
		}
		w := k.main
		if inlineGrow && k.grow > 0 && k.base <= k.hyp {
			w = float32(float64(k.base) + growScale*float64(k.grow))
		}
		px, py, h := l+pos, t+crossOff, k.cross
		wIndep := k.flags&fkWIndep != 0 && (!lineShrunk || k.shrink == 0)
		hIndep := k.flags&fkHIndep != 0
		if k.flags&fkEmptyLeaf != 0 {
			kn := &nodes[k.id]
			isTight := wIndep && hIndep && noBottomInset && k.flags&fkCanTight != 0
			if !kn.laid || kn.x != px || kn.y != py || kn.w != w || kn.h != h {
				e.stats.Arranged++
				e.moved++
				if layoutDirty(kn) {
					e.clearLeafDirty(k.id, kn)
				}
				kn.x, kn.y, kn.w, kn.h, kn.laid, kn.deferred = px, py, w, h, true, false
				kn.dirty &^= dirtyLayout | dirtyLayout<<16
				kn.dirtyKid = 0
				kn.flags &^= flagOverflows
				kn.tight = isTight
				if noAccessPaint {
					kn.dirty |= dirtyPaint
				} else {
					e.mark(k.id, dirtyPaint)
				}
				parentPaintDirty = true
			} else if layoutDirty(kn) || kn.deferred {
				e.stats.Arranged++
				e.clearLeafDirty(k.id, kn)
				kn.deferred = false
				kn.dirty &^= dirtyLayout | dirtyLayout<<16
				kn.dirtyKid = 0
				kn.flags &^= flagOverflows
				kn.tight = isTight
			} else {
				kn.tight = isTight
			}
			if px < 0 || py < 0 || px+w > nw || py+h > nh {
				over = true
			}
		} else {
			cid := k.id
			e.place(cid, px, py)
			e.layWIndep, e.layHIndep = wIndep, hIndep
			if clipped {
				e.arrangeClipped(cid, px, py, w, h)
			} else {
				e.arrange(cid, w, h)
			}
			e.layWIndep, e.layHIndep = prevWI, prevHI
			nodes = e.nodes
			buf = e.fkBuf[start:]
			kn := &nodes[cid]
			e.setTight(cid, kn, &e.styles.meta[kn.rstyle&styleSlotMask], wIndep, hIndep)
			if px < 0 || py < 0 || px+w > nw || py+h > nh || kn.flags&(flagOverflows|flagPosed|flagMoving) != 0 {
				over = true
			}
		}
		pos += w
	}
	e.fkBuf = e.fkBuf[:start]
	if parentPaintDirty {
		e.markPaintFast(id)
	}
	if n >= flowIndexMin {
		e.updateFlowIndex(id, true, !e.zUsed || !e.zOrdered(id))
	} else if e.hasFlow && e.ext[id] != nil {
		e.invalidateNodeFlow(id)
	}
	return usedMain, usedCross, over, true
}

// fastCol lays out a simple non-wrapping LTR Column of any size using layMeta
// and engine.fkBuf, inline kindGroup flattening, single-pass flex
// growth/shrinking, inline leaf placement, and inline flowIndex construction
// for large columns.
func (e *engine) fastCol(id nodeID, m *layMeta, align, justify style.Alignment, cw, ch, l, t, nw, nh float32, oofStart int) (usedW, usedH float32, over, ok bool) {
	start := len(e.fkBuf)
	gap := m.gapY
	var sumHyp, totalGrow, totalShrink float32
	var freeBase, gsum float64
	growMayClamp := false
	canShrinkAny := false
	prevWI, prevHI := e.layWIndep, e.layHIndep
	nodes := e.nodes
	styles := e.styles.list
	metas := e.styles.meta
	ext := e.ext
	hasGroups := false
	for c := nodes[id].first; c != 0; {
		cn := &nodes[c]
		if cn.kind == kindGroup {
			hasGroups = true
			c = e.flowFrom(c, id, false)
			if c == 0 {
				break
			}
			cn = &nodes[c]
		}
		var nextC nodeID
		if hasGroups {
			nextC = e.nextKid(c, id)
		} else {
			nextC = cn.next
			if skipInFlow(cn.flags) {
				c = nextC
				continue
			}
		}
		cm := &metas[cn.rstyle&styleSlotMask]
		if cm.flags&lmOutOfFlow != 0 {
			e.oofBuf = append(e.oofBuf, c)
			c = nextC
			continue
		}
		if cm.flags&lmFastReject != 0 {
			e.fkBuf = e.fkBuf[:start]
			return 0, 0, false, false
		}
		al := align
		if cm.flags&lmHasAlignSelf != 0 {
			al = styles[cn.rstyle&styleSlotMask].AlignSelf
			if al == style.Baseline {
				e.fkBuf = e.fkBuf[:start]
				return 0, 0, false, false
			}
		}
		var fk fastKid
		fk.id = c
		fk.align = al
		// Cross width.
		if cm.flags&lmFixedW != 0 && cm.flags&lmHasMinMaxW == 0 {
			fk.cross = cm.w
			fk.flags |= fkCrossKnown | fkWIndep
		} else if cm.flags&(lmFixedW|lmPctW) != 0 {
			cs := &styles[cn.rstyle&styleSlotMask]
			if cs.MinWidth.IsIntrinsic() || cs.MaxWidth.IsIntrinsic() {
				e.fkBuf = e.fkBuf[:start]
				return 0, 0, false, false
			}
			if v, rok := cs.Width.Resolve(cw); rok {
				fk.cross = clampW(cs, v, cw)
				fk.flags |= fkCrossKnown
				if cm.flags&lmFixedW != 0 || prevWI {
					fk.flags |= fkWIndep
				}
			}
		} else if al == style.Stretch && (ext[c] == nil || !e.isIcon(c)) {
			fk.flags |= fkStretch | fkCrossKnown
			if cm.flags&lmHasMinMaxW == 0 {
				fk.cross = max(cw, cm.padL+cm.padR)
				if prevWI {
					fk.flags |= fkWIndep
				}
			} else {
				cs := &styles[cn.rstyle&styleSlotMask]
				if cs.MinWidth.IsIntrinsic() || cs.MaxWidth.IsIntrinsic() {
					e.fkBuf = e.fkBuf[:start]
					return 0, 0, false, false
				}
				fk.cross = clampW(cs, cw, cw)
				if prevWI {
					fk.flags |= fkWIndep
				}
			}
		} else {
			fk.cross = e.fitWidth(c, cw, cw)
			fk.flags |= fkCrossKnown
		}
		// Grow & flex base height.
		grow := cm.grow
		if grow > 0 {
			fk.grow = grow
			totalGrow += grow
		}
		var own float32
		var owns, hasBasis bool
		if cm.flags&lmFixedH != 0 {
			own, owns = cm.h, true
			if cm.flags&lmHasMinMaxH != 0 {
				own, _ = styles[cn.rstyle&styleSlotMask].Height.Resolve(ch)
			}
		} else if cm.flags&lmPctH != 0 {
			own, owns = styles[cn.rstyle&styleSlotMask].Height.Resolve(ch)
		}
		if cm.flags&lmHasBasis != 0 {
			b := styles[cn.rstyle&styleSlotMask].Basis
			if b.IsIntrinsic() {
				e.fkBuf = e.fkBuf[:start]
				return 0, 0, false, false
			}
			if v, rok := b.Resolve(ch); rok {
				fk.base, hasBasis = v, true
			}
		} else if grow > 0 {
			fk.base, hasBasis = 0, true
		}
		pad := cm.padT + cm.padB
		if !hasBasis {
			if owns {
				fk.base = own
			} else if cn.hpass != 0 && (cn.hw == fk.cross || cn.hConst) {
				fk.base = cn.hh
			} else {
				fk.base, _ = e.naturalHeightConst(c, &styles[cn.rstyle&styleSlotMask], cm, fk.cross, ch)
			}
		}
		// Min / max main height.
		fk.maxMain = inf
		hIndep := false
		minFromContent := false
		if cm.flags&lmHasMinMaxH != 0 {
			cs := &styles[cn.rstyle&styleSlotMask]
			if cs.MinHeight.IsIntrinsic() || cs.MaxHeight.IsIntrinsic() {
				e.fkBuf = e.fkBuf[:start]
				return 0, 0, false, false
			}
			if v, rok := cs.MaxHeight.Resolve(ch); rok {
				fk.maxMain = v
			}
			if v, rok := cs.MinHeight.Resolve(ch); rok {
				fk.minMain = v
				hIndep = hasBasis || owns
			} else if !e.clipsContent(c, cs, false) && grow == 0 {
				var mh float32
				if !hasBasis && !owns {
					mh = clampH(cs, fk.base, inf)
				} else {
					mh = e.heightAt(c, fk.cross, inf)
				}
				fk.minMain = min(mh, fk.maxMain)
				if owns {
					fk.minMain = min(fk.minMain, own)
				}
				minFromContent = true
			} else {
				hIndep = hasBasis || owns
			}
		} else if grow == 0 && !clipsY(cn, cm) {
			if cm.flags&lmFixedH != 0 && !hasBasis {
				fk.minMain = cm.h
			} else {
				mh := fk.base
				if hasBasis || owns {
					mh = e.heightAt(c, fk.cross, inf)
				}
				fk.minMain = min(mh, fk.maxMain)
				if owns {
					fk.minMain = min(fk.minMain, own)
				}
				minFromContent = true
			}
		} else {
			hIndep = hasBasis || owns
		}
		if fk.base < pad {
			fk.base = pad
		}
		if fk.minMain < pad {
			fk.minMain = pad
		}
		if fk.maxMain < pad {
			fk.maxMain = pad
		}
		fk.hyp = max(fk.minMain, min(fk.base, fk.maxMain))
		fk.main = fk.hyp
		if cm.flags&lmNoShrink == 0 {
			sf := float32(1)
			if cm.flags&lmCustomShrink != 0 {
				sf = max(styles[cn.rstyle&styleSlotMask].Shrink, 0)
			}
			fk.shrink = sf * max(fk.base-pad, 0)
			totalShrink += fk.shrink
			if fk.shrink > 0 && fk.base > fk.minMain {
				canShrinkAny = true
			}
		}
		fixedMain := cm.flags&lmFixedH != 0 && !hasBasis && grow == 0
		if (owns && !hasBasis && grow == 0 && (fixedMain || prevHI)) || (prevHI && (hIndep || (!minFromContent && hasBasis))) {
			fk.flags |= fkHIndep
		}
		if cn.kind == kindBox && cn.first == 0 && cn.flags&(flagVirtual|flagMoving|flagEntering|flagPosed) == 0 &&
			ext[c] == nil && cm.flags&(lmGrid|lmScrollX|lmScrollY) == 0 {
			fk.flags |= fkEmptyLeaf
			if cm.flags&lmTightReject == 0 && cm.extra&lmeAlignSelfBaseline == 0 && cn.flags&(flagHidden|flagExiting|flagCollapsing) == 0 {
				fk.flags |= fkCanTight
			}
		}
		sumHyp += fk.hyp
		if fk.grow > 0 && fk.base <= fk.hyp {
			freeBase += float64(fk.base)
			gsum += float64(fk.grow)
			if fk.minMain > 0 || fk.maxMain < inf {
				growMayClamp = true
			}
		} else {
			freeBase += float64(fk.hyp)
		}
		e.fkBuf = append(e.fkBuf, fk)
		c = nextC
	}
	if hasGroups {
		e.clearGroupDirty(id)
	}
	n := len(e.fkBuf) - start
	if n == 0 {
		return 0, 0, false, true
	}
	buf := e.fkBuf[start:]
	gaps := gap * float32(n-1)
	space := ch - gaps
	growing := sumHyp < space
	var usedMain float32
	lineShrunk := false
	inlineGrow := false
	var growScale float64
	switch {
	case growing && totalGrow == 0:
		usedMain = sumHyp + gaps
	case !growing && (totalShrink == 0 || !canShrinkAny):
		usedMain = sumHyp + gaps
	case growing:
		if gsum == 0 {
			usedMain = sumHyp + gaps
		} else if freeGrow := float64(space) - freeBase; !growMayClamp && freeGrow >= 0 {
			growScale = freeGrow / gsum
			inlineGrow = true
			usedMain = ch
		} else {
			clampedAny := false
			usedMain = gaps
			invSum := freeGrow / gsum
			for i := range n {
				k := &buf[i]
				if k.grow > 0 && k.base <= k.hyp {
					v := float32(float64(k.base) + invSum*float64(k.grow))
					if v < k.minMain || v > k.maxMain {
						clampedAny = true
						break
					}
					k.main = v
				}
				usedMain += k.main
			}
			if clampedAny {
				usedMain = resolveFastFlexible(buf, space, true, gaps)
			}
		}
	default:
		lineShrunk = true
		usedMain = resolveFastFlexible(buf, space, false, gaps)
	}
	var usedCross float32
	free := max(ch-usedMain, 0)
	pos, between := spread(justify, free, n)
	parentPaintDirty := false
	clipped := e.layClipped
	noAccessPaint := !e.access && !e.painting && !hasGroups
	noBottomInset := e.insets.Bottom == 0
	// Inline flowIndex construction for large columns (>= flowIndexMin).
	var fi *flowIndex
	var spans []flowSpan
	var maxPad, crossMin, crossMax float32
	zOk := !e.zUsed || !e.zOrdered(id)
	trackFlow := !hasGroups && n >= flowIndexMin && len(e.oofBuf) == oofStart && zOk
	if trackFlow {
		if x := e.ext[id]; x != nil && x.more.flow != nil {
			fi = x.more.flow
			fi.valid = false
			spans = fi.spans[:0]
		} else {
			spans = make([]flowSpan, 0, n)
		}
	}
	for i := range n {
		k := &buf[i]
		if k.cross > usedCross {
			usedCross = k.cross
		}
		if i > 0 {
			pos += gap + between
		}
		var crossOff float32
		switch k.align {
		case style.Center:
			crossOff = (cw - k.cross) / 2
		case style.End:
			crossOff = cw - k.cross
		}
		h := k.main
		if inlineGrow && k.grow > 0 && k.base <= k.hyp {
			h = float32(float64(k.base) + growScale*float64(k.grow))
		}
		px, py, w := l+crossOff, t+pos, k.cross
		wIndep := k.flags&fkWIndep != 0
		hIndep := k.flags&fkHIndep != 0 && (!lineShrunk || k.shrink == 0)
		cid := k.id
		var kn *node
		var cm *layMeta
		if k.flags&fkEmptyLeaf != 0 {
			kn = &nodes[cid]
			isTight := wIndep && hIndep && noBottomInset && k.flags&fkCanTight != 0
			if !kn.laid || kn.x != px || kn.y != py || kn.w != w || kn.h != h {
				e.stats.Arranged++
				e.moved++
				if layoutDirty(kn) {
					e.clearLeafDirty(cid, kn)
				}
				kn.x, kn.y, kn.w, kn.h, kn.laid, kn.deferred = px, py, w, h, true, false
				kn.dirty &^= dirtyLayout | dirtyLayout<<16
				kn.dirtyKid = 0
				kn.flags &^= flagOverflows
				kn.tight = isTight
				if noAccessPaint {
					kn.dirty |= dirtyPaint
				} else {
					e.mark(cid, dirtyPaint)
				}
				parentPaintDirty = true
			} else if layoutDirty(kn) || kn.deferred {
				e.stats.Arranged++
				e.clearLeafDirty(cid, kn)
				kn.deferred = false
				kn.dirty &^= dirtyLayout | dirtyLayout<<16
				kn.dirtyKid = 0
				kn.flags &^= flagOverflows
				kn.tight = isTight
			} else {
				kn.tight = isTight
			}
			if px < 0 || py < 0 || px+w > nw || py+h > nh {
				over = true
			}
			if trackFlow {
				cm = &metas[kn.rstyle&styleSlotMask]
			}
		} else {
			e.place(cid, px, py)
			e.layWIndep, e.layHIndep = wIndep, hIndep
			if clipped {
				e.arrangeClipped(cid, px, py, w, h)
			} else {
				e.arrange(cid, w, h)
			}
			e.layWIndep, e.layHIndep = prevWI, prevHI
			nodes = e.nodes
			metas = e.styles.meta
			ext = e.ext
			buf = e.fkBuf[start:]
			kn = &nodes[cid]
			cm = &metas[kn.rstyle&styleSlotMask]
			e.setTight(cid, kn, cm, wIndep, hIndep)
			if px < 0 || py < 0 || px+w > nw || py+h > nh || kn.flags&(flagOverflows|flagPosed|flagMoving) != 0 {
				over = true
			}
		}
		if trackFlow {
			if kn.flags&(flagExiting|flagPosed|flagMoving|flagEntering|flagCollapsing|flagOverflows) != 0 || kn.lifted || cm.extra&lmeStickyOrZ != 0 {
				trackFlow = false
			} else if tx := ext[cid]; tx != nil && (tx.more.draw != nil || tx.more.drawOver != nil || tx.more.fx != nil || tx.more.rules != nil && tx.more.rules.debug) {
				trackFlow = false
			} else {
				s0, e0 := py, py+h
				if len(spans) > 0 {
					prev := spans[len(spans)-1]
					if s0 < prev.start || e0 < prev.end {
						trackFlow = false
					} else {
						if px < crossMin {
							crossMin = px
						}
						if px+w > crossMax {
							crossMax = px + w
						}
					}
				} else {
					crossMin, crossMax = px, px+w
				}
				if trackFlow {
					if cm.extra&lmeHasInk != 0 {
						cs := &e.styles.list[kn.rstyle&styleSlotMask]
						if im := e.reach(cid, false) + 3*max(cs.Blur, 0) + 16; im > maxPad {
							maxPad = im
						}
					}
					spans = append(spans, flowSpan{id: cid, start: s0, end: e0})
				}
			}
		}
		pos += h
	}
	e.fkBuf = e.fkBuf[:start]
	if parentPaintDirty {
		e.markPaintFast(id)
	}
	e.finishFlowIndex(id, fi, spans, maxPad, crossMin, crossMax, trackFlow, hasGroups, n, zOk)
	return usedCross, usedMain, over, true
}

// resolveFastFlexible is CSS flexbox §9.7 on fastKid slices of any length.
func resolveFastFlexible(kids []fastKid, space float32, growing bool, gaps float32) float32 {
	main := gaps
	free, sum := float64(space), float64(0)
	for i := range kids {
		k := &kids[i]
		k.flags &^= fkFrozen | fkUp | fkDown
		k.main = k.hyp
		main += k.main
		factor := k.grow
		if !growing {
			factor = k.shrink
		}
		if factor == 0 || (growing && k.base > k.hyp) || (!growing && k.base < k.hyp) {
			k.flags |= fkFrozen
			free -= float64(k.main)
			continue
		}
		free -= float64(k.base)
		sum += float64(factor)
	}
	for range kids {
		if sum == 0 {
			break
		}
		main = gaps
		var violation float32
		for i := range kids {
			k := &kids[i]
			if k.flags&fkFrozen != 0 {
				main += k.main
				continue
			}
			k.flags &^= fkUp | fkDown
			if growing {
				k.main = float32(float64(k.base) + free*float64(k.grow)/sum)
			} else {
				k.main = float32(float64(k.base) + free*float64(k.shrink)/sum)
			}
			clamped := max(k.minMain, min(k.main, k.maxMain))
			if clamped > k.main {
				k.flags |= fkUp
				violation += clamped - k.main
			} else if clamped < k.main {
				k.flags |= fkDown
				violation += clamped - k.main
			}
			k.main = clamped
			main += k.main
		}
		if violation == 0 {
			break
		}
		freezeMask := fkDown
		if violation > 0 {
			freezeMask = fkUp
		}
		free, sum = float64(space), 0
		for i := range kids {
			k := &kids[i]
			if k.flags&freezeMask != 0 {
				k.flags |= fkFrozen
			}
			if k.flags&fkFrozen != 0 {
				free -= float64(k.main)
			} else {
				free -= float64(k.base)
				if growing {
					sum += float64(k.grow)
				} else {
					sum += float64(k.shrink)
				}
			}
		}
	}
	return main
}

// arrangeOutOfFlowList places only the out-of-flow children collected in
// e.oofBuf[oofStart:], using layMeta and inline leaf placement, and returns
// whether any child overflows id's box w×h.
func (e *engine) arrangeOutOfFlowList(id nodeID, s *cstyle, w, h float32, rtl bool, oofStart int) (over bool) {
	bt, br, bb, bl := s.borders()
	pw, ph := max(w-bl-br, 0), max(h-bt-bb, 0)
	parentPaintDirty := false
	oofEnd := len(e.oofBuf)
	nodes := e.nodes
	styles := e.styles.list
	metas := e.styles.meta
	ext := e.ext
	noMotion := e.motion == nil
	noAccessPaint := !e.access && !e.painting
	noBottomInset := e.insets.Bottom == 0
	for i := oofStart; i < oofEnd; i++ {
		c := e.oofBuf[i]
		cn := &nodes[c]
		slot := cn.rstyle & styleSlotMask
		cm := &metas[slot]
		if cm.extra&lmeSimpleAbs != 0 && cm.flags&(lmHasMargin|lmHasMinMaxW|lmHasMinMaxH|lmHasAspect|lmIntrinsicW|lmIntrinsicH|lmGrid|lmScrollX|lmScrollY) == 0 &&
			cm.flags&(lmFixedW|lmFixedH) == (lmFixedW|lmFixedH) && !rtl &&
			cn.kind == kindBox && cn.first == 0 && cn.flags&(flagVirtual|flagMoving|flagEntering|flagPosed) == 0 && ext[c] == nil && noMotion &&
			(cn.parent == 0 || nodes[cn.parent].kind != kindGroup) {
			// Ultra-fast direct leaf absolute box path using layMeta alone (never touches cstyle!).
			px, py, cw, ch := bl+cm.absL, bt+cm.absT, cm.w, cm.h
			isTight := noBottomInset && cm.flags&lmTightReject == 0 && cm.extra&lmeAlignSelfBaseline == 0 &&
				cn.flags&(flagHidden|flagExiting|flagCollapsing) == 0
			posChanged := !cn.laid || cn.x != px || cn.y != py
			sizeChanged := !cn.laid || cn.w != cw || cn.h != ch
			if posChanged || sizeChanged {
				e.stats.Arranged++
				e.moved++
				if layoutDirty(cn) {
					e.clearLeafDirty(c, cn)
				}
				cn.x, cn.y, cn.w, cn.h, cn.laid, cn.deferred = px, py, cw, ch, true, false
				cn.dirty &^= dirtyLayout | dirtyLayout<<16
				cn.dirtyKid = 0
				cn.flags &^= flagOverflows
				cn.tight = isTight
				if noAccessPaint {
					cn.dirty |= dirtyPaint
				} else {
					e.mark(c, dirtyPaint)
				}
				parentPaintDirty = true
			} else if layoutDirty(cn) || cn.deferred {
				e.stats.Arranged++
				e.clearLeafDirty(c, cn)
				cn.deferred = false
				cn.dirty &^= dirtyLayout | dirtyLayout<<16
				cn.dirtyKid = 0
				cn.flags &^= flagOverflows
				cn.tight = isTight
			} else {
				cn.tight = isTight
			}
			if px < 0 || py < 0 || px+cw > w || py+ch > h {
				over = true
			}
			continue
		}
		if e.arrangeOneOutOfFlow(c, &styles[slot], bl, bt, pw, ph, w, h, rtl) {
			over = true
		}
		nodes = e.nodes
		styles = e.styles.list
		metas = e.styles.meta
		ext = e.ext
	}
	if parentPaintDirty {
		e.markPaintFast(id)
	}
	return over
}
