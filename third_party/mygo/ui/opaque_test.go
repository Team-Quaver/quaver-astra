package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestOpaqueUnderElements checks where text lands on an opaque
// background, which subpixel glyphs need (Painter.opaque): the root's,
// over the whole window, or a pane's beside a sidebar over a transparent
// root, but not what overflows the pane over the sidebar; a background
// painted through is opaque where an opaque one lies under it.
func TestOpaqueUnderElements(t *testing.T) {
	transparent := NewSignal(false)
	opaque := map[string]bool{}
	probe := func(name string) Element {
		return Box().Style(style.Height(20), style.Width(style.Fill)).Draw(func(p *Painter, r Rect) { opaque[name] = p.opaque })
	}
	var list *ListElement[int, int]
	tt := NewTester(func() {
		Effect(func() {
			bg := style.RGB(255, 255, 255)
			if transparent.Get() {
				bg = style.Transparent
			}
			cur().Root().Style(style.Background(bg))
		})
		Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			Column().Style(style.Width(100)).Children(func() { probe("sidebar") })
			Column().Style(style.Grow(1), style.Background(style.RGB(255, 255, 255))).Children(func() {
				list = List(ints(10), self, func(i int, r ListRow) {
					if i == 3 {
						probe("row")
					} else {
						Box().Style(style.Height(20))
					}
				}).RowHeight(20).Style(style.Height(100), style.Padding(0))
				probe("pane")
				// Over the sidebar, out of the pane.
				probe("overflow").Style(style.Margin(0, 0, 0, -50), style.Width(100), style.Height(20))
				Column().Style(style.Background(style.RGBA(255, 255, 255, 0.5))).Children(func() { probe("translucent") })
			})
		})
	}, 400, 300)
	frame := func(when string, want map[string]bool) {
		t.Helper()
		clear(opaque)
		tt.e.markAll(dirtyPaint)
		tt.Frame()
		for name, w := range want {
			if got, ok := opaque[name]; !ok || got != w {
				t.Errorf("%s: %s opaque %v (painted %v), want %v", when, name, got, ok, w)
			}
		}
	}
	frame("an opaque root", map[string]bool{"sidebar": true, "pane": true, "row": true, "overflow": true, "translucent": true})
	transparent.Set(false)
	transparent.Set(true)
	frame("a transparent root", map[string]bool{"sidebar": false, "pane": true, "row": true, "overflow": false, "translucent": true})
	// The row half out of the list's top, and so of the pane's: what shows
	// of it is in the pane.
	list.ScrollTo(3, style.Start)
	tt.Frame()
	tt.Scroll(Point{250, 50}, 0, 10)
	frame("a row the list clips", map[string]bool{"row": true})
}

// TestCopiedTextFollowsTheBackgroundUnderIt changes the background of a
// pane, which paints anew, under a text the frames copy as it is: the
// text paints anew whenever whether it lies on an opaque background
// changes, which its glyphs' subpixels tell (Painter.opaque), and is
// copied while it does not.
func TestCopiedTextFollowsTheBackgroundUnderIt(t *testing.T) {
	bg := NewSignal(style.RGB(255, 255, 255))
	tt := NewTester(func() {
		cur().Root().Style(style.Background(style.Transparent))
		Column().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(200), style.Height(100), style.Background(bg.Get())) })).Children(func() {
			Text("Wiggle").Style(style.FontSize(14), style.TextColor(style.RGB(0, 0, 0)))
		})
	}, 300, 200)
	id := tt.find("Wiggle")
	if !tt.e.n(id).lcd {
		t.Fatal("on an opaque pane, the text paints without its opaque background")
	}
	for _, c := range []struct {
		bg    style.Color
		lcd   bool
		where string
	}{
		{style.RGBA(255, 255, 255, 0.5), false, "on a pane painted through"},
		{style.RGB(240, 240, 240), true, "on an opaque pane again"},
		{style.RGB(250, 250, 250), true, "on another opaque pane"},
		{style.Transparent, false, "over the transparent window"},
	} {
		bg.Set(c.bg)
		before := tt.Stats()
		tt.Frame()
		if got := tt.e.n(id).lcd; got != c.lcd {
			t.Errorf("%s, the text paints as on an opaque background: %v", c.where, got)
		}
		if reused := tt.Stats().Reused - before.Reused; (reused == 0) == (c.where == "on another opaque pane") {
			t.Errorf("%s, %d subtrees copied", c.where, reused)
		}
	}
}

