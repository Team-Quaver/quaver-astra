//go:build darwin && !ios

package permissionflow

import (
	"strconv"

	"github.com/ebitengine/purego/objc"
)

// A row can also be selected by hand if Settings presents a sheet the
// window server doesn't distinguish. Its button lies under the drag card.
type stepRow struct {
	step                        guideStep
	badge, number, text, button objc.ID
}

func stepClicked(self objc.ID, _ objc.SEL, button objc.ID) {
	f := active
	if f == nil || f.views.target != self {
		return
	}
	for _, row := range f.views.rows {
		if row.button == button {
			step := row.step
			if step == chooseRecent {
				// Let the user get to the card for Choose App… even when
				// macOS doesn't report the picker.
				step = dragApp
			}
			f.progress.selectStep(step)
			f.place(f.view, f.shown)
			return
		}
	}
}

func (f *flow) buildSteps(effect objc.ID) {
	v := &f.views
	// Keep the title and close button visible even on a small screen
	// with long translations.
	v.scroll = class("NSScrollView").Send(sel("alloc")).Send(sel("initWithFrame:"), nsRect{})
	v.scroll.Send(sel("setDrawsBackground:"), false)
	v.scroll.Send(sel("setHasVerticalScroller:"), true)
	v.scroll.Send(sel("setAutohidesScrollers:"), true)
	v.scroll.Send(sel("setScrollerStyle:"), 1) // NSScrollerStyleOverlay
	effect.Send(sel("addSubview:"), v.scroll)
	v.scroll.Send(sel("release"))
	v.body = class("NSView").Send(sel("alloc")).Send(sel("initWithFrame:"), nsRect{})
	v.scroll.Send(sel("setDocumentView:"), v.body)
	v.body.Send(sel("release"))
	box := func(parent objc.ID, radius float64) objc.ID {
		b := newBox(class("NSColor").Send(sel("clearColor")), radius)
		b.Send(sel("setBorderWidth:"), 0.0)
		parent.Send(sel("addSubview:"), b)
		b.Send(sel("release"))
		return b
	}
	v.separator = box(effect, 0)
	v.separator.Send(sel("setFillColor:"), class("NSColor").Send(sel("separatorColor")))
	v.highlight = box(v.body, 10)
	// Tint the fill, not the view: a translucent view inside the panel's
	// visual effect view doesn't draw on every macOS 27 release.
	v.highlight.Send(sel("setFillColor:"), class("NSColor").Send(sel("controlAccentColor")).Send(sel("colorWithAlphaComponent:"), 0.16))
	// Allocate the longest sequence once. The picker can replace a menu
	// item with two rows, or skip the authentication row.
	longest := progress{picker: true, auth: true}
	v.rows = make([]stepRow, len(longest.steps(f.p)))
	for i := range v.rows {
		r := &v.rows[i]
		r.badge = box(v.body, 12)
		r.number = class("NSTextField").Send(sel("labelWithString:"), nsString(strconv.Itoa(i+1)))
		r.number.Send(sel("setFont:"), class("NSFont").Send(sel("boldSystemFontOfSize:"), 13.0))
		centerText(r.number)
		r.text = class("NSTextField").Send(sel("wrappingLabelWithString:"), nsString(""))
		r.text.Send(sel("setFont:"), class("NSFont").Send(sel("systemFontOfSize:"), 14.0))
		r.button = class("NSButton").Send(sel("buttonWithTitle:target:action:"), nsString(""), v.target, sel("selectStep:"))
		r.button.Send(sel("setBordered:"), false)
		v.body.Send(sel("addSubview:"), r.number)
		v.body.Send(sel("addSubview:"), r.text)
		v.body.Send(sel("addSubview:"), r.button)
	}
}

// Lay out from the last step up, measuring the translated labels at their
// actual width. The card stays in its row after a successful drop.
func (f *flow) layoutSteps(w, maxHeight float64) float64 {
	v := &f.views
	if v.width == w && v.maxHeight == maxHeight && v.rendered == f.progress {
		return v.height
	}
	steps := f.progress.steps(f.p)
	color := func(name string) objc.ID { return class("NSColor").Send(sel(name)) }
	accent := color("controlAccentColor")
	textW := w - 2*panelPadding - 40
	y := float64(panelPadding)
	var card, current rect
	for i := len(v.rows) - 1; i >= 0; i-- {
		r := &v.rows[i]
		hide := i >= len(steps)
		for _, view := range []objc.ID{r.badge, r.number, r.text, r.button} {
			view.Send(sel("setHidden:"), hide)
		}
		if hide {
			continue
		}
		if r.step != steps[i] {
			r.step = steps[i]
			text := nsString(r.step.text(f.p, f.name, f.lang))
			r.text.Send(sel("setStringValue:"), text)
			r.button.Send(sel("setAccessibilityLabel:"), text)
		}
		if r.step == f.progress.current {
			r.badge.Send(sel("setFillColor:"), accent)
			r.number.Send(sel("setTextColor:"), color("whiteColor"))
			r.text.Send(sel("setAlphaValue:"), 1.0)
		} else {
			r.badge.Send(sel("setFillColor:"), color("quaternaryLabelColor"))
			r.number.Send(sel("setTextColor:"), color("labelColor"))
			r.text.Send(sel("setAlphaValue:"), 0.78)
		}
		bottom := y
		y += 9
		if r.step == dragApp && (f.progress.current == dragApp || f.progress.current == clickAdd) {
			card = rect{panelPadding + 36, y, textW, cardHeight}
			y += cardHeight + 8
		}
		h := labelHeight(r.text, textW)
		line := max(h, 24)
		setFrame(r.text, rect{panelPadding + 36, y + (line-h)/2, textW, h})
		setFrame(r.badge, rect{panelPadding + 4, y + line - 24, 24, 24})
		setFrame(r.number, rect{panelPadding + 4, y + line - 20, 24, 17})
		y += line + 9
		row := rect{8, bottom, w - 16, y - bottom}
		if r.step == f.progress.current {
			current = row
		}
		setFrame(r.button, row)
		y += 4
	}
	for _, view := range []objc.ID{v.cardBox, v.icon, v.name, v.hand, v.hint, v.card} {
		if view != 0 {
			view.Send(sel("setHidden:"), card.W == 0)
		}
	}
	if card.W > 0 {
		f.layoutCard(card)
	}
	y += 4
	titleW := w - 2*panelPadding - closeSize - 8
	titleH := labelHeight(v.label, titleW)
	setFrame(v.body, rect{0, 0, w, y})
	y = min(y, maxHeight-28-titleH)
	setFrame(v.scroll, rect{0, 0, w, y})
	setFrame(v.highlight, current)
	current.Y -= 8
	current.H += 16
	v.body.Send(sel("scrollRectToVisible:"), current.ns())
	setFrame(v.separator, rect{0, y, w, 1})
	setFrame(v.label, rect{panelPadding + 2, y + 14, titleW, titleH})
	setFrame(v.close, rect{w - panelPadding - closeSize, y + 14 + (titleH-closeSize)/2, closeSize, closeSize})
	h := y + 28 + titleH
	setFrame(v.border, rect{0, 0, w, h})
	v.width, v.height, v.maxHeight, v.rendered = w, h, maxHeight, f.progress
	return h
}
