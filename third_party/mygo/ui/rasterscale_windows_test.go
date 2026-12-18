//go:build windows

package ui

import (
	"image"
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/gpu/d3d11"
)

func TestD3DScaledTextGrowsWithScale(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	target, err := d3d11.NewFrames(200, 200)
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer target.Release()
	img := image.NewRGBA(image.Rect(0, 0, 200, 200))
	testScaledTextGrowsWithScale(t, func(tt *Tester) *image.RGBA {
		if err := target.Draw(tt.scene()); err != nil {
			t.Fatal(err)
		}
		if err := target.Read(img.Pix, 200, 200); err != nil {
			t.Fatal(err)
		}
		return img
	})
}
