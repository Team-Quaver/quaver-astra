package ui

import (
	"hash/fnv"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// sameColor reports whether the pixel at x, y of tt's image is c, within
// a step of each channel.
func sameColor(tt *Tester, x, y float32, c style.Color) bool {
	px := tt.Image().RGBAAt(int(x), int(y))
	c = tt.e.themeOf(tt.e.root).Resolve(c)
	d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	return d(px.R, c.R) <= 2 && d(px.G, c.G) <= 2 && d(px.B, c.B) <= 2
}

// fillSpan returns the first and last columns of the element labeled s,
// along its middle, painted c.
func fillSpan(t *testing.T, tt *Tester, s string, c style.Color) (int, int) {
	t.Helper()
	r := box(t, tt, s)
	first, last := -1, -1
	for x := int(r.X); x < int(r.X+r.W); x++ {
		if sameColor(tt, float32(x)+0.5, r.Y+r.H/2, c) {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	return first - int(r.X), last - int(r.X)
}

// TestAvatarImageFillsOverriddenSize: an avatar's picture fills the size
// the app gives it.
func TestAvatarImageFillsOverriddenSize(t *testing.T) {
	bmp := NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	tt := NewTester(func() {
		Avatar("Ada Lovelace", bmp).Style(style.Width(64), style.Height(64), style.Radius(32))
	}, 200, 100)
	a := tt.find("Ada Lovelace")
	n := tt.e.n(a)
	if n.w != 64 || n.h != 64 {
		t.Fatalf("the avatar is %vx%v", n.w, n.h)
	}
	img := tt.e.n(n.first)
	if img == nil || img.w != 64 || img.h != 64 {
		t.Fatalf("its picture is %+v, want 64x64", img)
	}
}

// TestInitials: an avatar shows the first letters of the first and last
// words of a name, in the hue of the name's FNV-1a hash.
func TestInitials(t *testing.T) {
	for name, want := range map[string]string{
		"Ada Lovelace":          "AL",
		"grace":                 "G",
		"  jean-luc  picard ":   "JP",
		"Grace Brewster Hopper": "GH",
		"李 小龙":                  "李小",
		"--":                    "",
		"":                      "",
		"élodie 2nd":            "É2",
		"o'brien":               "OB",
		"Ada\tLovelace\nByron ": "AB",
	} {
		if got := initials(name); got != want {
			t.Errorf("initials(%q) = %q, want %q", name, got, want)
		}
	}
	h := fnv.New32a()
	h.Write([]byte("Ada Lovelace"))
	want := hslColor(float64(h.Sum32()%360), 0.45, 0.55)
	tt := NewTester(func() { Avatar("Ada Lovelace", nil) }, 100, 100)
	if got := tt.e.style(tt.find("Ada Lovelace")).Background; got != want {
		t.Errorf("the avatar's color is %v, want %v", got, want)
	}
}

// TestMeter: a meter fills in the theme's Success, Warning or Danger by
// its levels, low values the bad ones when Critical is below Warning, and
// assistive technology reads its range.
func TestMeter(t *testing.T) {
	levels := &MeterLevels{Warning: 70, Critical: 90}
	battery := &MeterLevels{Warning: 20, Critical: 10}
	tt := NewTester(func() {
		Column().Style(style.Gap(10), style.Padding(10), style.Align(style.Start)).Children(func() {
			Meter(50.0, 0, 100, levels).Style(style.Width(100)).Label("Fine")
			Meter(80.0, 0, 100, levels).Style(style.Width(100)).Label("Warning")
			Meter(95.0, 0, 100, levels).Style(style.Width(100)).Label("Critical")
			Meter(15.0, 0, 100, battery).Style(style.Width(100)).Label("Battery")
		})
	}, 200, 200)
	for _, want := range []struct {
		name  string
		color style.Color
	}{{"Fine", style.Palette.Success}, {"Warning", style.Palette.Warning}, {"Critical", style.Palette.Danger}, {"Battery", style.Palette.Warning}} {
		n := accessNode(t, tt.accessTree(), platform.RoleMeter, want.name)
		if n.Min != 0 || n.Max != 100 {
			t.Errorf("%s: %+v", want.name, n)
		}
		r := box(t, tt, want.name)
		if !sameColor(tt, r.X+5, r.Y+r.H/2, want.color) {
			t.Errorf("%s is %v, not %v", want.name, tt.Image().RGBAAt(int(r.X+5), int(r.Y+r.H/2)), want.color)
		}
	}
}

// TestMeterColors: a meter fills in the colors its levels give, the
// theme's for those they leave out, over a track the app can color.
func TestMeterColors(t *testing.T) {
	gray, amber, brand, track := style.RGB(140, 140, 140), style.RGB(230, 160, 20), style.RGB(20, 90, 200), style.RGB(230, 230, 236)
	storage := &MeterLevels{Warning: 80, Critical: 95, NormalColor: gray, WarningColor: amber}
	quota := &MeterLevels{NormalColor: brand}
	tt := NewTester(func() {
		Column().Style(style.Gap(10), style.Padding(10), style.Align(style.Start)).Children(func() {
			for i, v := range []float64{50, 85, 97} {
				Meter(v, 0, 100, storage).Style(style.Width(100)).Label([]string{"Fine", "Warning", "Critical"}[i])
			}
			Meter(30.0, 0, 100, quota).Style(style.Width(100), style.Background(track)).Label("Quota")
		})
	}, 200, 200)
	for _, want := range []struct {
		name  string
		color style.Color
		w     int
	}{{"Fine", gray, 50}, {"Warning", amber, 85}, {"Critical", style.Palette.Danger, 97}, {"Quota", brand, 30}} {
		// The fill's ends are rounded: along the middle it covers from
		// the start to its width, the edge pixels blended.
		if first, last := fillSpan(t, tt, want.name, want.color); first > 1 || last < want.w-3 || last > want.w {
			t.Errorf("%s fills %d to %d in %v, want 0 to %d", want.name, first, last, want.color, want.w)
		}
	}
	if _, last := fillSpan(t, tt, "Quota", track); last != 99 {
		t.Errorf("the quota's track ends at %d", last)
	}
	// A battery's, low values the bad ones, in the app's colors.
	battery := &MeterLevels{Warning: 20, Critical: 10, CriticalColor: amber}
	level := NewSignal(5.0)
	tt = NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			Meter(level, 0, 100, battery).Style(style.Width(100)).Label("Battery")
		})
	}, 200, 100)
	if first, last := fillSpan(t, tt, "Battery", amber); first > 1 || last > 5 {
		t.Errorf("an empty battery fills %d to %d", first, last)
	}
	level.Set(60)
	tt.Frame()
	if first, last := fillSpan(t, tt, "Battery", style.Palette.Success); first > 1 || last < 57 || last > 60 {
		t.Errorf("a charged battery fills %d to %d", first, last)
	}
}

