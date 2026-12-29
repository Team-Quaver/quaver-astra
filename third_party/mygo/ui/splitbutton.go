package ui

import (
	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/style"
)

// SplitButtonParts are the parts of a split button (SplitButton,
// PrimarySplitButton): Group joins Button, which does the action, and
// Arrow, which opens a menu of related actions.
type SplitButtonParts struct {
	// Group holds the two segments and draws the face and the border they
	// share: Disabled on it disables both, Label names it, and its style
	// lays it out among its siblings as a button's does.
	Group Element
	// Button is the leading segment, which does the action: OnClick
	// runs it, from a click or Enter or Space while it has the focus.
	Button Element
	// Arrow is the trailing segment, showing a chevron: Menu gives it
	// the system's menu, PopoverMenuButton one MyGo draws in the window,
	// or MenuBase one the app builds. Assistive technology names it More
	// options until its Label names it otherwise.
	Arrow Element
}

// splitLooks are the looks of split buttons, under the app's: the
// group's, the segments', the line's between them and the arrow's ink,
// plain and primary; faded, a primary one's segments in a window whose
// accent fades (accentFaded), their border inside their padding, as
// PrimaryButton's.
type splitLooks struct {
	group, primary, segment, primarySegment, line, primaryLine style.Attr
	arrow, ink, primaryInk, fadedButton, fadedArrow            style.Attr
}

var splitLooksMade *splitLooks

func splitLooksOf() *splitLooks {
	return looks(&splitLooksMade, func() *splitLooks {
		group := style.Of(
			style.Direction(style.Horizontal), style.Align(style.Stretch), style.NoShrink(true), themedRadius(6),
			style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
		)
		segment := style.Of(
			style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Center), style.Gap(6), style.Padding(6, 14),
			themedRadius(5), style.NoWrap(true),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
			style.Pressed(style.Background(style.Palette.SurfacePressed)),
		)
		return &splitLooks{
			group: group,
			// Without a border, as PrimaryButton.
			primary: style.Of(group,
				style.Background(style.Palette.Accent), style.BorderWidth(0), style.TextColor(style.Palette.AccentText)),
			segment: segment,
			primarySegment: style.Of(segment,
				style.Hover(style.Background(style.Palette.AccentHover)),
				style.Pressed(style.Background(style.Palette.AccentPressed))),
			line:        style.Of(style.Width(1), style.NoShrink(true), style.Background(style.Palette.Border)),
			primaryLine: style.Of(style.Width(1), style.NoShrink(true), style.Background(style.Palette.AccentText.Alpha(0.35))),
			arrow:       style.Padding(6, 8),
			ink:         style.TextColor(style.Palette.TextMuted),
			primaryInk:  style.TextColor(style.Palette.AccentText),
			fadedButton: style.Of(style.PaddingY(5), style.PaddingStart(13), style.PaddingEnd(14)),
			fadedArrow:  style.Of(style.PaddingY(5), style.PaddingStart(8), style.PaddingEnd(7)),
		}
	})
}

// SplitButton returns a button joined to an arrow that opens a menu of
// related actions, as Save beside Save As…: one control drawn as Button
// is, with the face and the border its two segments share and a line
// between them, each lighting up apart as the pointer hovers and presses
// it. Button, its leading segment, shows label and does the action; give
// Arrow, its trailing segment, the menu with Menu, with PopoverMenuButton
// for one MyGo draws in the window, or with MenuBase for one the app
// builds, which opens below the arrow as a menu button's does:
//
//	save := ui.SplitButton("Save")
//	save.Button.OnClick(app.save)
//	save.Arrow.Menu(func(m *ui.Menu) {
//		m.Item("Save As…").OnClick(app.saveAs)
//	})
//
// Or, for a menu the app builds:
//
//	menu := save.Arrow.MenuBase(open)
//	menu.Popup(func(panel ui.Element) {
//		panel.Style(panelStyle)
//		menu.Item().Style(itemStyle).OnClick(app.saveAs).Children(func() { ui.Text("Save As…") })
//	})
//
// It is one stop of Tab, and Left and Right move the focus between its
// segments. Enter and Space click Button while it has the focus, and open
// the menu while Arrow has it, as do Up and Down; Alt+Down opens it from
// Button too. Assistive technology sees a group of a button and a menu
// button, named More options until Arrow's Label names it, expanded while
// its menu shows. Disabled on Group disables the whole control, and on
// Button the action alone, leaving the menu. PrimarySplitButton is one in
// the accent color.
func SplitButton(label string) SplitButtonParts {
	return splitButton(cur(), label, false)
}

