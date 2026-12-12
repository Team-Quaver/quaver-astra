package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// layerRoots returns the roots of the window's layers, bottom first.
func layerRoots(tt *Tester) []nodeID {
	var ids []nodeID
	for _, l := range tt.e.layers {
		ids = append(ids, l.root)
	}
	return ids
}

// TestOptionsAreKeyedByTheirInput: a combobox's options keep their
// panel while they show, and another combobox's are another panel.
func TestOptionsAreKeyedByTheirInput(t *testing.T) {
	var panels [2]nodeID
	tt := NewTester(func() {
		for i, label := range []string{"one", "two"} {
			cb := ComboboxBase(NewSignal(""))
			cb.Input.Label(label)
			cb.Popup(func(panel Element) {
				panels[i] = panel.id
				cb.Item(label + "-a").Children(func() { Text(label + "-a") })
			})
		}
	}, 400, 300)
	tt.Click("one")
	if panels[0] == 0 || !tt.HasText("one-a") {
		t.Fatal("the options do not show")
	}
	first, gen := panels[0], tt.e.n(panels[0]).gen
	tt.Frame()
	tt.Type("o")
	if !tt.e.alive(first, gen) || panels[0] != first {
		t.Fatal("the options did not keep their panel while they show")
	}
	tt.Key(0, KeyEscape)
	tt.Click("two")
	if panels[1] == 0 || !tt.HasText("two-a") {
		t.Fatal("the second input's options do not show")
	}
	if panels[1] == first && tt.e.alive(first, gen) {
		t.Error("the second input's options took the first's panel")
	}
}

// TestPopoverIsKeyedByItsOpener: an open popover keeps its layer and
// panel across frames, and another opener's popover is a new one.
func TestPopoverIsKeyedByItsOpener(t *testing.T) {
	first, second := NewSignal(true), NewSignal(false)
	var panels [2]nodeID
	tt := NewTester(func() {
		one, two := Button("one"), Button("two")
		Popover(one, first, func(p Element) { panels[0] = p.id; p.Label("first") })
		Popover(two, second, func(p Element) { panels[1] = p.id; p.Label("second") })
	}, 400, 300)
	roots := layerRoots(tt)
	if len(roots) != 1 || panels[0] == 0 {
		t.Fatalf("the open popover shows %d layers", len(roots))
	}
	gen := tt.e.n(panels[0]).gen
	tt.Frame()
	if r := layerRoots(tt); len(r) != 1 || r[0] != roots[0] || !tt.e.alive(panels[0], gen) {
		t.Fatal("the popover did not keep its layer and its panel while it shows")
	}
	first.Set(false)
	second.Set(true)
	tt.Frame()
	for tt.Animating() {
		tt.Frame()
	}
	r := layerRoots(tt)
	if len(r) != 1 || panels[1] == 0 {
		t.Fatalf("the second popover shows %d layers", len(r))
	}
	if r[0] == roots[0] && tt.e.alive(panels[0], gen) || panels[1] == panels[0] && tt.e.alive(panels[0], gen) {
		t.Error("the second opener's popover took the first's")
	}
}

// TestTwoPopoversOnOneAnchor: two popovers open on one anchor in the same
// frame, as a row's menu and its hover card, are two layers with a panel
// each, and one closing leaves the other as it was (#2634).
func TestTwoPopoversOnOneAnchor(t *testing.T) {
	move, card := NewSignal(true), NewSignal(true)
	var panels [2]nodeID
	tt := NewTester(func() {
		row := Box().Label("row").Style(style.Width(100), style.Height(30))
		Popover(row, move, func(p Element) { panels[0] = p.id; Text("Move to project") })
		PopoverBase(row, card, func(p Element) { panels[1] = p.id; Text("Hover card") })
	}, 400, 300)
	if r := layerRoots(tt); len(r) != 2 || r[0] == r[1] {
		t.Fatalf("the two open popovers show layers %v, want two", r)
	}
	if panels[0] == 0 || panels[1] == 0 || panels[0] == panels[1] {
		t.Fatalf("the two popovers have panels %v, want one each", panels)
	}
	if !tt.HasText("Move to project") || !tt.HasText("Hover card") {
		t.Fatalf("shows %q, want both popovers' text", tt.Texts())
	}
	gen := tt.e.n(panels[1]).gen
	move.Set(false)
	tt.Frame()
	for tt.Animating() {
		tt.Frame()
	}
	if tt.HasText("Move to project") || !tt.HasText("Hover card") {
		t.Errorf("shows %q once the first closed, want the hover card alone", tt.Texts())
	}
	if len(layerRoots(tt)) != 1 || !tt.e.alive(panels[1], gen) {
		t.Error("the hover card did not keep its layer and its panel as the other popover closed")
	}
}

// TestTipIsKeyedByItsOpener: a tip keeps what TooltipBase made while it
// shows, and the next element's tip is made anew.
func TestTipIsKeyedByItsOpener(t *testing.T) {
	var tips [2]nodeID
	tt := NewTester(func() {
		Column().Children(func() {
			for i, label := range []string{"one", "two"} {
				b := Button(label)
				TooltipBase(b, "tip of "+label, func(tip Element) { tips[i] = tip.id; Text("tip of " + label) })
			}
		})
	}, 400, 300)
	// The keyboard focus shows the tip at once.
	tt.Key(0, KeyTab)
	if tips[0] == 0 || !tt.HasText("tip of one") {
		t.Fatal("the focus shows no tip")
	}
	first, gen := tips[0], tt.e.n(tips[0]).gen
	tt.Frame()
	if !tt.e.alive(first, gen) || !tt.HasText("tip of one") {
		t.Fatal("the tip did not keep what it made while it shows")
	}
	tt.Key(0, KeyTab)
	if tips[1] == 0 || !tt.HasText("tip of two") || tt.HasText("tip of one") {
		t.Fatalf("the focus shows no tip for the second element; texts %q", tt.Texts())
	}
	if tips[1] == first && tt.e.alive(first, gen) {
		t.Error("the second element's tip took the first's")
	}
}
