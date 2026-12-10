package ui

import (
	"fmt"
	"testing"

	sty "github.com/egoist/mygo/style"
)

// layoutOnly forces a full relayout from root at (w, h) without painting.
func relayoutAt(e *engine, w, h float32) {
	e.width, e.height = w, h
	e.layout()
}

// markAllDirty marks root dirty so layout must re-run at the same size.
func forceRelayout(e *engine) {
	e.mark(e.root, dirtyLayout)
	e.layout()
}

// buildDeepFlex builds a binary tree of alternating Row and Column containers
// of depth d (2^(d+1)-1 nodes), the classic Yoga/Taffy deep hierarchy benchmark.
func buildDeepFlex(depth int, row bool) {
	if depth == 0 {
		Box().Style(sty.Width(20), sty.Height(14), sty.Grow(1))
		return
	}
	dir := sty.Vertical
	if row {
		dir = sty.Horizontal
	}
	Box().Style(sty.Direction(dir), sty.Grow(1), sty.Padding(2), sty.Gap(2)).Children(func() {
		buildDeepFlex(depth-1, !row)
		buildDeepFlex(depth-1, !row)
	})
}

func BenchmarkLayoutDeepFlexFull(b *testing.B) {
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			buildDeepFlex(9, false) // 1023 nodes
		})
	}, 1000, 800)
	e := tt.e
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		w := float32(1000 + (i&1)*100)
		e.markTree(e.root, dirtyLayout)
		relayoutAt(e, w, 800)
	}
}

func BenchmarkLayoutDeepFlexResize(b *testing.B) {
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			buildDeepFlex(9, false) // 1023 nodes
		})
	}, 1000, 800)
	e := tt.e
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		w := float32(1000 + (i&1)*100)
		relayoutAt(e, w, 800)
	}
}

func BenchmarkLayoutWideColumnResize(b *testing.B) {
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			for range 2000 {
				Row().Style(sty.Height(28), sty.Padding(0, 12), sty.Gap(8)).Children(func() {
					Box().Style(sty.Width(16), sty.Height(16), sty.NoShrink(true))
					Box().Style(sty.Grow(1), sty.Height(16))
					Box().Style(sty.Width(48), sty.Height(18), sty.NoShrink(true))
				})
			}
		})
	}, 800, 600)
	e := tt.e
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		w := float32(800 + (i&1)*80)
		relayoutAt(e, w, 600)
	}
}

func BenchmarkLayoutWideColumnAutoHeightResize(b *testing.B) {
	tt := NewTester(func() {
		ScrollView().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			for range 1000 {
				Row().Style(sty.Padding(6, 12), sty.Gap(8)).Children(func() {
					Box().Style(sty.Width(16), sty.Height(16), sty.NoShrink(true))
					Column().Style(sty.Grow(1), sty.Gap(2)).Children(func() {
						Box().Style(sty.Height(16))
						Box().Style(sty.Height(12))
					})
					Box().Style(sty.Width(48), sty.Height(18), sty.NoShrink(true))
				})
			}
		})
	}, 800, 600)
	e := tt.e
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		w := float32(800 + (i&1)*80)
		relayoutAt(e, w, 600)
	}
}

func BenchmarkLayoutSingleDirtyInScroll(b *testing.B) {
	var target nodeID
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			ScrollView().Style(sty.Grow(1)).Children(func() {
				for i := range 2000 {
					Row().Style(sty.Height(28), sty.Padding(0, 12), sty.Gap(8)).Children(func() {
						Box().Style(sty.Width(16), sty.Height(16), sty.NoShrink(true))
						el := Box().Style(sty.Grow(1), sty.Height(16))
						if i == 5 {
							target = el.id
						}
						Box().Style(sty.Width(48), sty.Height(18), sty.NoShrink(true))
					})
				}
			})
		})
	}, 800, 600)
	e := tt.e
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		e.mark(target, dirtyLayout)
		e.layout()
	}
}

func BenchmarkLayoutTwoDirtyInScroll(b *testing.B) {
	var t1, t2 nodeID
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			ScrollView().Style(sty.Grow(1)).Children(func() {
				for i := range 2000 {
					Row().Style(sty.Height(28), sty.Padding(0, 12), sty.Gap(8)).Children(func() {
						Box().Style(sty.Width(16), sty.Height(16), sty.NoShrink(true))
						el := Box().Style(sty.Grow(1), sty.Height(16))
						if i == 3 {
							t1 = el.id
						} else if i == 10 {
							t2 = el.id
						}
						Box().Style(sty.Width(48), sty.Height(18), sty.NoShrink(true))
					})
				}
			})
		})
	}, 800, 600)
	e := tt.e
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		e.mark(t1, dirtyLayout)
		e.mark(t2, dirtyLayout)
		e.layout()
	}
}

