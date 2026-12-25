package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// accessNode returns the node of role labeled label.
func accessNode(t *testing.T, tree *platform.AccessTree, role AccessRole, label string) platform.AccessNode {
	t.Helper()
	for _, n := range tree.Nodes {
		if n.Role == role && n.Label == label {
			return n
		}
	}
	t.Fatalf("no node of role %v labeled %q", role, label)
	return platform.AccessNode{}
}

type file struct {
	id   int
	name string
	size int
}

// fileTable is a table of files, sorted as sort says.
func fileTable(files []file, sort *Signal[SortOrder], sel *Signal[int], cols []TableColumn) func() {
	return func() {
		sorted := NewMemoFunc(func() []file {
			s := sort.Get()
			out := slices.Clone(files)
			slices.SortStableFunc(out, func(a, b file) int {
				d := 0
				switch s.Column {
				case "Name":
					d = strings.Compare(a.name, b.name)
				case "Size":
					d = cmp.Compare(a.size, b.size)
				}
				if s.Descending {
					d = -d
				}
				return d
			})
			return out
		}, nil)
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10)).Children(func() {
			Table(sorted, func(f file) int { return f.id }, cols, func(f file, col int) {
				switch col {
				case 0:
					Text(f.name)
				case 1:
					Text("Document")
				case 2:
					Textf("%d KB", f.size)
				}
			}).Sort(sort).Select(sel)
		})
	}
}

var files = []file{{1, "b.txt", 30}, {2, "a.txt", 10}, {3, "c.txt", 20}}

