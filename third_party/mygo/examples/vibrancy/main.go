// Vibrancy shows a window in the style of a native macOS app, in native UI:
// a sidebar over a translucent material, under a hidden title bar whose
// window controls sit over the view, the traffic lights inset over the
// sidebar on macOS. Pick a material in the sidebar to see it behind the
// window.
//
//	go run ./examples/vibrancy
package main

import (
	"log"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// material is a Vibrancy the sidebar offers: its constant in package mygo,
// its name, and what it is for.
type material struct {
	value           mygo.Vibrancy
	constant, label string
	about           string
}

var sections = []struct {
	title string
	icon  *ui.SVG
	items []material
}{
	{"Window areas", windowIcon, []material{
		{mygo.VibrancySidebar, "VibrancySidebar", "Sidebar", "The background of sidebars, like this one."},
		{mygo.VibrancyTitlebar, "VibrancyTitlebar", "Title bar", "The background of title bars and toolbars."},
		{mygo.VibrancyHeader, "VibrancyHeader", "Header", "Headers and footers inside content."},
		{mygo.VibrancyWindow, "VibrancyWindow", "Window", "The background of opaque windows."},
		{mygo.VibrancyContent, "VibrancyContent", "Content", "The background of opaque content."},
		{mygo.VibrancyUnderWindow, "VibrancyUnderWindow", "Under window", "What shows under the background of a window."},
		{mygo.VibrancyUnderPage, "VibrancyUnderPage", "Under page", "The area behind the pages of a document."},
	}},
	{"Transient UI", transientIcon, []material{
		{mygo.VibrancyMenu, "VibrancyMenu", "Menu", "The background of menus."},
		{mygo.VibrancyPopover, "VibrancyPopover", "Popover", "The background of popovers."},
		{mygo.VibrancyHUD, "VibrancyHUD", "HUD", "The background of heads-up displays."},
		{mygo.VibrancySheet, "VibrancySheet", "Sheet", "The background of sheets."},
		{mygo.VibrancyTooltip, "VibrancyTooltip", "Tooltip", "The background of tooltips."},
		{mygo.VibrancySelection, "VibrancySelection", "Selection", "The highlight of selected content."},
		{mygo.VibrancyFullScreenUI, "VibrancyFullScreenUI", "Full screen UI", "The background of full screen modal interfaces."},
	}},
	{"Windows 11", backdropIcon, []material{
		{mygo.VibrancyMica, "VibrancyMica", "Mica", "Tints the window with the desktop wallpaper. Under window on macOS."},
		{mygo.VibrancyAcrylic, "VibrancyAcrylic", "Acrylic", "Blurs what is behind the window. HUD on macOS."},
		{mygo.VibrancyTabbed, "VibrancyTabbed", "Tabbed", "Mica for windows with tabs in the title bar. Under window on macOS."},
	}},
	{"Liquid Glass", glassIcon, []material{
		{mygo.VibrancyGlass, "VibrancyGlass", "Glass", "macOS 26's Liquid Glass, frosted. Popover before; Acrylic on Windows 11."},
		{mygo.VibrancyGlassClear, "VibrancyGlassClear", "Clear glass", "Liquid Glass, barely frosted, for photos and video. HUD before; Acrylic on Windows 11."},
	}},
}

func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	windowIcon    = icon(`<rect x="1.5" y="2.5" width="13" height="11" rx="2"/><path d="M1.5 5.5h13"/>`)
	transientIcon = icon(`<path d="M3 2.5h10A1.5 1.5 0 0 1 14.5 4v6a1.5 1.5 0 0 1-1.5 1.5H7.5L4.5 14v-2.5H3A1.5 1.5 0 0 1 1.5 10V4A1.5 1.5 0 0 1 3 2.5z"/>`)
	glassIcon     = icon(`<rect x="2.5" y="3.5" width="11" height="9" rx="4.5"/><path d="M5 6.5a2 2 0 0 1 2-1.5"/>`)
	backdropIcon  = icon(`<path d="M8 1.5l1.7 4.8 4.8 1.7-4.8 1.7L8 14.5l-1.7-4.8L1.5 8l4.8-1.7z"/>`)
	sidebarIcon   = icon(`<rect x="1.5" y="2.5" width="13" height="11" rx="2"/><path d="M6 2.5v11"/>`)
)

const (
	titleBarHeight = 52 // the height of an inset title bar
	sidebarWidth   = 220
)

// app is the state the window shows.
type app struct {
	win        *mygo.Window
	chosen     *ui.Signal[string] // the Vibrancy chosen in the sidebar
	collapsed  *ui.Signal[bool]   // the sidebar is hidden
	seeThrough *ui.Signal[bool]   // the material shows behind the pane too
}

func newApp(chosen string) *app {
	return &app{chosen: ui.NewSignal(chosen), collapsed: ui.NewSignal(false), seeThrough: ui.NewSignal(false)}
}

func (a *app) find() material {
	chosen := a.chosen.Get()
	for _, s := range sections {
		for _, m := range s.items {
			if string(m.value) == chosen {
				return m
			}
		}
	}
	return sections[0].items[0]
}

