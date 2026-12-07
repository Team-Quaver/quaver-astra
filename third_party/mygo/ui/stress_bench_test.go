package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// The stress scenes: windows of 900×640 DIPs at twice the density whose
// every frame changes what they show, as an animation, a live dashboard
// or a list scrolling do. BenchmarkStressFrame times their frames built,
// laid out and painted (a Tester's host keeps the scene, drawing none).
var stressScenes = []struct {
	name string
	// view returns the scene's view, and step, which changes its state
	// before each frame.
	view func() (view func(), step func())
}{
	{"boxes", stressBoxes},
	{"boxes_props", stressBoxesProps},
	{"labels", stressLabels},
	{"translated_column", stressTranslatedColumn},
	{"list", stressList},
	{"dashboard", stressDashboard},
}

const stressW, stressH, stressScale = 900, 640, 2

// stressBoxes moves 600 rounded boxes of 24 DIPs casting shadows, and
// changes their colors, every frame.
func stressBoxes() (func(), func()) {
	frame := NewSignal(0)
	view := func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(246, 247, 249))).Children(func() {
			for i := range 600 {
				Box().Style(style.Dynamic(func() style.Attr {
					f := frame.Get()
					t := f + i
					return style.Of(
						style.Position(style.Absolute),
						style.Left(8+float32(i%30)*29+float32(f%40)*0.25),
						style.Top(8+float32(i/30)*31+float32((f+i)%20)*0.5),
						style.Width(24), style.Height(24), style.Radius(6),
						style.Shadow(style.BoxShadow{Y: 2, Blur: 8, Color: style.RGBA(0, 0, 0, 0.27)}),
						style.Background(style.RGB(uint8(40+t*7%180), uint8(80+i*13%150), uint8(120+f*3%120))),
					)
				}))
			}
		})
	}
	return view, func() { frame.Set(frame.Peek() + 1) }
}

// stressBoxesProps is stressBoxes with a function for each property that
// changes, rather than a Dynamic of them all.
func stressBoxesProps() (func(), func()) {
	frame := NewSignal(0)
	view := func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(246, 247, 249))).Children(func() {
			for i := range 600 {
				Box().Style(style.Position(style.Absolute), style.Width(24), style.Height(24), style.Radius(6),
					style.Shadow(style.BoxShadow{Y: 2, Blur: 8, Color: style.RGBA(0, 0, 0, 0.27)}),
					style.Left(func() float32 { return 8 + float32(i%30)*29 + float32(frame.Get()%40)*0.25 }),
					style.Top(func() float32 { return 8 + float32(i/30)*31 + float32((frame.Get()+i)%20)*0.5 }),
					style.Background(func() style.Color {
						f := frame.Get()
						t := f + i
						return style.RGB(uint8(40+t*7%180), uint8(80+i*13%150), uint8(120+f*3%120))
					}))
			}
		})
	}
	return view, func() { frame.Set(frame.Peek() + 1) }
}

// stressLabels shows a grid of 15×20 labels whose numbers change every
// frame.
func stressLabels() (func(), func()) {
	frame := NewSignal(0)
	view := func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8), style.Gap(4)).Children(func() {
			for r := range 20 {
				Row().Style(style.Gap(4)).Children(func() {
					for col := range 15 {
						Text(func() string { return fmt.Sprint((frame.Get()*31 + r*15 + col) * 7919 % 100000) }).
							Style(style.Width(54), style.FontSize(13))
					}
				})
			}
		})
	}
	return view, func() { frame.Set(frame.Peek() + 1) }
}

// stressTranslatedColumn moves a column of 1000 rows, none virtualized,
// inside a box that clips it, by a translation changing every frame, as
// a scroll view of its own would.
func stressTranslatedColumn() (func(), func()) {
	frame := NewSignal(0)
	view := func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Clip)).Children(func() {
			Column().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(style.Fill), style.Y(-float32(frame.Get()%2000)*3))
			})).Children(func() {
				for i := range 1000 {
					Row().Style(style.Height(28), style.Padding(0, 12), style.Gap(8)).Children(func() {
						Textf("Row %d", i).Style(style.Grow(1))
						Text("detail").Style(style.TextColor(style.RGB(110, 110, 120)))
					})
				}
			})
		})
	}
	return view, func() { frame.Set(frame.Peek() + 1) }
}

