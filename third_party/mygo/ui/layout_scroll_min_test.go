package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// A minimum in percent on an axis that scrolls is of the scrollport, as
// CSS's min-width: 100% in a box that scrolls: a table of MinWidth(Fill)
// in a column that scrolls sideways spans the column in the frame it lays
// out, and is wider, and scrolls, only as its content needs.
func TestScrollXColumnMinWidthPercentIsOfScrollport(t *testing.T) {
	for _, inner := range []float32{100, 500} {
		tt := NewTester(func() {
			Column().Style(sty.Width(300)).Children(func() {
				Column().Label("scroll").Style(sty.Width(sty.Fill), sty.Overflow(sty.ScrollX)).Children(func() {
					Column().Label("table").Style(sty.MinWidth(sty.Fill)).Children(func() {
						Row().Label("row").Style(sty.Width(sty.Fill)).Children(func() {
							Box().Style(sty.Width(inner), sty.Height(20), sty.Shrink(0))
						})
					})
				})
			})
		}, 400, 200)
		want := max(inner, 300)
		if w := tt.e.absRect(tt.find("table")).W; w != want {
			t.Errorf("content %v wide: the table is %v wide, want %v", inner, w, want)
		}
		if w := tt.e.absRect(tt.find("row")).W; w != want {
			t.Errorf("content %v wide: its row is %v wide, want %v", inner, w, want)
		}
		if mx, _ := tt.e.scrollMax(tt.find("scroll")); mx != want-300 {
			t.Errorf("content %v wide: scrolls %v, want %v", inner, mx, want-300)
		}
		tt.Close()
	}
}

// A minimum never caps: text that does not wrap stays reachable.
func TestScrollXMinWidthPercentKeepsWideTextReachable(t *testing.T) {
	var natural float32
	for _, minW := range []sty.Length{0, sty.Fill} {
		tt := NewTester(func() {
			Column().Style(sty.Width(300)).Children(func() {
				Column().Label("scroll").Style(sty.Width(sty.Fill), sty.Overflow(sty.ScrollX)).Children(func() {
					Column().Label("child").Style(sty.MinWidth(minW)).Children(func() {
						Text("a very long line that does not wrap, longer than the column").Style(sty.NoWrap(true))
					})
				})
			})
		}, 400, 200)
		w := tt.e.absRect(tt.find("child")).W
		mx, _ := tt.e.scrollMax(tt.find("scroll"))
		tt.Close()
		if minW == 0 {
			natural = w
			if w <= 300 {
				t.Fatalf("the text is %v wide, want wider than the column", w)
			}
			continue
		}
		if w != natural || mx != natural-300 {
			t.Errorf("with MinWidth(Fill): %v wide, scrolls %v; want %v and %v", w, mx, natural, natural-300)
		}
	}
}

// Fill on the axis that scrolls is still the content's size.
func TestScrollXFillIsStillContent(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(300)).Children(func() {
			Column().Style(sty.Width(sty.Fill), sty.Overflow(sty.ScrollX)).Children(func() {
				Column().Label("child").Style(sty.Width(sty.Fill), sty.Align(sty.Start)).Children(func() {
					Box().Style(sty.Width(100), sty.Height(20))
				})
			})
		})
	}, 400, 200)
	defer tt.Close()
	if w := tt.e.absRect(tt.find("child")).W; w != 100 {
		t.Errorf("Width(Fill) is %v wide, want its content's 100", w)
	}
}

// The column is as high as its child is at the width the minimum gives
// it, measured as laid out.
func TestScrollXColumnMeasuresAtMinWidthPercent(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(220)).Children(func() {
			Column().Label("scroll").Style(sty.PaddingX(10), sty.Overflow(sty.ScrollX)).Children(func() {
				Column().Label("child").Style(sty.MinWidth(sty.Fill), sty.Width(100)).Children(func() {
					Text("A moderately long cell value that wraps when squeezed")
				})
			})
		})
	}, 300, 600)
	defer tt.Close()
	scroll, child := tt.e.absRect(tt.find("scroll")), tt.e.absRect(tt.find("child"))
	if child.W != 200 || scroll.H != child.H {
		t.Errorf("child %v by %v in a column %v high, want width 200 and equal heights", child.W, child.H, scroll.H)
	}
}

// Pages of MinWidth(Fill) in a row that scrolls sideways are each as wide
// as it shows.
func TestScrollXRowMinWidthPercentPages(t *testing.T) {
	tt := NewTester(func() {
		Row().Label("pager").Style(sty.Width(250), sty.Height(100), sty.Overflow(sty.ScrollX)).Children(func() {
			for _, l := range []string{"p1", "p2", "p3"} {
				Box().Label(l).Style(sty.MinWidth(sty.Fill), sty.Height(sty.Fill))
			}
		})
	}, 400, 200)
	defer tt.Close()
	for i, l := range []string{"p1", "p2", "p3"} {
		if r := tt.e.absRect(tt.find(l)); r.W != 250 || r.X != float32(i)*250 {
			t.Errorf("%s at %v, %v wide; want at %v, 250 wide", l, r.X, r.W, float32(i)*250)
		}
	}
	if mx, _ := tt.e.scrollMax(tt.find("pager")); mx != 500 {
		t.Errorf("scrolls %v, want 500", mx)
	}
}

