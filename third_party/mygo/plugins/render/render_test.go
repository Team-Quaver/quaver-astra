package render

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestInterpolate(t *testing.T) {
	in, out := []float64{0, 10, 20}, []float64{0, 1, 0}
	for _, c := range []struct {
		x    float64
		o    Interpolation
		want float64
	}{
		{5, Interpolation{}, 0.5},
		{10, Interpolation{}, 1},
		{15, Interpolation{}, 0.5},
		{-5, Interpolation{}, 0},
		{25, Interpolation{}, 0},
		{-5, Interpolation{Left: Extend}, -0.5},
		{25, Interpolation{Right: Extend}, -0.5},
		{-5, Interpolation{Left: Identity}, -5},
		{5, Interpolation{Easing: func(t float32) float32 { return t * t }}, 0.25},
	} {
		if got := Interpolate(c.x, in, out, c.o); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("Interpolate(%v, %+v) = %v, want %v", c.x, c.o, got, c.want)
		}
	}
	for _, bad := range [][2][]float64{{{0}, {0}}, {{0, 1}, {0}}, {{1, 0}, {0, 1}}, {{0, 0}, {0, 1}}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Interpolate(%v, %v) did not panic", bad[0], bad[1])
				}
			}()
			Interpolate(0, bad[0], bad[1])
		}()
	}
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	if c := InterpolateColor(5, []float64{0, 10}, []style.Color{red, blue}); c != red.Mix(blue, 0.5) {
		t.Errorf("InterpolateColor = %v", c)
	}
	if c := InterpolateColor(20, []float64{0, 10}, []style.Color{red, blue}); c != blue {
		t.Errorf("InterpolateColor beyond the range = %v", c)
	}
}

func TestFrame(t *testing.T) {
	f := FrameAt(45, 90, 30)
	if f.Time() != 1500*time.Millisecond || f.Seconds() != 1.5 {
		t.Errorf("Time = %v, Seconds = %v", f.Time(), f.Seconds())
	}
	if f.Frames(2*time.Second) != 60 {
		t.Errorf("Frames(2s) = %d", f.Frames(2*time.Second))
	}
	if g := f.Shift(30, 30); !g.Shows() || g.Index() != 15 || g.Count != 30 {
		t.Errorf("Shift(30, 30) = %d of %d, shows %v", g.Index(), g.Count, g.Shows())
	}
	if f.Shift(60, 10).Shows() {
		t.Error("a sequence that starts later shows")
	}
	if f.Shift(0, 45).Shows() {
		t.Error("a sequence that ended shows")
	}
	if g := f.Shift(40, 0); !g.Shows() || g.Index() != 5 || g.Count != 50 {
		t.Errorf("Shift(40, 0) = %d of %d: lasts to the end", g.Index(), g.Count)
	}
	if g := f.Loop(20); g.Index() != 5 || g.Count != 20 {
		t.Errorf("Loop(20) = %d of %d", g.Index(), g.Count)
	}
	if g := f.Loop(20).Shift(3, 10); g.Index() != 2 || !g.Shows() {
		t.Errorf("Loop(20).Shift(3, 10) = %d", g.Index())
	}
	if p := FrameAt(89, 90, 0).Progress(); p != 1 {
		t.Errorf("Progress of the last frame = %v", p)
	}
	if n, d := (&Composition{FPS: 29.97}).rate(); n != 30000 || d != 1001 {
		t.Errorf("29.97 fps = %d/%d", n, d)
	}
	if n, d := (&Composition{}).rate(); n != 30 || d != 1 {
		t.Errorf("the default rate = %d/%d", n, d)
	}
}

func TestSpring(t *testing.T) {
	o := ui.Snappy.Spring
	f := FrameAt(0, 0, 60)
	last := -1.0
	for i := range 20 {
		f = FrameAt(i, 0, 60)
		v := f.Spring(o)
		if v < last {
			t.Fatalf("the spring went back at frame %d: %v after %v", i, v, last)
		}
		last = v
	}
	settle := f.Frames(o.SettleTime())
	f = FrameAt(settle, 0, 60)
	if v := f.Spring(o); math.Abs(v-1) > 0.002 {
		t.Errorf("at rest the spring is at %v", v)
	}
	f = FrameAt(30, 0, 60)
	if v := f.SpringIn(o, 30); math.Abs(v-1) > 0.002 {
		t.Errorf("SpringIn(30) at frame 30 = %v", v)
	}
	f = FrameAt(0, 0, 60)
	if v := f.Spring(o); v != 0 {
		t.Errorf("the spring starts at %v", v)
	}
}

// boxes is a composition of a blue box on red, moving right one pixel a
// frame, of w×h pixels.
func boxes(w, h, frames int) Composition {
	return Composition{
		Width: w, Height: h, FPS: 30, Frames: frames, Background: style.RGB(255, 0, 0),
		View: func(f Frame) {
			ui.Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(20), style.Height(20), style.Background(style.RGB(0, 0, 255)), style.X(float32(f.Index())))
			}))
		},
	}
}

func at(img *image.RGBA, x, y int) [4]uint8 {
	i := img.PixOffset(x, y)
	return [4]uint8(img.Pix[i : i+4])
}

func TestStill(t *testing.T) {
	img, err := Still(boxes(64, 48, 30), 10, Options{Renderer: CPU})
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 48 {
		t.Fatalf("a still of %v", b)
	}
	if p := at(img, 15, 10); p != [4]uint8{0, 0, 255, 255} {
		t.Errorf("in the box at frame 10: %v", p)
	}
	if p := at(img, 5, 10); p != [4]uint8{255, 0, 0, 255} {
		t.Errorf("left of the box at frame 10: %v", p)
	}
	if _, err := Still(boxes(64, 48, 30), 30, Options{}); err == nil {
		t.Error("a still after the end")
	}
}

func TestScale(t *testing.T) {
	// 90×60 at scale 1.5 is a view of 60×40 DIPs, the box 30 pixels wide.
	comp := boxes(90, 60, 1)
	comp.Scale = 1.5
	img, err := Still(comp, 0, Options{Renderer: CPU})
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 90 || b.Dy() != 60 {
		t.Fatalf("a still of %v", b)
	}
	if at(img, 28, 5)[2] != 255 || at(img, 31, 5)[0] != 255 {
		t.Errorf("the box is not 30 pixels wide: %v %v", at(img, 28, 5), at(img, 31, 5))
	}
}

