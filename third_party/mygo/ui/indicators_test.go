package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestBreadcrumbs(t *testing.T) {
	path := NewSignalFunc([]string{"Macintosh HD", "Users", "ada", "Documents"}, slices.Equal)
	chosen := -1
	tt := NewTester(func() {
		Breadcrumbs(path, func(i int) {
			chosen = i
			path.Set(path.Peek()[:i+1])
		}).Label("Path")
	}, 500, 100)
	tt.Click("Users")
	if chosen != 1 || tt.HasText("ada") || !tt.HasText("Users") {
		t.Fatalf("a click: chose %d, shows %q", chosen, tt.Texts())
	}
	acc := tt.accessTree()
	accessNode(t, acc, platform.RoleNavigation, "Path")
	accessNode(t, acc, platform.RoleLink, "Macintosh HD")
	if n := accessNode(t, acc, platform.RoleText, "Users"); n.Current != platform.CurrentPage {
		t.Errorf("the last item: %+v", n)
	}
	// Enter on a link chooses it.
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnter)
	if chosen != 0 {
		t.Errorf("Enter chose %d", chosen)
	}
}

func TestStepper(t *testing.T) {
	v := NewSignal(1.0)
	tt := NewTester(func() {
		Row().Children(func() {
			Textf("%v", v)
			Stepper(v, 0, 3, 1).Label("Copies")
		})
	}, 300, 100)
	tt.Click("Increment")
	tt.Click("Increment")
	tt.Click("Increment")
	if v.Peek() != 3 || !tt.HasText("3") {
		t.Fatalf("up thrice: %v", v.Peek())
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyHome)
	if v.Peek() != 0 {
		t.Fatalf("Down then Home: %v", v.Peek())
	}
	tt.Click("Decrement")
	if v.Peek() != 0 {
		t.Errorf("below lo: %v", v.Peek())
	}
	tt.Key(0, KeyEnd)
	if n := accessNode(t, tt.accessTree(), platform.RoleStepper, "Copies"); n.Now != 3 || n.Max != 3 {
		t.Errorf("for assistive technology: %+v", n)
	}
}

// TestStepperRepeats steps again and again while an arrow is held, after a
// pause, and stops as it is let go; assistive technology's press steps once.
func TestStepperRepeats(t *testing.T) {
	v := NewSignal(0.0)
	tt := NewTester(func() { Stepper(v, 0, 100, 1).Label("Copies") }, 300, 100)
	r, _ := tt.Find("Increment")
	tt.PressButton(r.Center(), 0, 1)
	if v.Peek() != 1 {
		t.Fatalf("pressed: %v", v.Peek())
	}
	tt.Advance(300 * time.Millisecond)
	if v.Peek() != 1 {
		t.Fatalf("before the pause ends: %v", v.Peek())
	}
	tt.Advance(100 * time.Millisecond) // 432 ms in: a step at 400
	for range 3 {
		tt.Advance(80 * time.Millisecond) // and one every 80 ms
	}
	if v.Peek() != 6 {
		t.Fatalf("held: %v", v.Peek())
	}
	tt.ReleaseButton(r.Center(), 0)
	held := v.Peek()
	tt.Advance(time.Second)
	if v.Peek() != held {
		t.Errorf("let go at %v, then %v", held, v.Peek())
	}
	if tt.FrameRequested() {
		t.Error("frames are asked for once let go")
	}
	tt.e.accessAction(platform.SurfaceEvent{Kind: platform.AccessAction, ID: uint64(tt.find("Increment")), Action: platform.AccessPress})
	tt.Frame()
	if v.Peek() != held+1 {
		t.Errorf("assistive technology's press: %v, after %v", v.Peek(), held)
	}
}

func TestMeterAndRating(t *testing.T) {
	used := NewSignal(50.0)
	stars := NewSignal(2)
	tt := NewTester(func() {
		Column().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
			Meter(used, 0, 100, &MeterLevels{Warning: 80, Critical: 95}).Label("Disk").Style(style.Width(200))
			Rating(stars, 5).Label("Stars")
		})
	}, 300, 100)
	if c := (&MeterLevels{Warning: 80, Critical: 95}).color(90); c != style.Palette.Warning {
		t.Errorf("90 of 100: %v", c)
	}
	if c := (&MeterLevels{Warning: 20, Critical: 5}).color(3); c != style.Palette.Danger {
		t.Errorf("a battery at 3: %v", c)
	}
	// The stars' masks, kept for the first frame alone, are drawn again
	// in the next it paints, kept then.
	used.Set(60)
	tt.Frame()
	before := tt.Stats()
	used.Set(90)
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Measured != 0 || d.Painted > 3 {
		t.Errorf("the meter's value: %+v", d)
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleMeter, "Disk"); n.Now != 90 {
		t.Errorf("the meter: %+v", n)
	}
	r := box(t, tt, "Stars")
	star := func(i int) Point { return Point{r.X + r.H*(float32(i)+0.5) + 2*float32(i), r.Y + r.H/2} }
	tt.ClickAt(star(3))
	if stars.Peek() != 4 {
		t.Fatalf("the fourth star: %d", stars.Peek())
	}
	tt.ClickAt(star(3))
	if stars.Peek() != 0 {
		t.Fatalf("the star set again: %d", stars.Peek())
	}
	tt.Key(0, KeyRight)
	tt.Key(0, KeyEnd)
	if stars.Peek() != 5 {
		t.Fatalf("Right, End: %d", stars.Peek())
	}
	// Hovering a star paints the stars whose look changes.
	before = tt.Stats()
	tt.MoveTo(star(1))
	if d := diff(tt.Stats(), before); d.Measured != 0 || d.Painted > 8 {
		t.Errorf("hover: %+v", d)
	}
}

func TestAvatar(t *testing.T) {
	tt := NewTester(func() {
		Row().Children(func() {
			Avatar("Ada Lovelace", nil)
			Avatar("grace", nil)
		})
	}, 300, 100)
	if !tt.HasText("AL") || !tt.HasText("G") {
		t.Errorf("initials: %q", tt.Texts())
	}
	accessNode(t, tt.accessTree(), platform.RoleImage, "Ada Lovelace")
	if initials("  ") != "" || initials("Jean-Luc Picard") != "JP" {
		t.Error("initials")
	}
}