// PrimarySplitButton returns a split button (SplitButton) in the accent
// color, for the main action, as PrimaryButton is.
func PrimarySplitButton(label string) SplitButtonParts {
	return splitButton(cur(), label, true)
}

func splitButton(c *Context, label string, primary bool) SplitButtonParts {
	e := c.e
	l := splitLooksOf()
	group, segment, line := l.group, l.segment, l.line
	if primary {
		group, segment, line = l.primary, l.primarySegment, l.primaryLine
	}
	ink := l.ink
	if primary {
		ink = l.primaryInk
	}
	g := c.add(kindBox).baseStyle(group).Role(RoleGroup)
	id := g.id
	// The segments are square where they meet, rounded inside the
	// group's border elsewhere.
	lead, trail := segmentCorners(e, id, 5)
	if primary {
		lead, trail = segmentCorners(e, id, 6)
	}
	p := SplitButtonParts{Group: g}
	var mid, icon Element
	g.Children(func() {
		p.Button = c.add(kindBox).baseStyle(segment, lead).Focusable().Role(RoleButton).Label(label)
		p.Button.Children(func() { Text(label) })
		mid = c.add(kindBox).baseStyle(line)
		p.Arrow = c.add(kindBox).baseStyle(segment, l.arrow, trail).Focusable().Role(RoleButton).
			Label(l10n.MoreOptions)
		p.Arrow.Children(func() { icon = splitArrow(c).baseStyle(splitArrowStyle.get(), ink) })
	})
	if primary {
		// Drawn as a plain one while the window's accent fades.
		fadedLead, fadedTrail := segmentCorners(e, id, 5)
		accentFaded(c, id, func(off bool) {
			if off {
				g.baseStyle(l.group)
				p.Button.baseStyle(l.segment, fadedLead, l.fadedButton)
				mid.baseStyle(l.line)
				p.Arrow.baseStyle(l.segment, fadedTrail, l.fadedArrow)
				icon.baseStyle(splitArrowStyle.get(), l.ink)
				return
			}
			g.baseStyle(group)
			p.Button.baseStyle(segment, lead)
			mid.baseStyle(line)
			p.Arrow.baseStyle(segment, l.arrow, trail)
			icon.baseStyle(splitArrowStyle.get(), ink)
		})
	}
	e.roveIn(id, roveStop)
	arrow := p.Arrow.id
	// Alt+Down opens the menu from Button, as on a menu button.
	p.Button.OnKey(func(k KeyEvent) bool {
		if k.Key != KeyDown || k.Mods != Alt {
			return false
		}
		if x := e.ext[arrow]; x != nil && x.more.onKey != nil && e.n(arrow).flags&(flagDisabled|flagRemoved) == 0 {
			return x.more.onKey(KeyEvent{Key: KeyDown})
		}
		return false
	})
	g.OnKey(func(k KeyEvent) bool {
		switch k.Key {
		case KeyLeft, KeyRight, KeyHome, KeyEnd:
			return e.groupKey(id, k, false)
		}
		return false
	})
	return p
}

// segmentCorners returns the corners of a split button's leading and
// trailing segments, rounded by r on their outer sides: on the right of
// the leading one right to left.
func segmentCorners(e *engine, group nodeID, r float32) (lead, trail style.Attr) {
	lead, trail = style.Radius(r, 0, 0, r), style.Radius(0, r, r, 0)
	if e.rtlAt(group) {
		lead, trail = trail, lead
	}
	return lead, trail
}

// splitArrowStyle is the box of a split button's arrow, 10 DIPs square.
var splitArrowStyle = &lazyStyle{make: func() style.Attr {
	return style.Of(style.Width(10), style.Height(10), style.NoShrink(true), style.AlignSelf(style.Center))
}}

// splitArrow returns the arrow of a split button, as dropArrow's, in its
// text color.
func splitArrow(c *Context) Element {
	el := c.add(kindBox)
	e, id := c.e, el.id
	el.Draw(func(p *Painter, r Rect) {
		var path Path
		path.MoveTo(r.X+r.W*0.1, r.Y+r.H*0.3).LineTo(r.X+r.W*0.5, r.Y+r.H*0.7).LineTo(r.X+r.W*0.9, r.Y+r.H*0.3)
		p.StrokePath(&path, 1.5, e.textStyleOf(id).color)
	})
	return el
}
