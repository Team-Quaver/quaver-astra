package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// accessLabels returns the labels of the nodes of the tree.
func accessLabels(tree *platform.AccessTree) []string {
	var out []string
	for _, n := range tree.Nodes {
		out = append(out, n.Label)
	}
	return out
}

// TestAccessDisabledLook: AccessDisabled leaves the element's look as it
// is: it paints as it would without it, where Disabled dims it.
func TestAccessDisabledLook(t *testing.T) {
	off := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(0x20, 0x60, 0xd0))).AccessDisabled(off)
	}, 100, 100)
	want := tt.Image().RGBAAt(50, 50)
	off.Set(true)
	tt.Frame()
	if got := tt.Image().RGBAAt(50, 50); got != want {
		t.Errorf("AccessDisabled painted %v, want %v", got, want)
	}
}

// TestAccessGridSpans: a data grid's cells covering several columns or
// rows tell assistive technology so (aria-colspan, aria-rowspan), whether
// their row lays them out in a grid or not; a span to the last column
// counts the row's grid's columns, and other elements spanning say
// nothing.
func TestAccessGridSpans(t *testing.T) {
	tt := NewTester(func() {
		Column().Role(RoleGrid).Label("Budget").Children(func() {
			Row().Role(RoleRow).Children(func() {
				Box().Role(RoleRowHeader).Label("Design").Style(style.RowSpan(2))
				accessCell("First half").Style(style.ColumnSpan(2))
				accessCell("9").Style(style.ColumnSpan(1))
			})
			Box().Role(RoleRow).Style(style.Columns(style.Repeat(4, style.Fr(1)))).Children(func() {
				accessCell("Q3").Style(style.ColumnStart(2))
				accessCell("Second half").Style(style.ColumnSpan(-1))
				Box().Label("Note").Style(style.ColumnSpan(2))
			})
		})
	}, 400, 400)
	for _, c := range []struct {
		role       AccessRole
		name       string
		rows, cols int
	}{
		{RoleRowHeader, "Design", 2, 0},
		{RoleCell, "First half", 0, 2},
		{RoleCell, "9", 0, 0},
		{RoleCell, "Q3", 0, 0},
		{RoleCell, "Second half", 0, 4},
		{RoleGroup, "Note", 0, 0},
	} {
		if a := accessOf(t, tt, c.role, c.name); a.RowSpan != c.rows || a.ColumnSpan != c.cols {
			t.Errorf("%s spans %d rows and %d columns, want %d and %d", c.name, a.RowSpan, a.ColumnSpan, c.rows, c.cols)
		}
	}
}

// crossfade is a keyed text that fades out, over 200 ms, as its text
// changes.
func crossfade(text *Signal[string]) {
	DynamicOn(text.Get, func(s string) {
		Text(s).Style(style.Exit(style.Opacity(0)), Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}))
	})
}

// TestAccessNameSkipsInertStatus: what is inert, the copy of a text
// fading out, gives nothing to a name from content, as the accessibility
// tree and what live regions read leave it out too.
func TestAccessNameSkipsInertStatus(t *testing.T) {
	text := NewSignal("Thinking")
	tt := NewTester(func() {
		Box().Role(RoleStatus).Children(func() { crossfade(text) })
	}, 300, 100)
	tt.UseScreenReader()
	text.Set("Done")
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	if n, ok := tt.AccessByRole(RoleStatus, ""); !ok || n.Name != "Done" {
		t.Errorf("mid-exit, the status is named %q (%v), want Done", n.Name, ok)
	}
	if got := tt.Announcements(); !slices.Equal(got, []string{"Done"}) {
		t.Errorf("announced %q, want Done once", got)
	}
	tt.Advance(300 * time.Millisecond)
	if n, ok := tt.AccessByRole(RoleStatus, ""); !ok || n.Name != "Done" {
		t.Errorf("after the exit, the status is named %q (%v), want Done", n.Name, ok)
	}
	if got := tt.Announcements(); len(got) != 0 {
		t.Errorf("announced %q after the exit", got)
	}
}