func TestTransparent(t *testing.T) {
	comp := boxes(40, 30, 1)
	comp.Transparent = true
	img, err := Still(comp, 0, Options{Renderer: CPU})
	if err != nil {
		t.Fatal(err)
	}
	if p := at(img, 30, 25); p[3] != 0 {
		t.Errorf("outside the box: %v, want transparent", p)
	}
	if p := at(img, 5, 5); p != [4]uint8{0, 0, 255, 255} {
		t.Errorf("in the box: %v", p)
	}
}

// A composition's background is set without reading the theme outside
// a binding: the read is the render's, not the app's.
func TestBackgroundReadsNoSignal(t *testing.T) {
	tt := ui.NewTester(func() {}, 1, 1)
	defer tt.Close()
	from := len(tt.Untracked())
	comp := boxes(40, 30, 1)
	comp.Background = style.RGB(10, 20, 30)
	if _, err := Still(comp, 0, Options{Renderer: CPU}); err != nil {
		t.Fatal(err)
	}
	comp.Transparent = true
	if _, err := Still(comp, 0, Options{Renderer: CPU}); err != nil {
		t.Fatal(err)
	}
	if u := tt.Untracked()[from:]; len(u) > 0 {
		t.Errorf("signals read outside any binding at %v", u)
	}
}

