//go:build !mygo_noinspector && !js

package e2e

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestContentWindowInspector opens the inspector of native UI with the
// Toggle Developer Tools menu item, beside the content, and closes it.
func TestContentWindowInspector(t *testing.T) {
	var box ui.Element
	view := func() {
		ui.Box().Ref(&box).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(30, 144, 255)))
	}
	width := func() (w float32) {
		mygo.RunOnMain(func() { w = box.Bounds().W })
		return w
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Inspector", Width: 600, Height: 400, Content: ui.View(view),
		Page: mygo.PageOptions{DevTools: mygo.DevToolsEnabled}})
	eventually(t, "a frame", func() bool { return width() > 0 })
	full := width()
	menu := mygo.NewMenu([]*mygo.MenuItem{{Label: "Test", Submenu: []*mygo.MenuItem{{Role: mygo.RoleToggleDevTools}}}})
	mygo.App.SetMenu(menu)
	defer mygo.App.SetMenu(nil)
	w.Focus()
	time.Sleep(100 * time.Millisecond)
	if err := activateMenu(w, "Test", "Toggle Developer Tools"); err != nil {
		t.Skip("menu automation not available on this platform: ", err)
	}
	eventually(t, "the content beside the inspector", func() bool {
		w := width()
		return w > 0 && w < full
	})
	beside := width()
	// Off the panel, whose tree highlights the element of the row under
	// the pointer over the content, as a test before may have left it.
	pointerOnContent(w, 10, 10)
	// The row's highlight goes as the content hears the pointer, which
	// GDK holds for its next frame.
	var img image.Image
	var at func(x, y float64) color.RGBA
	s := deviceScale(w)
	eventually(t, "the content's background unhighlighted", func() bool {
		data, err := w.CapturePage()
		if err != nil {
			t.Fatal(err)
		}
		if img, err = png.Decode(bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
		b := img.Bounds()
		at = func(x, y float64) color.RGBA {
			return color.RGBAModel.Convert(img.At(b.Min.X+int(x*s), b.Min.Y+int(y*s))).(color.RGBA)
		}
		c := at(float64(beside)-20, 200)
		return c.B >= 200 && c.R <= 60
	})
	// The panel's background, in the theme's colors, not the content's.
	if c := at(float64(beside)+100, 200); c.A < 255 || c.B >= 200 && c.R <= 60 {
		t.Errorf("the inspector's background is %v", c)
	}
	if err := activateMenu(w, "Test", "Toggle Developer Tools"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the content filling the window again", func() bool { return width() == full })
}
