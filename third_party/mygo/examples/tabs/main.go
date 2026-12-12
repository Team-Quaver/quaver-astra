// Tabs shows the navigation of phones: the system's own bar of tabs at the
// bottom of the screen (UIKit's tab bar, Material's bottom navigation), a
// window of native UI or a web page in each, and a stack of windows pushed
// over a tab's, under the system's navigation bar with its back button.
// The settings tab shows its pages with a router as the system's stack
// (Router.SystemStack), its about page hiding the bar of tabs. On desktops,
// the tabs' windows are windows, and the router's pages show under a back
// button of its own.
//
//	go run ./cmd/mygo dev -platform ios examples/tabs
//	go run ./cmd/mygo dev -platform android examples/tabs
package main

import (
	"fmt"
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// app is the state the windows show.
type app struct {
	tabs   *mygo.Tabs
	home   *mygo.Window
	liked  *ui.Set[int]
	notify *ui.Signal[bool]
	dark   *ui.Signal[bool]
	wifi   *ui.Signal[bool]
	// router shows the settings tab's pages.
	router *ui.Router
	// fullAbout has the about page take the whole height, hiding the bar
	// of tabs as it goes onto the stack (Route.HideTabs).
	fullAbout *ui.Signal[bool]
	// themed shows the app in the dark appearance or the system's:
	// mygo.Theme's, but in tests.
	themed func(dark bool)
}

func newApp() *app {
	a := &app{liked: ui.NewSet[int](), notify: ui.NewSignal(false), dark: ui.NewSignal(false),
		wifi: ui.NewSignal(false), router: ui.NewRouter("/"), fullAbout: ui.NewSignal(true), themed: themed}
	// On phones, the system's stack shows the settings' pages, under its
	// navigation bar; elsewhere nothing changes.
	a.router.SystemStack = true
	return a
}

func themed(dark bool) {
	if dark {
		mygo.Theme.SetSource(mygo.ThemeDark)
	} else {
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

var fruits = []string{"Apple", "Banana", "Cherry", "Dragon fruit", "Elderberry", "Fig", "Grape", "Honeydew",
	"Kiwi", "Lemon", "Mango", "Nectarine", "Orange", "Papaya", "Quince", "Raspberry", "Strawberry", "Tangerine"}

var (
	fill      = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	list      = s.Of(s.Padding(16), s.Gap(8))
	muted     = s.TextColor(s.Palette.TextMuted)
	item      = s.Of(s.Direction(s.Horizontal), s.Padding(14, 16), s.Gap(12), s.Align(s.Center), s.Background(s.Palette.Surface), s.Radius(12), s.Cursor(s.CursorPointer))
	grow      = s.Grow(1)
	heart     = s.TextColor(s.Palette.Accent)
	chevron   = s.Of(s.TextColor(s.Palette.TextMuted), s.FontSize(20))
	pageStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24), s.Gap(16))
	setting   = s.Of(s.Direction(s.Horizontal), s.Padding(12, 16), s.Align(s.Center), s.Background(s.Palette.Surface), s.Radius(12))
	back      = s.AlignSelf(s.Start)
	bar       = s.Padding(8)
)

// homeView lists the fruits; choosing one pushes its window.
func (a *app) homeView() {
	ui.ScrollView().Style(fill).Children(func() {
		ui.Column().Style(list).Children(func() {
			ui.Text("Choose a fruit: its page slides in over this one, with a back button.").Style(muted)
			for i, name := range fruits {
				ui.Row().Style(item).Label(name).Role(ui.RoleButton).Focusable().OnClick(func() { a.open(i) }).Children(func() {
					ui.Text(name).Style(grow)
					ui.Show(func() bool { return a.liked.Has(i) }, func() { ui.Text("♥").Style(heart) })
					ui.Text("›").Style(chevron)
				})
			}
		})
	})
}

// detailView is fruit i's page.
func (a *app) detailView(i int, full, sheet func()) func() {
	return func() {
		// The navigation bar shows the window's title.
		ui.Column().Style(pageStyle).Children(func() {
			ui.Textf("Fruit number %d of %d.", i+1, len(fruits)).Style(muted)
			ui.PrimaryButton(func() string {
				if a.liked.Has(i) {
					return "Unlike"
				}
				return "Like"
			}).OnClick(func() {
				a.liked.Toggle(i)
				a.updateBadge()
			})
			ui.Button("Full screen").OnClick(full)
			ui.Button("Sheet").OnClick(sheet)
		})
	}
}

// open pushes the window of fruit i over the home tab's.
func (a *app) open(i int) {
	var detail *mygo.Window
	detail = mygo.NewWindow(mygo.WindowOptions{
		Title:  fruits[i],
		Hidden: true,
		Content: ui.View(a.detailView(i,
			func() { a.fullScreen(detail, fruits[i], 1) },
			func() { a.openSheet(detail, fruits[i]) },
		)),
	})
	a.home.Push(detail)
}

// openSheet presents a native sheet over w with medium and large detents,
// showing detent tracking, programmatic detent changes, nested pushing
// inside the sheet, and scrollable content.
func (a *app) openSheet(w *mygo.Window, name string) {
	detent := ui.NewSignal(0)
	var sheetWin *mygo.Window
	var sheet *mygo.Sheet
	sheetWin = mygo.NewWindow(mygo.WindowOptions{
		Title:  name + " notes",
		Hidden: true,
		Content: ui.View(func() {
			ui.Column().Style(pageStyle).Children(func() {
				ui.Textf("Native sheet for %s", name).Style(s.FontSize(18), s.FontWeight(s.Bold))
				ui.Text(func() string {
					if detent.Get() == 0 {
						return "Medium detent — drag up to expand or down to dismiss."
					}
					return "Large detent — scroll the list below or drag down to collapse."
				}).Style(muted)
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button(func() string {
						if detent.Get() == 0 {
							return "Expand"
						}
						return "Half"
					}).OnClick(func() {
						next := 1 - detent.Peek()
						detent.Set(next)
						sheet.SetDetent(next)
					})
					ui.Button("Push").OnClick(func() { a.fullScreen(sheetWin, name+" sheet", 1) })
					ui.Button("Done").OnClick(func() { sheet.Dismiss() })
				})
				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
					ui.Column().Style(s.Gap(8)).Children(func() {
						for n := 1; n <= 20; n++ {
							ui.Row().Style(item).Children(func() {
								ui.Textf("Note %d for %s", n, name)
							})
						}
					})
				})
			})
		}),
	})
	sheet = mygo.PresentSheet(w, sheetWin, mygo.SheetOptions{Detents: []float64{0.5, 1}})
	sheet.OnDetent(func(i int) { detent.Set(i) })
}

