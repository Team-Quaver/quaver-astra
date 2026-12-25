package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestTabs(t *testing.T) {
	tab := NewSignal(0)
	var tabs *ChoiceElement
	tt := NewTester(func() {
		Column().Children(func() {
			tabs = Tabs(tab, "General", "Appearance", "Advanced")
			TabPanels(tab,
				func() { Text("General panel") },
				func() { Text("Appearance panel") },
				func() {
					for i := range 20 {
						Textf("Advanced %d", i)
					}
				},
			)
		})
	}, 400, 600)
	if !tt.HasText("General panel") || tt.HasText("Appearance panel") || !tt.Checked("General") {
		t.Fatalf("shows %q", tt.Texts())
	}
	tt.Click("Appearance")
	if tab.Peek() != 1 || !tt.HasText("Appearance panel") || tt.HasText("General panel") || !tt.Checked("Appearance") || tt.Checked("General") {
		t.Fatalf("a click: tab %d, shows %q", tab.Peek(), tt.Texts())
	}
	// The arrows choose, round, past the tabs disabled, and the focus
	// follows.
	tabs.Choice(2).Disabled(true)
	tt.Frame()
	for _, step := range []struct {
		key  Key
		want int
	}{{KeyRight, 0}, {KeyLeft, 1}, {KeyEnd, 1}, {KeyHome, 0}, {KeyLeft, 1}} {
		tt.Key(0, step.key)
		if tab.Peek() != step.want || !focused(tt, []string{"General", "Appearance", "Advanced"}[step.want]) {
			t.Fatalf("%v chose %d", step.key, tab.Peek())
		}
	}
	tabs.Choice(2).Disabled(false)
	// Choosing a tab makes only its panel's nodes.
	before := tt.Stats()
	tt.Key(0, KeyRight)
	d := diff(tt.Stats(), before)
	if tab.Peek() != 2 || d.Made != 20 || d.Shaped > 25 {
		t.Errorf("the third tab: tab %d, made %d nodes and shaped %d texts, want its panel's 20", tab.Peek(), d.Made, d.Shaped)
	}
	// The panel's nodes are measured more than once each, as the bounds
	// of the boxes around them change through the layout pass; the tabs
	// are not painted anew but the two whose choice changed.
	if d.Measured > 100 || d.Painted > 35 {
		t.Errorf("the third tab: %+v", d)
	}
	acc := tt.accessTree()
	accessNode(t, acc, platform.RoleTabList, "")
	if n := accessNode(t, acc, platform.RoleTab, "Advanced"); n.States&platform.AccessChecked == 0 {
		t.Errorf("the tab chosen: %+v", n)
	}
	if n := accessNode(t, acc, platform.RoleTab, "General"); n.States&platform.AccessChecked != 0 {
		t.Errorf("a tab not chosen: %+v", n)
	}
	// A choice from elsewhere.
	tab.Set(0)
	tt.Frame()
	if !tt.HasText("General panel") || !tt.Checked("General") {
		t.Errorf("set from outside: %q", tt.Texts())
	}
}

func TestSegmented(t *testing.T) {
	view := NewSignal(0)
	tt := NewTester(func() {
		Column().Style(style.Width(300), style.Align(style.Start)).Children(func() {
			Segmented(view, "List", "Grid", "Columns").FillEqually().Label("View")
			Textf("View %d", view)
		})
	}, 400, 200)
	tt.Click("Grid")
	if view.Peek() != 1 || !tt.HasText("View 1") || !tt.Checked("Grid") {
		t.Fatalf("a click: %d", view.Peek())
	}
	tt.Key(0, KeyRight)
	tt.Key(0, KeyRight)
	if view.Peek() != 0 || !focused(tt, "List") {
		t.Fatalf("Right twice, round: %d", view.Peek())
	}
	// FillEqually: as wide as the parent, the segments sharing the width.
	g, l, cl := box(t, tt, "View"), box(t, tt, "List"), box(t, tt, "Columns")
	if g.W != 300 || l.W != cl.W {
		t.Errorf("filled equally: %v, %v, %v", g, l, cl)
	}
	acc := tt.accessTree()
	accessNode(t, acc, platform.RoleRadioGroup, "View")
	if n := accessNode(t, acc, platform.RoleRadio, "List"); n.States&platform.AccessChecked == 0 {
		t.Errorf("the segment chosen: %+v", n)
	}
	_ = fmt.Sprint
}
