# Native UI

A window can show a user interface that MyGo draws itself instead of a web
page. You write it in Go with package `ui`: there is no HTML, no JavaScript
and no frontend build, and the window starts no webview, so it opens at
once and uses little memory. MyGo draws it on the GPU, with Metal on macOS,
Direct3D 11 on Windows and OpenGL on Linux.

```go
package main

import (
	"log"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	page = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12))
	big  = s.Of(s.FontSize(40), s.FontWeight(s.Bold))
)

// counter is the window's view. It runs once and makes the elements; the
// count's text is the only one that changes as n does.
func counter() {
	n := ui.NewSignal(0)
	ui.Column().Style(page).Children(func() {
		ui.Textf("%d", n).Style(big)
		ui.PrimaryButton("Increment").OnClick(func() {
			n.Update(func(v int) int { return v + 1 })
		})
	})
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Counter",
			Width:   320,
			Height:  240,
			Content: ui.View(counter),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

`mygo init -template native my-app` starts a native UI project (see
[the CLI](../cli.md#mygo-init)). The [counter example](../../examples/counter-native)
includes a view test, and the [gallery](../../examples/gallery) shows the
controls and layouts.

One app can have windows of both kinds. Native UI suits tools, settings,
inspectors and utilities, and apps that must start instantly; a web page
suits rich documents, existing web code and anything that needs what only
a browser has. Screen readers and other assistive technology read native
UI as they read other apps (see [Accessibility](accessibility.md)).

## The model

A view is a plain function that **runs once**, as the window opens, and
makes elements: `ui.Column()`, `ui.Text(…)`, `ui.Button(…)`. The elements
last as long as the window. Nothing runs again for every frame.

- **State is signals.** `ui.NewSignal(0)` holds a value; `Get` reads it,
  `Set` and `Update` change it. `ui.NewMemo` derives a value from others
  and keeps it until they change.
- **Properties bind.** A property takes a value, or a signal, a memo or a
  function giving one: `ui.Text("Hi")` never changes, `ui.Text(name)`
  follows the signal `name`, and `Disabled(func() bool { return
  n.Get() == 0 })` follows `n`. When a signal changes, only the
  properties that read it run again, and only what they change is laid
  out and painted. `ui.Textf("%d items", count)` follows the signals among
  its arguments.
- **Structure that changes is an element too.** A plain `if` or `for` in
  a view runs once. `ui.Show(cond, then, otherwise)` shows one branch or
  the other as `cond` changes, `ui.For(items, key, row)` makes a row per
  item and keeps rows by their keys, and `ui.Dynamic(fn)` runs plain Go
  again when what it read changes (`ui.DynamicOn(key, fn)` when only a
  key should).
- **Looks are style attributes** of package `style`, imported as `s`:
  `.Style(s.Width(s.Fill), s.Padding(16), s.Background(s.Palette.Surface))`.
  `s.Of` bundles them into a value shared between elements, later
  attributes win, each sets exactly its value (`0` and `false` too), and
  states (`s.Hover`, `s.Pressed`,
  `s.Focused`, `s.Disabled`, `s.Checked`) are attributes too.
- **Events are handlers.** `OnClick`, `OnKey`, `OnSubmit` and
  `ui.Shortcut` run between frames and change signals. Widgets that edit a
  value take its signal: `ui.TextInput(draft)`, `ui.Checkbox(done,
  "Done")`. Their `OnChange` runs after the user changes the value, not
  after the app sets the signal.
- **The window's services** (its theme, clock, clipboard, toasts) are
  methods of the `*ui.Context` that `ui.Current()` returns while the view
  is made and while handlers run.
- **Tests run views without a window.** `ui.NewTester(view, w, h)` clicks,
  types and reads the texts, and counts the work each change does
  (`Stats`); see [Testing](testing.md).

[Views](views.md) explains each of these, and [Migration](migration.md)
moves code written for the `ui` before 1.0, whose views ran every frame.

## Guides

- [Views](views.md): components that run once, signals, bindings,
  `Show`, `For` and `Dynamic`, handlers, and changing the state from other
  goroutines.
- [Data, effects, and errors](data.md): `NewAsync` for values fetched off
  the main thread, `Loading` and `Errored` around what reads them,
  `IsPending` and `Refresh`, `Watch` and where signals are written,
  `Flush`, and writable memos.
- [Layout](layout.md): rows and columns, sizes, spacing, alignment and
  positioning.
- [Text](text.md): text and its style, rich text, links within sentences,
  and fonts.
- [Styling and themes](styling.md): style attributes and package `style`,
  backgrounds, borders, shadows, states, and the theme that follows the
  desktop.
- [Input](input.md): the pointer, the keyboard focus, shortcuts, the keys
  held, input methods, dropped files, and widgets that take every key.
- [Drag and drop](drag-and-drop.md): values dragged within the window, and
  data dragged to and from other apps.
- [Pages and navigation](navigation.md): a router of pages with a history,
  layouts, and going back and forward.
- [Overlays](overlays.md): what dialogs, popovers and the layer above the
  window share: the focus, Escape, and what is behind them.
- [Accessibility](accessibility.md): what screen readers see, naming
  elements, roles, descriptions and announcements.
- [Right to left](right-to-left.md): interfaces laid out from the right
  for Arabic and Hebrew.
- [Languages](../i18n.md#native-ui): the window's language and regional
  formats, numbers and dates written in them, and the controls' own
  strings.
- [Drawing](drawing.md): painting on elements with paths, gradients,
  images and text.
- [Shaders](shaders.md): pixels computed on the GPU by shaders written in
  Go's syntax, with values and images the app passes them.
- [Transitions](transitions.md): elements that move, resize, recolor and
  fade smoothly as their style changes, and come and go.
- [Motion](motion.md): springs and curves, poses that only paint, content
  that rolls and crossfades, and less motion.
- [Transforms](transforms.md): visual translation, scaling and rotation of
  any element, which the pointer follows.
- [Custom widgets](custom-widgets.md): widgets of your own, from elements,
  handlers, base styles and drawing, or from the built-in widgets' bases
  without a look.
- [Windows with native UI](windows.md): window options, title bars drawn by
  the view, and vibrancy.
- [Testing](testing.md): running a view without a window, as fast as a unit
  test, and budgets of the work a change does.
- [Inspector](inspector.md): the elements of a window, their styles and the
  work frames do, beside the content.
- [Rendering](rendering.md): how MyGo draws, on the GPU or the CPU.
- [Browsers](browsers.md): the same app in a page, compiled to
  WebAssembly and drawn with WebGL 2.
- [Migration](migration.md): from the `ui` before 1.0, whose views ran
  every frame, to views that run once.
- [Performance](performance.md): what a change costs, and how to keep it
  small.

## Actions

- [Command palette](command-palette.md): searchable app commands, keyboard
  navigation and a virtualized results list (`ui/command`).
- [Button](button.md): a push button, plain or in the accent color.
- [Link](link.md): text that opens a URL, or a page of a router.
- [Menu button](menu-button.md): a button opening a menu below it, the
  system's or one MyGo draws in the window with the theme's look.
- [Split button](split-button.md): a button joined to an arrow opening a
  menu of related actions.
- [Context menu](context-menu.md): a menu of the system's for any element,
  on a right click, or one MyGo draws in the window with the theme's look.
- [Toggle](toggle.md): a button that stays pressed, and toggles joined in a
  group.
- [Segmented control](segmented.md): segments choosing one of a few views.
- [Toolbar](toolbar.md): a row of controls along a window.

## Choices

- [Checkbox](checkbox.md): a check box that turns an option on and off.
- [Switch](switch.md): a switch that turns a setting on and off.
- [Radio](radio.md): radio buttons choosing one value, in a group, and
  check box groups.
- [Select](select.md): a drop-down choosing one of a list, or several.
- [Slider](slider.md): a slider setting a value in a range.
- [Range slider](range-slider.md): two knobs setting a low and a high
  value.
- [Stepper](stepper.md): arrows stepping a value up and down.
- [Rating](rating.md): stars setting a rating.

## Text input

- [Text input](text-input.md): text on one line or several, with selection,
  undo, the clipboard and input methods.
- [Text-input primitives](text-input-client.md): text an element of your
  own edits, with the system's input methods and the Edit menu.
- [Number input](number-input.md): a number in a range, typed or stepped.
- [Scrub area](scrub-area.md): a label the pointer drags across to change
  a number, as in design tools.
- [Decimal input](decimal-input.md): an exact decimal, as an amount of money,
  typed or stepped, never rounded.
- [One-time code input](one-time-code-input.md): a code of a box a
  character, as a sign-in's verification code.
- [Search field](search-field.md): a field for searching, which Escape
  clears.
- [Combobox](combobox.md): a field choosing one of a list, which typing
  filters.
- [Autocomplete](autocomplete.md): a text input suggesting what was
  typed.
- [Token field](token-field.md): a list of strings as chips, as tags or
  recipients.
- [Shortcut recorder](shortcut-recorder.md): a field where the user sets a
  keyboard shortcut by pressing it.
- [Editable text](editable-text.md): a text renamed in place, as a file's
  name in Finder.
- [Find bar](find-bar.md): a bar for finding text, with the count of
  matches.
- [Rich text editor](rich-text-editor.md): attributed text with formats,
  links, headings, lists, tasks and images, the shortcuts and Format menu
  of word processors, rich copy and paste, and Markdown.

## Code

- [Code editor](code-editor.md): an editor of code as Zed's, with
  highlighting, several carets, folding, completions and diagnostics, for
  files of any size.
- [Diff viewer](diff-viewer.md): the changes between two texts, side by
  side or unified, with the new text editable and changes to review.

## Documents

- [Markdown](markdown.md): CommonMark and GitHub's Markdown, as finished
  documents or a language model's replies streaming in.

## Dates and colors

- [Calendar](calendar.md): a month choosing a day.
- [Date input](date-input.md): a date in a field, chosen in a calendar below
  it.
- [Date range](date-range.md): a range of days, from one to another, in a
  calendar or a field.
- [Time input](time-input.md): the time of day, its hours and minutes typed
  or stepped.
- [Color picker](color-picker.md): a color well, and the picker it opens
 .

## Collections

- [List](list.md): rows of any number and height, made only while in view.
- [Table](table.md): rows in columns that the user sorts and resizes.
- [Tree](tree.md): items that open and close, made only while in view.
- [Outline](outline.md): a tree of any size, as a list or a table.
- [Grid view](grid-view.md): items in a grid of any size, as a photo
  library.

## Containers

- [Scroll view](scroll.md): containers that scroll their children.
- [Grid](grid.md): children in columns and rows, as CSS grid lays them out
 .
- [Split view](split.md): two panes with a divider the user drags.
- [Collapsible](collapsible.md): content that a label shows and hides.
- [Accordion](accordion.md): sections that open and close, one above the
  other.
- [Form](form.md): labeled controls with descriptions and errors.
- [Web view](web-view.md): a web page in the window, under the native UI
  painted after it, as menus and dialogs.

## Navigation

- [Tabs](tabs.md): a row of tabs choosing a page.
- [Sidebar](sidebar.md): a source list of items in sections, as Finder's.
- [Breadcrumbs](breadcrumbs.md): a path whose items take the user back.
- [Back and forward buttons](history-buttons.md): buttons going through a
  router's history.

## Dialogs and messages

- [Dialog](dialog.md): a dialog over the dimmed window, or one for each
  value a signal holds (`DialogFor`), as the item being edited.
- [Alert dialog](alert-dialog.md): a question about something important,
  with buttons.
- [Popover](popover.md): a panel below an element.
- [Preview card](preview-card.md): a preview of what a link or a mention
  points to, shown as the pointer rests on it.
- [Tooltip](tooltip.md): a tip shown as the pointer rests on an element, or
  the keyboard focus comes to it.
- [Toast](toast.md): a short message near the bottom of the window, with an
  action or not.

## Status

- [Progress bar](progress.md): work done so far.
- [Spinner](spinner.md): spokes turning while work of unknown length goes
  on.
- [Meter](meter.md): a value in a range, colored by its level.
- [Badge](badge.md): a short text in a pill, as a count.

## Charts

- [Charts](chart.md): scales, axes and marks without a look, for bars,
  lines, areas, stacks and donuts, and a selection the pointer and the
  keyboard move.

## Images

- [Image](image.md): bitmaps and SVGs in their own colors.
- [Video](video.md): video files and streams played by the system's media
  engine, and animated GIFs and PNGs.
- [Icon](icon.md): SVG icons in the color of the text.
- [Avatar](avatar.md): a picture of a person, or their initials.
