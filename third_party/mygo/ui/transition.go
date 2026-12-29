package ui

import (
	"slices"
	"time"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/scene"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// Transition animates the changes of an element's style: when its
// resolved style changes, as a binding sets another, a state (Hover,
// Pressed, Focused, Disabled, Checked) comes or goes, or the theme
// changes, the properties it names go from what they showed to their new
// values as its Animation says, Smooth's spring when it is zero. A
// running transition paints, and lays out only for Size, but never runs a
// binding or a component, and the window draws frames only while one
// moves.
//
//	button := s.Of(
//		s.Background(s.Palette.Surface),
//		s.Hover(s.Background(s.Palette.SurfaceHover), s.Y(-1)),
//		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
//	)
//
// With none of its properties set, it animates every one that paints:
// Colors (background, border and text colors), Opacity, Radius (and
// Corners), Shadow (and Shadows), ClipInset and Pose. Position glides the element from where it was in its parent
// to where the layout puts it, as rows of a For moving; Size resizes it,
// its content laid out at each size on the way. Neither animates unless
// named, and changes that resizing the window makes do not animate.
//
// An element's Enter style is where it comes from as it appears, in a
// parent that was there in the frame before (so that a page or a dialog
// showing all at once does not animate every element in it), and its Exit
// style where it goes as it leaves: removed by a Show, a For or a
// Dynamic, or with an overlay closing, it stays where it was, taking no
// room, no input and no focus and read by no assistive technology, until
// it got there.
//
// While the desktop asks for less motion, the Pose, Position and Size
// change at once; colors, opacity, radius and shadows still change
// smoothly, so that an Enter or Exit that fades still fades, in place.
type Transition struct {
	Animation Animation
	// What animates.
	Colors, Opacity, Radius, Shadow, Pose bool
	Position, Size                        bool
	// Width and Height, in place of Size, animate the element's width or
	// its height alone, as CSS's transition-property names one of them:
	// the other follows the layout at once, as a panel springing open
	// while the split view holding it is dragged taller.
	Width, Height bool
	// ClipInset animates s.ClipInset, as a wipe revealing the
	// element: between insets both in DIPs or both in percent, or to or
	// from none.
	ClipInset bool

	// ExitDuration and ExitEase time the Exit otherwise than the other
	// changes, as a popup coming in over 150 ms and going over 100, as
	// CSS's transition-duration differs between states: set alone,
	// ExitDuration keeps the Animation's Ease, and ExitEase its Duration,
	// either making a spring's exit a curve about as long as the spring.
	// A negative ExitDuration has the element leave at once.
	ExitDuration time.Duration
	ExitEase     Easing
	// ExitDelay is how long the Exit waits before it goes: zero keeps
	// the Animation's Delay, as the other changes wait, a negative one
	// does not wait, so that rows coming in one after another go all at
	// once.
	ExitDelay time.Duration
	// AfterExits holds an element appearing while siblings of it leave:
	// it takes its place in the layout unseen, and comes in with its
	// Enter once they are gone, so that its parent shows one at a time,
	// as a panel finishing leaving before the next appears.
	AfterExits bool
	// Flip, for the panel of an overlay attached to an element (AttachTo,
	// Popover, a menu), mirrors the X and XPercent of its Enter and Exit
	// poses where the layout put it on the other side of its anchor from
	// the one asked for (left and right), and their Y and YPercent the
	// other way (above and below), from the frame it appears: a menu asked
	// below its button, coming down from Y: -8, comes up from 8 where it
	// opens above it, and goes as it came.
	Flip bool
	// Match gives the element an identity it shares with another, as a
	// photo's thumbnail in a grid and the photo in its detail view: an
	// element with a Match appearing where one with an equal Match
	// showed in the frame before comes from there, from its box and in
	// its look, even from another parent, as SwiftUI's
	// matchedGeometryEffect does. Use a type of your own for it, so that
	// it is no other's.
	Match any
	// Fly fades the element of a Match in over the one it came from, if
	// that one flies too, which goes with it, fading out: as Keynote's
	// Magic Move and Flutter's Hero.
	Fly bool
	// ScaleContent shows a change of size, as a Match's or Size's, by
	// scaling the element laid out once at its size, rather than laying
	// its content out at each size on the way: its text keeps its lines.
	ScaleContent bool
}

// TransitionValue is what Animate takes: a *Transition. It is
// an interface so that apps whose styles have no transition do not link
// the code that animates: it comes with the first *Transition an app
// makes.
type TransitionValue interface {
	motion() motionEngine
}

func (t *Transition) motion() motionEngine { return motionCode{} }

// transitionOf returns the transition of s, nil for none.
func transitionOf(s *cstyle) *Transition {
	t, _ := s.Transition.(*Transition)
	return t
}

// motionEngine is the code that animates, which the engine reaches only
// through this interface, made by a *Transition or a ContentTransition:
// apps with neither do not link it ("Apps pay only for what they use" in
// AGENTS.md).
type motionEngine interface {
	// restyled animates what the change of id's style from a to b
	// changed.
	restyled(e *engine, id nodeID, a, b *cstyle)
	// tick moves the tracks to now, before a frame lays out and paints.
	tick(e *engine, now time.Time)
	// theme animates the colors of the theme old to the window's.
	theme(e *engine, old *Theme)
	// glide moves id, which the layout moved by (-dx, -dy), from where it
	// showed; sized returns the size it shows as the layout gives it w×h.
	glide(e *engine, id nodeID, dx, dy float32)
	// slide is glide as a says, whatever id's transition.
	slide(e *engine, id nodeID, dx, dy float32, a Animation)
	sized(e *engine, id nodeID, w, h float32) (float32, float32)
	// leave takes id out of the view, after its Exit; leaveLayer the
	// nodes of l, closing, and reports whether some stay as they do.
	leave(e *engine, id nodeID) bool
	leaveLayer(e *engine, l *layer) bool
	// fadeWith returns a style fading in and out as one with s comes and
	// goes, if it does.
	fadeWith(s *cstyle) (style.Attr, bool)
	// revive brings back id, leaving: a row whose key came back.
	revive(e *engine, id nodeID)
	// placed mirrors the Enter of the panel of l, laid out for the first
	// time, where the layout flipped it (Transition.Flip).
	placed(e *engine, l *layer)
	// matrix is matrixOf for id, which has a motion state: moved by its
	// Draggable and its Position track, scaled by its Size track.
	matrix(e *engine, id nodeID, r Rect) (scene.Affine, bool)
}

// motionCode is the motionEngine.
type motionCode struct{}

func (motionCode) restyled(e *engine, id nodeID, a, b *cstyle) { e.transition(id, a, b) }
func (motionCode) tick(e *engine, now time.Time)               { e.tick(now) }
func (motionCode) theme(e *engine, old *Theme)                 { e.themeTransition(old) }
func (motionCode) glide(e *engine, id nodeID, dx, dy float32)  { e.glide(id, dx, dy) }
func (motionCode) slide(e *engine, id nodeID, dx, dy float32, a Animation) {
	e.slide(id, dx, dy, a)
}
func (motionCode) sized(e *engine, id nodeID, w, h float32) (float32, float32) {
	return e.sized(id, w, h)
}
func (motionCode) leave(e *engine, id nodeID) bool     { return e.leave(id) }
func (motionCode) leaveLayer(e *engine, l *layer) bool { return e.leaveLayer(l) }

func (motionCode) revive(e *engine, id nodeID) { e.revive(id) }
func (motionCode) placed(e *engine, l *layer)  { e.flipEnter(l) }

func (motionCode) matrix(e *engine, id nodeID, r Rect) (scene.Affine, bool) {
	return e.movingMatrix(id, r)
}

func (motionCode) fadeWith(s *cstyle) (style.Attr, bool) {
	tr := transitionOf(s)
	if tr == nil || s.Enter == nil && s.Exit == nil {
		return style.Attr{}, false
	}
	fade := style.Opacity(0)
	return style.Of(Animate(&Transition{Opacity: true, Animation: tr.Animation}), style.Enter(fade), style.Exit(fade)), true
}

// The properties a transition animates, each a track of the node.
const (
	propBackground = iota
	propBorder
	propText
	propOpacity
	propRadius
	propShadow
	// propShadows is how far the list of Shadows is from what it showed
	// to its own, from 0 to 1 (motionState.shadows), propClip the
	// ClipInset.
	propShadows
	propClip
	propPose
	// propTransforms is how far the list of Transforms is from what it
	// showed to its own, from 0 to 1 (motionState.transforms).
	propTransforms
	// propBlur is s.Blur, propCollapse how much of its room an
	// element takes as it collapses (s.Collapse).
	propBlur
	propCollapse
	propPosition
	propSize
	// propDrag is where a Draggable element goes to rest, propScroll
	// where a container scrolls to (ScrollTo).
	propDrag
	propScroll
	// propContent goes from 0 to 1 as a ContentTransition's content
	// changes.
	propContent
	propCount
)

// props returns the properties t animates, a bit each.
func (t *Transition) props() uint16 {
	var p uint16
	if t.Colors {
		p |= 1<<propBackground | 1<<propBorder | 1<<propText
	}
	if t.Opacity {
		p |= 1 << propOpacity
	}
	if t.Radius {
		p |= 1 << propRadius
	}
	if t.Shadow {
		p |= 1<<propShadow | 1<<propShadows
	}
	if t.ClipInset {
		p |= 1 << propClip
	}
	if t.Pose {
		p |= 1<<propPose | 1<<propTransforms
	}
	if p == 0 && !t.Position && !t.Size && !t.Width && !t.Height {
		p = 1<<propBackground | 1<<propBorder | 1<<propText | 1<<propOpacity | 1<<propRadius | 1<<propShadow | 1<<propShadows | 1<<propClip | 1<<propPose | 1<<propTransforms
	}
	if t.Position {
		p |= 1 << propPosition
	}
	if t.Size || t.Width || t.Height {
		p |= 1 << propSize
	}
	// What only an Enter, an Exit or a change of the app's says moves.
	return p | 1<<propBlur | 1<<propCollapse
}

// moves reports whether a property moves things, which the desktop asking
// for less motion changes at once.
func moves(prop int) bool {
	return prop == propPose || prop == propTransforms || prop == propPosition || prop == propSize || prop == propCollapse
}

// motionState is what a node shows while its tracks move.
type motionState struct {
	// A field of no size that cannot be compared keeps the compiler from
	// making an equality function for the type, comparing each field of
	// its styles, which every app would link through nodeExt's type,
	// though nothing compares motion states.
	_      [0]func()
	tracks [propCount]*track
	// style is what the node paints: its resolved style, with the values
	// of the tracks in place of what they animate.
	style cstyle
	// dx, dy is how far a Position track has the node from its place,
	// w, h the size a Size track gives it.
	dx, dy, w, h float32
	// collapse is how much of its room along its parent's direction a
	// Collapse track has the node take, from 0 to 1, and cw, ch the part
	// of its box that then shows, as last laid out.
	collapse, cw, ch float32
	// sizedAt is the time of the frame its Size track came to rest in.
	sizedAt time.Time
	// held says the node waits, unseen, for its siblings to leave before
	// it comes in (Transition.AfterExits), from from.
	held bool
	from cstyle
	// blur is the layer the node renders into to show blurred: an
	// *effectState, whose type apps without effects lack.
	blur any
	// clipPercent says the ClipInset a propClip track comes from, going
	// to none, is in percent.
	clipPercent bool
	// match is the node's Match, as it last showed (match.go): a
	// *matchState, whose type apps without a Match lack.
	match any
	// drag is where the node's Draggable (draggable.go) has it from its
	// place, nil for none: the offset of its *dragState, whose type apps
	// without Draggable lack.
	drag *dragOffset
	// shadows are the Shadows a propShadows track goes between, their
	// colors resolved, and what it shows.
	shadows *shadowMix
	// transforms are the Transforms a propTransforms track goes between,
	// and what it shows.
	transforms *transformMix
	// live is the node's paint-time Pose and Opacity (live.go), which go
	// over what it shows, nil for none.
	live *liveValues
}

// shadowMix is a list of shadows on its way to another.
type shadowMix struct {
	from, to, shown []style.BoxShadow
}

// movingRef is a node whose tracks move.
type movingRef struct {
	id  nodeID
	gen uint32
}

// paintStyle returns the style id paints: its resolved style, or what its
// tracks show of it while they move, or with its paint-time values
// (live.go).
func (e *engine) paintStyle(id nodeID) *cstyle {
	if id == e.looked && id != 0 {
		return e.look
	}
	if n := e.n(id); n.flags&flagMoving != 0 || n.live {
		return &e.ext[id].more.motion.style
	}
	return e.style(id)
}

// matrixOf returns the pose of id, whose box in the window is r, and
// whether it has one: its style's Pose, and, through the motion engine,
// where a Draggable or a Position track has it and a Size track scales it.
func (e *engine) matrixOf(id nodeID, r Rect) (scene.Affine, bool) {
	if e.motion != nil && e.n(id).flags&(flagPosed|flagMoving) != 0 {
		if x := e.ext[id]; x != nil && x.more.motion != nil {
			return e.motion.matrix(e, id, r)
		}
	}
	st := e.paintStyle(id)
	if !st.posed() {
		return scene.Affine{}, false
	}
	return e.poseOf(id, st, r, 0, 0)
}

// movingMatrix is matrixOf for id, which has a motion state.
func (e *engine) movingMatrix(id nodeID, r Rect) (scene.Affine, bool) {
	n := e.n(id)
	m := e.ext[id].more.motion
	if ms, _ := m.match.(*matchState); ms != nil && ms.lead != nil && n.flags&flagMoving != 0 && e.alive(ms.leadRef.id, ms.leadRef.gen) {
		return e.followMatrix(id, ms, r)
	}
	st := e.paintStyle(id)
	var dx, dy float32
	var scaled bool
	if n.flags&flagPosed != 0 && m.drag != nil {
		dx, dy = m.drag.x, m.drag.y
	}
	if n.flags&flagMoving != 0 {
		dx, dy = dx+m.dx, dy+m.dy
		if t := m.tracks[propSize]; t != nil && n.w > 0 && n.h > 0 && (m.w != n.w || m.h != n.h) {
			if tr := transitionOf(e.style(id)); tr != nil && tr.ScaleContent {
				scaled = true
			} else if m.match != nil && e.leaves(id) {
				// Flying on in what leaves around it, which lays out no
				// more: scaled to the size it shows.
				scaled = true
			}
		}
	}
	if !st.posed() && dx == 0 && dy == 0 && !scaled {
		return scene.Affine{}, false
	}
	a, ok := e.poseOf(id, st, r, dx, dy)
	if scaled {
		// Its size shown by scaling it from its corner.
		s := scene.Translation(r.X, r.Y).Mul(scene.Scaling(m.w/r.W, m.h/r.H)).Mul(scene.Translation(-r.X, -r.Y))
		if ok {
			a = a.Mul(s)
		} else {
			a, ok = s, true
		}
	}
	return a, ok
}

// poseOf returns the pose of st, of id whose box in the window is r,
// moved by (dx, dy) more, as poseMatrix does, after its Transforms.
func (e *engine) poseOf(id nodeID, st *cstyle, r Rect, dx, dy float32) (scene.Affine, bool) {
	m, ok := e.pose(id, &st.Pose, r, dx, dy)
	if st.Transforms == nil {
		return m, ok
	}
	if tc := transformsLinked.Load(); tc != nil {
		if l, has := tc.matrix(st, r); has {
			if ok {
				return m.Mul(l), true
			}
			return l, true
		}
	}
	return m, ok
}

// pose returns pose, of id whose box in the window is r, moved by
// (dx, dy) more, as poseMatrix does.
func (e *engine) pose(id nodeID, pose *style.Transform, r Rect, dx, dy float32) (scene.Affine, bool) {
	if e.n(id).parent == 0 && id != e.root && (pose.Scale != 0 && pose.Scale != 1 || pose.Rotate != 0) {
		// The panel of an attached layer grows from its anchor
		// (AttachedPlacement), unless its style says otherwise.
		_, okX := pose.OriginX.Value()
		_, okY := pose.OriginY.Value()
		if fx, fy, ok := e.attachedOrigin(id, r); ok && !okX && !okY {
			p := *pose
			p.OriginX, p.OriginY = style.Frac(fx), style.Frac(fy)
			pose = &p
		}
	}
	return poseMatrix(pose, r, dx, dy)
}

// unpose maps p, a point of the window, to where it is under the poses of
// id and its ancestors: in the boxes the layout gave them.
func (e *engine) unpose(id nodeID, p Point) Point {
	p, _ = e.unposed(id, p)
	return p
}

// unposed is unpose, and whether every pose on the way has an inverse:
// a pose that collapses its element, as a scale of 0 does, shows nothing
// a point could be under.
func (e *engine) unposed(id nodeID, p Point) (Point, bool) {
	ok := true
	var chain [32]nodeID
	k := 0
	for a := id; a != 0 && k < len(chain); a = e.n(a).parent {
		if e.n(a).kind != kindGroup {
			chain[k] = a
			k++
		}
		if e.n(a).lifted {
			break // flying, out of the poses around it
		}
	}
	for i := k - 1; i >= 0; i-- {
		a := chain[i]
		m, posed := e.matrixOf(a, e.absRect(a))
		if !posed {
			continue
		}
		if inv, has := m.Inverse(); has {
			p.X, p.Y = inv.Point(p.X, p.Y)
		} else {
			ok = false
		}
	}
	return p, ok
}

// values returns what a style shows of a property, as numbers a track
// moves: colors premultiplied, from 0 to 1, in the theme.
func (e *engine) values(prop int, s *cstyle, buf *[maxChannels]float64, oklab bool) []float64 {
	color := func(c style.Color, out []float64) {
		premultiplied(e.theme.Resolve(c), out, oklab)
	}
	switch prop {
	case propBackground:
		color(s.Background, buf[:4])
		return buf[:4]
	case propBorder:
		color(s.BorderColor, buf[:4])
		return buf[:4]
	case propText:
		color(s.TextColor, buf[:4])
		return buf[:4]
	case propOpacity:
		buf[0] = 1
		if o, ok := s.Opacity.Value(); ok {
			buf[0] = float64(o)
		}
		return buf[:1]
	case propRadius:
		for i, r := range s.radii() {
			buf[i] = float64(r)
		}
		return buf[:4]
	case propClip:
		ci := s.ClipInset
		buf[0], buf[1], buf[2], buf[3], buf[4] = float64(ci.Top), float64(ci.Right), float64(ci.Bottom), float64(ci.Left), float64(ci.Radius)
		return buf[:5]
	case propBlur:
		buf[0] = float64(s.Blur)
		return buf[:1]
	case propCollapse:
		buf[0] = 1
		if s.Collapse {
			buf[0] = 0
		}
		return buf[:1]
	case propShadow:
		sh := s.Shadow
		buf[0], buf[1], buf[2], buf[3] = float64(sh.X), float64(sh.Y), float64(sh.Blur), float64(sh.Spread)
		color(sh.Color, buf[4:8])
		return buf[:8]
	case propPose:
		p := s.Pose
		sc := p.Scale
		if sc == 0 {
			sc = 1
		}
		one := func(v float32) float64 {
			if v == 0 {
				return 1
			}
			return float64(v)
		}
		buf[0], buf[1], buf[2], buf[3], buf[4], buf[5] = float64(p.X), float64(p.Y), float64(p.XPercent), float64(p.YPercent), float64(sc), float64(p.Rotate)
		buf[6], buf[7], buf[8], buf[9] = one(p.ScaleX), one(p.ScaleY), float64(p.SkewX), float64(p.SkewY)
		buf[10], buf[11], buf[12], buf[13] = float64(p.RotateX), float64(p.RotateY), float64(p.Z), float64(p.Perspective)
		return buf[:14]
	}
	return buf[:0]
}

// colorOf returns the color of premultiplied channels, in Oklab with
// oklab.
func colorOf(v []float64, oklab bool) style.Color {
	a := v[3]
	if a <= 0 {
		return style.Transparent
	}
	r, g, b := v[0]/a, v[1]/a, v[2]/a
	if oklab {
		r, g, b = fromOklab(r, g, b)
	}
	ch := func(x float64) uint8 { return uint8(max(0, min(x, 1))*255 + 0.5) }
	c := style.RGB(ch(r), ch(g), ch(b))
	c.A = uint8(min(a, 1)*255 + 0.5)
	return c
}

// show puts what the tracks of m show into its style, over the resolved
// style st.
func (m *motionState) show(st *cstyle) {
	m.style = *st
	s := &m.style
	for prop, t := range m.tracks {
		if t == nil {
			continue
		}
		v := t.value[:t.n]
		switch prop {
		case propBackground:
			s.Background = colorOf(v, t.oklab)
		case propBorder:
			s.BorderColor = colorOf(v, t.oklab)
		case propText:
			s.TextColor = colorOf(v, t.oklab)
		case propOpacity:
			s.Opacity = style.Frac(float32(v[0]))
		case propRadius:
			r := [4]float32{max(float32(v[0]), 0), max(float32(v[1]), 0), max(float32(v[2]), 0), max(float32(v[3]), 0)}
			if r[0] == r[1] && r[1] == r[2] && r[2] == r[3] && !st.Corners.IsSet() {
				s.Radius, s.Corners = r[0], style.Corners{}
			} else {
				s.Corners = style.Round(r[:]...)
			}
		case propClip:
			ci := style.Inset{Top: float32(v[0]), Right: float32(v[1]), Bottom: float32(v[2]), Left: float32(v[3]), Radius: max(float32(v[4]), 0)}
			ci.Percent = st.ClipInset.Percent
			if !st.ClipInset.IsSet() && m.clipPercent {
				ci.Percent = true
			}
			s.ClipInset = ci
		case propShadows:
			if sm := m.shadows; sm != nil {
				sm.shown = mixShadows(sm.shown[:0], sm.from, sm.to, float32(v[0]))
				s.Shadows = &sm.shown
			}
		case propTransforms:
			if tm, tc := m.transforms, transformsLinked.Load(); tm != nil && tc != nil {
				tm.shown = tc.mix(tm.shown[:0], tm.from, tm.to, float32(v[0]))
				s.Transforms = &tm.shown
			}
		case propShadow:
			s.Shadow = style.BoxShadow{X: float32(v[0]), Y: float32(v[1]), Blur: max(float32(v[2]), 0), Spread: float32(v[3]), Color: colorOf(v[4:8], t.oklab), Inset: st.Shadow.Inset}
		case propBlur:
			s.Blur = max(float32(v[0]), 0)
		case propCollapse:
			m.collapse = min(max(float32(v[0]), 0), 1)
		case propPose:
			p := st.Pose
			p.X, p.Y, p.XPercent, p.YPercent = float32(v[0]), float32(v[1]), float32(v[2]), float32(v[3])
			p.Scale, p.Rotate = float32(v[4]), float32(v[5])
			p.ScaleX, p.ScaleY, p.SkewX, p.SkewY = float32(v[6]), float32(v[7]), float32(v[8]), float32(v[9])
			p.RotateX, p.RotateY, p.Z = float32(v[10]), float32(v[11]), float32(v[12])
			if st.Pose.Perspective != 0 {
				// The distance it is seen from does not move: the
				// target's, or the one it had.
				p.Perspective = st.Pose.Perspective
			} else {
				p.Perspective = max(float32(v[13]), 0)
			}
			s.Pose = p
			sa.Mark(s.p(), sa.UPoseX)
		case propPosition:
			m.dx, m.dy = float32(v[0]), float32(v[1])
		case propSize:
			m.w, m.h = max(float32(v[0]), 0), max(float32(v[1]), 0)
		case propDrag:
			m.drag.x, m.drag.y = float32(v[0]), float32(v[1])
		}
	}
	if m.tracks[propPosition] == nil {
		m.dx, m.dy = 0, 0
	}
	if m.tracks[propCollapse] == nil {
		m.collapse = 1
		if st.Collapse {
			m.collapse = 0
		}
	}
	if m.live != nil {
		m.live.show(s)
	}
	if m.held {
		s.Opacity = style.Frac(0)
	}
	if ms, ok := m.match.(*matchState); ok {
		ms.adjust(s, m)
	}
}

// motionOf returns the motion of id, made on first use.
func (e *engine) motionOf(id nodeID) *motionState {
	x := e.x(id)
	if x.more.motion == nil {
		x.moreOf().motion = &motionState{}
	}
	return x.more.motion
}

// transition animates the properties of id whose values its style's
// change from a to b changed, as b's Transition says, from what they
// showed. It runs as the style changes, between frames or as one lays
// out, and only starts tracks, which the frames then move.
func (e *engine) transition(id nodeID, a, b *cstyle) {
	n := e.n(id)
	tr := transitionOf(b)
	moving := n.flags&flagMoving != 0
	if tr == nil || e.instant || tr.Animation.Duration < 0 {
		if moving {
			e.stopMotion(id)
		}
		return
	}
	if !n.laid {
		// Not shown yet: it shows its style at once, or comes from its
		// Enter, or from where the element of its Match showed.
		if tr.Match != nil && n.flags&flagEntering == 0 && e.matched(id, b, tr) {
			return
		}
		if b.Enter != nil && n.flags&flagEntering == 0 && e.enters(id) {
			n.flags |= flagEntering
			from := *b
			from.mergeOwn(b.Enter)
			if tr.AfterExits && e.siblingsLeave(id) {
				// Unseen where the layout puts it, until they left.
				m := e.motionOf(id)
				m.held, m.from = true, from
				e.startMoving(id, m)
				return
			}
			e.animate(id, &from, b, tr.presence())
		} else if moving {
			e.animate(id, nil, b, tr)
		}
		return
	}
	if moving {
		if m := e.ext[id].more.motion; m.held {
			m.show(b)
			return
		}
	}
	e.animate(id, a, b, tr)
}

// animate heads the tracks of id for what b shows, from what they show,
// or from what a shows for those that do not move; a nil a moves only the
// tracks moving already.
func (e *engine) animate(id nodeID, a, b *cstyle, tr *Transition) {
	e.animateWith(id, a, b, tr, tr.Animation)
}

// animateWith animates as animate does, with anim.
func (e *engine) animateWith(id nodeID, a, b *cstyle, tr *Transition, anim Animation) {
	if e.themed {
		// Colors resolve in the theme the element shows in (Themed).
		saved := e.theme
		e.theme = e.themeOf(id)
		defer func() { e.theme = saved }()
	}
	now := e.clock()
	props := tr.props()
	var m *motionState
	if x := e.ext[id]; x != nil {
		m = x.more.motion
	}
	var fbuf, tbuf [maxChannels]float64
	started := false
	for prop := range propPosition {
		if props&(1<<prop) == 0 {
			continue
		}
		if prop == propShadows {
			if e.animateShadows(id, &m, a, b, anim, now) {
				started = true
			}
			continue
		}
		if prop == propTransforms {
			if tc := transformsLinked.Load(); tc != nil && tc.animate(e, id, &m, a, b, anim, now) {
				started = true
			}
			continue
		}
		if prop == propClip {
			if !clipMixes(a, b, m) {
				if m != nil {
					m.tracks[propClip] = nil
				}
				continue
			}
			if m != nil && m.tracks[propClip] != nil && m.style.ClipInset.IsSet() {
				m.clipPercent = m.style.ClipInset.Percent
			}
		}
		var t *track
		if m != nil {
			t = m.tracks[prop]
		}
		oklab := anim.Oklab
		if t != nil {
			oklab = t.oklab
		}
		to := e.values(prop, b, &tbuf, oklab)
		fresh := t == nil
		if t == nil {
			if a == nil {
				continue
			}
			// A shadow coming or going comes from or goes to none: a
			// transparent shadow at no offset, as the shadows of a list
			// do.
			from := e.values(prop, a, &fbuf, oklab)
			if prop == propClip {
				if m == nil {
					m = e.motionOf(id)
				}
				m.clipPercent = a.ClipInset.Percent
			}
			if equal(from, to) {
				continue
			}
			if moves(prop) && e.reduceMotion {
				continue
			}
			if m == nil {
				m = e.motionOf(id)
			}
			t = &track{oklab: oklab}
			t.jump(from, now)
			m.tracks[prop] = t
		}
		if moves(prop) && e.reduceMotion {
			t.jump(to, now)
		} else {
			t.to(to, anim, now)
			if fresh && !e.inFrame {
				t.latchStart(e.frameInterval())
			}
		}
		started = true
	}
	if m == nil {
		return
	}
	if !started && e.n(id).flags&flagMoving == 0 {
		return
	}
	e.startMoving(id, m)
}

// clipMixes reports whether a ClipInset track can go from a's, or from
// where the track m has is, to b's: both in DIPs or both in percent, or
// one of them none.
func clipMixes(a, b *cstyle, m *motionState) bool {
	if !b.ClipInset.IsSet() {
		return true
	}
	if m != nil && m.tracks[propClip] != nil {
		// From what it shows.
		return !m.style.ClipInset.IsSet() || m.style.ClipInset.Percent == b.ClipInset.Percent
	}
	return a == nil || !a.ClipInset.IsSet() || a.ClipInset.Percent == b.ClipInset.Percent
}

// animateShadows starts the Shadows of id going from a's, or from what
// they show on their way, to b's, as CSS interpolates lists of shadows:
// each with the one at its place in the other, the shorter list made
// longer with transparent shadows at no offset. Lists with an inner
// shadow where the other has an outer one change at once. It reports
// whether they move.
func (e *engine) animateShadows(id nodeID, mp **motionState, a, b *cstyle, anim Animation, now time.Time) bool {
	m := *mp
	var t *track
	if m != nil {
		t = m.tracks[propShadows]
	}
	to := e.resolvedShadows(nil, b.Shadows)
	var from []style.BoxShadow
	switch {
	case t != nil && m.shadows != nil:
		if slices.Equal(to, m.shadows.to) {
			return false
		}
		from = mixShadows(nil, m.shadows.from, m.shadows.to, float32(t.value[0]))
	case a != nil:
		from = e.resolvedShadows(nil, a.Shadows)
	default:
		return false
	}
	if slices.Equal(from, to) || !shadowsMix(from, to) {
		if m != nil {
			m.tracks[propShadows] = nil
		}
		return false
	}
	if m == nil {
		m = e.motionOf(id)
		*mp = m
	}
	if m.shadows == nil {
		m.shadows = &shadowMix{}
	}
	m.shadows.from, m.shadows.to = from, to
	t = &track{}
	t.jump([]float64{0}, now)
	m.tracks[propShadows] = t
	t.to([]float64{1}, anim, now)
	if !e.inFrame {
		t.latchStart(e.frameInterval())
	}
	return true
}

// resolvedShadows appends the shadows of l, their colors in the theme,
// to buf.
func (e *engine) resolvedShadows(buf []style.BoxShadow, l *[]style.BoxShadow) []style.BoxShadow {
	if l == nil {
		return buf
	}
	for _, sh := range *l {
		sh.Color = e.theme.Resolve(sh.Color)
		buf = append(buf, sh)
	}
	return buf
}

// shadowsMix reports whether the lists a and b mix: no shadow is inner in
// one and outer in the other.
func shadowsMix(a, b []style.BoxShadow) bool {
	for i := range min(len(a), len(b)) {
		if a[i].Inset != b[i].Inset {
			return false
		}
	}
	return true
}

// mixShadows appends the shadows k of the way from a to b to buf.
func mixShadows(buf, a, b []style.BoxShadow, k float32) []style.BoxShadow {
	for i := range max(len(a), len(b)) {
		var x, y style.BoxShadow
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if i >= len(a) {
			x = style.BoxShadow{Color: style.Transparent, Inset: y.Inset}
		}
		if i >= len(b) {
			y = style.BoxShadow{Color: style.Transparent, Inset: x.Inset}
		}
		buf = append(buf, style.BoxShadow{
			X: lerp(x.X, y.X, k), Y: lerp(x.Y, y.Y, k), Blur: max(lerp(x.Blur, y.Blur, k), 0), Spread: lerp(x.Spread, y.Spread, k),
			Color: mixColor(x.Color, y.Color, k), Inset: y.Inset,
		})
	}
	return buf
}

// mixColor returns the color k of the way from a to b, premultiplied.
func mixColor(a, b style.Color, k float32) style.Color {
	var va, vb, v [4]float64
	for i, c := range [2]style.Color{a, b} {
		al := float64(c.A) / 255
		out := &va
		if i == 1 {
			out = &vb
		}
		out[0], out[1], out[2], out[3] = float64(c.R)/255*al, float64(c.G)/255*al, float64(c.B)/255*al, al
	}
	for i := range v {
		v[i] = va[i] + (vb[i]-va[i])*float64(k)
	}
	return colorOf(v[:], false)
}

func equal(a, b []float64) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// startMoving has the frames move the tracks of id.
func (e *engine) startMoving(id nodeID, m *motionState) {
	n := e.n(id)
	m.show(e.style(id))
	if n.flags&flagMoving == 0 {
		n.flags |= flagMoving
		e.moving = append(e.moving, movingRef{id, n.gen})
		e.overflowUp(id)
	}
	e.markTree(id, dirtyPaint)
	if m.tracks[propSize] != nil || m.tracks[propCollapse] != nil {
		e.relayout(id)
	}
	if m.tracks[propCollapse] != nil {
		n.flags |= flagCollapsing
	}
}

// stopMotion puts id at its style at once: its content transition, if it
// moves, goes on.
func (e *engine) stopMotion(id nodeID) {
	n := e.n(id)
	m := e.ext[id].more.motion
	size := m.tracks[propSize] != nil || m.tracks[propCollapse] != nil
	content, drag, scroll := m.tracks[propContent], m.tracks[propDrag], m.tracks[propScroll]
	m.tracks = [propCount]*track{}
	m.tracks[propContent], m.tracks[propDrag], m.tracks[propScroll] = content, drag, scroll
	if m.held {
		m.held = false
		defer e.heldShows()
	}
	n.flags &^= flagEntering | flagCollapsing
	if content == nil && drag == nil && scroll == nil {
		n.flags &^= flagMoving
		if n.live {
			e.relive(e, id, e.style(id))
		}
	} else {
		m.show(e.style(id))
	}
	e.markTree(id, dirtyPaint)
	if size {
		e.relayout(id)
	}
}

// relayout lays id out again in the next frame, at the size it has, as
// its Size track moves.
func (e *engine) relayout(id nodeID) {
	n := e.n(id)
	n.dirty |= dirtyLayout
	n.ipass, n.hpass, n.hConst = 0, 0, false
	if e.altHeight != nil {
		delete(e.altHeight, id)
	}
	e.mark(id, dirtyPaint)
	for p := n.parent; p != 0; p = e.n(p).parent {
		pn := e.n(p)
		pn.dirty |= dirtyLayout << 16
		if pn.dirtyKid == dirtyKidSome {
			e.dropDirtyKids(p)
		}
		pn.dirtyKid = dirtyKidMany
		pn.ipass, pn.hpass, pn.hConst = 0, 0, false
		if e.altHeight != nil {
			delete(e.altHeight, p)
		}
		if pn.flags&flagVirtual != 0 {
			// In a row of a virtual list, which places its rows by their
			// heights: it places them again, measured as they show.
			e.mark(p, dirtyWindow)
		}
	}
}

// tick moves the tracks of the nodes to now, before the frame lays out
// and paints what they show. Nodes whose tracks all came to rest show
// their style again, and those that were leaving go.
func (e *engine) tick(now time.Time) {
	if len(e.moving) == 0 {
		return
	}
	list := e.moving
	e.moving, e.spareMoving = e.spareMoving[:0], nil
	var done []nodeID
	// glides are the Draggable elements going to rest that tell where
	// they show (DraggableOptions.Shown, OnSettle), with whether they
	// came to rest.
	var glides []dragGlide
	shows := false
	// moved says a track moved what shows, as a pose or a fade.
	moved := false
	for _, r := range list {
		n := e.n(r.id)
		if n.gen != r.gen || n.flags&(flagRemoved|flagMoving) != flagMoving {
			continue
		}
		m := e.ext[r.id].more.motion
		size := false
		rest := true
		glide := m.drag != nil && m.drag.moved != nil && m.tracks[propDrag] != nil
		if m.held {
			if e.siblingsLeave(r.id) {
				e.moving = append(e.moving, r)
				continue
			}
			e.comeIn(r.id, m)
			shows = true
		}
		ms, _ := m.match.(*matchState)
		if ms != nil {
			// How far it flew, or the element it goes with did.
			for _, k := range [2]*track{ms.k, leadK(ms)} {
				if k != nil {
					k.advance(now)
				}
			}
		}
		// In a layer, which takes its pose and opacity, what is inside
		// it paints the same while those alone move (repose).
		shown := e.layered(r.id)
		for prop, t := range m.tracks {
			if t == nil {
				continue
			}
			if prop != propPose && prop != propTransforms && prop != propOpacity && prop != propPosition && prop != propDrag {
				shown = false
			}
			t.advance(now)
			if (prop == propPosition || prop == propSize) && ms != nil && ms.landing() && t.near(0.25) {
				// Flown, it arrives with its look, its box within a hair
				// of its own: the rest of a spring settling would move it
				// by less than a pixel, which its text shows a pixel at a
				// time.
				t.moving = false
			}
			if prop == propSize || prop == propCollapse {
				size = true
			}
			if prop == propScroll {
				x := e.x(r.id)
				ox, oy := e.scrollOffset(x)
				e.scrollStep(r.id, x, float32(t.value[0])-ox, float32(t.value[1])-oy)
			}
			if !t.moving && !t.pending {
				if prop == propDrag {
					// At rest where it went, which show, finding the track
					// gone, would not put it.
					m.drag.x, m.drag.y = float32(t.value[0]), float32(t.value[1])
				}
				if prop == propSize {
					// At its size, which the next layout, finding the
					// track gone, would otherwise take for a change from
					// the size laid out last; what it holds goes there
					// with it (glide).
					n.w, n.h = float32(t.value[0]), float32(t.value[1])
					m.sizedAt = now
				}
				m.tracks[prop] = nil
			} else {
				rest = false
			}
		}
		m.show(e.style(r.id))
		moved = true
		if glide {
			glides = append(glides, dragGlide{m.drag, m.tracks[propDrag] == nil})
		}
		if ms != nil && !ms.start {
			if !e.stepMatch(r.id, ms, now) {
				rest = false
			} else if ms.lead == nil && !ms.hold && m.tracks[propSize] == nil && m.tracks[propPosition] == nil {
				e.endMatch(r.id, m, ms)
			}
		}
		if ms != nil && ms.start {
			// Its Position and Size tracks start as it is laid out.
			rest = false
		}
		if m.tracks[propContent] == nil {
			if cm := e.ext[r.id].more.content; cm != nil {
				cm.rest()
			}
		}
		if shown {
			e.mark(r.id, dirtyRedraw)
		} else {
			e.markTree(r.id, dirtyPaint)
		}
		if size {
			e.relayout(r.id)
		}
		if rest {
			n.flags &^= flagMoving | flagEntering | flagCollapsing
			if n.flags&flagExiting != 0 {
				done = append(done, r.id)
			}
			continue
		}
		e.moving = append(e.moving, r)
	}
	if moved {
		// What follows boxes as they show, as web views and InView, looks
		// again, as at a change of a pose or an opacity.
		e.moved++
	}
	e.spareMoving = list[:0]
	for _, id := range done {
		e.finishExit(id)
	}
	if len(done) > 0 {
		// Those held for the nodes that just left come in as they go.
		for _, r := range e.moving {
			if m := e.ext[r.id].more.motion; m.held && e.n(r.id).gen == r.gen && !e.siblingsLeave(r.id) {
				e.comeIn(r.id, m)
				shows = true
			}
		}
	}
	if shows {
		e.heldShows()
	}
	// After the tracks moved: what they tell may move others.
	for _, g := range glides {
		g.d.tell(e, g.rest)
	}
}

// dragGlide is a Draggable element going to rest in a frame, and whether
// it came to rest (engine.tick).
type dragGlide struct {
	d    *dragOffset
	rest bool
}

// enters reports whether id, being made, comes in with its Enter: when
// the element it goes into was there in the frame before, or is a layer
// over the window opening, as a dialog's backdrop, whose panel comes in.
func (e *engine) enters(id nodeID) bool {
	if e.stats.Frames == 0 || e.closed {
		return false
	}
	p := e.n(id).parent
	for p != 0 && e.n(p).kind == kindGroup {
		p = e.n(p).parent
	}
	if p == 0 {
		// A layer's root: its panel.
		return true
	}
	if e.n(p).flags&flagVirtual != 0 {
		// A row of a virtual list: of an item that came, not scrolled
		// into view.
		v, ok := e.ext[p].scroll.virt.(interface{ rowsEnter() bool })
		return ok && v.rowsEnter()
	}
	if e.n(p).laid {
		return true
	}
	if l := e.n(p).parent; l != 0 && e.n(l).flags&flagVirtual != 0 && e.n(l).laid {
		// A row of a list that was there, made as its items changed: its
		// row is scaffolding, not interface, made with it.
		v, ok := e.ext[l].scroll.virt.(interface{ rowsEnter() bool })
		return ok && v.rowsEnter()
	}
	if e.n(p).parent == 0 {
		for _, l := range e.layers {
			if l.root == p {
				return l.flags&layerFill != 0
			}
		}
	}
	return false
}

// leave takes id out of the view: at once, or, where it or the nodes a
// group of it holds have an Exit, once they went to it. It reports whether
// something of id stays as it leaves.
func (e *engine) leave(id nodeID) bool {
	n := e.n(id)
	if n.kind == kindGroup {
		if !e.leaveChildren(id) {
			e.remove(id)
			return false
		}
		n = e.n(id)
		n.flags |= flagExiting
		if reactive.DisposedMemoDiagnostics {
			e.noteOwnerExiting(id)
		}
		e.mark(n.parent, dirtyLayout|dirtyPaint|dirtyAccess)
		return true
	}
	if e.startExit(id) {
		if reactive.DisposedMemoDiagnostics {
			e.noteOwnerExiting(id)
		}
		if t, _ := e.matches.(*matchTable); t != nil {
			// What flies inside it from here goes with what came from it.
			e.claimLeaving(t, id)
		}
		return true
	}
	if e.matches != nil && e.holdForMatch(id) {
		if reactive.DisposedMemoDiagnostics {
			e.noteOwnerExiting(id)
		}
		return true
	}
	e.remove(id)
	return false
}

func (e *engine) noteOwnerExiting(id nodeID) {
	if reactive.DisposedDepended != nil || reactive.DisposedRead != nil {
		if x := e.ext[id]; x != nil && x.more.owner != nil {
			reactive.SetOwnerExiting(x.more.owner, true)
		}
	}
}

// leaveChildren has the children of id leave, and reports whether one
// stays as it does.
func (e *engine) leaveChildren(id nodeID) bool {
	stays := false
	for c := e.n(id).first; c != 0; {
		next := e.n(c).next
		if e.n(c).flags&flagExiting != 0 || e.leave(c) {
			stays = true
		}
		c = next
	}
	return stays
}

// wouldExit reports whether id, or what a group of it holds, would go to
// its Exit as it left now (startExit).
func (e *engine) wouldExit(id nodeID) bool {
	n := e.n(id)
	if n.kind == kindGroup {
		for c := n.first; c != 0; c = e.n(c).next {
			if e.n(c).flags&flagExiting == 0 && e.wouldExit(c) {
				return true
			}
		}
		return false
	}
	st := e.style(id)
	tr := transitionOf(st)
	if st.Exit == nil || tr == nil || !n.laid || e.closed || e.instant || n.flags&flagHidden != 0 ||
		tr.Animation.Duration < 0 || tr.ExitDuration < 0 {
		return false
	}
	x := e.ext[id]
	return x == nil || x.more.motion == nil || !x.more.motion.held
}

// comeIn brings id, held while its siblings left, in from its Enter.
func (e *engine) comeIn(id nodeID, m *motionState) {
	m.held = false
	if tr := transitionOf(e.style(id)); tr != nil {
		from := m.from
		e.animate(id, &from, e.style(id), tr.presence())
	}
}

// heldFocus is the focus given to an element held back (AfterExits).
type heldFocus struct {
	el   Element
	gen  uint32
	opts []FocusOptions
}

// heldIn reports whether id, or an element around it, is held back
// unseen while its siblings leave (AfterExits).
func (e *engine) heldIn(id nodeID) bool {
	for ; id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil && x.more.motion != nil && x.more.motion.held {
			return true
		}
	}
	return false
}

