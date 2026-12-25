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

// BindEval binds x, a property given a function, signal or memo, in a
// layer of its own: the binding writes its one property as what it
// reads changes.
func (h *styleHost) BindEval(id, gen uint32, x style.Attr) {
	el := Element{(*Context)(h), nodeID(id), gen}
	k := el.c.e.addLayer(el.id, true)
	op := sa.OpOf(&x)
	again := false
	reactive.Bind(func() restyled {
		e := el.c.e
		t := &e.styles
		m := t.takeEval()
		defer t.giveEval(m)
		op.Eval(m.p(), x)
		// The style of the value before, if the same; else one of its own
		// (fresh), as a value changing each frame is no other's. Among
		// other layers, which alone hold it, one changed in place (own).
		v := e.boundStyle(el, k)
		if id := el.node(); id != 0 && e.n(id).styled == appLayers {
			var changed bool
			v, changed = t.ownChanged(v, m)
			if again && !changed {
				return restyled{}
			}
		} else if v == 0 || !t.valid(v) || !t.get(v).equal(m) {
			v = t.fresh(m)
		}
		r := el.setBound(k, v, again)
		again = true
		return r
	}, restyleTo)
}

// BindWhen binds x, a When: one binding of its condition, switching its
// attributes, decoded once, on and off.
func (h *styleHost) BindWhen(id, gen uint32, x style.Attr) {
	el := Element{(*Context)(h), nodeID(id), gen}
	k := el.c.e.addLayer(el.id, true)
	_, _, p := sa.Words(x)
	w := (*sa.When)(p)
	again := false
	reactive.Bind(func() restyled {
		v := uint32(0)
		if sa.Read[bool](w.Src, w.Cond) {
			v = el.c.e.styles.bundleID(w.Then)
		}
		r := el.setBound(k, v, again)
		again = true
		return r
	}, restyleTo)
}

// BindDynamic binds x, a Dynamic: one binding giving attributes anew.
func (h *styleHost) BindDynamic(id, gen uint32, x style.Attr) {
	el := Element{(*Context)(h), nodeID(id), gen}
	k := el.c.e.addLayer(el.id, true)
	src, _, fn := sa.Words(x)
	again := false
	var ping [2]uint32
	reactive.Bind(func() restyled {
		e := el.c.e
		x := sa.Read[style.Attr](sa.Src(src), fn)
		id := el.node()
		own := id != 0 && e.n(id).styled == appLayers
		var pp *[2]uint32
		if !own && !(inspectorBuilt && e.insp != nil) {
			pp = &ping
		}
		r := el.setBound(k, e.styles.dynamicID(x, e.boundStyle(el, k), own, pp), again)
		again = true
		return r
	}, restyleTo)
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

// dynamicID returns the id of the style of x, given by a Dynamic's
// function, read now: a bundle of constants made once is interned once,
// as its id is kept in it.
//
// A bundle made as the function ran is in a style of its own, prev, the
// one before, kept if the same: among other layers (own), changed in
// place (styleTable.own).
func (t *styleTable) dynamicID(x style.Attr, prev uint32, own bool, ping *[2]uint32) uint32 {
	op := sa.OpOf(&x)
	if op == nil {
		return 0
	}
	if op.Kind == sa.KindPlain {
		attrs := [1]style.Attr{x}
		if v, ok := t.internConstAttrs(attrs[:]); ok {
			return v
		}
	}
	if op.Kind == sa.KindBundle {
		_, _, p := sa.Words(x)
		if b := (*sa.Bundle)(p); b.Parts == nil {
			if c := b.Cache.Load(); b.Consts == nil || b.Decoded() != nil || c != 0 {
				return t.bundleID(b)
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
				return v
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
				if oldID := ping[pi]; oldID != 0 && t.valid(oldID) && t.hashed[oldID&styleSlotMask] == hashOwn {
					slot := oldID & styleSlotMask
					if nextGen := (t.gens[slot] + 1) & styleGenMask; nextGen != 0 {
						m := &t.list[slot]
						*m = cstyle{}
						sa.DecodeConsts(m.p(), b.Consts)
						if sa.HasStates(m.p()) {
							t.canonStates(m)
						}
						if prev != 0 && t.valid(prev) && t.get(prev).equal(m) {
							return prev
						}
						if !t.logical && m.anyLogical() {
							t.logical = true
						}
						t.updateMeta(slot)
						t.gens[slot] = nextGen
						id := slot | uint32(nextGen)<<styleSlotBits
						ping[pi] = id
						return id
					}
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
				return prev
			}
			id := t.commit(slot, 0)
			if ping != nil {
				t.hashed[slot] = hashOwn
				ping[pi] = id
			}
			return id
		}
	}
	m := t.take()
	t.decodeAll(m, x)
	v := t.internp(m)
	t.give()
	return v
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

// restyled is the style a binding of Style interned, for the element,
// and the serial of the table it named a style of: a binding's last,
// kept, names none of a table compacted since (compactStyles).
type restyled struct {
	el            Element
	style, serial uint32
}

// setBound sets layer k of the element's style, which a binding redoes,
// to the style v. Run again in a flush (again), the binding of a layer
// among others leaves the layers to merge as the flush ends (queueLayer),
// and the element's style as it is until then.
func (el Element) setBound(k int, v uint32, again bool) restyled {
	id := el.node()
	if id == 0 {
		// Gone, or its id another's: the binding outlived it.
		return restyled{el: el}
	}
	e := el.c.e
	if again && e.n(id).styled == appLayers && reactive.Flushing() {
		e.queueLayer(id, k, v)
		return restyled{}
	}
	return restyled{el, e.setLayer(id, k, v), uint32(e.styles.serial)}
}

// restyleTo sets the style a binding of Style interned, while its
// element lasts.
func restyleTo(r restyled) {
	if id := r.el.node(); id != 0 {
		r.el.c.e.setStyle(id, r.style)
	}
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
