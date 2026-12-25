//go:build !js

package e2e

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// TestHighRefreshRate checks that PageOptions.HighRefreshRate disables
// WebKit's 60 FPS rendering-update preference on main windows and embedded
// web views while keeping WebKit's default when unset, including for
// window.open() children without mutating the opener's preferences.
func TestHighRefreshRate(t *testing.T) {
	plain := newWindow(t, mygo.WindowOptions{Title: "Default refresh rate", Hidden: true})
	enabled, supported := highRefreshRate(plain, -1)
	if !supported {
		t.Skip("platform does not expose a WebKit 60 FPS preference")
	}
	if enabled {
		t.Error("a page without HighRefreshRate disabled the 60 FPS preference")
	}

	high := newWindow(t, mygo.WindowOptions{
		Title:  "High refresh rate",
		Hidden: true,
		Page:   mygo.PageOptions{HighRefreshRate: true},
	})
	if enabled, _ := highRefreshRate(high, -1); !enabled {
		t.Error("HighRefreshRate did not disable the 60 FPS preference on a window")
	}

	// Embedded web views inherit nothing from the host and honor their own option.
	host := newWindow(t, mygo.WindowOptions{
		Title:   "Web views high refresh rate",
		Hidden:  true,
		Content: ui.View(func() {}),
	})
	vDefault, err := host.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer vDefault.Destroy()
	vHigh, err := host.NewWebView(mygo.WebViewOptions{Page: mygo.PageOptions{HighRefreshRate: true}})
	if err != nil {
		t.Fatal(err)
	}
	defer vHigh.Destroy()
	if enabled, _ := highRefreshRate(host, 0); enabled {
		t.Error("a web view without HighRefreshRate disabled the 60 FPS preference")
	}
	if enabled, _ := highRefreshRate(host, 1); !enabled {
		t.Error("HighRefreshRate did not disable the 60 FPS preference on a web view")
	}

	// window.open() from an opted-in opener: a child that leaves HighRefreshRate
	// unset gets WebKit's default back without changing the opener, and a child
	// that sets HighRefreshRate keeps it enabled.
	if err := high.Page().LoadURL("app://localhost/"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, high, "window.run")

	for _, childHigh := range []bool{false, true} {
		created := make(chan *mygo.Window, 1)
		off := mygo.App.OnWindowCreated(func(c *mygo.Window) { created <- c })
		high.Page().SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
			return &mygo.WindowOptions{
				Hidden: true,
				Page:   mygo.PageOptions{HighRefreshRate: childHigh},
			}
		})
		if _, err := high.Page().Eval("void window.open('app://localhost/?hr=1')"); err != nil {
			off()
			t.Fatal(err)
		}
		var child *mygo.Window
		select {
		case child = <-created:
		case <-time.After(wait.Guard):
			off()
			t.Fatal("child window not created")
		}
		off()
		got, _ := highRefreshRate(child, -1)
		child.Destroy()
		if got != childHigh {
			t.Errorf("window.open child with HighRefreshRate=%v: got %v", childHigh, got)
		}
		if openerGot, _ := highRefreshRate(high, -1); !openerGot {
			t.Errorf("window.open child with HighRefreshRate=%v mutated opener's HighRefreshRate to false", childHigh)
		}
	}
}
