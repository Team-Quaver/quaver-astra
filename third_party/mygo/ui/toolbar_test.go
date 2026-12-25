package ui

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestToolbarEndsAtLastControl: the toolbar's overflow button is hidden
// while every control fits, and does not widen the toolbar.
func TestToolbarEndsAtLastControl(t *testing.T) {
	tt := NewTester(func() {
		Row().Style(style.Width(400)).Children(func() {
			Text("Changes")
			Spacer()
			Toolbar(func() {
				Button("One")
				Button("Two").Label("Last")
			}).Style(style.Padding(0)).Label("Tools")
		})
	}, 400, 100)
	bar, last := box(t, tt, "Tools"), box(t, tt, "Last")
	if end := last.X + last.W; end != bar.X+bar.W {
		t.Fatalf("the last button ends at %v, the toolbar at %v", end, bar.X+bar.W)
	}
	if tt.Click("More") == nil {
		t.Error("the overflow button shows with every control fitting")
	}
}

// TestToolbarFitsMarginsAndGaps: a toolbar counts the margins of its
// controls and the room between them, so that what shows, its overflow
// button too, stays inside it, and as wide as its content it shows all.
func TestToolbarFitsMarginsAndGaps(t *testing.T) {
	for name, c := range map[string]struct{ bar, button style.Attr }{
		"margins": {style.Gap(4), style.MarginX(10)},
		"GapX":    {style.GapX(24), style.Attr{}},
	} {
		width := NewSignal(float32(1000))
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				Toolbar(func() {
					for i := range 6 {
						Button(fmt.Sprint("Item ", i)).Style(c.button)
					}
				}).Label("bar").Style(c.bar, style.Dynamic(func() style.Attr { return style.MaxWidth(width.Get()) }))
			})
		}, 1000, 100)
		full := box(t, tt, "bar").W
		if last := box(t, tt, "Item 5"); last.X+last.W > full {
			t.Errorf("%s: the last button ends at %v, the toolbar at %v", name, last.X+last.W, full)
		}
		for w := full; w > 120; w -= 7 {
			width.Set(w)
			tt.Frame()
			_, all := tt.Find("Item 5")
			if all != (w == full) {
				t.Errorf("%s, %v wide of %v: the last button shows: %v", name, w, full, all)
			}
			if all {
				continue
			}
			if r := box(t, tt, "More"); r.X+r.W > w {
				t.Errorf("%s: the overflow button ends at %v, the toolbar at %v", name, r.X+r.W, w)
			}
		}
	}
}

// TestToolbarOverflowLeavesOutHidden: the overflow menu has none of the
// controls nobody sees, in a group or beside it, and sets the group apart.
func TestToolbarOverflowLeavesOutHidden(t *testing.T) {
	on := NewSignal(false)
	tt := NewTester(func() {
		Toolbar(func() {
			Button("Alpha")
			Button("Bravo")
			ToggleGroup(func() {
				Toggle(on, "Bold")
				Toggle(on, "Italic").Hidden(true)
				Toggle(on, "Underline")
			})
			Button("Share").Hidden(true)
			Button("Print")
		}).Style(style.Width(style.Fill))
	}, 120, 300)
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	if i := slices.Index(menu, "Bold"); i < 0 || !slices.Equal(menu[i:], []string{"Bold", "Underline", "-", "Print"}) {
		t.Errorf("the overflow menu is %q", menu)
	}
}

