package ui

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

var (
	gRed   = style.RGB(255, 0, 0)
	gGreen = style.RGB(0, 255, 0)
	gBlue  = style.RGB(0, 0, 255)
	gWhite = style.RGB(255, 255, 255)
)

// rgba returns pixel (x, y) of img.
func rgba(img *image.RGBA, x, y int) [4]uint8 {
	p := img.Pix[img.PixOffset(x, y):][:4]
	return [4]uint8{p[0], p[1], p[2], p[3]}
}

func nearRGBA8(a, b [4]uint8, tol int) bool {
	for i := range a {
		if d := int(a[i]) - int(b[i]); d > tol || d < -tol {
			return false
		}
	}
	return true
}

func whitePx(c color.RGBA) bool { return c.R > 250 && c.G > 250 && c.B > 250 }
func redPx(c color.RGBA) bool   { return c.R > 200 && c.G < 40 && c.B < 40 }

// sized returns a box of w×h DIPs with the look st.
func sized(w, h float32, st style.Attr) Element {
	st = style.Of(st, style.Width(w), style.Height(h))
	return Box().Style(st)
}

// A conic gradient fills the element around its middle, from its angle
// clockwise, as CSS's conic-gradient().
func TestConicGradient(t *testing.T) {
	stops := []GradientStop{{gRed, 0}, {gGreen, 0.25}, {gBlue, 0.5}, {gRed, 1}}
	for _, c := range []struct {
		g    ConicGradient
		x, y int
		want [4]uint8
	}{
		{ConicGradient{Stops: stops}, 90, 50, [4]uint8{0, 255, 0, 255}},            // right: a quarter
		{ConicGradient{Stops: stops}, 50, 90, [4]uint8{0, 0, 255, 255}},            // down: half
		{ConicGradient{Stops: stops, Angle: 90}, 50, 90, [4]uint8{0, 255, 0, 255}}, // from the right
		{ConicGradient{Stops: stops, Center: Point{0.1, 0.5}}, 90, 52, [4]uint8{0, 255, 0, 255}},
	} {
		g := c.g
		tt := NewTester(func() { sized(100, 100, GradientFill(&g)) }, 100, 100)
		if got := rgba(tt.Image(), c.x, c.y); !nearRGBA8(got, c.want, 8) {
			t.Errorf("%+v at (%d, %d) = %v, want %v", g, c.x, c.y, got, c.want)
		}
	}
}

