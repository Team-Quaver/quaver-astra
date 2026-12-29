package ui

import (
	"fmt"
	"image"
	"log"
	"math"
	"os"
	"runtime"
	"sync"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// continuousCorners curves rounded corners as Apple does, on macOS.
const continuousCorners = runtime.GOOS == "darwin"

// atlasesMoved reports whether the glyph atlases every window shares grew
// or were repacked since the last frame painted: its glyphs refer
// to where they were then, which may hold others now.
func (e *engine) atlasesMoved() bool {
	return e.textGen != [2]uint64{e.text.MaskAtlas.Generation(), e.text.ColorAtlas.Generation()}
}

// atlasesWritten reports whether anything was put in the atlases since
// the last frame painted, as another window's frame does: it may have
// drawn over the masks the frame put in their transient room.
func (e *engine) atlasesWritten() bool {
	return e.textVer != [2]uint64{e.text.MaskAtlas.Version(), e.text.ColorAtlas.Version()}
}

// corner returns the radius, in DIPs, that the frames cut their corners
// to (surface.Conn.ContentCorners): 0 for a frame too small for it.
func (e *engine) corner() float32 {
	if e.corners == nil {
		return 0
	}
	corner := float32(e.corners())
	if pw, ph := e.pixels(); 2*corner*e.scale > float32(min(pw, ph)) {
		return 0
	}
	return corner
}

// paint builds the frame's scene. A node whose subtree did not change,
// painted where it was, copies what it painted in the last scene; the
// others paint anew. The renderers then draw only where the scenes differ.
func (e *engine) paint() {
	if e.gesture != nil {
		e.gesture.beforePaint()
	}
	e.painting = true
	defer e.markPainted()
	cur, prev := e.cur, e.prev
	s := e.scale
	pw, ph := e.pixels()
	gens := [2]uint64{e.text.MaskAtlas.Generation(), e.text.ColorAtlas.Generation()}
	reuse := prev.Width == pw && prev.Height == ph && prev.Scale == s && gens == e.textGen && e.theme0 == e.theme
	// A window whose system does not round its corners (Windows 10,
	// Linux) cuts its frames to the radius here (surface.Conn.ContentCorners),
	// through a clip that both the raster and the GPU renderers antialias:
	// what the frame draws outside the corners shows neither way, and the
	// frames clear to nothing beyond them. A change of the radius, as the
	// window maximizes, paints everything anew.
	corner := e.corner()
	if corner != e.cornerR {
		e.cornerR = corner
		reuse = false
	}
	if reuse && corner == 0 && e.tryPatchPaint(pw, ph, s) {
		return
	}
	e.text.BeginFrame()
	e.paints++
	if len(e.stickies) > 0 {
		e.unstick()
	}
	if e.paths != nil {
		e.paths.spill.last = false
	}
	for try := 0; ; try++ {
		if e.paths != nil {
			e.paths.spill.beginPaint()
		}
		e.canvasRedo, e.canvasDraws = e.canvasDraws, e.canvasRedo[:0]
		cur.Reset(pw, ph, scene.Color{})
		// What it copies of the last scene, it notes for the renderers'
		// Differs (scene.Scene.Kept), which then compare only what it
		// painted anew.
		cur.Frame = scene.NewFrame()
		if reuse {
			cur.KeptFrom = prev.Frame
		}
		cur.Scale = s
		cur.MaskAtlas, cur.ColorAtlas = e.text.MaskAtlas, e.text.ColorAtlas
		cur.Text = e.text.TextParams()
		// The window's background, none where the root's is not opaque:
		// Reset leaves the one this scene had two frames ago.
		cur.Background = scene.Color{}
		bg := e.theme.Resolve(e.paintStyle(e.root).Background)
		if bg.A == 255 && corner == 0 {
			cur.Background = sceneColor(bg)
		}
		if corner > 0 {
			cur.Ops = append(cur.Ops, scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{W: float32(pw), H: float32(ph)}, Radii: scene.Uniform(corner * s)})
		}
		under := e.opaqueUnder[:0]
		if cur.Background.A == 255 {
			// Under all the window paints, as what it drags and the
			// layers above it.
			under = append(under, opaqueBox{r: Rect{0, 0, e.width, e.height}, opaque: true})
		}
		e.painter = Painter{e: e, s: cur, prev: prev, scale: s, opacity: 1, reuse: reuse,
			clip: Rect{0, 0, e.width, e.height}, under: under, holes: e.holes[:0], sameHoles: true}
		e.painter.node(e.root, 0, 0, [3]int32{}, [3]int32{}, true)
		lift, _ := e.matches.(lifter)
		if lift != nil {
			lift.paintLifted(&e.painter, e.root)
		}
		// The layers above, each from where it starts in the scenes.
		for _, l := range e.layers {
			var saved Stats
			if inspectorBuilt {
				saved = e.stats
			}
			if e.themed {
				// The theme of the element it opened from (Themed).
				e.withTheme(l.root, func() { e.painter.node(l.root, 0, 0, [3]int32{}, [3]int32{}, true) })
			} else {
				e.painter.node(l.root, 0, 0, [3]int32{}, [3]int32{}, true)
			}
			if lift != nil {
				lift.paintLifted(&e.painter, l.root)
			}
			if inspectorBuilt && l.flags&layerUncounted != 0 {
				e.stats = saved
			}
		}
		if e.gesture != nil {
			// The copy of what a drag carries, under the pointer.
			e.gesture.paint(&e.painter)
		}
		if e.touch != nil {
			// A text's handles, over all of it.
			e.touch.paintTop(&e.painter)
		}
		if len(e.canvasRedo) > 0 {
			// Painted again, the frame draws again the canvases it drew.
			e.redrawCanvases()
		}
		if e.paths != nil && len(e.paths.spill.layers) > 0 {
			// The layers of paths drawn on the CPU hold what they drew.
			e.finishSpills()
		}
		if corner > 0 {
			cur.Ops = append(cur.Ops, scene.Op{Kind: scene.OpPopClip})
		}
		// Kept for the next paint's.
		e.opaqueUnder = e.painter.under[:0]
		e.holes, e.lastHoles = e.lastHoles[:0], e.painter.holes
		// A scene painted from the last one whose ops point past its
		// lists, as glyph ops past its glyphs, would have the renderers
		// read past them (index out of range in scene.Differ.opBounds, on
		// Windows): it is painted again whole when scene checking is enabled.
		if reuse && try < 2 && (checkScene || e.checkScene) {
			if bad := sceneMisfit(cur); bad != "" {
				misfitOnce.Do(func() {
					log.Printf("ui: a scene painted from the last one points past its lists (%s): painted whole", bad)
				})
				reuse = false
				continue
			}
		}
		if reuse {
			// The ops it painted anew as they were count as kept too.
			cur.KeepSame(prev)
		}
		if try == 2 || !e.text.Full() {
			break
		}
		// The glyph atlas filled up: make room, and paint everything again.
		if e.paths != nil && try == 1 {
			e.paths.lastRoom(e)
		}
		e.text.MakeRoom()
		reuse = false
	}
	// What they drew keeps no canvas or closure alive.
	clear(e.canvasDraws)
	clear(e.canvasRedo)
	e.canvasDraws, e.canvasRedo = e.canvasDraws[:0], e.canvasRedo[:0]
	e.text.EndFrame()
	e.textGen = [2]uint64{e.text.MaskAtlas.Generation(), e.text.ColorAtlas.Generation()}
	e.textVer = [2]uint64{e.text.MaskAtlas.Version(), e.text.ColorAtlas.Version()}
	e.theme0 = e.theme
	e.cur, e.prev = prev, cur
	// The frame before this one served to copy what did not change: let
	// go of the images and effects it holds now, rather than as the next
	// frame paints, which an idle window may not do for long. A layer of
	// an element that left, as large as the window, goes with it.
	prev.Reset(0, 0, scene.Color{})
	e.paintDirty = 0
	e.paintMoved = e.moved
	e.paintTreeGen = e.treeGen
	e.painter = Painter{}
}

