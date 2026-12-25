package ui

import (
	"image/color"
	"slices"
	"testing"

	sty "github.com/egoist/mygo/style"
)

var (
	zRed   = sty.RGB(255, 0, 0)
	zGreen = sty.RGB(0, 255, 0)
	zBlue  = sty.RGB(0, 0, 255)
)

// isBackground reports whether c is the window's white background.
func isBackground(c color.RGBA) bool { return c == color.RGBA{255, 255, 255, 255} }

// isColor reports whether c is the opaque color want.
func isColor(c color.RGBA, want sty.Color) bool {
	return c.R == want.R && c.G == want.G && c.B == want.B && c.A == 255
}

// A stack of overlapping avatars, the first on top: each paints over the
// one after it and takes the pointer there, while the focus, assistive
// technology and the layout keep the tree's order.
func TestZIndexAvatars(t *testing.T) {
	var clicks [3]int
	var avatars [3]Element
	z := NewSignal(true)
	names := []string{"Ada", "Bob", "Cy"}
	tt := NewTester(func() {
		Row().Children(func() {
			for i, col := range []sty.Color{zRed, zGreen, zBlue} {
				st := sty.Of(sty.Width(32), sty.Height(32), sty.NoShrink(true), sty.Background(col))
				if i > 0 {
					st = sty.Of(st, sty.Margin(0, 0, 0, -16))
				}
				zi := int(3 - i)
				avatars[i] = Box().Label(names[i]).Focusable().Style(st, sty.When(z, sty.ZIndex(zi))).OnClick(func() { clicks[i]++ })
			}
		})
	}, 100, 40)
	layout := func() [3]float32 {
		var r [3]float32
		for i, n := range names {
			r[i] = box(t, tt, n).X
		}
		return r
	}
	if l := layout(); l != [3]float32{0, 16, 32} {
		t.Fatalf("the avatars are at %v", l)
	}
	img := tt.Image()
	for _, at := range []struct {
		x    int
		want sty.Color
	}{{8, zRed}, {24, zRed}, {40, zGreen}, {56, zBlue}} {
		if c := img.RGBAAt(at.x, 16); !isColor(c, at.want) {
			t.Errorf("at %d the avatars paint %v, want %v", at.x, c, at.want)
		}
	}
	tt.ClickAt(Point{24, 16}) // Ada over Bob
	tt.ClickAt(Point{40, 16}) // Bob over Cy
	if clicks != [3]int{1, 1, 0} {
		t.Errorf("clicks where the avatars overlap: %v, want [1 1 0]", clicks)
	}
	var read []string
	for _, n := range tt.accessTree().Nodes {
		if slices.Contains(names, n.Label) {
			read = append(read, n.Label)
		}
	}
	if !slices.Equal(read, names) {
		t.Errorf("assistive technology reads %v", read)
	}
	want := []nodeID{avatars[0].node(), avatars[1].node(), avatars[2].node()}
	if order := tt.e.focusOrder(); !slices.Equal(order, want) {
		t.Errorf("Tab goes %v, want the tree's order %v", order, want)
	}

	// Without the z-index, the later one is on top, and nothing else
	// changes.
	z.Set(false)
	tt.Frame()
	if l := layout(); l != [3]float32{0, 16, 32} {
		t.Errorf("without their z-index, the avatars moved to %v", l)
	}
	if c := tt.Image().RGBAAt(24, 16); !isColor(c, zGreen) {
		t.Errorf("without a z-index, the overlap paints %v", c)
	}
}

