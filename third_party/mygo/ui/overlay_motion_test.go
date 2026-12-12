package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// panelOf returns the root of the layer on top.
func panelOf(t *testing.T, tt *Tester) nodeID {
	t.Helper()
	if len(tt.e.layers) == 0 {
		t.Fatal("no layer shows")
	}
	return tt.e.layers[len(tt.e.layers)-1].root
}

// shows returns the opacity and the scale a node paints with.
func shows(tt *Tester, id nodeID) (float32, float32) {
	st := tt.e.paintStyle(id)
	o, ok := st.Opacity.Value()
	if !ok {
		o = 1
	}
	s := st.Pose.Scale
	if s == 0 {
		s = 1
	}
	return o, s
}

// TestOverlaysShowAtOnce: the theme's overlays show and go at once, as
// before 1.0, with nothing animating: a popover, a dialog and its
// backdrop, a select's options, a drawn menu and a tooltip. A panel the
// app gives a transition of its own still comes and goes with it.
func TestOverlaysShowAtOnce(t *testing.T) {
	pop, dlg, sel := NewSignal(false), NewSignal(false), NewSignal("A")
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Column().Style(style.Padding(20), style.Gap(8), style.Align(style.Start)).Children(func() {
			more := Button("More").Tooltip("A hint").OnClick(func() { pop.Set(true) })
			Popover(more, pop, func(panel Element) { Text("In the popover") })
			Button("Other").Tooltip("Another hint")
			Dialog(dlg, func(panel Element) { Text("In the dialog") })
			Select(sel, []string{"A", "B"}).Label("Pick")
			Box().Style(style.Width(200), style.Height(60)).Label("Area").PopoverMenu(func(m *Menu) { m.Item("Open") })
		})
	}, 400, 400)
	settled := func(what string) {
		t.Helper()
		tt.Frame()
		for _, l := range tt.e.layers {
			if o, sc := shows(tt, l.root); o != 1 || sc != 1 {
				t.Errorf("%s: a layer paints with opacity %v, scale %v", what, o, sc)
			}
			if l.panel != 0 {
				if o, sc := shows(tt, l.panel); o != 1 || sc != 1 {
					t.Errorf("%s: its panel paints with opacity %v, scale %v", what, o, sc)
				}
			}
		}
		if tt.Animating() {
			t.Errorf("%s: something animates", what)
		}
	}
	open := func(what string, do func()) {
		t.Helper()
		do()
		if len(tt.e.layers) == 0 {
			t.Fatalf("%s: nothing shows", what)
		}
		settled(what)
		tt.Key(0, KeyEscape)
		tt.Frame()
		if len(tt.e.layers) != 0 || tt.Animating() {
			t.Errorf("%s: %d layers stay as it closes, animating %v", what, len(tt.e.layers), tt.Animating())
		}
	}
	open("popover", func() { handle(func() { pop.Set(true) }) })
	open("dialog", func() { handle(func() { dlg.Set(true) }) })
	open("select", func() { tt.Click("Pick") })
	open("menu", func() { tt.RightClick("Area") })
	open("tooltip", func() { tt.Focus("More") })

	// The app's own motion.
	handle(func() {
		c.SetTooltipStyle(style.Of(Animate(&Transition{Animation: Animation{Duration: 150 * time.Millisecond}, Opacity: true}),
			style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0))))
	})
	tt.Focus("Other")
	tt.Frame()
	tt.Advance(20 * time.Millisecond)
	if o, _ := shows(tt, panelOf(t, tt)); o <= 0 || o >= 1 || !tt.Animating() {
		t.Errorf("a tip with the app's motion: opacity %v early in, animating %v", o, tt.Animating())
	}
}

// TestOverlayStyles: a drawn menu's panel takes Menu.Style, its
// submenus' too, and tooltips take SetTooltipStyle; empty Enter and
// Exit styles turn the fade off.
func TestOverlayStyles(t *testing.T) {
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Column().Style(style.Padding(20), style.Gap(8), style.Align(style.Start)).Children(func() {
			Button("Hint").Tooltip("A hint")
			Box().Style(style.Width(200), style.Height(100)).Label("Area").PopoverMenu(func(m *Menu) {
				m.Style(style.Radius(12), style.Enter(), style.Exit())
				m.Item("Open")
				m.Submenu("More", func(m *Menu) { m.Item("Inner") })
			})
		})
	}, 400, 400)
	handle(func() { c.SetTooltipStyle(style.Radius(9)) })
	tt.Focus("Hint")
	tt.Frame()
	tip := panelOf(t, tt)
	if r := tt.e.style(tip).Radius; r != 9 {
		t.Errorf("the tip's radius is %v, want 9", r)
	}
	tt.Key(0, KeyEscape)
	tt.Advance(time.Second)

	tt.RightClick("Area")
	menu := panelOf(t, tt)
	if r := tt.e.style(menu).Radius; r != 12 {
		t.Errorf("the menu's radius is %v, want 12", r)
	}
	if o, _ := shows(tt, menu); o != 1 || tt.Animating() {
		t.Errorf("a menu without Enter fades in: opacity %v", o)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyRight)
	sub := panelOf(t, tt)
	if sub == menu || tt.e.style(sub).Radius != 12 {
		t.Errorf("the submenu's radius is %v, want 12", tt.e.style(sub).Radius)
	}
}
