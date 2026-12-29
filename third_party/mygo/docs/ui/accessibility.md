# Accessibility

Assistive technology, such as VoiceOver on macOS, Orca on Linux and
Narrator or NVDA on Windows, reads a window's native UI as it reads other
apps: the widgets with their roles, names, values and states, the texts,
and the elements that take the focus, as the content changes. It acts on
them as the keyboard and the pointer would: it focuses elements, presses
buttons, scrolls to items, steps sliders and steppers, expands and
collapses tree items, and edits or selects text inputs.

MyGo builds the accessibility tree only once assistive technology asks, so
apps pay nothing for it otherwise.

## Names and keys

Widgets describe themselves, and `ui.Text` reads as text named by its
content. Controls without visible text, such as sliders, text inputs or
icon-only buttons, need a `Label`, which also finds them in
[tests](testing.md). `Label` takes a string, or a signal, memo or function
giving one:

```go
ui.Slider(volume, 0, 100).Label("Volume")
ui.TextInput(query).Placeholder("Search").Label("Search")
ui.Box().Style(s.Width(24), s.Height(24)).Draw(drawIcon).Label("Unread messages")
```

`Element.Key` names an element for the [automation
plugin](../plugins/automation.md), whose clients find it across runs as
they find keyed rows of `For`, `List`, `Table` and `Tree`:

```go
ui.Button("Add").Key("add").OnClick(add)
```

## Roles

An element appears in the accessibility tree when it is a text, takes the
focus or clicks, or has a `Role` or a `Label`. Built-in widgets set their
own roles; for a custom element drawn as a control of your own, set `Role`:

```go
ui.Box().Style(s.Width(36), s.Height(20)).
	Focusable().Role(ui.RoleSwitch).Label("Wi-Fi").Checked(wifi).
	OnClick(func() { wifi.Set(!wifi.Peek()) })
```

Available roles in `package ui`:

- **Controls:** `RoleButton`, `RoleToggleButton`, `RoleLink`,
  `RoleCheckBox`, `RoleSwitch`, `RoleRadio`, `RoleRadioGroup`,
  `RoleSlider`, `RoleStepper`, `RoleProgress`, `RoleMeter`,
  `RoleTextField`, `RoleDisclosure`, `RolePopUpButton`, `RoleComboBox`,
  `RoleMenuButton`, `RoleColorWell`.
- **Structure and navigation:** `RoleGroup`, `RoleText`, `RoleHeading`,
  `RoleImage`, `RoleScroll`, `RoleSeparator`, `RoleSplitter`,
  `RoleToolbar`, `RoleNavigation`, `RoleTabList`, `RoleTab`,
  `RoleTabPanel`, `RoleStatus`, `RoleLog`, `RoleTimer`, `RoleAlert`,
  `RoleArticle`.
- **Landmarks:** `RoleRegion` (named with `Label`), `RoleMain`,
  `RoleBanner`, `RoleContentInfo`, `RoleComplementary`, `RoleSearch`,
  `RoleForm`, which screen readers list to move between.
- **Collections:** `RoleList`, `RoleListItem`, `RoleListBox`,
  `RoleOption`, `RoleTable`, `RoleRow`, `RoleCell`, `RoleColumnHeader`,
  `RoleRowHeader`, `RoleTree`, `RoleTreeItem`, `RoleTreeGrid`, `RoleGrid`.
  A list box's options are selectable, `Checked` (or `AccessSelected`)
  saying which is selected.
- **Overlays and menus:** `RoleDialog`, `RoleAlertDialog`, `RolePopup`,
  `RoleTooltip`, `RoleMenu`, `RoleMenuBar`, `RoleMenuItem`,
  `RoleMenuItemCheckBox`, `RoleMenuItemRadio`.
- **Document edits:** `RoleDeletion`, `RoleInsertion`, for content removed
  from or added to a document, as a diff's lines or an old price struck
  out:

```go
ui.Row().Style(s.Gap(6)).Children(func() {
	ui.Text("$40").Style(s.Strikethrough(true), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleDeletion)
	ui.Text("$30").Role(ui.RoleInsertion)
})
```

