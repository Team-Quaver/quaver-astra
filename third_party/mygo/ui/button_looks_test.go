package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestPrimaryButtonInactiveWindow: as before 1.0, in a window drawn
// inactive, whose theme fades its accent, a primary button is drawn as a
// plain one, its border inside its padding so that it keeps its size, and
// a primary split button too; drawn active again, both are in the accent.
// A theme whose accent does not fade keeps them in it.
func TestPrimaryButtonInactiveWindow(t *testing.T) {
	var c *Context
	var split SplitButtonParts
	tt := NewTester(func() {
		c = Current()
		Column().Style(style.Padding(10), style.Gap(4), style.Align(style.Start)).Children(func() {
			PrimaryButton("Save")
			split = PrimarySplitButton("Send")
		})
	}, 300, 200)
	e := tt.e
	save := tt.find("Save")
	box := func(id nodeID) Rect { return e.windowRect(e.shownBox(id)) }
	saveAt, splitAt := box(save), box(split.Group.id)
	check := func(tag string, faded bool) {
		t.Helper()
		st := e.style(save)
		bg, bw, pad := st.Background, st.BorderWidth, st.Padding
		g, b, a := e.style(split.Group.id), e.style(split.Button.id), e.style(split.Arrow.id)
		if faded {
			if bg != style.Palette.Surface || bw != 1 || st.BorderColor != style.Palette.Border || pad.Top != 5 || pad.Left != 13 || st.TextColor.IsSet() {
				t.Errorf("%s: the button's face %v, border %v %v, padding %v, text %v; want a plain one inside its padding", tag, bg, bw, st.BorderColor, pad, st.TextColor)
			}
			if g.Background != style.Palette.Surface || g.BorderWidth != 1 || b.Padding.Top != 5 || b.Padding.Right != 14 || b.Padding.Left != 13 || a.Padding.Right != 7 || a.Padding.Left != 8 {
				t.Errorf("%s: the split's face %v, border %v, paddings %v %v", tag, g.Background, g.BorderWidth, b.Padding, a.Padding)
			}
		} else {
			if bg != style.Palette.Accent || bw != 0 || pad.Top != 6 || pad.Left != 14 || st.TextColor != style.Palette.AccentText {
				t.Errorf("%s: the button's face %v, border %v, padding %v, text %v; want the accent", tag, bg, bw, pad, st.TextColor)
			}
			if g.Background != style.Palette.Accent || g.BorderWidth != 0 || b.Padding.Top != 6 || a.Padding.Right != 8 {
				t.Errorf("%s: the split's face %v, border %v, paddings %v %v", tag, g.Background, g.BorderWidth, b.Padding, a.Padding)
			}
		}
		if box(save) != saveAt || box(split.Group.id) != splitAt {
			t.Errorf("%s: the buttons moved: %v %v, were %v %v", tag, box(save), box(split.Group.id), saveAt, splitAt)
		}
	}
	check("active", false)
	tt.SetWindowActive(false)
	check("inactive", true)
	tt.SetWindowActive(true)
	check("active again", false)

	th := *LightTheme()
	th.InactiveAccent = th.Accent
	handle(func() { c.SetTheme(&th) })
	tt.SetWindowActive(false)
	check("inactive, an accent that does not fade", false)
}

// TestSplitButtonSegments: as before 1.0, a split button's segments are
// square where they meet and rounded inside the group's border elsewhere,
// and its arrow is 10 DIPs, padded 8 on each side, in the muted text
// color (the accent's text color on a primary one).
func TestSplitButtonSegments(t *testing.T) {
	var plain, primary SplitButtonParts
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(4), style.Align(style.Start)).Children(func() {
			plain = SplitButton("Share")
			primary = PrimarySplitButton("Send")
		})
	}, 300, 200)
	e := tt.e
	for _, c := range []struct {
		p    SplitButtonParts
		r    float32
		ink  style.Color
		name string
	}{{plain, 5, style.Palette.TextMuted, "plain"}, {primary, 6, style.Palette.AccentText, "primary"}} {
		if got, want := e.style(c.p.Button.id).radii(), [4]float32{c.r, 0, 0, c.r}; got != want {
			t.Errorf("%s: the button's corners %v, want %v", c.name, got, want)
		}
		if got, want := e.style(c.p.Arrow.id).radii(), [4]float32{0, c.r, c.r, 0}; got != want {
			t.Errorf("%s: the arrow's corners %v, want %v", c.name, got, want)
		}
		a := e.style(c.p.Arrow.id)
		icon := e.n(c.p.Arrow.id).first
		r := e.windowRect(e.shownBox(icon))
		if a.Padding.Left != 8 || a.Padding.Right != 8 || r.W != 10 || r.H != 10 || e.textStyleOf(icon).color != c.ink {
			t.Errorf("%s: the arrow's padding %v, icon %v in %v", c.name, a.Padding, r, e.textStyleOf(icon).color)
		}
	}
}

