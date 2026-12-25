package ui

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// outlineFiles is a tree of paths: a directory's children, nil for a file.
var outlineFiles = map[string][]string{
	"src":       {"src/ui", "src/main.go"},
	"src/ui":    {"src/ui/list.go", "src/ui/tree.go"},
	"docs":      {},
	"README.md": nil,
}

func outlineKids(path string) []string { return outlineFiles[path] }

func baseName(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

func pathKey(p string) string { return p }

// arrowOf clicks the arrow of the row showing name, holding mods.
func arrowOf(t *testing.T, tt *Tester, name string, mods Modifiers) {
	t.Helper()
	r := textBox(tt, name)
	if r.W == 0 {
		t.Fatalf("no %q among %q", name, shownTexts(tt))
	}
	tt.HoldModifiers(mods)
	tt.ClickAt(Point{r.X - 10, r.Y + r.H/2})
	tt.HoldModifiers(0)
}

// TestTreeExpandAll checks the keys and clicks that open and close all
// inside an item, and that closing an item chooses it from a row inside.
func TestTreeExpandAll(t *testing.T) {
	sel := NewSignal("")
	open := NewSet[string]()
	roots := []string{"src", "docs", "README.md"}
	tt := NewTester(func() {
		Tree(roots, pathKey, outlineKids, func(p string, r TreeRow) { Text(baseName(p)) }).
			Expanded(open).Select(sel).RowLabel(baseName)
	}, 400, 400)
	if tt.HasText("main.go") {
		t.Fatal("a closed item shows its children")
	}
	// A click on the arrow opens; the row is not chosen.
	arrowOf(t, tt, "src", 0)
	if !open.PeekHas("src") || !tt.HasText("main.go") || sel.Peek() != "" {
		t.Fatalf("a click on the arrow: open %v, shows %q, chose %q", open.PeekHas("src"), shownTexts(tt), sel.Peek())
	}
	// Right opens the item chosen, then goes to its first child; Left goes
	// to the parent, then closes it; with treeAllMod(), all inside.
	tt.Click("ui")
	for _, step := range []struct {
		mods   Modifiers
		key    Key
		chosen string
		open   bool
	}{
		{0, KeyRight, "src/ui", true},
		{0, KeyRight, "src/ui/list.go", true},
		{0, KeyLeft, "src/ui", true},
		{0, KeyLeft, "src/ui", false},
		{0, KeyLeft, "src", false},
		{0, KeyLeft, "src", false},
		{treeAllMod(), KeyRight, "src", true},
	} {
		tt.Key(step.mods, step.key)
		if got := sel.Peek(); got != step.chosen || open.PeekHas("src/ui") != step.open {
			t.Fatalf("%v %v: chose %q, src/ui open %v", step.mods, step.key, got, open.PeekHas("src/ui"))
		}
	}
	// treeAllMod() opened all inside src, which closes with them.
	tt.Key(treeAllMod(), KeyLeft)
	if open.PeekHas("src") || open.PeekHas("src/ui") {
		t.Fatalf("all-Left left open %v %v", open.PeekHas("src"), open.PeekHas("src/ui"))
	}
	// A click on the arrow with treeAllMod() opens all inside too.
	arrowOf(t, tt, "src", treeAllMod())
	if !open.PeekHas("src/ui") || !tt.HasText("tree.go") {
		t.Fatalf("an all-click: src/ui open %v", open.PeekHas("src/ui"))
	}
	// Closing an item moves the choice to it from a row inside.
	tt.Click("tree.go")
	arrowOf(t, tt, "src", 0)
	if sel.Peek() != "src" || tt.HasText("tree.go") {
		t.Errorf("after closing src, chose %q", sel.Peek())
	}
	// Closing another leaves the choice.
	arrowOf(t, tt, "src", 0)
	tt.Click("README.md")
	arrowOf(t, tt, "src", 0)
	if sel.Peek() != "README.md" {
		t.Errorf("closing src chose %q", sel.Peek())
	}
	// Assistive technology: a tree of items with their levels, open or not.
	arrowOf(t, tt, "src", treeAllMod())
	tree := accessOn(tt)
	for _, want := range []struct {
		name  string
		level int
		state platform.AccessStates
	}{
		{"src", 1, platform.AccessExpandable | platform.AccessExpanded},
		{"ui", 2, platform.AccessExpandable | platform.AccessExpanded},
		{"list.go", 3, 0},
		{"docs", 1, platform.AccessExpandable},
		{"README.md", 1, 0},
	} {
		n := accessNode(t, tree, RoleTreeItem, want.name)
		if got := n.States & (platform.AccessExpandable | platform.AccessExpanded); n.Level != want.level || got != want.state {
			t.Errorf("%s: level %d, states %b", want.name, n.Level, got)
		}
	}
}

// Each level of a tree adds Indent before its rows' arrows, 16 DIPs by
// default.
func TestTreeIndent(t *testing.T) {
	for _, indent := range []float32{-1, 6} {
		tt := NewTester(func() {
			tr := Tree([]string{"src"}, pathKey, outlineKids, func(p string, r TreeRow) { Text(baseName(p)) }).
				Expanded(NewSet("src", "src/ui"))
			if indent >= 0 {
				tr.Indent(indent)
			}
		}, 400, 400)
		parent, child := textBox(tt, "ui"), textBox(tt, "list.go")
		want := indent
		if want < 0 {
			want = treeIndent
		}
		if got := child.X - parent.X; child.W == 0 || got != want {
			t.Errorf("Indent %v: the child %v right of its parent, want %v", indent, got, want)
		}
	}
}

// A Prefix makes the start of the rows, its Arrow opening them.
func TestTreePrefix(t *testing.T) {
	open := NewSet[string]()
	tt := NewTester(func() {
		Tree([]string{"src", "README.md"}, pathKey, outlineKids, func(p string, r TreeRow) { Text(baseName(p)) }).
			Expanded(open).Indent(20).RowLabel(baseName).
			Prefix(func(r TreeRow) {
				Box().Style(style.Width(10*float32(r.Depth())), style.NoShrink(true))
				r.Arrow().Style(style.Width(20), style.Height(28), style.NoShrink(true)).Children(func() {
					if r.HasChildren() {
						Text(func() string {
							if r.Expanded() {
								return "-"
							}
							return "+"
						})
					}
				})
			})
	}, 400, 400)
	if got := strings.Join(shownTexts(tt), " "); got != "+ src README.md" {
		t.Fatalf("shows %q", got)
	}
	if err := tt.Click("+"); err != nil {
		t.Fatal(err)
	}
	if !open.PeekHas("src") || !tt.HasText("main.go") || !tt.HasText("-") {
		t.Fatalf("a click on the prefix's arrow: %q", shownTexts(tt))
	}
	// The prefix indents, not Indent.
	if d := textBox(tt, "main.go").X - textBox(tt, "README.md").X; d != 10 {
		t.Errorf("main.go %v right of README.md", d)
	}
	if n := accessNode(t, accessOn(tt), RoleTreeItem, "src"); n.States&platform.AccessExpanded == 0 {
		t.Errorf("src: %+v", n)
	}
}

func TestOutlineTable(t *testing.T) {
	sel := NewSignal("")
	sort := NewSignal(SortOrder{Column: "Name"})
	open := NewSet[string]()
	roots := []string{"src", "docs", "README.md"}
	cols := []TableColumn{{Title: "Name", Sortable: true}, {Title: "Kind", Width: 100}}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			OutlineTable(roots, pathKey, outlineKids, cols, func(p string, col int) {
				switch {
				case col == 0:
					Text(baseName(p))
				case outlineFiles[p] != nil:
					Text("Folder")
				default:
					Text("File")
				}
			}).Sort(sort).Select(sel).Expanded(open).RowLabel(baseName)
		})
	}, 400, 400)
	tt.Click("src")
	tt.Key(0, KeyRight)
	tt.Key(0, KeyRight)
	tt.Key(0, KeyRight)
	if sel.Peek() != "src/ui" || !open.PeekHas("src/ui") || !tt.HasText("list.go") {
		t.Fatalf("chose %q, shows %q", sel.Peek(), shownTexts(tt))
	}
	// The first column is indented as its items are deep.
	if d := textBox(tt, "ui").X - textBox(tt, "src").X; d != treeIndent {
		t.Errorf("ui is %v right of src", d)
	}
	// The other columns are not.
	if a, b := textBox(tt, "Folder"), textBox(tt, "File"); a.X != b.X {
		t.Errorf("Folder at %v, File at %v", a.X, b.X)
	}
	tree := accessOn(tt)
	accessNode(t, tree, RoleColumnHeader, "Name")
	if n := accessNode(t, tree, RoleTreeItem, "ui"); n.Level != 2 || n.States&platform.AccessChecked == 0 || n.States&platform.AccessExpanded == 0 {
		t.Errorf("ui: %+v", n)
	}
	// Sorting is the app's, the header shows it.
	tt.Click("Name")
	if !sort.Peek().Descending {
		t.Error("a click on Name did not reverse the order")
	}
	// The keys of a table's rows close all inside too.
	tt.Click("ui")
	tt.Key(treeAllMod(), KeyLeft)
	tt.Key(0, KeyLeft)
	tt.Key(treeAllMod(), KeyLeft)
	if open.PeekLen() != 0 || sel.Peek() != "src" {
		t.Errorf("closing all: open %v, chose %q", open.PeekKeys(), sel.Peek())
	}
}

