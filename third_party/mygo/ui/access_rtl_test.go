package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"

	"github.com/egoist/mygo/style"
)

// RoleNone leaves out a clickable element, but not its text; a Divider
// reads as a separator; a progress bar tells its value as it changes.
func TestAccessRoleNoneDividerProgress(t *testing.T) {
	p := NewSignal(0.25)
	tt := NewTester(func() {
		Box().OnClick(func() {}).Role(RoleNone).Children(func() { Text("Inside") })
		Divider()
		ProgressBar(p).Label("Load")
	}, 300, 200)
	tree := accessOn(tt)
	for _, n := range tree.Nodes {
		if n.Role == platform.RoleGroup || n.Role == platform.RoleButton {
			t.Errorf("the box of RoleNone reads as %v", n.Role)
		}
	}
	if _, ok := tt.AccessNamed("Inside"); !ok {
		t.Error("the text inside the box of RoleNone is gone")
	}
	found := false
	for _, n := range tree.Nodes {
		found = found || n.Role == platform.RoleSeparator
	}
	if !found {
		t.Error("no separator")
	}
	p.Set(0.75)
	tt.Frame()
	if n := accessNode(t, tt.accessTree(), RoleProgress, "Load"); n.Now != 0.75 {
		t.Errorf("the progress bar reads %v, want 0.75", n.Now)
	}
}

// TreeBase's rows tell whether their items are expanded, without an
// arrow, and assistive technology expands them.
func TestTreeBaseExpanded(t *testing.T) {
	type node struct {
		name string
		kids []*node
	}
	root := &node{name: "root", kids: []*node{{name: "leaf"}}}
	tt := NewTester(func() {
		TreeBase([]*node{root}, func(n *node) string { return n.name }, func(n *node) []*node { return n.kids },
			func(n *node, r TreeRow) { Text(n.name) })
	}, 300, 300)
	tree := accessOn(tt)
	info, ok := tt.AccessByRole(RoleTreeItem, "root")
	if !ok || !info.Expandable || info.Expanded {
		t.Fatalf("root: %+v", info)
	}
	n := accessNode(t, tree, RoleTreeItem, "root")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessExpand})
	if !tt.HasText("leaf") {
		t.Error("assistive technology did not expand root")
	}
}

// Tabs are one stop of Tab, on the tab chosen; a focus group passes over
// what is invisible.
func TestTabsOneTabStopAndInvisibleGroupMembers(t *testing.T) {
	sel := NewSignal(1)
	tt := NewTester(func() {
		Button("Before")
		Tabs(sel, "One", "Two", "Three")
		Button("After")
		Row().FocusGroup(Horizontal).Children(func() {
			Button("G1")
			Button("G2").Style(style.Invisible(true))
			Button("G3")
		})
	}, 600, 200)
	tt.Focus("Before")
	tt.Key(0, KeyTab)
	if !tt.Focused("Two") {
		t.Fatal("Tab does not go to the tab chosen")
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("After") {
		t.Error("Tab stops at another tab")
	}
	tt.Focus("G1")
	tt.Key(0, KeyRight)
	if !tt.Focused("G3") {
		t.Error("Right in the group does not pass over the invisible G2")
	}
}

// Right to left, the arrows of a toolbar and a tree go the way they
// show.
func TestLineKeysRightToLeft(t *testing.T) {
	type node struct {
		name string
		kids []*node
	}
	root := &node{name: "root", kids: []*node{{name: "leaf"}}}
	tt := NewTester(func() {
		Toolbar(func() {
			Button("One")
			Button("Two")
		})
		Tree([]*node{root}, func(n *node) string { return n.name }, func(n *node) []*node { return n.kids },
			func(n *node, r TreeRow) { Text(n.name) }).Select(NewSignal("")).Label("Files")
	}, 600, 300)
	tt.SetDirection(RightToLeft)
	tt.Focus("One")
	tt.Key(0, KeyLeft)
	if !tt.Focused("Two") {
		t.Error("Left, right to left, does not go on along the toolbar")
	}
	tt.Click("root")
	tt.Key(0, KeyLeft)
	if !tt.HasText("leaf") {
		t.Error("Left, right to left, does not open the tree's item")
	}
}

// Right to left, a calendar's days run from the right, and Left goes to
// the day after, as the time's segments and a menu's submenu follow.
func TestCalendarRightToLeft(t *testing.T) {
	day := NewSignal(time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC))
	tt := NewTester(func() { Calendar(day) }, 400, 400)
	tt.SetDirection(RightToLeft)
	a, _ := tt.Find("October 20, 2026")
	b, _ := tt.Find("October 21, 2026")
	if b.X >= a.X {
		t.Fatalf("right to left, the 21st at %v is not left of the 20th at %v", b, a)
	}
	tt.Click("October 20, 2026")
	tt.Key(0, KeyLeft)
	if got := day.Peek().Format("2006-01-02"); got != "2026-10-21" {
		t.Errorf("Left chose %s, want 2026-10-21", got)
	}
}
