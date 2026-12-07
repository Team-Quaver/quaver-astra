// The app's geometry and pixels, checked where the benchmark runs: text
// positions follow the system's fonts.

//go:build darwin

package main

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// switchOffDrawn is ui.Switch's off track in the app's theme: its Border,
// SWITCH_OFF, mixed 15% toward its Text.
const switchOffDrawn = 0xb4b9c0

// save writes the tester's last frame to $PNGDIR/name.png, to look at.
func save(tt *ui.Tester, name string) {
	dir := os.Getenv("PNGDIR")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		return
	}
	defer f.Close()
	png.Encode(f, tt.Image())
}

// layoutTolerance is the runner's: how far a channel may be off.
const layoutTolerance = 6

// near reports whether two colors are within the runner's tolerance.
func near(a, b uint32) bool {
	for sh := 0; sh < 24; sh += 8 {
		d := int(a>>sh&0xff) - int(b>>sh&0xff)
		if d > layoutTolerance || d < -layoutTolerance {
			return false
		}
	}
	return true
}

// pixel returns the color of the last frame at window point (x, y).
func pixel(tt *ui.Tester, x, y int) uint32 {
	c := tt.Image().RGBAAt(x, y)
	return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

func at(x, y float32) ui.Point { return ui.Point{X: x, Y: y} }

// navCenter is the center of nav item i.
func navCenter(i int) ui.Point { return at(120, float32(navTop+navStride*i+20)) }

// rowTop returns the window y of the order row showing text, -1 if none.
func rowTop(tt *ui.Tester, text string) float32 {
	r, ok := tt.Find(text)
	if !ok {
		return -1
	}
	return tableTop + tableHeaderHeight + orderRowHeight*float32(math.Floor(float64((r.Y-tableTop-tableHeaderHeight)/orderRowHeight)))
}

func checkUntracked(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once: %v", u)
	}
}

func TestOverviewTexts(t *testing.T) {
	tt := ui.NewTester(appView(30), windowW, windowH)
	save(tt, "app")
	for _, s := range []string{appName, userName, userRole, "Overview", chartTitle, filtersTitle, compareLabel,
		resetLabel, applyLabel, exportLabel, "Day", "Week", "Month", "Paid", "Refunded", "AMOUNT", "3",
		kpis[0].label, kpis[0].value, kpis[2].delta, "#10200", "#10229", "Olivia Schmidt", "$10.00"} {
		if !tt.HasText(s) {
			t.Errorf("no %q", s)
		}
	}
	if tt.HasText("#10230") || tt.HasText(menuItems[0]) || tt.HasText(emptyLabel) {
		t.Error("texts that should not show")
	}
	if tt.Focused(searchPlaceholder) {
		t.Error("the search has the focus at startup")
	}
	checkUntracked(t, tt)
}

func TestGeometry(t *testing.T) {
	tt := ui.NewTester(appView(30), windowW, windowH)
	for _, c := range []struct {
		label string
		want  ui.Rect
	}{
		{"Products", ui.Rect{X: navX, Y: navTop + 3*navStride, W: navWidth, H: navHeight}},
		{searchPlaceholder, ui.Rect{X: searchX, Y: 14, W: searchWidth, H: controlH}},
		{exportLabel, ui.Rect{X: exportX, Y: 14, W: exportWidth, H: controlH}},
		{liveLabel, ui.Rect{X: liveX, Y: liveY, W: switchW, H: switchH}},
		{"AMOUNT", ui.Rect{X: sidebarWidth + contentPadding + sortX, Y: tableTop, W: sortWidth, H: tableHeaderHeight}},
		{resetLabel, ui.Rect{X: resetX, Y: buttonsY, W: buttonWidth, H: controlH}},
		{applyLabel, ui.Rect{X: applyX, Y: buttonsY, W: buttonWidth, H: controlH}},
		{"Day", ui.Rect{X: 690, Y: 234, W: segmentWidth, H: segmentHeight}},
	} {
		if got, ok := tt.Find(c.label); !ok || got != c.want {
			t.Errorf("%s at %+v, want %+v", c.label, got, c.want)
		}
	}
	if r, _ := tt.Find(statusAll[3].label()); !(r.X <= 949 && 949 < r.X+r.W && r.Y <= 384 && 384 < r.Y+r.H) {
		t.Errorf("the Refunded check box at %+v, not around (949, 384)", r)
	}
	if y := rowTop(tt, "#10200"); y != tableTop+tableHeaderHeight {
		t.Errorf("the first order row at y %v", y)
	}
	// The compare switch's track, above its knob: ui.Switch's off track
	// (the theme's Border mixed 15% toward its Text), then PRIMARY once a
	// click at the runner's point turns it on and the knob has slid.
	if got := pixel(tt, 1216, 418); got != switchOffDrawn {
		t.Errorf("the compare switch's track is %06x", got)
	}
	tt.ClickAt(at(1216, 426))
	tt.Advance(time.Second)
	if got := pixel(tt, 1216, 418); !near(got, colPrimary) {
		t.Errorf("after a click at (1216, 426), the compare switch's track is %06x", got)
	}
}

