package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestLayoutMultiDirtySmallKAndGroup(t *testing.T) {
	// 1) Direct fixed-height Box children in ScrollView (K=2..16 stay O(K)).
	sigs := make([]*Signal[string], 100)
	for i := range sigs {
		sigs[i] = NewSignal(fmt.Sprintf("item %d", i))
	}
	tt := NewTester(func() {
		ScrollView().Style(style.Height(400)).Children(func() {
			for i := range sigs {
				Row().Style(style.Height(24)).Children(func() {
					Text(sigs[i])
				})
			}
		})
	}, 400, 400)
	tt.Frame()

	before := tt.Stats().Arranged
	for i := range 5 {
		sigs[i*3].Set(fmt.Sprintf("upd %d", i))
	}
	tt.Frame()
	if d := tt.Stats().Arranged - before; d > 15 {
		t.Fatalf("5 dirty fixed-height rows arranged %d nodes, want O(K) <= 15", d)
	}

	// 2) Dirty text rows inside a For group (K=4 stay O(K)).
	rows := make([]*Signal[string], 100)
	keys := make([]int, 100)
	for i := range rows {
		rows[i] = NewSignal("online")
		keys[i] = i
	}
	items := NewSignalFunc(keys, nil)
	ttFor := NewTester(func() {
		ScrollView().Style(style.Height(400)).Children(func() {
			For(items, func(i int) int { return i }, func(i int) {
				Text(rows[i])
			})
		})
	}, 400, 400)
	ttFor.Frame()

	beforeFor := ttFor.Stats().Arranged
	for _, idx := range []int{1, 3, 5, 7} {
		rows[idx].Set("offline")
	}
	ttFor.Frame()
	if d := ttFor.Stats().Arranged - beforeFor; d > 8 {
		t.Fatalf("4 dirty For text rows arranged %d nodes, want O(K) <= 8", d)
	}
}

func TestFastRowColWithKindGroup(t *testing.T) {
	show := NewSignal(true)
	items := NewSignalFunc([]string{"A", "B", "C"}, nil)
	buildGrouped := func() *Tester {
		return NewTester(func() {
			Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(6), style.Padding(8)).Children(func() {
				Row().Style(style.Height(32), style.Gap(8), style.Align(style.Center)).Children(func() {
					Box().Style(style.Width(24), style.Height(16))
					Show(show, func() {
						Box().Style(style.Grow(1), style.Height(20))
					})
					For(items, func(s string) string { return s }, func(s string) {
						Box().Style(style.Width(30), style.Height(18))
					})
				})
				Show(show, func() {
					Box().Style(style.Grow(1))
				})
				For(items, func(s string) string { return s }, func(s string) {
					Box().Style(style.Height(20))
				})
			})
		}, 400, 300)
	}
	buildFlat := func(on bool, list []string) *Tester {
		return NewTester(func() {
			Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(6), style.Padding(8)).Children(func() {
				Row().Style(style.Height(32), style.Gap(8), style.Align(style.Center)).Children(func() {
					Box().Style(style.Width(24), style.Height(16))
					if on {
						Box().Style(style.Grow(1), style.Height(20))
					}
					for range list {
						Box().Style(style.Width(30), style.Height(18))
					}
				})
				if on {
					Box().Style(style.Grow(1))
				}
				for range list {
					Box().Style(style.Height(20))
				}
			})
		}, 400, 300)
	}
	tt := buildGrouped()
	ref := buildFlat(true, []string{"A", "B", "C"})
	if !slices.Equal(tt.Image().Pix, ref.Image().Pix) {
		t.Fatalf("grouped fastRow/fastCol initial pixels differ from flat equivalent")
	}
	show.Set(false)
	items.Set([]string{"A", "D"})
	tt.Frame()
	ref2 := buildFlat(false, []string{"A", "D"})
	if !slices.Equal(tt.Image().Pix, ref2.Image().Pix) {
		t.Fatalf("grouped fastRow/fastCol updated pixels differ from flat equivalent")
	}
}

