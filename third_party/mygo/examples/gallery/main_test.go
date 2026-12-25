package main

import (
	"math"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// noUntracked fails a test whose views read signals once, outside any
// binding.
func noUntracked(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// Every page shows, from the sidebar, which follows the history.
func TestSidebarNavigation(t *testing.T) {
	g := newGallery("/overview")
	tt := ui.NewTester(g.view, 980, 720)
	check := func(want string) {
		t.Helper()
		if got := g.router.Path(); got != want {
			t.Fatalf("want %s, router at %s, texts %q", want, got, tt.Texts())
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	for _, page := range pages {
		click(page)
		check(pagePath(page))
	}
	// Clicking the page shown adds no entry to the history.
	click("Languages")
	click("Back")
	check("/motion")
	click("Forward")
	check("/languages")
	// The arrows choose among the pages while the sidebar has the focus.
	click("Text")
	tt.Key(0, ui.KeyDown)
	check("/rich-text")
	// The history moves the sidebar's choice.
	g.router.Back()
	tt.Frame()
	check("/text")
	tt.Key(0, ui.KeyDown)
	check("/rich-text")
	noUntracked(t, tt)
}

// Every page makes its elements, and draws a few frames, without a
// signal read outside a binding.
func TestPages(t *testing.T) {
	for _, page := range pages {
		t.Run(page, func(t *testing.T) {
			g := newGallery(pagePath(page))
			tt := ui.NewTester(g.view, 980, 720)
			tt.Advance(100 * time.Millisecond)
			if !tt.HasText(page) {
				t.Errorf("texts %q", tt.Texts())
			}
			noUntracked(t, tt)
		})
	}
}

func TestRowStarAndBreadcrumb(t *testing.T) {
	g := newGallery("/list/42")
	tt := ui.NewTester(g.view, 980, 720)
	for _, want := range []bool{true, false} {
		if err := tt.Click("Starred"); err != nil {
			t.Fatal(err)
		}
		if g.starred.PeekHas(42) != want {
			t.Fatalf("row's star = %v, want %v", g.starred.PeekHas(42), want)
		}
	}
	if err := tt.Click("Next row →"); err != nil {
		t.Fatal(err)
	}
	if got := g.router.Path(); got != "/list/43" {
		t.Fatalf("the link went to %q", got)
	}
	// The path's first crumb goes to the list.
	r, ok := tt.Find("Path")
	if !ok {
		t.Fatal("no path")
	}
	tt.ClickAt(ui.Point{X: r.X + 10, Y: r.Center().Y})
	if got := g.router.Path(); got != "/list" {
		t.Fatalf("the breadcrumb went to %q", got)
	}
	noUntracked(t, tt)
}

func TestListPicksAndOpens(t *testing.T) {
	g := newGallery("/list")
	tt := ui.NewTester(g.view, 980, 720)
	if err := tt.Click("Row 2"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if got := g.router.Path(); got != "/list/3" {
		t.Fatalf("Enter went to %q", got)
	}
	g.router.Back()
	tt.Frame()
	if err := tt.Click("Filter"); err != nil {
		t.Fatal(err)
	}
	tt.Type("99")
	if !tt.HasText("Row 99") || tt.HasExactText("Row 2") {
		t.Errorf("filtered: %q", tt.Texts())
	}
	noUntracked(t, tt)
}

func TestOverviewCounter(t *testing.T) {
	g := newGallery("/overview")
	tt := ui.NewTester(g.view, 980, 720)
	for _, step := range []struct{ click, want string }{{"Increment", "1"}, {"Increment", "2"}, {"Decrement", "1"}} {
		if err := tt.Click(step.click); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second) // the digits roll
		if !tt.HasText(step.want) {
			t.Fatalf("after %s, want %s, texts %q", step.click, step.want, tt.Texts())
		}
	}
	// The live data repaints the sparkline alone.
	before := tt.Stats()
	g.samples.Set([]float64{0.1, 0.5, 0.9})
	tt.Frame()
	if after := tt.Stats(); after.Made != before.Made || after.Measured != before.Measured {
		t.Errorf("new samples made %d nodes and measured %d", after.Made-before.Made, after.Measured-before.Measured)
	}
}

// The Languages page formats numbers and dates in the language chosen in
// its menu.
func TestLanguagesPage(t *testing.T) {
	g := newGallery("/languages")
	g.now.Set(time.Date(2026, 1, 5, 13, 7, 0, 0, time.UTC))
	tt := ui.NewTester(g.view, 980, 1400)
	if err := tt.Click("Language"); err != nil {
		t.Fatal(err)
	}
	tt.ChooseMenuItem("English (en)")
	for _, want := range []string{"1,234,567.891", "Monday, January 5, 2026", "1:07 PM", "January 2026", "12,34,567.891"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	g.language.Set("zh-Hans")
	tt.Frame()
	for _, want := range []string{"2026年1月5日星期一", "2026年1月"} {
		if !tt.HasText(want) {
			t.Errorf("in Chinese, no %q in %q", want, tt.Texts())
		}
	}
	noUntracked(t, tt)
}

// Enter in the Text page's email field opens the dialog it says it does,
// as Open dialog on the Overlays page does.
func TestTextEnterOpensDialog(t *testing.T) {
	g := newGallery("/text")
	tt := ui.NewTester(g.view, 980, 720)
	// The field's label focuses its input.
	if err := tt.Click("Email"); err != nil {
		t.Fatal(err)
	}
	tt.Type("ada@example.com")
	tt.Key(0, ui.KeyEnter)
	if !g.dialog.Peek() || !tt.HasText("A modal dialog") {
		t.Fatalf("after Enter, dialog %v, texts %q", g.dialog.Peek(), tt.Texts())
	}
	for _, label := range []string{"Done", "Overlays", "Open dialog"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if !tt.HasText("A modal dialog") {
		t.Fatalf("after Open dialog, texts %q", tt.Texts())
	}
}

func TestCommandPaletteNavigation(t *testing.T) {
	g := newGallery("/overview")
	tt := ui.NewTester(g.view, 980, 720)
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("rcht")
	tt.Key(0, ui.KeyEnter)
	if g.router.Path() != "/rich-text" {
		t.Fatalf("the command did not go to the page: %s", g.router.Path())
	}
	if g.palette.Open.Peek() {
		t.Fatal("the palette stayed open")
	}
	if err := tt.Click("Go to page…"); err != nil {
		t.Fatal(err)
	}
	tt.Type("charts")
	tt.Key(0, ui.KeyEnter)
	if g.router.Path() != "/charts" {
		t.Fatal(g.router.Path())
	}
}

func TestNonlinearCharts(t *testing.T) {
	g := newGallery("/charts")
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(12)).Children(func() {
			g.latencyChart()
			g.signedChart()
		})
	}, 700, 650)
	point := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing mark %q", label)
		}
		return r
	}
	logGap := math.Abs(float64(point("Local latency").Y - point("Cache latency").Y))
	if err := tt.Click("Logarithmic scale"); err != nil {
		t.Fatal(err)
	}
	linearGap := math.Abs(float64(point("Local latency").Y - point("Cache latency").Y))
	if logGap < 20 || linearGap > 1 {
		t.Fatalf("small samples: log gap %v, linear gap %v", logGap, linearGap)
	}
	before := math.Abs(float64(point("Change +1").Y - point("Change +0").Y))
	if err := tt.Click("c=100"); err != nil {
		t.Fatal(err)
	}
	after := math.Abs(float64(point("Change +1").Y - point("Change +0").Y))
	if after >= before {
		t.Fatalf("a larger linear region did not bring the small change closer to zero: %v -> %v", before, after)
	}
}

// Tasks drag between the columns of the Controls page.
func TestDragTasks(t *testing.T) {
	g := newGallery("/controls")
	tt := ui.NewTester(g.view, 980, 2400)
	from, ok := tt.Find("Write the docs")
	to, ok2 := tt.Find("Done")
	if !ok || !ok2 {
		t.Fatalf("texts %q", tt.Texts())
	}
	tt.Drag(from.Center(), ui.Point{X: to.X + 20, Y: to.Y + 60})
	r, _ := tt.Find("Write the docs")
	if r.X < to.X-20 {
		t.Errorf("the task is at %v, the Done column at %v", r, to)
	}
}

// TestRightToLeft lays the gallery out right to left with the toolbar's
// toggle: the sidebar goes to the right, and comes back.
func TestRightToLeft(t *testing.T) {
	g := newGallery("/overview")
	tt := ui.NewTester(g.view, 980, 720)
	side := func() float32 { r, _ := tt.Find("Overview"); return r.X }
	ltr := side()
	if err := tt.Click("Right to left"); err != nil {
		t.Fatal(err)
	}
	if rtl := side(); rtl < 490 || ltr > 490 {
		t.Errorf("the sidebar's Overview at %v, then %v right to left", ltr, rtl)
	}
	tt.Click("Right to left")
	if side() != ltr {
		t.Errorf("back left to right, at %v", side())
	}
	noUntracked(t, tt)
}

func TestMotionCards(t *testing.T) {
	g := newGallery("/motion")
	tt := ui.NewTester(g.view, 980, 1400)
	// Screen readers find the tiles as buttons.
	for _, name := range tileNames {
		if _, ok := tt.AccessByRole(ui.RoleButton, name); !ok {
			t.Errorf("no button %q", name)
		}
	}
	// A tile flies into its detail view, and back.
	if err := tt.Click("Ocean"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("Ocean at dusk") {
		t.Fatal("no detail view")
	}
	tt.Click("Close")
	tt.Advance(time.Second)
	if tt.HasText("Ocean at dusk") {
		t.Error("the detail view stays")
	}
	// The card turns over: the back takes the click once it faces us.
	tt.Click("Front")
	tt.Advance(2 * time.Second)
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	// The card thrown lands at the far end.
	r, ok := tt.Find("Throw me")
	if !ok {
		t.Fatal("no card to throw")
	}
	c := r.Center()
	tt.PressButton(c, 0, 1)
	for x := float32(10); x <= 180; x += 10 {
		tt.MoveTo(ui.Point{X: c.X + x, Y: c.Y})
	}
	tt.ReleaseButton(ui.Point{X: c.X + 180, Y: c.Y}, 0)
	tt.Advance(2 * time.Second)
	// It shows, and takes the pointer, where it rests.
	tt.MoveTo(ui.Point{X: c.X + 200, Y: c.Y})
	if got := tt.Cursor(); got != s.CursorGrab {
		t.Errorf("the cursor where the card rests is %v", got)
	}
	tt.MoveTo(c)
	if got := tt.Cursor(); got == s.CursorGrab {
		t.Error("the card still shows where it was")
	}
	noUntracked(t, tt)
}

// The Card's padding at its start, 12 after a border of 1, is at its
// right right to left.
func TestCardPaddingFollowsDirection(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		g := newGallery("/overlays")
		g.rtl.Set(rtl)
		tt := ui.NewTester(g.view, 980, 720)
		card, ok := tt.Find("Card")
		text, ok2 := tt.Find("Right-click me")
		if !ok || !ok2 {
			t.Fatalf("rtl %v: card %v, text %v, texts %q", rtl, ok, ok2, tt.Texts())
		}
		start := text.X - card.X
		if rtl {
			start = card.X + card.W - (text.X + text.W)
		}
		if start != 13 {
			t.Errorf("rtl %v: text starts %v from the card's edge, want 13", rtl, start)
		}
		noUntracked(t, tt)
	}
}

// The donut's legend stays inside its card's padding at the widths the
// charts' cards take.
func TestDonutLegendFitsItsCard(t *testing.T) {
	for _, width := range []float32{320, 350, 372} {
		g := newGallery("/charts")
		tt := ui.NewTester(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Start)).Children(func() {
				card("Users by platform", func() { g.donutChart() }).Style(s.Width(width))
			})
		}, 600, 600)
		for _, share := range []string{"46%", "31%", "14%", "9%"} {
			r, ok := tt.Find(share)
			if !ok {
				t.Fatalf("width %v: missing %q, texts %q", width, share, tt.Texts())
			}
			if right := r.X + r.W; right > width-18 {
				t.Errorf("width %v: %q ends at %v, past the card's padding at %v", width, share, right, width-18)
			}
		}
	}
}