// TestLayoutCheck reads the points of the runner's layout check.
func TestLayoutCheck(t *testing.T) {
	tt := ui.NewTester(appView(300), windowW, windowH)
	tt.MoveTo(at(500, 32))
	for _, c := range [][3]int{
		{120, 600, 0x111827}, {600, 10, 0xffffff}, {252, 400, 0xf3f4f6}, {700, 104, 0xffffff}, {500, 250, 0xffffff},
		{1100, 574, 0xf9fafb}, {1060, 674, 0xffffff}, {200, 232, 0x111827}, {200, 100, 0x1f2937},
	} {
		if got := pixel(tt, c[0], c[1]); !near(got, uint32(c[2])) {
			t.Errorf("(%d, %d) is %06x, want %06x", c[0], c[1], got, c[2])
		}
	}
	lt := ui.NewTester(listView(10_000), windowW, windowH)
	lt.MoveTo(at(500, 900))
	for _, c := range [][3]int{{1100, 22, 0xf9fafb}, {560, 70, 0xffffff}, {560, 122, 0xffffff}, {560, 95, 0xf3f4f6}} {
		if got := pixel(lt, c[0], c[1]); !near(got, uint32(c[2])) {
			t.Errorf("list: (%d, %d) is %06x, want %06x", c[0], c[1], got, c[2])
		}
	}
}

func TestHover(t *testing.T) {
	tt := ui.NewTester(appView(30), windowW, windowH)
	// Nav item 3 from nav item 5.
	tt.MoveTo(navCenter(5))
	tt.MoveTo(navCenter(3))
	if got := pixel(tt, 30, navTop+3*navStride+5); got != colNavHover {
		t.Errorf("hovered nav item is %06x", got)
	}
	if got := pixel(tt, 30, navTop+5); got != colNavActive {
		t.Errorf("the active nav item is %06x", got)
	}
	// Order row 1 from row 3.
	tt.MoveTo(at(760, 596+52*3+26))
	tt.MoveTo(at(760, 596+52+26))
	if got := pixel(tt, 1060, 596+52+10); got != colRowHover {
		t.Errorf("hovered row is %06x", got)
	}
	if got := pixel(tt, 1060, 596+52+51); got != colRowRule {
		t.Errorf("hovered row's rule is %06x", got)
	}
	if got := pixel(tt, 1060, 596+52*3+10); got != colCardBG {
		t.Errorf("row 3 is %06x after the pointer left", got)
	}
	save(tt, "hover")
}

func TestFilter(t *testing.T) {
	tt := ui.NewTester(appView(30), windowW, windowH)
	tt.ClickAt(at(949, 384))
	if tt.Checked("Refunded") || tt.HasText("#10201") {
		t.Fatal("the Refunded check box did not hide #10201")
	}
	if y := rowTop(tt, "#10202"); y != tableTop+tableHeaderHeight+orderRowHeight {
		t.Errorf("#10202 at y %v, not in row 1", y)
	}
	tt.ClickAt(at(949, 384))
	if !tt.HasText("#10201") {
		t.Error("the second click did not show #10201 again")
	}
}