// Siblings with the same z-index paint in the tree's order; a higher one
// paints above, and a negative one under its siblings, still over its
// parent's background.
func TestZIndexOrder(t *testing.T) {
	type kid struct {
		z   int
		abs bool
	}
	cases := []struct {
		name string
		kids []kid
		want sty.Color // painted where all overlap
	}{
		{"equal, the last on top", []kid{{1, false}, {1, false}, {1, false}}, zBlue},
		{"higher over absolute", []kid{{1, false}, {0, true}, {0, false}}, zRed},
		{"negative under the rest", []kid{{0, false}, {0, false}, {-1, false}}, zGreen},
		{"the highest absolute", []kid{{2, true}, {1, false}, {0, false}}, zRed},
	}
	for _, tc := range cases {
		var hits []int
		tt := NewTester(func() {
			Box().Style(sty.Width(60), sty.Height(60), sty.Background(sty.RGB(9, 9, 9))).Children(func() {
				for i, k := range tc.kids {
					st := sty.Of(sty.Width(40), sty.Height(40), sty.Background([]sty.Color{zRed, zGreen, zBlue}[i]), sty.ZIndex(k.z))
					if k.abs {
						st = sty.Of(st, sty.Position(sty.Absolute), sty.Top(0), sty.Left(0))
					} else {
						st = sty.Of(st, sty.Margin(0, 0, -40, 0)) // all on top of each other
					}
					Box().Style(st).OnClick(func() { hits = append(hits, i) })
				}
			})
		}, 60, 60)
		if c := tt.Image().RGBAAt(20, 20); !isColor(c, tc.want) {
			t.Errorf("%s: paints %v, want %v", tc.name, c, tc.want)
		}
		tt.ClickAt(Point{20, 20})
		want := slices.Index([]sty.Color{zRed, zGreen, zBlue}, tc.want)
		if !slices.Equal(hits, []int{want}) {
			t.Errorf("%s: the click goes to %v, want %d, which paints on top", tc.name, hits, want)
		}
	}
	tt := NewTester(func() {
		Box().Style(sty.Width(60), sty.Height(60), sty.Background(sty.RGB(9, 9, 9))).Children(func() {
			Box().Style(sty.Width(40), sty.Height(40), sty.Background(zRed), sty.ZIndex(-5))
		})
	}, 60, 60)
	if c := tt.Image().RGBAAt(20, 20); !isColor(c, zRed) {
		t.Errorf("a negative z-index paints under its parent's background: %v", c)
	}
}

// A z-index orders the element among its siblings alone: what is inside a
// raised element moves with it, and does not reach past its parent's
// siblings. Children of a group (Show, For) order with their parent's.
func TestZIndexSiblingsOnly(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(sty.Width(60), sty.Height(60)).Children(func() {
			Box().Style(sty.Width(40), sty.Height(40), sty.Margin(0, 0, -40, 0)).Children(func() {
				Box().Style(sty.Width(40), sty.Height(40), sty.Background(zRed), sty.ZIndex(100))
			})
			Box().Style(sty.Width(40), sty.Height(40), sty.Background(zBlue))
		})
	}, 60, 60)
	if c := tt.Image().RGBAAt(20, 20); !isColor(c, zBlue) {
		t.Errorf("a z-index reached past its parent: %v", c)
	}
	shown := NewSignal(true)
	tt = NewTester(func() {
		Box().Style(sty.Width(60), sty.Height(60)).Children(func() {
			Show(shown.Get, func() {
				Box().Style(sty.Width(40), sty.Height(40), sty.Margin(0, 0, -40, 0), sty.Background(zRed), sty.ZIndex(1))
			})
			Box().Style(sty.Width(40), sty.Height(40), sty.Background(zBlue))
		})
	}, 60, 60)
	if c := tt.Image().RGBAAt(20, 20); !isColor(c, zRed) {
		t.Errorf("raised in a group, paints %v", c)
	}
	shown.Set(false)
	tt.Frame()
	if c := tt.Image().RGBAAt(20, 10); !isColor(c, zBlue) {
		t.Errorf("gone from the group, paints %v", c)
	}
}

// A parent paints its children anew as their z-indexes change, and as
// they stop needing an order.
func TestZIndexChanges(t *testing.T) {
	z := NewSignal[int](0)
	tt := NewTester(func() {
		Box().Style(sty.Width(40), sty.Height(40)).Children(func() {
			Box().Style(sty.Dynamic(func() sty.Attr {
				return sty.Of(sty.Width(40), sty.Height(40), sty.Margin(0, 0, -40, 0), sty.Background(zRed), sty.ZIndex(z.Get()))
			}))
			Box().Style(sty.Width(40), sty.Height(40), sty.Background(zBlue))
		})
	}, 60, 60)
	for _, c := range []struct {
		z    int
		want sty.Color
	}{{0, zBlue}, {1, zRed}, {0, zBlue}, {-1, zBlue}, {2, zRed}} {
		z.Set(c.z)
		tt.Frame()
		if got := tt.Image().RGBAAt(20, 20); !isColor(got, c.want) {
			t.Errorf("at z-index %d paints %v, want %v", c.z, got, c.want)
		}
	}
}