// TestGPU draws the same frames on the GPU as on the CPU.
func TestGPU(t *testing.T) {
	comp := Composition{
		Width: 160, Height: 90, Frames: 20, Background: style.RGB(250, 250, 250),
		View: func(f Frame) {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10), style.Gap(6)).Children(func() {
				ui.Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(40), style.Height(20), style.Background(style.Hex("#2563eb")), style.Radius(6), style.Opacity(float32(f.Progress())))
				}))
				ui.Text("MyGo").Style(style.FontSize(20))
			})
		},
	}
	var cpu []*image.RGBA
	if err := Frames(context.Background(), comp, Options{Renderer: CPU}, func(_ int, img *image.RGBA) error {
		cpu = append(cpu, img)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	name := ""
	i := 0
	err := Frames(context.Background(), comp, Options{Renderer: GPU, Progress: func(p Progress) { name = p.Renderer }}, func(_ int, img *image.RGBA) error {
		if d := maxDiff(img, cpu[i]); d > 64 {
			t.Errorf("frame %d differs by %d from the CPU's", i, d)
		}
		i++
		return nil
	})
	if err != nil {
		t.Skip("no GPU renderer:", err)
	}
	if i != len(cpu) {
		t.Errorf("%d frames on the GPU, %d on the CPU", i, len(cpu))
	}
	t.Log(name)
}

// TestGPUBlursRuns draws a title whose letters, each a run of a
// RichText, rise, fade and come into focus one by one on the GPU as on
// the CPU: each letter's words blurred in a layer of their own, under its
// pose.
func TestGPUBlursRuns(t *testing.T) {
	comp := Composition{
		Width: 200, Height: 90, Frames: 10, Background: style.RGB(250, 250, 250),
		View: func(f Frame) {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10)).Children(func() {
				ui.RichText(func() {
					for i, r := range "Title" {
						in := func() float64 { return min(max(f.Progress()*5-float64(i), 0), 1) }
						ui.Text(string(r)).Style(style.Dynamic(func() style.Attr {
							return style.Of(style.Translate(0, float32(20*(1-in()))), style.Opacity(float32(in())))
						})).Blur(func() float64 { return 8 * (1 - in()) })
					}
				}).Style(style.FontSize(40))
			})
		},
	}
	var cpu []*image.RGBA
	if err := Frames(context.Background(), comp, Options{Renderer: CPU}, func(_ int, img *image.RGBA) error {
		cpu = append(cpu, img)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	i := 0
	err := Frames(context.Background(), comp, Options{Renderer: GPU}, func(_ int, img *image.RGBA) error {
		if d := maxDiff(img, cpu[i]); d > 64 {
			t.Errorf("frame %d differs by %d from the CPU's", i, d)
		}
		i++
		return nil
	})
	if err != nil {
		t.Skip("no GPU renderer:", err)
	}
	if i != len(cpu) {
		t.Errorf("%d frames on the GPU, %d on the CPU", i, len(cpu))
	}
}

// TestGPUTurnsRuns draws the letters of a title turned in 3D, run by run,
// as the CPU renderer does: flipping in about their horizontal axis in
// perspective, fading and coming into focus, and turning about their
// vertical one with their backs hidden, as on a rolling drum.
func TestGPUTurnsRuns(t *testing.T) {
	comp := Composition{
		Width: 240, Height: 140, Frames: 10, Background: style.RGB(250, 250, 250),
		View: func(f Frame) {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10), style.Gap(10)).Children(func() {
				ui.RichText(func() {
					for i, r := range "Title" {
						in := func() float64 { return min(max(f.Progress()*5-float64(i), 0), 1) }
						ui.Text(string(r)).Style(style.Dynamic(func() style.Attr {
							return style.Of(style.Pose(style.Transform{RotateX: float32(-90 * (1 - in())), Perspective: 200}), style.Opacity(float32(in())))
						})).Blur(func() float64 { return 4 * (1 - in()) })
					}
				}).Style(style.FontSize(40))
				ui.RichText(func() {
					for i, r := range "Rolling" {
						turn := func() float32 { return float32(f.Progress()*180) + float32(i-3)*40 }
						ui.Text(string(r)).Style(style.BackfaceHidden(true), style.Dynamic(func() style.Attr {
							return style.Pose(style.Transform{RotateY: turn(), Perspective: 120})
						}))
					}
				}).Style(style.FontSize(40))
			})
		},
	}
	var cpu []*image.RGBA
	if err := Frames(context.Background(), comp, Options{Renderer: CPU}, func(_ int, img *image.RGBA) error {
		cpu = append(cpu, img)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	i := 0
	err := Frames(context.Background(), comp, Options{Renderer: GPU}, func(_ int, img *image.RGBA) error {
		if d := maxDiff(img, cpu[i]); d > 64 {
			t.Errorf("frame %d differs by %d from the CPU's", i, d)
		}
		i++
		return nil
	})
	if err != nil {
		t.Skip("no GPU renderer:", err)
	}
	if i != len(cpu) {
		t.Errorf("%d frames on the GPU, %d on the CPU", i, len(cpu))
	}
}

func maxDiff(a, b *image.RGBA) int {
	d := 0
	for i := range a.Pix {
		d = max(d, int(a.Pix[i])-int(b.Pix[i]), int(b.Pix[i])-int(a.Pix[i]))
	}
	return d
}

// TestDeterministic renders the same frames each time, and a range the
// same frames a whole render does, ui's animations included, which move
// with the composition's clock.
func TestDeterministic(t *testing.T) {
	comp := Composition{
		Width: 80, Height: 40, FPS: 60, Frames: 60, Background: style.RGB(255, 255, 255),
		View: func(f Frame) {
			ui.Box().Style(style.Dynamic(func() style.Attr { return fading(f.Index() >= 10, 500*time.Millisecond) }))
		},
	}
	render := func(o Options) []*image.RGBA {
		o.Workers = 1
		var out []*image.RGBA
		if err := Frames(context.Background(), comp, o, func(_ int, img *image.RGBA) error {
			out = append(out, img)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	a := render(Options{Renderer: CPU})
	// The box fades in from frame 10 for half a second, 30 frames: half
	// way at frame 25, its green 128 over white's 255.
	if g := at(a[9], 20, 20)[0]; g != 255 {
		t.Errorf("before it fades in, the box is %d", g)
	}
	if g := at(a[25], 20, 20)[0]; math.Abs(float64(g)-127.5) > 4 {
		t.Errorf("15 frames into a half second fade at 60 fps: red %d, not half of 255", g)
	}
	if g := at(a[45], 20, 20)[0]; g != 0 {
		t.Errorf("faded in, the box is %d", g)
	}
	b := render(Options{Renderer: CPU})
	for i := range a {
		if maxDiff(a[i], b[i]) != 0 {
			t.Fatalf("frame %d differs between renders", i)
		}
	}
	part := render(Options{Renderer: CPU, From: 20, To: 30})
	if len(part) != 10 {
		t.Fatalf("%d frames from 20 to 30", len(part))
	}
	for i, img := range part {
		if maxDiff(img, a[20+i]) != 0 {
			t.Errorf("frame %d of a range differs from the whole render's", 20+i)
		}
	}
}

// TestVideoWorkers draws a video without motion blur on one worker
// unless asked for more.
func TestVideoWorkers(t *testing.T) {
	comp := boxes(32, 32, 10)
	if n := videoWorkers(comp, Options{}).Workers; n != 1 {
		t.Errorf("a video: %d workers, want 1", n)
	}
	if n := videoWorkers(comp, Options{Workers: 3}).Workers; n != 3 {
		t.Errorf("a video asking for 3 workers: %d", n)
	}
	comp.MotionBlur.Samples = 4
	if n := videoWorkers(comp, Options{}).Workers; n != 0 {
		t.Errorf("a video with motion blur: %d workers, want those zero chooses", n)
	}
}

// TestWorkers renders the frames on several workers as on one: ui's
// animations, a range, motion blur, and every renderer.
func TestWorkers(t *testing.T) {
	comp := Composition{
		Width: 96, Height: 40, FPS: 60, Frames: 23,
		View: func(f Frame) {
			ui.Box().Style(style.Dynamic(func() style.Attr { return fading(f.Index() >= 4, 200*time.Millisecond) }))
			ui.Text("MyGo").Style(style.Dynamic(func() style.Attr { return style.Of(style.FontSize(12), style.X(float32(2*f.Exact()))) }))
		},
	}
	render := func(o Options) ([]*image.RGBA, []int) {
		var out []*image.RGBA
		var order []int
		if err := Frames(context.Background(), comp, o, func(i int, img *image.RGBA) error {
			out, order = append(out, img), append(order, i)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return out, order
	}
	for _, blur := range []int{0, 3} {
		comp.MotionBlur = MotionBlur{Samples: blur}
		for _, r := range []Renderer{CPU, GPU} {
			if r == GPU {
				if _, err := Still(comp, 0, Options{Renderer: GPU}); err != nil {
					t.Log("no GPU:", err)
					continue
				}
			}
			for _, span := range [][2]int{{0, 0}, {5, 17}} {
				o := Options{Renderer: r, From: span[0], To: span[1], Workers: 1}
				one, _ := render(o)
				for _, n := range []int{2, 3, 50} {
					o.Workers = n
					many, order := render(o)
					if len(many) != len(one) {
						t.Fatalf("%v, blur %d, frames %v: %d frames on %d workers, %d on one", r, blur, span, len(many), n, len(one))
					}
					for k, img := range many {
						if order[k] != span[0]+k {
							t.Fatalf("%v, blur %d, frames %v, %d workers: frame %d came %dth", r, blur, span, n, order[k], k)
						}
						if d := maxDiff(img, one[k]); d != 0 {
							t.Errorf("%v, blur %d, frames %v: frame %d differs by %d on %d workers", r, blur, span, span[0]+k, d, n)
						}
					}
				}
			}
		}
	}
	// What stops a render stops its workers.
	ctx, cancel := context.WithCancel(context.Background())
	n := 0
	err := Frames(ctx, boxes(32, 32, 100), Options{Renderer: CPU, Workers: 4}, func(int, *image.RGBA) error {
		if n++; n == 5 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || n > 6 {
		t.Errorf("canceled after 5 frames: %v, %d frames", err, n)
	}
	stop := errors.New("stop")
	if err := Frames(context.Background(), boxes(32, 32, 10), Options{Workers: 4}, func(int, *image.RGBA) error { return stop }); err != stop {
		t.Errorf("fn's error: %v", err)
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	n := 0
	err := Frames(ctx, boxes(32, 32, 100), Options{Renderer: CPU}, func(int, *image.RGBA) error {
		n++
		if n == 5 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || n > 6 {
		t.Errorf("canceled after 5 frames: %v, %d frames", err, n)
	}
	stop := errors.New("stop")
	if err := Frames(context.Background(), boxes(32, 32, 10), Options{}, func(int, *image.RGBA) error { return stop }); err != stop {
		t.Errorf("fn's error: %v", err)
	}
}

func TestImages(t *testing.T) {
	dir := t.TempDir()
	comp := boxes(40, 30, 6)
	comp.Transparent = true
	if err := Images(context.Background(), comp, filepath.Join(dir, "frames", "f-%03d.png"), Options{Renderer: CPU}); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		f, err := os.Open(filepath.Join(dir, "frames", fmt.Sprintf("f-%03d.png", i)))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, a := img.At(i+5, 5).RGBA()
		if b>>8 != 255 || a>>8 != 255 || r != 0 || g != 0 {
			t.Errorf("frame %d: the box is %v %v %v %v", i, r>>8, g>>8, b>>8, a>>8)
		}
		if _, _, _, a := img.At(35, 25).RGBA(); a != 0 {
			t.Errorf("frame %d: transparent outside the box, alpha %d", i, a>>8)
		}
	}
	if err := Images(context.Background(), comp, filepath.Join(dir, "x.png"), Options{}); err == nil {
		t.Error("a pattern without a verb")
	}
	if err := Images(context.Background(), comp, filepath.Join(dir, "%d.jpg"), Options{Renderer: CPU, Quality: 80}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "5.jpg")); err != nil {
		t.Error(err)
	}
}

// tone returns a second of a sine at hz, mono, at rate.
func tone(hz float64, rate int) *Sound {
	pcm := make([]float32, rate)
	for i := range pcm {
		pcm[i] = 0.5 * float32(math.Sin(2*math.Pi*hz*float64(i)/float64(rate)))
	}
	return SoundOf(rate, 1, pcm)
}

// beeping is a composition playing a beep in its frames 10 to 30.
func beeping(w, h, frames int, beep *Sound) Composition {
	comp := boxes(w, h, frames)
	view := comp.View
	comp.View = func(f Frame) {
		view(f)
		f.Sequence(10, 20, func(f Frame) { f.Audio(beep) })
	}
	return comp
}

func TestSoundtrack(t *testing.T) {
	beep := tone(440, sampleRate)
	track, err := soundtrack(context.Background(), beeping(32, 32, 60, beep), 0, 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(track) != 2*2*sampleRate {
		t.Fatalf("%d samples for 2 seconds", len(track))
	}
	// Frames 10 to 30 at 30 fps: from a third of a second for two thirds.
	start, end := sampleRate/3, sampleRate
	for i := 0; i < len(track)/2; i++ {
		l, r := track[2*i], track[2*i+1]
		if l != r {
			t.Fatalf("a mono sound differs between channels at %d", i)
		}
		in := i >= start && i < end
		if !in && l != 0 {
			t.Fatalf("sound at %d, outside the sequence", i)
		}
		if in {
			want := math.Round(0.5 * math.Sin(2*math.Pi*440*float64(i-start)/sampleRate) * 32767)
			if math.Abs(float64(l)-want) > 2 {
				t.Fatalf("at %d: %d, want %v", i, l, want)
			}
		}
	}
	if track, _ := soundtrack(context.Background(), boxes(32, 32, 10), 0, 10); track != nil {
		t.Error("a sound track for a silent composition")
	}
	// A range: the track starts at its first frame.
	part, _ := soundtrack(context.Background(), beeping(32, 32, 60, beep), 20, 40)
	if len(part) != 2*2*sampleRate/3 || part[0] == 0 && part[2] == 0 {
		t.Errorf("a range's track: %d samples, starting %v", len(part), part[:4])
	}
}

func TestSoundtrackMemory(t *testing.T) {
	// A long silent composition must not allocate a 48 kHz PCM track.
	silent := Composition{Width: 16, Height: 16, FPS: 30, Frames: 30 * 30, View: func(Frame) {}}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	track, err := soundtrack(context.Background(), silent, 0, silent.Frames)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if track != nil {
		t.Fatalf("silent composition returned %d samples, want nil", len(track))
	}
	// 30 s of stereo int16 PCM would be ~5.76 MB; skipping mixing allocates far less.
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 2<<20 {
		t.Errorf("silent soundtrack allocated %d bytes, want < 2 MiB", alloc)
	}

	// Preallocated track when sound starts late should have exact capacity.
	beep := tone(440, sampleRate)
	late := beeping(16, 16, 60, beep)
	track, err = soundtrack(context.Background(), late, 0, 60)
	if err != nil {
		t.Fatal(err)
	}
	if want := 2 * 2 * sampleRate; len(track) != want || cap(track) != want {
		t.Errorf("late soundtrack len=%d cap=%d, want %d", len(track), cap(track), want)
	}

	// mixer.frame reuses its output slice without per-frame allocations.
	m := newMixer(30, 1)
	m.frame(0, nil)
	if allocs := testing.AllocsPerRun(20, func() { m.frame(1, nil) }); allocs != 0 {
		t.Errorf("mixer.frame allocated %.1f times per call, want 0", allocs)
	}
}

func TestVolume(t *testing.T) {
	beep := tone(440, sampleRate)
	comp := Composition{Width: 16, Height: 16, Frames: 30, View: func(f Frame) {
		f.Audio(beep, AudioOptions{VolumeFunc: func() float64 { return f.Interpolate([]float64{0, 29}, []float64{0.001, 1}) }})
	}}
	track, err := soundtrack(context.Background(), comp, 0, 30)
	if err != nil {
		t.Fatal(err)
	}
	peak := func(from, to int) (p int16) {
		for _, x := range track[2*from : 2*to] {
			p = max(p, x)
		}
		return p
	}
	if a, b := peak(0, 1600), peak(len(track)/2-1600, len(track)/2); a >= b/4 {
		t.Errorf("a fade in: %d at the start, %d at the end", a, b)
	}
}

func TestResample(t *testing.T) {
	// A sine at 44.1 kHz, resampled, is the same sine at 48 kHz.
	s := tone(1000, 44100)
	out := make([]float32, 2*4800)
	s.mix(out, 0.25, 4800, 1, 1, false, 0)
	for k := 0; k < 4800; k += 7 {
		want := 0.5 * math.Sin(2*math.Pi*1000*(0.25+float64(k)/sampleRate))
		if d := math.Abs(float64(out[2*k]) - want); d > 0.01 {
			t.Fatalf("at %d: %v, want %v", k, out[2*k], want)
		}
	}
}

// mp4Tracks returns the handler type and sample count of each track of
// an MP4 or QuickTime file.
func mp4Tracks(t *testing.T, path string) map[string]int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tracks := map[string]int{}
	var walk func(b []byte, handler *string)
	walk = func(b []byte, handler *string) {
		for len(b) >= 8 {
			size := int(binary.BigEndian.Uint32(b))
			kind := string(b[4:8])
			head := 8
			if size == 1 && len(b) >= 16 {
				size, head = int(binary.BigEndian.Uint64(b[8:])), 16
			} else if size == 0 {
				size = len(b)
			}
			if size < head || size > len(b) {
				return
			}
			body := b[head:size]
			switch kind {
			case "moov", "mdia", "minf", "stbl":
				walk(body, handler)
			case "trak":
				var h string
				walk(body, &h)
			case "hdlr":
				// The media's; QuickTime's minf has one of its data too.
				if len(body) >= 12 && handler != nil && *handler == "" {
					*handler = string(body[8:12])
				}
			case "stsz":
				if len(body) >= 12 && handler != nil {
					tracks[*handler] = int(binary.BigEndian.Uint32(body[8:]))
				}
			}
			b = b[size:]
		}
	}
	walk(data, nil)
	return tracks
}

func TestVideo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "beep.mp4")
	comp := beeping(320, 180, 45, tone(440, sampleRate))
	err := Video(context.Background(), comp, path, Options{})
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("MYGO_RENDER_OUT"); out != "" {
		// For a look at what the system's encoder made.
		if data, err := os.ReadFile(path); err == nil {
			os.WriteFile(filepath.Join(out, "beep.mp4"), data, 0o644)
		}
	}
	tracks := mp4Tracks(t, path)
	if tracks["vide"] != 45 {
		t.Errorf("%d video frames, want 45: %v", tracks["vide"], tracks)
	}
	if tracks["soun"] == 0 {
		t.Errorf("no sound: %v", tracks)
	}
	// No file but the video is left behind.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("files left: %v", entries)
	}

	// Without sound, no sound track; a range, its frames.
	silent := filepath.Join(dir, "silent.mp4")
	if err := Video(context.Background(), boxes(320, 180, 45), silent, Options{From: 15, To: 30, Renderer: CPU}); err != nil {
		t.Fatal(err)
	}
	if tracks := mp4Tracks(t, silent); tracks["vide"] != 15 || tracks["soun"] != 0 {
		t.Errorf("a silent range: %v", tracks)
	}

	if err := Video(context.Background(), boxes(321, 180, 10), filepath.Join(dir, "odd.mp4"), Options{}); err == nil {
		t.Error("H.264 of an odd width")
	}
	if err := Video(context.Background(), boxes(320, 180, 10), filepath.Join(dir, "x.avi"), Options{}); err == nil {
		t.Error("an .avi")
	}
}

// mp4FrameTimes returns the time scale of the video track of an MP4 or a
// QuickTime movie, and how long its frames last in it: the runs of its
// stts, each a count of frames and their duration.
func mp4FrameTimes(t *testing.T, path string) (scale uint32, runs [][2]uint32) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	type track struct {
		handler string
		scale   uint32
		runs    [][2]uint32
	}
	var walk func(b []byte, tr *track)
	walk = func(b []byte, tr *track) {
		for len(b) >= 8 {
			size := int(binary.BigEndian.Uint32(b))
			kind := string(b[4:8])
			head := 8
			if size == 1 && len(b) >= 16 {
				size, head = int(binary.BigEndian.Uint64(b[8:])), 16
			} else if size == 0 {
				size = len(b)
			}
			if size < head || size > len(b) {
				return
			}
			body := b[head:size]
			switch {
			case kind == "moov", kind == "mdia", kind == "minf", kind == "stbl":
				walk(body, tr)
			case kind == "trak":
				var found track
				walk(body, &found)
				if found.handler == "vide" {
					scale, runs = found.scale, found.runs
				}
			case tr == nil:
			case kind == "hdlr" && len(body) >= 12 && tr.handler == "":
				tr.handler = string(body[8:12])
			case kind == "mdhd" && len(body) >= 24:
				// After the times of its making, of 8 bytes each in version 1.
				at := 12
				if body[0] == 1 {
					at = 20
				}
				tr.scale = binary.BigEndian.Uint32(body[at:])
			case kind == "stts" && len(body) >= 8:
				for b := body[8:]; len(b) >= 8; b = b[8:] {
					tr.runs = append(tr.runs, [2]uint32{binary.BigEndian.Uint32(b), binary.BigEndian.Uint32(b[4:])})
				}
			}
			b = b[size:]
		}
	}
	walk(data, nil)
	return scale, runs
}

// TestVideoFrameTimes checks that every frame of a video lasts what its
// rate says: 1001/30000 s at 29.97 frames a second, which a track counted
// in the 1/600 s of AVFoundation cannot say.
func TestVideoFrameTimes(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Media Foundation takes times in 100 ns, which 1001/30000 s is no
		// whole number of either: what it writes is not known here.
		t.Skip("not checked with Media Foundation")
	}
	dir := t.TempDir()
	const frames = 30
	for _, fps := range []float64{30, 29.97, 23.976, 59.94, 48, 240} {
		for _, name := range []string{"frames.mp4", "frames.mov"} {
			comp := boxes(320, 180, frames)
			comp.FPS = fps
			path := filepath.Join(dir, name)
			err := Video(context.Background(), comp, path, Options{Renderer: CPU})
			if errors.Is(err, errors.ErrUnsupported) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			num, den := comp.rate()
			scale, runs := mp4FrameTimes(t, path)
			if len(runs) != 1 || runs[0][0] != frames || int64(runs[0][1])*num != den*int64(scale) {
				t.Errorf("%v frames a second in %s: frames last %v (count, duration) of 1/%d s, want %d of %d/%d s", fps, name, runs, scale, frames, den, num)
			}
		}
	}
}

func TestVideoCanceled(t *testing.T) {
	// Canceled while the sound is mixed, and while the frames draw.
	for _, mixing := range []bool{true, false} {
		dir := t.TempDir()
		ctx, cancel := context.WithCancel(context.Background())
		comp := beeping(320, 180, 300, tone(440, sampleRate))
		o := Options{Renderer: CPU}
		if mixing {
			view := comp.View
			comp.View = func(f Frame) {
				view(f)
				ui.Effect(func() {
					if f.Index() == 20 {
						cancel()
					}
				})
			}
		} else {
			o.Progress = func(p Progress) {
				if p.Frame == 20 {
					cancel()
				}
			}
		}
		err := Video(ctx, comp, filepath.Join(dir, "canceled.mp4"), o)
		if errors.Is(err, errors.ErrUnsupported) {
			t.Skip(err)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("canceled: %v", err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("files left: %v", entries)
		}
	}
}

// TestCodecs writes each codec the system has into its container.
func TestCodecs(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		name  string
		codec Codec
	}{{"hevc.mp4", HEVC}, {"hevc.mov", HEVC}, {"h264.mov", H264}, {"prores.mov", ProRes}, {"alpha.mov", ProRes4444}} {
		comp := beeping(160, 90, 20, tone(440, sampleRate))
		comp.Transparent = c.codec == ProRes4444
		path := filepath.Join(dir, c.name)
		t.Logf("encoding %s", c.name) // which one, should it hang
		err := Video(context.Background(), comp, path, Options{Codec: c.codec})
		if errors.Is(err, errors.ErrUnsupported) {
			t.Logf("%s: %v", c.name, err)
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if tracks := mp4Tracks(t, path); tracks["vide"] != 20 || tracks["soun"] == 0 {
			t.Errorf("%s: %v", c.name, tracks)
		}
	}
	for _, bad := range []struct {
		name  string
		codec Codec
	}{{"prores.mp4", ProRes}, {"vp9.mp4", VP9}, {"h264.webm", H264}} {
		if err := Video(context.Background(), boxes(160, 90, 2), filepath.Join(dir, bad.name), Options{Codec: bad.codec}); err == nil || errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: %v, want an error of the format", bad.name, err)
		}
	}
}

func TestFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	for _, name := range []string{"beep.mp4", "beep.webm"} {
		path := filepath.Join(dir, name)
		if err := Video(context.Background(), beeping(160, 90, 40, tone(440, sampleRate)), path, Options{Encoder: FFmpeg, Renderer: CPU}); err != nil {
			t.Fatal(err)
		}
		if filepath.Ext(name) == ".mp4" {
			if tracks := mp4Tracks(t, path); tracks["vide"] != 40 || tracks["soun"] == 0 {
				t.Errorf("%s: %v", name, tracks)
			}
		} else if fi, err := os.Stat(path); err != nil || fi.Size() == 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("files left: %v", entries)
	}
}

func absDiff(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }

// TestNV12 converts colors as BT.709 in the limited range has them.
func TestNV12(t *testing.T) {
	for _, c := range []struct {
		bgra      [4]byte
		y, cb, cr byte
	}{
		{[4]byte{0, 0, 0, 255}, 16, 128, 128},
		{[4]byte{255, 255, 255, 255}, 235, 128, 128},
		{[4]byte{0, 0, 255, 255}, 63, 102, 240}, // red
		{[4]byte{0, 255, 0, 255}, 173, 42, 26},  // green
		{[4]byte{255, 0, 0, 255}, 32, 240, 118}, // blue
		{[4]byte{0, 0, 0, 0}, 16, 128, 128},     // transparent: black
	} {
		src := make([]byte, 4*4*2)
		for i := 0; i < len(src); i += 4 {
			copy(src[i:], c.bgra[:])
		}
		dst := make([]byte, 4*2*3/2)
		bgraToNV12(dst, src, 4, 2)
		if dst[0] != c.y || dst[7] != c.y || dst[8] != c.cb || dst[9] != c.cr {
			t.Errorf("%v: Y %d, Cb %d, Cr %d, want %d %d %d", c.bgra, dst[0], dst[8], dst[9], c.y, c.cb, c.cr)
		}
	}
}

// TestSoundAcrossFrames plays a sound without a jump where frames meet,
// at a rate whose frames do not hold whole samples.
func TestSoundAcrossFrames(t *testing.T) {
	beep := tone(1000, sampleRate)
	comp := Composition{Width: 16, Height: 16, FPS: 29.97, Frames: 20, View: func(f Frame) {
		f.Sequence(3, 0, func(f Frame) { f.Audio(beep) })
	}}
	track, err := soundtrack(context.Background(), comp, 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	m := newMixer(30000, 1001)
	start := m.sampleAt(3)
	// From past the kernel's reach of the sound's onset.
	for k := int(start) + reach; k < len(track)/2; k++ {
		// The sound started at frame 3's time, between two samples.
		at := float64(k)/sampleRate - 3*1001.0/30000
		if at >= 1 {
			break
		}
		want := 0.0
		if at >= 0 {
			want = 32767 * 0.5 * math.Sin(2*math.Pi*1000*at)
		}
		if d := math.Abs(float64(track[2*k]) - want); d > 60 {
			t.Fatalf("sample %d: %d, want %.0f", k, track[2*k], want)
		}
	}
}

// TestMotionBlur makes each frame the mean of samples over the shutter's
// time: a box moving 4 pixels a frame covers, at frame 5 with 4 samples
// over the whole frame, the pixels from 17 to 28, the more the later.
func TestMotionBlur(t *testing.T) {
	comp := Composition{
		Width: 48, Height: 8, Frames: 10, Background: style.RGB(255, 255, 255),
		MotionBlur: MotionBlur{Samples: 4, Shutter: 360},
		View: func(f Frame) {
			ui.Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(8), style.Height(8), style.Background(style.RGB(0, 0, 0)), style.X(float32(4*f.Exact())))
			}))
			ui.Box().Style(style.Position(style.Absolute), style.Left(40), style.Top(0), style.Width(8), style.Height(8),
				style.Background(style.RGB(255, 0, 0))) // still
		},
	}
	for _, r := range []Renderer{CPU, GPU} {
		img, err := Still(comp, 5, Options{Renderer: r})
		if r == GPU && err != nil {
			t.Log("no GPU:", err)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		// Samples at frames 4.25, 4.5, 4.75 and 5: the box at 17, 18, 19, 20.
		for x, covered := range map[int]int{16: 0, 17: 1, 18: 2, 19: 3, 20: 4, 24: 4, 25: 3, 26: 2, 27: 1, 28: 0} {
			want := 255 - (255*covered+2)/4
			if got := int(at(img, x, 4)[0]); absDiff(uint8(got), uint8(want)) > 2 {
				t.Errorf("%v: x %d: %d, want %d (%d of 4 samples)", r, x, got, want, covered)
			}
		}
		if p := at(img, 44, 4); p != [4]uint8{255, 0, 0, 255} {
			t.Errorf("%v: what stands still blurs: %v", r, p)
		}
	}
	comp.MotionBlur = MotionBlur{Samples: 100}
	if _, err := Still(comp, 0, Options{}); err == nil {
		t.Error("100 samples")
	}
}

// TestMotionBlurOfUI blurs ui's own animations, which follow the clock,
// and writes a video of it.
func TestMotionBlurOfUI(t *testing.T) {
	comp := Composition{
		Width: 64, Height: 16, Frames: 12, MotionBlur: MotionBlur{Samples: 5},
		View: func(f Frame) {
			ui.Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(16), style.Height(16), style.Background(style.RGB(0, 0, 255)),
					style.X(float32(min(f.Index(), 1)*48)),
					ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.Linear}}))
			}))
		},
	}
	img, err := Still(comp, 4, Options{Renderer: CPU})
	if err != nil {
		t.Fatal(err)
	}
	partial := 0
	for x := range 64 {
		// Red: none in the box, all in the light background.
		if r := at(img, x, 8)[0]; r > 10 && r < 235 {
			partial++
		}
	}
	if partial < 2 {
		t.Errorf("a box moving with ui's animation shows no blur: %d pixels between", partial)
	}
	dir := t.TempDir()
	// As large as Media Foundation's encoder takes.
	comp.Width, comp.Height = 160, 96
	err = Video(context.Background(), comp, filepath.Join(dir, "blur.mp4"), Options{})
	if errors.Is(err, errors.ErrUnsupported) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	// The box stops once its animation ends: the frames after it are
	// held.
	if frames, length := mp4Frames(t, filepath.Join(dir, "blur.mp4"), 30); len(frames) < 3 || length != 12 {
		t.Errorf("a video with motion blur: frames %v, %d frames long", frames, length)
	}
}

