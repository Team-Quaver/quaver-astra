package ui

import (
	"math"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
	sty "github.com/egoist/mygo/style"
)

// fillsOf returns the rectangles the last frame filled with c.
func fillsOf(tt *Tester, c sty.Color) []scene.Rect {
	var out []scene.Rect
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpFill && op.Color == sceneColor(c) {
			out = append(out, op.Rect)
		}
	}
	return out
}

// glyphXs returns the left edges of the glyphs the last frame painted.
func glyphXs(tt *Tester) []float32 {
	var xs []float32
	s := tt.scene()
	for _, op := range s.Ops {
		if op.Kind == scene.OpGlyphs {
			for _, g := range s.Glyphs[op.Start:op.End] {
				xs = append(xs, g.X)
			}
		}
	}
	return xs
}

// rtlTester is a Tester whose window is laid out right to left.
func rtlTester(view func(), w, h float32) *Tester {
	tt := NewTester(view, w, h)
	tt.SetDirection(RightToLeft)
	return tt
}

// boxNamed returns where the element labeled or showing s is, failing the test
// without one.
func boxNamed(t *testing.T, tt *Tester, s string) Rect {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no element named %q", s)
	}
	return r
}

// TestRTLParagraphs reads paragraphs without a strong character right to
// left in an element laid out so, and the others by their first strong
// character whatever the element.
func TestRTLParagraphs(t *testing.T) {
	for _, tc := range []struct {
		text string
		rtl  bool // the element's direction
		want bool // the paragraph's
	}{
		{"123", false, false},
		{"123", true, true},
		{"", true, true},
		{"Hello", true, false},
		{"שלום", false, true},
		{"(1) مرحبا", false, true},
	} {
		l := text.Shared().Layout(text.Params{Text: tc.text, RTL: tc.rtl})
		if got := l.Lines[0].RTL; got != tc.want {
			t.Errorf("%q in an element laid out right to left %v reads right to left %v, want %v", tc.text, tc.rtl, got, tc.want)
		}
	}
}

// TestRTLTextAlign starts the lines of an element laid out right to left
// at its right, whatever they read, and its End at the left; left to
// right, a paragraph reading right to left starts at the right, as before.
func TestRTLTextAlign(t *testing.T) {
	align, s := NewSignal(sty.Start), NewSignal("Hello")
	view := func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			Text(s).Style(sty.Dynamic(func() sty.Attr { return sty.TextAlign(align.Get()) }))
		})
	}
	tt := rtlTester(view, 300, 100)
	if lo := slices.Min(glyphXs(tt)); lo < 200 {
		t.Errorf("right to left, English starts at %v, want at the right", lo)
	}
	align.Set(sty.End)
	tt.Frame()
	if hi := slices.Max(glyphXs(tt)); hi > 100 {
		t.Errorf("right to left, English aligned at the end reaches %v, want at the left", hi)
	}
	align.Set(sty.Start)
	s.Set("שלום")
	ltr := NewTester(view, 300, 100)
	if lo := slices.Min(glyphXs(ltr)); lo < 200 {
		t.Errorf("left to right, Hebrew starts at %v, want at the right as it reads", lo)
	}
	// Custom widgets shaping text in the element's direction align so too.
	l := ShapeRichTextWith([]Span{{Text: "Hi"}}, sty.Attr{}, TextShape{Width: 300, RTL: true})
	if x, _, _ := l.CaretAt(text.CaretPosition{}); x < 250 {
		t.Errorf("shaped right to left, the text starts at %v, want at the right", x)
	}
}