var (
	window = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))
	// The sidebar slides out to the left as it hides: its clip narrows to
	// nothing as it moves left by its width.
	slide = &ui.Transition{Animation: ui.Animation{Duration: 250 * time.Millisecond}, Size: true, Pose: true}
	clip  = s.Of(s.Direction(s.Horizontal), s.Width(sidebarWidth), s.NoShrink(true), s.Align(s.Stretch),
		s.Overflow(s.Clip), ui.Animate(slide))
	clipHidden = s.Of(clip, s.Width(0))
	side       = s.Of(s.Width(sidebarWidth), s.NoShrink(true), ui.Animate(slide))
	sideHidden = s.X(-sidebarWidth)
	line       = s.Of(s.Width(1), s.Background(s.Palette.Border))
	toggle     = s.Of(s.Position(s.Absolute), s.Top((titleBarHeight-28)/2), s.Width(32), s.Height(28), s.Radius(6),
		s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	toggleIcon = s.Of(s.Width(16), s.Height(16))
	titleRow   = s.Of(s.Direction(s.Horizontal), s.Height(titleBarHeight), s.NoShrink(true), s.Align(s.Center))
	titleText  = s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.NoWrap(true))
	content    = s.Of(s.Padding(24, 28), s.Gap(16), s.MaxWidth(560))
	body       = s.FontSize(15)
	code       = s.Of(s.Font("monospace"), s.FontSize(12), s.Padding(12, 14), s.Radius(8), s.Background(s.Palette.Surface))
	note       = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(8, 0, 0, 0))
	opaque     = s.Background(s.Palette.Background)
	clear      = s.Background(s.Transparent)
)

func (a *app) view() {
	c := ui.Current()
	// The material shows wherever the view draws no background, where the
	// window shows one: the root draws none then, nor does the sidebar.
	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return clear
		}
		return s.Attr{}
	}))
	bar := c.TitleBar()
	ui.Row().Style(window).Children(func() {
		ui.Row().Style(s.Dynamic(func() s.Attr {
			if a.collapsed.Get() {
				return clipHidden
			}
			return clip
		})).Children(func() {
			ui.Column().Style(s.Dynamic(func() s.Attr {
				st := side
				if !vibrant.Get() {
					st = s.Of(st, s.Background(s.Palette.Surface))
				}
				if a.collapsed.Get() {
					st = s.Of(st, sideHidden)
				}
				return st
			})).Children(func() { a.sidebar(vibrant) })
		})
		ui.Show(func() bool { return !a.collapsed.Get() }, func() { ui.Box().Style(line) })
		a.pane(vibrant, bar)
	})

	// Next to the window controls on the left, whether the sidebar shows or
	// not.
	label := func() string {
		if a.collapsed.Get() {
			return "Show Sidebar"
		}
		return "Hide Sidebar"
	}
	ui.Box().Style(s.Dynamic(func() s.Attr { return s.Of(toggle, s.Left(bar.Get().Left+8)) })).
		Role(ui.RoleButton).Focusable().Label(label).Tooltip(label).
		OnClick(func() { a.collapsed.Set(!a.collapsed.Peek()) }).
		Children(func() { ui.Icon(sidebarIcon).Style(toggleIcon) })
}

// sidebar is the materials to choose from, under the room the window
// controls take.
func (a *app) sidebar(vibrant ui.Reader[bool]) {
	ui.Box().Style(s.Height(titleBarHeight), s.NoShrink(true)).DragWindow()
	ui.Sidebar(a.chosen, func() {
		for _, s := range sections {
			ui.SidebarSection(s.title, nil, func() {
				for _, m := range s.items {
					ui.SidebarItem(string(m.value), s.icon, m.label).Tooltip(m.about)
				}
			})
		}
	}).Label("Materials").Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Of(s.Grow(1), s.Background(s.Transparent))
		}
		return s.Grow(1)
	}))
	ui.Effect(func() {
		if chosen := a.chosen.Get(); a.win != nil {
			a.win.SetVibrancy(mygo.Vibrancy(chosen))
		}
	})
}

// pane is the material chosen, and how to choose it in code; its title
// starts left of the window controls when the sidebar hides.
func (a *app) pane(vibrant ui.Reader[bool], bar ui.Reader[ui.TitleBar]) {
	ui.Column().Style(s.Dynamic(func() s.Attr {
		st := s.Of(s.Grow(1), s.MinWidth(0))
		if !a.seeThrough.Get() || !vibrant.Get() {
			st = s.Of(st, opaque)
		}
		return st
	})).Children(func() {
		ui.Row().Style(s.Dynamic(func() s.Attr {
			left := float32(20)
			if a.collapsed.Get() {
				left += bar.Get().Left + 36
			}
			return s.Of(titleRow, s.Padding(0, bar.Get().Right+20, 0, left))
		})).DragWindow().Children(func() {
			ui.Text(func() string { return a.find().label }).Style(titleText)
		})
		ui.Divider()
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(content).Children(func() {
				ui.Text(func() string { return a.find().about }).Style(body)
				ui.Text(func() string { return "win.SetVibrancy(mygo." + a.find().constant + ")" }).Style(code).Selectable()
				ui.Text("A material shows wherever the view draws no background: the sidebar has none, this pane has one.")
				ui.Checkbox(a.seeThrough, "Show the material behind this pane too").Disabled(func() bool { return !vibrant.Get() })
				ui.Text(func() string {
					if !vibrant.Get() {
						return "This window shows no material here, so the sidebar draws a background of its own: " +
							"materials show on macOS, and on Windows 11 22H2 and later."
					}
					return "Windows 11 shows the closest of its backdrops: Acrylic for transient UI, Mica otherwise. Linux has no materials."
				}).Style(note)
			})
		})
	})
}

func main() {
	a := newApp(string(mygo.VibrancySidebar))
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Vibrancy",
			Width:     880,
			Height:    640,
			MinWidth:  560,
			MinHeight: 400,
			// Hide the title bar and inset the traffic lights over the
			// sidebar (macOS). Elsewhere the window controls sit in the
			// view's title bar, 52 pixels tall.
			TitleBarStyle:  mygo.TitleBarHiddenInset,
			TitleBarHeight: titleBarHeight,
			// The material shows wherever the view draws no background
			// (macOS, Windows 11 22H2); ui.Context.Vibrancy tells where it
			// does.
			Vibrancy: mygo.VibrancySidebar,
			Content:  ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
