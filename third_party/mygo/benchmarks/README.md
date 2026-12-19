# Comparison with GPUI, nsh, zgui and Rune

The same small apps written with MyGo's native UI, [GPUI](https://www.gpui.rs),
[nsh](https://github.com/longbridge/nsh) (native AppKit backend, pure Rust
without JS), [zgui](https://github.com/zortax/zgui) and
[Rune](https://github.com/anomalyco/rune), each through the usual
way of its framework. The website's
[/benchmarks](https://mygo.egoist.dev/benchmarks) page shows `results.json`.

```sh
go run ./benchmarks/run -out benchmarks/results.json   # opens windows for about 15 minutes
```

Run it on a Mac with a real display and GPU, and commit the file.
`.github/workflows/comparison.yml` only checks that the apps still build and
run: GitHub's runners are virtual machines, whose results would not compare.

## Scenes

An app takes its scene as an argument. Every app shows the same text, from
the same generator (`words`, `cell_value`), in windows of the same size.

| Scene      | Window  | What it does                                                                                   |
| ---------- | ------- | ---------------------------------------------------------------------------------------------- |
| `counter`  | 360×260 | A number and three buttons, then nothing: startup, memory and CPU at rest.                     |
| `list`     | 800×600 | A virtualized list of 100,000 rows of three texts, scrolling 8 DIPs a frame, as a log viewer.  |
| `grid`     | 800×600 | 600 cells, each with its own background and a number changing every frame, as a dashboard.     |
| `document` | 800×600 | 40 paragraphs (about 20,000 characters) wrapped to a width changing every frame, as a window resized. |

Every app has a main menu, as an app of each framework would: GPUI, which sets
none by itself, is given one. The runner turns off AppKit's debug
menu for each app, which a Mac with `_NS_4445425547` set builds in each app that
sets a menu, taking some 70 ms.

## What is measured

From outside the app, with `proc_pid_rusage`, so that the whole process counts,
the threads of the framework and the graphics driver included:

- **CPU per frame**, the process's user and system time over the frames
  measured, divided by them. GPU work is not included.
- **Peak memory**, the highest physical footprint of the process, as Activity
  Monitor shows it.
- **Idle memory and CPU** of the counter, 5 seconds after its first frame.

And from the app, which says these on standard output:

- **Startup**, from starting the process until its first frame is drawn, as
  soon as each framework can tell, and its window is on screen, as the window
  server tells, whichever comes last. GPUI and nsh tell at their next frame.
- **Frame rate** and the **median and 99th percentile of the time between
  frames**, which show the frames that missed the display's refresh.

Each scene runs 5 times, the frameworks taking turns, and the results are
medians. CPU per frame has moved by as much as a third between full runs of
the same build, more than the range of one run shows, for reasons not found:
compare runs before reading much into a small gap. The first 120 frames of a
run are not measured. **Binary size** is
that of a release build: for MyGo as `mygo build` compiles it, and for the
others with fat LTO, one codegen unit and symbols stripped.

# Dashboard comparison (gui-bench)

A port of [gui-bench](https://github.com/zortax/gui-bench)'s `app` and `list`
scenarios to this Mac harness: the same analytics dashboard in MyGo 1.0
(`dashboard/mygo`, this branch's retained `ui`), MyGo before 1.0
(`dashboard/mygo-old`, the immediate-mode `ui` of `main`, a module of its own
that requires that commit), [zgui](https://github.com/zortax/zgui) and GPUI
(gui-bench's plain gpui-kit app). The Rust apps and the spec are gui-bench's;
`dashboard/NOTICE` says which files come from it, under the Apache License
2.0, and what changed. `dashboard.json` holds a run.

```sh
go run ./benchmarks/dashboard/run -out benchmarks/dashboard.json   # opens windows for about an hour
```

It needs a Mac with a real display, Go, Rust (`cargo`) and Xcode's clang.

## Scenarios

- **`app`**: a sidebar, a top bar (search, a live switch with a spinner and a
  10 Hz counter, an Export menu), four metric cards, a bar chart with a
  segmented control, a filter card (check boxes, a switch, buttons) and a
  table of N orders, 1280×800 points; every row is a real element (no
  virtualization). N is 30, 300, 1,000 and 3,000: 558 to 33,228 elements by
  gui-bench's count (228 + 11 per row). A second page shows a message feed
  with a compose field.
- **`list`**: a virtualized list of 10,000 and 1,000,000 order rows with a
  sortable header, each framework's own virtual list.

The spec (`dashboard/shared/dashboard.rs`, ported to `dashboard/mygo/spec.go`)
fixes every measure and color, so that the probes find the same elements at
the same points; the runner checks gui-bench's layout points in a capture of
each app, and the share of pixels differing between the frameworks' captures
(`layout.diffVs`, text rendering makes 1 to 3%). Each app is written as its
framework teaches (gui-bench's IDIOMS.md): built-in parts, documented
patterns, no app-side caching; parts built by hand are flagged (`flags`) and
listed at the top of each MyGo app.

## Method

The runner injects a probe (`dashboard/frames/frames.m`) into each app with
`DYLD_INSERT_LIBRARIES`, which sees every framework's frames the same way,
in Metal and AppKit:

- **Frames**: each command buffer that draws into a `CAMetalDrawable`, its
  commit, its GPU end (`GPUEndTime`) and whether it was committed in a
  display link callback (`CADisplayLink`, `CAMetalDisplayLink`, NSView's),
  and when the display showed each drawable (`addPresentedHandler`).
- **Pixels**: while a probe runs, the frame's region where the response must
  show is copied out of the drawable (a blit into a shared buffer, in the
  app's own command buffer) and hashed; a response is the first frame after
  the input whose region differs. Drawables are made readable
  (`framebufferOnly` off) for these launches only; the scrolling, startup
  and idle launches leave them as the app sets them.
- **Input** is posted by the probe into the app's own event queue
  (`-[NSApplication postEvent:atStart:]`), as NSEvents of the window, and
  stamped with `mach_absolute_time` as it is posted. No other app sees it,
  and it needs no Accessibility permission. Scroll events are made from
  Quartz events (the only way to get a precise, phased NSEvent scroll), with
  the window's number and point set on them. AppKit hands a posted mouse
  move to the tracking areas under it only while the real cursor is over
  the window, which the runner never moves: the probe sees whether the move
  reached a `mouseMoved:` and, if not, hands it to the owners of the
  tracking areas under its point, so that each move arrives once. Before
  each sample the runner checks that the app is active with its window key
  and makes it so again should another app have taken the focus
  (`refocused`). The app's text input contexts
  take Roman input sources only, as a password field does, so that an input
  method selected on the Mac does not compose the probes' keys.

Measured, for each framework and size:

- **Response** (`responses.*.ms`): input to the GPU end of the frame showing
  the response, minus the time the app sat idle between handling the input
  and the display link tick that drew it, as gui-bench leaves out the wait
  for the next refresh (`rawMs` keeps it). The probes are gui-bench's:
  `hover-nav`, `hover-row`, `click-compare`, `click-filter`, `click-sort`,
  `click-menu`, `key-search`, `key-type`, `page-messages`, `page-overview`
  (`hover-row` and `click-sort` in the list). Medians of 20 hovers or 12 of
  the others, each at a random phase of the refresh; `unchanged` counts
  frames drawn before the response that did not show it yet, and
  `invisible` responses that a later frame took back.
- **Scrolling** (`pacing`): a touchpad glide at 800 points/s for 1 s, 13
  wheel notches in 1 s, and a fling (a fast stroke, then 1 s of decaying
  momentum, about 2,600 points), where the content is tall enough; and the
  live updates (the 10 Hz counter and the spinner) for 2 s. `missed` counts
  the display's refreshes without a new frame while the input came.
- **Startup**: exec to the first frame showing the content the app settles
  on (by its pixels) done on the GPU, or the window on screen, whichever
  comes later; median of 3 launches, after one unmeasured launch of each
  binary.
- **Idle**: the app frontmost and settled, then 3 s: physical footprint, CPU
  time, wakeups and frames.
- **Size**: the binary, stripped. MyGo apps build as `mygo build` does
  (`-trimpath`, `mygo_noinspector`, production); the Rust apps with
  gui-bench's release profile.

Sizes run smallest first, and gui-bench's budget skips the larger sizes of a
framework whose hover took over 250 ms or any response over 1 s.

## Differences from gui-bench

- One display, this Mac's (its refresh rate is in the results), not gui-bench's
  matrix of refresh rates; windows are 1280 points wide, and as tall as the
  screen's visible frame lets them be (`contentHeight`: 794 points on the
  1470×956-point display of the Mac that made `dashboard.json`, with the
  Dock shown): the probes' points all lie within 760.
- Input goes through the probe as above, not the window server; the frames
  and pixels are read inside the app, not from screen captures.
- GPUI is gui-bench's plain gpui-kit app only, without its tuned edition.
- No resize probe.

## What the run in `dashboard.json` shows

An M5 Mac (Mac17,3) on its built-in 2560×1664 display at 60 Hz, macOS 27. Responses in ms at 30 / 3,000 rows
(558 / 33,228 elements):

| Probe | MyGo before 1.0 | MyGo 1.0 | zgui | GPUI |
|---|---|---|---|---|
| hover-row | 4.8 / 60.7 | 2.3 / 2.5 | 3.4 / 4.5 | 8.1 / 76.3 |
| click-filter | 6.6 / 74.2 | 3.6 / 7.9 | 7.4 / 40.5 | 8.0 / 71.6 |
| click-sort | 5.7 / 91.4 | 3.5 / 10.5 | 6.4 / 20.4 | 9.4 / 98.8 |
| key-search | 7.2 / 7.0 | 3.5 / 9.9 | 12.8 / 42.8 | 9.2 / 7.5 |
| page-overview | 10.8 / 128.8 | 8.2 / 28.0 | 25.1 / 219.8 | 20.8 / 234.0 |

- MyGo 1.0's retained `ui` answers every hover, click, filter, sort and
  search within a single 60 Hz refresh up to 33,228 elements (where MyGo
  before 1.0, which builds the whole view for each frame, stays within it
  only up to 3,528 for hovers and 558 for clicks). MyGo 1.0 and zgui keep
  pace while scrolling the 3,000-row page and while it updates live; MyGo
  before 1.0 and GPUI miss half the refreshes or more there.
- Switching pages remakes the page: MyGo 1.0's `page-overview` at 3,000
  rows (28.0 ms, vs 129 ms before 1.0, 220 ms in zgui and 234 ms in GPUI)
  defers off-screen subtree layout inside the scroll container and shapes
  ASCII runs in place.
- The million-row list's `click-sort` (147 ms in MyGo 1.0, 147 before) is
  the app's sort, not `ui`: Go's `slices.SortStableFunc` of a million
  indices takes some 140 ms on this Mac, where zgui and GPUI sort in Rust
  (39 and 23 ms in all).
- `scroll-wheel`: the `app` scroll view glides (~57 fps at 3,000 rows),
  while the virtualized `list`'s wheel notches still jump without gliding
  (12.9 fps); zgui and GPUI jump by a notch without gliding too.
