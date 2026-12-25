package ui

import (
	"strings"
	"testing"

	sty "github.com/egoist/mygo/style"
)

func nearF(a, b float32) bool { return a-b < 0.01 && b-a < 0.01 }

func nearRect(a, b Rect) bool {
	return nearF(a.X, b.X) && nearF(a.Y, b.Y) && nearF(a.W, b.W) && nearF(a.H, b.H)
}

// boxesOf lays out view in a w×h window and returns the boxes of the
// elements labeled names.
func boxesOf(t *testing.T, view func(), w, h float32, names ...string) (map[string]Rect, *Tester) {
	t.Helper()
	tt := NewTester(view, w, h)
	b := map[string]Rect{}
	for _, n := range names {
		b[n] = box(t, tt, n)
	}
	return b, tt
}

func checkBoxes(t *testing.T, b, want map[string]Rect) {
	t.Helper()
	for k, w := range want {
		if !nearRect(b[k], w) {
			t.Errorf("%s at %v, want %v", k, b[k], w)
		}
	}
}

func cellBox(name string, st sty.Attr) { Box().Label(name).Style(st) }

func TestGrid(t *testing.T) {
	t.Run("equal columns and spans", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Repeat(3, sty.Fr(1))), sty.Gap(10), sty.Padding(5), sty.Width(320)).Children(func() {
				cellBox("a", sty.Height(20))
				cellBox("b", sty.Of(sty.Height(40), sty.ColumnSpan(2)))
				cellBox("c", sty.Of(sty.Height(10), sty.ColumnSpan(-1)))
				cellBox("d", sty.Of(sty.Height(10), sty.ColumnStart(3), sty.RowStart(3)))
				cellBox("e", sty.Height(10))
			})
		}, 400, 300, "a", "b", "c", "d", "e")
		// 310 DIPs of content and two gaps: columns of 96.67.
		col := (310 - 20) / float32(3)
		checkBoxes(t, b, map[string]Rect{
			"a": {5, 5, col, 20},
			"b": {5 + col + 10, 5, 2*col + 10, 40},
			"c": {5, 55, 310, 10},
			"d": {5 + 2*col + 20, 75, col, 10},
			"e": {5, 75, col, 10},
		})
	})
	t.Run("tracks", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Tracks(sty.Fixed(100), sty.FitContent(), sty.Fr(1), sty.Fr(2))), sty.GapX(10), sty.Width(500)).Children(func() {
				cellBox("a", sty.Height(10))
				cellBox("b", sty.Of(sty.Width(60), sty.Height(10)))
				cellBox("c", sty.Height(10))
				cellBox("d", sty.Height(10))
			})
		}, 600, 100, "a", "b", "c", "d")
		// 500 - 100 - 60 - 30 of gaps leaves 310 for 3fr.
		checkBoxes(t, b, map[string]Rect{"a": {0, 0, 100, 10}, "b": {110, 0, 60, 10}, "c": {180, 0, 310.0 / 3, 10}, "d": {190 + 310.0/3, 0, 620.0 / 3, 10}})
	})
	t.Run("alignment in cells", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.Rows(sty.Tracks(sty.Fixed(50))), sty.Width(200), sty.JustifyItems(sty.Center), sty.Align(sty.End)).Children(func() {
				cellBox("a", sty.Of(sty.Width(20), sty.Height(10)))
				cellBox("b", sty.Of(sty.Width(20), sty.Height(10), sty.JustifySelf(sty.Start), sty.AlignSelf(sty.Start)))
			})
		}, 300, 200, "a", "b")
		checkBoxes(t, b, map[string]Rect{"a": {40, 40, 20, 10}, "b": {100, 0, 20, 10}})
	})
	t.Run("fit content and stretch", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Row().Style(sty.Align(sty.Start)).Children(func() {
				Box().Label("grid").Style(sty.Columns(sty.Tracks(sty.FitContent(), sty.FitContent()))).Children(func() {
					cellBox("a", sty.Of(sty.Width(30), sty.Height(10)))
					cellBox("b", sty.Of(sty.Width(50), sty.Height(10)))
				})
			})
			Box().Style(sty.Columns(sty.Tracks(sty.FitContent(), sty.FitContent())), sty.Width(200)).Children(func() {
				cellBox("c", sty.Of(sty.Height(10), sty.MinWidth(30)))
				cellBox("d", sty.Of(sty.Height(10), sty.MinWidth(50)))
			})
		}, 300, 200, "grid", "a", "b", "c", "d")
		if b["grid"].W != 80 || b["b"].X != 30 {
			t.Errorf("a grid of tracks fitting their content is %v wide, with b at %v", b["grid"], b["b"])
		}
		// The room left stretches the tracks.
		if b["c"].W != 90 || b["d"].W != 110 {
			t.Errorf("tracks did not stretch: %v %v", b["c"], b["d"])
		}
	})
	t.Run("rows grow with content", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Column().Children(func() {
				Box().Label("grid").Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.GapY(4)).Children(func() {
					Text("one").Label("one")
					Text(strings.Repeat("word ", 30))
					cellBox("x", sty.Height(25))
				})
			})
		}, 200, 400, "grid", "x", "one")
		if b["x"].Y <= b["one"].Y+b["one"].H || b["grid"].H != b["x"].Y+25-b["grid"].Y {
			t.Errorf("rows did not take the wrapped text's height: grid %v, x %v", b["grid"], b["x"])
		}
	})
	t.Run("justify and align content", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Repeat(2, sty.Fixed(40))), sty.Rows(sty.Repeat(2, sty.Fixed(20))), sty.Width(200), sty.Height(100),
				sty.Justify(sty.SpaceBetween), sty.AlignContent(sty.Center)).Children(func() {
				cellBox("a", sty.Attr{})
				cellBox("b", sty.Attr{})
				cellBox("c", sty.Attr{})
			})
		}, 300, 200, "a", "b", "c")
		checkBoxes(t, b, map[string]Rect{"a": {0, 30, 40, 20}, "b": {160, 30, 40, 20}, "c": {0, 50, 40, 20}})
	})
	t.Run("absolute children and scrolling", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Label("g").Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.Width(100), sty.Height(50), sty.Overflow(sty.Scroll)).Children(func() {
				cellBox("a", sty.Height(40))
				cellBox("b", sty.Height(40))
				cellBox("c", sty.Height(40))
				cellBox("abs", sty.Of(sty.Position(sty.Absolute), sty.Right(0), sty.Top(0), sty.Width(10), sty.Height(10)))
			})
		}, 300, 200, "a", "c", "abs")
		checkBoxes(t, b, map[string]Rect{"a": {0, 0, 50, 40}, "c": {0, 40, 50, 40}, "abs": {90, 0, 10, 10}})
	})
}