// TestTextFollowsTheWebViewUnderIt shows a web view under what the frames
// copy as it is, moves it and takes it away: what is over it then lands on
// nothing opaque, whatever holds it, and what is not does, while what
// holds both is still copied as something else paints.
func TestTextFollowsTheWebViewUnderIt(t *testing.T) {
	at := func(top, h float32) style.Attr {
		return style.Of(style.Position(style.Absolute), style.Left(0), style.Top(top), style.Width(200), style.Height(h))
	}
	var opaque [2]bool
	words := func() {
		for i := range opaque {
			Box().Style(at(float32(i)*80, 80)).Draw(func(p *Painter, r Rect) { opaque[i] = p.lcd() })
		}
	}
	for name, hold := range map[string]func(){
		"directly":     words,
		"in a Dynamic": func() { Dynamic(words) },
		"in a box":     func() { Box().Style(at(0, 160)).Children(words) },
		"out of a box": func() { Box().Style(at(0, 0)).Children(words) },
	} {
		shown, top, other := NewSignal(false), NewSignal(float32(0)), NewSignal(style.RGB(0, 0, 0))
		tt := NewTester(func() {
			Box().Style(style.Width(200), style.Height(200), style.Background(style.RGB(255, 255, 255))).Children(func() {
				Show(shown, func() { WebView(&TestWebView{}).Style(at(0, 80), style.Top(top)) })
				hold()
				Box().Style(at(160, 40), style.Background(other))
			})
		}, 200, 200)
		check := func(when string, want [2]bool) {
			t.Helper()
			tt.Frame()
			if opaque != want {
				t.Errorf("%s, %s: painted as on an opaque background %v, want %v", name, when, opaque, want)
			}
		}
		check("without a web view", [2]bool{true, true})
		shown.Set(true)
		check("one under the first", [2]bool{false, true})
		top.Set(80)
		check("moved under the second", [2]bool{true, false})
		top.Set(0)
		check("moved back", [2]bool{false, true})

		other.Set(style.RGB(255, 0, 0))
		before := tt.Stats()
		tt.Frame()
		// The window's root, the box in it and what changed.
		if painted := tt.Stats().Painted - before.Painted; painted > 3 {
			t.Errorf("%s: %d elements painted for the color of one", name, painted)
		}

		shown.Set(false)
		check("gone", [2]bool{true, true})
	}
}

// TestMovedContainerFollowsTheWebViewUnderIt moves an unchanged box and a
// scrolled group across a stationary web view: their children still repaint
// as they enter and leave the web view instead of being translated as they
// were.
func TestMovedContainerFollowsTheWebViewUnderIt(t *testing.T) {
	t.Run("box", func(t *testing.T) {
		spacer := NewSignal(float32(60))
		var lcd bool
		tt := NewTester(func() {
			Box().Style(style.Width(200), style.Height(240), style.Background(style.RGB(255, 255, 255))).Children(func() {
				WebView(&TestWebView{}).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(200), style.Height(80))
				Column().Style(style.Width(200), style.Height(240)).Children(func() {
					Box().Style(style.Height(spacer))
					Box().Style(style.Width(200), style.Height(120)).Children(func() {
						Box().Style(style.Height(40))
						Box().Style(style.Width(200), style.Height(40)).Draw(func(p *Painter, r Rect) { lcd = p.lcd() })
					})
				})
			})
		}, 200, 240)
		if !lcd {
			t.Fatal("below web view: painted as on an opaque background false, want true")
		}
		spacer.Set(0)
		tt.Frame()
		if lcd {
			t.Error("moved over web view: painted as on an opaque background true, want false")
		}
		spacer.Set(60)
		tt.Frame()
		if !lcd {
			t.Error("moved back below web view: painted as on an opaque background false, want true")
		}
	})
	t.Run("scrolled Dynamic", func(t *testing.T) {
		var lcd bool
		var scroller Element
		tt := NewTester(func() {
			Box().Style(style.Width(200), style.Height(240), style.Background(style.RGB(255, 255, 255))).Children(func() {
				WebView(&TestWebView{}).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(200), style.Height(80))
				scroller = Column().Style(style.Width(200), style.Height(240), style.Overflow(style.Scroll)).Children(func() {
					Box().Style(style.Height(100), style.Shrink(0))
					Dynamic(func() {
						Box().Style(style.Width(200), style.Height(40), style.Shrink(0)).Draw(func(p *Painter, r Rect) { lcd = p.lcd() })
					})
					Box().Style(style.Height(300), style.Shrink(0))
				})
			})
		}, 200, 240)
		if !lcd {
			t.Fatal("below web view: painted as on an opaque background false, want true")
		}
		scroller.ScrollTo(0, 60)
		tt.Frame()
		if lcd {
			t.Error("scrolled over web view: painted as on an opaque background true, want false")
		}
		scroller.ScrollTo(0, 0)
		tt.Frame()
		if !lcd {
			t.Error("scrolled back below web view: painted as on an opaque background false, want true")
		}
	})
}

