package ui

import (
	"bytes"
	"log"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// accessNodeOf returns the node of the access tree labeled label.
func accessNodeOf(tt *Tester, label string) (platform.AccessNode, bool) {
	for _, n := range tt.accessTree().Nodes {
		if n.Label == label {
			return n, true
		}
	}
	return platform.AccessNode{}, false
}

// accessAct does what assistive technology asks of the element labeled
// label.
func accessAct(t *testing.T, tt *Tester, label string, a platform.AccessActionKind) {
	t.Helper()
	n, ok := accessNodeOf(tt, label)
	if !ok {
		t.Fatalf("no element %q for assistive technology", label)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: a})
}

// TestIgnoreInput: a press on a button ignoring input is the row's under
// it, Tab passes it by, and assistive technology still finds and presses
// it (#926).
func TestIgnoreInput(t *testing.T) {
	rows, deletes := 0, 0
	ignore := NewSignal(true)
	tt := NewTester(func() {
		Column().Children(func() {
			Row().Style(style.Width(300), style.Height(40)).Label("Session").OnClick(func() { rows++ }).Children(func() {
				Button("Delete").Style(style.Width(100), style.Height(40), style.Opacity(0)).IgnoreInput(ignore).
					OnClick(func() { deletes++ })
			})
			Button("After")
		})
	}, 400, 200)
	tt.ClickAt(Point{50, 20})
	if rows != 1 || deletes != 0 {
		t.Errorf("a click on the button ignoring input: %d rows, %d deletes", rows, deletes)
	}
	if n, ok := accessNodeOf(tt, "Delete"); !ok || n.Role != platform.RoleButton {
		t.Fatalf("the button is not in the access tree: %+v", tt.accessTree().Nodes)
	}
	accessAct(t, tt, "Delete", platform.AccessPress)
	if deletes != 1 {
		t.Errorf("assistive technology pressed it %d times", deletes)
	}
	accessAct(t, tt, "Delete", platform.AccessFocus)
	if tt.Focused("Delete") {
		t.Error("assistive technology focused it")
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("After") {
		t.Error("Tab did not pass the button ignoring input by")
	}
	ignore.Set(false)
	tt.Frame()
	tt.ClickAt(Point{50, 20})
	if deletes != 2 || rows != 1 {
		t.Errorf("once it takes input again: %d rows, %d deletes", rows, deletes)
	}
	// Ignoring input, it loses the focus.
	tt.Focus("Delete")
	ignore.Set(true)
	tt.Frame()
	if tt.Focused("Delete") {
		t.Error("it kept the focus as it ignored input")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %q", u)
	}
}

// TestAccessHidden: the card behind is out of the tree, assistive
// technology cannot press it, and a click still does (#1093).
func TestAccessHidden(t *testing.T) {
	backs := 0
	hidden := NewSignal(true)
	tt := NewTester(func() {
		Column().Children(func() {
			Button("Front").Style(style.Width(100), style.Height(40))
			Column().AccessHidden(hidden).Children(func() {
				Button("Behind").Style(style.Width(100), style.Height(40)).OnClick(func() { backs++ })
			})
			// Hidden texts name no element around them.
			Button("").Children(func() {
				Text("Shown")
				Text("Unread").AccessHidden(true)
			})
		})
	}, 400, 200)
	if _, ok := accessNodeOf(tt, "Behind"); ok {
		t.Error("the button hidden from assistive technology is in the tree")
	}
	if _, ok := accessNodeOf(tt, "Shown"); !ok {
		t.Errorf("the button is not named by its texts: %+v", tt.accessTree().Nodes)
	}
	tt.Click("Behind")
	if backs != 1 {
		t.Errorf("a click on the hidden button: %d", backs)
	}
	n := tt.find("Behind")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: uint64(n), Action: platform.AccessPress})
	if backs != 1 {
		t.Error("assistive technology pressed the hidden button")
	}
	hidden.Set(false)
	tt.Frame()
	if _, ok := accessNodeOf(tt, "Behind"); !ok {
		t.Error("shown again, the button is not in the tree")
	}
}

