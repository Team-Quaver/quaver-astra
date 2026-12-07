package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// primitiveClient is the text of a widget of the app's own: the
// framework keeps no copy of it.
type primitiveClient struct {
	text             string
	selection        TextInputSelection
	mark             *TextInputRange
	changes, unmarks int
}

func (c *primitiveClient) TextForRange(r TextInputRange) (string, TextInputRange) {
	a, z := UTF16ByteOffset(c.text, r.Start), UTF16ByteOffset(c.text, r.End)
	return c.text[a:z], TextInputRange{Start: UTF16Len(c.text[:a]), End: UTF16Len(c.text[:z])}
}
func (c *primitiveClient) Selection() TextInputSelection { return c.selection }
func (c *primitiveClient) MarkedRange() (TextInputRange, bool) {
	if c.mark != nil {
		return *c.mark, true
	}
	return TextInputRange{}, false
}
func (c *primitiveClient) rangeFor(r *TextInputRange) TextInputRange {
	if r != nil {
		return *r
	}
	if c.mark != nil {
		return *c.mark
	}
	return c.selection.Range
}
func (c *primitiveClient) replace(r TextInputRange, text string) {
	a, z := UTF16ByteOffset(c.text, r.Start), UTF16ByteOffset(c.text, r.End)
	c.text = c.text[:a] + text + c.text[z:]
	end := r.Start + UTF16Len(text)
	c.selection = TextInputSelection{Range: TextInputRange{Start: end, End: end}}
	c.changes++
}
func (c *primitiveClient) ReplaceText(r *TextInputRange, text string) {
	c.replace(c.rangeFor(r), text)
	c.mark = nil
}
func (c *primitiveClient) SetMarkedText(r *TextInputRange, text string, selected TextInputRange) {
	wanted := c.rangeFor(r)
	c.replace(wanted, text)
	mark := TextInputRange{Start: wanted.Start, End: wanted.Start + UTF16Len(text)}
	c.mark = &mark
	c.selection = TextInputSelection{Range: TextInputRange{Start: mark.Start + selected.Start, End: mark.Start + selected.End}}
}
func (c *primitiveClient) UnmarkText() { c.mark = nil; c.unmarks++ }
func (c *primitiveClient) BoundsForRange(r TextInputRange) (Rect, TextInputRange, bool) {
	return Rect{float32(r.Start) * 4, 5, max(1, float32(r.End-r.Start)*4), 20}, r, true
}
func (c *primitiveClient) IndexForPoint(p Point) (int, bool) {
	return max(0, min(int(p.X/4), UTF16Len(c.text))), true
}

// primitiveTester shows c's element with the focus.
func primitiveTester(c TextInputClient) *Tester {
	return NewTester(func() {
		Box().Style(style.Width(250), style.Height(80)).Label("client").TextInputClient(c).AutoFocus()
	}, 300, 100)
}

// What is typed and composed goes to the client, by UTF-16 ranges: the
// window keeps no copy of its text.
func TestTextInputClientCompositionAndReplacement(t *testing.T) {
	c := &primitiveClient{text: "A😀cafe", selection: TextInputSelection{Range: TextInputRange{Start: 7, End: 7}}}
	tt := primitiveTester(c)
	if st := tt.TextInputState(); st.Client == nil || st.Text != "" {
		t.Fatalf("the window copied the client's text: %+v", st)
	}
	tt.Type("!")
	if c.text != "A😀cafe!" {
		t.Fatal(c.text)
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "é", Replace: true, From: 6, To: 7})
	if c.text != "A😀café!" {
		t.Fatal("absolute UTF-16 replacement", c.text)
	}
	c.selection = TextInputSelection{Range: TextInputRange{Start: 6, End: 7}}
	tt.Frame()
	tt.Compose("é", 2)
	if c.text != "A😀café!" || c.mark == nil || *c.mark != (TextInputRange{Start: 6, End: 7}) {
		t.Fatal("preedit", c.text, c.mark)
	}
	tt.Compose("😀", 1)
	if c.selection.Range != (TextInputRange{Start: 7, End: 7}) {
		t.Fatal("the caret confused runes with UTF-16", c.selection)
	}
	tt.Type("é")
	if c.text != "A😀café!" || c.mark != nil {
		t.Fatal("commit", c.text)
	}
}