// A row picked follows clicks, the arrows and the filter, and Enter
// opens the one picked among the filtered.
func TestListDerivedSelection(t *testing.T) {
	g := newGallery("/list")
	tt := ui.NewTester(g.view, 980, 720)
	picked := func() string {
		t.Helper()
		var got []string
		for _, n := range []string{"Row 2", "Row 3", "Row 99"} {
			if a, ok := tt.AccessNamed(n); ok && a.Selected {
				got = append(got, n)
			}
		}
		return strings.Join(got, ",")
	}
	if err := tt.Click("Row 2"); err != nil {
		t.Fatal(err)
	}
	if got := picked(); got != "Row 2" {
		t.Fatalf("click picked %q", got)
	}
	tt.Key(0, ui.KeyDown)
	if got := picked(); got != "Row 3" {
		t.Fatalf("Down picked %q", got)
	}
	if err := tt.Click("Filter"); err != nil {
		t.Fatal(err)
	}
	tt.Type("99")
	if err := tt.Click("Row 99"); err != nil {
		t.Fatal(err)
	}
	if got := picked(); got != "Row 99" {
		t.Fatalf("filtered row picked %q", got)
	}
	tt.Key(0, ui.KeyEnter)
	if got := g.router.Path(); got != "/list/99" {
		t.Fatalf("Enter went to %q", got)
	}
	noUntracked(t, tt)
}