// Tracks with a minimum, as CSS's minmax(120px, 1fr) and minmax(auto, 1fr):
// an Fr track whose share would be less than its minimum keeps its
// minimum, the other Fr tracks share the rest, and the grid overflows.
func TestGridTrackMinimums(t *testing.T) {
	t.Run("a floor on an fr", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Label("g").Style(sty.Columns(sty.Tracks(sty.Fr(1).Min(120), sty.Fixed(150))), sty.Width(200)).Children(func() {
				cellBox("a", sty.Height(10))
				cellBox("b", sty.Height(10))
			})
			Box().Style(sty.Columns(sty.Tracks(sty.Fr(1).Min(120), sty.Fixed(150))), sty.Width(400)).Children(func() {
				cellBox("c", sty.Height(10))
				cellBox("d", sty.Height(10))
			})
		}, 500, 100, "g", "a", "b", "c", "d")
		// The grid keeps its width, and its tracks overflow it.
		checkBoxes(t, b, map[string]Rect{"g": {0, 0, 200, 10}, "a": {0, 0, 120, 10}, "b": {120, 0, 150, 10}, "c": {0, 10, 250, 10}, "d": {250, 10, 150, 10}})
	})
	t.Run("the rest redistributed", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Tracks(sty.Fr(1).Min(150), sty.Fr(1), sty.Fr(2))), sty.Width(300)).Children(func() {
				cellBox("a", sty.Height(10))
				cellBox("b", sty.Height(10))
				cellBox("c", sty.Height(10))
			})
			// 80 each, then 70 once the first is set aside, which sets
			// the second aside too: 60 for the last.
			Box().Style(sty.Columns(sty.Tracks(sty.Fr(1).Min(100), sty.Fr(1).Min(80), sty.Fr(1))), sty.Width(240)).Children(func() {
				cellBox("d", sty.Height(10))
				cellBox("e", sty.Height(10))
				cellBox("f", sty.Height(10))
			})
		}, 500, 100, "a", "b", "c", "d", "e", "f")
		checkBoxes(t, b, map[string]Rect{
			"a": {0, 0, 150, 10}, "b": {150, 0, 50, 10}, "c": {200, 0, 100, 10},
			"d": {0, 10, 100, 10}, "e": {100, 10, 80, 10}, "f": {180, 10, 60, 10},
		})
	})
	t.Run("the automatic minimum", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Tracks(sty.Fr(1).MinContent(), sty.Fr(1).MinContent())), sty.Width(200)).Children(func() {
				cellBox("a", sty.Of(sty.MinWidth(160), sty.Height(10)))
				cellBox("b", sty.Height(10))
			})
			// Fr keeps its minimum of 0.
			Box().Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.Width(200)).Children(func() {
				cellBox("c", sty.Of(sty.MinWidth(160), sty.Height(10)))
				cellBox("d", sty.Height(10))
			})
		}, 500, 100, "a", "b", "c", "d")
		checkBoxes(t, b, map[string]Rect{"a": {0, 0, 160, 10}, "b": {160, 0, 40, 10}, "c": {0, 10, 160, 10}, "d": {100, 10, 100, 10}})
	})
	t.Run("items spanning tracks", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Tracks(sty.Fr(1).MinContent(), sty.Fr(3).MinContent())), sty.GapX(20), sty.Width(100)).Children(func() {
				cellBox("wide", sty.Of(sty.MinWidth(220), sty.Height(10), sty.ColumnSpan(2)))
				cellBox("a", sty.Height(10))
				cellBox("b", sty.Height(10))
			})
		}, 500, 100, "a", "b")
		// 200 beside the gap, shared 1 to 3.
		checkBoxes(t, b, map[string]Rect{"a": {0, 10, 50, 10}, "b": {70, 10, 150, 10}})
	})
	t.Run("rows", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Row().Style(sty.Align(sty.Start)).Children(func() {
				Box().Style(sty.Columns(sty.Repeat(1, sty.Fr(1))), sty.Rows(sty.Tracks(sty.Fr(1).Min(70), sty.Fr(1))), sty.Height(100), sty.Width(50)).Children(func() {
					cellBox("a", sty.Attr{})
					cellBox("b", sty.Attr{})
				})
				Box().Style(sty.Columns(sty.Repeat(1, sty.Fr(1))), sty.Rows(sty.Tracks(sty.Fr(1).MinContent(), sty.Fr(1).MinContent())), sty.Height(100), sty.Width(50), sty.Align(sty.Start)).Children(func() {
					cellBox("c", sty.Height(80))
					cellBox("d", sty.Height(10))
				})
			})
		}, 500, 200, "a", "b", "c", "d")
		checkBoxes(t, b, map[string]Rect{"a": {0, 0, 50, 70}, "b": {0, 70, 50, 30}, "c": {50, 0, 50, 80}, "d": {50, 80, 50, 10}})
	})
	t.Run("the room a row gives", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Row().Style(sty.Align(sty.Start), sty.Width(300)).Children(func() {
				// In a row, a grid is as wide as its tracks at their
				// content's size, the fr tracks as wide as the widest
				// fr's least size asks, as before 1.0.
				Box().Label("g").Style(sty.Columns(sty.Tracks(sty.Fr(1).Min(100), sty.Fr(1)))).Children(func() {
					cellBox("a", sty.Height(10))
					cellBox("b", sty.Height(10))
				})
			})
		}, 500, 100, "g", "a", "b")
		checkBoxes(t, b, map[string]Rect{"g": {0, 0, 200, 10}, "a": {0, 0, 100, 10}, "b": {100, 0, 100, 10}})
	})
}