// TestRTLToggles mirrors a switch, whose knob is on the left when on, and
// puts a check box after its label's right.
func TestRTLToggles(t *testing.T) {
	on, checked := NewSignal(true), NewSignal(false)
	view := func() {
		Column().Style(sty.Padding(10)).Children(func() {
			Switch(on, "Wi-Fi")
			Checkbox(checked, "Remember me")
		})
	}
	// The switch's track, without its label.
	track := func(tt *Tester) Rect {
		t.Helper()
		sw := tt.find("Wi-Fi")
		for c := tt.e.firstKid(sw); c != 0; c = tt.e.nextKid(c, sw) {
			if tt.e.n(c).kind != kindText {
				return tt.e.absRect(c)
			}
		}
		t.Fatal("no track")
		return Rect{}
	}
	knob := func(tt *Tester) scene.Rect {
		t.Helper()
		// The white disc inside the switch's track.
		s := track(tt)
		for _, k := range fillsOf(tt, sty.RGB(255, 255, 255)) {
			if k.X >= s.X && k.X+k.W <= s.X+s.W && k.Y >= s.Y && k.Y+k.H <= s.Y+s.H && k.W < s.W/2+1 {
				return k
			}
		}
		t.Fatal("no knob")
		return scene.Rect{}
	}
	ltr := NewTester(view, 300, 100)
	if k, s := knob(ltr), track(ltr); k.X < s.X+s.W/2-1 {
		t.Errorf("on, left to right, the knob is at %v of a switch over %v+%v, want on the right", k.X, s.X, s.W)
	}
	rtl := rtlTester(view, 300, 100)
	rest(rtl)
	if k, s := knob(rtl), track(rtl); k.X > s.X+s.W/2-1 {
		t.Errorf("on, right to left, the knob is at %v of a switch over %v+%v, want on the left", k.X, s.X, s.W)
	}
	if s := track(rtl); s.X+s.W != 290 {
		t.Errorf("right to left, the switch ends at %v, want 290", s.X+s.W)
	}
	if label := textBox(rtl, "Remember me"); label.X+label.W > 290-16 {
		t.Errorf("right to left, the check box's label ends at %v, want left of its box", label.X+label.W)
	}
}

// TestRTLSlider puts a slider's lo at the right: the fill goes from
// there, a press near the right sets a low value, and Left raises it.
func TestRTLSlider(t *testing.T) {
	v := NewSignal(25.0)
	tt := rtlTester(func() {
		Column().Style(sty.Padding(0, 20)).Children(func() {
			Slider(v, 0, 100).Label("Volume").Style(sty.Width(220))
		})
	}, 260, 80)
	track := boxNamed(t, tt, "Volume")
	fills := fillsOf(tt, tt.e.theme.Accent)
	if len(fills) == 0 {
		t.Fatal("no fill")
	}
	if f := fills[0]; f.X+f.W < track.X+track.W-1 || f.X < track.X+track.W/2 {
		t.Errorf("at a quarter, the fill covers %v+%v of a track over %v+%v, want its right quarter", f.X, f.W, track.X, track.W)
	}
	tt.Click("Volume") // the middle
	if v.Peek() != 50 {
		t.Fatalf("a click in the middle set %v, want 50", v.Peek())
	}
	// The arrows step by a twentieth of the range.
	tt.Key(0, KeyLeft)
	if v.Peek() != 55 {
		t.Errorf("Left right to left set %v, want 55", v.Peek())
	}
	tt.Key(0, KeyRight)
	tt.Key(0, KeyRight)
	if v.Peek() != 45 {
		t.Errorf("Right twice set %v, want 45", v.Peek())
	}
	p := Point{track.X + track.W - 4, track.Y + track.H/2}
	tt.Press(p, 0)
	tt.Release(p)
	if v.Peek() != 0 {
		t.Errorf("a press at the right set %v, want 0", v.Peek())
	}
}

