// Package roles has the functions of ui whose roles are not a view's
// body though they take a func named fn: drawing over, shortcuts and
// observers of an overlay, a list's reaching its end, reordering.
package main

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type row struct{ ID int }

func view() {
	count := ui.NewSignal(0)
	rows := ui.NewSignalFunc([]row{{1}}, nil)
	ui.Box().DrawOver(func(p *ui.Painter, r ui.Rect) {
		ui.Text("x")    // want `ui.Text made in a Draw function panics`
		_ = count.Get() // want `reads a signal in a Draw function`
	})
	ui.Box().OverlayShortcut(0, ui.KeyEscape, func() {
		count.Set(count.Get() + 1) // a handler reads what it likes
		ui.Box()                   // want `ui.Box made in an event handler panics`
	})
	ui.Box().ObserveInput(func(ev ui.InputEvent) {
		_ = count.Get()
		ui.Spacer() // want `ui.Spacer made in an event handler panics`
	})
	ui.List(rows, func(r row) int { return r.ID }, func(r row, _ ui.ListRow) {
		ui.Text("row")
	}).EndReached(func(last int) {
		_ = count.Get()
		ui.Text("more") // want `ui.Text made in an event handler panics`
	}).Reorder(func(items []int, to int) {
		_ = count.Get()
	})
	ui.Table(rows, func(r row) int { return r.ID }, nil, func(r row, col int) {}).Reorder(func(items []int, to int) {
		_ = count.Get()
	})
	ui.Button("Ask").OnClick(func() {
		ui.AlertDialog(ui.NewSignal(true), "Sure?", "") // want `ui.AlertDialog made in an event handler panics`
	})
	ink := ui.AnimateColorTo(func() s.Color {
		ui.Box() // want `ui.Box made in a binding`
		return s.Palette.Text
	}, ui.Animation{Duration: time.Second})
	_ = ink.Get() // want `ink.Get\(\) reads a signal in a view's body`
	x := ui.AnimateTo(func() float32 { return 1 }, ui.Animation{})
	_ = x.Settled()          // want `x.Settled\(\) reads a signal in a view's body`
	_ = fmt.Sprintf("%v", x) // want `fmt.Sprintf formats signal x`
	var player *ui.VideoPlayer
	_ = player.Position() // want `player.Position\(\) reads a signal in a view's body`
	ui.AfterFrame(func() {
		count.Set(count.Get() + 1) // a handler reads what it likes
		ui.Box()                   // want `ui.Box made in an event handler panics`
	})
	ui.Show(func() bool { return count.Get() > 0 }, part[int])
}

// part is generic, given to Show with its type argument: a view's body.
func part[T any]() {
	n := ui.NewSignal(0)
	_ = n.Get() // want `n.Get\(\) reads a signal in a view's body`
}

func main() {
	ui.Text("early") // want `ui.Text made in package initialization panics`
	_ = ui.View(view)
}