// tryPatchPaint handles the common single-node repaint fast path without
// copying clean siblings, running KeepSame, or resetting prev:
//   - Case A (offscreen/hidden single target): skips painting completely when
//     an ancestor hides it or a valid flowIndex excludes its subtree from view.
//   - Case B (visible single leaf): paints only target into cur and patches
//     prev.Ops / prev.Glyphs / prev.Kept in place when op count and invariants
//     hold.
//go:noinline
func (e *engine) tryPatchPaint(pw, ph int, s float32) bool {
	if e.moved != e.paintMoved || e.treeGen != e.paintTreeGen || e.checkScene || noInkCull {
		return false
	}
	nodes := e.nodes
	target := e.paintDirty
	if target == 0 || target == paintDirtyMany || int(target) >= len(nodes) || target == e.root {
		return false
	}
	if len(e.layers) > 0 || e.gesture != nil || e.touch != nil || e.matches != nil ||
		len(e.canvasDraws) > 0 || len(e.canvasRedo) > 0 ||
		(e.paths != nil && len(e.paths.spill.layers) > 0) ||
		len(e.lastHoles) > 0 || len(e.stickies) > 0 || e.themed || e.zUsed || e.web != nil ||
		e.atlasesWritten() {
		return false
	}
	prev := e.prev
	if prev == nil || prev.Frame == 0 ||
		len(prev.Effects) > 0 || len(prev.Wide) > 0 || len(prev.Images) > 0 ||
		len(prev.GlyphTransforms) > 0 || len(prev.Stops) > 0 || len(prev.Canvases) > 0 {
		return false
	}
	rootN := &nodes[e.root]
	if !rootN.painted || rootN.paintFlags&paintFleeting != 0 {
		return false
	}
	wantBg := scene.Color{}
	if bg := e.theme.Resolve(e.paintStyle(e.root).Background); bg.A == 255 {
		wantBg = sceneColor(bg)
	}
	if wantBg != prev.Background {
		return false
	}

	// Build ancestor chain target -> ... -> e.root.
	var chain [64]nodeID
	depth := 0
	for id := target; id != 0; id = nodes[id].parent {
		if depth >= len(chain) {
			return false
		}
		chain[depth] = id
		depth++
	}
	if depth < 2 || chain[depth-1] != e.root {
		return false
	}

	tn := &nodes[target]
	// Case A: target was not painted last frame and is unconditionally excluded
	// by a clean hidden/invisible ancestor or a valid flowIndex viewport.
	if !tn.painted {
		return e.tryPatchOffscreen(target, chain[:depth])
	}

	// Case B: visible single leaf node patched into prev in place.
	if tn.first != 0 || tn.kind == kindGroup || tn.paintFlags&paintWhole == 0 ||
		tn.paintFlags&paintFleeting != 0 ||
		tn.flags&(flagRemoved|flagHidden|flagExiting|flagPosed|flagMoving|flagCollapsing) != 0 ||
		tn.lifted || tn.deferred {
		return false
	}
	ext := e.ext
	if txe := ext[target]; txe != nil {
		if txe.more.fx != nil || txe.more.fading != nil || txe.more.mask != nil ||
			txe.more.theme != nil || txe.more.motion != nil ||
			txe.more.drawOver != nil {
			return false
		}
		if txe.more.draw != nil {
			if _, ok := txe.widget.(*textEdit); !ok {
				return false
			}
		}
	}
	tst := e.paintStyle(target)
	if tst.Invisible || tst.Blur > 0 || tst.ClipInset.IsSet() {
		return false
	}
	if o, ok := tst.Opacity.Value(); ok && o <= 0 {
		return false
	}

	// Walk clean ancestors root -> target.parent to compute origin, clip, under,
	// and absolute op/glyph/stop base indices in prev.
	ox, oy := float32(0), float32(0)
	clip := Rect{0, 0, e.width, e.height}
	under := e.opaqueUnder[:0]
	if prev.Background.A == 255 {
		under = append(under, opaqueBox{r: clip, opaque: true})
	}
	var absOp, absGl int32
	for k := depth - 1; k >= 1; k-- {
		a := chain[k]
		an := &nodes[a]
		if !an.painted || an.paintFlags&paintKids == 0 || an.paintFlags&paintFleeting != 0 ||
			an.dirty&(dirtyPaint|dirtyRedraw) != 0 ||
			an.flags&(flagRemoved|flagHidden|flagExiting|flagPosed|flagMoving|flagCollapsing) != 0 ||
			an.lifted || an.deferred {
			e.opaqueUnder = under[:0]
			return false
		}
		absOp += an.opA
		absGl += an.glA
		if an.kind == kindGroup {
			continue
		}
		ax, ay := ox+an.x, oy+an.y
		if an.px != ax || an.py != ay {
			e.opaqueUnder = under[:0]
			return false
		}
		xe := ext[a]
		if xe != nil {
			if xe.more.fx != nil || xe.more.fading != nil || xe.more.mask != nil ||
				xe.more.theme != nil || xe.more.motion != nil || xe.more.material != nil ||
				xe.more.draw != nil || xe.more.drawOver != nil ||
				xe.more.rules != nil ||
				xe.scroll.virt != nil {
				e.opaqueUnder = under[:0]
				return false
			}
		}
		st := e.paintStyle(a)
		if st.Invisible || st.Blur > 0 || st.ClipInset.IsSet() {
			e.opaqueUnder = under[:0]
			return false
		}
		if o, ok := st.Opacity.Value(); ok && o < 1 {
			e.opaqueUnder = under[:0]
			return false
		}
		box := Rect{ax, ay, an.w, an.h}
		if bg := e.theme.shown(st.Background); bg.A > 0 && st.Gradient == nil {
			under = append(under, opaqueBox{r: box, opaque: bg.A == 255})
		}
		ox, oy = ax, ay
		if st.clips() {
			clip = clip.Intersect(st.clipTo(box))
			if xe != nil {
				sx, sy := xe.scroll.scrollX+xe.scroll.overX, xe.scroll.scrollY+xe.scroll.overY
				if s > 0 {
					sx = round(sx*s) / s
					sy = round(sy*s) / s
				}
				ox -= sx
				oy -= sy
			}
		}
	}
	tx, ty := ox+tn.x, oy+tn.y
	if tn.px != tx || tn.py != ty || tn.w <= 0 || tn.h <= 0 ||
		tx+tn.w <= clip.X || tx >= clip.X+clip.W || ty+tn.h <= clip.Y || ty >= clip.Y+clip.H {
		e.opaqueUnder = under[:0]
		return false
	}
	oldOpA, oldOpN := absOp+tn.opA, tn.opN
	oldGlA, oldGlN := absGl+tn.glA, tn.glN
	if oldOpA < 0 || oldOpN < 0 || int(oldOpA+oldOpN) > len(prev.Ops) ||
		oldGlA < 0 || oldGlN < 0 || int(oldGlA+oldGlN) > len(prev.Glyphs) ||
		tn.stN != 0 || oldOpN > 64 {
		e.opaqueUnder = under[:0]
		return false
	}

	// Paint target alone into cur (scratch).
	cur := e.cur
	e.text.BeginFrame()
	cur.Reset(pw, ph, prev.Background)
	cur.Scale = s
	cur.MaskAtlas, cur.ColorAtlas = e.text.MaskAtlas, e.text.ColorAtlas
	cur.Text = e.text.TextParams()
	p := &e.painter
	p.e, p.s, p.prev, p.scale, p.opacity = e, cur, prev, s, 1
	p.clip, p.under, p.holes, p.sameHoles = clip, under, e.holes[:0], true
	lcd := false
	if tn.kind == kindText || ext[target] != nil {
		lcd = e.painter.lcdAt(Rect{tx, ty, tn.w, tn.h})
	}
	fleeting, spilled := e.text.TransientUses(), e.spilled()
	savedMarks := len(e.paintMarks)
	e.painter.self(target, tx, ty, [3]int32{}, [3]int32{}, false)

	// Verify target's output is simple, whole, non-fleeting, same op count, and
	// did not cause an atlas repack.
	gens := [2]uint64{e.text.MaskAtlas.Generation(), e.text.ColorAtlas.Generation()}
	ok := !e.text.Full() && gens == e.textGen &&
		len(e.painter.holes) == 0 && len(e.canvasDraws) == 0 &&
		(e.paths == nil || len(e.paths.spill.layers) == 0) &&
		len(cur.Effects) == 0 && len(cur.Wide) == 0 && len(cur.Images) == 0 &&
		len(cur.GlyphTransforms) == 0 && len(cur.Stops) == 0 && len(cur.Canvases) == 0 &&
		e.painter.culls == 0 &&
		e.text.TransientUses() == fleeting && e.spilled() == spilled &&
		int32(len(cur.Ops)) == oldOpN
	if ok {
		e.commitPatchLeaf(prev, cur, target, chain[:depth], oldOpA, oldOpN, oldGlA, oldGlN, lcd)
	} else {
		clear(e.canvasDraws)
		e.canvasDraws = e.canvasDraws[:0]
		e.paintMarks = e.paintMarks[:savedMarks]
	}
	e.opaqueUnder = e.painter.under[:0]
	e.painter = Painter{}
	cur.Reset(0, 0, scene.Color{})
	e.text.EndFrame()
	if ok {
		e.textGen = [2]uint64{e.text.MaskAtlas.Generation(), e.text.ColorAtlas.Generation()}
		e.textVer = [2]uint64{e.text.MaskAtlas.Version(), e.text.ColorAtlas.Version()}
		e.paintDirty = 0
		e.paintMoved = e.moved
		e.paintTreeGen = e.treeGen
	}
	return ok
}

//go:noinline
func (e *engine) tryPatchOffscreen(target nodeID, chain []nodeID) bool {
	nodes := e.nodes
	for k := len(chain) - 1; k >= 1; k-- {
		a := chain[k]
		an := &nodes[a]
		if an.dirty&(dirtyPaint|dirtyRedraw) != 0 ||
			an.flags&(flagRemoved|flagExiting|flagPosed|flagMoving|flagCollapsing) != 0 ||
			an.lifted || an.deferred {
			return false
		}
		excluded := an.flags&flagHidden != 0 || (an.kind != kindGroup && e.paintStyle(a).Invisible)
		if !excluded {
			if !an.painted || an.paintFlags&paintKids == 0 || an.paintFlags&paintFleeting != 0 {
				return false
			}
			if xe := e.ext[a]; xe != nil && xe.more.flow != nil && xe.more.flow.valid {
				fi := xe.more.flow
				child := chain[k-1]
				if !nodes[child].painted {
					excluded = true
					for i := fi.visA; i < fi.visB; i++ {
						if fi.spans[i].id == child {
							excluded = false
							break
						}
					}
				}
			}
		}
		if excluded {
			e.paints++
			for j := 0; j <= k; j++ {
				e.skipLayers(chain[j])
			}
			for j := k; j < len(chain); j++ {
				e.unmarkPaint(chain[j])
			}
			e.paintDirty = 0
			e.paintMoved = e.moved
			e.paintTreeGen = e.treeGen
			return true
		}
	}
	return false
}

//go:noinline
func (e *engine) commitPatchLeaf(prev, cur *scene.Scene, target nodeID, chain []nodeID, oldOpA, oldOpN, oldGlA, oldGlN int32, lcd bool) {
	// Compare target's old ops against cur.Ops BEFORE mutating prev.Glyphs.
	var sameMask uint64
	for k := range oldOpN {
		if scene.SameOp(prev, oldOpA+k, cur, k) {
			sameMask |= 1 << uint(k)
		}
	}

	// Splice prev.Glyphs and rebase trailing OpGlyphs + sibling glA if needed.
	newGlN := int32(len(cur.Glyphs))
	dGl := newGlN - oldGlN
	if dGl == 0 {
		copy(prev.Glyphs[oldGlA:oldGlA+newGlN], cur.Glyphs)
	} else {
		oldTotal := len(prev.Glyphs)
		newTotal := oldTotal + int(dGl)
		if cap(prev.Glyphs) < newTotal {
			grown := make([]scene.Glyph, max(oldTotal, newTotal), max(newTotal, cap(prev.Glyphs)*2))
			copy(grown, prev.Glyphs)
			prev.Glyphs = grown
		} else {
			prev.Glyphs = prev.Glyphs[:max(oldTotal, newTotal)]
		}
		copy(prev.Glyphs[oldGlA+newGlN:newTotal], prev.Glyphs[oldGlA+oldGlN:oldTotal])
		copy(prev.Glyphs[oldGlA:oldGlA+newGlN], cur.Glyphs)
		prev.Glyphs = prev.Glyphs[:newTotal]
		for i := oldOpA + oldOpN; i < int32(len(prev.Ops)); i++ {
			if prev.Ops[i].Kind == scene.OpGlyphs {
				prev.Ops[i].Start += dGl
				prev.Ops[i].End += dGl
			}
		}
		nodes := e.nodes
		for k := 1; k < len(chain); k++ {
			a := chain[k]
			nodes[a].glN += dGl
			child := chain[k-1]
			if xe := e.ext[a]; xe != nil && xe.more.flow != nil && xe.more.flow.valid {
				fi := xe.more.flow
				found := false
				for i := fi.visA; i < fi.visB; i++ {
					sid := fi.spans[i].id
					if found {
						if sn := &nodes[sid]; sn.painted {
							sn.glA += dGl
						}
					} else if sid == child {
						found = true
					}
				}
			} else {
				for sid := nodes[child].next; sid != 0; sid = nodes[sid].next {
					if sn := &nodes[sid]; sn.painted {
						sn.glA += dGl
					}
				}
			}
		}
	}

	// Rebase cur.Ops glyph indices and write them into prev.Ops.
	for i := range cur.Ops {
		if cur.Ops[i].Kind == scene.OpGlyphs {
			cur.Ops[i].Start += oldGlA
			cur.Ops[i].End += oldGlA
		}
	}
	copy(prev.Ops[oldOpA:oldOpA+oldOpN], cur.Ops)

	// Record Kept runs for scene.Differ.
	kept := appendKeptRun(prev.Kept[:0], 0, oldOpA)
	for k := range oldOpN {
		if sameMask&(1<<uint(k)) != 0 {
			kept = appendKeptRun(kept, oldOpA+k, 1)
		}
	}
	prev.Kept = appendKeptRun(kept, oldOpA+oldOpN, int32(len(prev.Ops))-(oldOpA+oldOpN))
	prev.KeptFrom = prev.Frame
	prev.Frame = scene.NewFrame()

	// Update target metadata and clear dirty bits along chain.
	e.paints++
	e.stats.Painted++
	tn := &e.nodes[target]
	tn.glN = newGlN
	tn.lcd = lcd
	tn.paintFlags = paintWhole
	for j := range chain {
		e.unmarkPaint(chain[j])
	}
	if checkScene {
		if bad := sceneMisfit(prev); bad != "" {
			panic("ui: tryPatchPaint misfit: " + bad)
		}
	}
}

//go:noinline
func appendKeptRun(kept []scene.KeptRun, at, n int32) []scene.KeptRun {
	if n <= 0 {
		return kept
	}
	if k := len(kept); k > 0 && kept[k-1].At+kept[k-1].N == at {
		kept[k-1].N += n
		return kept
	}
	return append(kept, scene.KeptRun{At: at, From: at, N: n})
}

