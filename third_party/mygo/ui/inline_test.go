package ui

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// inlineBadge is the look of the badges in the tests: red, its words
// white.
var inlineBadge = style.Of(style.Background(style.RGB(255, 0, 0)), style.TextColor(style.RGB(255, 255, 255)), style.Padding(2, 6), style.Radius(4))

// badge makes an inline badge of s labeled label: a box in the lines.
func badge(s, label string) Element {
	return Box().Label(label).Style(inlineBadge).Children(func() { Text(s) })
}

// firstBaseline returns how far below the window's top the first
// baseline of the element labeled s is.
func firstBaseline(t *testing.T, tt *Tester, s string) float32 {
	t.Helper()
	id := tt.find(s)
	if id == 0 {
		t.Fatalf("no element %q", s)
	}
	b, ok := tt.e.baselineOf(id)
	if !ok {
		t.Fatalf("%q has no baseline", s)
	}
	return tt.e.absRect(id).Y + b
}

// Elements inside a RichText stand in its lines, in their place among
// its words, on its baseline, and wrap with them; they take clicks and
// the focus, and assistive technology reads them in it.
func TestInlineElements(t *testing.T) {
	const para = "para"
	clicks := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("Press ")
				Button("Save").Label("save").OnClick(func() { clicks++ })
				Text(" to save, or come back when you are done")
				badge("Later", "later")
			}).Label(para).Style(style.Width(200))
		})
	}, 400, 200)
	p, save, later := box(t, tt, para), box(t, tt, "save"), box(t, tt, "later")
	// The button follows "Press " on the first line, the badge the text's
	// last word on a line below.
	if save.X < p.X+20 || save.X+save.W > p.X+p.W || save.Y < p.Y || save.Y > p.Y+2 {
		t.Errorf("the button at %v in the paragraph at %v", save, p)
	}
	if later.Y < save.Y+save.H-1 || later.Y+later.H > p.Y+p.H+0.5 || later.X < p.X {
		t.Errorf("the badge at %v, the button at %v, the paragraph at %v", later, save, p)
	}
	// Both stand on the line's baseline, as CSS's inline-blocks.
	id := tt.find(para)
	lay := tt.e.shape(id, p.W)
	if got, want := firstBaseline(t, tt, "save"), p.Y+lay.Lines[0].Baseline; math.Abs(float64(got-want)) > 0.5 {
		t.Errorf("the button's baseline is at %v, the line's at %v", got, want)
	}
	last := lay.Lines[len(lay.Lines)-1]
	if got, want := firstBaseline(t, tt, "later"), p.Y+last.Baseline; math.Abs(float64(got-want)) > 0.5 {
		t.Errorf("the badge's baseline is at %v, its line's at %v", got, want)
	}
	// The text draws none of its own glyphs where they stand: the badge
	// is red, its word white.
	img := tt.Image()
	if n, _ := countPixels(img, later, 1, isRed); float32(n) < later.W*later.H/3 {
		t.Errorf("%d red pixels in the badge %v", n, later)
	}
	if n, _ := countPixels(img, Rect{later.X + 6, later.Y + 2, later.W - 12, later.H - 4}, 1, isWhite); n < 10 {
		t.Errorf("%d white pixels of the badge's word", n)
	}

	if err := tt.Click("save"); err != nil || clicks != 1 {
		t.Fatalf("clicked the button: %v, %d clicks", err, clicks)
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("save") {
		t.Error("Tab does not reach the button in the text")
	}
	tt.Key(0, KeySpace)
	if clicks != 2 {
		t.Errorf("Space on the focused button: %d clicks", clicks)
	}

	tt.UseScreenReader()
	tree := tt.accessTree()
	// Each child reads in its place, by its name.
	text := accessNode(t, tree, RoleText, para)
	btn := accessNode(t, tree, RoleButton, "save")
	if btn.Parent < 0 || tree.Nodes[btn.Parent].ID != text.ID || btn.Bounds.W <= 0 {
		t.Errorf("the button's node %+v is not inside the text's %+v", btn, text)
	}
	if got := tt.e.inline.label(tt.find(para)); got != "Press save to save, or come back when you are donelater" {
		t.Errorf("the paragraph reads %q", got)
	}
}