// TestTreeExpandBudget checks what opening an item costs: the rows it
// shows, not the others.
func TestTreeExpandBudget(t *testing.T) {
	var roots []*tnode
	for i := range 20 {
		roots = append(roots, dir(strings.Repeat("d", i+1), dir("a"), dir("b")))
	}
	open := NewSet[string]()
	tt := NewTester(func() {
		Tree(roots, func(n *tnode) string { return n.name }, func(n *tnode) []*tnode { return n.kids },
			func(n *tnode, r TreeRow) { Text(n.name) }).Expanded(open).RowHeight(24)
	}, 400, 2000)
	tt.Frame()
	before := tt.Stats()
	open.Add("ddd")
	tt.Frame()
	s := tt.Stats()
	// Two rows of five nodes: the row, the start, its indentation, the
	// arrow and the text.
	if n := s.Made - before.Made; n > 10 {
		t.Errorf("opening an item made %d nodes", n)
	}
	if n := s.Bindings - before.Bindings; n > 20 {
		t.Errorf("opening an item ran %d bindings", n)
	}
}

// Assistive technology opens and closes an item without choosing it.
func TestTreeExpandsForAssistiveTechnology(t *testing.T) {
	sel := NewSignal("README.md")
	open := NewSet[string]()
	tt := NewTester(func() {
		Tree([]string{"src", "README.md"}, pathKey, outlineKids, func(p string, r TreeRow) { Text(baseName(p)) }).
			Expanded(open).Select(sel).RowLabel(baseName)
	}, 400, 400)
	tree := accessOn(tt)
	act := func(a platform.AccessActionKind) {
		t.Helper()
		n := accessNode(t, tt.accessTree(), RoleTreeItem, "src")
		tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: a})
		tt.Frame()
	}
	accessNode(t, tree, RoleTreeItem, "src")
	act(platform.AccessExpand)
	if !open.PeekHas("src") || sel.Peek() != "README.md" || !tt.HasText("main.go") {
		t.Fatalf("expanding src: open %v, chose %q", open.PeekHas("src"), sel.Peek())
	}
	act(platform.AccessCollapse)
	if open.PeekHas("src") || sel.Peek() != "README.md" {
		t.Fatalf("collapsing src: open %v, chose %q", open.PeekHas("src"), sel.Peek())
	}
}

