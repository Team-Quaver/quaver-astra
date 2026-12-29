package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// morphLayout lays s out in the tester's text system.
func morphLayout(tt *Tester, s string, size float32) *text.Layout {
	return tt.e.text.Layout(text.Params{Text: s, Style: text.Style{Size: size}})
}

func TestMorphPairsCharacters(t *testing.T) {
	tt := NewTester(func() {}, 100, 100)
	none := func(int) style.Color { return style.Color{} }
	for _, c := range []struct {
		from, to string
		paired   int
	}{
		{"listen", "silent", 6},
		{"abc", "abd", 2},
		{"Daily", "Daily deals", 5},
		{"", "new", 0},
		{"same", "same", 4},
		// Right to left, the glyphs from the left: clusters descend.
		{"שלום", "שלום", 4},
		{"abc שלום", "שלום", 4},
	} {
		var pr morphPairs
		pr.from = glyphsOf(morphLayout(tt, c.from, 13), 0, 0, none, nil)
		pr.pair(morphLayout(tt, c.to, 13))
		n := 0
		for j, i := range pr.pairs {
			if i < 0 {
				continue
			}
			n++
			a, b := pr.from[i].runes, pr.curC[j]
			if string(a) != string(pr.cur.Runes[b.at:b.at+b.n]) {
				t.Errorf("%q to %q pairs %q with %q", c.from, c.to, string(a), string(pr.cur.Runes[b.at:b.at+b.n]))
			}
		}
		if n != c.paired {
			t.Errorf("%q to %q pairs %d characters, not %d", c.from, c.to, n, c.paired)
		}
	}
}

// glyphsPainted returns how many glyphs the last frame painted.
func glyphsPainted(tt *Tester) int {
	n, _ := paintedGlyphs(tt)
	return n
}

func TestMorphMovesCharacters(t *testing.T) {
	s := NewSignal("ab")
	tt := NewTester(func() {
		Text(s).ContentTransition(ContentTransition{Morph: true, Animation: lin100})
	}, 200, 100)
	before := tt.Stats()
	s.Set("ba")
	tt.Advance(34 * time.Millisecond)
	// The two move, neither fading: two glyphs, not four.
	if n := glyphsPainted(tt); n != 2 {
		t.Errorf("halfway from ab to ba, %d glyphs paint", n)
	}
	settle(tt)
	// It ran the text's binding, shaped the new text once, and laid out
	// only for it.
	if d := diff(tt.Stats(), before); d.Bindings != 1 || d.Shaped != 1 {
		t.Errorf("the morph ran %d bindings and shaped %d texts", d.Bindings, d.Shaped)
	}
	s.Set("abc")
	settle(tt)
	s.Set("abd")
	tt.Advance(34 * time.Millisecond)
	// a and b move, c fades out as d fades in.
	if n := glyphsPainted(tt); n != 4 {
		t.Errorf("halfway from abc to abd, %d glyphs paint", n)
	}
	settle(tt)
	if cm := tt.e.ext[tt.find("abd")].more.content.(*contentMotion); cm.morphing || morphOf(cm).cur != nil || len(morphOf(cm).from) != 0 {
		t.Error("at rest, the text keeps what it morphed from")
	}
	sc := tt.scene()
	for _, g := range sc.Glyphs {
		if sc.GlyphTransform(&g).Set {
			t.Fatal("at rest, a glyph is transformed")
		}
	}
}

// shownGlyph is where a glyph shows, how large and in what color.
type shownGlyph struct {
	x, y, w float32
	c       scene.Color
}

