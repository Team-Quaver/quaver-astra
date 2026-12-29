// Package callbacks gives functions to ui and its subpackages in the ways
// their names alone do not tell: after the last parameter named, to the
// edits of a document, and to the phones' and the charts' elements.
package callbacks

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/egoist/mygo/ui/richtext"
)

type person struct {
	ID   int
	Name string
}

// branches are the functions Show and TabPanels take after their first:
// views' bodies too.
func branches() {
	open := ui.NewSignal(false)
	tab := ui.NewSignal(0)
	n := ui.NewSignal(0)
	ui.Show(open, func() {
		ui.Textf("%d", n.Get()) // want `n.Get\(\) reads a signal in a view's body`
	}, func() {
		ui.Textf("%d", n.Get()) // want `n.Get\(\) reads a signal in a view's body`
		n.Set(1)                // want `n.Set\(1\) writes a signal in a view's body`
		ui.Textf("%d", n)
	})
	ui.TabPanels(tab, func() {
		ui.Textf("%d", n)
	}, func() {
		ui.Textf("%d", n.Get()) // want `n.Get\(\) reads a signal in a view's body`
	})
}

// edits run the function they are given at once: where they are called.
func edits(doc *richtext.Document, buf *editor.Buffer) {
	size := ui.NewSignal(float32(14))
	uses := ui.NewSignal(0)
	ui.Button("Size").OnClick(func() {
		doc.Format(func(a *richtext.Attributes) { a.Size = size.Get() })
		doc.FormatParagraphs(func(p *richtext.ParagraphStyle) { p.Heading = uses.Get() })
	})
	ui.Button("Clear").OnClick(func() {
		doc.Edit(func(e *richtext.Edit) { uses.Set(uses.Get() + 1) })
		buf.Transact(func() {
			uses.Set(uses.Get() + 1)
			ui.Text("cleared") // want `ui.Text made in an event handler panics`
		})
	})
	ui.Effect(func() {
		doc.Format(func(a *richtext.Attributes) { a.Size = size.Get() })
	})
	doc.Format(func(a *richtext.Attributes) {
		a.Size = size.Get() // want `size.Get\(\) reads a signal in a view's body`
	})
	go func() {
		buf.Transact(func() {
			uses.Set(1) // want `uses.Set\(1\) writes a signal in a goroutine`
		})
	}()
}

// phones' and charts' elements make what they hold once, as ui's do.
func others() {
	open := ui.NewSignal(false)
	page := ui.NewSignal(0)
	n := ui.NewSignal(0)
	mobile.Section("Section", func() {
		ui.Textf("%d", n.Get()) // want `n.Get\(\) reads a signal in a view's body`
	})
	mobile.PageView(page, 3, func(i int) {
		ui.Textf("%d", n.Get()) // want `n.Get\(\) reads a signal in a view's body`
	})
	mobile.Sheet(open, mobile.SheetOptions{}, func() {
		n.Set(1) // want `n.Set\(1\) writes a signal in a view's body`
	})
	y := chart.AnimateLinear(func() chart.Linear {
		n.Set(2) // want `n.Set\(2\) writes a signal while a binding runs`
		return chart.Linear{Hi: float64(n.Get())}
	}, ui.Animation{})
	chart.Plot(chart.Axes{}, func(area ui.Element) {
		_ = n.Get() // want `n.Get\(\) reads a signal in a view's body`
		_ = y
	})
	// A menu's items are made each time it opens.
	ui.MenuButton("More", func(m *ui.Menu) {
		if n.Get() > 0 {
			m.Item("Reset").OnClick(func() { n.Set(0) })
		}
	})
}

// makers return no element, and panic outside a view all the same.
func makers() {
	n := ui.NewSignal(0)
	open := ui.NewSignal(false)
	chosen := ui.NewSignal[*person](nil)
	people := ui.NewStore([]person{{ID: 1}})
	card := ui.Text("Ada")
	ui.DynamicOn(func() int {
		n.Set(1) // want `n.Set\(1\) writes a signal while a binding runs`
		return n.Get()
	}, func(v int) {
		ui.Textf("%d", v)
	})
	ui.Button("Open").OnClick(func() {
		ui.DynamicOn(n.Get, func(int) {})                                                     // want `ui.DynamicOn made in an event handler panics`
		ui.DynamicOnFunc(n.Get, func(int) {}, func(a, b int) bool { return a == b })          // want `ui.DynamicOnFunc made in an event handler panics`
		ui.DialogFor(chosen, func(p *person, panel ui.Element) {})                            // want `ui.DialogFor made in an event handler panics`
		ui.ForStore(people, func(p person) int { return p.ID }, func(p *ui.Store[person]) {}) // want `ui.ForStore made in an event handler panics`
		ui.PreviewCard(card, func(panel ui.Element) {})                                       // want `ui.PreviewCard made in an event handler panics`
		ui.ToastViewport(func(v ui.Element) {})                                               // want `ui.ToastViewport made in an event handler panics`
		mobile.Sheet(open, mobile.SheetOptions{}, func() {})                                  // want `mobile.Sheet made in an event handler panics`
		mobile.Drawer(open, mobile.DrawerOptions{}, func() {})                                // want `mobile.Drawer made in an event handler panics`
	})
}

// stores are read and written as signals are.
func stores() {
	who := ui.NewStore(person{Name: "Ada"})
	name := who.Field(func(p *person) *string { return &p.Name })
	ui.Text(who.Get().Name) // want `who.Get\(\) reads a signal in a view's body`
	ui.Text(name.Peek())
	ui.Text(func() string { return name.Get() })
	ui.Text(func() string {
		name.Set("") // want `name.Set\(""\) writes a signal while a binding runs`
		return ""
	})
	who.Update(func(p *person) { p.Name = "Grace" }) // want `who.Update\(.*\) writes a signal in a view's body`
	ui.Button("Rename").OnClick(func() {
		who.Update(func(p *person) { p.Name = "Grace" + name.Get() })
		go func() {
			name.Set("Ada") // want `name.Set\("Ada"\) writes a signal in a goroutine`
		}()
	})
}
