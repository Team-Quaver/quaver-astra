package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"golang.org/x/image/font/gofont/goregular"
)

var testSVG = MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24"><circle cx="12" cy="12" r="10" fill="#ff0000"/></svg>`))

// pixel returns the color of the frame at p, in DIPs at scale 1.
func pixel(tt *Tester, p Point) color.RGBA {
	img := tt.Image()
	return img.RGBAAt(int(p.X), int(p.Y))
}

func TestImageShowsBitmapAndSVG(t *testing.T) {
	bm := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range bm.Pix {
		bm.Pix[i] = 0xff
	}
	for i := 0; i < len(bm.Pix); i += 4 {
		bm.Pix[i] = 0 // cyan
	}
	b := NewBitmap(bm)
	tt := NewTester(func() {
		Row().Style(style.Align(style.Start)).Children(func() {
			Image(b).Label("bitmap").Style(style.Width(40), style.Height(40))
			Image(testSVG).Label("svg")
			Row().Style(style.TextColor(style.RGB(0, 0, 255)), style.FontSize(20)).Children(func() {
				Icon(testSVG).Label("icon")
			})
		})
	}, 200, 100)
	if r := box(t, tt, "svg"); r.W != 24 || r.H != 24 {
		t.Errorf("svg box %v, want its own 24×24", r)
	}
	if r := box(t, tt, "icon"); r.H != 20 {
		t.Errorf("icon box %v, want as high as the font", r)
	}
	if c := pixel(tt, box(t, tt, "bitmap").Center()); c.R != 0 || c.G != 255 {
		t.Errorf("bitmap shows %v", c)
	}
	if c := pixel(tt, box(t, tt, "svg").Center()); c.R < 250 || c.G > 5 {
		t.Errorf("svg shows %v, want its own red", c)
	}
	if c := pixel(tt, box(t, tt, "icon").Center()); c.B < 250 || c.R > 5 {
		t.Errorf("icon shows %v, want the text's blue", c)
	}
}

// TestSVGWithDark: an SVG with a dark color scheme draws it in a dark
// theme, and WithDark fixes one scheme whatever the theme.
func TestSVGWithDark(t *testing.T) {
	s := MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20">
<style>:root { --bg: #ffffff } @media (prefers-color-scheme: dark) { :root { --bg: #0d1117 } } rect { fill: var(--bg) }</style>
<rect width="20" height="20"/></svg>`))
	light, dark := color.RGBA{255, 255, 255, 255}, color.RGBA{0x0d, 0x11, 0x17, 255}
	tt := NewTester(func() {
		Row().Style(style.Align(style.Start)).Children(func() {
			Image(s).Label("theme")
			Image(s.WithDark(false)).Label("light")
			Image(s.WithDark(true)).Label("dark")
		})
	}, 200, 100)
	check := func(label string, want color.RGBA) {
		t.Helper()
		if c := pixel(tt, box(t, tt, label).Center()); c != want {
			t.Errorf("%s: %v, want %v", label, c, want)
		}
	}
	check("theme", light)
	check("light", light)
	check("dark", dark)
	tt.SetDark(true)
	check("theme", dark)
	check("light", light)
	check("dark", dark)
	if c := s.WithDark(true).Image(4, 4, nil).RGBAAt(2, 2); c != dark {
		t.Errorf("Image of WithDark(true): %v", c)
	}
	if c := s.Image(4, 4, nil).RGBAAt(2, 2); c != light {
		t.Errorf("Image: %v", c)
	}
	if w, h := s.WithDark(true).Size(); w != 20 || h != 20 {
		t.Errorf("WithDark's size %v×%v", w, h)
	}
}

// An SVG given anew with WithDark on each change of what an Image
// follows draws once in each scheme: the copies share their pictures.
func TestSVGWithDarkDrawsOnce(t *testing.T) {
	s := MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20">
<style>:root { --bg: #ffffff } @media (prefers-color-scheme: dark) { :root { --bg: #0d1117 } } rect { fill: var(--bg) }</style>
<rect width="20" height="20"/></svg>`))
	n := NewSignal(0)
	tt := NewTester(func() {
		Image(func() ImageSource { return s.WithDark(n.Get()%2 == 1) })
	}, 200, 100)
	for i := 1; i < 20; i++ {
		n.Set(i)
		tt.Frame()
	}
	if got := len(tt.e.pictures); got != 2 {
		t.Errorf("%d pictures drawn, want one in each scheme", got)
	}
}

// An Image placed with insets on both sides of an axis fills between
// them, as a box of auto size does, its picture's size giving way; with
// a size of the app's, or an inset on one side, it keeps it.
func TestImageStretchesBetweenInsets(t *testing.T) {
	b := NewBitmap(image.NewRGBA(image.Rect(0, 0, 10, 20)))
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100)).Children(func() {
			Image(b).Label("all").Style(style.Position(style.Absolute), style.Top(0), style.Right(10), style.Bottom(0), style.Left(10))
			Image(b).Label("across").Style(style.Position(style.Absolute), style.Top(5), style.InsetStart(0), style.InsetEnd(0))
			Image(b).Label("sized").Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Width(30))
			Image(b).Label("corner").Style(style.Position(style.Absolute), style.Top(0), style.Left(0))
		})
	}, 300, 200)
	for _, c := range []struct {
		label string
		want  Rect
	}{
		{"all", Rect{10, 0, 180, 100}},
		{"across", Rect{0, 5, 200, 20}},
		{"sized", Rect{0, 0, 30, 100}},
		{"corner", Rect{0, 0, 10, 20}},
	} {
		if r, ok := tt.Find(c.label); !ok || r != c.want {
			t.Errorf("%s: %v, want %v", c.label, r, c.want)
		}
	}
}

// TestIconWithText: an SVG with text masked by Icon lays its text out
// with the text stack from inside the mask draw, which the system ran
// holding its mutex — Shape or GlyphBitmap there deadlocked the whole app
// (the first inline formula Painter.Icon masked froze it). Mask now draws
// without the mutex, and the glyph draws in the icon's color.
func TestIconWithText(t *testing.T) {
	const family = "MyGo Test Icon With Text"
	if err := RegisterFont(goregular.TTF, family); err != nil {
		t.Fatal(err)
	}
	s := MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><text x="4" y="32" font-family="` + family + `" font-size="30" fill="currentColor">Ag</text></svg>`))
	tt := NewTester(func() {
		Row().Style(style.TextColor(style.RGB(0, 0, 255)), style.Font(family), style.FontSize(30)).Children(func() {
			Icon(s).Label("icon")
		})
	}, 200, 100)
	r := box(t, tt, "icon")
	if r.H <= 0 {
		t.Fatalf("icon box %v", r)
	}
	found := false
	for x := r.X; x < r.X+r.W && !found; x++ {
		for y := r.Y; y < r.Y+r.H && !found; y++ {
			if c := pixel(tt, Point{x, y}); c.A > 0 && c.R < 5 && c.B > 250 {
				found = true
			}
		}
	}
	if !found {
		t.Error("an SVG with text drawn through Icon left no ink in the icon's color")
	}
}
