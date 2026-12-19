// Package misc has bindings that write, unstable keys and attributes
// nested where they panic.
package misc

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type todo struct {
	ID    int
	Title string
}

var (
	wide = ui.NewSignal[float32](100)
	on   = ui.NewSignal(false)

	nested  = s.Hover(s.Pressed(s.Opacity(0.5)))                 // want `s.Pressed inside s.Hover: it panics`
	inOf    = s.Focused(s.Of(s.Width(1), s.Exit(s.Opacity(0))))  // want `s.Exit inside s.Focused: it panics`
	follows = s.Hover(s.Width(wide))                             // want `s.Width given a function, signal or memo inside s.Hover: it panics`
	when    = s.Enter(s.When(on, s.Opacity(0)))                  // want `s.When inside s.Enter: it panics`
	live    = s.When(on, ui.LiveOpacity(wide))                   // want `ui.LiveOpacity inside s.When: it panics`
	more    = s.Padding(func() float32 { return wide.Get() }, 4) // want `s.Padding given a function, signal or memo and more values`
	fine    = s.Of(s.Width(0), s.Opacity(0), s.Hover(s.Opacity(0.8)), s.When(on, s.Hover(s.Width(4))), s.Width(wide))
)

func view() {
	count := ui.NewSignal(0)
	seen := ui.NewSignal(0)
	todos := ui.NewSignalFunc([]todo(nil), nil)
	ui.Text(func() string {
		seen.Set(count.Get()) // want `seen.Set\(count.Get\(\)\) writes a signal while a binding runs`
		return ""
	})
	doubled := ui.NewMemo(func() int {
		seen.Update(func(n int) int { return n + 1 }) // want `writes a signal while a binding runs`
		return count.Get() * 2
	})
	ui.Dynamic(func() {
		if count.Get() > 2 {
			count.Set(2) // want `writes a signal while ui.Dynamic runs`
		}
	})
	ui.Effect(func() { seen.Set(count.Get()) }) // want `seen.Set\(count.Get\(\)\) writes a signal in an Effect`
	ui.Watch(count.Get, func(n, _ int) { seen.Set(n) })
	ui.Button("+").OnClick(func() { count.Set(count.Peek() + 1) })
	ui.Textf("%d", doubled)
	ui.Text(func() string {
		local := ui.NewSignal(0) // want `ui.NewSignal in a binding makes a new one`
		return string(rune(local.Get()))
	})
	ui.For(todos, func(t todo) *todo { return &t }, func(t todo) { // want `the key is the address of the key function's copy`
		ui.Text(t.Title)
	})
	ui.For(todos, func(t todo) *string { return &t.Title }, func(t todo) { // want `the key is the address`
		ui.Text(t.Title)
	})
	ui.For(todos, func(t todo) int { return 0 }, func(t todo) { // want `the key is the same for every item`
		ui.Text(t.Title)
	})
	ui.For(todos, func(t todo) int { return t.ID }, func(t todo) {
		ui.Text(t.Title)
	})
	ptrs := ui.NewSignalFunc([]*todo(nil), nil)
	ui.For(ptrs, func(t *todo) *todo { return t }, func(t *todo) {
		ui.Text(t.Title)
	})
	ui.Box().Style(nested, inOf, follows, when, live, more, fine)
}

func main() { ui.View(view) }
