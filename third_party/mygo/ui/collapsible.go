package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// collapsibleLooks are the looks of the widgets of this file, under the app's, made
// as the first is.
type collapsibleLooks struct{ collapsibleTrigger, collapsiblePanel, accordionStyle, accordionTrigger, accordionPanel, accordionRule style.Attr }

var collapsibleLooksMade *collapsibleLooks

// panelMotion opens and closes a panel, its room growing and shrinking
// over 200 ms, at once where the desktop asks for less motion.
var (
	panelMotion = &Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: EaseOut}}
	collapsed   = &lazyStyle{make: func() style.Attr { return style.Collapse(true) }}
)

func collapsibleLooksOf() *collapsibleLooks {
	return looks(&collapsibleLooksMade, func() *collapsibleLooks {
		return &collapsibleLooks{
			collapsibleTrigger: style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(4), style.Padding(4, 8, 4, 2), themedRadius(6),
				style.AlignSelf(style.Start), style.NoShrink(true), style.NoWrap(true), style.Hover(style.Background(style.Palette.SurfaceHover))),
			collapsiblePanel: style.Of(style.Padding(4, 0, 4, 22), style.Gap(8), style.NoShrink(true),
				Animate(panelMotion), style.Enter(collapsed.get()), style.Exit(collapsed.get())),
			accordionStyle: style.Of(themedRadius(6), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Overflow(style.Clip)),
			accordionTrigger: style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8), style.Padding(10, 12), style.NoShrink(true),
				style.Hover(style.Background(style.Palette.SurfaceHover))),
			accordionPanel: style.Of(style.Padding(0, 12, 12, 12), style.Gap(8), style.NoShrink(true),
				Animate(panelMotion), style.Enter(collapsed.get()), style.Exit(collapsed.get())),
			// accordionRule is the line between an accordion's sections.
			accordionRule: style.Of(style.Height(1), style.Background(style.Palette.Border), style.NoShrink(true)),
		}
	})
}

// disclosure is the trigger of a collapsible: whether it is open, and
// the accordion it is the header of a section of, 0 for none.
type disclosure struct {
	open *Signal[bool]
	acc  nodeID
}

func (d *disclosure) describe(n *platform.AccessNode) {
	if d.open.Peek() {
		n.States |= platform.AccessExpanded
	}
}

// disclosureTrigger makes the trigger of a collapsible open while open:
// a click opens and closes it, as do Enter and Space, and assistive
// technology sees a disclosure, expanded while open. Its arrow points
// right turned by closed degrees clockwise while closed and by open
// while open, turning between them as the panel opens and closes, as
// Finder's do: right to left it points left, turned the other way.
func disclosureTrigger(c *Context, open *Signal[bool], acc nodeID, st style.Attr, closed, opened float32, children func(arrow func())) Element {
	tr := disclosureBase(c, open, acc).baseStyle(st)
	tr.Children(func() {
		children(func() {
			arrow := c.add(kindBox).baseStyle(style.Width(16), style.Height(16), style.NoShrink(true))
			turn := newTween(b2f(open.Peek()))
			arrow.Draw(func(p *Painter, r Rect) {
				f := turn.at(p, 200*time.Millisecond)
				p.StrokePath(disclosurePath(r, closed+(opened-closed)*f, c.e.rtlAt(arrow.id)), 1.5, style.Palette.TextMuted)
			})
			Effect(func() {
				turn.set(b2f(open.Get()))
				arrow.Repaint()
			})
		})
	})
	return tr
}

// sincos returns the sine and the cosine of deg degrees.
func sincos(deg float32) (float32, float32) {
	sin, cos := math.Sincos(float64(deg) * math.Pi / 180)
	return float32(sin), float32(cos)
}

// disclosurePath returns the arrow of a disclosure in r, turned by deg
// degrees from pointing right, or from pointing left the other way right
// to left (rtl).
func disclosurePath(r Rect, deg float32, rtl bool) *Path {
	cx, cy, d := r.X+r.W/2, r.Y+r.H/2, r.W/8
	s := float32(1)
	if rtl {
		s, deg = -1, -deg
	}
	sin, cos := sincos(deg)
	at := func(x, y float32) (float32, float32) { return cx + x*cos - y*sin, cy + x*sin + y*cos }
	var path Path
	path.MoveTo(at(-s*d, -2*d)).LineTo(at(s*d, 0)).LineTo(at(-s*d, 2*d))
	return &path
}

// disclosureBase makes the trigger of a collapsible without a look.
func disclosureBase(c *Context, open *Signal[bool], acc nodeID) Element {
	e := c.e
	tr := c.add(kindBox).baseStyle(keptRow.get()).Focusable().Role(RoleDisclosure)
	id := tr.id
	e.x(id).widget = &disclosure{open: open, acc: acc}
	tr.OnClick(func() {
		if acc == 0 || !e.disabledIn(id, acc) {
			setByUser(e, id, open, !open.Peek())
		}
	})
	Effect(func() {
		open.Get()
		if e.n(id).flags&flagRemoved == 0 {
			e.mark(id, dirtyAccess)
		}
	})
	return tr
}

// CollapsibleParts are the parts of a collapsible without a look
// (CollapsibleBase, AccordionParts.Item): its Trigger, and its Panel.
type CollapsibleParts struct {
	// Trigger opens and closes it.
	Trigger Element
	open    *Signal[bool]
}

// CollapsibleBase returns a collapsible without a look, open while open
// is true: Trigger, a row, opens and closes it as a click, Enter or Space
// activates it, and assistive technology sees it as a disclosure,
// expanded while open; Panel shows what it makes while open. Collapsible
// is CollapsibleBase with the theme's look: an arrow beside a label.
//
//	co := ui.CollapsibleBase(open)
//	co.Trigger.Label("Details").Style(triggerStyle).Children(func() { ui.Text("Details") })
//	co.Panel(func(panel ui.Element) { ui.Text("…") })
func CollapsibleBase(open *Signal[bool]) *CollapsibleParts {
	c := cur()
	return &CollapsibleParts{Trigger: disclosureBase(c, open, 0), open: open}
}