// TestToolbarOverflow: controls that do not fit go, from the last, into
// the overflow menu, where choosing one clicks it, a toggle's item is
// checked while it is on and a menu button's opens its menu as a
// submenu; as the toolbar grows they come back, and the app's Hidden
// stays with a control the toolbar hid. Narrowing it lays out the
// toolbar alone.
func TestToolbarOverflow(t *testing.T) {
	width := NewSignal[float32](400)
	bold := NewSignal(true)
	share := NewSignal(false)
	var sent int
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Toolbar(func() {
				Button("Cut")
				Toggle(bold, "Bold")
				MenuButton("Send", func(m *Menu) { m.Item("By mail").OnClick(func() { sent++ }) })
				Button("Share").Hidden(share)
			}).Label("Tools").Style(style.Dynamic(func() style.Attr { return style.Width(width.Get()) }))
			Text("Below")
		})
	}, 500, 300)
	tt.UseScreenReader()
	shows := func(s string) bool { _, ok := tt.Find(s); return ok }
	if !shows("Send") || tt.Click("More") == nil {
		t.Fatal("at 400 the controls do not fit")
	}
	before := tt.Stats()
	width.Set(130)
	tt.Frame()
	if d := tt.Stats().Bindings - before.Bindings; d > 4 {
		t.Errorf("narrowing the toolbar ran %d bindings", d)
	}
	if shows("Send") || !shows("Cut") {
		t.Fatalf("at 130 the toolbar shows %q", tt.Texts())
	}
	bar, more := box(t, tt, "Tools"), box(t, tt, "More")
	if end := more.X + more.W; end > bar.X+bar.W+0.5 {
		t.Errorf("the overflow button ends at %v, past the toolbar's %v", end, bar.X+bar.W)
	}
	// Assistive technology reads none of the controls hidden.
	accessNode(t, tt.accessTree(), platform.RoleToolbar, "Tools")
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "Send" {
			t.Errorf("assistive technology reads Send, hidden")
		}
	}
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	menu := tt.SystemMenu()
	got := tt.Menu()
	if !slices.Equal(got, []string{"Bold", "Send", "Share"}) {
		t.Fatalf("the overflow menu is %q", got)
	}
	for _, it := range menu.Items {
		switch it.Label {
		case "Bold":
			if !it.Checked {
				t.Error("Bold, on, is not checked in the menu")
			}
		case "Send":
			if it.Submenu == nil {
				t.Error("Send has no submenu")
			}
		}
	}
	if err := tt.ChooseMenuItem("Send", "By mail"); err != nil {
		t.Fatal(err)
	}
	if sent != 1 {
		t.Errorf("choosing Send, By mail ran it %d times", sent)
	}
	tt.Click("More")
	if err := tt.ChooseMenuItem("Bold"); err != nil {
		t.Fatal(err)
	}
	if bold.Peek() {
		t.Error("choosing Bold did not let it go")
	}
	// The app hides Share, which the toolbar hid: it stays hidden as the
	// toolbar grows.
	share.Set(true)
	width.Set(400)
	tt.Frame()
	if !shows("Send") || shows("Share") || tt.Click("More") == nil {
		t.Errorf("at 400 again the toolbar shows %q", tt.Texts())
	}
	share.Set(false)
	tt.Frame()
	if !tt.HasText("Share") {
		t.Error("Share does not come back as the app shows it")
	}
}

// TestSplitButtonInToolbar: a split button in a toolbar has no face of its
// own until hovered; one the toolbar has no room for goes into its
// overflow menu as its two items, the action and its menu.
func TestSplitButtonInToolbar(t *testing.T) {
	saved := 0
	var group nodeID
	var arrow Element
	tt := NewTester(func() {
		Toolbar(func() {
			Button("A long button")
			s := SplitButton("Save")
			group = s.Group.id
			arrow = s.Arrow
			s.Button.OnClick(func() { saved++ })
			s.Arrow.Menu(func(m *Menu) { m.Item("Save As…") })
		}).Style(style.Width(170)).Label("Tools")
	}, 400, 100)
	if bg := tt.e.style(group).Background; bg != style.Transparent {
		t.Errorf("in a toolbar, the split button's face is %v", bg)
	}
	if hover := tt.e.style(group).Hover; hover == nil || hover.Background != style.Palette.SurfaceHover {
		t.Errorf("hovered, the split button shows %+v", hover)
	}
	// The arrow keeps its segment's face and hover with its menu, not the
	// line's.
	if bg := tt.e.style(arrow.id).Background; bg.IsSet() {
		t.Errorf("the arrow's face is %v", bg)
	}
	if hover := tt.e.style(arrow.id).Hover; hover == nil || hover.Background != style.Palette.SurfacePressed.Alpha(0.5) {
		t.Errorf("hovered, the arrow shows %+v", hover)
	}
	if tt.HasText("Save") {
		t.Fatal("the split button fits")
	}
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); !slices.Equal(got, []string{"Save", "More options"}) {
		t.Fatalf("the overflow menu shows %q", got)
	}
	if err := tt.ChooseMenuItem("Save"); err != nil {
		t.Fatal(err)
	}
	if saved != 1 {
		t.Fatalf("choosing Save saved %d times", saved)
	}
	tt.Click("More")
	if it := tt.SystemMenu().Items[1]; it.Submenu == nil || len(it.Submenu.Items) != 1 || it.Submenu.Items[0].Label != "Save As…" {
		t.Errorf("More options is %+v", it)
	}
}

// TestToggleGroupFillEqually: FillEqually stretches a toggle group across
// its parent, its toggles sharing the width equally.
func TestToggleGroupFillEqually(t *testing.T) {
	off := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Children(func() {
			ToggleGroup(func() {
				Toggle(off, "Off")
				Toggle(off, "On, always")
			}).FillEqually().Label("Mode")
		})
	}, 520, 200)
	g, a, b := box(t, tt, "Mode"), box(t, tt, "Off"), box(t, tt, "On, always")
	if g.X != 20 || g.W != 480 {
		t.Fatalf("the group is %+v, not across the column", g)
	}
	if math.Abs(float64(a.W-b.W)) > 0.5 {
		t.Errorf("the toggles are %v and %v wide", a.W, b.W)
	}
	if end := b.X + b.W; g.X+g.W-end > 4 {
		t.Errorf("the last toggle ends at %v, the group at %v", end, g.X+g.W)
	}
}

