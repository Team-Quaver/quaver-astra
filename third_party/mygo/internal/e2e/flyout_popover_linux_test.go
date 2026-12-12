//go:build linux && !android && (amd64 || arm64)

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/ui"
)

func gtkCriticals() (n int) {
	mygo.RunOnMain(func() { n = linux.TestGTKCriticals() })
	return n
}

// TestFlyoutIsNoGtkWindow has the app's calls that go through its windows
// meet a flyout, a GtkPopover on Linux rather than a GtkWindow: none hands
// it to GTK's calls of windows, which would log criticals, and showing the
// app again leaves a flyout that was hidden hidden.
func TestFlyoutIsNoGtkWindow(t *testing.T) {
	before := gtkCriticals()
	content := func(s string) *ui.Content { return ui.View(func() { ui.Text(s) }) }
	w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, X: 60, Y: 60, Content: content("parent")})
	w.Focus()
	eventually(t, "the parent focused", w.IsFocused)
	fl := mygo.NewFlyout(mygo.FlyoutOptions{Parent: w, Anchor: mygo.Rectangle{X: 10, Y: 10}, Width: 200, Height: 120, Focusable: true, Content: content("flyout")})
	defer fl.Destroy()
	eventually(t, "the flyout focused", func() bool { return mygo.FocusedWindow() == fl })
	if !mygo.App.IsActive() {
		t.Error("App.IsActive = false while a flyout has the keyboard")
	}
	mygo.App.Focus()
	other := mygo.NewFlyout(mygo.FlyoutOptions{Parent: w, Anchor: mygo.Rectangle{X: 10, Y: 150}, Width: 120, Height: 60, Hidden: true, Content: content("hidden")})
	defer other.Destroy()
	mygo.App.Show()
	mygo.RunOnMain(func() {})
	if other.IsVisible() {
		t.Error("App.Show showed a hidden flyout")
	}
	if n := gtkCriticals() - before; n != 0 {
		t.Errorf("GTK's calls of windows were given %d objects that are none", n)
	}
}