// refusingClient is the TextClient of a terminal, which refuses a dead
// key's composition after a key it sent as Alt.
type refusingClient struct {
	keysClient
	refuse   bool
	composed []string
}

func (c *refusingClient) Compose(s string, _ int, _ bool, _, _ int) {
	c.composed = append(c.composed, s)
}
func (c *refusingClient) RefusesComposition() bool { return c.refuse }

// TestCompositionTaken: the window tells the system whether the focus took
// a composition, which input methods give up otherwise on macOS: an
// element taking text itself (TextClient) takes it unless it refuses it,
// as a terminal the dead key of a key it sent as Alt, and a text input
// client takes it.
func TestCompositionTaken(t *testing.T) {
	c := &refusingClient{}
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(40)).TextClient(c).AutoFocus()
	}, 200, 100)
	compose := platform.SurfaceEvent{Kind: platform.TextComposition, Text: "´", Caret: 1}
	if !tt.e.event(compose) {
		t.Error("a composition the element took was not taken")
	}
	c.refuse = true
	if tt.e.event(compose) {
		t.Error("a composition the element refused was taken")
	}
	if !slices.Equal(c.composed, []string{"´"}) {
		t.Errorf("composed %q, want the one taken alone", c.composed)
	}
	// Its end still goes, refused or not.
	tt.e.event(platform.SurfaceEvent{Kind: platform.TextComposition})
	if !slices.Equal(c.composed, []string{"´", ""}) {
		t.Errorf("composed %q, want its end too", c.composed)
	}
	client := primitiveTester(&primitiveClient{})
	if !client.e.event(compose) {
		t.Error("a text input client's composition was not taken")
	}
	input := NewTester(func() { TextInput(NewSignal("")).AutoFocus() }, 200, 100)
	if !input.e.event(compose) {
		t.Error("a text input's composition was not taken")
	}
	none := NewTester(func() { Button("Plain").AutoFocus() }, 200, 100)
	if none.e.event(compose) {
		t.Error("a composition with no text focused was taken")
	}
}

// An input method that ends its composition before it commits it, and
// one switched or reset between the two, edit the text once.
func TestTextInputClientNativeEndBeforeCommit(t *testing.T) {
	c := &primitiveClient{text: "abc", selection: TextInputSelection{Range: TextInputRange{Start: 3, End: 3}}}
	tt := primitiveTester(c)
	client := tt.TextInputState().Client
	client.SetMarkedText(nil, "😀", TextInputRange{Start: 2, End: 2})
	var composition platform.InputComposition
	composition.End(client)
	if c.mark != nil || c.text != "abc😀" {
		t.Fatal("unmark removed the text", c.text)
	}
	composition.Replace(client, nil, "é")
	if c.text != "abcé" {
		t.Fatal("end before commit doubled the preedit", c.text)
	}
	client.SetMarkedText(nil, "候補", TextInputRange{Start: 2, End: 2})
	composition.End(client)
	composition.Reset() // the native client was switched or reset
	composition.Replace(client, nil, "!")
	if c.text != "abcé候補!" {
		t.Fatal("a stale commit range survived the reset", c.text)
	}
}

// An input method that gives its composition up with no empty preedit
// first, as IMM32's Microsoft Japanese IME does on Esc, leaves the text
// as it was before the composition.
func TestTextInputClientNativeCancel(t *testing.T) {
	c := &primitiveClient{text: "abc", selection: TextInputSelection{Range: TextInputRange{Start: 1, End: 3}}}
	tt := primitiveTester(c)
	client := tt.TextInputState().Client
	var composition platform.InputComposition
	composition.Cancel(client) // nothing marked: the selection stays
	if c.text != "abc" || c.selection.Range != (TextInputRange{Start: 1, End: 3}) {
		t.Fatal("cancel without a composition changed the text", c.text, c.selection)
	}
	client.SetMarkedText(nil, "にほｎ", TextInputRange{Start: 3, End: 3})
	composition.Cancel(client)
	composition.End(client)
	if c.mark != nil || c.text != "a" {
		t.Fatal("the cancelled composition was kept", c.text, c.mark)
	}
	client.SetMarkedText(nil, "にほん", TextInputRange{Start: 3, End: 3})
	composition.Replace(client, nil, "日本")
	composition.End(client)
	if c.mark != nil || c.text != "a日本" {
		t.Fatal("commit after a cancel", c.text, c.mark)
	}
}

