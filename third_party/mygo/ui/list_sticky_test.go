package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// laSection is a header of 24 DIPs every 21 rows, which are 30 high.
func laSection(i int) bool { return i%21 == 0 }

func laSectionRow(i int, r ListRow) {
	if laSection(i) {
		Box().Style(style.Height(24), style.Background(style.RGB(200, 200, 200))).Children(func() {
			Textf("Section %d", i/21)
		})
		return
	}
	Box().Style(style.Height(30))
}

// Scrolled to a row, and moving the choice above the view, the row shows
// below its section's header pinned at the top, not under it.
func TestListRowsShowBelowThePinnedHeader(t *testing.T) {
	sel := NewSignal(300)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(2100), self, laSectionRow).Header(laSection).Select(sel).Style(laFlat).RowStyle(laFlat)
	}, 300, 400)
	l.ScrollTo(300, style.Start)
	tt.Frame()
	if r, _ := rowBox(l, 300); r.Y != 24 {
		t.Errorf("ScrollTo(300, Start) put it at %v, not under its section's header", r.Y)
	}
	tt.e.setFocus(l.id, true)
	for k := 1; k <= 5; k++ {
		tt.Key(0, KeyUp)
		if r, _ := rowBox(l, sel.Peek()); sel.Peek() != 300-k || r.Y < 24 {
			t.Fatalf("Up %d times: chose %d, at %v", k, sel.Peek(), r.Y)
		}
	}
}

// Page Down and Page Up go through a list with sections a view at a time,
// over the headers at its ends, and pass no row under the pinned one.
func TestListPagesBelowThePinnedHeader(t *testing.T) {
	for _, c := range []struct {
		name        string
		n           int
		header      func(i int) bool
		first, last int
	}{
		{"a header first", 60, func(i int) bool { return i%20 == 0 }, 1, 59},
		{"a header last", 61, func(i int) bool { return i%20 == 0 }, 1, 59},
		{"two headers in a row", 60, func(i int) bool { return i < 2 || i == 30 || i == 31 || i > 57 }, 2, 57},
	} {
		for _, rowHeight := range []float32{0, 24} {
			sel := NewSignal(c.first)
			var l *ListElement[int, int]
			tt := NewTester(func() {
				l = List(ints(c.n), self, func(i int, r ListRow) {
					Box().Style(style.Height(24))
				}).Header(c.header).Select(sel).Style(laFlat).RowStyle(laFlat)
				if rowHeight > 0 {
					l.RowHeight(rowHeight)
				}
			}, 300, 240)
			tt.e.setFocus(l.id, true)
			// 9 rows show below the header: 7 pages or so are the whole list.
			page := func(k Key, end int) {
				t.Helper()
				seen := map[int]bool{}
				for range 10 {
					for i := range c.n {
						if r, ok := rowBox(l, i); ok && r.Y >= 23.5 && r.Y+r.H <= 240.5 {
							seen[i] = true
						}
					}
					tt.Key(0, k)
					tt.Frame()
				}
				var passed []int
				for i := range c.n {
					if !c.header(i) && !seen[i] {
						passed = append(passed, i)
					}
				}
				if len(passed) > 0 {
					t.Errorf("%s, rows %v high: key %v passed rows %v unseen", c.name, rowHeight, k, passed)
				}
				if !macKeys && sel.Peek() != end {
					t.Errorf("%s, rows %v high: key %v chose %d at the end, want %d", c.name, rowHeight, k, sel.Peek(), end)
				}
			}
			page(KeyPageDown, c.last)
			page(KeyPageUp, c.first)
		}
	}
}

// Page Down goes on past a row taller than the list.
func TestListPagesPastATallRow(t *testing.T) {
	if macKeys {
		t.Skip("Page Down scrolls on macOS")
	}
	sel := NewSignal(0)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(5), self, func(i int, r ListRow) {
			Box().Style(style.Height(500))
		}).Select(sel).Style(laFlat).RowStyle(laFlat)
	}, 300, 240)
	tt.e.setFocus(l.id, true)
	for want := 1; want < 5; want++ {
		if tt.Key(0, KeyPageDown); sel.Peek() != want {
			t.Fatalf("Page Down chose %d, want %d", sel.Peek(), want)
		}
	}
}

// A click on the pinned header reaches it once, though rows come every
// frame.
func TestListPinnedHeaderHandlesAClickOnce(t *testing.T) {
	items := NewSignalFunc(ints(2100), nil)
	clicks := 0
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, func(i int, r ListRow) {
			if laSection(i) {
				Box().Style(style.Height(24), style.Background(style.RGB(200, 200, 200))).Children(func() {
					Textf("Section %d", i/21).OnClick(func() { clicks++ })
				})
				return
			}
			Box().Style(style.Height(30))
		}).Header(laSection).Style(laFlat).RowStyle(laFlat)
	}, 300, 400)
	l.ScrollTo(5*21+15, style.Start)
	tt.Frame()
	more := func() {
		items.Set(ints(len(items.Peek()) + 1))
		tt.Frame()
	}
	more()
	if err := tt.Click("Section 5"); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		more()
	}
	if clicks != 1 {
		t.Errorf("one click on the pinned header: %d", clicks)
	}
}