// TestAccessNameSkipsInertButton: a button is named by its text, not by
// the copy of the text it had fading out.
func TestAccessNameSkipsInertButton(t *testing.T) {
	text := NewSignal("Save")
	tt := NewTester(func() {
		ButtonBase().Children(func() { crossfade(text) })
	}, 300, 100)
	text.Set("Saving")
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	if n, ok := tt.AccessByRole(RoleButton, ""); !ok || n.Name != "Saving" {
		t.Errorf("mid-exit, the button is named %q (%v), want Saving", n.Name, ok)
	}
}

// TestAccessNameSkipsLeavingPage: a page a Router is leaving is inert
// too: a region around the router is not named by it.
func TestAccessNameSkipsLeavingPage(t *testing.T) {
	r := NewRouter("/notes")
	tt := NewTester(func() {
		Box().Role(RoleStatus).Children(func() {
			r.View(func(rt *Route) { Text("Page " + rt.Path()) })
		})
	}, 400, 300)
	handle(func() { r.Push("/notes/1") })
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	if !tt.HasText("Page /notes") {
		t.Fatal("the page leaving is gone already")
	}
	if n, ok := tt.AccessByRole(RoleStatus, ""); !ok || n.Name != "Page /notes/1" {
		t.Errorf("with a page leaving, the region is named %q (%v), want Page /notes/1", n.Name, ok)
	}
}

// TestOrientation checks aria-orientation on elements of your own
// (#1181): a slider, a toolbar and a separator say which way they run,
// in place of what they would say, and a value of neither way takes it
// back.
func TestOrientation(t *testing.T) {
	v := NewSignal(0.0)
	tt := NewTester(func() {
		Column().Style(style.Gap(8)).Children(func() {
			Box().Style(style.Width(8), style.Height(100)).Focusable().Role(RoleSlider).Label("Volume").Range(0, 10, 3).Orientation(Vertical)
			Box().Style(style.Width(100), style.Height(8)).Focusable().Role(RoleSlider).Label("Pan").Range(0, 10, 3)
			Column().Role(RoleToolbar).Label("Tools").Orientation(Vertical)
			Box().Style(style.Width(2), style.Height(40)).Role(RoleSeparator).Label("Rule").Orientation(Horizontal)
			Box().Style(style.Width(2), style.Height(40)).Role(RoleSeparator).Label("Tall").Orientation(Horizontal | Vertical)
			SliderBase(v, 0, 1, SliderOptions{Orientation: Vertical}).Style(style.Width(8), style.Height(100)).Label("Up")
			Row().Role(RoleGroup).Label("Plain")
		})
	}, 400, 500)
	tree := tt.Access()
	ways := platform.AccessVertical | platform.AccessHorizontal
	for _, c := range []struct {
		role  AccessRole
		label string
		want  platform.AccessStates
	}{
		{RoleSlider, "Volume", platform.AccessVertical},
		{RoleSlider, "Pan", 0},
		{RoleToolbar, "Tools", platform.AccessVertical},
		{RoleSeparator, "Rule", platform.AccessHorizontal}, // taller than wide, but told
		{RoleSeparator, "Tall", platform.AccessVertical},   // from its shape
		{RoleSlider, "Up", platform.AccessVertical},
		{RoleGroup, "Plain", 0},
	} {
		if n := accessNode(t, tree, c.role, c.label); n.States&ways != c.want {
			t.Errorf("%s runs %b, want %b", c.label, n.States&ways, c.want)
		}
	}
	if info, _ := tt.AccessNamed("Rule"); !info.Horizontal || info.Vertical {
		t.Errorf("Tester.AccessNamed: %+v", info)
	}
}

