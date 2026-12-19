// Flyout opens flyouts from a small window of native UI: a list of colors,
// a note to edit and an About box with the look of the system's popovers
// on macOS. They take the keyboard, and close as the user clicks elsewhere
// or presses Escape. They extend beyond the window, and flip or slide to
// stay on the screen.
//
//	go run ./examples/flyout
package main

import (
	"log"
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var colors = []struct {
	name  string
	color s.Color
}{
	{"Red", s.RGB(0xff, 0x3b, 0x30)},
	{"Orange", s.RGB(0xff, 0x95, 0x00)},
	{"Yellow", s.RGB(0xff, 0xcc, 0x00)},
	{"Green", s.RGB(0x34, 0xc7, 0x59)},
	{"Blue", s.RGB(0x00, 0x7a, 0xff)},
	{"Purple", s.RGB(0xaf, 0x52, 0xde)},
}

type app struct {
	win    *mygo.Window
	list   *mygo.Window    // the open list of colors, or nil
	editor *mygo.Window    // the open note editor, or nil
	about  *mygo.Window    // the open About box, or nil
	color  *ui.Signal[int] // the chosen color
	hover  *ui.Signal[int] // the color the keys move to in the list
	note   *ui.Signal[string]
	// flyout opens a flyout, mygo.NewFlyout but in tests.
	flyout func(mygo.FlyoutOptions) *mygo.Window
}

func newApp() *app {
	return &app{color: ui.NewSignal(0), hover: ui.NewSignal(0), note: ui.NewSignal(""), flyout: mygo.NewFlyout}
}

var (
	page   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(16))
	row    = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	swatch = s.Of(s.Width(14), s.Height(14), s.Radius(7))
	muted  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	clear  = s.Background(s.Transparent)
)

func (a *app) view() {
	ui.Column().Style(page).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Box().Style(s.Dynamic(func() s.Attr { return s.Of(swatch, s.Background(colors[a.color.Get()].color)) }))
			var b ui.Element
			b = ui.Button(func() string { return colors[a.color.Get()].name + " ▾" }).
				OnClick(func() { a.toggleList(b.Bounds()) })
		})
		var note, about ui.Element
		note = ui.Button("Edit note…").OnClick(func() { a.openEditor(note.Bounds()) })
		about = ui.Button("About").OnClick(func() { a.openAbout(about.Bounds()) })
		ui.Text(func() string {
			if n := a.note.Get(); n != "" {
				return n
			}
			return "No note"
		}).Style(muted)
	})
}

// toggleList opens the list of colors below the button, or closes it.
func (a *app) toggleList(button ui.Rect) {
	if a.list != nil {
		a.list.Close()
		return
	}
	a.hover.Set(a.color.Peek())
	a.list = a.flyout(mygo.FlyoutOptions{
		Parent:    a.win,
		Anchor:    anchor(button),
		Gap:       4,
		Width:     180,
		Height:    len(colors)*28 + 12,
		Focusable: true,
		Shadow:    true,
		Content:   ui.View(a.listView),
	})
	a.list.OnClosed(func() { a.list = nil })
}

var (
	colorRow    = s.Of(s.Direction(s.Horizontal), s.Height(28), s.Gap(8), s.Padding(0, 8), s.Align(s.Center), s.Radius(6))
	colorChosen = s.Of(colorRow, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	dot         = s.Of(s.Width(12), s.Height(12), s.Radius(6))
)

func (a *app) listView() {
	c := ui.Current()
	n := len(colors)
	ui.Shortcut(0, ui.KeyDown, func() { a.hover.Set((a.hover.Peek() + 1) % n) })
	ui.Shortcut(0, ui.KeyUp, func() { a.hover.Set((a.hover.Peek() + n - 1) % n) })
	ui.Shortcut(0, ui.KeyEnter, func() { a.choose(a.hover.Peek()) })
	c.Root().Style(clear)
	hovered := ui.NewSelector[int](a.hover)
	panel().Style(s.Padding(6)).Children(func() {
		for i, col := range colors {
			ui.Row().Style(s.Dynamic(func() s.Attr {
				if hovered.Is(i) {
					return colorChosen
				}
				return colorRow
			})).Label(col.name).Role(ui.RoleMenuItem).
				OnHover(func(in bool) {
					if in {
						a.hover.Set(i)
					}
				}).
				OnClick(func() { a.choose(i) }).
				Children(func() {
					ui.Box().Style(dot, s.Background(col.color))
					ui.Text(col.name)
				})
		}
	})
}

func (a *app) choose(i int) {
	a.color.Set(i)
	if a.list != nil {
		a.list.Close()
	}
}

// openEditor opens the note editor to the right of the button, which
// takes the keyboard.
func (a *app) openEditor(button ui.Rect) {
	if a.editor != nil {
		return
	}
	a.editor = a.flyout(mygo.FlyoutOptions{
		Parent:    a.win,
		Anchor:    anchor(button),
		Placement: mygo.PlacementRightStart,
		Gap:       8,
		Width:     260,
		Height:    96,
		Focusable: true,
		Shadow:    true,
		Content:   ui.View(a.editorView),
	})
	a.editor.OnClosed(func() { a.editor = nil })
}

func (a *app) editorView() {
	c := ui.Current()
	c.Root().Style(clear)
	panel().Style(s.Padding(12), s.Gap(8)).Children(func() {
		ui.Text("Note").Style(s.FontWeight(s.Bold))
		// The input has the focus and takes Enter itself.
		ui.TextInput(a.note).Placeholder("Write something").OnSubmit(func() { a.editor.Close() }).
			Label("Note text").Focus()
	})
}

// openAbout opens the About box above the button, as a popover on macOS.
func (a *app) openAbout(button ui.Rect) {
	if a.about != nil {
		return
	}
	a.about = a.flyout(mygo.FlyoutOptions{
		Parent:    a.win,
		Anchor:    anchor(button),
		Placement: mygo.PlacementTop,
		Gap:       6,
		Width:     240,
		Height:    84,
		Focusable: true,
		Shadow:    true,
		Popover:   true,
		Content:   ui.View(a.aboutView),
	})
	a.about.OnClosed(func() { a.about = nil })
}

func (a *app) aboutView() {
	c := ui.Current()
	c.Root().Style(clear)
	vibrant := c.Vibrancy()
	box := s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(4))
	// Over the popover's material, or in a panel where there is none.
	ui.Column().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return box
		}
		return s.Of(panelStyle(), box)
	})).Children(func() {
		ui.Text("Flyout").Style(s.FontWeight(s.Bold))
		ui.Text("Windows owned by their parent, placed next to an anchor.").Style(muted)
	})
}

// panelStyle is the box a flyout draws: the window itself draws nothing.
// The shadow of a window outlines it on macOS, and Windows rounds and
// outlines the window too: elsewhere, a border does.
func panelStyle() s.Attr {
	box := s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface))
	switch runtime.GOOS {
	case "darwin":
		box = s.Of(box, s.Radius(10))
	case "windows":
	default:
		box = s.Of(box, s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	}
	return box
}

func panel() ui.Element { return ui.Column().BaseStyle(panelStyle()) }

func anchor(r ui.Rect) mygo.Rectangle {
	return mygo.Rectangle{X: int(r.X), Y: int(r.Y), Width: int(r.W), Height: int(r.H)}
}

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "Flyout",
			Width:   300,
			Height:  240,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
