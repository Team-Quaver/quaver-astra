package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// sbNode is an item of a tree a TreeBase test lays out itself.
type sbNode struct {
	name string
	kids []*sbNode
}

// TestTreeBase makes a tree of its own rows on TreeBase: the keys of a
// tree choose and open and close its items, the tree is one stop of Tab,
// and assistive technology sees its items' levels, states and places.
func TestTreeBase(t *testing.T) {
	roots := []*sbNode{
		{name: "src", kids: []*sbNode{
			{name: "main.go"},
			{name: "cmd", kids: []*sbNode{{name: "tool.go"}}},
			{name: "mux.go"},
		}},
		{name: "go.mod"},
		{name: "go.sum"},
	}
	sel := NewSignal("")
	open := NewSet[string]()
	depths := map[string]int{}
	tt := NewTester(func() {
		Column().Children(func() {
			Button("Before")
			TreeBase(roots, func(n *sbNode) string { return n.name }, func(n *sbNode) []*sbNode { return n.kids },
				func(n *sbNode, r TreeRow) {
					depths[n.name] = r.Depth()
					Row().Style(style.Height(20), style.Padding(0, 0, 0, 16*float32(r.Depth()))).Children(func() {
						if r.HasChildren() {
							Box().Label(n.name+" arrow").Style(style.Width(16), style.Height(16)).OnClick(r.Toggle)
						}
						Text(n.name)
					})
				}).Expanded(open).Select(sel).RowLabel(func(n *sbNode) string { return n.name }).Label("Files")
			Button("After")
		})
	}, 400, 400)
	if tt.HasText("main.go") {
		t.Fatalf("a closed item shows its children: %q", tt.Texts())
	}
	// One stop of Tab.
	tt.Click("Before")
	tt.Key(0, KeyTab)
	if !tt.Focused("Files") {
		t.Fatal("Tab from Before did not go to the tree")
	}
	tt.Key(0, KeyDown)
	if sel.Peek() != "src" {
		t.Fatalf("Down in the tree chose %q", sel.Peek())
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyTab)
	if !tt.Focused("After") {
		t.Fatal("Tab from the tree did not leave it")
	}
	tt.Key(Shift, KeyTab)
	if !tt.Focused("Files") || sel.Peek() != "go.mod" {
		t.Fatalf("Shift-Tab did not go back to the tree, with go.mod chosen: %q", sel.Peek())
	}
	// The choice follows its item as an item above it opens.
	open.Add("src")
	tt.Frame()
	if !tt.HasText("mux.go") || sel.Peek() != "go.mod" {
		t.Fatalf("src opened shows %q, chose %q", tt.Texts(), sel.Peek())
	}
	// A click on an arrow of the app's own closes it.
	tt.Click("src arrow")
	if open.PeekHas("src") || tt.HasText("mux.go") {
		t.Fatal("a click on src's arrow left it open")
	}
	tt.Click("src arrow")
	if depths["src"] != 0 || depths["cmd"] != 1 || depths["go.mod"] != 0 {
		t.Errorf("depths %v", depths)
	}
	tt.Focus("Files")
	for _, step := range []struct {
		key  Key
		want string
	}{
		{KeyHome, "src"},
		{KeyUp, "src"},
		{KeyDown, "main.go"},
		{KeyDown, "cmd"},
		{KeyRight, "cmd"}, // opens it
		{KeyRight, "tool.go"},
		{KeyRight, "tool.go"},
		{KeyLeft, "cmd"},
		{KeyLeft, "cmd"}, // closes it
		{KeyDown, "mux.go"},
		{KeyLeft, "src"},
		{KeyEnd, "go.sum"},
		{KeyDown, "go.sum"},
	} {
		tt.Key(0, step.key)
		if sel.Peek() != step.want {
			t.Fatalf("%v chose %q, not %s", step.key, sel.Peek(), step.want)
		}
	}
	if open.PeekHas("cmd") || tt.HasText("tool.go") {
		t.Error("Left on the open cmd left it open")
	}
	// Typing the first letters: the same letter again goes on to the next
	// item, more letters to the first starting with them, round.
	for _, step := range []struct {
		key  Key
		want string
	}{{KeyM, "main.go"}, {KeyM, "mux.go"}, {KeyM, "main.go"}} {
		tt.Key(0, step.key)
		if sel.Peek() != step.want {
			t.Fatalf("typing %v chose %q, not %s", step.key, sel.Peek(), step.want)
		}
	}
	tt.Advance(2 * time.Second)
	tt.Key(0, KeyG)
	tt.Key(0, KeyO)
	if sel.Peek() != "go.mod" {
		t.Fatalf("typing go chose %q", sel.Peek())
	}
	tt.Advance(2 * time.Second)
	tt.Key(0, KeyM)
	tt.Key(0, KeyU)
	if sel.Peek() != "mux.go" {
		t.Fatalf("typing mu chose %q", sel.Peek())
	}
	// Assistive technology: a tree of items with their levels, open or
	// not, and their places among their siblings.
	tree := accessOn(tt)
	if n := accessNode(t, tree, RoleTree, "Files"); n.Role != platform.RoleTree {
		t.Errorf("the tree: %+v", n)
	}
	for _, want := range []struct {
		name      string
		level     int
		state     platform.AccessStates
		pos, size int
	}{
		{"src", 1, platform.AccessExpandable | platform.AccessExpanded, 1, 3},
		{"main.go", 2, 0, 1, 3},
		{"cmd", 2, platform.AccessExpandable, 2, 3},
		{"go.sum", 1, 0, 3, 3},
	} {
		n := accessNode(t, tree, RoleTreeItem, want.name)
		if got := n.States & (platform.AccessExpandable | platform.AccessExpanded); n.Level != want.level || got != want.state {
			t.Errorf("%s: level %d, states %b", want.name, n.Level, got)
		}
		if n.PosInSet != want.pos || n.SetSize != want.size {
			t.Errorf("%s: item %d of %d, want %d of %d", want.name, n.PosInSet, n.SetSize, want.pos, want.size)
		}
	}
	// It opens and closes them as the keys do.
	n := accessNode(t, tree, RoleTreeItem, "cmd")
	if n.Actions&platform.ActionExpand == 0 {
		t.Fatalf("cmd cannot expand: %+v", n)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessExpand})
	tt.Frame()
	if !open.PeekHas("cmd") || !tt.HasText("tool.go") {
		t.Error("expanding cmd for assistive technology")
	}
}