// heldShows gives the focus given to an element held back to it, once it
// shows.
func (e *engine) heldShows() {
	f := e.focusAfter
	if f == nil {
		return
	}
	if id := f.el.node(); !e.alive(id, f.gen) {
		e.focusAfter = nil
	} else if !e.heldIn(id) {
		e.focusAfter = nil
		f.el.Focus(f.opts...)
	}
}

// startExit sends id to its Exit, if it has one and was shown, and
// reports whether it goes there: it takes no room, input or focus from
// then on (but the room it collapses from), and goes once its tracks come
// to rest.
func (e *engine) startExit(id nodeID) bool {
	n := e.n(id)
	st := e.style(id)
	tr := transitionOf(st)
	if st.Exit == nil || tr == nil || !n.laid || e.closed || e.instant || n.flags&flagHidden != 0 ||
		tr.Animation.Duration < 0 || tr.ExitDuration < 0 {
		return false
	}
	if x := e.ext[id]; x != nil && x.more.motion != nil && x.more.motion.held {
		// Gone before it showed: nothing to see go.
		return false
	}
	exit := *st.Exit
	if p := e.flowParent(id); p != 0 {
		if x := e.ext[p]; x != nil && x.more.childExit != nil {
			// Where its parent sends the children leaving now, if
			// anywhere: an empty style leaves them to their own.
			if to := x.more.childExit(); to.set != ([sa.MaskWords]uint64{}) {
				exit = to
			}
		}
	}
	if tr.Flip {
		exit.setPose(e.flipPose(id, exit.Pose))
	}
	if e.reduceMotion {
		// Without motion it fades where it is, as an Enter comes.
		exit.setPose(st.Pose)
	}
	m := *st
	m.mergeOwn(&exit)
	to := e.styles.internp(&m)
	n.flags |= flagExiting
	n.rstyle = to
	e.animateWith(id, st, e.styles.get(to), tr.presence(), tr.exitAnimation())
	n = e.n(id)
	if n.flags&flagMoving == 0 {
		n.flags &^= flagExiting
		e.hitDirty = true
		return false
	}
	e.gone(id)
	if n.parent != 0 {
		e.mark(n.parent, dirtyLayout|dirtyPaint|dirtyAccess)
	}
	return true
}