func TestTableSort(t *testing.T) {
	sort := NewSignal(SortOrder{Column: "Size"})
	sel := NewSignal(0)
	cols := []TableColumn{{Title: "Name", Sortable: true}, {Title: "Kind", Width: 100}, {Title: "Size", Width: 80, Align: style.End, Sortable: true}}
	tt := NewTester(fileTable(files, sort, sel, cols), 500, 300)
	names := func() []string {
		var out []string
		for _, s := range tt.Texts() {
			if strings.HasSuffix(s, ".txt") {
				out = append(out, s)
			}
		}
		return out
	}
	if got := names(); !slices.Equal(got, []string{"a.txt", "c.txt", "b.txt"}) {
		t.Errorf("sorted by size: %q", got)
	}
	if n := accessNode(t, tt.accessTree(), RoleColumnHeader, "Size"); n.States&platform.AccessSortAscending == 0 {
		t.Errorf("the column sorted by: %+v", n)
	}
	tt.Click("Name")
	if sort.Peek() != (SortOrder{Column: "Name"}) {
		t.Fatalf("a click on Name: %+v", sort.Peek())
	}
	tt.Click("Name")
	if sort.Peek() != (SortOrder{Column: "Name", Descending: true}) {
		t.Fatalf("a second click on Name: %+v", sort.Peek())
	}
	if got := names(); !slices.Equal(got, []string{"c.txt", "b.txt", "a.txt"}) {
		t.Errorf("sorted by name, descending: %q", got)
	}
	tree := tt.accessTree()
	if n := accessNode(t, tree, RoleColumnHeader, "Name"); n.States&platform.AccessSortDescending == 0 {
		t.Errorf("Name, sorted descending: %+v", n)
	}
	if n := accessNode(t, tree, RoleColumnHeader, "Size"); n.States&(platform.AccessSortAscending|platform.AccessSortDescending) != 0 {
		t.Errorf("Size, no longer sorted by: %+v", n)
	}
	if got := sortArrows(tt); !slices.Equal(got, []string{"▼"}) {
		t.Errorf("the arrows showing the order: %q", got)
	}
	// A column that does not sort.
	tt.Click("Kind")
	if sort.Peek() != (SortOrder{Column: "Name", Descending: true}) || sel.Peek() != 0 {
		t.Errorf("a click on Kind: %+v, chose %d", sort.Peek(), sel.Peek())
	}
	// Rows: a click chooses, the keys move, and the choice follows its
	// item as the rows are sorted again.
	tt.Click("b.txt")
	tt.Key(0, KeyDown)
	if sel.Peek() != 2 {
		t.Errorf("chose %d, want a.txt's 2", sel.Peek())
	}
	tt.Click("Name")
	tt.Key(0, KeyUp)
	if sel.Peek() != 2 {
		t.Errorf("Up from a.txt, the first: chose %d", sel.Peek())
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestTableColumns(t *testing.T) {
	cols := []TableColumn{{Title: "Name"}, {Title: "Kind", Width: 100, MinWidth: 60}, {Title: "Size", Width: 80, Align: style.End}}
	tt := NewTester(fileTable(files, NewSignal(SortOrder{}), NewSignal(0), cols), 500, 300)
	head := func(title string) platform.RectF {
		return accessNode(t, tt.accessTree(), RoleColumnHeader, title).Bounds
	}
	// 480 inside the padding: Name takes what Kind, Size and the room of
	// the rows' scroll bar after them leave.
	room := float64(ScrollbarStyle{}.Resolve(tt.e.theme).TrackWidth)
	if n, k, s := head("Name"), head("Kind"), head("Size"); n.W != 300-room || k.W != 100 || s.W != 80 || k.X != n.X+n.W {
		t.Fatalf("headers %v %v %v", n, k, s)
	}
	// The cells line up under their headers, and End puts them at the end.
	kb, sb := head("Kind"), head("Size")
	doc, _ := tt.Find("Document")
	size, _ := tt.Find("10 KB")
	if float64(doc.X) != kb.X+10 || abs32(size.X+size.W-float32(sb.X+sb.W-10)) > 0.01 {
		t.Errorf("Document at %v under %v, 10 KB at %v under %v", doc, kb, size, sb)
	}
	// Dragging the right edge of Kind's header.
	edge, y := float32(kb.X+kb.W)-2, float32(kb.Y+kb.H/2)
	tt.Drag(Point{edge, y}, Point{edge + 30, y})
	if k, n := head("Kind"), head("Name"); k.W != 130 || n.W != 300-room || float32(k.X+k.W)-2 != edge+30 {
		t.Fatalf("dragged 30 DIPs wider: Kind %v, Name %v", k, n)
	}
	if doc2, _ := tt.Find("10 KB"); doc2.X != size.X+30 {
		t.Errorf("the cells did not follow: %v", doc2)
	}
	// No narrower than its least.
	edge += 30
	tt.Drag(Point{edge, y}, Point{edge - 130, y})
	if w := head("Kind").W; w != 60 {
		t.Errorf("dragged narrower than its least: %v", w)
	}
	// Assistive technology: a table, its header, rows of cells.
	tree := tt.accessTree()
	roles := map[AccessRole]int{}
	for _, n := range tree.Nodes {
		roles[n.Role]++
	}
	if roles[RoleTable] != 1 || roles[RoleColumnHeader] != 3 || roles[RoleRow] != 4 || roles[RoleCell] != 9 {
		t.Errorf("roles %v", roles)
	}
}

// node is an item of a tree.
type tnode struct {
	name string
	kids []*tnode
}

func dir(name string, kids ...*tnode) *tnode { return &tnode{name, kids} }

func TestTree(t *testing.T) {
	roots := []*tnode{
		dir("lib", dir("util.go"), dir("zip", dir("deflate.go"), dir("inflate.go"))),
		dir("README.md"),
	}
	sel := NewSignal("")
	open := NewSet("lib")
	activated := ""
	tt := NewTester(func() {
		Tree(roots, func(n *tnode) string { return n.name }, func(n *tnode) []*tnode { return n.kids },
			func(n *tnode, r TreeRow) { Text(n.name) }).
			Expanded(open).Select(sel).RowLabel(func(n *tnode) string { return n.name }).
			OnActivate(func(n *tnode) { activated = n.name })
	}, 400, 300)
	names := func() string {
		var out []string
		for _, s := range tt.Texts() {
			if s != "" {
				out = append(out, s)
			}
		}
		return strings.Join(out, " ")
	}
	if got := names(); got != "lib util.go zip README.md" {
		t.Errorf("shows %q", got)
	}
	// Indented by depth.
	lib, util := textBox(tt, "lib"), textBox(tt, "util.go")
	if util.X != lib.X+treeIndent {
		t.Errorf("util.go at %v under lib at %v", util.X, lib.X)
	}
	tt.Click("util.go")
	for _, step := range []struct {
		key   Key
		want  string
		shows string
	}{
		{KeyDown, "zip", ""},
		{KeyRight, "zip", "lib util.go zip deflate.go inflate.go README.md"},
		{KeyRight, "deflate.go", ""},
		{KeyLeft, "zip", ""},
		{KeyLeft, "zip", "lib util.go zip README.md"},
		{KeyLeft, "lib", ""},
		{KeyLeft, "lib", "lib README.md"},
		{KeyEnd, "README.md", ""},
		{KeyHome, "lib", ""},
		{KeyR, "README.md", ""},
	} {
		tt.Key(0, step.key)
		if sel.Peek() != step.want {
			t.Fatalf("%v chose %q, not %q", step.key, sel.Peek(), step.want)
		}
		if step.shows != "" && names() != step.shows {
			t.Fatalf("%v: shows %q, not %q", step.key, names(), step.shows)
		}
	}
	tt.Key(0, KeyEnter)
	if activated != "README.md" {
		t.Errorf("Enter activated %q", activated)
	}
	// A click on the arrow opens the item, and leaves the choice.
	lib = textBox(tt, "lib")
	tt.ClickAt(Point{lib.X - 4 - 8, lib.Center().Y})
	if !open.PeekHas("lib") || sel.Peek() != "README.md" || names() != "lib util.go zip README.md" {
		t.Errorf("the arrow: open %v, chose %q, shows %q", open.PeekHas("lib"), sel.Peek(), names())
	}
	// Assistive technology: items with their levels and places.
	tree := tt.accessTree()
	if n := accessNode(t, tree, RoleTreeItem, "zip"); n.Level != 2 || n.PosInSet != 2 || n.SetSize != 2 || n.States&platform.AccessExpandable == 0 || n.States&platform.AccessExpanded != 0 {
		t.Errorf("zip: %+v", n)
	}
	if n := accessNode(t, tree, RoleTreeItem, "lib"); n.Level != 1 || n.States&platform.AccessExpanded == 0 {
		t.Errorf("lib: %+v", n)
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestTreeOfMany(t *testing.T) {
	// 1,000 folders of 1,000 files, all open: a million rows, of which
	// those in view are made.
	var roots []*tnode
	keys := []string{}
	for i := range 1000 {
		d := &tnode{name: fmt.Sprint("dir ", i)}
		for j := range 1000 {
			d.kids = append(d.kids, &tnode{name: fmt.Sprint("file ", i, ".", j)})
		}
		roots = append(roots, d)
		keys = append(keys, d.name)
	}
	var tr *TreeElement[*tnode, string]
	tt := NewTester(func() {
		tr = Tree(roots, func(n *tnode) string { return n.name }, func(n *tnode) []*tnode { return n.kids },
			func(n *tnode, r TreeRow) { Text(n.name) }).Expanded(NewSet(keys...)).RowHeight(24)
	}, 400, 600)
	if n := len(tr.items); n != 1_001_000 {
		t.Fatalf("%d rows", n)
	}
	if n := len(tr.v.rows); n > 30 {
		t.Errorf("%d rows made", n)
	}
	tr.ScrollTo(500_500, style.Start)
	tt.Frame()
	if !tt.HasText("file 499.999") {
		t.Errorf("scrolled to row 500,500: %q", tt.Texts()[:4])
	}
}

func TestGridView(t *testing.T) {
	const n = 10000
	items := ints(n)
	sel := NewSignal(-1)
	opened, made := -1, 0
	var g *GridElement[int, int]
	tt := NewTester(func() {
		g = GridView(items, self, func(i int, r ListRow) {
			made++
			Textf("Photo %d", i)
		}).CellSize(100, 80).Select(sel).OnActivate(func(i int) { opened = i }).
			ItemLabel(func(i int) string { return fmt.Sprint("Photo ", i) }).Style(style.Padding(0))
	}, 448, 400)
	// (448 + 8) / (100 + 8): 4 columns, each (448 - 3*8) / 4 = 106 wide.
	if g.cols != 4 {
		t.Fatalf("%d columns", g.cols)
	}
	if made == 0 || made > 40 {
		t.Errorf("made %d items of %d", made, n)
	}
	tt.Click("Photo 5")
	if sel.Peek() != 5 {
		t.Fatalf("a click chose %d", sel.Peek())
	}
	for _, step := range []struct {
		key  Key
		want int
	}{{KeyRight, 6}, {KeyDown, 10}, {KeyLeft, 9}, {KeyUp, 5}, {KeyUp, 1}, {KeyUp, 1}, {KeyEnd, n - 1}, {KeyHome, 0}} {
		tt.Key(0, step.key)
		if sel.Peek() != step.want {
			t.Fatalf("%v chose %d, not %d", step.key, sel.Peek(), step.want)
		}
	}
	tt.Key(0, KeyEnter)
	if opened != 0 {
		t.Errorf("Enter opened %d", opened)
	}
	// End shows the last item.
	tt.Key(0, KeyEnd)
	if !tt.HasText(fmt.Sprint("Photo ", n-1)) {
		t.Error("End did not show the last item")
	}
	tree := tt.accessTree()
	cell := accessNode(t, tree, RoleListItem, fmt.Sprint("Photo ", n-1))
	if cell.Bounds.W != 106 || cell.Bounds.H != 80 {
		t.Errorf("a cell is %v", cell.Bounds)
	}
	list := accessNode(t, tree, RoleList, "")
	if list.SetSize != n || cell.PosInSet != n || cell.SetSize != n || cell.States&platform.AccessSelected == 0 {
		t.Errorf("the list %+v, the item %+v", list, cell)
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestGridViewResizes(t *testing.T) {
	var g *GridElement[int, int]
	sel := NewSignal(-1)
	tt := NewTester(func() {
		g = GridView(ints(1000), self, func(i int, r ListRow) { Textf("Photo %d", i) }).
			CellSize(100, 80).Select(sel).Style(style.Padding(0))
	}, 448, 400)
	g.ScrollTo(500, style.Start)
	tt.Frame()
	if first, _ := g.v.first, 0; first*g.cols > 500 || (first+1)*g.cols <= 500 {
		t.Fatalf("row %d of %d columns first, for item 500", first, g.cols)
	}
	tt.Resize(232, 400) // 2 columns
	if g.cols != 2 {
		t.Fatalf("%d columns", g.cols)
	}
	if !tt.HasText("Photo 500") {
		t.Errorf("item 500 went out of view as the grid narrowed: %q", tt.Texts()[:4])
	}
	if r, _ := tt.Find("Photo 501"); r.X < 116 {
		t.Errorf("item 501 at %v", r)
	}
}

func TestGridViewChoosesSeveral(t *testing.T) {
	set := NewSet[int]()
	tt := NewTester(func() {
		GridView(ints(100), self, func(i int, r ListRow) { Textf("Photo %d", i) }).
			CellSize(100, 80).SelectMany(set).Style(style.Padding(0))
	}, 448, 400)
	tt.Click("Photo 1")
	clickWith(tt, "Photo 6", Shift)
	got := set.PeekKeys()
	slices.Sort(got)
	if !slices.Equal(got, []int{1, 2, 3, 4, 5, 6}) {
		t.Errorf("chosen %v", got)
	}
	clickWith(tt, "Photo 3", Cmd)
	tt.Key(Shift, KeyDown)
	got = set.PeekKeys()
	slices.Sort(got)
	// On macOS Shift adds to the rows chosen; elsewhere it chooses those
	// alone.
	want := []int{3, 4, 5, 6, 7}
	if macKeys {
		want = []int{1, 2, 3, 4, 5, 6, 7}
	}
	if !slices.Equal(got, want) {
		t.Errorf("chosen %v after Shift+Down from 3", got)
	}
}

// textBox returns the box of the text node showing s.
func textBox(tt *Tester, s string) Rect {
	e := tt.e
	for id := range e.nodes {
		n := &e.nodes[id]
		if n.kind == kindText && n.gen != 0 && n.flags&flagRemoved == 0 && n.parent != 0 && e.texts[id] == s {
			return e.absRect(nodeID(id))
		}
	}
	return Rect{}
}
