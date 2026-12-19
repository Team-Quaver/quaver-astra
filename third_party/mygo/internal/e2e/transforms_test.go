//go:build !js

package e2e

import (
	"bytes"
	"image/png"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestContentWindowTransforms exercises the real surface, capture and
// pointer delivery through nested poses: a box scaled from its top-left
// corner, and in it a box turned around its center.
func TestContentWindowTransforms(t *testing.T) {
	var local atomic.Pointer[[2]float32]
	var clicks atomic.Int32
	const zoom, turn = 1.2, 30.0
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(250, 250, 250))).Children(func() {
			ui.Box().Style(style.Position(style.Absolute), style.Left(60), style.Top(50), style.Width(150), style.Height(100),
				style.Pose(style.Transform{Scale: zoom, OriginX: style.Frac(0), OriginY: style.Frac(0)})).Children(func() {
				ui.Box().Style(style.Position(style.Absolute), style.Left(15), style.Top(20), style.Width(80), style.Height(40),
					style.Rotate(turn), style.Background(style.RGB(220, 30, 40))).
					OnClick(func() { clicks.Add(1) }).
					OnPointer(func(ev ui.PointerEvent) {
						if ev.Kind == ui.PointerPress {
							local.Store(&[2]float32{ev.X, ev.Y})
						}
					})
			})
		})
	}
	// toWindow places a point of the turned box in the window: turned
	// around its center (55, 40 in the scaled box), then scaled from the
	// scaled box's corner, at (60, 50).
	toWindow := func(x, y float64) (float64, float64) {
		sin, cos := math.Sincos(turn * math.Pi / 180)
		dx, dy := x-40, y-20
		rx, ry := 55+dx*cos-dy*sin, 40+dx*sin+dy*cos
		return 60 + rx*zoom, 50 + ry*zoom
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Transforms", Width: 340, Height: 240, Content: ui.View(view)})
	px, py := toWindow(20, 15)
	p := [2]float32{float32(px), float32(py)}
	// The corner of the box bounding the turned one, which it does not
	// cover.
	minX, minY := math.Inf(1), math.Inf(1)
	for _, corner := range [][2]float64{{0, 0}, {80, 0}, {0, 40}, {80, 40}} {
		x, y := toWindow(corner[0], corner[1])
		minX, minY = math.Min(minX, x), math.Min(minY, y)
	}
	r := ui.Rect{X: float32(minX), Y: float32(minY)}
	eventually(t, "the window on screen", w.IsVisible)
	if !click(w, float64(p[0]), float64(p[1])) {
		t.Skip("surface click automation unavailable")
	}
	eventually(t, "transformed click", func() bool { return clicks.Load() == 1 })
	if got := local.Load(); got == nil || math.Abs(float64(got[0]-20)) > 1 || math.Abs(float64(got[1]-15)) > 1 {
		t.Fatalf("local pointer coordinates: %v", got)
	}
	click(w, float64(r.X+1), float64(r.Y+1))
	mygo.RunOnMain(func() {})
	if clicks.Load() != 1 {
		t.Fatal("bounding-box corner outside rotated element took a click")
	}
	scale := deviceScale(w)
	deadline := time.Now().Add(wait.Guard)
	for {
		data, ok := surfaceOnScreen(w)
		if !ok {
			t.Skip("surface capture unavailable")
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		red, green, _, _ := img.At(int(float64(p[0])*scale), int(float64(p[1])*scale)).RGBA()
		if red>>8 > 180 && green>>8 < 70 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("transformed interior was not presented: red=%d green=%d", red>>8, green>>8)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestContentWindowPerspective exercises a real surface, its capture and
// pointer delivery through a 3D turn seen in perspective.
func TestContentWindowPerspective(t *testing.T) {
	var clicks atomic.Int32
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(250, 250, 250))).Children(func() {
			ui.Box().Style(style.Position(style.Absolute), style.Left(70), style.Top(50), style.Width(200), style.Height(120),
				style.Background(style.RGB(220, 30, 40)), style.Pose(style.Transform{RotateY: 45, Perspective: 500}), style.BackfaceHidden(true)).
				OnClick(func() { clicks.Add(1) })
		})
	}
	// 28 DIPs right of its middle (170, 110): the turn brings its points
	// 40 DIPs right of the middle there, give or take what perspective
	// moves them, well inside it.
	p := [2]float64{198, 110}
	w := newWindow(t, mygo.WindowOptions{Title: "Perspective", Width: 340, Height: 240, Content: ui.View(view)})
	eventually(t, "the window on screen", w.IsVisible)
	if !click(w, p[0], p[1]) {
		t.Skip("surface click automation unavailable")
	}
	eventually(t, "a click through perspective", func() bool { return clicks.Load() == 1 })
	// Its far edge, 100 DIPs right of its middle before the turn, is at
	// most 75 DIPs from it after: 250 is past it.
	click(w, 250, 110)
	mygo.RunOnMain(func() {})
	if clicks.Load() != 1 {
		t.Fatal("a click past the turned element's edge reached it")
	}
	scale := deviceScale(w)
	deadline := time.Now().Add(wait.Guard)
	for {
		data, ok := surfaceOnScreen(w)
		if !ok {
			t.Skip("surface capture unavailable")
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		at := func(x, y float64) (uint32, uint32) {
			r, g, _, _ := img.At(int(x*scale), int(y*scale)).RGBA()
			return r >> 8, g >> 8
		}
		r, g := at(p[0], p[1])
		or, og := at(262, 110)
		if r > 180 && g < 70 && og > 200 && or > 200 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the turned element was not presented: inside %d %d, past its edge %d %d", r, g, or, og)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestContentWindowTransitionBlur presents an element entering through a
// blur (Motion.Blur), placed by a fraction of its own size
// (TranslatePercent), on the real surface: drawn by the GPU where the
// window has one.
func TestContentWindowTransitionBlur(t *testing.T) {
	var frames atomic.Int32
	show := ui.NewSignal(false)
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(250, 250, 250))).
			Draw(func(*ui.Painter, ui.Rect) { frames.Add(1) }).Children(func() {
			// Made after the first frame, in a parent it showed, it
			// enters, blurred for as long as the test looks.
			ui.Show(show, func() {
				ui.Box().Style(style.Position(style.Absolute), style.Left(170), style.Top(120), style.Width(80), style.Height(40),
					style.TranslatePercent(-50, -50),
					style.Background(style.RGB(220, 30, 40)),
					ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: time.Hour, Ease: ui.Linear}}),
					style.Enter(style.Opacity(1), style.Blur(6)))
			})
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Transition blur", Width: 340, Height: 240, Content: ui.View(view)})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	w.Update(func() { show.Set(true) })
	scale := deviceScale(w)
	deadline := time.Now().Add(wait.Guard)
	for {
		data, ok := surfaceOnScreen(w)
		if !ok {
			t.Skip("surface capture unavailable")
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		at := func(x, y float64) (uint32, uint32) {
			r, g, _, _ := img.At(int(x*scale), int(y*scale)).RGBA()
			return r >> 8, g >> 8
		}
		// Its middle where XPercent and YPercent center it, and red
		// spread 4 DIPs beyond its right edge, at 210.
		r, g := at(170, 120)
		or, og := at(214, 120)
		if r > 180 && g < 70 && or > og+20 && og < 240 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the blurred element was not presented: middle %d %d, beyond its edge %d %d", r, g, or, og)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestContentWindowGroupOpacity presents two boxes overlapping in a column
// at half opacity on the real surface, drawn by the GPU where the window
// has one: they fade as one group, as CSS's opacity, the same where they
// overlap as where they do not.
func TestContentWindowGroupOpacity(t *testing.T) {
	red := style.RGB(255, 0, 0)
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Children(func() {
			ui.Box().Style(style.Position(style.Absolute), style.Left(40), style.Top(40), style.Width(120), style.Height(80), style.Opacity(0.5)).Children(func() {
				ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(80), style.Height(80), style.Background(red))
				ui.Box().Style(style.Position(style.Absolute), style.Left(40), style.Top(0), style.Width(80), style.Height(80), style.Background(red))
			})
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Group opacity", Width: 340, Height: 240, Content: ui.View(view)})
	scale := deviceScale(w)
	deadline := time.Now().Add(wait.Guard)
	for {
		data, ok := surfaceOnScreen(w)
		if !ok {
			t.Skip("surface capture unavailable")
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		at := func(x, y float64) (uint32, uint32) {
			r, g, _, _ := img.At(int(x*scale), int(y*scale)).RGBA()
			return r >> 8, g >> 8
		}
		// Where they overlap, at 100, and where one is alone, at 60.
		r, g := at(100, 80)
		or, og := at(60, 80)
		near := func(a, b uint32) bool { return a+6 >= b && b+6 >= a }
		if r > 240 && near(g, 127) && or > 240 && near(og, 127) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the group was not presented at its opacity: overlapping %d %d, alone %d %d", r, g, or, og)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
