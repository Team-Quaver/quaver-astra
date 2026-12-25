package ui

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/egoist/mygo/style"
)

// pcExtras style the random trees' boxes further for painting: moved
// far, out of their clips and back, turned, scaled, blurred, with wide
// shadows, and drawings beyond their boxes.
var pcExtras = []style.Attr{
	style.Attr{},
	style.Y(-260),
	style.Y(340),
	style.Translate(-420, 15),
	style.Rotate(30),
	style.Pose(style.Transform{ScaleX: 0.5, ScaleY: 3}),
	style.Blur(2),
	style.Shadow(style.BoxShadow{Y: 60, Blur: 30, Spread: 10, Color: style.RGBA(0, 0, 0, 0.4)}),
	style.Background(style.RGB(30, 30, 30)),
	style.Attr{}, // draws beyond its box (Repaint)
}

// Painting leaves out what is out of view and replays what it painted
// before, and paints what painting everything anew does, as random trees
// change and move frame after frame, and their scroll views scroll: their
// boxes' edges on halves of pixels too, which whole pixels' moves keep.
func TestPaintCullMatches(t *testing.T) {
	seeds, frames := 16, 40
	if testing.Short() {
		seeds = 4
	}
	for seed := range uint64(seeds) {
		rng := rand.New(rand.NewPCG(seed, 1000))
		const n = 40
		extras := make([]*Signal[int], n)
		sizes := make([]*Signal[float32], n)
		shown := make([]*Signal[bool], n)
		els := make([]Element, n)
		for i := range n {
			extras[i], sizes[i], shown[i] = NewSignal(0), NewSignal(float32(40+rng.IntN(120))/2), NewSignal(true)
		}
		var box func(i, depth int)
		box = func(i, depth int) {
			Show(shown[i].Get, func() {
				el := Column().Style(style.Dynamic(func() style.Attr {
					st := style.Of(style.Width(sizes[i].Get()*2), style.Height(sizes[i].Get()),
						style.Background(style.RGB(uint8(40+i*5), uint8(200-i*4), 120)), style.Padding(4), style.NoShrink(true))
					clip := style.Attr{}
					if i%5 == 0 {
						clip = style.Overflow(style.Clip)
					}
					return style.Of(st, clip, pcExtras[extras[i].Get()])
				}))
				els[i] = el
				el.Draw(func(p *Painter, r Rect) {
					if extras[i].Get() == len(pcExtras)-1 {
						p.Fill(Rect{r.X - 30, r.Y - 30, r.W + 60, 10}, style.RGB(0, 120, 0), 0)
					}
				})
				if depth < 2 {
					el.Children(func() {
						for k := range 3 {
							if j := 3*i + 3 + k; j < n {
								box(j, depth+1)
							}
						}
					})
				}
			})
		}
		tt := NewTester(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Column().Style(style.Gap(6)).Children(func() {
					for i := range 3 {
						box(i, 0)
					}
					Box().Style(style.Height(900))
				})
			})
		}, 300, 240)
		var log []string
		for f := range frames {
			log = append(log, "|")
			for range 1 + rng.IntN(3) {
				i := rng.IntN(n)
				switch rng.IntN(4) {
				case 0:
					x := rng.IntN(len(pcExtras))
					log = append(log, fmt.Sprintf("extra %d=%d", i, x))
					extras[i].Set(x)
					els[i].Repaint()
				case 1:
					x := float32(40+rng.IntN(120)) / 2
					log = append(log, fmt.Sprintf("size %d=%v", i, x))
					sizes[i].Set(x)
				case 2:
					log = append(log, fmt.Sprintf("toggle %d", i))
					shown[i].Set(!shown[i].Get())
				default:
					d := float32(rng.IntN(300) - 150)
					log = append(log, fmt.Sprintf("scroll %v", d))
					tt.Scroll(Point{100, 100}, 0, d)
				}
			}
			tt.Frame()
			got := bytes.Clone(tt.Image().Pix)
			tt.e.markAll(dirtyPaint)
			tt.Frame()
			if !bytes.Equal(got, tt.Image().Pix) {
				if len(log) > 12 {
					log = log[len(log)-12:]
				}
				t.Fatalf("seed %d, frame %d, after %v: what painting replayed and left out differs from painting all anew", seed, f, log)
			}
			// Leaving out nothing by its ink paints the same.
			noInkCull = true
			tt.e.markAll(dirtyPaint)
			tt.Frame()
			noInkCull = false
			if !bytes.Equal(got, tt.Image().Pix) {
				if len(log) > 12 {
					log = log[len(log)-12:]
				}
				t.Fatalf("seed %d, frame %d, after %v: what painting left out by its ink differs from painting all", seed, f, log)
			}
		}
	}
}

