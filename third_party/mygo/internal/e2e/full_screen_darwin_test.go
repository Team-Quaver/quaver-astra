//go:build darwin && !ios

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// watchFullScreen tells whether w entered full screen. As the test ends,
// it takes w out of full screen before w closes: AppKit ignores a window
// asked into full screen while another's Space goes, as the next test's.
func watchFullScreen(t *testing.T, w *mygo.Window) (entered *atomic.Bool) {
	entered = new(atomic.Bool)
	var left atomic.Bool
	w.OnEnterFullScreen(func() { left.Store(false); entered.Store(true) })
	w.OnLeaveFullScreen(func() { left.Store(true) })
	t.Cleanup(func() {
		w.SetFullScreen(false)
		if entered.Load() {
			eventually(t, "the window out of full screen", left.Load)
		}
	})
	return entered
}

// TestHiddenFullScreenWindow creates a hidden window in full screen, which
// AppKit would show to take it there: it stays hidden until Show, which
// takes it there.
func TestHiddenFullScreenWindow(t *testing.T) {
	hidden := newWindow(t, mygo.WindowOptions{Title: "Hidden, full screen", Width: 400, Height: 300, FullScreen: true, Hidden: true})
	entered := watchFullScreen(t, hidden)
	if !hidden.IsFullScreen() {
		t.Error("the hidden window is not in full screen, which its saved state would lose")
	}

	// Another window asked into full screen after the hidden one gets there,
	// unless the hidden one went first.
	other := newWindow(t, mygo.WindowOptions{Title: "Full screen meanwhile", Width: 400, Height: 300})
	var otherLeft atomic.Bool
	otherEntered := watchFullScreen(t, other)
	other.OnLeaveFullScreen(func() { otherLeft.Store(true) })
	waitOnScreen(other)
	other.SetFullScreen(true)
	eventually(t, "a window in full screen", func() bool { return otherEntered.Load() || entered.Load() })
	if !entered.Load() {
		other.SetFullScreen(false)
		eventually(t, "the other window out of full screen", otherLeft.Load)
	}
	if hidden.IsVisible() || entered.Load() {
		t.Fatalf("before Show, the hidden window is visible: %v, and entered full screen: %v", hidden.IsVisible(), entered.Load())
	}

	hidden.Show()
	eventually(t, "the window in full screen once shown", func() bool {
		return entered.Load() && hidden.IsFullScreen() && onActiveSpace(hidden)
	})
}

// TestHiddenFullScreenWindowLeaves takes a hidden window out of the full
// screen it was created in: it shows as any window.
func TestHiddenFullScreenWindowLeaves(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{Title: "Hidden, out of full screen", Width: 400, Height: 300, FullScreen: true, Hidden: true})
	entered := watchFullScreen(t, w)
	w.SetFullScreen(false)
	if w.IsFullScreen() {
		t.Error("the window is still in full screen")
	}
	w.Show()
	waitOnScreen(w)
	w.SetFullScreen(true)
	eventually(t, "the window in full screen when asked", entered.Load)
}

// accessoryFullScreen is the helper process of
// TestFullScreenWindowOfAccessoryApp: it hides the app's Dock icon right
// after creating a window in full screen, of a page or native UI, or after
// asking a window there (on its way), and tells where the window is.
func accessoryFullScreen(kind string) {
	mygo.App.WhenReady(func() {
		go func() {
			o := mygo.WindowOptions{Title: "Accessory, " + kind, Width: 400, Height: 300, FullScreen: kind != "on its way"}
			if kind == "native UI" {
				o.Content = ui.View(func() { ui.Text("Full screen") })
			}
			var w *mygo.Window
			var entered, left atomic.Bool
			create := func() {
				w = mygo.NewWindow(o)
				w.OnEnterFullScreen(func() { entered.Store(true) })
				w.OnLeaveFullScreen(func() { left.Store(true) })
			}
			if kind == "on its way" {
				create()
				waitOnScreen(w)
			}
			mygo.RunOnMain(func() {
				if w == nil {
					create()
				} else {
					w.SetFullScreen(true)
				}
				mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
			})
			in := wait.Poll(entered.Load)
			accessory := in && wait.Poll(func() (is bool) {
				mygo.RunOnMain(func() { is = darwin.TestAccessoryApp() })
				return is
			})
			fmt.Printf("in full screen: %v, without a Dock icon: %v, on the Space that shows: %v\n",
				in, accessory, accessory && wait.Poll(func() bool { return onActiveSpace(w) }))
			// A process that exits in full screen can keep AppKit from
			// taking the next window of the test process there.
			w.SetFullScreen(false)
			fmt.Printf("out of full screen: %v\n", wait.Poll(left.Load))
			mygo.App.Exit(0)
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// TestFullScreenWindowOfAccessoryApp hides the app's Dock icon as a window
// goes full screen, as an app restoring its window does: the window's Space
// is the one that shows, and the app has no Dock icon. The app runs in a
// helper process: where a window comes out of full screen soon after the
// icon hides, AppKit can keep the process's next window from going there.
func TestFullScreenWindowOfAccessoryApp(t *testing.T) {
	for _, kind := range []string{"page", "native UI", "on its way"} {
		t.Run(kind, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
			cmd.Env = append(os.Environ(), "MYGO_E2E_ACCESSORY_FULL_SCREEN="+kind)
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), "in full screen: true, without a Dock icon: true, on the Space that shows: true\nout of full screen: true\n") {
				t.Errorf("exit: %v, output %q", err, out)
			}

			// After the app exits, the Space that shows can still change,
			// and AppKit can ignore a window of another Space asked into
			// full screen, as the next test's: wait for a new window to be
			// on the one that shows.
			w := newWindow(t, mygo.WindowOptions{Title: "After the accessory app", Width: 400, Height: 300})
			waitOnScreen(w)
			eventually(t, "a new window on the Space that shows", func() bool { return onActiveSpace(w) })
		})
	}
}