// The text lays out again as what is inside it changes, shows or hides,
// and as its width changes; a run or a child hidden by the app takes no
// room.
func TestInlineFollows(t *testing.T) {
	word, shown, hidden := NewSignal("A"), NewSignal(true), NewSignal(true)
	width := NewSignal(float32(400))
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("x ")
				Text(word).Label("word").Style(inlineBadge)
				Text(" ")
				Show(shown, func() { Button("Go").Label("go") })
				Text(" y")
				Text("never").Label("never").Hidden(hidden)
			}).Label("para").Style(style.Dynamic(func() style.Attr { return style.MaxWidth(width.Get()) }))
		})
	}, 600, 300)
	w0 := box(t, tt, "para").W
	word.Set("A much longer word")
	tt.Frame()
	w1 := box(t, tt, "para").W
	if w1 < w0+50 {
		t.Errorf("a longer word in it leaves the text %v wide, from %v", w1, w0)
	}
	if _, ok := tt.Find("never"); ok {
		t.Error("a hidden child shows")
	}
	g := box(t, tt, "go")
	shown.Set(false)
	tt.Frame()
	if w := box(t, tt, "para").W; w > w1-g.W+1 {
		t.Errorf("without the button the text is %v wide, from %v", w, w1)
	}
	shown.Set(true)
	hidden.Set(false)
	tt.Frame()
	if n := box(t, tt, "never"); n.X < box(t, tt, "go").X {
		t.Errorf("the run shown again at %v, before the button", n)
	}
	// Narrow, the button goes to the next line.
	width.Set(box(t, tt, "go").X - box(t, tt, "para").X + 5)
	tt.Frame()
	if g2, w := box(t, tt, "go"), box(t, tt, "word"); g2.Y < w.Y+w.H-1 {
		t.Errorf("the button at %v did not wrap below the word at %v", g2, w)
	}
}

// The elements in a text follow the text style they inherit from it as it
// changes: they look as in a text made with it.
func TestInlineInherits(t *testing.T) {
	for name, c := range map[string]struct{ from, to style.Attr }{
		"font size":   {style.FontSize(14), style.FontSize(28)},
		"line height": {style.LineHeight(1), style.LineHeight(2)},
		"weight":      {style.FontWeight(400), style.FontWeight(700)},
		"color":       {style.TextColor(style.RGB(0, 0, 0)), style.TextColor(style.RGB(255, 0, 0))},
		"invisible":   {style.Invisible(false), style.Invisible(true)},
	} {
		on := NewSignal(false)
		view := func(look func() style.Attr) func() {
			return func() {
				Column().Style(style.Align(style.Start)).Children(func() {
					RichText(func() {
						Text("words and ")
						Box().Label("badge").Style(style.Padding(2, 6), style.Background(style.RGB(220, 220, 220))).Children(func() { Text("a badge") })
					}).Style(style.Dynamic(look))
					Text("below").Label("below")
				})
			}
		}
		kept := NewTester(view(func() style.Attr {
			if on.Get() {
				return c.to
			}
			return c.from
		}), 400, 200)
		kept.Frame()
		on.Set(true)
		kept.Frame()
		fresh := NewTester(view(func() style.Attr { return c.to }), 400, 200)
		fresh.Frame()
		for _, s := range []string{"badge", "below"} {
			got, _ := kept.Find(s)
			want, _ := fresh.Find(s)
			if got != want {
				t.Errorf("%s: %s at %v, not %v", name, s, got, want)
			}
		}
		if !bytes.Equal(kept.Image().Pix, fresh.Image().Pix) {
			t.Errorf("%s: drawn otherwise than in a new text", name)
		}
	}
}

