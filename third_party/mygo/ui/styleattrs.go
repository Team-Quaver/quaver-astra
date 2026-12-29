package ui

import (
	"unsafe"

	"github.com/egoist/mygo/internal/reactive"
	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// Style gives the element style attributes (package style, imported as
// s), over the widget's own style and those given before, later
// attributes winning over earlier ones:
//
//	ui.Box().Style(card, s.Width(240), s.When(selected, picked))
//
// Constants (properties, states, bundles made with s.Of) are decoded
// into one layer of the element's style. An attribute given a function,
// signal or memo makes one binding, which writes its one property as
// what it reads changes; s.When makes one binding of its condition,
// switching attributes decoded once; s.Dynamic one binding giving
// attributes anew. Each stays where it was given among the others: a
// constant given after it still wins.
func (el Element) Style(attrs ...style.Attr) Element {
	if id := el.node(); id != 0 {
		el.c.e.applyStyle(el, id, attrs)
	}
	return el
}

// applyStyle gives the element el, id, the attributes, as Style.
//
// Attributes are decoded into the table's scratch styles (take), not
// into a style on the stack: an op's code is called through a function
// value, which would make it escape, and the list passed by value to
// it, so that the list stays on the caller's stack.
func (e *engine) applyStyle(el Element, id nodeID, attrs []style.Attr) {
	t := &e.styles
	if len(attrs) > 0 && len(attrs) <= attrCacheMax {
		if v, ok := t.internConstAttrs(attrs); ok {
			e.setStyle(id, e.setLayer(id, e.addLayer(id, false), v))
			return
		}
	}
	// The constants given in a row go into one layer: one bundle, as most
	// elements are given, by its id; more, decoded into m.
	var m *cstyle
	var one *sa.Bundle
	flush := func() {
		var v uint32
		switch {
		case m != nil:
			v = t.internp(m)
			t.give()
			m = nil
		case one != nil:
			v = t.bundleID(one)
			one = nil
		default:
			return
		}
		e.setStyle(id, e.setLayer(id, e.addLayer(id, false), v))
	}
	// run returns m, made of the bundle given before it if any.
	run := func() *cstyle {
		if m == nil {
			m = t.take()
			if one != nil {
				*m, one = *(*cstyle)(one.Resolved()), nil
			}
		}
		return m
	}
	for i := range attrs {
		x := attrs[i]
		op := sa.OpOf(&x)
		if op == nil {
			continue
		}
		_, _, p := sa.Words(x)
		switch op.Kind {
		case sa.KindPlain, sa.KindState:
			t.decode(run(), x)
		case sa.KindBundle:
			b := (*sa.Bundle)(p)
			switch {
			case b.Parts != nil:
				flush()
				e.applyStyle(el, id, b.Parts)
			case m == nil && one == nil:
				one = b
			default:
				t.merge(run(), (*cstyle)(b.Resolved()))
			}
		default:
			// Reactive, When, Dynamic and live attributes bind through
			// their ops (styleHost's methods), which an app links only as
			// it makes one.
			flush()
			op.Bind((*styleHost)(el.c), uint32(id), el.gen, x)
		}
	}
	flush()
}

// internConstAttrs looks up or interns a short list of constant plain/bundle
// attributes in styleTable.attrCache, bypassing scratch zeroing, decoding,
// and full cstyle hashing on cache hits.
func (t *styleTable) internConstAttrs(attrs []style.Attr) (uint32, bool) {
	n := len(attrs)
	if n == 1 {
		x := attrs[0]
		op := sa.OpOf(&x)
		if op == nil {
			return 0, false
		}
		if op.Kind == sa.KindBundle {
			_, _, p := sa.Words(x)
			b := (*sa.Bundle)(p)
			if b.Parts != nil {
				return 0, false
			}
			return t.bundleID(b), true
		}
	}
	h := uint64(n) * 0x9e3779b97f4a7c15
	for i := range attrs {
		x := attrs[i]
		op := sa.OpOf(&x)
		if op == nil {
			return 0, false
		}
		a, b, p := sa.Words(x)
		switch op.Kind {
		case sa.KindPlain:
			if p != nil {
				return 0, false
			}
		case sa.KindBundle:
			if (*sa.Bundle)(p).Parts != nil {
				return 0, false
			}
		default:
			return 0, false
		}
		h = h*0xbf58476d1ce4e5b9 ^ uint64(uintptr(unsafe.Pointer(op))) ^ a*0x94d049bb133111eb ^ b*0x517cc1b727220a95 ^ uint64(uintptr(p))
		h ^= h >> 30
	}
	if t.attrCache == nil {
		t.attrCache = new([attrCacheSize]attrCacheEntry)
	}
	ce := &t.attrCache[h&(attrCacheSize-1)]
	if ce.id != 0 && int(ce.n) == n {
		match := true
		for i := range attrs {
			if ce.attrs[i] != attrs[i] {
				match = false
				break
			}
		}
		if match {
			return ce.id - 1, true
		}
	}
	m := t.take()
	for i := range attrs {
		t.decode(m, attrs[i])
	}
	v := t.internp(m)
	t.give()
	oldN := int(ce.n)
	ce.n = uint8(n)
	ce.id = v + 1
	copy(ce.attrs[:n], attrs)
	for i := n; i < oldN; i++ {
		ce.attrs[i] = style.Attr{}
	}
	return v, true
}

// styleHost is a window's Context as the host of the attributes that
// change on its elements (styleattr.Host): their ops reach the bindings
// below through its methods.
type styleHost Context

// hostElement returns the element id of generation gen in the window of
// h, a styleHost.
func hostElement(h sa.Host, id, gen uint32) Element {
	return Element{(*Context)(h.(*styleHost)), nodeID(id), gen}
}

type evalStyleBinding struct {
	eff   reactive.RunnerEffect
	x     style.Attr
	el    Element
	k     int32
	again bool
}

func (b *evalStyleBinding) RunEffect() {
	e := b.el.c.e
	t := &e.styles
	m := t.takeEval()
	defer t.giveEval(m)
	sa.OpOf(&b.x).Eval(m.p(), b.x)
	nid := b.el.node()
	if nid == 0 {
		return
	}
	// The style of the value before, if the same; else one of its own
	// (fresh), as a value changing each frame is no other's. Among
	// other layers, which alone hold it, one changed in place (own).
	k := int(b.k)
	v := e.boundStyle(b.el, k)
	layered := e.n(nid).styled == appLayers
	if layered {
		var changed bool
		v, changed = t.ownChanged(v, m)
		if b.again && !changed {
			return
		}
		if b.again && reactive.Flushing() {
			e.queueLayer(nid, k, v)
			return
		}
	} else if v == 0 || !t.valid(v) || !t.get(v).equal(m) {
		v = t.fresh(m)
	}
	u := reactive.EnterUntrack()
	defer reactive.ExitUntrack(u)
	e.setStyle(nid, e.setLayer(nid, k, v))
	b.again = true
}

// BindEval binds x, a property given a function, signal or memo, in a
// layer of its own: the binding writes its one property as what it
// reads changes.
func (h *styleHost) BindEval(id, gen uint32, x style.Attr) {
	el := Element{(*Context)(h), nodeID(id), gen}
	k := el.c.e.addLayer(el.id, true)
	b := &evalStyleBinding{x: x, el: el, k: int32(k)}
	reactive.InitRunnerEffect(&b.eff, b)
}

type whenStyleBinding struct {
	eff   reactive.RunnerEffect
	w     *sa.When
	el    Element
	k     int32
	last  bool
	wrote bool
}

func (b *whenStyleBinding) RunEffect() {
	on := sa.Read[bool](b.w.Src, b.w.Cond)
	if b.wrote && on == b.last {
		return
	}
	nid := b.el.node()
	if nid == 0 {
		return
	}
	e := b.el.c.e
	var v uint32
	if on {
		v = e.styles.bundleID(b.w.Then)
	}
	if b.wrote && e.n(nid).styled == appLayers && reactive.Flushing() {
		e.queueLayer(nid, int(b.k), v)
		b.last, b.wrote = on, true
		return
	}
	u := reactive.EnterUntrack()
	defer reactive.ExitUntrack(u)
	e.setStyle(nid, e.setLayer(nid, int(b.k), v))
	b.last, b.wrote = on, true
}

// BindWhen binds x, a When: one binding of its condition, switching its
// attributes, decoded once, on and off.
func (h *styleHost) BindWhen(id, gen uint32, x style.Attr) {
	el := Element{(*Context)(h), nodeID(id), gen}
	k := el.c.e.addLayer(el.id, true)
	_, _, p := sa.Words(x)
	w := (*sa.When)(p)
	b := &whenStyleBinding{w: w, el: el, k: int32(k)}
	reactive.InitRunnerEffect(&b.eff, b)
}

type dynamicStyleBinding struct {
	eff   reactive.RunnerEffect
	fn    unsafe.Pointer
	el    Element
	ping  [2]uint32
	k     int32
	src   sa.Src
	again bool
}

func (b *dynamicStyleBinding) RunEffect() {
	e := b.el.c.e
	x := sa.Read[style.Attr](b.src, b.fn)
	nid := b.el.node()
	if nid == 0 {
		return
	}
	n := e.n(nid)
	own := n.styled == appLayers
	var pp *[2]uint32
	if !own && !(inspectorBuilt && e.insp != nil) {
		pp = &b.ping
	}
	k := int(b.k)
	prev := e.boundStyle(b.el, k)
	// dynamicIDDiff must run tracked because decodeAll evaluates reactive
	// attributes (When, Dynamic, reactive properties) inside x.
	v, diff, hasDiff := e.styles.dynamicIDDiff(x, prev, own, pp, n)
	if own && b.again && reactive.Flushing() {
		e.queueLayer(nid, k, v)
		return
	}
	u := reactive.EnterUntrack()
	defer reactive.ExitUntrack(u)
	if !own {
		n.app = v
		st := e.composeStyle(nid)
		if hasDiff && st == v {
			e.setStyleDiff(nid, st, prev, diff, true)
		} else {
			e.setStyle(nid, st)
		}
	} else {
		e.setStyle(nid, e.setLayer(nid, k, v))
	}
	b.again = true
}

// BindDynamic binds x, a Dynamic: one binding giving attributes anew.
func (h *styleHost) BindDynamic(id, gen uint32, x style.Attr) {
	el := Element{(*Context)(h), nodeID(id), gen}
	k := el.c.e.addLayer(el.id, true)
	src, _, fn := sa.Words(x)
	b := &dynamicStyleBinding{
		fn:  fn,
		el:  el,
		k:   int32(k),
		src: sa.Src(src),
	}
	reactive.InitRunnerEffect(&b.eff, b)
}

// take returns a scratch style of the table to decode attributes into,
// empty, until give gives it back: the last taken first.
func (t *styleTable) take() *cstyle {
	if t.taken == len(t.scratch) {
		t.scratch = append(t.scratch, new(cstyle))
	}
	m := t.scratch[t.taken]
	t.taken++
	*m = cstyle{}
	return m
}

// give gives back the scratch style taken last.
func (t *styleTable) give() { t.taken-- }

// takeEval returns a zeroed scratch style for BindEval; callers must pair it
// with giveEval and only write through styleattr ops.
func (t *styleTable) takeEval() *cstyle {
	if t.evalTaken == len(t.evalScratch) {
		t.evalScratch = append(t.evalScratch, new(cstyle))
	}
	m := t.evalScratch[t.evalTaken]
	t.evalTaken++
	return m
}

// giveEval clears only the units written into m and returns it to evalScratch.
func (t *styleTable) giveEval(m *cstyle) {
	sa.ClearSet(m.p())
	t.evalTaken--
}

// decode writes x, a constant, into m, the styles of its states joined
// into those of m.
func (t *styleTable) decode(m *cstyle, x style.Attr) {
	op := sa.OpOf(&x)
	if op == nil {
		return
	}
	_, _, p := sa.Words(x)
	switch op.Kind {
	case sa.KindPlain:
		if op.WordSize != 0 {
			sa.PutWordsFast(m.p(), &x)
		} else {
			op.Decode(m.p(), x)
		}
	case sa.KindBundle:
		t.merge(m, (*cstyle)((*sa.Bundle)(p).Resolved()))
	case sa.KindState:
		at := (*unsafe.Pointer)(unsafe.Add(m.p(), op.Off))
		*at = t.Join(*at, (*sa.Bundle)(p).Resolved())
		sa.Mark(m.p(), uint(op.Unit))
	}
}

// decodeAll writes x into m, reading what changes now, tracked: the
// value of a function given to a property, a When's condition, the
// attributes of a Dynamic, as a Dynamic's binding decodes what it gives.
func (t *styleTable) decodeAll(m *cstyle, x style.Attr) {
	op := sa.OpOf(&x)
	if op == nil {
		return
	}
	a, _, p := sa.Words(x)
	switch op.Kind {
	case sa.KindPlain, sa.KindState:
		t.decode(m, x)
	case sa.KindBundle:
		b := (*sa.Bundle)(p)
		if b.Parts == nil {
			t.decode(m, x)
			return
		}
		for _, y := range b.Parts {
			t.decodeAll(m, y)
		}
	case sa.KindReactive:
		op.Eval(m.p(), x)
	case sa.KindWhen:
		w := (*sa.When)(p)
		if sa.Read[bool](w.Src, w.Cond) {
			t.merge(m, (*cstyle)(w.Then.Resolved()))
		}
	case sa.KindDynamic:
		t.decodeAll(m, sa.Read[style.Attr](sa.Src(a), p))
	case sa.KindLive:
		panic("ui: ui." + op.Name + " given by s.Dynamic: give it to Style")
	}
}

// dynamicIDDiff returns the id of the style of x, given by a Dynamic's
// function, read now, along with the exact unit diff when a single-layer
// ping-pong slot was updated with matching set mask and no states.
func (t *styleTable) dynamicIDDiff(x style.Attr, prev uint32, own bool, ping *[2]uint32, n *node) (id uint32, diff [sa.MaskWords]uint64, hasDiff bool) {
	op := sa.OpOf(&x)
	if op == nil {
		return 0, diff, false
	}
	if op.Kind == sa.KindPlain {
		attrs := [1]style.Attr{x}
		if v, ok := t.internConstAttrs(attrs[:]); ok {
			return v, diff, false
		}
	}
	if op.Kind == sa.KindBundle {
		_, _, p := sa.Words(x)
		if b := (*sa.Bundle)(p); b.Parts == nil {
			if c := b.Cache.Load(); b.Consts == nil || b.Decoded() != nil || c != 0 {
				return t.bundleID(b), diff, false
			}
			// Mark this bundle as seen once: a fresh s.Of(...) created per call
			// is only seen once and stays uninterned; a reused bundle (such as
			// package-level styles returned from a Dynamic switch) is interned
			// and cached on its second use.
			b.Cache.CompareAndSwap(0, 1)
			// A bundle made as the function ran, as s.Of in it makes one
			// each time: decoded in the slot a style of its own would take
			// (fresh), not looked for among the others, and kept as the
			// style before it if the same.
			if own {
				m := t.take()
				sa.DecodeConsts(m.p(), b.Consts)
				v := t.own(prev, m)
				t.give()
				return v, diff, false
			}
			// Single-layer Dynamic: ping-pong between two hashOwn slots so
			// per-frame style updates don't churn the table or trigger sweeps
			// while keeping prev intact for restyle's styleDiff.
			pi := 0
			if ping != nil {
				if ping[0] != prev && ping[1] != prev {
					// The element holds neither: they are another's, or
					// will be, as after a compaction (compactStyles).
					*ping = [2]uint32{}
				}
				if ping[0] == prev {
					pi = 1
				}
				if slot, nextGen, ok := reusablePingSlot(t, n, ping[pi]); ok {
					m := &t.list[slot]
					if sa.HasStates(m.p()) {
						sa.ClearSet(m.p())
						sa.DecodeConsts(m.p(), b.Consts)
					} else {
						// No prior states in m: every plain op overwrites its
						// unit cleanly, so clear only units dropped since the
						// slot's last use (0 work in steady state).
						oldMask := m.set
						m.set = [sa.MaskWords]uint64{}
						sa.DecodeConsts(m.p(), b.Consts)
						stale := [sa.MaskWords]uint64{
							oldMask[0] &^ m.set[0],
							oldMask[1] &^ m.set[1],
							oldMask[2] &^ m.set[2],
						}
						if stale != ([sa.MaskWords]uint64{}) {
							sa.ClearMask(m.p(), &stale)
						}
					}
					hasStates := sa.HasStates(m.p())
					if hasStates {
						t.canonStates(m)
					}
					metaUpdated := false
					if prev != 0 && t.valid(prev) {
						prevSlot := prev & styleSlotMask
						ps := t.get(prev)
						if !hasStates && !sa.HasStates(ps.p()) && ps.set == m.set {
							diff = sa.DiffSetUnits(ps.p(), m.p())
							if diff == ([sa.MaskWords]uint64{}) {
								t.meta[slot] = t.meta[prevSlot]
								return prev, diff, false
							}
							hasDiff = true
							metaUpdated = t.patchMetaFromDiff(slot, prevSlot, m, diff)
						} else if ps.equal(m) {
							t.meta[slot] = t.meta[prevSlot]
							return prev, diff, false
						}
					}
					if !t.logical && (hasStates || hasLogicalUnit(m)) && m.anyLogical() {
						t.logical = true
					}
					if !metaUpdated {
						t.updateMeta(slot)
					}
					id = t.advancePing(slot, nextGen)
					ping[pi] = id
					return id, diff, hasDiff
				}
			}
			slot := t.reserve()
			m := &t.list[slot]
			sa.DecodeConsts(m.p(), b.Consts)
			if sa.HasStates(m.p()) {
				t.canonStates(m)
			}
			if prev != 0 && t.valid(prev) && t.get(prev).equal(m) {
				t.unreserve(slot)
				return prev, diff, false
			}
			id = t.commit(slot, 0)
			if ping != nil {
				t.hashed[slot] = hashOwn
				ping[pi] = id
			}
			return id, diff, false
		}
	}
	m := t.take()
	t.decodeAll(m, x)
	v := t.internp(m)
	t.give()
	return v, diff, false
}

// bundleID returns the id of the style of b, a bundle of constants,
// which it keeps in b for the next element given it in this window.
func (t *styleTable) bundleID(b *sa.Bundle) uint32 {
	if c := b.Cache.Load(); c>>32 == t.serial && t.valid(uint32(c)) {
		return uint32(c)
	}
	var id uint32
	if m := b.Decoded(); m != nil || b.Consts == nil {
		id = t.internp((*cstyle)(m))
	} else {
		// Its attributes, not decoded yet, decoded where it is used, as a
		// Dynamic's function makes a bundle each time it runs: nothing of
		// it is kept but its id.
		m := t.take()
		sa.DecodeConsts(m.p(), b.Consts)
		id = t.internp(m)
		t.give()
	}
	b.Cache.Store(t.serial<<32 | uint64(id))
	return id
}

// with returns the id of the style of id with the constant attributes
// over it.
func (t *styleTable) with(id uint32, attrs ...style.Attr) uint32 {
	m := t.take()
	*m = *t.get(id)
	for _, x := range attrs {
		t.decodeConst(m, x)
	}
	v := t.internp(m)
	t.give()
	return v
}

// styleID returns the id of the constant attributes.
func (t *styleTable) styleID(attrs ...style.Attr) uint32 {
	if len(attrs) == 1 {
		if op := sa.OpOf(&attrs[0]); op != nil && op.Kind == sa.KindBundle {
			if _, _, p := sa.Words(attrs[0]); (*sa.Bundle)(p).Parts == nil {
				return t.bundleID((*sa.Bundle)(p))
			}
		}
	}
	m := t.take()
	for _, x := range attrs {
		t.decodeConst(m, x)
	}
	v := t.internp(m)
	t.give()
	return v
}

// resolve returns the style the constant attributes make, for what reads
// a style but shows no element (ShapeText).
func (t *styleTable) resolveAttrs(attrs ...style.Attr) cstyle {
	m := t.take()
	for _, x := range attrs {
		t.decodeConst(m, x)
	}
	r := *m
	t.give()
	return r
}

// constant reports whether x is a constant: a property, a state, or a
// bundle of constants.
func constant(x style.Attr) bool {
	op := sa.OpOf(&x)
	switch {
	case op == nil, op.Kind == sa.KindPlain, op.Kind == sa.KindState:
		return true
	case op.Kind == sa.KindBundle:
		_, _, p := sa.Words(x)
		return (*sa.Bundle)(p).Parts == nil
	}
	return false
}

// describeAttr names an attribute that is not a constant.
func describeAttr(x style.Attr) string {
	op := sa.OpOf(&x)
	switch op.Kind {
	case sa.KindReactive:
		return "s." + op.Name + " given a function, signal or memo"
	case sa.KindBundle:
		return "a bundle of attributes that change"
	case sa.KindLive:
		return "ui." + op.Name
	}
	return "s." + op.Name
}

// resolved returns the style the constant attributes make outside a
// window (ShapeText), in a style of its own.
func resolved(attrs ...style.Attr) cstyle {
	m := new(cstyle)
	for _, x := range attrs {
		if !constant(x) {
			panic("ui: " + describeAttr(x) + " in a style that is constant")
		}
		op := sa.OpOf(&x)
		if op == nil {
			continue
		}
		_, _, p := sa.Words(x)
		switch op.Kind {
		case sa.KindPlain:
			op.Decode(m.p(), x)
		case sa.KindBundle:
			sa.Merge(m.p(), (*sa.Bundle)(p).Resolved(), sa.Fresh)
		case sa.KindState:
			at := (*unsafe.Pointer)(unsafe.Add(m.p(), op.Off))
			*at = sa.Fresh.Join(*at, (*sa.Bundle)(p).Resolved())
			sa.Mark(m.p(), uint(op.Unit))
		}
	}
	return *m
}

// baseStyle sets a widget's own style, under the app's: Style merges
// over it. Its attributes are constants.
func (el Element) baseStyle(attrs ...style.Attr) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.n(id).base = e.styles.styleID(attrs...)
		e.setStyle(id, e.composeStyle(id))
	}
	return el
}

