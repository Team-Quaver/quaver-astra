// Liquid-glass is a gallery of MyGo's Liquid Glass, driven by its sidebar:
// the system's glass over a web page, interactive buttons, scroll edges,
// clarity and blur.
//
//	go run ./examples/liquid-glass
package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The ids of the pages, which are the sidebar's selection.
const (
	pageOverview    = "overview"
	pageNative      = "native"
	pageInteractive = "interactive"
	pageEdges       = "edges"
	pageClarity     = "clarity"
	pageBlur        = "blur"

	titleBarHeight = 52 // the height of an inset title bar
	sidebarWidth   = 220
)

func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	overviewIcon    = icon(`<rect x="2" y="2" width="5" height="5" rx="1.3"/><rect x="9" y="2" width="5" height="5" rx="1.3"/><rect x="2" y="9" width="5" height="5" rx="1.3"/><rect x="9" y="9" width="5" height="5" rx="1.3"/>`)
	nativeIcon      = icon(`<rect x="1.5" y="2.5" width="13" height="11" rx="2"/><rect x="3.5" y="4" width="9" height="3" rx="1.5"/>`)
	interactiveIcon = icon(`<path d="M5 2.5v7.5l2-1.5 1.5 3.5 1.5-.7-1.5-3.3H11z"/>`)
	clarityIcon     = icon(`<circle cx="8" cy="8" r="5.5"/><path d="M8 2.5v11"/>`)
	edgesIcon       = icon(`<rect x="2" y="2.5" width="12" height="11" rx="2"/><path d="M2 6h12"/>`)
	blurIcon        = icon(`<path d="M8 1.8C8 1.8 3.5 6.5 3.5 9.5a4.5 4.5 0 0 0 9 0C12.5 6.5 8 1.8 8 1.8z"/>`)
)

// page is a page of the gallery, an item of the sidebar.
type page struct {
	id, label string
	icon      *ui.SVG
}

var sidebarSections = []struct {
	title string
	pages []page
}{
	{"Glass", []page{
		{pageOverview, "Overview", overviewIcon},
		{pageNative, "Over a page", nativeIcon},
		{pageInteractive, "Interactive", interactiveIcon},
		{pageClarity, "Clarity", clarityIcon},
	}},
	{"Effects", []page{
		{pageEdges, "Scroll edges", edgesIcon},
		{pageBlur, "Blur", blurIcon},
	}},
}

func pageLabel(id string) string {
	for _, s := range sidebarSections {
		for _, p := range s.pages {
			if p.id == id {
				return p.label
			}
		}
	}
	return "Overview"
}

type gallery struct {
	page *ui.Signal[string]
	edge *ui.Signal[int]
	// web is the page under the native glass, once the window made it.
	web *ui.Signal[*mygo.WebView]
}

var cards = [][2]s.Color{
	{s.Hex("#ef4444"), s.Hex("#f97316")},
	{s.Hex("#0ea5e9"), s.Hex("#6366f1")},
	{s.Hex("#10b981"), s.Hex("#14b8a6")},
	{s.Hex("#a855f7"), s.Hex("#ec4899")},
}

var sections = [][2]string{
	{"#ff2d55", "#ff9500"},
	{"#5856d6", "#007aff"},
	{"#34c759", "#30d158"},
	{"#bf5af2", "#ff2d55"},
}

var (
	fill     = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	muted    = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	small    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	bold     = s.FontWeight(s.Bold)
	white    = s.Of(s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255)))
	dimWhite = s.Of(s.FontSize(12), s.TextColor(s.RGBA(255, 255, 255, 0.6)))
	// panel is a dark box its children are clipped to.
	panel = s.Of(s.Radius(16), s.Background(s.Hex("#0b1020")), s.Overflow(s.Clip))
	// bar is a pane of glass over the top of a panel.
	bar = s.Of(s.Position(s.Absolute), s.Top(10), s.Left(12), s.Right(12), s.Height(46),
		s.Radius(23), s.Padding(0, 14), s.Direction(s.Horizontal), s.Align(s.Center))
	// over is the top of a panel, its content passing through.
	over = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0))
)

