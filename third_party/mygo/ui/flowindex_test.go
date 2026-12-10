package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// TestFlowIndexMatchesLinear verifies that a large monotonic container
// (and a keyed For group) with a flowIndex hits and paints the exact same
// elements as scrolling, hovering, and restyling move across it.
func TestFlowIndexMatchesLinear(t *testing.T) {
	items := ints(200)
	clicked := -1
	view := func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			For(items, self, func(i int) {
				Row().Style(
					style.Height(30), style.Padding(0, 8),
					style.Background(style.RGB(255, 255, 255)),
					style.Hover(style.Background(style.RGB(230, 240, 255))),
				).OnClick(func() { clicked = i }).Children(func() {
					Textf("Item %d", i)
				})
			})
		})
	}
	tt := NewTester(view, 400, 300)
	// Row 3 is at y = 90..120.
	tt.ClickAt(Point{50, 105})
	if clicked != 3 {
		t.Fatalf("clicked row %d, want 3", clicked)
	}
	// Scroll down by 3000 DIPs (row 100 at top).
	tt.Scroll(Point{50, 150}, 0, 3000)
	tt.ClickAt(Point{50, 105})
	if clicked != 103 {
		t.Fatalf("after scroll, clicked row %d, want 103", clicked)
	}
	// Hover row 102 and verify hover highlight paints.
	tt.MoveTo(Point{50, 75})
	c := tt.Image().RGBAAt(200, 75)
	if c.R != 230 || c.G != 240 || c.B != 255 {
		t.Errorf("hovered row 102 color = (%d,%d,%d), want (230,240,255)", c.R, c.G, c.B)
	}
}

// TestDeferredOffscreenLayout verifies that off-screen fixed-height rows
// inside a ScrollView defer arranging and shaping their children until they
// scroll into view or have their bounds queried.
func TestDeferredOffscreenLayout(t *testing.T) {
	var farRow Element
	var farText Element
	view := func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for i := range 200 {
				r := Row().Style(style.Height(40), style.Padding(0, 8)).Children(func() {
					tx := Textf("Deferred Row %d", i)
					if i == 150 {
						farText = tx
					}
				})
				if i == 150 {
					farRow = r
				}
			}
		})
	}
	tt := NewTester(view, 400, 300)
	if shaped := tt.Stats().Shaped; shaped >= 50 {
		t.Fatalf("mount shaped %d texts for 200 off-screen rows, want < 50", shaped)
	}
	if !tt.e.n(farRow.node()).deferred {
		t.Fatal("row 150 at y=6000 was not deferred")
	}
	// Querying Bounds realizes the deferred ancestor on demand.
	b := farText.Bounds()
	if b.W <= 0 || b.H <= 0 || b.Y < 6000 {
		t.Fatalf("queried farText bounds = %+v, want realized box at y >= 6000", b)
	}
	if tt.e.n(farRow.node()).deferred {
		t.Fatal("row 150 still deferred after querying child bounds")
	}
}