// A tree of a hundred thousand items under one makes the rows in view;
// End chooses the last, and the choice follows its item.
func TestOutlineBuildsWhatShows(t *testing.T) {
	sel := NewSignal(-1)
	open := NewSet[int]()
	const n = 100000
	kids := make([]int, n)
	for i := range kids {
		kids[i] = i + 1
	}
	made := 0
	var tr *TreeElement[int, int]
	tt := NewTester(func() {
		tr = Tree([]int{0}, self, func(item int) []int {
			if item == 0 {
				return kids
			}
			return nil
		}, func(item int, r TreeRow) {
			made++
			Textf("Item %d", item)
		}).Expanded(open).Select(sel)
	}, 400, 400)
	open.Add(0)
	tt.Frame()
	if len(tr.items) != n+1 || made == 0 || made > 40 {
		t.Fatalf("%d rows, made %d", len(tr.items), made)
	}
	tt.Click("Item 3")
	tt.Key(0, KeyEnd)
	if sel.Peek() != n || !tt.HasText(fmt.Sprintf("Item %d", n)) {
		t.Errorf("End chose %d", sel.Peek())
	}
	tt.Key(0, KeyHome)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	if sel.Peek() != 2 {
		t.Fatalf("Home, Down, Down chose %d", sel.Peek())
	}
}