// TestRTLProgress fills progress bars and meters from the right, and a
// reversed progress bar from the left.
func TestRTLProgress(t *testing.T) {
	reverse := NewSignal(false)
	tt := rtlTester(func() {
		Column().Style(sty.Gap(10)).Children(func() {
			ProgressBar(0.25).Style(sty.Dynamic(func() sty.Attr { return sty.Of(sty.Width(200), sty.Reverse(reverse.Get())) }))
			Meter(0.25, 0, 1, nil).Style(sty.Width(200))
		})
	}, 200, 100)
	th := tt.e.theme
	for _, f := range [][]scene.Rect{fillsOf(tt, th.Accent), fillsOf(tt, th.Success)} {
		if len(f) != 1 || f[0].X != 150 || f[0].W != 50 {
			t.Errorf("right to left, a quarter fills %v, want 150+50", f)
		}
	}
	reverse.Set(true)
	tt.Frame()
	if f := fillsOf(tt, th.Accent); len(f) != 1 || f[0].X != 0 {
		t.Errorf("reversed right to left, a quarter fills %v, want from 0", f)
	}
}

// TestRTLArrows moves along rows with the arrows the way they point: tabs,
// ratings, steppers and toolbars go to their next with Left right to
// left.
func TestRTLArrows(t *testing.T) {
	tab, stars, step := NewSignal(0), NewSignal(2), NewSignal(5.0)
	tt := rtlTester(func() {
		Column().Style(sty.Gap(10)).Children(func() {
			Tabs(tab, "One", "Two", "Three")
			Rating(stars, 5).Label("Stars")
			Stepper(step, 0, 10, 1).Label("Step")
			Toolbar(func() {
				Button("Cut")
				Button("Copy")
			}).Label("Edit")
		})
	}, 400, 300)
	one, two := boxNamed(t, tt, "One"), boxNamed(t, tt, "Two")
	if two.X >= one.X {
		t.Errorf("right to left, the second tab is at %v, right of the first at %v", two.X, one.X)
	}
	tt.Click("One")
	tt.Key(0, KeyLeft)
	if tab.Peek() != 1 {
		t.Errorf("Left chose tab %d, want 1", tab.Peek())
	}
	tt.Key(0, KeyRight)
	if tab.Peek() != 0 {
		t.Errorf("Right chose tab %d, want 0", tab.Peek())
	}
	tt.Key(0, KeyTab)
	tt.Key(0, KeyLeft)
	if stars.Peek() != 3 {
		t.Errorf("Left set %d stars, want 3", stars.Peek())
	}
	tt.Key(0, KeyTab)
	tt.Key(0, KeyLeft)
	if step.Peek() != 6 {
		t.Errorf("Left stepped to %v, want 6", step.Peek())
	}
	tt.Focus("Cut")
	tt.Key(0, KeyLeft)
	if !tt.Focused("Copy") {
		t.Errorf("Left in the toolbar did not go to Copy")
	}
	if cut, copy := boxNamed(t, tt, "Cut"), boxNamed(t, tt, "Copy"); copy.X >= cut.X {
		t.Errorf("right to left, Copy is at %v, right of Cut at %v", copy.X, cut.X)
	}
}

// TestRTLTree opens an item of a tree with Left right to left and closes
// it with Right, its children indented from the right.
func TestRTLTree(t *testing.T) {
	type item struct {
		name string
		kids []*item
	}
	root := &item{name: "Folder", kids: []*item{{name: "File"}}}
	tt := rtlTester(func() {
		Tree([]*item{root}, func(n *item) string { return n.name }, func(n *item) []*item { return n.kids },
			func(n *item, r TreeRow) { Text(n.name) }).Select(NewSignal("")).Label("Files").Style(sty.Width(200), sty.Height(200))
	}, 200, 200)
	tt.Click("Folder")
	tt.Key(0, KeyLeft)
	if !tt.HasExactText("File") {
		t.Fatal("Left did not open the item")
	}
	folder, file := textBox(tt, "Folder"), textBox(tt, "File")
	if file.X+file.W >= folder.X+folder.W {
		t.Errorf("right to left, the child ends at %v, not indented left of its parent ending at %v", file.X+file.W, folder.X+folder.W)
	}
	tt.Key(0, KeyRight)
	if tt.HasExactText("File") {
		t.Error("Right did not close the item")
	}
}

