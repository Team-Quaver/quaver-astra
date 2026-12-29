package ui

import (
	"slices"
	"strings"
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
	readOnly  bool
	textReads int
}

func (c *accessClient) TextForRange(r TextInputRange) (string, TextInputRange) {
	c.textReads++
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
			AccessText(func(t *AccessText) { t.Value = client.text })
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

type readOnlyAccessClient struct {
	*accessClient
}

func (c readOnlyAccessClient) NoInputMethod() bool { return false }
func (c readOnlyAccessClient) ReadOnly() bool      { return c.readOnly }

// TestAccessibilityReadsCustomTextInputClient: a TextInputClient element
// without an Access callback lazily reads Value from TextForRange and
// converts Selection from UTF-16 code units to runes while assistive
// technology is reading the window, whether focused or not, and reflects
// TextInputOptions.ReadOnly.
func TestAccessibilityReadsCustomTextInputClient(t *testing.T) {
	// Runes: 'A'(0) '😀'(1, UTF-16 1..3) '你'(2, UTF-16 3..4) 'b'(3, UTF-16 4..5)
	client := &accessClient{
		text:      "A😀你b",
		selection: TextInputSelection{Range: TextInputRange{Start: 1, End: 3}},
	}
	roClient := readOnlyAccessClient{
		accessClient: &accessClient{
			text:      "readonly",
			selection: TextInputSelection{Range: TextInputRange{Start: 2, End: 4}},
			readOnly:  true,
		},
	}
	ping := NewSignal(0)
	var editorEl Element
	tt := NewTester(func() {
		Column().Children(func() {
			editorEl = Box().Style(style.Width(250), style.Height(80)).Role(RoleTextField).Label("Editor").
				TextInputClient(client)
			Box().Style(style.Width(250), style.Height(40)).Role(RoleTextField).Label("ReadOnlyEditor").
				TextInputClient(roClient)
			Text(func() string {
				if ping.Get() > 0 {
					return "updated"
				}
				return "idle"
			})
		})
	}, 300, 200)

	// Without assistive technology reading the window, TextForRange is not
	// called on normal frames.
	ping.Set(1)
	tt.Frame()
	if !checkAccess && !checkAccessWhole && client.textReads != 0 {
		t.Fatalf("TextForRange called %d times without assistive technology", client.textReads)
	}

	// Turn accessibility on: unfocused client still reports Value and rune selection.
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	field := accessNode(t, tt.h.access, RoleTextField, "Editor")
	if field.Value != "A😀你b" || field.SelStart != 1 || field.SelEnd != 2 {
		t.Fatalf("initial surrogate selection: value=%q sel=[%d,%d], want [1,2]", field.Value, field.SelStart, field.SelEnd)
	}

	// Selection after the surrogate pair: UTF-16 [3, 4] -> rune [2, 3].
	client.selection = TextInputSelection{Range: TextInputRange{Start: 3, End: 4}}
	editorEl.Repaint()
	tt.Frame()
	field = accessNode(t, tt.h.access, RoleTextField, "Editor")
	if field.SelStart != 2 || field.SelEnd != 3 {
		t.Fatalf("post-surrogate selection: sel=[%d,%d], want [2,3]", field.SelStart, field.SelEnd)
	}

	// Reversed and unnormalized range: UTF-16 [4, 1] -> rune [1, 3].
	client.selection = TextInputSelection{Range: TextInputRange{Start: 4, End: 1}, Reversed: true}
	editorEl.Repaint()
	tt.Frame()
	field = accessNode(t, tt.h.access, RoleTextField, "Editor")
	if field.SelStart != 1 || field.SelEnd != 3 {
		t.Fatalf("reversed selection: sel=[%d,%d], want [1,3]", field.SelStart, field.SelEnd)
	}

	// Offset inside a surrogate pair rounds down to the surrogate start: UTF-16 [2, 4] -> rune [1, 3].
	client.selection = TextInputSelection{Range: TextInputRange{Start: 2, End: 4}}
	editorEl.Repaint()
	tt.Frame()
	field = accessNode(t, tt.h.access, RoleTextField, "Editor")
	if field.SelStart != 1 || field.SelEnd != 3 {
		t.Fatalf("mid-surrogate selection: sel=[%d,%d], want [1,3]", field.SelStart, field.SelEnd)
	}

	// Accessibility edits update the tree with the new Value and caret.
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessSetValue, Text: "😀ok"})
	field = accessNode(t, tt.h.access, RoleTextField, "Editor")
	if field.Value != "😀ok" || field.SelStart != 3 || field.SelEnd != 3 {
		t.Fatalf("after AccessSetValue: value=%q sel=[%d,%d], want \"😀ok\" [3,3]", field.Value, field.SelStart, field.SelEnd)
	}

	// Read-only TextInputOptions client reports ReadOnly, no ActionSetValue, and still exposes value/selection.
	roField := accessNode(t, tt.h.access, RoleTextField, "ReadOnlyEditor")
	if roField.Value != "readonly" || roField.SelStart != 2 || roField.SelEnd != 4 {
		t.Fatalf("readonly client: value=%q sel=[%d,%d]", roField.Value, roField.SelStart, roField.SelEnd)
	}
	if roField.States&platform.AccessReadOnly == 0 || roField.Actions&platform.ActionSetValue != 0 {
		t.Fatalf("readonly client states=%v actions=%v", roField.States, roField.Actions)
	}
}

