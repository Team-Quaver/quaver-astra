package ui

import (
	"math"
	"slices"
	"testing"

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
	accessNode(t, tt.Access(), platform.RoleToolbar, "Tools")
	for _, n := range tt.Access().Nodes {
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
	tt := NewTester(func() {
		Toolbar(func() {
			Button("A long button")
			s := SplitButton("Save")
			group = s.Group.id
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
