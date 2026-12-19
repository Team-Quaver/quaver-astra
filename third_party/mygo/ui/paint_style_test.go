package ui

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	sty "github.com/egoist/mygo/style"
)

// An icon turned by its Pose paints turned.
func TestIconRotates(t *testing.T) {
	bar := MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect x="0" y="10" width="24" height="4"/></svg>`))
	draw := func(deg float32) *image.RGBA {
		return Render(func() {
			Icon(bar).Style(sty.FontSize(40), sty.TextColor(sty.RGB(0, 0, 0)), sty.Rotate(deg))
		}, 60, 60, 1)
	}
	dark := func(img *image.RGBA, x, y int) bool { return img.RGBAAt(x, y).R < 100 }
	flat, turned := draw(0), draw(90)
	// The icon is 40 DIPs square, centered across the window at 10.
	if !dark(flat, 12, 20) || dark(flat, 30, 2) {
		t.Error("the icon is not a horizontal bar")
	}
	if dark(turned, 12, 20) || !dark(turned, 30, 2) {
		t.Error("the icon turned by 90 degrees is not a vertical bar")
	}
}

func TestImageFitsAndGray(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+3] = 255, 255 // red
	}
	bm := NewBitmap(src)
	img := Render(func() {
		Image(bm).Fit(ScaleDown).Style(sty.Width(50), sty.Height(50))
		Image(bm).Fit(Contain).Grayscale(true).Style(sty.Width(50), sty.Height(50))
	}, 50, 100, 1)
	if c := img.RGBAAt(25, 25); c.R != 255 || c.G != 0 {
		t.Errorf("the center of a picture scaled down: %v", c)
	}
	if c := img.RGBAAt(10, 10); c.R == 255 && c.G == 0 {
		t.Error("ScaleDown enlarged a small picture")
	}
	if c := img.RGBAAt(25, 75); c.R != c.G || c.G != c.B || c.R == 255 {
		t.Errorf("a grayscale picture: %v", c)
	}
}

// Rich text shaped to measure is the size it paints at.
func TestMeasureAndDrawText(t *testing.T) {
	red := sty.RGB(255, 0, 0)
	spans := []Span{{Text: "Total", Style: sty.Of(sty.FontWeight(700), sty.FontSize(20))}}
	var mw, mh, dw, dh float32
	img := Render(func() {
		m := ShapeRichText(spans, sty.Attr{}, 0)
		mw, mh = m.Width, m.Height
		Box().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Draw(func(p *Painter, r Rect) {
			l := ShapeRichText(spans, sty.Attr{}, 0)
			dw, dh = l.Width, l.Height
			p.Text(l, 10, 10, red)
		})
	}, 200, 60, 1)
	if mw <= 0 || mw != dw || mh != dh || mh < 20 {
		t.Errorf("measured %v×%v, drew %v×%v", mw, mh, dw, dh)
	}
	n := 0
	for y := range 60 {
		for x := range 200 {
			if c := img.RGBAAt(x, y); c.R > 200 && c.G < 80 {
				n++
			}
		}
	}
	if n < 20 {
		t.Errorf("the rich text painted %d red pixels", n)
	}
}

// A dotted underline morphing to a longer text paints its dots on the
// way.
func TestMorphDottedUnderline(t *testing.T) {
	red := sty.RGB(255, 0, 0)
	s := NewSignal("Hello")
	tt := NewTester(func() {
		Text(s).Style(sty.DottedUnderline(true), sty.DecorationColor(red)).
			ContentTransition(ContentTransition{Morph: true, Animation: Animation{Duration: 100 * time.Millisecond, Ease: Linear}})
	}, 200, 60)
	s.Set("Hello world")
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	fills := 0
	for _, op := range tt.h.last.Ops {
		if op.Kind == scene.OpFill && op.Color == sceneColor(red) {
			fills++
		}
	}
	if fills < 10 {
		t.Errorf("halfway, the underline paints %d fills, want a dot each", fills)
	}
}

func TestPaints(t *testing.T) {
	blue, yellow := sty.RGB(0, 0, 255), sty.RGB(255, 255, 0)
	tt := NewTester(func() {
		Box().Style(sty.Width(100), sty.Height(20), GradientFill(LinearGradient{From: blue, To: yellow, Angle: 90}))
		Box().Style(sty.Width(100), sty.Height(20), GradientFill(LinearGradient{From: blue, To: yellow, Angle: 90, Oklab: true}))
		Box().Style(sty.Width(100), sty.Height(20), GradientFill(LinearGradient{From: blue, To: yellow, Angle: 90, Start: 0.5, End: 0.6}))
		Box().Style(sty.Width(100), sty.Height(20), sty.Background(sty.RGB(255, 255, 255)), GradientFill(Stripes{Color: sty.RGB(0, 0, 0), Width: 4, Gap: 4}))
		Box().Style(sty.Width(40), sty.Height(20)).Draw(func(p *Painter, r Rect) {
			var path Path
			path.MoveTo(r.X, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close()
			p.FillPathGradient(&path, LinearGradient{From: blue, To: yellow, Angle: 90})
		})
	}, 100, 100)
	img := tt.Image()
	srgb, oklab := img.RGBAAt(50, 10), img.RGBAAt(50, 30)
	// sRGB mixes blue and yellow into gray; Oklab keeps more light.
	if srgb.R < 110 || srgb.R > 145 || int(oklab.R)+int(oklab.G) < int(srgb.R)+int(srgb.G)+20 {
		t.Errorf("midpoints: sRGB %v, Oklab %v", srgb, oklab)
	}
	if c := img.RGBAAt(40, 50); c.B < 250 || c.R > 5 {
		t.Errorf("before the start of the stops: %v", c)
	}
	if c := img.RGBAAt(70, 50); c.R < 250 || c.B > 5 {
		t.Errorf("after the end of the stops: %v", c)
	}
	dark := 0
	for x := range 100 {
		if img.RGBAAt(x, 70).R < 128 {
			dark++
		}
	}
	if dark < 40 || dark > 60 {
		t.Errorf("stripes of 4 every 8 cover %d of 100 pixels", dark)
	}
	if l, r := img.RGBAAt(2, 90), img.RGBAAt(37, 90); l.B < 200 || r.R < 200 {
		t.Errorf("a path filled with a gradient: %v to %v", l, r)
	}
}

func TestReviewedEdges(t *testing.T) {
	// Stops at one place make a hard edge.
	img := Render(func() {
		Box().Style(sty.Width(100), sty.Height(10), GradientFill(LinearGradient{From: sty.RGB(255, 0, 0), To: sty.RGB(0, 0, 255), Angle: 90, Start: 0.5, End: 0.5}))
		// A 20×20 bitmap shows at 20×20 DIPs, as its Image lays out.
		src := image.NewRGBA(image.Rect(0, 0, 20, 20))
		for i := 0; i < len(src.Pix); i += 4 {
			src.Pix[i+1], src.Pix[i+3] = 255, 255
		}
		Image(NewBitmap(src)).Fit(NaturalSize).Style(sty.Width(60), sty.Height(60))
	}, 100, 100, 2)
	if l, r := img.RGBAAt(90, 10), img.RGBAAt(110, 10); l.R != 255 || r.B != 255 {
		t.Errorf("a hard stop: %v and %v", l, r)
	}
	green := 0
	for y := range 200 {
		for x := range 200 {
			if c := img.RGBAAt(x, y); c.G == 255 && c.R == 0 {
				green++
			}
		}
	}
	if green != 40*40 {
		t.Errorf("a 20×20 bitmap at its natural size covers %d device pixels at scale 2", green)
	}
	// An element that turns invisible gives up the focus.
	hide, clicks := NewSignal(false), 0
	tt := NewTester(func() {
		ButtonBase().Label("b").Style(sty.Dynamic(func() sty.Attr { return sty.Of(sty.Width(40), sty.Height(20), sty.Invisible(hide.Get())) })).
			OnClick(func() { clicks++ })
	}, 100, 100)
	tt.Key(0, KeyTab)
	if !tt.Focused("b") {
		t.Fatal("Tab did not focus the button")
	}
	hide.Set(true)
	tt.Frame()
	tt.Key(0, KeyEnter)
	if clicks != 0 {
		t.Error("Enter pressed an invisible button")
	}
}

// Easings bend the way their names say, and Bounce goes and comes back.
func TestEasingAndLoop(t *testing.T) {
	for name, e := range map[string]Easing{"linear": Linear, "in": EaseIn, "out": EaseOut, "in out": EaseInOut} {
		if e(0) != 0 || e(1) != 1 || e(0.5) <= 0 || e(0.5) >= 1 {
			t.Errorf("%s: %v %v %v", name, e(0), e(0.5), e(1))
		}
	}
	if EaseIn(0.5) >= 0.5 || EaseOut(0.5) <= 0.5 || EaseInOut(0.5) != 0.5 {
		t.Error("easings bend the wrong way")
	}
	if b := Bounce(Linear); b(0.25) != 0.5 || b(0.5) != 1 || b(0.75) != 0.5 {
		t.Errorf("bounce: %v %v %v", b(0.25), b(0.5), b(0.75))
	}
}