// fullScreen pushes a page of the whole screen over w: the bar of tabs
// hides until it is popped, through the pages pushed over it too.
func (a *app) fullScreen(w *mygo.Window, name string, depth int) {
	var page *mygo.Window
	page = mygo.NewWindow(mygo.WindowOptions{
		Title:              fmt.Sprintf("%s, level %d", name, depth),
		Hidden:             true,
		HideTabsWhenPushed: depth == 1,
		Content: ui.View(func() {
			ui.Column().Style(pageStyle).Children(func() {
				ui.Text("No bar of tabs here: this page has the whole height.").Style(muted)
				ui.Button("Deeper").OnClick(func() { a.fullScreen(page, name, depth+1) })
			})
		}),
	})
	w.Push(page)
}

// updateBadge counts the fruits liked on the home tab.
func (a *app) updateBadge() {
	if a.tabs == nil {
		return
	}
	badge := ""
	if n := a.liked.PeekLen(); n > 0 {
		badge = fmt.Sprint(n)
	}
	a.tabs.SetBadge(0, badge)
}

// settingsView shows the settings tab's pages with a router: on phones
// the system's stack shows them, under its navigation bar with its back
// button; elsewhere they show under a back button of their own while
// there is a page to go back to. The about page can have the whole
// height: it hides the bar of tabs (Route.HideTabs), until the router goes
// back past it.
func (a *app) settingsView() {
	ui.Effect(func() { a.themed(a.dark.Get()) })
	inStack := a.router.InSystemStack()
	ui.Column().Style(fill).Children(func() {
		ui.Show(func() bool { return !inStack && a.router.CanGoBack() }, func() {
			ui.Row().Style(bar).Children(func() {
				ui.Button("‹ Back").Style(back).OnClick(a.router.Back)
			})
		})
		a.router.View(func(r *ui.Route) {
			switch {
			case r.Match("/"):
				r.Title("Settings")
				a.settingsList()
			case r.Match("/about"):
				r.Title("About")
				r.HideTabs(a.fullAbout)
				a.aboutView()
			case r.Match("/about/licenses"):
				r.Title("Licenses")
				ui.Column().Style(pageStyle).Children(func() {
					ui.Text("The pages pushed over the about page keep the bar of tabs as it left it.").Style(muted)
				})
			}
		})
	})
}

