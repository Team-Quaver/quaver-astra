// Mobile shows what phones and tablets ask of native UI: gestures, sheets,
// wheels, swiped pages and rows, the keyboards of text fields, and what the
// system offers apps. Package ui/mobile builds most of it.
//
//	go run ./cmd/mygo dev -platform ios examples/mobile
//	go run ./cmd/mygo dev -platform android examples/mobile
package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/plugins/background"
	"github.com/egoist/mygo/plugins/biometrics"
	"github.com/egoist/mygo/plugins/camera"
	"github.com/egoist/mygo/plugins/imagepicker"
	"github.com/egoist/mygo/plugins/location"
	"github.com/egoist/mygo/plugins/maps"
	"github.com/egoist/mygo/plugins/permissionflow"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/plugins/sensors"
	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/plugins/videoplayer"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/egoist/mygo/ui/netimage"
)

type app struct {
	win *mygo.Window
	tab *ui.Signal[int]

	// Widgets.
	sheet, actions, drawer, picker, datePicker *ui.Signal[bool]
	wifi, dark                                 *ui.Signal[bool]
	size                                       *ui.Signal[int]
	when                                       *ui.Signal[time.Time]
	picked                                     *ui.Signal[string]

	// Lists.
	refreshing *ui.Signal[bool]
	rows       *ui.Signal[[]string]
	nextRow    int

	// Pages.
	page     *ui.Signal[int]
	zoom     *ui.Signal[mobile.Zoom]
	overPage *ui.Signal[int]
	videoNow *ui.Signal[videoplayer.State]

	// Keyboards.
	username, email, password, code, phone, url, amount, search, notes *ui.Signal[string]
	searched                                                           *ui.Signal[string]

	// System.
	link    *ui.Signal[string]
	bars    *ui.Signal[bool]
	status  *ui.Signal[string]
	results *ui.Signal[map[string]string]
	camOn   *ui.Signal[bool]
	mapOn   *ui.Signal[bool]
}

func newApp() *app {
	a := &app{
		tab:   ui.NewSignal(0),
		sheet: ui.NewSignal(false), actions: ui.NewSignal(false), drawer: ui.NewSignal(false),
		picker: ui.NewSignal(false), datePicker: ui.NewSignal(false),
		wifi: ui.NewSignal(true), dark: ui.NewSignal(false), size: ui.NewSignal(2),
		when: ui.NewSignal(time.Now()), picked: ui.NewSignal(""),
		refreshing: ui.NewSignal(false), rows: ui.NewSignalFunc[[]string](nil, slices.Equal),
		page: ui.NewSignal(0), zoom: ui.NewSignal(mobile.Zoom{}), overPage: ui.NewSignal(0),
		videoNow: ui.NewSignal(videoplayer.State{}),
		username: ui.NewSignal(""), email: ui.NewSignal(""), password: ui.NewSignal(""), code: ui.NewSignal(""), phone: ui.NewSignal(""),
		url: ui.NewSignal(""), amount: ui.NewSignal(""), search: ui.NewSignal(""), notes: ui.NewSignal(""),
		searched: ui.NewSignal(""),
		link:     ui.NewSignal(""), bars: ui.NewSignal(false), status: ui.NewSignal(""),
		results: ui.NewSignalFunc(map[string]string{}, func(a, b map[string]string) bool { return false }),
		camOn:   ui.NewSignal(false), mapOn: ui.NewSignal(false),
	}
	var rows []string
	for i := range 30 {
		rows = append(rows, fmt.Sprintf("Row %d", i+1))
	}
	a.rows.Set(rows)
	return a
}

// result notes what a row of the system's tab found.
func (a *app) result(key, s string) {
	m := a.results.Peek()
	m[key] = s
	a.results.Set(m)
}

var (
	fill     = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	page     = s.Of(s.Padding(8, 0, 24, 0), s.Gap(16))
	muted    = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.Padding(0, 16))
	headline = s.Of(s.FontSize(22), s.FontWeight(s.Bold))
	white    = s.RGB(255, 255, 255)
)

