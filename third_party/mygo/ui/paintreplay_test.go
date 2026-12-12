package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// repaintedSame reports where the frame tt shows differs from the same
// state painted anew, "" for nowhere.
func repaintedSame(tt *Tester) string {
	got := tt.Image()
	tt.e.markAll(dirtyPaint)
	tt.Frame()
	return sameImage(got, tt.Image())
}

const replayLines = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten"

// A text that a clip cut in part paints anew as the clip grows, though it
// did not move: what was left out of it is not replayed.
func TestCulledTextPaintsAnewAsItsClipGrows(t *testing.T) {
	h := NewSignal[float32](30)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Align(style.Start)).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(120), style.Height(h.Get()), style.Overflow(style.Clip))
			})).Children(func() {
				// As high as the text, whatever the clip's height.
				Box().Style(style.Height(400), style.NoShrink(true)).Children(func() {
					Text(replayLines)
				})
			})
		})
	}, 200, 300)
	h.Set(250)
	tt.Frame()
	if d := repaintedSame(tt); d != "" {
		t.Errorf("the clip grown, the text was replayed as it was cut: %s", d)
	}
}

// What is inside a posed element paints anew as the element changes size
// without moving, as its pose turns around its middle.
func TestPosedResizePaintsInsideAnew(t *testing.T) {
	w := NewSignal[float32](60)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Padding(40), style.Align(style.Start)).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(w.Get()), style.Height(60), style.Background(style.RGB(30, 60, 200)), style.Rotate(30))
			})).Children(func() {
				Box().Style(style.Width(20), style.Height(20), style.Background(gRed))
			})
		})
	}, 300, 200)
	w.Set(140)
	tt.Frame()
	if d := repaintedSame(tt); d != "" {
		t.Errorf("the posed element resized, what is inside kept its old pose: %s", d)
	}
}

// An element whose effect goes paints what is inside it in the window
// anew, rather than copy what it painted into the effect's layer.
func TestEffectRemovedPaintsInsideAnew(t *testing.T) {
	var el Element
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Padding(10), style.Align(style.Start)).Children(func() {
			// A box first, so that what the content painted into the
			// layer, from its start, is not where the window's are.
			sized(30, 10, style.Background(gBlue))
			el = Column().Style(style.Background(style.RGB(200, 200, 200)), style.Padding(4)).Children(func() {
				sized(70, 20, style.Background(gRed))
				Text("inside")
			}).Effect(imageEffect{})
		})
	}, 200, 100)
	el.Effect(nil)
	tt.Frame()
	if layerOf(tt, el) != nil {
		t.Error("the element kept its layer")
	}
	if d := repaintedSame(tt); d != "" {
		t.Errorf("the effect gone, what was inside painted wrong: %s", d)
	}
}

// A scroll container cached in a layer, or faded, scrolls: its layer
// renders again as its offset changes.
func TestLayeredScrollContainerScrolls(t *testing.T) {
	for _, kind := range []string{"cache", "opacity", "blur"} {
		t.Run(kind, func(t *testing.T) {
			tt := NewTester(func() {
				Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Padding(10)).Children(func() {
					sv := ScrollView().Style(style.Height(80), style.Width(150)).Children(func() {
						for i := range 12 {
							c := gRed
							if i%2 == 1 {
								c = gBlue
							}
							sized(150, 20, style.Background(c))
						}
					})
					switch kind {
					case "cache":
						sv.Cache()
					case "opacity":
						sv.Style(style.Height(80), style.Width(150), style.Opacity(0.5))
					case "blur":
						sv.Blur(1.0)
					}
				})
			}, 200, 120)
			before := tt.Image()
			tt.Scroll(Point{50, 50}, 0, 30)
			if sameImage(before, tt.Image()) == "" {
				t.Fatal("scrolling changed nothing on screen")
			}
			if d := repaintedSame(tt); d != "" {
				t.Errorf("scrolled, the layer showed the content where it was: %s", d)
			}
		})
	}
}