// Percentages of a grid's children are of their cells, and count as
// automatic sizes while the tracks are sized.
func TestGridPercentages(t *testing.T) {
	t.Run("fill width", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.Gap(12)).Children(func() {
				Box().Label("a").Style(sty.Width(sty.Fill), sty.Padding(12)).Children(func() { Text("card-a") })
				Box().Label("b").Style(sty.Padding(12)).Children(func() { Text("card-b") })
			})
		}, 600, 400, "a", "b")
		// Two columns of 294 and a gap of 12.
		if a, bb := b["a"], b["b"]; !nearF(a.X, 0) || !nearF(a.W, 294) || !nearF(bb.X, 306) || !nearF(bb.W, 294) {
			t.Errorf("a at %v and b at %v, want both 294 wide, b at 306", a, bb)
		}
	})
	t.Run("fill height in definite rows", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.Rows(sty.Repeat(2, sty.Fixed(100))), sty.GapY(10), sty.Height(300), sty.Align(sty.Start)).Children(func() {
				cellBox("a", sty.Height(sty.Fill))
				cellBox("b", sty.Height(sty.Percent(50)))
				cellBox("c", sty.Height(10))
			})
		}, 400, 400, "a", "b", "c")
		checkBoxes(t, b, map[string]Rect{"a": {0, 0, 200, 100}, "b": {200, 0, 200, 50}, "c": {0, 110, 200, 10}})
	})
	t.Run("fill height in rows fitting their content", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Repeat(1, sty.Fr(1))), sty.Height(300)).Children(func() {
				Box().Label("a").Style(sty.Height(sty.Fill)).Children(func() { Box().Style(sty.Height(40)) })
				cellBox("b", sty.Height(20))
			})
		}, 400, 400, "a", "b")
		// Rows of 40 and 20 share the 240 DIPs left: a fills its row, not
		// the grid.
		checkBoxes(t, b, map[string]Rect{"a": {0, 0, 400, 160}, "b": {0, 160, 400, 20}})
	})
	t.Run("in columns fitting their content", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Tracks(sty.FitContent(), sty.FitContent(), sty.Fr(1))), sty.Width(400)).Children(func() {
				Box().Label("a").Style(sty.Width(sty.Fill), sty.Height(10)).Children(func() { Box().Style(sty.Width(80)) })
				Box().Label("b").Style(sty.Width(sty.Percent(50)), sty.Height(10)).Children(func() { Box().Style(sty.Width(60)) })
				cellBox("c", sty.Height(10))
			})
		}, 500, 100, "a", "b", "c")
		// The columns fit the content, 80 and 60; the percentages are of
		// them.
		checkBoxes(t, b, map[string]Rect{"a": {0, 0, 80, 10}, "b": {80, 0, 30, 10}, "c": {140, 0, 260, 10}})
	})
}