// Painter paints an element: what the engine paints of its style and
// text, and what an element's Draw function paints, in window DIPs.
type Painter struct {
	e       *engine
	s, prev *scene.Scene
	scale   float32
	opacity float32
	// imageRadii round and imageGray grays the images an Image element
	// paints, imageCurrent is its SVGs' currentColor, and imagePos is
	// where it places them in its box, from the middle
	// (ImageElement.ObjectPosition).
	imageRadii   [4]float32
	imageGray    bool
	imageCurrent style.Color
	imagePos     [2]float32
	// clip is what shows of the window, in the DIPs the painter paints
	// in, before its pose (xf): elements outside it are left out. Posed,
	// it starts as the bounds of what the pose shows of the clip around
	// it (posedClip), and the clips inside the pose narrow it.
	clip  Rect
	reuse bool
	// culls counts what was left out of the scene for being out of view,
	// which tells whether a node painted whole.
	culls int
	// xf is the pose of the element being painted and those around it,
	// in device pixels, which every op it paints takes.
	xf scene.Affine
	// copying says the painter paints a copy of an element elsewhere, as
	// one a drag shows under the pointer; copies are the layers it paints
	// into in place of the elements' own (copyLayer).
	copying bool
	// stretch is how much the stretches of content past its end the
	// painter is inside (fingers.stretch) scale it at most, multiplied, or
	// 0 for none: what rasterizes under them takes the scale of its pose
	// without them, the stretch drawn on the GPU, as Android's
	// StretchEdgeEffect stretches the layer of what it shows.
	stretch float32
	copies  map[*effectState]*effectState
	// at is the element whose Draw function paints.
	at nodeID
	// ts is the text style of the text being painted, which painters of
	// texts take by pointer: here rather than made each time.
	ts textStyle
	// pathPaint is the gradient a path fills with (FillPathGradient and
	// the others), nil for its color.
	pathPaint Gradient
	// layerOf is the element with an Effect whose content the painter
	// paints, into the effect's layer (effect.go).
	layerOf nodeID
	// id is the element being painted, whose drawing or material reads
	// its states (Hovered) and asks to paint again (RepaintNext).
	id nodeID
	// lift is the element flying with a Match painted over its layer,
	// which paints only then (lifter).
	lift nodeID
	// opaque tells that the glyphs painted now land on an opaque
	// background, which subpixel glyphs need (ClearType, LCD): the
	// root's, covering the window, or that of an element around them, as
	// a pane beside a sidebar over the window's material. under holds the
	// boxes of the elements painting with a background around the one
	// painting, and holes those painted for web views since the frame
	// began, under which nothing is opaque; sameHoles tells that the last
	// scene has the same ones first. pin is the pose under which
	// glyphs keep subpixels: one that only moves what an element moving
	// in a transition, or flying, by what is left to its resting pixels,
	// which renderers make gray while it moves, so that they are the text
	// at rest once there (Painter.lcd).
	opaque    bool
	pin       scene.Affine
	under     []opaqueBox
	holes     []Rect
	sameHoles bool
}

// opaqueBox is the box of a background an element painted, and how many
// holes were painted before it, which it covers. opaque tells that the
// background was painted whole, not through, as at an element's own
// opacity.
type opaqueBox struct {
	r      Rect
	holes  int
	opaque bool
}

// covered reports whether an opaque background around the element
// painting holds all of r, when r has an area, and no web view's hole
// painted since shows there.
func (p *Painter) covered(r Rect) bool {
	if r.W <= 0 || r.H <= 0 {
		return true
	}
	for i := len(p.under) - 1; i >= 0; i-- {
		u := &p.under[i]
		if !u.opaque {
			continue
		}
		if b := u.r; r.X >= b.X && r.Y >= b.Y && r.X+r.W <= b.X+b.W && r.Y+r.H <= b.Y+b.H {
			for _, h := range p.holes[u.holes:] {
				if in := r.Intersect(h); in.W > 0 && in.H > 0 {
					return false
				}
			}
			return true
		}
	}
	return false
}

// lcd reports whether the glyphs painted now may be subpixel ones: on
// an opaque background, untransformed or only pinned (Painter.pin).
func (p *Painter) lcd() bool {
	return p.opaque && (!p.xf.Set || p.xf == p.pin)
}

// lcdAt reports whether what paints in box would land on an opaque
// background, as the painter is now: what an element's glyphs depend on
// of what is around it, which tells whether what it painted can be
// copied (Painter.node).
func (p *Painter) lcdAt(box Rect) bool {
	return (!p.xf.Set || p.xf == p.pin) && len(p.under) > 0 && p.covered(box.Intersect(p.clip))
}

// unbounded is a clip that leaves nothing out, under a pose, which moves
// what it paints elsewhere than its box.
var unbounded = Rect{-inf, -inf, 2 * inf, 2 * inf}

// posedClip returns clip, in the DIPs painted in before the pose m (in
// DIPs), in those after it: the bounds of the part of that space m shows
// in clip, so that an element zoomed in paints what shows of it, not all
// of it (Painter.Visible). A turn in perspective, whose bounds may lie
// behind the viewer, leaves nothing out.
func posedClip(clip Rect, m scene.Affine) Rect {
	if clip == unbounded || m.Perspective() || !finiteRect(clip) {
		return unbounded
	}
	inv, ok := m.Inverse()
	if !ok {
		return unbounded
	}
	b := inv.Bounds(scene.Rect{X: clip.X, Y: clip.Y, W: clip.W, H: clip.H})
	if r := (Rect{b.X, b.Y, b.W, b.H}); finiteRect(r) {
		return r
	}
	return unbounded
}

// finiteRect reports whether r's edges are finite and within the
// unbounded clip.
func finiteRect(r Rect) bool {
	for _, v := range [4]float32{r.X, r.Y, r.W, r.H} {
		if math.IsNaN(float64(v)) || math.Abs(float64(v)) >= float64(inf) {
			return false
		}
	}
	return true
}

// paintMark is a mark made while painting (engine.paintMarks).
type paintMark struct {
	id   nodeID
	gen  uint32
	bits uint32
}

// markPainted ends painting, and marks again what was marked while it
// painted, for the next frame.
func (e *engine) markPainted() {
	e.painting = false
	marks := e.paintMarks
	e.paintMarks = e.paintMarks[:0]
	for _, m := range marks {
		if int(m.id) < len(e.nodes) && e.n(m.id).gen == m.gen {
			e.mark(m.id, m.bits)
		}
	}
}

// skipLayers remembers changes to cached pixels when this frame clears
// the paint marks without drawing the element. A change to opacity or
// position alone (dirtyRedraw) can still reuse the pixels.
func (e *engine) skipLayers(id nodeID) {
	if e.n(id).dirty&(dirtyPaint|dirtyPaint<<16) == 0 {
		return
	}
	if x := e.ext[id]; x != nil {
		if x.more.fading != nil {
			x.more.fading.stale = true
		}
		if st, ok := x.more.fx.(*effectState); ok {
			st.stale = true
		}
		if x.more.motion != nil {
			if st, ok := x.more.motion.blur.(*effectState); ok {
				st.stale = true
			}
		}
	}
	if e.touch != nil {
		e.touch.invalidateStretch(id)
	}
}

// A drag copy has separate layers, and beforePaint marks what it copied dirty
// before the next paint.
func (p *Painter) skipLayers(id nodeID) {
	if !p.copying {
		p.e.skipLayers(id)
	}
}

// node paints id, whose flow parent's box is at (ox, oy). prevBase and
// curBase are where the parent's ops, glyphs and stops start in the last
// scene and this one; prevOK tells that the parent painted in the last
// scene, so that id's ranges in it are known.
func (p *Painter) node(id nodeID, ox, oy float32, prevBase, curBase [3]int32, prevOK bool) {
	e := p.e
	n := e.n(id)
	if n.flags&flagHidden != 0 {
		p.skipLayers(id)
		n.painted = false
		n.dirty &^= dirtyPaint | dirtyRedraw | dirtyPaint<<16
		return
	}
	if n.lifted && p.lift != id {
		// Flying, it paints over its layer (lifter).
		n.painted = false
		return
	}
	x, y := ox+n.x, oy+n.y
	if len(e.stickies) > 0 && e.isSticky(id) {
		dx, dy := e.stickyShift(id)
		x, y = x+dx, y+dy
	}
	if n.kind == kindGroup || n.w <= 0 || n.h <= 0 ||
		x+n.w <= p.clip.X || x >= p.clip.X+p.clip.W || y+n.h <= p.clip.Y || y >= p.clip.Y+p.clip.H ||
		e.paintStyle(id).Invisible {
		if p.inkOutOfView(id, x, y) {
			p.skipLayers(id)
			// Out of view, by what it paints: it paints when it comes into it.
			n.painted = false
			n.dirty &^= dirtyPaint | dirtyRedraw | dirtyPaint<<16
			p.culls++
			return
		}
	}
	if n.deferred {
		e.realize(id)
		n = e.n(id)
	}
	start := [3]int32{int32(len(p.s.Ops)), int32(len(p.s.Glyphs)), int32(len(p.s.Stops))}
	// Left out in part for being out of view, it copies what it painted
	// only under the clip it painted under: one grown shows more of it.
	whole := n.paintFlags&paintWhole != 0
	clean := n.dirty&(dirtyPaint|dirtyRedraw|dirtyPaint<<16) == 0 && (whole || e.clips[id] == p.clip) && n.paintFlags&paintFleeting == 0
	// Whether what lies under it is opaque, which its glyphs' subpixels
	// tell (Painter.opaque): a group's, its parent's; a plain leaf box
	// paints no glyphs.
	lcd := false
	if n.kind == kindGroup {
		lcd = p.lcd()
	} else if n.kind == kindText || n.first != 0 || e.ext[id] != nil {
		lcd = p.lcdAt(Rect{x, y, n.w, n.h})
	}
	clean = clean && n.lcd == lcd
	// What is inside it, perhaps out of its box, may lie over a web view
	// where it does not: it asks anew once those under it change, or when
	// it moves over any.
	holes := uint8(min(len(p.holes), 255))
	clean = clean && (n.first == 0 || p.sameHoles && holes < 255 && n.holes == holes)
	if p.reuse && prevOK && n.painted && clean && n.px == x && n.py == y {
		p.copy(n, prevBase)
		p.s.Keep(start[0], prevBase[0]+n.opA, n.opN)
		p.copiedHoles(start[0])
		n.opA, n.glA, n.stA = start[0]-curBase[0], start[1]-curBase[1], start[2]-curBase[2]
		if !whole {
			p.culls++
		}
		e.stats.Reused++
		return
	}
	if p.reuse && prevOK && n.painted && clean && whole && (n.first == 0 || len(p.holes) == 0) && p.copyMoved(n, prevBase, x-n.px, y-n.py) {
		// Moved by whole device pixels, as the rows of a list or the
		// lines of an editor scrolling: what it painted, translated.
		n.opA, n.glA, n.stA = start[0]-curBase[0], start[1]-curBase[1], start[2]-curBase[2]
		p.copiedHoles(start[0])
		// What is inside it moved along: painted where it is now.
		e.shiftPainted(id, x-n.px, y-n.py)
		n.px, n.py = x, y
		e.stats.Moved++
		return
	}
	culls, clip := p.culls, p.clip
	fleeting, spilled := e.text.TransientUses(), e.spilled()
	// Where id's children painted in the last scene start.
	childPrev := [3]int32{prevBase[0] + n.opA, prevBase[1] + n.glA, prevBase[2] + n.stA}
	// Moved, a posed element poses them around elsewhere: they paint anew,
	// those still where they were too. Children can only copy from prev
	// when id painted them directly into prev (paintKids), not when id
	// skipped them or painted them into a layer.
	childPrevOK := prevOK && n.painted && n.paintFlags&paintKids != 0 && (n.flags&flagPosed == 0 || n.px == x && n.py == y)
	e.stats.Painted++
	kids := false
	if n.kind == kindGroup {
		kids = true
		if xe := e.ext[id]; xe != nil && xe.more.flow != nil && xe.more.flow.valid && !p.copying && !noInkCull && finiteRect(p.clip) {
			fi := xe.more.flow
			visA, visB := p.flowVisible(fi, ox, oy)
			for i := visA; i < visB; i++ {
				p.node(fi.spans[i].id, ox, oy, childPrev, start, childPrevOK)
			}
		} else {
			for c := n.first; c != 0; c = e.n(c).next {
				p.node(c, ox, oy, childPrev, start, childPrevOK)
			}
		}
	} else {
		kids = p.self(id, x, y, childPrev, start, childPrevOK)
	}
	n = e.n(id)
	n.opA, n.glA, n.stA = start[0]-curBase[0], start[1]-curBase[1], start[2]-curBase[2]
	n.opN, n.glN, n.stN = int32(len(p.s.Ops))-start[0], int32(len(p.s.Glyphs))-start[1], int32(len(p.s.Stops))-start[2]
	n.px, n.py, n.painted, n.lcd, n.holes = x, y, true, lcd, holes
	// Whole: nothing of it was left out for being out of view, so that
	// what it painted can be replayed elsewhere.
	var pf uint8
	if p.culls == culls {
		pf |= paintWhole
	}
	// What used masks of the frame alone, or drew into a layer of paths
	// drawn on the CPU, which a later paint reuses (pathSpill), paints
	// anew.
	if e.text.TransientUses() != fleeting || e.spilled() != spilled {
		pf |= paintFleeting
	}
	if kids {
		pf |= paintKids
	}
	n.paintFlags = pf
	if pf&paintWhole == 0 {
		if e.clips == nil {
			e.clips = map[nodeID]Rect{}
		}
		e.clips[id] = clip
	} else if e.clips != nil {
		delete(e.clips, id)
	}
	e.unmarkPaint(id)
}