func main() {
	g := &gallery{page: ui.NewSignal(pageOverview), edge: ui.NewSignal(0), web: ui.NewSignal[*mygo.WebView](nil)}
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Liquid Glass",
			Width:     1100,
			Height:    720,
			MinWidth:  760,
			MinHeight: 500,
			Hidden:    true,
			// The traffic lights sit inset over the sidebar (macOS); elsewhere
			// the window controls sit in the view's title bar.
			TitleBarStyle:  mygo.TitleBarHiddenInset,
			TitleBarHeight: titleBarHeight,
			Content:        ui.View(g.view),
		})
		win.OnReadyToShow(func() {
			if g.web.Peek() != nil {
				return
			}
			v, err := win.NewWebView(mygo.WebViewOptions{})
			if err != nil {
				log.Print(err)
				return
			}
			g.web.Set(v)
			v.Page().LoadHTML(pageHTML(), "")
			win.Show()
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (g *gallery) view() {
	c := ui.Current()
	ui.Row().Style(fill, s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(s.Width(sidebarWidth), s.NoShrink(true), s.Background(s.Palette.Surface)).Children(func() {
			ui.Box().Style(s.Height(titleBarHeight), s.NoShrink(true)).DragWindow()
			ui.Sidebar(g.page, func() {
				for _, s := range sidebarSections {
					ui.SidebarSection(s.title, nil, func() {
						for _, p := range s.pages {
							ui.SidebarItem(p.id, p.icon, p.label)
						}
					})
				}
			}).Style(s.Grow(1)).Label("Pages")
		})
		ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Dynamic(func() s.Attr {
				return s.Of(s.Height(titleBarHeight), s.NoShrink(true), s.Align(s.Center),
					s.Padding(0, c.TitleBar().Get().Right+20, 0, 20))
			})).DragWindow().Children(func() {
				ui.Text(func() string { return pageLabel(g.page.Get()) }).Style(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true))
			})
			ui.Divider()
			ui.Dynamic(func() {
				switch g.page.Get() {
				case pageNative:
					g.nativePage()
				case pageInteractive:
					g.interactivePage()
				case pageEdges:
					g.edgesPage()
				case pageClarity:
					g.clarityPage()
				case pageBlur:
					g.blurPage()
				default:
					g.overview()
				}
			})
		})
	})
}

// gradient is a box filled with a gradient from a to b.
func gradient(st s.Attr, a, b s.Color) ui.Element {
	return ui.Box().Style(st, ui.GradientFill(ui.LinearGradient{From: a, To: b, Angle: 135}))
}

// body is the scrolling content of a page, under its description.
func body(desc string, fn func()) {
	ui.ScrollView().Style(s.Grow(1), s.Padding(20, 24), s.Gap(16)).Children(func() {
		ui.Text(desc).Style(muted)
		fn()
	})
}

func (g *gallery) overview() {
	items := []struct {
		page  string
		title string
		body  string
	}{
		{pageNative, "Over a page", "The system's NSGlassEffectView under the content and above a web page."},
		{pageInteractive, "Interactive", "Glass that grows while pressed and lights its rim on hover."},
		{pageEdges, "Scroll edges", "Content scrolling under a bar, fading or frost with macOS's edge."},
		{pageClarity, "Clarity", "Large panes that let more of what is under them read through."},
		{pageBlur, "Blur", "A backdrop blur, even or fading along a gradient."},
	}
	body("What macOS 26 draws, from a button to a toolbar over a web page. Choose a page in the sidebar. A shader draws the same look everywhere.", func() {
		gradient(s.Of(s.Radius(18), s.Padding(18), s.Gap(12)), s.Hex("#0ea5e9"), s.Hex("#a855f7")).Children(func() {
			for _, it := range items {
				ui.Column().Style(s.Padding(16), s.Gap(6), s.Radius(16)).Material(glass.Glass{}).Children(func() {
					ui.Text(it.title).Style(white)
					ui.Text(it.body).Style(dimWhite)
					ui.Button("Open").OnClick(func() { g.page.Set(it.page) })
				})
			}
		})
	})
}