// An item stretched across its cell is as high as its content is at the
// cell's width: a card whose picture is a share of its width and of an
// aspect ratio, which clips, as a grid of thumbnails has.
func TestGridItemHeightAtItsWidth(t *testing.T) {
	b, _ := boxesOf(t, func() {
		Box().Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.GapX(10), sty.Width(260)).Children(func() {
			Column().Label("card").Children(func() {
				Box().Label("thumb").Style(sty.Width(sty.Fill), sty.AspectRatio(16.0/9), sty.Overflow(sty.Clip))
				Text("Name")
			})
			cellBox("other", sty.Height(10))
		})
	}, 400, 400, "card", "thumb", "other")
	if th := b["thumb"]; !nearF(th.W, 125) || !nearF(th.H, 125*9.0/16) {
		t.Errorf("thumb at %v, want 125×70.3", th)
	}
	if c := b["card"]; c.H <= b["thumb"].H {
		t.Errorf("card at %v, no higher than its picture %v", c, b["thumb"])
	}
}

func TestFlexWrap(t *testing.T) {
	t.Run("gaps and align content", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Row().Style(sty.Wrap(true), sty.Width(100), sty.Height(100), sty.GapX(10), sty.GapY(6), sty.AlignContent(sty.Center), sty.Align(sty.Start)).Children(func() {
				cellBox("a", sty.Of(sty.Width(40), sty.Height(10)))
				cellBox("b", sty.Of(sty.Width(40), sty.Height(10)))
				cellBox("c", sty.Of(sty.Width(40), sty.Height(10)))
			})
		}, 200, 200, "a", "b", "c")
		// Two lines of 10 and a gap of 6: 74 left, 37 above.
		checkBoxes(t, b, map[string]Rect{"a": {0, 37, 40, 10}, "b": {50, 37, 40, 10}, "c": {0, 53, 40, 10}})
	})
	t.Run("stretched lines", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Row().Style(sty.Wrap(true), sty.Width(100), sty.Height(100), sty.AlignContent(sty.Stretch), sty.Align(sty.Stretch)).Children(func() {
				cellBox("a", sty.Width(60))
				cellBox("b", sty.Width(60))
			})
		}, 200, 200, "a", "b")
		if b["a"].H != 50 || b["b"].Y != 50 {
			t.Errorf("lines did not stretch: %v %v", b["a"], b["b"])
		}
	})
	t.Run("lines as high as their highest, the container as its lines", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Column().Style(sty.Align(sty.Start)).Children(func() {
				Row().Label("r").Style(sty.Wrap(true), sty.Width(100), sty.Gap(4), sty.Align(sty.Center)).Children(func() {
					cellBox("a", sty.Of(sty.Width(40), sty.Height(10)))
					cellBox("b", sty.Of(sty.Width(40), sty.Height(20)))
					cellBox("c", sty.Of(sty.Width(70), sty.Height(10)))
					cellBox("d", sty.Of(sty.Grow(1), sty.Height(10)))
				})
			})
		}, 200, 200, "r", "a", "b", "c", "d")
		// a and b on a line 20 high, c and d (grown to the rest) below.
		checkBoxes(t, b, map[string]Rect{"r": {0, 0, 100, 34}, "a": {0, 5, 40, 10}, "b": {44, 0, 40, 20}, "c": {0, 24, 70, 10}, "d": {74, 24, 26, 10}})
	})
	t.Run("a wrapping column", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Column().Style(sty.Wrap(true), sty.Height(50), sty.Width(200), sty.GapX(8), sty.Align(sty.Start)).Children(func() {
				cellBox("a", sty.Of(sty.Width(30), sty.Height(30)))
				cellBox("b", sty.Of(sty.Width(40), sty.Height(30)))
			})
		}, 300, 200, "a", "b")
		checkBoxes(t, b, map[string]Rect{"a": {0, 0, 30, 30}, "b": {38, 0, 40, 30}})
	})
}