// A radial gradient spreads its stops from its center, the middle unless
// set, to its radius, in DIPs, or to the farthest corner without one, as
// CSS's radial-gradient(): its first color at the center, its last past
// the radius.
func TestRadialGradient(t *testing.T) {
	stops := []GradientStop{{gRed, 0}, {gBlue, 1}}
	mid := [4]uint8{128, 0, 127, 255}
	for _, c := range []struct {
		g    RadialGradient
		x, y int
		want [4]uint8
	}{
		{RadialGradient{Stops: stops, Radius: 40}, 50, 50, [4]uint8{255, 0, 0, 255}}, // the center
		{RadialGradient{Stops: stops, Radius: 40}, 70, 50, mid},                      // halfway out
		{RadialGradient{Stops: stops, Radius: 40}, 50, 30, mid},                      // as far up
		{RadialGradient{Stops: stops, Radius: 40}, 95, 50, [4]uint8{0, 0, 255, 255}}, // past the radius
		{RadialGradient{Stops: stops, Radius: 40}, 5, 95, [4]uint8{0, 0, 255, 255}},
		// The farthest corner, 50√2 away.
		{RadialGradient{Stops: stops}, 85, 50, mid},
		{RadialGradient{Stops: stops}, 99, 99, [4]uint8{3, 0, 252, 255}},
		// Off center: the farthest corners are on the right, √(80²+50²) away.
		{RadialGradient{Stops: stops, Center: Point{0.2, 0.5}}, 20, 50, [4]uint8{255, 0, 0, 255}},
		{RadialGradient{Stops: stops, Center: Point{0.2, 0.5}}, 67, 50, mid},
		{RadialGradient{Stops: stops, Center: Point{0.2, 0.5}, Radius: 10}, 50, 50, [4]uint8{0, 0, 255, 255}},
	} {
		g := c.g
		tt := NewTester(func() { sized(100, 100, GradientFill(&g)) }, 100, 100)
		if got := rgba(tt.Image(), c.x, c.y); !nearRGBA8(got, c.want, 6) {
			t.Errorf("%+v at (%d, %d) = %v, want %v", g, c.x, c.y, got, c.want)
		}
	}
	// Mixed in Oklab, the middle is lighter than in sRGB.
	tt := NewTester(func() {
		sized(100, 100, GradientFill(RadialGradient{Stops: stops, Radius: 40, Oklab: true}))
	}, 100, 100)
	got := rgba(tt.Image(), 70, 50)
	if int(got[0])+int(got[1])+int(got[2]) <= int(mid[0])+int(mid[1])+int(mid[2])+20 || got[3] != 255 {
		t.Errorf("the Oklab middle %v, want lighter than the sRGB one %v", got, mid)
	}
	// The radius is in DIPs: twice as many pixels at twice the scale.
	img := Render(func() {
		sized(100, 100, GradientFill(RadialGradient{Stops: stops, Radius: 40}))
	}, 100, 100, 2)
	if got := rgba(img, 140, 100); !nearRGBA8(got, mid, 6) {
		t.Errorf("halfway out at scale 2 %v, want %v", got, mid)
	}
	if got := rgba(img, 190, 100); !nearRGBA8(got, [4]uint8{0, 0, 255, 255}, 6) {
		t.Errorf("past the radius at scale 2 %v, want blue", got)
	}
}

// A painter fills a rounded rectangle with a radial gradient, as an
// element's, and with a conic one.
func TestFillRadialGradient(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100), style.Background(gWhite)).Draw(func(p *Painter, r Rect) {
			p.FillRadialGradient(Rect{X: 10, Y: 10, W: 80, H: 80}, RadialGradient{
				Stops: []GradientStop{{gRed, 0.5}, {gBlue, 0.5}}, Center: Point{0.25, 0.25}, Radius: 20,
			}, 40)
			p.FillConicGradient(Rect{X: 110, Y: 10, W: 80, H: 80}, ConicGradient{
				Stops: []GradientStop{{gRed, 0}, {gRed, 0.5}, {gBlue, 0.5}, {gBlue, 1}},
			}, 10)
		})
	}, 200, 100)
	img := tt.Image()
	if got := rgba(img, 32, 30); got != [4]uint8{255, 0, 0, 255} {
		t.Errorf("inside half the radius %v, want red", got)
	}
	if got := rgba(img, 30, 60); got != [4]uint8{0, 0, 255, 255} {
		t.Errorf("past half the radius %v, want blue", got)
	}
	if got := rgba(img, 12, 12); got != [4]uint8{255, 255, 255, 255} {
		t.Errorf("outside the rounded corner %v, want the background", got)
	}
	// Clockwise from the top: red on the right, blue on the left.
	if got := rgba(img, 170, 50); got != [4]uint8{255, 0, 0, 255} {
		t.Errorf("the conic gradient's right %v, want red", got)
	}
	if got := rgba(img, 130, 50); got != [4]uint8{0, 0, 255, 255} {
		t.Errorf("the conic gradient's left %v, want blue", got)
	}
	if got := rgba(img, 111, 11); got != [4]uint8{255, 255, 255, 255} {
		t.Errorf("outside the conic gradient's corner %v, want the background", got)
	}
}