// TestRTLPopups opens popovers and menus at the start of what opens them:
// the right right to left.
func TestRTLPopups(t *testing.T) {
	open := NewSignal(true)
	tt := rtlTester(func() {
		Column().Style(sty.Padding(20), sty.Align(sty.Start)).Children(func() {
			b := Button("Anchor").Label("Anchor button")
			Popover(b, open, func(Element) { Text("Panel content").Style(sty.Width(200)) })
			MenuButton("Sort", func(m *Menu) { m.Item("Name") }).Label("Sort button")
		})
	}, 400, 300)
	rest(tt)
	anchor := boxNamed(t, tt, "Anchor button")
	panel := boxNamed(t, tt, "Panel content")
	if anchor.X+anchor.W != 380 || abs32(panel.X+panel.W-(anchor.X+anchor.W)) > 6 {
		t.Errorf("right to left, the panel ends at %v, the anchor at %v: want them lined up at the right", panel.X+panel.W, anchor.X+anchor.W)
	}
	open.Set(false)
	rest(tt)
	sort := boxNamed(t, tt, "Sort button")
	tt.SetSystemMenus(true)
	tt.Click("Sort button")
	if tt.h.menu == nil || !tt.h.menu.RightToLeft {
		t.Fatalf("right to left, the menu %v is not right to left", tt.h.menu)
	}
	if x := tt.h.menuAt.X; x < sort.X+sort.W-12 {
		t.Errorf("right to left, the menu shows at %v, want at the button's right", x)
	}
}

// TestRTLScrollBars puts the vertical scroll bar on the left right to
// left, and the horizontal thumb at the right at the start.
func TestRTLScrollBars(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		tt, sc := scrollerTester(ScrollbarStyle{}, nil)
		if rtl {
			tt.SetDirection(RightToLeft)
		}
		tt.MoveTo(Point{50, 50})
		box := tt.e.absRect(sc.node())
		g := tt.e.barGeometry(sc.node(), box)
		if !rtl {
			if g.v.X < box.X+box.W-12 || g.h.X > box.X+2 {
				t.Errorf("left to right, the thumbs are at %v and %v", g.v, g.h)
			}
			continue
		}
		if g.v.X > box.X+10 {
			t.Errorf("right to left, the vertical thumb is at %v, want at the left", g.v.X)
		}
		if g.h.X+g.h.W < box.X+box.W-2 {
			t.Errorf("right to left at the start, the horizontal thumb ends at %v, want at the right", g.h.X+g.h.W)
		}
		if g.hTrack.X < g.v.X+g.v.W {
			t.Errorf("right to left, the horizontal track starts at %v, under the vertical bar ending at %v", g.hTrack.X, g.v.X+g.v.W)
		}
	}
}

// TestRTLTextInput starts the text of a single-line input at the right
// right to left, whatever it reads, its placeholder and its caret too.
func TestRTLTextInput(t *testing.T) {
	value := NewSignal("")
	tt := rtlTester(func() {
		Column().Children(func() {
			TextInput(value).Placeholder("Name").Label("Name field").Style(sty.Width(200))
		})
	}, 200, 100)
	field := boxNamed(t, tt, "Name field")
	tt.Click("Name field")
	if caret := tt.TextInputState().Caret; float32(caret.X) < field.X+field.W-20 {
		t.Errorf("right to left, an empty input's caret is at %v, want at the right of %v+%v", caret.X, field.X, field.W)
	}
	if xs := glyphXs(tt); len(xs) == 0 || slices.Min(xs) < 100 {
		t.Errorf("right to left, the placeholder's glyphs start at %v, want at the right", xs)
	}
	tt.Type("Hello")
	if xs := glyphXs(tt); len(xs) == 0 || slices.Min(xs) < 100 {
		t.Errorf("right to left, a short English text starts at %v, want at the right", xs)
	}
}