The children of buttons, check boxes, switches, radios, sliders, tabs,
images, menu items and the like are presentational, as in ARIA: such an
element reads as one, named by the texts inside it when it has no
`Label`, so that a button showing an icon and "Save" reads as the button
"Save", not as a button and a text.

## States and visibility

Elements report their interactive states automatically:

- `Focusable()` marks an element as focusable and puts it in Tab order.
- `Disabled(v)` marks an element and those inside it as disabled, takes
  them out of focus and input, applies their `Disabled` styles, and shows
  them at half their opacity. `v` may be a `bool`, signal,
  memo or function.
- `Checked(v)` marks a check box, switch, radio, toggle or menu item as
  checked and applies its `Checked` style.
- `Hidden(v)` hides an element and its children from layout, painting,
  input and assistive technology while keeping their state in memory.
- Modal overlays (`ui.Dialog` and `ui.AlertDialog`) hide everything behind
  them from assistive technology while open.
- `AccessHidden(v)` leaves an element and those inside it out of the tree
  while they still show, as HTML's `aria-hidden`: a page sliding out, the
  cards behind the front one of a stack.
- `IgnoreInput(v)` lets the pointer and the keyboard pass an element and
  those inside it, which still show and read: a row's delete button shown
  only while the row is hovered. With `AccessHidden` too, they are inert.
- `AccessDisabled(v)` tells assistive technology that an element and those
  inside it are unavailable, as HTML's `aria-disabled`, while they keep the
  focus and the pointer: a submit button while the form is not valid,
  whose `Tooltip` says why.
- `AccessSelected(v)` says an option, a tab, a row or a cell is selected
  without showing it as `Checked`; on an option it replaces `Checked`. A
  table or a grid whose rows or cells say it chooses them, as ARIA's grid
  holds its cells' `aria-selected`.
- `AccessMixed(v)` says a check box or a toggle drawn its own way is
  partly on, as ARIA's `aria-checked="mixed"`: a box of a group whose
  boxes differ. `CheckboxStateBase` says it of `CheckMixed`.
- `PositionInSet(pos, size)` gives an element's place among all of its
  set, for a list that makes only the items in view ("12 of 50"). The
  options of a list box, the items of a menu and the tabs of a tab list
  without one are counted among their siblings, as browsers do.
- `Controls(target)` names the element an element controls, as a
  disclosure button's region; screen readers offer to move there.
- `Lang(tag)` sets the language of the texts inside an element, a BCP 47
  tag, in which the text stack draws them, as the Han characters of
  Japanese apart from Chinese.
- `LabelledBy(label)` names an element by another one, as a form's label
  beside its input; `Description(text)` and `DescribedBy(desc)` tell more
  than the name, as help text read after it: a line for each call a
  component makes, while calls from an event handler share one line.
- `Invalid(v)` says what was typed is not valid, and `ErrorMessage(msg)`
  names the element saying why.
- `ActiveDescendant(child)` names the option a field highlights while it
  keeps the focus, as a combobox's (`ComboboxBase` sets it).
- `Sort(dir)` tells the order a table's rows are sorted in by the column
  whose header the element is.

```go
ui.Button("Delete").OnClick(remove).IgnoreInput(func() bool { return !hovered.Get() })
ui.Column().AccessHidden(leaving).Children(oldPage)
ui.Text("直").Lang("ja")
```

## States and properties of your own elements

Built-in widgets tell their states and properties themselves. An element
drawn as a control of your own tells them with these methods, as ARIA's
states and properties do on the web; what they tell wins over what a
widget tells of itself:

- `Expanded(v)` says what the element opens shows (`aria-expanded`), as
  the popup of a button or the section below a header.
- `Busy(v)` says the element's content is about to change
  (`aria-busy`), as a region loading: screen readers wait until it is no
  longer busy to read it, and the pointer shows `s.CursorProgress` over
  it unless what is under the pointer sets a cursor of its own.
- `Value(v)` is what assistive technology reads as the value, as the
  choice a button shows or a range's value in words (`aria-valuetext`).
