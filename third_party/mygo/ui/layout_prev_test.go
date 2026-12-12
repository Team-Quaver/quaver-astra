package ui

import (
	"encoding/json"
	"testing"
)

// prevLayouts are trees MyGo laid out before 1.0, one for each way 1.0's
// layout once differed, and their boxes then, depth first: x, y, width
// and height. Their texts are of fixed widths (fzLayout), a rune half an
// em wide.
var prevLayouts = []struct {
	name  string
	w, h  float32
	tree  string // an fzNode
	boxes [][4]float32
}{
	// Growing from none, a child stops at its MinWidth and leaves the rest to its siblings.
	{"MinWidthOverBasis", 300, 100, `{"Kind":"row","W":{"V":150},"Align":"start","Kids":[{"Kind":"col","H":{"V":10},"MinW":{"V":60},"Grow":1},{"Kind":"col","H":{"V":10},"MinW":{"V":60},"Grow":1},{"Kind":"col","H":{"V":10},"Grow":2}]}`, [][4]float32{{0, 0, 150, 10}, {0, 0, 60, 10}, {60, 0, 60, 10}, {120, 0, 30, 10}}},
	// A child with a Width does not shrink below it where the row is short.
	{"FixedWidthsKeep", 300, 100, `{"Kind":"row","W":{"V":100},"Align":"start","Kids":[{"Kind":"col","W":{"V":80},"H":{"V":10}},{"Kind":"col","W":{"V":80},"H":{"V":10}}]}`, [][4]float32{{0, 0, 100, 10}, {0, 0, 80, 10}, {80, 0, 80, 10}}},
	// A parent shrinks no further than its children with a Width.
	{"ParentCountsFixedWidths", 300, 100, `{"Kind":"row","W":{"V":100},"Align":"start","Kids":[{"Kind":"col","Kids":[{"Kind":"col","W":{"V":80},"H":{"V":10}}]},{"Kind":"col","W":{"V":80},"H":{"V":10}},{"Kind":"text","Text":"xxxx xxxx xxxx"}]}`, [][4]float32{{0, 0, 100, 30}, {0, 0, 80, 10}, {0, 0, 80, 10}, {80, 0, 80, 10}, {160, 0, 20, 30}}},
	// A text shrinks to its widest word beside children that may not.
	{"TextShrinksToItsWidestWord", 300, 100, `{"Kind":"row","W":{"V":150},"Align":"start","Kids":[{"Kind":"col","H":{"V":10},"MinW":{"V":80},"Grow":1},{"Kind":"col","H":{"V":10},"MinW":{"V":80},"Grow":1},{"Kind":"text","Text":"xxxxxx xxxx"}]}`, [][4]float32{{0, 0, 150, 20}, {0, 0, 80, 10}, {80, 0, 80, 10}, {160, 0, 30, 20}}},
	// A column's children keep the height of their content where it is short.
	{"ColumnKeepsNaturalHeights", 300, 200, `{"Kind":"col","W":{"V":50},"H":{"V":100},"Kids":[{"Kind":"text","Text":"xxxx xxxx xxxx xxxx"},{"Kind":"col","H":{"V":80}},{"Kind":"col","Kids":[{"Kind":"col","H":{"V":60}}]}]}`, [][4]float32{{0, 0, 50, 100}, {0, 0, 50, 20}, {0, 20, 50, 80}, {0, 100, 50, 60}, {0, 100, 50, 60}}},
	// Children that grow share the room from none, their content aside.
	{"GrowsFromNone", 300, 100, `{"Kind":"row","W":{"V":300},"Align":"start","Kids":[{"Kind":"text","Text":"xxxxxxxx","Grow":1},{"Kind":"col","W":{"V":50},"H":{"V":10},"Grow":1}]}`, [][4]float32{{0, 0, 300, 10}, {0, 0, 150, 10}, {150, 0, 150, 10}}},
	// A percentage width counts as none in its parent's content size.
	{"PercentWidthsInContentSizes", 300, 100, `{"Kind":"col","Align":"start","Kids":[{"Kind":"row","Kids":[{"Kind":"col","W":{"V":50,"Pct":true},"H":{"V":10}},{"Kind":"col","W":{"V":40},"H":{"V":10}}]}]}`, [][4]float32{{0, 0, 300, 10}, {0, 0, 40, 10}, {0, 0, 0, 10}, {0, 0, 40, 10}}},
	// A text not stretched is as wide as the room it has, up to its whole width.
	{"TextTakesItsRoom", 300, 100, `{"Kind":"col","W":{"V":50},"Align":"start","Kids":[{"Kind":"text","Text":"xxxx xx xxxxxx xx"}]}`, [][4]float32{{0, 0, 50, 20}, {0, 0, 50, 20}}},
	// Basis is the size a child starts from: DIPs, or a percentage of the row.
	{"Basis", 300, 100, `{"Kind":"row","W":{"V":300},"Align":"start","Kids":[{"Kind":"col","H":{"V":10},"Basis":{"V":100}},{"Kind":"col","H":{"V":10},"Basis":{"V":50,"Pct":true},"Grow":1},{"Kind":"col","H":{"V":10},"Basis":{"V":20},"Grow":1}]}`, [][4]float32{{0, 0, 300, 10}, {0, 0, 100, 10}, {100, 0, 165, 10}, {265, 0, 35, 10}}},
	// Shrink shares what the children give up in proportion to it and their bases, 0 none.
	{"Shrink", 300, 100, `{"Kind":"row","W":{"V":200},"Align":"start","Kids":[{"Kind":"col","H":{"V":10},"Basis":{"V":100},"Shrink":2},{"Kind":"col","H":{"V":10},"Basis":{"V":100}},{"Kind":"col","H":{"V":10},"Basis":{"V":100},"Shrink":0}]}`, [][4]float32{{0, 0, 200, 10}, {0, 0, 33.333, 10}, {33.333, 0, 66.667, 10}, {100, 0, 100, 10}}},
}

// TestLayoutAsBefore lays out prevLayouts, and wants their boxes.
func TestLayoutAsBefore(t *testing.T) {
	for _, l := range prevLayouts {
		t.Run(l.name, func(t *testing.T) {
			c := &fzCase{W: l.w, H: l.h, Boxes: l.boxes}
			if err := json.Unmarshal([]byte(l.tree), &c.Root); err != nil {
				t.Fatal(err)
			}
			got := fzLayout(c)
			if i := fzDiffers(c, got); i >= 0 {
				t.Errorf("n%d is %v, want %v", i, got[i], l.boxes[i])
			}
		})
	}
}