// TestDeletionInsertion checks ARIA's deletion and insertion roles
// (#1181): a price struck out and its new one, and the lines of a diff,
// whose texts show inside them.
func TestDeletionInsertion(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Gap(8)).Children(func() {
			Row().Style(style.Gap(6)).Children(func() {
				Text("$40").Style(style.Strikethrough(true)).Role(RoleDeletion)
				Text("$30").Role(RoleInsertion)
			})
			Column().Role(RoleDeletion).Children(func() { Text("- old line") })
			Column().Role(RoleInsertion).Children(func() { Text("+ new line") })
		})
	}, 400, 400)
	tree := tt.Access()
	accessNode(t, tree, RoleDeletion, "$40")
	accessNode(t, tree, RoleInsertion, "$30")
	for role, line := range map[AccessRole]string{RoleDeletion: "- old line", RoleInsertion: "+ new line"} {
		text := accessNode(t, tree, RoleText, line)
		if p := text.Parent; p < 0 || tree.Nodes[p].Role != role || tree.Nodes[p].Label != "" {
			t.Errorf("%q is not inside a %d of its own", line, role)
		}
	}
}

// TestAccessChildren checks the nodes an element adds inside its own
// (AccessChildren), as a diff viewer its lines: after the element's node
// and before the elements inside it, with their roles, only while
// assistive technology reads the window, and doing nothing when acted on.
func TestAccessChildren(t *testing.T) {
	calls := 0
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100)).Role(RoleTextField).Label("Diff").Access(func(n *platform.AccessNode) {
			n.Value = "a\nb"
		}).AccessChildren(func(parent *platform.AccessNode, add func(platform.AccessNode)) {
			calls++
			if parent.Label != "Diff" || parent.Value != "a\nb" {
				t.Errorf("the hook reads %q, %q, not the element's node", parent.Label, parent.Value)
			}
			add(platform.AccessNode{ID: parent.ID ^ 1, Role: RoleDeletion, Label: "a", Description: "Line 1"})
			add(platform.AccessNode{ID: parent.ID ^ 2, Role: RoleInsertion, Label: "b", Description: "Line 1"})
		}).Children(func() { Text("find bar") })
	}, 400, 400)
	if calls != 0 {
		t.Fatalf("the hook ran %d times with no assistive technology", calls)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tree := tt.h.access
	field := accessNode(t, tree, RoleTextField, "Diff")
	var labels []string
	for _, n := range tree.Nodes {
		if inside(tree, n, field.ID) {
			labels = append(labels, n.Label)
		}
	}
	if !slices.Equal(labels, []string{"a", "b", "find bar"}) {
		t.Errorf("inside the field: %q, want the nodes added, then the elements", labels)
	}
	var roles []AccessRole
	for _, a := range tt.AccessAll() {
		roles = append(roles, a.Role)
	}
	if !slices.Equal(roles, []AccessRole{RoleTextField, RoleDeletion, RoleInsertion, RoleText}) {
		t.Errorf("Tester.AccessAll gives roles %v", roles)
	}
	if a, ok := tt.AccessByRole(RoleInsertion, "b"); !ok || a.Description != "Line 1" {
		t.Errorf("Tester.AccessByRole: %+v, %v", a, ok)
	}
	// Nothing to act on: no element has the node's ID.
	del := accessNode(t, tree, RoleDeletion, "a")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: del.ID, Action: platform.AccessPress})
	tt.Frame()
}