// What a text's lines cut, as MaxLines, hides, and shows again once it
// fits; a child the app hid stays hidden.
func TestInlineCut(t *testing.T) {
	const s = "A sentence long enough to wrap "
	width := NewSignal(float32(100))
	clicks := 0
	var cut Reader[bool]
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			cut = RichText(func() {
				Text(s)
				Button("Go").Label("go").OnClick(func() { clicks++ })
				badge("hid", "hid").Hidden(true)
			}).Style(style.Dynamic(func() style.Attr { return style.Of(style.MaxLines(1), style.Width(width.Get())) })).Truncated()
		})
	}, 600, 200)
	if _, ok := tt.Find("go"); ok || !cut.Peek() {
		t.Fatalf("the cut button shows (truncated %v)", cut.Peek())
	}
	if err := tt.Click("go"); err == nil {
		t.Error("the cut button was clicked")
	}
	tt.Key(0, KeyTab)
	if tt.Focused("go") {
		t.Error("the cut button took the focus")
	}
	tt.UseScreenReader()
	if _, ok := tt.AccessByRole(RoleButton, "Go"); ok {
		t.Error("assistive technology sees the cut button")
	}
	width.Set(500)
	tt.Frame()
	if _, ok := tt.Find("go"); !ok || cut.Peek() {
		t.Fatalf("the button does not show once it fits (truncated %v)", cut.Peek())
	}
	if err := tt.Click("go"); err != nil || clicks != 1 {
		t.Errorf("the button shown again: %v, %d clicks", err, clicks)
	}
	if _, ok := tt.Find("hid"); ok {
		t.Error("the child the app hid shows")
	}
}

// What a text's lines cut stops being drawn, and is drawn again once it
// fits, inside a For or a Show too.
func TestInlineCutPaints(t *testing.T) {
	red := func() {
		Box().Style(style.Width(70), style.Height(12), style.Background(style.RGB(255, 0, 0)))
	}
	for name, child := range map[string]func(){
		"alone":     red,
		"in a For":  func() { For([]int{1}, self, func(int) { red() }) },
		"in a Show": func() { Show(NewSignal(true), red) },
	} {
		width := NewSignal(float32(200))
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				RichText(func() {
					Text("a ")
					child()
				}).Style(style.Dynamic(func() style.Attr { return style.Of(style.MaxLines(1), style.Width(width.Get())) }))
			})
		}, 300, 100)
		for _, w := range []float32{200, 60, 200} {
			width.Set(w)
			tt.Frame()
			want := 0
			if w == 200 {
				want = 70 * 12
			}
			if n, _ := countPixels(tt.Image(), Rect{0, 0, 300, 100}, 1, isRed); n != want {
				t.Errorf("%s, %v wide: %d red pixels, not %d", name, w, n, want)
			}
		}
	}
}

// Selecting a text selects past the elements in it, and copies them as
// their words: alone, and in a Selectable container.
func TestInlineSelectable(t *testing.T) {
	const s = "Press \uFFFC to save now" // the badge's object in the paragraph's text
	tt := NewTester(func() {
		Column().Style(style.Gap(10), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("Press ")
				badge("⌘S", "key")
				Text(" to save")
				Text(" now").Label("after")
			}).Label(s).Selectable()
			Column().Selectable().Children(func() {
				RichText(func() {
					Text("Status: ")
					badge("Done", "done")
				}).Label("status")
			})
		})
	}, 400, 200)
	tt.ClickAt(textAt(t, tt, s, 1))
	tt.Key(Cmd, KeyA)
	if got := copied(tt); got != "Press ⌘S to save now" {
		t.Errorf("Select All copied %q", got)
	}
	// A drag past the last run's end selects to it.
	a := box(t, tt, "after")
	tt.Drag(textAt(t, tt, s, 6), Point{a.X + a.W + 2, textAt(t, tt, s, 6).Y})
	if got := copied(tt); got != "⌘S to save now" {
		t.Errorf("a drag over the children copied %q", got)
	}
	st := box(t, tt, "status")
	tt.Drag(Point{st.X + 1, st.Y + st.H/2}, Point{st.X + st.W - 2, st.Y + st.H/2})
	if got := copied(tt); got != "Status: Done" {
		t.Errorf("a container's selection copied %q", got)
	}
}

