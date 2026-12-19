//go:build !mygo_noinspector

package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// keyedNode returns the node given the key k.
func keyedNode(tt *Tester, k any) nodeID {
	for id, nk := range tt.e.keys {
		if nk == k && tt.e.n(id).flags&flagRemoved == 0 {
			return id
		}
	}
	return 0
}

// findView is a view with elements deep inside it, closed in the tree.
func findView() {
	Column().Key("app").Children(func() {
		Row().Key("toolbar").Children(func() {
			Row().Children(func() {
				Column().Children(func() { Text("Deep") })
			})
			Box().Label("Spacer")
		})
		Text("Inside")
	})
}

func TestInspectorCopiesAnElement(t *testing.T) {
	tt, in := inspected(findView)
	openInspector(tt, in)
	app := keyedNode(tt, "app")
	want := `<Column key="app">
  <Row key="toolbar">
    <Row>
      <Column>Deep</Column>
    </Row>
    <Column label="Spacer" />
  </Row>
  <Text>Inside</Text>
</Column>`
	if got := in.elementText(app); got != want {
		t.Errorf("the element copies as\n%s\nnot\n%s", got, want)
	}
	// The shortcut copies the element chosen.
	handle(func() { in.choose(keyedNode(tt, "toolbar")) })
	tt.Frame()
	tt.e.setFocus(in.tree.id, true)
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); !strings.HasPrefix(got, "<Row key=\"toolbar\">\n  <Row>") {
		t.Errorf("Cmd+C copied\n%s", got)
	}
}

// TestInspectorLeavesOutPointerKeys: the tree, what it copies and the find
// bar leave out keys that are pointers, whose print is all they point to.
func TestInspectorLeavesOutPointerKeys(t *testing.T) {
	type task struct{ note string }
	tasks := NewSignalFunc([]*task{{"secret"}}, nil)
	tt, in := inspected(func() {
		Column().Key("app").Children(func() {
			For(tasks, func(k *task) *task { return k }, func(k *task) { Row().Key(k).Children(func() { Text("Milk") }) })
		})
	})
	openInspector(tt, in)
	if got := in.elementText(keyedNode(tt, "app")); !strings.Contains(got, "Milk") || strings.Contains(got, "secret") {
		t.Errorf("the element copies as\n%s", got)
	}
	handle(func() { in.choose(keyedNode(tt, tasks.Peek()[0])) })
	tt.Frame()
	for _, s := range tt.Texts() {
		if strings.Contains(s, "secret") {
			t.Errorf("the inspector shows %q", s)
		}
	}
	if got := in.findMatches("secret"); len(got) != 0 {
		t.Errorf("secret finds %d elements", len(got))
	}
}

func TestInspectorFinds(t *testing.T) {
	tt, in := inspected(findView)
	openInspector(tt, in)
	if tt.HasText("<Column>Deep</Column>") {
		t.Fatal("the deep column shows before it is found")
	}
	tt.e.setFocus(in.tree.id, true)
	tt.Key(Cmd, KeyF)
	if !in.find.open.Peek() || !tt.HasText("Done") {
		t.Fatalf("Cmd+F shows no find bar: %q", tt.Texts())
	}
	tt.Type("deep")
	tt.Frame()
	if !tt.HasText("<Column>Deep</Column>") && !tt.HasText("<Text>Deep</Text>") {
		t.Errorf("the match is not opened in the tree: %q", tt.Texts())
	}
	if in.find.count.Peek() != 1 {
		t.Errorf("%d matches of deep", in.find.count.Peek())
	}
	// Several: Enter goes to the next.
	tt.Key(Cmd, KeyA)
	tt.Type("row")
	tt.Frame()
	if in.find.count.Peek() != 2 || in.selected() != keyedNode(tt, "toolbar") {
		t.Fatalf("row: %d matches, chose %q", in.find.count.Peek(), in.tagOf(in.selected()))
	}
	tt.Key(0, KeyEnter)
	if in.selected() == keyedNode(tt, "toolbar") || in.tagOf(in.selected()) != "Row" {
		t.Errorf("Enter chose %q", in.tagOf(in.selected()))
	}
	// By label and key too.
	tt.Key(Cmd, KeyA)
	tt.Type("spacer")
	tt.Frame()
	if in.find.count.Peek() != 1 || tt.e.ext[in.selected()].label != "Spacer" {
		t.Errorf("spacer: %d matches", in.find.count.Peek())
	}
}

func TestInspectorTreeLeftAndRight(t *testing.T) {
	tt, in := inspected(func() {
		Column().Style(style.Padding(10)).Key("app").Children(func() {
			Row().Key("a").Children(func() {
				Box().Key("b")
				Box().Key("c")
			})
		})
	})
	openInspector(tt, in)
	a := keyedNode(tt, "a")
	handle(func() { in.choose(a) })
	tt.Frame()
	tt.e.setFocus(in.tree.id, true)
	open := func() bool {
		for _, r := range in.rows.Peek() {
			if r.key == (inspKey{id: a}) {
				return r.open
			}
		}
		t.Fatal("no row of a")
		return false
	}
	if !open() {
		t.Fatal("a starts closed")
	}
	tt.Key(0, KeyLeft)
	if open() || in.selected() != a {
		t.Fatalf("Left on a open: open %v, chose %q", open(), in.tagOf(in.selected()))
	}
	tt.Key(0, KeyLeft)
	if in.selected() != keyedNode(tt, "app") {
		t.Fatalf("Left on a closed chose %q", in.tagOf(in.selected()))
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyRight)
	if !open() || in.selected() != a {
		t.Fatalf("Right on a closed: open %v", open())
	}
	tt.Key(0, KeyRight)
	if in.selected() != keyedNode(tt, "b") {
		t.Errorf("Right on a open chose %q", in.tagOf(in.selected()))
	}
}

func TestInspectorCopiesTabs(t *testing.T) {
	tt, in := inspected(func() {
		Column().Style(style.Padding(10), style.Width(200)).Key("app").Children(func() { Text("Hi") })
	})
	openInspector(tt, in)
	handle(func() { in.choose(keyedNode(tt, "app")) })
	tt.Frame()
	got := in.stylesText()
	for _, w := range []string{"// Column", "s.Of(", "\ts.Width(200),", "// Box: 200"} {
		if !strings.Contains(got, w) {
			t.Errorf("the styles copy lacks %q:\n%s", w, got)
		}
	}
	// From the row's menu.
	tt.SetClipboard("")
	r, _ := tt.Find(`<Column key="app">Hi</Column>`)
	tt.RightClickAt(r.Center())
	if err := tt.ChooseMenuItem("Copy styles"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != got {
		t.Errorf("the menu copied\n%s", tt.Clipboard())
	}
	handle(func() { in.tab.Set(inspPerformance) })
	tt.Frame()
	if err := tt.Click("Copy the counts"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tt.Clipboard(), "Nodes made") {
		t.Errorf("the counts copied as\n%s", tt.Clipboard())
	}
}