// TestAccessDisabled: an element unavailable to assistive technology, and
// those inside it, read as disabled; it focuses them but does not press
// them, while the pointer still does.
func TestAccessDisabled(t *testing.T) {
	presses := 0
	tt := NewTester(func() {
		Column().AccessDisabled(true).Children(func() {
			Button("Delete project").OnClick(func() { presses++ })
		})
	}, 400, 200)
	n, ok := accessNodeOf(tt, "Delete project")
	if !ok || n.States&platform.AccessDisabled == 0 || n.States&platform.AccessFocusable == 0 {
		t.Fatalf("the button reads %+v", n)
	}
	accessAct(t, tt, "Delete project", platform.AccessPress)
	if presses != 0 {
		t.Error("assistive technology pressed what is unavailable")
	}
	accessAct(t, tt, "Delete project", platform.AccessFocus)
	if !tt.Focused("Delete project") {
		t.Error("assistive technology did not focus it")
	}
	tt.Click("Delete project")
	if presses != 1 {
		t.Errorf("a click pressed it %d times", presses)
	}
}

// TestPresentationalChildren: a button reads as one element, its text
// not a node of its own, named by it without a Label; a list's items keep
// theirs.
func TestPresentationalChildren(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Button("Save")
			Box().Focusable().Role(RoleButton).Children(func() {
				Text("Open")
				Text("recent")
			})
			Box().Role(RoleListItem).Children(func() { Text("Row") })
		})
	}, 400, 200)
	var texts, buttons []string
	for _, n := range tt.accessTree().Nodes {
		switch n.Role {
		case platform.RoleText:
			texts = append(texts, n.Label)
		case platform.RoleButton:
			buttons = append(buttons, n.Label)
		}
	}
	if !slices.Equal(buttons, []string{"Save", "Open recent"}) || !slices.Equal(texts, []string{"Row"}) {
		t.Errorf("buttons %q, texts %q", buttons, texts)
	}
}

// TestControls: an element names the regions it controls.
func TestControls(t *testing.T) {
	var panel Element
	tt := NewTester(func() {
		Column().Children(func() {
			panel = Column().Role(RoleRegion).Label("Details")
			Button("Show details").Controls(panel).Controls(panel)
		})
	}, 400, 200)
	b, _ := accessNodeOf(tt, "Show details")
	p, _ := accessNodeOf(tt, "Details")
	if !slices.Equal(b.Controls, []uint64{p.ID}) || p.ID == 0 {
		t.Errorf("controls %v, the region %d", b.Controls, p.ID)
	}
}

// TestLang: an element's language reaches the texts inside it, and a
// change of it shapes them again.
func TestLang(t *testing.T) {
	lang := NewSignal("ja")
	var quote Element
	tt := NewTester(func() {
		Column().Lang(lang).Children(func() {
			quote = Text("直")
		})
		Text("骨")
	}, 400, 200)
	if got := tt.e.tcache[quote.id].l.Params.Style.Lang; got != "ja" {
		t.Errorf("the quote's language is %q", got)
	}
	if got := tt.e.tcache[tt.find("骨")].l.Params.Style.Lang; got != "" {
		t.Errorf("the other text's language is %q", got)
	}
	before := tt.Stats()
	lang.Set("zh-Hans")
	tt.Frame()
	if got := tt.e.tcache[quote.id].l.Params.Style.Lang; got != "zh-Hans" {
		t.Errorf("the quote's language is %q", got)
	}
	if d := tt.Stats().Shaped - before.Shaped; d != 1 {
		t.Errorf("a change of language shaped %d texts, want 1", d)
	}
}

// TestKeyGivenTwice: two elements under one parent given one key log
// where the second was given.
func TestKeyGivenTwice(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	NewTester(func() {
		Column().Children(func() {
			Row().Key(1)
			Row().Key(2)
			Row().Key(1)
		})
	}, 100, 100)
	if s := out.String(); !strings.Contains(s, "key 1") || !strings.Contains(s, "accessprops_test.go:") || strings.Contains(s, "key 2") {
		t.Errorf("a duplicate key logs %q", s)
	}
}