// stressList scrolls a virtual List of 100,000 rows by 3 rows a frame.
func stressList() (func(), func()) {
	items := ints(100_000)
	var l *ListElement[int, int]
	frame := 0
	view := func() {
		l = List(items, self, func(i int, r ListRow) {
			Row().Style(style.Height(28), style.Padding(0, 12), style.Gap(8), style.Width(style.Fill)).Children(func() {
				Textf("Row %d", i).Style(style.Grow(1))
				Text("detail").Style(style.TextColor(style.RGB(110, 110, 120)))
			})
		}).RowHeight(28).Style(style.Width(style.Fill), style.Height(style.Fill))
	}
	return view, func() {
		frame++
		l.ScrollTo(frame*3%99_000, style.Start)
	}
}

// stressDashboard shows 12 cards casting shadows, each with a title, a
// number and a progress bar that change every frame.
func stressDashboard() (func(), func()) {
	frame := NewSignal(0)
	view := func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(16), style.Background(style.RGB(242, 243, 246))).Children(func() {
			for r := range 3 {
				Row().Style(style.Gap(16), style.Grow(1)).Children(func() {
					for col := range 4 {
						i := r*4 + col
						v := func() int { return (frame.Get()*(i+3) + i*17) % 1000 }
						Column().Style(style.Grow(1), style.Width(0), style.Padding(14), style.Gap(8), style.Radius(10), style.Background(style.RGB(255, 255, 255)),
							style.Shadow(style.BoxShadow{Y: 4, Blur: 16, Color: style.RGBA(0, 0, 0, 0.12)})).Children(func() {
							Textf("Metric %d", i+1).Style(style.FontSize(12), style.TextColor(style.RGB(110, 110, 120)))
							Text(func() string { n := v(); return fmt.Sprintf("%d.%d%%", n/10, n%10) }).Style(style.FontSize(28), style.FontWeight(style.Bold))
							ProgressBar(func() float64 { return float64(v()) / 1000 }).Style(style.Width(style.Fill))
							Text(func() string { n := v(); return fmt.Sprintf("%d requests, %d errors", n*13, n%7) }).Style(style.FontSize(12))
						})
					}
				})
			}
		})
	}
	return view, func() { frame.Set(frame.Peek() + 1) }
}

// stressFrames runs the frames of a stress scene, a 60th of a second
// apart.
type stressFrames struct {
	t    *Tester
	step func()
}

func newStressFrames(build func() (func(), func())) *stressFrames {
	view, step := build()
	f := &stressFrames{t: NewTester(view, stressW, stressH), step: step}
	f.t.SetScale(stressScale)
	// The first frames lay out, shape and cache what the next ones reuse.
	for range 3 {
		f.next()
	}
	return f
}

// next changes the scene's state and runs a frame of it.
func (f *stressFrames) next() *scene.Scene {
	f.step()
	f.t.Frame()
	return f.t.scene()
}

// BenchmarkStressFrame builds, lays out and paints the frames of the
// stress scenes: what a frame costs the CPU before the GPU draws it.
func BenchmarkStressFrame(b *testing.B) {
	for _, sc := range stressScenes {
		b.Run(sc.name, func(b *testing.B) {
			f := newStressFrames(sc.view)
			b.ReportAllocs()
			for b.Loop() {
				f.next()
			}
		})
	}
}

// TestStressScenes checks the stress scenes show what they are meant to,
// and change every frame.
func TestStressScenes(t *testing.T) {
	for _, sc := range stressScenes {
		t.Run(sc.name, func(t *testing.T) {
			var last *scene.Scene
			var sums []string
			f := newStressFrames(sc.view)
			for range 2 {
				last = f.next()
				if last.Width != stressW*stressScale || last.Height != stressH*stressScale {
					t.Fatalf("a scene of %d×%d", last.Width, last.Height)
				}
				sums = append(sums, fmt.Sprint(last.Ops, last.Glyphs))
			}
			if sums[0] == sums[1] {
				t.Error("two frames drew the same")
			}
			var fills, shadows, glyphs int
			for _, op := range last.Ops {
				switch op.Kind {
				case scene.OpFill:
					fills++
				case scene.OpShadow:
					shadows++
				case scene.OpGlyphs:
					glyphs += int(op.End - op.Start)
				}
			}
			t.Logf("%d ops: %d fills, %d shadows, %d glyphs", len(last.Ops), fills, shadows, glyphs)
			switch sc.name {
			case "boxes", "boxes_props":
				if fills < 600 || shadows < 600 {
					t.Errorf("%d fills, %d shadows, want 600 boxes", fills, shadows)
				}
			case "dashboard":
				if shadows < 12 {
					t.Errorf("%d shadows, want 12 cards", shadows)
				}
			case "labels":
				if glyphs < 300*3 {
					t.Errorf("%d glyphs, want 300 numbers", glyphs)
				}
			default:
				// The rows that show, about 22.
				if glyphs < 200 {
					t.Errorf("%d glyphs, want the rows that show", glyphs)
				}
			}
		})
	}
}