// flowVisible finds the visible range of spans in fi at (ox, oy), clears
// painted flags on spans that left view, and updates fi's range.
func (p *Painter) flowVisible(fi *flowIndex, ox, oy float32) (int, int) {
	pad := fi.pad
	var lo, hi float32
	if fi.row {
		lo, hi = p.clip.X-ox-pad, p.clip.X+p.clip.W-ox+pad
	} else {
		lo, hi = p.clip.Y-oy-pad, p.clip.Y+p.clip.H-oy+pad
	}
	visA, visB := flowRange(fi.spans, lo, hi)
	if fi.visA < fi.visB {
		if fi.visA < visA {
			p.e.clearFlowRange(fi, fi.visA, min(fi.visB, visA))
		}
		if fi.visB > visB {
			p.e.clearFlowRange(fi, max(fi.visA, visB), fi.visB)
		}
	}
	fi.visA, fi.visB = visA, visB
	if visA > 0 || visB < len(fi.spans) {
		p.culls++
	}
	return visA, visB
}

// copyMoved appends what n painted in the last scene translated by (dx,
// dy) DIPs, and reports whether it could: only by whole device pixels,
// where painting anew would paint the same pixels, and for what moves by
// translating its rectangles and glyphs alone.
func (p *Painter) copyMoved(n *node, prevBase [3]int32, dx, dy float32) bool {
	if p.xf.Set {
		return false
	}
	px, py := dx*p.scale, dy*p.scale
	if px != round(px) || py != round(py) || px == 0 && py == 0 {
		return false
	}
	op0, gl0 := prevBase[0]+n.opA, prevBase[1]+n.glA
	ops := p.prev.Ops[op0 : op0+n.opN]
	for i := range ops {
		op := &ops[i]
		if op.Transform.Set || op.Kind == scene.OpEffect || op.Kind == scene.OpHole {
			return false
		}
	}
	if len(p.prev.GlyphTransforms) > 0 {
		for _, g := range p.prev.Glyphs[gl0 : gl0+n.glN] {
			if g.TransformIdx != 0 && p.prev.GlyphTransform(&g).Set {
				return false
			}
		}
	}
	base, gbase := len(p.s.Ops), len(p.s.Glyphs)
	p.copy(n, prevBase)
	for i := base; i < len(p.s.Ops); i++ {
		op := &p.s.Ops[i]
		op.Rect.X += px
		op.Rect.Y += py
		if op.Kind == scene.OpShadow {
			op.Cast.X += px
			op.Cast.Y += py
		}
		switch op.Paint {
		case scene.PaintLinear, scene.PaintOklab, scene.PaintLinearStops, scene.PaintLinearStopsOklab:
			op.Gradient[0] += px
			op.Gradient[1] += py
			op.Gradient[2] += px
			op.Gradient[3] += py
		case scene.PaintConic, scene.PaintConicOklab, scene.PaintRadial, scene.PaintRadialOklab:
			op.Gradient[0] += px
			op.Gradient[1] += py
		}
	}
	for i := gbase; i < len(p.s.Glyphs); i++ {
		g := &p.s.Glyphs[i]
		g.X += px
		g.Y += py
	}
	return true
}

// shiftPainted moves where what is inside id painted by (dx, dy) DIPs,
// as copyMoved moved what they painted with id's. (What painted into a
// layer inside it paints anew as the layer does.)
func (e *engine) shiftPainted(id nodeID, dx, dy float32) {
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		cn := e.n(c)
		cn.px += dx
		cn.py += dy
		e.shiftPainted(c, dx, dy)
	}
}

// copy appends what n painted in the last scene, its ops pointing at its
// glyphs and stops where they land in this one.
func (p *Painter) copy(n *node, prevBase [3]int32) {
	op0, gl0, st0 := prevBase[0]+n.opA, prevBase[1]+n.glA, prevBase[2]+n.stA
	dGl := int32(len(p.s.Glyphs)) - gl0
	dSt := int32(len(p.s.Stops)) - st0
	gBase := len(p.s.Glyphs)
	p.s.Glyphs = append(p.s.Glyphs, p.prev.Glyphs[gl0:gl0+n.glN]...)
	p.s.Stops = append(p.s.Stops, p.prev.Stops[st0:st0+n.stN]...)
	base := len(p.s.Ops)
	p.s.Ops = append(p.s.Ops, p.prev.Ops[op0:op0+n.opN]...)
	if len(p.prev.Effects) > 0 && copyEffects != nil {
		// Shaders' effects, with their words, which the last scene's
		// lists hold (effect.go).
		copyEffects(p, base, dGl)
	}
	if len(p.prev.Wide) > 0 {
		// The colors outside the sRGB gamut, which the last scene's list
		// holds (widecolor.go).
		if w := wideOn.Load(); w != nil {
			w.copy(p, base, int(n.glN))
		}
	}
	if len(p.prev.GlyphTransforms) > 0 {
		for i := gBase; i < len(p.s.Glyphs); i++ {
			if idx := p.s.Glyphs[i].TransformIdx; idx > 0 && int(idx) <= len(p.prev.GlyphTransforms) {
				p.s.Glyphs[i].TransformIdx = p.s.AddGlyphTransform(p.prev.GlyphTransforms[idx-1])
			}
		}
	}
	hasImgs := len(p.prev.Images) > 0
	if dGl == 0 && dSt == 0 && !hasImgs {
		return
	}
	for i := base; i < len(p.s.Ops); i++ {
		op := &p.s.Ops[i]
		if dGl != 0 && op.Kind == scene.OpGlyphs {
			op.Start += dGl
			op.End += dGl
		}
		if dSt != 0 && op.Stops != [2]int32{} {
			op.Stops[0] += dSt
			op.Stops[1] += dSt
		}
		if hasImgs && op.ImageIdx > 0 && int(op.ImageIdx) <= len(p.prev.Images) {
			op.ImageIdx = p.s.AddImage(p.prev.Images[op.ImageIdx-1])
		}
	}
}

// copiedHoles notes the holes of web views among the ops copied from
// index from on (Painter.holes): nothing over them is opaque.
func (p *Painter) copiedHoles(from int32) {
	if p.e.web == nil {
		return
	}
	for _, op := range p.s.Ops[from:] {
		if op.Kind == scene.OpHole {
			p.addHole(op)
		}
	}
}

// addHole notes the hole op of a web view, over which nothing is opaque.
func (p *Painter) addHole(op scene.Op) {
	r, i := holeRect(op, p.scale), len(p.holes)
	p.sameHoles = p.sameHoles && i < len(p.e.lastHoles) && p.e.lastHoles[i] == r
	p.holes = append(p.holes, r)
}

// holeRect returns the box of the hole op, in window DIPs.
func holeRect(op scene.Op, scale float32) Rect {
	b := op.Rect
	if op.Transform.Set {
		b = op.Transform.Bounds(b)
	}
	return Rect{b.X / scale, b.Y / scale, b.W / scale, b.H / scale}
}

// self paints a box or a text at (x, y), then its children, and reports
// whether it painted its children directly into p.s.
func (p *Painter) self(id nodeID, x, y float32, childPrev, start [3]int32, prevOK bool) bool {
	e := p.e
	saved, savedXF, savedClip, savedID, savedTheme := p.opacity, p.xf, p.clip, p.id, e.theme
	savedOpaque, savedPin, under := p.opaque, p.pin, len(p.under)
	pushed := 0
	kids := p.paintSelf(id, x, y, childPrev, start, prevOK, &pushed)
	for ; pushed > 0; pushed-- {
		p.popClip()
	}
	p.opacity, p.xf, p.clip, p.id, e.theme = saved, savedXF, savedClip, savedID, savedTheme
	p.opaque, p.pin, p.under = savedOpaque, savedPin, p.under[:under]
	return kids
}

