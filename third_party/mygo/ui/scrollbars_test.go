package ui

import (
	"fmt"
	"image/color"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Pre-1.0's tests of scroll bars shown, hidden and kept, on their own
// axes too (ui/scrollbars_test.go and ui/scrollbar_axes_test.go at
// 53e31139c).

var barRed = style.RGB(240, 20, 30)

// overBar reports whether p is on a bar of tt's container id that shows
// and takes the pointer.
func overBar(tt *Tester, id nodeID, p Point) bool {
	at, _, _ := tt.e.barAt(id, p)
	return at == id
}

// bothScroller shows a container 100 square scrolling both ways over
// content 400 square, whose clicks count in clicks, set up by setup.
func bothScroller(clicks *int, setup func(sc Element)) (*Tester, Element) {
	var sc Element
	tt := NewTester(func() {
		sc = Box().Label("scroller").Style(style.Width(100), style.Height(100), style.Overflow(style.ScrollBoth))
		if setup != nil {
			setup(sc)
		}
		sc.Children(func() {
			Box().Label("content").OnClick(func() { *clicks++ }).Focusable().
				Style(style.Width(400), style.Height(400), style.NoShrink(true), style.Background(style.RGB(255, 255, 255)), style.Cursor(style.CursorText))
		})
	}, 140, 140)
	return tt, sc
}

func TestScrollbarAxes(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		horizontal, vertical, keep, rtl bool
		scale                           float32
	}{
		{"both", true, true, false, false, 1},
		{"horizontal", true, false, false, false, 1},
		{"vertical RTL", false, true, true, true, 2},
		{"horizontal RTL", true, false, true, true, 2},
		{"neither", false, false, true, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			track := NewScrollState()
			clicks := 0
			tt, _ := bothScroller(&clicks, func(sc Element) {
				sc.Style(style.Position(style.Absolute), style.Left(0), style.Top(0)).ScrollbarInsets(style.Pad(4)).
					ScrollbarAxes(tc.horizontal, tc.vertical).KeepScrollbars(tc.keep).TrackScroll(track).
					ScrollbarStyle(ScrollbarStyle{TrackWidth: 12, ThumbWidth: 6, Track: barRed, Thumb: barRed})
			})
			tt.SetScale(tc.scale)
			vx, cornerX, wantX := float32(90), float32(94), float32(130)
			if tc.rtl {
				tt.SetDirection(RightToLeft)
				vx, cornerX, wantX = 10, 6, 70
			}
			tt.MoveTo(Point{120, 120})
			if !tc.keep {
				tt.MoveTo(Point{50, 50})
			}
			img := tt.Image()
			type sample struct {
				x, y    float32
				visible bool
			}
			points := []sample{{vx, 50, tc.vertical}, {50, 90, tc.horizontal}}
			// The other bar does not reach into the shared corner.
			if tc.horizontal != tc.vertical {
				points = append(points, sample{cornerX, 94, false})
			}
			for _, pt := range points {
				if painted := img.RGBAAt(int(pt.x*tc.scale), int(pt.y*tc.scale)).G == 20; painted != pt.visible {
					t.Fatalf("the track at %g,%g painted %v, want %v", pt.x, pt.y, painted, pt.visible)
				}
				tt.MoveTo(Point{pt.x, pt.y})
				want := style.CursorText
				if pt.visible {
					want = style.CursorDefault
				}
				if tt.Cursor() != want {
					t.Fatalf("the cursor at %g,%g is %v, want %v", pt.x, pt.y, tt.Cursor(), want)
				}
				before := clicks
				tt.ClickAt(Point{pt.x, pt.y})
				if (clicks == before) != pt.visible {
					t.Fatalf("a click at %g,%g went to the content %v, the bar showing %v", pt.x, pt.y, clicks != before, pt.visible)
				}
			}
			track.ScrollTo(100, 100)
			tt.Frame()
			tt.Scroll(Point{50, 50}, 30, 40)
			tt.Frame()
			if track.X() != wantX || track.Y() != 140 {
				t.Fatalf("the bars shown changed scrolling: %v, %v", track.X(), track.Y())
			}
		})
	}
}