func (g *gallery) nativePage() {
	ui.Box().Style(s.Grow(1)).Children(func() {
		ui.Dynamic(func() {
			if v := g.web.Get(); v != nil {
				ui.WebView(v).Style(fill)
			} else {
				ui.Text("Opening the page…").Style(s.Padding(20, 24))
			}
		})
		ui.Row().Style(bar, s.Top(12), s.Left(16), s.Right(16), s.Height(52), s.Radius(26)).
			Material(glass.Glass{Native: true}).Children(func() {
			ui.Text("Native glass over the page").Style(bold)
			ui.Spacer()
			ui.Text("Scroll it").Style(s.FontSize(12))
		})
	})
}

func (g *gallery) interactivePage() {
	c := ui.Current()
	body("Hover lights the rim; pressing grows the glass.", func() {
		gradient(s.Of(s.Height(300), s.Radius(18)), s.Hex("#0ea5e9"), s.Hex("#a855f7")).Children(func() {
			ui.Row().Style(s.Padding(28), s.Gap(12)).Children(func() {
				for _, item := range []struct {
					label string
					tint  s.Color
				}{
					{"Default", s.Color{}},
					{"Blue", s.RGBA(0, 122, 255, 0.45)},
					{"Purple", s.RGBA(139, 92, 246, 0.55)},
					{"Pink", s.RGBA(236, 72, 153, 0.45)},
				} {
					ui.Row().Style(s.Padding(10, 18), s.Radius(22)).Role(ui.RoleButton).Focusable().
						Material(glass.Glass{Tint: item.tint, Interactive: true}).
						OnClick(func() { c.Toast(item.label + " pressed") }).
						Children(func() { ui.Text(item.label).Style(white) })
				}
			})
			ui.Box().Style(s.Position(s.Absolute), s.Left(28), s.Top(110), s.Width(220), s.Height(120),
				s.Radius(28), s.Padding(16)).
				Material(glass.Glass{Interactive: true}).
				OnClick(func() { c.Toast("The pane grew") }).
				Children(func() { ui.Text("A pane of interactive glass").Style(white) })
		})
	})
}

// cardList is the content that scrolls under a panel's bar.
func cardList(n int, title string) {
	ui.ScrollView().Style(fill, s.Padding(84, 16, 16, 16), s.Gap(10)).Children(func() {
		for i := range n {
			a, b := cards[i%len(cards)][0], cards[i%len(cards)][1]
			ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
				gradient(s.Of(s.Width(64), s.Height(52), s.Radius(10)), a, b)
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(fmt.Sprintf("%s %d", title, i+1)).Style(white)
					ui.Text("Scroll it under the bar.").Style(dimWhite)
				})
			})
		}
	})
}

func (g *gallery) edgesPage() {
	body("Content scrolling under a bar, faded or frosted by macOS's scroll edge effect.", func() {
		ui.Segmented(g.edge, "Soft", "Hard", "Progressive blur").Label("Edge")
		ui.Box().Style(panel, s.Height(400)).Children(func() {
			cardList(14, "Content")
			ui.Box().Style(s.Dynamic(func() s.Attr {
				h := []float32{74, 64, 88}[g.edge.Get()]
				return s.Of(over, s.Height(h))
			})).MaterialFunc(func() ui.Material {
				switch g.edge.Get() {
				case 0:
					return glass.ScrollEdge{}
				case 1:
					return glass.ScrollEdge{Hard: true}
				}
				return glass.Blur{Radius: 6, Mask: progressive}
			})
			ui.Row().Style(bar).Material(glass.Glass{}).Children(func() {
				ui.Text("Scroll edge").Style(white)
			})
		})
	})
}

