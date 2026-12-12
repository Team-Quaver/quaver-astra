package main

import (
	"fmt"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	glassArea  = s.Of(s.Height(420), s.Radius(12), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	glassPhoto = s.Of(s.Width(180), s.Height(96), s.Radius(12), s.NoShrink(true))
	glassBar   = s.Of(s.Direction(s.Horizontal), s.Position(s.Absolute), s.Top(12), s.Left(12), s.Right(12),
		s.Padding(6, 8), s.Gap(6), s.Align(s.Center), s.Radius(26))
	glassButton = s.Of(s.Width(40), s.Height(40), s.Radius(20), s.Align(s.Center), s.Justify(s.Center), s.FontSize(18))
	glassDone   = s.Of(s.Padding(8, 16), s.Radius(20), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText))
	glassEdge   = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0))
	glassLens   = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(110), s.Height(110), s.Radius(55))
	glassPane   = s.Of(s.Width(76), s.Height(44), s.Align(s.Center), s.Justify(s.Center))
	glassTiles  = []s.Color{s.Hex("#ef4444"), s.Hex("#f59e0b"), s.Hex("#10b981"), s.Hex("#06b6d4"), s.Hex("#6366f1"), s.Hex("#ec4899")}
	// progressive fades a blur out down the bar.
	progressive = &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 180, Start: 0.3, End: 1}
)

// glassPage shows the glass plugin's Liquid Glass: panes merging, a
// toolbar over content scrolling under it, and a lens to drag.
func (g *gallery) glassPage() {
	c := ui.Current()
	look, edge := ui.NewSignal(0), ui.NewSignal(0)
	lens := ui.NewSignal(ui.Point{X: 240, Y: 170})
	material := func() glass.Style {
		if look.Get() == 1 {
			return glass.Clear
		}
		return glass.Regular
	}
	ui.Text("The glass plugin's Liquid Glass, a material, as macOS draws it: what is under it shows through, frosted and bent along its edges. Scroll under the toolbar, and drag the lens.").Style(muted)
	ui.Row().Style(wrapRow, s.Align(s.Center)).Children(func() {
		ui.Segmented(look, "Regular", "Clear").Label("Glass")
		ui.Segmented(edge, "Glass bar", "Soft edge", "Hard edge", "Progressive blur").Label("Under the toolbar")
	})
	// Panes that nearly touch merge into one surface, as AppKit's
	// NSGlassEffectContainerView's do.
	ui.Text("Panes that nearly touch merge into one surface.").Style(muted)
	group := glass.NewGroup(glass.Group{Radius: 22})
	group.Style(s.Gap(6), s.Align(s.Start)).Children(func() {
		for _, label := range []string{"Cut", "Copy", "Paste"} {
			group.Pane(ui.Box().Style(glassPane).Children(func() { ui.Text(label) }))
		}
	})
	ui.Box().Style(glassArea).Children(func() {
		// What shows through: photos and text, which start below the
		// toolbar and scroll under it, with the scroll bar below what
		// floats over the content.
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(76, 16, 16, 16), s.Gap(12)).
			ScrollbarInsets(s.Pad(64, 0, 0, 0)).Children(func() {
			for i := range 12 {
				a, b := glassTiles[i%len(glassTiles)], glassTiles[(i+2)%len(glassTiles)]
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(14)).Children(func() {
					ui.Box().Style(glassPhoto, ui.GradientFill(ui.LinearGradient{From: a, To: b, Angle: 135}))
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text(fmt.Sprintf("Photo %d", i+1)).Style(s.FontWeight(s.Bold))
						ui.Text("Glass bends the light along its rim, and frosts what is under its middle.").Style(muted)
					})
				})
			}
		})
		// Over the content, as macOS's scroll edge, a scroll edge fading it
		// into the background or frosting it, or a blur, the stronger the
		// nearer the top; or none, under a toolbar of glass.
		ui.Box().Style(s.Dynamic(func() s.Attr {
			h := []float32{0, 74, 64, 88}[edge.Get()]
			return s.Of(glassEdge, s.Height(h), s.Invisible(h == 0))
		})).IgnoreInput(true).MaterialFunc(func() ui.Material {
			switch edge.Get() {
			case 1:
				return glass.ScrollEdge{}
			case 2:
				return glass.ScrollEdge{Hard: true}
			case 3:
				return glass.Blur{Radius: 6, Mask: progressive}
			}
			return nil
		})
		ui.Row().Style(glassBar).MaterialFunc(func() ui.Material {
			if edge.Get() == 0 {
				return glass.Glass{Style: material()}
			}
			return nil
		}).Children(func() {
			for _, ic := range []*ui.SVG{chevronIcon, starIcon, checkIcon} {
				ui.Box().Style(glassButton).Role(ui.RoleButton).Focusable().Label("Tool").
					MaterialFunc(func() ui.Material { return glass.Glass{Style: material(), Interactive: true} }).
					OnClick(func() { c.Toast("Clicked") }).
					Children(func() { ui.Icon(ic) })
			}
			ui.Spacer()
			ui.Row().Style(glassDone).Role(ui.RoleButton).Focusable().
				MaterialFunc(func() ui.Material {
					return glass.Glass{Style: material(), Tint: s.Palette.Accent, Interactive: true}
				}).
				OnClick(func() { c.Toast("Done") }).
				Children(func() { ui.Text("Done") })
		})
		// A lens to drag over what is under it.
		ui.Box().Style(glassLens).Label("Lens").
			MaterialFunc(func() ui.Material { return glass.Glass{Style: material(), Interactive: true} }).
			Draggable(lens, ui.DraggableOptions{Bounds: &ui.Rect{W: 600, H: 300}})
	})
}
