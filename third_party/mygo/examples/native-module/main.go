// Native-module is an app of native UI that calls native modules, Go
// interfaces implemented in Swift: package language in modules/language,
// with Apple's NaturalLanguage framework, tells the language and the
// sentences of the text typed; package places in modules/places shows a
// map of MapKit, a view of the platform, in the window, and the system's
// share menu; package motion in modules/motion draws into a texture on
// the GPU, which the window shows as any image.
//
//	go run ./cmd/mygo dev examples/native-module
//
// mygo dev and mygo build generate the modules and build their Swift
// packages into the app (see docs/native-modules.md).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/examples/native-module/modules/language"
	"github.com/egoist/mygo/examples/native-module/modules/motion"
	"github.com/egoist/mygo/examples/native-module/modules/places"
	"github.com/egoist/mygo/native"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type app struct {
	win      *mygo.Window
	analyzer language.Analyzer
	err      error
	text     *ui.Signal[string]

	// The map, a view of the platform, made once and shown by the view.
	m       places.Map
	sharing places.Sharing
	center  *ui.Signal[places.Place]
	moved   io.Closer

	// A texture the motion module draws into on the GPU, which the view
	// shows as any image.
	hues     *native.Texture
	animated io.Closer
}

var (
	page    = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24), s.Gap(24), s.Align(s.Stretch))
	half    = s.Of(s.Grow(1), s.Gap(12))
	mapView = s.Of(s.Grow(1), s.Radius(12))
	coords  = s.Of(s.Position(s.Absolute), s.Right(8), s.Bottom(8), s.Padding(8), s.Background(s.Palette.Surface), s.Radius(6))
	muted   = s.TextColor(s.Palette.TextMuted)
	bold    = s.FontWeight(s.Bold)
	disc    = s.Of(s.Width(160), s.Height(160))
	gpu     = s.Of(s.Position(s.Absolute), s.Left(62), s.Top(68), s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255)))
)

func (a *app) view() {
	ui.Row().Style(page).Children(func() {
		ui.Column().Style(half).Children(func() { a.analysis() })
		if a.m == nil {
			return
		}
		ui.Column().Style(half).Children(func() {
			// What the view paints after the map shows over it.
			ui.NativeView(a.m).Style(mapView).Children(func() {
				ui.Text(func() string {
					p := a.center.Get()
					return fmt.Sprintf("%.3f, %.3f", p.Latitude, p.Longitude)
				}).Style(coords)
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				var share ui.Element
				share = ui.Button("Share").OnClick(func() { a.sharing.Share(a.win, share.Bounds(), a.text.Peek()) })
				ui.Button("Paris").OnClick(func() {
					a.visit(places.Place{Latitude: 48.8566, Longitude: 2.3522}, 0.2, "Bienvenue à Paris")
				})
				ui.Button("Tokyo").OnClick(func() {
					a.visit(places.Place{Latitude: 35.6762, Longitude: 139.6503}, 0.3, "東京へようこそ")
				})
			})
		})
	})
}

// visit shows a place on the map, pinned with a greeting whose language the
// language module tells: the places module calls the analyzer itself.
func (a *app) visit(p places.Place, span float64, greeting string) {
	a.m.Show(p, span)
	if a.analyzer != nil {
		a.m.Pin(p, a.analyzer, greeting)
	}
}

// analysis shows the text typed, its language and its sentences, made
// again as the text changes.
func (a *app) analysis() {
	if a.hues != nil {
		ui.Box().Style(disc).Children(func() {
			ui.Image(a.hues).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(80))
			ui.Text("GPU").Style(gpu)
		})
	}
	ui.TextArea(a.text).Placeholder("Type in any language…").Style(s.Height(120))
	if a.err != nil {
		ui.Text(a.err.Error()).Style(muted)
		return
	}
	ui.Dynamic(func() {
		text := a.text.Get()
		lang, err := a.analyzer.DetectLanguage(text)
		switch {
		case errors.Is(err, language.ErrUndetermined):
			ui.Text("Language: undetermined").Style(muted)
		case err != nil:
			ui.Text(err.Error())
		default:
			ui.Textf("Language: %s", lang).Style(bold)
		}
		n := 0
		for tok, err := range a.analyzer.Tokens(context.Background(), text, language.Sentence) {
			if err != nil {
				break
			}
			n++
			ui.Text(fmt.Sprintf("%d. %s", n, tok.Text))
		}
	})
}

func main() {
	a := &app{
		text:   ui.NewSignal("Bonjour tout le monde. Comment allez-vous ?"),
		center: ui.NewSignal(places.Place{}),
	}
	// errors.ErrUnsupported where a module has no implementation.
	a.analyzer, a.err = language.NewAnalyzer()
	if anim, err := motion.NewAnimation(); err == nil {
		a.hues = native.NewTexture()
		a.animated = anim.Attach(a.hues, 320)
	}
	mygo.App.WhenReady(func() {
		// Views are made on the main thread, once the app runs.
		if m, err := places.NewMap(); err == nil {
			a.m = m
			a.sharing, _ = places.NewSharing()
			m.Show(places.Place{Latitude: 48.8566, Longitude: 2.3522}, 0.2)
			a.center.Set(m.Center())
			a.moved = m.OnMove(a.center.Set)
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "Native modules",
			Width:   900,
			Height:  520,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