// flipPose returns p mirrored where the layout put the attached panel id
// on the other side of its anchor from the one asked for (Flip).
func (e *engine) flipPose(id nodeID, p style.Transform) style.Transform {
	for _, l := range e.layers {
		if l.root != id {
			continue
		}
		across, down := l.flipped()
		if across {
			p.X, p.XPercent = -p.X, -p.XPercent
		}
		if down {
			p.Y, p.YPercent = -p.Y, -p.YPercent
		}
		break
	}
	return p
}

// flipEnter mirrors the Enter of the panel of l, coming in as it is laid
// out for the first time, where the layout flipped it (Flip): its pose
// goes from the other side of where it rests, as it was.
func (e *engine) flipEnter(l *layer) {
	id := l.root
	tr := transitionOf(e.style(id))
	x := e.ext[id]
	if tr == nil || !tr.Flip || e.n(id).flags&flagEntering == 0 || x == nil || x.more.motion == nil {
		return
	}
	// Laid out more than once in its first frame: only what changed.
	across, down := l.flipped()
	across, down = across != l.mirrored[0], down != l.mirrored[1]
	if !across && !down {
		return
	}
	l.mirrored[0], l.mirrored[1] = l.mirrored[0] != across, l.mirrored[1] != down
	m := x.more.motion
	if m.held {
		// It comes in later, from the other side of where it rests.
		rest, f := e.style(id).Pose, &m.from.Pose
		if across {
			f.X, f.XPercent = 2*rest.X-f.X, 2*rest.XPercent-f.XPercent
		}
		if down {
			f.Y, f.YPercent = 2*rest.Y-f.Y, 2*rest.YPercent-f.YPercent
		}
		return
	}
	t := m.tracks[propPose]
	if t == nil {
		return
	}
	g := *t.goal()
	mirror := func(c int) {
		t.value[c] = 2*g[c] - t.value[c]
		t.from[c] = 2*g[c] - t.from[c]
		t.target[c] = 2*g[c] - t.target[c]
		t.velocity[c] = -t.velocity[c]
	}
	if across {
		mirror(0) // X
		mirror(2) // XPercent
	}
	if down {
		mirror(1) // Y
		mirror(3) // YPercent
	}
	m.show(e.style(id))
	e.mark(id, dirtyPaint)
}

