package ui

import (
	"encoding/base64"
	"image"
	"image/color"
	"net/url"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// A square in black, and a check mark in currentColor, as icon sets draw
// them.
const (
	squareSrc = `<svg viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`
	checkSrc  = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg>`
	// A logo of two colors, and a third that follows the text.
	logoSrc = `<svg viewBox="0 0 30 10"><rect width="10" height="10" fill="#f00"/><rect x="10" width="10" height="10" fill="#0f0"/><rect x="20" width="10" height="10" fill="currentColor"/></svg>`
	// A diagram of two colors that a prefers-color-scheme media query sets.
	schemeSrc = `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10">
<style>:root { --bg: #ffffff } @media (prefers-color-scheme: dark) { :root { --bg: #0d1117 } } rect { fill: var(--bg) }</style>
<rect width="10" height="10"/></svg>`
	// A label centered on x = 100, in the system's fonts.
	textSrc = `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="60">
<text x="100" y="40" font-family="sans-serif" font-size="32" text-anchor="middle" fill="#00f">HIH</text></svg>`
)

// colorIn returns the color at the center of r in img, at scale.
func colorIn(img *image.RGBA, r Rect, scale float32) color.RGBA {
	return img.RGBAAt(int((r.X+r.W/2)*scale), int((r.Y+r.H/2)*scale))
}

func TestIconTakesTheTextColorAndSize(t *testing.T) {
	square := MustParseSVG([]byte(squareSrc))
	blue := style.RGB(0, 0, 255)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10), style.Gap(10), style.Background(style.RGB(255, 255, 255))).Children(func() {
			Icon(square).Label("plain")
			Row().Style(style.TextColor(blue), style.FontSize(24)).Children(func() {
				Icon(square).Label("inherited")
			})
			Icon(square).Style(style.Width(40), style.Height(20), style.TextColor(blue)).Label("sized")
		})
	}, 200, 200)
	theme := tt.e.theme
	plain := box(t, tt, "plain")
	if plain.W != theme.FontSize || plain.H != theme.FontSize {
		t.Errorf("an icon is %vx%v, not the font size, %v", plain.W, plain.H, theme.FontSize)
	}
	// It centers itself across its column, and does not stretch
	// (docs/ui/icon.md).
	if plain.X != 10+(180-plain.W)/2 {
		t.Errorf("an icon does not center itself across its column: at %v", plain.X)
	}
	inherited := box(t, tt, "inherited")
	if inherited.W != 24 || inherited.H != 24 {
		t.Errorf("an icon is %vx%v, not its row's font size", inherited.W, inherited.H)
	}
	img := tt.Image()
	text := theme.Resolve(theme.Text)
	if c := colorIn(img, plain, 1); c != (color.RGBA{text.R, text.G, text.B, 255}) {
		t.Errorf("an icon is %v, not the theme's text color, %v", c, text)
	}
	if c := colorIn(img, inherited, 1); c != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("an icon is %v, not its row's text color", c)
	}
	// A size of another aspect ratio fits the icon in, centered.
	sized := box(t, tt, "sized")
	if sized.W != 40 || sized.H != 20 {
		t.Fatalf("a sized icon is %vx%v", sized.W, sized.H)
	}
	if c := img.RGBAAt(int(sized.X+2), int(sized.Y+10)); c != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("the icon does not keep its aspect ratio: %v beside it", c)
	}
	if c := img.RGBAAt(int(sized.X+20), int(sized.Y+10)); c != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("the icon is not centered: %v", c)
	}
}

// An icon whose color changes frame after frame draws from the one mask
// of its shape: the changes of color leave it be.
func TestIconDrawsItsShapeOnce(t *testing.T) {
	check := MustParseSVG([]byte(checkSrc))
	hot := NewSignal(false)
	tt := NewTester(func() {
		Icon(check).Style(style.Dynamic(func() style.Attr {
			col := style.RGB(0, 0, 0)
			if hot.Get() {
				col = style.RGB(255, 0, 0)
			}
			return style.Of(style.FontSize(32), style.TextColor(col))
		})).Label("check")
	}, 100, 100)
	tt.SetScale(2)
	var mask [2]uint16
	for i := range 6 {
		hot.Set(i%2 == 1)
		tt.Frame()
		r := box(t, tt, "check")
		// The corner of the check mark, at (9, 17) of 24.
		c := tt.Image().RGBAAt(int((r.X+r.W*9/24)*2), int((r.Y+r.H*17/24)*2))
		if hot.Get() {
			if c.R != 255 || c.G != 0 {
				t.Errorf("frame %d: the check mark is %v, not red", i, c)
			}
		} else if c.R != 0 || c.A != 255 {
			t.Errorf("frame %d: the check mark is %v, not black", i, c)
		}
		gs := tt.scene().Glyphs
		if len(gs) != 1 {
			t.Fatalf("frame %d: %d glyphs", i, len(gs))
		}
		// The mask is drawn for the first frame, and once more as the frame
		// after it finds it drawn recently and keeps it.
		if at := [2]uint16{uint16(gs[0].U), uint16(gs[0].V)}; i > 1 && at != mask {
			t.Errorf("frame %d: the icon draws from another mask, at %v, not %v", i, at, mask)
		} else {
			mask = at
		}
	}
	if r := box(t, tt, "check"); r.W != 32 || r.H != 32 {
		t.Errorf("the icon is %vx%v DIPs", r.W, r.H)
	}
}

func TestImageOfAnSVG(t *testing.T) {
	logo := MustParseSVG([]byte(logoSrc))
	if w, h := logo.Size(); w != 30 || h != 10 {
		t.Fatalf("Size %vx%v", w, h)
	}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)), style.TextColor(style.RGB(0, 0, 255)), style.Align(style.Start)).Children(func() {
			Image(logo).Label("logo")
			Image(logo).Fit(Cover).Style(style.Width(60), style.Height(60)).Label("cover")
			Image(logo).Fit(FillBox).Style(style.Width(60), style.Height(10)).Label("stretched")
		})
	}, 200, 200)
	img := tt.Image()
	r := box(t, tt, "logo")
	if r.W != 30 || r.H != 10 {
		t.Errorf("the logo is %vx%v, not its size", r.W, r.H)
	}
	for i, want := range []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}} {
		if c := img.RGBAAt(int(r.X)+i*10+5, int(r.Y)+5); c != want {
			t.Errorf("part %d of the logo is %v, want %v", i, c, want)
		}
	}
	// Cover fills the box with the middle of the logo.
	r = box(t, tt, "cover")
	if c := img.RGBAAt(int(r.X)+2, int(r.Y)+30); c != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("the covering logo shows %v at its left", c)
	}
	r = box(t, tt, "stretched")
	if c := img.RGBAAt(int(r.X)+55, int(r.Y)+5); c != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("the stretched logo shows %v at its right", c)
	}
}

// A picture's currentColor follows the text color, from the one picture
// it drew, and pictures no frame draws go.
func TestPictureFollowsTheTextColor(t *testing.T) {
	logo := MustParseSVG([]byte(logoSrc))
	col := NewSignal(style.RGB(0, 0, 255))
	tt := NewTester(func() {
		Image(logo).Style(style.Dynamic(func() style.Attr { return style.TextColor(col.Get()) })).Label("logo")
	}, 100, 100)
	if n := len(tt.e.pictures); n != 1 {
		t.Fatalf("%d pictures", n)
	}
	var img any
	for _, p := range tt.e.pictures {
		img = p
	}
	col.Set(style.RGB(255, 0, 255))
	tt.Frame()
	r := box(t, tt, "logo")
	if c := tt.Image().RGBAAt(int(r.X+r.W*25/30), int(r.Y+r.H/2)); c != (color.RGBA{255, 0, 255, 255}) {
		t.Errorf("currentColor is %v after the text color changed", c)
	}
	if n := len(tt.e.pictures); n != 1 {
		t.Fatalf("%d pictures after a change of color", n)
	}
	for _, p := range tt.e.pictures {
		if any(p) != img {
			t.Error("a change of color made another picture, and another texture")
		}
	}
	// Pictures no frame draws go.
	col.Set(style.RGB(1, 2, 3))
	for range 40 {
		tt.Frame()
	}
	if n := len(tt.e.pictures); n != 1 {
		t.Errorf("%d pictures kept", n)
	}
}

// Pictures of one SVG at one size in two text colors each show their
// own: one changing color then leaves the other's as it was.
func TestPicturesInTwoColors(t *testing.T) {
	logo := MustParseSVG([]byte(logoSrc))
	second := NewSignal(style.RGB(0, 0, 255))
	tt := NewTester(func() {
		Row().Children(func() {
			Image(logo).Style(style.Width(30), style.Height(30), style.TextColor(style.RGB(0, 255, 255))).Label("cyan")
			Image(logo).Style(style.Width(30), style.Height(30), style.Dynamic(func() style.Attr { return style.TextColor(second.Get()) })).Label("second")
		})
	}, 100, 100)
	at := func(label string) color.RGBA {
		r := box(t, tt, label)
		return tt.Image().RGBAAt(int(r.X+r.W*25/30), int(r.Y+r.H/2))
	}
	if c := at("cyan"); c != (color.RGBA{0, 255, 255, 255}) {
		t.Errorf("the cyan picture shows %v", c)
	}
	if c := at("second"); c != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("the blue picture shows %v", c)
	}
	second.Set(style.RGB(255, 0, 255))
	tt.Frame()
	if c := at("cyan"); c != (color.RGBA{0, 255, 255, 255}) {
		t.Errorf("the cyan picture shows %v once the other changed color", c)
	}
	if c := at("second"); c != (color.RGBA{255, 0, 255, 255}) {
		t.Errorf("the other picture shows %v after its change of color", c)
	}
	second.Set(style.RGB(0, 255, 255))
	tt.Frame()
	second.Set(style.RGB(0, 0, 255))
	tt.Frame()
	if c := at("cyan"); c != (color.RGBA{0, 255, 255, 255}) {
		t.Errorf("the cyan picture shows %v once the other took its color and left it", c)
	}
	if n := len(tt.e.pictures); n > 3 {
		t.Errorf("%d pictures for two elements", n)
	}
	// The element that drew a picture another shows changes color.
	first := NewSignal(style.RGB(0, 255, 255))
	tt = NewTester(func() {
		Row().Children(func() {
			Image(logo).Style(style.Width(30), style.Height(30), style.Dynamic(func() style.Attr { return style.TextColor(first.Get()) })).Label("second")
			Image(logo).Style(style.Width(30), style.Height(30), style.TextColor(style.RGB(0, 255, 255))).Label("cyan")
		})
	}, 100, 100)
	first.Set(style.RGB(255, 0, 255))
	tt.Frame()
	if c := at("cyan"); c != (color.RGBA{0, 255, 255, 255}) {
		t.Errorf("the cyan picture shows %v once the element that drew it changed color", c)
	}
	if c := at("second"); c != (color.RGBA{255, 0, 255, 255}) {
		t.Errorf("the element that drew the picture shows %v after its change of color", c)
	}
}

func TestIconsInAccessibility(t *testing.T) {
	check := MustParseSVG([]byte(checkSrc))
	tt := NewTester(func() {
		Row().Children(func() {
			Icon(check)
			Icon(check).Label("Done")
		})
	}, 100, 50)
	var images []string
	for _, a := range tt.AccessAll() {
		if a.Role == RoleImage {
			images = append(images, a.Name)
		}
	}
	if len(images) != 1 || images[0] != "Done" {
		t.Errorf("images seen: %q", images)
	}
}

func TestPainterDrawsSVGs(t *testing.T) {
	check, logo := MustParseSVG([]byte(checkSrc)), MustParseSVG([]byte(logoSrc))
	img := Render(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *Painter, r Rect) {
			p.Icon(check, Rect{0, 0, 48, 48}, style.RGB(0, 128, 0))
			p.Image(logo, Rect{0, 60, 30, 10}, Contain)
		})
	}, 100, 100, 1)
	if c := img.RGBAAt(18, 34); c.G < 100 || c.R > 50 {
		t.Errorf("the icon is %v", c)
	}
	if c := img.RGBAAt(5, 65); c != (color.RGBA{255, 0, 0, 255}) {
		t.Errorf("the image is %v", c)
	}
}

func TestParseSVGErrors(t *testing.T) {
	if _, err := ParseSVG([]byte("<html/>")); err == nil {
		t.Error("ParseSVG takes a document that is not SVG")
	}
	defer func() {
		if recover() == nil {
			t.Error("MustParseSVG takes a document that is not SVG")
		}
	}()
	MustParseSVG([]byte("nope"))
}

// TestSVGCustomProperties is #1691's repro: a fill of var() draws its
// color, not the black of a fill MyGo did not understand.
func TestSVGCustomProperties(t *testing.T) {
	const plain = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><style>.bg { fill: #ffffff; }</style><rect class="bg" width="100" height="100"/></svg>`
	const custom = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><style>svg { --bg: #ffffff; } .bg { fill: var(--bg); }</style><rect class="bg" width="100" height="100"/></svg>`
	for _, src := range []string{plain, custom} {
		s := MustParseSVG([]byte(src))
		tt := NewTester(func() { Image(s).Style(style.Width(100), style.Height(100)) }, 100, 100)
		if c := tt.Image().RGBAAt(50, 50); c != (color.RGBA{255, 255, 255, 255}) {
			t.Errorf("%s: the center is %v, want white", src, c)
		}
	}
}

func TestSVGUnsupported(t *testing.T) {
	s := MustParseSVG([]byte(`<svg viewBox="0 0 10 10"><rect width="5" height="5" filter="url(#f)"/><image href="a.png" width="5" height="5"/></svg>`))
	if got := s.Unsupported(); !slices.Equal(got, []string{"<image>", "filter"}) {
		t.Errorf("Unsupported() = %q", got)
	}
	for _, src := range []string{squareSrc, checkSrc, logoSrc, schemeSrc, textSrc} {
		if got := MustParseSVG([]byte(src)).Unsupported(); len(got) != 0 {
			t.Errorf("Unsupported() = %q for an SVG drawn whole", got)
		}
	}
	var none *SVG
	if none.Unsupported() != nil {
		t.Error("a nil SVG has something unsupported")
	}
}

func TestSVGImageDisplaysEmbeddedBadgeLogo(t *testing.T) {
	const logo = `<svg viewBox="0 0 4 4"><rect width="4" height="4" fill="#fff"/></svg>`
	badge := `<svg width="60" height="20">
		<rect width="60" height="20" fill="#27272a"/>
		<image x="5" y="3" width="14" height="14" href="data:image/svg+xml,` + url.PathEscape(logo) + `"/>
	</svg>`
	s := MustParseSVG([]byte(badge))
	tt := NewTester(func() { Image(s) }, 60, 20)
	img := tt.Image()
	if c := img.RGBAAt(10, 10); c != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("the embedded logo is %v, want white", c)
	}
	if c := img.RGBAAt(20, 10); c != (color.RGBA{39, 39, 42, 255}) {
		t.Errorf("the badge beside the logo is %v, want #27272a", c)
	}
}

// TestSVGText draws text with the system's fonts, centered where
// text-anchor says.
func TestSVGText(t *testing.T) {
	s := MustParseSVG([]byte(textSrc))
	tt := NewTester(func() {
		Image(s).Style(style.Background(style.RGB(255, 255, 255)))
	}, 200, 60)
	img := tt.Image()
	x0, x1, y0, y1 := 200, 0, 60, 0
	for y := range 60 {
		for x := range 200 {
			if c := img.RGBAAt(x, y); c.B > 200 && c.R < 100 {
				x0, x1, y0, y1 = min(x0, x), max(x1, x+1), min(y0, y), max(y1, y+1)
			}
		}
	}
	if x1 <= x0 {
		t.Fatal("no text drawn")
	}
	// The letters, as wide as 32 pixels' three capitals, stand on the
	// baseline at 40, centered on 100.
	if mid := float32(x0+x1) / 2; mid < 98 || mid > 102 {
		t.Errorf("the text is from x %d to %d: centered on %v, not 100", x0, x1, mid)
	}
	if w := x1 - x0; w < 40 || w > 90 {
		t.Errorf("the text is %d pixels wide", w)
	}
	if y1 < 38 || y1 > 41 || y0 > 22 || y0 < 10 {
		t.Errorf("the text is from y %d to %d, not on the baseline at 40", y0, y1)
	}
}

// TestSVGImage draws an SVG to pixels, fitted, with currentColor.
func TestSVGImage(t *testing.T) {
	s := MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="currentColor"/></svg>`))
	img := s.Image(20, 10, color.NRGBA{G: 255, A: 255})
	if b := img.Bounds(); b.Dx() != 20 || b.Dy() != 10 {
		t.Fatalf("bounds %v, want 20 by 10", b)
	}
	// Fitted in the middle, as preserveAspectRatio's default says.
	if c := img.RGBAAt(10, 5); c != (color.RGBA{G: 255, A: 255}) {
		t.Errorf("the middle is %v, want green", c)
	}
	if c := img.RGBAAt(1, 5); c.A != 0 {
		t.Errorf("beside the square is %v, want nothing", c)
	}
	if c := s.Image(4, 4, nil).RGBAAt(2, 2); c != (color.RGBA{A: 255}) {
		t.Errorf("with no current color, %v, want black", c)
	}
	var none *SVG
	if w, h := none.Size(); w != 0 || h != 0 {
		t.Errorf("a nil SVG's size is %v by %v", w, h)
	}
	if b := none.Image(4, 4, nil).Bounds(); b.Dx() != 4 {
		t.Errorf("a nil SVG's image is %v", b)
	}
	if b := s.Image(-1, 3, nil).Bounds(); !b.Empty() {
		t.Errorf("an image of no pixels is %v", b)
	}
}

// The colors a transition goes through leave no pictures behind: those
// no frame painted lately are forgotten once there are many, and the
// icons still show their own colors.
func TestPicturesOfPastColorsForgotten(t *testing.T) {
	logo := MustParseSVG([]byte(logoSrc))
	col := NewSignal(style.RGB(0, 0, 0))
	tt := NewTester(func() {
		Row().Children(func() {
			Image(logo).Style(style.Width(30), style.Height(30), style.TextColor(style.RGB(0, 255, 255))).Label("still")
			for range 3 {
				Image(logo).Style(style.Width(30), style.Height(30), style.Dynamic(func() style.Attr { return style.TextColor(col.Get()) }))
			}
		})
	}, 200, 100)
	for i := range 200 {
		col.Set(style.RGB(uint8(i), 0, 255))
		tt.Frame()
	}
	if n := len(tt.e.pictures); n > 40 {
		t.Errorf("%d pictures kept after 200 colors", n)
	}
	r := box(t, tt, "still")
	if c := tt.Image().RGBAAt(int(r.X+r.W*25/30), int(r.Y+r.H/2)); c != (color.RGBA{0, 255, 255, 255}) {
		t.Errorf("the icon that stayed shows %v", c)
	}
}

// TestSVGReadmeCardAndBadge verifies end-to-end rendering of SVG patterns
// common in GitHub READMEs: numeric weight in CSS font shorthands, forwards
// @keyframes animations, CSS transform-origin/rotate, and inline SVG images.
func TestSVGReadmeCardAndBadge(t *testing.T) {
	icon := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="#fff"/></svg>`))
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="160" height="80" viewBox="0 0 160 80">
		<style>
			.title { font: 600 14px sans-serif; fill: #2f80ed; }
			.row { opacity: 0; animation: fade 0.3s forwards; }
			@keyframes fade { from { opacity: 0; } to { opacity: 1; } }
		</style>
		<rect width="160" height="80" fill="#000"/>
		<image x="10" y="10" width="16" height="16" href="data:image/svg+xml;base64,` + icon + `"/>
		<text class="title" x="34" y="23">Stats</text>
		<rect class="row" x="10" y="45" width="30" height="20" fill="#0f0"/>
	</svg>`
	s := MustParseSVG([]byte(src))
	if u := s.Unsupported(); len(u) != 0 {
		t.Fatalf("Unsupported() = %q, want empty", u)
	}
	tt := NewTester(func() {
		Image(s).Style(style.Width(160), style.Height(80))
	}, 160, 80)
	img := tt.Image()
	if c := img.RGBAAt(18, 18); c != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("embedded badge icon at (18,18) = %v, want white", c)
	}
	if c := img.RGBAAt(25, 55); c != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("forwards-animated row at (25,55) = %v, want green", c)
	}
	// Title at 14px should have blue ink near y=10..26 and NOT overflow to y=60.
	blueTitle, blueOverflow := 0, 0
	for y := range 80 {
		for x := 34; x < 140; x++ {
			c := img.RGBAAt(x, y)
			if c.B > 180 && c.R < 100 {
				if y <= 32 {
					blueTitle++
				} else if y >= 45 {
					blueOverflow++
				}
			}
		}
	}
	if blueTitle == 0 || blueOverflow > 0 {
		t.Errorf("title blue pixels: in header=%d, overflow below y=45=%d", blueTitle, blueOverflow)
	}
}
