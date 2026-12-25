# Inspector

The inspector shows the elements of a window of native UI in a panel
docked beside the content, as Chrome's developer tools show a page's: the
tree of elements as markup, the style of the one chosen, written in Go,
highlighted over the content, the work each frame does, and issues.

Windows whose developer tools are on open it with View → Toggle Developer
Tools, `F12`, or `Alt+Cmd+I` on macOS and `Ctrl+Shift+I` elsewhere, and
`Shift+Cmd+C` (`Ctrl+Shift+C`) opens it picking an element. Developer
tools are on in development builds, as the web inspector is, and
`WindowOptions.Page.DevTools` turns them on or off for a window:

```go
mygo.NewWindow(mygo.WindowOptions{
	Content: ui.View(app.view),
	Page:    mygo.PageOptions{DevTools: mygo.DevToolsDisabled},
})
```

The panel takes the right of the window, and the view and its overlays
are laid out beside it. Drag the panel's left edge to resize it; in a
window narrower than 520 points it takes half. On a phone held upright it
docks along the bottom instead, the full width of the screen, and leaves
the view the top 45%. It follows the window's theme, light or dark.

Production builds of `mygo build` leave the inspector out, as their
developer tools are off: the build tag `mygo_noinspector` removes it
whole. `mygo build -debug` keeps it, as `MYGO_INSPECTOR=1 mygo build`
does in a production build. Apps built with `go build` keep it unless
`-tags mygo_noinspector` leaves it out.

## Elements

The tree shows each element as a tag: the widget its role says it is, as
`<Button>` or `<List>`, else `<Row>`, `<Column>`, `<Scroll>`, `<Text>`,
and `<Group>` for the elements of a `Show`, `For` or `Dynamic`, with its
`key` and `label` as attributes. An element holding only a text shows it
inline, as `<Button>Add</Button>`. Elements near the root show what is
inside them; the arrow of an element opens and closes it, and Alt-click
opens or closes everything inside. Layers above the view (dialogs,
popovers, menus drawn in the window) follow the view's root as
`<Layer>`.

- Hovering a row highlights its element over the content, as Chrome does:
  its content in blue, padding in green and border in yellow, with its
  size.
- Clicking a row chooses its element; Up and Down move the choice, Left
  closes the element chosen or goes to the one around it, and Right opens
  it or goes into it. The breadcrumbs above its style choose an element of
  the path to it.
- `Cmd+F` (`Ctrl+F`) finds elements by their tag, text, label or key,
  closed in the tree or not: Enter goes to the next match, Shift+Enter to
  the one before, and Escape closes the bar.
- The picker of the toolbar, then a click on the content, chooses the
  element under the pointer: the click goes to the inspector, not to the
  element. Escape stops picking.
- The toolbar's **RTL** button lays the window out [right to
  left](right-to-left.md), and back; the inspector stays left to right.

## Copying

`Cmd+C` (`Ctrl+C`) in the tree copies the element chosen as markup, with
everything inside it open and nothing cut short, for an issue or a chat:

```
<Column key="app">
  <Row key="toolbar">
    <Button>Add</Button>
  </Row>
  <Text>Inside</Text>
</Column>
```

A row's context menu copies its element, or its styles as the Styles tab
shows them, in Go, the fields turned off as comments. **Copy** in
Performance copies the counts as a table of text, and in Issues the
issues, one a line.

## Styles

The element chosen shows its style: the properties it sets (a zero
an attribute set too), then
the styles of its states (`Hover`, `Pressed`, `Focused`, `Disabled`,
`Checked`, `Enter`, `Exit`), marked when they apply, then the text styles
it inherits and the element they come from, its box and what assistive
technology sees of it.

Click a value to type another, in Go, as you would give it to the
property's attribute: `120`, `s.Fill`, `s.Percent(50)`, `s.Pad(8, 16)`,
`s.Hex("#fde68a")`, `s.Palette.Accent.Alpha(0.5)`, `s.Center`. The
package may be written `s.`, `style.`, `ui.`, or left out (`Fill`,
`Center`), and a few shorthands read too: `50%`, `8 16` for padding,
`#fde68a`. The window follows as you type; Enter or clicking away keeps
the value, Escape goes back. `Up` and `Down` move its first number by 1,
with `Shift` by 10 and with `Alt` by 0.1. A value that does not read
shows struck through, and the field is the view's meanwhile.

- The box before a field turns it off and on; before an inherited one, on
  the element it comes from.
- The `+` of a style adds a field, typed as `Opacity: 0.5`, or several,
  comma separated; a name that is no style property shows marked.
