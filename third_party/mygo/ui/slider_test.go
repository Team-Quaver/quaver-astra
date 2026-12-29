package ui

import (
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// along returns where value v of 0 to 100 is on a slider of box r.
func along(r Rect, v float64) float32 {
	return r.X + knobW/2 + (r.W-knobW)*float32(v/100)
}

func TestSliderAccessSetValue(t *testing.T) {
	level, quality := NewSignal(20.0), NewSignal(0.0)
	low, high := NewSignal(20.0), NewSignal(80.0)
	disabled := NewSignal(false)
	changes := 0
	tt := NewTester(func() {
		Column().Children(func() {
			SliderBase(level, 0, 100, SliderOptions{Step: 1}).Label("Level").Disabled(disabled).
				Style(style.Width(200), style.Height(20)).OnChange(func() { changes++ })
			StepSlider(quality, 0, 100, 25).Label("Quality")
			RangeSlider(low, high, 0, 100, 5).Label("Price")
		})
	}, 300, 200)
	accessOn(tt)
	set := func(name, text string) {
		t.Helper()
		n := accessNode(t, tt.accessTree(), RoleSlider, name)
		if n.Actions&platform.ActionSetValue == 0 {
			t.Errorf("%s has no set-value action", name)
		}
		tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessSetValue, Text: text})
		tt.Frame()
	}
	set("Level", "80")
	set("Level", "80.1")
	for _, text := range []string{"-1", "150", "NaN", "+Inf", "bad"} {
		set("Level", text)
	}
	if level.Peek() != 80 || changes != 1 {
		t.Errorf("level %v, %d changes, want 80 and one change", level.Peek(), changes)
	}
	set("Quality", "68")
	set("Price minimum", "41")
	set("Price maximum", "54")
	set("Price minimum", "60") // past the other knob
	if quality.Peek() != 75 || low.Peek() != 40 || high.Peek() != 55 {
		t.Errorf("quality %v, price %v to %v", quality.Peek(), low.Peek(), high.Peek())
	}
	disabled.Set(true)
	tt.Frame()
	n := accessNode(t, tt.accessTree(), RoleSlider, "Level")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessSetValue, Text: "10"})
	if n.Actions&platform.ActionSetValue != 0 || level.Peek() != 80 || changes != 1 {
		t.Error("disabled slider accepts SetValue")
	}
}

func TestStepSlider(t *testing.T) {
	v := NewSignal(20.0)
	tt := NewTester(func() {
		StepSlider(v, 0, 100, 25).Label("Quality").Style(style.Width(220))
	}, 300, 100)
	r := box(t, tt, "Quality")
	// 60% is 60, 50 nearest.
	tt.ClickAt(Point{along(r, 60), r.Y + 10})
	if v.Peek() != 50 {
		t.Fatalf("a click at 60%%: %v", v.Peek())
	}
	before := tt.Stats()
	tt.Key(0, KeyRight)
	if v.Peek() != 75 {
		t.Errorf("Right: %v", v.Peek())
	}
	// A step paints the slider: no layout.
	if d := diff(tt.Stats(), before); d.Measured != 0 || d.Bindings > 1 || d.Painted > 3 {
		t.Errorf("a step: %+v", d)
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleSlider, "Quality"); n.Now != 75 || n.Step != 25 || n.Max != 100 {
		t.Errorf("assistive technology reads %+v", n)
	}
	if tickCount(0, 100, 25) != 5 || tickCount(0, 1, 0.01) != 0 || snap(0.30000000000000004, 0, 1, 0.1) != 0.3 {
		t.Error("ticks or snapping")
	}
}

// A slider reaches a hi its steps add up to, though not in floating point:
// 3 steps of 0.1 are 0.30000000000000004.
func TestStepSliderReachesEnd(t *testing.T) {
	for _, tc := range [][3]float64{{0, 0.3, 0.1}, {0, 0.7, 0.1}, {0, 0.6, 0.2}, {0, 1.2, 0.4}, {-0.3, 0.3, 0.1}} {
		lo, hi, step := tc[0], tc[1], tc[2]
		v := NewSignal(lo)
		tt := NewTester(func() { StepSlider(v, lo, hi, step).Style(style.Width(220)) }, 300, 100)
		tt.Key(0, KeyTab)
		tt.Key(0, KeyEnd)
		if v.Peek() != hi {
			t.Errorf("End of %v: %v", tc, v.Peek())
		}
		v.Set(lo)
		for range 10 {
			tt.Key(0, KeyRight)
		}
		if v.Peek() != hi {
			t.Errorf("Right in %v: %v", tc, v.Peek())
		}
	}
	// A hi between steps stays out of reach, however close to the next.
	for _, tc := range [][4]float64{{0, 0.25, 0.1, 0.2}, {0, 0.2999999, 0.1, 0.2}, {0, 10, 4, 8}} {
		if got := snap(tc[1], tc[0], tc[1], tc[2]); got != tc[3] {
			t.Errorf("snap to the end of %v: %v", tc, got)
		}
	}
	// Nothing goes past hi.
	if got := snap(0.29999999999999, 0, 0.29999999999999, 0.1); got > 0.29999999999999 {
		t.Errorf("snap past hi: %v", got)
	}
}