func row(o mobile.RowOptions, fn func()) ui.Element {
	r := mobile.ListRow(o)
	if fn != nil {
		r.OnClick(fn).Focusable()
	}
	return r
}

func (a *app) widgets() {
	ui.ScrollView().Style(fill).Children(func() {
		ui.Column().Style(page).Children(func() {
			mobile.Section("Presented", func() {
				row(mobile.RowOptions{Title: "Sheet", Subtitle: "Two detents; drag it", Disclosure: true}, func() { a.sheet.Set(true) })
				row(mobile.RowOptions{Title: "Action sheet", Disclosure: true}, func() { a.actions.Set(true) })
				row(mobile.RowOptions{Title: "Drawer", Disclosure: true}, func() { a.drawer.Set(true) })
				row(mobile.RowOptions{Title: "Wheel", Disclosure: true, Trailing: func() {
					ui.Text(func() string { return sizes[a.size.Get()] }).Style(s.TextColor(s.Palette.TextMuted))
				}}, func() { a.picker.Set(true) })
				row(mobile.RowOptions{Title: "Date", Disclosure: true, Trailing: func() {
					ui.Text(func() string { return a.when.Get().Format("2 Jan 2006, 15:04") }).Style(s.TextColor(s.Palette.TextMuted))
				}}, func() { a.datePicker.Set(true) })
			})
			mobile.Section("Controls", func() {
				mobile.ListRow(mobile.RowOptions{Title: "Wi-Fi", Trailing: func() { mobile.Switch(a.wifi, "Wi-Fi") }})
				mobile.ListRow(mobile.RowOptions{Title: "Dark", Trailing: func() { mobile.Switch(a.dark, "Dark") }})
			})
			ui.Text(func() string {
				if p := a.picked.Get(); p != "" {
					return "Chose " + p
				}
				return ""
			}).Style(muted)
		})
	})
	mobile.Sheet(a.sheet, mobile.SheetOptions{Detents: []float32{0.45, 0.9}, Label: "Sheet"}, func() {
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			ui.Column().Style(s.Padding(8, 16), s.Gap(12)).Children(func() {
				ui.Text("A sheet").Style(headline)
				ui.Text("Drag it between its two heights, or down and away. What it holds scrolls.").Style(s.TextColor(s.Palette.TextMuted))
				for i := range 30 {
					ui.Textf("Row %d", i+1)
				}
			})
		})
	})
	choose := func(s string) func() { return func() { a.picked.Set(s) } }
	mobile.ActionSheet(a.actions, mobile.ActionSheetOptions{Title: "Photo", Message: "What should happen to it?"},
		mobile.Action{Label: "Share", OnTap: choose("Share")},
		mobile.Action{Label: "Duplicate", OnTap: choose("Duplicate")},
		mobile.Action{Label: "Delete", Destructive: true, OnTap: choose("Delete")},
	)
	mobile.Drawer(a.drawer, mobile.DrawerOptions{}, func() {
		ui.Column().Style(s.Padding(56, 16, 16, 16), s.Gap(12)).Children(func() {
			ui.Text("Navigation").Style(headline)
			for _, s := range []string{"Inbox", "Sent", "Drafts", "Trash"} {
				mobile.ListRow(mobile.RowOptions{Title: s})
			}
		})
	})
	mobile.Sheet(a.picker, mobile.SheetOptions{Detents: []float32{0.38}, Label: "Size"}, func() {
		ui.Column().Style(s.Padding(8, 16)).Children(func() { mobile.Wheel(a.size, sizes) })
	})
	mobile.Sheet(a.datePicker, mobile.SheetOptions{Detents: []float32{0.6}, Label: "Date"}, func() {
		ui.Column().Style(s.Padding(8, 16), s.Gap(8)).Children(func() {
			mobile.DatePicker(a.when)
			mobile.TimePicker(a.when)
		})
	})
}

var sizes = []string{"Extra small", "Small", "Medium", "Large", "Extra large", "Huge"}