// paintSelf paints for self, counting in pushed the clips it pushes,
// which self pops, and reports whether its children painted into p.s.
func (p *Painter) paintSelf(id nodeID, x, y float32, childPrev, start [3]int32, prevOK bool, pushed *int) (kids bool) {
	e := p.e
	n := e.n(id)
	st := e.paintStyle(id)
	if st.Invisible {
		p.skipLayers(id)
		// It keeps its room, and paints nothing.
		return false
	}
	box := Rect{x, y, n.w, n.h}
	p.id = id
	xe := e.ext[id]
	if xe != nil && xe.more.theme != nil {
		// A Themed's: it and what is inside it paint in its theme.
		e.theme = e.drawnScoped(xe.more.theme)
	}
	// In a layer of its own (an Effect, Cache or Blur: effect.go), the
	// element renders unposed, unclipped and opaque: the layer takes its
	// pose, clip and opacity.
	inLayer := p.layerOf == id
	if !inLayer {
		own := float32(1)
		if o, ok := st.Opacity.Value(); ok {
			own = o
			p.opacity *= o
		}
		if p.opacity <= 0 {
			p.skipLayers(id)
			if f, ok := e.web.(fader); ok {
				// The web views inside it show none of their pages.
				f.fadedOut(id)
			}
			return false
		}
		if m, ok := e.matrixOf(id, box); ok {
			if _, _, ok := m.Translation(); ok {
				// Renderers draw what only moves as they draw what doesn't.
				scene.FoldTranslations()
			}
			outer := p.xf
			p.xf = p.xf.Mul(m.Pixels(p.scale))
			p.clip = posedClip(p.clip, m)
			// Moving in a transition, or flying, by a translation alone, as
			// at rest: its glyphs keep their subpixels (Painter.pin).
			if (!outer.Set || outer == p.pin) && (n.flags&(flagMoving|flagPosed) == flagMoving || p.lift == id) {
				if _, _, ok := m.Translation(); ok {
					p.pin = p.xf
				}
			}
		}
		if cr, ok := e.visiblePart(id, box); ok {
			// Its back turned, nothing; collapsing, the part of it that
			// takes room.
			if cr.Empty() {
				p.skipLayers(id)
				return false
			}
			p.pushClip(cr, 0)
			p.clip = p.clip.Intersect(cr)
			*pushed++
		}
		if st.ClipInset.IsSet() || xe != nil && xe.more.mask != nil {
			*pushed++
			if !p.clipSelf(id, box, st, xe) {
				p.skipLayers(id)
				return false // nothing of it shows
			}
		}
		// What is disabled dims flat, each thing it paints at half its
		// opacity, as the theme's dimming always painted: only an
		// opacity of its own fades it as a group.
		fade := own
		if fade < 1 && e.dimsItself(id) {
			fade *= 2
		}
		group := fade < 1 && n.first != 0
		if xe != nil && xe.more.fading != nil && (!group || st.Blur > 0 || xe.more.fx != nil) {
			// Opaque now, or in a layer of another kind, which fades it
			// as one too.
			p.dropGroup(id, xe)
		}
		// Blurred (s.Blur), it renders into a layer, which takes its
		// pose, clip and opacity, as an Effect's does. Blurred no more,
		// the layer goes, and what painted into it paints anew.
		if (st.Blur > 0 || xe != nil && xe.more.motion != nil && xe.more.motion.blur != nil) && p.paintBlur(id, x, y) {
			// The blur can cover an independently cached effect.
			if xe != nil && xe.more.fx != nil && !p.copying && e.n(id).dirty&(dirtyPaint|dirtyPaint<<16) != 0 {
				xe.more.fx.(*effectState).stale = true
			}
			return false
		}
		if xe != nil && xe.more.fx != nil && paintEffect(p, id, xe.more.fx, x, y) {
			return false
		}
		if group {
			// Faded with what is inside it, it paints as a group
			// (group.go): through its layer, or flat, then checked.
			if p.paintGroup(id, x, y) {
				return false
			}
			if xe = e.ext[id]; xe.more.fading != nil {
				mark := p.groupMark()
				defer func() {
					if p.checkGroup(id, x, y, mark) {
						kids = false
					}
				}()
			}
		}
	}
	// Only elements with children, text, or custom drawing read p.under / p.opaque.
	if n.first != 0 || n.kind == kindText || xe != nil && (xe.more.draw != nil || xe.more.drawOver != nil) {
		if bg := e.theme.shown(st.Background); bg.A > 0 && st.Gradient == nil && (xe == nil || xe.more.material == nil) {
			// Painted whole, its background covers what lies under it.
			p.under = append(p.under, opaqueBox{box, len(p.holes), bg.A == 255 && p.opacity >= 1})
		}
		// What it paints lands on an opaque background when all of it that
		// shows does.
		p.opaque = p.covered(box.Intersect(p.clip))
	}
	radii := st.radii()
	pr := p.pixelRadii(radii)
	if st.Shadow.Color.IsSet() && !st.Shadow.Inset {
		p.boxShadow(box, radii, pr, st.Shadow)
	}
	if st.Shadows != nil {
		for _, sh := range *st.Shadows {
			if !sh.Inset {
				p.boxShadow(box, radii, pr, sh)
			}
		}
	}
	// What an element clips meets its border at rounded corners, where
	// both are smoothed: painted over it there, it would thin the border.
	// The border goes over them instead.
	clips := st.clips()
	borderOver := clips && st.clipsBoth() && n.first != 0 && st.bordered() && st.Gradient == nil && st.BorderGradient == nil
	p.background(id, xe, box, radii, pr, st, !borderOver)
	if st.Shadow.Color.IsSet() && st.Shadow.Inset {
		p.insetShadow(box, radii, st.borderSides(), st.Shadow)
	}
	if st.Shadows != nil {
		for _, sh := range *st.Shadows {
			if sh.Inset {
				p.insetShadow(box, radii, st.borderSides(), sh)
			}
		}
	}
	if xe != nil && xe.more.draw != nil {
		p.at = id
		from, spilled := len(p.s.Ops), e.spilled()
		xe.more.draw(p, box)
		p.drawnInk(id, box, from, spilled, true)
	}
	if n.kind == kindText {
		l, t, _, _ := st.edges()
		p.text(id, box.X+l, box.Y+t)
	}
	if n.first == 0 {
		if xe != nil && xe.more.drawOver != nil {
			p.at = id
			from, spilled := len(p.s.Ops), e.spilled()
			xe.more.drawOver(p, box)
			p.drawnInk(id, box, from, spilled, xe.more.draw == nil)
		}
		if xe != nil && xe.more.rules != nil && xe.more.rules.debug {
			e.rules.debug(p, id, x, y)
		}
		p.focusRing(id, box, st)
		return false
	}
	ox, oy := x, y
	var inner Rect
	if clips {
		// Inside the border, as CSS clips to the padding box.
		var innerRadii [4]float32
		inner, innerRadii = box, radii
		if st.bordered() {
			w := p.borders(st.borderSides())
			s := p.scale
			t, r, b, l := w[0]/s, w[1]/s, w[2]/s, w[3]/s
			inner = Rect{box.X + l, box.Y + t, max(box.W-l-r, 0), max(box.H-t-b, 0)}
			// Each corner less the wider of its sides, as maskBox.
			for i, d := range [4]float32{max(t, l), max(t, r), max(b, r), max(b, l)} {
				innerRadii[i] = max(innerRadii[i]-d, 0)
			}
		}
		if !st.clipsBoth() {
			// Along one axis, as far as the other reaches, square.
			inner, innerRadii = st.clipTo(inner), [4]float32{}
		}
		p.pushClipRadii(inner, innerRadii)
	}
	outer, outerXF, outerStretch := p.clip, p.xf, p.stretch
	var sx, sy float32
	var stretchM scene.Affine
	stretching := false
	if clips {
		p.clip = p.clip.Intersect(st.clipTo(box))
		if xe := e.ext[id]; xe != nil {
			sx, sy = xe.scroll.scrollX+xe.scroll.overX, xe.scroll.scrollY+xe.scroll.overY
			if !p.xf.Set && p.scale > 0 {
				sx = round(sx*p.scale) / p.scale
				sy = round(sy*p.scale) / p.scale
			}
			ox -= sx
			oy -= sy
		}
		if e.touch != nil {
			// Android's stretch of content past its end.
			if m, ok := e.touch.stretch(id, box); ok {
				stretchM, stretching = m, true
			}
		}
	}
	if stretching {
		if e.touch.paintStretched(p, id, st, box, inner, ox, oy, sx, sy, stretchM, clips) {
			xe = e.ext[id]
		} else {
			p.xf = p.xf.Mul(stretchM.Pixels(p.scale))
			p.stretch = max(p.stretch, 1) * max(stretchM.A, stretchM.D)
			xe = p.paintKids(id, st, clips, ox, oy, box, childPrev, start, prevOK)
			kids = true
		}
	} else {
		xe = p.paintKids(id, st, clips, ox, oy, box, childPrev, start, prevOK)
		kids = true
	}
	p.clip, p.xf, p.stretch = outer, outerXF, outerStretch
	if clips {
		bars := float32(1)
		if e.touch != nil {
			// What fingers show of it, as a pull to refresh's indicator,
			// and its scroll indicators only while it moves.
			e.touch.paint(p, id, box)
			bars = e.touch.bars(id)
		}
		p.popClip()
		if xe := e.ext[id]; xe != nil && (bars > 0 || e.touch != nil && (e.barsShown(id, xe) || !e.lastTouch && e.barFlashAlpha(id) > 0)) {
			p.scrollbars(id, box, xe, bars)
		}
	}
	if borderOver {
		if bc := p.e.theme.Resolve(st.BorderColor); bc.A > 0 {
			p.fillStyled(box, p.pixelRadii(radii), style.Transparent, st, bc)
		}
	}
	if xe != nil && xe.more.drawOver != nil {
		p.at = id
		from, spilled := len(p.s.Ops), e.spilled()
		xe.more.drawOver(p, box)
		p.drawnInk(id, box, from, spilled, xe.more.draw == nil)
	}
	if xe != nil && xe.more.rules != nil && xe.more.rules.debug {
		e.rules.debug(p, id, x, y)
	}
	p.focusRing(id, box, st)
	return kids
}

// paintKids paints the children of id, which are at (ox, oy), and its
// dividers, and returns its nodeExt, which painting them may have made.
func (p *Painter) paintKids(id nodeID, st *cstyle, clips bool, ox, oy float32, box Rect, childPrev, start [3]int32, prevOK bool) *nodeExt {
	e := p.e
	n := e.n(id)
	xe := e.ext[id]
	// Children with a place of their own in the order siblings paint in
	// (ZIndex, Sticky) paint in it, groups flattened; what they painted
	// is where the parent's starts, unlike in tree order, so a change of
	// order paints them anew.
	zmode := e.zUsed && e.zOrdered(id)
	if was := xe != nil && xe.zmode; zmode != was {
		e.x(id).zmode = zmode
		prevOK = false
		xe = e.ext[id]
	}
	if zmode {
		e.settleGroups(id)
		base := e.zKids(id)
		for i := base; i < len(e.zBuf); i++ {
			p.child(e.zBuf[i], ox, oy, clips, childPrev, start, prevOK)
		}
		e.zBuf = e.zBuf[:base]
	} else if xe != nil && xe.more.flow != nil && xe.more.flow.valid && !p.copying && !noInkCull && finiteRect(p.clip) {
		fi := xe.more.flow
		visA, visB := p.flowVisible(fi, ox, oy)
		for i := visA; i < visB; i++ {
			p.child(fi.spans[i].id, ox, oy, clips, childPrev, start, prevOK)
		}
	} else {
		var pinned nodeID
		var pinnedY float32
		if xe != nil && xe.scroll.virt != nil && !p.xf.Set && p.scale > 0 {
			// A virtual container's rows paint where its offset, snapped
			// to whole device pixels as a scroll view's is, puts them:
			// one shift for all, so they keep their places beside each
			// other. The header pinned at the top does not scroll, and
			// while the next header pushes it up it moves with the rows
			// without dropping below the top of the view.
			var off float64
			if rows, ok := xe.scroll.virt.(pixelRows); ok {
				off = rows.pixelOffset()
			} else {
				off, _, _ = xe.scroll.virt.bar()
			}
			s := float64(p.scale)
			d := float32(off - math.Floor(off*s+0.5)/s)
			if pr, ok := xe.scroll.virt.(pinnedRow); ok {
				if cid, stuckY := pr.pinnedAt(); cid != 0 {
					pinned = cid
					if stuckY < 0 && stuckY+d < 0 {
						pinnedY = oy + d
					} else {
						pinnedY = oy - stuckY
					}
				}
			}
			oy += d
		}
		for c := n.first; c != 0; c = e.n(c).next {
			y := oy
			if c == pinned {
				y = pinnedY
			}
			p.child(c, ox, y, clips, childPrev, start, prevOK)
		}
	}
	if xe := e.ext[id]; xe != nil && xe.more.rules != nil {
		e.rules.dividers(p, id, box, st, xe.more.rules.dividers)
	}
	return e.ext[id]
}

