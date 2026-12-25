// Screencapture takes the screen with the screencapture plugin, and shows
// what it took in native UI: the main display, or one of the windows on
// the screen, which it lists front first with where they are.
//
//	go run ./examples/screencapture
//
// Nothing is taken or listed before a button asks. On macOS the first
// capture asks for Screen Recording, which a program run from a terminal
// asks for the terminal; build the app (go run ./cmd/mygo build
// examples/screencapture) to see it given to the app. On Linux the
// desktop asks what to share each time, and lists no windows.
package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"slices"
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/screencapture"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// shot is what Capture took, and what it shows.
type shot struct {
	bitmap *ui.Bitmap
	size   image.Point
	what   string
}

// model is the state the window shows, and how it reaches the screen,
// which the test replaces.
type model struct {
	wins   *ui.Signal[[]screencapture.Window]
	listed *ui.Signal[bool]
	// noList is set where the system lists no windows, and lets the user
	// pick one instead.
	noList *ui.Signal[bool]
	shot   *ui.Signal[shot]
	err    *ui.Signal[string]
	busy   *ui.Signal[bool]

	capture func(src screencapture.Source, what string)
	list    func()
}

func newModel() *model {
	return &model{
		wins:   ui.NewSignalFunc[[]screencapture.Window](nil, slices.Equal),
		listed: ui.NewSignal(false),
		noList: ui.NewSignal(false),
		shot:   ui.NewSignal(shot{}),
		err:    ui.NewSignal(""),
		busy:   ui.NewSignal(false),
	}
}

var (
	page    = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	header  = s.Of(s.Direction(s.Horizontal), s.Padding(16, 16, 8, 16), s.Gap(8), s.Align(s.Center))
	intro   = s.Of(s.Grow(1), s.Gap(4))
	title   = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	muted   = s.TextColor(s.Palette.TextMuted)
	small   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	failed  = s.Of(s.TextColor(s.Palette.Danger), s.Padding(0, 16))
	body    = s.Of(s.Direction(s.Horizontal), s.Grow(1), s.Gap(12), s.Padding(8, 16, 16, 16), s.Align(s.Stretch))
	sidebar = s.Of(s.Width(300), s.Shrink(0), s.Gap(8))
	preview = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(6))
	empty   = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
	card    = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Padding(8, 10), s.Align(s.Center), s.Radius(8),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	cardText = s.Of(s.Grow(1), s.Shrink(1), s.Gap(2))
	name     = s.Of(s.FontWeight(s.Bold), s.MaxLines(1))
	where    = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
)

func (m *model) view() {
	ui.Column().Style(page).Children(func() {
		ui.Row().Style(header).Children(func() {
			ui.Column().Style(intro).Children(func() {
				ui.Text("Screen capture").Style(title)
				ui.Text("Take the main display, or list the windows on the screen and take one.").Style(muted)
			})
			ui.Button("List windows").Disabled(m.busy).OnClick(func() {
				m.busy.Set(true)
				m.list()
			})
			ui.PrimaryButton("Take the display").Disabled(m.busy).OnClick(func() {
				m.busy.Set(true)
				m.capture(screencapture.Source{}, "The main display")
			})
		})
		ui.Show(func() bool { return m.err.Get() != "" }, func() {
			ui.Text(m.err).Style(failed)
		})
		ui.Row().Style(body).Children(func() {
			ui.ScrollView().Style(sidebar).Children(m.windowsView)
			ui.Column().Style(preview).Children(func() {
				ui.Dynamic(func() {
					sh := m.shot.Get()
					if sh.bitmap == nil {
						ui.Column().Style(empty).Children(func() {
							ui.Text("Nothing taken yet.").Style(muted)
						})
						return
					}
					ui.Text(fmt.Sprintf("%s, %d×%d pixels", sh.what, sh.size.X, sh.size.Y)).Style(small)
					ui.Image(sh.bitmap).Fit(ui.Contain).Label(sh.what).Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill))
				})
			})
		})
	})
}

// windowsView lists the windows, each with a button that takes it.
func (m *model) windowsView() {
	ui.Dynamic(func() {
		switch {
		case m.noList.Get():
			ui.Text("This system lists no windows: its desktop lets you pick the one to take.").Style(muted)
			ui.Button("Pick a window").Disabled(m.busy).OnClick(func() {
				m.busy.Set(true)
				m.capture(screencapture.WindowSource(0), "The window picked")
			})
		case !m.listed.Get():
			ui.Text("No windows listed yet.").Style(muted)
		case len(m.wins.Get()) == 0:
			ui.Text("No windows on the screen.").Style(muted)
		default:
			ui.For(m.wins, func(w screencapture.Window) uint64 { return w.ID }, m.windowView)
		}
	})
}

// windowView is a window of the list, with a button that takes it.
func (m *model) windowView(w screencapture.Window) {
	title := w.Title
	if title == "" {
		title = w.App
	}
	b := w.Bounds
	ui.Row().Style(card).Children(func() {
		ui.Column().Style(cardText).Children(func() {
			ui.Text(title).Style(name)
			ui.Text(fmt.Sprintf("%s · %d, %d · %d×%d", w.App, b.X, b.Y, b.Width, b.Height)).Style(where)
		})
		ui.Button("Take").Label("Take " + title).Key(strconv.FormatUint(w.ID, 10)).Disabled(m.busy).OnClick(func() {
			m.busy.Set(true)
			m.capture(w.Source(), title)
		})
	})
}

// showWindows shows the windows Windows found, or why it found none.
func (m *model) showWindows(wins []screencapture.Window, err error) {
	m.busy.Set(false)
	if errors.Is(err, errors.ErrUnsupported) {
		m.noList.Set(true)
		m.err.Set("")
		return
	}
	m.wins.Set(wins)
	m.listed.Set(err == nil)
	m.err.Set(explain(err))
}

// show shows what Capture took, or why it took nothing.
func (m *model) show(img *image.RGBA, what string, err error) {
	m.busy.Set(false)
	m.err.Set(explain(err))
	if err == nil {
		m.shot.Set(shot{ui.NewBitmap(img), img.Rect.Size(), what})
	}
}

// explain says what the user can do about an error, "" for none.
func explain(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, screencapture.ErrDenied):
		return err.Error() + ": allow Screen Recording in the system's settings, and start the app again"
	}
	return err.Error()
}

func main() {
	m := newModel()
	var win *mygo.Window
	m.capture = func(src screencapture.Source, what string) {
		go func() {
			img, err := screencapture.Capture(context.Background(), src, screencapture.Options{HideCursor: src.IsWindow()})
			win.Update(func() { m.show(img, what, err) })
		}()
	}
	m.list = func() {
		go func() {
			wins, err := screencapture.Windows(context.Background())
			win.Update(func() { m.showWindows(wins, err) })
		}()
	}
	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "Screen capture",
			Width:   960,
			Height:  640,
			Content: ui.View(m.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