// mp4Frames returns the frames of the video track of the MP4 at path at
// fps whose pictures it holds, in order, from 0, as each sample's time of
// presentation (its decoding's and its offset) has them, and the track's
// length in frames, as its edit list presents it, or its samples without
// one: a sample held lasts to the next.
func mp4Frames(t *testing.T, path string, fps float64) (frames []int, length int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	type track struct {
		handler        string
		scale          uint32
		deltas, offset []int64
		// edits is the length of the edit list, in the movie's scale.
		edits  int64
		edited bool
	}
	var video track
	var movieScale uint32
	var walk func(b []byte, tr *track)
	walk = func(b []byte, tr *track) {
		for len(b) >= 8 {
			size := int(binary.BigEndian.Uint32(b))
			kind := string(b[4:8])
			head := 8
			if size == 1 && len(b) >= 16 {
				size, head = int(binary.BigEndian.Uint64(b[8:])), 16
			} else if size == 0 {
				size = len(b)
			}
			if size < head || size > len(b) {
				return
			}
			body := b[head:size]
			switch {
			case kind == "moov", kind == "mdia", kind == "minf", kind == "stbl", kind == "edts":
				walk(body, tr)
			case kind == "mvhd" && len(body) >= 24:
				at := 12
				if body[0] == 1 {
					at = 20
				}
				movieScale = binary.BigEndian.Uint32(body[at:])
			case kind == "trak":
				var found track
				walk(body, &found)
				if found.handler == "vide" {
					video = found
				}
			case tr == nil:
			case kind == "hdlr" && len(body) >= 12 && tr.handler == "":
				tr.handler = string(body[8:12])
			case kind == "mdhd" && len(body) >= 24:
				at := 12
				if body[0] == 1 {
					at = 20
				}
				tr.scale = binary.BigEndian.Uint32(body[at:])
			case kind == "stts" && len(body) >= 8:
				for e := body[8:]; len(e) >= 8; e = e[8:] {
					for range binary.BigEndian.Uint32(e) {
						tr.deltas = append(tr.deltas, int64(binary.BigEndian.Uint32(e[4:])))
					}
				}
			case kind == "elst" && len(body) >= 8:
				tr.edited = true
				size := 12
				if body[0] == 1 {
					size = 20
				}
				for e := body[8:]; len(e) >= size; e = e[size:] {
					if body[0] == 1 {
						tr.edits += int64(binary.BigEndian.Uint64(e))
					} else {
						tr.edits += int64(binary.BigEndian.Uint32(e))
					}
				}
			case kind == "ctts" && len(body) >= 8:
				// Signed in version 1, and in practice in version 0 too.
				for e := body[8:]; len(e) >= 8; e = e[8:] {
					for range binary.BigEndian.Uint32(e) {
						tr.offset = append(tr.offset, int64(int32(binary.BigEndian.Uint32(e[4:]))))
					}
				}
			}
			b = b[size:]
		}
	}
	walk(data, nil)
	if video.scale == 0 || len(video.deltas) == 0 {
		t.Fatalf("%s: no video track", path)
	}
	var times []int64
	dts, total := int64(0), int64(0)
	for i, d := range video.deltas {
		pts := dts
		if i < len(video.offset) {
			pts += video.offset[i]
		}
		times = append(times, pts)
		dts += d
		total += d
	}
	slices.Sort(times)
	frame := func(ts int64) int { return int(math.Round(float64(ts) * fps / float64(video.scale))) }
	for _, ts := range times {
		frames = append(frames, frame(ts-times[0]))
	}
	if video.edited && movieScale != 0 {
		return frames, int(math.Round(float64(video.edits) * fps / float64(movieScale)))
	}
	return frames, frame(total)
}

