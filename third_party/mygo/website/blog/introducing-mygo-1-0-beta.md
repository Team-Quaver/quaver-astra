---
title: Introducing MyGo 1.0 beta
description: MyGo 1.0 is in beta, with native UI rebuilt on views that run once and signals, frames up to hundreds of times faster than 0.11, and Linux on GTK 4 and Vulkan.
date: 2026-12-04
category: Releases
cover: "1.0"
author:
  name: EGOIST
  github: egoist
---

Today we are releasing the first beta of MyGo 1.0. MyGo is a framework for
desktop apps in Go: one small binary for macOS, Windows and Linux, whose
windows show either a web page in the webview the system already has, or
native UI that MyGo draws itself on the GPU, from Go alone.

The native UI toolkit, package `ui`, has a new engine: views run once, state
lives in signals, and a change updates only the properties that read it.
The result is faster at almost everything a window does, often by several
times. Around it, Linux moves to GTK 4 with a Vulkan renderer, and
everything you already use, from typed IPC to installers and signed
updates, carries over.

There is a lot in this release, so the sections below cover the headlines
and link to the guides for the rest.

## Why a new engine

Before 1.0, a view in MyGo was a function that ran on every frame. That
model, immediate mode, is easy to start with: you write plain Go, an `if`
is an `if`, and the window always shows what the code says.

It also has a cost that grows with the app. Every frame rebuilt the whole
tree, even when the only thing that changed was one number. Keeping state
across frames needed keys and handles, and anything that should outlive a
frame, from a text field's selection to an animation, had to be found
again each time. We optimized it a long way, and the ceiling stayed where
it was.

So we rebuilt it. In 1.0 a view **runs once**, when the window opens, and
makes elements that last as long as they are shown. What changes is bound
to signals, and when a signal changes, only the properties that read it
run again; only what they change is laid out and painted. A window at rest
does no work at all.

<!-- viz engine-comparison -->

## Views that run once

Here is a counter in 1.0:

```go
var page = s.Of(
	s.Width(s.Fill), s.Height(s.Fill),
	s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
)

var big = s.Of(s.FontSize(40), s.FontWeight(s.Bold))

func counter() {
	n := ui.NewSignal(0)
	ui.Column().Style(page).Children(func() {
		ui.Textf("%d", n).Style(big)
		ui.Button("Reset").
			Disabled(func() bool { return n.Get() == 0 }).
			OnClick(func() { n.Set(0) })
		ui.PrimaryButton("Increment").OnClick(func() {
			n.Update(func(v int) int { return v + 1 })
		})
	})
}

func main() {
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Counter",
			Content: ui.View(counter),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

`counter` runs once. `ui.Textf("%d", n)` follows the signal `n`, and the
Reset button's `Disabled` follows whatever its function reads. Clicking
Increment changes `n`, which updates one text and one button, and nothing
else runs.

A property takes a value, or a signal, a memo or a function giving one, so
the same call reads as a constant or as a binding. Structure that changes
is an element too: `ui.Show` shows one branch or another, `ui.For` keeps a
row per item by its key, and `ui.Dynamic` runs plain Go again when what it
read changes:

```go
ui.For(files, func(f File) string { return f.Path }, func(f File) {
	ui.Row().Style(fileRow).Children(func() {
		ui.Icon(f.Icon)
		ui.Text(f.Name)
	})
})
```

The reactive core follows SolidJS 2's model: fine-grained signals and
memos, the changes of a handler applied together, and signals written in
event handlers and watches, where MyGo can tell which change caused which. To
learn more, check out the [views guide](../../docs/ui/views.md).

## Styles are attributes

The old `ui` had hundreds of fluent style methods on every element. In 1.0
looks are **style attributes** from package `style`, imported as `s`, and
`s.Of` bundles them into a value to name and share:

```go
var pill = s.Of(
	s.Padding(6, 14),
	s.Radius(999),
	s.Background(s.Palette.Surface),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
	s.Pressed(s.Background(s.Palette.SurfacePressed)),
	s.Disabled(s.Opacity(0.45)),
)
```

A bundle is plain data: declare it once, share it between elements, and
merge it into others, later attributes winning. An attribute of a constant allocates nothing.
Interactive states are attributes too, not event handlers, and
`ui.Animate` animates what changes between them. Calls of `Style` merge
over the ones before them, so a component's defaults and an app's
overrides compose without surprises. To learn more, check out the [styling
guide](../../docs/ui/styling.md).

## Data, loading and errors

Work that would block the main thread, such as a request, a query or a
file, belongs in an async value. `ui.NewAsync` reads its inputs on the main
thread, fetches on a goroutine, cancels the fetch when the inputs change or
the view goes, and hands the result back to be read like a memo.
`ui.Loading` and `ui.Errored` are boundaries around the part of a view that
reads it:

```go
ui.Errored(func(err error, reset func()) {
	ui.Text(err.Error())
	ui.Button("Retry").OnClick(reset)
}, func() {
	ui.Loading(func() {
		ui.Text("Loading…")
	}, func() {
		user := ui.NewAsync(userID.Get, fetchUser)
		ui.Text(func() string { return user.Get().Name })
	})
})
```

There is no `if loading` to write. A view reads the value as if it were
there, and the boundaries show what to show while it is not. When the key
changes, the old value stays on screen until the new one lands, and
`ui.IsPending` says that one is on its way. To learn more, check out the
[data guide](../../docs/ui/data.md).

<!-- viz data-demo -->

## Performance: 0.11 and 1.0

Running only what changed pays off everywhere a window spends its time.
These are frames of the same scenes, written for each version's API and
built, laid out and painted without a window, on an Apple M5. Each number
is the median of six runs of Go's benchmarks.

<!-- viz perf-1-0 -->

<!-- repository-only:start -->
| A frame of | 0.11 | 1.0 | |
|---|---:|---:|---:|
| 1,000 labels, none of which changed | 239 µs | 2.0 µs | 117× faster |
| 1,000 labels, one of which changed | 308 µs | 86 µs | 3.6× faster |
| a 50 KB Markdown reply at rest | 1,080 µs | 2.1 µs | 514× faster |
| a 50 KB Markdown reply streaming in | 626 µs | 195 µs | 3.2× faster |
| a 100,000-line file in the code editor, scrolling | 511 µs | 44 µs | 12× faster |
| a 100,000-line file in the code editor, typing | 573 µs | 285 µs | 2.0× faster |
| the diff viewer, scrolling | 812 µs | 109 µs | 7.5× faster |
| the rich text editor, typing | 803 µs | 399 µs | 2.0× faster |
| the rich text editor, scrolling | 465 µs | 428 µs | 1.1× faster |
| a column of 1,000 rows moving | 703 µs | 21 µs | 33× faster |
| a list of 100,000 rows scrolling | 146 µs | 16 µs | 9.3× faster |
| a dashboard updating live | 161 µs | 35 µs | 4.6× faster |
| 300 labels, every one changing | 298 µs | 189 µs | 1.6× faster |
| a chart of 15,000 points streaming | 2.00 ms | 1.33 ms | 1.5× faster |
<!-- repository-only:end -->

Opening a window costs less too. A window of 1,000 labels takes its first
frame in 0.66 ms instead of 1.43, allocating 0.96 MB instead of 5.5, and
once it is open the Go heap it keeps is **0.28 MB instead of 10.3 MB**.
The counter of this post, built for release, is **9.4 MB** on macOS,
down from 10.2 MB in 0.11. An app with web pages alone is the same size
as before, as it links none of `ui`.

<!-- viz footprint-1-0 -->

## Compared with GPUI, nsh and zgui

We also run the same four small apps—a counter at rest, a 100,000-row
virtualized list, a 600-cell live dashboard and a 20,000-character document
wrapping as its width changes—in MyGo 1.0, [GPUI](https://www.gpui.rs),
[nsh](https://github.com/longbridge/nsh) (pure Rust on its native macOS
AppKit/CoreText backend) and [zgui](https://github.com/zortax/zgui), measured
on the same Apple M5 Mac over five runs of 600 frames taking turns.

<!-- viz frameworks-1-0 -->

<!-- repository-only:start -->
| Scene / measure | MyGo 1.0 | GPUI | nsh | zgui |
|---|---:|---:|---:|---:|
| Live dashboard (600 cells) · CPU / frame | **3.67 ms** | 14.0 ms | 17.7 ms | 17.2 ms |
| Resizing document (20k chars) · CPU / frame | **1.75 ms** | 2.54 ms | 5.92 ms | 2.97 ms |
| 100k-row list · CPU / frame | 1.42 ms | 2.18 ms | **1.01 ms** | 1.89 ms |
| Counter · memory at rest | 34.8 MB | 34.2 MB | **24.3 MB** | 42.0 MB |
| Counter · CPU at rest | 0.02% | 0.36% | 0.01% | **0.01%** |
| Counter · startup to first frame | 164 ms | **150 ms** | 182 ms | 171 ms |
| Release binary size | 9.8 MB | **3.7 MB** | 10.2 MB | 18.2 MB |
<!-- repository-only:end -->

- **Live dashboard & document reflow.** Updating all 600 cells every frame
  takes **3.67 ms** of CPU in MyGo—**3.8× to 4.8× less** than GPUI
  (14.0 ms), zgui (17.2 ms) and nsh (17.7 ms). Wrapping 20,000 characters
  leads at **1.75 ms** per frame.
- **100,000-row list.** Scrolling takes **1.42 ms** per frame, ahead of
  both GPU frameworks (zgui at 1.89 ms, GPUI at 2.18 ms) even while
  measuring variable-height rows, behind AppKit-backed nsh (1.01 ms).
- **At rest & binary size.** MyGo matches GPUI's idle memory (**34.8 MB**
  vs 34.2 MB) with **0.02% CPU** (vs 0.36%). GPUI ships a smaller binary
  (3.7 MB vs 9.8 MB), and nsh uses the least memory on native AppKit
  (24.3 MB).
- **Why peak memory is higher than nsh.** During 60 fps animation on the
  live dashboard (129 MB vs nsh's 61.7 MB, with GPUI at 107 MB and zgui at
  195 MB), roughly **78 MB** sits in the Metal stack—about 55 MB in Apple's
  driver pools and 22 MB in three Retina `CAMetalLayer` drawables—which
  AppKit-based nsh does not pay. The rest is ~18 MB for the Go heap (~7 MB
  live) and ~28 MB of macOS baseline. Once animation stops, MyGo trims its
  spare GPU resources after two seconds and drops back to **~54 MB**.

See [all benchmark results](/benchmarks) and
[the apps and methodology](../../benchmarks/README.md) for the full
breakdown.

## Linux on GTK 4 and Vulkan

MyGo 1.0 moves Linux from GTK 3 and WebKitGTK 4.1 to GTK 4.14 and
WebKitGTK 6.0, and gives native UI on Linux a renderer of its own:
Vulkan, on a par with Metal on macOS and Direct3D 11 on Windows. Like the
rest of MyGo, none of it uses cgo. GTK, Vulkan and the kernel are reached
through purego and system calls, so Linux builds still cross-compile from
any machine.

- **A Vulkan renderer.** Its shaders are compiled to SPIR-V ahead of time
  and ship in the binary, and frames redraw only the part of the window
  that changed. The shaders you write in Go's syntax with `ui/shader`
  run on it too: a compiler written in Go turns them into SPIR-V as the
  app runs.
- **Frames go straight to the compositor.** Each frame is handed to GTK
  as a DMA-BUF, with no copy through memory. On Linux 6.0 and later its
  GPU fence travels with it as a sync file, so presenting a frame never
  waits for the GPU on the CPU. Where a system takes no DMA-BUF, frames
  are copied as before.
- **One GPU driver per app.** MyGo has GTK draw with its own Vulkan
  renderer and leaves GDK's OpenGL off, so an app loads the GPU's Vulkan
  driver alone. Without a GPU, GTK draws with Cairo.
- **Tray icons without AppIndicator.** MyGo serves StatusNotifierItem and
  its menus over D-Bus itself, so AppIndicator's library is no longer a
  dependency.
- **Accessibility.** Native UI reaches AT-SPI through GTK 4's
  accessibility, so Orca reads it as it reads other apps.
- **X11 and Wayland.** Where GTK 4 dropped what windows need on X11, such
  as positions and keeping above other windows, MyGo sets them itself.

On a Radeon 780M at 4K and 60 Hz, compared with the GTK 3 backend it
replaces:

<!-- viz linux-vulkan-1-0 -->

<!-- repository-only:start -->
| | GTK 3 | GTK 4 and Vulkan |
|---|---:|---:|
| Memory of a native UI counter at rest | 56.5 MB | 47.7 MB |
| Memory of the gallery at rest | 95.9 MB | 60.9 MB |
| Memory of a web page, with WebKit's processes | 195.7 MB | 116.0 MB |
| CPU during an animation at 60 fps | 11–17% | about 7% |
| Opening a window of native UI | 17.7 ms | 3.1 ms |
<!-- repository-only:end -->

Apps now need GTK 4.14 or later, and WebKitGTK 6.0 for web pages
(`sudo apt install libwebkitgtk-6.0-4` on Debian and Ubuntu). An app of
native UI alone needs GTK only. The Debian, RPM and Arch packages that
`mygo build` makes depend on them already. To learn more, check out
[getting started](../../docs/getting-started.md) and
[distribution](../../docs/distribution.md).

## Web frontends, unchanged

If your windows show web pages, 1.0 asks nothing of you. Bind a Go value,
and pages call its methods through a TypeScript client generated from your
code, with your structs' types and your methods' docs:

```go
type Greeter struct{}

