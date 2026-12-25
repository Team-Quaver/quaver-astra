package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// accessHaving returns the node of the tree with role whose label
// contains label.
func accessHaving(t *testing.T, tree *platform.AccessTree, role AccessRole, label string) platform.AccessNode {
	t.Helper()
	for _, n := range tree.Nodes {
		if n.Role == role && strings.Contains(n.Label, label) {
			return n
		}
	}
	var have []string
	for _, n := range tree.Nodes {
		have = append(have, n.Label)
	}
	t.Fatalf("no node of role %d labeled %q among %q", role, label, have)
	return platform.AccessNode{}
}

// accessByID returns the node of the tree with id.
func accessByID(tree *platform.AccessTree, id uint64) (platform.AccessNode, bool) {
	for _, n := range tree.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return platform.AccessNode{}, false
}

// inside reports whether the node of tree with id child is a child of
// the one with id parent.
func inside(tree *platform.AccessTree, child platform.AccessNode, parent uint64) bool {
	return child.Parent >= 0 && tree.Nodes[child.Parent].ID == parent
}

// TestAccessibilityTree checks the tree the window gives assistive
// technology once it asks, not before: the roles, names, states, ranges
// and values of the controls, a list's rows inside it, a button's text no
// node of its own, and what assistive technology's actions do: pressing,
// stepping, setting a value, selecting a range and typing over it.
func TestAccessibilityTree(t *testing.T) {
	count, agree, on := NewSignal(0), NewSignal(false), NewSignal(false)
	volume, name := NewSignal(30.0), NewSignal("Ada")
	choice, fruit := NewSignal("Alpha"), NewSignal("Apple")
	tt := NewTester(func() {
		Column().Children(func() {
			Text("MyGo UI")
			Button("Increment").OnClick(func() { count.Set(count.Peek() + 1) })
			Checkbox(agree, "I agree")
			Switch(on, "Wi-Fi")
			Radio(choice, "Alpha", "Alpha")
			Slider(volume, 0, 100).Label("Volume")
			TextInput(name).Label("Name")
			Select(fruit, []string{"Apple", "Pear"}).Label("Fruit")
			List(ints(10), self, textRow).Label("Rows").Style(style.Height(100))
		})
	}, 640, 600)
	if tt.h.access != nil {
		t.Fatal("a tree before assistive technology asked")
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tree := tt.h.access
	if tree == nil || len(tree.Nodes) == 0 {
		t.Fatal("no tree after AccessibilityOn")
	}
	inc := accessHaving(t, tree, RoleButton, "Increment")
	if inc.Actions&platform.ActionPress == 0 || inc.Bounds.W <= 0 {
		t.Errorf("Increment: %+v", inc)
	}
	accessHaving(t, tree, RoleText, "MyGo UI")
	agreeNode := accessHaving(t, tree, RoleCheckBox, "I agree")
	if agreeNode.States&platform.AccessChecked != 0 {
		t.Error("the check box is checked")
	}
	accessHaving(t, tree, RoleSwitch, "Wi-Fi")
	accessHaving(t, tree, RoleRadio, "Alpha")
	slider := accessHaving(t, tree, RoleSlider, "Volume")
	if slider.Min != 0 || slider.Max != 100 || slider.Now != 30 {
		t.Errorf("slider range %v..%v at %v", slider.Min, slider.Max, slider.Now)
	}
	field := accessHaving(t, tree, RoleTextField, "Name")
	if field.Value != "Ada" || field.Actions&platform.ActionSetValue == 0 {
		t.Errorf("text field: %+v", field)
	}
	accessHaving(t, tree, RolePopUpButton, "Fruit")
	list := accessHaving(t, tree, RoleList, "Rows")
	row := accessHaving(t, tree, RoleText, "Row 3")
	for p := row.Parent; ; p = tree.Nodes[p].Parent {
		if p < 0 {
			t.Fatal("the row is not inside the list")
		}
		if tree.Nodes[p].ID == list.ID {
			break
		}
	}
	// Buttons name themselves after their text, which is not a node.
	for _, n := range tree.Nodes {
		if n.Role == RoleText && n.Label == "Increment" {
			t.Error("the button's text is a node of its own")
		}
	}

	// Actions act as the pointer and the keyboard would.
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: inc.ID, Action: platform.AccessPress})
	if count.Peek() != 1 {
		t.Errorf("pressing Increment: count %d", count.Peek())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: agreeNode.ID, Action: platform.AccessPress})
	if !agree.Peek() {
		t.Error("pressing the check box did not check it")
	}
	if n := accessHaving(t, tt.h.access, RoleCheckBox, "I agree"); n.States&platform.AccessChecked == 0 {
		t.Error("the tree after the frame shows the check box unchecked")
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: slider.ID, Action: platform.AccessIncrement})
	if volume.Peek() <= 30 {
		t.Errorf("incrementing the slider: %v", volume.Peek())
	}
	if tt.h.access.Focus != slider.ID {
		t.Error("the slider has no focus after incrementing it")
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessSetValue, Text: "Grace"})
	if name.Peek() != "Grace" {
		t.Errorf("setting the text field: %q", name.Peek())
	}
	if f := accessHaving(t, tt.h.access, RoleTextField, "Name"); f.Value != "Grace" || f.SelStart != 5 || f.SelEnd != 5 || tt.h.access.Focus != f.ID {
		t.Errorf("text field after setting it: %+v, focus %d", f, tt.h.access.Focus)
	}
	// Inserting text replaces the selection, as typing does: what
	// assistive technology and automation type with AXSelectedText.
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessSelectText, From: 0, To: 5})
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessInsertText, Text: "Ada"})
	if name.Peek() != "Ada" {
		t.Errorf("inserting over the selection: %q", name.Peek())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessInsertText, Text: " L."})
	if f := accessHaving(t, tt.h.access, RoleTextField, "Name"); name.Peek() != "Ada L." || f.SelStart != 6 || f.SelEnd != 6 {
		t.Errorf("inserting at the caret: %q, %+v", name.Peek(), f)
	}
}

