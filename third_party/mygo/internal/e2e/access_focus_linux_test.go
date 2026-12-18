//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"slices"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestAccessFocusRebuilt checks that the element of focus made anew under
// the same ID gets the focused state, which GTK tells assistive
// technology of, as one the focus moves to: else Orca reads nothing of
// what has the focus now. A group is generic to GTK until it is named,
// and a group, made anew, after.
func TestAccessFocusRebuilt(t *testing.T) {
	var frames atomic.Int32
	label := ui.NewSignal("")
	view := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Draw(countFrames(&frames)).Children(func() {
			ui.Box().Style(style.Width(200), style.Height(40)).Focusable().Role(ui.RoleGroup).Label(label)
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Focus rebuilt", Width: 400, Height: 200, Content: ui.View(view)})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	if _, ok := accessibility(w); !ok {
		t.Skip("accessibility automation not available on this platform")
	}
	var focused func() []string
	var stop func()
	var ok bool
	mygo.RunOnMain(func() { focused, stop, ok = linux.TestFocusStates() })
	if !ok {
		t.Skip("GTK before 4.18 tells no focused state")
	}
	defer mygo.RunOnMain(stop)
	got := func() (labels []string) {
		mygo.RunOnMain(func() { labels = focused() })
		return labels
	}
	w.Focus()
	if !click(w, 120, 40) {
		t.Skip("click automation not available on this platform")
	}
	eventually(t, "the group focused", func() bool { return slices.Contains(got(), "") })
	mygo.RunOnMain(func() { label.Set("item") })
	eventually(t, "the group, named, focused", func() bool { return slices.Contains(got(), "item") })
}
