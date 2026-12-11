//go:build !js

package mygo

import (
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/wait"
)

// NewTabs needs a tab, and every tab a window; on a desktop, which has
// no tab bar, the tabs' windows stay windows and the first one shows.
func TestNewTabs(t *testing.T) {
	if _, err := NewTabs(); err == nil {
		t.Fatal("NewTabs with no tabs said nothing")
	}
	if _, err := NewTabs(TabItem{Title: "Home"}); err == nil {
		t.Fatal("NewTabs with a tab of no window said nothing")
	}
	home, _ := testWindow(t, WindowOptions{Title: "Home", Hidden: true})
	web, _ := testWindow(t, WindowOptions{Title: "Web", Hidden: true})
	tabs, err := NewTabs(
		TabItem{Title: "Home", Window: home},
		TabItem{Title: "Web", Window: web},
	)
	if err != nil {
		t.Fatal(err)
	}
	if tabs.Selected() != 0 {
		t.Fatalf("the tab chosen is %d", tabs.Selected())
	}
	waitFor(t, "the first tab's window to show", func() bool { return home.IsVisible() })

	// Select shows the tab's window, and leaves out-of-range choices
	// alone.
	tabs.Select(1)
	waitFor(t, "the second tab's window to show", func() bool { return web.IsVisible() })
	if tabs.Selected() != 1 {
		t.Fatalf("the tab chosen is %d", tabs.Selected())
	}
	tabs.Select(-1)
	tabs.Select(5)
	if tabs.Selected() != 1 {
		t.Fatalf("an out-of-range select chose %d", tabs.Selected())
	}
	tabs.SetBadge(1, "3")

	// The tab bar's choice comes back through OnSelect, until it is
	// turned off; a choice of the tab already chosen says nothing.
	chose := make(chan int, 4)
	off := tabs.OnSelect(func(i int) { chose <- i })
	onMain(func() { tabsHandler{t: tabs}.TabSelected(0) })
	if i := wait.For(t, "the tab's choice", chose); i != 0 || tabs.Selected() != 0 {
		t.Fatalf("chose %d, selected %d", i, tabs.Selected())
	}
	onMain(func() { tabsHandler{t: tabs}.TabSelected(0) })
	if n := len(chose); n != 0 {
		t.Fatalf("%d events for the tab already chosen", n)
	}
	off()
	onMain(func() { tabsHandler{t: tabs}.TabSelected(1) })
	if n := len(chose); n != 0 {
		t.Fatalf("%d events after off", n)
	}
}

// A tab's title is set, and an index that is not a tab is left alone.
func TestTabsSetTitle(t *testing.T) {
	home, _ := testWindow(t, WindowOptions{Title: "Home", Hidden: true})
	web, _ := testWindow(t, WindowOptions{Title: "Web", Hidden: true})
	tabs, err := NewTabs(
		TabItem{Title: "Home", Window: home},
		TabItem{Title: "Web", Window: web},
	)
	if err != nil {
		t.Fatal(err)
	}
	tabs.SetTitle(1, "Search")
	if got := onMainValue(func() string { return tabs.items[1].Title }); got != "Search" {
		t.Errorf("the second tab's title is %q, want %q", got, "Search")
	}
	tabs.SetTitle(-1, "Nothing")
	tabs.SetTitle(5, "Nothing")
	if got := onMainValue(func() string { return tabs.items[1].Title }); got != "Search" {
		t.Errorf("a title for an index that is not a tab changed the second tab's title to %q", got)
	}
}

// On a desktop, which has no stack of screens, Push shows the child and
// Pop closes it.
func TestWindowPushPop(t *testing.T) {
	parent, _ := testWindow(t, WindowOptions{Title: "List"})
	child, _ := testWindow(t, WindowOptions{Title: "Detail", Hidden: true})
	parent.Push(child)
	waitFor(t, "the pushed window to show", func() bool { return child.IsVisible() })
	child.Pop()
	waitFor(t, "the popped window to close", func() bool { return !slices.Contains(Windows(), child) })
	if child.native != nil {
		t.Fatal("the popped window is still attached")
	}
}

// On a desktop, which has no native sheet, PresentSheet shows the child and
// Dismiss closes it; Detent and OnDetent track detent changes.
func TestPresentSheetDismiss(t *testing.T) {
	parent, _ := testWindow(t, WindowOptions{Title: "Main"})
	child, _ := testWindow(t, WindowOptions{Title: "Sheet", Hidden: true})
	sheet := PresentSheet(parent, child, SheetOptions{Detents: []float64{0.5, 1}})
	waitFor(t, "the sheet window to show", func() bool { return child.IsVisible() })
	if sheet.Window() != child {
		t.Fatal("sheet.Window() != child")
	}
	if sheet.Detent() != 0 {
		t.Fatalf("initial detent = %d, want 0", sheet.Detent())
	}

	got := make(chan int, 4)
	off := sheet.OnDetent(func(i int) { got <- i })
	onMain(func() { sheetHandler{s: sheet}.SheetDetent(1) })
	if d := <-got; d != 1 || sheet.Detent() != 1 {
		t.Fatalf("detent = %d (reported %d), want 1", sheet.Detent(), d)
	}
	// Duplicate detent fires nothing.
	onMain(func() { sheetHandler{s: sheet}.SheetDetent(1) })
	if len(got) != 0 {
		t.Fatalf("duplicate detent fired %d times", len(got))
	}
	off()
	onMain(func() { sheetHandler{s: sheet}.SheetDetent(0) })
	if len(got) != 0 {
		t.Fatalf("detent after off fired %d times", len(got))
	}

	sheet.SetDetent(1)
	if sheet.Detent() != 1 {
		t.Fatalf("after SetDetent(1), detent = %d", sheet.Detent())
	}
	sheet.SetDetent(-1)
	sheet.SetDetent(5)
	if sheet.Detent() != 1 {
		t.Fatalf("out-of-range SetDetent changed detent to %d", sheet.Detent())
	}

	sheet.Dismiss()
	waitFor(t, "the dismissed sheet to close", func() bool { return !slices.Contains(Windows(), child) })
	if child.native != nil {
		t.Fatal("the dismissed sheet is still attached")
	}
}

func TestNormalizeSheetDetents(t *testing.T) {
	cases := []struct {
		in   []float64
		want []float64
	}{
		{nil, []float64{1}},
		{[]float64{0, -0.5, math.NaN(), math.Inf(1)}, []float64{1}},
		{[]float64{0.5, 1.5}, []float64{0.5, 1}},
		{[]float64{1, 0.4}, []float64{1, 0.4}},
	}
	for _, c := range cases {
		if got := normalizeSheetDetents(c.in); !slices.Equal(got, c.want) {
			t.Errorf("normalizeSheetDetents(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