// FillRadialGradientRadii clips a radial gradient to each corner's own
// radius, from the top-left clockwise.
func TestFillRadialGradientRadii(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100), style.Background(gWhite)).Draw(func(p *Painter, r Rect) {
			p.FillRadialGradientRadii(Rect{X: 10, Y: 10, W: 80, H: 80}, RadialGradient{
				Stops: []GradientStop{{gRed, 0}, {gRed, 1}},
			}, [4]float32{40, 0, 40, 0})
		})
	}, 100, 100)
	img := tt.Image()
	for _, c := range []struct {
		x, y int
		want [4]uint8
	}{
		{12, 12, [4]uint8{255, 255, 255, 255}},
		{88, 12, [4]uint8{255, 0, 0, 255}},
		{88, 88, [4]uint8{255, 255, 255, 255}},
		{12, 88, [4]uint8{255, 0, 0, 255}},
	} {
		if got := rgba(img, c.x, c.y); got != c.want {
			t.Errorf("at (%d, %d) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

// A linear gradient with stops shows each where it lies along the line,
// as an element's background and as the painter's.
func TestLinearGradientStops(t *testing.T) {
	g := LinearGradient{Angle: 90, Stops: []GradientStop{{gRed, 0.25}, {gGreen, 0.5}, {gBlue, 0.75}}}
	tt := NewTester(func() {
		Column().Children(func() {
			sized(100, 20, GradientFill(&g))
			Box().Style(style.Width(100), style.Height(20)).Draw(func(p *Painter, r Rect) { p.FillGradient(r, g, 0) })
		})
	}, 100, 40)
	img := tt.Image()
	for _, y := range []int{10, 30} {
		for _, c := range []struct {
			x    int
			want [4]uint8
		}{{5, [4]uint8{255, 0, 0, 255}}, {50, [4]uint8{0, 255, 0, 255}}, {95, [4]uint8{0, 0, 255, 255}}} {
			if got := rgba(img, c.x, y); !nearRGBA8(got, c.want, 8) {
				t.Errorf("at (%d, %d) = %v, want %v", c.x, y, got, c.want)
			}
		}
	}
}

// A border painted with a conic gradient takes its colors around the
// element, over the background, which keeps its own.
func TestBorderConicGradient(t *testing.T) {
	tt := NewTester(func() {
		sized(100, 100, style.Of(style.Background(gWhite), style.BorderWidth(8),
			BorderGradient(ConicGradient{Stops: []GradientStop{{gRed, 0}, {gBlue, 0.5}, {gRed, 1}}})))
	}, 100, 100)
	img := tt.Image()
	if got := rgba(img, 50, 96); !nearRGBA8(got, [4]uint8{0, 0, 255, 255}, 10) {
		t.Errorf("the border below %v, want blue", got)
	}
	if got := rgba(img, 50, 3); got[0] < 200 || got[2] > 60 {
		t.Errorf("the border above %v, want red", got)
	}
	if got := rgba(img, 50, 50); got != [4]uint8{255, 255, 255, 255} {
		t.Errorf("the inside %v, want the background", got)
	}
	// A linear gradient of two colors too, from left to right, leaving
	// the inside as what is under it, as outside the element.
	tt = NewTester(func() {
		sized(100, 100, style.Of(style.BorderWidth(8), BorderGradient(LinearGradient{From: gRed, To: gBlue, Angle: 90})))
	}, 120, 120)
	img = tt.Image()
	if l, r := rgba(img, 3, 50), rgba(img, 96, 50); l[0] < 200 || r[2] < 200 {
		t.Errorf("the border's sides %v and %v, want red then blue", l, r)
	}
	if in, out := rgba(img, 50, 50), rgba(img, 110, 110); in != out {
		t.Errorf("the inside %v, want %v, what is under it", in, out)
	}
}

// Paths fill with a conic gradient and a radial one around their bounds.
func TestPathConicGradient(t *testing.T) {
	g := ConicGradient{Stops: []GradientStop{{gRed, 0}, {gBlue, 0.5}, {gRed, 1}}}
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100)).Draw(func(p *Painter, r Rect) {
			var disc Path
			disc.Circle(50, 50, 40)
			p.FillPathConicGradient(&disc, g)
			var other Path
			other.Circle(150, 50, 40)
			p.FillPathRadialGradient(&other, RadialGradient{Stops: []GradientStop{{gRed, 0.5}, {gBlue, 0.5}}, Radius: 40})
		})
	}, 200, 100)
	img := tt.Image()
	if got := rgba(img, 50, 85); !nearRGBA8(got, [4]uint8{0, 0, 255, 255}, 12) {
		t.Errorf("below the middle %v, want blue", got)
	}
	if got := rgba(img, 50, 15); got[0] < 200 {
		t.Errorf("above the middle %v, want red", got)
	}
	if got := rgba(img, 150, 50); got != [4]uint8{255, 0, 0, 255} {
		t.Errorf("the radial disc's middle %v, want red", got)
	}
	if got := rgba(img, 150, 85); got != [4]uint8{0, 0, 255, 255} {
		t.Errorf("the radial disc's edge %v, want blue", got)
	}
}