// TestAccessCustomTextInputPlaceholder: Element.Placeholder describes custom
// text fields (including reactive values), leaves non-text roles untouched,
// forwards to built-in editors even after Element methods, and explicit
// Element.Value overrides client text.
func TestAccessCustomTextInputPlaceholder(t *testing.T) {
	hint := NewSignal("Write Markdown...")
	client := &accessClient{text: "hello"}
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Role(RoleTextField).Label("Markdown").Placeholder(hint).TextInputClient(&accessClient{})
			Box().Role(RoleTextField).Label("Overridden").Value("custom").TextInputClient(client)
			Box().Role(RoleButton).Label("Btn").Placeholder("Ignored")
			TextInput(NewSignal("")).Label("BuiltIn").Placeholder("Chained hint")
		})
	}, 400, 300)

	if a := accessOf(t, tt, RoleTextField, "Markdown"); a.Placeholder != "Write Markdown..." {
		t.Errorf("initial placeholder: %q", a.Placeholder)
	}
	hint.Set("Start typing...")
	tt.Frame()
	if a := accessOf(t, tt, RoleTextField, "Markdown"); a.Placeholder != "Start typing..." {
		t.Errorf("updated placeholder: %q", a.Placeholder)
	}
	if a := accessOf(t, tt, RoleTextField, "Overridden"); a.Value != "custom" {
		t.Errorf("explicit Value should win over client text: %q", a.Value)
	}
	if a := accessOf(t, tt, RoleButton, "Btn"); a.Placeholder != "" {
		t.Errorf("button should not expose placeholder: %q", a.Placeholder)
	}
	if a := accessOf(t, tt, RoleTextField, "BuiltIn"); a.Placeholder != "Chained hint" {
		t.Errorf("built-in editor should accept chained Element.Placeholder: %q", a.Placeholder)
	}
}

type windowedAccessClient struct {
	*accessClient
	windowStart int
}

func (c *windowedAccessClient) TextForRange(r TextInputRange) (string, TextInputRange) {
	c.textReads++
	return c.text, TextInputRange{Start: c.windowStart, End: c.windowStart + UTF16Len(c.text)}
}