// TestTransitionPinKeepsTextOpaque checks that what a transition moves
// paints on its opaque background as at rest, with the subpixel glyphs
// text rests with (ClearType on Windows), under the translation that
// moves it to its resting pixels; what translates itself inside it still
// paints gray.
func TestTransitionPinKeepsTextOpaque(t *testing.T) {
	tr := &Transition{Position: true, Animation: Animation{Duration: 150 * time.Millisecond, Ease: Linear}}
	x := NewSignal(float32(20))
	opaque := map[string]bool{}
	probe := func(name string) Element {
		return Box().Style(style.Width(10), style.Height(10)).Draw(func(p *Painter, r Rect) { opaque[name] = p.lcd() })
	}
	tt := NewTester(func() {
		Box().Style(style.Width(320), style.Height(160), style.Background(style.RGB(255, 255, 255))).Children(func() {
			Row().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Position(style.Absolute), style.Left(x.Get()), style.Top(20), Animate(tr))
			})).Children(func() {
				probe("pinned")
				Text("W iii").Style(style.FontSize(14), style.TextColor(style.RGB(0, 0, 0)))
				Column().Style(style.X(0.25)).Children(func() { probe("translated") })
			})
		})
	}, 320, 160)
	tt.SetScale(2)
	untilRest(t, tt)
	x.Set(33.3)
	tt.Frame()
	pins := 0
	for range 12 {
		clear(opaque)
		tt.e.markAll(dirtyPaint)
		tt.Frame()
		if ops := glyphOps(tt.scene()); len(ops) == 1 && ops[0].Transform.Set {
			pins++
			if !opaque["pinned"] {
				t.Errorf("frame %d: text under its transition's pin paints without its opaque background", pins)
			}
		}
		if got, ok := opaque["translated"]; !ok || got {
			t.Errorf("frame %d: text translated inside the moving element: opaque %v (painted %v), want false", pins, got, ok)
		}
		if !tt.Animating() {
			break
		}
	}
	if pins == 0 {
		t.Fatal("no moving frame carried a pin")
	}
	if !opaque["pinned"] {
		t.Error("text at rest paints without its opaque background")
	}
}

// TestCachedTextOnItsOwnBackground checks where text in a Cache lands on
// an opaque background, which subpixel glyphs need (Painter.opaque): not
// over the opaque background under the element in the window, which its
// bitmap does not hold, but over the element's own (#3693).
func TestCachedTextOnItsOwnBackground(t *testing.T) {
	for _, c := range []struct {
		name         string
		cache, ownBg bool
		want         bool
	}{
		{"uncached", false, false, true},
		{"cached over the parent's background", true, false, false},
		{"cached on its own background", true, true, true},
	} {
		var opaque, painted bool
		tt := NewTester(func() {
			Box().Style(style.Width(200), style.Height(40), style.Background(style.RGB(255, 255, 255))).Children(func() {
				st := style.Of(style.Width(200), style.Height(40))
				if c.ownBg {
					st = style.Of(st, style.Background(style.RGB(255, 255, 255)))
				}
				b := Box().Style(st).Children(func() {
					Box().Style(style.Width(100), style.Height(20)).Draw(func(p *Painter, r Rect) { opaque, painted = p.opaque, true })
				})
				if c.cache {
					b.Cache()
				}
			})
		}, 200, 40)
		tt.Frame()
		tt.Close()
		if !painted || opaque != c.want {
			t.Errorf("%s: opaque %v (painted %v), want %v", c.name, opaque, painted, c.want)
		}
	}
}