func (a *app) lists() {
	c := ui.Current()
	ui.ScrollView().Style(fill).PullToRefresh(a.refreshing, func() {
		go func() {
			time.Sleep(1200 * time.Millisecond)
			c.Post(func() {
				a.nextRow++
				a.rows.Set(append([]string{fmt.Sprintf("New row %d", a.nextRow)}, a.rows.Peek()...))
				a.refreshing.Set(false)
			})
		}()
	}).Children(func() {
		ui.Text("Pull down to refresh. Swipe a row aside. Hold one for its menu.").Style(s.TextColor(s.Palette.TextMuted), s.Padding(12, 16))
		ui.Row().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Gap(8), s.Padding(0, 16), s.NoShrink(true)).Children(func() {
			for i := range 24 {
				url := fmt.Sprintf("https://picsum.photos/seed/mygo%d/240", i)
				netimage.Image(url, netimage.Options{MaxSide: 240}).Style(s.Width(80), s.Height(80), s.Radius(8), s.NoShrink(true))
			}
		})
		remove := func(r string) {
			a.rows.Set(slices.DeleteFunc(slices.Clone(a.rows.Peek()), func(s string) bool { return s == r }))
		}
		ui.For(a.rows, func(r string) string { return r }, func(r string) {
			mobile.SwipeRow(nil, mobile.SwipeOptions{
				Leading:  []mobile.SwipeAction{{Label: "Pin"}},
				Trailing: []mobile.SwipeAction{{Label: "Delete", Destructive: true, OnTap: func() { remove(r) }}},
			}, func() {
				mobile.ListRow(mobile.RowOptions{Title: r, Subtitle: "Swipe me"}).ContextMenu(func(m *ui.Menu) {
					m.Item("Copy").OnClick(func() { c.WriteClipboard(r) })
					m.Item("Delete").OnClick(func() { remove(r) })
				})
			})
			ui.Divider()
		})
	})
}

const webPage = `<!doctype html><meta name=viewport content="width=device-width,initial-scale=1">
<style>body{font:16px system-ui;margin:12px;background:#fef3c7}button{font-size:16px;padding:8px 12px}</style>
<h3 style="margin:0 0 8px">A web page</h3><button onclick="this.textContent='Tapped '+(++n)">Tap the page</button>
<input placeholder="Type here" style="font-size:16px;margin-left:8px;width:110px"><script>var n=0</script>`

var pageColors = []s.Color{s.Hex("#2563eb"), s.Hex("#16a34a"), s.Hex("#d97706"), s.Hex("#db2777")}

func (a *app) pagesView() {
	ui.Column().Style(fill).Children(func() {
		if web, err := a.win.NewWebView(mygo.WebViewOptions{}); err == nil {
			web.Page().LoadHTML(webPage, "")
			// A web page among native UI, and native UI over it.
			ui.Box().Style(s.Height(130), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
				ui.WebView(web).Style(fill)
				ui.Textf("Native over the page: %d", a.overPage).Style(s.Position(s.Absolute), s.Right(8), s.Bottom(8),
					s.Padding(6, 10), s.Radius(8), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.FontSize(13)).
					OnClick(func() { a.overPage.Set(a.overPage.Peek() + 1) })
			})
		}
		mobile.PageView(a.page, len(pageColors), func(i int) {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(pageColors[i]), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Textf("Page %d", i+1).Style(s.FontSize(32), s.FontWeight(s.Bold), s.TextColor(white))
			})
		}).Style(s.Height(110), s.Width(s.Fill), s.NoShrink(true))
		mobile.PageDots(a.page, len(pageColors))
		a.videoView()
		ui.Text("Pinch to zoom, double tap, drag").Style(muted)
		mobile.Zoomable(a.zoom, mobile.ZoomOptions{}, func() {
			ui.Box().Style(fill).Draw(func(p *ui.Painter, r ui.Rect) {
				const n = 8
				cw, ch := r.W/n, r.H/n
				for y := range n {
					for x := range n {
						col := s.Hex("#dbeafe")
						if (x+y)%2 == 0 {
							col = s.Hex("#1e3a8a")
						}
						p.Fill(ui.Rect{X: r.X + float32(x)*cw, Y: r.Y + float32(y)*ch, W: cw, H: ch}, col, 0)
					}
				}
			})
		}).Style(s.Width(s.Fill), s.Grow(1))
	})
}