// Panel shows a column while the collapsible is open, which fn gets, to
// style, and fills: its elements are made as it opens and go as it
// closes. Make it after Trigger, in the same parent.
func (p *CollapsibleParts) Panel(fn func(panel Element)) {
	Show(p.open, func() {
		panel := Column().baseStyle(style.NoShrink(true))
		panel.Children(func() { fn(panel) })
	})
}

// AccordionParts are the parts of an accordion without a look
// (AccordionBase): Root, the column of its sections, and the sections,
// which Item makes in it.
type AccordionParts struct {
	// Root holds the sections.
	Root Element
}

// AccordionBase returns an accordion without a look: Root is a column of
// sections, which Item makes in it, each a collapsible of its own. Up
// and Down move the focus between their triggers, as do Home and End,
// past those disabled. Accordion is AccordionBase with the theme's look.
func AccordionBase() *AccordionParts {
	return &AccordionParts{Root: accordionBase(cur())}
}

// Item makes a section of the accordion, open while open is true, in
// Root's children: its Trigger and its Panel, as CollapsibleBase's.
func (a *AccordionParts) Item(open *Signal[bool]) *CollapsibleParts {
	c := here()
	return &CollapsibleParts{Trigger: disclosureBase(c, open, a.Root.id), open: open}
}

// Collapsible returns a disclosure, as SwiftUI's DisclosureGroup: label
// beside an arrow, which a click opens and closes, as do Enter and Space,
// showing below it what fn makes while open is true. The panel's elements
// are made as it opens and go as it closes.
//
//	ui.Collapsible("Advanced", app.advanced, func() {
//		ui.Checkbox(app.verbose, "Verbose logging")
//	})
func Collapsible(label string, open *Signal[bool], fn func()) Element {
	c := cur()
	root := Column().baseStyle(style.NoShrink(true))
	root.Children(func() {
		disclosureTrigger(c, open, 0, collapsibleLooksOf().collapsibleTrigger, 0, 90, func(arrow func()) {
			arrow()
			Text(label).Style(style.SingleLine(true))
		}).Label(label).OnChange(func() { c.e.userChanged(root.id) })
		Show(open, func() { Column().baseStyle(collapsibleLooksOf().collapsiblePanel).Children(fn) })
	})
	return root
}

// accordionState is an accordion's: it is its element's widget, which
// its sections find.
type accordionState struct{ id nodeID }

// heads returns the headers of the accordion's sections shown, in order.
func (a *accordionState) heads(e *engine) []nodeID {
	var heads []nodeID
	e.eachShown(a.id, func(n nodeID) {
		if x := e.ext[n]; x != nil {
			if d, ok := x.widget.(*disclosure); ok && d.acc == a.id {
				heads = append(heads, n)
			}
		}
	})
	return heads
}

// Accordion returns sections, one above the other in a bordered box, that
// fn makes with AccordionItem. Each opens and closes on its own; Up and
// Down move the focus between their headers, as do Home and End, past
// those disabled.
//
//	ui.Accordion(func() {
//		ui.AccordionItem("General", app.general, func() { … })
//		ui.AccordionItem("Privacy", app.privacy, func() { … })
//	})
//
// For one section open at a time, close the others as one opens, in an
// Effect or in the handler that opens it.
func Accordion(fn func()) Element {
	el := accordionBase(cur()).baseStyle(collapsibleLooksOf().accordionStyle)
	el.Children(fn)
	return el
}

// accordionBase makes the column of an accordion's sections, which takes
// the keys moving between their headers.
func accordionBase(c *Context) Element {
	e := c.e
	el := Column()
	id := el.id
	acc := &accordionState{id: id}
	e.x(id).widget = acc
	el.OnKey(func(k KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		heads := acc.heads(e)
		at := -1
		for i, h := range heads {
			if h == e.focused {
				at = i
			}
		}
		if at < 0 {
			return false
		}
		to, by := 0, 1
		switch k.Key {
		case KeyDown:
			to = at + 1
		case KeyUp:
			to, by = at-1, -1
		case KeyHome:
		case KeyEnd:
			to, by = len(heads)-1, -1
		default:
			return false
		}
		for ; to >= 0 && to < len(heads); to += by {
			if !e.disabledIn(heads[to], id) {
				e.setFocus(heads[to], true)
				e.reveal(heads[to])
				break
			}
		}
		return true
	})
	return el
}

// AccordionItem returns a section of an Accordion: a header showing
// title, which a click opens and closes, as do Enter and Space, and below
// it what fn makes while open is true. Disabled on the section disables
// its header.
func AccordionItem(title string, open *Signal[bool], fn func()) Element {
	c := cur()
	e := c.e
	acc, accID := widgetOf[*accordionState](e, c.parent)
	first := acc == nil || len(acc.heads(e)) == 0
	item := Column().baseStyle(style.NoShrink(true))
	item.Children(func() {
		if !first {
			Box().baseStyle(collapsibleLooksOf().accordionRule)
		}
		disclosureTrigger(c, open, accID, collapsibleLooksOf().accordionTrigger, 90, 270, func(arrow func()) {
			Text(title).Style(style.Grow(1), style.FontWeight(style.Medium))
			arrow()
		}).Label(title).OnChange(func() { e.userChanged(item.id) })
		Show(open, func() { Column().baseStyle(collapsibleLooksOf().accordionPanel).Children(fn) })
	})
	return item
}