// A row whose edges fall on halves of pixels, moved above the top of the
// window and back, by whole pixels, is where painting it anew puts it:
// what it painted at -9.5 DIPs, moved 30 lower, is at 20.5.
func TestMovedRowsOnHalfPixels(t *testing.T) {
	top := NewSignal[float32](0)
	tt := NewTester(func() {
		Column().Style(style.Dynamic(func() style.Attr { return style.Margin(top.Get(), 0, 0, 0) })).Children(func() {
			Column().Children(func() {
				Box().Style(style.Height(20.5))
				Box().Style(style.Width(80), style.Height(30), style.Background(gRed))
			})
		})
	}, 200, 200)
	top.Set(-30)
	tt.Frame()
	tt.e.markAll(dirtyPaint) // painted where it is, not moved there
	tt.Frame()
	top.Set(0)
	tt.Frame()
	moved := tt.Stats().Moved
	got := bytes.Clone(tt.Image().Pix)
	tt.e.markAll(dirtyPaint)
	tt.Frame()
	if moved == 0 {
		t.Fatal("nothing replayed where it moved")
	}
	if !bytes.Equal(got, tt.Image().Pix) {
		t.Errorf("the row moved back is not where painting it anew puts it")
	}
}

// A card that came to show something past its box while in view, as a
// menu, still shows it once the card is scrolled out of view itself.
func TestInkGrownInView(t *testing.T) {
	green := style.RGB(0, 200, 0)
	for _, group := range []bool{false, true} {
		open := NewSignal(false)
		var view Element
		menu := func() {
			Box().Style(style.Position(style.Absolute), style.Top(40), style.Width(80), style.Height(60), style.Background(green),
				style.Dynamic(func() style.Attr { return style.Invisible(!open.Get()) }))
		}
		tt := NewTester(func() {
			view = ScrollView().Style(style.Height(100))
			view.Children(func() {
				Box().Style(style.Height(150), style.NoShrink(true))
				Box().Style(style.Height(40), style.NoShrink(true)).Children(func() {
					if group {
						Show(true, menu)
					} else {
						menu()
					}
				})
				Box().Style(style.Height(400), style.NoShrink(true))
			})
		}, 200, 100)
		tt.Frame()
		view.ScrollTo(0, 150)
		tt.Frame()
		open.Set(true)
		tt.Frame()
		if c := tt.Image().RGBAAt(20, 60); c.G != 200 {
			t.Fatalf("in a group %v: the menu is not under its card: %v", group, c)
		}
		view.ScrollTo(0, 195)
		tt.Frame()
		if c := tt.Image().RGBAAt(20, 30); c.G != 200 {
			t.Errorf("in a group %v: its card out of view, the menu went too: %v", group, c)
		}
		tt.Close()
	}
}

// What comes to show in a group while a sibling has a place of its own in
// the order they paint in (ZIndex) still shows once the sibling is gone.
func TestInkInZOrder(t *testing.T) {
	bar, on := NewSignal(true), NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Show(true, func() {
				Box().Style(style.Size(30), style.Background(style.RGB(0, 200, 0)),
					style.Dynamic(func() style.Attr { return style.Invisible(!on.Get()) }))
			})
			Show(bar, func() { Box().Style(style.Size(30), style.Position(style.Relative), style.ZIndex(1)) })
		})
	}, 200, 100)
	defer tt.Close()
	on.Set(true)
	tt.Frame()
	if c := tt.Image().RGBAAt(10, 10); c.G != 200 {
		t.Fatalf("the box does not show: %v", c)
	}
	bar.Set(false)
	tt.Frame()
	if c := tt.Image().RGBAAt(10, 10); c.G != 200 {
		t.Errorf("its sibling gone, the box went too: %v", c)
	}
}

// A row of a long list that comes to show in the frame that scrolls it
// away shows once it is scrolled back.
func TestInkScrolledAway(t *testing.T) {
	on := NewSignal(false)
	var view Element
	tt := NewTester(func() {
		view = ScrollView().Style(style.Height(100))
		view.Children(func() {
			For(func() []int { return ints(2 * flowIndexMin) }, self, func(i int) {
				Box().Style(style.Height(20), style.NoShrink(true), style.Background(style.RGB(0, 200, 0)),
					style.Dynamic(func() style.Attr { return style.Invisible(i == 2 && !on.Get()) }))
			})
		})
	}, 200, 100)
	defer tt.Close()
	tt.Frame()
	on.Set(true)
	view.ScrollTo(0, 400)
	tt.Frame()
	view.ScrollTo(0, 0)
	tt.Frame()
	if c := tt.Image().RGBAAt(20, 50); c.G != 200 {
		t.Errorf("the row does not show: %v", c)
	}
}