// Shown where it sticks, an element coming into view, as the focus does,
// leaves the offset; and what is attached to it goes where it sticks.
func TestStickyReveal(t *testing.T) {
	var scroller, cell, tip Element
	tt := NewTester(func() {
		scroller = Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.ScrollX), style.Margin(0, 20)).Children(func() {
			Row().Style(style.Width(600), style.NoShrink(true)).Children(func() {
				cell = Box().Style(style.Width(30), style.Height(30), style.NoShrink(true), style.Position(style.Sticky), style.Left(0))
				AttachTo(cell, Placement{EdgeMargin: -1}, func(panel Element) {
					tip = Box().Style(style.Width(50), style.Height(20))
				})
			})
		})
	}, 200, 100)
	scroller.ScrollTo(100, 0)
	tt.Frame()
	cell.ScrollIntoView(ScrollIntoViewOptions{})
	tt.Frame()
	x, _ := tt.e.scrollOffset(tt.e.x(scroller.node()))
	c := tt.e.shownBox(cell.node())
	if x != 100 || c.X != 20 {
		t.Errorf("revealing the cell stuck at the left scrolled to %v, the cell at %v", x, c.X)
	}
	if p := tt.e.shownBox(tip.node()); p.X != c.X || p.Y != c.Y+30 {
		t.Errorf("attached to the cell at %v, %v, at %v, %v", c.X, c.Y, p.X, p.Y)
	}
}

// Headers are not chosen by Shift-extending across them, Cmd+A, or
// type-ahead, in lists or tables choosing cells.
func TestListHeaderSkippedByRangeAllAndTypeAhead(t *testing.T) {
	names := []string{"Today", "alpha", "beta", "Yesterday", "gamma", "Add"}
	isHeader := func(i int) bool { return i == 0 || i == 3 || i == 5 }

	sel := NewSignal(-1)
	set := NewSet[int]()
	tt := NewTester(func() {
		List(ints(len(names)), self, func(i int, r ListRow) {
			Text(names[i])
		}).RowHeight(24).Select(sel).SelectMany(set).Header(isHeader).RowLabel(func(i int) string { return names[i] })
	}, 300, 300)

	tt.Click("alpha")
	tt.Key(Shift, KeyDown)
	tt.Key(Shift, KeyDown)
	if got := chosenKeys(set); !slices.Equal(got, []int{1, 2, 4}) {
		t.Errorf("Shift+Down across header chose %v, want [1 2 4]", got)
	}
	tt.Click("alpha")
	clickWith(tt, "gamma", Shift)
	if got := chosenKeys(set); !slices.Equal(got, []int{1, 2, 4}) {
		t.Errorf("Shift-click across header chose %v, want [1 2 4]", got)
	}
	tt.Key(Cmd, KeyA)
	if got := chosenKeys(set); !slices.Equal(got, []int{1, 2, 4}) {
		t.Errorf("Cmd+A with headers chose %v, want [1 2 4]", got)
	}
	// Type-ahead skips headers whose label matches ("Today", "Yesterday").
	tt.Click("alpha")
	tt.Key(0, KeyT)
	if sel.Peek() != 1 || !slices.Equal(chosenKeys(set), []int{1}) {
		t.Errorf("type-ahead 't' matched header: sel %d, set %v", sel.Peek(), chosenKeys(set))
	}

	// Table with CellSelect and RowHeader "#" select-all also excludes headers.
	tset := NewSet[int]()
	cells := NewSignal(ColumnRange{})
	cols := []TableColumn{{Title: "#", RowHeader: true, Width: 36, Fixed: true}, {Title: "Name"}}
	t2 := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table(ints(len(names)), self, cols, func(row, col int) {
				if isHeader(row) && col == 0 || !isHeader(row) && col == 1 {
					Text(names[row])
				}
			}).SelectMany(tset).CellSelect(cells).Header(isHeader)
		})
	}, 300, 300)
	t2.Click("alpha")
	t2.Key(Cmd, KeyA)
	if got := chosenKeys(tset); !slices.Equal(got, []int{1, 2, 4}) || !cells.Peek().All {
		t.Errorf("Table Cmd+A with headers: rows %v, cells %+v; want [1 2 4], All=true", got, cells.Peek())
	}
	t2.Click("beta")
	t2.Click("#")
	if got := chosenKeys(tset); !slices.Equal(got, []int{1, 2, 4}) || !cells.Peek().All {
		t.Errorf("Table '#' header click with headers: rows %v, cells %+v; want [1 2 4], All=true", got, cells.Peek())
	}
}

