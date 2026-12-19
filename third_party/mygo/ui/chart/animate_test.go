package chart

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// animatedPlot is a plot of a scale that AnimateLinear moves from 0–100
// to 0–hi: its left axis, a grid line at each tick, and a bar up to 50,
// which say how often they were made and drawn.
type animatedPlot struct {
	hi                  *ui.Signal[float64]
	builds, draws, axes int
}

var gridRed = style.RGB(255, 0, 0)

func (a *animatedPlot) view(o ...ui.TesterOptions) *ui.Tester {
	view := func() {
		a.hi = ui.NewSignal(100.0)
		y := AnimateLinear(func() Linear { return NewLinear(0, a.hi.Get()) },
			ui.Animation{Duration: 100 * time.Millisecond, Ease: ui.Linear})
		Plot(Axes{
			Ticks: func(side Side) []Tick {
				if side == Left {
					a.axes++
					return y.Ticks(2)
				}
				return nil
			},
			Gap: 4,
		}, func(area ui.Element) {
			a.builds++
			area.Label("area").Draw(func(p *ui.Painter, r ui.Rect) {
				a.draws++
				for _, tick := range y.Ticks(2) {
					p.Line(r.X, Y(r, tick.At), r.X+r.W, Y(r, tick.At), 1, gridRed)
				}
			})
			ui.Box().Label("bar").Style(style.Dynamic(func() style.Attr {
				return RectStyle(Span{0.4, 0.6}, y.Get().Span(0, 50))
			}))
		}).Style(style.Width(300), style.Height(200))
	}
	if len(o) > 0 {
		return ui.NewTesterWith(view, 300, 200, o[0])
	}
	return ui.NewTester(view, 300, 200)
}

// at returns where up the area a tick's label and the bar's top are,
// as fractions of its height.
func at(t *testing.T, tt *ui.Tester, label string) (tick, bar float32) {
	t.Helper()
	area, _ := tt.Find("area")
	tick = -1
	if r, ok := tt.Find(label); ok {
		tick = (area.Y + area.H - (r.Y + r.H/2)) / area.H
	}
	b, _ := tt.Find("bar")
	return tick, (area.Y + area.H - b.Y) / area.H
}

func near(a, b float32) bool { return a-b < 0.02 && b-a < 0.02 }

// redRow tells whether the grid line at a fraction up the area is drawn.
func redRow(tt *ui.Tester, f float32) bool {
	area, _ := tt.Find("area")
	img := tt.Image()
	y := int(area.Y + area.H*(1-f))
	for dy := -1; dy <= 1; dy++ {
		c := img.RGBAAt(int(area.X+area.W/4), y+dy)
		if (c == color.RGBA{255, 0, 0, 255}) {
			return true
		}
	}
	return false
}

// A scale AnimateLinear moves slides its ticks, grid lines and marks to
// their new places frame by frame, while the plot's area and its marks
// stay as they were made.
func TestAnimateLinearSlidesTicksAndMarks(t *testing.T) {
	var a animatedPlot
	tt := a.view()
	if tick, bar := at(t, tt, "100"); !near(tick, 1) || !near(bar, 0.5) {
		t.Fatalf("at first, 100 is %v up and the bar %v", tick, bar)
	}
	if !redRow(tt, 0.5) {
		t.Fatal("no grid line at 50")
	}
	builds, axes := a.builds, a.axes

	// A Tester's frames come 16 ms apart: the first frame after the
	// change is 16 ms into the animation, the domain 0–116.
	a.hi.Set(200)
	tt.Frame()
	if tick, bar := at(t, tt, "100"); !near(tick, 100./116) || !near(bar, 50./116) {
		t.Errorf("as the scale starts to move, 100 is %v up and the bar %v", tick, bar)
	}
	tt.Advance(18 * time.Millisecond)
	// Half way, the domain is 0–150.
	if tick, bar := at(t, tt, "100"); !near(tick, 2./3) || !near(bar, 1./3) {
		t.Errorf("half way, 100 is %v up and the bar %v", tick, bar)
	}
	if !redRow(tt, 2./3) || redRow(tt, 0.5) {
		t.Error("half way, the grid line of 100 is not two thirds up")
	}
	if _, ok := tt.Find("200"); ok {
		t.Error("200 shows before the scale reaches it")
	}
	tt.Advance(50 * time.Millisecond)
	if tick, bar := at(t, tt, "100"); !near(tick, 0.5) || !near(bar, 0.25) {
		t.Errorf("once there, 100 is %v up and the bar %v", tick, bar)
	}
	if tick, _ := at(t, tt, "200"); !near(tick, 1) {
		t.Errorf("once there, 200 is %v up", tick)
	}
	if !redRow(tt, 0.5) || !redRow(tt, 1) && !redRow(tt, 0.995) {
		t.Error("once there, the grid lines are not at 100 and 200")
	}
	if a.builds != builds {
		t.Errorf("the area was made %d times again", a.builds-builds)
	}
	if a.axes == axes {
		t.Error("the axis did not follow the scale")
	}

	// Settled, nothing moves nor draws again.
	draws, axes := a.draws, a.axes
	tt.Advance(time.Second)
	if a.draws != draws || a.axes != axes {
		t.Errorf("settled, the area drew %d times and the axis ran %d", a.draws-draws, a.axes-axes)
	}
}