const videoURL = "https://devstreaming-cdn.apple.com/videos/streaming/examples/bipbop_4x3/bipbop_4x3_variant.m3u8"

// videoView plays a video in the view, with native UI's controls over it.
func (a *app) videoView() {
	c := ui.Current()
	p, err := videoplayer.New(a.win, videoURL, videoplayer.Options{AutoPlay: true, Muted: true})
	if err != nil {
		ui.Text(err.Error()).Style(muted)
		return
	}
	p.OnState(func(s videoplayer.State) { c.Post(func() { a.videoNow.Set(s) }) })
	ui.Box().Style(s.Height(120), s.Width(s.Fill), s.NoShrink(true), s.Background(s.RGB(0, 0, 0))).Children(func() {
		ui.WebView(p).Style(fill)
		ui.Text(func() string {
			sv := a.videoNow.Get()
			label := "Pause"
			if !sv.Playing {
				label = "Play"
			}
			return fmt.Sprintf("%s %v / %v", label, sv.Position.Truncate(time.Second), sv.Duration.Truncate(time.Second))
		}).Style(s.Position(s.Absolute), s.Left(8), s.Bottom(8), s.Padding(4, 8), s.Radius(6),
			s.Background(s.RGBA(0, 0, 0, 0.6)), s.TextColor(white), s.FontSize(13)).OnClick(func() {
			if a.videoNow.Peek().Playing {
				p.Pause()
			} else {
				p.Play()
			}
		})
	})
}

func field(label string, value *ui.Signal[string]) *ui.TextInputElement {
	var in *ui.TextInputElement
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		in = ui.TextInput(value)
		in.Label(label)
	})
	return in
}

func (a *app) keyboards() {
	ui.ScrollView().Style(fill).Children(func() {
		ui.Column().Style(s.Padding(16), s.Gap(12)).Children(func() {
			field("Username", a.username).Keyboard(ui.KeyboardASCII).ReturnKey(ui.ReturnNext)
			field("Email", a.email).Keyboard(ui.KeyboardEmail).Autofill(ui.AutofillEmail).ReturnKey(ui.ReturnNext).
				Capitalize(ui.CapitalizeNone).Autocorrect(false)
			field("Password", a.password).Autofill(ui.AutofillPassword).ReturnKey(ui.ReturnNext)
			field("One-time code", a.code).Keyboard(ui.KeyboardNumber).Autofill(ui.AutofillOneTimeCode)
			field("Phone", a.phone).Keyboard(ui.KeyboardPhone).Autofill(ui.AutofillPhone)
			field("Website", a.url).Keyboard(ui.KeyboardURL).ReturnKey(ui.ReturnGo).Autocorrect(false).Capitalize(ui.CapitalizeNone)
			field("Amount", a.amount).Keyboard(ui.KeyboardDecimal)
			field("Search", a.search).Keyboard(ui.KeyboardSearch).ReturnKey(ui.ReturnSearch).
				OnSubmit(func() { a.searched.Set(a.search.Peek()) })
			ui.Text(func() string {
				if s := a.searched.Get(); s != "" {
					return "Searched for " + s
				}
				return ""
			}).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text("Notes").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.TextArea(a.notes).Capitalize(ui.CapitalizeSentences).Label("Notes").Style(s.Height(120))
		})
	})
}

