//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"
)

// Use real GDK textures with a stand-in for the native window.
func TestWaylandWindowIcon(t *testing.T) {
	if err := load(); err != nil {
		t.Skip(err)
	}
	native, surface, set := gtkWidgetGetNative, gtkNativeGetSurface, gdkToplevelSetIconList
	t.Cleanup(func() {
		gtkWidgetGetNative, gtkNativeGetSurface, gdkToplevelSetIconList = native, surface, set
	})
	gtkWidgetGetNative = func(w ptr) ptr { return w }
	gtkNativeGetSurface = func(w ptr) ptr { return w }
	var sizes []int
	gdkToplevelSetIconList = func(s, list ptr) {
		if s != 1 {
			t.Fatalf("set an icon on surface %d", s)
		}
		if list == 0 {
			sizes = append(sizes, 0)
			return
		}
		icon, err := png.Decode(bytes.NewReader(pngFromTexture(field[ptr](list, 0))))
		if err != nil {
			t.Fatal(err)
		}
		r := icon.Bounds()
		if r.Dx() != r.Dy() {
			t.Fatalf("non-square Wayland icon %v", r)
		}
		if r.Dx() == 8 {
			if _, _, _, a := icon.At(0, 1).RGBA(); a != 0 {
				t.Error("expected transparent padding above the icon")
			}
			if got := color.NRGBAModel.Convert(icon.At(0, 2)); got != (color.NRGBA{R: 255, A: 128}) {
				t.Errorf("first pixel after padding = %v", got)
			}
		}
		if r.Dx() == 256 {
			// The 3 by 512 image scales to two opaque columns.
			_, _, _, left := icon.At(126, 255).RGBA()
			_, _, _, center := icon.At(127, 255).RGBA()
			if left != 0 || center != 0xffff {
				t.Errorf("last row alpha before and at the icon = %d, %d", left, center)
			}
		}
		sizes = append(sizes, r.Dx())
	}
	b := New()
	b.onWayland = true
	w := &window{b: b, win: 1}
	b.windows[1] = w
	b.windows[2] = &window{b: b, win: 2, popover: true}
	b.windows[3] = &window{b: b, win: 3, layer: true}
	b.windows[4] = &window{b: b} // before realize
	setIcon := func(err error) {
		t.Helper()
		if err != nil {
			t.Error(err)
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	own := encodePNG(t, img)
	setIcon(w.SetIcon(own))
	setIcon(b.App().SetDockIcon(encodePNG(t, image.NewRGBA(image.Rect(0, 0, 16, 16)))))
	if w.SetIcon([]byte("bad")) == nil || !bytes.Equal(w.icon, own) {
		t.Error("invalid icon should leave the window icon unchanged")
	}
	setIcon(w.SetIcon(nil)) // back to the app's icon
	setIcon(w.SetIcon(encodePNG(t, image.NewGray(image.Rect(0, 0, 3, 512)))))
	setIcon(b.App().SetDockIcon(nil)) // the window still has its own
	setIcon(w.SetIcon(nil))
	if want := []int{8, 16, 256, 0}; !slices.Equal(sizes, want) {
		t.Errorf("icon sizes %v, want %v", sizes, want)
	}
}