// TestAccessPositionInSet: items of a list box made only where it shows,
// and of a tree laid out flat in one column, tell assistive technology
// which of how many they are (aria-posinset, aria-setsize), which no
// tree of elements says; a Tree's items take the place the app gives
// them over their own, and a List's rows keep theirs.
func TestAccessPositionInSet(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Column().Role(RoleListBox).Label("Results").Children(func() {
				for i := 10; i < 13; i++ {
					Row().Role(RoleOption).PositionInSet(i+1, 50).Children(func() {
						Text(fmt.Sprintf("Result %d", i+1))
					})
				}
			})
			Column().Role(RoleTree).Label("Flat").Children(func() {
				Box().Role(RoleTreeItem).Label("src").Level(1).PositionInSet(1, 2)
				Box().Role(RoleTreeItem).Label("main.go").Level(2).PositionInSet(1, 1)
				Box().Role(RoleTreeItem).Label("go.mod").Level(1).PositionInSet(2, 2)
				// Not given, or given in part.
				Box().Role(RoleTreeItem).Label("none").PositionInSet(0, -3)
				Box().Role(RoleTreeItem).Label("size only").PositionInSet(-1, 7)
			})
			Tree([]string{"a", "b", "c"}, func(s string) string { return s }, func(string) []string { return nil }, func(s string, r TreeRow) {
				Text(s)
				switch s {
				case "b":
					r.Element().PositionInSet(40, 0)
				case "c":
					r.Element().PositionInSet(0, 100)
				}
			}).Style(style.Height(100))
			List(ints(30), self, func(i int, r ListRow) {
				Text(fmt.Sprintf("File %d", i)).PositionInSet(1, 1)
			}).Style(style.Height(100))
		})
	}, 400, 800)
	for i := 10; i < 13; i++ {
		name := fmt.Sprintf("Result %d", i+1)
		if o := accessOf(t, tt, RoleListItem, name); o.PosInSet != i+1 || o.SetSize != 50 {
			t.Errorf("%s is %d of %d, want %d of 50", name, o.PosInSet, o.SetSize, i+1)
		}
	}
	for _, c := range []struct {
		name      string
		pos, size int
	}{
		{"src", 1, 2}, {"main.go", 1, 1}, {"go.mod", 2, 2}, {"none", 0, 0}, {"size only", 0, 7},
		// The Tree's own place, but where the app gives one.
		{"a", 1, 3}, {"b", 40, 3}, {"c", 3, 100},
	} {
		if it := accessOf(t, tt, RoleTreeItem, c.name); it.PosInSet != c.pos || it.SetSize != c.size {
			t.Errorf("%s is %d of %d, want %d of %d", c.name, it.PosInSet, it.SetSize, c.pos, c.size)
		}
	}
	if r := accessOf(t, tt, RoleListItem, "File 2"); r.PosInSet != 3 || r.SetSize != 30 {
		t.Errorf("a List's row is %d of %d, want 3 of 30, the List's", r.PosInSet, r.SetSize)
	}
}

// TestAccessSelected: AccessSelected tells assistive technology that a
// tab, an option, a row, a cell or an item of a tree of the app's own is
// selected, without painting it: a row or a cell saying so is chosen
// among others, in the table or grid holding the choice. (Before 1.0
// Element.Selected also painted a row in the accent color; 1.0's looks
// are the app's Style, and the part of the test about it went with it.)
func TestAccessSelected(t *testing.T) {
	tab, pick := NewSignal(1), NewSignal(2)
	tt := NewTester(func() {
		Column().Style(style.Gap(8)).Children(func() {
			Row().Role(RoleTabList).Label("Views").Children(func() {
				for i, name := range []string{"List", "Board", "Calendar"} {
					ButtonBase().Role(RoleTab).Label(name).Style(style.Padding(4)).
						AccessSelected(func() bool { return tab.Get() == i }).
						OnClick(func() { tab.Set(i) }).
						Children(func() { Text(name) })
				}
			})
			Column().Role(RoleListBox).Label("Fruit").Children(func() {
				for i, name := range []string{"Apple", "Pear", "Plum"} {
					Row().Role(RoleOption).Label(name).Style(style.Height(24)).AccessSelected(func() bool { return pick.Get() == i }).Children(func() {
						Text(name)
					})
				}
			})
			Column().Role(RoleGrid).Label("Sheet").Children(func() {
				Row().Role(RoleRow).Label("Mine").Style(style.Height(24)).AccessSelected(true).Children(func() {
					Box().Role(RoleCell).Label("A1").AccessSelected(false)
					Box().Role(RoleCell).Label("B1").AccessSelected(true)
				})
				Row().Role(RoleRow).Label("Neither").Style(style.Height(24))
			})
			Column().Role(RoleTree).Label("Files").Children(func() {
				Box().Role(RoleTreeItem).Label("src").AccessSelected(true)
			})
		})
	}, 400, 600)
	for i, name := range []string{"List", "Board", "Calendar"} {
		if v := accessOf(t, tt, RoleTab, name); v.Selected != (i == 1) || v.Checked {
			t.Errorf("tab %s: %+v", name, v)
		}
	}
	for i, name := range []string{"Apple", "Pear", "Plum"} {
		if o := accessOf(t, tt, RoleListItem, name); o.Selected != (i == 2) || !o.Selectable || o.Checked {
			t.Errorf("option %s: %+v", name, o)
		}
	}
	if g := accessOf(t, tt, RoleGrid, "Sheet"); !g.Selectable {
		t.Errorf("the grid holds no choice: %+v", g)
	}
	for _, c := range []struct {
		role               AccessRole
		name               string
		selectable, chosen bool
	}{
		{RoleRow, "Mine", true, true},
		{RoleRow, "Neither", false, false},
		{RoleCell, "A1", true, false},
		{RoleCell, "B1", true, true},
		{RoleTreeItem, "src", false, true},
	} {
		if a := accessOf(t, tt, c.role, c.name); a.Selectable != c.selectable || a.Selected != c.chosen || a.Checked {
			t.Errorf("%s: %+v", c.name, a)
		}
	}
	// AccessSelected paints nothing.
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 400
	at := func(name string) [4]uint8 {
		a := accessOf(t, tt, RoleRow, name)
		x, y := int((a.Bounds.X+a.Bounds.W-2)*scale), int((a.Bounds.Y+a.Bounds.H/2)*scale)
		p := img.RGBAAt(x, y)
		return [4]uint8{p.R, p.G, p.B, p.A}
	}
	if mine, neither := at("Mine"), at("Neither"); mine != neither {
		t.Errorf("rows painted %v (AccessSelected), %v (neither)", mine, neither)
	}
	if err := tt.Click("Calendar"); err != nil {
		t.Fatal(err)
	}
	if v := accessOf(t, tt, RoleTab, "Calendar"); !v.Selected {
		t.Errorf("Calendar after its click: %+v", v)
	}
	if v := accessOf(t, tt, RoleTab, "Board"); v.Selected {
		t.Errorf("Board after Calendar's click: %+v", v)
	}
}