// TestToolbarOverflowMenuBase: a MenuBase a toolbar has no room for is an
// item of its overflow menu, and choosing it opens the app's menu below
// the overflow button, which stays open until an item is chosen, as a
// menu button's opened in 0.11 (#3071); so does one in a box the toolbar
// hid, whose menu is made in the box.
func TestToolbarOverflowMenuBase(t *testing.T) {
	for _, boxed := range []bool{false, true} {
		open := NewSignal(false)
		chose := 0
		menuBase := func() {
			m := MenuBase(open)
			m.Trigger.Label("Extra").Style(style.Width(80)).Children(func() { Text("Extra") })
			m.Popup(func(panel Element) {
				panel.Label("Extra menu").Style(style.Padding(4))
				m.Item().Label("Item").OnClick(func() { chose++ }).Children(func() { Text("Item") })
			})
		}
		tt := NewTester(func() {
			Toolbar(func() {
				for range 6 {
					Button("Action").Style(style.Width(80))
				}
				if boxed {
					Box().Children(menuBase)
				} else {
					menuBase()
				}
			}).Style(style.Width(320))
		}, 600, 400)
		if _, ok := tt.Find("Extra"); ok {
			t.Fatal("Extra shows in a toolbar too narrow for it")
		}
		if err := tt.Click("More"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Extra"); err != nil {
			t.Fatalf("the overflow menu is %q: %v", tt.Menu(), err)
		}
		tt.Frame()
		tt.Frame()
		if !open.Peek() {
			t.Fatalf("boxed %v: choosing Extra in the overflow menu opened no menu, or it closed at once", boxed)
		}
		more, menu := box(t, tt, "More"), box(t, tt, "Extra menu")
		if menu.Y < more.Y+more.H || menu.X > more.X+more.W || menu.X+menu.W < more.X {
			t.Errorf("boxed %v: the menu at %v is not below the overflow button at %v", boxed, menu, more)
		}
		if err := tt.Click("Item"); err != nil {
			t.Fatalf("boxed %v: %v", boxed, err)
		}
		tt.Frame()
		if chose != 1 || open.Peek() {
			t.Errorf("boxed %v: choosing Item ran it %d times, the menu open: %v", boxed, chose, open.Peek())
		}
		if !tt.Focused("More") {
			t.Errorf("boxed %v: the focus is not back on the overflow button as the menu closes", boxed)
		}
	}
}

// TestToolbarHiddenButtonFace: a button hidden as the toolbar is made,
// or made later by a Show or a For in it, takes the toolbar's look all
// the same, flat and as tall as the others once it shows, as one hidden
// in a toggle group takes a segment's (#3108).
func TestToolbarHiddenButtonFace(t *testing.T) {
	shown := NewSignal(false)
	more := NewSignalFunc([]string{"One"}, slices.Equal[[]string])
	tt := NewTester(func() {
		Column().Children(func() {
			Toolbar(func() {
				Button("Always")
				Button("Later").Hidden(func() bool { return !shown.Get() })
				Show(shown, func() { Button("Shown") })
				For(more, func(s string) string { return s }, func(s string) { Button(s) })
			})
			ToggleGroup(func() {
				Button("First")
				Button("Second").Hidden(func() bool { return !shown.Get() })
			})
		})
	}, 600, 120)
	shown.Set(true)
	more.Set([]string{"One", "Two"})
	tt.Advance(50 * time.Millisecond)
	always := tt.e.style(tt.find("Always"))
	for _, name := range []string{"Later", "Shown", "One", "Two"} {
		later := tt.e.style(tt.find(name))
		if bg := tt.e.theme.Resolve(later.Background); bg.A != 0 || later.BorderWidth != 0 {
			t.Errorf("%s has a face %+v and a border %+v", name, bg, later.BorderWidth)
		}
		if later.Padding != always.Padding {
			t.Errorf("%s is padded %+v, the others %+v", name, later.Padding, always.Padding)
		}
		if a, l := box(t, tt, "Always"), box(t, tt, name); a.H != l.H {
			t.Errorf("%s is %v tall, the others %v", name, l.H, a.H)
		}
	}
	if first, second := tt.e.n(tt.find("First")).base, tt.e.n(tt.find("Second")).base; first != second {
		t.Error("the toggle group's button shown later is not a segment")
	}
}
