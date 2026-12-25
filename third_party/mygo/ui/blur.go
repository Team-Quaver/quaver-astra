package ui

// s.Blur: the element renders with its children into a layer (as
// Element.Blur's does), drawn blurred, in any window, with transitions or
// without.

// paintBlur paints id at (x, y) blurred, and reports whether it did: one
// too large for a layer paints as it is.
func (p *Painter) paintBlur(id nodeID, x, y float32) bool {
	e := p.e
	m := e.motionOf(id)
	st, _ := m.blur.(*effectState)
	if st == nil {
		st = &effectState{}
		m.blur = st
	}
	st.blur = e.paintStyle(id).Blur
	own := st
	st = p.copyLayer(st)
	if !p.paintLayer(id, st, x, y) {
		if own.blur <= 0 && !p.copying {
			// Blurred no more: forget what painted into the layer (st.drawn
			// may have been cleared while moving below), and the layer goes.
			e.forgetPaint(id)
			m.blur = nil
		}
		return false
	}
	if e.n(id).flags&flagMoving != 0 {
		// It renders again in each frame its tracks move.
		st.drawn = false
	}
	return true
}