// TestColumnHeaderShowsItsChildren checks that a column header keeps the
// buttons inside it in the tree, as ARIA's columnheader, whose children
// are not presentational, and is still named by its content (#1275); a
// table's headers are named by their titles alone, with nothing inside
// them.
func TestColumnHeaderShowsItsChildren(t *testing.T) {
	sorted := 0
	tt := NewTester(func() {
		Row().Role(RoleColumnHeader).Children(func() {
			Button("Sort").OnClick(func() { sorted++ })
			Button("Options").OnClick(func() {})
		})
	}, 300, 200)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tree := tt.h.access
	head := accessHaving(t, tree, RoleColumnHeader, "Sort")
	if head.Label != "Sort Options" {
		t.Errorf("the header is named %q", head.Label)
	}
	for _, name := range []string{"Sort", "Options"} {
		b := accessHaving(t, tree, RoleButton, name)
		if !inside(tree, b, head.ID) {
			t.Errorf("%s is not inside the header", name)
		}
		if b.States&platform.AccessFocusable == 0 || b.Actions&platform.ActionPress == 0 {
			t.Errorf("%s: %+v", name, b)
		}
	}
	sort := accessHaving(t, tree, RoleButton, "Sort")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: sort.ID, Action: platform.AccessPress})
	if sorted != 1 {
		t.Errorf("pressing Sort clicked it %d times", sorted)
	}

	cols := []TableColumn{{Title: "Name", Sortable: true}, {Title: "Kind"}}
	tt = NewTester(func() {
		Table([]string{"a.txt"}, func(s string) string { return s }, cols, func(s string, col int) { Text(s) }).
			Style(style.Height(style.Fill))
	}, 400, 300)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tree = tt.h.access
	for _, title := range []string{"Name", "Kind"} {
		h := accessNode(t, tree, RoleColumnHeader, title)
		for _, n := range tree.Nodes {
			if inside(tree, n, h.ID) {
				t.Errorf("the header %s holds %+v", title, n)
			}
		}
	}
}

