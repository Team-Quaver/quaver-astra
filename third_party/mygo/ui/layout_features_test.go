package ui

import (
	"testing"
	"time"

	sty "github.com/egoist/mygo/style"
)

func TestLayoutZStack(t *testing.T) {
	t.Run("sizes to largest child and centers by default", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Column().Style(sty.Align(sty.Start)).Children(func() {
				ZStack().Label("stack").Style(sty.Padding(10)).Children(func() {
					Box().Label("bg").Style(sty.Width(120), sty.Height(80))
					Box().Label("fg").Style(sty.Width(40), sty.Height(20))
				})
			})
		}, 300, 200, "stack", "bg", "fg")
		checkBoxes(t, b, map[string]Rect{
			"stack": {0, 0, 140, 100},
			"bg":    {10, 10, 120, 80},
			"fg":    {50, 40, 40, 20},
		})
	})

	t.Run("justify align and self overrides", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			ZStack().Style(sty.Width(200), sty.Height(100), sty.Justify(sty.Start), sty.Align(sty.Start)).Children(func() {
				Box().Label("tl").Style(sty.Width(30), sty.Height(20))
				Box().Label("br").Style(sty.Width(40), sty.Height(20), sty.JustifySelf(sty.End), sty.AlignSelf(sty.End))
				Box().Label("stretch").Style(sty.JustifySelf(sty.Stretch), sty.AlignSelf(sty.Stretch))
				Box().Label("auto").Style(sty.Width(20), sty.Height(20), sty.Margin(sty.AutoMargin))
			})
		}, 300, 200, "tl", "br", "stretch", "auto")
		checkBoxes(t, b, map[string]Rect{
			"tl":      {0, 0, 30, 20},
			"br":      {160, 80, 40, 20},
			"stretch": {0, 0, 200, 100},
			"auto":    {90, 40, 20, 20},
		})
	})

	t.Run("RTL flips start and end horizontally", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			ZStack().Direction(RightToLeft).Style(sty.Width(200), sty.Height(100), sty.Justify(sty.Start), sty.Align(sty.Start)).Children(func() {
				Box().Label("start").Style(sty.Width(40), sty.Height(20))
				Box().Label("end").Style(sty.Width(40), sty.Height(20), sty.JustifySelf(sty.End))
			})
		}, 300, 200, "start", "end")
		checkBoxes(t, b, map[string]Rect{
			"start": {160, 0, 40, 20},
			"end":   {0, 0, 40, 20},
		})
	})

	t.Run("aspect ratio and absolute child", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Column().Style(sty.Align(sty.Start)).Children(func() {
				ZStack().Label("stack").Children(func() {
					Box().Label("ratio").Style(sty.Width(100), sty.AspectRatio(2))
					Box().Label("badge").Style(sty.Position(sty.Absolute), sty.Top(0), sty.Right(0), sty.Width(20), sty.Height(20))
				})
			})
		}, 300, 200, "stack", "ratio", "badge")
		checkBoxes(t, b, map[string]Rect{
			"stack": {0, 0, 100, 50},
			"ratio": {0, 0, 100, 50},
			"badge": {80, 0, 20, 20},
		})
	})
}

func TestLayoutIntrinsicLengths(t *testing.T) {
	t.Run("MinContent MaxContent Fit on Column children", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Column().Style(sty.Width(200)).Children(func() {
				Box().Label("stretched").Children(func() {
					Box().Style(sty.Width(40), sty.Height(10))
				})
				Box().Label("fit").Style(sty.Width(sty.Fit)).Children(func() {
					Row().Style(sty.Gap(10)).Children(func() {
						Box().Style(sty.Width(30), sty.Height(10))
						Box().Style(sty.Width(50), sty.Height(10))
					})
				})
				Box().Label("minc").Style(sty.Width(sty.MinContent)).Children(func() {
					Row().Style(sty.Wrap(true), sty.Gap(10)).Children(func() {
						Box().Style(sty.Width(30), sty.Height(10))
						Box().Style(sty.Width(50), sty.Height(10))
					})
				})
				Box().Label("maxc").Style(sty.Width(sty.MaxContent)).Children(func() {
					Row().Style(sty.Wrap(true), sty.Gap(10)).Children(func() {
						Box().Style(sty.Width(30), sty.Height(10))
						Box().Style(sty.Width(50), sty.Height(10))
					})
				})
			})
		}, 300, 300, "stretched", "fit", "minc", "maxc")
		if !nearF(b["stretched"].W, 200) {
			t.Errorf("stretched width = %v, want 200", b["stretched"].W)
		}
		if !nearF(b["fit"].W, 90) {
			t.Errorf("fit width = %v, want 90", b["fit"].W)
		}
		if !nearF(b["minc"].W, 50) {
			t.Errorf("min-content width = %v, want 50", b["minc"].W)
		}
		if !nearF(b["maxc"].W, 90) {
			t.Errorf("max-content width = %v, want 90", b["maxc"].W)
		}
	})

	t.Run("Fit clamps between min-content and available width", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Column().Style(sty.Width(70)).Children(func() {
				Box().Label("fit").Style(sty.Width(sty.Fit)).Children(func() {
					Row().Style(sty.Wrap(true), sty.Gap(10)).Children(func() {
						Box().Style(sty.Width(30), sty.Height(10))
						Box().Style(sty.Width(50), sty.Height(10))
					})
				})
			})
		}, 300, 300, "fit")
		// min-content is 50, max-content is 90, available is 70 -> fit clamps to 70.
		if !nearF(b["fit"].W, 70) {
			t.Errorf("fit width in 70px container = %v, want 70", b["fit"].W)
		}
	})

	t.Run("Height Fit prevents vertical stretching in Row", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Row().Style(sty.Width(200), sty.Height(100), sty.Align(sty.Stretch)).Children(func() {
				Box().Label("stretch").Style(sty.Width(40)).Children(func() {
					Box().Style(sty.Height(20))
				})
				Box().Label("fit").Style(sty.Width(40), sty.Height(sty.Fit)).Children(func() {
					Box().Style(sty.Height(20))
				})
			})
		}, 300, 200, "stretch", "fit")
		if !nearF(b["stretch"].H, 100) {
			t.Errorf("stretch height = %v, want 100", b["stretch"].H)
		}
		if !nearF(b["fit"].H, 20) {
			t.Errorf("fit height = %v, want 20", b["fit"].H)
		}
	})
}