// TestHeldFrames writes a frame that shows what the frame before showed
// as that one lasting longer, drawing and encoding neither, as the GPU,
// the CPU, workers and motion blur make them; a video ending held ends
// with its last frame again. Frames and ConstantFrameRate have every frame.
func TestHeldFrames(t *testing.T) {
	comp := Composition{
		Width: 160, Height: 96, FPS: 30, Frames: 30, Background: style.RGB(255, 255, 255),
		View: func(f Frame) {
			// Moving, still from 9 to 19, moving, still from 24.
			x := func() float64 {
				if f.Exact() > 19 {
					return 9 + min(f.Exact(), 24) - 19
				}
				return min(f.Exact(), 9)
			}
			ui.Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(16), style.Height(16), style.Background(style.RGB(0, 0, 255)), style.X(float32(4*x())))
			}))
		},
	}
	moving := func(blur bool) []int {
		var f []int
		for i := range 30 {
			// With motion blur, the first frame still differs from the one
			// before, blurred. GStreamer encodes the frames held at the end
			// (gstSink.close), others the last frame again.
			if i <= 9 || i >= 20 && i <= 24 || blur && (i == 10 || i == 25) || runtime.GOOS == "linux" && i > 24 {
				f = append(f, i)
			}
		}
		if runtime.GOOS != "linux" {
			f = append(f, 29)
		}
		return f
	}
	every := make([]int, 30)
	for i := range every {
		every[i] = i
	}
	dir := t.TempDir()
	for _, blur := range []bool{false, true} {
		comp.MotionBlur = MotionBlur{}
		if blur {
			comp.MotionBlur.Samples = 3
		}
		for _, c := range []struct {
			name string
			o    Options
			want []int
		}{
			{"auto", Options{Workers: 1}, moving(blur)},
			{"cpu", Options{Renderer: CPU, Workers: 1}, moving(blur)},
			{"workers", Options{Workers: 3}, moving(blur)},
			{"constant", Options{Workers: 1, ConstantFrameRate: true}, every},
		} {
			path := filepath.Join(dir, c.name+".mp4")
			err := Video(context.Background(), comp, path, c.o)
			if errors.Is(err, errors.ErrUnsupported) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			if frames, length := mp4Frames(t, path, 30); !slices.Equal(frames, c.want) || length != 30 {
				t.Errorf("blur %v, %s: frames %v, %d frames long; want %v, 30", blur, c.name, frames, length, c.want)
			}
		}
		// Frames has every frame, those drawn again or not as alone.
		for _, o := range []Options{{Renderer: CPU, Workers: 1}, {Renderer: CPU, Workers: 3}, {Workers: 1}} {
			if err := Frames(context.Background(), comp, o, func(i int, img *image.RGBA) error {
				want, err := Still(comp, i, Options{Renderer: o.Renderer})
				if err != nil {
					return err
				}
				if d := maxDiff(img, want); d != 0 {
					t.Errorf("blur %v, %v: frame %d differs by %d from the frame alone", blur, o, i, d)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// fading is a green box, fading in over d once shown.
func fading(shown bool, d time.Duration) style.Attr {
	s := style.Of(style.Width(40), style.Height(40), style.Background(style.RGB(0, 128, 0)), style.Opacity(0),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: d, Ease: ui.Linear}}))
	if shown {
		s = style.Of(s, style.Opacity(1))
	}
	return s
}

// TestFrameCost: a frame lays out and paints what the frame changed, not
// the whole view: a box moving over 200 still texts runs one binding and
// paints a few nodes, and a frame showing what the one before showed
// paints none.
func TestFrameCost(t *testing.T) {
	comp := Composition{
		Width: 320, Height: 240, FPS: 30, Frames: 60,
		View: func(f Frame) {
			ui.Column().Children(func() {
				for i := range 200 {
					ui.Text(fmt.Sprintf("line %d", i))
				}
			})
			ui.Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Position(style.Absolute), style.Width(20), style.Height(20), style.Background(style.RGB(0, 0, 255)),
					style.X(float32(min(f.Index(), 30))))
			}))
		},
	}
	s := newSession(comp)
	defer s.rec.Close()
	s.build(0)
	s.build(1)
	before := s.rec.Stats()
	s.build(2)
	st := s.rec.Stats()
	if d := st.Bindings - before.Bindings; d != 1 {
		t.Errorf("a frame ran %d bindings", d)
	}
	if d := st.Measured - before.Measured; d != 0 {
		t.Errorf("a frame moving a posed box measured %d nodes", d)
	}
	if d := st.Painted - before.Painted; d > 4 {
		t.Errorf("a frame moving a box painted %d nodes", d)
	}
	for i := 3; i <= 31; i++ {
		s.build(i)
	}
	before = s.rec.Stats()
	s.build(32)
	if st := s.rec.Stats(); st.Painted != before.Painted || st.Bindings-before.Bindings != 1 {
		t.Errorf("a still frame painted %d nodes and ran %d bindings", st.Painted-before.Painted, st.Bindings-before.Bindings)
	}
}

