# Performance

In MyGo 1.0, the cost of a frame follows **what changed**, not how many
elements are in the window.

## How the retained engine stays fast

- **Views run once.** Components construct their elements when mounted and
  never rebuild on unrelated updates.
- **Pointer-free hot nodes.** Element layout and paint records live in a
  flat slice linked by 32-bit indices, with style IDs instead of structs
  and side tables for strings and closures. Go's garbage collector does
  not scan the element tree.
- **Interned styles.** Each window keeps one copy of every distinct
  style: thousands of rows with the same bundle share one entry and a
  4-byte ID, which the bundle keeps.
- **Hierarchical dirty bits.** Every node packs its own dirty flags in the
  low 16 bits and the union of its subtree's flags in the high 16 bits.
  Layout and paint skip clean subtrees by reading a single word.
- **Scene replay and whole-pixel moves.** During paint, an unchanged
  subtree copies its range of scene ops directly (`Reused`). A subtree
  that moved by whole device pixels — such as rows scrolling in a `List`
  or lines in an editor — copies and translates its ops without
  repainting (`Moved`), and the renderers redraw only damaged regions.
- **Interaction below the view.** Hover, press, focus, scrolling and
  `ui.Transition` tracks update nodes directly without running bindings.

## What makes a binding

Each dynamic property creates one reactive binding that subscribes only to
the signals it read on its last run:

| Pattern | Bindings created | Work on change |
|---|---|---|
| Plain values (`ui.Text("Save")`, `.Disabled(false)`, `.Style(card)`) | 0 | — |
| States (`s.Hover`, `s.Pressed`, `s.Focused`, `s.FocusWithin`, `s.Disabled`, `s.Checked`) | 0 | Repaints only the affected node (or lays out if size changed) |
| Group states (`s.GroupHover`, `s.GroupPressed`, `s.GroupFocusWithin` under `Element.Group`) | 0 | Restyles only the group's elements that have group styles |
| `s.Palette.X` and `s.LightDark(a, b)` colors | 0 | Theme change repaints without running bindings |
| `ui.Text(sig)`, `ui.Textf("%d", sig)`, `.Disabled(fn)`, `.Style(fn)` | 1 | Runs only that binding; compares result before dirtying |
| `ui.NewSelector(sig)` / `ui.NewSet` | 1 per row | Wakes only the 2 rows whose membership changed |
| `ui.For(items, key, row)` | 1 for the list | Keeps/moves unchanged keys; mounts only new keys |
| `ui.Dynamic(fn)` | 1 | Tears down and remakes everything inside `fn` on any signal `fn` read — keep small |
| `ui.DynamicOn(key, fn)` | 1 | Remakes everything inside `fn` only when `key`'s value changes |

For long collections, use virtualized widgets (`ui.List`, `ui.Table`,
`ui.Tree`, `ui.GridView`), which mount only the rows in view instead of
all items up front.

## What a change costs

Measured on Apple M5 using `ui/framecost_bench_test.go` on 3,000
non-virtualized rows (each a bound label and a button) inside a
`ScrollView` beneath a `TextInput`:

| Step | Pre-1.0 (immediate mode) | 1.0 (retained + signals) |
|---|---|---|
| One label changes | 7.0 ms (every element built) | **0.11 ms** (1 binding, 3 nodes painted) |
| A key typed in the input | 8.0 ms (2 builds) | **6 µs** (1 binding, 0 measured) |
| Pointer crosses rows | 0.27 ms | **0.10 ms** (0 bindings, 7 nodes painted) |
| Mounting 3,000 rows, first frame | — | **9.3 ms** (7.5 KB a row) |

In the reactive core alone (`internal/reactive`, Apple M5, 3,000 rows):
updating one bound label runs 1 binding in ~30 ns with 0 allocations,
moving a selection through `ui.NewSelector` runs 2 bindings in ~240 ns,
and mounting and disposing rows costs ~110 ns and 5 allocations per row.

## What a style change costs

When an element's resolved style changes (a dynamic style returns a new
value, a state or a group's state starts or stops applying, the theme
changes a palette color), the engine compares the old and new styles
property by property (`styleDiff` in `ui/style.go`) and redoes only
what the changed properties need. From cheapest to most expensive:

| Cost | Attributes | What runs again |
|---|---|---|
| **Repaint** | `s.Background`, `s.BorderColor`, `s.BorderStyle`, `s.Radius`, `ui.GradientFill`, `ui.BorderGradient`, `s.Shadow`, `s.ClipInset`, `s.Cursor`, `s.BackfaceHidden`, `s.Blur`, `s.ZIndex` | The element paints again. Nothing lays out, and its children's ops are copied from the last frame. In a layer (`Cache`, `Blur`, `Effect`), the layer renders again. |
| **Pose** | `s.Pose`, `s.X`, `s.Y`, `s.Translate`, `s.TranslatePercent`, `s.TranslateZ`, `s.Scale`, `s.ScaleX`, `s.ScaleY`, `s.Rotate`, `s.RotateX`, `s.RotateY`, `s.Skew`, `s.Origin`, `s.Perspective`, `ui.Transforms`, `s.Opacity` | The element and everything inside it paint again with the new pose or opacity; nothing lays out. In a layer, only the layer's bitmap moves or fades. Hit testing and web views follow the new pose. |
| **Text paint** | `s.TextColor`, `s.Underline`, `s.Strikethrough`, `s.WavyUnderline`, `s.DottedUnderline`, `s.DecorationColor`, `s.DecorationThickness`, `s.UnderlineOffset`, `s.TextBackground`, `ui.TextStroke`, `ui.TextShadow`, `s.SelectionColor`, `s.CaretColor`, `s.PlaceholderColor`, `s.CaretWidth` | The element and the texts inside it that inherit the property paint again, keeping their shaping. Nothing lays out. |
| **Layout** | `s.Direction`, `s.Reverse`, `s.Width`, `s.Height`, `s.MinWidth`, `s.MinHeight`, `s.MaxWidth`, `s.MaxHeight`, `s.Padding`, `s.PaddingTop`, `s.PaddingRight`, `s.PaddingBottom`, `s.PaddingLeft`, `s.PaddingX`, `s.PaddingY`, `s.PaddingStart`, `s.PaddingEnd`, `s.Margin`, `s.MarginTop`, `s.MarginRight`, `s.MarginBottom`, `s.MarginLeft`, `s.MarginX`, `s.MarginY`, `s.MarginStart`, `s.MarginEnd`, `s.Gap`, `s.GapX`, `s.GapY`, `s.Wrap`, `s.WrapReverse`, `s.Grow`, `s.NoShrink`, `s.Basis`, `s.Shrink`, `s.AspectRatio`, `s.Align`, `s.Justify`, `s.AlignSelf`, `s.AlignContent`, `s.Columns`, `s.Rows`, `s.AutoRows`, `s.AutoColumns`, `s.AutoFlow`, `s.JustifyItems`, `s.JustifySelf`, `s.ColumnStart`, `s.RowStart`, `s.ColumnSpan`, `s.RowSpan`, `s.Order`, `s.Size`, `s.Insets`, `s.Position`, `s.Top`, `s.Right`, `s.Bottom`, `s.Left`, `s.InsetStart`, `s.InsetEnd`, `s.Attach`, `s.Overflow`, `s.SnapAlign`, `s.SnapAlignX`, `s.SnapAlignY`, `s.BorderWidth`, `s.Collapse` | The element lays out again, and so do its ancestors as far as their sizes change; what moved paints again. Text keeps its shaping and only breaks lines again if its width changed. |
| **Text layout** | `s.Font`, `s.FontSize`, `s.FontWeight`, `s.Italic`, `s.LineHeight`, `s.LetterSpacing`, `s.TextAlign`, `s.MaxLines`, `s.NoWrap`, `s.SingleLine`, `s.FixedLineHeight`, `s.FontFeatures`, `s.TabSize`, `s.Balance`, `s.Pretty`, `s.BreakAll`, `s.TextBoxTrim`, `s.TextBoxEdge`, `s.Ellipsis`, `s.BaselineShift` | The texts inside that inherit the property shape again, then lay out as for Layout. Set on a container, it reshapes every text inside it. |
| **Visibility** | `s.Invisible` | The element and what is inside it paint again (or stop painting), and assistive technology reads the window again. Nothing lays out: an invisible element keeps its room. |
| **Resolved** | `s.HitSlop`, `s.HitSlopTop`, `s.HitSlopRight`, `s.HitSlopBottom`, `s.HitSlopLeft`, `s.HitSlopX`, `s.HitSlopY`, `s.HitSlopStart`, `s.HitSlopEnd`, `s.Hover`, `s.Pressed`, `s.Focused`, `s.FocusVisible`, `s.Disabled`, `s.Checked`, `s.Invalid`, `s.FocusWithin`, `s.GroupHover`, `s.GroupPressed`, `s.GroupFocusWithin`, `ui.Animate`, `s.Enter`, `s.Exit` | Nothing by themselves. While a state applies, the properties its style sets cost as listed above, and the change of state runs no binding. `ui.Animate` animates the changed properties between the two styles. |