// Input methods read any range of a long text, and its geometry in the
// window; the focus leaving ends a composition, and a client whose element
// lost the focus, or went, edits nothing.
func TestTextInputClientQueriesGeometryAndLifetime(t *testing.T) {
	c := &primitiveClient{text: strings.Repeat("a", 10000), selection: TextInputSelection{Range: TextInputRange{Start: 8000, End: 8000}}}
	show := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Padding(10)).Children(func() {
			Show(show, func() {
				Box().Style(style.Width(200), style.Height(40), style.NoShrink(true)).TextInputClient(c).AutoFocus()
			})
			Button("Other")
		})
	}, 300, 100)
	client := tt.TextInputState().Client
	text, actual := client.TextForRange(TextInputRange{Start: 6000, End: 6004})
	if text != "aaaa" || actual != (TextInputRange{Start: 6000, End: 6004}) {
		t.Fatal("the query was clipped to a context around the caret", text, actual)
	}
	if b, used, ok := client.BoundsForRange(TextInputRange{Start: 3, End: 5}); !ok || b.X != 22 || b.Y != 15 || used != (TextInputRange{Start: 3, End: 5}) {
		t.Fatal("the element's geometry in the window", b, used, ok)
	}
	if index, ok := client.IndexForPoint(26, 15); !ok || index != 4 {
		t.Fatal("the window's point in the element", index, ok)
	}
	c.mark = &TextInputRange{Start: 3, End: 4}
	if err := tt.Click("Other"); err != nil {
		t.Fatal(err)
	}
	if c.mark != nil || c.unmarks != 1 {
		t.Fatal("the focus leaving kept the composition", c.unmarks)
	}
	before := c.changes
	client.ReplaceText(nil, "stale")
	if c.changes != before {
		t.Fatal("a client without the focus was edited")
	}
	show.Set(false)
	tt.Frame()
	client.ReplaceText(nil, "removed")
	if c.changes != before {
		t.Fatal("a client whose element went was edited")
	}
}

// A client of an element made again in place of another's is the one
// input methods edit: the old one edits nothing; an element without one
// leaves them off.
func TestTextInputClientSwapping(t *testing.T) {
	first, second := &primitiveClient{text: "one"}, &primitiveClient{text: "two"}
	which := NewSignal(0)
	tt := NewTester(func() {
		DynamicOn(which.Get, func(i int) {
			switch i {
			case 0:
				Box().Style(style.Width(200), style.Height(50)).TextInputClient(first).AutoFocus()
			case 1:
				Box().Style(style.Width(200), style.Height(50)).TextInputClient(second).AutoFocus()
			default:
				Box().Style(style.Width(200), style.Height(50)).Focusable().AutoFocus()
			}
		})
	}, 250, 60)
	old := tt.TextInputState().Client
	which.Set(1)
	tt.Frame()
	old.ReplaceText(nil, "wrong")
	if first.changes != 0 || second.changes != 0 {
		t.Fatal("the old client's replacement went somewhere")
	}
	tt.Type("new")
	if second.text != "newtwo" {
		t.Fatal(second.text)
	}
	which.Set(2)
	tt.Frame()
	if tt.TextInputState().Active {
		t.Fatal("an element without a client left input methods on")
	}
}