func TestRangeSlider(t *testing.T) {
	low, high := NewSignal(20.0), NewSignal(80.0)
	labels := []string{"minimum", "maximum"}
	tt := NewTester(func() {
		RangeSlider(low, high, 0, 100, 10).Label("Price").Style(style.Width(220))
	}, 300, 100)
	acc := tt.accessTree()
	minimum := accessNode(t, acc, platform.RoleSlider, "Price minimum")
	maximum := accessNode(t, acc, platform.RoleSlider, "Price maximum")
	if minimum.Now != 20 || maximum.Now != 80 || minimum.Step != 10 {
		t.Fatalf("the knobs: %+v, %+v", minimum, maximum)
	}
	accessNode(t, acc, platform.RoleGroup, "Price")
	// A press on the track moves the nearest knob, which takes the focus.
	r := box(t, tt, "Price")
	tt.ClickAt(Point{along(r, 68), r.Y + 10})
	if high.Peek() != 70 || low.Peek() != 20 || focusedOf(tt, labels...) != "maximum" {
		t.Fatalf("a click at 68%%: %v to %v, focus on %q", low.Peek(), high.Peek(), focusedOf(tt, labels...))
	}
	// The keys move the knob with the focus, which Tab moves between.
	tt.Key(Shift, KeyTab)
	before := tt.Stats()
	tt.Key(0, KeyRight)
	if low.Peek() != 30 {
		t.Fatalf("Right on the low knob: %v", low.Peek())
	}
	// A step moves its knob and paints the slider: it lays out the knob
	// and what holds it, which keep their sizes, and shapes nothing.
	if d := diff(tt.Stats(), before); d.Measured > 3 || d.Shaped != 0 || d.Made != 0 || d.Bindings > 2 || d.Painted > 4 {
		t.Errorf("a step: %+v", d)
	}
	tt.Key(0, KeyEnd)
	if low.Peek() != 70 {
		t.Errorf("End stops the low knob at the high one: %v", low.Peek())
	}
	// The knob is where its value is.
	if k := box(t, tt, "minimum"); math.Abs(float64(k.X+k.W/2-along(r, 70))) > 0.5 {
		t.Errorf("the low knob at 70 is at %+v, the slider %+v", k, r)
	}
	// Dragging the high knob moves it, as far as the low one.
	tt.Drag(Point{along(r, 70), r.Y + 10}, Point{along(r, 90), r.Y + 10})
	if high.Peek() != 90 {
		t.Errorf("dragged to 90%%: %v", high.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

// Of two knobs that meet, the way the pointer drags tells which one moves,
// as the high one covers the low one.
func TestRangeSliderKnobsMet(t *testing.T) {
	for _, step := range []float64{0, 10} {
		for _, test := range []struct{ at, to, low, high float64 }{
			{100, 60, 60, 100},
			{0, 40, 0, 40},
			{50, 20, 20, 50},
			{50, 80, 50, 80},
		} {
			low, high := NewSignal(test.at), NewSignal(test.at)
			tt := NewTester(func() {
				RangeSlider(low, high, 0, 100, step).Label("Price").Style(style.Width(220))
			}, 300, 100)
			r := box(t, tt, "Price")
			y := r.Y + 10
			tt.Press(Point{along(r, test.at), y}, 0)
			if low.Peek() != test.at || high.Peek() != test.at {
				t.Errorf("step %v, pressed at %v: %v to %v", step, test.at, low.Peek(), high.Peek())
			}
			tt.MoveTo(Point{along(r, (test.at+test.to)/2), y})
			tt.MoveTo(Point{along(r, test.to), y})
			tt.Release(Point{along(r, test.to), y})
			if math.Abs(low.Peek()-test.low) > 1e-3 || math.Abs(high.Peek()-test.high) > 1e-3 {
				t.Errorf("step %v, dragged from %v to %v: %v to %v, want %v to %v", step, test.at, test.to, low.Peek(), high.Peek(), test.low, test.high)
			}
		}
	}
}

func TestSpinner(t *testing.T) {
	red := style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Row().Style(style.Gap(20), style.Padding(10)).Children(func() {
			Spinner().Label("Loading")
			Spinner().Label("Red").Style(style.TextColor(red))
		})
	}, 200, 100)
	if n := accessNode(t, tt.accessTree(), platform.RoleProgress, "Loading"); n.Now >= n.Min {
		t.Errorf("the spinner is not of unknown length: %+v", n)
	}
	img := tt.Image()
	// How much redder than green the spinner's reddest pixel is.
	redness := func(name string) int {
		r := box(t, tt, name)
		most := 0
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				px := img.RGBAAt(x, y)
				most = max(most, int(px.R)-int(px.G))
			}
		}
		return most
	}
	if r := redness("Loading"); r > 20 {
		t.Errorf("the spinner is not gray: %d redder than green", r)
	}
	if r := redness("Red"); r < 60 {
		t.Errorf("the spinner whose text is red is not: %d redder than green", r)
	}
	// It turns a spoke on every twelfth of 0.9 s, painting itself and its
	// ancestors, running no binding and laying out nothing.
	hash := func() uint64 {
		h := fnv.New64a()
		h.Write(tt.Image().Pix)
		return h.Sum64()
	}
	at := hash()
	before := tt.Stats()
	tt.Advance(75 * time.Millisecond)
	d := diff(tt.Stats(), before)
	if d.Bindings != 0 || d.Measured != 0 || d.Painted == 0 || d.Painted > 6 {
		t.Errorf("a spoke: %+v", d)
	}
	if hash() == at {
		t.Error("75 ms later, the spinner shows the same")
	}
	// Turning on while the desktop asks for less motion, as the system's
	// spinners do.
	tt.SetReduceMotion(true)
	at = hash()
	tt.Advance(75 * time.Millisecond)
	if hash() == at {
		t.Error("with less motion, the spinner stopped")
	}
}

