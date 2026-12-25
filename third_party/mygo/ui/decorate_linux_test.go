//go:build linux && !android

package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"golang.org/x/image/font/gofont/goregular"
)

// TestLinuxUnderlineMatchesFontMetrics checks that ui/decorate.go places
// underlines on Linux using Pango's font underline position and thickness,
// matching GTK 4 labels and text.System.Decorate across scales and sizes,
// while honoring explicit UnderlineOffset and DecorationThickness.
func TestLinuxUnderlineMatchesFontMetrics(t *testing.T) {
	red := style.RGB(255, 0, 0)
	green := style.RGB(0, 200, 0)
	const customFamily = "MyGo Test Underline UI"

	for _, family := range []string{"", customFamily} {
		for _, scale := range []float32{2, 1} {
			for _, sz := range []float32{12, 14, 16, 20, 24} {
				ts := text.New()
				if family == customFamily {
					if err := ts.RegisterFont(goregular.TTF, customFamily); err != nil {
						t.Fatal(err)
					}
				}
				tt := testerOn(ts, func() {
					Column().Style(style.Align(style.Start)).Children(func() {
						Text("Hxg Cancel Settings").Label("plain").Style(
							style.Font(family), style.FontSize(sz),
							style.Underline(true), style.DecorationColor(red),
						)
						Spans([]Span{{
							Text:  "Hxg Cancel Settings",
							Style: style.Of(style.Underline(true), style.DecorationColor(green)),
						}}).Label("fancy").Style(style.Font(family), style.FontSize(sz))
					})
				}, 500, 140)
				tt.SetScale(scale)

				redFills := fillsIn(tt, red)
				greenFills := fillsIn(tt, green)
				if len(redFills) != 1 || len(greenFills) != 1 {
					t.Fatalf("family=%q scale=%v size=%v: %d red fills, %d green fills",
						family, scale, sz, len(redFills), len(greenFills))
				}
				rPlain, _ := tt.Find("plain")
				lPlain := layoutOf(t, tt, "plain")
				below, thick, ok := ts.UnderlineMetrics(lPlain, 0)
				if !ok {
					t.Fatalf("family=%q size=%v: missing UnderlineMetrics", family, sz)
				}
				wantY := float32(math.Round(float64((rPlain.Y + lPlain.Lines[0].Baseline + below) * scale)))
				wantH := max(float32(math.Round(float64(thick*scale))), 1)
				if redFills[0].Rect.Y != wantY || redFills[0].Rect.H != wantH {
					t.Errorf("family=%q scale=%v size=%v: plain underline Y=%v H=%v, want Y=%v H=%v",
						family, scale, sz, redFills[0].Rect.Y, redFills[0].Rect.H, wantY, wantH)
				}
				// Plain Text and fancy Span must agree relative to their own top.
				rFancy, _ := tt.Find("fancy")
				lFancy := layoutOf(t, tt, "fancy")
				plainRel := redFills[0].Rect.Y - float32(math.Round(float64((rPlain.Y+lPlain.Lines[0].Baseline)*scale)))
				fancyRel := greenFills[0].Rect.Y - float32(math.Round(float64((rFancy.Y+lFancy.Lines[0].Baseline)*scale)))
				// Compare directly at the same origin by checking exact pixel top relative to layout origin.
				wantFancyY := float32(math.Round(float64((rFancy.Y + lFancy.Lines[0].Baseline + below) * scale)))
				if greenFills[0].Rect.Y != wantFancyY || greenFills[0].Rect.H != wantH {
					t.Errorf("family=%q scale=%v size=%v: fancy underline Y=%v H=%v, want Y=%v H=%v (rel %v vs %v)",
						family, scale, sz, greenFills[0].Rect.Y, greenFills[0].Rect.H, wantFancyY, wantH, plainRel, fancyRel)
				}
			}
		}
	}

	// Explicit UnderlineOffset and DecorationThickness override the font's metrics.
	ts := text.New()
	if err := ts.RegisterFont(goregular.TTF, customFamily); err != nil {
		t.Fatal(err)
	}
	tt := testerOn(ts, func() {
		Text("Hello").Label("t").Style(
			style.Font(customFamily), style.FontSize(14),
			style.Underline(true), style.DecorationColor(red),
			style.UnderlineOffset(5), style.DecorationThickness(3),
		)
	}, 300, 80)
	tt.SetScale(2)
	fills := fillsIn(tt, red)
	r, _ := tt.Find("t")
	l := layoutOf(t, tt, "t")
	wantY := float32(math.Round(float64((r.Y + l.Lines[0].Baseline + 5) * 2)))
	if len(fills) != 1 || fills[0].Rect.Y != wantY || fills[0].Rect.H != 6 {
		t.Errorf("explicit offset/thickness: %+v, want Y=%v H=6", fills, wantY)
	}

	// A non-fancy Span with a larger font size uses that span's font underline metrics.
	blue := style.RGB(0, 0, 255)
	ttSpan := testerOn(ts, func() {
		Spans([]Span{
			{Text: "small "},
			{Text: "BIG", Style: style.Of(style.FontSize(28), style.Underline(true), style.TextColor(blue))},
		}).Label("sp").Style(style.Font(customFamily), style.FontSize(14))
	}, 400, 100)
	ttSpan.SetScale(2)
	blueFills := fillsIn(ttSpan, blue)
	rSp, _ := ttSpan.Find("sp")
	tn := ttSpan.e.textNode(ttSpan.find("sp"))
	lSp, _, top := tn.layout()
	belowBig, thickBig, ok := ts.UnderlineMetrics(lSp, 6)
	if !ok {
		t.Fatal("missing span UnderlineMetrics")
	}
	wantBigY := float32(math.Round(float64((rSp.Y + top + lSp.Lines[0].Baseline + belowBig) * 2)))
	wantBigH := max(float32(math.Round(float64(thickBig*2))), 1)
	if len(blueFills) != 1 || blueFills[0].Rect.Y != wantBigY || blueFills[0].Rect.H != wantBigH {
		t.Errorf("span underline %+v, want Y=%v H=%v", blueFills, wantBigY, wantBigH)
	}
}