// TestTreeKeys checks a Tree's keys: Home, End and typing the first
// letters choose, and the tree is one stop of Tab.
func TestTreeKeys(t *testing.T) {
	sel := NewSignal("")
	tt := NewTester(func() {
		Column().Children(func() {
			Tree([]*tnode{dir("lib", dir("util.go"), dir("zip.go")), dir("README.md")},
				func(n *tnode) string { return n.name }, func(n *tnode) []*tnode { return n.kids },
				func(n *tnode, r TreeRow) { Text(n.name) }).
				Expanded(NewSet("lib")).Select(sel).RowLabel(func(n *tnode) string { return n.name })
			Button("After")
		})
	}, 400, 300)
	tt.Click("util.go")
	for _, step := range []struct {
		key  Key
		want string
	}{{KeyEnd, "README.md"}, {KeyHome, "lib"}, {KeyZ, "zip.go"}, {KeyR, "README.md"}} {
		tt.Advance(2 * time.Second) // apart, not one word
		tt.Key(0, step.key)
		if sel.Peek() != step.want {
			t.Fatalf("%v chose %q, not %s", step.key, sel.Peek(), step.want)
		}
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("After") {
		t.Fatal("Tab did not leave the tree")
	}
}

// TestOutlinePrefix leaves the start of a tree's rows to the app: its
// arrow opens and closes the item, at the depth it says, and the tree adds
// no indentation or arrow of its own; an empty folder, whose children are
// none but not nil, has an arrow too.
func TestOutlinePrefix(t *testing.T) {
	open := NewSet[string]()
	tt := NewTester(func() {
		Tree([]string{"src", "docs", "README.md"}, pathKey, outlineKids, func(p string, r TreeRow) { Text(baseName(p)) }).
			Expanded(open).RowLabel(baseName).
			Prefix(func(r TreeRow) {
				Box().Style(style.Width(12*float32(r.Depth())), style.NoShrink(true))
				a := r.Arrow().Style(style.Width(16), style.Height(16), style.NoShrink(true))
				if r.HasChildren() {
					a.Label(func() string {
						if r.Expanded() {
							return fmt.Sprint("close ", r.Depth())
						}
						return fmt.Sprint("open ", r.Depth())
					})
				}
			})
	}, 400, 400)
	src := textBox(tt, "src")
	arrow, _ := tt.Find("open 0")
	if src.X != arrow.X+16 {
		t.Errorf("src's text at %v, its arrow at %v: want the text right after the 16-wide arrow", src.X, arrow.X)
	}
	if err := tt.Click("open 0"); err != nil {
		t.Fatal(err)
	}
	if !open.PeekHas("src") || !tt.HasText("main.go") {
		t.Fatalf("a click on the Prefix's arrow: open %v, texts %q", open.PeekHas("src"), tt.Texts())
	}
	if ui := textBox(tt, "ui"); ui.X != src.X+12 {
		t.Errorf("src/ui's text at %v, src's at %v: want its prefix 12 wider", ui.X, src.X)
	}
	if err := tt.Click("close 0"); err != nil {
		t.Fatal(err)
	}
	if open.PeekHas("src") || tt.HasText("main.go") {
		t.Fatal("a second click on the arrow left src open")
	}
	// Assistive technology opens and closes it as before.
	n := accessNode(t, accessOn(tt), RoleTreeItem, "docs")
	if n.Level != 1 || n.States&platform.AccessExpandable == 0 {
		t.Errorf("docs: %+v", n)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessExpand})
	tt.Frame()
	if !open.PeekHas("docs") {
		t.Error("expanding docs for assistive technology")
	}
}