// TestAccessibilityCustomTextInputEdgeCases checks windowed TextForRange
// (got.Start != 0), Element.Access opt-out, and TextInputOptions.ReadOnly
// taking precedence over Element.ReadOnly(false).
func TestAccessibilityCustomTextInputEdgeCases(t *testing.T) {
	// Window covers UTF-16 [10, 14) with text "A😀b" (UTF-16 len 4, rune len 3).
	winClient := &windowedAccessClient{
		accessClient: &accessClient{
			text:      "A😀b",
			selection: TextInputSelection{Range: TextInputRange{Start: 11, End: 13}},
		},
		windowStart: 10,
	}
	optOutClient := &accessClient{text: "huge-buffer"}
	roConflict := readOnlyAccessClient{
		accessClient: &accessClient{text: "locked", readOnly: true},
	}
	var winEl Element
	tt := NewTester(func() {
		Column().Children(func() {
			winEl = Box().Style(style.Width(200), style.Height(40)).Role(RoleTextField).Label("Windowed").
				TextInputClient(winClient)
			Box().Style(style.Width(200), style.Height(40)).Role(RoleTextField).Label("OptOut").
				TextInputClient(optOutClient).
				AccessText(func(t *AccessText) { t.Value = "custom-slice" })
			Box().Style(style.Width(200), style.Height(40)).Role(RoleTextField).Label("ROConflict").
				TextInputClient(roConflict).ReadOnly(false)
		})
	}, 300, 200)

	// Windowed selection inside [10, 14): UTF-16 [11, 13] -> rune [1, 2].
	n := accessNode(t, tt.accessTree(), RoleTextField, "Windowed")
	if n.Value != "A😀b" || n.SelStart != 1 || n.SelEnd != 2 {
		t.Fatalf("windowed inside: value=%q sel=[%d,%d], want [1,2]", n.Value, n.SelStart, n.SelEnd)
	}

	// Selection before the returned window clamps to [0, 0].
	winClient.selection = TextInputSelection{Range: TextInputRange{Start: 2, End: 5}}
	winEl.Repaint()
	tt.Frame()
	n = accessNode(t, tt.accessTree(), RoleTextField, "Windowed")
	if n.SelStart != 0 || n.SelEnd != 0 {
		t.Fatalf("windowed before: sel=[%d,%d], want [0,0]", n.SelStart, n.SelEnd)
	}

	// Selection after the returned window clamps to [3, 3].
	winClient.selection = TextInputSelection{Range: TextInputRange{Start: 20, End: 25}}
	winEl.Repaint()
	tt.Frame()
	n = accessNode(t, tt.accessTree(), RoleTextField, "Windowed")
	if n.SelStart != 3 || n.SelEnd != 3 {
		t.Fatalf("windowed after: sel=[%d,%d], want [3,3]", n.SelStart, n.SelEnd)
	}

	// Element.AccessText opts out completely so TextForRange is never called.
	optOut := accessNode(t, tt.accessTree(), RoleTextField, "OptOut")
	if optOut.Value != "custom-slice" {
		t.Fatalf("opt-out value=%q, want custom-slice", optOut.Value)
	}
	if optOutClient.textReads != 0 {
		t.Fatalf("Element.AccessText should skip client TextForRange, got %d reads", optOutClient.textReads)
	}

	// TextInputOptions.ReadOnly() == true stays read-only even if Element.ReadOnly(false) is set.
	ro := accessNode(t, tt.accessTree(), RoleTextField, "ROConflict")
	if ro.States&platform.AccessReadOnly == 0 || ro.Actions&platform.ActionSetValue != 0 {
		t.Fatalf("TextInputOptions.ReadOnly should win: states=%v actions=%v", ro.States, ro.Actions)
	}
}

// TestAccessTextInputClientTyped: what is typed as text events, as a
// Tester's Type types it, is told to assistive technology in the next
// frame though the client paints nothing again.
func TestAccessTextInputClientTyped(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(40)).Role(RoleTextField).Label("Field").TextInputClient(&accessClient{}).AutoFocus()
	}, 300, 100)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tt.Type("a😀")
	tt.Frame()
	if n := accessNode(t, tt.h.access, RoleTextField, "Field"); n.Value != "a😀" || n.SelStart != 2 || n.SelEnd != 2 {
		t.Fatalf("typed: value %q, selection %d..%d, want \"a😀\" 2..2", n.Value, n.SelStart, n.SelEnd)
	}
}