// sbBigTree is a tree of folders of files, every folder open, as a
// change set of a work tree shown whole, with a count of the calls of
// children.
type sbBigTree struct {
	roots, kids []int
	files       int
	calls       int
	tester      *Tester
	tree        *TreeElement[int, int]
}

func sbNewBigTree(folders, files int) *sbBigTree {
	o := &sbBigTree{roots: make([]int, folders), kids: make([]int, folders*files), files: files}
	open := NewSet[int]()
	for i := range o.roots {
		o.roots[i] = i
		open.Add(i)
	}
	for i := range o.kids {
		o.kids[i] = folders + i
	}
	o.tester = NewTester(func() {
		o.tree = Tree(o.roots, self, o.children, func(item int, r TreeRow) { Textf("Item %d", item) }).Expanded(open)
	}, 400, 800)
	return o
}

func (o *sbBigTree) children(item int) []int {
	o.calls++
	if item < len(o.roots) {
		return o.kids[item*o.files : (item+1)*o.files]
	}
	return nil
}

// A tree keeps its rows while nothing they come from changes: scrolling a
// tree of thousands of open items calls children for none.
func TestOutlineKeepsRows(t *testing.T) {
	o := sbNewBigTree(1000, 20)
	tt := o.tester
	o.calls = 0
	for range 5 {
		tt.Scroll(Point{200, 400}, 0, 60)
	}
	if rows := 1000 * 21; o.calls != 0 || len(o.tree.items) != rows {
		t.Errorf("%d rows, %d calls of children in 5 frames, want %d and none", len(o.tree.items), o.calls, rows)
	}
}

// A tree shows what children returns as what children reads changes,
// in the next frame.
func TestOutlineWithoutGenerationFollowsChildren(t *testing.T) {
	tree := NewSignalFunc(map[string][]string{"a": {"a/1"}}, nil)
	var tr *TreeElement[string, string]
	tt := NewTester(func() {
		tr = Tree([]string{"a"}, pathKey, func(k string) []string { return tree.Get()[k] }, func(k string, r TreeRow) { Text(k) }).
			Expanded(NewSet("a"))
	}, 400, 400)
	tree.Set(map[string][]string{"a": {"a/1", "a/2"}})
	tt.Frame()
	if !tt.HasText("a/2") || len(tr.items) != 3 {
		t.Errorf("a new child: %d rows, shows %q", len(tr.items), shownTexts(tt))
	}
}

// A tree walks its items again when what is expanded, the roots or what
// children reads change, however they change.
func TestOutlineGeneration(t *testing.T) {
	tree := NewSignalFunc(map[string][]string{
		"a":   {"a/1", "a/b"},
		"a/b": {"a/b/1"},
		"c":   {"c/1"},
		"d":   {},
	}, nil)
	roots := NewSignalFunc([]string{"a", "c"}, nil)
	sel := NewSignal("")
	open := NewSet[string]()
	expanded := NewSignalFunc(open, func(a, b *Set[string]) bool { return a == b })
	var tr *TreeElement[string, string]
	tt := NewTester(func() {
		tr = Tree(roots, pathKey, func(k string) []string { return tree.Get()[k] }, func(k string, r TreeRow) { Text(k) }).
			Select(sel)
		Effect(func() { tr.Expanded(expanded.Get()) })
	}, 400, 400)
	rows := func(step string) {
		t.Helper()
		var got []string
		for _, en := range tr.items {
			got = append(got, en.item)
		}
		if shown := strings.Join(got, " "); shown != step[strings.IndexByte(step, ':')+2:] {
			t.Fatalf("%s: rows %s", step[:strings.IndexByte(step, ':')], shown)
		}
	}
	rows("at first: a c")
	// The arrow, the keys and the app open and close items.
	arrowOf(t, tt, "a", 0)
	rows("the arrow: a a/1 a/b c")
	tt.Click("a/b")
	tt.Key(0, KeyRight)
	rows("Right: a a/1 a/b a/b/1 c")
	open.Add("c")
	tt.Frame()
	rows("Add: a a/1 a/b a/b/1 c c/1")
	open.Delete("a")
	tt.Frame()
	rows("Delete: a c c/1")
	open.Clear()
	tt.Frame()
	rows("Clear: a c")
	// Another set in its place.
	other := NewSet("a")
	expanded.Set(other)
	tt.Frame()
	rows("another set: a a/1 a/b c")
	expanded.Set(NewSet[string]())
	tt.Frame()
	rows("an empty set: a c")
	// Other roots.
	roots.Set([]string{"c", "d", "a"})
	tt.Frame()
	rows("other roots: c d a")
	roots.Set([]string{"c", "a", "d"})
	tt.Frame()
	rows("roots reordered: c a d")
	roots.Set([]string{"c", "a"})
	tt.Frame()
	rows("fewer roots: c a")
	// What children reads changing.
	expanded.Peek().Add("c")
	tt.Frame()
	m := tree.Peek()
	m["c"] = []string{"c/1", "c/2"}
	tree.Set(maps.Clone(m))
	tt.Frame()
	rows("children changed: c c/1 c/2 a")
}

