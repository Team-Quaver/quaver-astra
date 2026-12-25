package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestSidebar(t *testing.T) {
	place := NewSignal("recents")
	locations := NewSignal(true)
	tt := NewTester(func() {
		Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			Sidebar(place, func() {
				SidebarSection("Favorites", nil, func() {
					SidebarItem("recents", nil, "Recents")
					SidebarItem("desktop", nil, "Desktop").Children(func() { Badge("3") })
					SidebarItem("documents", nil, "Documents")
				})
				SidebarSection("Locations", locations, func() {
					SidebarItem("mac", nil, "Macintosh HD")
				})
			}).Style(style.Width(200))
			Button("Other")
		})
	}, 500, 400)
	tt.Click("Desktop")
	desktop, _ := tt.AccessNamed("Desktop 3")
	recents, _ := tt.AccessNamed("Recents")
	if place.Peek() != "desktop" || !desktop.Selected || recents.Selected {
		t.Fatalf("a click: %q", place.Peek())
	}
	// The keys choose among the items, across sections.
	for _, step := range []struct {
		key  Key
		want string
	}{{KeyDown, "documents"}, {KeyDown, "mac"}, {KeyDown, "mac"}, {KeyUp, "documents"}, {KeyHome, "recents"}, {KeyEnd, "mac"}} {
		tt.Key(0, step.key)
		if place.Peek() != step.want {
			t.Fatalf("%v chose %q", step.key, place.Peek())
		}
	}
	// Typing the first letters.
	tt.Key(0, KeyD)
	if place.Peek() != "desktop" {
		t.Fatalf("d chose %q", place.Peek())
	}
	tt.Key(0, KeyO)
	if place.Peek() != "documents" {
		t.Fatalf("do chose %q", place.Peek())
	}
	// The same letter again goes to the next item starting with it, round,
	// once typing paused: the frames' clock goes on.
	for range int(2*typePause/(16e6)) + 1 {
		tt.Frame()
	}
	for i, want := range []string{"desktop", "documents", "desktop", "documents"} {
		tt.Key(0, KeyD)
		if place.Peek() != want {
			t.Fatalf("d typed %d times chose %q, want %q", i+1, place.Peek(), want)
		}
	}
	// A minute with no frame, as nothing changed: the letters typed
	// after it are one word still.
	tt.now = tt.now.Add(time.Minute)
	tt.h.clock = tt.now
	tt.Key(0, KeyD)
	tt.Key(0, KeyO)
	if place.Peek() != "documents" {
		t.Fatalf("do after a while chose %q", place.Peek())
	}
	// Choosing an item changes the look of two.
	before := tt.Stats()
	tt.Key(0, KeyUp)
	if d := diff(tt.Stats(), before); d.Bindings > 8 || d.Measured != 0 || d.Painted > 10 {
		t.Errorf("Up: %+v", d)
	}
	tt.Key(0, KeyDown)
	// One stop of Tab.
	tt.Key(0, KeyTab)
	if !focused(tt, "Other") {
		t.Fatal("Tab did not leave the sidebar")
	}
	tt.Key(Shift, KeyTab)
	if f := tt.e.focused; f == 0 || tt.e.ext[f] == nil || tt.e.ext[f].role != RoleTree {
		t.Fatal("Shift+Tab did not go back to the sidebar")
	}
	// A click on a section's title hides its items, which the keys skip.
	tt.Click("Locations")
	if locations.Peek() || tt.HasText("Macintosh HD") {
		t.Fatal("a click on the title left the section open")
	}
	tt.Key(0, KeyEnd)
	if place.Peek() != "documents" {
		t.Errorf("End with Locations hidden chose %q", place.Peek())
	}
	// Assistive technology: a tree whose item chosen has the focus, the
	// items chosen among others, named by what they show.
	tree := tt.accessTree()
	side := accessNode(t, tree, platform.RoleTree, "")
	docs := accessNode(t, tree, platform.RoleTreeItem, "Documents")
	if side.States&platform.AccessSelectable == 0 || docs.Level != 2 || docs.States&platform.AccessChecked == 0 || tree.Focus != docs.ID ||
		docs.States&(platform.AccessSelectable|platform.AccessFocusable) != platform.AccessSelectable|platform.AccessFocusable {
		t.Errorf("the sidebar %+v, Documents %+v, the focus on %d", side, docs, tree.Focus)
	}
	if n := accessNode(t, tree, platform.RoleTreeItem, "Desktop 3"); n.States&platform.AccessChecked != 0 {
		t.Errorf("Desktop: %+v", n)
	}
	for _, n := range tree.Nodes {
		if n.Role == platform.RoleText && (n.Label == "Documents" || n.Label == "3") {
			t.Errorf("the text %q of an item reads apart from it", n.Label)
		}
	}
	head := accessNode(t, tree, platform.RoleTreeItem, "Locations")
	if head.States&(platform.AccessExpandable|platform.AccessExpanded) != platform.AccessExpandable || head.Level != 1 {
		t.Errorf("Locations: %+v", head)
	}
	tt.e.accessAction(platform.SurfaceEvent{Kind: platform.AccessAction, ID: head.ID, Action: platform.AccessExpand})
	tt.Frame()
	if !locations.Peek() || !tt.HasText("Macintosh HD") {
		t.Error("expanding Locations")
	}
	// Focusing an item chooses it, the sidebar taking the focus.
	mac := accessNode(t, tt.accessTree(), platform.RoleTreeItem, "Macintosh HD")
	tt.e.accessAction(platform.SurfaceEvent{Kind: platform.AccessAction, ID: mac.ID, Action: platform.AccessFocus})
	tt.Frame()
	if place.Peek() != "mac" || tt.accessTree().Focus != accessNode(t, tt.accessTree(), platform.RoleTreeItem, "Macintosh HD").ID {
		t.Errorf("focusing Macintosh HD chose %q, the focus on %d", place.Peek(), tt.accessTree().Focus)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("untracked reads: %q", got)
	}
}