// presence returns t animating also what paints that it does not name:
// an Enter or an Exit plays all it says, whatever t names for the other
// changes, as a Transition of Colors coming in from an Enter's pose.
func (t *Transition) presence() *Transition {
	if t.Colors && t.Opacity && t.Radius && t.Shadow && t.ClipInset && t.Pose ||
		!t.Colors && !t.Opacity && !t.Radius && !t.Shadow && !t.ClipInset && !t.Pose && !t.Position && !t.Size && !t.Width && !t.Height {
		return t
	}
	p := *t
	p.Colors, p.Opacity, p.Radius, p.Shadow, p.ClipInset, p.Pose = true, true, true, true, true, true
	return &p
}

// exitAnimation returns how the Exit goes: as the other changes, or as
// ExitDuration, ExitEase and ExitDelay say.
func (t *Transition) exitAnimation() Animation {
	a := t.Animation
	if t.ExitDuration > 0 || t.ExitEase != nil {
		if a.Duration <= 0 {
			// A spring's exit: a curve about as long.
			a.Duration = a.Spring.SettleTime()
		}
		if t.ExitDuration > 0 {
			a.Duration = t.ExitDuration
		}
		if t.ExitEase != nil {
			a.Ease = t.ExitEase
		}
	}
	switch {
	case t.ExitDelay < 0:
		a.Delay = 0
	case t.ExitDelay > 0:
		a.Delay = t.ExitDelay
	}
	return a
}