// A day's heading sticks to the top of the timeline while its day is in
// view, and the next day pushes it out; the pointer, the paint and
// assistive technology find it where it shows, and the focus and reading
// order keep it before its day.
func TestStickyTimeline(t *testing.T) {
	var scroller Element
	var headClicks, bodyClicks int
	days := []string{"Mon", "Tue", "Wed"}
	tt := NewTester(func() {
		scroller = Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Overflow(sty.Scroll)).Children(func() {
			for i := range 3 {
				Column().Style(sty.NoShrink(true)).Children(func() {
					Box().Label(days[i]).Focusable().Style(sty.Height(20), sty.NoShrink(true), sty.Background(zRed), sty.Position(sty.Sticky), sty.Top(0)).
						OnClick(func() { headClicks++ })
					Box().Label("events").Focusable().Style(sty.Height(300), sty.NoShrink(true), sty.Background(zBlue)).
						OnClick(func() { bodyClicks++ })
				})
			}
		})
	}, 200, 200)
	at := func(y float32, want ...float32) {
		t.Helper()
		scroller.ScrollTo(0, y)
		tt.Frame()
		for i, w := range want {
			if r := box(t, tt, days[i]); r.Y != w {
				t.Errorf("scrolled to %v: heading %d at %v, want %v", y, i, r.Y, w)
			}
		}
	}
	at(0, 0, 320)
	at(100, 0, 220)
	at(310, -10, 10) // Tuesday's pushes Monday's out with Monday
	at(330, -30, 0)
	at(700, -400, -80, 0)

	// Scrolled into Monday, its heading is on top of its events.
	at(100)
	if c := tt.Image().RGBAAt(100, 5); !isColor(c, zRed) {
		t.Errorf("the heading stuck at the top paints under its day: %v", c)
	}
	tt.ClickAt(Point{100, 5})
	if headClicks != 1 || bodyClicks != 0 {
		t.Errorf("a click on the heading stuck at the top: %d on headings, %d on events", headClicks, bodyClicks)
	}
	tt.ClickAt(Point{100, 50})
	if headClicks != 1 || bodyClicks != 1 {
		t.Errorf("a click below the heading: %d on headings, %d on events", headClicks, bodyClicks)
	}
	var order []string
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "Mon" || n.Label == "events" && len(order) < 2 {
			order = append(order, n.Label)
		}
		if n.Label == "Mon" && (n.Bounds.Y != 0 || n.Bounds.H != 20) {
			t.Errorf("assistive technology finds the heading at %+v", n.Bounds)
		}
	}
	if !slices.Equal(order, []string{"Mon", "events"}) {
		t.Errorf("assistive technology reads %v", order)
	}
}

// The check box of a row scrolling sideways stays at its start, at the
// left, or at the right right to left; percentages are of the view.
func TestStickySideways(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		var scroller Element
		tt := NewTester(func() {
			scroller = Row().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Overflow(sty.ScrollX), sty.Padding(0, 10)).Children(func() {
				Row().Style(sty.Width(600), sty.NoShrink(true)).Children(func() {
					cellBox("box", sty.Of(sty.Width(30), sty.Height(30), sty.NoShrink(true), sty.Position(sty.Sticky), sty.InsetStart(0)))
					cellBox("cell", sty.Of(sty.Width(60), sty.Height(30), sty.NoShrink(true), sty.Position(sty.Sticky), sty.InsetStart(sty.Percent(25))))
				})
			})
		}, 200, 100)
		if rtl {
			tt.SetDirection(RightToLeft)
		}
		// 100 along from where it starts: the left, or right to left the
		// right, as far as its content (600 and padding) goes past it.
		x := float32(100)
		if rtl {
			x = 620 - 200 - 100
		}
		scroller.ScrollTo(x, 0)
		tt.Frame()
		wantBox, wantCell := float32(0), float32(50)
		if rtl {
			wantBox, wantCell = 170, 90
		}
		if b, c := box(t, tt, "box"), box(t, tt, "cell"); b.X != wantBox || c.X != wantCell {
			t.Errorf("rtl %v, scrolled 100 along: the box at %v, the cell at %v, want %v, %v", rtl, b.X, c.X, wantBox, wantCell)
		}
	}
}

