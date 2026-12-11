//go:build !js

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A page follows the appearance the app sets, as its prefers-color-scheme,
// also when it changes, and so does Theme.IsDark.
func TestPageColorScheme(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{Title: "Color scheme", Width: 300, Height: 200})
	w.Page().LoadHTML(`<meta name="color-scheme" content="light dark"><p>scheme</p>`, "")
	waitFor(t, w, "document.readyState === 'complete'")
	if os.Getenv("MYGO_E2E_DARK_THEME") != "" && !mygo.Theme.IsDark() {
		t.Fatal("GTK's theme is not Adwaita-dark")
	}
	defer mygo.Theme.SetSource(mygo.Theme.Source())
	for _, source := range []mygo.ThemeSource{mygo.ThemeLight, mygo.ThemeDark, mygo.ThemeLight} {
		mygo.Theme.SetSource(source)
		dark := source == mygo.ThemeDark
		waitFor(t, w, fmt.Sprintf("matchMedia('(prefers-color-scheme: dark)').matches === %v", dark))
		if got := mygo.Theme.IsDark(); got != dark {
			t.Errorf("%s: Theme.IsDark() = %v", source, got)
		}
	}
}

// A web view in a window of native UI follows the appearance the app sets,
// back to the system's too, in place: the page keeps its JS state and
// CSS @media (prefers-color-scheme: dark) updates without reloading (#2791).
func TestWebViewColorScheme(t *testing.T) {
	for _, tc := range []struct {
		name string
		page mygo.PageOptions
	}{
		{"default session", mygo.PageOptions{}},
		// Another session gets a profile of its own on WebView2, so a hidden
		// top-level page window of TestMain (earlyWindow) cannot update its
		// color scheme for it.
		{"another session", mygo.PageOptions{Session: mygo.NewSession("color-scheme-e2e")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := ui.NewSignal[*mygo.WebView](nil)
			var frames atomic.Int32
			w := newWindow(t, mygo.WindowOptions{Title: "Web view color scheme", Width: 300, Height: 200, Content: ui.View(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Draw(countFrames(&frames)).Children(func() {
					webViewSlot(view, style.Grow(1))
				})
			})})
			eventually(t, "a frame", func() bool { return frames.Load() > 0 })
			defer mygo.Theme.SetSource(mygo.Theme.Source())
			// The web view starts with an appearance the app chose.
			mygo.Theme.SetSource(mygo.ThemeLight)
			v, err := w.NewWebView(mygo.WebViewOptions{Page: tc.page})
			if err != nil {
				t.Fatal(err)
			}
			mygo.RunOnMain(func() { view.Set(v) })
			v.Page().LoadHTML(`<!doctype html><meta name="color-scheme" content="light dark"><style>
body { background: rgb(255, 255, 255); }
@media (prefers-color-scheme: dark) { body { background: rgb(0, 0, 0); } }
</style><p id="s">scheme</p>`, "")
			waitForPage(t, v.Page(), "document.getElementById('s') && !matchMedia('(prefers-color-scheme: dark)').matches && getComputedStyle(document.body).backgroundColor === 'rgb(255, 255, 255)'")
			// Mark the live document after load so a reload would clear it.
			if _, err := v.Page().Eval("window.kept = true"); err != nil {
				t.Fatal(err)
			}
			// Back to the system's after each, which differs from one of them.
			for _, source := range []mygo.ThemeSource{mygo.ThemeDark, mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeSystem} {
				mygo.Theme.SetSource(source)
				dark := mygo.Theme.IsDark()
				wantBG := "rgb(255, 255, 255)"
				if dark {
					wantBG = "rgb(0, 0, 0)"
				}
				waitForPage(t, v.Page(), fmt.Sprintf("matchMedia('(prefers-color-scheme: dark)').matches === %v && getComputedStyle(document.body).backgroundColor === %q", dark, wantBG))
			}
			if kept, err := mygo.EvalAs[bool](v.Page(), "window.kept === true"); err != nil || !kept {
				t.Errorf("the page was loaded again (%v)", err)
			}
		})
	}
}

// On a desktop whose GTK theme is named for its dark variant, as Ubuntu's
// Yaru-dark in dark mode, ThemeLight makes pages light too (#224):
// WebKitGTK takes such a theme for dark whatever
// gtk-application-prefer-dark-theme says.
func TestPageColorSchemeDarkTheme(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("GTK's theme is Linux's")
	}
	if os.Getenv("MYGO_E2E_DARK_THEME") != "" {
		t.Skip("in the helper process")
	}
	config := t.TempDir()
	if err := os.MkdirAll(filepath.Join(config, "gtk-4.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "gtk-4.0", "settings.ini"), []byte("[Settings]\ngtk-theme-name=Adwaita-dark\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The helper's waits have their guard, after which it fails and says
	// what it waited for.
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPageColorScheme$", "-test.v")
	cmd.Env = append(os.Environ(), "MYGO_E2E_DARK_THEME=1", "XDG_CONFIG_HOME="+config)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v:\n%s", err, out)
	}
}