// A change in a grid lays out what it must: the grid and the cell that
// changed, measuring that cell alone, its siblings keeping what they
// measured, unless the change moves the tracks.
func TestGridRelaysOutOnlyWhatChanged(t *testing.T) {
	label, fit := NewSignal("one"), NewSignal("one")
	tt := NewTester(func() {
		Box().Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.Gap(8), sty.Width(300)).Children(func() {
			for i := range 20 {
				if i == 4 {
					Text(label)
				} else {
					Text("cell")
				}
			}
		})
		Box().Style(sty.Columns(sty.Tracks(sty.FitContent(), sty.Fr(1))), sty.Gap(8), sty.Width(300)).Children(func() {
			for i := range 20 {
				if i == 4 {
					Text(fit)
				} else {
					Text("cell")
				}
			}
		})
		Text("outside")
	}, 400, 400)
	before := tt.Stats()
	label.Set("two words")
	tt.Frame()
	d := diff(tt.Stats(), before)
	// The text, and the grid and the root around it.
	if d.Measured > 3 || d.Shaped > 1 || d.Bindings != 1 {
		t.Errorf("a cell's change measured %d nodes, shaped %d texts, ran %d bindings", d.Measured, d.Shaped, d.Bindings)
	}
	// A column fitting its content changes width: its cells and those
	// beside them are measured at their new widths, those of the other
	// grid not.
	before = tt.Stats()
	fit.Set("several more words")
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Measured > 23 || d.Shaped > 2 {
		t.Errorf("a column's new width measured %d nodes, shaped %d texts", d.Measured, d.Shaped)
	}
	// Idle: nothing lays out.
	before = tt.Stats()
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Measured != 0 || d.Arranged != 0 {
		t.Errorf("an idle frame measured %d, arranged %d", d.Measured, d.Arranged)
	}
	tt.Untracked()
}

// Chips wrapping in a row lay out anew only the row when one is added.
func TestWrapAddsALine(t *testing.T) {
	n := NewSignal(3)
	tt := NewTester(func() {
		Row().Label("chips").Style(sty.Wrap(true), sty.Width(100), sty.Gap(4)).Children(func() {
			For(func() []int {
				out := make([]int, n.Get())
				for i := range out {
					out[i] = i
				}
				return out
			}, func(i int) int { return i }, func(i int) {
				Box().Style(sty.Width(30), sty.Height(20))
			})
		})
	}, 300, 300)
	if r := box(t, tt, "chips"); r.H != 20 {
		t.Fatalf("three chips of 30 in 100 take %v", r)
	}
	n.Set(4)
	tt.Frame()
	if r := box(t, tt, "chips"); r.H != 44 {
		t.Errorf("four chips of 30 in 100 take %v, want two lines", r)
	}
}

