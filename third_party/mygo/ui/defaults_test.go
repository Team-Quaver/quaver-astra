package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// A List, a Tree, a GridView, a Table and a ScrollView are as high as
// what they hold where their parent has the room, as before 1.0: an app
// grows them to fill it.
func TestCollectionsGrowOnlyWhenTold(t *testing.T) {
	rows := func(i int, _ ListRow) { Box().Style(style.Height(20)).Children(func() { Textf("row %d", i) }) }
	for _, tc := range []struct {
		name string
		make func(grow bool) Element
		want float32
	}{
		{"List", func(grow bool) Element {
			l := List(ints(3), self, rows).RowStyle(style.Padding(0)).Label("it")
			if grow {
				l.Style(style.Grow(1))
			}
			return l.Element
		}, 60},
		{"Tree", func(grow bool) Element {
			l := Tree(ints(3), self, func(int) []int { return nil }, func(i int, _ TreeRow) {
				Box().Style(style.Height(20)).Children(func() { Textf("row %d", i) })
			}).RowHeight(20).Label("it")
			if grow {
				l.Style(style.Grow(1))
			}
			return l.Element
		}, 60},
		{"GridView", func(grow bool) Element {
			g := GridView(ints(3), self, rows).CellSize(100, 20).Label("it").Style(style.Padding(0), style.Gap(0))
			if grow {
				g.Style(style.Grow(1))
			}
			return g.Element
		}, 20},
		{"ScrollView", func(grow bool) Element {
			s := ScrollView().Label("it").Children(func() { Box().Style(style.Height(60)) })
			if grow {
				s.Style(style.Grow(1))
			}
			return s
		}, 60},
	} {
		for _, grow := range []bool{false, true} {
			tt := NewTester(func() {
				Column().Style(style.Width(300), style.Height(400)).Children(func() {
					tc.make(grow)
				})
			}, 300, 400)
			want := tc.want
			if grow {
				want = 400
			}
			if a, ok := tt.AccessNamed("it"); !ok || a.Bounds.H != want {
				t.Errorf("%s, grown %v: %v high, want %v", tc.name, grow, a.Bounds.H, want)
			}
		}
	}
	// A table: its header, and its rows.
	tt := NewTester(func() {
		Column().Style(style.Width(300), style.Height(400)).Children(func() {
			Table(ints(3), self, []TableColumn{{Title: "Name"}}, func(i, _ int) { Textf("row %d", i) }).Label("table")
			Text("below")
		})
	}, 300, 400)
	last, below := textBox(tt, "row 2"), textBox(tt, "below")
	if below.Y > last.Y+last.H+tableRowHeight {
		t.Errorf("a table of 3 rows ends at %v: grown, its last row at %v", below.Y, last.Y)
	}
}

// A List, Tree or GridView takes the focus only where it chooses rows or
// items (Select, SelectMany), as before 1.0: Tab passes one choosing
// none, which shows no focus ring. A Table is one stop of Tab either way.
func TestCollectionsTabStopOnlyChoosing(t *testing.T) {
	for _, choose := range []string{"", "Select", "SelectMany"} {
		tt := NewTester(func() {
			Column().Children(func() {
				Button("before")
				l := List(ints(3), self, textRow).RowHeight(20).Label("list").Style(style.Height(80))
				tr := Tree(ints(3), self, func(int) []int { return nil }, func(i int, _ TreeRow) { Textf("item %d", i) }).
					RowHeight(20).Label("tree").Style(style.Height(80))
				g := GridView(ints(3), self, func(i int, _ ListRow) { Textf("cell %d", i) }).CellSize(80, 20).Label("grid").Style(style.Height(80))
				switch choose {
				case "Select":
					l.Select(NewSignal(-1))
					tr.Select(NewSignal(-1))
					g.Select(NewSignal(-1))
				case "SelectMany":
					l.SelectMany(NewSet[int]())
					tr.SelectMany(NewSet[int]())
					g.SelectMany(NewSet[int]())
				}
				Table(ints(3), self, []TableColumn{{Title: "Name"}}, func(i, _ int) { Textf("row %d", i) }).Label("table").Style(style.Height(80))
				Button("after")
			})
		}, 300, 600)
		var stops []string
		if err := tt.Focus("before"); err != nil {
			t.Fatal(err)
		}
		for range 6 {
			tt.Key(0, KeyTab)
			stops = append(stops, focusedName(tt))
		}
		want := "[table after before table after before]"
		if choose != "" {
			want = "[list tree grid table after before]"
		}
		if got := fmt.Sprint(stops); got != want {
			t.Errorf("choosing with %q, Tab stops at %s, want %s", choose, got, want)
		}
		for _, name := range []string{"list", "tree", "grid"} {
			if a, _ := tt.AccessNamed(name); a.Focusable != (choose != "") {
				t.Errorf("choosing with %q, the %s is focusable: %v", choose, name, a.Focusable)
			}
		}
	}
}

