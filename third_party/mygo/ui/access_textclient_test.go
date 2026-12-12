package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"

	"github.com/egoist/mygo/style"
)

// accessClient is a TextInputClient of a widget of its own, keeping its
// text and selection in UTF-16 code units.
type accessClient struct {
	text      string
	selection TextInputSelection
	mark      *TextInputRange
}

func (c *accessClient) TextForRange(r TextInputRange) (string, TextInputRange) {
	a, z := UTF16ByteOffset(c.text, r.Start), UTF16ByteOffset(c.text, r.End)
	return c.text[a:z], TextInputRange{Start: UTF16Len(c.text[:a]), End: UTF16Len(c.text[:z])}
}
func (c *accessClient) Selection() TextInputSelection { return c.selection }
func (c *accessClient) MarkedRange() (TextInputRange, bool) {
	if c.mark != nil {
		return *c.mark, true
	}
	return TextInputRange{}, false
}
func (c *accessClient) ReplaceText(r *TextInputRange, s string) {
	w := c.selection.Range
	if c.mark != nil {
		w = *c.mark
	}
	if r != nil {
		w = *r
	}
	a, z := UTF16ByteOffset(c.text, w.Start), UTF16ByteOffset(c.text, w.End)
	c.text = c.text[:a] + s + c.text[z:]
	end := w.Start + UTF16Len(s)
	c.selection = TextInputSelection{Range: TextInputRange{Start: end, End: end}}
	c.mark = nil
}
func (c *accessClient) SetMarkedText(r *TextInputRange, s string, sel TextInputRange) {
	c.ReplaceText(r, s)
}
func (c *accessClient) UnmarkText() { c.mark = nil }
func (c *accessClient) BoundsForRange(r TextInputRange) (Rect, TextInputRange, bool) {
	return Rect{X: float32(r.Start) * 8, W: 1, H: 20}, r, true
}
func (c *accessClient) IndexForPoint(p Point) (int, bool) { return 0, true }

// TestAccessibilityEditsCustomTextInputClient: assistive technology sets
// the value of a text field whose text a TextInputClient keeps, and types
// over its selection in UTF-16 units, but not once it is disabled.
func TestAccessibilityEditsCustomTextInputClient(t *testing.T) {
	client := &accessClient{text: "A😀bc"}
	disabled := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Width(250), style.Height(80)).Role(RoleTextField).Label("Custom editor").
			TextInputClient(client).Disabled(disabled).
			Access(func(n *platform.AccessNode) { n.Value = client.text })
	}, 300, 100)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	field := accessNode(t, tt.h.access, RoleTextField, "Custom editor")
	if field.Actions&platform.ActionSetValue == 0 {
		t.Fatal("custom text client does not offer setValue")
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessSetValue, Text: "你😀"})
	if client.text != "你😀" || tt.h.access.Focus != field.ID {
		t.Fatalf("setValue text %q, focus %d", client.text, tt.h.access.Focus)
	}
	client.selection.Range = TextInputRange{Start: 1, End: 3}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessInsertText, Text: "X"})
	if client.text != "你X" {
		t.Fatalf("insertText did not replace the UTF-16 selection: %q", client.text)
	}
	disabled.Set(true)
	tt.Frame()
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessSetValue, Text: "blocked"})
	if client.text != "你X" {
		t.Fatalf("disabled client was edited: %q", client.text)
	}
}

// TestAccessTextboxStatesWithoutEditor: a text box MyGo does not edit,
// drawn and handled by an element of its own, tells ReadOnly and
// Multiline as one with an editor does; a button tells neither, and a
// built-in editor decides for itself.
func TestAccessTextboxStatesWithoutEditor(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Role(RoleTextField).Label("Plain")
			Box().Role(RoleTextField).Label("Locked").ReadOnly(true)
			Box().Role(RoleTextField).Label("Notes").Multiline(true)
			Box().Role(RoleButton).Label("Button").ReadOnly(true).Multiline(true)
			TextInput(NewSignal("")).Label("Input").Multiline(true)
		})
	}, 400, 300)
	if a := accessOf(t, tt, RoleTextField, "Plain"); a.ReadOnly || a.Multiline {
		t.Errorf("Plain: %+v", a)
	}
	if a := accessOf(t, tt, RoleTextField, "Locked"); !a.ReadOnly || a.Multiline {
		t.Errorf("Locked: %+v", a)
	}
	if a := accessOf(t, tt, RoleTextField, "Notes"); a.ReadOnly || !a.Multiline {
		t.Errorf("Notes: %+v", a)
	}
	if a := accessOf(t, tt, RoleButton, "Button"); a.ReadOnly || a.Multiline {
		t.Errorf("a button has neither: %+v", a)
	}
	if a := accessOf(t, tt, RoleTextField, "Input"); a.Multiline {
		t.Errorf("a built-in editor decides for itself: %+v", a)
	}
}