func TestForBoxRowsIncrementalSlots(t *testing.T) {
	type item struct {
		id    int
		label string
		h     float32
	}
	data := make([]item, 80)
	for i := range data {
		data[i] = item{i, fmt.Sprintf("row-%02d", i), 24}
	}
	makeView := func(src []item) (*Tester, *Signal[[]item]) {
		sig := NewSignalFunc(slices.Clone(src), nil)
		tt := NewTester(func() {
			ScrollView().Style(style.Height(300)).Children(func() {
				For(sig, func(it item) int { return it.id }, func(it item) {
					Row().Style(style.Height(style.Px(it.h)), style.Padding(0, 8)).OnClick(func() {}).Children(func() {
						Text(it.label)
					})
				})
			})
		}, 320, 300)
		tt.Frame()
		return tt, sig
	}
	tt, sig := makeView(data)

	// 1) Replace one fixed-height box row with same height -> incremental slot reuse.
	data[2].label = "replaced-02"
	before := tt.Stats().Arranged
	sig.Set(slices.Clone(data))
	tt.Frame()
	if d := tt.Stats().Arranged - before; d > 5 {
		t.Fatalf("same-height box row replacement arranged %d nodes, want <= 5", d)
	}
	ref, _ := makeView(data)
	if !slices.Equal(tt.Image().Pix, ref.Image().Pix) {
		t.Fatalf("pixels differ after same-height box row replacement")
	}

	// 2) Append fixed-height box rows at tail -> incremental appendForSlots.
	data = append(data, item{80, "row-80", 24}, item{81, "row-81", 24})
	before = tt.Stats().Arranged
	sig.Set(slices.Clone(data))
	tt.Frame()
	if d := tt.Stats().Arranged - before; d > 10 {
		t.Fatalf("appending 2 box rows arranged %d nodes, want <= 10", d)
	}
	if n := len(tt.e.dirtyLists); n != 0 {
		t.Fatalf("dirtyLists leaked %d entries after appendForSlots", n)
	}
	ref, _ = makeView(data)
	if !slices.Equal(tt.Image().Pix, ref.Image().Pix) {
		t.Fatalf("pixels differ after appending box rows")
	}

	// 3) Pop tail box rows -> incremental popForSlots.
	data = data[:len(data)-2]
	before = tt.Stats().Arranged
	sig.Set(slices.Clone(data))
	tt.Frame()
	if d := tt.Stats().Arranged - before; d != 0 {
		t.Fatalf("popping 2 box rows arranged %d nodes, want 0", d)
	}

	// 4) Replace row with different height -> must fall back cleanly and match reference.
	data[2].h = 48
	data[2].label = "tall-02"
	sig.Set(slices.Clone(data))
	tt.Frame()
	ref, _ = makeView(data)
	if !slices.Equal(tt.Image().Pix, ref.Image().Pix) {
		t.Fatalf("pixels differ after taller box row replacement")
	}
}

func TestRehoverSkippedWhenNothingHitRelevantChanged(t *testing.T) {
	label := NewSignal("hello")
	bg := NewSignal(style.RGB(20, 40, 60))
	inv := NewSignal(false)
	dis := NewSignal(false)
	var hovered bool

	tt := NewTester(func() {
		Box().Style(
			style.Width(120), style.Height(40),
			style.Background(bg),
			style.Hover(style.Background(style.RGB(80, 100, 120))),
			style.Invisible(inv),
		).Disabled(dis).OnHover(func(in bool) { hovered = in }).Children(func() {
			Text(label)
		})
	}, 200, 100)
	tt.MoveTo(Point{50, 20})
	if !hovered {
		t.Fatal("expected box to be hovered")
	}

	// Background color and fixed-box text changes must NOT trigger rehover.
	before := tt.Stats().Hovers
	bg.Set(style.RGB(60, 80, 100))
	tt.Frame()
	label.Set("world")
	tt.Frame()
	if d := tt.Stats().Hovers - before; d != 0 {
		t.Errorf("non-hit-relevant repaints triggered %d rehover hit tests, want 0", d)
	}

	// Turning invisible must still trigger rehover and unhover the box.
	inv.Set(true)
	tt.Frame()
	if hovered {
		t.Error("still hovered after Invisible(true)")
	}
	inv.Set(false)
	tt.Frame()
	if !hovered {
		t.Error("not re-hovered after Invisible(false)")
	}

	// Disabling must still trigger rehover.
	before = tt.Stats().Hovers
	dis.Set(true)
	tt.Frame()
	if d := tt.Stats().Hovers - before; d == 0 {
		t.Error("Disabled(true) did not trigger rehover")
	}
}

func TestRehoverOnDynamicBusyAndPainterHovered(t *testing.T) {
	// 1) Turning Busy(true) on a previously non-hoverable box under the pointer
	// during a frame with a repaint must trigger rehover and show CursorProgress.
	busy := NewSignal(false)
	bg := NewSignal(style.RGB(20, 40, 60))
	tt := NewTester(func() {
		Box().Style(style.Width(120), style.Height(40), style.Background(bg)).Busy(busy)
	}, 200, 100)
	tt.MoveTo(Point{50, 20})
	if tt.e.cursor == style.CursorProgress {
		t.Fatalf("initial cursor = %v, want non-progress", tt.e.cursor)
	}
	busy.Set(true)
	bg.Set(style.RGB(30, 50, 70))
	tt.Frame()
	if tt.e.cursor != style.CursorProgress {
		t.Errorf("cursor after Busy(true) = %v, want CursorProgress", tt.e.cursor)
	}

	// 2) A Draw callback that begins calling p.Hovered() on a repaint must
	// trigger rehover so the element becomes hovered under the stationary pointer.
	readHover := false
	bg2 := NewSignal(style.RGB(20, 40, 60))
	var sawHovered bool
	tt2 := NewTester(func() {
		Box().Style(style.Width(120), style.Height(40), style.Background(bg2)).Draw(func(p *Painter, r Rect) {
			if readHover {
				sawHovered = p.Hovered()
			}
		})
	}, 200, 100)
	tt2.MoveTo(Point{50, 20})
	readHover = true
	bg2.Set(style.RGB(30, 50, 70))
	tt2.Frame()
	tt2.Frame()
	if !sawHovered {
		t.Error("Draw calling p.Hovered() on repaint did not trigger rehover")
	}
}