// shown returns where the glyphs of the last frame show, from left to
// right.
func shown(tt *Tester) []shownGlyph {
	s := tt.scene()
	var out []shownGlyph
	for _, op := range s.Ops {
		if op.Kind != scene.OpGlyphs {
			continue
		}
		for _, g := range s.Glyphs[op.Start:op.End] {
			if g.Color.A < 8 {
				continue // all but unseen, coming or going
			}
			x, y, w := g.X+g.W/2, g.Y+g.H/2, g.W
			if m := s.GlyphTransform(&g); m.Set {
				x, y, w = m.A*x+m.X, m.D*y+m.Y, m.A*w
			}
			if m := op.Transform; m.Set {
				x, y, w = m.A*x+m.X, m.D*y+m.Y, m.A*w
			}
			out = append(out, shownGlyph{x, y, w, g.Color})
		}
	}
	slices.SortFunc(out, func(a, b shownGlyph) int { return cmpFloat(a.x - b.x) })
	return out
}

// showsAlike checks that the glyphs of after show as those of before:
// where they were, as large, as opaque, in their colors, within what a
// frame moves them.
func showsAlike(t *testing.T, when string, was, is []shownGlyph) {
	t.Helper()
	if len(is) != len(was) {
		t.Fatalf("%s, %d glyphs paint, not %d", when, len(is), len(was))
	}
	d := func(a, b uint8) uint8 { return max(a, b) - min(a, b) }
	for i := range is {
		a, b := was[i], is[i]
		if !within(a.x, b.x, 2) || !within(a.y, b.y, 2) || !within(a.w, b.w, 2.5) ||
			d(a.c.A, b.c.A) > 16 || d(a.c.R, b.c.R) > 16 || d(a.c.B, b.c.B) > 16 {
			t.Errorf("%s, glyph %d shows as %+v, not as %+v", when, i, b, a)
		}
	}
}

func within(a, b, eps float32) bool { return a-b <= eps && b-a <= eps }

// slow morphs over two seconds, which a frame moves little.
var slow = ContentTransition{Morph: true, Animation: Animation{Duration: 2 * time.Second, Ease: Linear}}

func TestMorphReversesWhereItIs(t *testing.T) {
	big := NewSignal(false)
	tt := NewTester(func() {
		Text(func() string {
			if big.Get() {
				return "Daily deals"
			}
			return "Daily"
		}).Style(style.Dynamic(func() style.Attr {
			if big.Get() {
				return style.Of(style.FontSize(24), style.TextColor(style.RGB(0, 0, 255)))
			}
			return style.Of(style.FontSize(12), style.TextColor(style.RGB(255, 0, 0)))
		})).ContentTransition(slow)
	}, 400, 300)
	big.Set(true)
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	was := shown(tt)
	// Back before it got there: it shows as it did, its characters where
	// they were, as large, as opaque, in their colors, and goes back.
	big.Set(false)
	tt.Frame()
	showsAlike(t, "back", was, shown(tt))
	settle(tt)
	if cm := tt.e.ext[tt.find("Daily")].more.content.(*contentMotion); cm.morphing {
		t.Error("once back, the title still morphs")
	}
	if n := glyphsPainted(tt); n != 5 {
		t.Errorf("once back, %d glyphs paint", n)
	}
}

func TestMorphTakesOverWhereItIs(t *testing.T) {
	view := NewSignal(0)
	words := [...]string{"Daily", "Daily deals", "Daily news"}
	looks := [...]style.Attr{style.Of(style.FontSize(12), style.TextColor(style.RGB(255, 0, 0))), style.Of(style.FontSize(24), style.TextColor(style.RGB(0, 0, 255))),
		style.Of(style.FontSize(16), style.TextColor(style.RGB(0, 160, 0)))}
	tt := NewTester(func() {
		Text(func() string { return words[view.Get()] }).Style(style.Dynamic(func() style.Attr { return looks[view.Get()] })).ContentTransition(slow)
	}, 400, 300)
	view.Set(1)
	tt.Frame()
	tt.Advance(800 * time.Millisecond)
	was := shown(tt)
	// Another before it got there.
	view.Set(2)
	tt.Frame()
	showsAlike(t, "taken over", was, shown(tt))
	settle(tt)
	if cm := tt.e.ext[tt.find("Daily news")].more.content.(*contentMotion); cm.morphing {
		t.Error("once there, the title still morphs")
	}
	if n := glyphsPainted(tt); n != 9 {
		t.Errorf("once there, %d glyphs paint", n)
	}
}