// flowParent returns the parent id is laid out in: groups pass it on.
func (e *engine) flowParent(id nodeID) nodeID {
	p := e.n(id).parent
	for p != 0 && e.n(p).kind == kindGroup {
		p = e.n(p).parent
	}
	return p
}

// siblingsLeave reports whether a node in id's flow parent leaves.
func (e *engine) siblingsLeave(id nodeID) bool {
	p := e.flowParent(id)
	if p == 0 {
		return false
	}
	var any func(nodeID) bool
	any = func(g nodeID) bool {
		for c := e.n(g).first; c != 0; c = e.n(c).next {
			if c == id {
				continue
			}
			cn := e.n(c)
			if cn.flags&flagExiting != 0 && cn.flags&flagRemoved == 0 {
				return true
			}
			if g == e.replacing && c != e.building && cn.flags&flagExiting == 0 && e.wouldExit(c) {
				// About to leave, as the Dynamic's run goes through.
				return true
			}
			if cn.kind == kindGroup && any(c) {
				return true
			}
		}
		return false
	}
	return any(p)
}

// revive brings id, leaving, back, its tracks heading for its style from
// where they are: a row of a For whose key came back.
func (e *engine) revive(id nodeID) {
	n := e.n(id)
	if n.flags&flagExiting == 0 {
		return
	}
	n.flags &^= flagExiting
	e.hitDirty = true
	for c := n.first; c != 0; c = e.n(c).next {
		e.revive(c)
	}
	if n.kind == kindGroup {
		e.mark(n.parent, dirtyLayout|dirtyPaint|dirtyAccess)
		return
	}
	r := e.styles.resolve(n.style, n.states(), e.styles.logical && e.rtlAt(id))
	n.rstyle = r
	st := e.styles.get(r)
	if tr := transitionOf(st); tr != nil && n.flags&flagMoving != 0 {
		e.animate(id, nil, st, tr)
	}
	if n.parent != 0 {
		e.mark(n.parent, dirtyLayout|dirtyPaint|dirtyAccess)
	}
	e.mark(id, dirtyLayout|dirtyPaint|dirtyAccess)
}