// TestPlayer shows a composition's frames in a window, as the video has
// them, and seeks without drawing the frames before.
func TestPlayer(t *testing.T) {
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	comp := Composition{Width: 40, Height: 40, FPS: 10, Frames: 30, View: func(f Frame) {
		ui.Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(style.Fill), style.Height(style.Fill),
				style.Background(InterpolateColor(float64(f.Index()), []float64{0, 29}, []style.Color{red, blue})))
		}))
	}}
	p, err := NewPlayer(comp)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.Duration() != 3*time.Second {
		t.Errorf("a duration of %v", p.Duration())
	}
	// Paused before it shows, it decodes nothing ahead: what it shows
	// comes from the seeks, on the test's goroutine.
	p.Pause()
	tt := ui.NewTester(func() { ui.Video(p).Style(style.Width(40), style.Height(40)) }, 40, 40)
	for _, c := range []struct {
		at    time.Duration
		frame int
	}{{2050 * time.Millisecond, 20}, {500 * time.Millisecond, 5}, {time.Hour, 29}} {
		p.Seek(c.at)
		tt.Frame()
		want := InterpolateColor(float64(c.frame), []float64{0, 29}, []style.Color{red, blue})
		got := tt.Image().RGBAAt(20, 20)
		if d := max(absDiff(got.R, want.R), absDiff(got.B, want.B)); d > 2 {
			t.Errorf("sought to %v: %v, want frame %d's %v", c.at, got, c.frame, want)
		}
	}
}

