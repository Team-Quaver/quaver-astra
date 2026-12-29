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
		mappedHints(t, w, "above", func(h linux.X11Hints) bool {
			return has(h.States, "_NET_WM_STATE_ABOVE") && h.Input && has(h.Protocols, "WM_TAKE_FOCUS")
		})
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
		noInput := func(h linux.X11Hints) bool {
			return !h.Input && has(h.Protocols, "WM_DELETE_WINDOW") && !has(h.Protocols, "WM_TAKE_FOCUS")
		}
		mappedHints(t, w, "never given the keyboard", func(h linux.X11Hints) bool { return noInput(h) && h.UserTime == 0 })
		w.FlashFrame(true) // GDK sets WM_HINTS anew
		mappedHints(t, w, "never given the keyboard, urgent", noInput)
		// GDK rewriting WM_PROTOCOLS must not advertise WM_TAKE_FOCUS again.
		mygo.RunOnMain(func() { linux.TestX11AddProtocol(w.NativeHandle(), "WM_TAKE_FOCUS") })
		mappedHints(t, w, "WM_TAKE_FOCUS dropped after WM_PROTOCOLS rewrite", noInput)
	})
	t.Run("without focus panel remaps and ignores WM_TAKE_FOCUS", func(t *testing.T) {
		target := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Content: content()})
		mappedHints(t, target, "target mapped", func(h linux.X11Hints) bool { return h.Input && has(h.Protocols, "WM_TAKE_FOCUS") })
		other := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Content: content()})
		mappedHints(t, other, "other mapped", func(h linux.X11Hints) bool { return h.Input && has(h.Protocols, "WM_TAKE_FOCUS") })
		var targetID uint64
		mygo.RunOnMain(func() {
			targetID = linux.TestX11WindowID(target.NativeHandle())
			linux.TestX11SetInputFocus(target.NativeHandle())
		})
		eventually(t, "target holds X11 input focus", func() bool {
			var cur uint64
			mygo.RunOnMain(func() { cur = linux.TestX11InputFocus() })
			return cur == targetID
		})

		panel := newWindow(t, mygo.WindowOptions{
			Width: 240, Height: 120, Panel: true, Frameless: true, Hidden: true, DisableFocus: true,
			Content: ui.View(func() { ui.Box().KeepFocus().OnClick(func() {}) }),
		})
		var panelFocused int
		panel.OnFocus(func() { panelFocused++ })
		noInput := func(h linux.X11Hints) bool {
			return !h.Input && h.UserTime == 0 && has(h.Protocols, "WM_DELETE_WINDOW") && !has(h.Protocols, "WM_TAKE_FOCUS")
		}
		for i := range 3 {
			panel.ShowInactive()
			mappedHints(t, panel, "panel mapped without focus", noInput)
			// Even if a WM sends WM_TAKE_FOCUS, GDK must not call XSetInputFocus.
			mygo.RunOnMain(func() { linux.TestX11SendTakeFocus(panel.NativeHandle()) })
			eventually(t, "X11 events handled", func() bool {
				var pending bool
				mygo.RunOnMain(func() { pending = linux.TestInputPending() })
				return !pending
			})
			var gotFocus uint64
			mygo.RunOnMain(func() { gotFocus = linux.TestX11InputFocus() })
			if gotFocus != targetID {
				t.Fatalf("show #%d: XGetInputFocus = %#x, want target %#x", i+1, gotFocus, targetID)
			}
			if panel.IsFocused() || panelFocused != 0 {
				t.Fatalf("show #%d: panel focused=%v OnFocus=%d, want false / 0", i+1, panel.IsFocused(), panelFocused)
			}
			panel.Hide()
			eventually(t, "panel hidden", func() bool { return !panel.IsVisible() })
		}

		// Control: sending WM_TAKE_FOCUS to a focusable window does move
		// X11 input focus, proving TestX11SendTakeFocus exercises GDK's
		// WM_TAKE_FOCUS -> XSetInputFocus path.
		mygo.RunOnMain(func() { linux.TestX11SendTakeFocus(other.NativeHandle()) })
		eventually(t, "focusable window takes X11 focus on WM_TAKE_FOCUS", func() bool {
			var cur uint64
			mygo.RunOnMain(func() { cur = linux.TestX11InputFocus() })
			return cur != targetID && other.IsFocused()
		})
	})
	t.Run("show inactive", func(t *testing.T) {
		w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Hidden: true, Content: content()})
		w.ShowInactive()
		mappedHints(t, w, "mapped without the keyboard", func(h linux.X11Hints) bool {
			return h.Input && h.UserTime == 0 && has(h.Protocols, "WM_TAKE_FOCUS")
		})
		w.Hide()
		eventually(t, "the window hidden", func() bool { return !w.IsVisible() })
		w.Show()
		mappedHints(t, w, "mapped with the keyboard", func(h linux.X11Hints) bool {
			return h.Input && h.UserTime > 0 && has(h.Protocols, "WM_TAKE_FOCUS")
		})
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
