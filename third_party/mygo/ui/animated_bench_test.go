package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Animated values driving elements, frame by frame: what a frame costs
// while values move, and how many bindings each frame runs. Each value
// loops for ever, so that every frame of the benchmark moves it.

// loopForever returns a value going from 0 to 1 and back for ever.
func loopForever() *Animated { return loopTo(1) }

// loopTo returns a value going from 0 to to and back for ever.
func loopTo(to float32) *Animated {
	return Keyframes([]Keyframe{{Value: 0}, {At: time.Second, Value: to}},
		KeyframeOptions{Repeat: RepeatForever, Alternate: true})
}

// benchAnimated benchmarks the frames of view, which keeps something
// moving.
func benchAnimated(b *testing.B, view func()) {
	t := NewTester(view, 800, 600)
	t.Frame()
	before := t.Stats()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		t.Frame()
	}
	b.StopTimer()
	d := diff(t.Stats(), before)
	per := func(n int) float64 { return float64(n) / float64(b.N) }
	b.ReportMetric(per(d.Bindings), "bindings/op")
	b.ReportMetric(per(d.Measured), "measured/op")
	b.ReportMetric(per(d.Painted), "painted/op")
	if d.Frames == 0 {
		b.Fatal("no frame laid out or painted")
	}
}

// poseBox is a box moved by x through s.Dynamic, a binding giving
// attributes anew.
func poseBox(x *Animated) {
	Box().Style(style.Width(20), style.Height(20), style.Background(style.Palette.Accent)).
		Style(style.Dynamic(func() style.Attr { return style.X(100 * x.Get()) }))
}

// fadeBox is a box faded by x through a Style binding.
func fadeBox(x *Animated) {
	Box().Style(style.Width(20), style.Height(20), style.Background(style.Palette.Accent)).
		Style(style.Dynamic(func() style.Attr { return style.Opacity(x.Get()) }))
}

// grid lays out n boxes made by box in rows that wrap.
func grid(n int, box func(i int)) {
	Row().Style(style.Wrap(true), style.Gap(2), style.Width(style.Fill)).Children(func() {
		for i := range n {
			box(i)
		}
	})
}

func BenchmarkAnimatedPose(b *testing.B) {
	benchAnimated(b, func() { poseBox(loopForever()) })
}

func BenchmarkAnimatedOpacity(b *testing.B) {
	benchAnimated(b, func() { fadeBox(loopForever()) })
}

func BenchmarkAnimatedPose100(b *testing.B) {
	benchAnimated(b, func() { grid(100, func(int) { poseBox(loopForever()) }) })
}

func BenchmarkAnimatedPose1000(b *testing.B) {
	benchAnimated(b, func() { grid(1000, func(int) { poseBox(loopForever()) }) })
}

// One value read by 1,000 elements.
func BenchmarkAnimatedPoseShared1000(b *testing.B) {
	benchAnimated(b, func() {
		x := loopForever()
		grid(1000, func(int) { poseBox(x) })
	})
}

// The same, with the value bound straight to the element's paint-time
// Pose or Opacity (live.go): no binding, no style.

// livePoseBox is a box moved by x at paint.
func livePoseBox(x *Animated) {
	Box().Style(style.Width(20), style.Height(20), style.Background(style.Palette.Accent)).Style(LivePose(AnimatedPose{X: x}))
}

// funcPoseBox is a box moved at paint by a function reading x: one
// binding a frame, which makes no style.
func funcPoseBox(x *Animated) {
	Box().Style(style.Width(20), style.Height(20), style.Background(style.Palette.Accent)).
		Style(LivePose(func() style.Transform { return style.Transform{X: 100 * x.Get()} }))
}

func BenchmarkLivePose(b *testing.B) {
	benchAnimated(b, func() { livePoseBox(loopTo(100)) })
}

func BenchmarkLiveOpacity(b *testing.B) {
	benchAnimated(b, func() {
		Box().Style(style.Width(20), style.Height(20), style.Background(style.Palette.Accent)).Style(LiveOpacity(loopForever()))
	})
}

func BenchmarkLivePose100(b *testing.B) {
	benchAnimated(b, func() { grid(100, func(int) { livePoseBox(loopTo(100)) }) })
}

func BenchmarkLivePose1000(b *testing.B) {
	benchAnimated(b, func() { grid(1000, func(int) { livePoseBox(loopTo(100)) }) })
}

func BenchmarkLivePoseShared1000(b *testing.B) {
	benchAnimated(b, func() {
		x := loopTo(100)
		grid(1000, func(int) { livePoseBox(x) })
	})
}

func BenchmarkFuncPose1000(b *testing.B) {
	benchAnimated(b, func() { grid(1000, func(int) { funcPoseBox(loopForever()) }) })
}

// attrPoseBox is a box moved by an attribute given a function reading x:
// one binding a frame, which writes its one property into a layer of the
// box's style.
func attrPoseBox(x *Animated) {
	Box().Style(style.Width(20), style.Height(20), style.Background(style.Palette.Accent),
		style.X(func() float32 { return 100 * x.Get() }))
}

func BenchmarkAttrPose1000(b *testing.B) {
	benchAnimated(b, func() { grid(1000, func(int) { attrPoseBox(loopForever()) }) })
}