// gone moves the focus, the press and the hover out of id, which leaves.
func (e *engine) gone(id nodeID) {
	e.hitDirty = true
	if e.focused != 0 && e.within(e.focused, id) {
		e.setFocus(0, false)
	}
	if e.pressed != 0 && e.within(e.pressed, id) {
		e.pressed = 0
	}
	if e.hovered != 0 && e.within(e.hovered, id) {
		e.setHover(0)
	}
}

// finishExit removes id, which left: a group, or a layer's root, once the
// nodes it held left too.
func (e *engine) finishExit(id nodeID) {
	n := e.n(id)
	if n.flags&(flagRemoved|flagMoving) != 0 || n.flags&flagExiting == 0 {
		return
	}
	parent := n.parent
	if n.kind == kindGroup && n.first != 0 {
		return
	}
	if parent == 0 && e.hasExitingChild(id) {
		return
	}
	if parent == 0 {
		e.dropGhost(id)
		return
	}
	e.remove(id)
	for p := parent; p != 0; p = e.n(p).parent {
		if e.n(p).flags&flagExiting != 0 {
			e.finishExit(p)
			break
		}
	}
}

func (e *engine) hasExitingChild(id nodeID) bool {
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		if e.n(c).flags&flagExiting != 0 || e.hasExitingChild(c) {
			return true
		}
	}
	return false
}