func BenchmarkLayoutSingleDirtyInRow(b *testing.B) {
	var target nodeID
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			Row().Style(sty.Grow(1), sty.Gap(8)).Children(func() {
				Column().Style(sty.Width(220), sty.Gap(4)).Children(func() {
					for i := range 200 {
						el := Box().Style(sty.Height(24))
						if i == 100 {
							target = el.id
						}
					}
				})
				Column().Style(sty.Grow(1), sty.Gap(4)).Children(func() {
					for range 500 {
						Row().Style(sty.Height(28), sty.Gap(8)).Children(func() {
							Box().Style(sty.Width(20), sty.Height(20))
							Box().Style(sty.Grow(1), sty.Height(20))
						})
					}
				})
			})
		})
	}, 1000, 700)
	e := tt.e
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		e.mark(target, dirtyLayout)
		e.layout()
	}
}

func BenchmarkLayoutWrapChipsResize(b *testing.B) {
	tt := NewTester(func() {
		Row().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Wrap(true), sty.GapX(6), sty.GapY(6), sty.Padding(12)).Children(func() {
			for i := range 500 {
				Box().Style(sty.Width(float32(40 + (i*17)%60)), sty.Height(24))
			}
		})
	}, 800, 600)
	e := tt.e
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		w := float32(700 + (i&1)*200)
		relayoutAt(e, w, 600)
	}
}

func BenchmarkLayoutGridResize(b *testing.B) {
	tt := NewTester(func() {
		Box().Style(sty.Width(sty.Fill), sty.Height(sty.Fill),
			sty.Columns(sty.Tracks(sty.Fixed(80), sty.Fr(1), sty.Fr(2), sty.FitContent(), sty.Fr(1))),
			sty.Gap(8), sty.Padding(8)).Children(func() {
			for i := range 500 {
				Box().Style(sty.Width(float32(30 + (i%5)*10)), sty.Height(24))
			}
		})
	}, 900, 600)
	e := tt.e
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		w := float32(800 + (i&1)*150)
		relayoutAt(e, w, 600)
	}
}

func BenchmarkLayoutAbsolute600(b *testing.B) {
	var container nodeID
	tt := NewTester(func() {
		el := Box().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			for i := range 600 {
				Box().Style(sty.Position(sty.Absolute),
					sty.Left(float32(8+(i%30)*29)), sty.Top(float32(8+(i/30)*31)),
					sty.Width(24), sty.Height(24))
			}
		})
		container = el.id
	}, 900, 640)
	e := tt.e
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		e.mark(container, dirtyLayout)
		e.layout()
	}
}

func BenchmarkLayoutDashboardAppResize(b *testing.B) {
	tt := NewTester(func() {
		Row().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			// Sidebar
			Column().Style(sty.Width(220), sty.Padding(12), sty.Gap(4)).Children(func() {
				for i := range 30 {
					Row().Style(sty.Height(30), sty.Gap(8), sty.Padding(0, 8)).Children(func() {
						Box().Style(sty.Width(16), sty.Height(16), sty.NoShrink(true))
						Text(fmt.Sprintf("Item %d", i)).Style(sty.Grow(1), sty.NoWrap(true))
					})
				}
			})
			// Main pane
			Column().Style(sty.Grow(1), sty.Padding(16), sty.Gap(12)).Children(func() {
				// Header
				Row().Style(sty.Height(40), sty.Gap(8)).Children(func() {
					Text("Dashboard").Style(sty.FontSize(18), sty.NoWrap(true))
					Spacer()
					Box().Style(sty.Width(180), sty.Height(32))
					Box().Style(sty.Width(80), sty.Height(32))
				})
				// 12 Cards in 3 rows of 4
				for r := range 3 {
					Row().Style(sty.Gap(12), sty.Grow(1)).Children(func() {
						for col := range 4 {
							Column().Style(sty.Grow(1), sty.Padding(12), sty.Gap(6)).Children(func() {
								Text(fmt.Sprintf("Metric %d", r*4+col)).Style(sty.FontSize(12), sty.NoWrap(true))
								Text("42.8%").Style(sty.FontSize(24), sty.NoWrap(true))
								Box().Style(sty.Width(sty.Fill), sty.Height(6))
								Row().Style(sty.Gap(6)).Children(func() {
									Box().Style(sty.Grow(1), sty.Height(14))
									Box().Style(sty.Width(40), sty.Height(14))
								})
							})
						}
					})
				}
			})
		})
	}, 1200, 800)
	e := tt.e
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		w := float32(1100 + (i&1)*200)
		relayoutAt(e, w, 800)
	}
}