// A path's outline strokes in a conic gradient: a ring, red at the top
// and blue at the bottom, empty inside.
func TestStrokePathConicGradient(t *testing.T) {
	g := ConicGradient{Stops: []GradientStop{{gRed, 0}, {gBlue, 0.5}, {gRed, 1}}}
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100), style.Background(gWhite)).Draw(func(p *Painter, r Rect) {
			var ring Path
			ring.Circle(50, 50, 40)
			p.StrokePathConicGradient(&ring, 8, g)
		})
	}, 100, 100)
	img := tt.Image()
	if got := rgba(img, 50, 90); !nearRGBA8(got, [4]uint8{0, 0, 255, 255}, 12) {
		t.Errorf("the ring's bottom %v, want blue", got)
	}
	if got := rgba(img, 50, 10); got[0] < 200 || got[2] > 60 {
		t.Errorf("the ring's top %v, want red", got)
	}
	if got := rgba(img, 50, 50); got != [4]uint8{255, 255, 255, 255} {
		t.Errorf("inside the ring %v, want the white under it", got)
	}
}

// Stripes paint over the background, at their angle.
func TestStripes(t *testing.T) {
	tt := NewTester(func() {
		sized(100, 20, style.Of(style.Background(gWhite), GradientFill(Stripes{Color: gRed, Width: 10, Gap: 10})))
	}, 100, 20)
	img := tt.Image()
	stripes, gaps := 0, 0
	for x := 0; x < 100; x += 5 {
		switch c := img.RGBAAt(x, 10); {
		case redPx(c):
			stripes++
		case whitePx(c):
			gaps++
		}
	}
	if stripes < 6 || gaps < 6 {
		t.Errorf("%d samples in stripes and %d between them, want about half each", stripes, gaps)
	}
}