// Tab goes through a section's pinned header where it stands among the
// rows, before the rows of its section, as Shift+Tab goes back: the header
// paints after the rows scrolling under it, but is no last stop.
func TestTabReachesThePinnedHeaderBeforeItsRows(t *testing.T) {
	texts := []*Signal[string]{NewSignal("a"), NewSignal("b")}
	tt := NewTester(func() {
		Column().Children(func() {
			Button("before")
			List(ints(4), self, func(i int, r ListRow) {
				if i%2 == 0 {
					Row().Style(style.Height(24)).Children(func() { Button(fmt.Sprintf("Copy %d", i/2)) })
					return
				}
				TextInput(texts[i/2]).Label(fmt.Sprintf("Text %d", i/2))
			}).Header(func(i int) bool { return i%2 == 0 }).Style(style.Height(300))
			Button("after")
		})
	}, 300, 400)
	want := []string{"Copy 0", "Text 0", "Copy 1", "Text 1", "after"}
	tt.Focus("before")
	for _, name := range want {
		tt.Key(0, KeyTab)
		if !tt.Focused(name) {
			t.Fatalf("Tab: want %q focused, in the order %q", name, want)
		}
	}
	for i := len(want) - 2; i >= 0; i-- {
		tt.Key(Shift, KeyTab)
		if !tt.Focused(want[i]) {
			t.Fatalf("Shift+Tab: want %q focused, in the order %q", want[i], want)
		}
	}
}

// sectionsList is a list of sections of a header and five rows, the
// header a toolbar of one button ("Head 0", "Head 6"…), each row a button
// ("Row 1"…), between two buttons, in a group of one Tab stop when group.
func sectionsList(l **ListElement[int, int], group bool) func() {
	return func() {
		col := Column()
		if group {
			col.FocusGroup(Vertical)
		}
		col.Children(func() {
			Button("before")
			*l = List(ints(18), self, func(i int, r ListRow) {
				if i%6 == 0 {
					Toolbar(func() { Button(fmt.Sprintf("Head %d", i)) }).Style(style.Height(24))
					return
				}
				Button(fmt.Sprintf("Row %d", i)).Style(style.Height(30))
			}).Header(func(i int) bool { return i%6 == 0 }).Style(style.Height(100))
			Button("after")
		})
	}
}

// Scrolled into its second section, the list's pinned header (in a toolbar,
// which leaves by Tab through the window's order) still comes between the
// rows above it, made past the view's top, and the rows of its section: Tab
// and Shift+Tab go through the rows in their items' order.
func TestTabThroughAScrolledListGoesInItsItemsOrder(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(sectionsList(&l, false), 300, 400)
	l.ScrollTo(8, style.Start)
	tt.Frame()
	if r, _ := rowBox(l, 6); r.Y != l.Bounds().Y {
		t.Fatalf("the second section's header at %v; want it pinned at the list's top, %v", r.Y, l.Bounds().Y)
	}
	order := func(back bool) []int {
		var got []int
		mods := Modifiers(0)
		if back {
			mods = Shift
		}
		for range 30 {
			tt.Key(mods, KeyTab)
			var i int
			for _, n := range tt.accessTree().Nodes {
				if n.ID == tt.accessTree().Focus {
					if _, err := fmt.Sscanf(n.Label, "Row %d", &i); err != nil {
						fmt.Sscanf(n.Label, "Head %d", &i)
					}
					if n.Label == "after" || n.Label == "before" {
						return got
					}
				}
			}
			got = append(got, i)
		}
		return got
	}
	tt.Focus("before")
	down := order(false)
	tt.Focus("after")
	up := order(true)
	if len(down) == 0 || !slices.IsSorted(down) || !slices.Contains(down, 6) {
		t.Errorf("Tab went through %v; want the rows made, the pinned header 6 among them, in their items' order", down)
	}
	if slices.Reverse(up); len(up) == 0 || !slices.IsSorted(up) || !slices.Contains(up, 6) {
		t.Errorf("Shift+Tab went through %v backwards; want the rows in their items' order, the header 6 among them", up)
	}
}

// In a group of one Tab stop around the list, the arrows go through its
// rows in their items' order, the pinned header first, as Tab enters it.
func TestAFocusGroupAroundAListTakesItsPinnedHeaderFirst(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(sectionsList(&l, true), 300, 400)
	tt.Frame()
	tt.Focus("before")
	var got []string
	for range 6 {
		tt.Key(0, KeyDown)
		for _, n := range tt.accessTree().Nodes {
			if n.ID == tt.accessTree().Focus {
				got = append(got, n.Label)
			}
		}
	}
	if want := []string{"Head 0", "Row 1", "Row 2", "Row 3"}; len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Errorf("Down from before went through %q; want %q first", got, want)
	}
}

