package mobile

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// In a wide window, a Sheet defaults to at most 640 DIPs wide, centered,
// with the scrim covering the whole window and taps beside the panel
// closing it. In a window up to 640 DIPs wide it still spans edge to edge,
// and resizing between narrow and wide updates its width and centering.
func TestSheetWideWindowDefault(t *testing.T) {
	open := ui.NewSignal(true)
	clicks := 0
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)))
		Sheet(open, SheetOptions{Detents: []float32{0.5}}, func() {
			ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("content").OnClick(func() { clicks++ })
		})
	}, 1024, 800)
	defer tt.Close()
	advance(tt, 2*time.Second)

	r, ok := tt.Find("content")
	if !ok {
		t.Fatal("missing sheet content")
	}
	if r.W != defaultSheetMaxWidth || r.X != (1024-defaultSheetMaxWidth)/2 {
		t.Fatalf("1024-wide window: content rect = %v, want X=192 W=640", r)
	}

	// The scrim dims pixels beside the panel on both sides.
	img := tt.Image()
	leftScrim := img.RGBAAt(50, 600)
	rightScrim := img.RGBAAt(970, 600)
	if leftScrim.R >= 250 || rightScrim.R >= 250 || leftScrim != rightScrim {
		t.Errorf("scrim beside panel: left=%v right=%v, want dimmed white on both sides", leftScrim, rightScrim)
	}

	// A tap inside the panel stays inside and reaches content.
	tt.FingerDown(ui.Point{X: 512, Y: 600})
	tt.FingerUp(ui.Point{X: 512, Y: 600})
	if clicks != 1 || !open.Peek() {
		t.Fatalf("tap inside centered panel: clicks=%d open=%v", clicks, open.Peek())
	}

	// Taps to the left and right of the centered panel dismiss it.
	for _, x := range []float32{80, 950} {
		open.Set(true)
		advance(tt, 2*time.Second)
		tt.FingerDown(ui.Point{X: x, Y: 600})
		tt.FingerUp(ui.Point{X: x, Y: 600})
		if open.Peek() {
			t.Errorf("tap beside panel at x=%v left sheet open", x)
		}
		advance(tt, 2*time.Second)
	}

	// Resizing to 1440 keeps 640 centered; resizing to 400 spans edge to edge.
	open.Set(true)
	advance(tt, 2*time.Second)
	tt.Resize(1440, 900)
	tt.Frame()
	if r, _ := tt.Find("content"); r.W != defaultSheetMaxWidth || r.X != (1440-defaultSheetMaxWidth)/2 {
		t.Errorf("1440-wide window: content rect = %v, want X=400 W=640", r)
	}
	tt.Resize(400, 800)
	tt.Frame()
	if r, _ := tt.Find("content"); r.W != 400 || r.X != 0 {
		t.Errorf("400-wide window: content rect = %v, want X=0 W=400", r)
	}
}

// SheetOptions.MaxWidth overrides the default cap: positive caps at that
// width centered (still shrinking to narrower windows), negative removes
// the cap so the panel spans the full window, and 0 or NaN uses the default.
func TestSheetMaxWidthOption(t *testing.T) {
	for _, tc := range []struct {
		name     string
		maxWidth float32
		winW     float32
		wantX    float32
		wantW    float32
	}{
		{"custom narrower in wide window", 480, 1024, 272, 480},
		{"custom narrower in phone window", 480, 400, 0, 400},
		{"custom wider than default", 800, 1024, 112, 800},
		{"negative is full width", -1, 1024, 0, 1024},
		{"positive inf is full width", float32(math.Inf(1)), 1024, 0, 1024},
		{"nan uses default", float32(math.NaN()), 1024, 192, 640},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open := ui.NewSignal(true)
			tt := ui.NewTester(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
				Sheet(open, SheetOptions{Detents: []float32{0.5}, MaxWidth: tc.maxWidth}, func() {
					ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("content")
				})
			}, tc.winW, 800)
			defer tt.Close()
			advance(tt, 2*time.Second)

			r, ok := tt.Find("content")
			if !ok {
				t.Fatal("missing content")
			}
			if r.X != tc.wantX || r.W != tc.wantW {
				t.Errorf("MaxWidth=%v in %v-wide window: got X=%v W=%v, want X=%v W=%v",
					tc.maxWidth, tc.winW, r.X, r.W, tc.wantX, tc.wantW)
			}
		})
	}

	// With negative MaxWidth (full width), a tap near the left edge stays inside.
	open := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
		Sheet(open, SheetOptions{Detents: []float32{0.5}, MaxWidth: -1}, func() {
			ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("content")
		})
	}, 1024, 800)
	defer tt.Close()
	advance(tt, 2*time.Second)
	tt.FingerDown(ui.Point{X: 40, Y: 600})
	tt.FingerUp(ui.Point{X: 40, Y: 600})
	if !open.Peek() {
		t.Error("full-width sheet closed on tap inside left edge")
	}

	// With NoDismiss, a tap beside a centered panel leaves it open.
	openLocked := ui.NewSignal(true)
	ttLocked := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
		Sheet(openLocked, SheetOptions{Detents: []float32{0.5}, NoDismiss: true}, func() {
			ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("content")
		})
	}, 1024, 800)
	defer ttLocked.Close()
	advance(ttLocked, 2*time.Second)
	ttLocked.FingerDown(ui.Point{X: 50, Y: 600})
	ttLocked.FingerUp(ui.Point{X: 50, Y: 600})
	if !openLocked.Peek() {
		t.Error("NoDismiss sheet closed on tap beside panel")
	}
}

