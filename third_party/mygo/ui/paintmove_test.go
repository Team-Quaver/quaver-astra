package ui

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/style"
)

// Rows that scroll by whole device pixels replay what they painted,
// translated, and the frame shows the same pixels as one painted anew.
func TestScrollReplaysMovedRows(t *testing.T) {
	items := ints(10000)
	view := func() {
		List(items, self, textRow).RowHeight(20)
	}
	tt := NewTester(view, 300, 400)
	tt.SetScale(2)
	before := tt.Stats()
	tt.Scroll(Point{100, 100}, 0, 30)
	d := diff(tt.Stats(), before)
	d.Moved = tt.Stats().Moved - before.Moved
	if d.Moved < 15 {
		t.Errorf("scrolling moved %d rows' paint, want the rows that stayed in view", d.Moved)
	}
	// The rows coming into view, and the ancestors.
	if d.Painted > 12 {
		t.Errorf("scrolling painted %d nodes anew", d.Painted)
	}
	got := tt.Image()

	// The same view painted anew.
	fresh := NewTester(view, 300, 400)
	fresh.SetScale(2)
	fresh.Scroll(Point{100, 100}, 0, 30)
	fresh.e.markAll(dirtyPaint)
	fresh.Frame()
	want := fresh.Image()
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Errorf("a frame replaying moved rows differs from one painted anew")
	}
}

// A row painted while partly out of view paints anew as it comes into
// it: what was left out of it is not replayed.
func TestCulledRowsPaintAnew(t *testing.T) {
	view := func() {
		ScrollView().Style(style.Height(100)).Children(func() {
			Box().Style(style.Height(400)).Children(func() {
				Text("one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\neleven\ntwelve\nthirteen\nfourteen\nfifteen\nsixteen\nseventeen\neighteen")
			})
		})
	}
	tt := NewTester(view, 300, 400)
	tt.SetScale(2)
	tt.Scroll(Point{50, 50}, 0, 100)
	got := tt.Image()
	fresh := NewTester(view, 300, 400)
	fresh.SetScale(2)
	fresh.Scroll(Point{50, 50}, 0, 100)
	fresh.e.markAll(dirtyPaint)
	fresh.Frame()
	if !bytes.Equal(got.Pix, fresh.Image().Pix) {
		t.Errorf("a text left out of view in part was replayed")
	}
}

// A container whose paint moved, translated, takes its children along:
// painted again later, with them as they are, they stay where they are,
// as they do when it scrolls back.
func TestMovedChildrenStayPut(t *testing.T) {
	bg := NewSignal(gWhite)
	view := func() {
		ScrollView().Style(style.Height(100)).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Height(150), style.Background(bg.Get()), style.Padding(60, 0, 0, 10))
			})).Children(func() {
				sized(50, 20, style.Background(gRed))
			})
		})
	}
	tt := NewTester(view, 300, 200)
	tt.SetScale(2)
	before := tt.Stats()
	tt.Scroll(Point{50, 50}, 0, 20)
	if tt.Stats().Moved == before.Moved {
		t.Fatalf("scrolling moved no paint")
	}
	check := func(when string, bgc style.Color, scrolls ...float32) {
		t.Helper()
		fresh := NewTester(func() {
			ScrollView().Style(style.Height(100)).Children(func() {
				Box().Style(style.Height(150), style.Background(bgc), style.Padding(60, 0, 0, 10)).Children(func() {
					sized(50, 20, style.Background(gRed))
				})
			})
		}, 300, 200)
		fresh.SetScale(2)
		for _, d := range scrolls {
			fresh.Scroll(Point{50, 50}, 0, d)
		}
		if !bytes.Equal(tt.Image().Pix, fresh.Image().Pix) {
			t.Errorf("%s: the frame differs from one painted anew", when)
		}
	}
	check("scrolled", gWhite, 20)
	// The container paints anew, its child as it was.
	bg.Set(gBlue)
	tt.Frame()
	check("repainted", gBlue, 20)
	// Scrolled back, the container moves again, then paints anew.
	tt.Scroll(Point{50, 50}, 0, -20)
	tt.Scroll(Point{50, 50}, 0, 20)
	tt.Scroll(Point{50, 50}, 0, -20)
	check("scrolled back", gBlue, 20, -20, 20, -20)
	bg.Set(gWhite)
	tt.Frame()
	check("scrolled back and repainted", gWhite, 20, -20, 20, -20)
}

// A native event loop can deliver a frame while DynamicOn builds its
// replacement. Paint recorded under the temporary group then has a
// different parent from the one the replacement will be shown under.
func TestDynamicOnReentrantPaint(t *testing.T) {
	page := NewSignal(0)
	var tt *Tester
	tt = NewTester(func() {
		Column().Style(style.Width(160), style.Height(160), style.Background(style.RGB(255, 255, 255))).Children(func() {
			DynamicOn(page.Get, func(i int) {
				color := style.RGB(200, 10, 10)
				if i%2 != 0 {
					color = style.RGB(10, 20, 200)
				}
				Column().Style(style.Width(100), style.Height(40)).Children(func() {
					Box().Style(style.Width(100), style.Height(40), style.Background(color))
				})
				if i != 0 {
					tt.Frame()
				}
			})
		})
	}, 160, 160)
	defer tt.Close()

	for i := 1; i <= 3; i++ {
		page.Set(i)
		tt.Frame()
		got := tt.Image()
		tt.e.markAll(dirtyPaint)
		tt.Frame()
		want := tt.Image()
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("page %d differs from a fresh paint: at (12,12) got %v, want %v", i, got.RGBAAt(12, 12), want.RGBAAt(12, 12))
		}
	}
}
