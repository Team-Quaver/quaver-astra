# Diff viewer

<!-- preview diff-viewer 340 -->

`editor.DiffView` shows the changes between two texts side by side or unified,
with inline word diffs, collapsed unchanged lines, and optional live editing
of the new side. Each side is a [code editor](code-editor.md) with syntax
highlighting, selections, and commands, laying out and painting only the lines
in view.

```go
import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

lang := editor.LanguageFor("main.go")
before, after := editor.NewBuffer(original), editor.NewBuffer(edited)
before.SetLanguage(lang)
after.SetLanguage(lang)
diff := &editor.DiffState{Old: before, New: after, Editable: true}

// In the view:
editor.DiffView(diff).Style(s.Grow(1), s.Width(s.Fill))
```

A `DiffState` holds the two buffers, options, expanded ranges, and scroll
position. Zero option fields use the defaults. When you modify fields on
`DiffState` after `DiffView` is mounted, call `diff.Refresh()` (switching
`Layout` between `DiffSplit` and `DiffUnified` requires remounting `DiffView`,
for example inside `ui.Dynamic`).

The viewer follows edits in either buffer automatically. Bindings that read
`diff.Hunks()`, `diff.Stats()`, or `diff.Comparing()` follow changes
reactively.

Texts totaling more than 10,000 lines or 1 MB are diffed off the main thread
so opening large files never stalls the UI: `Comparing()` reports true until
the diff finishes, while edits to `New` keep working. Meanwhile the viewer
keeps the changes it found before, moved with the edits since, so resetting
both buffers to a file read again keeps the folds, and the annotations on
lines that did not change keep their elements.

An empty non-editable side shows no lines (as `git diff` counts them), and
lines are compared with their final newlines, marking a missing final newline
with `"No newline at end of file"`. An `Editable` diff keeps the trailing
empty line after the final newline so typing can append lines.

## Comparing whitespace

Set `IgnoreWhitespace: true` to review a re-indented block with only its
other changes marked. It ignores ASCII whitespace within each line when
matching lines, so whitespace-only edits are treated as unchanged in the
view, `Hunks()`, and `Stats()`. The view still displays the original text
of each side wherever those lines are visible, and the highlights within
changed lines leave out whitespace around the words changed. Added or
removed lines and the read-only viewer's missing-final-newline marker are
still compared.

Whitespace can change program behavior in indentation-sensitive languages or
inside strings. Keep the default exact comparison available to reviewers.
To switch a mounted view, set `diff.IgnoreWhitespace` and call `diff.Refresh()`.
Revert and Keep copy the original lines of the displayed hunk, including
their whitespace. A partial `SetPatch` view follows its supplied changes.
With complete files from `SetPatchFiles`, switching the option compares the
buffers again.

## Layout

- `Layout`: `editor.DiffSplit` (old left, new right, scrolling together) or
  `editor.DiffUnified` (deleted lines inline above their change).
- `SplitPercent`: percentage of width for the old side in split layout (50%
  when 0). Users can drag the divider or move it with arrow keys while
  focused; save `diff.SplitPercent` to persist their preference.
- `Connectors`: in split layout, widens the line between the sides into a
  column where a band joins each change on the old side to its place on the
  new one, as an IDE's diff does. Each side keeps its own height, with no
  blank filler across from the lines the other adds, and both scroll
  together by the same distance; a side lacking the lines of a change gets
  a line across where they would go, leading to the band. The bands take the
  colors of the lines at their ends, and `DiffBars` change bars give way to
  them. Each side has its own separators, the new side's showing the bar
  alone: a `RenderSeparator` gets those with `Blank` set. It does nothing in
  unified layout and is off by default.
- `SideMin`: the least width of each side in split layout, in DIPs, where
  the app needs more than the gutter and 12 columns of text, as for cards
  shown by a side's lines. The divider stops there, and so does the range
  assistive technology reads.
- `Inline`: `editor.DiffInlineWordAlt` (default, joins words 1 char apart),
  `DiffInlineWord`, `DiffInlineWordLine`, `DiffInlineChar`, or
  `DiffInlineNone`.