// TestHeadingShowsItsChildren checks that a heading shows the button
// inside it, as an accordion's header does, while keeping its name and
// level, and that a name the app gives replaces the content's without
// hiding it.
func TestHeadingShowsItsChildren(t *testing.T) {
	open := NewSignal(false)
	label := NewSignal("")
	tt := NewTester(func() {
		Row().Role(RoleHeading).Level(3).Label(label).Children(func() {
			Button("Privacy").Expanded(open).OnClick(func() { open.Set(!open.Peek()) })
		})
	}, 300, 200)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tree := tt.h.access
	heading := accessHaving(t, tree, RoleHeading, "Privacy")
	if heading.Label != "Privacy" || heading.Level != 3 {
		t.Errorf("heading: %+v", heading)
	}
	button := accessHaving(t, tree, RoleButton, "Privacy")
	if !inside(tree, button, heading.ID) {
		t.Error("the button is not inside the heading")
	}
	if button.States&platform.AccessFocusable == 0 || button.Actions&platform.ActionPress == 0 {
		t.Errorf("button: %+v", button)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: button.ID, Action: platform.AccessPress})
	if !open.Peek() {
		t.Error("pressing the button did not open the section")
	}
	label.Set("Privacy settings")
	tt.Frame()
	tree = tt.h.access
	heading = accessHaving(t, tree, RoleHeading, "Privacy settings")
	if heading.Label != "Privacy settings" || heading.Level != 3 {
		t.Errorf("named heading: %+v", heading)
	}
	button = accessHaving(t, tree, RoleButton, "Privacy")
	if button.States&platform.AccessExpanded == 0 {
		t.Error("the button is not expanded after opening the section")
	}
}

// TestLinkShowsItsChildren checks that a link holding elements, as a card
// that is a link, shows the heading inside it while it is named by its
// content and keeps its press, as ARIA's links, whose children are not
// presentational.
func TestLinkShowsItsChildren(t *testing.T) {
	tt := NewTester(func() {
		Column().Role(RoleLink).Focusable().OnClick(func() {}).Children(func() {
			Text("Release notes").Role(RoleHeading).Level(3)
			Text("Summary text")
		})
	}, 300, 200)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tree := tt.h.access
	link := accessHaving(t, tree, RoleLink, "Release notes")
	if link.Label != "Release notes Summary text" || link.Actions&platform.ActionPress == 0 {
		t.Errorf("link: %+v", link)
	}
	heading := accessHaving(t, tree, RoleHeading, "Release notes")
	if heading.Level != 3 || !inside(tree, heading, link.ID) {
		t.Errorf("the heading is not inside the link: %+v", heading)
	}
	text := accessHaving(t, tree, RoleText, "Summary text")
	if !inside(tree, text, link.ID) {
		t.Errorf("the summary is not inside the link: %+v", text)
	}
}

// TestAccessibilityOfOverlays checks that a dialog is one to assistive
// technology, holding what is inside it.
func TestAccessibilityOfOverlays(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Button("Behind")
		Dialog(open, func(panel Element) {
			Text("Sure?")
			Button("OK")
		})
	}, 400, 300)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tree := tt.h.access
	dialog := accessHaving(t, tree, RoleDialog, "")
	ok := accessHaving(t, tree, RoleButton, "OK")
	for p := ok.Parent; ; p = tree.Nodes[p].Parent {
		if p < 0 {
			t.Fatal("the dialog's button is not inside it")
		}
		if tree.Nodes[p].ID == dialog.ID {
			break
		}
	}
}

// TestRole checks an element of the app's own given a role: a switch
// assistive technology presses as a click would, and one of RoleNone left
// out of the tree.
func TestRole(t *testing.T) {
	on := false
	tt := NewTester(func() {
		Box().Style(style.Width(20), style.Height(20)).Focusable().Role(RoleSwitch).Label("Wi-Fi").OnClick(func() { on = !on })
		Box().Style(style.Width(20), style.Height(20)).Label("hidden").Role(RoleNone)
	}, 100, 100)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	sw := accessHaving(t, tt.h.access, RoleSwitch, "Wi-Fi")
	for _, n := range tt.h.access.Nodes {
		if n.Label == "hidden" {
			t.Error("an element of RoleNone is in the tree")
		}
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: sw.ID, Action: platform.AccessPress})
	if !on {
		t.Error("pressing the custom switch did not click it")
	}
}

