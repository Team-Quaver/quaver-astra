package main

import (
	"slices"
	"strings"
	"testing"
)

// The tests of dashboard.rs, ported.

func TestGeometryAddsUp(t *testing.T) {
	content := float32(windowW - sidebarWidth - 2*contentPadding)
	if content != 992 {
		t.Fatalf("content %v", content)
	}
	kpiRow, row2 := float32(kpiWidth*4+gap*3), float32(chartWidth+gap+filtersWidth)
	if kpiRow != content || row2 != content {
		t.Error("the cards do not share the content's width")
	}
	if topbarHeight+contentPadding+kpiHeight+gap+row2Height+gap != tableTop {
		t.Error("the orders do not start at the table's top")
	}
	if plotX+chartSlot*chartBars != 884 || switchX+switchW != 1236 {
		t.Error("the plot or the switch is off")
	}
}

func TestBarsFitThePlot(t *testing.T) {
	for s := range segments {
		for i := range chartBars {
			h := barHeight(s, i)
			if h < 40 || h > plotBottom-plotTop {
				t.Errorf("bar %d %d: %v", s, i, h)
			}
			if previousHeight(s, i) > plotBottom-plotTop {
				t.Errorf("previous bar %d %d: %v", s, i, previousHeight(s, i))
			}
		}
	}
}

func TestOrdersAreStable(t *testing.T) {
	o := orderAt(1)
	if o.status != refunded || o.numberText() != "#10201" {
		t.Errorf("order 1: %+v", o)
	}
	for i, want := range map[int]string{0: "$10.00", 130: "$304.70", 63: "$4,998.97"} {
		if got := orderAt(i).amount(); got != want {
			t.Errorf("order %d: %s, want %s", i, got, want)
		}
	}
}

func TestFiltersHideAndSearch(t *testing.T) {
	o := orderAt(1)
	all := [4]bool{true, true, true, true}
	if !visible(o, all, "") || visible(o, [4]bool{true, true, true, false}, "") {
		t.Error("the status filter is off")
	}
	if !visible(o, all, strings.ToUpper(o.customer)[:3]) || visible(o, all, "zzz") {
		t.Error("the search is off")
	}
}

func TestSortingPutsTheLargestAmountFirst(t *testing.T) {
	sorted := arranged(ordersOf(50), true)
	for i := 1; i < len(sorted); i++ {
		if sorted[i-1].cents < sorted[i].cents {
			t.Fatalf("not sorted at %d", i)
		}
	}
	if sorted[0].number == orderAt(0).number {
		t.Error("sorting kept the first order first")
	}
	if !slices.Equal(arranged(ordersOf(50), false), ordersOf(50)) {
		t.Error("not sorting changed the order")
	}
}

func TestTheListSortsLikeTheTable(t *testing.T) {
	var byAmount []int32
	for _, o := range arranged(ordersOf(200), true) {
		byAmount = append(byAmount, int32(o.number-10200))
	}
	if !slices.Equal(listOrder(200, true), byAmount) || !slices.Equal(listOrder(3, false), []int32{0, 1, 2}) {
		t.Error("the list sorts unlike the table")
	}
}

func TestLiveValuesStartAtTheStartupValue(t *testing.T) {
	for k := range kpis {
		if kpiValue(k, 0) != kpis[k].value || kpiValue(k, 1) == kpiValue(k, 2) {
			t.Errorf("metric %d", k)
		}
	}
	if got := kpiValue(0, 1); got != "$84,481" {
		t.Errorf("kpiValue(0, 1) = %s", got)
	}
}

func TestMessagesAreStable(t *testing.T) {
	if n := len(strings.Split(messageAt(2).body, ". ")); n != 3 {
		t.Errorf("message 2 has %d sentences", n)
	}
	if messageAt(0).time != "08:00" || len(messagesOf(30)) != 30 {
		t.Error("messages are off")
	}
	if pageOf(messagesItem) != pageMessages || pageOf(0) != pageOverview || pageOf(3) != pageEmpty {
		t.Error("pages are off")
	}
}

func TestTheNewControlsFitTheTopBar(t *testing.T) {
	if !(searchX+searchWidth < liveX && liveX+switchW < spinnerX && spinnerX+spinnerSize < exportX) {
		t.Error("the top bar's controls overlap")
	}
	if menuX != exportX || menuX+menuWidth >= windowW || sortX+sortWidth != colAmountEnd {
		t.Error("the menu or the sort title is off")
	}
}

func TestParseArgs(t *testing.T) {
	sc, err := parseArgs([]string{"--scenario", "list", "-_NS_4445425547", "NO", "--rows=1000000"})
	if err != nil || !sc.list || sc.rows != 1_000_000 || sc.title() != "gui-bench list" {
		t.Errorf("%+v %v", sc, err)
	}
	if _, err := parseArgs([]string{"--rows", "x"}); err == nil {
		t.Error("--rows x parsed")
	}
}
