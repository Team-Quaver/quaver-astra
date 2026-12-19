//go:build windows

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The maximize button a view draws, in a window without the system's
// buttons, answers Windows' hit test as the system's does, which brings
// the snap layouts, and still clicks as the view's own button.
func TestViewMaximizeButton(t *testing.T) {
	var clicks atomic.Int32
	w := newWindow(t, mygo.WindowOptions{X: 80, Y: 80, Width: 400, Height: 240,
		TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true,
		Content: ui.View(func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
				ui.Spacer()
				ui.Box().Style(style.Width(40), style.Height(30)).Role(ui.RoleButton).Label("Maximize").
					OnClick(func() { clicks.Add(1) }).MaximizeButton()
			})
		})})
	at := func(press bool) (hit uintptr) {
		mygo.RunOnMain(func() { hit = win.TestMaximizeButton(w.NativeHandle(), press) })
		return hit
	}
	const htMaxButton = 9
	eventually(t, "a window over the view's maximize button", func() bool { return at(false) == htMaxButton })
	if hit := at(true); hit != htMaxButton {
		t.Fatalf("hit test = %d, want HTMAXBUTTON", hit)
	}
	eventually(t, "the press to click the view's button", func() bool { return clicks.Load() == 1 })
}