// Each axis sticks to the container scrolling that way: a table's header
// row scrolling sideways in a page scrolling down sticks to the page's
// top, and a cell of it to the table's left.
func TestStickyAxes(t *testing.T) {
	var page, table Element
	tt := NewTester(func() {
		page = Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Overflow(sty.Scroll)).Children(func() {
			Box().Style(sty.Height(50), sty.NoShrink(true))
			table = Row().Style(sty.NoShrink(true), sty.Overflow(sty.ScrollX)).Children(func() {
				Column().Style(sty.Width(600), sty.NoShrink(true)).Children(func() {
					Row().Label("head").Style(sty.Height(20), sty.NoShrink(true), sty.Position(sty.Sticky), sty.Top(0)).Children(func() {
						cellBox("corner", sty.Of(sty.Width(40), sty.Height(20), sty.NoShrink(true), sty.Position(sty.Sticky), sty.Left(0)))
					})
					Box().Style(sty.Height(400), sty.NoShrink(true))
				})
			})
			Box().Style(sty.Height(400), sty.NoShrink(true))
		})
	}, 200, 200)
	page.ScrollTo(0, 100)
	table.ScrollTo(120, 0)
	tt.Frame()
	if h, c := box(t, tt, "head"), box(t, tt, "corner"); h.Y != 0 || c.Y != 0 || c.X != 0 {
		t.Errorf("the header row at y %v, its corner at %v, %v", h.Y, c.X, c.Y)
	}
	// Scrolled down past the table, its header goes with it.
	page.ScrollTo(0, 500)
	tt.Frame()
	if want, h := float32(50+420-20-500), box(t, tt, "head"); h.Y != want {
		t.Errorf("past the table, its header row at %v, want %v", h.Y, want)
	}
}

// A footer sticks to the bottom until its place in the flow comes in
// view; where both insets do not fit, Top wins.
func TestStickyBottom(t *testing.T) {
	var scroller Element
	tt := NewTester(func() {
		scroller = Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Overflow(sty.Scroll)).Children(func() {
			Column().Style(sty.NoShrink(true)).Children(func() {
				Box().Style(sty.Height(500), sty.NoShrink(true))
				cellBox("foot", sty.Of(sty.Height(20), sty.NoShrink(true), sty.Position(sty.Sticky), sty.Bottom(0)))
			})
			Column().Style(sty.NoShrink(true)).Children(func() {
				cellBox("both", sty.Of(sty.Height(150), sty.NoShrink(true), sty.Position(sty.Sticky), sty.Top(10), sty.Bottom(60)))
				Box().Style(sty.Height(600), sty.NoShrink(true))
			})
		})
	}, 200, 200)
	if f := box(t, tt, "foot"); f.Y != 180 {
		t.Errorf("at the start, the footer at %v", f.Y)
	}
	scroller.ScrollTo(0, 400)
	tt.Frame()
	if f := box(t, tt, "foot"); f.Y != 100 {
		t.Errorf("its place in view, the footer at %v", f.Y)
	}
	scroller.ScrollTo(0, 600)
	tt.Frame()
	if b := box(t, tt, "both"); b.Y != 10 {
		t.Errorf("too tall for both insets, at %v", b.Y)
	}
}

// A sticky element in a scroll container paints above the flow, and a
// z-index orders it among the others as theirs.
func TestZIndexSticky(t *testing.T) {
	var scroller Element
	tt := NewTester(func() {
		scroller = Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Overflow(sty.Scroll)).Children(func() {
			Box().Style(sty.Height(20), sty.NoShrink(true), sty.Background(zRed), sty.Position(sty.Sticky), sty.Top(0))
			Box().Style(sty.Height(300), sty.NoShrink(true), sty.Background(zBlue), sty.ZIndex(1))
		})
	}, 100, 100)
	scroller.ScrollTo(0, 50)
	tt.Frame()
	if c := tt.Image().RGBAAt(50, 5); !isColor(c, zBlue) {
		t.Errorf("the raised element in the flow paints under the sticky one: %v", c)
	}
}

