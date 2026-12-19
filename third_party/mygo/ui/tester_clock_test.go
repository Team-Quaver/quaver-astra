package ui

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"golang.org/x/image/font/gofont/gomono"
)

// TestTesterStartsAt starts two Testers' clocks at the same time: a
// drawing that reads the time draws the same pixels in both, byte for
// byte, the first frame painted a frame after the time given.
func TestTesterStartsAt(t *testing.T) {
	start := time.Date(2026, 1, 2, 3, 4, 5, 6_000_000, time.UTC)
	var drawn []time.Time
	view := func() {
		Box().Style(style.Width(60), style.Height(12)).Draw(func(p *Painter, r Rect) {
			drawn = append(drawn, p.Now())
			p.Fill(Rect{r.X + float32(p.Now().UnixMilli()%50), r.Y, 8, r.H}, style.RGB(0, 0, 0), 0)
		})
	}
	shot := func() []byte {
		drawn = nil
		tt := NewTesterWith(view, 100, 20, TesterOptions{Now: start})
		// Every frame moves the clock on by 16 ms, the first too.
		if len(drawn) == 0 || !drawn[0].Equal(start.Add(16*time.Millisecond)) {
			t.Fatalf("the first frame reads %v", drawn)
		}
		before := tt.now
		tt.Advance(1234 * time.Millisecond)
		if d := tt.now.Sub(before); d < 1234*time.Millisecond || d > 1234*time.Millisecond+time.Second/60 {
			t.Fatalf("Advance moved the clock %v", d)
		}
		return tt.Image().Pix
	}
	a, b := shot(), shot()
	if !bytes.Equal(a, b) {
		t.Error("two runs from the same time draw differently")
	}
}

// A Tester's window draws the fonts the app registered, as the app's
// windows do. Go Mono is monospaced, so "iiiiiiii" is as wide as
// "mmmmmmmm" only in it.
func TestATesterDrawsRegisteredFonts(t *testing.T) {
	const family = "MyGo Test Tester Mono"
	if err := RegisterFont(gomono.TTF, family); err != nil {
		t.Fatal(err)
	}
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			for _, s := range []string{"iiiiiiii", "mmmmmmmm"} {
				Text(s).Style(style.Font(family), style.FontSize(20))
			}
		})
	}, 400, 300)
	i, _ := tt.Find("iiiiiiii")
	m, _ := tt.Find("mmmmmmmm")
	if i.W < m.W-0.5 || i.W > m.W+0.5 {
		t.Fatalf("the registered font isn't drawn: %v wide, %v in Go Mono", i.W, m.W)
	}
}