// progressive is the mask of a blur fading from the top.
var progressive = &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 180, Start: 0.3, End: 1}

func (g *gallery) clarityPage() {
	body("Clarity makes a pane as large as a sidebar clearer, so what is under it reads through. "+
		"The three panes cover the same text and swatches: 0 is macOS's frosted material, 1 is nearly clear. "+
		"Panes up to 100 DIPs, as buttons, keep their material whatever the clarity; it takes full effect from 200.", func() {
		ui.Row().Style(s.Height(340), s.Gap(12), s.Align(s.Stretch)).Children(func() {
			for _, k := range []struct {
				value float32
				about string
			}{{0, "macOS's material, frosty"}, {0.5, "half the blur"}, {1, "nearly clear"}} {
				// Each pane covers the same busy content, so their blurs
				// compare.
				ui.Box().Style(panel, s.Grow(1), s.Width(0)).Children(func() {
					ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
						s.Padding(14), s.Gap(8)).Children(func() {
						for i := range 9 {
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								for j := range 3 {
									a, b := cards[(i+j)%len(cards)][0], cards[(i+j)%len(cards)][1]
									gradient(s.Of(s.Width(24), s.Height(24), s.Radius(6)), a, b)
								}
								ui.Text(fmt.Sprintf("Line %d under the glass", i+1)).Style(white, s.FontSize(13), s.SingleLine(true))
							})
						}
					})
					ui.Column().Style(s.Position(s.Absolute), s.Top(28), s.Left(16), s.Right(16), s.Bottom(16),
						s.Radius(20), s.Padding(14), s.Gap(2)).
						Material(glass.Glass{Clarity: k.value}).Children(func() {
						ui.Text(fmt.Sprintf("Clarity %g", k.value)).Style(white)
						ui.Text(k.about).Style(dimWhite)
					})
				})
			}
		})
	})
}

func (g *gallery) blurPage() {
	body("A backdrop blur, even or fading along a gradient, without the glass's rim.", func() {
		ui.Box().Style(panel, s.Height(360)).Children(func() {
			cardList(14, "Blur")
			ui.Box().Style(over, s.Height(90)).Material(glass.Blur{
				Radius: 8,
				Mask:   &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 180, Start: 0.2, End: 1},
			})
			ui.Row().Style(bar).Material(glass.Glass{}).Children(func() {
				ui.Text("Progressive blur").Style(white)
			})
		})
	})
}

// pageHTML is tall enough to scroll under the native toolbar.
func pageHTML() string {
	var b strings.Builder
	b.WriteString(`<html><body style="margin:0;background:#101014;font-family:-apple-system,BlinkMacSystemFont,sans-serif;color:white">`)
	b.WriteString(`<main style="padding:84px 36px 80px">`)
	b.WriteString(`<h1 style="margin:0 0 8px;font-size:38px;line-height:1.1">A web page under Liquid Glass</h1>`)
	b.WriteString(`<p style="margin:0 0 32px;font-size:17px;opacity:.7">Scroll: the page moves under the toolbar, which samples it.</p>`)
	for i := range 12 {
		from, to := sections[i%len(sections)][0], sections[i%len(sections)][1]
		fmt.Fprintf(&b, `<section style="margin:0 0 20px;padding:28px;border-radius:22px;background:linear-gradient(135deg,%s,%s)"><h2 style="margin:0 0 8px;font-size:26px">Section %d</h2><p style="margin:0;font-size:16px;opacity:.85">The glass bends the light along its rim and frosts what is under its middle. Use the wheel, the trackpad, or the arrow keys.</p></section>`, from, to, i+1)
	}
	b.WriteString(`</main></body></html>`)
	return b.String()
}