// The text around the caret that GTK's input methods read, and what they
// delete, keep surrogate pairs whole, a reversed selection's caret at its
// start, and reach far.
func TestTextInputSurroundingUnicodeAndReversedSelection(t *testing.T) {
	c := &primitiveClient{text: "A😀bc", selection: TextInputSelection{Range: TextInputRange{Start: 3, End: 5}, Reversed: true}}
	tt := primitiveTester(c)
	client := tt.TextInputState().Client
	ctx := platform.ClientTextContext(client)
	if ctx.Caret != 3 || UTF16ByteOffset(ctx.Text, ctx.Caret) != 5 {
		t.Fatal("reversed caret", ctx)
	}
	if got := platform.ClientDeleteRange(client, -1, 1); got != (TextInputRange{Start: 1, End: 3}) {
		t.Fatal("GTK's delete split a surrogate pair", got)
	}
	c.text = strings.Repeat("a", 6000) + "😀"
	c.selection = TextInputSelection{Range: TextInputRange{Start: 6002, End: 6002}}
	if got := platform.ClientDeleteRange(client, -5000, 5000); got != (TextInputRange{Start: 1001, End: 6002}) {
		t.Fatal("a large delete was clipped", got)
	}
}

// tallClient is the text of a code editor as high as its lines: its caret
// is far down its box.
type tallClient struct {
	primitiveClient
	caretY float32
}

func (c *tallClient) BoundsForRange(r TextInputRange) (Rect, TextInputRange, bool) {
	return Rect{X: 40, Y: c.caretY, W: 1, H: 20}, r, true
}

// Focusing an app's text field taller than the scroll view around it, by
// Tab or by assistive technology and the input methods that act as it,
// scrolls its caret into view, not the top of its box.
func TestFocusRevealsClientCaret(t *testing.T) {
	c := &tallClient{caretY: 1500}
	var view Element
	tt := NewTester(func() {
		view = ScrollView().Label("view").Style(style.Width(style.Fill), style.Height(style.Fill))
		view.Children(func() {
			Box().Style(style.Height(500), style.NoShrink(true))
			Box().Style(style.Width(250), style.Height(2000), style.NoShrink(true)).TextInputClient(c).Role(RoleTextField).Label("code")
			Box().Style(style.Height(500), style.NoShrink(true))
		})
	}, 300, 200)
	y := func() float32 { return tt.e.x(view.node()).scrollY }
	scroll := func(to float32) {
		tt.e.handle(func() { view.ScrollTo(0, to) })
		tt.Frame()
	}
	// The caret is 500+1500 down the content, 20 high, in a view 200 high.
	shows := func() bool { return y() <= 2000 && y()+200 >= 2020 }
	tt.Key(0, KeyTab)
	if !shows() {
		t.Fatalf("Tab into the field scrolled to %v, which doesn't show its caret", y())
	}
	tt.e.handle(func() { tt.e.setFocus(0, false) })
	scroll(0)
	field := accessNode(t, accessOn(tt), platform.RoleTextField, "code")
	tt.e.event(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessFocus})
	tt.Frame()
	if !shows() {
		t.Fatalf("focusing the field scrolled to %v, which doesn't show its caret", y())
	}
	// Up the field, the caret comes into view from above.
	tt.e.handle(func() { tt.e.setFocus(0, false) })
	c.caretY = 100
	scroll(2200)
	tt.e.event(platform.SurfaceEvent{Kind: platform.AccessAction, ID: field.ID, Action: platform.AccessFocus})
	tt.Frame()
	if y() > 600 || y()+200 < 620 {
		t.Fatalf("focusing the field scrolled to %v, which doesn't show its caret at 600", y())
	}
}

// Space types a space into an app's text field in a scroll view, and
// Shift+Space a space too, without paging the view, as in a web page's
// field (#1410); a key that types nothing, as PageDown, still scrolls it.
func TestSpaceInTextClientDoesNotScroll(t *testing.T) {
	c := &primitiveClient{}
	var view Element
	tt := NewTester(func() {
		view = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill))
		view.Children(func() {
			Box().Style(style.Width(250), style.Height(40), style.NoShrink(true)).TextInputClient(c).AutoFocus()
			Box().Style(style.Height(2000), style.NoShrink(true))
		})
	}, 300, 200)
	y := func() float32 { return tt.e.x(view.node()).scrollY }
	tt.Key(0, KeySpace)
	tt.Type(" ")
	if c.text != " " || y() != 0 {
		t.Fatalf("Space typed %q and scrolled to %v", c.text, y())
	}
	tt.Key(0, KeyPageDown)
	tt.Advance(time.Second)
	paged := y()
	if paged == 0 {
		t.Fatal("PageDown did not scroll the view around the field")
	}
	tt.Key(Shift, KeySpace)
	tt.Type(" ")
	tt.Advance(time.Second)
	if c.text != "  " || y() != paged {
		t.Fatalf("Shift+Space typed %q and scrolled from %v to %v", c.text, paged, y())
	}
}