func TestLayoutOrder(t *testing.T) {
	t.Run("row and column ordering with stability", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Row().Style(sty.Gap(10)).Children(func() {
				Box().Label("a").Style(sty.Width(20), sty.Height(20), sty.Order(2))
				Box().Label("b").Style(sty.Width(20), sty.Height(20), sty.Order(-1))
				Box().Label("c").Style(sty.Width(20), sty.Height(20))
				Box().Label("d").Style(sty.Width(20), sty.Height(20), sty.Order(2))
			})
		}, 300, 100, "a", "b", "c", "d")
		// Order: b (-1), c (0), a (2), d (2) -> X: 0, 30, 60, 90.
		checkBoxes(t, b, map[string]Rect{
			"b": {0, 0, 20, 20},
			"c": {30, 0, 20, 20},
			"a": {60, 0, 20, 20},
			"d": {90, 0, 20, 20},
		})
	})

	t.Run("order affects wrap line breaks", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Row().Style(sty.Width(100), sty.Wrap(true), sty.Gap(10)).Children(func() {
				Box().Label("wide").Style(sty.Width(60), sty.Height(20), sty.Order(3))
				Box().Label("first").Style(sty.Width(40), sty.Height(20), sty.Order(1))
				Box().Label("second").Style(sty.Width(40), sty.Height(20), sty.Order(2))
			})
		}, 200, 200, "wide", "first", "second")
		// Visual order: first (40) + 10 + second (40) = 90 <= 100 on line 1; wide (60) on line 2.
		checkBoxes(t, b, map[string]Rect{
			"first":  {0, 0, 40, 20},
			"second": {50, 0, 40, 20},
			"wide":   {0, 30, 60, 20},
		})
	})

	t.Run("order in CSS Grid", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Columns(sty.Repeat(3, sty.Fixed(40))), sty.Width(120)).Children(func() {
				Box().Label("last").Style(sty.Height(20), sty.Order(5))
				Box().Label("first").Style(sty.Height(20), sty.Order(-2))
				Box().Label("mid").Style(sty.Height(20))
			})
		}, 200, 100, "last", "first", "mid")
		checkBoxes(t, b, map[string]Rect{
			"first": {0, 0, 40, 20},
			"mid":   {40, 0, 40, 20},
			"last":  {80, 0, 40, 20},
		})
	})
}

func TestLayoutShorthands(t *testing.T) {
	t.Run("Size shorthand", func(t *testing.T) {
		dyn := NewSignal[sty.Length](sty.Px(30))
		b, tt := boxesOf(t, func() {
			Row().Style(sty.Align(sty.Start)).Children(func() {
				Box().Label("sq").Style(sty.Size(40))
				Box().Label("rect").Style(sty.Size(60, 25))
				Box().Label("react").Style(sty.Size(dyn))
			})
		}, 300, 100, "sq", "rect", "react")
		checkBoxes(t, b, map[string]Rect{
			"sq":    {0, 0, 40, 40},
			"rect":  {40, 0, 60, 25},
			"react": {100, 0, 30, 30},
		})
		dyn.Set(sty.Px(50))
		tt.Frame()
		if got := box(t, tt, "react"); !nearRect(got, Rect{100, 0, 50, 50}) {
			t.Errorf("reactive Size after update = %v, want {100 0 50 50}", got)
		}
	})

	t.Run("Insets shorthand", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Width(200), sty.Height(100)).Children(func() {
				Box().Label("all").Style(sty.Position(sty.Absolute), sty.Insets(10))
				Box().Label("vh").Style(sty.Position(sty.Absolute), sty.Insets(10, 20))
				Box().Label("trbl").Style(sty.Position(sty.Absolute), sty.Insets(5, 10, 15, 20))
			})
		}, 300, 200, "all", "vh", "trbl")
		checkBoxes(t, b, map[string]Rect{
			"all":  {10, 10, 180, 80},
			"vh":   {20, 10, 160, 80},
			"trbl": {20, 5, 170, 80},
		})
	})
}