// TestRoleDescriptionControlsPopupSort checks aria-roledescription,
// aria-controls, aria-haspopup and aria-sort on elements of your own: a
// carousel and its slide, a disclosure button and the region it opens, a
// button opening a list box, and the headers of a sortable table.
func TestRoleDescriptionControlsPopupSort(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Column().Role(RoleGroup).Label("Highlights").RoleDescription("carousel").Children(func() {
				Column().Role(RoleGroup).Label("1 of 3").RoleDescription("slide")
			})
			toggle := Button("Details").Expanded(open)
			Show(open.Get, func() {
				details := Column().Role(RoleRegion).Label("More details").Children(func() {
					Text("Shipped today")
				})
				toggle.Controls(details).Controls(details)
			})
			Button("Fruit").HasPopup(PopupListBox)
			Column().Role(RoleTable).Label("Files").Children(func() {
				Row().Role(RoleRow).Children(func() {
					Text("Name").Role(RoleColumnHeader).Sort(SortAscending)
					Text("Size").Role(RoleColumnHeader).Sort(SortOther)
					Text("Kind").Role(RoleColumnHeader)
				})
			})
		})
	}, 400, 400)
	tree := tt.Access()
	if n := accessNode(t, tree, RoleGroup, "Highlights"); n.RoleDescription != "carousel" {
		t.Errorf("the carousel's role description %q", n.RoleDescription)
	}
	if n := accessNode(t, tree, RoleGroup, "1 of 3"); n.RoleDescription != "slide" {
		t.Errorf("the slide's role description %q", n.RoleDescription)
	}
	details := accessNode(t, tree, RoleRegion, "More details")
	if n := accessNode(t, tree, RoleButton, "Details"); !slices.Equal(n.Controls, []uint64{details.ID}) {
		t.Errorf("the button controls %v, want the region %d", n.Controls, details.ID)
	}
	if n := accessNode(t, tree, RoleButton, "Fruit"); n.HasPopup != platform.PopupListBox || n.HasPopup.String() != "listbox" {
		t.Errorf("the button opens %v", n.HasPopup)
	}
	sort := platform.AccessSortAscending | platform.AccessSortDescending | platform.AccessSortOther
	for label, want := range map[string]platform.AccessStates{"Name": platform.AccessSortAscending, "Size": platform.AccessSortOther, "Kind": 0} {
		if n := accessNode(t, tree, RoleColumnHeader, label); n.States&sort != want {
			t.Errorf("%s sorts %b, want %b", label, n.States&sort, want)
		}
	}
	// Closed, the button controls nothing.
	open.Set(false)
	tt.Frame()
	if n := accessNode(t, tt.Access(), RoleButton, "Details"); len(n.Controls) != 0 {
		t.Errorf("the closed button controls %v", n.Controls)
	}
}

