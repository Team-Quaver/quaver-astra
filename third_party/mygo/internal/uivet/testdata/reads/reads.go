// Package reads has signals read where nothing follows them.
package reads

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type model struct {
	count *ui.Signal[int]
	name  *ui.Signal[string]
	items *ui.Signal[[]string]
	total *ui.Memo[int]
}

var app = &model{
	count: ui.NewSignal(0),
	name:  ui.NewSignal(""),
	items: ui.NewSignalFunc([]string(nil), nil),
}

var dot = s.Of(s.Width(8), s.Height(8))

// view is given to ui.View: its body runs once.
func view() {
	ui.Text(fmt.Sprintf("%d items", app.count.Get())) // want `app.count.Get\(\) reads a signal in a view's body`
	ui.Text(fmt.Sprint(app.count))                    // want `fmt.Sprint formats signal app.count in a view's body`
	ui.Textf("%d items", app.count)
	ui.Text(func() string { return fmt.Sprint(app.count.Get()) })
	if app.name.Get() == "" { // want `app.name.Get\(\) reads a signal`
		ui.Text("anonymous")
	}
	for _, it := range app.items.Get() { // want `app.items.Get\(\) reads a signal`
		ui.Text(it)
	}
	ui.RichText(func() {
		ui.Text("Hello, ")
		ui.Text(app.name.Get()) // want `app.name.Get\(\) reads a signal in a view's body`
		ui.Text(app.name).Style(s.FontWeight(s.Bold))
	})
	n := app.count.Peek()
	m := ui.Untrack(func() int { return app.count.Get() })
	ui.Textf("%d %d", n, m)
	ui.Column().Children(func() {
		ui.Text(app.name.Get()) // want `app.name.Get\(\) reads a signal`
		ui.Button("+").OnClick(func() { app.count.Set(app.count.Get() + 1) })
	})
	ui.Show(func() bool { return app.count.Get() > 0 }, func() {
		ui.Textf("%d", app.count.Get()) // want `app.count.Get\(\) reads a signal`
	})
	ui.Dynamic(func() {
		if app.count.Get() > 3 {
			ui.Text("many")
		}
	})
	ui.Effect(func() { println(app.count.Get()) })
	ui.Box().Style(s.Dynamic(func() s.Attr {
		if app.count.Get() > 0 {
			return dot
		}
		return s.Attr{}
	}))
	header(app.name)
	x := ui.NewAnimated(0, ui.Animation{})
	ui.Box().Draw(func(p *ui.Painter, r ui.Rect) {
		_ = app.count.Get() // want `app.count.Get\(\) reads a signal in a Draw function`
		_ = ui.Untrack(func() int { return app.count.Get() })
		_ = ui.Untrack(func() bool { return x.Settled() })
		_ = ui.Untrack(x.Settled)
		if ui.Untrack(x.Settled) {
			p.Fill(r, s.RGB(0, 0, 0), 0)
		}
		if ui.Untrack(func() bool { return settled(x) }) {
			p.Fill(r, s.RGB(0, 0, 0), 0)
		}
		_ = app.count.Peek()
	})
	sel := ui.NewSelector(app.count)
	ui.For([]int{1, 2}, func(i int) int { return i }, func(i int) {
		ui.Text("row").Hidden(sel.Is(i)) // want `sel.Is\(i\) reads a signal`
		ui.Text("row").Hidden(func() bool { return sel.Is(i) })
	})
	// The window's values are read as signals are (#3005).
	if ui.Current().Theme().Dark { // want `ui.Current\(\).Theme\(\) reads a value of the window in a view's body`
		ui.Text("dark")
	}
	c := ui.Current()
	_ = c.Zoom()            // want `c.Zoom\(\) reads a value of the window`
	_ = c.PopoverMenuOpen() // want `c.PopoverMenuOpen\(\) reads a value of the window`
	ui.Text(func() string {
		if c.Theme().Dark {
			return "dark"
		}
		return "light"
	})
	_ = ui.Untrack(func() bool { return c.Theme().Dark })
	ui.Button("x").OnClick(func() { _ = c.Modifiers() })
	_ = c.Locale()
	// A helper called from a binding reads where it is called.
	ui.Text(label)
	ui.Dynamic(func() { status() })
	status2()
}

// header is a component, called from view's body.
func header(name *ui.Signal[string]) {
	ui.Text("Hello " + name.Get()) // want `name.Get\(\) reads a signal`
}

// label is called by a binding alone.
func label() string { return app.name.Get() }

// status is called inside a Dynamic alone: its reads are followed.
func status() {
	if app.count.Get() > 0 {
		ui.Text("some")
	}
}

// status2 is called from a view's body and makes no elements, but reads
// once there.
func status2() {
	_ = app.count.Get() // want `app.count.Get\(\) reads a signal`
}

// both is called from a binding and from a body: not known, not reported.
func both() string { return app.name.Get() }

func useBoth() {
	ui.Text(both())
	ui.Text(func() string { return both() })
}

func main() {
	ui.View(view)
	ui.View(useBoth)
	ui.View(func() {
		draft := ui.NewSignal(app.name.Get()) // want `app.name.Get\(\) reads a signal`
		add := func() { app.items.Set(append(app.items.Get(), draft.Get())) }
		ui.TextInput(draft).OnSubmit(add)
		ui.Button("Add").OnClick(add)
	})
}

// settled reads an animated value, called inside Untrack in a Draw.
func settled(x *ui.Animated) bool { return x.Settled() }