func (a *app) system() {
	c := ui.Current()
	ui.Effect(func() { mygo.SystemBars.SetHidden(a.bars.Get()) })
	result := func(key string) func() string { return func() string { return a.results.Get()[key] } }
	ui.ScrollView().Style(fill).Children(func() {
		ui.Column().Style(page).Children(func() {
			mobile.Section("Feel", func() {
				for _, h := range []struct {
					name string
					play func()
				}{{"Selection", mygo.Haptics.Selection}, {"Light", mygo.Haptics.Light}, {"Heavy", mygo.Haptics.Heavy},
					{"Success", mygo.Haptics.Success}, {"Error", mygo.Haptics.Error}} {
					row(mobile.RowOptions{Title: h.name}, h.play)
				}
			})
			mobile.Section("The system", func() {
				row(mobile.RowOptions{Title: "Share", Subtitle: "Text and a link", Disclosure: true}, func() {
					go func() {
						if err := mygo.Share(mygo.ShareOptions{Text: "Made with MyGo", URL: "https://github.com/egoist/mygo"}); err != nil {
							log.Print(err)
						}
					}()
				})
				mobile.ListRow(mobile.RowOptions{Title: "Hide the system's bars", Trailing: func() { mobile.Switch(a.bars, "Hide the system's bars") }})
				row(mobile.RowOptions{Title: "Another window", Subtitle: "Over this one", Disclosure: true}, func() {
					var w *mygo.Window
					w = mygo.NewWindow(mygo.WindowOptions{Title: "Another window", OwnScene: true, Content: ui.View(func() {
						ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Accent), s.Padding(80, 24, 24, 24), s.Gap(16)).Children(func() {
							ui.Text("A window of its own").Style(s.FontSize(24), s.TextColor(white))
							ui.Button("Close").OnClick(func() { w.Close() })
						})
					})})
					w.Show()
				})
				row(mobile.RowOptions{Title: "Hold on its side"}, func() { mygo.SetOrientations(mygo.OrientationLandscape) })
				row(mobile.RowOptions{Title: "Turn freely"}, func() { mygo.SetOrientations(mygo.OrientationAny) })
				ui.Show(func() bool { return a.link.Get() != "" }, func() {
					mobile.ListRow(mobile.RowOptions{Title: "Opened with", Trailing: func() { ui.Text(a.link) }})
				})
				row(mobile.RowOptions{Title: "Network and battery", Trailing: func() { ui.Text(a.status).Style(muted) }}, func() {
					go func() {
						n, b := mygo.Network.Status(), mygo.Power.Battery()
						s := fmt.Sprintf("online %v, metered %v; battery %.0f%%, charging %v", n.Online, n.Metered, b.Level*100, b.Charging)
						c.Post(func() { a.status.Set(s) })
					}()
				})
			})
			mobile.Section("Plugins with native code", func() {
				run := func(title string, fn func(ctx context.Context) string) {
					mobile.ListRow(mobile.RowOptions{Title: title, Trailing: func() { ui.Text(result(title)).Style(muted) }}).OnClick(func() {
						go func() {
							s := fn(context.Background())
							c.Post(func() { a.result(title, s) })
						}()
					}).Focusable()
				}
				run("Where am I", func(ctx context.Context) string {
					f, err := location.Current(ctx)
					if err != nil {
						return err.Error()
					}
					return fmt.Sprintf("%.4f, %.4f ±%.0f m", f.Latitude, f.Longitude, f.Accuracy)
				})
				run("Is it me", func(ctx context.Context) string {
					kind, err := biometrics.Available(ctx)
					if err != nil {
						return err.Error()
					}
					if kind == biometrics.None {
						return "this device has no way to tell"
					}
					if err := biometrics.Authenticate(ctx, "Confirm it's you"); err != nil {
						return err.Error()
					}
					return "It's you, by " + string(kind)
				})
				run("Choose a photo", func(ctx context.Context) string {
					paths, err := imagepicker.Pick(ctx, imagepicker.Options{})
					if err != nil {
						return err.Error()
					}
					return fmt.Sprint(paths)
				})
				run("Read the accelerometer", func(ctx context.Context) string {
					done := make(chan sensors.Reading, 1)
					stop, err := sensors.Watch(ctx, sensors.Accelerometer, 100*time.Millisecond, func(r sensors.Reading) {
						select {
						case done <- r:
						default:
						}
					})
					if err != nil {
						return err.Error()
					}
					defer stop()
					select {
					case r := <-done:
						return fmt.Sprintf("%.2f, %.2f, %.2f m/s²", r.X, r.Y, r.Z)
					case <-time.After(2 * time.Second):
						return "no reading"
					}
				})
				mobile.ListRow(mobile.RowOptions{Title: "Camera", Trailing: func() { mobile.Switch(a.camOn, "Camera") }})
				ui.Show(a.camOn, func() { a.camera() })
				mobile.ListRow(mobile.RowOptions{Title: "Map", Trailing: func() { mobile.Switch(a.mapOn, "Map") }})
				ui.Show(a.mapOn, func() { a.world() })
				ui.Text(result("map")).Style(muted)
				ui.Text(result("camera")).Style(muted)
				run("Play a tone", func(ctx context.Context) string {
					samples := make([]float32, 48000)
					for i := range samples {
						samples[i] = 0.2 * float32(math.Sin(2*math.Pi*440*float64(i)/48000))
					}
					p := audio.NewSound(48000, 1, samples).NewPlayer()
					p.Play()
					time.Sleep(500 * time.Millisecond)
					return fmt.Sprintf("at %v of a second", p.Position())
				})
				run("May it use the camera", func(ctx context.Context) string {
					st, err := permissionflow.Check(permissionflow.Camera)
					if err != nil {
						return err.Error()
					}
					if st == permissionflow.NotDetermined {
						if st, err = permissionflow.Request(ctx, permissionflow.Camera); err != nil {
							return err.Error()
						}
					}
					return st.String()
				})
				run("Run a task in the background", func(ctx context.Context) string {
					if err := background.Schedule(ctx, "count", background.Options{Delay: 30 * time.Second}); err != nil {
						return err.Error()
					}
					n := 0
					preferences.Get("background runs", &n)
					return fmt.Sprintf("due in 30 seconds, leave the app; it ran %d times", n)
				})
				run("What time is it", func(ctx context.Context) string { return time.Now().Format("15:04 MST, Monday") })
				run("Keep a note in SQLite", func(ctx context.Context) string {
					dir, err := mygo.App.Path(mygo.PathUserData)
					if err != nil {
						return err.Error()
					}
					db, err := sqlite.Open(ctx, filepath.Join(dir, "notes.db"), sqlite.OpenOptions{})
					if err != nil {
						return err.Error()
					}
					defer db.Close()
					// Full-text search, on a table that outlives the app.
					if _, err := db.Execute(ctx, "CREATE VIRTUAL TABLE IF NOT EXISTS notes USING fts5(body)"); err != nil {
						return err.Error()
					}
					if _, err := db.Execute(ctx, "INSERT INTO notes VALUES (?)", "made with mygo"); err != nil {
						return err.Error()
					}
					r, err := db.Query(ctx, "SELECT count(*), sqlite_version() FROM notes WHERE notes MATCH 'mygo'")
					if err != nil {
						return err.Error()
					}
					return fmt.Sprintf("%v notes found, SQLite %v", r.Values[0][0], r.Values[0][1])
				})
				run("Count launches", func(ctx context.Context) string {
					n := 0
					preferences.Get("launches", &n)
					n++
					if err := preferences.Set("launches", n); err != nil {
						return err.Error()
					}
					return fmt.Sprintf("%d, kept between runs", n)
				})
			})
			ui.Text("Native UI, drawn by MyGo.").Style(muted)
		})
	})
}