func TestMorphRichText(t *testing.T) {
	red, blue, green := style.RGB(255, 0, 0), style.RGB(0, 0, 255), style.RGB(0, 160, 0)
	spans := NewSignalFunc([]Span{{Text: "Daily", Style: style.TextColor(red)}, {Text: " deals", Style: style.Of(style.TextColor(blue), style.Underline(true))}}, func(a, b []Span) bool { return false })
	tt := NewTester(func() {
		Spans(spans).ContentTransition(ContentTransition{Morph: true, Animation: lin100})
	}, 300, 100)
	spans.Set([]Span{{Text: "Daily", Style: style.TextColor(red)}, {Text: " news", Style: style.TextColor(green)}})
	tt.Advance(34 * time.Millisecond)
	// Halfway, "d", "a" and "l" of "deals" fade out, blue; "Daily" moves,
	// red; "n" and "w" fade in, green; "e" and "s" go from blue to green.
	s := tt.scene()
	var gs []scene.Glyph
	for _, op := range s.Ops {
		if op.Kind == scene.OpGlyphs {
			gs = append(gs, s.Glyphs[op.Start:op.End]...)
		}
	}
	if len(gs) != 12 {
		t.Fatalf("halfway, %d glyphs paint", len(gs))
	}
	d := func(a, b uint8) uint8 { return max(a, b) - min(a, b) }
	for i, want := range []struct {
		r, g, b, a uint8
	}{{0, 0, 255, 128}, {0, 0, 255, 128}, {0, 0, 255, 128}, {255, 0, 0, 255}, {255, 0, 0, 255}, {255, 0, 0, 255}, {255, 0, 0, 255}, {255, 0, 0, 255},
		{0, 160, 0, 128}, {0, 80, 128, 255}, {0, 160, 0, 128}, {0, 80, 128, 255}} {
		c := gs[i].Color
		if d(c.R, want.r) > 16 || d(c.G, want.g) > 16 || d(c.B, want.b) > 16 || d(c.A, want.a) > 16 {
			t.Errorf("halfway, glyph %d is %+v, not %+v", i, c, want)
		}
	}
	// The underline of " deals" fades out.
	lines := 0
	for _, op := range s.Ops {
		if op.Kind == scene.OpFill && (op.Opacity > 0.3 && op.Opacity < 0.7 || op.Color.A > 77 && op.Color.A < 178) {
			lines++
		}
	}
	if lines == 0 {
		t.Error("halfway, no line fades")
	}
	settle(tt)
	if n := glyphsPainted(tt); n != 9 {
		t.Errorf("once over, %d glyphs paint", n)
	}
}

type title struct{}

func TestMorphFromMatch(t *testing.T) {
	detail := NewSignal(false)
	tr := &Transition{Animation: lin100, Match: title{}, Fly: true}
	morph := ContentTransition{Morph: true, Animation: lin100}
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() {
				Text("Daily deals").Style(style.Position(style.Absolute), style.Left(100), style.Top(100), style.FontSize(24), Animate(tr)).
					ContentTransition(morph)
			}, func() {
				Text("Daily").Style(style.Position(style.Absolute), style.Left(10), style.Top(10), style.FontSize(12), Animate(tr)).
					ContentTransition(morph)
			})
		})
	}, 400, 300)
	was := shown(tt)
	detail.Set(true)
	tt.Frame()
	big := tt.find("Daily deals")
	cm := tt.e.ext[big].more.content.(*contentMotion)
	if !cm.morphing || len(morphOf(cm).from) != 5 {
		t.Fatalf("the title morphs from %d glyphs", len(morphOf(cm).from))
	}
	// Its characters show where the small title's were, its own opaque:
	// it does not fade in over them.
	showsAlike(t, "at first", was, shown(tt))
	if o, ok := tt.e.paintStyle(big).Opacity.Value(); ok && o < 1 {
		t.Errorf("the morphing title fades in from %v", o)
	}
	tt.Advance(34 * time.Millisecond)
	// "Daily" moves and grows; " deals" fades in, its space drawing
	// nothing.
	if n := glyphsPainted(tt); n != 10 {
		t.Errorf("on its way, %d glyphs paint", n)
	}
	settle(tt)
	if cm.morphing {
		t.Error("once over, the title still morphs")
	}
	for _, g := range shown(tt) {
		if g.x < 100 || g.y < 100 {
			t.Fatalf("once over, a glyph shows at %v, %v", g.x, g.y)
		}
	}
}