// focusedName returns the name of the element with the focus.
func focusedName(tt *Tester) string {
	for _, a := range tt.AccessAll() {
		if a.Focused {
			return a.Name
		}
	}
	return ""
}

// A router's page takes the focus from a press on it, outside its
// controls, as before 1.0: a field in it loses the focus to the page,
// which assistive technology reads as a focusable group named by its
// title, Tab going on into it. Tab passes the page itself.
func TestRouterPageTakesThePress(t *testing.T) {
	r := NewRouter("/")
	r.Transition = PageNone
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			rt.Title("Home")
			TextInput(NewSignal("")).Label("Name")
			Button("Save")
			Box().Style(style.Height(200))
		})
	}, 400, 400)
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(Point{200, 300})
	if a, _ := tt.AccessNamed("Home"); !a.Focusable || !a.Focused {
		t.Fatalf("pressed, the page is focusable %v, focused %v (%q)", a.Focusable, a.Focused, focusedName(tt))
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("Name") {
		t.Fatalf("Tab from the page went to %q, not into it", focusedName(tt))
	}
	tt.Key(0, KeyTab)
	tt.Key(0, KeyTab)
	if !tt.Focused("Name") {
		t.Fatalf("Tab stopped at %q, not passing the page", focusedName(tt))
	}
}

// A sidebar's section that hides and shows has a title as high as its
// arrow, 16, padded 4 above and below, as before 1.0.
func TestSidebarSectionHead(t *testing.T) {
	tt := NewTester(func() {
		Sidebar(NewSignal("a"), func() {
			SidebarSection("Places", NewSignal(true), func() { SidebarItem("a", nil, "A") })
		}).Style(style.Width(200))
	}, 300, 300)
	if a, _ := tt.AccessNamed("Places"); a.Bounds.H < 24 {
		t.Errorf("the section's title is %v high, want 24 or more", a.Bounds.H)
	}
}

// The rows of a tree choosing them are chosen among others, and read as
// one, named by what they show, as before 1.0.
func TestTreeRowsSelectableLeaves(t *testing.T) {
	tt := NewTester(func() {
		Tree(ints(2), self, func(int) []int { return nil }, func(i int, _ TreeRow) {
			Textf("item %d", i)
			Text("note")
		}).Select(NewSignal(0)).RowHeight(24).Label("tree").Style(style.Height(100))
	}, 300, 200)
	row, ok := tt.AccessNamed("item 0 note")
	if !ok || !row.Selectable || !row.Selected || !row.Focusable {
		t.Errorf("the first row: %+v", row)
	}
	for _, a := range tt.AccessAll() {
		if a.Role == RoleText {
			t.Errorf("the text %q of a row reads apart from it", a.Name)
		}
	}
}

// Buttons are as large as their label and padding, as before 1.0: a
// button has a border of 1 around padding of 6 and 14, a primary button
// none, and a button in a toolbar neither a face nor a border, padded 6
// and 10, under what the app styled.
func TestButtonSizes(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Button("Plain").Label("plain")
			PrimaryButton("Prime").Label("prime")
			Toolbar(func() {
				Button("Flat").Label("flat")
				Button("Styled").Label("styled").Style(style.TextColor(style.Palette.Accent))
			})
		})
	}, 400, 300)
	for _, tc := range []struct {
		label, text string
		padX, padY  float32
	}{
		{"plain", "Plain", 15, 7},
		{"prime", "Prime", 14, 6},
		{"flat", "Flat", 10, 6},
		{"styled", "Styled", 10, 6},
	} {
		b, txt := box(t, tt, tc.label), textBox(tt, tc.text)
		if b.W != txt.W+2*tc.padX || b.H != txt.H+2*tc.padY {
			t.Errorf("%s: %vx%v around a label %vx%v, want it %v and %v larger", tc.label, b.W, b.H, txt.W, txt.H, 2*tc.padX, 2*tc.padY)
		}
	}
}

// The segments of a segmented control, and the toggles and buttons of a
// toggle group, read as segments, as before 1.0.
func TestSegmentsReadAsSegments(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Segmented(NewSignal(0), "List", "Grid").Label("View")
			seg := SegmentedBase(NewSignal(0))
			seg.Group.Children(func() { seg.Segment().Label("Day") })
			ToggleGroup(func() {
				Toggle(NewSignal(false), "B").Label("Bold")
				Button("Clear").Label("Clear")
			}).Label("Style")
			Toggle(NewSignal(false), "U").Label("Alone")
		})
	}, 400, 300)
	for _, name := range []string{"List", "Grid", "Day", "Bold", "Clear"} {
		if a, ok := tt.AccessNamed(name); !ok || !a.Segment {
			t.Errorf("%s: found %v, a segment %v", name, ok, a.Segment)
		}
	}
	if a, _ := tt.AccessNamed("Alone"); a.Segment {
		t.Error("a toggle outside a group reads as a segment")
	}
}