// An inner shadow tints the box just inside its edge, within its rounded
// corners and its border, and nowhere else; outer ones paint under the
// background, and inner ones over it, in order.
func TestInsetShadow(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start), style.Padding(20), style.Gap(10), style.Background(gWhite)).Children(func() {
			// A box at (20, 20) to (220, 120).
			sized(200, 100, style.Of(style.Radius(24), style.Background(gWhite),
				style.Shadow(style.BoxShadow{Blur: 4, Spread: 2, Color: gRed, Inset: true})))
			// One at (20, 130) to (220, 230), with a border, an outer shadow
			// and two inner ones, offset.
			sized(200, 100, style.Of(style.Background(gWhite), style.BorderWidth(4), style.BorderColor(gBlue),
				style.Shadow(style.BoxShadow{Spread: 3, Color: gGreen}, style.BoxShadow{Y: 6, Color: gRed, Inset: true}, style.BoxShadow{Y: 6, Color: style.RGB(0, 0, 0), Inset: true})))
		})
	}, 240, 250)
	img := tt.Image()
	white := color.RGBA{255, 255, 255, 255}
	red := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return c.R > 200 && c.G < 120 && c.B < 120
	}
	if !red(21, 70) || !red(218, 70) || !red(120, 21) || !red(120, 118) {
		t.Errorf("inside the edges: %v %v %v %v", img.RGBAAt(21, 70), img.RGBAAt(218, 70), img.RGBAAt(120, 21), img.RGBAAt(120, 118))
	}
	if c := img.RGBAAt(120, 70); c != white {
		t.Errorf("the middle of the box: %v, want white", c)
	}
	// Outside the corner's curve, and outside the box.
	for _, p := range [][2]int{{21, 21}, {218, 21}, {21, 118}, {218, 118}, {18, 70}, {222, 70}, {120, 18}, {120, 123}} {
		if c := img.RGBAAt(p[0], p[1]); c != white {
			t.Errorf("(%d, %d) = %v, want white", p[0], p[1], c)
		}
	}

	// The border stays blue and the outer shadow green; inside, the
	// later inner shadow paints over the earlier, along the top only.
	if c := img.RGBAAt(21, 180); c != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("the border: %v", c)
	}
	if c := img.RGBAAt(18, 180); c != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("the outer shadow: %v", c)
	}
	if c := img.RGBAAt(120, 136); c != (color.RGBA{0, 0, 0, 255}) {
		t.Errorf("below the top border: %v, want the last inner shadow's black", c)
	}
	for _, p := range [][2]int{{120, 142}, {120, 224}, {26, 180}} {
		if c := img.RGBAAt(p[0], p[1]); c != white {
			t.Errorf("(%d, %d) = %v, want white", p[0], p[1], c)
		}
	}

	// The ops: the outer shadow before the background, the inner ones
	// after it, in order.
	ops := tt.h.last.Ops
	var kinds []string
	for _, op := range ops[len(ops)-4:] {
		switch {
		case op.Kind == scene.OpShadow && op.Inset:
			kinds = append(kinds, "inset")
		case op.Kind == scene.OpShadow:
			kinds = append(kinds, "shadow")
		default:
			kinds = append(kinds, "fill")
		}
	}
	if len(kinds) != 4 || kinds[0] != "shadow" || kinds[1] != "fill" || kinds[2] != "inset" || kinds[3] != "inset" {
		t.Errorf("ops %v, want shadow, fill, inset, inset", kinds)
	}
}

// Painter.InsetShadow paints an inner shadow as an element's.
func TestPainterInsetShadow(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100), style.Background(gWhite)).Draw(func(p *Painter, r Rect) {
			p.InsetShadow(Rect{X: 10, Y: 10, W: 80, H: 80}, 0, 0, 0, 0, 4, gRed)
		})
	}, 100, 100)
	img := tt.Image()
	if c := img.RGBAAt(12, 50); !redPx(c) {
		t.Errorf("inside the edge: %v", c)
	}
	if c := img.RGBAAt(50, 50); !whitePx(c) {
		t.Errorf("the middle: %v", c)
	}
	if c := img.RGBAAt(8, 50); !whitePx(c) {
		t.Errorf("outside: %v", c)
	}
}