// A new domain on the way to another sets off from where the scale is.
func TestAnimateLinearRetargetsFromWhereItIs(t *testing.T) {
	var a animatedPlot
	tt := a.view()
	a.hi.Set(200)
	tt.Frame()
	tt.Advance(18 * time.Millisecond) // half way: 0–150
	a.hi.Set(50)
	tt.Frame() // 16 ms from 150 to 50: 0–134
	if _, bar := at(t, tt, "100"); !near(bar, 50./134) {
		t.Errorf("turning back, the bar jumped to %v", bar)
	}
	tt.Advance(18 * time.Millisecond) // half way from 150 to 50: 0–100
	if _, bar := at(t, tt, "50"); !near(bar, 0.5) {
		t.Errorf("half way back, the bar is %v up", bar)
	}
	tt.Advance(50 * time.Millisecond)
	if tick, bar := at(t, tt, "40"); !near(tick, 0.8) || !near(bar, 1) {
		t.Errorf("back at 0–50, 40 is %v up and the bar %v", tick, bar)
	}
}

// While the desktop asks for less motion, the scale changes at once.
func TestAnimateLinearWithLessMotion(t *testing.T) {
	var a animatedPlot
	tt := a.view(ui.TesterOptions{ReduceMotion: true})
	a.hi.Set(200)
	tt.Frame()
	if tick, bar := at(t, tt, "100"); !near(tick, 0.5) || !near(bar, 0.25) {
		t.Errorf("100 is %v up and the bar %v", tick, bar)
	}
}

// Axes.Ticks makes again only the axes whose ticks changed.
func TestAxesTicksMakesOnlyWhatChanged(t *testing.T) {
	var left, bottom *ui.Signal[[]Tick]
	labels := map[Side]int{}
	tt := ui.NewTester(func() {
		left = ui.NewSignalFunc(NewLinear(0, 10).Ticks(2), nil)
		bottom = ui.NewSignalFunc(NewBand("a", "b").Ticks(), nil)
		Plot(Axes{
			Ticks: func(side Side) []Tick {
				switch side {
				case Left:
					return left.Get()
				case Bottom:
					return bottom.Get()
				}
				return nil
			},
			Label: func(side Side, t Tick) {
				labels[side]++
				ui.Text(t.Label).Style(style.NoWrap(true))
			},
			Gap: 6,
		}, func(area ui.Element) { area.Label("area") }).Style(style.Width(300), style.Height(200))
	}, 300, 200)
	if labels[Left] != 3 || labels[Bottom] != 2 || labels[Top]+labels[Right] != 0 {
		t.Fatalf("labels made: %v", labels)
	}
	area, _ := tt.Find("area")
	a, _ := tt.Find("a")
	if a.Y < area.Y+area.H+6-0.5 {
		t.Errorf("the bottom axis is at %v, the area ends at %v", a.Y, area.Y+area.H)
	}
	ten, _ := tt.Find("10")
	if ten.X+ten.W > area.X-6+0.5 {
		t.Errorf("the left axis ends at %v, the area starts at %v", ten.X+ten.W, area.X)
	}

	// The same ticks again change nothing.
	left.Set(NewLinear(0, 10).Ticks(2))
	tt.Frame()
	if labels[Left] != 3 {
		t.Errorf("the same ticks made the left axis again: %v", labels)
	}
	left.Set(NewLinear(0, 20).Ticks(2))
	tt.Frame()
	if labels[Left] != 6 || labels[Bottom] != 2 || !tt.HasText("20") {
		t.Errorf("new ticks on the left: %v", labels)
	}
	// An axis whose ticks go takes no room.
	bottom.Set(nil)
	tt.Frame()
	if _, ok := tt.Find("a"); ok {
		t.Error("the bottom axis stays")
	}
	if area2, _ := tt.Find("area"); area2.H < 200-1 {
		t.Errorf("without its bottom axis, the area is %v high", area2.H)
	}
}

// Peek and PeekTicks read the scale as it is without subscribing, as a
// Draw function must; Get and Ticks follow it.
func TestAnimateLinearPeek(t *testing.T) {
	hi := ui.NewSignal(100.0)
	var y *AnimatedLinear
	runs := 0
	tt := ui.NewTester(func() {
		y = AnimateLinear(func() Linear { return NewLinear(0, hi.Get()) }, ui.Animation{Duration: 100 * time.Millisecond, Ease: ui.Linear})
		ui.Effect(func() {
			y.Peek()
			y.PeekTicks(4)
			runs++
		})
	}, 100, 100)
	hi.Set(200)
	tt.Frame()
	tt.Advance(18 * time.Millisecond)
	peek, get := y.Peek(), ui.Untrack(y.Get)
	if peek.Lo != get.Lo || peek.Hi != get.Hi || peek.Hi <= 100 || peek.Hi >= 200 {
		t.Errorf("on the way, Peek is %v–%v and Get %v–%v", peek.Lo, peek.Hi, get.Lo, get.Hi)
	}
	if len(y.PeekTicks(4)) == 0 {
		t.Error("no ticks")
	}
	if runs != 1 {
		t.Errorf("an effect peeking ran %d times as the scale moved", runs)
	}
}