func TestSearch(t *testing.T) {
	tt := ui.NewTester(appView(30), windowW, windowH)
	tt.ClickAt(at(816, 32))
	tt.Type("z")
	for _, s := range tt.Texts() {
		if len(s) > 3 && s[:3] == "#10" {
			t.Fatalf("order %s shows after typing z", s)
		}
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Type("OLIVIA")
	if !tt.HasText("Olivia Schmidt") || tt.HasText("Lucas Kowalski") {
		t.Error("the search is not case-insensitive by customer")
	}
	tt.ClickAt(at(1074, 498)) // Reset
	if !tt.HasText("Lucas Kowalski") || tt.HasText("OLIVIA") {
		t.Error("Reset kept the search")
	}
	checkUntracked(t, tt)
}

func TestSort(t *testing.T) {
	tt := ui.NewTester(appView(30), windowW, windowH)
	first := arranged(ordersOf(30), true)[0].numberText()
	tt.ClickAt(at(sidebarWidth+contentPadding+sortX+90, tableTop+22))
	if y := rowTop(tt, first); y != tableTop+tableHeaderHeight {
		t.Errorf("sorted, %s is at y %v", first, y)
	}
	tt.ClickAt(at(sidebarWidth+contentPadding+sortX+90, tableTop+22))
	if y := rowTop(tt, "#10200"); y != tableTop+tableHeaderHeight {
		t.Errorf("unsorted, #10200 is at y %v", y)
	}
	// Reset brings the order back too.
	tt.ClickAt(at(sidebarWidth+contentPadding+sortX+90, tableTop+22))
	tt.ClickAt(at(1074, 498))
	if y := rowTop(tt, "#10200"); y != tableTop+tableHeaderHeight {
		t.Errorf("after Reset, #10200 is at y %v", y)
	}
}

func TestPages(t *testing.T) {
	tt := ui.NewTester(appView(30), windowW, windowH)
	tt.ClickAt(navCenter(messagesItem))
	if !tt.HasText(messageAt(0).author) || !tt.HasText(messageAt(29).body) || !tt.HasText("Messages") || tt.HasText("#10200") {
		t.Error("nav item 6 does not show the messages")
	}
	save(tt, "messages")
	tt.ClickAt(navCenter(3))
	if !tt.HasText(emptyLabel) || !tt.HasText("Products") {
		t.Error("nav item 3 does not show the empty page")
	}
	if r, _ := tt.Find(emptyLabel); r.Y != topbarHeight+emptyTop || math.Abs(float64(r.X+r.W/2-(sidebarWidth+windowW)/2)) > 0.5 {
		t.Errorf("the empty label at %+v", r)
	}
	tt.ClickAt(navCenter(0))
	if !tt.HasText("#10200") {
		t.Error("the overview did not come back")
	}
}

func TestMenu(t *testing.T) {
	tt := ui.NewTester(appView(30), windowW, windowH)
	tt.ClickAt(at(1148, 32))
	r, ok := tt.Find(menuItems[0])
	if !ok || r.X != menuX+1+menuPadding || r.Y != menuY+1+menuPadding || r.H != menuItemHeight {
		t.Fatalf("the menu's first item at %+v (%v)", r, ok)
	}
	if got := pixel(tt, menuX+menuWidth/2, menuY+1+menuPadding+menuItemHeight/2+10); got != colCardBG {
		t.Errorf("an item not hovered is %06x", got)
	}
	tt.MoveTo(at(menuX+menuWidth/2, menuY+1+menuPadding+menuItemHeight+18))
	if got := pixel(tt, menuX+menuWidth/2, menuY+1+menuPadding+menuItemHeight+28); got != colMenuHover {
		t.Errorf("the hovered item is %06x", got)
	}
	save(tt, "menu")
	tt.ClickAt(at(1148, 32))
	if tt.HasText(menuItems[0]) {
		t.Error("a second click on Export did not close the menu")
	}
	tt.ClickAt(at(1148, 32))
	tt.Click(menuItems[2])
	if tt.HasText(menuItems[0]) {
		t.Error("choosing an item did not close the menu")
	}
}

func TestLive(t *testing.T) {
	tt := ui.NewTester(appView(30), windowW, windowH)
	spinnerAt := func() uint32 { return pixel(tt, spinnerX+12, 32) }
	if spinnerAt() == colPrimary {
		t.Error("the spinner shows at startup")
	}
	tt.ClickAt(at(996, 32))
	tt.Advance(250 * time.Millisecond)
	for k := range kpis {
		if want := kpiValue(k, 2); !tt.HasText(want) {
			t.Errorf("metric %d does not show %s after 250 ms", k, want)
		}
	}
	if spinnerAt() != colPrimary {
		t.Error("the spinner does not show while live is on")
	}
	tt.Advance(time.Second)
	if !tt.HasText(kpiValue(0, 12)) {
		t.Error("the live tick lost its pace")
	}
	tt.ClickAt(at(996, 32))
	tt.Advance(time.Second)
	if !tt.HasText(kpis[0].value) || spinnerAt() == colPrimary {
		t.Error("live off kept the tick or the spinner")
	}
	if tt.FrameRequested() {
		t.Error("frames go on with live off")
	}
}

func TestList(t *testing.T) {
	before := ui.Stats{}
	lt := ui.NewTester(listView(1_000_000), windowW, windowH)
	made := lt.Stats().Made - before.Made
	if made > 800 {
		t.Errorf("a million rows made %d nodes", made)
	}
	if !lt.HasText("#10200") || lt.HasText("#10250") {
		t.Error("the list shows other rows than the first ones")
	}
	if r, _ := lt.Find("AMOUNT"); r.X+r.W != windowW-24 {
		t.Errorf("the list's AMOUNT title at %+v", r)
	}
	lt.ClickAt(at(windowW-24-30, 22))
	first := orderAt(int(listOrder(1_000_000, true)[0])).numberText()
	if r, ok := lt.Find(first); !ok || r.Y > listRowsTop+orderRowHeight {
		t.Errorf("sorted, the first row is not %s", first)
	}
	lt.Scroll(at(640, 400), 0, 52*1000)
	if lt.HasText(first) {
		t.Error("the list keeps rows scrolled out")
	}
	t.Logf("a million rows: %d nodes made at startup", made)
	save(lt, "list")
}

// TestWork reports the work of the probes at 3,000 rows (go test -v).
func TestWork(t *testing.T) {
	tt := ui.NewTester(appView(3000), windowW, windowH)
	report := func(what string, do func()) {
		before := tt.Stats()
		do()
		a := tt.Stats()
		t.Logf("%-34s frames %d bindings %d made %d measured %d arranged %d shaped %d painted %d reused %d moved %d",
			what, a.Frames-before.Frames, a.Bindings-before.Bindings, a.Made-before.Made, a.Measured-before.Measured,
			a.Arranged-before.Arranged, a.Shaped-before.Shaped, a.Painted-before.Painted, a.Reused-before.Reused, a.Moved-before.Moved)
	}
	s := tt.Stats()
	t.Logf("%-34s frames %d made %d", "startup, 3,000 rows", s.Frames, s.Made)
	tt.MoveTo(at(760, 596+52*3+26))
	report("hover order row 1 from row 3", func() { tt.MoveTo(at(760, 596+52+26)) })
	tt.MoveTo(navCenter(5))
	report("hover nav item 3 from item 5", func() { tt.MoveTo(navCenter(3)) })
	report("click Refunded (hide)", func() { tt.ClickAt(at(949, 384)) })
	report("click Refunded (show)", func() { tt.ClickAt(at(949, 384)) })
	report("click AMOUNT (sort)", func() { tt.ClickAt(at(1202, 574)) })
	report("click AMOUNT (unsort)", func() { tt.ClickAt(at(1202, 574)) })
	report("click compare", func() { tt.ClickAt(at(1216, 426)) })
	report("click Export (open)", func() { tt.ClickAt(at(1148, 32)) })
	report("click Export (close)", func() { tt.ClickAt(at(1148, 32)) })
	tt.ClickAt(at(816, 32))
	report("type z in the search", func() { tt.Type("z") })
	report("Backspace", func() { tt.Key(0, ui.KeyBackspace) })
	report("page: overview to messages", func() { tt.ClickAt(navCenter(messagesItem)) })
	report("page: messages to overview", func() { tt.ClickAt(navCenter(0)) })
	tt.ClickAt(at(996, 32))
	report("live: one tick (100 ms)", func() { tt.Advance(100 * time.Millisecond) })
	report("live: a spinner frame (16 ms)", func() { tt.Advance(16 * time.Millisecond) })
	report("scroll 520 DIPs", func() { tt.Scroll(at(760, 720), 0, 520) })
	if testing.Verbose() {
		fmt.Println()
	}
}