// Corners rounds each corner of an element by its own radius: its
// background, its border, its shadow and the clip of its children.
func TestCorners(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(120), style.Background(gWhite), style.Padding(10)).Children(func() {
			Box().Style(style.Width(100), style.Height(100), style.Overflow(style.Clip), style.Radius(40, 0, 40, 0)).Children(func() {
				sized(100, 100, style.Background(gRed))
			})
		})
	}, 200, 120)
	img := tt.Image()
	// The top left and bottom right are round, the others square.
	if c := img.RGBAAt(12, 12); !whitePx(c) {
		t.Errorf("the top left corner: %v, want cut", c)
	}
	if c := img.RGBAAt(107, 107); !whitePx(c) {
		t.Errorf("the bottom right corner: %v, want cut", c)
	}
	if c := img.RGBAAt(108, 11); !redPx(c) {
		t.Errorf("the top right corner: %v, want square", c)
	}
	if c := img.RGBAAt(11, 108); !redPx(c) {
		t.Errorf("the bottom left corner: %v, want square", c)
	}
	// One radius for all, as Radius.
	if r := style.Round(8).Radii(); r != [4]float32{8, 8, 8, 8} {
		t.Errorf("Round(8) = %v", r)
	}
	if r := style.Round(8, 4).Radii(); r != [4]float32{8, 4, 8, 4} {
		t.Errorf("Round(8, 4) = %v", r)
	}
	if r := style.Round(8, 4, 2).Radii(); r != [4]float32{8, 4, 2, 4} {
		t.Errorf("Round(8, 4, 2) = %v", r)
	}
	if c := style.Round(0); !c.IsSet() || c.Radii() != [4]float32{} {
		t.Errorf("Round(0) = %+v, want set, square", c)
	}
}

// Shadows paint in order under the background, each beyond its offset.
func TestShadows(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(120), style.Height(120), style.Background(gWhite), style.Padding(30)).Children(func() {
			sized(60, 60, style.Of(style.Background(gWhite), style.Shadow(
				style.BoxShadow{X: -10, Color: gRed}, style.BoxShadow{X: 10, Color: gBlue},
			)))
		})
	}, 120, 120)
	img := tt.Image()
	if c := img.RGBAAt(25, 60); !redPx(c) {
		t.Errorf("left of the box: %v, want the first shadow", c)
	}
	if c := img.RGBAAt(95, 60); c.B < 200 || c.R > 40 {
		t.Errorf("right of the box: %v, want the second shadow", c)
	}
	if c := img.RGBAAt(60, 60); !whitePx(c) {
		t.Errorf("the box: %v, want its background over the shadows", c)
	}
}

// A blurred element spreads around as a Gaussian of its blur, keeping all
// it draws, and still takes clicks where it is.
func TestBlur(t *testing.T) {
	clicked := false
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Background(gWhite)).Children(func() {
			sized(40, 40, style.Background(style.RGB(0, 0, 0))).Blur(6.0).Label("Blurred").OnClick(func() { clicked = true })
		})
	}, 120, 120)
	img := tt.Image()
	// Over white: the darkness the square leaves, all of it, about 40×40.
	total := 0.0
	for y := range 120 {
		for x := range 120 {
			total += 1 - float64(rgba(img, x, y)[0])/255
		}
	}
	if math.Abs(total-1600) > 80 {
		t.Errorf("the blurred square darkens %.0f pixels' worth, want about 1600", total)
	}
	// Its edge at half, its middle nearly black, and the blur reaching out.
	if v := rgba(img, 40, 60)[0]; v < 100 || v > 160 {
		t.Errorf("at the square's edge %d, want about half", v)
	}
	if v := rgba(img, 60, 60)[0]; v > 40 {
		t.Errorf("in the middle %d, want nearly black", v)
	}
	if v := rgba(img, 32, 60)[0]; v == 255 || v < 180 {
		t.Errorf("8 DIPs outside %d, want a little darkened", v)
	}
	if err := tt.Click("Blurred"); err != nil {
		t.Fatal(err)
	}
	if !clicked {
		t.Error("the blurred element took no click")
	}
}