// The same tracks make the same TrackList, so that a style made again with
// them is the same style.
func TestTrackListsCompare(t *testing.T) {
	if sty.Tracks(sty.Fr(1), sty.Fr(1)) != sty.Repeat(2, sty.Fr(1)) || sty.Tracks(sty.Fixed(10)) == sty.Tracks(sty.Fixed(11)) {
		t.Error("track lists do not compare by their tracks")
	}
	if (sty.Columns(sty.Repeat(3, sty.Fr(1).Min(20)))) != (sty.Columns(sty.Repeat(3, sty.Fr(1).Min(20)))) {
		t.Error("styles with the same tracks differ")
	}
}

// In a grid, the items of a row aligned by their baselines line them up,
// and the row is as high as that takes; elements without text line up
// their bottoms, below their top margins.
func TestGridBaseline(t *testing.T) {
	b, _ := boxesOf(t, func() {
		Column().Style(sty.Align(sty.Start)).Children(func() {
			Box().Label("grid").Style(sty.Columns(sty.Tracks(sty.Fixed(100), sty.Fixed(100))), sty.Align(sty.Baseline)).Children(func() {
				cellBox("a", sty.Of(sty.Height(20), sty.Margin(5, 0, 0, 0)))
				cellBox("b", sty.Height(50))
				cellBox("c", sty.Height(10))
				cellBox("d", sty.Of(sty.Height(30), sty.Margin(0, 0, 4, 0), sty.AlignSelf(sty.Start)))
			})
			Box().Label("fixed").Style(sty.Columns(sty.Tracks(sty.Fixed(100), sty.Fixed(100))), sty.Rows(sty.Tracks(sty.Fixed(200))), sty.Align(sty.Baseline)).Children(func() {
				cellBox("e", sty.Height(20))
				cellBox("f", sty.Of(sty.Height(50), sty.Margin(3, 0, 0, 0)))
			})
		})
	}, 400, 600, "grid", "a", "b", "c", "d", "fixed", "e", "f")
	checkBoxes(t, b, map[string]Rect{
		"grid":  {0, 0, 200, 84},
		"a":     {0, 30, 100, 20},
		"b":     {100, 0, 100, 50},
		"c":     {0, 50, 100, 10},
		"d":     {100, 50, 100, 30},
		"fixed": {0, 84, 200, 200},
		"e":     {0, 84 + 33, 100, 20},
		"f":     {100, 84 + 3, 100, 50},
	})
}

// Texts of different sizes in a grid's row line up their first lines.
func TestGridBaselineText(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(sty.Columns(sty.Tracks(sty.FitContent(), sty.FitContent())), sty.Align(sty.Baseline)).Children(func() {
			Text("Big").Style(sty.FontSize(40))
			Text("small").Style(sty.FontSize(12), sty.Margin(2, 0, 0, 0))
		})
	}, 400, 200)
	big, small := tt.find("Big"), tt.find("small")
	bb, _ := tt.e.baselineOf(big)
	sb, _ := tt.e.baselineOf(small)
	if by, sy := tt.e.absRect(big).Y+bb, tt.e.absRect(small).Y+sb; !nearF(by, sy) {
		t.Errorf("baselines at %v and %v", by, sy)
	}
}

// Measuring a grid at another width, to find how wide its content is, lays
// out the children aligned by their baselines at that width: they get their
// own back, though the grid's size stays.
func TestGridBaselineMeasured(t *testing.T) {
	mk := func(w float32) *Tester {
		return NewTester(func() {
			Box().Style(sty.Columns(sty.Tracks(sty.Fixed(40), sty.Fr(1), sty.Fr(2))), sty.Overflow(sty.ScrollX)).Children(func() {
				Box()
				Box()
				Box().Children(func() {
					Box().Style(sty.Columns(sty.RepeatAutoFit(sty.Fr(1).Min(45)))).Children(func() {
						Text("a line of text that wraps in a narrow box").Label("text").Style(sty.AlignSelf(sty.Baseline))
					})
				})
			})
		}, w, 200)
	}
	fresh := mk(290)
	defer fresh.Close()
	want := box(t, fresh, "text")
	tt := mk(290)
	defer tt.Close()
	tt.Resize(291, 200)
	tt.Resize(290, 200)
	if got := box(t, tt, "text"); got != want {
		t.Errorf("resized and back, the text is at %v, want %v", got, want)
	}
}