// OnPress tells a slider's press begin, before the value under it is set,
// and end, as a scrubber holds its media still while the pointer holds it.
func TestSliderOnPress(t *testing.T) {
	v := NewSignal(0.0)
	var heard []string
	tt := NewTester(func() {
		Slider(v, 0, 100).Label("Volume").Style(style.Width(200)).OnPress(func(down bool) {
			heard = append(heard, fmt.Sprintf("%v at %v", down, v.Peek()))
		})
	}, 300, 100)
	r := box(t, tt, "Volume")
	y := r.Y + r.H/2
	tt.Press(Point{along(r, 25), y}, 0)
	tt.MoveTo(Point{along(r, 50), y})
	tt.Release(Point{along(r, 50), y})
	if want := []string{"true at 0", "false at 50"}; !slices.Equal(heard, want) {
		t.Errorf("heard %q, want %q", heard, want)
	}
	// The keys set the value without a press.
	heard = nil
	tt.Key(0, KeyRight)
	if len(heard) != 0 || v.Peek() != 55 {
		t.Errorf("Right: heard %q, value %v", heard, v.Peek())
	}
}

// A progress bar of a negative value slides a segment across, painting
// itself again at the display's rate without running a binding or
// laying anything out, from the right right to left; assistive
// technology sees it of unknown length.
func TestProgressBarIndeterminate(t *testing.T) {
	value := NewSignal(-1.0)
	rtl := NewSignal(false)
	tt := NewTester(func() {
		Dynamic(func() {
			dir := LeftToRight
			if rtl.Get() {
				dir = RightToLeft
			}
			Box().Direction(dir).Style(style.Padding(10), style.Background(style.RGB(255, 255, 255))).Children(func() {
				ProgressBar(value).Label("Connecting").Style(style.Width(200), style.Height(10))
			})
		})
	}, 220, 30)
	if n := accessNode(t, tt.accessTree(), platform.RoleProgress, "Connecting"); n.Now >= n.Min {
		t.Errorf("the bar is not of unknown length: %+v", n)
	}
	// segment returns the first and last columns the accent covers, along
	// the bar's middle.
	segment := func() (int, int) {
		img := tt.Image()
		first, last := -1, -1
		for x := 10; x < 210; x++ {
			if c := img.RGBAAt(x, 15); int(c.B) > int(c.R)+60 {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
		return first, last
	}
	// to brings the clock to ms into the segment's 1.4 s crossing.
	to := func(ms int64) {
		tt.Advance(time.Duration((ms-tt.now.UnixMilli()%1400+1400)%1400) * time.Millisecond)
	}
	to(300)
	_, a := segment()
	before := tt.Stats()
	tt.Advance(100 * time.Millisecond)
	d := diff(tt.Stats(), before)
	if d.Bindings != 0 || d.Measured != 0 || d.Painted == 0 {
		t.Errorf("sliding: %+v", d)
	}
	_, b := segment()
	if a < 0 || b <= a {
		t.Errorf("left to right, the segment's end went from column %d to %d", a, b)
	}
	if !tt.FrameRequested() {
		t.Error("the bar asks for no more frames")
	}
	rtl.Set(true)
	to(300)
	a, _ = segment()
	tt.Advance(100 * time.Millisecond)
	b, _ = segment()
	if a < 0 || b >= a {
		t.Errorf("right to left, the segment's start went from column %d to %d", a, b)
	}
	// A value of 0 or more stops it.
	value.Set(0.5)
	tt.Frame()
	if tt.FrameRequested() {
		t.Error("a bar of known value asks for frames")
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleProgress, "Connecting"); n.Now != 0.5 {
		t.Errorf("value %v, want 0.5", n.Now)
	}
}