func (e *engine) startExitingChildren(id nodeID) {
	for c := e.n(id).first; c != 0; {
		next := e.n(c).next
		n := e.n(c)
		if n.flags&flagExiting == 0 {
			if n.kind == kindGroup {
				e.startExitingChildren(c)
			} else if e.wouldExit(c) {
				e.startExit(c)
			}
		}
		c = next
	}
}

// leaveLayer has the nodes of l, closing, leave, and reports whether some
// stay as they do: then l's root stays in the stack, in a layer of its
// own that takes no input, until they left.
func (e *engine) leaveLayer(l *layer) bool {
	if !e.hasExits(l.root) {
		return false
	}
	root := l.root
	if e.startExit(root) {
		// Keep ordinary children attached while the root panel exits so menus
		// and popovers fade out with their text intact instead of turning blank.
		e.startExitingChildren(root)
		e.n(root).flags |= flagExiting
		e.gone(root)
		return true
	}
	if !e.leaveChildren(root) {
		return false
	}
	e.n(root).flags |= flagExiting
	e.gone(root)
	return true
}

// hasExits reports whether id or a node inside it has an Exit.
func (e *engine) hasExits(id nodeID) bool {
	if e.style(id).Exit != nil {
		return true
	}
	for c := e.n(id).first; c != 0; c = e.n(c).next {
		if e.hasExits(c) {
			return true
		}
	}
	return false
}

// dropGhost takes away the layer whose root left.
func (e *engine) dropGhost(root nodeID) {
	for i, l := range e.layers {
		if l.root == root && l.ghost {
			e.layers = append(e.layers[:i], e.layers[i+1:]...)
			break
		}
	}
	e.retire(root)
	e.restack = true
	e.wake()
}

// themeTransition animates the colors of the elements whose transitions
// animate them from how the theme old showed them to how the window's
// theme does; after DisableAnimations, they take them at once, as for
// any other change.
func (e *engine) themeTransition(old *Theme) {
	for i := 1; i < len(e.nodes); i++ {
		id := nodeID(i)
		n := e.n(id)
		if n.kind == 0 || n.flags&flagRemoved != 0 || !n.laid {
			continue
		}
		st := e.style(id)
		tr := transitionOf(st)
		// Only what the transition animates moves: one of opacity and
		// pose alone, as a popover's, takes the new colors at once.
		if tr == nil || !tr.Colors && !tr.Shadow || !st.hasTokens() {
			continue
		}
		if e.instant || tr.Animation.Duration < 0 {
			// As transition does: what moves goes to its target at once.
			if n.flags&flagMoving != 0 {
				e.stopMotion(id)
			}
			continue
		}
		// What it showed, in the theme it showed it in.
		from := *e.paintStyle(id)
		from.Background = old.Resolve(from.Background)
		from.BorderColor = old.Resolve(from.BorderColor)
		from.TextColor = old.Resolve(from.TextColor)
		from.Shadow.Color = old.Resolve(from.Shadow.Color)
		e.animate(id, &from, st, &Transition{Animation: tr.Animation, Colors: tr.Colors, Shadow: tr.Shadow})
		e.themeFades = append(e.themeFades, id)
	}
}

// hasTokens reports whether s has colors of the theme.
func (s *cstyle) hasTokens() bool {
	return themed(s.Background) || themed(s.BorderColor) || themed(s.TextColor) || themed(s.Shadow.Color)
}

// Animating reports whether the window's elements are moving, or its
// frame loops run (OnFrame, animated values, timelines): it draws frames
// until they come to rest.
func (t *Tester) Animating() bool {
	return len(t.e.moving) > 0 || t.e.loops != nil && t.e.loops.running()
}

// FrameRequested reports whether the window asked for a frame after its
// last one, or has functions posted (Context.Post) waiting to run: while
// something moves, and never at rest. A timer (Context.After, a
// tooltip's delay, a toast's time) asks for no frame until it is due, so
// a window waiting only for one is at rest and FrameRequested is false:
// Timers and NextTimer tell of those. Nor does it count frames: for a
// budget of frames, compare Stats().Frames before and after, which counts
// the frames that laid out or painted something (a frame with nothing to
// do counts none).
func (t *Tester) FrameRequested() bool { return t.h.asked || t.h.pending() }

// SetReduceMotion says whether the desktop asks for less motion, as
// Preferences.ReduceMotion does.
func (t *Tester) SetReduceMotion(on bool) {
	pr := t.e.preferences()
	pr.ReduceMotion = on
	t.e.setPreferences(pr)
}