// A centered sheet in a wide window works in RTL, drags smoothly, and
// pulling it past its tallest detent fills its bottom without spilling
// into the scrim beside it.
func TestSheetWideWindowBehavior(t *testing.T) {
	open := ui.NewSignal(true)
	red := style.RGB(255, 0, 0)
	panelColor := style.RGB(240, 240, 240)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(red))
		Sheet(open, SheetOptions{Detents: []float32{0.3, 0.6}, Background: panelColor}, func() {
			ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("content")
		})
	}, 1024, 800)
	defer tt.Close()
	tt.SetDirection(ui.RightToLeft)
	advance(tt, 2*time.Second)

	if r, _ := tt.Find("content"); r.X != 192 || r.W != 640 {
		t.Fatalf("RTL 1024-wide window: content rect = %v, want X=192 W=640", r)
	}

	// Pull up past tallest detent: bottom under panel has panelColor,
	// while pixel beside the panel keeps the dimmed red scrim.
	restPanel := tt.Image().RGBAAt(512, 700)
	restScrim := tt.Image().RGBAAt(50, 795)
	tt.FingerDown(ui.Point{X: 512, Y: 650})
	for i := 1; i <= 10; i++ {
		f := float32(i) / 10
		tt.FingerMove(ui.Point{X: 512, Y: 650 - 650*f})
		tt.Advance(16 * time.Millisecond)
	}
	advance(tt, 200*time.Millisecond)
	img := tt.Image()
	if got := img.RGBAAt(512, 797); got != restPanel {
		t.Errorf("pulled past: bottom under centered panel is %v, want %v", got, restPanel)
	}
	if got := img.RGBAAt(50, 795); got == restPanel || got.R <= got.G {
		t.Errorf("pulled past: beside centered panel is %v (rest scrim %v, panel %v)", got, restScrim, restPanel)
	}
	tt.FingerUp(ui.Point{X: 512, Y: 0})
	advance(tt, 2*time.Second)

	// Dragging down and away closes it.
	swipe(tt, ui.Point{X: 512, Y: 400}, ui.Point{X: 512, Y: 790})
	if open.Peek() {
		t.Error("dragged down in wide window, sheet stayed open")
	}
}

// ActionSheet inherits Sheet's centered max width in both Cupertino and
// Material looks, so its rows and Cancel button don't stretch edge to edge
// in wide windows, and tapping beside it closes it.
func TestActionSheetWideWindow(t *testing.T) {
	defer SetLook(Automatic)
	for _, l := range []Look{Cupertino, Material} {
		SetLook(l)
		open := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
			ActionSheet(open, ActionSheetOptions{Title: "Photo", Message: "Choose one"},
				Action{Label: "Share"},
				Action{Label: "Delete", Destructive: true},
			)
		}, 1024, 800)
		advance(tt, 2*time.Second)

		share, ok := tt.Find("Share")
		if !ok {
			tt.Close()
			t.Fatalf("look %d: missing Share row", l)
		}
		if share.W > defaultSheetMaxWidth || share.X < (1024-defaultSheetMaxWidth)/2 {
			tt.Close()
			t.Fatalf("look %d: Share row = %v, expected centered within 640 DIPs", l, share)
		}
		// Tapping beside the centered action sheet closes it.
		tt.FingerDown(ui.Point{X: 80, Y: 650})
		tt.FingerUp(ui.Point{X: 80, Y: 650})
		if open.Peek() {
			tt.Close()
			t.Errorf("look %d: tap beside action sheet left it open", l)
		}
		tt.Close()
	}
}