// The colors of the row chosen: SelectionColor and SelectionTextColor in
// place of the accent and AccentText, with the tree's arrow in
// SelectionTextColor; SelectionColor alone keeps the theme's Text on the
// row. SelectionColor stays in a window not drawn as active, where the
// accent fades, and in a tree without the focus, where the accent goes
// gray and SelectionTextColor with it.
func TestOutlineSelectionColors(t *testing.T) {
	gray, light := style.Hex("#3a3a3c"), style.Hex("#e5e5ea")
	for _, tc := range []struct {
		name        string
		color, text style.Color
		// bg and fg are the row's colors, unset for the accent and
		// AccentText.
		bg, fg style.Color
	}{
		{"by default", style.Color{}, style.Color{}, style.Palette.Accent, style.Palette.AccentText},
		{"SelectionColor", gray, style.Color{}, gray, style.Palette.Text},
		{"SelectionColor and SelectionTextColor", gray, light, gray, light},
		{"SelectionTextColor", style.Color{}, light, style.Palette.Accent, light},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sel := NewSignal("src")
			var tr *TreeElement[string, string]
			tt := NewTester(func() {
				Current().SetTheme(DarkTheme())
				Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					tr = Tree([]string{"src", "docs"}, pathKey, outlineKids, func(p string, r TreeRow) { Text(baseName(p)) }).
						Select(sel).Label("Files")
					if tc.color.IsSet() {
						tr.SelectionColor(tc.color)
					}
					if tc.text.IsSet() {
						tr.SelectionTextColor(tc.text)
					}
					Button("Elsewhere")
				})
			}, 300, 200)
			th := tt.e.theme
			tt.Focus("Files")
			row := nodeOfRow(tr.ListElement, 0)
			check := func(when string, bg, fg style.Color) {
				t.Helper()
				st := tt.e.style(row)
				ink := sbArrowInk(t, tt, row)
				if st.Background != bg || st.TextColor != fg || !sbNearer(ink, th.Resolve(fg), th.Resolve(style.Palette.TextMuted)) {
					t.Errorf("%s: the row is %v with text %v and its arrow %v; want %v with text and arrow %v", when, st.Background, st.TextColor, ink, bg, fg)
				}
			}
			check("in an active window", tc.bg, tc.fg)
			tt.SetWindowActive(false)
			r := tt.e.windowRect(tt.e.shownBox(row))
			want := th.Resolve(tc.bg)
			if !tc.color.IsSet() {
				want = th.Resolve(th.InactiveAccent)
			}
			if got := themePixel(tt, r.X+r.W-4, r.Y+r.H/2); got != want {
				t.Errorf("in an inactive window: the row paints %v, want %v", got, want)
			}
			tt.SetWindowActive(true)
			tt.Click("Elsewhere")
			// Without the focus: SelectionColor stays, with SelectionTextColor
			// or the theme's Text; the accent goes gray, with the text's own
			// color and a muted arrow, SelectionTextColor or not.
			st := tt.e.style(row)
			ink := sbArrowInk(t, tt, row)
			switch {
			case tc.color.IsSet():
				if st.Background != tc.color || st.TextColor != tc.fg || !sbNearer(ink, th.Resolve(tc.fg), th.Resolve(style.Palette.TextMuted)) {
					t.Errorf("without the focus: the row is %v with text %v and its arrow %v; want %v with text and arrow %v", st.Background, st.TextColor, ink, tc.color, tc.fg)
				}
			default:
				if st.Background != style.Palette.SurfacePressed || st.TextColor.IsSet() || !sbNearer(ink, th.Resolve(style.Palette.TextMuted), th.Resolve(tc.fg)) {
					t.Errorf("without the focus: the row is %v with text %v and its arrow %v; want the gray, the text's own color and a muted arrow", st.Background, st.TextColor, ink)
				}
			}
		})
	}
}