func TestGridResponsiveAndFlow(t *testing.T) {
	t.Run("RepeatAutoFill keeps empty tracks", func(t *testing.T) {
		// 450px with gap 10 and min 100 -> floor((450+10)/(100+10)) = 4 columns of (450-30)/4 = 105.
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Width(450), sty.Gap(10), sty.Columns(sty.RepeatAutoFill(sty.Fr(1).Min(100)))).Children(func() {
				cellBox("a", sty.Height(20))
				cellBox("b", sty.Height(20))
			})
		}, 500, 200, "a", "b")
		checkBoxes(t, b, map[string]Rect{
			"a": {0, 0, 105, 20},
			"b": {115, 0, 105, 20},
		})
	})

	t.Run("RepeatAutoFit collapses empty tracks", func(t *testing.T) {
		// 450px fits 4 tracks of min 100, but only 2 items exist -> trailing 2 collapse,
		// so the 2 active Fr(1) tracks share (450 - 10) / 2 = 220 each.
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Width(450), sty.Gap(10), sty.Columns(sty.RepeatAutoFit(sty.Fr(1).Min(100)))).Children(func() {
				cellBox("a", sty.Height(20))
				cellBox("b", sty.Height(20))
			})
		}, 500, 200, "a", "b")
		checkBoxes(t, b, map[string]Rect{
			"a": {0, 0, 220, 20},
			"b": {230, 0, 220, 20},
		})
	})

	t.Run("PercentTrack and Track.Max", func(t *testing.T) {
		// Width 400, no gap: 25% = 100, Fr(1).Max(80) caps at 80, Fr(1) takes remaining 220.
		b, _ := boxesOf(t, func() {
			Box().Style(sty.Width(400), sty.Columns(sty.Tracks(
				sty.PercentTrack(25),
				sty.Fr(1).Max(80),
				sty.Fr(1),
			))).Children(func() {
				cellBox("p", sty.Height(20))
				cellBox("capped", sty.Height(20))
				cellBox("rest", sty.Height(20))
			})
		}, 500, 100, "p", "capped", "rest")
		checkBoxes(t, b, map[string]Rect{
			"p":      {0, 0, 100, 20},
			"capped": {100, 0, 80, 20},
			"rest":   {180, 0, 220, 20},
		})
	})

	t.Run("AutoFlow column major and AutoColumns", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(
				sty.Rows(sty.Tracks(sty.Fixed(30), sty.Fixed(30))),
				sty.AutoColumns(sty.Tracks(sty.Fixed(50), sty.Fixed(70))),
				sty.AutoFlow(sty.FlowColumn),
				sty.Gap(10),
				sty.Width(300),
			).Children(func() {
				cellBox("a", sty.Attr{})
				cellBox("b", sty.Attr{})
				cellBox("c", sty.Attr{})
				cellBox("d", sty.Attr{})
			})
		}, 400, 200, "a", "b", "c", "d")
		checkBoxes(t, b, map[string]Rect{
			"a": {0, 0, 50, 30},
			"b": {0, 40, 50, 30},
			"c": {60, 0, 70, 30},
			"d": {60, 40, 70, 30},
		})
	})

	t.Run("AutoFlow dense backfills holes and AutoRows cycles", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(
				sty.Columns(sty.Repeat(3, sty.Fixed(50))),
				sty.AutoRows(sty.Tracks(sty.Fixed(20), sty.Fixed(40))),
				sty.AutoFlow(sty.FlowRowDense),
				sty.Width(150),
			).Children(func() {
				// Row 0: a at col 0; b spans 2 cols -> col 1..2; wait: make a hole at col 2!
				// a spans 2 (col 0..1), b spans 2 (doesn't fit at col 2 -> moves to row 1 col 0..1),
				// c spans 1 -> dense backfills row 0 col 2!
				cellBox("a", sty.ColumnSpan(2))
				cellBox("b", sty.ColumnSpan(2))
				cellBox("c", sty.Attr{})
			})
		}, 200, 200, "a", "b", "c")
		checkBoxes(t, b, map[string]Rect{
			"a": {0, 0, 100, 20},
			"b": {0, 20, 100, 40},
			"c": {100, 0, 50, 20},
		})
	})
}

