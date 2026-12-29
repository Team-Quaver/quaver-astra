package ui

import (
	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// What the app's style of a node is made of (node.styled).
const (
	// appNone: no Style call.
	appNone uint8 = iota
	// appStatic and appBound: one layer, node.app, a Style given, or
	// one a binding redoes.
	appStatic
	appBound
	// appLayers: more than one, in x.layers, node.app their merge.
	appLayers
)

// A layer of the app's style (x.layers) is the id of what a Style call
// gave, with layerBound set where a binding redoes it.
const layerBound = 1 << 32

// logicalUnitsMask marks units that can make cstyle.logical() true.
var logicalUnitsMask = [sa.MaskWords]uint64{
	1: 1<<(sa.UPaddingFlags-64) | 1<<(sa.UMarginFlags-64) | 1<<(sa.UStart-64) | 1<<(sa.UEnd-64) | 1<<(sa.UBordersFlags-64),
	2: 1 << (sa.UHitSlopFlags - 128),
}

func hasLogicalUnit(s *cstyle) bool {
	return s.set[1]&logicalUnitsMask[1]|s.set[2]&logicalUnitsMask[2] != 0
}

// metaPaintOnlyMask marks units that updateMeta never reads (neither layMeta
// nor styleTable.slop depends on them).
var metaPaintOnlyMask = [sa.MaskWords]uint64{
	0: 1<<sa.UGradient | 1<<sa.UBorderGradient |
		1<<sa.UFont | 1<<sa.UFontFeatures | 1<<sa.UEllipsis |
		1<<sa.UMaxLines | 1<<sa.UFontSize | 1<<sa.ULineHeight | 1<<sa.ULetterSpacing |
		1<<sa.UFixedLineHeight | 1<<sa.UDecorationThickness | 1<<sa.UUnderlineOffset |
		1<<sa.UBaselineShift | 1<<sa.UTabSize | 1<<sa.UCaretWidth |
		1<<sa.UTextColor | 1<<sa.UDecorationColor | 1<<sa.UTextBackground |
		1<<sa.UTextStroke | 1<<sa.UTextShadow |
		1<<sa.USelectionColor | 1<<sa.UCaretColor | 1<<sa.UPlaceholderColor |
		1<<sa.UFontWeight | 1<<sa.UTextBoxEdge | 1<<sa.UItalic | 1<<sa.UTextAlign |
		1<<sa.UNoWrap | 1<<sa.USingleLine | 1<<sa.UUnderline | 1<<sa.UStrikethrough |
		1<<sa.UWavyUnderline | 1<<sa.UDottedUnderline | 1<<sa.UBalance | 1<<sa.UPretty |
		1<<sa.UBreakAll | 1<<sa.UTextBoxTrim,
	1: 1<<(sa.UBackground-64) | 1<<(sa.UBorderStyle-64) | 1<<(sa.UBorderColor-64) |
		1<<(sa.URadius-64) | 1<<(sa.UCorners-64),
}

// metaRestylePatchMask marks units whose layMeta effect is limited to
// layMeta.restyle bits patched cheaply in patchMetaFromDiff.
var metaRestylePatchMask = [sa.MaskWords]uint64{
	0: 1 << sa.UTransforms,
	1: 1<<(sa.UInvisible-64) | 1<<(sa.UClipInset-64) |
		1<<(sa.UOpacity-64) | 1<<(sa.UPoseX-64) | 1<<(sa.UPoseY-64),
	2: 1<<(sa.UPoseXPercent-128) | 1<<(sa.UPoseYPercent-128) | 1<<(sa.UPoseScale-128) |
		1<<(sa.UPoseRotate-128) | 1<<(sa.UPoseOriginX-128) | 1<<(sa.UPoseOriginY-128) |
		1<<(sa.UPoseScaleX-128) | 1<<(sa.UPoseScaleY-128) | 1<<(sa.UPoseSkewX-128) |
		1<<(sa.UPoseSkewY-128) | 1<<(sa.UPoseRotateX-128) | 1<<(sa.UPoseRotateY-128) |
		1<<(sa.UPoseZ-128) | 1<<(sa.UPosePerspective-128) | 1<<(sa.UBackfaceHidden-128) | 1<<(sa.UCursor-128),
}

var metaAbsLTMask = [sa.MaskWords]uint64{
	1: 1<<(sa.ULeft-64) | 1<<(sa.UTop-64),
}

var metaPatchAllowedMask = [sa.MaskWords]uint64{
	0: metaPaintOnlyMask[0] | metaRestylePatchMask[0] | metaAbsLTMask[0],
	1: metaPaintOnlyMask[1] | metaRestylePatchMask[1] | metaAbsLTMask[1],
	2: metaPaintOnlyMask[2] | metaRestylePatchMask[2] | metaAbsLTMask[2],
}

// diff*Mask classify set-unit diffs directly into engine dirty bits and
// restyle checks, skipping full cstyle-vs-cstyle styleDiff when a ping-pong
// update already computed the exact changed unit mask.
var diffLayoutMask = [sa.MaskWords]uint64{
	0: 1<<sa.UColumns | 1<<sa.URows | 1<<sa.UAutoRows | 1<<sa.UAutoColumns |
		1<<sa.UDirection | 1<<sa.UReverse | 1<<sa.UWidth | 1<<sa.UHeight |
		1<<sa.UMinWidth | 1<<sa.UMinHeight | 1<<sa.UMaxWidth,
	1: 1<<(sa.UMaxHeight-64) |
		1<<(sa.UPaddingTop-64) | 1<<(sa.UPaddingRight-64) | 1<<(sa.UPaddingBottom-64) | 1<<(sa.UPaddingLeft-64) | 1<<(sa.UPaddingFlags-64) |
		1<<(sa.UMarginTop-64) | 1<<(sa.UMarginRight-64) | 1<<(sa.UMarginBottom-64) | 1<<(sa.UMarginLeft-64) | 1<<(sa.UMarginFlags-64) |
		1<<(sa.UGap-64) | 1<<(sa.UGapX-64) | 1<<(sa.UGapY-64) | 1<<(sa.UWrap-64) | 1<<(sa.UWrapReverse-64) |
		1<<(sa.UGrow-64) | 1<<(sa.UNoShrink-64) | 1<<(sa.UBasis-64) | 1<<(sa.UShrink-64) | 1<<(sa.UYieldGrow-64) |
		1<<(sa.UAspectRatio-64) | 1<<(sa.UAlign-64) | 1<<(sa.UJustify-64) | 1<<(sa.UAlignSelf-64) | 1<<(sa.UAlignContent-64) |
		1<<(sa.UJustifyItems-64) | 1<<(sa.UJustifySelf-64) | 1<<(sa.UColumnStart-64) | 1<<(sa.URowStart-64) |
		1<<(sa.UColumnSpan-64) | 1<<(sa.URowSpan-64) | 1<<(sa.UPosition-64) |
		1<<(sa.UTop-64) | 1<<(sa.URight-64) | 1<<(sa.UBottom-64) | 1<<(sa.ULeft-64) | 1<<(sa.UStart-64) | 1<<(sa.UEnd-64) |
		1<<(sa.UAttach-64) | 1<<(sa.UOverflow-64) | 1<<(sa.USnapAlign-64) | 1<<(sa.USnapAlignX-64) | 1<<(sa.USnapAlignY-64) |
		1<<(sa.UBorderWidth-64) |
		1<<(sa.UBordersTop-64) | 1<<(sa.UBordersRight-64) | 1<<(sa.UBordersBottom-64) | 1<<(sa.UBordersLeft-64) | 1<<(sa.UBordersFlags-64),
	2: 1<<(sa.UCollapse-128) | 1<<(sa.UAutoFlow-128) | 1<<(sa.UOrder-128),
}

var diffTextLayoutMask = [sa.MaskWords]uint64{
	0: 1<<sa.UFont | 1<<sa.UFontFeatures | 1<<sa.UEllipsis | 1<<sa.UMaxLines |
		1<<sa.UFontSize | 1<<sa.ULineHeight | 1<<sa.ULetterSpacing | 1<<sa.UFixedLineHeight |
		1<<sa.UBaselineShift | 1<<sa.UTabSize | 1<<sa.UFontWeight | 1<<sa.UTextBoxEdge |
		1<<sa.UItalic | 1<<sa.UTextAlign | 1<<sa.UNoWrap | 1<<sa.USingleLine |
		1<<sa.UBalance | 1<<sa.UPretty | 1<<sa.UBreakAll | 1<<sa.UTextBoxTrim,
}

var diffTextPaintMask = [sa.MaskWords]uint64{
	0: 1<<sa.UDecorationThickness | 1<<sa.UUnderlineOffset | 1<<sa.UCaretWidth |
		1<<sa.UTextColor | 1<<sa.UDecorationColor | 1<<sa.UTextBackground |
		1<<sa.UTextStroke | 1<<sa.UTextShadow |
		1<<sa.USelectionColor | 1<<sa.UCaretColor | 1<<sa.UPlaceholderColor |
		1<<sa.UUnderline | 1<<sa.UStrikethrough | 1<<sa.UWavyUnderline | 1<<sa.UDottedUnderline,
}

var diffPaintMask = [sa.MaskWords]uint64{
	0: 1<<sa.UShadows | 1<<sa.UTransforms | 1<<sa.UGradient | 1<<sa.UBorderGradient,
	1: 1<<(sa.UZIndex-64) | 1<<(sa.UBackground-64) | 1<<(sa.UBorderStyle-64) | 1<<(sa.UBorderColor-64) |
		1<<(sa.URadius-64) | 1<<(sa.UCorners-64) | 1<<(sa.UShadow-64) | 1<<(sa.UClipInset-64) |
		1<<(sa.UOpacity-64) | 1<<(sa.UPoseX-64) | 1<<(sa.UPoseY-64),
	2: 1<<(sa.UPoseXPercent-128) | 1<<(sa.UPoseYPercent-128) | 1<<(sa.UPoseScale-128) |
		1<<(sa.UPoseRotate-128) | 1<<(sa.UPoseOriginX-128) | 1<<(sa.UPoseOriginY-128) |
		1<<(sa.UPoseScaleX-128) | 1<<(sa.UPoseScaleY-128) | 1<<(sa.UPoseSkewX-128) |
		1<<(sa.UPoseSkewY-128) | 1<<(sa.UPoseRotateX-128) | 1<<(sa.UPoseRotateY-128) |
		1<<(sa.UPoseZ-128) | 1<<(sa.UPosePerspective-128) | 1<<(sa.UBackfaceHidden-128) |
		1<<(sa.UCursor-128) | 1<<(sa.UBlur-128),
}

var diffFlowMask = [sa.MaskWords]uint64{
	0: 1<<sa.UShadows | 1<<sa.UTransforms,
	1: 1<<(sa.UPosition-64) | 1<<(sa.UZIndex-64) | 1<<(sa.UShadow-64) | 1<<(sa.UPoseX-64) | 1<<(sa.UPoseY-64),
	2: 1<<(sa.UPoseXPercent-128) | 1<<(sa.UPoseYPercent-128) | 1<<(sa.UPoseScale-128) |
		1<<(sa.UPoseRotate-128) | 1<<(sa.UPoseOriginX-128) | 1<<(sa.UPoseOriginY-128) |
		1<<(sa.UPoseScaleX-128) | 1<<(sa.UPoseScaleY-128) | 1<<(sa.UPoseSkewX-128) |
		1<<(sa.UPoseSkewY-128) | 1<<(sa.UPoseRotateX-128) | 1<<(sa.UPoseRotateY-128) |
		1<<(sa.UPoseZ-128) | 1<<(sa.UPosePerspective-128) | 1<<(sa.UBlur-128),
}

var diffReposeMask = [sa.MaskWords]uint64{
	0: 1 << sa.UTransforms,
	1: 1<<(sa.UOpacity-64) | 1<<(sa.UPoseX-64) | 1<<(sa.UPoseY-64),
	2: 1<<(sa.UPoseXPercent-128) | 1<<(sa.UPoseYPercent-128) | 1<<(sa.UPoseScale-128) |
		1<<(sa.UPoseRotate-128) | 1<<(sa.UPoseOriginX-128) | 1<<(sa.UPoseOriginY-128) |
		1<<(sa.UPoseScaleX-128) | 1<<(sa.UPoseScaleY-128) | 1<<(sa.UPoseSkewX-128) |
		1<<(sa.UPoseSkewY-128) | 1<<(sa.UPoseRotateX-128) | 1<<(sa.UPoseRotateY-128) |
		1<<(sa.UPoseZ-128) | 1<<(sa.UPosePerspective-128),
}

// diffHitMask covers every style unit that pointer hit-testing reads.
var diffHitMask = [sa.MaskWords]uint64{
	0: 1<<sa.UHover | 1<<sa.UTransforms,
	1: 1<<(sa.UPosition-64) | 1<<(sa.UZIndex-64) | 1<<(sa.UOverflow-64) |
		1<<(sa.UInvisible-64) | 1<<(sa.UClipInset-64) | 1<<(sa.UPoseX-64) | 1<<(sa.UPoseY-64),
	2: 1<<(sa.UPoseXPercent-128) | 1<<(sa.UPoseYPercent-128) | 1<<(sa.UPoseScale-128) |
		1<<(sa.UPoseRotate-128) | 1<<(sa.UPoseOriginX-128) | 1<<(sa.UPoseOriginY-128) |
		1<<(sa.UPoseScaleX-128) | 1<<(sa.UPoseScaleY-128) | 1<<(sa.UPoseSkewX-128) |
		1<<(sa.UPoseSkewY-128) | 1<<(sa.UPoseRotateX-128) | 1<<(sa.UPoseRotateY-128) |
		1<<(sa.UPoseZ-128) | 1<<(sa.UPosePerspective-128) | 1<<(sa.UBackfaceHidden-128) |
		1<<(sa.UCollapse-128) | 1<<(sa.UCursor-128) |
		1<<(sa.UHitSlopTop-128) | 1<<(sa.UHitSlopRight-128) | 1<<(sa.UHitSlopBottom-128) |
		1<<(sa.UHitSlopLeft-128) | 1<<(sa.UHitSlopFlags-128),
}

func diffHasAny(diff, mask [sa.MaskWords]uint64) bool {
	return diff[0]&mask[0]|diff[1]&mask[1]|diff[2]&mask[2] != 0
}

func diffHasUnit(diff [sa.MaskWords]uint64, u uint) bool {
	return diff[u/64]&(1<<(u%64)) != 0
}

func diffToDirty(diff [sa.MaskWords]uint64) uint32 {
	var d uint32
	if diffHasAny(diff, diffLayoutMask) {
		d |= dirtyLayout | dirtyPaint
	}
	if diffHasAny(diff, diffTextLayoutMask) {
		d |= dirtyText | dirtyLayout | dirtyPaint | dirtyInherit
	} else if diffHasAny(diff, diffTextPaintMask) {
		d |= dirtyPaint | dirtyInherit
	}
	if d&dirtyPaint == 0 && diffHasAny(diff, diffPaintMask) {
		d |= dirtyPaint
	}
	if diffHasUnit(diff, sa.UInvisible) {
		d |= dirtyPaint | dirtyAccess | dirtyInherit
	}
	return d
}

// patchMetaFromDiff updates t.meta[slot] from t.meta[prevSlot] when diff only
// contains paint-only units, restyle-flag units, or simple-absolute Left/Top
// updates. Returns false if a full updateMeta(slot) is required.
func (t *styleTable) patchMetaFromDiff(slot, prevSlot uint32, m *cstyle, diff [sa.MaskWords]uint64) bool {
	if diff[0]&^metaPatchAllowedMask[0] != 0 ||
		diff[1]&^metaPatchAllowedMask[1] != 0 ||
		diff[2]&^metaPatchAllowedMask[2] != 0 {
		return false
	}
	meta := t.meta[prevSlot]
	if diffHasAny(diff, metaAbsLTMask) {
		if meta.extra&lmeSimpleAbs == 0 {
			return false
		}
		lv, lok := m.Left.Resolve(inf)
		tv, tok := m.Top.Resolve(inf)
		if (m.Left != 0 && !lok) || (m.Top != 0 && !tok) {
			return false
		}
		meta.absL, meta.absT = lv, tv
	}
	if diffHasAny(diff, metaRestylePatchMask) {
		meta.restyle &^= rfHasInvisible | rfHasOpacity | rfHasPosed | rfHasCursor | rfHasHitShape
		if m.Invisible {
			meta.restyle |= rfHasInvisible
		}
		if m.Opacity != (style.Fraction{}) {
			meta.restyle |= rfHasOpacity
		}
		if m.posed() {
			meta.restyle |= rfHasPosed
		}
		if m.Cursor != 0 {
			meta.restyle |= rfHasCursor
		}
		if m.ClipInset != (style.Inset{}) || m.BackfaceHidden || m.HitSlop.IsSet() {
			meta.restyle |= rfHasHitShape
		}
	}
	t.meta[slot] = meta
	return true
}

// reusablePingSlot checks whether oldID is a live hashOwn ping-pong slot
// distinct from n's current styles. Generation wrap-around is handled by
// advancePing, keeping long-running animations bounded to 2 slots with 0 leaks.
func reusablePingSlot(t *styleTable, n *node, oldID uint32) (slot uint32, nextGen uint16, ok bool) {
	if n == nil || oldID == 0 || oldID == n.app || oldID == n.style || oldID == n.rstyle ||
		!t.valid(oldID) || t.hashed[oldID&styleSlotMask] != hashOwn {
		return 0, 0, false
	}
	slot = oldID & styleSlotMask
	nextGen = (t.gens[slot] + 1) & styleGenMask
	return slot, nextGen, true
}

// advancePing commits nextGen on a reused hashOwn ping-pong slot and returns
// its new style ID. When nextGen wraps to 0, it wraps cleanly to 1 and clears
// cached style pairs and resolved state entries so no stale entry from a prior
// generation cycle can alias (slot, nextGen).
func (t *styleTable) advancePing(slot uint32, nextGen uint16) uint32 {
	if nextGen == 0 {
		nextGen = 1
		clear(t.pairs[:])
		if len(t.resolved) > 0 {
			clear(t.resolved)
		}
	}
	t.gens[slot] = nextGen
	return slot | uint32(nextGen)<<styleSlotBits
}

// addLayer returns the index of the layer of the app's style of id that a
// Style call sets, bound for one a binding redoes. A Style given after
// one given merges into its layer, so that an app setting a style again
// and again, as from a handler, adds no layers.
func (e *engine) addLayer(id nodeID, bound bool) int {
	n := e.n(id)
	switch n.styled {
	case appNone:
		n.styled = appStatic
		if bound {
			n.styled = appBound
		}
		return 0
	case appStatic, appBound:
		if n.styled == appStatic && !bound {
			return 0
		}
		first := uint64(n.app)
		if n.styled == appBound {
			first |= layerBound
		}
		e.x(id).layers = []uint64{first, styleLayer(bound)}
		n.styled = appLayers
		return 1
	}
	x := e.x(id)
	if k := len(x.layers) - 1; !bound && x.layers[k]&layerBound == 0 {
		return k
	}
	x.layers = append(x.layers, styleLayer(bound))
	return len(x.layers) - 1
}

// queueLayer sets layer k of the app's style of id, which has layers, to
// v, which a binding gave as it ran again in a flush, and merges the
// layers as the flush ends: once for all the bindings of the element's
// properties that change together, as an animation's each frame, rather
// than once for each, each restyling it.
func (e *engine) queueLayer(id nodeID, k int, v uint32) {
	e.putLayer(id, k, v)
	x := e.ext[id]
	if x.layersQueued {
		return
	}
	x.layersQueued = true
	e.layersDue = append(e.layersDue, queuedLayers{id, e.n(id).gen})
	if !e.layersAfter {
		e.layersAfter = true
		if e.mergeDue == nil {
			e.mergeDue = e.mergeQueued
		}
		reactive.AfterFlush(e.mergeDue)
	}
}

// queuedLayers is an element whose layers queueLayer queued.
type queuedLayers struct {
	id  nodeID
	gen uint32
}

// mergeQueued merges the layers queueLayer queued, as a flush ends, and
// restyles their elements.
func (e *engine) mergeQueued() {
	e.layersAfter = false
	for i := 0; i < len(e.layersDue); i++ {
		q := e.layersDue[i]
		if !e.alive(q.id, q.gen) {
			continue
		}
		x := e.ext[q.id]
		if x == nil || !x.layersQueued {
			continue
		}
		x.layersQueued = false
		e.setStyle(q.id, e.mergeLayers(q.id))
	}
	e.layersDue = e.layersDue[:0]
}

// boundStyle returns the style the binding of layer k of el's style gave
// it last, 0 for none.
func (e *engine) boundStyle(el Element, k int) uint32 {
	id := el.node()
	if id == 0 {
		return 0
	}
	switch n := e.n(id); {
	case n.styled == appBound:
		return n.app
	case n.styled == appLayers && k < len(e.ext[id].layers):
		return uint32(e.ext[id].layers[k])
	}
	return 0
}

// styleLayer returns a new layer, bound or given.
func styleLayer(bound bool) uint64 {
	if bound {
		return layerBound
	}
	return 0
}

// setLayer sets layer k of the app's style of id to the style v, which a
// given Style merges over, a bound one replaces, and returns the style of
// id it makes.
func (e *engine) setLayer(id nodeID, k int, v uint32) uint32 {
	n := e.n(id)
	t := &e.styles
	if n.styled != appLayers {
		if n.styled == appStatic && n.app != 0 {
			n.app = t.merged(n.app, v)
		} else {
			n.app = v
		}
		return e.composeStyle(id)
	}
	e.putLayer(id, k, v)
	return e.mergeLayers(id)
}

// putLayer sets layer k of the app's style of id, which has layers, to v
// as setLayer does, leaving the layers to merge.
func (e *engine) putLayer(id nodeID, k int, v uint32) {
	l := &e.ext[id].layers[k]
	if old := uint32(*l); *l&layerBound == 0 && old != 0 {
		v = e.styles.merged(old, v)
	}
	*l = *l&layerBound | uint64(v)
}

// mergeLayers makes the app's style of id, which has layers, of them,
// and returns the style of id it makes.
func (e *engine) mergeLayers(id nodeID) uint32 {
	n := e.n(id)
	t := &e.styles
	x := e.ext[id]
	ls := x.layers
	var first, second uint32
	count := 0
	allShared := true
	for _, l := range ls {
		v := uint32(l)
		if v == 0 {
			continue
		}
		if count == 0 {
			first = v
		} else if count == 1 {
			second = v
		}
		if t.hashed[v&styleSlotMask] == hashOwn {
			allShared = false
		}
		count++
	}
	switch {
	case count == 0:
		n.app = 0
		return e.composeStyle(id)
	case count == 1 && allShared:
		n.app = first
		return e.composeStyle(id)
	case count == 2 && allShared:
		n.app = t.merged(first, second)
		return e.composeStyle(id)
	}
	// Ping-pong between two hashOwn slots (as single-layer Dynamic does) so
	// per-frame updates of bound properties don't churn the table or trigger
	// sweeps while keeping the previous style intact for restyle's styleDiff.
	usePing := !(inspectorBuilt && e.insp != nil)
	pi := 0
	var slot uint32
	var nextGen uint16
	reused := false
	if usePing {
		if x.appPing[0] != n.app && x.appPing[1] != n.app {
			// The element holds neither: they are another's, or will
			// be, as after a compaction (compactStyles).
			x.appPing = [2]uint32{}
		}
		if x.appPing[0] == n.app {
			pi = 1
		}
		slot, nextGen, reused = reusablePingSlot(t, n, x.appPing[pi])
	}
	if !reused {
		slot = t.reserve()
	}
	m := &t.list[slot]
	*m = *t.get(first)
	seenFirst := false
	for _, l := range ls {
		v := uint32(l)
		if v == 0 {
			continue
		}
		if !seenFirst {
			seenFirst = true
			continue
		}
		t.merge(m, t.get(v))
	}
	if sa.HasStates(m.p()) {
		t.canonStates(m)
	}
	// n.app is still the first layer's own as the second is added
	// (addLayer): kept, a binding changing that layer in place would change
	// the merge too, which would then equal itself, never restyled.
	if n.app != 0 && n.app != first && t.valid(n.app) && t.get(n.app).equal(m) {
		if !reused {
			t.unreserve(slot)
		}
		return e.composeStyle(id)
	}
	if reused {
		if !t.logical && m.anyLogical() {
			t.logical = true
		}
		t.updateMeta(slot)
		idOut := t.advancePing(slot, nextGen)
		x.appPing[pi] = idOut
		n.app = idOut
		return e.composeStyle(id)
	}
	idOut := t.commit(slot, 0)
	if usePing {
		t.hashed[slot] = hashOwn
		x.appPing[pi] = idOut
	}
	n.app = idOut
	return e.composeStyle(id)
}

// composeStyle returns the style of id: the app's merged over its
// base.
func (e *engine) composeStyle(id nodeID) uint32 {
	n := e.n(id)
	if id == e.root {
		if n.app == 0 {
			return n.base
		}
		return e.compose(n.base, n.app, 1, 0)
	}
	f, d := e.metricsOf(id)
	if n.app == 0 && f == 1 && (d == 0 || n.base == 0 || !e.styles.get(n.base).themeRadius) {
		return n.base
	}
	if n.base == 0 && f == 1 {
		// Over no style of its own, at the default spacing, the app's
		// is its style (TestComposeOverNothing): nothing to merge, nor
		// another style to make, as a Dynamic's changes each frame.
		return n.app
	}
	if wf, wd := e.theme.Space(1)/4, e.theme.Radius-defaultRadius; f != wf || d != wd {
		// In a Themed of a Spacing or Radius other than the window's:
		// the pairs remember the compositions at the window's.
		return e.compose(n.base, n.app, f, d)
	}
	t := &e.styles
	if f != t.composedAt || d != t.composedRadius {
		for i := range t.pairs {
			if t.pairs[i].op == pairCompose {
				t.pairs[i] = stylePair{}
			}
		}
		t.composedAt, t.composedRadius = f, d
	}
	p := t.pair(n.base, n.app, pairCompose)
	if p.id == 0 {
		p.id = e.compose(n.base, n.app, f, d) + 1
	}
	return p.id - 1
}

// defaultRadius is the Radius of LightTheme and DarkTheme, which the
// widgets' corners are made for.
const defaultRadius = 6

// spacingOf returns what the widgets' metrics at id scale by: the
// Spacing of the theme it shows in, a Themed's or the window's, over the
// default 4.
func (e *engine) spacingOf(id nodeID) float32 {
	f, _ := e.metricsOf(id)
	return f
}

// metricsOf returns what the widgets' metrics at id scale by (spacingOf)
// and what their corners move by: the Radius of the theme it shows in
// less the default 6.
func (e *engine) metricsOf(id nodeID) (f, d float32) {
	t := e.theme
	if e.themed {
		if s := e.scopedTheme(id); s != nil {
			t = s
		}
	}
	return t.Space(1) / 4, t.Radius - defaultRadius
}

// compose returns the style of app merged over base, base's metrics
// scaled by f and, where they follow the theme's Radius (themeRadius),
// its corners moved by d.
func (e *engine) compose(base, app uint32, f, d float32) uint32 {
	m := *e.styles.get(base)
	if f != 1 && !m.natural {
		// A widget's metrics are made for the default Spacing of 4, and
		// follow the theme's, as an app's elements sized with Space do;
		// the root's padding is the window's insets.
		m.spaced(f)
	}
	if d != 0 && m.themeRadius {
		// A control's corners are made for the default Radius of 6, and
		// follow the theme's, as they took it before 1.0.
		m.rounded(d)
	}
	if app == 0 {
		return e.styles.internp(&m)
	}
	s := e.styles.get(app)
	if m.Grow != 0 && !s.has(sa.UGrow) {
		// The widget's own Grow gives way to a size the app sets.
		if s.has(sa.UWidth) {
			m.yieldGrow |= 1
		}
		if s.has(sa.UHeight) {
			m.yieldGrow |= 2
		}
	}
	if m.natural && s.Position == style.Absolute && s.Attach == 0 {
		// The size of an Image's picture gives way to insets on both
		// sides of an axis, as a box's auto size does: placed with all
		// four, it fills between them, fitted as its Fit says.
		if s.Width == 0 && (s.Left != 0 || s.Start != 0) && (s.Right != 0 || s.End != 0) {
			m.Width = 0
		}
		if s.Height == 0 && s.Top != 0 && s.Bottom != 0 {
			m.Height = 0
		}
	}
	// The widget's own maximum gives way to a size the app sets, as a
	// Dialog's panel's 560 DIPs to the app's Width(960); a maximum the
	// app sets still holds, as merged over it. A size of the content
	// (Auto, MinContent, MaxContent, Fit) keeps the maximum, as in CSS.
	if m.MaxWidth != 0 && s.has(sa.UWidth) && s.Width != style.Auto && !s.Width.IsIntrinsic() {
		sa.Unset(m.p(), sa.UMaxWidth)
	}
	if m.MaxHeight != 0 && s.has(sa.UHeight) && s.Height != style.Auto && !s.Height.IsIntrinsic() {
		sa.Unset(m.p(), sa.UMaxHeight)
	}
	if m.NoShrink && (s.has(sa.UMinWidth) || s.has(sa.UShrink)) {
		// And its NoShrink to a least width the app sets, as a
		// button's that keeps its label whole, or to a Shrink, as the
		// app's Shrink(1) over a widget's Shrink(0) before 1.0.
		m.NoShrink = false
	}
	e.styles.merge(&m, s)
	return e.styles.internp(&m)
}

// spaced scales the room the style sets in DIPs by f: its padding,
// margins (but automatic ones), gaps, and its sizes and their bounds.
func (s *cstyle) spaced(f float32) {
	for _, ed := range [2]*style.Edges{&s.Padding, &s.Margin} {
		for _, v := range [4]*float32{&ed.Top, &ed.Right, &ed.Bottom, &ed.Left} {
			if !style.IsAutoMargin(*v) {
				*v *= f
			}
		}
	}
	s.Gap, s.GapX, s.GapY = s.Gap*f, s.GapX*f, s.GapY*f
	for _, l := range [6]*style.Length{&s.Width, &s.Height, &s.MinWidth, &s.MinHeight, &s.MaxWidth, &s.MaxHeight} {
		// DIPs, not a percentage, Auto or Px(0), nor a hairline, as a
		// Divider's, which stays 1 DIP as before 1.0.
		if *l > 1 {
			*l *= style.Length(f)
		}
	}
}

// rounded moves the corners the style rounds by d, to no less than 0:
// its Radius and Corners where it sets them.
func (s *cstyle) rounded(d float32) {
	if s.has(sa.URadius) {
		s.Radius = max(s.Radius+d, 0)
	}
	if s.has(sa.UCorners) && s.Corners.IsSet() {
		c := s.Corners
		s.Corners = style.Round(max(c.TopLeft+d, 0), max(c.TopRight+d, 0), max(c.BottomRight+d, 0), max(c.BottomLeft+d, 0))
	}
}

// setBase gives id the base style st, under the app's and following
// the theme's metrics (composeStyle), as a row's style changes with its
// choice.
func (e *engine) setBase(id nodeID, st uint32) {
	e.n(id).base = st
	e.setStyle(id, e.composeStyle(id))
}

// restyleAll composes every element's style again, as the theme's
// Spacing or Radius changes the widgets' metrics.
func (e *engine) restyleAll() {
	for i := 1; i < len(e.nodes); i++ {
		if e.nodes[i].flags&flagRemoved == 0 && e.nodes[i].base != 0 {
			e.setStyle(nodeID(i), e.composeStyle(nodeID(i)))
		}
	}
}

// themedRadius rounds a control's corners by r at the default Radius of
// 6, moving with the theme's as they did before 1.0 (cstyle.themeRadius):
// in its base style, not over the app's.
func themedRadius(r float32) style.Attr { return style.Of(style.Radius(r), sa.ThemeRadius()) }