// BaseStyle sets the element's own style, which Style merges over, as a
// widget's: for a component outside package ui that makes an element its
// caller styles, as a chart's plot and its area. It replaces the base
// style set before it, and stays under what Style sets, before or after:
// a Width or Height Style sets takes the place of its MaxWidth or
// MaxHeight along that axis, unless it is a size of the content (Auto,
// MinContent, MaxContent, Fit).
// As a widget's, its paddings, gaps and sizes are made for a Spacing of 4
// and scale with the window's theme's (Theme.Spacing). Its attributes
// are constants: properties, states and bundles of them.
func (el Element) BaseStyle(attrs ...style.Attr) Element { return el.baseStyle(attrs...) }

// The attributes of package ui's own properties: their values are ui's
// (a *Transition, a Gradient) or their code is (text strokes and
// shadows), which an app links only as it makes them.

var animateOp = sa.Op{Name: "Animate", Unit: sa.UTransition, Decode: func(d unsafe.Pointer, x style.Attr) {
	_, _, p := sa.Words(x)
	var v TransitionValue
	if p != nil {
		v = (*Transition)(p)
	}
	sa.Put(d, sa.OffTransition, sa.UTransition, v)
}}

// Animate animates the changes of the element's style with t: of its
// states', its bindings', the theme's, and its Enter and Exit.
// Animate(nil) takes away a widget's, as a menu that should not move.
//
//	var tile = s.Of(s.Radius(8), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
//		s.Hover(s.Y(-4)))
func Animate(t *Transition) style.Attr {
	return sa.Make(&animateOp, 0, 0, unsafe.Pointer(t))
}