- `Shadow`, `Pose` and `Transition` are typed as their Go literals:
  `s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2)}`,
  `s.Transform{Y: -2, Scale: 1.05}`, `&ui.Transition{Animation: ui.Snappy, Pose: true}`, an
  `Animation` as `ui.Smooth`, `ui.Snappy`, `ui.Bouncy` or
  `ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseInOut}`.

The changes apply over what the view sets, so they outlast its bindings
running again, and last until **Reset** or the inspector closes. They
change neither the code nor the view's state. **Copy as Go** puts them on
the clipboard, by element, as the attributes to give after the
element's own, and the properties to remove:

```go
// Column key="box", in Root > Column
.Style(s.Width(180), s.Background(s.Palette.Accent), s.Opacity(0.5))
// Remove Radius (10)
```

## Where an element is made

Below its states, the element chosen shows the file and line of the code
that made it, as `main.go:42`, its whole path in a tooltip: the innermost
call outside package `ui` as the element was made. Click it to open that
line in your editor: the command `MYGO_EDITOR` names, else `VISUAL`'s or
`EDITOR`'s, with the line passed as each editor expects (VS Code and its
forks, Cursor, Zed, Sublime Text, the JetBrains IDEs, TextMate, Vim's and
Emacs's windows, Notepad++). A command with `{file}` and `{line}` says
where they go, for an editor not known: `MYGO_EDITOR='kitty nvim +{line}
{file}'`. Editors that draw in a terminal, which an app does not have,
are passed over. Without an editor the file opens in the system's
application for it. What goes wrong is listed in **Issues**.

Windows with developer tools note where each element is made as it is
made, about half a microsecond each (the calls on the stack, read only for
the element chosen); production builds note nothing. A build with
`-trimpath`, or an app run away from its source, shows the location
without a link.

## Forcing states

The chips above the style force states on the element chosen, to style a
hover or a press without holding the pointer there: `:hover`, `:active`,
`:focus`, `:focus-visible`, `:disabled` and `:checked`. The element shows
the styles of those states, and the tree shows them beside it. The real
focus and pointer stay where they are, and the forced states go when the
inspector closes.

## Showing layouts

Containers laying out two children or more have a `flex` badge in the
tree (`grid` for a grid), and their style a **Show layout** button. Either
keeps their layout over the content until clicked again or the inspector
closes: their padding, the boxes of their children, and the room between
them hatched: the gaps, and the room the children leave. A grid shows its
tracks instead, their lines numbered from 1 as `ColumnStart` and
`RowStart` count them, and its gaps hatched.

## Performance and issues

**Performance** shows the work of the view's last frames, counted as the
engine counts it (`Tester.Stats`): bindings run, nodes made, measured,
arranged, texts shaped, nodes painted anew, subtrees reused from the last
frame, and those moved. A change should cost what it changed, not the
size of the window: a label changing runs its binding, shapes its text,
and paints it and its ancestors. The inspector's own work is left out.

**Issues** lists mistakes, which the toolbar counts:

- A signal read in a component's body, outside any binding, is read once
  as the component is made and never again: the issue says where. Read it
  in a function given to the element, or with `Peek` or `ui.Untrack` on
  purpose. Windows with developer tools log each place once.
- A signal read or written on a goroutine: signals belong to the main
  thread, and the app may panic later, in code that did nothing wrong. The
  issue says where. Read it before the goroutine starts, and write it in
  `Context.Post`. Windows with developer tools log each place once.
- A `ui.Watch` or `ui.Effect` whose first run read no signal depends on
  nothing, and never runs again: the issue says where it was made. It is
  what a compute returning on a plain Go value before reading a signal
  does (`if !dragging { return }`); read the signal first, or keep the
  value in a signal.
- A memo used after the component that made it went, kept on the model
  or an object several views share: read by `Get` or `Peek` (the issue
  says where, and where the memo was made), or still depended on by a
  binding, effect or memo once the teardown that disposed it ended. It
  keeps its last value for good; make the memo in each view that shows
  it, or keep the state in signals of the model. Windows with developer
  tools log each once.
- A `Dynamic` or `DynamicOn` that makes more than 100 nodes anew time
  after time (three times or more in a row, each within 250 ms of the
  last), where it was called, with how many it made: what decides what
  it shows changes on each update. Key it on that alone, and bind the
  rest. A page switched now and then is not listed, however few frames
  went between: frames are drawn as something changes.
- A `DynamicOn` made anew as its key changed though the new key prints
  the same as the old: equal by identity alone, as a new pointer to the
  same contents. It is a hint, as a key may follow identity on purpose.
  Windows with developer tools log each place once.
- Two elements under one parent given the same `Key`: automation finds
  one of them by it.