// A leaf cannot expand for assistive technology, an item with children
// can, and a tree's item expands and collapses without being chosen.
func TestOutlineExpandsForAssistiveTechnology(t *testing.T) {
	sel := NewSignal("")
	open := NewSet[string]()
	tt := NewTester(func() {
		Tree([]string{"src", "README.md"}, pathKey, outlineKids, func(p string, r TreeRow) { Text(baseName(p)) }).
			Expanded(open).Select(sel).RowLabel(baseName)
	}, 400, 400)
	tree := accessOn(tt)
	if n := accessNode(t, tree, RoleTreeItem, "README.md"); n.Actions&platform.ActionExpand != 0 {
		t.Errorf("a file can expand: %+v", n)
	}
	n := accessNode(t, tree, RoleTreeItem, "src")
	if n.Actions&platform.ActionExpand == 0 {
		t.Fatalf("src cannot expand: %+v", n)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessExpand})
	tt.Frame()
	if !open.PeekHas("src") || sel.Peek() != "" || !tt.HasText("main.go") {
		t.Fatalf("expanding src: open %v, chose %q", open.PeekHas("src"), sel.Peek())
	}
}

// A List's hooks keep a tree's chain going, and RowStyle and Prefix keep
// each other's row style, whichever is set first.
func TestTreeRowStyleWithPrefix(t *testing.T) {
	red := style.RGB(200, 0, 0)
	prefix := func(r TreeRow) {
		Box().Style(style.Width(10*float32(r.Depth())), style.NoShrink(true))
		r.Arrow().Style(style.Width(20), style.Height(28), style.NoShrink(true))
	}
	show := func(build func(t *TreeElement[string, string]) *TreeElement[string, string]) (*Tester, *TreeElement[string, string]) {
		var tree *TreeElement[string, string]
		tt := NewTester(func() {
			tree = build(Tree([]string{"src", "README.md"}, pathKey, outlineKids, func(p string, r TreeRow) { Text(baseName(p)) }))
		}, 400, 400)
		return tt, tree
	}
	tt, _ := show(func(t *TreeElement[string, string]) *TreeElement[string, string] { return t.Prefix(prefix) })
	want := textBox(tt, "README.md").X
	for name, build := range map[string]func(t *TreeElement[string, string]) *TreeElement[string, string]{
		"RowStyle, then Prefix": func(t *TreeElement[string, string]) *TreeElement[string, string] {
			return t.MoveAnimation(Snappy).EstimatedRowHeight(28).Overscan(3).RowStyle(style.Background(red)).Prefix(prefix)
		},
		"Prefix, then RowStyle": func(t *TreeElement[string, string]) *TreeElement[string, string] {
			return t.Prefix(prefix).RowStyle(style.Background(red)).MoveAnimation(Snappy).Indent(20)
		},
	} {
		tt, tree := show(build)
		if bg := tt.e.style(nodeOfRow(tree.ListElement, 1)).Background; bg != red {
			t.Errorf("%s: a row is on %v", name, bg)
		}
		if x := textBox(tt, "README.md").X; x != want {
			t.Errorf("%s: README.md at %v, with Prefix alone at %v", name, x, want)
		}
	}
}

// SelectionColor and SelectionTextColor keep the rows' RowStyle, in a
// list and in a tree with a Prefix, whichever is set first.
func TestRowStyleKeptBySelectionColor(t *testing.T) {
	red, gray := style.RGB(200, 0, 0), style.RGB(90, 90, 90)
	var list *ListElement[int, int]
	tt := NewTester(func() {
		list = List(ints(3), self, func(i int, r ListRow) { Textf("Row %d", i) }).
			RowStyle(style.Background(red)).SelectionColor(gray).SelectionTextColor(gray)
	}, 300, 200)
	if bg := tt.e.style(nodeOfRow(list, 1)).Background; bg != red {
		t.Errorf("a list's row is on %v after SelectionColor", bg)
	}
	var tree *TreeElement[string, string]
	tt = NewTester(func() {
		tree = Tree([]string{"src", "README.md"}, pathKey, outlineKids, func(p string, r TreeRow) { Text(baseName(p)) }).
			RowStyle(style.Background(red)).Prefix(func(r TreeRow) { r.Arrow() })
		tree.SelectionColor(gray)
	}, 400, 400)
	if bg := tt.e.style(nodeOfRow(tree.ListElement, 1)).Background; bg != red {
		t.Errorf("a tree's row is on %v after SelectionColor", bg)
	}
}