// Hiding the bar being dragged ends its drag without a click, the content
// not moving and the pointer's cursor the content's again; hiding the
// other keeps the drag.
func TestScrollbarAxesDuringDrag(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		for _, hideDragged := range []bool{false, true} {
			t.Run(fmt.Sprintf("horizontal%t/hideDragged%t", horizontal, hideDragged), func(t *testing.T) {
				xVisible, yVisible := NewSignal(true), NewSignal(true)
				clicks := 0
				tt, sc := bothScroller(&clicks, func(sc Element) {
					Effect(func() { sc.ScrollbarAxes(xVisible.Get(), yVisible.Get()) })
				})
				id := sc.node()
				xe := tt.e.ext[id]
				tt.Scroll(Point{50, 50}, 30, 40)
				tt.MoveTo(Point{50, 50})
				g := tt.e.barGeometry(id, tt.e.absRect(id))
				thumb := g.v
				if horizontal {
					thumb = g.h
				}
				x, y := thumb.X+thumb.W/2, thumb.Y+thumb.H/2
				tt.Press(Point{x, y}, 0)
				if tt.e.barDrag.id != id {
					t.Fatal("the press did not drag the thumb")
				}
				if horizontal {
					x += 10
				} else {
					y += 10
				}
				tt.MoveTo(Point{x, y})
				beforeX, beforeY := xe.scroll.scrollX, xe.scroll.scrollY
				if horizontal == hideDragged {
					xVisible.Set(false)
				} else {
					yVisible.Set(false)
				}
				tt.Frame()
				if (tt.e.barDrag.id == 0) != hideDragged {
					t.Fatal("hid the wrong axis's drag")
				}
				if xe.scroll.scrollX != beforeX || xe.scroll.scrollY != beforeY {
					t.Fatal("hiding a bar moved the content before the pointer moved")
				}
				if hideDragged && tt.Cursor() != style.CursorText {
					t.Fatalf("the pointer kept the bar's cursor: %v", tt.Cursor())
				}
				if horizontal {
					x++
				} else {
					y++
				}
				tt.MoveTo(Point{x, y})
				if !hideDragged && (horizontal && xe.scroll.scrollX <= beforeX || !horizontal && xe.scroll.scrollY <= beforeY) {
					t.Fatalf("dragging on after hiding the other bar did not scroll: (%g, %g) → (%g, %g)", beforeX, beforeY, xe.scroll.scrollX, xe.scroll.scrollY)
				}
				tt.Release(Point{x, y})
				moved := xe.scroll.scrollX != beforeX || xe.scroll.scrollY != beforeY
				if moved == hideDragged || clicks != 0 {
					t.Fatalf("hiding a bar lost the drag (moved %v) or clicked %d", moved, clicks)
				}
				tt.ClickAt(Point{50, 50})
				if clicks != 1 {
					t.Fatal("the content does not take clicks")
				}
			})
		}
	}
}

// Scrollbars and ScrollbarAxes hide bars apart, in either order: shown
// again, Scrollbars keeps the axes hidden; ScrollbarAxes showing both
// again shows the other; none of it lays anything out.
func TestScrollbarAxesOverrides(t *testing.T) {
	for _, axesFirst := range []bool{false, true} {
		t.Run(fmt.Sprint(axesFirst), func(t *testing.T) {
			visible, onlyX := NewSignal(false), NewSignal(true)
			clicks := 0
			tt, sc := bothScroller(&clicks, func(sc Element) {
				sc.KeepScrollbars(true)
				axes := func() { sc.ScrollbarAxes(true, !onlyX.Get()) }
				if axesFirst {
					Effect(axes)
				}
				Effect(func() { sc.Scrollbars(visible.Get()) })
				if !axesFirst {
					Effect(axes)
				}
			})
			id := sc.node()
			tt.MoveTo(Point{94, 40})
			if tt.e.barsShown(id, tt.e.ext[id]) || overBar(tt, id, Point{94, 40}) {
				t.Fatal("Scrollbars(false) did not hide both axes")
			}
			before := tt.Stats()
			visible.Set(true)
			tt.Frame()
			if overBar(tt, id, Point{94, 40}) {
				t.Fatal("Scrollbars(true) showed the vertical bar ScrollbarAxes hides")
			}
			if !overBar(tt, id, Point{40, 94}) {
				t.Fatal("KeepScrollbars did not keep the horizontal bar")
			}
			onlyX.Set(false)
			tt.Frame()
			if !overBar(tt, id, Point{94, 40}) {
				t.Fatal("ScrollbarAxes(true, true) did not show the vertical bar again")
			}
			if d := tt.Stats(); d.Measured != before.Measured || d.Arranged != before.Arranged {
				t.Fatal("showing and hiding bars laid out")
			}
		})
	}
}

