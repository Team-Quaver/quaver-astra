//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

func x11Hints(w *mygo.Window) (h linux.X11Hints) {
	mygo.RunOnMain(func() { h = linux.TestX11Hints(w.NativeHandle()) })
	return h
}

// mappedHints waits for GDK to have mapped the window, which it gives
// WM_HINTS as it does, and for its hints to be as want says.
func mappedHints(t *testing.T, w *mygo.Window, what string, want func(linux.X11Hints) bool) linux.X11Hints {
	t.Helper()
	var h linux.X11Hints
	if !wait.Poll(func() bool {
		h = x11Hints(w)
		return h.HasInput && want(h)
	}) {
		t.Fatalf("%s: the X window has %+v", what, h)
	}
	return h
}

func onX11(t *testing.T) {
	t.Helper()
	w := newWindow(t, mygo.WindowOptions{Width: 100, Height: 100, Hidden: true, Content: ui.View(func() { ui.Text("probe") })})
	if !decorations(w).OnX11 {
		t.Skip("X11 only")
	}
}

// TestX11HintsFirstShow shows windows on X11 that keep above others, show
// on every workspace or don't take the keyboard as they map for the first
// time: GDK sets _NET_WM_STATE, _NET_WM_DESKTOP and WM_HINTS anew then,
// which the window manager reads with the map, without them. Without a
// window manager the properties are what the window asks for.
func TestX11HintsFirstShow(t *testing.T) {
	onX11(t)
	content := func() *ui.Content { return ui.View(func() { ui.Text("hints") }) }
	has := func(states []string, s string) bool { return slices.Contains(states, s) }

	t.Run("always on top", func(t *testing.T) {
		w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, AlwaysOnTop: true, Content: content()})
		mappedHints(t, w, "above", func(h linux.X11Hints) bool { return has(h.States, "_NET_WM_STATE_ABOVE") && h.Input })
	})
	t.Run("set before showing", func(t *testing.T) {
		w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Hidden: true, Content: content()})
		w.SetAlwaysOnTop(true)
		w.SetVisibleOnAllWorkspaces(true)
		w.Show()
		mappedHints(t, w, "above on every workspace", func(h linux.X11Hints) bool {
			return has(h.States, "_NET_WM_STATE_ABOVE") && has(h.States, "_NET_WM_STATE_STICKY") && h.Desktop == 0xFFFFFFFF
		})
		// Shown again, GDK maps it anew.
		w.Hide()
		eventually(t, "the window hidden", func() bool { return !w.IsVisible() })
		w.SetAlwaysOnTop(false)
		w.Show()
		mappedHints(t, w, "on every workspace, no longer above", func(h linux.X11Hints) bool {
			return !has(h.States, "_NET_WM_STATE_ABOVE") && has(h.States, "_NET_WM_STATE_STICKY") && h.Desktop == 0xFFFFFFFF
		})
	})
	t.Run("panel", func(t *testing.T) {
		w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 120, Panel: true, Content: content()})
		mappedHints(t, w, "a panel above on every workspace", func(h linux.X11Hints) bool {
			return has(h.States, "_NET_WM_STATE_ABOVE") && has(h.States, "_NET_WM_STATE_STICKY") && h.Desktop == 0xFFFFFFFF
		})
	})
	t.Run("without focus", func(t *testing.T) {
		w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, DisableFocus: true, Content: content()})
		mappedHints(t, w, "never given the keyboard", func(h linux.X11Hints) bool { return !h.Input && h.UserTime == 0 })
		w.FlashFrame(true) // GDK sets WM_HINTS anew
		mappedHints(t, w, "never given the keyboard, urgent", func(h linux.X11Hints) bool { return !h.Input })
	})
	t.Run("show inactive", func(t *testing.T) {
		w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Hidden: true, Content: content()})
		w.ShowInactive()
		mappedHints(t, w, "mapped without the keyboard", func(h linux.X11Hints) bool { return h.Input && h.UserTime == 0 })
		w.Hide()
		eventually(t, "the window hidden", func() bool { return !w.IsVisible() })
		w.Show()
		mappedHints(t, w, "mapped with the keyboard", func(h linux.X11Hints) bool { return h.Input && h.UserTime > 0 })
	})
}

// TestX11SizeHints keeps a window's maximum size and aspect ratio in its
// WM_NORMAL_HINTS, in the screen's pixels, which GDK sets anew without
// them as it lays the window out: the window manager bounds the user's
// resizing by them.
func TestX11SizeHints(t *testing.T) {
	onX11(t)
	w := newWindow(t, mygo.WindowOptions{X: 100, Y: 100, Width: 300, Height: 200, MaxWidth: 600, MaxHeight: 400,
		Content: ui.View(func() { ui.Text("size hints") })})
	w.SetAspectRatio(1.5)
	limited := func(h linux.X11Hints) bool {
		return h.MaxSize == [2]int{600 * h.Scale, 400 * h.Scale} && h.Aspect == [4]int{1500, 1000, 1500, 1000}
	}
	mappedHints(t, w, "a maximum size and aspect ratio", limited)
	for _, size := range [][2]int{{360, 240}, {450, 300}, {330, 220}} {
		w.SetSize(size[0], size[1])
		eventually(t, "the window resized", func() bool {
			b := w.Bounds()
			return b.Width == size[0] && b.Height == size[1]
		})
		mappedHints(t, w, "the limits after a layout", limited)
	}
	w.SetMaximumSize(0, 0)
	w.SetAspectRatio(0)
	mappedHints(t, w, "no limits", func(h linux.X11Hints) bool { return h.MaxSize == [2]int{} && h.Aspect == [4]int{} })
}