var gradientOps = [2]sa.Op{
	{Name: "GradientFill", Unit: sa.UGradient, Decode: func(d unsafe.Pointer, x style.Attr) {
		_, _, p := sa.Words(x)
		sa.Put(d, sa.OffGradient, sa.UGradient, *(*Gradient)(p))
	}},
	{Name: "BorderGradient", Unit: sa.UBorderGradient, Decode: func(d unsafe.Pointer, x style.Attr) {
		_, _, p := sa.Words(x)
		sa.Put(d, sa.OffBorderGradient, sa.UBorderGradient, *(*Gradient)(p))
	}},
}

// GradientFill paints the element's background with g, a LinearGradient,
// RadialGradient or ConicGradient, over its Background.
func GradientFill(g Gradient) style.Attr {
	return sa.Make(&gradientOps[0], 0, 0, unsafe.Pointer(&g))
}

// BorderGradient paints the element's border with g, over its
// BorderColor.
func BorderGradient(g Gradient) style.Attr {
	return sa.Make(&gradientOps[1], 0, 0, unsafe.Pointer(&g))
}

var textStrokeOp = sa.Op{Name: "TextStroke", Unit: sa.UTextStroke, Decode: func(d unsafe.Pointer, x style.Attr) {
	_, _, p := sa.Words(x)
	sa.Put(d, sa.OffTextStroke, sa.UTextStroke, *(*textStroke)(p))
}}