// TestToolbarSplitButtons: as before 1.0, a split button in a toolbar has
// no face nor border until the pointer is over it, then a toolbar
// button's hovered face, the segment under the pointer halfway to the
// pressed face, and the line between them; its action is padded as a
// toolbar's buttons, its segments round as a button. A split button whose
// segment the app styled keeps that look under the app's style. The
// overflow button is a toolbar's button too, 10 by 6 around its 12 DIP
// chevrons.
func TestToolbarSplitButtons(t *testing.T) {
	var plain, styled SplitButtonParts
	var tb Element
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			tb = Toolbar(func() {
				plain = SplitButton("New")
				styled = SplitButton("Styled")
				styled.Button.Style(style.TextColor(style.Palette.Danger), style.PaddingX(20))
				for _, l := range []string{"Open", "Wide one", "Wider two", "Widest three"} {
					Button(l)
				}
			}).Style(style.Width(330))
		})
	}, 400, 200)
	e := tt.e
	for _, p := range []SplitButtonParts{plain, styled} {
		g := e.style(p.Group.id)
		if g.Background.IsSet() && g.Background != style.Transparent || g.BorderWidth != 0 {
			t.Errorf("at rest: the group's face %v, border %v", g.Background, g.BorderWidth)
		}
		b, a := e.style(p.Button.id), e.style(p.Arrow.id)
		if b.radii() != [4]float32{6, 0, 0, 6} || a.radii() != [4]float32{0, 6, 6, 0} || a.Padding.Left != 8 || a.Padding.Right != 8 {
			t.Errorf("the segments' corners %v %v, the arrow's padding %v", b.radii(), a.radii(), a.Padding)
		}
		line := e.n(p.Button.id).next
		if bg := e.style(line).Background; bg.IsSet() && bg != style.Transparent {
			t.Errorf("at rest the line shows %v", bg)
		}
		r := e.windowRect(e.shownBox(p.Button.id))
		tt.MoveTo(Point{r.X + r.W/2, r.Y + r.H/2})
		if bg := e.style(p.Group.id).Background; bg != style.Palette.SurfaceHover {
			t.Errorf("hovered: the group's face %v", bg)
		}
		if bg := e.style(p.Button.id).Background; bg != style.Palette.SurfacePressed.Alpha(0.5) {
			t.Errorf("hovered: the segment's face %v", bg)
		}
		if bg := e.style(line).Background; bg != style.Palette.Border {
			t.Errorf("hovered: the line shows %v", bg)
		}
		tt.MoveTo(Point{399, 199})
	}
	if p := e.style(plain.Button.id).Padding; p.Left != 10 || p.Right != 10 || p.Top != 6 {
		t.Errorf("the action's padding %v, want a toolbar button's", p)
	}
	if st := e.style(styled.Button.id); st.Padding.Left != 20 || st.TextColor != style.Palette.Danger {
		t.Errorf("the app's style of the action: padding %v, text %v", st.Padding, st.TextColor)
	}
	more := e.n(tb.id).last
	if e.n(more).flags&flagHidden != 0 {
		t.Fatal("the toolbar overflows, but its overflow button is hidden")
	}
	st := e.style(more)
	r := e.windowRect(e.shownBox(more))
	if st.BorderWidth != 0 || st.Background.IsSet() && st.Background != style.Transparent || st.Padding.Left != 10 || st.Padding.Top != 6 || r.W != 32 || r.H != 24 {
		t.Errorf("the overflow button: face %v, border %v, padding %v, box %v; want 32 by 24", st.Background, st.BorderWidth, st.Padding, r)
	}
}