func (a *app) settingsList() {
	setting := func(label string, on *ui.Signal[bool]) {
		ui.Row().Style(setting).Children(func() {
			ui.Text(label).Style(grow)
			ui.Switch(on, "").Label(label)
		})
	}
	ui.ScrollView().Style(fill).Children(func() {
		ui.Column().Style(list).Children(func() {
			setting("Notifications", a.notify)
			setting("Wi-Fi", a.wifi)
			setting("Dark appearance", a.dark)
			setting("Full-screen about page", a.fullAbout)
			ui.Row().Style(item).Label("About").Role(ui.RoleButton).Focusable().
				OnClick(func() { a.router.Push("/about") }).Children(func() {
				ui.Text("About").Style(grow)
				ui.Text("›").Style(chevron)
			})
		})
	})
}

// aboutView has the whole height when the settings ask for it.
func (a *app) aboutView() {
	ui.Column().Style(pageStyle).Children(func() {
		ui.Text(func() string {
			if a.fullAbout.Get() {
				return "No bar of tabs here: this page has the whole height."
			}
			return "The bar of tabs shows here: turn on \"Full-screen about page\" in the settings to hide it."
		}).Style(muted)
		ui.Button("Licenses").OnClick(func() { a.router.Push("/about/licenses") })
	})
}

// Greeter is callable from the web tab's page.
type Greeter struct{}

func (Greeter) Greet(name string) string { return "Hello, " + name + ", from Go!" }

const page = `<!doctype html>
<html>
<head>
  <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
  <style>
    :root { color-scheme: light dark; font-family: system-ui, sans-serif; }
    body { margin: 0; padding: 24px; padding-top: max(24px, env(safe-area-inset-top)); }
    button { font: inherit; padding: 10px 16px; border-radius: 10px; border: 0; background: #0a84ff; color: white; }
  </style>
</head>
<body>
  <h1>A web page</h1>
  <p>This tab shows a page in the system's web view; it calls Go:</p>
  <button onclick="mygo.call('Greeter.Greet', 'tabs').then(t => document.getElementById('out').textContent = t)">Greet</button>
  <p id="out"></p>
</body>
</html>`

func main() {
	a := newApp()
	mygo.Bind(Greeter{})
	mygo.App.WhenReady(func() {
		a.home = mygo.NewWindow(mygo.WindowOptions{Title: "Fruits", Hidden: true, Content: ui.View(a.homeView)})
		web := mygo.NewWindow(mygo.WindowOptions{Title: "Web", Hidden: true})
		web.Page().LoadHTML(page, "")
		settings := mygo.NewWindow(mygo.WindowOptions{Title: "Settings", Hidden: true, Content: ui.View(a.settingsView)})
		var err error
		a.tabs, err = mygo.NewTabs(
			mygo.TabItem{Title: "Fruits", Symbol: "leaf", Icon: homeIcon, Window: a.home},
			mygo.TabItem{Title: "Web", Symbol: "globe", Icon: globeIcon, Window: web},
			mygo.TabItem{Title: "Settings", Symbol: "gearshape", Icon: gearIcon, Window: settings},
		)
		if err != nil {
			log.Fatal(err)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