// glide moves id, which the layout moved by (-dx, -dy) in its parent,
// from where it showed to its new place, if its transition animates its
// Position.
func (e *engine) glide(id nodeID, dx, dy float32) {
	tr := transitionOf(e.style(id))
	if tr == nil || tr.props()&(1<<propPosition) == 0 {
		return
	}
	for p := e.n(id).parent; p != 0; p = e.n(p).parent {
		if x := e.ext[p]; x != nil && x.more.motion != nil && (x.more.motion.tracks[propSize] != nil && e.n(p).flags&flagMoving != 0 || x.more.motion.sizedAt.Equal(e.now)) {
			// What an ancestor resizing on its way moves goes with it,
			// as in each of its sizes: its own place is where that
			// takes it.
			return
		}
	}
	e.slide(id, dx, dy, tr.Animation)
}

// slide moves id, which the layout moved by (-dx, -dy), from where it
// showed to its new place, as a says.
func (e *engine) slide(id nodeID, dx, dy float32, a Animation) {
	if e.n(id).flags&flagExiting != 0 {
		return
	}
	var t *track
	if x := e.ext[id]; x != nil && x.more.motion != nil {
		t = x.more.motion.tracks[propPosition]
	}
	if e.reduceMotion || e.instant {
		if t != nil {
			e.ext[id].more.motion.tracks[propPosition] = nil
		}
		return
	}
	m := e.motionOf(id)
	now := e.clock()
	if t == nil {
		t = &track{}
		t.jump([]float64{float64(dx), float64(dy)}, now)
		m.tracks[propPosition] = t
	} else {
		// Where it shows stays where it was: its offset grows by what its
		// place moved, and goes on to it as it went, a spring at its speed,
		// a curve again from there: a curve's values come from where it
		// started, and one turned back would be at its place at once.
		t.advance(now)
		t.value[0] += float64(dx)
		t.value[1] += float64(dy)
		if t.curve {
			t.from, t.start = t.value, t.at
		}
	}
	t.to([]float64{0, 0}, a, now)
	e.startMoving(id, m)
	e.carryFlights(id, dx, dy)
}

// carryFlights keeps the elements of a Match flying inside id where they
// show, as the layout moves id by (-dx, -dy) and it glides from where it
// showed: lifted, they paint from their place at rest, which moved with
// id's at once, so their way grows by what it moved and goes on from
// there, as id's does. Without it, an element still flying as the element
// around it is moved again shows across the window for a frame.
func (e *engine) carryFlights(id nodeID, dx, dy float32) {
	t, _ := e.matches.(*matchTable)
	if t == nil || dx == 0 && dy == 0 {
		return
	}
	now := e.clock()
	for _, r := range t.flying {
		ms := e.flight(r)
		if ms == nil || ms.start || ms.done || r.id == id || !e.within(r.id, id) {
			continue
		}
		m := e.ext[r.id].more.motion
		pos := m.tracks[propPosition]
		tr := transitionOf(e.style(r.id))
		if pos == nil || tr == nil {
			continue
		}
		pos.advance(now)
		pos.value[0] += float64(dx)
		pos.value[1] += float64(dy)
		if pos.curve {
			pos.from, pos.start = pos.value, pos.at
		}
		pos.to([]float64{0, 0}, tr.Animation, now)
		// In this frame too, which showed it already.
		m.show(e.style(r.id))
		e.markTree(r.id, dirtyPaint)
	}
}

// sized returns the size id shows as the layout gives it w×h: w×h, or
// the size on the way there of its Size transition.
func (e *engine) sized(id nodeID, w, h float32) (float32, float32) {
	n := e.n(id)
	st := e.style(id)
	var m *motionState
	var t *track
	if x := e.ext[id]; x != nil && x.more.motion != nil {
		m = x.more.motion
		t = m.tracks[propSize]
	}
	tr := transitionOf(st)
	if tr != nil && m != nil && m.match != nil {
		if m.match.(*matchState).start {
			return e.matchStart(id, m, tr, w, h)
		}
		if t != nil {
			// On its way from the other's box.
			t.to([]float64{float64(w), float64(h)}, tr.Animation, e.clock())
			ms := m.match.(*matchState)
			ms.w1, ms.h1 = w, h
			if tr.ScaleContent || m.match.(*matchState).morphs || !t.moving && !t.pending {
				return w, h
			}
			m.show(st)
			return m.w, m.h
		}
	}
	if !n.laid {
		return w, h
	}
	if tr == nil || tr.props()&(1<<propSize) == 0 || e.resized || e.reduceMotion || e.instant ||
		n.flags&flagExiting != 0 {
		if t != nil {
			m.tracks[propSize] = nil
		}
		return w, h
	}
	now := e.clock()
	to := []float64{float64(w), float64(h)}
	// The sides it animates (Width, Height): the others follow the layout.
	wide, tall := tr.Size || tr.Width, tr.Size || tr.Height
	if t == nil {
		if (!wide || n.w == w) && (!tall || n.h == h) {
			return w, h
		}
		m = e.motionOf(id)
		t = &track{}
		t.jump([]float64{float64(n.w), float64(n.h)}, now)
		m.tracks[propSize] = t
		t.pin(!wide, !tall, w, h)
		t.to(to, tr.Animation, now)
		e.startMoving(id, m)
	} else {
		t.pin(!wide, !tall, w, h)
		t.to(to, tr.Animation, now)
		if !t.moving && !t.pending {
			return w, h
		}
		m.show(st)
	}
	if tr.ScaleContent {
		// Laid out once at its size, shown scaled (matrixOf).
		return w, h
	}
	return m.w, m.h
}

// pin has a size track's width, or height, be w, or h, at rest: what the
// layout gives a side its transition does not animate.
func (t *track) pin(width, height bool, w, h float32) {
	for i, v := range [2]float32{w, h} {
		if i == 0 && !width || i == 1 && !height {
			continue
		}
		f := float64(v)
		t.value[i], t.target[i], t.from[i], t.pendingTo[i], t.velocity[i] = f, f, f, f, 0
	}
}

// unposeAt maps p into the box r of id, the way the pose of id moved what
// it paints, for a point already mapped under its ancestors' poses, and
// reports whether the pose shows anything p could be on: one without an
// inverse, as one past the viewer, shows nothing.
func (e *engine) unposeAt(id nodeID, r Rect, p Point) (Point, bool) {
	if e.n(id).flags&(flagMoving|flagPosed) == 0 {
		return p, true
	}
	m, ok := e.matrixOf(id, r)
	if !ok {
		return p, true
	}
	inv, ok := m.Inverse()
	if !ok {
		return p, false
	}
	p.X, p.Y = inv.Point(p.X, p.Y)
	return p, true
}

// DisableAnimations has the changes made until the next frame go to
// their targets at once, without the motion their transitions, a
// Router's pages and the rest would show, as SwiftUI's
// disablesAnimations: for a change that should not show as motion, as
// restoring a window's state or jumping to a search result. Call it
// before making the change. What moves already goes to its new target at
// once too, but a sequence or loop that repeats for ever, having no
// target, plays on. A theme changed since the last frame takes its
// colors at once, its cross-fades ending: call it in a watch of Theme
// for the window to take the system's new appearance in one frame.
func (c *Context) DisableAnimations() {
	e := c.e
	e.instant = true
	// The theme changed before, as the system's appearance does before a
	// watch of Theme runs: its cross-fades end at once too.
	for _, id := range e.themeFades {
		if n := e.n(id); n.flags&(flagMoving|flagRemoved) == flagMoving {
			e.stopMotion(id)
		}
	}
	e.themeFades = e.themeFades[:0]
	e.wake()
}

// Instant reports whether the changes until the next frame show at once
// (DisableAnimations), for what moves a value of its own.
func (c *Context) Instant() bool { return c.e.instant }

// ChildExit sends the children leaving the element to the attributes
// given rather than to their own Exit: those with an Exit, as they go.
// For where the way out is only known as they go, as a wizard's page
// going the way of the step that sent it away; children already on their
// way go on as they went. s.Dynamic gives attributes read as a child
// leaves; none leave the children to their own Exit.
//
//	ui.Box().ChildExit(s.Dynamic(func() s.Attr {
//		return s.Of(s.Opacity(0), s.X(-40*dir.Get()))
//	}))
func (el Element) ChildExit(attrs ...style.Attr) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	list := slices.Clone(attrs)
	t := &el.c.e.styles
	el.c.e.x(id).moreOf().childExit = func() cstyle {
		return Untrack(func() cstyle {
			var m cstyle
			for i := range list {
				t.decodeAll(&m, list[i])
			}
			return m
		})
	}
	return el
}
