package ui

import (
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// accessOf returns what assistive technology reads of the element of
// role r named name, failing the test without one.
func accessOf(t *testing.T, tt *Tester, r AccessRole, name string) AccessInfo {
	t.Helper()
	a, ok := tt.AccessByRole(r, name)
	if !ok {
		t.Fatalf("no element of role %d named %q among %+v", r, name, tt.AccessAll())
	}
	return a
}

// TestTesterAccess checks what Tester.AccessNamed and AccessByRole read of
// the accessibility tree: roles given and found from what elements do,
// names, values and the states elements of the app's own tell.
func TestTesterAccess(t *testing.T) {
	streaming := NewSignal(true)
	agree := NewSignal(false)
	volume := NewSignal(30.0)
	name := NewSignal("Ada")
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Role(RoleStatus).Label("Reply").Busy(streaming)
			Checkbox(agree, "I agree")
			Slider(volume, 0, 100).Label("Volume")
			TextInput(name).Placeholder("Your name").Label("Name")
			Text("Settings").Role(RoleHeading).Level(2)
			Row().Role(RoleNavigation).Label("Main").Children(func() {
				Link("Home", "/")
				Link("Docs", "/docs").Current(CurrentPage)
			})
			Button("More").Expanded(open).OnClick(func() { open.Set(!open.Peek()) })
			Button("Save").Disabled(true)
			Box().Style(style.Width(24), style.Height(24)).Label("Disk").Description("Disk full")
		})
	}, 400, 600)

	reply := accessOf(t, tt, RoleStatus, "Reply")
	if !reply.Busy {
		t.Errorf("Reply: %+v", reply)
	}
	if a, ok := tt.AccessNamed("Reply"); !ok || !reflect.DeepEqual(a, reply) {
		t.Errorf("AccessNamed(Reply) = %+v, %v; AccessByRole found %+v", a, ok, reply)
	}
	streaming.Set(false)
	tt.Frame()
	if accessOf(t, tt, RoleStatus, "Reply").Busy {
		t.Error("Reply is still busy")
	}
	if _, ok := tt.AccessByRole(RoleButton, "Reply"); ok {
		t.Error("found Reply as a button")
	}
	if _, ok := tt.AccessNamed("Nothing"); ok {
		t.Error("found an element named Nothing")
	}
	if box := accessOf(t, tt, RoleCheckBox, "I agree"); box.Checked || !box.Focusable {
		t.Errorf("I agree: %+v", box)
	}
	if err := tt.Click("I agree"); err != nil {
		t.Fatal(err)
	}
	if box := accessOf(t, tt, RoleCheckBox, "I agree"); !box.Checked || !box.Focused {
		t.Errorf("I agree, clicked: %+v", box)
	}
	if v := accessOf(t, tt, RoleSlider, "Volume"); v.Min != 0 || v.Max != 100 || v.Now != 30 {
		t.Errorf("Volume: %+v", v)
	}
	field := accessOf(t, tt, RoleTextField, "Name")
	if field.Value != "Ada" || field.Placeholder != "Your name" || field.Bounds.W <= 0 {
		t.Errorf("Name: %+v", field)
	}
	if r, _ := tt.Find("Name"); r != field.Bounds {
		t.Errorf("Name at %v, Find says %v", field.Bounds, r)
	}
	if h := accessOf(t, tt, RoleHeading, "Settings"); h.Level != 2 {
		t.Errorf("Settings: %+v", h)
	}
	if docs := accessOf(t, tt, RoleLink, "Docs"); docs.Current != CurrentPage {
		t.Errorf("Docs: %+v", docs)
	}
	if home := accessOf(t, tt, RoleLink, "Home"); home.Current != CurrentNone {
		t.Errorf("Home: %+v", home)
	}
	if first := accessOf(t, tt, RoleLink, ""); first.Name != "Home" {
		t.Errorf("the first link is %q", first.Name)
	}
	if more := accessOf(t, tt, RoleButton, "More"); more.Expanded {
		t.Errorf("More: %+v", more)
	}
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if more := accessOf(t, tt, RoleButton, "More"); !more.Expanded {
		t.Errorf("More, opened: %+v", more)
	}
	if save := accessOf(t, tt, RoleButton, "Save"); !save.Disabled || save.Focusable {
		t.Errorf("Save: %+v", save)
	}
	if e := accessOf(t, tt, RoleGroup, "Disk"); e.Description != "Disk full" {
		t.Errorf("Disk: %+v", e)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

// TestTesterAccessReadOnly checks that reading the tree changes nothing:
// it lays out no frame, and asks for none.
func TestTesterAccessReadOnly(t *testing.T) {
	tt := NewTester(func() { Button("OK") }, 200, 100)
	frames := tt.Stats().Frames
	tt.AccessAll()
	tt.AccessByRole(RoleButton, "OK")
	tt.AccessNamed("OK")
	if tt.Stats().Frames != frames || tt.FrameRequested() {
		t.Error("reading the tree made or asked for a frame")
	}
}

// TestAccessProperties checks the properties of elements of the app's
// own: a role description, a popup, a value and a range with its step,
// an orientation, read only and multiline fields, a grid's counts and
// places, and what changes as their signals do.
func TestAccessProperties(t *testing.T) {
	level := NewSignal(40.0)
	readOnly := NewSignal(true)
	valueText := NewSignal("40 percent")
	tt := NewTester(func() {
		Column().Children(func() {
			Column().Role(RoleGroup).Label("Highlights").RoleDescription("carousel").Children(func() {
				Column().Role(RoleGroup).Label("1 of 3").RoleDescription("slide")
			})
			Button("Fruit").HasPopup(PopupListBox)
			Box().Style(style.Width(8), style.Height(100)).Focusable().Role(RoleSlider).Label("Gain").
				Range(0, 100, level).Step(5).Value(valueText).Orientation(Vertical)
			Column().Role(RoleToolbar).Label("Tools").Orientation(Horizontal)
			Box().Role(RoleSeparator).Label("Rule").Orientation(Horizontal | Vertical)
			Box().Focusable().Role(RoleTextField).Label("Notes").ReadOnly(readOnly).Multiline(true)
			Column().Role(RoleGrid).Label("Sheet").RowCount(10_000).ColumnCount(-1).Multiselectable(true).Children(func() {
				Row().Role(RoleRow).RowIndex(4121).Children(func() {
					Text("A").Role(RoleCell).ColumnIndex(3)
				})
			})
		})
	}, 400, 600)
	if n := accessOf(t, tt, RoleGroup, "Highlights"); n.RoleDescription != "carousel" {
		t.Errorf("the carousel's role description %q", n.RoleDescription)
	}
	if n := accessOf(t, tt, RoleGroup, "1 of 3"); n.RoleDescription != "slide" {
		t.Errorf("the slide's role description %q", n.RoleDescription)
	}
	if n := accessOf(t, tt, RoleButton, "Fruit"); n.HasPopup != PopupListBox {
		t.Errorf("the button opens %v", n.HasPopup)
	}
	g := accessOf(t, tt, RoleSlider, "Gain")
	if g.Min != 0 || g.Max != 100 || g.Now != 40 || g.Step != 5 || g.Value != "40 percent" || !g.Vertical || g.Horizontal {
		t.Errorf("Gain: %+v", g)
	}
	if b := accessOf(t, tt, RoleToolbar, "Tools"); !b.Horizontal || b.Vertical {
		t.Errorf("Tools: %+v", b)
	}
	if r := accessOf(t, tt, RoleSeparator, "Rule"); r.Horizontal || r.Vertical {
		t.Errorf("Rule told an orientation: %+v", r)
	}
	if n := accessOf(t, tt, RoleTextField, "Notes"); !n.ReadOnly || !n.Multiline {
		t.Errorf("Notes: %+v", n)
	}
	sheet := accessOf(t, tt, RoleGrid, "Sheet")
	if sheet.RowCount != 10_000 || sheet.ColumnCount != -1 || !sheet.Multiselectable {
		t.Errorf("Sheet: %+v", sheet)
	}
	if c := accessOf(t, tt, RoleCell, "A"); c.ColumnIndex != 3 {
		t.Errorf("cell A: %+v", c)
	}
	if r := tt.AccessAll(); !slices.ContainsFunc(r, func(a AccessInfo) bool { return a.Role == RoleRow && a.RowIndex == 4121 }) {
		t.Errorf("no row at 4121 among %+v", r)
	}
	level.Set(55)
	valueText.Set("55 percent")
	readOnly.Set(false)
	tt.Frame()
	if g := accessOf(t, tt, RoleSlider, "Gain"); g.Now != 55 || g.Value != "55 percent" {
		t.Errorf("Gain, changed: %+v", g)
	}
	if n := accessOf(t, tt, RoleTextField, "Notes"); n.ReadOnly {
		t.Errorf("Notes, editable: %+v", n)
	}
}

// TestAccessKeyShortcuts reads the keys that press elements
// (aria-keyshortcuts) as assistive technology gets them: as the
// platform's menus write them, several separated by spaces, each once,
// and none for an element not given one.
func TestAccessKeyShortcuts(t *testing.T) {
	palette := NewSignal(false)
	tt := NewTester(func() {
		Shortcut(Cmd, KeyK, func() { palette.Set(!palette.Peek()) })
		Row().Role(RoleToolbar).Label("Tools").Children(func() {
			Button("Search").KeyShortcuts(Cmd, KeyK)
			Button("Redo").KeyShortcuts(Cmd|Shift, KeyZ).KeyShortcuts(Cmd, KeyY).KeyShortcuts(Cmd, KeyY)
			Button("Help").KeyShortcuts(Super|Alt, KeyF1)
			Button("Close").Disabled(true).KeyShortcuts(0, KeyEscape)
			Button("Share")
		})
	}, 600, 200)
	want := map[string]string{
		"Search": "Ctrl+K",
		"Redo":   "Ctrl+Shift+Z Ctrl+Y",
		"Help":   "Super+Alt+F1",
		"Close":  "Escape",
		"Share":  "",
	}
	switch runtime.GOOS {
	case "darwin":
		want["Search"], want["Redo"], want["Help"], want["Close"] = "⌘K", "⇧⌘Z ⌘Y", "⌥⌘F1", "⎋"
	case "windows":
		want["Help"] = "Win+Alt+F1"
	}
	for name, keys := range want {
		if a := accessOf(t, tt, RoleButton, name); a.KeyShortcuts != keys {
			t.Errorf("%s's key shortcuts %q, want %q", name, a.KeyShortcuts, keys)
		}
	}
	// It only tells the key, which the view handles.
	tt.Key(Cmd, KeyK)
	if !palette.Peek() {
		t.Error("Cmd+K did not open the palette")
	}
}

// TestRoleNone checks that an element of RoleNone is left out of the tree
// with its children kept under its parent, and that one taking the focus
// is read as a group.
func TestRoleNone(t *testing.T) {
	tt := NewTester(func() {
		Column().Role(RoleList).Label("Fruit").Children(func() {
			Row().Role(RoleNone).Label("Layout").Children(func() {
				Text("Apple").Role(RoleListItem)
			})
			Box().Role(RoleNone).Label("Card").Focusable()
		})
	}, 300, 200)
	if _, ok := tt.AccessNamed("Layout"); ok {
		t.Error("the element of RoleNone is read")
	}
	tree := tt.accessTree()
	var list, apple int = -1, -1
	for i, n := range tree.Nodes {
		switch n.Label {
		case "Fruit":
			list = i
		case "Apple":
			apple = i
		}
	}
	if list < 0 || apple < 0 || tree.Nodes[apple].Parent != list {
		t.Errorf("Apple is not under the list: %+v", tree.Nodes)
	}
	if c := accessOf(t, tt, RoleGroup, "Card"); !c.Focusable {
		t.Errorf("Card: %+v", c)
	}
}

// TestAccessDescriptionLines checks that each Description call adds a
// line, as in 0.11: an earlier call's binding writes its own line, not
// over a later one, and a line made in a Dynamic goes as it runs again.
func TestAccessDescriptionLines(t *testing.T) {
	ahead, behind := NewSignal("2 to push"), NewSignal(1)
	var push Element
	tt := NewTester(func() {
		push = Button("Push").Description(ahead).Description("from main")
		Dynamic(func() {
			n := behind.Get()
			push.Description(func() string { return fmt.Sprintf("%d to pull", n) })
		})
	}, 300, 100)
	desc := func() string { return accessOf(t, tt, RoleButton, "Push").Description }
	if d := desc(); d != "2 to push\nfrom main\n1 to pull" {
		t.Fatalf("description %q", d)
	}
	ahead.Set("3 to push")
	tt.Frame()
	if d := desc(); d != "3 to push\nfrom main\n1 to pull" {
		t.Errorf("after the first line changed: %q", d)
	}
	behind.Set(4)
	tt.Frame()
	if d := desc(); d != "3 to push\nfrom main\n4 to pull" {
		t.Errorf("after the Dynamic ran again: %q", d)
	}
	ahead.Set("")
	tt.Frame()
	if d := desc(); d != "from main\n4 to pull" {
		t.Errorf("after the first line emptied: %q", d)
	}
}

// TestAccessDescriptionOutsideAComponent checks that Description calls
// made in an event handler, which no component takes away, share one
// line, each replacing the last, beside the lines the view gave.
func TestAccessDescriptionOutsideAComponent(t *testing.T) {
	saves := 0
	var save Element
	tt := NewTester(func() {
		save = Button("Save").Description("To disk").OnClick(func() {
			saves++
			save.Description(fmt.Sprintf("Saved %d times", saves))
		})
	}, 300, 100)
	for range 3 {
		tt.Click("Save")
	}
	if d := accessOf(t, tt, RoleButton, "Save").Description; d != "To disk\nSaved 3 times" {
		t.Errorf("after three clicks: %q", d)
	}
}

// TestAccessError checks Element.Error: the element is invalid while the
// message is not empty, which is read first in its description, and
// screen readers read it out as it appears or changes, not as the view is
// made.
func TestAccessError(t *testing.T) {
	email := NewSignal("ada")
	msg := func() string {
		if !slices.Contains([]byte(email.Get()), '@') {
			return "Enter an email address"
		}
		return ""
	}
	tt := NewTester(func() {
		TextInput(email).Label("Email").Description("For receipts").Error(msg)
	}, 300, 100)
	tt.UseScreenReader()
	f := accessOf(t, tt, RoleTextField, "Email")
	if !f.Invalid || f.Description != "Enter an email address\nFor receipts" {
		t.Errorf("Email: %+v", f)
	}
	if a := tt.Announcements(); len(a) != 0 {
		t.Errorf("announced %q as the view was made", a)
	}
	email.Set("ada@example.com")
	tt.Frame()
	if f := accessOf(t, tt, RoleTextField, "Email"); f.Invalid || f.Description != "For receipts" {
		t.Errorf("Email, valid: %+v", f)
	}
	email.Set("ada")
	tt.Frame()
	if a := tt.Announcements(); !slices.Equal(a, []string{"Enter an email address"}) {
		t.Errorf("announced %q", a)
	}
}

// TestBusyCursor checks that the pointer shows CursorProgress over a busy
// element that sets no cursor of its own, and what is under it does.
func TestBusyCursor(t *testing.T) {
	busy := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Busy(busy).Children(func() {
			Box().Style(style.Width(100), style.Height(40), style.Cursor(style.CursorPointer)).Label("Link")
		})
	}, 300, 200)
	tt.MoveTo(Point{200, 150})
	if c := tt.Cursor(); c != style.CursorProgress {
		t.Errorf("cursor over the busy column %v", c)
	}
	tt.MoveTo(Point{20, 20})
	if c := tt.Cursor(); c != style.CursorPointer {
		t.Errorf("cursor over the link %v", c)
	}
	tt.MoveTo(Point{200, 150})
	busy.Set(false)
	tt.Frame()
	if c := tt.Cursor(); c == style.CursorProgress {
		t.Error("the cursor stays busy")
	}
}