// The margins of a grid's children keep them from their cells' edges,
// count in the tracks fitting their content, and, automatic, take the
// room left in the cell, as CSS's; right to left, they mirror.
func TestGridMargins(t *testing.T) {
	view := func(rtl bool) func() {
		return func() {
			g := Box().Label("grid").Style(sty.Columns(sty.Tracks(sty.Fixed(100), sty.FitContent())), sty.Rows(sty.Repeat(2, sty.Fixed(60))), sty.Width(300), sty.Justify(sty.Start))
			if rtl {
				g.Direction(RightToLeft)
			}
			g.Children(func() {
				cellBox("stretched", sty.Margin(5, 10, 15, 20))
				cellBox("fit", sty.Of(sty.Width(50), sty.Height(10), sty.Margin(0, 7, 0, 3)))
				cellBox("centered", sty.Of(sty.Width(40), sty.Height(20), sty.Margin(sty.AutoMargin)))
				cellBox("end", sty.Of(sty.Width(40), sty.Height(20), sty.Margin(0, 0, 0, sty.AutoMargin)))
			})
		}
	}
	b, _ := boxesOf(t, view(false), 400, 300, "stretched", "fit", "centered", "end")
	checkBoxes(t, b, map[string]Rect{
		// 100 less 20 and 10 across, 60 less 5 and 15 down.
		"stretched": {20, 5, 70, 40},
		// The second column is 60 wide: its box and margins.
		"fit":      {103, 0, 50, 10},
		"centered": {30, 80, 40, 20},
		"end":      {100 + 20, 60, 40, 20},
	})
	// Right to left, the first column is at the right of the 300 DIPs,
	// the second, 60 wide, beside it; the margins stay on their sides.
	b, _ = boxesOf(t, view(true), 400, 300, "stretched", "fit", "centered", "end")
	checkBoxes(t, b, map[string]Rect{
		"stretched": {200 + 20, 5, 70, 40},
		"fit":       {140 + 3, 0, 50, 10},
		"centered":  {200 + 30, 80, 40, 20},
		"end":       {140 + 20, 60, 40, 20},
	})
}

// Items spanning several tracks that fit their content: the tracks are as
// large together as the item asks, shared as CSS shares it (the boxes are
// those of the same grids in Chrome).
func TestGridSpanningItems(t *testing.T) {
	fit := func(n int) sty.Attr { return sty.Columns(sty.Repeat(n, sty.FitContent())) }
	size := func(w, h float32) sty.Attr { return sty.Of(sty.Width(w), sty.Height(h)) }
	for _, c := range []struct {
		name string
		grid sty.Attr
		kids func()
		want map[string]Rect
	}{
		{"alone", fit(2), func() {
			cellBox("a", sty.Of(size(100, 80), sty.ColumnSpan(2), sty.RowSpan(2)))
		}, map[string]Rect{"grid": {0, 0, 100, 80}, "a": {0, 0, 100, 80}}},
		{"a picture beside two lines", sty.Of(fit(2), sty.GapX(10)), func() {
			cellBox("picture", sty.Of(size(80, 80), sty.RowSpan(2)))
			cellBox("title", size(120, 20))
			cellBox("subtitle", size(60, 14))
		}, map[string]Rect{"grid": {0, 0, 210, 80}, "title": {90, 0, 120, 20}, "subtitle": {90, 43, 60, 14}}},
		{"a track with no item of its own takes the rest", sty.Of(fit(2), sty.GapY(5)), func() {
			cellBox("tall", sty.Of(size(50, 115), sty.RowSpan(2)))
			cellBox("line", sty.Of(sty.Width(30), sty.MinHeight(10)))
		}, map[string]Rect{"grid": {0, 0, 80, 115}, "line": {50, 0, 30, 10}}},
		{"fewer tracks first, in any order", fit(4), func() {
			cellBox("three", sty.Of(size(150, 10), sty.ColumnSpan(3)))
			cellBox("two", sty.Of(size(190, 10), sty.ColumnSpan(2)))
			cellBox("last", sty.Of(size(20, 10), sty.ColumnStart(4)))
		}, map[string]Rect{"grid": {0, 0, 210, 20}, "two": {0, 10, 190, 10}, "last": {190, 10, 20, 10}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			names := []string{"grid"}
			for n := range c.want {
				names = append(names, n)
			}
			b, _ := boxesOf(t, func() {
				Row().Style(sty.Align(sty.Start)).Children(func() {
					Box().Label("grid").Style(c.grid).Children(c.kids)
				})
			}, 600, 400, names...)
			checkBoxes(t, b, c.want)
		})
	}
}