// A table's ScrollbarAxes, Scrollbars and KeepScrollbars are those of
// the list of its rows, which scrolls.
func TestTableScrollbarAxes(t *testing.T) {
	vertical := NewSignal(true)
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		tb = Table(ints(200), self, []TableColumn{{Title: "Name"}}, func(row, col int) { Textf("Cell %d", row) }).
			KeepScrollbars(true).Style(style.Width(200), style.Height(200))
		Effect(func() { tb.ScrollbarAxes(true, vertical.Get()) })
	}, 240, 240)
	tt.MoveTo(Point{230, 230})
	id := tb.Rows.node()
	g := tt.e.barGeometry(id, tt.e.absRect(id))
	p := Point{g.vTrack.X + g.vTrack.W/2, g.vTrack.Y + g.vTrack.H/2}
	if !overBar(tt, id, p) {
		t.Fatalf("the rows' vertical bar is not at %v", p)
	}
	vertical.Set(false)
	tt.Frame()
	if overBar(tt, id, p) {
		t.Fatal("the table did not hide its rows' vertical bar")
	}
	vertical.Set(true)
	tt.Frame()
	if !overBar(tt, id, p) {
		t.Fatal("the table did not show its rows' vertical bar again")
	}
}

// A table's Scrollbars and KeepScrollbars are those of the list of its
// rows.
func TestTableScrollbars(t *testing.T) {
	for _, tc := range []struct {
		name          string
		visible, keep bool
		shown         bool
	}{
		{"default", true, false, false},
		{"kept", true, true, true},
		{"hidden", false, true, false},
	} {
		var tb *TableElement[int, int]
		tt := NewTester(func() {
			tb = Table(ints(200), self, []TableColumn{{Title: "Name"}}, func(row, col int) { Textf("Cell %d", row) }).
				Scrollbars(tc.visible).KeepScrollbars(tc.keep).Style(style.Width(200), style.Height(200))
		}, 240, 240)
		tt.MoveTo(Point{230, 230})
		id := tb.Rows.node()
		if got := tt.e.barsShown(id, tt.e.ext[id]); got != tc.shown {
			t.Errorf("%s: the rows' bars shown %v, want %v", tc.name, got, tc.shown)
		}
		tt.MoveTo(Point{100, 100})
		if got := tt.e.barsShown(id, tt.e.ext[id]); got != tc.visible {
			t.Errorf("%s: hovered, the rows' bars shown %v, want %v", tc.name, got, tc.visible)
		}
	}
}

// Hiding the bar being dragged with the pointer away from the container
// ends the drag, and the bars hide with the pointer away.
func TestScrollbarAxesCancelBeforePainting(t *testing.T) {
	vertical := NewSignal(true)
	clicks := 0
	tt, sc := bothScroller(&clicks, func(sc Element) {
		Effect(func() { sc.ScrollbarAxes(true, vertical.Get()) })
	})
	id := sc.node()
	tt.MoveTo(Point{50, 50})
	g := tt.e.barGeometry(id, tt.e.absRect(id))
	tt.Press(Point{g.v.X + g.v.W/2, g.v.Y + 2}, 0)
	if tt.e.barDrag.id != id {
		t.Fatal("the press did not drag the vertical thumb")
	}
	tt.MoveTo(Point{120, 120})
	vertical.Set(false)
	tt.Frame()
	if tt.e.barDrag.id != 0 || tt.e.barsShown(id, tt.e.ext[id]) {
		t.Fatal("the drag ended by hiding its bar kept the bars showing with the pointer away")
	}
	tt.Release(Point{120, 120})
}

