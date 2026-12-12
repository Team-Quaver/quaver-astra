package ui

// The runs of a RichText have tooltips of their own, given as anywhere
// (Element.Tooltip, TooltipBase): a tip shows by the run's first line
// while the pointer rests on its words, or as the keyboard's focus comes
// to it, a link, and goes as they leave it; from one run to the next, the
// next shows at once.

// tipLink returns the run whose tip shows: the one the pointer is on, or
// with focus, the link with the keyboard's focus; -1 for none.
func (tn *textNode) tipLink(focus bool) int {
	k := tn.hover
	if focus {
		k = tn.fl
	}
	if k < 0 || k >= len(tn.runs) || tn.runs[k] == 0 {
		return -1
	}
	if x := tn.e.ext[tn.runs[k]]; x == nil || x.desc == "" && tn.tipLook(k) == nil {
		return -1
	}
	return k
}

// tipLook returns the function making the tip of run k, as TooltipBase
// gave it, nil for the theme's look.
func (tn *textNode) tipLook(k int) func(tip Element) {
	if t, ok := tn.e.tips.(*tipState); ok && t.looks != nil {
		return t.looks[tn.runs[k]]
	}
	return nil
}

// linkTip returns what the tip of run k says, how it looks (nil for the
// theme's look), and the box of the run's first line in the window.
func (tn *textNode) linkTip(k int) (string, func(tip Element), Rect) {
	s := tn.e.ext[tn.runs[k]].desc
	start := 0
	if k > 0 && k-1 < len(tn.ends) {
		start = tn.ends[k-1]
	}
	lay, l, top := tn.layout()
	box := tn.shownLinkBox(k, linkBox(lay, tn.e.absRect(tn.id), l, top, start, tn.ends[k], true))
	return s, tn.tipLook(k), box
}
