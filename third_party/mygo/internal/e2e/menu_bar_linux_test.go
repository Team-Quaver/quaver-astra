//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestMenuBarPressEnablesEditItems checks that a press of the menu bar
// makes its edit items as the content can act on them before a menu
// opens. GtkGestureClick's pressed passes the number of presses where a
// handler of the instance and the user data alone finds its data: such a
// handler ran another function, and the items kept the state they had.
func TestMenuBarPressEnablesEditItems(t *testing.T) {
	var frames atomic.Int32
	view := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Draw(countFrames(&frames)).Children(func() {
			ui.Text("nothing to copy")
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Menu bar press", Width: 400, Height: 200, Content: ui.View(view)})
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Label: "Edit", Submenu: []*mygo.MenuItem{{Role: mygo.RoleCopy}}}}))
	defer mygo.App.SetMenu(nil)
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	shown := func() bool {
		var on bool
		var err error
		mygo.RunOnMain(func() { on, err = linux.TestMenuItemShownEnabled(w.NativeHandle(), "Edit", "Copy") })
		if err != nil {
			t.Fatal(err)
		}
		return on
	}
	if !shown() {
		t.Fatal("Edit > Copy is disabled before anything asked the content")
	}
	var pressed bool
	mygo.RunOnMain(func() { pressed = linux.TestPressMenuBar(w.NativeHandle()) })
	if !pressed {
		t.Fatal("the menu bar has no click gesture")
	}
	if shown() {
		t.Error("Edit > Copy is enabled after a press of the menu bar, with nothing to copy")
	}
}

// TestMenuBuildsReleased checks that a menu bar built anew lets go of the
// last one: its items' actions, and the functions connected to its
// widgets' signals, which hold its window. (GTK 4.24's GtkPopoverMenuBar
// keeps a reference of the submenus it showed for good, so that they are
// not watched.)
func TestMenuBuildsReleased(t *testing.T) {
	var frames atomic.Int32
	view := func() {
		ui.Column().Draw(countFrames(&frames)).Children(func() { ui.Text("menus") })
	}
	menu := func() *mygo.Menu {
		return mygo.NewMenu([]*mygo.MenuItem{
			{Label: "File", Submenu: []*mygo.MenuItem{{Label: "Recent", Submenu: []*mygo.MenuItem{{Label: "Notes"}}}}},
			{Label: "Edit", Submenu: []*mygo.MenuItem{{Role: mygo.RoleCopy}, {Label: "Hidden", Hidden: true}}},
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Menu builds", Width: 400, Height: 200, Content: ui.View(view)})
	mygo.App.SetMenu(menu())
	defer mygo.App.SetMenu(nil)
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	var watches []func() int
	var funcs int
	mygo.RunOnMain(func() {
		for _, path := range [][]string{{"File", "Recent", "Notes"}, {"Edit", "Copy"}, {"Edit", "Hidden"}} {
			alive, err := linux.TestWatchMenuItem(w.NativeHandle(), path...)
			if err != nil {
				t.Errorf("%v: %v", path, err)
				continue
			}
			watches = append(watches, alive)
		}
		funcs = linux.TestConnectedFuncs()
	})
	if t.Failed() {
		return
	}
	for range 3 {
		mygo.App.SetMenu(menu())
	}
	eventually(t, "the first menu bar's actions finalized", func() (gone bool) {
		mygo.RunOnMain(func() {
			gone = true
			for _, alive := range watches {
				gone = gone && alive() == 0
			}
		})
		return gone
	})
	eventually(t, "the functions of the menu bars built before forgotten", func() (ok bool) {
		mygo.RunOnMain(func() { ok = linux.TestConnectedFuncs() <= funcs })
		return ok
	})
}
