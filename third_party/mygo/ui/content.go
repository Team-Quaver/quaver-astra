package ui

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// ContentTransition animates what an element shows as it changes: the
// text of a Text, Textf or RichText, the SVG of an Icon, the picture of
// an Image. Its Animation is Smooth's spring when zero. Like a
// Transition, it runs in frames that only paint.
//
// By default, the old content fades out as the new fades in; an icon
// shrinks away as the new one grows in, as SwiftUI's replace symbol
// effect does.
//
// Numeric rolls the characters of a text that change, those that stay
// staying, as a counter's digits do: up as the number grows, down as it
// shrinks, as SwiftUI's numericText.
//
// Morph moves the characters the old and the new text have in common
// from where they were to where they are, growing or shrinking to their
// size and going to their color, those of the old text alone fading out
// and those of the new fading in, as Keynote's Magic Move by characters:
// words reflowing, a title rewritten, letters rearranged. A RichText
// morphs too, its characters going to the colors of their runs, its
// lines and highlights fading. A text with a Match (Transition.Match)
// appearing where another text with a Morph and the same Match showed
// morphs from that one's characters as its box comes from that one's.
//
// While the desktop asks for less motion, content only fades.
//
//	ui.Textf("%d", count).ContentTransition(ui.ContentTransition{Numeric: true})
//	ui.Icon(func() *ui.SVG { return icons[playing.Get()] }).ContentTransition(ui.ContentTransition{})
type ContentTransition struct {
	Numeric, Morph bool
	Animation      Animation
}

// contentMotion is an element's ContentTransition, and what it goes from.
type contentMotion struct {
	t ContentTransition
	// old is the layout of the text going, and oldText its text; changed
	// tells, by rune, the characters of the old text and of the new that
	// roll; down rolls them down.
	old              *text.Layout
	oldText, newText string
	changedOld       []bool
	changedNew       []bool
	down             bool
	numeric          bool
	// morphing says the text morphs, from what morph (a *morphPairs,
	// morph.go) holds.
	morphing bool
	morph    any
	// oldSrc is the picture going, of an Icon or an Image, oldColor the
	// color of an icon going, and still says the pictures fade without
	// moving (less motion).
	oldSrc   ImageSource
	oldColor style.Color
	still    bool
}

// contentNode is an element's ContentTransition, as the engine reaches
// it: a *contentMotion, whose type and code apps without a
// ContentTransition do not link.
type contentNode interface {
	// changeText starts the transition of text id, whose text goes from
	// what it showed to s, before it changes.
	changeText(e *engine, id nodeID, s string)
	// paintText paints text id changing, v of the way, l its new layout
	// at (x, y), and reports whether it did.
	paintText(p *Painter, id nodeID, v float32, l *text.Layout, x, y float32, ts *textStyle) bool
	// rest lets go of what the content went from.
	rest()
	// morphs reports whether the text morphs (Morph); shot returns what
	// text id shows, for a text of its Match to morph from, reusing prev;
	// matchFrom has text id morph from shot, and reports whether it does.
	morphs() bool
	shot(e *engine, id nodeID, prev any) any
	matchFrom(e *engine, id nodeID, shot any) bool
}

// contentSource is the widget of an element whose content may change
// with a ContentTransition beside texts: an Icon's or an Image's, which
// takes cm's hooks.
type contentSource interface{ contentTransition(cm *contentMotion) }

// ContentTransition animates the element's content as it changes, as t
// says: the text of a Text, Textf or RichText, the SVG of an Icon, the
// picture of an Image. It does nothing on other elements.
func (el Element) ContentTransition(t ContentTransition) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	cm := &contentMotion{t: t}
	if e.n(id).kind != kindText {
		x := e.ext[id]
		if x == nil {
			return el
		}
		w, ok := x.widget.(contentSource)
		if !ok {
			return el
		}
		w.contentTransition(cm)
	}
	e.x(id).moreOf().content = cm
	if e.motion == nil {
		e.motion = motionCode{}
	}
	return el
}

