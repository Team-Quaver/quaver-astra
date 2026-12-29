//go:build linux && !android && (amd64 || arm64 || loong64)

package gl

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// BenchmarkRenderSprites draws frames of a 2D game at 1280×720 (gputest's
// SpriteScene, tiles 2 times as large: about 1,800 sprites of one sheet)
// and reads each back, which waits for it. Where no GPU runs it, Mesa's
// llvmpipe draws on the CPU, so the time is mostly its own.
func BenchmarkRenderSprites(b *testing.B) {
	benchRender(b, gputest.SpriteScene(1280, 720, 2, 3, 300))
}

// BenchmarkRenderEmpty draws frames of nothing at 1280×720: what the
// sprites' frames spend besides them.
func BenchmarkRenderEmpty(b *testing.B) {
	benchRender(b, &scene.Scene{Width: 1280, Height: 720, Clear: scene.Color{A: 255}})
}

// BenchmarkRenderRows compares specialized class shaders + opaque cores with
// the general shader on a scrollable list-row scene at phone resolution.
func BenchmarkRenderRows(b *testing.B) {
	s := gputest.RowsScene(1080, 2160, 40)
	benchSpecializedVsGeneral(b, s)
}

// BenchmarkRenderStretchLayer compares the specialized blit shader with the
// general shader when compositing a cached 746×1916 overscroll stretch layer
// inside a 768×1920 canvas on a 1080×2160 phone framebuffer.
func BenchmarkRenderStretchLayer(b *testing.B) {
	const (
		fw, fh = 1080, 2160
		vw, vh = 746, 1916
		cw, ch = 768, 1920
	)
	canvas := scene.NewCanvas(cw, ch)
	cs := canvas.Scene
	cs.Reset(cw, ch, scene.Color{R: 245, G: 246, B: 248, A: 255})
	for i := range 20 {
		cs.Ops = append(cs.Ops, scene.Op{
			Kind:  scene.OpFill,
			Rect:  scene.Rect{X: 24, Y: float32(24 + i*94), W: vw - 48, H: 78},
			Radii: scene.Uniform(18),
			Color: scene.Color{R: byte(60 + i*8), G: byte(100 + i*5), B: 210, A: 255},
		})
	}
	canvas.Changed()
	s := &scene.Scene{
		Width:    fw,
		Height:   fh,
		Clear:    scene.Color{R: 20, G: 22, B: 26, A: 255},
		Canvases: []*scene.Image{canvas},
		Images:   []*scene.Image{canvas},
		Ops: []scene.Op{
			{Kind: scene.OpPushClip, Rect: scene.Rect{W: vw, H: vh}},
			{
				Kind:      scene.OpImage,
				Rect:      scene.Rect{W: vw, H: vh},
				ImageIdx:  1,
				Src:       scene.Rect{W: vw, H: vh},
				Transform: scene.Scaling(1, 1.08),
			},
			{Kind: scene.OpPopClip},
		},
	}
	benchSpecializedVsGeneral(b, s)
}

func benchSpecializedVsGeneral(b *testing.B, s *scene.Scene) {
	for _, tc := range []struct {
		name      string
		noClasses bool
		opaque    bool
	}{
		{"specialized", false, true},
		{"general", true, false},
	} {
		b.Run(tc.name, func(b *testing.B) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			o, err := NewOffscreen(true, s.Width, s.Height)
			if err != nil {
				b.Skip(err)
			}
			defer o.Release()
			r, err := New()
			if err != nil {
				b.Fatal(err)
			}
			r.b.NoClasses, r.b.Opaque = tc.noClasses, tc.opaque
			o.r = r
			if _, err := o.Render(s); err != nil {
				b.Fatal(err)
			}
			b.ResetTimer()
			for b.Loop() {
				if _, err := o.Render(s); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func benchRender(b *testing.B, s *scene.Scene) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	o, err := NewOffscreen(false, s.Width, s.Height)
	if err != nil {
		b.Skip(err)
	}
	defer o.Release()
	for b.Loop() {
		if _, err := o.Render(s); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkVideoFrameRGBA draws a new 1920×1080 frame of video each
// frame the way video drew before frames had surfaces: converted to RGBA
// on the CPU (as a decoder in Go would, or the CPU renderer does) and
// uploaded, 8 MB a frame.
func BenchmarkVideoFrameRGBA(b *testing.B) {
	img := gputest.NV12Frame(1920, 1080, scene.BT709)
	rgb := scene.NewImageRGBA(1920, 1080, nil)
	s := videoBenchScene(rgb)
	benchVideo(b, s, func() {
		rgb.Pix = img.Surface.RGBA(rgb.Pix, 1920, 1080)
		rgb.Changed()
	})
}

// BenchmarkVideoFrameNV12 draws a new 1920×1080 frame of video each frame
// from its NV12 planes, as GStreamer leaves them: 3 MB uploaded, and
// converted in the shader.
func BenchmarkVideoFrameNV12(b *testing.B) {
	img := gputest.NV12Frame(1920, 1080, scene.BT709)
	s := videoBenchScene(img)
	benchVideo(b, s, img.Changed)
}

func videoBenchScene(img *scene.Image) *scene.Scene {
	return &scene.Scene{Width: 1280, Height: 720, Clear: scene.Color{A: 255}, Images: []*scene.Image{img}, Ops: []scene.Op{{
		Kind: scene.OpImage, Rect: scene.Rect{W: 1280, H: 720}, ImageIdx: 1, Src: scene.Rect{W: 1920, H: 1080},
	}}}
}

func benchVideo(b *testing.B, s *scene.Scene, next func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	o, err := NewOffscreen(false, s.Width, s.Height)
	if err != nil {
		b.Skip(err)
	}
	defer o.Release()
	b.SetBytes(1920 * 1080 * 4)
	for b.Loop() {
		next()
		if _, err := o.Render(s); err != nil {
			b.Fatal(err)
		}
	}
}