// TestPlaceholderAfterStyle: Placeholder after a method of Element, which
// gives a plain Element, still shows in MyGo's own fields.
func TestPlaceholderAfterStyle(t *testing.T) {
	hint := NewSignal("Hint")
	tags, labels, key := NewSignalFunc([]string(nil), slices.Equal[[]string]), NewSignalFunc([]string(nil), slices.Equal[[]string]), NewSignal(KeyShortcut{})
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(NewSignal("")).Label("Input").Style(style.Width(200)).Placeholder(hint)
			TokenField(tags, []string(nil)).Label("Tokens").Style(style.Width(200)).Placeholder(hint)
			MultiSelect(labels, []string{"a"}).Label("Labels").Style(style.Width(200)).Placeholder(hint)
			ShortcutRecorder(key).Label("Key").Style(style.Width(200)).Placeholder(hint)
			Box().Role(RoleComboBox).Label("Own").Style(style.Width(200)).Placeholder(hint)
		})
	}, 400, 400)
	for _, want := range []string{"Hint", "Changed"} {
		hint.Set(want)
		tt.Frame()
		for _, f := range []struct {
			role AccessRole
			name string
		}{{RoleTextField, "Input"}, {RoleTextField, "Tokens"}, {RoleComboBox, "Own"}} {
			if a := accessOf(t, tt, f.role, f.name); a.Placeholder != want {
				t.Errorf("%s: placeholder %q, want %q", f.name, a.Placeholder, want)
			}
		}
		shown := 0
		for _, s := range tt.Texts() {
			if s == want {
				shown++
			}
		}
		if shown < 2 {
			t.Errorf("%q shows %d times, want it in the select and the recorder: %q", want, shown, tt.Texts())
		}
	}
}

// TestAccessibilityEditsPartOfLongText: a client that tells assistive
// technology only a part of its text, as an editor does of a long
// document, has that part replaced and selected in, where it is in the
// text, not the whole text, nor its start.
func TestAccessibilityEditsPartOfLongText(t *testing.T) {
	client := &accessClient{text: "😀one two three four"}
	part := "two three"
	start := UTF16Len(client.text[:strings.Index(client.text, part)])
	tt := NewTester(func() {
		Box().Style(style.Width(250), style.Height(80)).Role(RoleTextField).Label("Long").
			TextInputClient(selectingClient{client}).
			AccessText(func(t *AccessText) {
				t.Value = part
				t.Start = start
			})
	}, 300, 100)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	field := accessNode(t, tt.h.access, RoleTextField, "Long")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessFocus})
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessSelectText, From: 4, To: 9})
	if got, _ := client.TextForRange(client.selection.Range); got != "three" {
		t.Errorf("selecting three selected %q", got)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessSetValue, Text: "2 3"})
	if client.text != "😀one 2 3 four" {
		t.Errorf("setting the part's value left %q", client.text)
	}
}

// TestAccessibilitySelectsRunes: assistive technology selects characters,
// which the client takes in UTF-16 code units.
func TestAccessibilitySelectsRunes(t *testing.T) {
	client := &accessClient{text: "A😀你bc"}
	tt := NewTester(func() {
		Box().Style(style.Width(250), style.Height(80)).Role(RoleTextField).Label("Editor").TextInputClient(selectingClient{client})
	}, 300, 100)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	field := accessNode(t, tt.h.access, RoleTextField, "Editor")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessFocus})
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessSelectText, From: 2, To: 4})
	if got, _ := client.TextForRange(client.selection.Range); got != "你b" {
		t.Errorf("selecting 你b selected %q", got)
	}
}

// selectingClient is an accessClient whose selection can be moved.
type selectingClient struct{ *accessClient }

func (c selectingClient) SetTextSelection(r TextInputRange) {
	c.selection = TextInputSelection{Range: r}
}