func TestRelayoutBoundaryAndDeferredCacheInvalidation(t *testing.T) {
	t.Run("tight boundary isolates dirty descendant and clears on own restyle", func(t *testing.T) {
		innerW := NewSignal[sty.Length](sty.Px(20))
		outerH := NewSignal[sty.Length](sty.Px(30))
		tt := NewTester(func() {
			Column().Style(sty.Width(200), sty.Height(400)).Children(func() {
				for i := range 50 {
					if i == 10 {
						Box().Label("target").Style(sty.Height(outerH)).Children(func() {
							Box().Label("inner").Style(sty.Width(innerW), sty.Height(10))
						})
					} else if i == 11 {
						Box().Label("next").Style(sty.Height(20))
					} else {
						Box().Style(sty.Height(20))
					}
				}
			})
		}, 200, 400)

		// Mutate child inside tight boundary: outer siblings must NOT be re-arranged.
		tt.e.stats = Stats{}
		innerW.Set(sty.Px(80))
		tt.Frame()
		if tt.e.stats.Arranged > 3 {
			t.Errorf("dirty child inside tight boundary arranged %d nodes, want <= 3", tt.e.stats.Arranged)
		}
		if got := box(t, tt, "inner"); !nearF(got.W, 80) {
			t.Errorf("inner width = %v, want 80", got.W)
		}
		if got := box(t, tt, "next"); !nearF(got.Y, 230) {
			t.Errorf("next Y = %v, want 230", got.Y)
		}

		// Now mutate the tight boundary's own height: restyle must clear tight and shift next!
		outerH.Set(sty.Px(60))
		tt.Frame()
		if got := box(t, tt, "next"); !nearF(got.Y, 260) {
			t.Errorf("next Y after outer height change = %v, want 260", got.Y)
		}
	})

	t.Run("deferred offscreen row invalidates hConst when child changes", func(t *testing.T) {
		farH := NewSignal[sty.Length](sty.Px(20))
		tt := NewTester(func() {
			ScrollView().Style(sty.Width(300), sty.Height(200)).Children(func() {
				for i := range 100 {
					if i == 90 {
						Row().Label("farRow").Style(sty.Padding(4)).Children(func() {
							Box().Style(sty.Width(20), sty.Height(farH))
						})
					} else {
						Row().Style(sty.Padding(4)).Children(func() {
							Box().Style(sty.Width(20), sty.Height(20))
						})
					}
				}
			})
		}, 300, 200)

		// Trigger a width resize: farRow stays deferred and uses hConst.
		tt.e.width = 360
		tt.Frame()
		sv := tt.e.n(tt.e.root).first
		beforeContentH := tt.e.ext[sv].scroll.contentH
		// 100 rows * (20 + 8) = 2800.
		if !nearF(beforeContentH, 2800) {
			t.Fatalf("initial contentH = %v, want 2800", beforeContentH)
		}

		// Now mutate child height inside the deferred farRow: must invalidate hpass/hConst!
		farH.Set(sty.Px(70))
		tt.Frame()
		afterContentH := tt.e.ext[sv].scroll.contentH
		if !nearF(afterContentH, 2850) {
			t.Errorf("contentH after mutating deferred row = %v, want 2850", afterContentH)
		}
	})
}