// A text without a Morph, with a Match, does not morph from the other's.
func TestMatchWithoutMorphFades(t *testing.T) {
	detail := NewSignal(false)
	tr := &Transition{Animation: lin100, Match: title{}, Fly: true}
	tt := NewTester(func() {
		Show(detail, func() {
			Text("Daily deals").Style(Animate(tr))
		}, func() {
			Text("Daily").Style(Animate(tr)).ContentTransition(ContentTransition{Morph: true})
		})
	}, 400, 300)
	detail.Set(true)
	tt.Frame()
	big := tt.find("Daily deals")
	if x := tt.e.ext[big]; x.more.content != nil {
		t.Fatal("the title took a content transition")
	}
	if o, ok := tt.e.paintStyle(big).Opacity.Value(); !ok || o > 0.5 {
		t.Errorf("flying, the title does not fade in: %v", o)
	}
}

// A text morphing as it leaves, with an Exit, morphs on as it goes.
func TestMorphLeavingMorphsOn(t *testing.T) {
	s, open := NewSignal("Ocean"), NewSignal(true)
	tt := NewTester(func() {
		Show(open, func() {
			Text(s).Style(Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}), style.Exit(style.Opacity(0))).
				ContentTransition(ContentTransition{Morph: true, Animation: lin100})
		})
	}, 400, 300)
	s.Set("Ocean at dusk")
	tt.Advance(34 * time.Millisecond)
	id := tt.find("Ocean at dusk")
	open.Set(false)
	tt.Frame()
	if cm := tt.e.ext[id].more.content.(*contentMotion); !cm.morphing {
		t.Fatal("leaving, the title no longer morphs")
	}
	if _, faded := paintedGlyphs(tt); faded == 0 {
		t.Error("leaving, nothing of the title fades")
	}
	settle(tt)
	if n := glyphsPainted(tt); n != 0 {
		t.Errorf("gone, %d glyphs paint", n)
	}
}

// With less motion, a morph fades.
func TestMorphFadesWithLessMotion(t *testing.T) {
	s := NewSignal("ab")
	tt := NewTester(func() {
		Text(s).ContentTransition(ContentTransition{Morph: true, Animation: lin100})
	}, 200, 100)
	tt.SetReduceMotion(true)
	s.Set("ba")
	tt.Advance(34 * time.Millisecond)
	if all, faded := paintedGlyphs(tt); all != 4 || faded != 4 {
		t.Errorf("with less motion, %d glyphs, %d faded", all, faded)
	}
}

// A RichText morphs from the words it showed as a run's words change.
func TestMorphComposedRichText(t *testing.T) {
	word := NewSignal("deals")
	tt := NewTester(func() {
		RichText(func() {
			Text("Daily ")
			Text(word).Style(style.TextColor(style.RGB(0, 0, 255)))
		}).ContentTransition(ContentTransition{Morph: true, Animation: lin100})
	}, 300, 100)
	word.Set("news")
	tt.Advance(34 * time.Millisecond)
	s := tt.scene()
	n := 0
	for _, op := range s.Ops {
		if op.Kind == scene.OpGlyphs {
			n += int(op.End - op.Start)
		}
	}
	// Halfway, the glyphs of both: "Daily " moving, "deals" fading out
	// where "news" does not keep them, "news" fading in.
	if n <= len("Daily news")-1 {
		t.Errorf("halfway, %d glyphs paint: no morph", n)
	}
	tt.Advance(time.Second)
	if got := tt.Texts(); len(got) != 1 || got[0] != "Daily news" {
		t.Errorf("texts %q once there", got)
	}
}
