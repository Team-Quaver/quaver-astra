package ui_test

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

func TestFocusSelectsText(t *testing.T) {
	var c *ui.Context
	tt := ui.NewTester(func() {
		c = ui.Current()
		ui.Column().Children(func() {
			ui.Text("words to select").Selectable()
			ui.Column().Selectable().Children(func() { ui.Text("a paragraph") })
			ui.Button("A button")
			ui.TextInput(ui.NewSignal("")).Label("A field")
		})
	}, 400, 200)
	if c.FocusSelectsText() || c.FocusInOverlay() {
		t.Error("true with the focus nowhere")
	}
	for _, step := range []struct {
		label string
		want  bool
	}{{"words to select", true}, {"A button", false}, {"a paragraph", true}, {"A field", false}} {
		if err := tt.Click(step.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if got := c.FocusSelectsText(); got != step.want {
			t.Errorf("after a click on %q: FocusSelectsText = %v", step.label, got)
		}
		if c.FocusInOverlay() {
			t.Errorf("after a click on %q: FocusInOverlay = true", step.label)
		}
	}
}

// Each kind of element that can have the focus: those that select without
// editing, those that edit, and those that do neither.
func TestFocusSelectsTextKinds(t *testing.T) {
	for _, k := range []struct {
		name string
		make func() ui.Element
		want bool
	}{
		{"a selectable container", func() ui.Element { return ui.Column().Selectable() }, true},
		{"a selectable scroll view", func() ui.Element { return ui.ScrollView().Selectable() }, true},
		{"an unselectable container", func() ui.Element { return ui.Column().Focusable().Unselectable() }, false},
		{"a focusable box", func() ui.Element { return ui.Column().Focusable() }, false},
		{"a focusable text", func() ui.Element { return ui.Text("x").Focusable() }, false},
		{"a code editor", func() ui.Element {
			return editor.View(&editor.State{Buffer: editor.NewBuffer("x")})
		}, false},
		{"a read-only code editor", func() ui.Element {
			return editor.View(&editor.State{Buffer: editor.NewBuffer("x"), ReadOnly: true})
		}, true},
		{"a rich text editor", func() ui.Element {
			return richtext.Editor(richtext.NewDocument(richtext.NewText("x")))
		}, false},
		{"a read-only rich text editor", func() ui.Element {
			return richtext.Editor(richtext.NewDocument(richtext.NewText("x")), richtext.EditorOptions{ReadOnly: true})
		}, true},
		{"a read-only input", func() ui.Element {
			var el ui.Element
			ui.TextInput(ui.NewSignal("x")).ReadOnly(true).Ref(&el)
			return el
		}, true},
	} {
		t.Run(k.name, func(t *testing.T) {
			var c *ui.Context
			var el ui.Element
			tt := ui.NewTester(func() {
				c = ui.Current()
				ui.Column().Children(func() { el = k.make() })
			}, 400, 200)
			el.Focus()
			tt.Frame()
			if !el.Focused() {
				t.Fatal("it did not take the focus")
			}
			if got := c.FocusSelectsText(); got != k.want {
				t.Errorf("FocusSelectsText = %v", got)
			}
		})
	}
}

func TestFocusInOverlay(t *testing.T) {
	var c *ui.Context
	open := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		c = ui.Current()
		ui.Column().Children(func() {
			ui.Button("Open").OnClick(func() { open.Set(true) })
			ui.Dialog(open, func(ui.Element) { ui.Button("Inside") })
			ui.ButtonBase().Label("More").PopoverMenuButton(func(m *ui.Menu) { m.Item("Rename") }).Children(func() { ui.Text("More") })
		})
	}, 400, 300)
	for _, label := range []string{"Open", "More"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !c.FocusInOverlay() {
			t.Errorf("after a click on %q: FocusInOverlay = false with an overlay open", label)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if c.FocusInOverlay() {
			t.Errorf("after a click on %q and Escape: FocusInOverlay = true with it closed", label)
		}
	}
}