// TestProgressColor: a progress bar fills in the color its TextColor
// gives, as a quota in a product's own color, over the track its
// Background gives; of unknown length it slides by the clock, and right
// to left it fills from the right.
func TestProgressColor(t *testing.T) {
	brand, track := style.RGB(20, 90, 200), style.RGB(230, 230, 236)
	value := NewSignal(0.25)
	rtl := NewSignal(false)
	tt := NewTester(func() {
		Dynamic(func() {
			dir := LeftToRight
			if rtl.Get() {
				dir = RightToLeft
			}
			Column().Direction(dir).Style(style.Align(style.Start)).Children(func() {
				ProgressBar(value).Style(style.Width(200), style.Height(10), style.TextColor(brand), style.Background(track)).Label("Storage")
			})
		})
	}, 200, 100)
	if first, last := fillSpan(t, tt, "Storage", brand); first > 1 || last < 47 || last > 49 {
		t.Errorf("a quarter fills %d to %d in its color", first, last)
	}
	if first, _ := fillSpan(t, tt, "Storage", style.Palette.Accent); first >= 0 {
		t.Errorf("the accent fills from %d", first)
	}
	if _, last := fillSpan(t, tt, "Storage", track); last != 199 {
		t.Errorf("the track ends at %d", last)
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleProgress, "Storage"); n.Now != 0.25 {
		t.Errorf("it reads %+v", n)
	}
	// Of unknown length, a segment 0.3 of the bar long slides in its
	// color, 1.4 s from one end to the other.
	tt.Advance(time.Duration(1400+500-tt.now.UnixMilli()%1400) * time.Millisecond)
	value.Set(-1)
	tt.Frame()
	first, last := fillSpan(t, tt, "Storage", brand)
	if w := last - first; first < 0 || w < 56 || w > 60 {
		t.Fatalf("of unknown length, it slides %d to %d in its color", first, last)
	}
	tt.Advance(350 * time.Millisecond)
	if moved, _ := fillSpan(t, tt, "Storage", brand); moved-first < 60 || moved-first > 70 {
		t.Errorf("a quarter of its time on, it moved from %d to %d, want 65 DIPs on", first, moved)
	}
	value.Set(0.25)
	rtl.Set(true)
	tt.Frame()
	if first, last := fillSpan(t, tt, "Storage", brand); first < 150 || first > 152 || last != 199 && last != 198 {
		t.Errorf("right to left, a quarter fills %d to %d", first, last)
	}
}