- `Range(lo, hi, now)` gives a slider, progress bar, meter or stepper of
  your own its range and value, and `Step(step)` how far the keys move it.
- `Level(n)` is the rank of a heading, or how deep an item of a tree is,
  from 1.
- `Current(kind)` says the element is the current one of those around it
  (`aria-current`): `CurrentPage`, `CurrentStep`, `CurrentLocation`,
  `CurrentDate`, `CurrentTime`, `CurrentItem`, or `CurrentNone`.
- `RoleDescription(s)` names the role in the user's words, as a
  "carousel" of slides (`aria-roledescription`).
- `HasPopup(kind)` is the kind of popup the element opens: `PopupMenu`,
  `PopupListBox`, `PopupTree`, `PopupGrid`, `PopupDialog`, or
  `PopupNone`. Menu buttons (`MenuButton`, `Element.Menu`, `MenuBase`,
  `Element.MenuBase`) tell `PopupMenu` themselves.
- `Orientation(o)` says the element runs `ui.Vertical` or
  `ui.Horizontal` (`aria-orientation`); it only tells it.
- `KeyShortcuts(mods, key)` names a key that presses or focuses the
  element (`aria-keyshortcuts`), written as the platform's menus write
  it; handle the key with `Shortcut`. Call it once for each key.
- `Multiselectable(v)`, `ReadOnly(v)`, `Multiline(on)` and
  `Placeholder(v)` tell of a list choosing several items and of a text
  field of your own (`Multiline` and `Placeholder` apply to
  `RoleTextField`).
- `RowCount(n)`, `ColumnCount(n)`, `RowIndex(i)` and `ColumnIndex(i)`
  place the rows and cells of a table or grid of your own that makes only
  those in view among all of them, from 1; a count of -1 is not known.
- `Error(msg)` marks the element's value invalid while `msg` is not
  empty, with `msg` read first in its description and read out by screen
  readers as it appears or changes. A `Field`'s `Error` also shows it
  below the control.
- `Role(ui.RoleNone)` leaves the element out of the tree while the
  elements inside it stay, as a box that only lays them out; one that
  takes the focus is read as a group.

`Expanded`, `Busy`, `Value`, `Placeholder`, `Range`, `Multiselectable`,
`ReadOnly` and `Error` take a value, or a signal, memo or function giving
one, which they follow:

```go
ui.Button("Details").Expanded(open).OnClick(func() { open.Set(!open.Peek()) })
ui.Column().Busy(loading).Children(results)
ui.Box().Style(track).Draw(drawTrack).Focusable().
	Role(ui.RoleSlider).Label("Volume").Range(0, 100, volume).Step(5).
	Orientation(ui.Vertical)
ui.Text("Settings").Role(ui.RoleHeading).Level(2)
ui.Link("Docs", "/docs").Current(ui.CurrentPage)
ui.Button("Search").OnClick(openPalette).KeyShortcuts(ui.Cmd, ui.KeyK)
ui.TextInput(email).Label("Email").Error(func() string {
	if touched.Get() && !strings.Contains(email.Get(), "@") {
		return "Enter an email address"
	}
	return ""
})
```

## Announcements

`Context.Announce` asks screen readers to read a text out once, after what
they are reading: news the focus does not bring, as a task done. Toasts
announce their title and description so.

Elements with the roles of live regions are read out as they change:
what a `RoleLog` gains and a `RoleStatus`'s text after what screen
readers are reading, a `RoleAlert`'s at once. `Tester.Alerts` returns
what alerts read out.

```go
ui.Button("Export").OnClick(func() {
	app.export()
	c.Announce("Exported 12 photos")
})
```

## Custom descriptions

A widget that keeps its own text, such as a code or rich text editor,
tells it with `Element.AccessText`, and one that draws parts with no
element of their own, such as the lines of a diff, adds them with
`Element.AccessChildren`. Both run only while assistive technology reads
the window, so a large document isn't flattened every frame. They are the
hooks MyGo's own editors (`ui/editor`, `ui/richtext`) use, and a package
outside MyGo builds the same widgets with them:

```go
field := ui.Box().Draw(ed.draw).Focusable().TextInputClient(ed).
	Role(ui.RoleTextField).Label("Notes").Multiline(true).Placeholder("Write something").
	AccessText(func(t *ui.AccessText) {
		t.Value = ed.String()
		t.SelStart, t.SelEnd = ed.Selection() // in runes of Value
		t.Runs = append(t.Runs, ui.AccessTextRun{Start: 6, End: 10, Weight: style.Bold})
		t.Lines = ed.lineBoxes(t.Lines) // relative to the element's box
	}).
	AccessChildren(func(add func(ui.AccessChild)) {
		for _, l := range ed.changedLinesInView() {
			add(ui.AccessChild{Key: uint64(l.Number), Role: ui.RoleInsertion,
				Label: l.Text, Bounds: l.Box})
		}
	})
```

`ui.AccessText` holds:

- `Value`, the text, and `SelStart`/`SelEnd`, the selection in runes of
  `Value` (equal for the caret). `fn` gets them pre-filled with what
  `Value` and `Placeholder` told; positions outside the text are cut to
  it.
- `Start`, where `Value` starts in the client's text, in UTF-16 code
  units as its ranges count, when `Value` is only a part of it: what
  assistive technology selects or replaces in `Value` is then selected
  and replaced there, and the text around it stays.
- `Placeholder`, read while the field is empty.
- `Runs`, the formats screen readers announce (`ui.AccessTextRun`: family,
  size, `Weight`, italic, underline, strikethrough, `Color` and
  `Background` as `style.Color`, `Link`, `Heading` rank). Zero fields are
  the field's own format.
- `Lines`, where each line of `Value` shows (`ui.AccessTextLine`: `Line`,
  `Count` for collapsed lines, `Bounds` relative to the element), by which
  assistive technology finds where a range of the text is.

An element with a `TextInputClient` tells the client's text and selection
by itself (converted from UTF-16 to runes) and whether it's read-only;
`AccessText` replaces the text and selection, as `ui/editor` does to tell
only the lines in view of a very large file, with their `Start`.

`ui.AccessChild` is a `Key` (the same from frame to frame, unique among
the element's children), a `Role`, a `Label`, `Value` and `Description`,
and `Bounds` relative to the element's box. Children are read after the
element's own. Mark the element with `el.Repaint()` when what either hook
describes changes; the last call of each says what is told.

## Testing

A `ui.Tester` reads what assistive technology reads.
`Tester.AccessByRole(role, name)` finds the first element of a role and
an accessible name, as Testing Library's `getByRole`, "" for any name;
`Tester.AccessNamed(name)` the first of that name, whatever its role; and
`Tester.AccessAll()` every element in the order screen readers read them.
Each is a `ui.AccessInfo`: its `ID` (the same from frame to frame) and
`ParentID` (0 for a root), role, name, value, description, bounds,
states (`Checked`, `Expanded`, `Selected`, `Busy`, `Disabled`,
`Invalid`, `Focused` and the others) and properties (`Level`,
`Current`, `HasPopup`, `KeyShortcuts`, `Min`, `Max`, `Now`, the
names of the elements it `Controls`, `DescribedBy` and `ErrorMessage`):

```go
tt := ui.NewTester(view, 400, 300)
if a, ok := tt.AccessByRole(ui.RoleSwitch, "Wi-Fi"); !ok || !a.Checked {
	t.Errorf("Wi-Fi: %+v", a)
}
for _, a := range tt.AccessAll() {
	if a.Role == ui.RoleButton && a.Name == "" {
		t.Errorf("a button at %v has no name", a.Bounds)
	}
}
```

A text field's `AccessInfo` also has its `SelStart`, `SelEnd`,
`TextRuns` and `Lines` (their bounds in the window). Reading any of them
runs no frame.

`Tester.Find`, `Click`, `Focus` and `Checked` also match elements by their
text or `Label`. `Tester.UseScreenReader` has the window read as by a
screen reader, after which `Tester.Announcements` returns what the view
announced.