// A section's arrow shows while the pointer rests on its title, running
// no binding.
func TestSidebarSectionArrow(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Sidebar(NewSignal(""), func() {
			SidebarSection("Locations", open, func() { SidebarItem("mac", nil, "Macintosh HD") })
		}).Style(style.Width(200), style.Height(style.Fill))
	}, 400, 300)
	head := tt.find("Locations")
	arrow := tt.e.n(head).last
	shown := func() bool { return tt.e.style(arrow).Opacity == style.Frac(1) }
	if shown() {
		t.Fatal("the arrow shows before the pointer came")
	}
	r := tt.e.absRect(head)
	before := tt.Stats()
	tt.MoveTo(Point{r.X + 10, r.Y + r.H/2})
	if !shown() {
		t.Fatal("the arrow does not show with the pointer on the title")
	}
	if d := diff(tt.Stats(), before); d.Bindings != 0 {
		t.Errorf("%d bindings ran as the pointer came, want 0", d.Bindings)
	}
	tt.MoveTo(Point{r.X + 10, r.Y + r.H + 60})
	if shown() {
		t.Fatal("the arrow still shows with the pointer gone")
	}
}

// TestSidebarLeavesShortcuts: a focused sidebar types to choose only the
// keys no shortcut of the window takes, as in 0.11 (#3180).
func TestSidebarLeavesShortcuts(t *testing.T) {
	place := NewSignal("a")
	hits := 0
	tt := NewTester(func() {
		Shortcut(Shift, KeyH, func() { hits++ })
		Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Sidebar(place, func() {
				SidebarItem("a", nil, "Alpha")
				SidebarItem("b", nil, "Bravo")
				SidebarItem("h", nil, "Hotel")
			}).Style(style.Width(200))
		})
	}, 500, 300)
	tt.Click("Bravo")
	tt.Key(Shift, KeyH)
	if hits != 1 || place.Peek() != "b" {
		t.Fatalf("Shift+H: shortcut ran %d times, chose %q; want 1 and %q", hits, place.Peek(), "b")
	}
	// A letter no shortcut takes still types to choose.
	tt.Key(0, KeyH)
	if hits != 1 || place.Peek() != "h" {
		t.Fatalf("h: shortcut ran %d times, chose %q; want 1 and %q", hits, place.Peek(), "h")
	}
}