func TestStick(t *testing.T) {
	cases := []struct {
		name                 string
		lo, hi, mlo, mhi     float32
		clo, chi, from, to   float32
		fromOK, toOK, toWins bool
		want                 float32
	}{
		{"in view", 50, 70, 0, 0, 0, 500, 0, 200, true, true, false, 0},
		{"above", -50, -30, 0, 0, -100, 500, 0, 200, true, false, false, 50},
		{"pushed out", -50, -30, 0, 0, -100, -20, 0, 200, true, false, false, 10},
		{"margins count", -50, -30, 5, 5, -100, 500, 0, 200, true, false, false, 55},
		{"margins fit in", -50, -30, 5, 5, -100, -27, 0, 200, true, false, false, 0},
		{"below", 250, 270, 0, 0, 0, 500, 0, 200, false, true, false, -70},
		{"held at its start", 250, 270, 0, 0, 240, 500, 0, 200, false, true, false, -10},
		{"from wins", -50, 250, 0, 0, -100, 900, 0, 200, true, true, false, 50},
		{"to wins", -50, 250, 0, 0, -100, 900, 0, 200, true, true, true, -50},
		{"overflowing", -50, -30, 0, 0, -100, -40, 0, 200, true, false, false, 0},
	}
	for _, c := range cases {
		if got := stick(c.lo, c.hi, c.mlo, c.mhi, c.clo, c.chi, c.from, c.to, c.fromOK, c.toOK, c.toWins); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// An invisible element keeps its room, and paints nothing nor takes the
// pointer, the focus or assistive technology, with what is inside it.
func TestInvisible(t *testing.T) {
	hide := NewSignal(true)
	var clicks int
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(sty.Dynamic(func() sty.Attr {
				return sty.Of(sty.Width(50), sty.Height(30), sty.Background(zRed), sty.Invisible(hide.Get()))
			})).Children(func() {
				Box().Label("inside").Focusable().Style(sty.Width(50), sty.Height(20), sty.Background(zBlue)).OnClick(func() { clicks++ })
			})
			cellBox("after", sty.Of(sty.Width(50), sty.Height(10)))
		})
	}, 100, 100)
	if a := box(t, tt, "after"); a.Y != 30 {
		t.Errorf("after the invisible element at %v, want 30", a.Y)
	}
	if c := tt.Image().RGBAAt(10, 10); !isBackground(c) {
		t.Errorf("the invisible element paints %v", c)
	}
	tt.ClickAt(Point{10, 10})
	tt.Key(0, KeyTab)
	if clicks != 0 || tt.Focused("inside") {
		t.Errorf("the button in it took %d clicks, the focus: %v", clicks, tt.Focused("inside"))
	}
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "inside" {
			t.Error("assistive technology reads the button in it")
		}
	}
	hide.Set(false)
	tt.Frame()
	if c := tt.Image().RGBAAt(10, 10); !isColor(c, zBlue) {
		t.Errorf("shown again, it paints %v", c)
	}
	tt.ClickAt(Point{10, 10})
	if clicks != 1 {
		t.Errorf("shown again, the button took %d clicks", clicks)
	}
}

// Dividers draws a line between each two children, in the room between
// them, but not after the last nor by an absolute one.
func TestDividers(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(100), sty.Gap(5)).Dividers(sty.Rule{Width: 1, Color: zRed}).Children(func() {
			Box().Style(sty.Height(10))
			Box().Style(sty.Height(10))
			Box().Style(sty.Height(10))
			Box().Style(sty.Position(sty.Absolute), sty.Top(40), sty.Width(10), sty.Height(10))
		})
		Row().Style(sty.Height(20)).Dividers(sty.Rule{Width: 2, Color: zBlue}).Children(func() {
			Box().Style(sty.Width(20))
			Box().Style(sty.Width(20))
		})
	}, 100, 100)
	img := tt.Image()
	for _, y := range []int{12, 27} {
		if c := img.RGBAAt(50, y); !isColor(c, zRed) {
			t.Errorf("between the rows at %d paints %v", y, c)
		}
	}
	for _, y := range []int{5, 20, 32, 34, 41} {
		if c := img.RGBAAt(50, y); !isBackground(c) {
			t.Errorf("at %d, off the dividers, paints %v", y, c)
		}
	}
	for _, x := range []int{19, 20} {
		if c := img.RGBAAt(x, 45); !isColor(c, zBlue) {
			t.Errorf("between the row's children at %d paints %v", x, c)
		}
	}
	if c := img.RGBAAt(18, 45); !isBackground(c) {
		t.Errorf("next to the row's divider paints %v", c)
	}
}

// Debug outlines the boxes of the element and of what is inside it.
func TestDebugOutlines(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(100), sty.Height(60), sty.Padding(10)).Debug().Children(func() {
			Box().Style(sty.Height(20), sty.Margin(5))
		})
	}, 120, 80)
	img := tt.Image()
	blue := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return c.B > c.R && c.B > c.G && c.A > 0
	}
	// The column's box, and its child's at (15, 15).
	if !blue(50, 0) || !blue(0, 30) || !blue(50, 15) {
		t.Errorf("the boxes are not outlined: %v %v %v", img.RGBAAt(50, 0), img.RGBAAt(0, 30), img.RGBAAt(50, 15))
	}
	// Its content box in green, inside its padding.
	if c := img.RGBAAt(50, 49); !(c.G > c.R && c.G > c.B) {
		t.Errorf("the column's content box is outlined %v", c)
	}
	// The child's margin in orange.
	if c := img.RGBAAt(50, 10); !(c.R > c.G && c.G > c.B) {
		t.Errorf("the child's margin is outlined %v", c)
	}
	if c := img.RGBAAt(50, 25); !isBackground(c) {
		t.Errorf("inside the child paints %v", c)
	}
}