// The rows move by whole device pixels as the list scrolls by parts of
// one; the header pinned at the top does not move at all.
func TestListPinnedHeaderStaysStill(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
		var l *ListElement[int, int]
		tt := NewTester(func() {
			l = List(ints(2100), self, laSectionRow).Header(laSection).Style(laFlat).RowStyle(laFlat)
		}, 300, 400)
		tt.SetScale(scale)
		tt.Frame()
		header := func() []uint8 {
			img := tt.Image()
			return slices.Clone(img.Pix[:img.Stride*int(24*scale)])
		}
		l.ScrollBy(100)
		tt.Frame()
		want := header()
		for i := range 20 {
			l.ScrollBy(0.37)
			tt.Frame()
			if !slices.Equal(header(), want) {
				t.Errorf("at scale %v the header moved, scrolled by %v", scale, 0.37*float32(i+1))
				break
			}
		}
	}
}

// While the next section's header pushes the pinned header out of the top
// of the list, the two meet without a seam, the pushed header never drops
// below the top, and it moves up monotonically even with fractional row
// heights and fractional scroll steps.
func TestListPinnedHeaderPushedFlush(t *testing.T) {
	red := style.RGB(255, 0, 0)
	yellow := style.RGB(255, 255, 0)
	blue := style.RGB(0, 0, 255)
	green := style.RGB(0, 255, 0)
	isRed := func(r, g, b uint8) bool { return r == 255 && g == 0 && b == 0 }
	isYellow := func(r, g, b uint8) bool { return r == 255 && g == 255 && b == 0 }

	for _, rowH := range []float32{30, 33.3} {
		for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
			var l *ListElement[int, int]
			tt := NewTester(func() {
				l = List(ints(100), self, func(i int, r ListRow) {
					switch {
					case i == 0:
						Box().Style(style.Width(style.Fill), style.Height(24), style.Background(red))
					case i == 10:
						Box().Style(style.Width(style.Fill), style.Height(24), style.Background(yellow))
					default:
						Box().Style(style.Width(style.Fill), style.Height(rowH), style.Background(blue))
					}
				}).Header(func(i int) bool { return i == 0 || i == 10 }).Style(laFlat, style.Background(green)).RowStyle(laFlat)
			}, 100, 300)
			tt.SetScale(scale)
			tt.Frame()

			// Start just before section 10's header reaches the bottom of header 0.
			startOff := 24 + 9*rowH - 28
			l.ScrollBy(startOff)
			tt.Frame()

			headerPx := int(24 * scale)
			prevRed := headerPx
			sawPush := false
			sawDone := false
			for step := range 260 {
				l.ScrollBy(0.13)
				tt.Frame()
				img := tt.Image()
				x := img.Bounds().Dx() / 2
				c0 := img.RGBAAt(x, 0)
				if !isRed(c0.R, c0.G, c0.B) && !isYellow(c0.R, c0.G, c0.B) {
					t.Fatalf("rowH=%v scale=%v step=%d: top pixel is %v, header dropped below top", rowH, scale, step, c0)
				}
				redH := 0
				for y := 0; y < img.Bounds().Dy(); y++ {
					c := img.RGBAAt(x, y)
					if !isRed(c.R, c.G, c.B) {
						break
					}
					redH++
				}
				if redH > prevRed {
					t.Fatalf("rowH=%v scale=%v step=%d: red header grew from %dpx to %dpx", rowH, scale, step, prevRed, redH)
				}
				prevRed = redH
				if redH > 0 && redH < headerPx {
					sawPush = true
					// The pixel immediately below the pushed header must be the
					// incoming yellow header, with no blue/green seam.
					if below := img.RGBAAt(x, redH); !isYellow(below.R, below.G, below.B) {
						t.Fatalf("rowH=%v scale=%v step=%d: seam at y=%d (%v), want yellow", rowH, scale, step, redH, below)
					}
				}
				if redH == 0 {
					sawDone = true
					for y := range headerPx {
						if c := img.RGBAAt(x, y); !isYellow(c.R, c.G, c.B) {
							t.Fatalf("rowH=%v scale=%v step=%d: after push, y=%d is %v, want yellow", rowH, scale, step, y, c)
						}
					}
				}
			}
			if !sawPush || !sawDone {
				t.Fatalf("rowH=%v scale=%v: did not exercise push transition (sawPush=%v sawDone=%v)", rowH, scale, sawPush, sawDone)
			}
		}
	}
}
