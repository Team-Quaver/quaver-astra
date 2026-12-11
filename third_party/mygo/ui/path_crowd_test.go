package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func fract(x float32) float32 { return x - float32(int(x)) }

// TestGlyphsDrawWhenPathsCrowdTheAtlas paints large faces of light, then
// text in letters of many sizes over them, at the scale of a Retina
// display: the faces' masks filled the mask atlas, which the frame keeps
// for them as it makes room, so the glyphs painted after them found none,
// frame after frame, and the text showed with letters missing, their
// advances kept. Paths draw on the CPU when the atlas has no room
// (pathSpill); glyphs cannot: the frame's last paint has the large paths
// give the atlas up to them, and every letter shows, in every frame.
func TestGlyphsDrawWhenPathsCrowdTheAtlas(t *testing.T) {
	const w, h = 1728, 1084
	var words []string
	for size := 14; size <= 58; size += 4 {
		words = append(words, "abcdefghijklmnopqrstuvwxyz ABCDEFGHIJKLMNOPQRSTUVWXYZ 0123456789")
	}
	view := func(faces int) func() {
		return func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(244, 239, 230))).Draw(func(p *Painter, r Rect) {
				for i := range faces {
					k := float32(i)
					var face Path
					face.MoveTo(w*fract(0.13+k*0.618), h*fract(0.71+k*0.382)).
						LineTo(w*fract(0.57+k*0.414), h*fract(0.29+k*0.732)).
						LineTo(w*fract(0.91+k*0.236), h*fract(0.47+k*0.577)).Close()
					p.FillPathGradient(&face, LinearGradient{From: style.RGBA(255, 255, 255, 0.5), To: style.RGBA(232, 224, 208, 0.5), Angle: 37 * k})
				}
				y := float32(20)
				for i, s := range words {
					size := float32(14 + 4*i)
					p.Text(p.ShapeText(s, style.FontSize(size), 0), 20, y, style.RGB(0, 0, 0))
					y += size * 1.3
				}
			})
		}
	}
	ink := func(tt *Tester) int {
		img := tt.Image()
		n := 0
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] < 100 && img.Pix[i+1] < 100 && img.Pix[i+2] < 100 {
				n++
			}
		}
		return n
	}
	alone := NewTester(view(0), w, h)
	alone.SetScale(2)
	alone.Frame()
	want := ink(alone)
	if want == 0 {
		t.Fatal("the text alone shows no ink")
	}
	tt := NewTester(view(12), w, h)
	tt.SetScale(2)
	for frame := 1; frame <= 3; frame++ {
		tt.Frame()
		if got := ink(tt); got < want*98/100 {
			t.Errorf("frame %d: the text over the faces shows %d dark pixels, %d alone: letters are missing", frame, got, want)
		}
	}
}