// paintStretchLayer renders id's unstretched children into a temporary GPU
// layer once and composites that layer stretched by m on every frame of
// Android's overscroll stretch, matching Android's StretchEdgeEffect.
// Without it, the changing non-uniform scale invalidates every rounded clip
// mask inside the scroll view on every frame, forcing CPU rasterization and
// texture upload of all masks per frame.
func (p *Painter) paintStretchLayer(
	id nodeID, st *cstyle, box, inner Rect, ox, oy, sx, sy float32,
	m scene.Affine, sl *stretchLayer, clips bool,
) (inLayer bool) {
	e := p.e
	defer func() {
		if !inLayer && sl != nil && sl.drawn {
			sl.drawn = false
			sl.drop()
			e.forgetPaint(id)
		}
	}()
	if sl == nil || sl.apart || p.copying || p.xf.Set || p.opacity != 1 || !st.clipsBoth() || p.scale <= 0 {
		return false
	}
	s := p.scale
	x0 := float32(math.Floor(float64(inner.X * s)))
	y0 := float32(math.Floor(float64(inner.Y * s)))
	x1 := float32(math.Ceil(float64((inner.X + inner.W) * s)))
	y1 := float32(math.Ceil(float64((inner.Y + inner.H) * s)))
	w, h := int(x1-x0), int(y1-y0)
	if w <= 0 || h <= 0 || w > maxEffectLayer || h > maxEffectLayer {
		return false
	}
	n := e.n(id)
	atlases := [2]uint64{e.text.MaskAtlas.Generation(), e.text.ColorAtlas.Generation()}
	redraw := !sl.drawn || sl.fleeting || sl.img == nil || sl.atlases != atlases || sl.w != w || sl.h != h ||
		sl.x0 != x0 || sl.y0 != y0 || sl.scale != s || sl.sx != sx || sl.sy != sy || sl.theme != e.theme ||
		n.dirty&(dirtyPaint|dirtyPaint<<16) != 0
	if redraw {
		switch img := sl.img; {
		case img == nil:
			sl.img = scene.NewCanvas(layerSide(w), layerSide(h))
		case img.W < w || img.H < h || img.W-w >= 2*effectLayerStep || img.H-h >= 2*effectLayerStep:
			img.Resize(layerSide(w), layerSide(h))
		}
		ls := sl.img.Scene
		ls.Reset(sl.img.W, sl.img.H, scene.Color{})
		part := sl.img.W != w || sl.img.H != h
		if part {
			ls.Drawn = image.Pt(w, h)
		}
		ls.Scale = s
		ls.MaskAtlas, ls.ColorAtlas, ls.Text = p.s.MaskAtlas, p.s.ColorAtlas, p.s.Text
		uses := e.text.TransientUses()
		sp := &Painter{
			e:       e,
			s:       ls,
			prev:    ls,
			scale:   s,
			opacity: 1,
			clip:    Rect{W: float32(w) / s, H: float32(h) / s},
			copies:  p.copies,
		}
		kox, koy := ox-x0/s, oy-y0/s
		kbox := Rect{box.X - x0/s, box.Y - y0/s, box.W, box.H}
		if part {
			sp.Clip(sp.clip, 0, func() {
				sp.paintKids(id, st, clips, kox, koy, kbox, [3]int32{}, [3]int32{}, false)
			})
		} else {
			sp.paintKids(id, st, clips, kox, koy, kbox, [3]int32{}, [3]int32{}, false)
		}
		if hasLayerBlocker(ls) {
			sl.apart = true
			sl.drawn = false
			sl.drop()
			e.forgetPaint(id)
			return false
		}
		sl.fleeting = e.text.TransientUses() != uses
		sl.img.Changed()
		p.s.Canvases = append(p.s.Canvases, sl.img)
		sl.x0, sl.y0, sl.w, sl.h, sl.scale, sl.sx, sl.sy, sl.theme, sl.drawn = x0, y0, w, h, s, sx, sy, e.theme, true
		sl.atlases = [2]uint64{e.text.MaskAtlas.Generation(), e.text.ColorAtlas.Generation()}
		e.stats.Layers++
	}
	p.xf = m.Pixels(s)
	p.add(scene.Op{
		Kind:     scene.OpImage,
		Rect:     scene.Rect{X: x0, Y: y0, W: float32(w), H: float32(h)},
		ImageIdx: p.s.AddImage(sl.img),
		Src:      scene.Rect{W: float32(w), H: float32(h)},
	})
	return true
}

// child paints the child c of a node whose children are at (ox, oy),
// unless it clips them and c (with any shadow or blur) is out of view.
func (p *Painter) child(c nodeID, ox, oy float32, clips bool, childPrev, start [3]int32, prevOK bool) {
	e := p.e
	cn := e.n(c)
	if clips && cn.kind != kindGroup && !e.isSticky(c) {
		r := Rect{ox + cn.x, oy + cn.y, cn.w, cn.h}
		if st := e.paintStyle(c); st.Shadow.Color.IsSet() || st.Shadows != nil || st.Blur > 0 {
			m := e.reach(c, false) + 3*max(st.Blur, 0)
			r = Rect{r.X - m, r.Y - m, r.W + 2*m, r.H + 2*m}
		}
		// What reaches out of its box, as a row of a list no higher than
		// 0 showing what it holds, may show though its box does not.
		if p.clip.Intersect(r).Empty() && (cn.flags&(flagOverflows|flagPosed|flagMoving) == 0 || p.inkOutOfView(c, ox+cn.x, oy+cn.y)) {
			// Out of view: it paints when it comes into it.
			cn.painted = false
			p.culls++
			return
		}
	}
	p.node(c, ox, oy, childPrev, start, prevOK)
}

// ringOwner is a widget that paints the focus ring itself, as a text
// around its link with the focus.
type ringOwner interface{ ownRing() bool }

// focusRing rings the node with the focus, when the keyboard gave it, in a
// window drawn active, as AppKit rings that of the key window only, or
// whose :focus-visible the inspector forces.
func (p *Painter) focusRing(id nodeID, box Rect, st *cstyle) {
	e := p.e
	if (e.focused != id || !e.focusVisible || e.inactive) && !(inspectorBuilt && e.insp != nil && e.insp.forced(id)&stateFocusVisible != 0) ||
		e.n(id).flags&flagTextInput != 0 {
		return
	}
	if r, ok := e.ext[id].widgetOf().(ringOwner); ok && r.ownRing() {
		return // the text rings its link with the focus
	}
	if x := e.ext[id]; x != nil && x.more.ring != nil && x.more.ring.hide {
		return // the widget rings a part of itself (FocusRing(false))
	}
	p.ringAround(id, box, st.radii())
}

// sideBar is a virtual container whose rows may scroll sideways: barX
// returns where the view is among them, how wide they are and the view.
type sideBar interface {
	barX() (off, content, view float64)
}

// pinnedRow is a virtual container whose header pinned at the top paints
// without the container's scroll-snap shift while it sits at the top.
type pinnedRow interface {
	pinnedAt() (nodeID, float32)
}

// pixelRows is a virtual container that knows where its rows line up with
// the device pixels apart from what it estimates of those not measured.
type pixelRows interface {
	pixelOffset() float64
}

// add appends an op. (Not inlined: appending an Op is large to make in
// each caller.)
//
//go:noinline
func (p *Painter) add(op scene.Op) {
	p.s.Ops = append(p.s.Ops, op)
	p.added(&p.s.Ops[len(p.s.Ops)-1])
}

// newOp appends an op, zero, for its painter to fill in place and then
// end with added: as add, without copying it twice, for the ops every
// box paints.
func (p *Painter) newOp() *scene.Op {
	p.s.Ops = append(p.s.Ops, scene.Op{})
	return &p.s.Ops[len(p.s.Ops)-1]
}

// added poses and fades the op appended last as the painter does.
func (p *Painter) added(op *scene.Op) {
	if p.xf.Set {
		op.Transform = p.xf.Mul(op.Transform)
	}
	if p.opacity < 1 {
		if op.Opacity == 0 {
			op.Opacity = p.opacity
		} else {
			op.Opacity *= p.opacity
		}
	}
}

