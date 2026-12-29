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

// TestWindowCapabilitiesLinux verifies that creation options and runtime
// capability setters take effect on Linux: getters reflect them, title-bar
// double-clicks honor maximizable, hidden title-bar controls hide disabled
// buttons, and X11 _MOTIF_WM_HINTS carries the allowed functions.
func TestWindowCapabilitiesLinux(t *testing.T) {
	const (
		mwmResize   = 1 << 1
		mwmMove     = 1 << 2
		mwmMinimize = 1 << 3
		mwmMaximize = 1 << 4
		mwmClose    = 1 << 5
		mwmAll      = mwmResize | mwmMove | mwmMinimize | mwmMaximize | mwmClose
	)
	content := func() *ui.Content {
		return ui.View(func() {
			ui.Box().Style(style.Width(340), style.Height(52)).DragWindow().Children(func() {
				ui.Text("drag")
			})
		})
	}

	t.Run("creation options", func(t *testing.T) {
		panel := newWindow(t, mygo.WindowOptions{
			Width:           360,
			Height:          260,
			Frameless:       true,
			Panel:           true,
			DisableMaximize: true,
			Content:         content(),
		})
		if !panel.IsMovable() || panel.IsMinimizable() || panel.IsMaximizable() {
			t.Fatalf("panel capabilities = movable:%v minimizable:%v maximizable:%v, want true false false",
				panel.IsMovable(), panel.IsMinimizable(), panel.IsMaximizable())
		}
		if decorations(panel).OnX11 {
			mappedHints(t, panel, "panel motif functions", func(h linux.X11Hints) bool {
				return h.HasMotifFunctions && h.MotifFunctions == mwmResize|mwmMove|mwmClose
			})
		}

		frameless := newWindow(t, mygo.WindowOptions{
			Width:           360,
			Height:          260,
			Frameless:       true,
			DisableMove:     true,
			DisableMinimize: true,
			DisableMaximize: true,
			Content:         content(),
		})
		if frameless.IsMovable() || frameless.IsMinimizable() || frameless.IsMaximizable() {
			t.Fatalf("frameless disabled capabilities = movable:%v minimizable:%v maximizable:%v, want false false false",
				frameless.IsMovable(), frameless.IsMinimizable(), frameless.IsMaximizable())
		}
		if decorations(frameless).OnX11 {
			mappedHints(t, frameless, "disabled capabilities motif functions", func(h linux.X11Hints) bool {
				return h.HasMotifFunctions && h.MotifFunctions == mwmResize|mwmClose
			})
		}
	})

	t.Run("set before showing", func(t *testing.T) {
		w := newWindow(t, mygo.WindowOptions{
			Width:   360,
			Height:  260,
			Hidden:  true,
			Content: content(),
		})
		w.SetMovable(false)
		w.SetMinimizable(false)
		w.SetMaximizable(false)
		w.Show()
		if w.IsMovable() || w.IsMinimizable() || w.IsMaximizable() {
			t.Fatalf("capabilities after show = movable:%v minimizable:%v maximizable:%v, want false false false",
				w.IsMovable(), w.IsMinimizable(), w.IsMaximizable())
		}
		if decorations(w).OnX11 {
			mappedHints(t, w, "motif functions set before show", func(h linux.X11Hints) bool {
				return h.HasMotifFunctions && h.MotifFunctions == mwmResize|mwmClose
			})
		}
	})

	t.Run("runtime setters", func(t *testing.T) {
		w := newWindow(t, mygo.WindowOptions{
			Width:   360,
			Height:  260,
			Content: content(),
		})
		if !w.IsMovable() || !w.IsMinimizable() || !w.IsMaximizable() {
			t.Fatalf("initial capabilities = movable:%v minimizable:%v maximizable:%v, want true true true",
				w.IsMovable(), w.IsMinimizable(), w.IsMaximizable())
		}

		w.SetMovable(false)
		w.SetMinimizable(false)
		w.SetMaximizable(false)
		if w.IsMovable() || w.IsMinimizable() || w.IsMaximizable() {
			t.Fatalf("after disabling: movable:%v minimizable:%v maximizable:%v, want false false false",
				w.IsMovable(), w.IsMinimizable(), w.IsMaximizable())
		}
		if decorations(w).OnX11 {
			mappedHints(t, w, "runtime disabled motif functions", func(h linux.X11Hints) bool {
				return h.HasMotifFunctions && h.MotifFunctions == mwmResize|mwmClose
			})
		}

		// SetResizable(false) and SetClosable(false) update motif functions too,
		// and re-enabling resize preserves SetMaximizable(false).
		w.SetResizable(false)
		w.SetClosable(false)
		if w.IsResizable() || w.IsClosable() || w.IsMaximizable() {
			t.Fatalf("after disabling resize/close: resizable:%v closable:%v maximizable:%v",
				w.IsResizable(), w.IsClosable(), w.IsMaximizable())
		}
		if decorations(w).OnX11 {
			mappedHints(t, w, "all functions disabled", func(h linux.X11Hints) bool {
				return h.HasMotifFunctions && h.MotifFunctions == 0
			})
		}

		w.SetResizable(true)
		w.SetClosable(true)
		if w.IsMaximizable() {
			t.Fatal("SetResizable(true) cleared SetMaximizable(false)")
		}

		w.SetMovable(true)
		w.SetMinimizable(true)
		w.SetMaximizable(true)
		if !w.IsMovable() || !w.IsMinimizable() || !w.IsMaximizable() {
			t.Fatalf("after re-enabling: movable:%v minimizable:%v maximizable:%v, want true true true",
				w.IsMovable(), w.IsMinimizable(), w.IsMaximizable())
		}
		if decorations(w).OnX11 {
			mappedHints(t, w, "runtime re-enabled motif functions", func(h linux.X11Hints) bool {
				return h.HasMotifFunctions && h.MotifFunctions == mwmAll
			})
		}
	})

	t.Run("title-bar double-click", func(t *testing.T) {
		var frames, customDoubles atomic.Int32
		panel := newWindow(t, mygo.WindowOptions{
			X:               80,
			Y:               80,
			Width:           360,
			Height:          260,
			Frameless:       true,
			Panel:           true,
			DisableMaximize: true,
			Content: ui.View(func() {
				ui.Column().Draw(countFrames(&frames)).Children(func() {
					ui.Box().Style(style.Width(340), style.Height(52)).DragWindow().Children(func() {
						ui.Text("default double-click")
					})
					ui.Box().Style(style.Width(340), style.Height(52)).DragWindow().OnWindowDoubleClick(func() {
						customDoubles.Add(1)
					}).Children(func() {
						ui.Text("custom double-click")
					})
				})
			}),
		})
		eventually(t, "first frame", func() bool { return frames.Load() > 0 })
		if click(panel, 100, 20) && click(panel, 100, 20) {
			if panel.IsMaximized() {
				t.Fatal("double-click maximized a DisableMaximize panel")
			}
			if b := panel.Bounds(); b.Width != 360 || b.Height != 260 {
				t.Fatalf("panel bounds after double-click = %dx%d, want 360x260", b.Width, b.Height)
			}
		}
		if click(panel, 100, 75) && click(panel, 100, 75) {
			eventually(t, "custom double-click callback", func() bool { return customDoubles.Load() == 1 })
			if panel.IsMaximized() {
				t.Fatal("custom double-click maximized the panel")
			}
		}
	})

	t.Run("hidden title bar buttons", func(t *testing.T) {
		w := newWindow(t, mygo.WindowOptions{
			Width:           400,
			Height:          240,
			TitleBarStyle:   mygo.TitleBarHidden,
			DisableMaximize: true,
			Content:         content(),
		})
		buttons := func() (names []string) {
			mygo.RunOnMain(func() { names = linux.TestTitleButtons(w.NativeHandle()) })
			return names
		}
		initial := buttons()
		if len(initial) == 0 {
			t.Skip("this desktop's button layout names no window buttons")
		}
		if slices.Contains(initial, "maximize") {
			t.Fatalf("DisableMaximize window still shows maximize button: %v", initial)
		}
		w.SetMaximizable(true)
		afterEnableMax := buttons()
		if !slices.Contains(afterEnableMax, "maximize") {
			t.Fatalf("SetMaximizable(true) did not restore maximize button: %v", afterEnableMax)
		}
		w.SetMaximizable(false)
		if got := buttons(); slices.Contains(got, "maximize") {
			t.Fatalf("SetMaximizable(false) still shows maximize button: %v", got)
		}
		if slices.Contains(afterEnableMax, "minimize") {
			w.SetMinimizable(false)
			if got := buttons(); slices.Contains(got, "minimize") {
				t.Fatalf("SetMinimizable(false) still shows minimize button: %v", got)
			}
			w.SetMinimizable(true)
			if got := buttons(); !slices.Contains(got, "minimize") {
				t.Fatalf("SetMinimizable(true) did not restore minimize button: %v", got)
			}
		}
	})
}