// TestRTLWordArrows moves by words the way the arrows point in a
// right-to-left paragraph, as AppKit does.
func TestRTLWordArrows(t *testing.T) {
	value := NewSignal("שלום עולם")
	tt := NewTester(func() {
		TextInput(value).Label("Field").Style(sty.Width(300))
	}, 300, 100)
	tt.Click("Field")
	ed := editOfFocus(tt)
	tt.Key(0, KeyHome)
	word := Ctrl
	if runtime.GOOS == "darwin" {
		word = Alt
	}
	tt.Key(word, KeyLeft)
	if ed.caret == 0 {
		t.Errorf("the word arrow pointing left stayed at the start of a right-to-left paragraph")
	}
}

// TestRTLAccessibility gives assistive technology the frames the elements
// show at, which right to left are mirrored, as the coordinate system is
// not, and has its increments raise a slider whose Left does.
func TestRTLAccessibility(t *testing.T) {
	v := NewSignal(30.0)
	tt := rtlTester(func() {
		Column().Style(sty.Padding(10), sty.Gap(10), sty.Align(sty.Start)).Children(func() {
			Row().Style(sty.Gap(8)).Children(func() {
				Button("OK")
				Button("Cancel")
			})
			Slider(v, 0, 100).Label("Volume").Style(sty.Width(200))
			Box().Style(sty.Width(100), sty.Height(30), sty.Overflow(sty.ScrollX)).Children(func() {
				Button("Wide").Style(sty.Width(250), sty.NoShrink(true))
			})
		})
	}, 400, 300)
	tree := accessOn(tt)
	for _, label := range []string{"OK", "Cancel"} {
		n := accessNode(t, tree, RoleButton, label)
		r := boxNamed(t, tt, label)
		if b := n.Bounds; float32(b.X) > r.X || float32(b.X+b.W) < r.X+r.W {
			t.Errorf("%s: assistive technology sees %+v, the frame shows it over %+v", label, b, r)
		}
	}
	ok, cancel := accessNode(t, tree, RoleButton, "OK"), accessNode(t, tree, RoleButton, "Cancel")
	if ok.Bounds.X+ok.Bounds.W != 390 || cancel.Bounds.X >= ok.Bounds.X {
		t.Errorf("right to left, OK is at %+v and Cancel at %+v", ok.Bounds, cancel.Bounds)
	}
	// The wide button, scrolled to its start at the right, ends at the
	// container's right.
	if wide := accessNode(t, tree, RoleButton, "Wide"); wide.Bounds.X+wide.Bounds.W != 390 {
		t.Errorf("right to left, the scrolled button is at %+v, want ending at 390", wide.Bounds)
	}
	slider := accessNode(t, tree, RoleSlider, "Volume")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: slider.ID, Action: platform.AccessIncrement})
	if v.Peek() <= 30 {
		t.Errorf("right to left, incrementing set %v", v.Peek())
	}
}

// TestRTLColorPicker keeps the square of a color picker left to right:
// assistive technology's increment raises the saturation it reads out,
// as its Right does, not the brightness of its Up.
func TestRTLColorPicker(t *testing.T) {
	color := NewSignal(hsva{200, 0.5, 0.5, 1}.color())
	tt := rtlTester(func() { ColorPicker(color) }, 400, 500)
	sq := accessNode(t, accessOn(tt), RoleSlider, "Saturation and brightness")
	was := toHSVA(color.Peek())
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: sq.ID, Action: platform.AccessIncrement})
	if h := toHSVA(color.Peek()); h.s <= was.s || math.Abs(h.v-was.v) > 0.005 {
		t.Errorf("right to left, incrementing set saturation %.3f and brightness %.3f, from %.3f and %.3f", h.s, h.v, was.s, was.v)
	}
	if now := accessNode(t, accessOn(tt), RoleSlider, "Saturation and brightness").Now; now != sq.Now+1 {
		t.Errorf("right to left, incrementing read %v then %v", sq.Now, now)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: sq.ID, Action: platform.AccessSetValue, Text: "80"})
	if h := toHSVA(color.Peek()); math.Abs(h.s-0.8) > 0.005 || math.Abs(h.v-was.v) > 0.005 {
		t.Errorf("setting saturation: saturation %.3f and brightness %.3f", h.s, h.v)
	}
}
