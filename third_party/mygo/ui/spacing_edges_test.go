package ui_test

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPhysicalSpacingEdges(t *testing.T) {
	for side, test := range []struct {
		name            string
		padding, margin func(ui.Element, float32) ui.Element
	}{
		{"top", ui.Element.PaddingTop, ui.Element.MarginTop},
		{"right", ui.Element.PaddingRight, ui.Element.MarginRight},
		{"bottom", ui.Element.PaddingBottom, ui.Element.MarginBottom},
		{"left", ui.Element.PaddingLeft, ui.Element.MarginLeft},
	} {
		t.Run(test.name, func(t *testing.T) {
			margin, padding := [4]float32{2, 4, 6, 8}, [4]float32{11, 13, 15, 17}
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Children(func() {
					panel := ui.Column(c).Grow(1).AlignSelf(ui.Stretch).Label("panel").Margin(2, 4, 6, 8).Padding(11, 13, 15, 17)
					panel = test.margin(panel, 10)
					test.padding(panel, 20).Children(func() {
						ui.Box(c).Grow(1).AlignSelf(ui.Stretch).Label("content")
					})
				})
			}, 100, 90)

			margin[side], padding[side] = 10, 20
			panel := ui.Rect{X: margin[3], Y: margin[0], W: 100 - margin[1] - margin[3], H: 90 - margin[0] - margin[2]}
			content := ui.Rect{X: panel.X + padding[3], Y: panel.Y + padding[0], W: panel.W - padding[1] - padding[3], H: panel.H - padding[0] - padding[2]}
			for _, dir := range []ui.Direction{ui.LeftToRight, ui.RightToLeft} {
				tt.SetDirection(dir)
				if got := at(t, tt, "panel"); got != panel {
					t.Errorf("%s panel at %v, want %v", dir, got, panel)
				}
				if got := at(t, tt, "content"); got != content {
					t.Errorf("%s content at %v, want %v", dir, got, content)
				}
			}
		})
	}
}

func TestPhysicalSpacingLogicalPrecedence(t *testing.T) {
	for _, test := range []struct {
		dir            ui.Direction
		panel, content ui.Rect
	}{
		{ui.LeftToRight, ui.Rect{X: 13, W: 68, H: 80}, ui.Rect{X: 28, W: 42, H: 80}},
		{ui.RightToLeft, ui.Rect{X: 19, W: 64, H: 80}, ui.Rect{X: 27, W: 41, H: 80}},
	} {
		t.Run(test.dir.String(), func(t *testing.T) {
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Direction(test.dir).Children(func() {
					ui.Column(c).Grow(1).AlignSelf(ui.Stretch).Label("panel").
						MarginStart(7).MarginLeft(13).MarginRight(17).MarginEnd(19).
						PaddingEnd(5).PaddingLeft(8).PaddingRight(11).PaddingStart(15).
						Children(func() { ui.Box(c).Grow(1).AlignSelf(ui.Stretch).Label("content") })
				})
			}, 100, 80)
			if got := at(t, tt, "panel"); got != test.panel {
				t.Errorf("panel at %v, want %v", got, test.panel)
			}
			if got := at(t, tt, "content"); got != test.content {
				t.Errorf("content at %v, want %v", got, test.content)
			}
		})
	}
}

// Replacing both logical sides leaves physical values in place when the direction changes.
func TestPhysicalSpacingReplacesLogicalEdges(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.Column(c).Grow(1).AlignSelf(ui.Stretch).Label("panel").
				MarginStart(1).MarginEnd(2).MarginLeft(7).MarginRight(11).
				PaddingStart(3).PaddingEnd(4).PaddingLeft(13).PaddingRight(17).
				Direction(ui.RightToLeft).
				Children(func() { ui.Box(c).Grow(1).AlignSelf(ui.Stretch).Label("content") })
		})
	}, 100, 80)
	if got, want := at(t, tt, "panel"), (ui.Rect{X: 7, W: 82, H: 80}); got != want {
		t.Errorf("panel at %v, want %v", got, want)
	}
	if got, want := at(t, tt, "content"), (ui.Rect{X: 20, W: 52, H: 80}); got != want {
		t.Errorf("content at %v, want %v", got, want)
	}
}

func TestPhysicalMarginsWithAutoAndNegativeValues(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.Row(c).Height(20).PaddingX(10).Children(func() {
				box(c, "right", 10, 10).MarginLeft(ui.Auto).MarginRight(-3)
			})
			ui.Row(c).Height(20).PaddingX(10).Children(func() {
				box(c, "left", 10, 10).MarginRight(ui.Auto).MarginLeft(-3)
			})
		})
	}, 100, 80)
	for _, dir := range []ui.Direction{ui.LeftToRight, ui.RightToLeft} {
		tt.SetDirection(dir)
		wantX(t, tt, map[string]float32{"right": 83, "left": 7})
	}
}