// In a column that scrolls down, MinHeight(Fill) is at least the height it
// shows, as a page whose footer sits at the bottom until its content
// pushes it further.
func TestScrollYMinHeightPercentIsOfScrollport(t *testing.T) {
	for _, inner := range []float32{50, 400} {
		tt := NewTester(func() {
			Column().Label("scroll").Style(sty.Width(200), sty.Height(150), sty.Overflow(sty.Scroll)).Children(func() {
				Column().Label("page").Style(sty.MinHeight(sty.Fill)).Children(func() {
					Box().Style(sty.Height(inner))
				})
				Box().Label("after").Style(sty.Height(10))
			})
		}, 400, 400)
		want := max(inner, 150)
		if h := tt.e.absRect(tt.find("page")).H; h != want {
			t.Errorf("content %v high: the page is %v high, want %v", inner, h, want)
		}
		if _, my := tt.e.scrollMax(tt.find("scroll")); my != want+10-150 {
			t.Errorf("content %v high: scrolls %v, want %v", inner, my, want+10-150)
		}
		tt.Close()
	}
}

// Across a row that scrolls down, and in a stack that scrolls, the same.
func TestScrollMinPercentAcrossRowAndStack(t *testing.T) {
	tt := NewTester(func() {
		Row().Label("row").Style(sty.Width(200), sty.Height(120), sty.Overflow(sty.Scroll), sty.Align(sty.Start)).Children(func() {
			Box().Label("cell").Style(sty.Width(50), sty.MinHeight(sty.Fill))
		})
		Box().Label("stack").Style(sty.Direction(sty.Stacked), sty.Width(180), sty.Height(90), sty.Overflow(sty.Scroll)).Children(func() {
			Box().Label("layer").Style(sty.MinWidth(sty.Fill), sty.MinHeight(sty.Percent(50)), sty.Justify(sty.Start), sty.AlignSelf(sty.Start)).Children(func() {
				Box().Style(sty.Width(20), sty.Height(20))
			})
		})
	}, 400, 400)
	defer tt.Close()
	if h := tt.e.absRect(tt.find("cell")).H; h != 120 {
		t.Errorf("the cell is %v high, want 120", h)
	}
	if r := tt.e.absRect(tt.find("layer")); r.W != 180 || r.H != 45 {
		t.Errorf("the layer is %v by %v, want 180 by 45", r.W, r.H)
	}
}

// Resized, the scroller gives its child its new width in the same frame.
func TestScrollXMinWidthPercentFollowsResize(t *testing.T) {
	tt := NewTester(func() {
		Column().Label("scroll").Style(sty.Width(sty.Fill), sty.Overflow(sty.ScrollX)).Children(func() {
			Column().Label("table").Style(sty.MinWidth(sty.Fill)).Children(func() {
				Text("cell")
			})
		})
	}, 400, 200)
	defer tt.Close()
	if w := tt.e.absRect(tt.find("table")).W; w != 400 {
		t.Fatalf("the table is %v wide, want 400", w)
	}
	tt.Resize(260, 200)
	if w := tt.e.absRect(tt.find("table")).W; w != 260 {
		t.Errorf("resized to 260, the table is %v wide", w)
	}
	tt.Resize(520, 200)
	if w := tt.e.absRect(tt.find("table")).W; w != 520 {
		t.Errorf("resized to 520, the table is %v wide", w)
	}
}

// A page of MinHeight(Fill) in a ScrollView keeps its footer at the
// bottom until its content pushes it further.
func TestScrollViewPageFooter(t *testing.T) {
	for _, inner := range []float32{40, 300} {
		tt := NewTester(func() {
			Column().Style(sty.Height(200)).Children(func() {
				ScrollView().Style(sty.Grow(1)).Children(func() {
					Column().Label("page").Style(sty.MinHeight(sty.Fill)).Children(func() {
						Box().Style(sty.Height(inner))
						Box().Style(sty.Grow(1))
						Box().Label("footer").Style(sty.Height(20))
					})
				})
			})
		}, 300, 200)
		page, footer := tt.e.absRect(tt.find("page")), tt.e.absRect(tt.find("footer"))
		want := max(inner+20, 200)
		if page.H != want || footer.Y+footer.H != want {
			t.Errorf("content %v high: the page is %v high, its footer ends at %v; want %v", inner, page.H, footer.Y+footer.H, want)
		}
		tt.Close()
	}
}