// camera shows the camera's picture, while its switch is on.
func (a *app) camera() {
	c := ui.Current()
	cam, err := camera.New(a.win, camera.Options{OnCode: func(code camera.Code) {
		c.Post(func() { a.result("camera", "QR code: "+code.Text) })
	}})
	if err != nil {
		a.result("camera", err.Error())
		return
	}
	ui.OnCleanup(cam.Destroy)
	ui.Box().Style(s.Height(240), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		ui.WebView(cam).Style(fill)
		ui.Text("Take a photo").Style(s.Position(s.Absolute), s.Bottom(8), s.Left(8), s.Padding(6, 10), s.Radius(8),
			s.Background(s.RGBA(0, 0, 0, 0.6)), s.TextColor(white)).OnClick(func() {
			go func() {
				p, err := cam.TakePhoto(context.Background())
				c.Post(func() {
					if err != nil {
						p = err.Error()
					}
					a.result("camera", p)
				})
			}()
		})
	})
}

// world shows a map, while its switch is on.
func (a *app) world() {
	c := ui.Current()
	paris := maps.LatLng{Lat: 48.8584, Lng: 2.2945}
	m, err := maps.New(a.win, maps.Options{Center: paris, Zoom: 13})
	if err != nil {
		a.result("map", err.Error())
		return
	}
	ui.OnCleanup(m.Destroy)
	go m.AddMarker(context.Background(), maps.Marker{ID: "tower", At: paris, Title: "Eiffel Tower"})
	m.OnTap(func(at maps.LatLng) {
		c.Post(func() { a.result("map", fmt.Sprintf("tapped %.3f, %.3f", at.Lat, at.Lng)) })
	})
	m.OnMarkerTap(func(id string) { c.Post(func() { a.result("map", "tapped the pin "+id) }) })
	ui.Box().Style(s.Height(240), s.Width(s.Fill), s.NoShrink(true)).Children(func() { ui.WebView(m).Style(fill) })
}