// Hidden, a container's bars take no press, the content under them takes
// it and the pointer's cursor; the wheel and its state still scroll it.
func TestScrollbarsHiddenPreservesScrollingAndContentInput(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		for _, horizontal := range []bool{false, true} {
			for _, visible := range []bool{false, true} {
				t.Run(fmt.Sprintf("scale%g/horizontal%t/visible%t", scale, horizontal, visible), func(t *testing.T) {
					track := NewScrollState()
					clicks := 0
					tt, sc := bothScroller(&clicks, func(sc Element) {
						sc.Scrollbars(visible).TrackScroll(track)
					})
					id := sc.node()
					xe := tt.e.ext[id]
					tt.SetScale(scale)
					tt.Scroll(Point{50, 50}, 30, 40)
					tt.Frame()
					if track.X() != 30 || track.Y() != 40 {
						t.Fatalf("the wheel does not move the state: %v, %v", track.X(), track.Y())
					}
					track.ScrollTo(50, 60)
					tt.Frame()
					g := tt.e.barGeometry(id, tt.e.absRect(id))
					if !visible {
						// Where they would be.
						xe.scroll.bars.hide = 0
						g = tt.e.barGeometry(id, tt.e.absRect(id))
						xe.scroll.bars.hide = barHideAll
					}
					r := g.vTrack
					if horizontal {
						r = g.hTrack
					}
					p := Point{r.X + r.W/2, r.Y + r.H/2}
					tt.MoveTo(p)
					if tt.e.barsShown(id, xe) != visible || overBar(tt, id, p) != visible {
						t.Fatalf("bars shown %v, over one %v, want %v", tt.e.barsShown(id, xe), overBar(tt, id, p), visible)
					}
					want := style.CursorText
					if visible {
						want = style.CursorDefault
					}
					if tt.Cursor() != want {
						t.Fatalf("the cursor is %v, want %v", tt.Cursor(), want)
					}
					tt.ClickAt(p)
					if visible {
						if clicks != 0 {
							t.Fatal("a shown bar let a click through")
						}
					} else if clicks != 1 || xe.scroll.scrollX != 50 || xe.scroll.scrollY != 60 || tt.e.focused == 0 {
						t.Fatalf("a hidden bar took the click or scrolled: %d clicks, at %v, %v, focus %d", clicks, xe.scroll.scrollX, xe.scroll.scrollY, tt.e.focused)
					}
				})
			}
		}
	}
}

// Hiding the bars during a thumb's drag ends it, without scrolling or a
// click of the content, and the content takes the cursor and clicks.
func TestScrollbarsHiddenCancelsActiveDragWithoutContentClick(t *testing.T) {
	visible := NewSignal(true)
	clicks := 0
	tt, sc := bothScroller(&clicks, func(sc Element) {
		Effect(func() { sc.Scrollbars(visible.Get()) })
	})
	id := sc.node()
	xe := tt.e.ext[id]
	tt.Scroll(Point{50, 50}, 30, 40)
	tt.MoveTo(Point{50, 50})
	g := tt.e.barGeometry(id, tt.e.absRect(id))
	x, y := g.h.X+g.h.W/2, g.h.Y+g.h.H/2
	tt.Press(Point{x, y}, 0)
	if tt.e.barDrag.id != id {
		t.Fatal("the press did not drag the thumb")
	}
	tt.MoveTo(Point{x + 10, y})
	beforeX, beforeY := xe.scroll.scrollX, xe.scroll.scrollY
	if beforeX <= 30 || beforeY != 40 {
		t.Fatalf("the thumb did not drag: at %v, %v", beforeX, beforeY)
	}
	visible.Set(false)
	tt.Frame()
	if tt.e.barDrag.id != 0 || tt.e.barsShown(id, xe) {
		t.Fatal("hiding the bars left the drag or the bars")
	}
	if tt.Cursor() != style.CursorText {
		t.Fatalf("hidden, the bar left its cursor: %v", tt.Cursor())
	}
	tt.MoveTo(Point{99, y})
	tt.Release(Point{99, y})
	if xe.scroll.scrollX != beforeX || xe.scroll.scrollY != beforeY || clicks != 0 {
		t.Fatal("the drag ended by hiding scrolled or clicked the content")
	}
	tt.ClickAt(Point{50, y})
	if clicks != 1 {
		t.Fatal("the content does not take clicks")
	}
}

