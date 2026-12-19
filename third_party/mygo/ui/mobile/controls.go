package mobile

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Switch shows a switch of the system's size and color, turning on: a
// UISwitch on Cupertino, green when on, and Material's, whose knob grows
// as it turns on, on Material: on at the end, the left right to left. A
// tap turns it, with a light tap of the haptics.
func Switch(on *ui.Signal[bool], label string) ui.Element {
	c := ui.Current()
	cupertino := Current() == Cupertino
	w, h := float32(51), float32(31)
	onColor := style.RGB(0x34, 0xC7, 0x59)
	if !cupertino {
		w, h = 52, 32
		onColor = style.Palette.Accent
	}
	sw := ui.Box().Style(style.Dynamic(func() style.Attr {
		bg := style.Palette.Border
		if on.Get() {
			bg = onColor
		}
		return style.Of(style.Width(w), style.Height(h), style.Radius(h/2), style.Background(bg), style.NoShrink(true),
			ui.Animate(settleTransition()))
	})).Role(ui.RoleSwitch).Label(label).Checked(on).Focusable().OnClick(func() {
		on.Set(!on.Peek())
		mygo.Haptics.Light()
	})
	sw.Children(func() {
		ui.Dynamic(func() {
			rtl := c.Direction() == ui.RightToLeft
			ui.Box().Style(style.Dynamic(func() style.Attr {
				in, d := float32(2), h-4
				if !cupertino {
					d = 16
					if on.Get() {
						d = 24
					}
					in = (h - d) / 2
				}
				x := float32(0)
				if on.Get() != rtl {
					x = w - d - 2*in
				}
				return style.Of(style.Position(style.Absolute), style.Left(in), style.Top(in), style.Width(d), style.Height(d), style.Radius(d/2),
					style.Background(style.RGB(255, 255, 255)), style.Shadow(style.BoxShadow{Y: 1, Blur: 3, Color: style.RGBA(0, 0, 0, 0.25)}),
					style.X(x), style.Scale(1), ui.Animate(settleTransition()))
			}))
		})
	})
	return sw
}