func TestLayoutReviewRegressions(t *testing.T) {
	t.Run("grid and streamColumn repaint moved leaves inside groups", func(t *testing.T) {
		// Grid with For of leaf boxes: resizing moves column 2 and must repaint it.
		items := []string{"a", "b"}
		tt := NewTester(func() {
			Box().Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.Width(sty.Percent(100)), sty.Height(100)).Children(func() {
				For(items, func(s string) string { return s }, func(s string) {
					if s == "b" {
						Box().Label("leafB").Style(sty.Height(40), sty.Background(sty.RGB(255, 0, 0)))
					} else {
						Box().Label("leafA").Style(sty.Height(40))
					}
				})
			})
		}, 200, 100)
		// Initial render: leafB is at [100..200, 0..40].
		if px := tt.Image().RGBAAt(150, 20); px.R != 255 || px.G != 0 || px.B != 0 {
			t.Fatalf("initial grid leafB pixel at (150,20) = %+v, want red", px)
		}
		// Resize to 400x100: leafB moves to [200..400, 0..40].
		tt.Resize(400, 100)
		if px := tt.Image().RGBAAt(250, 20); px.R != 255 || px.G != 0 || px.B != 0 {
			t.Errorf("resized grid leafB pixel at (250,20) = %+v, want red", px)
		}
		if px := tt.Image().RGBAAt(150, 20); px.R == 255 && px.G == 0 && px.B == 0 {
			t.Errorf("resized grid stale pixel at (150,20) = %+v, want non-red", px)
		}

		// Unbounded ScrollView (streamColumn) with Show holding a leaf box.
		topH := NewSignal[sty.Length](sty.Px(20))
		shown := NewSignal(true)
		tt2 := NewTester(func() {
			ScrollView().Style(sty.Width(200), sty.Height(200)).Children(func() {
				Box().Style(sty.Height(topH))
				Show(shown, func() {
					Box().Label("groupedLeaf").Style(sty.Height(40), sty.Background(sty.RGB(0, 0, 255)))
				})
			})
		}, 200, 200)
		if px := tt2.Image().RGBAAt(50, 40); px.B != 255 || px.R != 0 {
			t.Fatalf("initial streamColumn leaf pixel at (50,40) = %+v, want blue", px)
		}
		topH.Set(sty.Px(80))
		tt2.Frame()
		if px := tt2.Image().RGBAAt(50, 100); px.B != 255 || px.R != 0 {
			t.Errorf("moved streamColumn leaf pixel at (50,100) = %+v, want blue", px)
		}
		if px := tt2.Image().RGBAAt(50, 40); px.B == 255 && px.R == 0 {
			t.Errorf("stale streamColumn leaf pixel at (50,40) = %+v, want non-blue", px)
		}
	})

	t.Run("stretched width in content-sized container is not a relayout boundary", func(t *testing.T) {
		sig := NewSignal("a")
		tt := NewTester(func() {
			Row().Children(func() {
				Column().Label("col").Children(func() {
					Box().Label("box").Style(sty.Height(30)).Children(func() {
						Text(sig)
					})
				})
			})
		}, 400, 100)
		b0 := box(t, tt, "box")
		c0 := box(t, tt, "col")
		sig.Set("a much longer label that widens the column")
		tt.Frame()
		b1 := box(t, tt, "box")
		c1 := box(t, tt, "col")
		if b1.W <= b0.W+40 {
			t.Errorf("box width after text grew = %v (was %v), want widened", b1.W, b0.W)
		}
		if !nearF(c1.W, b1.W) || c1.W <= c0.W+40 {
			t.Errorf("col width after text grew = %v (box %v, was %v), want widened", c1.W, b1.W, c0.W)
		}
	})

	t.Run("streamColumn fallback on Order still repaints moved earlier leaves", func(t *testing.T) {
		topH := NewSignal[sty.Length](sty.Px(20))
		tt := NewTester(func() {
			ScrollView().Style(sty.Width(200), sty.Height(200)).Children(func() {
				Box().Style(sty.Height(topH))
				Box().Label("mid").Style(sty.Height(40), sty.Background(sty.RGB(255, 0, 0)))
				Box().Label("first").Style(sty.Height(20), sty.Order(-1))
			})
		}, 200, 200)
		// first is at Y=0..20, spacer at Y=20..40, mid at Y=40..80.
		if px := tt.Image().RGBAAt(50, 60); px.R != 255 || px.G != 0 || px.B != 0 {
			t.Fatalf("initial mid pixel at (50,60) = %+v, want red", px)
		}
		topH.Set(sty.Px(70))
		tt.Frame()
		if got := box(t, tt, "mid"); !nearF(got.Y, 90) {
			t.Fatalf("mid Y = %v, want 90", got.Y)
		}
		if px := tt.Image().RGBAAt(50, 110); px.R != 255 || px.G != 0 || px.B != 0 {
			t.Errorf("moved mid pixel at (50,110) = %+v, want red", px)
		}
		if px := tt.Image().RGBAAt(50, 50); px.R == 255 && px.G == 0 && px.B == 0 {
			t.Errorf("stale mid pixel at (50,50) = %+v, want non-red", px)
		}
	})

	t.Run("bounded Column shrinks virtual and clipped fixed-height children like general flex", func(t *testing.T) {
		items := []string{"x"}
		rowFn := func(s string, _ ListRow) { Text(s) }
		keyFn := func(s string) string { return s }
		b, _ := boxesOf(t, func() {
			Row().Style(sty.Width(400), sty.Height(100)).Children(func() {
				Column().Style(sty.Width(100), sty.Height(100)).Children(func() {
					List(items, keyFn, rowFn).Label("v0").Style(sty.Height(50))
					List(items, keyFn, rowFn).Label("v1").Style(sty.Height(50))
					List(items, keyFn, rowFn).Label("v2").Style(sty.Height(50))
				})
				Column().Style(sty.Width(100), sty.Height(100)).Children(func() {
					Box().Label("c0").Style(sty.Height(50), sty.Overflow(sty.Clip))
					Box().Label("c1").Style(sty.Height(50), sty.Overflow(sty.Clip))
					Box().Label("c2").Style(sty.Height(50), sty.Overflow(sty.Clip))
				})
				Column().Style(sty.Width(100), sty.Height(100)).Children(func() {
					Box().Label("m0").Style(sty.Height(50), sty.MinHeight(0))
					Box().Label("m1").Style(sty.Height(50), sty.MinHeight(0))
					Box().Label("m2").Style(sty.Height(50), sty.MinHeight(0))
				})
				// Reference using general flex (via Order(0) / Margin(0) -> Margin top 0? Use Order(1)).
				Column().Style(sty.Width(100), sty.Height(100)).Children(func() {
					Box().Label("ref0").Style(sty.Height(50), sty.Overflow(sty.Clip), sty.Order(1))
					Box().Label("ref1").Style(sty.Height(50), sty.Overflow(sty.Clip), sty.Order(2))
					Box().Label("ref2").Style(sty.Height(50), sty.Overflow(sty.Clip), sty.Order(3))
				})
			})
		}, 400, 100, "v0", "v1", "v2", "c0", "c1", "c2", "m0", "m1", "m2", "ref0", "ref1", "ref2")
		wantH := float32(100) / 3
		for _, name := range []string{"v0", "v1", "v2", "c0", "c1", "c2", "m0", "m1", "m2", "ref0", "ref1", "ref2"} {
			if !nearF(b[name].H, wantH) {
				t.Errorf("%s.H = %v, want %v", name, b[name].H, wantH)
			}
		}
	})

	t.Run("grid frSize distributes leftover room when Min and Max tracks both clamp", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Column().Style(sty.Width(100), sty.Height(120)).Children(func() {
				Box().Style(sty.Columns(sty.Tracks(sty.Fr(1).Min(60), sty.Fr(1).Max(10))), sty.Width(100), sty.Height(40)).Children(func() {
					Box().Label("a1").Style(sty.Height(40))
					Box().Label("b1").Style(sty.Height(40))
				})
				Box().Style(sty.Columns(sty.Tracks(sty.Fr(1).Min(80), sty.Fr(1).Max(40))), sty.Width(100), sty.Height(40)).Children(func() {
					Box().Label("a2").Style(sty.Height(40))
					Box().Label("b2").Style(sty.Height(40))
				})
				Box().Style(sty.Columns(sty.Tracks(sty.Fr(1).Max(20), sty.Fr(1).Max(20))), sty.Width(100), sty.Height(40)).Children(func() {
					Box().Label("a3").Style(sty.Height(40))
					Box().Label("b3").Style(sty.Height(40))
				})
			})
		}, 100, 120, "a1", "b1", "a2", "b2", "a3", "b3")
		if !nearF(b["a1"].W, 90) || !nearF(b["b1"].W, 10) {
			t.Errorf("Min(60)+Max(10) in 100 = (%v, %v), want (90, 10)", b["a1"].W, b["b1"].W)
		}
		if !nearF(b["a2"].W, 80) || !nearF(b["b2"].W, 20) {
			t.Errorf("Min(80)+Max(40) in 100 = (%v, %v), want (80, 20)", b["a2"].W, b["b2"].W)
		}
		if !nearF(b["a3"].W, 20) || !nearF(b["b3"].W, 20) {
			t.Errorf("Max(20)+Max(20) in 100 = (%v, %v), want (20, 20)", b["a3"].W, b["b3"].W)
		}
	})

	t.Run("grid FlowColumn definite column avoids overlapping occupied rows past explicit count", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(
				sty.Rows(sty.Repeat(2, sty.Fixed(40))),
				sty.AutoFlow(sty.FlowColumn),
				sty.Width(200), sty.Height(200),
			).Children(func() {
				Box().Label("a").Style(sty.RowStart(1), sty.ColumnStart(1), sty.Height(40))
				Box().Label("b").Style(sty.RowStart(2), sty.ColumnStart(1), sty.Height(40))
				Box().Label("c").Style(sty.ColumnStart(1), sty.Height(40))
			})
		}, 200, 200, "a", "b", "c")
		if !nearF(b["a"].Y, 0) || !nearF(b["b"].Y, 40) || !nearF(b["c"].Y, 80) {
			t.Errorf("FlowColumn Y positions = a:%v b:%v c:%v, want 0, 40, 80", b["a"].Y, b["b"].Y, b["c"].Y)
		}
	})

	t.Run("grid FitContent column honors AspectRatio and custom Measure", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Column().Style(sty.Width(300), sty.Height(200)).Children(func() {
				Box().Style(sty.Columns(sty.Tracks(sty.FitContent(), sty.Fr(1))), sty.Width(300), sty.Height(100)).Children(func() {
					Box().Label("aspect").Style(sty.Height(90), sty.AspectRatio(2))
					Box().Label("rest1").Style(sty.Height(90))
				})
				Box().Style(sty.Columns(sty.Tracks(sty.FitContent(), sty.Fr(1))), sty.Width(300), sty.Height(100)).Children(func() {
					Box().Label("meas").Measure(func(maxW, maxH float32) (float32, float32) {
						return 130, 40
					})
					Box().Label("rest2").Style(sty.Height(40))
				})
			})
		}, 300, 200, "aspect", "rest1", "meas", "rest2")
		if !nearF(b["aspect"].W, 180) || !nearF(b["rest1"].X, 180) || !nearF(b["rest1"].W, 120) {
			t.Errorf("AspectRatio FitContent: aspect=%+v rest1=%+v, want W=180 and rest1 X=180 W=120", b["aspect"], b["rest1"])
		}
		if !nearF(b["meas"].W, 130) || !nearF(b["rest2"].X, 130) || !nearF(b["rest2"].W, 170) {
			t.Errorf("Measure FitContent: meas=%+v rest2=%+v, want W=130 and rest2 X=130 W=170", b["meas"], b["rest2"])
		}
	})

	t.Run("collapsing exiting child stays in flow in Grid and content-sized Row", func(t *testing.T) {
		lin := &Transition{Animation: Animation{Duration: 100 * time.Millisecond, Ease: Linear}}
		open := NewSignal(true)
		tt := NewTester(func() {
			Column().Style(sty.Align(sty.Start)).Children(func() {
				Box().Style(sty.Columns(sty.Repeat(2, sty.Fixed(60))), sty.Width(120), sty.Height(40)).Children(func() {
					Show(open, func() {
						Box().Label("gLeave").Style(sty.Height(40), Animate(lin), sty.Exit(sty.Collapse(true)))
					})
					Box().Label("gStay").Style(sty.Height(40))
				})
				Row().Label("bar").Style(sty.Height(40)).Children(func() {
					Show(open, func() {
						Box().Label("rLeave").Style(sty.Width(60), sty.Height(40), Animate(lin), sty.Exit(sty.Collapse(true)))
					})
					Box().Label("rStay").Style(sty.Width(40), sty.Height(40))
				})
			})
		}, 200, 120)
		if g := box(t, tt, "gStay"); !nearF(g.X, 60) {
			t.Fatalf("initial gStay.X = %v, want 60", g.X)
		}
		if bar := box(t, tt, "bar"); !nearF(bar.W, 100) {
			t.Fatalf("initial bar.W = %v, want 100", bar.W)
		}
		open.Set(false)
		tt.Frame()
		tt.Advance(48 * time.Millisecond)
		if g := box(t, tt, "gStay"); !nearF(g.X, 60) {
			t.Errorf("mid-collapse gStay.X = %v, want 60 (exiting collapsing child must stay in grid flow)", g.X)
		}
		if bar := box(t, tt, "bar"); bar.W <= 45 {
			t.Errorf("mid-collapse bar.W = %v, want > 45 (exiting collapsing child must stay in measureWidths)", bar.W)
		}
		for tt.Animating() {
			tt.Frame()
		}
		if g := box(t, tt, "gStay"); !nearF(g.X, 0) {
			t.Errorf("post-collapse gStay.X = %v, want 0", g.X)
		}
		if bar := box(t, tt, "bar"); !nearF(bar.W, 40) {
			t.Errorf("post-collapse bar.W = %v, want 40", bar.W)
		}
	})

	t.Run("setTight excludes scrollers grids stacks and baseline-aligned items", func(t *testing.T) {
		innerH := NewSignal[sty.Length](sty.Px(500))
		fs := NewSignal[float32](12)
		tt := NewTester(func() {
			Column().Style(sty.Width(300), sty.Height(400)).Children(func() {
				ScrollView().Label("sv").Style(sty.Width(200), sty.Height(100)).Children(func() {
					Box().Label("svInner").Style(sty.Height(innerH))
				})
				Box().Label("gr").Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.Width(200), sty.Height(40)).Children(func() {
					Box().Style(sty.Height(40))
				})
				ZStack().Label("st").Style(sty.Width(200), sty.Height(40)).Children(func() {
					Box().Style(sty.Width(20), sty.Height(20))
				})
				Row().Style(sty.Width(300), sty.Height(80), sty.Align(sty.Baseline)).Children(func() {
					Box().Label("baseA").Style(sty.Width(100), sty.Height(50)).Children(func() {
						Text("Hi").Style(sty.FontSize(fs))
					})
					Text("there").Label("baseB")
				})
				Row().Style(sty.Width(300), sty.Height(80)).Children(func() {
					Box().Label("selfA").Style(sty.Width(100), sty.Height(50), sty.AlignSelf(sty.Baseline)).Children(func() {
						Text("Hi").Style(sty.FontSize(fs))
					})
					Text("there").Label("selfB").Style(sty.AlignSelf(sty.Baseline))
				})
			})
		}, 300, 400)

		for _, name := range []string{"sv", "gr", "st", "baseA", "selfA"} {
			id := tt.find(name)
			if id == 0 {
				t.Fatalf("node %q not found", name)
			}
			if tt.e.n(id).tight {
				t.Errorf("node %q has tight=true, want false", name)
			}
		}

		// Scroll down, then shrink svInner: scrollY must clamp back down.
		svID := tt.find("sv")
		tt.e.x(svID).scrollOf().scrollY = 300
		innerH.Set(sty.Px(120))
		tt.Frame()
		if sy := tt.e.ext[svID].scroll.scrollY; sy > 20.5 {
			t.Errorf("scrollY after shrinking content = %v, want <= 20", sy)
		}

		// Increase font size inside fixed-size baseline items: siblings must shift down.
		b0 := box(t, tt, "baseB")
		s0 := box(t, tt, "selfB")
		fs.Set(36)
		tt.Frame()
		b1 := box(t, tt, "baseB")
		s1 := box(t, tt, "selfB")
		if b1.Y <= b0.Y+5 {
			t.Errorf("baseB.Y after font size growth = %v (was %v), want shifted down", b1.Y, b0.Y)
		}
		if s1.Y <= s0.Y+5 {
			t.Errorf("selfB.Y after font size growth = %v (was %v), want shifted down", s1.Y, s0.Y)
		}
	})

	t.Run("switching parent from Column to ZStack or Grid clears child tight flag", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			target func() sty.Attr
		}{
			{
				name: "Stacked",
				target: func() sty.Attr {
					return sty.Of(sty.Direction(sty.Stacked), sty.Justify(sty.Start))
				},
			},
			{
				name: "Grid",
				target: func() sty.Attr {
					return sty.Of(sty.Columns(sty.Tracks(sty.FitContent(), sty.Fr(1))), sty.JustifyItems(sty.Start))
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				switched := NewSignal(false)
				sig := NewSignal("a")
				tt := NewTester(func() {
					Box().Style(
						sty.Width(200), sty.Height(100),
						sty.Dynamic(func() sty.Attr {
							if switched.Get() {
								return tc.target()
							}
							return sty.Of()
						}),
					).Children(func() {
						Box().Label("child").Style(sty.Height(30)).Children(func() {
							Text(sig)
						})
					})
				}, 200, 100)
				// Initially stretched to 200 by fastCol and marked tight.
				if got := box(t, tt, "child"); !nearF(got.W, 200) {
					t.Fatalf("initial child.W = %v, want 200", got.W)
				}
				switched.Set(true)
				tt.Frame()
				wNarrow := box(t, tt, "child").W
				if wNarrow >= 40 {
					t.Fatalf("after switching to %s, child.W = %v, want narrow", tc.name, wNarrow)
				}
				sig.Set("a much longer text label here")
				tt.Frame()
				wWide := box(t, tt, "child").W
				if wWide <= wNarrow+40 {
					t.Errorf("after growing sig in %s, child.W = %v (was %v), want widened", tc.name, wWide, wNarrow)
				}
			})
		}
	})

	t.Run("switching Column with flowIndex to Stacked or Grid invalidates flowIndex", func(t *testing.T) {
		// Column -> Stacked: ClickAt(50, 10) must hit topmost child 39, not stale child 0.
		mode := NewSignal(0) // 0=Column, 1=Stacked, 2=Grid
		clicked := -1
		tt := NewTester(func() {
			Box().Style(
				sty.Width(100), sty.Height(800),
				sty.Dynamic(func() sty.Attr {
					switch mode.Get() {
					case 1:
						return sty.Of(sty.Direction(sty.Stacked), sty.Align(sty.Start))
					case 2:
						return sty.Of(sty.Columns(sty.Repeat(4, sty.Fixed(25))))
					default:
						return sty.Of()
					}
				}),
			).Children(func() {
				for i := range 40 {
					idx := i
					Box().Style(sty.Height(20)).OnClick(func() { clicked = idx })
				}
			})
		}, 100, 800)

		// Verify flow index was built on the 40-child Column.
		colID := tt.e.n(tt.e.root).first
		if x := tt.e.ext[colID]; x == nil || x.more.flow == nil || !x.more.flow.valid {
			t.Fatalf("expected valid flowIndex on 40-child Column")
		}

		// Switch to Stacked: topmost child (39) covers (50, 10).
		mode.Set(1)
		tt.Frame()
		clicked = -1
		tt.ClickAt(Point{50, 10})
		if clicked != 39 {
			t.Errorf("Stacked ClickAt(50,10) hit child %d, want 39", clicked)
		}

		// Switch back to Column (rebuilds flowIndex), then to 4-col Grid: (60, 10) is col 2 -> child 2.
		mode.Set(0)
		tt.Frame()
		mode.Set(2)
		tt.Frame()
		clicked = -1
		tt.ClickAt(Point{60, 10})
		if clicked != 2 {
			t.Errorf("Grid ClickAt(60,10) hit child %d, want 2", clicked)
		}
	})

	t.Run("grid FitContent Max caps growth limit without shrinking below min-content", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Column().Style(sty.Width(300), sty.Height(160)).Children(func() {
				// With Fr(1): min-content 100 exceeds Max(40), so col 0 stays 100 and col 1 gets 200.
				Box().Style(sty.Columns(sty.Tracks(sty.FitContent().Max(40), sty.Fr(1))), sty.Width(300), sty.Height(40)).Children(func() {
					Box().Label("a1").Style(sty.Width(100), sty.Height(40))
					Box().Label("b1").Style(sty.Height(40))
				})
				// Without Fr (stretch loop): col 0 stays 100 (does not shrink to 40 or stretch), col 1 gets 200.
				Box().Style(sty.Columns(sty.Tracks(sty.FitContent().Max(40), sty.FitContent())), sty.Width(300), sty.Height(40)).Children(func() {
					Box().Label("a2").Style(sty.Width(100), sty.Height(40))
					Box().Label("b2").Style(sty.Height(40))
				})
				// Wrapping item with min-content < 60 < max-content: FitContent().Max(60) caps at 60.
				Box().Style(sty.Columns(sty.Tracks(sty.FitContent().Max(60), sty.Fr(1))), sty.Width(300), sty.Height(80)).Children(func() {
					Box().Label("a3").Measure(func(maxW, maxH float32) (float32, float32) {
						if maxW <= 30 {
							return 30, 40
						}
						return 120, 20
					})
					Box().Label("b3").Style(sty.Height(40))
				})
			})
		}, 300, 160, "a1", "b1", "a2", "b2", "a3", "b3")
		if !nearF(b["a1"].W, 100) || !nearF(b["b1"].X, 100) || !nearF(b["b1"].W, 200) {
			t.Errorf("FitContent.Max(40)+Fr(1): a1=%+v b1=%+v, want a1.W=100 b1.X=100 b1.W=200", b["a1"], b["b1"])
		}
		if !nearF(b["a2"].W, 100) || !nearF(b["b2"].X, 100) || !nearF(b["b2"].W, 200) {
			t.Errorf("FitContent.Max(40)+FitContent(): a2=%+v b2=%+v, want a2.W=100 b2.X=100 b2.W=200", b["a2"], b["b2"])
		}
		if !nearF(b["a3"].W, 60) || !nearF(b["b3"].X, 60) || !nearF(b["b3"].W, 240) {
			t.Errorf("FitContent.Max(60)+Fr(1): a3=%+v b3=%+v, want a3.W=60 b3.X=60 b3.W=240", b["a3"], b["b3"])
		}
	})

	t.Run("grid RepeatAutoFill applies Max cap to repetition step", func(t *testing.T) {
		b, _ := boxesOf(t, func() {
			Box().Style(
				sty.Columns(sty.RepeatAutoFill(sty.Fixed(100).Max(50))),
				sty.Width(500), sty.Height(100),
			).Children(func() {
				for i := range 10 {
					if i == 9 {
						Box().Label("last").Style(sty.Height(30))
					} else {
						Box().Style(sty.Height(30))
					}
				}
			})
		}, 500, 100, "last")
		// 500 / min(100, 50) = 10 tracks of 50px -> 10th item lands at X=450, Y=0, W=50.
		if !nearF(b["last"].X, 450) || !nearF(b["last"].Y, 0) || !nearF(b["last"].W, 50) {
			t.Errorf("RepeatAutoFill(Fixed(100).Max(50)) last=%+v, want X=450 Y=0 W=50", b["last"])
		}
	})
}