// TestFastArrangeSingleDirty verifies that updating one row's text in a
// large ScrollView skips re-laying out all siblings when its height stays
// the same, and falls back to full layout when its height changes.
func TestFastArrangeSingleDirty(t *testing.T) {
	labels := make([]*Signal[string], 200)
	for i := range labels {
		labels[i] = NewSignal(fmt.Sprintf("Row %d", i))
	}
	var row50, row51 Element
	view := func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ScrollView().Children(func() {
				for i, l := range labels {
					r := Row().Style(style.Padding(4, 8)).Children(func() {
						Text(l).Style(style.Grow(1))
					})
					if i == 50 {
						row50 = r
					} else if i == 51 {
						row51 = r
					}
				}
			})
		})
	}
	tt := NewTester(view, 300, 200)
	y51Before := row51.Bounds().Y
	h50Before := row50.Bounds().H

	// Same-height text update: row 51 stays put, minimal layout work.
	before := tt.Stats()
	labels[50].Set("Updated 50")
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Measured > 5 || d.Arranged > 3 {
		t.Errorf("same-height update measured %d, arranged %d", d.Measured, d.Arranged)
	}
	if got := row51.Bounds().Y; got != y51Before {
		t.Errorf("row 51 moved from %v to %v on same-height update", y51Before, got)
	}

	// Height-changing multi-line update: row 50 grows and row 51 shifts down.
	labels[50].Set("Line 1\nLine 2\nLine 3")
	tt.Frame()
	h50After := row50.Bounds().H
	if h50After <= h50Before {
		t.Fatalf("row 50 height did not grow: before %v, after %v", h50Before, h50After)
	}
	if got := row51.Bounds().Y; got != y51Before+(h50After-h50Before) {
		t.Errorf("row 51 at y %v, want %v after row 50 grew", got, y51Before+(h50After-h50Before))
	}
}

// TestFlowIndexGroupWithManySiblings verifies that when a container grows to
// >= flowIndexMin direct children while holding a multi-child group (ui.For),
// the group's flowIndex is rebuilt rather than left stale at old coordinates.
func TestFlowIndexGroupWithManySiblings(t *testing.T) {
	showHeaders := NewSignal(false)
	items := ints(50)
	clicked := -1
	view := func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Show(showHeaders, func() {
				for i := range 35 {
					Box().Style(style.Height(40)).Children(func() {
						Textf("Header %d", i)
					})
				}
			})
			For(items, self, func(i int) {
				Row().Style(style.Height(40)).OnClick(func() { clicked = i }).Children(func() {
					Textf("Item %d", i)
				})
			})
		})
	}
	tt := NewTester(view, 400, 300)
	// Initially the For group is at y=0..2000 (header Show is empty).
	tt.ClickAt(Point{50, 20})
	if clicked != 0 {
		t.Fatalf("before headers: clicked %d, want 0", clicked)
	}
	// Adding 35 direct siblings pushes the For group down by 1400px (y=1400..3400).
	showHeaders.Set(true)
	tt.Frame()
	// Scroll to y=2600 -> item (2600-1400)/40 = 30 is at viewport y=0..40 (well past old 2000px end).
	tt.Scroll(Point{50, 150}, 0, 2600)
	clicked = -1
	tt.ClickAt(Point{50, 20})
	if clicked != 30 {
		t.Fatalf("after headers and scroll: clicked %d, want 30", clicked)
	}
}

// TestFlowIndexShadowAtClipEdge verifies that flowIndex paint culling still
// includes children whose shadows extend into a clipping scroll viewport even
// when their layout box sits just outside the viewport edge.
func TestFlowIndexShadowAtClipEdge(t *testing.T) {
	view := func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for i := range 40 {
				Box().Style(
					style.Height(40),
					style.Shadow(style.BoxShadow{Y: 0, Blur: 20, Color: style.RGBA(0, 0, 0, 0.5)}),
				).Children(func() {
					Textf("Card %d", i)
				})
			}
		})
	}
	// Viewport height is 198 -> cards 0..4 cover y=0..200, card 5 starts at y=200
	// (2px below the 198px clip edge), so its 20px blur shadow reaches y=180..198.
	tt := NewTester(view, 300, 198)
	shadows := 0
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpShadow {
			shadows++
		}
	}
	// Cards 0..4 (5 cards) are inside 0..198, and card 5 (y=200..240) reaches
	// inside via its shadow blur.
	if shadows < 6 {
		t.Fatalf("emitted %d shadow ops, want >= 6 (including card 5 just outside clip)", shadows)
	}
}