// TestTesterAccessAll checks that Tester.AccessAll lists every element in
// reading order, as AccessByRole describes each, and finds a control
// without a name.
func TestTesterAccessAll(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Button("Save")
			ButtonBase().Children(func() { Box().Style(style.Width(16), style.Height(16)) })
			ButtonBase().Label("Close")
		})
	}, 300, 200)
	all := tt.AccessAll()
	var buttons []string
	for _, a := range all {
		if a.Role == RoleButton {
			buttons = append(buttons, a.Name)
		}
	}
	if !slices.Equal(buttons, []string{"Save", "", "Close"}) {
		t.Fatalf("buttons %q of %+v", buttons, all)
	}
	if save, _ := tt.AccessByRole(RoleButton, "Save"); !slices.ContainsFunc(all, func(a AccessInfo) bool { return reflect.DeepEqual(a, save) }) {
		t.Errorf("Save as AccessByRole reads it, %+v, missing", save)
	}
}

// TestAccessPropsWin checks that what the app tells wins over what a
// widget tells of itself: a slider's range and value.
func TestAccessPropsWin(t *testing.T) {
	at := NewSignal(0.5)
	tt := NewTester(func() {
		Slider(at, 0, 1).Label("Zoom").Range(25, 400, func() float64 { return 25 + at.Get()*375 }).Value("212 percent")
	}, 300, 100)
	if z := accessOf(t, tt, RoleSlider, "Zoom"); z.Min != 25 || z.Max != 400 || z.Now != 212.5 || z.Value != "212 percent" {
		t.Errorf("Zoom: %+v", z)
	}
	n := accessNode(t, tt.accessTree(), RoleSlider, "Zoom")
	if n.Actions&platform.ActionSetValue != 0 {
		t.Errorf("Zoom with overridden Range advertises ActionSetValue: %v", n.Actions)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessSetValue, Text: "1"})
	tt.Frame()
	if at.Peek() != 0.5 {
		t.Errorf("Zoom accepted SetValue with overridden Range: %v", at.Peek())
	}
}

// A placeholder given a function, signal or memo follows it, and so does
// the name it gives a field the app named not.
func TestPlaceholderFollows(t *testing.T) {
	ph := NewSignal("Your name")
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(NewSignal("")).Placeholder(ph)
			TextArea(NewSignal("")).Placeholder(func() string { return ph.Get() + "…" }).Label("Bio")
		})
	}, 400, 300)
	if f := accessOf(t, tt, RoleTextField, "Your name"); f.Placeholder != "Your name" {
		t.Errorf("input: %+v", f)
	}
	ph.Set("Ihr Name")
	tt.Frame()
	if f := accessOf(t, tt, RoleTextField, "Ihr Name"); f.Placeholder != "Ihr Name" {
		t.Errorf("input, the placeholder changed: %+v", f)
	}
	if f := accessOf(t, tt, RoleTextField, "Bio"); f.Placeholder != "Ihr Name…" {
		t.Errorf("text area: %+v", f)
	}
}