// A blur that a signal moves blurs the layer again, without rendering
// what it holds; a blur of 0 paints the element as it is.
func TestBlurAnimatesAlone(t *testing.T) {
	sigma := NewSignal(4.0)
	tt := NewTester(func() {
		Column().Style(style.Background(gWhite), style.Padding(20)).Children(func() {
			sized(40, 40, style.Background(gRed)).Children(func() {
				Text("blurred")
			}).Blur(sigma)
		})
	}, 120, 120)
	before := tt.Stats()
	for _, s := range []float64{5, 6, 7} {
		sigma.Set(s)
		tt.Frame()
	}
	d := diff(tt.Stats(), before)
	if d.Layers != 0 {
		t.Errorf("the blur changing rendered the layer %d times, want 0", d.Layers)
	}
	// Each frame, the blurred box and its ancestors (the window's root,
	// the view's and the column), not the text inside it.
	if d.Painted > 3*4 {
		t.Errorf("the blur changing painted %d nodes in 3 frames, want the blurred one and its ancestors", d.Painted)
	}
	if blur := lastImageBlur(tt.h.last); blur != 7 {
		t.Errorf("the layer is blurred by %v, want 7", blur)
	}
	sigma.Set(0)
	tt.Frame()
	// The bottom corner, below the text, whatever its font.
	if c := tt.Image().RGBAAt(57, 57); !redPx(c) {
		t.Errorf("without a blur, the corner %v, want red", c)
	}
	if blur := lastImageBlur(tt.h.last); blur != 0 {
		t.Errorf("without a blur, a layer blurred by %v", blur)
	}
}

// lastImageBlur returns the blur of the last image s draws, 0 for none.
func lastImageBlur(s *scene.Scene) float32 {
	for i := len(s.Ops) - 1; i >= 0; i-- {
		if s.Ops[i].Kind == scene.OpImage {
			return s.Ops[i].Blur
		}
	}
	return 0
}

// noShadows is the list of no shadows, which takes off those the layers
// under it set (pre-1.0's NoShadow, as box-shadow: none).
var noShadows = &[]style.BoxShadow{}

// TestNoShadow checks that a style layer setting Shadows to none takes
// off the outer and inner shadows set under it, its Shadow among them,
// as box-shadow: none; and that a shadow it sets shows alone.
func TestNoShadow(t *testing.T) {
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	white := color.RGBA{255, 255, 255, 255}
	under := style.Of(style.Margin(50), style.Width(100), style.Height(100), style.Background(gWhite),
		style.Shadow(style.BoxShadow{Spread: 10, Color: red}, style.BoxShadow{Spread: 10, Color: red, Inset: true}))
	// A box at (50, 50) to (150, 150): (45, 100) is 5 DIPs outside it, and
	// (55, 100) 5 DIPs inside.
	render := func(over ...style.Attr) *image.RGBA {
		return NewTester(func() {
			e := Box().Style(under)
			for _, o := range over {
				e.Style(o)
			}
		}, 200, 200).Image()
	}
	plain := NewTester(func() { Box().Style(style.Margin(50), style.Width(100), style.Height(100), style.Background(gWhite)) }, 200, 200).Image().RGBAAt(45, 100)

	img := render()
	if c := img.RGBAAt(45, 100); c != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("outside, with a shadow: %v, want red", c)
	}
	if c := img.RGBAAt(55, 100); c != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("inside, with an inner shadow: %v, want red", c)
	}

	img = render(style.Shadow(style.BoxShadow{}, *noShadows...))
	if c := img.RGBAAt(45, 100); c != plain {
		t.Errorf("outside, with the shadows taken off: %v, want the background's %v", c, plain)
	}
	if c := img.RGBAAt(55, 100); c != white {
		t.Errorf("inside, with the shadows taken off: %v, want white", c)
	}

	// A narrower shadow over it shows, and the wider one under it not
	// beyond the new one's reach.
	img = render(style.Shadow(style.BoxShadow{}, *noShadows...), style.Shadow(style.BoxShadow{Spread: 5, Color: blue}))
	if c := img.RGBAAt(47, 100); c != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("outside, with a shadow after: %v, want blue", c)
	}
	if c := img.RGBAAt(42, 100); c != plain {
		t.Errorf("beyond the shadow after: %v, want the background's %v", c, plain)
	}
}