// TestTryArrangeSingleTextRespectsReverseAndRelative verifies that the
// single-text-child fast path does not ignore s.Reverse, relative offsets,
// or transitions.
func TestTryArrangeSingleTextRespectsReverseAndRelative(t *testing.T) {
	var revText, offText Element
	view := func() {
		Column().Style(style.Width(200), style.Height(200)).Children(func() {
			Row().Style(style.Width(200), style.Height(40), style.Reverse(true)).Children(func() {
				revText = Text("Hi").Style(style.NoWrap(true))
			})
			Box().Style(style.Width(200), style.Height(40)).Children(func() {
				offText = Text("Shifted").Style(style.NoWrap(true), style.Left(25), style.Top(7))
			})
		})
	}
	tt := NewTester(view, 200, 200)
	rb := revText.Bounds()
	if rb.X < 150 {
		t.Errorf("reversed row text at X=%v (W=%v), want near right edge of 200px row", rb.X, rb.W)
	}
	ob := offText.Bounds()
	if ob.X != 25 || ob.Y != 47 {
		t.Errorf("relative-offset text at (%v, %v), want (25, 47)", ob.X, ob.Y)
	}
	_ = tt
}

// TestRealizePropagatesOverflowAndResizePaint verifies that realizing a
// deferred off-screen row propagates flagOverflows (invalidating its parent
// flowIndex so overflowing badges remain clickable) and repaints after a
// resize that occurred while deferred.
func TestRealizePropagatesOverflowAndResizePaint(t *testing.T) {
	badgeClicked := false
	widthSig := NewSignal[float32](300)
	var farBox Element
	view := func() {
		ScrollView().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(style.Length(widthSig.Get())), style.Height(200))
		})).Children(func() {
			for i := range 60 {
				r := Box().Style(style.Height(40), style.Width(style.Fill)).Children(func() {
					Textf("Row %d", i)
					if i == 50 {
						// Badge overflows 30px below row 50's box (into y=2040..2060).
						Box().Style(
							style.Position(style.Absolute),
							style.Left(100), style.Top(50),
							style.Width(60), style.Height(20),
							style.Background(style.RGB(200, 50, 50)),
						).OnClick(func() { badgeClicked = true })
					}
				})
				if i == 50 {
					farBox = r
				}
			}
		})
	}
	tt := NewTester(view, 500, 200)
	if !tt.e.n(farBox.node()).deferred {
		t.Fatal("row 50 was not deferred initially")
	}
	// Resize while row 50 is deferred, then scroll row 50 into view.
	widthSig.Set(420)
	tt.Frame()
	tt.Scroll(Point{50, 100}, 0, 2000)
	if got := farBox.Bounds().W; got != 420 {
		t.Fatalf("realized row 50 width = %v, want 420", got)
	}
	// Click the overflowing badge at row50.Y + 55 (below row 50's 40px box).
	tt.ClickAt(Point{120, 55})
	if !badgeClicked {
		t.Fatal("clicking overflowing badge of realized row did not fire")
	}
}

// TestDynamicBundleWithStatesNoSpuriousRestyle verifies that s.Dynamic
// returning a fresh s.Of bundle containing states (e.g. s.Hover) with
// unchanged values reuses the previous style ID without restyling.
func TestDynamicBundleWithStatesNoSpuriousRestyle(t *testing.T) {
	tick := NewSignal(0)
	var box Element
	view := func() {
		box = Box().Style(style.Dynamic(func() style.Attr {
			_ = tick.Get()
			return style.Of(
				style.Width(100), style.Height(40),
				style.Background(style.RGB(200, 200, 200)),
				style.Hover(style.Background(style.RGB(180, 180, 255))),
			)
		}))
	}
	tt := NewTester(view, 200, 100)
	idBefore := tt.e.n(box.node()).app
	tick.Set(1)
	tt.Frame()
	idAfter := tt.e.n(box.node()).app
	if idAfter != idBefore {
		t.Fatalf("unchanged dynamic bundle with Hover restyled: style ID %d -> %d", idBefore, idAfter)
	}
}

