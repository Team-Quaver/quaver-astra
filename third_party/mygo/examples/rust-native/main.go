// Rust-native calls a Rust crate from native UI. The crate is in
// adder/rust, and adder/mygo-plugin.json tells the CLI to build it with
// cargo: mygo dev and mygo build put the library into the app, and package
// ffi binds its functions. Run it with
//
//	go run ./cmd/mygo dev examples/rust-native
//
// or, after building the library for this machine,
//
//	go run ./cmd/mygo native build -target host examples/rust-native
//	go run ./examples/rust-native
package main

import (
	"fmt"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/examples/rust-native/adder"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// state is the window's: the number whose Fibonacci number shows, and the
// library's error loading, if any.
type state struct {
	n   *ui.Signal[uint32]
	err error
}

var (
	page   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12))
	failed = s.Of(s.TextColor(s.Palette.Danger), s.MaxWidth(420))
	muted  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	big    = s.Of(s.FontSize(28), s.FontWeight(s.Bold))
	row    = s.Of(s.Direction(s.Horizontal), s.Gap(8))
	square = s.Width(44)
)

func (s *state) view() {
	ui.Column().Style(page).Children(func() {
		if s.err != nil {
			ui.Text(s.err.Error()).Style(failed)
			return
		}
		ui.Text(adder.Version()).Style(muted)
		ui.Text(func() string {
			n := s.n.Get()
			return fmt.Sprintf("fibonacci(%d) = %d", n, adder.Fibonacci(n))
		}).Style(big)
		ui.Row().Style(row).Children(func() {
			ui.Button("−").Label("Previous").Style(square).Disabled(func() bool { return s.n.Get() == 0 }).
				OnClick(func() { s.n.Set(s.n.Peek() - 1) })
			ui.PrimaryButton("+").Label("Next").Style(square).Disabled(func() bool { return s.n.Get() == 93 }).
				OnClick(func() { s.n.Set(s.n.Peek() + 1) })
		})
		ui.Textf("add(40, 2) = %d · %d vowels in “MyGo calls Rust”", adder.Add(40, 2), adder.CountVowels("MyGo calls Rust")).
			Style(muted)
	})
}

func main() {
	s := &state{n: ui.NewSignal[uint32](10), err: adder.Load()}
	if s.err != nil {
		log.Print(s.err)
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Rust",
			Width:   420,
			Height:  260,
			Content: ui.View(s.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
