package markdown

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

var (
	asideRed  = style.RGB(230, 0, 0)
	themeBlue = style.RGB(0, 0, 230)
)

// asides colors the links to destinations ending in "aside" red, while
// on says so: a signal, which the view follows.
func asides(on *ui.Signal[bool]) func(dest string) (Color, bool) {
	return func(dest string) (Color, bool) {
		return asideRed, on.Get() && strings.HasSuffix(dest, "aside")
	}
}

// spanColors returns the colors of the spans of block i, by text.
func spanColors(t *testing.T, st *viewState, i int) map[string]Color {
	t.Helper()
	out := map[string]Color{}
	for _, sp := range rvRow(t, st, i).para.spans {
		out[sp.Text] = style.Resolve(sp.Style).TextColor()
	}
	return out
}

// LinkColor leaves Theme.Link to the links given a color of alpha 0,
// code links as the others, and to a link still being written, whose
// destination is not yet whole.
func TestLinkColorNone(t *testing.T) {
	src := "[aside](x:aside) `fn` [writ](x:other"
	o := &Options{
		Theme: &Theme{Link: themeBlue},
		LinkColor: func(dest string) (Color, bool) {
			if dest == "x:aside" {
				return Color{R: 230}, true
			}
			return asideRed, true
		},
		CodeLink: func(code string) (string, bool) { return "x:aside", true },
	}
	var v *ViewElement
	tt := ui.NewTester(func() { v = Stream(src, false, o) }, 700, 400)
	// Revealed, not fading in: a frame reveals a step of it.
	for k := 0; k < 100 && (!v.Revealed().Peek() || tt.FrameRequested()); k++ {
		tt.Advance(time.Second)
	}
	colors := spanColors(t, v.st, 1)
	for _, text := range []string{"aside", "fn", "writ"} {
		if colors[text] != themeBlue {
			t.Errorf("%q colored %v, want Theme.Link's", text, colors[text])
		}
	}
}

// colorPixels counts the pixels of img near c in r, in DIPs at scale s.
func colorPixels(img *image.RGBA, r ui.Rect, s float32, c Color) int {
	n := 0
	for y := int(r.Y * s); y < int((r.Y+r.H)*s); y++ {
		for x := int(r.X * s); x < int((r.X+r.W)*s); x++ {
			p := img.RGBAAt(x, y)
			if absDiff(p.R, c.R) < 40 && absDiff(p.G, c.G) < 40 && absDiff(p.B, c.B) < 40 {
				n++
			}
		}
	}
	return n
}

// tintedPixels counts the pixels of img in r that are c drawn over white
// with at least a quarter of its coverage: an underline a fraction of a
// pixel thick draws faint.
func tintedPixels(img *image.RGBA, r ui.Rect, s float32, c Color) int {
	n := 0
	for y := int(r.Y * s); y < int((r.Y+r.H)*s); y++ {
		for x := int(r.X * s); x < int((r.X+r.W)*s); x++ {
			p := img.RGBAAt(x, y)
			ch := [3][2]float64{{float64(p.R), float64(c.R)}, {float64(p.G), float64(c.G)}, {float64(p.B), float64(c.B)}}
			a := 0.0
			for _, v := range ch {
				if 255-v[1] > 64 {
					a = max(a, (255-v[0])/(255-v[1]))
				}
			}
			ok := a >= 0.25
			for _, v := range ch {
				ok = ok && math.Abs(v[0]-(255-a*(255-v[1]))) <= 24
			}
			if ok {
				n++
			}
		}
	}
	return n
}

// A colored link draws in its color, its underline on hover included,
// and the others in Theme.Link, as LinkColor's answers change.
func TestLinkColorDraws(t *testing.T) {
	on := ui.NewSignal(true)
	o := &Options{Theme: &Theme{Link: themeBlue}, LinkColor: asides(on)}
	tt := ui.NewTester(func() { View("[aside](x:aside) [plain](x:plain)", o) }, 300, 80)
	line, ok := tt.Find("aside plain")
	if !ok {
		t.Fatalf("no links in %q", tt.Texts())
	}
	aside := ui.Rect{X: line.X, Y: line.Y, W: textX("aside"), H: line.H}
	plain := ui.Rect{X: line.X + textX("aside "), Y: line.Y, W: textX("plain"), H: line.H}
	s := float32(tt.Image().Bounds().Dx()) / 300
	// Below the text, where the underline goes.
	under := ui.Rect{X: aside.X, Y: aside.Y + aside.H*0.75, W: aside.W, H: aside.H * 0.5}
	check := func(when string, asideIn, plainIn Color) {
		t.Helper()
		img := tt.Image()
		if colorPixels(img, aside, s, asideIn) == 0 || colorPixels(img, plain, s, plainIn) == 0 {
			t.Errorf("%s: aside has %d pixels in %v, plain %d in %v", when, colorPixels(img, aside, s, asideIn), asideIn, colorPixels(img, plain, s, plainIn), plainIn)
		}
	}
	check("at first", asideRed, themeBlue)
	before := tintedPixels(tt.Image(), under, s, asideRed)
	tt.MoveTo(ui.Point{X: aside.X + aside.W/2, Y: aside.Y + aside.H/2})
	if after := tintedPixels(tt.Image(), under, s, asideRed); after <= before {
		t.Errorf("hovered, the aside's underline has %d pixels in its color, %d before", after, before)
	}
	tt.MoveTo(ui.Point{X: 0, Y: 79})
	on.Set(false)
	tt.Frame()
	check("once LinkColor leaves it", themeBlue, themeBlue)
	if n := colorPixels(tt.Image(), aside, s, asideRed); n > 0 {
		t.Errorf("once LinkColor leaves it, the aside keeps %d pixels in its color", n)
	}
}

// A paragraph's links are colored anew as LinkColor answers otherwise,
// what it reads changing, while the source stays.
func TestLinkColorFollows(t *testing.T) {
	on := ui.NewSignal(false)
	src := "[aside](x:aside) @octocat\n"
	o := &Options{
		Theme:     &Theme{Link: themeBlue},
		Resolve:   func(in parser.Inline) (string, bool) { return "/users/aside", true },
		LinkColor: asides(on),
	}
	tt, st := rvView(t, src, o)
	for _, c := range []struct {
		when string
		on   bool
		want Color
	}{
		{"leaving the links", false, themeBlue},
		{"once it colors them", true, asideRed},
		{"once it leaves them", false, themeBlue},
		{"once it colors them again", true, asideRed},
	} {
		on.Set(c.on)
		tt.Frame()
		colors := spanColors(t, st, 1)
		for _, text := range []string{"aside", "@octocat"} {
			if colors[text] != c.want {
				t.Errorf("%s: %q colored %v, want %v", c.when, text, colors[text], c.want)
			}
		}
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("the view's own writes are reported: %v", w)
	}
}