`TestStyleCostTable` in `ui/stylecost_test.go` checks this table against
the engine, so it stays true as properties are added.

Cheaper still is a pose or opacity given **at paint time**, apart from
the style: `ui.LivePose` and `ui.LiveOpacity` with an animated value
(`ui.NewAnimated`, `ui.AnimatedPose`) write straight into what the
element paints, with no style, no comparison and no binding. Measured on
an Apple M5 with 1,000 boxes moving every frame
(`ui/animated_bench_test.go`, `GOMAXPROCS=1`):

| How the pose moves | Benchmark | Per frame | Bindings |
|---|---|---|---|
| `ui.LivePose(ui.AnimatedPose{…})`, animated values | `BenchmarkLivePose1000` | 0.23 ms | 0 |
| `s.X(func() float32 { … })` | `BenchmarkAttrPose1000` | 0.27 ms | 1,000 |
| `s.Dynamic(func() s.Attr { return s.X(…) })` | `BenchmarkAnimatedPose1000` | 0.27 ms | 1,000 |
| `ui.LivePose(func() s.Transform { … })` | `BenchmarkFuncPose1000` | 0.28 ms | 1,000 |

An attribute given a function runs a binding each frame, which interns
and compares the element's style again; a paint-time value does none of
that.

Group states cost what the element's own states do. Over 3,000 rows
whose actions show while the row is hovered (`ui/framecost_bench_test.go`):

| How the actions follow the row's hover | Benchmark | Per move | Bindings | Restyled |
|---|---|---|---|---|
| `GroupHover` under `Row().Group()` | `BenchmarkRows3000GroupHover` | 0.12 ms | 0 | 2 |
| `OnHover` sets a signal a style function reads | `BenchmarkRows3000OnHoverStyle` | 0.12 ms | 2 | 2 |

So, to keep changes cheap:

- **Share styles.** Make bundles package-level variables (`var card =
  s.Of(…)`): a bundle is decoded once, interned once and compares as one
  4-byte ID. A bundle made in a function each time is decoded, hashed and
  compared again.
- **Prefer states and group states to style functions.** `Hover`,
  `Pressed`, `FocusWithin`, `GroupHover` and the others are resolved by
  the engine with no binding and touch only the elements that have them.
- **Animate with paint-time values.** For anything that moves every frame,
  use `ui.LivePose`/`ui.LiveOpacity` with animated values, or a
  `ui.Transition` between states, rather than a style function that
  returns a new pose each frame.
- **Change the cheapest property that does the job.** Fade with
  `s.Opacity` rather than collapse `s.Height`, move with `s.Pose` rather
  than `s.Margin` or `s.Left`, and recolor with `s.TextColor` rather than
  switch `s.FontWeight`.

## Count budgets

Wall-clock timings vary by machine and load, so MyGo checks performance in
tests with **exact work counts** from `Tester.Stats()`:

- `Frames`: frames laid out and painted.
- `Made`: nodes created.
- `Measured`, `Arranged`, `Shaped`: nodes measured, laid out, and text
  layouts shaped anew.
- `Painted`: nodes painted anew.
- `Reused`: unchanged subtrees copied from the previous scene.
- `Moved`: unchanged subtrees copied and translated by whole device
  pixels.
- `Bindings`: bindings and effects executed.
- `Restyled`: elements whose resolved style changed, from a new style or
  a state (their own or their group's) that they have a style for.

```go
func TestCounterBudget(t *testing.T) {
	tt := ui.NewTester(counter, 400, 300)
	before := tt.Stats()

	if err := tt.Click("Increment"); err != nil {
		t.Fatal(err)
	}
	got := tt.Stats()
	if got.Made-before.Made != 0 {
		t.Errorf("made %d nodes on increment, want 0", got.Made-before.Made)
	}
	if got.Shaped-before.Shaped != 1 {
		t.Errorf("shaped %d texts, want 1", got.Shaped-before.Shaped)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
```

At runtime, the [inspector](inspector.md#performance-and-issues)'s
**Performance** tab displays these same counts for each frame of the
window (excluding the inspector's own panel).

<!-- repository-only:start -->

## Run the benchmark fixtures

From the MyGo repository root:

```sh
CGO_ENABLED=0 GOMAXPROCS=1 go test ./ui -run '^$' \
  -bench '^Benchmark(Rows|AnimatedPose1000$|LivePose1000$|AttrPose1000$|FuncPose1000$)' \
  -benchmem -count=6 -benchtime=300ms
```

Keep compilation and other tests out of the timed runs.

<!-- repository-only:end -->
