//go:build windows

package d3d11

import (
	"bytes"
	"image"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
)

func stillBlurScene(size int) *scene.Scene {
	pixels := make([]byte, size*size*4)
	for i := 0; i < len(pixels); i += 4 {
		pixels[i], pixels[i+1], pixels[i+2], pixels[i+3] = byte(i/4/size), byte(i/4), byte(i/64), 255
	}
	side := float32(size)
	return &scene.Scene{
		Width: size + 176, Height: size, Clear: scene.Color{A: 255},
		Ops: []scene.Op{
			{Kind: scene.OpImage, Rect: scene.Rect{W: side, H: side}, Src: scene.Rect{W: side, H: side}, Image: scene.NewImageRGBA(size, size, pixels), Blur: 12},
			{Kind: scene.OpFill, Rect: scene.Rect{X: side + 96, Y: 50, W: 14, H: 14}, Color: scene.Color{R: 255, A: 255}},
		},
	}
}

// A partial frame whose damage misses a still image keeps its blurred
// texture. A new image, new pixels, crop or blur still redraws it.
func TestStillImageBlur(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := stillBlurScene(128)
	r, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	if r.ctx1 == 0 {
		t.Skip("no Direct3D 11.1")
	}
	whole, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Fatal(err)
	}
	defer whole.Release()

	check := func(label string, recompute bool) {
		t.Helper()
		// An uncached blur must prepare this scratch texture again.
		r.blurTmp[0].w = 0
		drawn, err := r.drawFrame(s)
		if err != nil || !drawn {
			t.Fatalf("%s: drawn=%v, error=%v", label, drawn, err)
		}
		r.held = true
		if rebuilt := r.blurTmp[0].w != 0; rebuilt != recompute {
			t.Fatalf("%s: recomputed blur = %v, want %v", label, rebuilt, recompute)
		}

		// A fresh image ID makes the reference renderer compute the blur.
		op := &s.Ops[0]
		img := op.Image
		canvases := s.Canvases
		if img.Scene != nil {
			op.Image = scene.NewCanvas(img.W, img.H)
			op.Image.Scene = img.Scene
			s.Canvases = []*scene.Image{op.Image}
		} else {
			op.Image = scene.NewImageRGBA(img.W, img.H, img.Pix)
		}
		err = whole.draw(s)
		op.Image, s.Canvases = img, canvases
		if err != nil {
			t.Fatal(err)
		}
		got, _ := r.readBack(t)
		want, _ := whole.readBack(t)
		if !bytes.Equal(got, want) {
			t.Fatalf("%s: %d bytes differ from the freshly blurred frame", label, differing(got, want))
		}
	}
	check("first frame", true)
	s.Ops[1].Rect.Y += 20
	check("unrelated change", false)
	if r.redrew != redrewPart {
		t.Fatal("expected a partial redraw")
	}
	for _, rect := range r.part.Rects {
		if image.Rect(int(rect.Left), int(rect.Top), int(rect.Right), int(rect.Bottom)).Overlaps(image.Rect(0, 0, 128, 128)) {
			t.Fatalf("damage reached the blurred image: %v", r.part.Rects)
		}
	}

	s.Ops[0].Src.X += 4
	s.Ops[0].Src.W -= 4
	check("different crop", true)
	s.Ops[0].Blur = 13
	check("different blur", true)
	img := s.Ops[0].Image
	img.Pix[0] = 255
	img.Changed()
	check("different image version", true)
	s.Ops[0].Image = scene.NewImageRGBA(img.W, img.H, bytes.Clone(img.Pix))
	check("different image", true)
	s.Ops[1].Rect.Y -= 20
	check("unchanged replacement", false)

	canvas := scene.NewCanvas(img.W, img.H)
	canvas.Scene.Ops = []scene.Op{{Kind: scene.OpFill, Rect: scene.Rect{W: float32(img.W), H: float32(img.H)}, Color: scene.Color{B: 200, A: 255}}}
	s.Ops[0].Image = canvas
	s.Canvases = []*scene.Image{canvas}
	check("first canvas", true)
	s.Ops[1].Rect.Y += 20
	check("unchanged canvas", false)
	canvas.Scene.Ops[0].Color.R = 100
	canvas.Changed()
	check("different canvas version", true)

	// The canvas may be discarded and rebuilt at the same scene version.
	freeCanvas(r.canvases[canvas.ID()])
	delete(r.canvases, canvas.ID())
	s.Ops[1].Rect.Y -= 20
	check("recreated canvas", true)
}

func BenchmarkStillImageBlur(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := stillBlurScene(1024)
	img := s.Ops[0].Image
	canvas := scene.NewCanvas(img.W, img.H)
	canvas.Scene.Ops = []scene.Op{{Kind: scene.OpImage, Rect: s.Ops[0].Rect, Src: s.Ops[0].Src, Image: img}}
	s.Ops[0].Image = canvas
	s.Canvases = []*scene.Image{canvas}
	off, err := NewOffscreen(s.Width, s.Height)
	if err != nil {
		b.Skip("no Direct3D 11:", err)
	}
	defer off.Release()
	if _, err := off.Render(s); err != nil {
		b.Fatal(err)
	}
	var gpuTime time.Duration
	for b.Loop() {
		s.Ops[1].Rect.Y = 120 - s.Ops[1].Rect.Y
		duration, err := off.Render(s)
		if err != nil {
			b.Fatal(err)
		}
		gpuTime += duration
	}
	if gpuTime > 0 {
		b.ReportMetric(float64(gpuTime.Nanoseconds())/1e6/float64(b.N), "GPU-ms/frame")
	}
}