- `Indicators`: `editor.DiffBars` (default), `DiffClassic` (`+` / `-`), or
  `DiffNoIndicators`. `NoBackground` hides changed-line tints;
  `NoLineNumbers` hides line numbers.
- `ContextLines`: unchanged lines kept around changes (3 when 0; negative for
  none). Collapsed runs show separators expanding `ExpansionLines` (100 when
  0) per click, or all with Shift. `ExpandUnchanged`, `ExpandAll()`, and
  `CollapseAll()` control collapsing, and `Expanded()` reports whether lines
  are shown that `CollapseAll()` would collapse. Expanding keeps
  the first line in view where it is: lines expanded above it, as those
  before the first change, come in above the view.
- `Wrap` wraps long lines while keeping paired rows aligned; `FitContent`
  sizes the viewer to all its lines for embedding inside a scroll view.
- `ScrollPastEnd`, `KeepScrollbars`, `NoScrollbars`, `Font`, `LineHeight`,
  `TabSize`, `BracketColors`, `Theme`, `Bindings`, and `MultiCursorModifier`
  match [Code editor](code-editor.md#options).
- The vertical scroll bar marks changes from both sides using the theme's
  `Added`, `Deleted`, and `Modified` colors; click or drag its track to
  navigate. Use `ScrollMarks` to add app marks, such as review comments, on
  either side (calling `diff.Refresh()` after updating). Each
  `editor.DiffScrollMark` colors a zero-based, end-exclusive range `[Start, End)`
  and follows collapsed context, wrapping, and unified deletions. Use indices
  in the side's current buffer (which for `SetPatch` contains the lines of
  the patch), and update the ranges when editing moves them:

  ```go
  diff.ScrollMarks = []editor.DiffScrollMark{
  	{Side: editor.DiffOld, Start: 12, End: 13, Color: commentColor},
  }
  diff.Refresh()
  ```

  With `FitContent`, the surrounding container handles scrolling, so the diff
  has no vertical track for marks.

## Editing and review

With `Editable: true`, the new side edits like a code editor while the diff
updates on every keystroke. `EditableOriginal: true` makes the old side of a
split view editable too, for a tool that compares two texts the user types in;
a unified view keeps the old lines read-only. Cmd+F8 / Shift+Cmd+F8 (Alt+F5 /
Shift+Alt+F5 off macOS) jump between changes, as does `GoToHunk`.

- `HunkActions: true` shows Revert and Keep buttons on the hovered or active
  hunk (`Revert(i)` restores old lines in `New`; `Accept(i)` copies new lines
  into `Old`). They are at the end of its first line, or of the nearest row
  that ends before them when that one is too long.
- `LineSelection: true` lets clicking, Shift-clicking, or dragging line
  numbers select a `DiffLineRange`, reported by `OnLineSelection` and
  readable/settable via `SelectedLines`, `SetSelectedLines`, and
  `DraggingLines`. A finger drags the numbers too, and scrolls the diff from
  elsewhere. Clicking the one line selected clears the selection,
  which `OnLineSelection` reports with the zero range (`SelectedLines`
  then returns false); `SetSelectedLines` reports nothing.
- `SetExtraSelectedLines` paints further line ranges as selected, beside
  the one `SetSelectedLines` holds. They only change how the lines look:
  clicks and keys still extend the one range, which an app that keeps
  several independent selections uses as the latest. Pass nil to clear
  them.
- `LineActions` put what `RenderLineActions` builds at the right edge of
  the row of a line of a side (`DiffLineAction`: `Side`, `Line` and a
  `Key` that tells them apart), as the buttons a merge tool puts on a
  conflict marker. They take no room of their own and follow the line as
  the sides scroll, edit and rewrap; a line in a collapsed run has none.
  A unified view shows the old side's on its rows too.
- `Flagged` marks lines of a side (`DiffFlag`: `Side`, `First`, `Last`) in
  the warning color, with a `!` sign in `DiffClassic`, as the lines of a
  merge conflict. A unified view marks the old side's on its rows too.
