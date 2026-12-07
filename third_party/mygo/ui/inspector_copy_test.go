//go:build !mygo_noinspector

package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// copyView is a view whose tree has keys, labels, an element closed (the
// Row inside the toolbar) and one empty.
func copyView() {
	Column().Key("app").Style(style.Padding(20)).Children(func() {
		Row().Key("toolbar").Children(func() {
			Row().Children(func() { Text("Deep"); Text("Deeper") })
			Box().Label("Spacer").Style(style.Width(8))
		})
		Text("Inside")
	})
}

// Clicking a row of the tree and pressing Cmd+C copies its element whole,
// what the tree shows closed included.
func TestInspectorCopiesTheElementChosenWithTheShortcut(t *testing.T) {
	tt, in := inspected(copyView)
	openInspector(tt, in)
	if !tt.HasText("<Row>…</Row>") {
		t.Fatalf("the tree shows %q", tt.Texts())
	}
	if err := tt.Click(`<Row key="toolbar">`); err != nil {
		t.Fatal(err)
	}
	tt.Key(Cmd, KeyC)
	want := "<Row key=\"toolbar\">\n  <Row>\n    <Text>Deep</Text>\n    <Text>Deeper</Text>\n  </Row>\n  <Column label=\"Spacer\" />\n</Row>"
	if got := tt.Clipboard(); got != want {
		t.Errorf("Cmd+C copied\n%s\nnot\n%s", got, want)
	}
}

// A row's context menu chooses its element and copies it, or its styles.
func TestInspectorRowMenuCopies(t *testing.T) {
	tt, in := inspected(copyView)
	openInspector(tt, in)
	if err := tt.RightClick("<Text>Inside</Text>"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); strings.Join(got, "|") != "Copy element|Copy styles" {
		t.Fatalf("the row's menu is %q", got)
	}
	// Opening the menu chose the element, as in Chrome.
	if id := in.selected(); id == 0 || tt.e.texts[id] != "Inside" {
		t.Errorf("the menu did not choose its element: %d", id)
	}
	if err := tt.ChooseMenuItem("Copy element"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "<Text>Inside</Text>" {
		t.Errorf("Copy element copied %q", got)
	}
	tt.SetClipboard("")
	if err := tt.RightClick("<Text>Inside</Text>"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Copy styles"); err != nil {
		t.Fatal(err)
	}
	styles := tt.Clipboard()
	for _, s := range []string{"// Text", "s.Of(\n", ")", "// Inherited\n", "// Box: "} {
		if !strings.Contains(styles, s) {
			t.Errorf("the styles lack %q:\n%s", s, styles)
		}
	}
}

// The styles copied write the attributes the inspector turned off as
// comments, in their place.
func TestInspectorCopiesStylesTurnedOffAsComments(t *testing.T) {
	var box Element
	tt, in := inspected(func() {
		Column().Children(func() {
			box = Column().Key("box").Style(style.Width(100), style.Gap(8), style.Padding(4))
		})
	})
	openInspector(tt, in)
	handle(func() {
		in.choose(box.id)
		in.edit(box.id, inspOwn, fieldIndex("Gap"), "8", true)
	})
	tt.Frame()
	got := in.stylesText()
	want := "s.Of(\n\ts.Width(100),\n\ts.Padding(4),\n\t// s.Gap(8),\n)"
	if !strings.Contains(got, want) {
		t.Errorf("the styles copy as\n%s\nwithout\n%s", got, want)
	}
}