// TestPlayerSeeksToFrameStarts seeks to the time a frame starts at, as
// stepping frame by frame does, without ending the video.
func TestPlayerSeeksToFrameStarts(t *testing.T) {
	comp := boxes(32, 32, 90)
	p, err := NewPlayer(comp)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.Pause()
	tt := ui.NewTester(func() { ui.Video(p).Style(style.Width(32), style.Height(32)) }, 32, 32)
	s := newSession(comp)
	defer s.rec.Close()
	for _, i := range []int{1, 2, 45, 88} {
		p.Seek(s.at(i))
		tt.Frame()
		if p.Ended() || p.Position() != s.at(i) {
			t.Errorf("sought to frame %d's start: ended %v at %v", i, p.Ended(), p.Position())
		}
	}
}

func TestBGRAToRGBA(t *testing.T) {
	for _, pixels := range []int{0, 1, 2, 3, 5, 16, 17} {
		src := make([]byte, pixels*4)
		for p := range pixels {
			src[p*4+0] = byte(p*7 + 1)  // B
			src[p*4+1] = byte(p*11 + 2) // G
			src[p*4+2] = byte(p*13 + 3) // R
			src[p*4+3] = byte(p*17 + 4) // A
		}
		dst := make([]byte, len(src))
		bgraToRGBA(dst, src)
		for p := range pixels {
			if dst[p*4+0] != src[p*4+2] || dst[p*4+1] != src[p*4+1] || dst[p*4+2] != src[p*4+0] || dst[p*4+3] != src[p*4+3] {
				t.Fatalf("pixels=%d at %d: got %v, want [%d %d %d %d]", pixels, p, dst[p*4:p*4+4], src[p*4+2], src[p*4+1], src[p*4+0], src[p*4+3])
			}
		}
	}
}