// An element taking text itself (TextClient), whose OnKey leaves the key
// of Space for the text that comes after it, doesn't page the view
// around it either; a read-only text input, which takes no text, does.
func TestSpaceScrollsOnlyWithoutTextFocus(t *testing.T) {
	typed := &typedClient{}
	readOnly := NewSignal(false)
	value := NewSignal("fixed")
	var view Element
	tt := NewTester(func() {
		view = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill))
		view.Children(func() {
			Show(readOnly, func() {
				TextInput(value).ReadOnly(true).Style(style.Width(250)).AutoFocus()
			}, func() {
				Box().Style(style.Width(250), style.Height(40), style.NoShrink(true)).TextClient(typed).AutoFocus()
			})
			Box().Style(style.Height(2000), style.NoShrink(true))
		})
	}, 300, 200)
	y := func() float32 { return tt.e.x(view.node()).scrollY }
	tt.Key(0, KeySpace)
	tt.Type(" ")
	tt.Advance(time.Second)
	if typed.text != " " || y() != 0 {
		t.Fatalf("Space typed %q and scrolled to %v", typed.text, y())
	}
	readOnly.Set(true)
	tt.Frame()
	tt.Key(0, KeySpace)
	tt.Type(" ")
	tt.Advance(time.Second)
	if value.Peek() != "fixed" || y() == 0 {
		t.Fatalf("Space in a read-only input made it %q and scrolled to %v", value.Peek(), y())
	}
}

// typedClient is the TextClient of an element taking text itself, as a
// terminal: it keeps what is typed.
type typedClient struct {
	keysClient
	text string
}

func (c *typedClient) InsertText(s string, _ bool, _, _ int) { c.text += s }

// commandClient is a primitiveClient taking the Edit menu's commands.
type commandClient struct {
	primitiveClient
	commands []string
}

func (c *commandClient) Command(name string, run bool) bool {
	on := name != "copy" && name != "cut" || c.selection.Range.Start != c.selection.Range.End
	if run && on {
		c.commands = append(c.commands, name)
	}
	return on
}

// TestTextInputClientEditMenu: EditItems puts the text field items in
// the context menu of an element of TextInputClient taking the Edit
// menu's commands, as a text input has, with items of its own; choosing
// one comes to the client as the Edit menu's command does.
func TestTextInputClientEditMenu(t *testing.T) {
	c := &commandClient{primitiveClient: primitiveClient{text: "some text", selection: TextInputSelection{Range: TextInputRange{Start: 0, End: 4}}}}
	view := func(menu func(m *Menu)) func() {
		return func() {
			Box().Style(style.Width(250), style.Height(80)).TextInputClient(c).ContextMenu(menu)
		}
	}
	tt := NewTester(view(func(m *Menu) { m.EditItems() }), 300, 100)
	tt.RightClickAt(Point{40, 20})
	if got := tt.Menu(); !slices.Contains(got, "Copy") || !slices.Contains(got, "Paste") || !slices.Contains(got, "Select All") {
		t.Fatalf("the menu: %q", got)
	}
	if err := tt.ChooseMenuItem("Copy"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.commands, []string{"copy"}) {
		t.Fatalf("the commands: %q", c.commands)
	}

	// Without a selection, Copy is there but can't be chosen.
	c.selection = TextInputSelection{Range: TextInputRange{Start: 4, End: 4}}
	own := NewTester(view(func(m *Menu) {
		m.Item("Mine")
		m.EditItems()
	}), 300, 100)
	own.RightClickAt(Point{40, 20})
	if got := own.Menu(); len(got) < 2 || got[0] != "Mine" || !slices.Contains(got, "Copy") {
		t.Fatalf("the menu of one's own: %q", got)
	}
	if err := own.ChooseMenuItem("Copy"); err == nil {
		t.Fatal("chose Copy with nothing selected")
	}
}