// TestAccessHiddenInline: an inline text hidden from assistive
// technology, and the texts inside it, give nothing to the name of its
// paragraph or of what the paragraph names, as a node hidden with
// aria-hidden gives nothing to a name (accname 1.2, step 2A), while the
// paragraph still shows them.
func TestAccessHiddenInline(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			RichText(func() {
				Text("Total ")
				Text("(icon)").AccessHidden(true)
				Text(" 42")
			})
			Box().Role(RoleButton).Focusable().Children(func() {
				RichText(func() {
					Text("Save")
					Text(" ⌘S").AccessHidden(true)
				})
			})
			RichText(func() {
				Text("See ")
				Box().Focusable().AccessHidden(true).Children(func() {
					RichText(func() {
						Text("docs")
						Text(" here")
					})
				})
				Text(" below")
			})
			RichText(func() {
				Text("A ")
				Box().Children(func() {
					RichText(func() {
						Text("b")
						Text(" c").AccessHidden(true)
					})
				})
				Text(" d")
			})
		})
	}, 300, 300)
	tree := tt.Access()
	for _, name := range []string{"Total  42", "See  below", "A b d"} {
		if _, ok := tt.AccessByRole(RoleText, name); !ok {
			t.Errorf("no text named %q among %q", name, accessLabels(tree))
		}
	}
	if _, ok := tt.AccessByRole(RoleButton, "Save"); !ok {
		t.Errorf("the button is not named by its text alone: %q", accessLabels(tree))
	}
	for _, n := range tree.Nodes {
		if strings.Contains(n.Label, "docs") || strings.Contains(n.Label, "here") {
			t.Errorf("the hidden link, or the text inside it, is in the tree: %q", accessLabels(tree))
			break
		}
	}
	// An element in a RichText's lines shows its own texts.
	for _, s := range []string{"Total (icon) 42", "Save ⌘S", "docs here", "b c"} {
		if !tt.HasText(s) {
			t.Errorf("the paragraph %q does not show: %q", s, tt.Texts())
		}
	}
}

// TestAccessHiddenInert: with IgnoreInput, an element hidden from
// assistive technology is inert, as HTML's inert: it paints, but nothing
// reaches it or what is inside it, nor selects their text. Hidden from
// assistive technology alone, its text is still selected, as
// aria-hidden's is.
func TestAccessHiddenInert(t *testing.T) {
	ignore := NewSignal(true)
	clicks := 0
	tt := NewTester(func() {
		Column().Selectable().Children(func() {
			Text("Current")
			Column().IgnoreInput(ignore).AccessHidden(true).Children(func() {
				Text("Leaving")
				Button("Back").OnClick(func() { clicks++ })
			})
		})
	}, 300, 200)
	for _, n := range tt.Access().Nodes {
		if n.Label == "Leaving" || n.Label == "Back" {
			t.Errorf("%q, inert, is in the tree", n.Label)
		}
	}
	tt.Click("Current")
	tt.Key(Cmd, KeyA)
	if got := copied(tt); !strings.Contains(got, "Current") || strings.Contains(got, "Leaving") {
		t.Errorf("selecting all copied %q: the inert text is selected, or the other not", got)
	}
	if !tt.HasText("Leaving") {
		t.Error("the inert text does not show")
	}
	tt.Click("Back")
	tt.Key(0, KeyTab)
	if clicks != 0 || tt.Focused("Back") {
		t.Errorf("the inert button took %d clicks, or the focus", clicks)
	}
	ignore.Set(false)
	tt.Frame()
	tt.Click("Current")
	tt.Key(Cmd, KeyA)
	if got := copied(tt); !strings.Contains(got, "Leaving") {
		t.Errorf("the text hidden from assistive technology alone is not selected: %q", got)
	}
}