// Greet returns a greeting.
func (Greeter) Greet(name string) string { return "Hello, " + name }
```

```ts
import { Greeter } from "./mygo" // generated

document.body.textContent = await Greeter.greet("Ada")
```

Channels stream values to `for await`, typed events reach one window or all
of them, and one app can mix windows of both kinds, or show a web page
inside native UI. To learn more, check out the [bindings
guide](../../docs/bindings.md).

## Migrating from 0.x

Most of what changed in `ui` stops the build, and the compiler points at
it. For the rest, the CLI does the mechanical part:

```sh
mygo migrate-ui -write .
mygo vet
```

`mygo migrate-ui` removes the `*ui.Context` parameters, turns style methods
into style attributes, follows renamed names, and rewrites a simple
`if el.Clicked() { … }` as `.OnClick(func() { … })`. What is not mechanical
gets a `// TODO(mygo 1.0)` comment where it is. The [migration
guide](../../docs/ui/migration.md) lists every change, starting with the
ones the compiler cannot catch: names that stayed with another meaning, and
calls that kept their signature and do something else.

## What beta means

The APIs of 1.0 are the ones we intend to ship. Between now and the final
release we will fix what you find, fill the remaining gaps in the docs, and
change an API only where using it shows it is wrong. If something you rely
on is missing or behaves differently from 0.11, please [open an
issue](https://github.com/egoist/mygo/issues): this is the time when it is
cheapest to change.

## Getting started

With [Go](https://go.dev/dl/) 1.27.3 or later and [Bun](https://bun.sh),
create an app with a web frontend with the beta of the CLI:

```sh
bunx mygo-cli@next init my-app
cd my-app
bun run dev
```

An app of native UI alone needs only Go: its module pins the CLI as a
tool, so `go tool mygo dev` runs it.

```sh
bunx mygo-cli@next init -template native my-app
cd my-app
go tool mygo dev
```

Or bring an existing app to the beta:

```sh
go get github.com/egoist/mygo@v1.0.0-beta.1
```

Then read [the docs](../../docs/README.md), start with [native
UI](../../docs/ui/README.md), and run the gallery to see every widget:

```sh
git clone https://github.com/egoist/mygo && cd mygo
go run ./examples/gallery
```

We can't wait to see what you build with it.
