package main

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// near reports whether the pixel at (x, y) is want within the tolerance of
// the runner's layout check.
func near(img *image.RGBA, x, y int, want uint32) bool {
	c := img.RGBAAt(x, y)
	for i, got := range []uint8{c.R, c.G, c.B} {
		w := int(want>>(16-8*i)) & 0xff
		if d := int(got) - w; d > 6 || d < -6 {
			return false
		}
	}
	return true
}

// check fails t where img differs from the colors of points.
func check(t *testing.T, img *image.RGBA, points [][3]int) {
	t.Helper()
	for _, p := range points {
		if !near(img, p[0], p[1], uint32(p[2])) {
			c := img.RGBAAt(p[0], p[1])
			t.Errorf("(%d, %d) is #%02x%02x%02x, want #%06x", p[0], p[1], c.R, c.G, c.B, p[2])
		}
	}
}

// TestApp checks the points of the runner's layout check and the responses
// its probes look for, headless.
func TestApp(t *testing.T) {
	d := newDashboard(scenario{rows: 100})
	tt := ui.NewTester(d.view, windowW, windowH)
	check(t, tt.Image(), [][3]int{
		{120, 600, 0x111827}, {600, 10, 0xffffff}, {252, 400, 0xf3f4f6}, {700, 104, 0xffffff},
		{500, 250, 0xffffff}, {1100, 574, 0xf9fafb}, {1060, 674, 0xffffff}, {200, 232, 0x111827},
		{200, 100, 0x1f2937},
		// The search input, the export button, the switches, a check box.
		{677, 32, colInputBG}, {800, 14, colInputBorder}, {800, 49, colInputBorder},
		{1101, 32, colPrimary}, {1195, 32, colPrimary}, {1148, 14, colPrimary}, {1148, 49, colPrimary},
		{996, 21, colSwitchOff}, {1216, 415, colSwitchOff}, {940, 288, colPrimary}, {957, 288, colPrimary},
	})
	if tt.FramePending() {
		t.Error("the app asks for frames while idle")
	}

	tt.Move(120, 80+3*44+20)
	check(t, tt.Image(), [][3]int{{200, 232, colNavHover}})
	tt.Move(760, 596+52+26)
	check(t, tt.Image(), [][3]int{{200, 232, colSidebarBG}, {270, 674, colRowHover}})

	// The menu: x 1100..1260 from y 54, items of 36 from y 59.
	tt.ClickAt(1148, 32)
	if r, ok := tt.Find(menuItems[0]); !ok || r != (ui.Rect{X: 1105, Y: 59, W: 150, H: 36}) {
		t.Errorf("menu item at %v, shown %v", r, ok)
	}
	tt.Move(1180, 77)
	check(t, tt.Image(), [][3]int{{1150, 54, colRule}, {1259, 100, colRule}, {1150, 171, colRule}, {1180, 77, colMenuHover}, {1240, 113, colCardBG}})
	tt.ClickAt(1148, 32)
	if tt.HasText(menuItems[0]) {
		t.Error("a second click on the button leaves the menu open")
	}

	tt.ClickAt(996, 32)
	tt.Advance(250 * time.Millisecond)
	if !tt.HasText(kpiValue(0, 2)) || !tt.FramePending() {
		t.Errorf("live on: %q, frames %v", tt.Texts()[:12], tt.FramePending())
	}
	tt.ClickAt(996, 32)
	tt.Advance(time.Second)
	if !tt.HasText(kpis[0].value) || tt.FramePending() {
		t.Errorf("live off: frames %v", tt.FramePending())
	}

	tt.ClickAt(949, 384)
	tt.ClickAt(264+848+90, 574)
	tt.ClickAt(1216, 426)
	tt.ClickAt(816, 32)
	tt.Type("oli")
	if d.shown[3] || !d.sorted || !d.compare || d.search != "oli" || tt.HasText("Liam Garcia") {
		t.Errorf("filters %v sorted %v compare %v search %q", d.shown, d.sorted, d.compare, d.search)
	}
	tt.ClickAt(1074, 498)
	if d.shown != [4]bool{true, true, true, true} || d.sorted || d.compare || d.search != "" {
		t.Errorf("after Reset: filters %v sorted %v compare %v search %q", d.shown, d.sorted, d.compare, d.search)
	}

	tt.ClickAt(120, 80+6*44+20)
	if r, _ := tt.Find(messageAt(0).author); r.X != 264+messageTextX || r.Y != 64+contentPadding+messagePadY {
		t.Errorf("first author at %v", r)
	}
	tt.ClickAt(120, 80+2*44+20)
	if r, _ := tt.Find(emptyLabel); r.Y != 64+emptyTop {
		t.Errorf("empty label at %v", r)
	}
}

func TestList(t *testing.T) {
	d := newDashboard(scenario{list: true, rows: 1_000_000})
	tt := ui.NewTester(d.view, windowW, windowH)
	check(t, tt.Image(), [][3]int{{1100, 22, 0xf9fafb}, {560, 70, 0xffffff}, {560, 122, 0xffffff}, {560, 95, 0xf3f4f6}})
	if r, _ := tt.Find(columns[sortColumn]); r.X+r.W != windowW-24 {
		t.Errorf("AMOUNT at %v", r)
	}
	tt.ClickAt(windowW-24-30, 22)
	if want := listOrder(10, true); !d.sorted || d.listIdx[0] == 0 || len(want) != 10 {
		t.Errorf("sorted %v, first row %d", d.sorted, d.listIdx[0])
	}
	tt.Move(760, 44+52+26)
	check(t, tt.Image(), [][3]int{{5, 122, colRowHover}})
	if tt.FramePending() {
		t.Error("the list asks for frames while idle")
	}
}
