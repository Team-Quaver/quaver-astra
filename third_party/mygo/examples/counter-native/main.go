// Counter-native is a counter in native UI: a window MyGo draws itself from
// Go, with no web page. The arrow keys count too.
//
//	go run ./examples/counter-native
package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	page   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(16))
	big    = s.Of(s.FontSize(56), s.FontWeight(s.Bold))
	square = s.Width(44)
	muted  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
)

func inc(n int) int { return n + 1 }
func dec(n int) int { return n - 1 }

// counter is the window's view: it runs once, and the count's text is the
// only element that changes as n does.
func counter() {
	n := ui.NewSignal(0)
	ui.Shortcut(0, ui.KeyUp, func() { n.Update(inc) })
	ui.Shortcut(0, ui.KeyDown, func() { n.Update(dec) })
	ui.Column().Style(page).Children(func() {
		ui.Textf("%d", n).Style(big)
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("−").Label("Decrement").Style(square).OnClick(func() { n.Update(dec) })
			ui.Button("Reset").Disabled(func() bool { return n.Get() == 0 }).OnClick(func() { n.Set(0) })
			ui.PrimaryButton("+").Label("Increment").Style(square).OnClick(func() { n.Update(inc) })
		})
		ui.Text("↑ and ↓ count too").Style(muted)
	})
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Counter",
			Width:   360,
			Height:  260,
			Content: ui.View(counter),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
