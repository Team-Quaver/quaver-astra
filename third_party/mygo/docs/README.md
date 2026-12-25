# MyGo documentation

MyGo builds desktop apps in Go. Each window shows one of two kinds of
interface, and one app can have windows of both:

- **A web page**, in the webview of the operating system (WKWebView on
  macOS, WebKitGTK on Linux, WebView2 on Windows) instead of a bundled
  browser. The frontend is HTML, CSS and JavaScript built with any tools,
  and calls your Go code through a TypeScript client that MyGo generates
  from it, with the types of your Go structs and the documentation of your
  methods.
- **Native UI**, which MyGo draws itself on the GPU, written in Go alone
  with package `ui`: there is no HTML, no JavaScript and no webview to
  start, so the window opens at once and takes little memory.

Windows of both kinds share the window options and events, the menus and
the desktop APIs, and the app is a single Go program of a few megabytes.

A window with a web page, whose frontend calls a Go service:

```go
type Greeter struct{}

// Greet returns a greeting.
func (Greeter) Greet(name string) string { return "Hello, " + name }

func main() {
	mygo.Bind(Greeter{})
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Hello", URL: "/"})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

```ts
import { Greeter } from "./mygo"; // generated

document.body.textContent = await Greeter.greet("Ada");
```

A window with native UI, whose view runs once and binds elements to signals:

```go
func counter() {
	n := ui.NewSignal(0)
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
	).Children(func() {
		ui.Textf("%d", n).Style(s.FontSize(40), s.FontWeight(s.Bold))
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

Web pages suit rich documents, existing web code and what only a browser
does; native UI suits tools, settings, inspectors and utilities, and apps
that must start instantly.

## Getting started

- [Getting started](getting-started.md): install the tools, then create,
  develop and build an app, with native UI or a web frontend.

## Building the app

What every app has, whether its windows show native UI or web pages.

- [Windows](windows.md): creating and arranging windows of both kinds,
  their events, and what windows showing web pages do with them:
  navigation, downloads, permissions, printing.
- [The application](app.md): the lifecycle, quitting, a single instance,
  deep links, file associations, recent documents, starting at login,
  well-known directories, the jump list, drawing web pages on Linux,
  browsing data, cookies and sessions.
- [Menus and the tray](menus.md): application, context and Dock menus,
  keyboard shortcuts and tray icons.
- [Documents](documents.md): document-based apps, a window per file, with
  the File menu, autosave, recovery after a crash, asking to save before
  closing and quitting, and files changed by other apps.
- [Languages](i18n.md): the app's messages in the languages it ships,
  with catalogs of ICU messages, typed Go and TypeScript functions, plural
  forms, MyGo's own strings, and pseudo locales to test layouts.
- [Desktop APIs](native.md): dialogs, notifications, the clipboard, the
  shell, displays, dark mode, power, the network status, secrets, watching
  files and global shortcuts, and testing the app's calls of them.
- [Native modules](native-modules.md) (experimental): Go interfaces implemented in
  Swift, Kotlin, Rust or Zig, without cgo, for the frameworks and views of
  macOS, iOS and Android, Rust crates and Zig and C libraries, which the
  CLI builds, puts into apps and publishes for the users of your Go
  packages.
- [Clipboard and drag data](data-transfer.md): multiple representations,
  file lists, custom formats, lazy providers, and clipboard persistence.
- [Audio](audio.md): sound effects, streamed music and sound an app makes
  itself, mixed in Go, with WAV, Ogg Vorbis and MP3.
- [Launchers](launchers.md): apps in the manner of Spotlight and Raycast,
  summoned by a shortcut over every app, which find and open the apps
  installed.

## Native UI

[Native UI](ui/README.md) has documentation of its own: guides to views,
layout, input, navigation and accessibility, and a page for each of its
components, from buttons to tables.

## Web pages

- [The frontend](frontend.md): how pages load during development and in
  builds, the `mygo-runtime` package, custom protocols, custom title bars
  and dropped files.
- [Calling Go from the frontend](bindings.md): bound services, channels,
  typed events and the generated TypeScript client.
- [Plugins](plugins.md): features that come in a Go package and an npm
  package, such as the official plugins, and writing your own.

## Phones and tablets

- [Phones and tablets](mobile/README.md): the same app on iOS and
  Android, what you need, developing on a simulator, an emulator or a
  device, and how apps behave on phones.
- [Building and publishing for phones](mobile/building.md): signed `.ipa`,
  `.apk` and `.aab` files, App Store Connect and Google Play, links, icons
  and launch screens.
- [Interfaces on phones](mobile/interface.md): the system's tabs and
  stacks, fingers, the keyboard, the widgets of phones, and testing.
- [Device APIs and plugins](mobile/plugins.md): haptics, sharing, the
  battery, the official plugins for maps, the camera, location and more,
  and writing your own in Swift and Kotlin.

## Shipping

- [Building and distributing](distribution.md): packaged apps for macOS,
  Windows and Linux, signing, installers and disk images.
- [Auto-updates](updates.md): signed updates from GitHub releases, an S3
  bucket, your own server or the app's own update service, delta updates,
  and an update window in the manner of Sparkle.
- [GitHub Actions](github-actions.md): a workflow that builds, signs and
  notarizes the apps of every platform, and publishes them with their
  updates, when you push a tag.

## Official plugins

- [Fetch](plugins/fetch.md): a `fetch` that makes HTTP requests from Go,
  with no CORS, any header, streamed bodies and cancellation.
- [WebSocket](plugins/websocket.md): a `WebSocket` whose connections Go
  makes, with headers on the handshake.
- [SQLite](plugins/sqlite.md): local databases with parameterized queries
  and atomic transactions, without cgo.
- [Watch](plugins/watch.md): changes to files, in the directories the app
  lets pages watch.
- [Updater](plugins/updater.md): an update window in the manner of
  Sparkle, which checks for updates and offers to install them.
- [Terminal](plugins/terminal.md): a terminal for native UI, which runs
  the shell or any program with Ghostty's terminal emulator.
- [Glass](plugins/glass.md): Liquid Glass for native UI, as macOS draws
  it, on every platform, with macOS's scroll edges and backdrop blurs.
- [Game](plugins/game.md): what games need beyond what apps do, opt-in:
  a game loop in fixed steps with its input, a camera, and gamepads in
  one standard layout.
- [Loading](plugins/loading.md): loading.dev's 29 loading indicators for
  native UI.
- [Lottie](plugins/lottie.md): Lottie animations for native UI, a subset
  of Lottie JSON that MyGo draws and plays.
- [SF Symbols](plugins/sfsymbols.md): Apple's SF Symbols for native UI on
  macOS, drawn by the system.
- [Automation](plugins/automation.md): drive a running app from another
  process, as end-to-end test runners and agents do: its windows,
  elements, input, menus and screenshots, and `mygo-automation`, its
  command line client for agents.
- [PermissionFlow](plugins/permissionflow.md): the system's permissions,
  such as Accessibility and Screen Recording, checked and asked for, and a
  guide to adding the app in System Settings.
- [Render](plugins/render.md): videos of native UI, its frames drawn on
  the GPU and encoded with the system's encoders, with sound.
- [Audio Capture](plugins/audiocapture.md): zero-cgo microphone and system
  audio loopback capture, real-time PCM streaming, metering, VAD, and WAV export.
- [Screen capture](plugins/screencapture.md): screenshots of displays and
  windows, and recordings of them as frames.

## Reference

- [Configuration](configuration.md): `mygo.config.ts`, or `mygo.json`.
- [The mygo CLI](cli.md): its commands and flags.
- The Go API: `go doc -all github.com/egoist/mygo`, with the documentation
  of every type and method.
- [Architecture](architecture.md): how MyGo works inside, for contributors,
  with a table of the differences between platforms.

## Requirements

To develop apps you need [Go](https://go.dev/dl/) 1.27 or later and, for
the frontend tooling of projects with a web frontend,
[Bun](https://bun.sh); projects of native UI need Go alone. MyGo uses no
cgo, so there is no C toolchain to install, and any machine can compile the
apps of every platform; signing and disk images of macOS apps need a Mac.

Apps run on:

| Platform | Windows with web pages need | Windows of native UI need |
|---|---|---|
| macOS 13 or later | nothing: WKWebView is part of macOS | nothing: they draw with Metal |
| Linux (x64, arm64) | GTK 4.14 or later and WebKitGTK 6.0: `libwebkitgtk-6.0-4` on Debian and Ubuntu, `webkitgtk6.0` on Fedora, `webkitgtk-6.0` on Arch Linux | GTK 4.14 or later alone: they draw with Vulkan, or on the CPU without a Vulkan driver |
| Windows 10 and 11 (x64, arm64) | the [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/), which Windows 11 includes | nothing: they draw with Direct3D 11 |

An app whose windows all show native UI needs neither WebKitGTK nor the
WebView2 Runtime. Tray icons on Linux need a panel that shows
StatusNotifierItems, which MyGo serves over D-Bus itself.
On Linux, MyGo turns WebKitGTK's DMA-BUF renderer off unless the app opts
in, see [drawing web pages on Linux](app.md#drawing-web-pages-on-linux).

An app that shows web pages can ask whether the machine has a webview with
`mygo.WebViewAvailable()`, also before `App.Run`, and open a window of native UI where it has
none, as the table's last column describes.

`mygo doctor` checks a development machine.