// TextStroke strokes the outlines of the glyphs width DIPs wide in c,
// under their fill, as CSS's -webkit-text-stroke with paint-order: stroke
// fill: half of it shows outside the glyphs, a halo that keeps a label
// readable over what is behind it. The text of the elements inside takes
// it too, unless it sets its own.
//
//	ui.Text("Sale").Style(ui.TextStroke(2, s.Palette.Background))
func TextStroke(width float32, c style.Color) style.Attr {
	linkTextStrokes()
	st := textStroke{width: max(width, 0), color: c}
	return sa.Make(&textStrokeOp, 0, 0, unsafe.Pointer(&st))
}

var textShadowOp = sa.Op{Name: "TextShadow", Unit: sa.UTextShadow, Decode: func(d unsafe.Pointer, x style.Attr) {
	_, _, p := sa.Words(x)
	sa.Put(d, sa.OffTextShadow, sa.UTextShadow, *(*textShadow)(p))
}}

// TextShadow casts a shadow of the shapes of the glyphs, offset by x and
// y DIPs and blurred by blur, in c, as CSS's text-shadow: a caption over
// a photo. The text of the elements inside takes it too, unless it sets
// its own.
//
//	ui.Text("Sale").Style(ui.TextShadow(0, 2, 3, s.Palette.Accent))
func TextShadow(x, y, blur float32, c style.Color) style.Attr {
	linkTextShadows()
	sh := textShadow{x: x, y: y, blur: max(blur, 0), color: c}
	return sa.Make(&textShadowOp, 0, 0, unsafe.Pointer(&sh))
}