func icon(path func(p *ui.Path, r ui.Rect)) func(p *ui.Painter, r ui.Rect, color s.Color) {
	return func(p *ui.Painter, r ui.Rect, color s.Color) {
		var l ui.Path
		path(&l, r)
		p.StrokePath(&l, 2, color)
	}
}

var tabs = []mobile.BarButton{
	{Label: "Widgets", Icon: icon(func(p *ui.Path, r ui.Rect) {
		p.MoveTo(r.X+3, r.Y+5).LineTo(r.X+21, r.Y+5).MoveTo(r.X+3, r.Y+12).LineTo(r.X+21, r.Y+12).MoveTo(r.X+3, r.Y+19).LineTo(r.X+21, r.Y+19)
	})},
	{Label: "Lists", Icon: icon(func(p *ui.Path, r ui.Rect) {
		p.MoveTo(r.X+4, r.Y+4).LineTo(r.X+20, r.Y+4).LineTo(r.X+20, r.Y+20).LineTo(r.X+4, r.Y+20).Close()
	})},
	{Label: "Pages", Icon: icon(func(p *ui.Path, r ui.Rect) { p.Circle(r.X+12, r.Y+12, 8) })},
	{Label: "Keyboards", Icon: icon(func(p *ui.Path, r ui.Rect) {
		p.MoveTo(r.X+2, r.Y+7).LineTo(r.X+22, r.Y+7).LineTo(r.X+22, r.Y+18).LineTo(r.X+2, r.Y+18).Close()
	})},
	{Label: "System", Icon: icon(func(p *ui.Path, r ui.Rect) {
		p.MoveTo(r.X+12, r.Y+3).LineTo(r.X+21, r.Y+21).LineTo(r.X+3, r.Y+21).Close()
	})},
}

func (a *app) view() {
	c := ui.Current()
	ui.Effect(func() {
		if a.dark.Get() {
			c.SetTheme(ui.DarkTheme())
		} else {
			c.SetTheme(nil)
		}
	})
	views := []func(){a.widgets, a.lists, a.pagesView, a.keyboards, a.system}
	ui.Column().Style(fill).Children(func() {
		mobile.TopBar(mobile.TopBarOptions{Title: "Mobile"})
		// Each tab is made as it first shows, and keeps its scroll.
		for i, v := range views {
			seen := ui.NewMemo(func() bool { return a.tab.Get() == i })
			shown := false
			ui.Box().Style(s.Grow(1), s.Width(s.Fill)).Hidden(func() bool { return a.tab.Get() != i }).Children(func() {
				ui.Show(func() bool { shown = shown || seen.Get(); return shown }, func() { v() })
			})
		}
		mobile.BottomBar(a.tab, tabs...)
	})
}

func main() {
	// The system may start the app just for this, with nothing on screen.
	background.Handle("count", func(ctx context.Context) error {
		n := 0
		preferences.Get("background runs", &n)
		log.Printf("a task in the background, run %d", n+1)
		return preferences.Set("background runs", n+1)
	})
	a := newApp()
	// Back as it was after each reload of mygo dev, and when the system
	// ended it: what its signals hold.
	mygo.KeepState(a)
	mygo.App.OnOpenURL(func(u string) {
		a.link.Set(u)
		a.tab.Set(4)
	})
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "Mobile", Width: 420, Height: 800, Content: ui.View(a.view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
