package ui

import (
	"image"
	"testing"

	"github.com/egoist/mygo/internal/raster"
)

// TestKeptRunsDamageWhatChanged: the scenes a window paints tell what
// they copied of the last one (scene.Scene.Kept), which a Differ trusts:
// typing into a field above 300 cells is compared by those runs, damages
// the field's line alone, and draws in part what the frame drawn whole
// draws.
func TestKeptRunsDamageWhatChanged(t *testing.T) {
	tt := NewTester(gridCells(300), 1280, 800)
	field, ok := tt.Find("Search")
	if !ok {
		t.Fatal("no field")
	}
	var part raster.Renderer
	part.Render(tt.scene())
	tt.Focus("Search")
	part.Render(tt.scene())
	for i, key := range []string{"a", "b", "c", "\b", "\b", "d"} {
		if key == "\b" {
			tt.Key(0, KeyBackspace)
		} else {
			tt.Type(key)
		}
		s := tt.scene()
		if s.Frame == 0 || s.KeptFrom == 0 || len(s.Kept) == 0 {
			t.Fatalf("key %d: the scene tells nothing kept (frame %d from %d, %d runs)", i, s.Frame, s.KeptFrom, len(s.Kept))
		}
		damage := part.Render(s)
		if len(damage) == 0 {
			t.Fatalf("key %d: nothing damaged", i)
		}
		// The field's box, in device pixels, with a pixel of antialiasing.
		box := image.Rect(int(field.X)-2, int(field.Y)-2, int(field.X+field.W)+2, int(field.Y+field.H)+2)
		for _, r := range damage {
			if !r.In(box) {
				t.Errorf("key %d: damaged %v, outside the field %v", i, r, box)
			}
		}
		var whole raster.Image
		whole.Resize(s.Width, s.Height)
		raster.Render(&whole, s)
		if n := differingPixels(part.Image, whole); n != 0 {
			t.Fatalf("key %d: %d bytes drawn in part differ from the frame drawn whole", i, n)
		}
		if !part.ByKept() {
			t.Errorf("key %d: the frame was not compared by its kept runs", i)
		}
	}
}

func differingPixels(a, b raster.Image) int {
	n := 0
	for y := range b.H {
		ra, rb := a.Pix[y*a.Stride:][:4*b.W], b.Pix[y*b.Stride:][:4*b.W]
		for x := range ra {
			if ra[x] != rb[x] {
				n++
			}
		}
	}
	return n
}