// Text inserted while the window is not key, as macOS's Character Viewer
// does after windowDidResignKey:, still reaches the focused element, while
// the focus moving to another element or the element disabled blocks it.
func TestTextInputInsertWhileWindowBlurred(t *testing.T) {
	c := &primitiveClient{text: "hi", selection: TextInputSelection{Range: TextInputRange{Start: 2, End: 2}}}
	disabled := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(200), style.Height(40)).TextInputClient(c).Disabled(disabled).AutoFocus()
			Button("Other")
		})
	}, 250, 100)
	client := tt.TextInputState().Client
	if client == nil {
		t.Fatal("no client")
	}
	blur := func(tt *Tester, on bool) {
		kind := platform.SurfaceFocus
		if !on {
			kind = platform.SurfaceBlur
		}
		tt.e.event(platform.SurfaceEvent{Kind: kind})
	}
	blur(tt, false)
	tt.Frame()
	if tt.TextInputState().Active {
		t.Fatal("input methods stay on in a window without the keyboard")
	}
	// Queries and edits of the client still work while its element keeps
	// the window's focus.
	if got := client.Selection().Range; got != (TextInputRange{Start: 2, End: 2}) {
		t.Fatalf("the selection while blurred is %+v, want {2 2}", got)
	}
	client.ReplaceText(nil, "😀")
	if c.text != "hi😀" {
		t.Fatalf("ReplaceText while blurred made %q", c.text)
	}
	// So does text typed as an event.
	tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "🎉"})
	if c.text != "hi😀🎉" {
		t.Fatalf("text typed while blurred made %q", c.text)
	}
	// No composition starts while it is.
	tt.e.event(platform.SurfaceEvent{Kind: platform.TextComposition, Text: "ni", Caret: 2})
	if c.mark != nil {
		t.Fatalf("a composition while blurred marked %+v", c.mark)
	}
	// Disabling the element blocks them.
	disabled.Set(true)
	tt.Frame()
	client.ReplaceText(nil, "x")
	tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "y"})
	if c.text != "hi😀🎉" {
		t.Fatalf("a disabled element was edited while blurred: %q", c.text)
	}
	// So does the focus moving elsewhere.
	disabled.Set(false)
	tt.Frame()
	blur(tt, true)
	if err := tt.Click("Other"); err != nil {
		t.Fatal(err)
	}
	blur(tt, false)
	client.ReplaceText(nil, "z")
	if c.text != "hi😀🎉" {
		t.Fatalf("an element without the focus was edited while blurred: %q", c.text)
	}

	// An element taking text itself (TextClient), as a terminal, also
	// hears text typed while blurred.
	typed := &typedClient{}
	term := NewTester(func() {
		Box().Style(style.Width(200), style.Height(40)).TextClient(typed).AutoFocus()
	}, 250, 60)
	blur(term, false)
	term.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "🚀"})
	if typed.text != "🚀" {
		t.Fatalf("a TextClient heard %q while blurred", typed.text)
	}
}

// An on-screen keyboard moves the selection that Shift and the arrows
// made: typing then goes where the keyboard put the caret, not over the
// old selection.
func TestKeyboardMovesShiftSelection(t *testing.T) {
	for _, area := range []bool{false, true} {
		v := NewSignal("hello world")
		var sel func() (int, int)
		tt := NewTester(func() {
			if area {
				in := TextAreaBase(v)
				sel = in.TextSelection
				in.Label("field").Style(style.Width(250)).AutoFocus()
			} else {
				in := TextInputBase(v)
				sel = in.TextSelection
				in.Label("field").Style(style.Width(250)).AutoFocus()
			}
		}, 300, 100)
		tt.Key(0, KeyHome)
		for range 5 {
			tt.Key(Shift, KeyRight)
		}
		if a, b := sel(); a != 0 || b != 5 {
			t.Fatalf("area %v: Shift and the arrows chose %d–%d", area, a, b)
		}
		set, ok := tt.TextInputState().Client.(interface{ SetTextSelection(platform.TextRange) })
		if !ok {
			t.Fatalf("area %v: on-screen keyboards can't move the selection", area)
		}
		set.SetTextSelection(platform.TextRange{Start: 8, End: 8})
		if a, b := sel(); a != 8 || b != 8 {
			t.Errorf("area %v: the keyboard put the caret at 8, selection %d–%d", area, a, b)
		}
		tt.Type("X")
		if v.Peek() != "hello woXrld" {
			t.Errorf("area %v: typed %q", area, v.Peek())
		}
	}
}