// A section's action is a button on its title: a click runs it and
// leaves the section open, and a click on the rest of the title still
// folds it.
func TestSidebarSectionAction(t *testing.T) {
	open := NewSignal(true)
	adds := 0
	plus := MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M11 4h2v16h-2zM4 11h16v2H4z"/></svg>`))
	tt := NewTester(func() {
		Sidebar(NewSignal(""), func() {
			SidebarSectionWith("My feeds", open, SidebarSectionOptions{Action: &SidebarAction{Icon: plus, Label: "New Feed", OnClick: func() { adds++ }}},
				func() { SidebarItem("lists", nil, "Lists") })
		}).Style(style.Width(200), style.Height(style.Fill))
	}, 400, 300)
	if _, ok := tt.AccessNamed("New Feed"); !ok {
		t.Fatal("no button named New Feed")
	}
	// The items still read as the section's, under its title.
	tree := tt.accessTree()
	if n := accessNode(t, tree, platform.RoleTreeItem, "Lists"); n.Level != 2 {
		t.Errorf("Lists in a section with an action: level %d, want 2", n.Level)
	}
	if n := accessNode(t, tree, platform.RoleTreeItem, "My feeds"); n.Level != 1 || n.States&platform.AccessExpanded == 0 {
		t.Errorf("the section's title: %+v", n)
	}
	title, _ := tt.Find("My feeds")
	button, _ := tt.Find("New Feed")
	if button.X <= title.X || button.Y > title.Y+title.H || button.Y+button.H < title.Y {
		t.Errorf("the button %v is not on the title %v", button, title)
	}
	tt.Click("New Feed")
	if adds != 1 || !open.Peek() {
		t.Fatalf("a click on the button: %d adds, open %v", adds, open.Peek())
	}
	tt.Click("My feeds")
	if open.Peek() {
		t.Error("a click on the title leaves the section open")
	}
	if adds != 1 {
		t.Errorf("a click on the title ran the action: %d adds", adds)
	}
}

// SidebarSection, SidebarSectionWith and SidebarItem accept reactive StringValue
// labels, updating rendered text, accessibility names and typeahead in place
// without remounting.
func TestSidebarReactiveLabels(t *testing.T) {
	place := NewSignal("recents")
	sectionTitle := NewSignal("Favorites")
	actionSectionTitle := NewSignal("Feeds")
	itemLabel := NewSignal("Documents")
	derived := NewMemo(func() string { return "All " + itemLabel.Get() })
	var itemEl Element
	tt := NewTester(func() {
		Sidebar(place, func() {
			SidebarSection(sectionTitle, nil, func() {
				SidebarItem("recents", nil, func() string { return "Recents" })
				itemEl = SidebarItem("documents", nil, itemLabel).Children(func() { Badge("2") })
				SidebarItem("derived", nil, derived)
			})
			SidebarSectionWith(actionSectionTitle, nil, SidebarSectionOptions{
				Action: &SidebarAction{Label: "New Feed"},
			}, func() {})
		}).Style(style.Width(220), style.Height(style.Fill))
	}, 400, 300)

	origID, origGen := itemEl.id, itemEl.gen
	tt.Click("Recents")
	sectionTitle.Set("Pinned")
	actionSectionTitle.Set("Streams")
	itemLabel.Set("Zebra")
	tt.Frame()

	if itemEl.id != origID || itemEl.gen != origGen || !itemEl.Valid() {
		t.Fatal("SidebarItem remounted on label change")
	}
	if !tt.HasText("Pinned") || tt.HasText("Favorites") {
		t.Errorf("section title did not update: %q", tt.Texts())
	}
	if !tt.HasText("Streams") || tt.HasText("Feeds") {
		t.Errorf("action section title did not update: %q", tt.Texts())
	}
	if !tt.HasText("Zebra") || tt.HasText("Documents") || !tt.HasText("All Zebra") {
		t.Errorf("item labels did not update: %q", tt.Texts())
	}
	tree := tt.accessTree()
	accessNode(t, tree, platform.RoleTreeItem, "Pinned")
	accessNode(t, tree, platform.RoleTreeItem, "Streams")
	accessNode(t, tree, platform.RoleTreeItem, "Zebra 2")
	accessNode(t, tree, platform.RoleTreeItem, "All Zebra")

	// Typeahead matches the updated label.
	tt.Key(0, KeyZ)
	if place.Peek() != "documents" {
		t.Errorf("typing z chose %q, want %q", place.Peek(), "documents")
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Errorf("untracked reads: %q", got)
	}
	if got := tt.OwnedWrites(); len(got) != 0 {
		t.Errorf("owned writes: %q", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Errorf("static effects: %q", got)
	}
}