var naturalOp = sa.Op{Name: "natural", Unit: sa.UNatural, Decode: func(d unsafe.Pointer, x style.Attr) {
	a, _, _ := sa.Words(x)
	sa.Put(d, sa.OffNatural, sa.UNatural, a != 0)
}}

// naturalAttr says the widget's Width and Height are the size of what it
// shows (cstyle.natural).
func naturalAttr(on bool) style.Attr {
	var a uint64
	if on {
		a = 1
	}
	return sa.Make(&naturalOp, a, 0, nil)
}

// decodeConst writes x into m as decode does, panicking for an attribute
// that is not a constant.
func (t *styleTable) decodeConst(m *cstyle, x style.Attr) {
	if !constant(x) {
		panic("ui: " + describeAttr(x) + " in a style that is constant")
	}
	t.decode(m, x)
}

// under returns the id of the style of id over the constant attribute x.
func (t *styleTable) under(x style.Attr, id uint32) uint32 {
	m := t.take()
	t.decodeConst(m, x)
	t.merge(m, t.get(id))
	v := t.internp(m)
	t.give()
	return v
}

// over returns the id of the constant attribute x over the style of id.
func (t *styleTable) over(id uint32, x style.Attr) uint32 {
	m := t.take()
	t.merge(m, t.get(id))
	t.decodeConst(m, x)
	v := t.internp(m)
	t.give()
	return v
}

// setPose sets the pose of s, every part of it.
func (s *cstyle) setPose(p style.Transform) {
	s.Pose = p
	for u := uint(sa.UPoseX); u <= sa.UPosePerspective; u++ {
		sa.Mark(s.p(), u)
	}
}

// mark marks units of s set, which the engine wrote.
func (s *cstyle) mark(units ...uint) {
	for _, u := range units {
		sa.Mark(s.p(), u)
	}
}

// baseResolved sets the element's own style to *s, a resolved style, as
// baseStyle sets attributes.
func (el Element) baseResolved(s *cstyle) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.n(id).base = e.styles.internp(s)
		e.setStyle(id, e.composeStyle(id))
	}
	return el
}

// lazyStyle is a style of package ui made on first use: a package
// variable holding one is data, not code run as the program starts, and
// an app that never uses it links none of the attributes it is made of.
type lazyStyle struct {
	make func() style.Attr
	attr style.Attr
	made bool
}

// get returns the style, made the first time.
func (l *lazyStyle) get() style.Attr {
	if !l.made {
		l.attr, l.made = l.make(), true
	}
	return l.attr
}
