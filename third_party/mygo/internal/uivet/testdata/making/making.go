// Package making makes elements where no view is being made.
package making

import (
	"github.com/egoist/mygo/ui"
)

var saved = ui.Text("x") // want `ui.Text made in package initialization panics`

// kept is an element kept to reach it later: that is fine in 1.0.
var kept ui.Element

func init() {
	ui.Box() // want `ui.Box made in package initialization panics`
}

func view() {
	open := ui.NewSignal(false)
	ui.Button("Open").Ref(&kept).OnClick(func() {
		ui.Text("opened") // want `ui.Text made in an event handler panics`
		open.Set(true)
	})
	ui.Show(open, func() {
		ui.Text("opened")
	})
	ui.Text(func() string {
		ui.Box() // want `ui.Box made in a binding`
		return ""
	})
	ui.Effect(func() {
		if open.Get() {
			ui.Text("open") // want `ui.Text made in an Effect`
		}
	})
	ui.Watch(func() bool { return open.Get() }, func(on, _ bool) {
		if on {
			ui.Text("open") // Watch's apply may make elements
		}
	})
	c := ui.Current()
	ui.Shortcut(ui.Cmd, ui.KeyN, func() {
		c.Post(func() {
			ui.Spacer() // want `ui.Spacer made in an event handler panics`
		})
		addRow() // a function making elements, called from a handler
	})
	ui.Box().Draw(func(p *ui.Painter, r ui.Rect) {
		ui.Divider() // want `ui.Divider made in a Draw function panics`
		ui.Untrack(func() int { return badge() })
	})
	go func() {
		ui.Text("late") // want `ui.Text made in a goroutine panics`
	}()
	ui.Column().Children(func() {
		ui.For([]string{"a"}, func(s string) string { return s }, func(s string) {
			ui.Text(s)
		})
	})
	section("Title", func() {
		ui.Text("inside")
	})
}

// addRow is called from a handler alone.
func addRow() {
	ui.Text("row") // want `ui.Text made in an event handler panics`
}

// section takes a function making its body, which it calls in Children.
func section(title string, body func()) {
	ui.Column().Children(func() {
		ui.Text(title)
		body()
	})
}

func main() { ui.View(view) }

// badge is called inside Untrack in a Draw, which makes no elements.
func badge() int {
	ui.Text("1") // want `ui.Text made in a Draw function panics`
	return 1
}