// Shown again, the bars show on hover, without laying anything out.
func TestScrollbarsPolicyResetsByOmissionWithoutRelayout(t *testing.T) {
	visible := NewSignal(false)
	tt := NewTester(func() {
		sc := Box().Label("scroller").Style(style.Width(100), style.Height(100), style.Overflow(style.Scroll))
		Effect(func() { sc.Scrollbars(visible.Get()) })
		sc.Children(func() { Box().Style(style.Width(100), style.Height(400), style.NoShrink(true)) })
	}, 140, 140)
	id := tt.find("scroller")
	tt.MoveTo(Point{50, 50})
	if tt.e.barsShown(id, tt.e.ext[id]) {
		t.Fatal("hidden bars show")
	}
	before := tt.Stats()
	visible.Set(true)
	tt.Frame()
	if !tt.e.barsShown(id, tt.e.ext[id]) {
		t.Fatal("shown again, the bars do not show on hover")
	}
	if d := tt.Stats(); d.Measured != before.Measured || d.Arranged != before.Arranged {
		t.Fatal("showing the bars laid out")
	}
}

// Scrollbars applies to its container alone: not inherited by those
// inside the element, nor to its neighbors.
func TestScrollbarsPolicyDoesNotInheritAndDoesNotHideNeighbor(t *testing.T) {
	tt := NewTester(func() {
		Row().Scrollbars(false).Children(func() {
			Box().Label("hidden").Style(style.Width(100), style.Height(100), style.Overflow(style.Scroll)).Scrollbars(false).Children(func() {
				Box().Style(style.Width(100), style.Height(400), style.NoShrink(true))
			})
			Box().Label("normal").Style(style.Width(100), style.Height(100), style.Overflow(style.Scroll)).Children(func() {
				Box().Style(style.Width(100), style.Height(400), style.NoShrink(true))
			})
		})
	}, 240, 140)
	hidden, normal := tt.find("hidden"), tt.find("normal")
	tt.MoveTo(Point{50, 50})
	if tt.e.barsShown(hidden, tt.e.ext[hidden]) {
		t.Fatal("hidden bars show")
	}
	tt.MoveTo(Point{150, 50})
	if !tt.e.barsShown(normal, tt.e.ext[normal]) {
		t.Fatal("a neighbor took another container's hidden bars")
	}
}

// Hidden bars leave the focus's reveal and assistive technology's scroll
// into view working.
func TestScrollbarsHiddenPreservesKeyboardAndAccessibilityReveal(t *testing.T) {
	track := NewScrollState()
	tt := NewTester(func() {
		ScrollView().Style(style.Width(140), style.Height(100)).Scrollbars(false).TrackScroll(track).Children(func() {
			for i := range 12 {
				Button(fmt.Sprintf("Item %d", i)).Style(style.Height(30), style.NoShrink(true))
			}
		})
	}, 180, 140)
	if err := tt.Click("Item 0"); err != nil {
		t.Fatal(err)
	}
	for range 11 {
		tt.Key(0, KeyTab)
	}
	tt.Frame()
	if track.Y() <= 0 {
		t.Fatal("the focus's reveal no longer scrolls")
	}
	track.ScrollTo(0, 0)
	tt.Frame()
	tt.Frame()
	tt.UseScreenReader()
	tt.Frame()
	last := accessNode(t, tt.accessTree(), RoleButton, "Item 11")
	if last.Actions&platform.ActionScrollIntoView == 0 {
		t.Fatal("hidden bars took assistive technology's scroll into view")
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: last.ID, Action: platform.AccessScrollIntoView})
	tt.Frame()
	if track.Y() <= 0 {
		t.Fatal("assistive technology's scroll into view no longer scrolls")
	}
}