// TestRowNamedByLabels: a list's row is named by its content, an element
// inside it with a Label by the label rather than its texts, as the web
// names from content with a descendant's aria-label.
func TestRowNamedByLabels(t *testing.T) {
	tt := NewTester(func() {
		List([]int{0}, self, func(i int, r ListRow) {
			Row().Children(func() {
				Box().Label("Done").Children(func() { Text("✓") })
				Text("Write the report")
			})
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 320, 240)
	for _, n := range tt.accessTree().Nodes {
		if n.Role == RoleListItem {
			if n.Label != "Done Write the report" {
				t.Errorf("row named %q, want %q", n.Label, "Done Write the report")
			}
			return
		}
	}
	t.Error("no row for assistive technology")
}

// TestAccessSelectTextForgetsColumn checks that Up and Down after
// assistive technology selected text in a text area go from where it put
// the caret, not from the column a vertical move remembered before.
func TestAccessSelectTextForgetsColumn(t *testing.T) {
	v := NewSignal("aaaaaa\naaaaaa\naaaaaa")
	var in *TextAreaElement
	tt := NewTester(func() {
		in = TextArea(v)
		in.Style(style.Width(250)).AutoFocus()
	}, 300, 200)
	tt.e.handle(func() { in.SetTextSelection(0, 0) })
	tt.Frame()
	tt.Key(0, KeyDown)
	if start, end := in.TextSelection(); start != 7 || end != 7 {
		t.Fatalf("Down from 0 = %d–%d, want 7", start, end)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	area := accessNode(t, tt.h.access, platform.RoleTextField, "")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: area.ID, Action: platform.AccessSelectText, From: 12, To: 12})
	tt.Key(0, KeyDown)
	if start, end := in.TextSelection(); start != 19 || end != 19 {
		t.Fatalf("Down after selecting 12 = %d–%d, want 19", start, end)
	}
}

// TestTooltipAccessName checks that a RoleTooltip node is named by its
// contained text unless given an explicit Label, while keeping its
// children in the tree (#3259): for Element.Tooltip (including reactive
// updates), TooltipBase, and custom RoleTooltip elements.
func TestTooltipAccessName(t *testing.T) {
	tipText := NewSignal("Save the file")
	explicit := NewSignal("")
	tt := NewTester(func() {
		Column().Style(style.Padding(60, 20), style.Gap(12), style.Align(style.Start)).Children(func() {
			Button("Save").Tooltip(tipText)
			TooltipBase(Button("Custom"), "Save shortcut", func(tip Element) {
				tip.Label(explicit)
				Row().Children(func() {
					Text("Save")
					Text("⌘S")
				})
			})
			Box().Role(RoleTooltip).Children(func() { Text("Hover card") })
		})
	}, 400, 300)
	tt.UseScreenReader()
	if n, ok := tt.AccessByRole(RoleTooltip, "Hover card"); !ok || n.Name != "Hover card" {
		t.Fatalf("custom RoleTooltip: %+v (%v), want Hover card", n, ok)
	}
	if err := tt.Hover("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if n, ok := tt.AccessByRole(RoleTooltip, "Save the file"); !ok || n.Name != "Save the file" {
		t.Fatalf("Element.Tooltip: %+v (%v), want Save the file", n, ok)
	}
	tip := accessNode(t, tt.h.access, RoleTooltip, "Save the file")
	if text := accessNode(t, tt.h.access, RoleText, "Save the file"); !inside(tt.h.access, text, tip.ID) {
		t.Errorf("tooltip text is not inside the tooltip node: %+v", text)
	}
	tipText.Set("Saved")
	tt.Frame()
	if n, ok := tt.AccessByRole(RoleTooltip, "Saved"); !ok || n.Name != "Saved" {
		t.Fatalf("updated Element.Tooltip: %+v (%v), want Saved", n, ok)
	}
	if err := tt.Hover("Custom"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if n, ok := tt.AccessByRole(RoleTooltip, "Save ⌘S"); !ok || n.Name != "Save ⌘S" {
		t.Fatalf("TooltipBase from content: %+v (%v), want Save ⌘S", n, ok)
	}
	explicit.Set("Explicit tip")
	tt.Frame()
	if n, ok := tt.AccessByRole(RoleTooltip, "Explicit tip"); !ok || n.Name != "Explicit tip" {
		t.Fatalf("TooltipBase explicit label: %+v (%v), want Explicit tip", n, ok)
	}
}
