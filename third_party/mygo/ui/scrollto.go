package ui

import (
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// Scrolling a container by the app, at once or smoothly.

// ScrollTo scrolls the element, a scroll container, to (x, y), within
// its content: at once, or, given an Animation, smoothly, in frames that
// only paint. The wheel, a finger or another ScrollTo takes over from a
// scroll on its way. While the desktop asks for less motion, it scrolls
// at once.
//
// A TextArea scrolls its text so, in the DIPs TrackLines reports, as the
// web's textarea.scrollTo does: the caret and the selection stay where
// they are, and the next paint clamps (x, y) to the text, laying out only
// the lines that come into view. Typing or moving the caret then brings
// it into view as usual. It scrolls sideways only with NoWrap.
//
//	view.ScrollTo(0, 0, ui.Smooth) // back to the top
func (el Element) ScrollTo(x, y float32, a ...Animation) {
	id := el.node()
	if id == 0 {
		return
	}
	el.c.e.scrollToAt(id, x, y, a)
}

// ScrollIntoViewOptions say how ScrollIntoView scrolls.
type ScrollIntoViewOptions struct {
	// Align is where the element lands in the containers around it:
	// Start at their top (sideways, their start: the right, right to
	// left), Center in their middle, End at their bottom (their end), and,
	// when zero, as little as shows it whole.
	Align style.Alignment
	// Animation, if set, scrolls smoothly, as ScrollTo does.
	Animation *Animation
	// NearestContainer scrolls only the innermost scroll container
	// around the element, as the web's container: "nearest" does, even
	// when that one has nothing to scroll or shows the element already:
	// a search panel reveals a match without moving the page around it.
	// The containers around it may still clip the element.
	NearestContainer bool
}

// ScrollIntoView scrolls the scroll containers around the element to
// show it, as o says, where its pose shows it. A container that snaps
// (ScrollSnap) lines up the place of the element, or of the element
// around it that marks one, in place of o.Align. An element not laid out
// yet, as one just made, scrolls into view once the next frame lays it
// out, as does one asked in an effect or a Watch: where it goes may
// change with the other effects of the same write.
func (el Element) ScrollIntoView(o ScrollIntoViewOptions) {
	id := el.node()
	if id == 0 {
		return
	}
	if o.Animation != nil {
		checkAnimation(*o.Animation) // panics now for invalid options
	}
	e := el.c.e
	layoutID := id
	if e.n(id).kind == kindRun && e.inline != nil {
		layoutID = e.paraOf(e.n(id).parent)
		if layoutID == 0 {
			return
		}
	}
	if e.n(e.root).dirty&(dirtyLayout|dirtyLayout<<16) == 0 && len(e.tightDirty) == 0 {
		e.realizeAncestors(layoutID)
	}
	// In a flush, the effects still to run, as a Show above the element
	// that the same write grows, have not changed the tree yet.
	if e.n(layoutID).dirty&dirtyLayout != 0 || e.n(e.root).dirty&(dirtyLayout|dirtyLayout<<16) != 0 || len(e.tightDirty) > 0 || reactive.Flushing() {
		// Where it goes is not known yet: once the frame laid it out.
		e.beforeLayout = append(e.beforeLayout, func() {
			if el.node() != 0 {
				e.realizeAncestors(layoutID)
				if e.n(layoutID).dirty&dirtyLayout == 0 {
					el.ScrollIntoView(o)
				}
			}
		})
		e.wake()
		return
	}
	r := e.shownBox(id)
	var a []Animation
	if o.Animation != nil {
		a = append(a, *o.Animation)
	}
	for p := e.n(id).parent; p != 0; p = e.n(p).parent {
		x := e.ext[p]
		if x == nil {
			continue
		}
		if v := virtualList(x); v != nil {
			// A list or a grid of rows it makes: it scrolls by its rows,
			// lined up and gliding as o says, and the containers around
			// it show it.
			box, k := e.shownScroll(p)
			if s, ok := x.scroll.virt.(sideRevealer); ok {
				s.revealX((r.X-box.X)/k, r.W/k)
			}
			if dy := intoView(r.Y, r.H, box.Y, box.H, o.Align) / k; dy != 0 {
				off, total, view := v.bar()
				ty := min(max(float32(off)+dy, 0), max(float32(total-view), 0))
				e.scrollTo(p, 0, ty, a)
				r.Y -= (ty - float32(off)) * k
			}
			if o.NearestContainer {
				return
			}
			continue
		}
		if x.scroll.contentH == 0 && x.scroll.contentW == 0 {
			continue
		}
		if x.scroll.virt != nil {
			box, k := e.shownScroll(p)
			x.scroll.virt.reveal((r.Y-box.Y)/k, r.H/k)
			if s, ok := x.scroll.virt.(sideRevealer); ok {
				s.revealX((r.X-box.X)/k, r.W/k)
			}
			return
		}
		box, k := e.shownScroll(p)
		ax := o.Align
		if e.rtlAt(p) {
			// Sideways, the start is at the right.
			switch ax {
			case style.Start:
				ax = style.End
			case style.End:
				ax = style.Start
			}
		}
		dx, dy := intoView(r.X, r.W, box.X, box.W, ax)/k, intoView(r.Y, r.H, box.Y, box.H, o.Align)/k
		snaps := e.snap != nil && x.scroll.snap != nil
		if dx == 0 && dy == 0 && !snaps {
			if o.NearestContainer {
				return
			}
			continue
		}
		tx := min(max(x.scroll.scrollX+dx, 0), max(x.scroll.contentW-e.n(p).w, 0))
		ty := min(max(x.scroll.scrollY+dy, 0), max(x.scroll.contentH-e.n(p).h, 0))
		if snaps {
			// A container that snaps lines up the place of what comes
			// into view.
			ox, oy := x.scroll.scrollX, x.scroll.scrollY
			if sx, sy, ok := e.snap.reveal(p, id, tx, ty, a); ok {
				r.X -= (sx - ox) * k
				r.Y -= (sy - oy) * k
				if o.NearestContainer {
					return
				}
				continue
			}
			if dx == 0 && dy == 0 {
				if o.NearestContainer {
					return
				}
				continue
			}
		}
		dx, dy = tx-x.scroll.scrollX, ty-x.scroll.scrollY
		e.scrollTo(p, tx, ty, a)
		r.X -= dx * k
		r.Y -= dy * k
		if o.NearestContainer {
			return
		}
	}
}

// intoView returns how far a container at at, size long, scrolls to show
// what is at r, n long, aligned as a says.
func intoView(r, n, at, size float32, a style.Alignment) float32 {
	switch a {
	case style.Start:
		return r - at
	case style.Center:
		return r + n/2 - at - size/2
	case style.End:
		return r + n - at - size
	}
	switch {
	case r < at:
		return r - at
	case r+n > at+size:
		return min(r+n-at-size, r-at)
	}
	return 0
}

// shownScroll returns the box scroll container p shows in, in window
// DIPs, and how much larger its poses show what it scrolls by: a dialog
// sliding or growing in moves what it scrolls along with it. What goes on
// under the top or bottom inset, as under a bar or the keyboard, is out
// of view there, and not in the box.
func (e *engine) shownScroll(p nodeID) (Rect, float32) {
	box, k := e.shownBox(p), float32(1)
	if lay := e.absRect(p); lay.H > 0 && box.H > 0 {
		k = box.H / lay.H
	}
	if x := e.ext[p]; x != nil {
		box.Y += x.scroll.underTop * k
		box.H = max(box.H-(x.scroll.under+x.scroll.underTop)*k, 0)
	}
	return box, k
}

// shownBox returns the box id shows in, in window DIPs: where the layout
// put it, as the poses of it and its ancestors move it.
func (e *engine) shownBox(id nodeID) Rect { return e.posedRect(id, e.absRect(id)) }

// posedRect returns r, a rectangle of the window where the layout put
// what id paints, where the poses of id and its ancestors show it: the
// box bounding it. A caret or a range of a posed text shows there.
func (e *engine) posedRect(id nodeID, r Rect) Rect {
	for a := id; a != 0; a = e.n(a).parent {
		if e.n(a).flags&(flagPosed|flagMoving) == 0 || e.n(a).kind == kindGroup {
			continue
		}
		if m, ok := e.matrixOf(a, e.absRect(a)); ok {
			b := m.Bounds(rectScene(r))
			r = Rect{b.X, b.Y, b.W, b.H}
		}
		if e.n(a).lifted {
			break // flying, out of the poses around it
		}
	}
	return r
}

// scrollTo scrolls id to (x, y): at once, or as a says.
func (e *engine) scrollTo(id nodeID, x, y float32, a []Animation) {
	xe := e.x(id)
	ox, oy := e.scrollOffset(xe)
	// The app takes over from the notches of a wheel on their way, and
	// from snapping.
	e.stopWheel(id)
	if e.snap != nil {
		e.snap.halt(id)
	}
	if len(a) == 0 || e.reduceMotion || e.instant {
		e.stopScroll(id)
		e.scrollStep(id, xe, x-ox, y-oy)
		return
	}
	if e.motion == nil {
		e.motion = motionCode{}
	}
	m := e.motionOf(id)
	now := e.clock()
	t := m.tracks[propScroll]
	if t == nil {
		t = &track{}
		t.jump([]float64{float64(ox), float64(oy)}, now)
		m.tracks[propScroll] = t
	}
	t.to([]float64{float64(x), float64(y)}, a[0], now)
	e.startMoving(id, m)
}

// scrollToAt scrolls id to (x, y) as the app asked, as scrollTo does,
// but a virtual list at once goes to y as the heights known put it,
// rather than stepping there from the rows it shows: the rows it would
// pass, measured on the way, would take up the step short of y.
func (e *engine) scrollToAt(id nodeID, x, y float32, a []Animation) {
	xe := e.x(id)
	if j, ok := xe.scroll.virt.(interface{ jumpTo(y float64) }); ok && virtualList(xe) != nil && (len(a) == 0 || e.reduceMotion || e.instant) {
		e.stopWheel(id)
		e.stopScroll(id)
		j.jumpTo(float64(y))
		return
	}
	e.scrollTo(id, x, y, a)
}

// virtualList returns the virtual list (List, GridView) xe is, whose
// rows scroll by its wheel rather than by the node's offset: nil for
// other containers, a Placer's included.
func virtualList(xe *nodeExt) virtualLayout {
	if xe.scroll.virt == nil || xe.scroll.onScroll == nil {
		return nil
	}
	if _, ok := xe.scroll.virt.(*placer); ok {
		return nil
	}
	return xe.scroll.virt
}

// scrollOffset returns how far xe scrolls its content: a virtual list's
// rows as far down as its view shows them.
func (e *engine) scrollOffset(xe *nodeExt) (x, y float32) {
	if o, ok := xe.widget.(ownScroller); ok {
		return o.ownScroll()
	}
	if v := virtualList(xe); v != nil {
		if g, ok := v.(interface{ glideOffset() (float64, bool) }); ok {
			if off, active := g.glideOffset(); active {
				return 0, float32(off)
			}
		}
		off, _, _ := v.bar()
		return 0, float32(off)
	}
	return xe.scroll.scrollX, xe.scroll.scrollY
}

// ownScroller is a widget that scrolls what it shows itself, as a text
// area its text (textEdit), which ScrollTo scrolls through it.
type ownScroller interface {
	ownScroll() (x, y float32)
	ownScrollTo(x, y float32)
}

// scrollStep scrolls id by (dx, dy) on the way of a ScrollTo: a virtual
// list by its wheel, down only.
func (e *engine) scrollStep(id nodeID, xe *nodeExt, dx, dy float32) {
	if o, ok := xe.widget.(ownScroller); ok {
		x, y := o.ownScroll()
		o.ownScrollTo(x+dx, y+dy)
		return
	}
	if virtualList(xe) != nil {
		if g, ok := xe.scroll.virt.(interface{ scrollFor(dy float32) }); ok && dy != 0 {
			g.scrollFor(dy)
		}
		return
	}
	e.scrollBy(id, dx, dy)
}

// cancelQueuedScroll lets input take over without interrupting a snap
// glide that the next notch builds on.
func (e *engine) cancelQueuedScroll(id nodeID) {
	if !e.inFrame && e.tracks != nil && id != 0 {
		e.tracks.cancelAnimation(id)
	}
}

// stopScroll lets input take over from both an active scroll and an
// animated ScrollTo waiting for the next layout.
func (e *engine) stopScroll(id nodeID) {
	e.cancelQueuedScroll(id)
	if e.n(id).flags&flagMoving == 0 {
		return
	}
	if m := e.ext[id].more.motion; m != nil {
		m.tracks[propScroll] = nil
	}
}

// rectScene returns r as a scene's rectangle.
func rectScene(r Rect) scene.Rect { return scene.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H} }

// FollowEnd keeps the end of the element, a scroll container, in view as
// what it holds grows or the container shrinks, while it shows its end,
// as a chat or a log does: in the frame that grows it, with no frame
// showing the content moved. It starts at its end; scrolling away from the
// end stops following it, and scrolling back to it follows again. A List
// does so with ListElement.FollowEnd.
//
//	ui.ScrollView().FollowEnd().Children(lines)
func (el Element) FollowEnd() Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		x := e.x(id)
		if !x.scroll.followEnd {
			x.scrollOf().followEnd, x.scrollOf().endY = true, 0
			e.mark(id, dirtyLayout|dirtyPaint)
		}
	}
	return el
}