// Hiding the bars changes only their pixels, at the container's edges.
func TestScrollbarsPolicyChangesOnlyIndicatorPixels(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprintf("scale%g", scale), func(t *testing.T) {
			visible := NewSignal(true)
			tt := NewTester(func() {
				th := *LightTheme()
				th.Scrollbar = barRed
				Current().SetTheme(&th)
				sc := Box().Style(style.Width(100), style.Height(100), style.Overflow(style.ScrollBoth))
				Effect(func() { sc.Scrollbars(visible.Get()) })
				sc.Children(func() {
					Box().Style(style.Width(400), style.Height(400), style.NoShrink(true), style.Background(style.RGB(255, 255, 255)))
				})
			}, 140, 140)
			tt.SetScale(scale)
			tt.MoveTo(Point{50, 50})
			before := tt.Image()
			visible.Set(false)
			tt.Frame()
			after := tt.Image()
			changed := 0
			for y := range before.Rect.Dy() {
				for x := range before.Rect.Dx() {
					if before.RGBAAt(x, y) == after.RGBAAt(x, y) {
						continue
					}
					changed++
					if float32(x) < 86*scale && float32(y) < 86*scale || float32(x) >= 100*scale || float32(y) >= 100*scale {
						t.Fatalf("hiding the bars changed the content at %d,%d", x, y)
					}
					if px := after.RGBAAt(x, y); px.R != 255 || px.G != 255 || px.B != 255 {
						t.Fatalf("hidden bars left paint at %d,%d: %v", x, y, px)
					}
				}
			}
			if changed == 0 {
				t.Fatal("the bars shown painted nothing")
			}
		})
	}
}

// A List whose bars are hidden still moves its choice with the keys and
// scrolls to it, from assistive technology's focus.
func TestScrollbarsHiddenListKeepsAccessibleRowScrolling(t *testing.T) {
	sel := NewSignal(-1)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, func(i int, _ ListRow) { Textf("Row %d", i).Style(style.Height(30)) }).
			Select(sel).Style(style.Width(style.Fill), style.Height(style.Fill))
		l.Scrollbars(false)
	}, 160, 120)
	tt.UseScreenReader()
	tt.Frame()
	row := accessNode(t, tt.accessTree(), RoleListItem, "Row 0")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: row.ID, Action: platform.AccessFocus})
	tt.Frame()
	for range 10 {
		tt.Key(0, KeyDown)
	}
	id := l.node()
	off, _, _ := l.v.bar()
	if sel.Peek() != 10 || off <= 0 || tt.e.barsShown(id, tt.e.ext[id]) {
		t.Fatalf("hidden bars changed the list's keys: chose %d, at %v, bars %v", sel.Peek(), off, tt.e.barsShown(id, tt.e.ext[id]))
	}
}

// Of Scrollbars(false) then Scrollbars(true), the last holds: its thumb
// drags.
func TestScrollbarsFinalFluentValueKeepsVisibleThumbDrag(t *testing.T) {
	clicks := 0
	tt, sc := bothScroller(&clicks, func(sc Element) { sc.Scrollbars(false).Scrollbars(true) })
	id := sc.node()
	tt.MoveTo(Point{50, 50})
	g := tt.e.barGeometry(id, tt.e.absRect(id))
	x, y := g.h.X+g.h.W/2, g.h.Y+g.h.H/2
	tt.Press(Point{x, y}, 0)
	if tt.e.barDrag.id != id {
		t.Fatal("the bar shown last does not drag")
	}
	tt.MoveTo(Point{x + 10, y})
	tt.Release(Point{x + 10, y})
	if tt.e.ext[id].scroll.scrollX <= 0 {
		t.Fatal("the thumb did not scroll")
	}
}

// A container kept showing its bars in a group painted apart (Cache)
// paints them as one outside it does.
func TestScrollbarInCachedLayer(t *testing.T) {
	for _, cache := range []bool{false, true} {
		t.Run(fmt.Sprint(cache), func(t *testing.T) {
			tt := NewTester(func() {
				sc := Box().Style(style.Position(style.Absolute), style.Left(160), style.Top(40), style.Width(100), style.Height(100), style.Overflow(style.Scroll)).
					KeepScrollbars(true).ScrollbarStyle(ScrollbarStyle{TrackWidth: 12, ThumbWidth: 6, Track: barRed, Thumb: barRed})
				if cache {
					sc.Cache()
				}
				sc.Children(func() {
					Box().Style(style.Width(100), style.Height(400), style.NoShrink(true), style.Background(style.RGB(255, 255, 255)))
				})
			}, 300, 180)
			if got, want := tt.Image().RGBAAt(254, 90), (color.RGBA{240, 20, 30, 255}); got != want {
				t.Fatalf("the bar's track at (254, 90) is %v, want %v", got, want)
			}
		})
	}
}