// TestRating: a click on a star sets the rating, a click on the star set
// clears it; the arrows and End change it; assistive technology reads a
// slider to max it can increment.
func TestRating(t *testing.T) {
	stars := NewSignal(0)
	changes := 0
	tt := NewTester(func() {
		Rating(stars, 5).Label("Rating")
		Watch(stars.Get, func(int, int) { changes++ })
	}, 300, 100)
	changes = 0
	r := box(t, tt, "Rating")
	star := func(i int) Point { return Point{r.X + r.H*(float32(i)+0.5) + 2*float32(i), r.Y + r.H/2} }
	tt.ClickAt(star(2))
	if stars.Peek() != 3 || changes != 1 {
		t.Fatalf("a click on the third star: %d (%d changes)", stars.Peek(), changes)
	}
	tt.ClickAt(star(2))
	if stars.Peek() != 0 {
		t.Fatalf("a second click: %d", stars.Peek())
	}
	tt.Key(0, KeyRight)
	tt.Key(0, KeyRight)
	if stars.Peek() != 2 {
		t.Fatalf("Right twice: %d", stars.Peek())
	}
	tt.Key(0, KeyEnd)
	if n := accessNode(t, tt.accessTree(), platform.RoleSlider, "Rating"); stars.Peek() != 5 || n.Now != 5 || n.Max != 5 || n.Actions&platform.ActionIncrement == 0 {
		t.Errorf("End: %d, %+v", stars.Peek(), n)
	}
}

// TestSliderReleaseBeforeFrame: a slider let go of before a frame keeps
// the value where it was let go, the pointer moving on after it.
func TestSliderReleaseBeforeFrame(t *testing.T) {
	v := NewSignal(0.0)
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Slider(v, 0, 100).Style(style.Width(220)).Label("Volume")
		})
	}, 300, 100)
	r := box(t, tt, "Volume")
	// Where a press sets f of the range: the track's ends are found by
	// pressing them.
	tt.Click("Volume")
	ends := func(x float32) float64 {
		tt.ClickAt(Point{x, r.Y + r.H/2})
		return v.Peek()
	}
	lo, hi := r.X, r.X+r.W-1
	for ends(lo) > 0 {
		lo++
	}
	for ends(hi) < 100 {
		hi--
	}
	at := func(f float32) float32 { return lo + (hi-lo)*f }
	v.Set(0)
	tt.Frame()
	y := float64(r.Y + r.H/2)
	tt.Press(Point{at(0), float32(y)}, 0)
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(at(0.5)), Y: y})
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(at(0.8)), Y: y})
	tt.Frame()
	if got := v.Peek(); got < 49 || got > 51 {
		t.Errorf("let go at 50%% before a frame, then moved on: %v", got)
	}
}