// startContent starts the content track of id, from 0 to 1.
func (e *engine) startContent(id nodeID, cm *contentMotion) {
	m := e.motionOf(id)
	now := e.clock()
	t := &track{}
	t.jump([]float64{0}, now)
	t.to([]float64{1}, cm.t.Animation, now)
	m.tracks[propContent] = t
	e.startMoving(id, m)
}

// stopContent shows id's content at rest at once.
func (e *engine) stopContent(id nodeID, cm *contentMotion) {
	if x := e.ext[id]; x != nil && x.more.motion != nil && x.more.motion.tracks[propContent] != nil {
		x.more.motion.tracks[propContent] = nil
		e.markTree(id, dirtyPaint)
	}
	cm.rest()
}

// changes reports whether a change of id's content shows: it showed in
// the frame before, does not leave, and animations are not disabled.
func (e *engine) changes(id nodeID) bool {
	n := e.n(id)
	return n.laid && n.flags&flagExiting == 0 && !e.instant
}

func (cm *contentMotion) changeText(e *engine, id nodeID, s string) {
	old := e.tcache[id].l
	if !e.changes(id) || old == nil {
		e.stopContent(id, cm)
		return
	}
	if cm.t.Morph && !e.reduceMotion {
		e.startMorph(id, cm)
		return
	}
	cm.rest()
	cm.old, cm.oldText, cm.newText = old, e.texts[id], s
	cm.numeric = cm.t.Numeric && !e.reduceMotion
	if cm.numeric {
		cm.changedOld, cm.changedNew = rollDiff(cm.oldText, s)
		a, errA := strconv.ParseFloat(numberOf(cm.oldText), 64)
		b, errB := strconv.ParseFloat(numberOf(s), 64)
		cm.down = errA == nil && errB == nil && b < a
	}
	e.startContent(id, cm)
}

// changePicture starts the transition of an Icon or an Image, whose
// source changed from old.
func (cm *contentMotion) changePicture(e *engine, id nodeID, old ImageSource) {
	if !e.changes(id) {
		e.stopContent(id, cm)
		return
	}
	cm.oldSrc, cm.still = old, e.reduceMotion
	cm.oldColor = e.themeOf(id).Resolve(e.textStyleOf(id).color)
	e.startContent(id, cm)
}

func (cm *contentMotion) morphs() bool { return cm.t.Morph }

func (cm *contentMotion) rest() {
	cm.old, cm.oldSrc = nil, nil
	if cm.morphing {
		cm.morphing = false
		restMorph(cm)
	}
}

func (cm *contentMotion) paintText(p *Painter, id nodeID, v float32, l *text.Layout, x, y float32, ts *textStyle) bool {
	if cm.morphing {
		p.morph(id, cm, v, l, x, y, ts)
		return true
	}
	if cm.old == nil {
		return false
	}
	// The new text's background and selection under the glyphs going
	// and coming, as at rest.
	p.textUnder(l, x, y, ts, p.e.richOf(id))
	p.textSelection(id, l, x, y, ts)
	n := p.e.n(id)
	le, _, r, _ := p.e.style(id).edges()
	p.paintContent(cm, v, l, x, y, Rect{x, y, n.w - le - r, n.h}, ts.color)
	return true
}

// textSelection paints the selection text id shows, laid out in l from
// (x, y), in a text of ts, while its content transition paints its
// glyphs.
func (p *Painter) textSelection(id nodeID, l *text.Layout, x, y float32, ts *textStyle) {
	if xe := p.e.ext[id]; xe != nil {
		if tn, ok := xe.widget.(*textNode); ok {
			tn.paintSelection(p, l, x, y, ts)
		}
	}
}

// numberOf returns the number a text shows: its digits, sign and point.
func numberOf(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r == '.' || r == '-' {
			return r
		}
		return -1
	}, s)
}