// snap converts a rectangle to device pixels, its edges on whole pixels.
func (p *Painter) snap(r Rect) scene.Rect {
	s := p.scale
	x0, y0 := round(r.X*s), round(r.Y*s)
	x1, y1 := round((r.X+r.W)*s), round((r.Y+r.H)*s)
	return scene.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// round rounds v to the nearest whole number, halves up, so that what
// moves by whole pixels rounds as it did where it was (Painter.copyMoved):
// math.Round's halves away from zero put an edge at -10.5 at -11, and at
// 112, not 111, 122 pixels lower. A thousandth of a pixel short of a half
// is a half: an offset of whole pixels in DIPs, as a layer's corner or a
// scroll offset, is not exact at a scale as 1.5, and what it moves would
// round down where it rounded up.
func round(v float32) float32 { return float32(math.Floor(float64(v) + 0.5 + 1e-3)) }

func (p *Painter) radii(r float32) [4]float32 {
	r *= p.scale
	return [4]float32{r, r, r, r}
}

func (p *Painter) fill(r Rect, radius float32, bg style.Color, bw float32, bc style.Color) {
	p.fillRadii(r, p.radii(radius), bg, bw, bc)
}

// fillRadii is fill with the corners' radii, in pixels.
func (p *Painter) fillRadii(r Rect, radii [4]float32, bg style.Color, bw float32, bc style.Color) {
	op := p.newOp()
	op.Kind, op.Rect, op.Radii, op.Continuous, op.Color = scene.OpFill, p.snap(r), radii, continuousCorners, sceneColor(bg)
	if bw > 0 && bc.A > 0 {
		b := p.borderWidth(bw)
		op.Border, op.BorderColor = [4]float32{b, b, b, b}, sceneColor(bc)
	} else {
		bc = style.Color{}
	}
	op.Wide = p.wide(bg, style.Color{}, bc)
	p.added(op)
}

// fillStyled is fillRadii with the border of the style st: its sides'
// widths and its BorderStyle.
func (p *Painter) fillStyled(r Rect, radii [4]float32, bg style.Color, st *cstyle, bc style.Color) {
	if st.Borders.IsSet() || st.BorderStyle == style.Dashed {
		op := scene.Op{Kind: scene.OpFill, Rect: p.snap(r), Radii: radii, Continuous: continuousCorners, Color: sceneColor(bg)}
		if w := p.borders(st.borderSides()); scene.HasBorder(w) && bc.A > 0 {
			op.Border, op.BorderColor, op.Dashed = w, sceneColor(bc), st.BorderStyle == style.Dashed
		} else {
			bc = style.Color{}
		}
		op.Wide = p.wide(bg, style.Color{}, bc)
		p.add(op)
		return
	}
	p.fillRadii(r, radii, bg, st.BorderWidth, bc)
}

// borderWidth is the width of a border bw DIPs wide, in whole pixels.
func (p *Painter) borderWidth(bw float32) float32 { return max(round(bw*p.scale), 1) }

// borders is borderWidth of each side's width; a side of none has none.
func (p *Painter) borders(w [4]float32) [4]float32 {
	for i, v := range w {
		if v > 0 {
			w[i] = p.borderWidth(v)
		} else {
			w[i] = 0
		}
	}
	return w
}

// pixelRadii returns radii in DIPs in pixels.
func (p *Painter) pixelRadii(r [4]float32) [4]float32 {
	s := p.scale
	return [4]float32{r[0] * s, r[1] * s, r[2] * s, r[3] * s}
}

// background paints the element's background, or a material in its
// place, and its border, with the corners' radii in DIPs. A gradient in
// either place paints through gradientBox, which only the gradients'
// methods reach: apps that make none do not link painting them.
func (p *Painter) background(id nodeID, xe *nodeExt, box Rect, radii, pr [4]float32, st *cstyle, withBorder bool) {
	if g := st.Gradient; g != nil || st.BorderGradient != nil {
		if g == nil {
			g = st.BorderGradient
		}
		g.paintBox(p, xe, box, radii, st)
		return
	}
	t := p.e.theme
	bc := t.shown(st.BorderColor)
	border := withBorder && st.bordered() && bc.A > 0
	if xe != nil && xe.more.material != nil {
		// The material in place of the background, under the border.
		xe.more.material.PaintMaterial(p, box, radii)
		if border {
			p.fillStyled(box, pr, style.Transparent, st, bc)
		}
		return
	}
	if bg := t.shown(st.Background); bg.A > 0 || border {
		if !border {
			bc = style.Color{}
		}
		p.fillStyled(box, pr, bg, st, bc)
	}
}

// gradientBox is background for a style with a Gradient or a
// BorderGradient. (A function, not a method, which the type descriptors
// of every app would list.)
func gradientBox(p *Painter, xe *nodeExt, box Rect, radii [4]float32, st *cstyle) {
	t := p.e.theme
	pr := p.pixelRadii(radii)
	bc := t.Resolve(st.BorderColor)
	border := st.bordered() && (bc.A > 0 || st.BorderGradient != nil)
	switch {
	case xe != nil && xe.more.material != nil:
		// The material in place of the background, under the border.
		xe.more.material.PaintMaterial(p, box, radii)
		if border {
			p.border(box, pr, st, bc)
		}
		return
	case st.Gradient != nil:
		bg := t.Resolve(st.Background)
		if _, stripes := st.Gradient.(Stripes); stripes && bg.A == 0 && !st.Gradient.shows(t) ||
			!stripes && !st.Gradient.shows(t) {
			break
		}
		op := scene.Op{Kind: scene.OpFill, Rect: p.snap(box), Radii: pr, Continuous: continuousCorners, Color: sceneColor(bg)}
		var wc style.Color
		if border && st.BorderGradient == nil {
			op.Border, op.BorderColor, op.Dashed = p.borders(st.borderSides()), sceneColor(bc), st.BorderStyle == style.Dashed
			wc, border = bc, false
		}
		c, c2 := st.Gradient.paintOp(p, &op)
		if _, ok := st.Gradient.(Stripes); ok {
			c2 = bg
		}
		op.Wide = p.wide(c, c2, wc)
		p.add(op)
		if border {
			p.border(box, pr, st, bc)
		}
		return
	}
	bg := t.Resolve(st.Background)
	if st.BorderGradient != nil {
		if bg.A > 0 {
			p.fillRadii(box, pr, bg, 0, style.Color{})
		}
		if border {
			p.border(box, pr, st, bc)
		}
		return
	}
	if bg.A > 0 || border {
		p.fillStyled(box, pr, bg, st, bc)
	}
}

// border paints the element's border alone, of its color or its
// BorderGradient, with the corners' radii in pixels.
func (p *Painter) border(box Rect, radii [4]float32, st *cstyle, bc style.Color) {
	if st.BorderGradient == nil {
		p.fillStyled(box, radii, style.Transparent, st, bc)
		return
	}
	op := scene.Op{Kind: scene.OpFill, Rect: p.snap(box), Radii: radii, Continuous: continuousCorners,
		Border: p.borders(st.borderSides()), Dashed: st.BorderStyle == style.Dashed}
	// The gradient paints it, times opaque white; Color, which two
	// colors' From would be, is the inside's: none.
	op.BorderPaint, op.BorderColor = true, scene.Color{R: 255, G: 255, B: 255, A: 255}
	g := st.BorderGradient
	if lg, ok := g.(LinearGradient); ok && len(lg.Stops) == 0 {
		// As stops.
		start, end := lg.Start, lg.End
		if start == 0 && end == 0 {
			end = 1
		}
		g = LinearGradient{Angle: lg.Angle, Oklab: lg.Oklab, Stops: []GradientStop{{lg.From, start}, {lg.To, end}}}
	}
	if _, ok := g.(Stripes); ok {
		return // stripes fill; a border takes gradients alone
	}
	g.paintOp(p, &op)
	op.Color = scene.Color{}
	p.add(op)
}

// Fill paints r in c, its corners rounded by radius.
func (p *Painter) Fill(r Rect, c style.Color, radius float32) {
	p.fill(r, radius, p.e.theme.Resolve(c), 0, style.Color{})
}

// Border paints the outline of r, width DIPs wide, inside its edges.
func (p *Painter) Border(r Rect, c style.Color, width, radius float32) {
	p.fill(r, radius, style.Transparent, width, p.e.theme.Resolve(c))
}

// Shadow paints the shadow r casts, as CSS's box-shadow: offset by x and
// y, blurred by blur and grown by spread DIPs, and only outside r, so that
// it does not show through what is drawn there.
func (p *Painter) Shadow(r Rect, radius, x, y, blur, spread float32, c style.Color) {
	rad := [4]float32{radius, radius, radius, radius}
	p.boxShadow(r, rad, p.pixelRadii(rad), style.BoxShadow{X: x, Y: y, Blur: blur, Spread: spread, Color: c})
}

// InsetShadow paints an inner shadow of r, as CSS's box-shadow: inset:
// offset by x and y, blurred by blur and grown inward by spread DIPs, and
// only inside r.
func (p *Painter) InsetShadow(r Rect, radius, x, y, blur, spread float32, c style.Color) {
	p.insetShadow(r, [4]float32{radius, radius, radius, radius}, [4]float32{}, style.BoxShadow{X: x, Y: y, Blur: blur, Spread: spread, Color: c, Inset: true})
}

// ShadowRadii paints the shadow of r with each corner rounded by its
// radius, from the top left clockwise, as Shadow paints that of one
// radius: the shadow of a box styled s.Radius(tl, tr, br, bl).
func (p *Painter) ShadowRadii(r Rect, radii [4]float32, x, y, blur, spread float32, c style.Color) {
	p.boxShadow(r, radii, p.pixelRadii(radii), style.BoxShadow{X: x, Y: y, Blur: blur, Spread: spread, Color: c})
}

// InsetShadowRadii paints an inner shadow of r with each corner rounded
// by its radius, from the top left clockwise, as InsetShadow paints that
// of one radius, within a border along its edges border DIPs wide (0 for
// none), as Border draws one: inside the border's inner edge and corners,
// as an element with that border and an inset shadow paints it.
func (p *Painter) InsetShadowRadii(r Rect, radii [4]float32, border, x, y, blur, spread float32, c style.Color) {
	p.insetShadow(r, radii, [4]float32{border, border, border, border}, style.BoxShadow{X: x, Y: y, Blur: blur, Spread: spread, Color: c, Inset: true})
}

// boxShadow paints the shadow sh of box, rounded by radii in DIPs,
// outside box, as CSS's box-shadow does.
func (p *Painter) boxShadow(box Rect, radii, pr [4]float32, sh style.BoxShadow) {
	c := p.e.theme.shown(sh.Color)
	if c.A == 0 || sh.Blur <= 0 && sh.Spread <= 0 && sh.X == 0 && sh.Y == 0 {
		return
	}
	r := Rect{box.X + sh.X - sh.Spread, box.Y + sh.Y - sh.Spread, box.W + 2*sh.Spread, box.H + 2*sh.Spread}
	grownPR := pr
	if sh.Spread != 0 {
		grown := radii
		for i := range grown {
			if grown[i] > 0 {
				grown[i] = max(grown[i]+sh.Spread, 0)
			}
		}
		grownPR = p.pixelRadii(grown)
	}
	op := p.newOp()
	op.Kind, op.Rect, op.Radii, op.Continuous = scene.OpShadow, p.snap(r), grownPR, continuousCorners
	op.Color, op.Wide, op.Blur = sceneColor(c), p.wide(c, style.Color{}, style.Color{}), max(sh.Blur, 0)*p.scale
	op.Cast, op.CastRadii = p.snap(box), pr
	p.added(op)
}

// insetShadow paints the inner shadow sh of box, rounded by radii in
// DIPs, inside its padding edge, within a border of sides bw DIPs wide,
// as CSS's box-shadow: inset does.
func (p *Painter) insetShadow(box Rect, radii [4]float32, bw [4]float32, sh style.BoxShadow) {
	c := p.e.theme.Resolve(sh.Color)
	if c.A == 0 {
		return
	}
	pad := p.snap(box)
	padRadii := scene.FitRadii(pad, p.pixelRadii(radii))
	if scene.HasBorder(bw) {
		pad, padRadii = scene.InnerRadii(pad, padRadii, p.borders(bw))
	}
	if pad.Empty() {
		return
	}
	// The hole the shadow leaves: the padding box offset and shrunk by
	// the spread.
	s := p.scale
	spread := sh.Spread * s
	hole := scene.Rect{X: pad.X + round(sh.X*s) + spread, Y: pad.Y + round(sh.Y*s) + spread, W: max(pad.W-2*spread, 0), H: max(pad.H-2*spread, 0)}
	holeRadii := padRadii
	for i := range holeRadii {
		if holeRadii[i] > 0 {
			holeRadii[i] = max(holeRadii[i]-spread, 0)
		}
	}
	p.add(scene.Op{Kind: scene.OpShadow, Inset: true, Rect: hole, Radii: holeRadii, Continuous: continuousCorners, Color: sceneColor(c),
		Wide: p.wide(c, style.Color{}, style.Color{}), Blur: max(sh.Blur, 0) * s, Cast: pad, CastRadii: padRadii})
}

// Line paints a horizontal or vertical line from (x0, y0) to (x1, y1).
func (p *Painter) Line(x0, y0, x1, y1, width float32, c style.Color) {
	r := Rect{min(x0, x1), min(y0, y1), abs32(x1 - x0), abs32(y1 - y0)}
	if r.W < r.H {
		r.X -= width / 2
		r.W = width
	} else {
		r.Y -= width / 2
		r.H = width
	}
	p.Fill(r, c, 0)
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func (p *Painter) pushClip(r Rect, radius float32) {
	p.pushClipRadii(r, [4]float32{radius, radius, radius, radius})
}

// pushClipRadii pushes a clip to r with corners of radii in DIPs.
func (p *Painter) pushClipRadii(r Rect, radii [4]float32) {
	p.add(scene.Op{Kind: scene.OpPushClip, Rect: p.snap(r), Radii: p.pixelRadii(radii), Continuous: continuousCorners})
}

// popClip pops the last clip pushed. (Not inlined: an Op is large to
// make in each caller.)
//
//go:noinline
func (p *Painter) popClip() { p.s.Ops = append(p.s.Ops, scene.Op{Kind: scene.OpPopClip}) }

// Clip paints what fn paints clipped to r.
func (p *Painter) Clip(r Rect, radius float32, fn func()) {
	p.pushClip(r, radius)
	fn()
	p.popClip()
}

// Theme returns the window's theme.
func (p *Painter) Theme() *Theme { return p.e.theme }

// text paints the text of a text node, from (x, y).
func (p *Painter) text(id nodeID, x, y float32) {
	e := p.e
	n := e.n(id)
	st := e.style(id)
	l, _, r, _ := st.edges()
	cw := max(n.w-l-r, 0)
	l2 := e.shape(id, cw)
	if tc := &e.tcache[id]; tc.ok && tc.tsGen == e.textStyleGen && tc.plain && !e.themed && e.motion == nil && e.ext[id] == nil {
		p.Text(l2, x, y, tc.color)
		return
	}
	// The style's color as it is now: a new TextColor repaints, and
	// shapes nothing again.
	outer := p.ts
	defer func() { p.ts = outer }()
	p.ts = e.textStyleOf(id)
	ts := &p.ts
	if ts.maxLines > 0 && !ts.noWrap && l2 != nil && l2.Width > cw+1e-3 {
		// A text cut to lines that a word wider than its box runs over
		// is clipped at the box's sides, as CSS's line-clamp clips what
		// overflows: with no room, it shows nothing.
		if cw <= 0 {
			return
		}
		const far = 1e6
		p.pushClip(Rect{x, -far, cw, 2 * far}, 0)
		p.paintText(id, l2, x, y, ts)
		p.popClip()
		return
	}
	p.paintText(id, l2, x, y, ts)
}

// paintText paints the text of a text node laid out as l2 at (x, y).
func (p *Painter) paintText(id nodeID, l2 *text.Layout, x, y float32, ts *textStyle) {
	e := p.e
	if cm, v, ok := e.contentMoving(id); ok && cm.paintText(p, id, v, l2, x, y, ts) {
		return
	}
	if xe := e.ext[id]; xe != nil {
		if tp, ok := xe.widget.(textPainter); ok {
			tp.paintText(p, l2, x, y, ts)
			return
		}
	}
	if e.marks != nil {
		e.marks.paint(p, id, l2, x, y, nil)
	}
	if !ts.plain() {
		p.styledText(l2, x, y, ts)
		return
	}
	p.Text(l2, x, y, ts.color)
	if ts.underline || ts.strike {
		p.decorate(l2, x, y, 0, len(l2.Runes), ts.color, ts.underline, ts.strike)
	}
}

// textPainter is the widget of a text that paints it itself: a RichText,
// or a text that can be selected.
type textPainter interface {
	paintText(p *Painter, l *text.Layout, x, y float32, ts *textStyle)
}

// Text paints a text laid out with ShapeText at (x, y), in c.
func (p *Painter) Text(l *TextLayout, x, y float32, c style.Color) { p.glyphs(l, x, y, c, nil) }

// glyphs paints the glyphs of l at (x, y) in c, or in the color colorAt
// gives the cluster of a glyph, when it gives one.
func (p *Painter) glyphs(l *text.Layout, x, y float32, c style.Color, colorAt func(cluster int) (style.Color, bool)) {
	if l == nil {
		return
	}
	c = p.e.theme.Resolve(c)
	if c.A == 0 && colorAt == nil {
		return
	}
	sys := p.e.text
	// Rasterized at the size a transform shows them at, if it scales
	// them.
	gs := p.glyphSpace(l, x, y)
	s := gs.scale
	shade := text.ShadeOf(c.R, c.G, c.B)
	start := int32(len(p.s.Glyphs))
	gc := sceneColor(c.Alpha(p.opacity))
	gw := p.wide(c.Alpha(p.opacity), style.Color{}, style.Color{})
	base, baseShade, baseWide := gc, shade, gw
	lcd := p.lcd()
	if len(l.Lines) > 0 {
		gs.settle(sys, (y+l.Lines[0].Baseline)*s+gs.dy)
	}
	if colorAt == nil {
		var culls int
		p.s.Glyphs, culls = sys.AppendGlyphs(p.s.Glyphs, l, x, y, s, gs.dx, gs.dy, p.clip.Y, p.clip.Y+p.clip.H, shade, lcd, gs.hint(), gc, gw)
		p.culls += culls
		if end := int32(len(p.s.Glyphs)); end > start {
			gs.op(p, start, end)
		}
		return
	}
	for li := range l.Lines {
		line := &l.Lines[li]
		if y+line.Y > p.clip.Y+p.clip.H || y+line.Y+line.Height < p.clip.Y {
			p.culls++
			continue
		}
		baseline := sys.Baseline((y+line.Baseline)*s + gs.dy)
		for _, g := range line.Glyphs {
			pen := (x+g.X)*s + gs.dx
			if g.Object {
				continue
			}
			if colorAt != nil {
				gc, shade, gw = base, baseShade, baseWide
				if sc, ok := colorAt(g.Cluster); ok {
					rc := p.e.theme.Resolve(sc)
					gc, shade = sceneColor(rc.Alpha(p.opacity)), text.ShadeOf(rc.R, rc.G, rc.B)
					gw = p.wide(rc.Alpha(p.opacity), style.Color{}, style.Color{})
				}
				if gc.A == 0 {
					continue
				}
			}
			gi := sys.Glyph(g.Font, g.ID, s, pen, shade, lcd, gs.hint())
			if !gi.OK {
				continue
			}
			gb := baseline
			if g.Y != line.Baseline {
				gb = sys.Baseline((y+g.Y)*s + gs.dy)
			}
			p.s.Glyphs = append(p.s.Glyphs, scene.Glyph{
				X: float32(math.Floor(float64(pen))) + gi.Left, Y: gb + gi.Top, W: float32(gi.W), H: float32(gi.H),
				U: gi.X, V: gi.Y, UW: gi.W, VH: gi.H,
				Color: gc, Wide: gw, Colored: gi.Colored, Subpixel: gi.Subpixel, Thin: gi.Thin,
			})
		}
	}
	if end := int32(len(p.s.Glyphs)); end > start {
		gs.op(p, start, end)
	}
}

// shapeStyle is the text style a text of st lays out in, in the family
// fam at size.
func shapeStyle(st cstyle, fam string, size float32) text.Style {
	lh, exact := st.LineHeight, false
	if st.FixedLineHeight > 0 {
		// Whatever fonts its runs fall back to (#2016).
		lh, exact = st.FixedLineHeight/size, true
	}
	return text.Style{Family: fam, Size: size, Weight: int(st.FontWeight), Italic: st.Italic, LineHeight: lh,
		ExactLineHeight: exact, LetterSpacing: st.LetterSpacing, Features: st.FontFeatures}
}

// shapeFont returns the font and size to shape text of st in: the theme's
// where st names none, and the system's size where the theme names none
// either, for shapeStyle to divide by.
func (e *engine) shapeFont(st cstyle) (fam string, size float32) {
	fam, size = st.Font, st.FontSize
	if fam == "" {
		fam = e.theme.Font
	}
	if size == 0 {
		size = e.theme.FontSize
	}
	if size == 0 {
		size = defaultFontSize()
	}
	return fam, size
}

// shapeParams returns the parameters of s laid out alone in st, as
// ShapeText lays it out at width: cut as a text of that style is, to its
// MaxLines (one for SingleLine) with its Ellipsis, kept on its lines by
// NoWrap.
func shapeParams(sys *text.System, s string, st cstyle, fam string, size, width float32) text.Params {
	p := text.Params{Text: s, Style: shapeStyle(st, fam, size), Width: width,
		NoWrap: st.NoWrap, MaxLines: st.MaxLines, Ellipsis: st.Ellipsis}
	if st.SingleLine {
		p.MaxLines = 1
	}
	if textBoxTrim(&p, st.TextBoxTrim, st.TextBoxEdge) {
		useTextBoxTrim(sys)
	}
	return p
}

// TextSystem returns the window's text system: the shared one, unless the
// window is a Tester's or a Recorder's, whose own keeps its shaping and
// its glyph atlases apart from the other windows'. What a widget shapes
// to paint with Painter.Text, as package editor's lines, it shapes in it,
// in the window's language.
func (c *Context) TextSystem() *text.System { return c.e.text }

// ShapeText lays text out in a style, wrapping at width (0 for none), to
// paint with Painter.Text: as a text of that style lays out, its letter
// spacing and font features with it, cut to its MaxLines or SingleLine
// with "…" (Layout.Truncated reports it).
func (c *Context) ShapeText(s string, attrs style.Attr, width float32) *TextLayout {
	e := c.e
	st := e.styles.resolveAttrs(attrs)
	fam, size := e.shapeFont(st)
	return e.text.Layout(shapeParams(e.text, s, st, fam, size, width))
}

// ShapeRichText lays spans out as a RichText of the window shows them,
// wrapping at width (0 for none): each span in the font its Style gives
// over attrs', and attrs in the theme's font and size where it names
// none. A table sizes its columns so, from what its cells show.
func (c *Context) ShapeRichText(spans []Span, attrs style.Attr, width float32) *TextLayout {
	return c.ShapeRichTextWith(spans, attrs, TextShape{Width: width})
}

// ShapeRichTextWith lays spans out as Context.ShapeRichText does, as shape
// says, as the function ShapeRichTextWith.
func (c *Context) ShapeRichTextWith(spans []Span, attrs style.Attr, shape TextShape) *TextLayout {
	e := c.e
	st := e.styles.resolveAttrs(attrs)
	fam, size := e.shapeFont(st)
	shape.trim, shape.edges = st.TextBoxTrim, st.TextBoxEdge
	return shapeRich(e.text, spans, shapeStyle(st, fam, size), shape)
}

// checkScene, with MYGO_CHECK_SCENE=1, verifies after incremental paints
// that no op or glyph index points past the scene's lists (sceneMisfit).
var checkScene = os.Getenv("MYGO_CHECK_SCENE") != ""

// misfitOnce logs the first scene sceneMisfit found, of a window's paints.
var misfitOnce sync.Once

// sceneMisfit tells what of s points past its lists: a glyph op's glyphs,
// an effect's index or glyphs, a gradient's stops, an image, a glyph
// transform, a wide color; "" when nothing does.
func sceneMisfit(s *scene.Scene) string {
	for i := range s.Ops {
		op := &s.Ops[i]
		if op.Kind == scene.OpGlyphs && (op.Start < 0 || op.Start > op.End || int(op.End) > len(s.Glyphs)) {
			return fmt.Sprintf("op %d of %d: glyphs %d-%d of %d", i, len(s.Ops), op.Start, op.End, len(s.Glyphs))
		}
		if op.Kind == scene.OpEffect {
			if op.Start < 0 || int(op.Start) >= len(s.Effects) {
				return fmt.Sprintf("op %d of %d: effect %d of %d", i, len(s.Ops), op.Start, len(s.Effects))
			}
			if g := s.Effects[op.Start].Glyphs; g != [2]int32{} && (g[0] < 0 || g[0] > g[1] || int(g[1]) > len(s.Glyphs)) {
				return fmt.Sprintf("op %d of %d: effect glyphs %d-%d of %d", i, len(s.Ops), g[0], g[1], len(s.Glyphs))
			}
		}
		if op.ImageIdx < 0 || int(op.ImageIdx) > len(s.Images) {
			return fmt.Sprintf("op %d of %d: image %d of %d", i, len(s.Ops), op.ImageIdx, len(s.Images))
		}
		if op.Stops != [2]int32{} && (op.Stops[0] < 0 || op.Stops[0] > op.Stops[1] || int(op.Stops[1]) > len(s.Stops)) {
			return fmt.Sprintf("op %d of %d: stops %d-%d of %d", i, len(s.Ops), op.Stops[0], op.Stops[1], len(s.Stops))
		}
		if op.Wide != 0 && int(op.Wide) > len(s.Wide) {
			return fmt.Sprintf("op %d of %d: wide colors %d of %d", i, len(s.Ops), op.Wide, len(s.Wide))
		}
	}
	for i := range s.Glyphs {
		g := &s.Glyphs[i]
		if g.TransformIdx < 0 || int(g.TransformIdx) > len(s.GlyphTransforms) {
			return fmt.Sprintf("glyph %d of %d: transform %d of %d", i, len(s.Glyphs), g.TransformIdx, len(s.GlyphTransforms))
		}
		if w := g.Wide; w != 0 && int(w) > len(s.Wide) {
			return fmt.Sprintf("glyph %d of %d: wide colors %d of %d", i, len(s.Glyphs), w, len(s.Wide))
		}
	}
	return ""
}