// A layout's carets, in runes, keep graphemes whole, hit tests find them again, and
// a selection across right-to-left text is more than one box.
func TestTextLayoutGraphemesAndBidiRanges(t *testing.T) {
	// e, a combining accent and an emoji: three runes, two graphemes.
	l := ShapeText("e\u0301😀", style.FontSize(18), 0)
	if p := l.MoveCaret(TextCaretPosition{}, 1); p.Index != 2 {
		t.Fatal("the caret moved into a grapheme", p)
	}
	for _, index := range []int{0, 2, 3} {
		x, y, h := l.Caret(index)
		if got := l.IndexAt(x, y+h/2); got != index {
			t.Fatal("caret hit test", index, got)
		}
	}
	bidi := ShapeText("abc אבג def", style.FontSize(18), 0)
	var rects int
	for _, r := range []TextRange{{Start: 4, End: 6}, {Start: 7, End: 8}} {
		for _, b := range bidi.SelectionVisual(r.Start, r.End, false) {
			if b.W <= 0 || b.H <= 0 {
				t.Fatal("an empty selection box", b)
			}
			rects++
		}
	}
	if rects < 2 {
		t.Fatal("the bidi ranges' boxes collapsed", rects)
	}
}

// Visual carets across right-to-left text, in runes: both edges where the
// direction changes, moving right through it, its ranges, and a hit test
// keeping the visual edge.
func TestTextLayoutVisualCaret(t *testing.T) {
	l := ShapeText("😀 abc אבג def", style.FontSize(18), 0)
	// Runes: 😀 0, space 1, abc 2–4, space 5, אבג 6–8, space 9, def 10–12.
	up, _, _ := l.CaretAt(TextCaretPosition{Index: 6, Affinity: TextUpstream})
	down, _, _ := l.CaretAt(TextCaretPosition{Index: 6, Affinity: TextDownstream})
	if up == down {
		t.Fatal("lost the secondary bidi caret")
	}
	p := TextCaretPosition{Index: 8}
	for _, index := range []int{7, 6, 10} {
		p = l.MoveCaret(p, 1)
		if p.Index != index {
			t.Fatalf("visual navigation %+v, want %d", p, index)
		}
	}
	ranges := l.SelectionRanges(TextCaretPosition{Index: 8}, p)
	if len(ranges) != 2 || ranges[0] != (RuneRange{Start: 6, End: 8}) || ranges[1] != (RuneRange{Start: 9, End: 10}) {
		t.Fatal("visual ranges", ranges)
	}
	_, y, h := l.CaretAt(TextCaretPosition{Index: 6, Affinity: TextUpstream})
	if got, _, _ := l.CaretAt(l.PositionAt(up, y+h/2)); got != up {
		t.Fatalf("the hit test lost the visual edge: %v, want %v", got, up)
	}
}

// A disabled element taking text itself hears no key, and leaves input
// methods off.
func TestDisabledFocusedHandlerDoesNotTakeKeys(t *testing.T) {
	disabled := NewSignal(false)
	keys := 0
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100)).TextClient(keysClient{}).Disabled(disabled).
			OnKey(func(KeyEvent) bool { keys++; return true }).AutoFocus()
	}, 300, 100)
	tt.Key(0, KeyA)
	if keys != 1 {
		t.Fatalf("the enabled element heard %d keys, want 1", keys)
	}
	disabled.Set(true)
	tt.Frame()
	tt.Key(0, KeyA)
	if keys != 1 {
		t.Errorf("the disabled element heard a key: %d in all", keys)
	}
	if tt.e.focusTakesText() || tt.TextInputState().Active {
		t.Error("the disabled element leaves input methods on")
	}
}