- `GutterMarks` mark lines of a side in its gutter (`DiffGutterMark`: `Side`
  and a `GutterMark`: `Line`, `Color`, `Icon`, `Tooltip`), as a `State`'s
  do: an icon by the line number, its tooltip shown while the pointer rests
  on it, as a linter's or a scanner's finding on an added line. Lines are
  numbered as `Flagged`'s. Both sides of a split view keep as wide an icon
  column, so that they wrap alike; a unified view shows the old side's on
  its rows too, a deleted line's in its block.
- `NoCaretFind` opens the find bar without the word at the caret: only a
  selection seeds its query. `BarOpen()` reports whether a find or go-to-line
  bar shows over the view.
- `editor.DiffView(diff).ContextMenu(build)` replaces the editor's context menu
  on both sides.
- `OnGutterButton` shows a `+` button on the hovered line's gutter and calls
  the callback with its `DiffLineRange`.
- `Annotations` and `RenderAnnotation` reserve room under lines for review
  comments or inline widgets:

```go
diff.HunkActions = true
diff.OnGutterButton = func(r editor.DiffLineRange) {
	comments = append(comments, comment{side: r.Side, line: r.End})
	diff.Annotations = append(diff.Annotations, editor.DiffAnnotation{
		Side: r.Side, Line: r.End, Height: 72, Key: len(comments) - 1,
	})
	diff.Refresh()
}
diff.RenderAnnotation = func(a editor.DiffAnnotation) {
	commentView(comments[a.Key.(int)])
}
```

A non-nil `Key` is the annotation's identity while it is mounted. Changing
only `Line` moves the existing element, so an input in it keeps its focus and
caret. `RenderAnnotation` is called once per mount; the `a` it receives is the
annotation at that mount. Use `Key` to read the annotation's current app data,
and keep changing data in signals. With `Key == nil`, the annotation keeps its
line-based identity and is rebuilt when `Line` changes.

To replace both texts without replacing `DiffState` or its mounted annotation
elements, reset the existing buffers and refresh the viewer:

```go
diff.Old.Reset(newOld)
diff.New.Reset(newNew)
diff.Refresh()
```

A split view has one find: its bar is on the new side, and the old side
follows its query and options. Matches on both sides light up, are counted
together (`FindBar.Matches`) and stepped through together, the old side's
first. Ctrl/Cmd+F with the keyboard on the old side opens the new side's
bar, Find Next and Find Previous there step the same search from its caret,
and closing the bar closes the search on both. Replace changes the new
side's matches only, the old side being read-only.

`ActiveSide`, `Cursor`, `CursorPos`, `CurrentHunk`, `Run`, `Find`,
`FindQuery`, `SetFindQuery`, and `Focus` control the active side from toolbars
or menus:

```go
ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
	ui.Button("Find").OnClick(func() { diff.Run(editor.Find) })
	ui.Text(func() string {
		n := len(diff.Hunks())
		i, _ := diff.CurrentHunk()
		if i < 0 {
			return fmt.Sprintf("%d changes", n)
		}
		return fmt.Sprintf("%d of %d", i+1, n)
	})
	ui.Button("Next change").OnClick(func() {
		i, _ := diff.CurrentHunk()
		diff.GoToHunk(i + 1)
		diff.Focus()
	})
	ui.Button("Revert change").OnClick(func() {
		if i, inside := diff.CurrentHunk(); inside {
			diff.Revert(i)
		}
	})
})
```

### Minimap with `OnView`

`ScrollX(side)` and `MaxScrollX(side)` tell how far a side's lines are
scrolled sideways and how far they scroll, as an `OnScroll` around the viewer
reads whether a sideways swipe is the viewer's.
`ScrollY`, `SetScrollY`, `ViewportHeight`, and `LineTop(side, line)` report
and control the scroll geometry, and `OnView` runs whenever the diff scrolls,
resizes, or changes height so a custom minimap repaints only when needed:

```go
var scale float64
var mini ui.Element

diff.OnView = func() { mini.Repaint() }

ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
	editor.DiffView(diff).Style(s.Grow(1), s.Height(s.Fill))
	mini = ui.Box().Style(s.Width(18), s.Height(s.Fill)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			scale = float64(r.H) / max(diff.LineTop(editor.DiffNew, diff.New.LineCount()), 1)
			at := func(y float64) float32 { return r.Y + float32(y*scale) }
			for _, h := range diff.Hunks() {
				top := at(min(diff.LineTop(editor.DiffOld, h.OldStart), diff.LineTop(editor.DiffNew, h.NewStart)))
				bottom := at(max(diff.LineTop(editor.DiffOld, h.OldEnd), diff.LineTop(editor.DiffNew, h.NewEnd)))
				p.Fill(ui.Rect{X: r.X, Y: top, W: r.W, H: max(bottom-top, 2)}, changeColor, 0)
			}
			view := ui.Rect{X: r.X, Y: at(diff.ScrollY()), W: r.W, H: float32(diff.ViewportHeight() * scale)}
			p.Border(view, p.Theme().Border, 1, 0)
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress || ev.Kind == ui.PointerMove && ev.Button == 0 {
				diff.SetScrollY(float64(ev.Y)/max(scale, 1e-9) - diff.ViewportHeight()/2)
			}
		})
})
```

## Styling

`Theme` colors the diff as in [Code editor](code-editor.md#themes), tinting
changed lines from `Added`, `Deleted`, and `Modified`.

`RenderSeparator`, `RenderHunkActions`, and `RenderGutterButton` replace
`editor.DefaultSeparator`, `editor.DefaultHunkActions`, and
`editor.DefaultGutterButton` (and `RenderFindBar` / `RenderGoToLine` customize
the sides' bars):

```go
diff.RenderSeparator = func(sep ui.Element, info *editor.DiffSeparator) {
	sep.Style(s.Padding(4)).Children(func() {
		if info.Lines == 0 { // a patch hunk header
			ui.Text(info.Header).Style(s.Font("monospace"))
			return
		}
		ui.Button(fmt.Sprintf("Show %d hidden lines", info.Lines)).OnClick(info.ExpandAll)
	})
}

diff.RenderHunkActions = func(bar ui.Element, a *editor.DiffHunkActions) {
	bar.Style(s.Direction(s.Horizontal), s.Gap(4)).Children(func() {
		ui.Button("Reject").OnClick(a.Revert)
		ui.PrimaryButton("Accept").OnClick(a.Keep)
	})
}
```

- `DiffSeparator`: `Lines`, `Step`, `First`, `Last`, `Header`, `ExpandUp()`,
  `ExpandDown()`, `ExpandAll()`, `Font()`, `Theme()`.
- `DiffHunkActions`: `Index`, `Hunk`, `Revert()`, `Keep()`.

## Patches

`editor.ParsePatch` parses unified diffs (`git diff`, `diff -u`), including
copies, renames, modes, and new/deleted files. `FilePatch.Apply` applies a
patch to a file's text. `SetPatch` displays a patch's hunks without full files, and
`SetPatchFiles(f, old, new)` displays full files aligned to the patch's exact
hunks (returning an error if binary or mismatched):

```go
files, err := editor.ParsePatch(output)
if err != nil {
	return err
}
for _, f := range files {
	d := &editor.DiffState{}
	if err := d.SetPatchFiles(f, oldText, newText); err != nil {
		d.SetPatch(f)
	}
	diffs = append(diffs, d)
}
```

`FilePatch.Format`, `editor.FormatPatch`, and
`editor.DiffPatch(oldName, newName, old, new)` write unified patches back out:

```go
p := editor.DiffPatch("notes.md", "notes.md", before, after)
if err := os.WriteFile("notes.patch", []byte(p.Format()), 0o644); err != nil {
	return err
}
```

When the two file names are nonempty and differ, `Format` writes a rename by
default. Set `p.Copy = true` to keep the source file. `ParsePatch` sets this
flag automatically for Git copies.

## Accessibility

Assistive technology sees each side as a text field (`"Old text"` and
`"New text"`), the split divider as a `RoleSplitter` (`"Divider"`), and every
visible line as its own accessible node described by its line number: added
lines have `ui.RoleInsertion`, deleted lines `ui.RoleDeletion`, and unchanged
lines `ui.RoleText`. Separators and hunk action buttons are labeled in the
window's language:

```go
for _, a := range tt.AccessAll() {
	if a.Role == ui.RoleInsertion {
		fmt.Println("added:", a.Description, a.Name)
	}
}
```