// TestDeferredBoxRemeasuresWhatChangesInside verifies that a box laid out
// out of view (deferred) is measured again when something two boxes deep in
// it changes, so that it, its text and what follows it are laid out as in a
// view made with the new text once it scrolls into view: made out of view
// and never arranged, or shown, scrolled away and changed more than once,
// with the text in the box or in a Show, the box in the scroll view or in a
// column in it (#3112).
func TestDeferredBoxRemeasuresWhatChangesInside(t *testing.T) {
	const last = "Three words here\nand a second line"
	type result struct {
		text, box, after Rect
		extent           float32
	}
	layout := func(t *testing.T, nested, shown, show bool, values ...string) result {
		value := NewSignal(values[0])
		var scroll, outer, inner, label, below, end Element
		tt := NewTester(func() {
			scroll = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill))
			scroll.Children(func() {
				content := func() {
					Box().Style(style.Height(1000))
					outer = Column().Children(func() {
						inner = Row().Style(style.Padding(8), style.Background(style.RGB(220, 220, 220)))
						inner.Children(func() {
							if show {
								Show(func() bool { return true }, func() { label = Text(value.Get) })
							} else {
								label = Text(value.Get)
							}
						})
					})
					below = Text("after")
					end = Box().Style(style.Height(500), style.Width(10))
				}
				if nested {
					Column().Style(style.Align(style.Start), style.Padding(8)).Children(content)
				} else {
					content()
				}
			})
		}, 300, 400)
		defer tt.Close()
		tt.Frame()
		if shown {
			scroll.ScrollTo(0, 900)
			tt.Frame()
			scroll.ScrollTo(0, 0)
			tt.Frame()
		}
		for i, v := range values[1:] {
			value.Set(v)
			tt.Frame()
			if i == 0 && !tt.e.n(outer.node()).deferred {
				t.Fatal("the box out of view was not deferred")
			}
		}
		scroll.ScrollTo(0, 900)
		tt.Frame()
		e := end.Bounds()
		return result{label.Bounds(), inner.Bounds(), below.Bounds(), e.Y + e.H}
	}
	for _, nested := range []bool{false, true} {
		for _, show := range []bool{false, true} {
			want := layout(t, nested, false, show, last)
			for _, c := range []struct {
				shown  bool
				values []string
			}{
				{false, []string{"One", last}},
				{false, []string{"One", "Two words", last}},
				{true, []string{"One", "Two words", last}},
				{true, []string{"One", "Two", "Three", last}},
			} {
				if got := layout(t, nested, c.shown, show, c.values...); got != want {
					t.Errorf("in a column %v, shown %v, in a Show %v, %q changed out of view: %+v\nmade with the text: %+v",
						nested, c.shown, show, c.values, got, want)
				}
			}
		}
	}
}

// TestColumnInScrollViewDefersRowsOutOfView verifies that the rows of a
// column in a scroll view, as those of the scroll view itself, are not
// arranged while they lie far out of view.
func TestColumnInScrollViewDefersRowsOutOfView(t *testing.T) {
	for _, c := range []struct {
		name string
		wrap func(func())
	}{
		{"scroll view", func(rows func()) { rows() }},
		{"column", func(rows func()) { Column().Style(style.Padding(8)).Children(rows) }},
		{"row", func(rows func()) {
			Row().Children(func() { Column().Style(style.Width(style.Fill)).Children(rows) })
		}},
	} {
		tt := NewTester(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				c.wrap(func() {
					for i := range 300 {
						Row().Style(style.Padding(4)).Children(func() { Textf("row %d", i) })
					}
				})
			})
		}, 300, 400)
		tt.e.markAll(dirtyLayout)
		tt.e.stats.Arranged = 0
		tt.Frame()
		if got := tt.e.stats.Arranged; got > 60 {
			t.Errorf("in a %s: arranged %d nodes of 600 for a window that shows 16 rows", c.name, got)
		}
		tt.Close()
	}
}