// rollDiff returns which runes of a and of b differ, the texts lined up
// at their ends, as numbers line up.
func rollDiff(a, b string) ([]bool, []bool) {
	ra, rb := []rune(a), []rune(b)
	ca, cb := make([]bool, len(ra)), make([]bool, len(rb))
	for k := 0; k < max(len(ra), len(rb)); k++ {
		i, j := len(ra)-1-k, len(rb)-1-k
		same := i >= 0 && j >= 0 && ra[i] == rb[j]
		if i >= 0 {
			ca[i] = !same
		}
		if j >= 0 {
			cb[j] = !same
		}
	}
	return ca, cb
}

// paintContent paints a text whose content transition moves, v of the way
// from its old text, in l, to its new one, at (x, y) in box.
func (p *Painter) paintContent(cm *contentMotion, v float32, l *text.Layout, x, y float32, box Rect, c style.Color) {
	saved := p.opacity
	defer func() { p.opacity = saved }()
	if !cm.numeric {
		p.opacity = saved * (1 - v)
		p.Text(cm.old, x, y, c)
		p.opacity = saved * v
		p.Text(l, x, y, c)
		return
	}
	h := box.H
	if len(l.Lines) > 0 {
		h = l.Lines[0].Height
	}
	dir := float32(-1)
	if cm.down {
		dir = 1
	}
	pick := func(changed []bool, roll bool, alpha float32) func(int) (style.Color, bool) {
		return func(cluster int) (style.Color, bool) {
			ch := cluster >= 0 && cluster < len(changed) && changed[cluster]
			if ch != roll {
				return style.Transparent, true
			}
			return c.Alpha(alpha), true
		}
	}
	p.Clip(box, 0, func() {
		// The characters that stay, then those going and those coming.
		p.glyphs(l, x, y, c, pick(cm.changedNew, false, 1))
		p.glyphs(cm.old, x, y+dir*v*h, c, pick(cm.changedOld, true, 1-v))
		p.glyphs(l, x, y-dir*(1-v)*h, c, pick(cm.changedNew, true, v))
	})
}

// paintIcon paints an icon changing to s, v of the way, in r and c: the
// old shrinking away as the new grows in, or, with less motion, fading.
func (cm *contentMotion) paintIcon(p *Painter, v float32, s *SVG, r Rect, c style.Color) {
	saved, savedXF := p.opacity, p.xf
	defer func() { p.opacity, p.xf = saved, savedXF }()
	scaled := func(k float32) {
		p.xf = savedXF
		if !cm.still && k != 1 {
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			m := scene.Translation(cx, cy).Mul(scene.Scaling(k, k)).Mul(scene.Translation(-cx, -cy))
			p.xf = savedXF.Mul(m.Pixels(p.scale))
		}
	}
	if old, ok := cm.oldSrc.(*SVG); ok && old != nil {
		p.opacity = saved * (1 - v)
		scaled(1 - 0.5*v)
		p.Icon(old, r, cm.oldColor)
	}
	p.opacity = saved * v
	scaled(0.5 + 0.5*v)
	p.Icon(s, r, c)
}

// paintImage paints a picture changing to src, v of the way, fitted in r
// as fit says: the old fading out as the new fades in.
func (cm *contentMotion) paintImage(p *Painter, v float32, src ImageSource, r Rect, fit Fit) {
	saved := p.opacity
	defer func() { p.opacity = saved }()
	if cm.oldSrc != nil {
		p.opacity = saved * (1 - v)
		p.Image(cm.oldSrc, r, fit)
	}
	p.opacity = saved * v
	p.Image(src, r, fit)
}

// contentMoving returns how far the content transition of id has come,
// and the transition, if it moves.
func (e *engine) contentMoving(id nodeID) (contentNode, float32, bool) {
	if e.n(id).flags&flagMoving == 0 {
		return nil, 0, false
	}
	x := e.ext[id]
	if x == nil || x.more.content == nil || x.more.motion == nil || x.more.motion.tracks[propContent] == nil {
		return nil, 0, false
	}
	return x.more.content, float32(x.more.motion.tracks[propContent].value[0]), true
}