// Assistive technology reads the elements inside a text by their names,
// a child hidden from it giving nothing, and finds those that are more
// than text inside the text's node.
func TestInlineAccess(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			RichText(func() {
				Text("Total ")
				Box().AccessHidden(true).Style(style.Width(10), style.Height(10)).Children(func() { Text("(icon)") })
				Text(" 42")
			})
			RichText(func() {
				Text("Open ")
				Button("⌘O").Label("Open file")
				Text(" now")
			})
		})
	}, 300, 200)
	tt.UseScreenReader()
	tree := tt.accessTree()
	accessNode(t, tree, RoleText, "Total  42")
	text := accessNode(t, tree, RoleText, "Open Open file now")
	btn := accessNode(t, tree, RoleButton, "Open file")
	if tree.Nodes[btn.Parent].ID != text.ID {
		t.Errorf("the button %+v is not inside its text %+v", btn, text)
	}
	for _, n := range tree.Nodes {
		if strings.Contains(n.Label, "(icon)") {
			t.Errorf("the hidden child reads: %+v", n)
		}
	}
	_ = platform.RoleText
}

// Right to left, the elements stand where the text's lines put their
// objects.
func TestInlineRTL(t *testing.T) {
	tt := NewTester(func() {
		Column().Direction(RightToLeft).Style(style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("שלום ")
				badge("ok", "kid")
				Text(" עולם")
			}).Label("para")
		})
	}, 400, 100)
	p, kid := box(t, tt, "para"), box(t, tt, "kid")
	id := tt.find("para")
	lay := tt.e.shape(id, p.W)
	var obj Rect
	for _, g := range lay.Lines[0].Glyphs {
		if g.Object {
			obj = Rect{p.X + g.X, 0, g.Advance, 0}
		}
	}
	if obj.W == 0 || math.Abs(float64(kid.X-obj.X)) > 0.5 || math.Abs(float64(kid.W-obj.W)) > 0.5 {
		t.Errorf("the child at %v, its object at %v", kid, obj)
	}
	// Between the two words, the first at the right.
	if kid.X < p.X+10 || kid.X+kid.W > p.X+p.W-10 {
		t.Errorf("the child at %v at an end of the text at %v", kid, p)
	}
	// The words paint in the text's box, laid out at its width: not where
	// a wider measure aligned them.
	isDark := func(r, g, b uint8) bool { return r < 120 && g < 120 && b < 120 }
	if n, _ := countPixels(tt.Image(), p, 1, isDark); n < 20 {
		t.Errorf("%d dark pixels of the words in the text's box", n)
	}
}

// A RichText does no more work than other texts: hovering it measures
// and shapes nothing, and a change of one run's words lays out that text
// and shapes it alone.
func TestInlineWork(t *testing.T) {
	word := NewSignal("one")
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8), style.Align(style.Start)).Children(func() {
			for range 20 {
				RichText(func() {
					Text("A line of text")
					Button("Go")
				})
			}
			RichText(func() {
				Text("Status: ")
				Text(word).Style(inlineBadge)
			}).Label("status")
		})
	}, 400, 800)
	r := box(t, tt, "status")
	before := tt.Stats()
	tt.MoveTo(Point{r.X + 5, r.Y + r.H/2})
	tt.MoveTo(Point{r.X + r.W - 5, r.Y + r.H/2})
	tt.Frame()
	if s := tt.Stats(); s.Measured != before.Measured || s.Shaped != before.Shaped {
		t.Errorf("hovering measured %d and shaped %d", s.Measured-before.Measured, s.Shaped-before.Shaped)
	}
	before = tt.Stats()
	word.Set("two words")
	tt.Frame()
	s := tt.Stats()
	if d := s.Shaped - before.Shaped; d != 1 {
		t.Errorf("a run's new words shaped %d texts", d)
	}
	// The text, and the column and the root around it.
	if d := s.Measured - before.Measured; d > 4 {
		t.Errorf("a run's new words measured %d nodes", d)
	}
	if w := box(t, tt, "status").W; w <= r.W {
		t.Errorf("the text is %v wide with longer words in it, from %v", w, r.W)
	}
}
