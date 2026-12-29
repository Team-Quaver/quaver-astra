# MyGo architecture

This guide explains how MyGo is put together: the layers, the threading
model, how Go talks to the native toolkits without cgo, how pages and Go
exchange typed messages, how MyGo draws native UI, and how to extend the
framework safely. Read it before changing anything under `internal/`.

## Goals and constraints

- **Low overhead.** A hello-world app is a ~7 MB binary with a ~35 MB
  physical footprint on macOS (mostly AppKit/WebKit), ~62 MB with the
  processes WKWebView runs for its page, GPU and network, and idles at 0%
  CPU. A window of native UI starts no webview process: idle, a small one
  takes 44 MB on macOS, and the counter example 65 to 67 MB on Linux, tiled
  to half of a 4K display at scale 2, 15 MB of it the window's buffer,
  without loading Mesa (122 to 155 MB with it). Nothing
  polls: all work is driven by native events or explicit wake-ups. A
  window of native UI whose content settled asks for no frame and arms no
  timer (`TestSettledWindowSleeps`): the display link pauses, Go's
  scheduler sleeps, and the counter example idles at about 0.005% of a
  core on macOS (an AppKit window, 0.002%) and wakes no thread under X11.
  The one exception is opt-in: while an app observes the clipboard on
  macOS, which tells no one of changes, a timer reads the pasteboard's
  change count every 250 ms (`Clipboard.OnChanged`).
- **No cgo.** Everything builds with `CGO_ENABLED=0`, so any platform can be
  cross-compiled from any machine. Native APIs are called at run time through
  [purego](https://github.com/ebitengine/purego) (`dlopen` + assembly
  trampolines) on macOS and Linux and through the `syscall` package on
  Windows, never through `import "C"`. Phones are the exception Go makes:
  iOS and Android link with their own toolchains, with cgo (see
  [Phones](#phones-internalmobile)).
- **Two kinds of windows.** Web pages show in the system webview:
  WKWebView on macOS, WebKitGTK 6.0 on Linux, WebView2
  on Windows (amd64 and arm64); no browser engine is bundled. Native UI is
  drawn by MyGo itself, in Go, with Metal, Direct3D 11, Vulkan or OpenGL, or on the
  CPU, and text from the system's own engines (see [Native UI](#native-ui-ui));
  an app whose windows all show it needs no webview at all, and runs in
  browsers too, compiled to WebAssembly, on canvases drawn with WebGL 2
  (see [Browsers](#browsers-internalweb)). On unsupported
  platforms, 32-bit Windows and Linux among them, the `internal/unsupported`
  backend makes `App.Run` fail with a clear error while everything still
  compiles, so every file of a backend, and of the text engine it pairs
  with, names the backend's architectures in its build constraint.
- **Bun is dev tooling only.** It builds and tests the TypeScript bridge, and
  installs and runs the web template's tools (Vite, TypeScript, the
  mygo-cli package); projects of native UI need none. Nothing Bun-related
  ships in an app.
- **Great DX over API parity.** The API has the feel of Electron (app
  lifecycle, windows, menus, dialogs) but is Go-first: typed IPC with a
  generated TypeScript client, `http.Handler` for custom protocols, typed
  event structs, blocking calls that are safe from any goroutine, and native
  UI written in Go alone.

## Repository layout

```
.                       package mygo: the public API
├── app.go              lifecycle, quit sequence, Dock, paths (paths.go)
├── window.go           Window: the native window, its options, state and events
├── flyout.go           NewFlyout: windows owned by a parent, placed next to an anchor
├── page.go             Page: the web page a window shows, its loading, Eval and events
├── content.go          Content: windows showing native UI instead of a page
├── webview.go          WebView: web pages in windows of native UI, under it
├── ipc.go              Bind/BindAs, method calls, Event[T], CallerWindow
├── plugin.go           Plugin and Use: services bound as "plugin:<name>"
├── channel.go          Channel[T]: values streamed to a call's page
├── typescript.go       GenerateTypeScript / WriteTypeScript (uses internal/tsgen)
├── protocol.go         custom schemes: requests, CORS, downloads (handlers in protocol/)
├── frontend_files.go   the frontend's file server, without net/http
├── frontend.go         the app's frontend: relative URLs, devUrl, mygo://localhost
├── menu.go             Menu/MenuItem model, roles, native item updates
├── cookies.go          Cookies: the pages' cookies, checked, keyed by name, domain and path, filtered by CookieFilter
├── session.go          Session: website data stores chosen per page (PageOptions.Session), ClearData by kind
├── recent_docs.go jumplist.go: recent documents (Open Recent and the system's lists), the jump list
├── dialog.go modules.go clipboard.go: shell, clipboard, screen, theme, tray, shortcuts, notifications
├── watch.go watch_scan.go: WatchFiles, and what a watch saw of its directory
├── document*.go        NewDocuments: documents, their saving, recovery copies, watches, menus
├── loop.go             main-thread queue: postMain / onMain / await
├── events.go           listener lists and the Preventable event types
├── single_instance.go  RequestSingleInstanceLock: a lock file, command lines over a Unix socket
├── dev.go signal_*.go  IsDev, the `mygo dev` ready signal, quitting on SIGINT/SIGTERM
├── backend_*.go        picks the backend per GOOS
├── apptest/            an app's own tests on internal/fake: Run for TestMain, Install for headless App.Run, dialogs answered, effects recorded
├── internal/
│   ├── platform/       the contract every backend implements
│   ├── darwin/         macOS: AppKit + WKWebView through the Objective-C runtime
│   ├── linux/          Linux: GTK 4 + WebKitGTK through dlopen
│   ├── windows/        Windows: Win32 + WebView2 through syscall and COM
│   ├── schemehost/     maps custom scheme URLs to the http://*.localhost URLs WebView2 serves them at
│   ├── schemestream/   the bounded pipe custom scheme bodies stream to WebView2 through, and media ranges narrowed
│   ├── web/            browsers (js/wasm): native UI on canvases, through syscall/js
│   ├── mobile/         iOS and Android: one backend; wire/ its messages; ios/ the
│   │                   Swift host, android/ the Kotlin host (a Gradle project)
│   ├── unsupported/    stub for other platforms
│   ├── fake/           in-memory backend for unit tests
│   ├── appbackend/     the backend the app runs on, which mygo makes, or apptest first
│   ├── automationcli/  mygo-automation, the command line client of plugins/automation's socket
│   ├── watchdriver/    the goroutine that runs a backend's file watcher
│   ├── bridge/         embeds bridge.js, built from packages/bridge
│   ├── jsexpr/         tells JavaScript that cannot be an expression from its tokens, for Page.Eval
│   ├── surface/        the connection between a window and its native UI
│   ├── pacing/         whether frames wait for the display (MYGO_UNCAPPED)
│   ├── scene/          display lists and glyph atlases, what renderers draw
│   ├── media/          the contract between ui's VideoPlayer and ui/video's engines
│   ├── text/           fonts, shaping, line breaking, editing, glyph rasterization
│   ├── rope/           the persistent tree of text chunks text buffers keep
│   ├── diff/           line and word diffs: histogram, Myers, git's indent heuristic
│   ├── vec/            the coverage rasterizer of glyphs and paths
│   ├── raster/         the CPU renderer of scenes
│   ├── gpu/            the instances GPU renderers draw, and gputest/ for their tests
│   ├── gpu/d3d11/      the Direct3D 11 renderer of scenes, and device/ for its devices
│   ├── gpu/metal/      the Metal renderer of scenes
│   ├── gpu/gl/         the OpenGL and WebGL 2 renderer of scenes
│   ├── gpu/vulkan/     the Vulkan renderer of scenes, on Linux's desktops
│   ├── shader/         the compiler of shaders in Go's syntax, forked from Ebitengine's Kage
│   ├── shaderir/       its IR; glsl/, hlsl/, msl/ and spirv/ write it for the GPU renderers, interp/ runs it on the CPU
│   ├── svg/            SVG parsing and drawing, for icons and images
│   ├── tsgen/          TypeScript client generator
│   ├── nativegen/      native modules: reads their Go interfaces, writes their Go, Swift, Kotlin, Rust and Zig
│   ├── i18ngen/        checks catalogs of messages, writes their Go and TypeScript functions
│   ├── i18nlink/       what package i18n gives MyGo's own catalog only: a catalog that links no dates
│   ├── l10n/           MyGo's own strings: the catalog of the controls and menu roles
│   ├── nativelib/      mygo-plugin.json, libraries' file names, where they are built and cached
│   ├── accelerator/    parses "CmdOrCtrl+Shift+K"
│   ├── menuicon/       menu items' PNG icons as premultiplied, scaled pixels (Windows)
│   ├── update/         update manifests, signatures, archives and delta updates
│   ├── idlemem/        measures apps' memory once idle, for the benchmarks
│   ├── inputlatency/   measures how long input takes to reach the screen in native UI (macOS)
│   └── e2e/            GUI tests and benchmarks against the real backend (MYGO_E2E=1)
├── packages/           Bun workspace (with the examples' frontends):
│   ├── bridge/         the runtime injected into pages (→ internal/bridge/bridge.js)
│   ├── runtime/        mygo-runtime, the npm package apps and generated clients import
│   └── cli/            mygo-cli, the npm package of the CLI, and in npm/ its
│                       per-platform binary packages
├── plugins/            official plugins, each a Go package and its npm
│                       package (@mygo-plugins/<name>) side by side: fetch,
│                       websocket, sqlite, watch; and Go only: updater, the
│                       update window, drawn in native UI,
│                       terminal, a view of native UI running programs with
│                       libghostty-vt, glass, game, what games need
│                       beyond what apps do (game/gamepad), loading,
│                       loading.dev's indicators for native UI, lottie,
│                       a subset of Lottie JSON played in native UI,
│                       automation, a socket other processes drive the
│                       app through, for end-to-end tests, with its
│                       command line client for agents
│                       (automation/cmd/mygo-automation),
│                       permissionflow, the system's permissions and a
│                       guide to System Settings, after PermissionFlow,
│                       render, videos of native UI drawn on the GPU
│                       and encoded with the system's encoders, and
│                       screencapture, screenshots and recordings
│                       of displays and windows
├── ui/                 native UI: views, layout, widgets, text editing, Tester;
│                       ui/chart: charts without a look, on ui's public API;
│                       ui/editor: the code editor and the diff viewer;
│                       ui/shader: shaders in Go's syntax, on every renderer;
│                       ui/video: video with the system's media framework
├── i18n/               languages: matching, CLDR plural rules and parent locales,
│                       formatting of numbers and dates (generated by
│                       i18n/internal/gen), ICU MessageFormat, catalogs
├── ffi/                native libraries (Rust, Zig, C) that packages name in
│                       mygo-plugin.json: finding, loading and binding them
├── transfer/           immutable data items, representations, lazy providers and drag effects
├── netproxy/           the proxy of the system's settings, for Go's HTTP clients
├── protocol/           custom schemes served by net/http handlers, FileServer
├── native/             the runtime of native modules: Go interfaces implemented in Swift, Kotlin, Rust or Zig
├── audio/              sound: players, the mixer, the output of each platform, WAV;
│                       audio/vorbis and audio/mp3 decode Ogg Vorbis and MP3,
│                       audio/mp4 MP4 (fragmented too) with ALAC, audio/aac
│                       AAC, audio/flac FLAC
├── cmd/mygo/           the CLI: init, generate, dev, build, native build, doctor
├── examples/           hello, todo, frameless, native; counter-native, vibrancy,
│                       effort-slider, flyout, menubar-flyout, piano, farm
│                       and mayoi (games), code-editor and gallery (native
│                       UI), timeline (motion on one playhead); webview (web
│                       views in native UI); launcher (a Spotlight-like panel,
│                       native UI); wind (a texture of glyphs lit by a
│                       wind, two shaders of ui/shader); loading (the
│                       loading plugin's indicators); lottie (a Lottie
│                       animation the lottie plugin plays); video (a GIF
│                       looping behind a window's content, a trailer
│                       with controls over it); permissionflow
│                       (the permissions, asked for and guided to);
│                       render (a promo video of native UI, and its preview);
│                       screencapture (a display or a window, taken);
│                       native-module (native modules in Swift, called from native UI);
│                       rust-native (a Rust crate the CLI builds, called
│                       through ffi)
├── docs/               the user guides, the official plugins' pages
│                       (plugins/), and this architecture guide
└── website/            the website, with these docs: TanStack Start, prerendered
                        and served by Cloudflare Workers as static assets
```

## Layers

```
 user code ──► package mygo ──► platform.Backend ──► darwin | linux | windows | web | unsupported
                 ▲    │               ▲                  │
                 │    └─ handlers ────┘ (AppHandler,     └─ purego ─► AppKit/WebKit, GTK/WebKitGTK
                 │                       WindowHandler)
 page (JS) ◄── bridge.js ◄── Eval (batched) ─┘
     └──── postMessage(JSON) ──► WindowHandler.Message
```

- **`package mygo`** owns all behavior that is not platform specific: option
  defaults, the window registry, event listeners, the quit sequence, IPC
  routing and encoding, menus, protocol handling, trust checks. It never
  calls a native API directly.
- **`internal/platform`** is a small, synchronous contract: a `Backend`
  (event loop, window factory, menus, dialogs, clipboard, …), a `Window`
  (chrome + webview), and two handler interfaces the core implements to
  receive events (`AppHandler`, `WindowHandler`). Options arrive fully
  defaulted; backends never invent policy.
- **Backends** translate the contract to native calls. They keep native
  objects alive, map native callbacks back to Go objects and report events.

Keeping policy in the core is what lets `internal/fake` test almost all
behavior without a GUI, and keeps each backend a thin translation layer.

## Threading model

Cocoa and GTK must be driven from the thread that started the process. The
rules are:

1. **The main goroutine is locked to the main thread** (`runtime.LockOSThread`
   in `mygo.go`'s `init`), and `App.Run` must be called from it. `Run`
   initializes the backend and blocks in the native event loop. Before
   that no backend is initialized (the Linux one has not even loaded GTK),
   yet `main` already runs on the main thread, where `onMain` calls
   functions directly, and generate mode never initializes it. So a public
   method that reaches the backend either keeps its value in the core
   until the backend can take it, for settings (`SetActivationPolicy`
   through `AppOptions`, `SetMenu` once ready, `Theme.SetSource`,
   `Theme.SetGTKCSS` and `Dock.SetMenu` right after `Init`), or starts
   with `needsApp`, which
   panics on the main thread before `Run` with the name of the call,
   rather than letting it crash on Linux, hang in `await` or answer wrong
   on macOS. Only calls that work before `Init` on every backend (`Locale`,
   packaging info, login items, URL schemes, `IsOnBattery`) do neither.
2. **Every `platform` method is called on the main thread, and every handler
   callback runs there.** The backend never needs locks for its own state.
3. **Every public method is safe from any goroutine.** `loop.go` provides:
   - `postMain(fn)` appends to a FIFO queue and calls `Backend.Signal`, which
     makes the backend call `AppHandler.Dispatch` (→ `loop.drain`) on the main
     thread. macOS uses a `CFRunLoopSource` added in all common modes (so it
     fires while menus track, windows resize and modal panels run); Linux uses
     `g_idle_add`, deduplicated with an atomic flag.
   - `onMain(fn)` runs `fn` directly when already on the main thread, else posts
     it and waits. After shutdown posted work is dropped instead of
     deadlocking.
   - `await(ch)` waits for an asynchronous native result. Off the main thread
     it is a plain channel receive. **On the main thread it pumps native events
     with `Backend.Step`** until the value arrives; whoever produces the value
     calls `deliver`, which sends and then `Backend.Wake`s the loop. This is
     what makes `Page.Eval`, `CapturePage` and dialogs usable from event
     listeners without deadlocking. Nested runs of the dispatch source are
     expected and safe. A nested loop started inside a run loop observer
     is not: CFRunLoop never runs that observer again meanwhile, and in
     the one AppKit displays views and Core Animation commits in, no
     window, panel or sheet would show. So native UI's frames, whose
     handlers (`OnClick`) may show a dialog, draw outside it on macOS,
     but those AppKit asks for, as a resize's (`drawSoon` in
     `internal/darwin/surface.go`).
4. **Event listeners run on the main thread**, synchronously, so cancelable
   events (`OnClose`, `OnBeforeQuit`, `OnWillNavigate`, …) can answer the
   native toolkit immediately. **IPC calls run on their own goroutines**, so
   bound methods may block.
5. **Validate in the caller's goroutine.** Anything that can panic on bad
   input (for example `WindowOptions.BackgroundColor`) is checked before
   hopping to the main thread, so the panic points at the user's call.

Native UI (`ui`) lives on the main thread too. A window's view runs there
once, as the window opens, and its bindings, handlers, effects, timers
and frames run there afterwards; the signals they read and write belong
to it, unguarded. A goroutine takes the window's context (`ui.Current()`)
before it starts and changes signals through `Context.Post`, or through
`Window.Update` outside a view, which run a function on the main thread
and wake the window's next frame (see [Native UI](#native-ui-ui)).
A call that waits on the main thread (`await`: a dialog, `Page.Eval`,
`Secrets`) runs other windows' events and frames while it waits, so a
binding or effect should not make it: read such values in a handler or
a goroutine and set a signal. A window's reactive owner is made under
none (`reactive.NewDetached`), so one whose first frame comes in such a
wait is still its own, not the waiting binding's (#3239).

Main-thread-only fields are marked as such in comments (for example
`Window.native`, `Window.trusted`). Fields shared with other goroutines are
guarded by a mutex or atomic.

File watches (`watch.go`) don't use the main thread: each runs on a
goroutine of its own, and the backend's watcher on another (see
[Watching files](#watching-files-watchgo)).

## Native interop without cgo

purego gives three primitives, used everywhere:

- `purego.SyscallN(fn, args...)` for integer/pointer arguments. Fast, no
  reflection; it allocates only the array of its arguments, which escapes.
  Floats cannot be passed this way, nor structs, but for those C passes in
  integer registers, as Core Foundation's `CFRange`, which goes as its two
  fields, and comes back as `r1` and `r2`.
- `purego.RegisterFunc(&typedFn, addr)` for signatures with floats or
  structs (`NSRect`, `CGFloat`, `GdkRGBA*` …). These are created once at
  startup; calling them uses reflection, so they are kept off hot paths.
- `purego.NewCallback(fn)` turns a Go function into a C function pointer. At
  most ~2000 callbacks can exist per process and they are never freed, so
  **callbacks are created once per signature at startup** and user data (a
  window id, a request id) identifies the target. Never create callbacks per
  window, per request or per call.

Package `ffi` gives apps and plugins the same for their own libraries (a
Rust crate, a Zig package, C): `ffi.New(name, manifest)` finds the library
of the package's embedded `mygo-plugin.json` (`$MYGO_NATIVE_<NAME>`, the
app's resources, the executable's directory and, outside packaged apps,
the CLI's builds in `.mygo/native/<goos>-<goarch>` of the working
directory's module, then the published file in the user's cache,
downloaded when missing), loads it once (`dlopen` with `RTLD_LOCAL`,
`LoadLibrary` on Windows), and `Bind` sets a struct's function fields with
`purego.RegisterFunc`, by tag or by the field's name in snake case, turning
purego's panics on unsupported signatures into errors. `Bind` and
`BindFunc` bind a pointer once, under the library's mutex, and remember
the result in a `sync.Map`, so that functions can call `Bind` before each
use from any goroutine without locking. The terminal and SQLite plugins
find their libraries through it. Elsewhere than macOS, Linux and Windows
on amd64 and arm64 it reports `errors.ErrUnsupported`. Apps that do not
import it link none of it, and production builds (`mygo_nodownload`, set
by `mygo build` with `mygo_noinspector`) leave out its downloader and
`net/http` with it, about 1.9 MB, as packaged apps never download.

### macOS (`internal/darwin`)

- `objc.go` loads the frameworks, caches selectors and classes, and wraps
  `objc_msgSend`: `send(obj, "selector:", args...)` for integer arguments and
  pre-registered typed variants (`msgRect`, `msgSetFloat`, `msgInitWindow`,
  …) for the rest. On amd64, methods returning structs larger than 16 bytes go
  through `objc_msgSend_stret`. WebKit is not among the frameworks it
  loads: `class` and `hasClass` open it (`openWebKit`, `webkit.go`) the
  first time a name of WebKit's (`WK…`, `MyGoWebView`) is looked up,
  registering `MyGoWebView` then and adding WebKit's protocols to
  `MyGoWindowDelegate` and `MyGoSchemeHandler`, so an app whose windows
  all show native UI never opens it (#3050). `BridgeFetch` reads
  WebKit's version from its bundle's path, which loads none of its code.
  (On macOS 27 AppKit itself maps WebKit later on, through
  SafariServices.) The tag `mygo_nowebview` (`webkit_off.go`) makes
  `webViewBuilt` false: a window or web view of a page and the data
  stores' calls fail with `errBuiltWithoutWebView`, and `openWebKit`
  panics, which leaves its code out.
- Classes are defined at run time with `objc.RegisterClass`: `MyGoWindow`
  (borderless-friendly `NSWindow`), `MyGoWebView` (records the last
  `mouseDown:` for drag regions; `window_drag.go` follows the press with a
  local event monitor: `StartDrag` asks the window server
  (`performWindowDragWithEvent:`) while the pointer has not moved, and
  moves the window itself when it has, or when the window server did not
  begin, which `windowWillMove:` tells, not the window's frame: it lags;
  `mouse_order.go` proxies `inputContext` during mouse events so
  `NSTextInputContext` completion handlers from asynchronous CJK input
  methods reach WebKit in FIFO order, matching WebKit `325795@main`,
  #3951),
  `MyGoWindowDelegate` (window, navigation,
  UI and script-message delegate in one object per window), the app delegate,
  scheme handler, menu and tray targets. Only protocols that exist at run
  time are adopted (`WKScriptMessageHandler` is not registered, and WebKit
  does not need it).
- **Overrides call super with `sendSuper`** (`sendSuperSize` for an
  `NSSize`), naming the class they are defined in, never purego's
  `objc.ID.SendSuper`: that resolves super from the object's class, which
  key-value observing replaces with a generated subclass, so the override
  would call itself until the stack overflows. `TestSuperFromDefinedClass`
  rejects it.
- **The web view is not the content view.** A plain `NSView` is, holding the
  web view and, with vibrancy, an `NSVisualEffectView` behind it. WebKit
  docks the inspector next to the web view in its superview; were that the
  window's frame view, AppKit would draw a broken legacy title bar from then
  on. Liquid Glass is an `NSGlassEffectView` there instead, which shows
  what is under it in the window rather than behind it: an opaque window
  is made clear while it shows one, and so is the content view a rounded
  window's color went to (`clearForGlass`), the color given back once the
  glass goes.
- **Memory is managed by hand.** Objects created with `alloc`/`init` are owned
  (+1) and must be released; convenience constructors return autoreleased
  objects. Code that creates temporary objects runs inside `withPool`,
  which keeps the goroutine on its thread until it pops the pool: a pool
  belongs to the thread that pushed it, and a goroutine other than the
  main one, as those reading the bundle for `App.Name`, may otherwise
  resume on another thread, where popping it crashes.
  Delegates and windows are released with `autorelease` from
  `windowWillClose:` because AppKit still uses them while closing.
- **Text may not be UTF-8**, as a Go string cut at a byte is not:
  `nsString` puts U+FFFD where it isn't, as `NSString` is nil for such
  bytes and AppKit raises on a nil title. `cfString` (`internal/text`)
  does the same for font families and languages.
- **Blocks.** Completion handlers passed to Apple APIs are created with
  `objc.NewBlock` and released right after the call (the callee copies
  them). Blocks received from Apple (decision and completion handlers) are
  invoked with `callBlock`; when they are called later they are
  `_Block_copy`d first and released after use.
- **Coordinates.** AppKit's origin is the bottom-left of the primary screen;
  MyGo's is the top-left. `rectToMac`/`rectFromMac` convert.
- **Quitting.** Cmd+Q ends in `applicationShouldTerminate:`, which runs the
  core quit sequence and then stops the run loop so `App.Run` returns (the
  reply is `NSTerminateCancel`; AppKit never calls `exit`). Quit Apple Events
  (Dock > Quit, AppleScript, logout) are handled by our own handler installed
  in `applicationWillFinishLaunching:`, so senders get a success reply, or
  error -128 when a listener cancels.

### Linux (`internal/linux`)

- `ffi.go` `dlopen`s GLib, GObject, GIO, GTK 4 (4.14 or later, which
  holds GDK), cairo and GdkPixbuf. WebKitGTK 6.0, JavaScriptCore 6.0 and
  libsoup 3, which only windows showing web pages need, load with the
  first such window (`webKit`), or to clear browsing data: an app that
  shows only native UI never maps them and the 75 or so libraries they
  bring, some 7 MB and 20 ms of startup. Without them, `errWebKit` says
  what to install when such a window is created. Built with the tag
  `mygo_nowebview` (`webkit_off.go`), `webKit` returns
  `errBuiltWithoutWebView` and the code that loads and binds them is
  left out. Symbols of later GTK
  versions (`gtkMinor`) and WebKitGTK releases are bound optionally and
  feature-detected (`gdkMemoryBuilderNew != nil`).
  `cs` passes a Go string's bytes as they are, such as a path's; `textCS`,
  for text people read, and `gVariantNewString` put U+FFFD where they
  aren't UTF-8, which D-Bus has no strings of.
- Signals are connected with `g_signal_connect_data`, passing the window
  id as user data; `Backend.window(data)` resolves it and ignores closed
  windows. A callback must take the arguments the signal's C signature
  passes in integer registers, or it reads one of them as its user data:
  `GtkGestureClick`'s `pressed` (an int, then doubles) is `connectInt`'s.
  Signals whose handlers need Go closures (`connectFunc`,
  `connectInt`, `gtk4.go`) go through one callback per signature and a
  registry of functions by key, which a `GClosureNotify` forgets as GLib
  drops the handler with its instance, as do the `GAsyncReadyCallback`s of
  GTK 4's asynchronous calls (`pending`, `cbAsyncReady`): purego's
  callbacks are made once, at startup. GTK 4's events are opaque, read
  with `gdk_event_get_*` and the event's accessors; input reaches windows
  through event controllers (`GtkEventControllerLegacy` where a handler
  sees every event first, as the web view's edges and native UI do).
- The main thread is the one that called `gtk_init_check`; `IsMainThread`
  compares `gettid`. `Step` is `g_main_context_iteration(NULL, TRUE)` and
  `Wake` is `g_main_context_wakeup`. GTK 4 runs dialogs, clipboard reads
  and drops asynchronously: the calls of `platform` that return their
  answer run the main loop until it comes (`runModal`, `awaitDialog`,
  `await`), as GTK 3's `gtk_dialog_run` and wait functions did.
- `Init` names the program after its slug, which the CLI links into its
  builds (`packageSlug`), else after its executable (`g_set_prgname`),
  before `gtk_init_check`, which would name it after `argv[0]`: GTK names
  the class of the windows and the app id after the program, as the desktop
  entry does (`StartupWMClass`), and WebKitGTK the directories of the
  pages' data. Started through a link of another name, as `linux.command`
  puts in `/usr/bin`, the app is then the same program, and so it is where
  a package renames the executable, as Nix's wrappers do to
  `.my-app-wrapped`, or runs it through the dynamic loader. What names the
  desktop entry to the desktop (`desktopEntryID`: portals, media controls,
  launcher badges) reads the same name. An app that named
  the program itself before `Run` (`g_set_prgname`), as one does to give
  its windows the reverse-DNS ID of its desktop entry, keeps its name:
  GLib leaves the name unset until `gtk_init_check`, so `Init` names the
  program only while `g_get_prgname` is `NULL`.
- GTK 4 has no API for where windows are, nor for their hints. On X11
  the backend asks Xlib and the window manager itself (`x11.go`, through
  GDK's display): `Bounds` are those of the frame a reparenting window
  manager puts around the window (`_NET_FRAME_EXTENTS`), the window's
  origin from `XTranslateCoordinates`; `SetBounds` moves it with
  `XMoveWindow` and sizes it with `gtk_window_set_default_size`;
  always-on-top, skip-taskbar, utility windows, urgency, workspaces, the
  maximum size and aspect ratio (`XSetWMNormalHints`, which GTK 4 sets
  for its minimum only) and the input hint are EWMH and ICCCM properties
  and messages. GDK writes `_NET_WM_STATE`, `_NET_WM_DESKTOP` and
  `WM_HINTS` anew as a window maps, from the state it knows, with no
  keeping above nor every workspace and with the input hint true, and
  `WM_NORMAL_HINTS` each time it lays a window out or its scale changes:
  the window's map handler adds the states again before any call that
  waits on the server, so that the window manager reads them with the
  map, and sends them as messages too (`x11Mapped`); the layout and
  GDK's property notifies of `WM_HINTS`, `WM_PROTOCOLS` and `WM_NORMAL_HINTS`
  bring back the no-input model (`WM_HINTS.input = False` without
  `WM_TAKE_FOCUS`) of a window that never takes the keyboard and the
  maximum size and aspect ratio (`keepX11Input`, `keepX11Protocols`,
  `keepX11SizeHints`), and `xevent` drops `WM_TAKE_FOCUS` client messages
  for it.
  A window shown without the keyboard (`ShowInactive`) maps with a
  `_NET_WM_USER_TIME` of 0 (`mapsInactive`), which GDK keeps, as the
  input hint can't say it then. The frame's extents are known once the window manager
  framed the window that shows; until then a window expects the frame it
  had, or the one seen last around a decorated window that is resizable
  or not as it is. X's calls count the screen's pixels and GDK's its own,
  the screen's divided by its one scale (`GDK_SCALE`, or the desktop's
  `Gdk/WindowScalingFactor`), which GTK 3's `gtk_window_move` and
  `gtk_window_get_position` applied: positions, frames, the pointer and the
  maximum size go through `xScale`. Wayland tells no positions: a window
  is where it was asked to be, and compositors place windows as they like.
- GTK geometry changes are asynchronous: `SetBounds` remembers the
  requested rectangle, within the sizes GTK gives the window
  (`constrain`), with the frame it expects; `Bounds` reports it until the
  window has that size, or another one the window manager or the user
  chose. GTK computes a window's size in `GdkToplevel`'s `compute-size`
  signal, which the backend bounds by the maximum size and aspect ratio
  (`computeSize`); a window the user cannot resize is never smaller than
  its default size, or than its natural size: the box around the content
  asks for 1x1. GTK 4 also keeps a window within the bounds GDK hands the
  signal, the work area on X11 and the compositor's suggestion on
  Wayland, which GTK 3 left to the window manager: an emission hook,
  which runs before GTK's handler, lifts them for the backend's windows
  (`unboundSizes`), so that a window has the size it was asked for.
- On Wayland, GTK decorates a frameless window, or one with a hidden title
  bar, itself (`useCSD`): `gtk_window_set_titlebar` with a box that never
  shows gives it client-side decorations without a title bar, so GTK
  draws its shadow and border around the content, resizes the window from
  them, drops them while the window is maximized or in full screen, and
  tells a compositor that speaks `org_kde_kwin_server_decoration` that the
  window decorates itself. A window with `DisableShadow`, a transparent
  one, panels and flyouts, a hidden title bar on a compositor that
  prefers server-side decorations (but KWin), and every window on X11
  stay undecorated
  (`gtk_window_set_decorated`). GTK styles the decorations once, so the
  shadow comes with the window: `SetHasShadow` changes nothing on Linux.
- GTK gives windows without decorations no resize borders, so the outer
  5 px of the content of an undecorated frameless window, or one with a
  hidden title bar, resize it (16 px along the edges from a corner resize
  the corner): a capture-phase controller (`edgeEvent`) shows a resize
  cursor there, and calls `gdk_toplevel_begin_resize` with the press, as a
  Wayland compositor requires; neither event reaches the content. Nothing
  resizes a maximized or full screen window, and a tiled one only resizes
  at the edges the window manager allows (`GdkToplevelState`).
- A hidden title bar (`titlebar.go`) is a window without decorations
  whose content is in a `GtkOverlay`, under a `GtkHeaderBar` for each side
  of `gtk-decoration-layout` that names window buttons. Each bar shows only
  that side's minimize, maximize and close (`decoration-layout`, through
  its `GtkWindowControls`), its title taken out with an empty title
  widget, and CSS clears its background and, with `TitleBarHeight`, its
  minimum height. GTK hides the buttons the window cannot use, and they
  act as a header bar's. The bars' room is their natural size
  (`gtk_widget_measure`), which the overlay gives them in its corners,
  measured again as the layout or the window's state changes. A tiling
  Wayland compositor that decorates windows itself gets no bars: one that
  decorates a probe window GTK realizes at startup (`serverDecorates`),
  but KWin, which draws title bars, and which GNOME and KDE keep the
  layout in step with, and that has offered no window a window menu or
  minimizing (`xdg_toplevel`'s `wm_capabilities`, which
  `gdk_toplevel_get_capabilities` tells from GTK 4.20): Sway offers full
  screen alone, Hyprland full screen and maximizing. Stacking compositors
  that prefer server-side decorations too, as xfwl4 and labwc, offer
  both, and decorate only the windows that ask, which GTK 4 does not for
  a window without decorations: once a window hears its capabilities,
  before its first configure, the bars come back (`compositorTiles`),
  and `Theme.WindowButtons` follows.
- Flyouts (`flyout.go`) are `GtkPopover`s of their parent's content: an
  `xdg_popup` on Wayland, which the compositor places with its positioner
  and which follows the parent by itself, and an override-redirect window
  on X11, which GDK places the same way. A focusable flyout hides by itself
  (`autohide`): it grabs the input and closes on a press outside it. A
  tray's flyout has no parent: it is an undecorated toplevel window over
  the others. Panels and overlays are layer surfaces of
  `gtk4-layer-shell` where it is installed and the compositor speaks
  wlr-layer-shell (`layer.go`), loaded before GTK, whose
  libwayland-client functions it stands in for.
- Menus (`menu.go`) are `GMenu` models: a window's menu bar a
  `GtkPopoverMenuBar`, a context menu a `GtkPopoverMenu` over the content,
  run until it closes. Each owner of items (a menu bar, a popup) has a
  `GSimpleActionGroup` with an action for each item, inserted in the
  window or the popover; an item is enabled as its action is, shows its
  check as its action's state (a boolean, or `"on"` for a radio), hides
  with it (`hidden-when` `action-missing`), and separators start sections.
  Changing an item replaces its `GMenuItem`. The owner keeps its items'
  actions and submenus until it is dropped (`dropOwner`), as its menu bar
  is built anew, its popup closes or its window does. Accelerators are
  `GtkShortcut`s of a `GtkShortcutController` of the window, in the
  capture phase, but those of items with a role (Edit › Copy's Ctrl+C) in
  a window of native UI, which are the content's keys first, in the bubble
  phase. A menu bar that hides shows, and opens its first menu, at Alt
  alone or F10 (`menuKey`), as GTK's own F10 does only for a bar that
  shows. GTK 4 shows an item's icon only in place of its label: the
  backend shows the image of the buttons of items with both (`showIcons`),
  each time GTK builds them.
- Dialogs (`dialog.go`) are `GtkFileDialog`s and, for message boxes,
  `GtkMessageDialog`s, as `GtkAlertDialog` makes, with a checkbox and
  destructive buttons: GTK destroys a dialog with its parent without a
  response, which `GtkAlertDialog` then never answers, so that the box
  also ends at the dialog's `destroy`. The clipboard (`clipboard.go`) is
  the display's `GdkClipboard`, and drag and drop `GtkDropTargetAsync` and
  `GdkDrag` (`surface_drop.go`); both offer data as `MyGoContentProvider`,
  a `GdkContentProvider` subclass registered through purego whose
  `write_mime_type_async` renders a MIME type only when another app reads
  it, and read the data of others as streams (`gdkcontent.go`). The
  provider's release runs as GDK lets go of it (a weak reference); a
  rendering that fails ends the read without data, as GDK has no way to
  refuse one. GDK offers MIME types alone, so a concealed write's
  `x-kde-passwordManagerHint` is answered on X11 by an emission hook of
  GDK's `xevent` signal, ahead of GDK's own handler, and is missing on
  Wayland.
- Web pages are WebKitGTK 6.0's: each data store is a
  `WebKitNetworkSession` (persistent in the store's directories, or
  ephemeral) with a `WebKitWebContext` of its own for the app's URI
  schemes, and web views are made with both (`session.go`). Cookies,
  downloads and TLS exceptions are the network session's.
- Native UI (`surface.go`) draws in `MyGoWidget`, a `GtkWidget` subclass
  registered through purego (`g_type_register_static_simple`, its
  class's `snapshot`, `size_allocate`, `contains` and `focus` overridden),
  in a `GtkGraphicsOffload`, which lets the compositor scan out its
  frames where it can. Frames are driven by the widget's tick callback,
  and the snapshot appends the last frame's texture: a `GdkMemoryTexture`
  of the pixels drawn on the CPU (with `GdkMemoryTextureBuilder`'s update
  region on GTK 4.16, so that GTK redraws only what changed), or a
  `GdkDmabufTexture` of a buffer a GPU renderer drew (`PresentDMABUF`;
  `platform.DMABUFPresenter`, the surface itself, offering the formats of
  `gdk_display_get_dmabuf_formats`, asked for only when a renderer asks,
  as GDK loads OpenGL and Vulkan to learn them). GTK tells it dropped a
  DMA-BUF texture through its destroy notify, on any thread; the buffer's
  `release` runs on the main thread, from an idle callback. Input methods
  are a `GtkIMMulticontext`, input the widget's event controllers.
- Web views over native UI (`webview.go`) go in a `GtkFixed` in an
  overlay over the content, each in a clip widget that rounds its
  corners; the content's widget is the overlay's top layer, out of the
  graphics offload, and passes the pointer through (`contains`) where a
  page shows (`webViewAt`). Tab hands the keyboard to a page and back
  through the clip's `focus`.
- Native UI reaches assistive technology through `GtkAccessible`
  (`surface_access.go`): its elements are objects of GObject types of
  MyGo's, implementing `GtkAccessible`, `GtkAccessibleText` and
  `GtkAccessibleRange`, below the content's widget, whose first
  accessible child is the first of them; GTK bridges them to AT-SPI (see
  "Assistive technology" under "Native UI"). Only apps drawing native UI
  link the bridge: package ui calls `linux.EnableAccessibility` as it
  attaches content, which sets the functions the widget's interface and
  the surface reach it through (`accessHooks`). They cannot be methods of
  the surface: an app binding Go to its pages (`mygo.Bind`) reflects on
  methods, so the linker keeps every exported method of the types stored
  in interfaces, which put 78 KB of the bridge in `examples/hello`.
- `gpu.go` sets GTK's renderer before GTK starts, unless the user set
  `GSK_RENDERER`, `GDK_DISABLE` or `GDK_DEBUG`: where there is a GPU on
  Wayland, GSK's Vulkan renderer, with GDK's OpenGL off (`GDK_DISABLE=gl`
  from GTK 4.16, `GDK_DEBUG=gl-disable` before) whenever WebKitGTK's
  DMA-BUF renderer is off (`WEBKIT_DISABLE_DMABUF_RENDERER` set and not
  `"0"`, the default), so that an app loads one GPU API, the one MyGo's
  renderer draws with, and neither libEGL's Mesa nor its gallium driver;
  when WebKitGTK's DMA-BUF renderer is enabled (`App.SetDMABUFRenderer` or
  `WEBKIT_DISABLE_DMABUF_RENDERER=0`), GDK's OpenGL stays enabled because
  WebKitGTK's `AcceleratedBackingStore` checks `gdk_display_prepare_gl`
  and drops to CPU rendering without it; on X11 and XWayland with a GPU,
  `GSK_RENDERER` is left unset so GTK uses its default OpenGL renderer
  (`GdkX11Display` prefers OpenGL, avoiding `GdkX11VulkanContext` swapchain
  and frame-timing bugs such as `VK_SUBOPTIMAL_KHR` under scaling) with
  GDK's Vulkan off (`GDK_DISABLE=vulkan` from GTK 4.16,
  `GDK_DEBUG=vulkan-disable` before), while MyGo's Vulkan renderer still
  presents zero-copy DMA-BUFs through EGL; without a GPU, or with
  `MYGO_GPU=0`, GSK's Cairo renderer with GL and Vulkan both off, so that
  Mesa does not draw them on the CPU (lavapipe, llvmpipe), loading LLVM.
  Where there is a GPU it also hides lavapipe from the Vulkan loader
  (`VK_LOADER_DRIVERS_DISABLE`, unless the user picked drivers or set
  `MYGO_GPU=1`), which would otherwise load as a second driver.
- The app's GTK style sheet (`Theme.SetGTKCSS`, `style.go`) is a
  `GtkCssProvider` of its own for the default display, at
  `GTK_STYLE_PROVIDER_PRIORITY_USER`, above the theme, MyGo's own sheets
  (`styleOnce`) and the user's `gtk.css`. Each sheet loads into a new
  provider, which replaces the one before only once it parsed (its
  `parsing-error` signal). The core reaches it through
  `platform.StyleBackend`, which only Linux and the fake backend
  implement, so apps that never set a sheet do not link it; one set on the
  main goroutine before `Run` waits in `pendingGTKCSS` until `Init`.
- While the app chooses light or dark and the window background GTK
  resolves has the other appearance, as where the user's `gtk.css` names
  the theme's colors for the desktop's scheme (KDE's `colors.css` for
  Breeze), the theme's colors of the app's appearance are a provider of
  their own (`keepThemeColors`, `themecolors.go`) at
  `GTK_STYLE_PROVIDER_PRIORITY_USER`: the `@define-color` rules of the
  variant as `gtk_css_provider_load_named` loads it, added after the
  user's `gtk.css` and under the app's sheet, which is added again after
  them. `SetSource` and a change of `gtk-theme-name` check again.
- `WEBKIT_DISABLE_DMABUF_RENDERER=1` is set before GTK starts unless the
  user set it, which avoids blank webviews on NVIDIA drivers, VMs and
  containers, at the cost of drawing pages on the CPU. `App.SetDMABUFRenderer`
  (`AppOptions.DMABUFRenderer`) leaves it unset: always (`on`), or where
  `dmabufSafe` (`dmabuf.go`) finds Wayland and a GPU of Mesa's outside
  containers and virtual machines (`auto`, whose call links that probe in
  with `LinkDMABUFProbe`). WebKitGTK 6.0 reads the variable as 4.1 did.
- `JSConfigureSignalForGC(34)` (`jsc_signal.go`) is called from
  `loadWebKit` right after opening `libjavascriptcoregtk-6.0.so.1` unless
  the user set `JSC_SIGNAL_FOR_GC` or libc's `sigaction` rejects signal
  `34` or reports a non-default handler. Go's runtime installs handlers on
  `SIGUSR1` (10), `SIGUSR2` (12) and signals 35–64 at startup, so
  WebKitGTK's JavaScriptCore would otherwise log `Overriding existing
  handler for signal 10` and clobber Go's `SIGUSR1` handler without
  `SA_ONSTACK`; Go skips signal 34 (`_SigSetStack`, reserved for musl's
  `SIGSYNCCALL`), which on glibc is free (`SIGRTMIN`) and on musl is
  rejected with `EINVAL` by `sigaction`. Using `JSConfigureSignalForGC`
  avoids setting `JSC_SIGNAL_FOR_GC` in the environment, which
  `JSC::Options::initialize` rejects with `ERROR: invalid option:
  JSC_SIGNAL_FOR_GC=...` in both the UI process and `WebKitWebProcess`.
- Inside a Flatpak (`flatpak_app.go`), `webKit` creates an unregistered
  `GApplication` (`G_APPLICATION_DEFAULT_FLAGS`) with `$FLATPAK_ID` (or
  the `[Application]` `name` in `/.flatpak-info`) when GLib has no default
  application yet, before the first call into WebKitGTK. On Flatpak 1.16
  and newer (portal v7+), WebKitGTK passes
  `--sandbox-a11y-own-name=<WTF::applicationID()>.Sandboxed.WebProcess-<uuid>`
  to the Flatpak portal, which aborts the web process unless the prefix
  matches the Flatpak's application ID; keeping the `GApplication`
  unregistered supplies that ID without changing `g_get_prgname`, window
  classes, data directories or taking a D-Bus name.
- XDG desktop portal calls go through `portalCall` (`portal.go`), which
  first registers the app's ID, the name of its desktop entry, with
  `org.freedesktop.host.portal.Registry`: the portal only accepts that
  before any other call, and needs it for apps outside a sandbox that the
  desktop did not launch. Methods that may involve the user answer with a
  `Response` signal on a request object; `portalRequest` routes it to a
  callback by the object's path.
- On Wayland, where apps grab no keys, global shortcuts go through the
  `GlobalShortcuts` portal (`hotkey_portal.go`), and under XWayland too
  when the desktop offers it (`portalOnX11`): GNOME sends XWayland no key
  presses meant for Wayland windows, so a grab there fires only while a
  window of the app has the focus. A session binds its
  shortcuts once, so every change closes the session and creates one that
  binds them all; the ids are the app's (`GlobalShortcutOptions.ID`), else
  canonical accelerators, and the session token
  is named after the app, so desktops keep the keys the user picked. The
  portal may ask the user to confirm new shortcuts and needs the app's ID
  (portals from 1.21 refuse without it), so the app must be installed.
  KDE Plasma 5 binds the shortcuts listed in `CreateSession`'s options, as
  the portal's drafts had it: portals before 1.17 pass them on, later ones
  drop them and Plasma 5 then binds nothing; MyGo logs the shortcuts the
  desktop bound no keys to. The desktop shows each shortcut's description
  (`GlobalShortcutOptions.Description`, else the accelerator) where it asks
  and in its settings, and the keys it answers with, in `BindShortcuts`'s
  response and in later `ShortcutsChanged` signals, go to the shortcut's
  `OnKeys` (`HotkeyBound`): none when the user declined it, which KDE
  remembers without asking again. Under X11 (XWayland) `BindShortcuts`
  names the app's focused window, else its first shown one, as the parent
  of the desktop's dialog (`x11:XID`), which GNOME otherwise opens behind
  the windows in front; a Wayland window would need exporting first. The activation token of an `Activated` signal
  becomes the display's startup notification id while the callback runs,
  so the window it shows or focuses may take the focus. Under XWayland
  there is no Wayland display to give it to, and GNOME does not take the
  token as an X11 window's startup id (`_NET_STARTUP_ID`): the window shows
  without the focus.
- Tray icons (`tray.go`, `dbusmenu.go`) are StatusNotifierItems that the
  backend serves on the session bus itself through GDBus, with no GTK and
  no library of the panel's: `org.kde.StatusNotifierItem` at
  `/StatusNotifierItem` and the menu as `com.canonical.dbusmenu` at
  `/MenuBar`, which KDE Plasma, GNOME's AppIndicator extension, waybar and
  quickshell read. Each icon opens a connection of its own to the bus,
  which asks for the name `org.kde.StatusNotifierItem-<pid>-<n>-<unique>`
  (the connection's unique name, so that apps in containers, whose PIDs
  two of them can share, take names of their own), the name a panel finds
  those paths under. If the bus refuses the name, as in Flatpak, the
  icon uses the connection's unique name instead. It registers its
  name with the shell's `org.kde.StatusNotifierWatcher`. A `NameOwnerChanged`
  subscription registers every icon again when the watcher gets a new
  owner, as when the shell restarts. `Destroy` closes the connection: the
  bus releases the name and the watcher forgets the icon. The icon keeps
  its state and announces changes (`NewIcon`, `NewTitle`, `NewToolTip`,
  `XAyatanaNewLabel`, `LayoutUpdated`, `ItemsPropertiesUpdated`) whether a
  watcher is there or not, since a panel reads the properties when it
  shows the icon. The image goes as `IconPixmap`, ARGB32 in network byte
  order, at its size (at most 256 pixels) and the smaller sizes panels
  draw at, decoded and scaled in Go (a template turns white while the
  desktop prefers dark); a name would be looked up in the panel's icon
  theme first, which showed a theme's icon on KDE. The tooltip is the
  `ToolTip`'s title and the `Title`, the title the `XAyatanaLabel` that
  GNOME's extension shows beside the icon. The `Id` is the program's name
  and the icon's ID (`trayName`), which panels keep their settings by.
  An icon without an `OnClick` listener fails `Activate` with
  `UnknownMethod` and says `ItemIsMenu`, so panels open its menu on a
  click; with one, `Activate` reaches `TrayHandler.Clicked` (with the
  token of `ProvideXdgActivationToken`, which lets a window it shows take
  the focus on Wayland), and GNOME's extension sends it for a double
  click. `ContextMenu` reaches `RightClicked`. The menu's items are the
  snapshot's, numbered by the app's item IDs, which keep their number
  across layouts; labels escape `_`, which marks mnemonics, check and
  radio items are `toggle-type` with `toggle-state`, icons a PNG at most
  twice `MenuIconSize` (`icon-data`), accelerators a `shortcut` of keysyms,
  and a click comes back as a `clicked` event, which goes to
  `AppHandler.MenuItemClicked`. `UpdateMenuItem` sends the properties that
  changed, or a new layout when an item changed kind. Apps without a tray
  link none of it: `NewTray` links `makeTray` (`LinkTrays`), and the icons
  are a variable of the package, not a field of `Backend`, which every app
  converts to an interface, keeping the methods of the types its fields
  reach. A panel tells no position of its icons, so `Bounds` is empty and
  `PopUpMenu` does nothing: the spec has no call to open a menu. Without
  a watcher, as on GNOME without the extension, no icon shows: MyGo
  serves no XEmbed icon.

#### Why GTK 4

The backend moved from GTK 3, WebKitGTK 4.1 and a `GtkGLArea` to GTK 4
and WebKitGTK 6.0 for native UI's frames: GTK 4 composites textures, and
`GdkDmabufTexture` lets a GPU renderer hand it buffers it drew (Vulkan's,
see "Native UI"), which the compositor may scan out through
`GtkGraphicsOffload`, where GTK 3 gave OpenGL a framebuffer of its own to
copy from. WebKitGTK 6.0 is the same WebKit as 4.1, from the same
releases, so pages render and behave the same; distributions that still
ship WebKitGTK 4.1 ship 6.0 beside it.

What GTK 4 dropped the backend does itself:

- **Window placement and hints.** GTK 4 has no `gtk_window_move`,
  `gtk_window_get_position`, keep-above, skip-taskbar or type hints. On
  X11 the backend sets and reads them through Xlib and EWMH (`x11.go`);
  Wayland gives no app positions, with GTK 3 or 4.
- **Event structs.** GTK 4's events are opaque and reach widgets through
  controllers; the backend reads them with their accessors.
- **Synchronous dialogs and clipboard.** The calls that return an answer
  run the main loop until GTK's asynchronous call gives it.
- **Menus.** `GtkMenu` and `GtkMenuBar` are gone: menus are `GMenu`
  models in popovers, items actions.

What it costs, for now: GTK 4.14 or later (Ubuntu 24.04, Debian 13,
Fedora 40), no fallback to the WebKitGTK 4.0 of older distributions, and,
in native
UI, no actions of assistive technology but setting a range's value and,
from GTK 4.22, moving a text's caret and selection: GTK gives objects
that are not widgets no AT-SPI Action, EditableText nor Selection. Tray
icons need no GTK: the backend
serves StatusNotifierItem and dbusmenu over D-Bus itself.

### Windows (`internal/windows`)

- Win32 is called through `syscall` (`LazyDLL` procs; system DLLs are loaded
  by absolute path from the system directory). `IsMainThread` compares the
  thread id recorded during package initialization. The loop is
  `GetMessageW`; `Signal` and `Wake` post messages to a hidden top-level
  application window, which also receives tray, hot key, theme
  (`WM_SETTINGCHANGE`) and display broadcasts. `Quit` posts `WM_QUIT`, which
  modal loops (dialogs, menus) forward, so quitting works while they run.
- **COM.** `comCall` calls vtable methods; its indices come from
  `WebView2.h` (constants in `webview2.go`). Handler objects (event and
  completion handlers) share one vtable whose callbacks are created once and
  route `Invoke` to a Go function per object; the objects live in a map until
  COM releases them. Call wrappers are `go:uintptrescapes`, so
  `uintptr(unsafe.Pointer(&x))` arguments stay valid.
- **WebView2 without a loader DLL.** `createEnvironment` finds the Evergreen
  runtime in the registry (`EdgeUpdate\ClientState\<channel>\EBWebView`)
  and calls `CreateWebViewEnvironmentWithOptionsInternal` of its
  `EmbeddedBrowserWebView.dll`, as `WebView2Loader.dll` does; a loader next to
  the executable wins. `internal/webview2` finds the runtime, for the backend
  and for `mygo doctor`: a directory holding that library for this
  architecture and the browser process `msedgewebview2.exe` at its root (the
  library alone is the Edge browser's, whose environments fail with
  `ERROR_NOT_SUPPORTED`), and EdgeUpdate's record of a runtime outlives its
  files. The first window that shows a web page starts
  the environment (`startEnvironment`), and fails without a runtime: windows
  that show native UI need none, so an app whose windows all do runs
  without WebView2. The environment and each controller are created
  asynchronously: window methods that need the webview wait in `pending`.
  A creation that fails is tried again, three times in all, a second
  then two apart, as Microsoft advises unless it failed with
  `ERROR_INVALID_STATE`: under load, WebView2 fails some with `ERROR_BUSY`
  or `CO_E_SERVER_EXEC_FAILURE`. The web views of a window of native UI
  share one timer, their surface's. It asks again for those whose creation
  failed, but not for one WebView2 has not answered about yet
  (`window.creating`), such as a web view made after the failure, which
  would get a second controller. When the webview never comes, the calls
  that report a result (Eval, CapturePage, PrintToPDF) get the reason, as
  later ones do: the window closed, or WebView2 could not create it.
  User data lives in `%LOCALAPPDATA%\<name>\WebView2`. The direct path applies
  `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS` and `WEBVIEW2_USER_DATA_FOLDER` as
  the loader does; it does not read the channel variables or policy keys.
- **WebView2's browser process.** The web views of an environment share it,
  and when it crashes or is killed (`ProcessFailed`,
  `BROWSER_PROCESS_EXITED`) all are closed for good: every call of one
  fails with `ERROR_INVALID_STATE`, and the host is to make another.
  `browserExited` lets go of the closed one and reports `browser-exited`,
  and the next navigation the app asks for, or `Reload`, makes a new one
  (`navigate`), which `setUp` sets up from what the window keeps, so what a
  window method sets has to be kept there too. One that has shown no page
  yet is made again by itself.
- **Without WebView2 (`mygo_nowebview`).** What creates the environment
  (`startEnvironment`, `createEnvironment`, the loader and the runtime's
  lookup, `WebViewAvailable`) is in `webview2_env.go`, the only file
  that imports `internal/webview2`. The tag `mygo_nowebview` builds
  `webview2_env_off.go` instead: `startEnvironment` returns
  `errBuiltWithoutWebView`, so `NewWindow` of a page fails (and
  `mygo.NewWindow` panics with it), as do `NewWebView` and the cookie
  calls, and `WebViewAvailable` is false. Every call of `createWebView`
  is behind the constant `webViewBuilt`, false there, so the compiler
  drops it, and the linker the code that creates and drives web views
  (some 500 KB of `examples/counter-native`) and the strings antivirus
  heuristics flag (`WebView2Loader.dll`, `msedgewebview2.exe`,
  `CreateCoreWebView2EnvironmentWithOptions`, `WEBVIEW2_USER_DATA_FOLDER`).
  A new path to a web view goes behind `webViewBuilt` too. For native-UI-only
  apps, which pass it in `GOFLAGS` (`mygo build` adds those tags to its
  own); CI vets the backend with it.
- **Custom schemes** load from `http://<scheme>.localhost/`, and their
  other hosts from `http://<host>.<scheme>.localhost/` (`internal/schemehost`:
  hosts of DNS labels, lower-cased, without a port), which WebView2
  lets the app answer through `WebResourceRequested`. Its filters are
  added with `ICoreWebView2_22`'s
  `AddWebResourceRequestedFilterWithRequestSourceKinds` for documents
  (iframes of every origin, and their dedicated workers), or, on runtimes
  without it, `AddWebResourceRequestedFilter`, which reaches only the
  main frame and its same-origin iframes. Service and shared workers are
  left out: their requests reach every web view of the profile that
  filters them. Chromium treats
  `*.localhost` as a secure origin, and unlike `https`, `http` blocks no
  mixed content, so pages reach `ws://` and `http://` URLs as with the
  custom schemes of the other backends. The backend maps URLs both ways, so
  the core only sees `<scheme>://<host>/`.
  See "Custom protocols" for how responses reach WebView2. `LoadHTML`
  with a base URL serves the document from that URL the same way.
- **Eval** goes through the DevTools protocol (`Runtime.evaluate` with
  `awaitPromise`), which reports syntax errors and ignores the page's CSP.
  A method that fails gives its caller the HRESULT and the protocol's
  answer, whose message Eval's and `PrintToPDF`'s errors carry
  (`devtoolsFailure`, which only they link: the default menus' Paste
  calls the protocol in every app). An evaluation whose document went
  away fails with code -32000, "Inspected target navigated or closed",
  before the next document commits, which the backend reports as
  `platform.ErrNavigated` (see "Eval").
  Edit roles run `document.execCommand` with a user gesture, except Paste:
  `Input.dispatchKeyEvent` carries Chromium's `paste` command on an
  `Unidentified` raw key-down, followed by key-up once it completes. The
  page sees these events without modifiers, avoiding its Ctrl+V handlers,
  and a paste event with the clipboard's formats. The controller gets
  focus first, after the menu closes. Paste and Match Style still inserts
  the clipboard's text with `Input.insertText`.
- Scripts injected at document creation run in every frame, so the
  main-frame-only ones (the bridge) are wrapped in `window === window.top`.
  Iframes get no `chrome.webview` handler.
- **ABI.** On x64, structs over 8 bytes are passed by reference and Go
  mirrors the first integer arguments into the XMM registers, so doubles can
  be passed as bits. On ARM64, 16-byte structs travel in two registers and
  `syscall` cannot pass floats, so zoom falls back to CSS (`abi_*.go`);
  `comCallFloat` calls methods taking a double through purego instead,
  as `put_Expires` of cookies. Go callbacks read only integer registers:
  the two methods of UI Automation that take doubles enter through thunks
  in assembly (`uia_*.s`), which move the doubles' bits to the integer
  registers of their positions, touching only registers a call may
  change, and jump to the callbacks.
- DPI: the process is per-monitor aware (v2); the backend converts sizes
  between pixels and DIPs with the window's or monitor's DPI, and points
  and rectangles of the screen (windows' bounds, the displays, the cursor,
  tray icons) through one space of DIPs in which displays never overlap
  and a point names one display (`dipSpace`, in `dips.go`, which builds
  on every platform for its tests): a display's DIPs start at its
  top-left pixel scaled by the smallest scale of the displays, as Qt
  anchors them at that pixel, and go on in its own scale. The primary
  display's DIPs, and those of displays that all have one scale, are the
  screen's pixels at that scale. A window takes the scale of the display
  it is the most on, whose DPI Windows gives it; it is created on its
  display, at its rectangle, and `place` moves it, keeping its rectangle
  in `WM_DPICHANGED`, whose suggested one would scale the size, already
  in the new display's scale, a second time (#1039). Frameless windows, and
  those with a hidden title bar, drop the caption in `WM_NCCALCSIZE` but
  keep the side and bottom borders, which Windows 10+ draws invisibly
  outside the window, so they still resize. On Windows 11 a hidden title
  bar keeps one pixel of its top, under the window's border, without which
  the maximize button opens no snap layouts while the window is not
  maximized. Windows 10, which has no snap layouts, keeps none: over a
  window that keeps any of its top it draws its whole title bar. A
  resizable window without a caption on Windows 10 gives its left, right
  and bottom borders to the client area too (`sideBorders`): DWM draws a
  line along their inner edge there, in the theme's border color, white
  while it is active, that nothing covers otherwise (#916, #3197, #3528).
  Side edges, like the top edge below, resize it from over the content.
  Windows without borders, that is those that do not resize and every one
  without a caption on Windows 10, extend their frame a pixel into the
  client area (`SetHasShadow`), without which they have no
  shadow. A frameless window without a shadow, borders or a
  `CornerRadius` is a popup (`WS_POPUP`, `drawsAll`): Windows gives every
  overlapped window a caption, whatever its style, and keeps a window
  with one at least as large as the caption and its buttons (136 by 39
  pixels at 100%), which `WM_GETMINMAXINFO` does not lower; DWM does not
  round such a panel either, whose rounded corners come with a border and
  a shadow. A shadow or borders given later (`SetHasShadow`,
  `SetResizable`) bring the caption back (`fitStyle`). The build comes
  from `RtlGetVersion`, which no manifest changes.
- The top edge of a window without a caption (`topedge.go`), which
  `WM_NCCALCSIZE` gives to the client area, where the webview's or the
  surface's window answers `HTCLIENT`, is a child window above them: a
  layered window without a bitmap (`WS_EX_NOREDIRECTIONBITMAP`), as tall
  as the sizing frame, that answers `HTTOP`, and `HTTOPLEFT` and
  `HTTOPRIGHT` near the corners it reaches, and sends the window's presses
  on, so it resizes; Windows Terminal's caption works the same way. Below
  it, `--app-region: drag` still moves the window. It spans a frameless
  window and stops at a hidden title bar's buttons, and hides while the
  window is maximized, in full screen or not resizable. On Windows 10 side
  edges, windows of the same kind as wide as the borders were
  (`frameInset`), go along the left, the right (below the buttons) and
  the bottom, and answer `HTLEFT`, `HTRIGHT`, `HTBOTTOM` and the corners
  near their ends: a message of the window could not answer for the
  webview's window, which belongs to WebView2's process.
- A hidden title bar (`titlebar.go`) gets its controls from a child window
  above the webview's, beside the top edge. The buttons are a layered
  window (`UpdateLayeredWindow`, premultiplied BGRA): Segoe Fluent Icons
  glyphs (Segoe MDL2 Assets on Windows 10) drawn white on black with GDI
  give their coverage, over backplates of Chromium's alphas. It answers
  `WM_NCHITTEST` with `HTMINBUTTON`, `HTMAXBUTTON` and `HTCLOSE`, passes
  `WM_NCMOUSEMOVE` to `DefWindowProc`, which opens Windows 11's snap
  layouts over maximize, and runs the buttons itself from the non-client
  button messages, sending the window `WM_SYSCOMMAND`. The webview's
  window is created later, so the controls and the top edge go back to the
  top of the z-order when it appears. A window without a caption has no
  room for its menu bar: Alt and F10 open a popup holding the bar's own
  submenus.
- **Menus** are Win32's (`menu.go`). Popup menus follow the appearance
  through uxtheme's preferred app mode (ordinal 135); the menu bar follows
  nothing, so the window draws it, and covers the light line below it when
  dark, from the UAH messages menus send their window (`darkmenu.go`).
  Windows 11 still draws Win32 menus as Windows 10 did, so there MyGo draws
  the items in the style of its own menus (WinUI's `MenuFlyout`, File
  Explorer's), in either appearance (`menudraw.go`): popup items are
  owner-drawn (`MFT_OWNERDRAW`, measured and drawn in `WM_MEASUREITEM` and
  `WM_DRAWITEM` of the window the menu shows for, or of the application
  window for trays), each into a bitmap with its highlight's rounded
  corners antialiased, then copied, and excluded from the DC after, which
  keeps Windows from drawing the submenus' arrows over the chevrons;
  `WM_INITMENUPOPUP` gives the menu the background of the items. Windows
  widens every owner-drawn item past the width it asks for, by as much as
  it doesn't tell (not `SM_CXMENUCHECK`, #922): items ask for all they need
  until one draws, whose width less the widest asked for in its menu is
  that widening at the DPI, and for that much less after. Labels are
  measured by their advance and drawn unclipped (`DT_NOCLIP`), into the
  item's padding where their ink reaches past it (Microsoft YaHei UI,
  Chinese Windows' menu font, by a pixel, #1028). The items
  keep their strings, which mnemonics, screen readers and the tests read.
  A menu with owner-drawn items loses Windows 11's frame, its window square
  under its class's drop shadow (`CS_DROPSHADOW`) along two sides: while
  menus show (`WM_ENTERMENULOOP` to `WM_EXITMENULOOP`, and around
  `TrackPopupMenuEx`, which creates its window before), a `WH_CALLWNDPROC`
  hook of the main thread rounds the windows of class `#32768` in their
  `WM_CREATE` (`DWMWCP_ROUND`, WinUI's 8 pixels), gives them one outline
  (`DWMWA_BORDER_COLOR`: a pixel of WinUI's `SurfaceStrokeColorFlyout`
  over the menu's background, `#00000019` in the light appearance and
  `#FFFFFF19` in the dark, a color of its own rather than the accent) and
  takes the shadow off the class, for DWM's around the window. It also
  subclasses them: on Windows 11 22H2 with transparency effects on, no
  contrast theme, energy saver off, outside remote sessions and with a
  GPU (`glassConditions`: DWM draws no material when the first DXGI
  adapter is Microsoft's Basic Render Driver or a software one, unless
  its `ForceEffectMode` policy is 2), a window that says (`MN_GETHMENU`, before it shows
  or paints) that it shows a menu MyGo draws gets Acrylic
  (`DWMSBT_TRANSIENTWINDOW`, in the appearance through
  `DWMWA_USE_IMMERSIVE_DARK_MODE`) with the frame extended over all of
  it, and is framed active (`WM_NCACTIVATE` to `DefWindowProc` as active
  with an lParam of -1, again once shown and whatever it is told after,
  as Firefox's popups with Acrylic are): DWM draws a system backdrop as a
  flat grey in a window it frames inactive, as a menu's window, never
  activated, otherwise is. Its background brush turns black, which DWM
  shows as transparent, its border too (`WM_NCPAINT`, and `WM_PRINT` for
  animations), and its items wear the veil of WinUI's Acrylic tint over
  the material: the fallback color at the opacity of its luminosity layer
  (`acrylicLuminosity`, 85% in either appearance), so that a menu is as
  light as the shell's flyouts over a dark desktop, the material showing
  a seventh of the way through, and the highlights and separators are
  WinUI's translucent fills over it, their rounded corners leaving DWM's
  window to show. The labels, the shortcuts and the icons go over the
  veil's own color, opaque, and once: what shows is the text as GDI draws
  it on the color the shell's menus draw theirs on, its ClearType
  blending with it, rather than the grayscale antialiasing of text drawn
  over black and over white for unblend to tell its alpha, and the pixels
  GDI leaves no alpha to take the item's. A window that shows another
  menu, as Windows' window menu, stays as it is, and so do its items.
  Elsewhere a menu MyGo draws has WinUI's solid background, the fallback
  of its Acrylic (`#F9F9F9`, dark `#2C2C2C`), its window's own border
  painted in it, for that one outline to be the menu's only border. Tray
  menus open on Windows 11 as the system's do, centered on the icon 12
  DIPs from the taskbar (`ABM_GETTASKBARPOS`, aligned by
  `TrackPopupMenuEx` and kept off the taskbar by its `rcExclude`), and at
  the pointer on Windows 10 or for an icon not on the taskbar.
  The bar grows from `WM_UAHMEASUREMENUITEM` and its items get inset
  backplates with rounded corners. A contrast theme keeps the system's
  colors: the bar is Windows' again, the popup items take the system's.
  Windows 10 keeps its menus.
- **Vibrancy** sets `DWMWA_SYSTEMBACKDROP_TYPE` (Windows 11 22H2) and
  extends the frame over the client area, behind a transparent webview or
  native UI.
  The material shows only in a window created without a redirection
  bitmap (`WS_EX_NOREDIRECTIONBITMAP`, which Windows neither adds nor
  removes later), whose opaque surface would cover it, so `SetVibrancy`
  shows one only in windows created with `Vibrancy`. A transparent window
  of native UI (`Transparent` with `Content`) is created without one too,
  as a flyout is, where DirectComposition is available: what its frames
  leave transparent shows what is behind the window. Such a window shows
  nothing GDI draws: it has no menu bar, like a window without a caption,
  and the buttons of its hidden title bar, layered without a bitmap too,
  show their pixels through DirectComposition (`compositor.go`), on a
  Direct3D 11 device shared with the native window renderers
  (`internal/gpu/d3d11/device`, which links none of the renderer).
  With WARP the compositor has its own device. A device found invalid after a
  failed draw, or whose GPU device signals its removed event
  (`ID3D11Device4::RegisterDeviceRemovedEvent`, waited for by a
  goroutine), is made again, and every window's buttons draw again;
  buttons that could not draw retry on a timer of the application
  window, a second later and longer after each failure in a row. Without
  DirectComposition, a window with a hidden title bar or native UI keeps
  its bitmap: what it draws shows, and the material does not. Native UI
  there draws on the GPU into a swap chain for composition, premultiplied
  by its alpha (`d3d11.NewComposed`), on a DirectComposition device of the
  renderer's own, and its frames drawn in memory show as the window
  controls do. A renderer about to draw takes the surface's window over
  from those (`Surface.Native`): a window has one DirectComposition target
  at most. `ui.Context.Vibrancy` tells the view whether the material shows
  (`platform.MaterialSurface`).
- Message boxes are task dialogs (comctl32 v6, activated from shell32's
  manifest for executables without one); their structs are packed and laid
  out by hand. Notifications are notification-area balloons, which Windows
  10+ shows as toasts.

### Browsers (`internal/web`)

With `GOOS=js GOARCH=wasm`, `backend_js.go` picks `internal/web`, which
shows windows of native UI (`WindowOptions.Surface`) on a page; windows of
web pages, menus, trays, notifications, global shortcuts and file dialogs
report `errUnsupported` or do nothing, as the browser has nothing to stand
for them. Building for browsers adds nothing to desktop builds: the
backend, `load_js.go` and `canvas_js.go` are `js` only, and the contract
gained one field, `SurfaceNative.Canvas`.

- **Size.** What only web pages use would make most of a build for
  browsers, which servers send whole (Cloudflare's static files are at
  most 25 MiB): the root's files for pages leave it out. `ipc.go`,
  `channel.go`, `bridge.go` (what windows say to the bridge: its script,
  messages, `Eval`), `protocol.go` (custom schemes, the frontend's, their
  downloads), `typescript.go`, `updater.go` (and `relaunchNow`),
  `single_instance.go`, `window_state.go` and `random.go` have twins
  (`_js.go`) that keep their API and do nothing, or report that there is
  no page, without the packages they need: net/http, net, crypto,
  encoding/json, internal/tsgen with go/parser, internal/update. Package
  `protocol`'s handlers serve nothing there. `Bind` binds nothing, so nothing calls
  `reflect.Value.Method`, which would make the linker keep every exported
  method of every type in an interface. `internal/platform` takes an
  `http.Header` as its type, `map[string][]string`, so that ui does not
  import net/http either (importing it alone adds 2.3 MB), and
  `gpu.SourceSum`, for shaders compiled ahead of time, is not built for
  browsers, with crypto/sha256. The root's tests and `internal/e2e` are
  for desktops. What stays is mostly the runtime, ui and its packages,
  and the image codecs (`ui.Image`): `website/docs-demo` comes to about
  9.8 MB (2.6 MB with gzip).

- **Threading.** Go's main goroutine, which calls `Run`, is the main
  thread, told by its goroutine ID as `internal/fake` does. JavaScript
  calls Go's functions (`js.FuncOf`) on goroutines of their own, while
  the browser's event loop waits: `Backend.sync` hands the event to the
  main goroutine through `tasks` and waits for it, so that a handler can
  still call `preventDefault`. A callback that a call from Go to
  JavaScript sets off (a `focus()` firing `focus`) runs on the calling
  goroutine, the main one, and so runs at once. `Step`, for nested loops
  (`await`, `PopupMenu`), takes tasks as `Run` does, so the browser's
  events go on meanwhile; a nested loop must not start in a task, whose
  callback holds the browser's event loop, but from `Dispatch`.
- **Windows** are elements of class `mygo-window` filling the element with
  the ID `mygo`, or else the page, each holding a canvas and a textarea.
  The page sets their size; `Bounds` reads the element's. The surface's
  size is the canvas's CSS size (DIPs) and `devicePixelRatio`, which a
  `ResizeObserver` and the window's `resize` watch; its backing store is
  set before each frame to the frame's size, `ceil(width × scale)` as
  package ui computes it. `RequestFrame` asks `requestAnimationFrame`;
  `Occluded` is `document.hidden`, where browsers give no frames, and
  `visibilitychange` brings `SurfaceShown`, or `SurfaceHidden`. A window
  is in full screen while the browser shows its element there, as
  `fullscreenchange` says: nothing else on the page shows then, so the
  menus go in the element.
- **Drawing.** The canvas's WebGL 2 context (`gl.NewContext`: premultiplied
  alpha, no depth, stencil or antialiasing) is current while a frame is
  handled, as the GL renderer expects of a context, and
  `SurfaceNative.Canvas` names it for `ui/gpu_js.go`. WebGL names its
  objects by JavaScript objects and GL by numbers: `load_js.go` numbers
  them (the number also a property of the object, which reads
  `FRAMEBUFFER_BINDING` back) and implements the GL functions `gl.go`
  calls on the current context, copying Go's bytes into one reused
  `Uint8Array` for uploads, which the pixel store's unpacking (tracked
  from `glPixelStorei`) sizes. With `WEBGL_blend_func_extended` the
  shader writes the second color as on desktops; without it (one color
  blended) subpixel glyphs could not draw, which browsers' text never
  has. A lost context is kept (`preventDefault`) and, once restored,
  renumbered (`Context.Renew`), which makes the renderer start over.
  Where the browser has no WebGL 2, the canvas takes a 2D context and
  `PresentPixels` puts the frames drawn in memory into an `ImageData`.
- **Text** (`internal/text/canvas_js.go`) is the browser's: a 2D context
  measures and draws it, so that it finds fonts, falls back and shapes as
  for pages. Canvases give widths, not glyphs: the engine's glyphs are
  grapheme clusters (go-text's segmenter), each ending where the text of
  its word through it ends and starting its own width before, so that the
  word's kerning moves the cluster it applies to; they are drawn alone,
  with the font at the size they were measured at and the canvas scaled
  (at the pixels' size the system's font may take another optical size,
  as SF Pro Display for Text, whose glyphs the advances would not fit),
  their coverage read back (`getImageData` of a `willReadFrequently`
  context) and cropped to the ink. A line of text draws as the browser's
  `fillText` draws it whole, pixel for pixel. Fonts are shaded: a glyph is
  drawn in a gray of its text's shade, as Chrome's text, like AppKit's,
  is bolder the lighter its color (dark text drawn with white glyphs looks
  too bold), Thick in white; emoji take an unshaded twin of their font.
  Runs of scripts whose letters join or reorder (Arabic, the scripts of
  India, Thai, …) are one glyph each, shaped whole. Lines break at
  UAX #14's opportunities, and go-text's bidi package gives runs' levels,
  which the engine reorders (UAX #9's L2). Glyph IDs number the clusters'
  texts. Glyphs blend in turn (`join` false), at quarter-pixel positions,
  as Skia draws them. Chrome picks the optical size of the system font
  inconsistently between pages and canvases, so text of native UI can be
  wider or narrower than a page's in the same font. `RegisterFont` adds
  a `FontFace` with the descriptors of what its file covers
  (`fontface.go` reads them): the ranges of a variable font's `wght` and
  `wdth` axes and its `ital`/`slnt` style, or a static font's OS/2 weight
  and width classes and italic bits, so that a variable font gives every
  weight and the files of one family are faces apart. Faces load in the
  background: once one has, the System lets go of its fonts, glyphs and
  layouts, measured with a fallback, and each window builds and lays out
  a frame anew (`System.WatchFonts`).
- **Input.** Pointer events (captured on press) are the pointer, with
  clicks counted from presses close in time and place, buttons 3 and 4
  the back and forward keys. Those of a pointer that is not the primary
  one (`isPrimary`), as a second finger, are left out, as no second finger
  presses on the desktops; a button going down or up while another is
  held, which comes as a `pointermove` with its `button`, is a
  `PointerDown` or `PointerUp` as on the desktops (`chord`); their
  `pointerType` and `pressure` are the device and the pressure
  (`device`), `timeStamp`, `tiltX`, `tiltY` and `twist` the time and the
  pen's angles (`pointerSample`), and the moves the browser merged into
  one (`getCoalescedEvents`) are a `PointerMove` each. `pointercancel`, the browser taking the pointer, as a touch
  it scrolls the page with, is a `PointerCancel`, not a release. `wheel` events scroll, lines and pages
  turned into DIPs, notches of 120 not `Precise`. The textarea, out of
  sight at the caret (`SetTextInput`), has the keyboard: `keydown` and
  `keyup` are keys, by what they type (`key`) and else by where they are
  (`code`); `beforeinput` brings typed text, which it cancels so that the
  textarea stays empty; composition events are the input method's. A
  composition the content ended as the focus left its input (a text
  input commits it) the browser ends too, which it does only as the
  textarea loses the focus: it loses it a moment, and what the browser
  sends meanwhile is not the content's (`endComposition`). The
  browser keeps its defaults for keys that type, its own keys (F5, F11,
  F12) and those copying and pasting: the content copies on the key and
  the `copy` event that follows carries its text (the backend's
  clipboard) to the system's, while the clipboard's text comes with
  `paste`, which then sends the paste command. On a Mac, Command is
  `ModCtrl` and Control `ModSuper`, as package ui takes browsers for
  another system than macOS.
- **Files dropped** (`files.go`): `dragover` on the canvas, with files,
  is `FileDragOver`, whose answer is the `dropEffect`, and the browser's
  default (opening the file, leaving the app) is always prevented; a
  `drop` reads the files' bytes (`arrayBuffer`, settled together; folders
  have none) before `FileDrop` gives their paths, `/mygo-drop/<n>/<name>`.
  Go's syscall package calls the `fs` object of `wasm_exec.js`, whose
  functions fail in browsers: the backend wraps `open`, `read`, `fstat`,
  `close`, `stat`, `lstat` and `readdir` to answer for those paths,
  synchronously, as an app reads a drop in its handler, while the browser
  waits on the callback that sent the drop, and passes other paths on.
- **Context menus** (`PopupMenu`) are HTML, styled as macOS's, in a nested
  loop until an item is chosen, a press lands elsewhere, Escape is pressed
  or the page loses focus; the choice goes to `MenuItemClicked`.
- **Themes**: `IsDark` and `Preferences` read `matchMedia`, whose changes
  call `ThemeChanged`; the root's `data-mygo-theme` (watched by a
  `MutationObserver`) chooses the appearance over the media's. `ShowMessageBox` uses `alert` and `confirm`.
- **State restoration** (`state.go`): `Backend` implements `restore.go`'s
  optional `stateBackend` interface (`ReadState`, `WriteState`,
  `WatchState`) and `StartedHidden`. `App.OnSaveState` registers
  `visibilitychange`, `pagehide` and `pageshow` listeners once ready: hiding
  or unloading saves base64-encoded bytes to `sessionStorage` under
  `"mygo:state"`, and returning to sight forgets them so a crash while
  visible does not revive stale state. `App.RestoredState` reads and clears
  the entry on start (leaving it until shown when the tab opened hidden).
  Storage errors (blocked storage, quota exceeded) are ignored; apps that do
  not call `KeepState`, `OnSaveState` or `RestoredState` link none of it.
- **History** (`ui/router_js.go`): the first `ui.Router` a window (not a
  `Tester`) shows that allows it (`HistoryMode` other than `HistoryMemory`)
  claims the tab's history through `getBrowserHistory` (nil elsewhere). Its
  location goes in the fragment by default, or in the path under `BasePath`
  and the query with `HistoryPath`, and its entry number (`Router.base + at`, `base`
  counting the entries dropped past `maxHistory`) in `history.state`:
  `Push` is `pushState`, `Replace` `replaceState`, `Go` `history.go`.
  The router moves at once and `sync` has the tab follow: it writes the
  entries the tab lacks (`routeEntry.inTab`) and goes to the one shown,
  waiting for the `popstate` of each `history.go`, as browsers go through
  their history later. WebKit throws at more than 100 changes of the history
  in 10 seconds, so past 60 at once the tab follows every 750 ms, to where
  the router is by then (`mayWrite`). In browsers `maxHistory` is 50, as many as they keep, and
  the router drops the entries they forgot (`forget`), counted with the
  Navigation API where there is one: Chrome keeps a page from before the app
  and forgets the app's own that the user did nothing at. So what `Router.BeforeNavigate` refuses or
  redirects after the browser moved needs nothing of its own. A `popstate` of the
  browser's own buttons goes to the entry of its number; one just before
  the router's first or after its last, as after a reload (which takes
  the number of the browser's entry for the router's), becomes the
  router's; a fragment typed in, without a state, is pushed. While an
  overlay that Escape closes (a sheet, dialog, popover or menu, not a
  no-input tooltip) is open above the router, a browser Back closes it
  and `sync` returns the browser to the current entry instead of
  navigating the page under it, and a modal layer holds both Back and
  Forward from changing the page.

### Phones (`internal/mobile`)

With `GOOS=ios` or `GOOS=android`, `backend_mobile.go` picks
`internal/mobile`, one backend for both: Go and the system meet in a host
written in the system's language, Swift with UIKit on iOS
(`internal/mobile/ios`), Kotlin with Android's views on Android
(`internal/mobile/android`), which owns the process's UI thread and does
what only it does well: the views, the web view and its delegates, the
keyboard, accessibility, the system's dialogs and Swift-only or Java-only
APIs. Phones' build modes need cgo to link (`c-archive` linked into the
Swift host by swiftc, `c-shared` loaded by the Kotlin one), the only cgo of
MyGo, in `glue_ios.go` and `glue_android.go` (with `jni_android.c`, which
keeps the `JavaVM*` and a global reference to the application's `Context`
that `mygo.JavaVM` and `mygo.AndroidContext` hand to apps' C, and
`sigsys_android.c`, whose SIGSYS handler answers `ENOSYS` to the pidfd
calls Android's seccomp forbids before Android 12, which Go's `os`
tries as it first starts a process: a shared library's runtime leaves
SIGSYS to the host, whose handler kills the app, and other SIGSYS still
go to it); the rest of the backend builds anywhere, and its tests run
on desktops with a fake host. Desktop files of `darwin` and `linux`
exclude `ios` and `android`, which their constraints otherwise include.

- **Threads.** Go runs on a thread of its own, the core's main thread:
  the host's `mygo_start` (once the app launched) runs the app's `main`
  there, found with `go:linkname` as the build modes compile but don't run
  it, and `App.Run` loops over the host's events, as the browser backend
  does. Go's calls of the host run on the UI thread (`transport`): queued,
  then drained when the host runs `mygo_drain` (Go asks with `post`: a
  `DispatchQueue.main` block on iOS, a pipe the main `ALooper` watches on
  Android, so that no thread of Go's attaches to the JVM), or at once while
  the UI thread waits for Go's answer to an event it sent: a handler of
  `WillNavigate` may call the host. Neither side ever waits for the other
  without serving it, and `Step` waits for events without the UI thread,
  which goes on.
- **Messages** (`internal/mobile/wire`) are numbered and binary, their
  fields in the order of `gen/spec.go`, from which `go generate` writes
  the Go side and the Swift and Kotlin ones (`Wire.swift`, `Wire.kt`): a
  `HostCalls` protocol the hosts implement and the encoders of events. A
  call without a reply is not waited for, so most cost Go a queue append;
  answers that come later (a dialog's, `CallAsync`'s) are events carrying
  the request's number. `SecretResult`, the answer to a read of a secret
  that asked the user (`SecretGet` answered `Pending`), is handed to the
  goroutine waiting for it where it arrives (`deliver`), not on the main
  thread: `Secrets` work before `Run` and off it, and the main thread may be
  the one waiting. iOS reads such a secret off the UI thread, as
  `SecItemCopyMatching` blocks while the user answers; Android with
  `BiometricPrompt` and the key's cipher.
- **Windows** fill the screen, the one shown last in front. Their size is
  the root view's, and the insets of what covers it (the system's bars,
  the cutout, the keyboard) come with it (`Resized`): native UI lays out
  inside them (`platform.InsetSurface`, `ui`'s `setInsets`, the scroll
  containers ending at the bottom going on under the inset there:
  `extendUnderBottom`; views read them with `Context.SafeArea`), pages inside
  the bars on Android and as WKWebView insets them on iOS. On Android a web
  view in native UI, which the content keeps clear of the bars or scrolls out
  of the window, only keeps above the keyboard.
- **Pages.** WKWebView takes the app's schemes as `WKURLSchemeHandler`s
  and the bridge's messages through `messageHandlers.mygo`, as on macOS.
  Android's WebView loads no custom scheme: as WebView2, it is served the
  app's at `https://<scheme>.localhost` (`schemehost.WebURLOf`, mapped back
  for the core), answered from `shouldInterceptRequest` with a stream Go
  writes. Android gives that no request's body, so a document-start script
  (`Schemes.bodyScript`), only in the app's own pages, puts the bodies of
  `fetch` and XHR to those hosts aside through the host and tags their
  requests with `X-MyGo-Body`, which the host looks them up by, waiting for
  a body that comes after its request; a form's post still comes without
  one. Other sites keep the browser's own `fetch` and XHR: Google's
  sign-in refuses a page where they were replaced (#4091). The bridge
  posts to `mygoAndroid`, in every page, a web message listener of
  androidx.webkit that tells the frame and origin of each message (see
  "Trust"), or, on WebViews without one, a JavaScript interface; Eval's
  results and the bodies go through it too, after a NUL (`Posted`).
  Document-start scripts come from androidx.webkit. Android starts a
  page as it commits it (`onPageStarted`), when the core takes its URL to
  trust it, before its scripts run. Embedded web views with
  `ScrollToContainer` disable their own vertical scroll and forward
  single-finger vertical drags and pointer scroll wheels to their host
  `SurfaceWindow`, leaving taps, long-press selection, horizontal drags
  and multi-touch pinches to the page.
- **Navigation** (`navigation.go`, `platform.NavigationBackend`, which
  only phones implement: desktops show the windows as windows). `Tabs`
  are UIKit's `UITabBarController` and Material's
  `BottomNavigationView`, a stack in each tab; `Window.Push` puts a window
  on its stack, a `UINavigationController` on iOS and a page with a
  `MaterialToolbar` on Android, and the user's back (the bar's button,
  iOS's edge swipe, Android's back) pops it, which the host reports
  (`Popped`) and the core takes as a close. `mygo.PresentSheet` presents a
  window modally as a native sheet (`UISheetPresentationController` on iOS,
  Material's `BottomSheetDialog` on Android, wrapped in its own stack so
  `Push` and `Router.SystemStack` work inside sheets too), with detents
  (`SetSheetDetent`, `SheetDetent`), `DismissSheet` / `SheetDismissed`, and
  scroll-to-sheet handoff for native UI via `ScrollsAt`
  (`platform.SurfaceScrollsAt`, answered by `ui/touch.go`'s `takesVerticalDrag`).
  A `ui.Router` with
  `SystemStack` shows its history as a window's stack
  (`platform.StackSurface`, `ui/router_stack.go`): as the router moves,
  before the frame that shows the new page presents, the core sends the
  stack (`SetStack`, waited for), and `StackShown` once it presented. iOS gives each page past the first a `RouteController`, moves
  the window's one surface into the screen shown, leaving a snapshot of
  the page going (`snapshotView`) in the screen it leaves, and flushes
  the transaction before answering, as Metal's frames show without
  waiting for UIKit's commit. A screen the user pops (`StackPopped`)
  takes the router back; the surface hides under the snapshot until the
  core presented the page there (`StackShown`). A screen with `PreventPop` (`Route.PreventPop`)
  has a `backAction`, which reports `StackPopAttempt`, and no swipe back;
  `StackController` refuses the pops of the menu the back button shows when
  held, which UIKit makes past that action. Elsewhere the router asks the
  page itself (`Router.userBack`). The router shows each
  page at once there, the system moving the screens; on Android the
  toolbar alone follows the stack and the router slides the pages. Each
  screen of native UI on iOS holds an empty scroll view over the surface
  (`ScreenController.titles`, clear, taking no touches), which UIKit takes
  for the page's content (`setContentScrollView`): iOS 26 draws a large
  title in it, and moves it with the page under the one a finger takes
  back, beneath it, as for a table; without one, it shows the title at
  once over that page. The surface's top inset is the scroll view's
  (`adjustedContentInset`), which counts the large title. Each window's insets come
  from where layout put it (Android: its position in the root, ignoring
  the translation of a page sliding in), so a window under a toolbar has
  no top inset and one above the tab bar no bottom one. iOS 26's bars
  float over the content: a scroll container flush with the root's padded
  bottom goes on under the bottom inset with as much more to scroll
  (`extendUnderBottom`), so lists pass under the tab bar's glass. Android
  colors its bars with the window's background (`SetBackground`), which
  a `SurfaceView` can't take itself, as it would hide the frames.
- **Native UI.** iOS draws with the Metal renderer and Core Text, through
  purego as on macOS, on Go's thread: frames present through the command
  buffer (no transaction to present with, which needs a run loop) and Core
  Animation's transactions are flushed (`flushTransactions`); the renderer
  adds its CAMetalLayer to the view's layer, sizes it each frame, and uses
  shared storage, as iOS has no managed textures. Core Text's system font
  takes its weight from its descriptor, as there is no NSFont, and smooths
  nothing. Android draws with the GL renderer, OpenGL ES 3 in an EGL context
  of its own (`gl.NewWindow`) on the surface's ANativeWindow; the host
  waits for Go to let go of it before Android does (`SurfaceDestroyed`).
  The context outlives the surface: as the app goes to the background and
  the SurfaceView's surface goes, `SurfaceRenew` has the content keep its
  renderer (`ui.renewableRenderer`), which destroys only its EGL surface
  (`gl.Window.Detach`), keeping the context with its programs, atlases and
  textures; the first frame on the next ANativeWindow makes an EGL surface
  for it with the saved configuration and makes the same context current
  (`Attach`), and draws whole, in milliseconds. By default, later frames
  draw whole, or not at all when the scene is the last one's
  (`gl.Renderer.Unchanged`), because some Android drivers (such as Adreno
  730, #4426) advertise `EGL_SWAP_BEHAVIOR_PRESERVED_BIT` and report
  `EGL_BUFFER_PRESERVED` without keeping the buffer across swaps. Where
  `MYGO_PARTIAL=1` opts in and EGL keeps the surface's buffer across a
  swap (`gl.Window.Preserved`, `gl.Renderer.Partial`), frames draw only
  what changed. Making the context and
  compiling the shaders again took a second or more, past the second
  Android's `SurfaceSyncGroup` waits for the window's first draw, which
  showed black as the app came back (#2055). A renderer that cannot
  attach is released and made anew; the one kept goes with the window
  and with `SurfaceLowMemory`, so a backgrounded app keeps its GL objects
  until the system is short of memory.
  On 32-bit ARM, Android's libraries take floats in core registers
  (softfp) while Go builds hard float (`GOARM=7`) and purego passes them
  in VFP registers, so the GL functions taking floats are registered
  again with integers and passed the floats' bits (`softFloatArgs`).
  Android's text is Minikin's and Skia's, through the host's `Paint`
  (`internal/text/paint_android.go`): an engine sharing the browsers'
  layout of grapheme clusters (`clusters.go`), whose words the host
  measures (`getTextRunAdvances`) and whose clusters it draws. These calls go
  straight to the host on the caller's thread (`callHere`, which joins the
  JVM), a screen of new text being hundreds of them. Frames come
  at the display's refreshes (CADisplayLink, Choreographer) when asked,
  paced (`platform.PacedSurface`): on iOS, one that comes while the Metal
  renderer fetches a drawable draws once it has it (`FrameNow`), rather
  than Go's main thread waiting for it, and the fingers with it. On
  Android, a frame asked for crosses to the UI thread before Choreographer
  asks for the next refresh: while the view animates, each frame asks for
  the next as soon as it knows it moves (`platform.FrameAheadSurface`,
  `engine.frameAhead`): as it starts for a fling or a glide, as a drawing
  calls `Painter.AnimationFrame`, once it laid out and painted for what
  else it started moving, and before it presents; once a frame, never once
  presented, so a frame taking most of a refresh does not halve the rate
  (#2131); the surface's `pending` and the host's
  `framePending` coalesce the request the frame's end makes. The host asks
  the display for its fastest mode (`Surface.setFrameRate`, always rather
  than only where seamless from Android 12), tells Go the active mode's rate
  as it changes, and has the window's first draw with a new surface wait
  for Go's first frame on it (`surfaceRedrawNeededAsync`; Go tells it with
  `FirstFrame`, again after each `SurfaceRenew`), as the splash does, for
  4 seconds at most.
- **Input.** The hosts send each sample the system merged into a move as a
  `Touch` of its own, with its time and a pen's angles, which they turn into
  Pointer Events' (`penAngles`, `stylusTilt`). A finger is the pointer while it touches (`SurfaceEvent.Touch`,
  the first one; two pinch), and `ui` pans what scrolls under one that
  moves and flings it on (`ui/touch.go`, reached only where touches come:
  `touch_mobile.go`, or a Tester touching). A finger on what scrolls
  presses only after `pressDelay` (Android's tap timeout, as UIKit's
  scroll views delay their content's touches) or as it lifts sooner, so a
  drag that starts at once presses nothing; an editor that scrolls itself
  only as it lifts, for a finger that rests first not to move its caret or
  show the keyboard. Android's back goes first to
  the stack in front, then to the content as Escape and `KeyBack`, which
  `ui` reports taken when a shortcut claims it (a Router only while it
  can go back); untaken, the app goes to the background. `ui` tells the
  surface whether it takes back (`SetBackAvailable`), for Android's predictive
  back, which `ui.Router` follows (`ui/router_swipe.go`, with iOS's edge swipe).
  A finger locks to an axis and a container, overscrolls and long-presses
  (`ui/touch.go`); all of it hangs on hooks `enableTouch` sets, for desktops not
  to link it. The hosts take the keyboard with `UITextInput` and an
  `InputConnection`, which edit the input's `TextInputClient` by UTF-16 ranges:
  they keep a copy of the text around the selection, and each edit's event
  waits for the state after it (`internal/mobile/textinput.go`), as keyboards
  read on at once; the content's own changes come with `SetTextInput`, checked
  after each frame. Selection handles draw in `ui` (`ui/touch_text.go`), the
  edit menu and the magnifier are the system's. VoiceOver and TalkBack ask for
  the accessibility tree when they read the window (`AccessibilityTree`), which
  turns on the content's (`AccessibilityOn`). VoiceOver's elements stay as the
  tree changes, for it to keep its place, and it scrolls by a page with
  `AccessScrollDown` and the like.
- **Views in native UI.** A web view or a plugin's view is a window whose
  `Parent` is the surface's, under it in the host, in a view that clips it
  (`PlaceViews`), showing through the frames' holes (`scene.OpHole`) as on
  desktops. iOS gives the holder a `-1` z position, under the renderer's layer;
  Android's `SurfaceView` goes over the window (`setZOrderOnTop`, made again the
  first time, off the call that asked: the surface going waits for Go, which
  waits for the call). Android pauses a web view the content doesn't show
  (`WebView.onPause`) and resumes it when it shows again: under a clip that is
  gone its own visibility stays visible, the only one Chromium reads, so its
  page would stay visible and go on drawing frames, on the renderer thread an
  app's web views share. A paused page's scripts still run, with a hidden
  page's timers, and its sound plays on. A page with `ThrottlingOff` isn't
  paused. The hosts route fingers by the placements' boxes themselves,
  without asking Go.
- **The background.** `Background` is waited for: on iOS the GPU is off limits
  once `sceneDidEnterBackground` returns, and iOS ends what uses it. `frame`
  draws nothing in the background, and asks again on the way back.
- **Plugins' native code.** `mygo-plugin.json`'s `mobile` names Swift and Kotlin,
  which `cmd/mygo/mobile_plugins.go` copies into the host's sources with a
  generated `PluginRegistry`, and which `PluginCall` and `PluginEvent` reach
  (`Plugins.swift`, `Plugins.kt`, `native.go`), with JSON. Their frameworks,
  Info.plist keys, permissions and Gradle dependencies join the app's.
- **Notifications' actions** go with `Notify`, a column of each field. iOS
  registers a `UNNotificationCategory` for each set, named for the same hash
  as on macOS (`mygo.actions.<hash>`), merged with the app's other
  categories, before it adds the notification; its delegate reports an
  `actionIdentifier` other than the default and dismiss ones as the action.
  Android adds a `Notification.Action` for each, whose `PendingIntent` has a
  request code of its own for each (ID, action): a foreground one opens the
  Activity with the action in the Intent (`mygo.notification.action`), a
  background one is a broadcast to `NotificationActionReceiver`, not
  exported, which starts Go without the Activity (`startHeadless`), as the
  background plugin's worker does. Both hosts remove the notification, which
  Android leaves after an action, and hold the completion handler (iOS) or
  `goAsync` broadcast (Android) until Go replies with `NotificationActionDone`
  after the listeners ran (so any `Power.KeepRunning` call reaches the UI
  thread first).
- **Files** are watched with inotify on Android (`internal/inotify`, as
  on desktop Linux) and kqueue on iOS (`internal/kqueue`; see "Watching
  files").
- **Website data** (`sitedata.go`, the host's `WebsiteData.swift` and
  `SiteData.kt`): the calls carry a store's number, 0 for the default one,
  and `SiteDataDone` answers them. iOS keeps a `WKWebsiteDataStore` per
  session (`dataStoreForIdentifier:`, `nonPersistent()`), set on its web
  views' configuration, and does as macOS: every cookie of the
  `WKHTTPCookieStore`, matched with the URL in Go, `Set` through
  Foundation's parser of a Set-Cookie header, `Clear` and
  `ClearBrowsingData` with `removeData(ofTypes:)`. Android's
  `CookieManager` is the process's one store, so `NewDataStore` is
  unsupported there; it lists the cookies of a URL alone, with their
  attributes (`CookieManagerCompat.getCookieInfo`), `Set` and `Delete`
  (an expired cookie of the same key) go through `setCookie` of a
  Set-Cookie line Go writes, and `Clear` is `removeAllCookies`. Go reads
  every listing as Set-Cookie lines (`parseCookieLine`), which the iOS
  host writes as Chromium's are.
- **Packaging** is the CLI's (`cmd/mygo/ios.go`, `android.go`): for iOS,
  swiftc compiles the embedded host and links it with the Go archive,
  actool compiles the icon, and the bundle gets the build keys App Store
  validation checks, a privacy manifest of the APIs the binary uses and the
  provisioning profile that fits; for Android, the embedded Gradle project
  goes into `.mygo/android` and builds with the app's libraries, manifest,
  icons and resources (copied out of the APK's assets on first launch, as
  `PathResources`). `mygo dev` installs and relaunches builds with simctl
  and adb, the environment of a launch passed as simctl's `SIMCTL_CHILD_`
  variables or an extra of Android's intent (which Go reads again as it
  starts, having copied the environment as its library loaded).

## IPC

### The page runtime (`packages/bridge` → `internal/bridge/bridge.js`)

`packages/bridge/src/bridge.ts` is bundled by Bun into an IIFE
and committed, so building an app never needs Bun. The core wraps it with the
window's configuration (`bridge.Script`) and every backend injects it at
document start into the main frame. It installs:

- The runtime at `window.mygo` by default, or the property named by
  `PageOptions.RuntimeName`, with `call(method, ...args)`, `callWith(method, args, options)`,
  `on(event, fn)`, `once`, the
  `window` controls (`minimize`, `toggleMaximize`, `isFullScreen`,
  `setSize`, `center`, …), `platform`,
  `windowId`, `version`. Frozen, so pages cannot tamper with it.
- `window.__mygo.receive(messages)`, used by Go to deliver messages.
- dom-ready notification and `--app-region: drag` handling for frameless
  windows (the mousedown is reported, the backend starts a window drag
  from the recorded mouse event while the button is down).
- The `--mygo-titlebar-*` CSS variables of a window with a hidden title
  bar, in a constructed style sheet (a `<style>` element where engines
  lack them), from the `mygo:title-bar` event: the room its controls take
  (`Window.TitleBar` of the backend, in CSS pixels). Each backend delivers
  the event at document start, in a script after the bridge, so the first
  page lays out around the controls before it paints; the core sends it
  again when the room changes and once the DOM of any later page is ready.
- File drops (`Window.OnFileDrop`, `onFileDrop` in mygo-runtime). Unlike
  Tauri, whose native drop handler takes drops away from the page (on
  Windows, HTML5 drag and drop needs it turned off), MyGo leaves the page's
  drag and drop alone and reads the paths next to it. A capture listener on
  `drop` posts `{t:"drop", x, y}` when the drop carries files; the core then
  takes the paths the backend recorded just before the page saw the drop:
  `performDragOperation:` of the web view subclass (calling super) on
  macOS, `drag-data-received` then `drag-drop` (before WebKit's own
  handlers) on Linux, and on Windows the File objects the bridge posts with
  `postMessageWithAdditionalObjects` (`ICoreWebView2File.Path`), with
  WebView2's own drop handling left on. Drags that start in the page are
  ignored (`dragstart`/`dragend` tracking), and so are drops the page
  handles; where the page does not handle dragged files, bubbling
  `dragover`/`drop` listeners cancel them, so a drop reaches Go instead of
  the engine replacing the page with the file. WebKitGTK since 2.50.3 hides
  dragged files from pages, which see a `text/uri-list` without
  `text/plain`, so on Linux the bridge takes that for files; a page can make
  such a drag itself, unseen by the bridge in an iframe, so the backend
  reads no paths from the drags of the app's own pages. Paths go to Go
  listeners and, as the `mygo:file-drop` event, to trusted pages only. Event
  names starting with `mygo:` are reserved.

- The page's theme color (`theme-color.ts`, `Page.ThemeColor`): the first
  `<meta name="theme-color">` of the head whose `media` matches and whose
  content is a color, which a canvas's `fillStyle` parses (a color it does
  not serialize as sRGB is drawn and read back), posted as
  `{t:"theme-color", v:"#rrggbbaa"}` (`""` for none) when it changes. A
  `MutationObserver` watches the head, not the body, so pages that change
  their body pay nothing, and `matchMedia` the metas' media, so a change of
  appearance picks another. Before DOMContentLoaded it posts only colors,
  then whatever it found, before dom-ready: the core keeps the previous
  page's color from the commit until then, so pages of the same color
  change nothing, and drops it at the load's end for a page that never
  told one (no bridge, as an image). The same in every engine: WKWebView's
  `themeColor` (macOS 12+) would need KVO, and WebView2 and WebKitGTK have
  none.
- Fitting a window to its content (`fit-content.ts`,
  `FlyoutOptions.FitContent`, `WindowOptions.FitContent`): the bridge
  configuration's `fit` (the limits, in the CSS pixels of the page's zoom,
  which `mygo:fit-content` updates as the zoom changes) adds
  `:where(:root){width:max-content;min-width;max-width;min-height}` to
  MyGo's style sheet, without specificity so that a page's own size for
  `html` wins, with the room of a vertical scrollbar left out of the
  widths while the content is taller than the maximum height. At DOMContentLoaded, before dom-ready, and then from a
  `ResizeObserver` on the root and the window's `resize` events, it posts
  `{t:"content-size", w, h, sw, sh}`, the root's border box and the
  scrollbars' room in CSS pixels, when it changes; `sh` only while the
  content is wider than the root (the body overflows), as at the maximum
  width. The core turns it into DIPs at the page's zoom (a fraction of a
  pixel takes one) and clamps it. The vertical scrollbar's room counts
  only where the content is taller than the window may be (its maximum
  height or the work area): the page shows one for a moment whenever the
  content grows before the window does, and counting it then would undo a
  size the user just gave the window. It resizes a
  flyout where it goes, or a window's content bounds, only in the
  dimension that changed and not while maximized or in full screen,
  within its display's work area; a size equal to the last it took does
  nothing, so a user's resize holds. The same in every engine: WebKit's
  private `-[WKWebView _setSizeToContentAutoSizeMaximumSize:]` is not
  used. A flyout of native UI fits without the bridge: its
  `surface.Conn` gets `FitWidth` (the width's limits and the work area's
  width, from the display the flyout is on) and `ContentSize`, through
  `fitContent.native`, which `NewFlyout` sets so that apps without such a
  flyout link none of the core's side, and
  `ui/fit.go` measures the root as each frame lays out, right after
  `layoutTree`: `contentWidth(root, true)` within those widths, and
  `contentHeight` at that width, the non-committing layout flex columns
  measure their items with, so percentages and `Grow` measure as their
  content, as `height: auto`; absolutely placed elements and the
  inspector take none of it. It tells a size only when it differs from
  the last it told, and the core clamps it as a page's (`fitNative`),
  then resizes and places the flyout after the frame (`postMain`, as the
  backends' resizes may send the surface events at once): the surface's
  `SurfaceResize` brings the frame laid out at the new size. A frame laid
  out at a new size that measures the size told before the last one
  holds, so that a view building its content after `Context.Size` does
  not resize the flyout back and forth. A hidden window draws no frames,
  so `Show` and `ShowInactive` of a hidden flyout first call
  `fitContent.show` (`fitBeforeShow`), which `NewFlyout` sets with
  `native`: where the content waits to draw a frame, `surface.Conn.Fit`
  builds and lays it out at once, as a capture does, and the flyout
  takes the size it measured before the platform shows it; the
  surface's next frame draws it at that size. `Fit` builds nothing
  within the content's frame or before its first, so the view never
  runs within `NewFlyout`.
- Find in page (`find.ts`, `Page.FindInPage`): the bridge walks the
  visible text nodes, marks matches with the CSS Custom Highlight API (a
  constructed style sheet, which a Content Security Policy allows) and
  scrolls to the active one; engines without the API get the active match
  selected instead. Being JavaScript, it works the same in every engine.
- The page's console (`Page.OnConsoleMessage`) is a script of its own,
  `console-script.ts` → `internal/bridge/console.js`, which pages get only
  while their window has listeners: the first makes `hookConsole` put it
  in the window's user scripts, after the preferences' and before the
  preload script (`pageScripts`), and `Eval` it in the page showing, where
  a symbol on `window` keeps it to once per document; the last takes it
  out of the pages loaded next and `Eval`s `bridge.ConsoleMuteScript` in
  the page showing, which mutes its hook (the symbol's value) rather than
  restoring the console, whose methods a page's own wrapper may hold: muted,
  the wrappers only call the console's own, and the script running again
  unmutes it. It wraps `console.log`, `info`, `warn`, `error`, `debug`,
  `trace` and `assert`, named as they are and called with their caller's
  `this`, which still call the console's own, and listens for `error` and
  `unhandledrejection`. It formats the
  arguments as the inspectors do (`console-format.ts`), cuts the text, the
  stack and the URL to share the room of one message (16 KiB, or what an
  untrusted page's `maxUntrustedMessage` leaves after the secret), and
  posts `{t:"console", ...}`, which the core decodes while the window is
  hooked (`consoleHooked`), lone surrogates as U+FFFD. The script and the
  decoder are reached through what the first `OnConsoleMessage` sets
  (`linkConsole`), so apps that don't listen link neither, unless they
  call `Bind`, which keeps every exported method of `*Page`. The same in
  every engine; WKWebView has no API for them.

The transport is `window.webkit.messageHandlers.mygo.postMessage` on both
WebKit platforms and `window.chrome.webview.postMessage` on WebView2, but
for older WebKit on macOS. WebKit before 622 (Safari 26, which older macOS
gets with Safari's updates) turns the body of every script message, and
the value `callAsyncJavaScript` returns, into an Objective-C object with
JavaScriptCore on the main thread. That registers the main thread with the
garbage collector of a VM in the app's process, whose collector scans the
stacks of the threads it knows from threads of its own; when it catches
the main thread running Go code, on a goroutine's stack outside the
thread's, it reads a stack of a negative size and the app dies with
"Trace/BPT trap: 5" (#3131). There the backend's `BridgeFetch` says so,
and the bridge (`ipc.ts`) posts its messages with `fetch` to
`/__mygo/ipc` instead: on the page's own origin when MyGo serves its
scheme, else on `mygo://localhost` (a dev server's page, a loaded
string, a file; pages of secure sites keep the script message handler).
Go takes the request off the scheme handler as bytes (`ipcRequest`), with
no JavaScriptCore in the app's process. One request goes at a time, with
the messages posted meanwhile a line each in the next, so that Go gets
them in order; what the user does that Go acts on before the web view goes
on (a context menu, a drag, a drop, Escape) goes at once. A page being
left posts at once too, with `keepalive`, as WebKit refuses its other
requests; it takes 64 KB of those, and what is over that goes to the
script message handler. A fetch that fails, as when a Content Security
Policy refuses it, sends its messages, and the page's later ones, there
too. The bridge takes the browser's `fetch` before the page's scripts run:
one that a page puts in its place may call Go itself, or send nothing.
On these versions `CallAsyncFunction` has the function throw its result
between two marks of the process's own, and reads it back from the
exception's message, which WebKit hands over as a string.

### The `mygo-runtime` package (`packages/runtime`)

Apps reach the injected runtime through the `mygo-runtime` npm package:
`call`, `on`/`once`, typed `event<T>(name)`, `currentWindow` controls,
`isMyGo`, `isCallError`, `runtime()` (which throws a helpful error outside a
MyGo window) and the public types (`Runtime`, `WindowControls`,
`WindowBounds`, `Platform`), which the bridge shares. It holds no transport of its own: it delegates to
the runtime held by `window.__mygo`, falling back to `window.mygo` for older
bridges. This also lets generated clients work when a page uses a custom
runtime name. The template depends on `^<version>` from npm, released in step
with the Go module.

<!-- repository-only:start -->

Its `dist/` is not committed. Run `bun run build` before using a checkout
with `mygo init --mygo <checkout>` and its `file:` dependency. CI and releases
build the package too.

<!-- repository-only:end -->

### The `mygo-cli` package (`packages/cli`)

The CLI is also published to npm, so that projects pin it in package.json
and run it from their scripts. Like esbuild, each platform's binary is a
package of its own, `@egoist/mygo-cli-<os>-<cpu>` in `packages/cli/npm` (npm
takes unscoped names such as `mygo-cli-win32-x64` for spam), with `os`
and `cpu` fields; `mygo-cli` lists them all as optional dependencies, so
package managers install only the matching one, and its `bin/mygo.js`
resolves that package and replaces itself with the binary
(`process.execve` in Node.js 23.11 and later and in Bun; elsewhere it spawns
the binary, waits and passes its exit status on). `MYGO_CLI_BINARY` points
it at another build.

<!-- repository-only:start -->

In this repository's checkout, platform packages hold no binary, so the
workspace examples build `cmd/mygo` from source.

`bun run --cwd packages/cli binaries [platform...]` cross-compiles the
binaries (ignored by git) and writes the manifests with the version of
`mygo.Version`; `bun scripts/publish.ts` publishes the packages (see
[Releasing](#releasing)). The binary is named `mygo`, like an unrelated npm
package: docs say `bunx mygo-cli`, never `bunx mygo`, outside a project.

<!-- repository-only:end -->

### Wire protocol

Page → Go (a JSON string per message, prefixed with the window's secret; see
Trust):

| message | meaning |
|---|---|
| `{"t":"call","id":N,"k":token,"m":"Service.Method","a":[...]}` | call a bound method; `"cancel":true` says the page may cancel it |
| `{"t":"cancel","id":N,"k":token}` | the page gave the call up: its context is canceled |
| `{"t":"chan-ack","c":N,"k":token,"n":S}` | the page took the values of channel N up to the S-th |
| `{"t":"chan-close","c":N,"k":token}` | the page closed channel N |
| `{"t":"src-push","c":N,"k":token,"p":value}` | a value the page sends to source N of a call |
| `{"t":"src-end","c":N,"k":token}` | the page ended source N: no more values |
| `{"t":"dom-ready"}` | DOMContentLoaded fired, or the page shows again from the web view's cache of pages |
| `{"t":"theme-color","v":"#rrggbbaa"}` | the page's theme color changed; `""` for none |
| `{"t":"content-size","w":W,"h":H,"sw":SW,"sh":SH}` | the size of the content of a window that fits it, and the room of its scrollbars, in CSS pixels |
| `{"t":"drag"}` / `{"t":"dblclick"}` | mousedown / double click on a drag region |
| `{"t":"context-menu","x":X,"y":Y,"l":link,"lt":text,"i":image,"m":media,"s":selection,"e":true}` | the page's `contextmenu` event, not cancelled, at X, Y in CSS pixels: what it opens on, empty parts left out (kept only while `OnContextMenu` has a listener) |
| `{"t":"console","l":level,"v":text,"u":url,"n":line,"c":column,"s":stack}` | the page logged with its console (`l` is `log`, `info`, `warn`, `error` or `debug`), or did not catch an error, empty parts left out (from the console script, which pages run only while `OnConsoleMessage` has a listener) |

Go → page, batched into one `__mygo.receive([...])` evaluation per
main-loop turn. JavaScriptCore runs a script of that shape, `a.b(JSON)`,
with its JSON parser instead of compiling it, which is several times
faster, unless the inspector is enabled (development builds):

| message | meaning |
|---|---|
| `{"t":"reply","id":N,"k":token,"ok":true,"v":value}` | successful call |
| `{"t":"reply","id":N,"k":token,"ok":false,"e":"message"}` | error or panic |
| `{"t":"chan","c":N,"k":token,"p":value}` | a value of channel N; `"a":1` asks for an acknowledgment |
| `{"t":"chan","c":N,"k":token,"end":true}` | Go closed channel N |
| `{"t":"src-ack","c":N,"k":token,"n":S}` | the method took the values of source N up to the S-th |
| `{"t":"src-close","c":N,"k":token}` | the method closed source N: the page's send rejects |
| `{"t":"event","n":"name","p":payload}` | typed event |

`k` is a random per-page token: a reply meant for a page that has since
navigated away can never resolve a promise of the new page.

### Calls

1. `WindowHandler.Message` runs on the main thread. Messages starting with
   `{"t":"call",` are handed to a goroutine (`handleCall`) together with the
   page context and the page's trust decision, captured on the main thread so
   a racing navigation cannot change them. Everything else is decoded on the
   main thread.
2. `handleCall` decodes the envelope with `encoding/json/v2`, looks up the
   method, decodes each argument into the parameter type, calls it and
   encodes the result. The call runs inside the chain `Intercept`
   registered (`middleware.go`), outermost first, after the trust checks
   and the decoding; with no middleware the chain is the call alone. What
   the page sends is decoded with
   `decodeOptions`: half of a surrogate pair, which a JavaScript string
   may hold and JSON.stringify writes as an escape, becomes U+FFFD
   instead of failing the envelope, which would leave the call without a
   reply. Panics are recovered, logged with a stack trace and
   returned as errors. Large values are copied as little as possible: the
   arguments are raw values that share the message (`rawValue`), decoded
   from it in place, and the result is encoded into a part of the reply
   (`message`), which the flush copies into the script once.
3. The reply is queued with `Window.enqueue(msg, false)` and flushed on the
   main thread.

Bound methods may take a `context.Context` first: it carries the calling
window (`CallerWindow`) and is canceled when the page navigates or the window
closes. A call the page may cancel (`"cancel":true`) gets a context of its
own, which the page cancels with `{"t":"cancel"}`: the window keeps the
cancel of every such call by the page's id for it, with the page's token,
so that only the page that made the call may cancel it. `Bind` validates every parameter and result type up front
(`tsgen.Validate`), so unsupported types fail at startup, not at call time.

`Bind` lists a service's methods with `reflect.Type.Method`, and a program
that does that keeps every exported method of every type in an interface,
since the linker cannot tell which it calls: about 2.5 MB of a native UI
app. So only apps that call `Bind` (or `Use` a plugin with a service) link
it. MyGo's own service, `mygo:window` behind `window.mygo.window`, is bound
by `bindFuncs`, from funcs, without it; `go build -ldflags=-dumpdep`
prints `<ReflectMethod>` on what does it. Its title bar's controls are
linked into every app, as the window's first page binds them; those that
place the window (`setSize`, `getBounds`, …) reach more of `Window` and of
the backend, so `BindWindowControls`, which an app calls, binds them into
the same service (`register` lets MyGo's own services be bound in parts).
Each signature shares one closure (`winDo`, `winIs`, …).

JSON options (`jsonOptions` in `ipc.go`) are shared by calls and events:
json/v2 defaults (nil slices encode as `[]`, case-sensitive names),
`time.Duration` as nanoseconds, and U+2028/2029 escaped for JavaScript.

### Events

`NewEvent[T](name)` registers a typed event. `Emit` and `Broadcast` encode
once and enqueue per window. **Events are held until the page reports
dom-ready** (bounded to 1024 per window) and the hold resets on every
navigation, so events sent right after creating a window, or during a
navigation, are delivered once listeners exist. A page the web view kept
as it was left and shows again on Back or Forward (WebKit's back/forward
cache) commits a navigation without running a script again: the bridge
hears its `pageshow` event, and tells its theme color, its size and
dom-ready again, after failing the calls the page had left unanswered,
which Go canceled as it left. Replies are never held:
module scripts may `await` a call at top level, and DOMContentLoaded waits for
them.

### Channels

A `*Channel[T]` parameter (`channel.go`) streams values to the page that
made the call. The page's `Channel` goes into the call's arguments as an
id it chose; `method.call` creates the Go side for that page, registered
in `Window.channels`, and closes it when the method returns, before the
reply is queued, so the page gets the values, the end, then the result.
The page may close it earlier, which cancels the call's context, a context
derived from the page's for calls with channels; so does the page going
away. The page may even close it before the call's goroutine made it
(aborting a request right after starting it): the window remembers such
closes (`closedEarly`, bounded, reset with the page) and the call closes
the channel as soon as it makes it. Values are queued in the window's outbox like replies, so they are
batched and stay in order with them.

Flow control keeps a producer faster than the page from piling up
messages: every half MiB of messages, a value asks for an acknowledgment,
which the page sends once it took that value (handled it, or yielded it to
an iterator), and `Send` waits while more than a MiB is unacknowledged. It
never waits on the main thread, which receives the acknowledgments.

### Sources

A `*Source[T]` parameter (`source.go`) receives values the page sends, the
other direction of a channel. The page's `Source` goes into the call's
arguments as an id it chose, from the same counter as channels;
`method.call` creates the Go side, registered in `Window.sources`, and
closes it when the method returns, before the reply is queued. The page
fills it with `src-push` and ends it with `src-end`, which ends the
sending, not the call: `Recv` returns `io.EOF` once the values are taken,
and the method still returns its result. Values and ends that arrive
before the call's goroutine made its source wait in the window's `sourceStore`
(bounded, reset with the page) and are queued, in order, when it does;
`handleMessage` routes them under the window lock so none slips past the
creation. The page going away cancels the call, which `Recv` reports.

Flow control mirrors the channel's, reversed: the method acknowledges
every half MiB it took (`src-ack`), and the page's `send` waits while more
than a MiB is unacknowledged. Both sides count a value as its JSON text
(the page in UTF-16 units, Go in UTF-8 bytes, never fewer) plus 64 for its
envelope (`sourceEnvelope`), so a window of tiny values holds about 16,000
of them, not half a million. Values are decoded on the call's goroutine,
not the main thread, which only queues their raw bytes.

### Eval

`Page.Eval(code)` uses the webview's native async-function API
(`callAsyncJavaScript` on macOS, `webkit_web_view_call_async_javascript_function`
on Linux), which awaits promises and ignores the page's Content Security
Policy. Android's `evaluateJavascript` takes a script, not a function: the
body is compiled as part of that script, in an async function at its top
level, which the CSP does not govern either (an AsyncFunction made from a
string in the page is eval, which a CSP without `'unsafe-eval'` refuses). A
script that does not compile answers null, the only thing taken as a compile
error there: it reads "SyntaxError: the script does not compile", without
V8's message or the position, which `evaluateJavascript` does not return,
and an error the page reports itself never starts with `SyntaxError`. The
code is first tried as an expression in an async arrow function returning
`(code)`. If it fails to compile, it is run again as the arrow's body. A
compile error means nothing executed, so code never runs
twice. WebKit, though, tells the page's `error` event of a script that does
not compile (`ScriptController::callInWorld` reports the exception, as
`Script error.`: the script has no URL), so code that cannot be an
expression runs as a function body without the try. `internal/jsexpr` tells
it from its tokens alone (outside brackets, a `;`, a word only statements
have, or two operands in a row), and answers "maybe" where they don't settle
it, as for a `/` after `}`: that code is tried as before.
`TestNotExpressionInTheEngine` checks its answers against the webview's
engine. Compiling the code in the page (`new Function`) would tell every case,
but the page world, which Eval runs in, is subject to the page's CSP: without
`'unsafe-eval'` that throws an `EvalError` and reports the violation to the
page (`securitypolicyviolation`, and its `report-uri`), and a Trusted Types
default policy would see the code. The result travels as a JSON string and is
decoded in Go. A page whose window closed never answers, so a window closing
fails the evals waiting for it, and an eval with the quit under way fails at
once. WebKit runs the
microtasks scripts queued once a listener of an event returns, and an eval
that runs in a page just as a navigation away commits can leave its
continuation, which answers, queued: the bridge listens to `pagehide`, so
that it runs before WebKit freezes the page in its back/forward cache,
where it would wait until Back shows the page again.

A document that goes away never settles what it was waiting for, and WebKit
answers for its promise only once the garbage collector takes it
("Completion handler for function call is no longer reachable"), which
never happens while the page keeps it, as the back-forward cache keeps a
page whole. So until the code answers, the wrapper listens for the page's
`pagehide`, which answers `{left: true}`, and Eval returns "the page
navigated away". In the same process the old document hears `pagehide`
before the next one commits, so its answer reaches the app before the
commit, on the same connection. To another site WebKit swaps the web
process, and the old one puts its page away after the new one commits;
its answer comes later, which a core failing evals at the commit would
drop. An eval that reaches the next document runs there, and `pushState`
and fragments fire no `pagehide`, so only the evals of the document left
fail. WebView2 fails such an evaluation itself before the next document
commits, which can come before the page's answer; the backend reports
that as `platform.ErrNavigated`, the error Eval returns either way.

### Trust

Every page gets the runtime, but only trusted pages may call Go: the
frontend (`mygo:` and the `mygo dev` server), custom-scheme pages
(`protocol.Handle`), `file:` and `about:` pages, loopback `http(s)` dev
servers in development, and origins listed in `PageOptions.TrustedOrigins`
(`"*"` trusts everything). The decision is
recomputed on every committed navigation. Untrusted calls are rejected
without running any Go code, on the main thread and from the call's id
and token alone (`refuseCall`): their arguments are never decoded, so a
page cannot make the process decode a call it may not make.

`PageOptions.Untrusted` (`Window.untrusted`, fixed when the window or web
view is made) makes `isTrusted` false whatever the URL, for a plugin's UI
served from a custom scheme. The core then drops the page's messages above
`maxUntrustedMessage` before stripping the secret, rejects its calls on
the main thread instead of a goroutine each, ignores its drag regions,
leaves it out of `Broadcast` and of `Emit` to the window its web view is
in, and refuses what other pages get by default without a handler:
permissions (through `isTrusted`), new windows and the browser, downloads,
and main-frame navigations the page starts to another origin than its
committed page's (`Window.origin`). `serveScheme` puts the asking page in
the request's context, under the keys of `CallerWindow` and `CallerPage`,
so a scheme's handler knows which page sent a request (`downloadScheme`
does for a download): that's the channel of untrusted pages to the app.

The message handler is reachable from every frame, while trust is decided
by the main frame's URL, so an iframe of another origin must not be able to
talk to Go: each window has a random secret (`crypto/rand`), passed only to
the bridge's closure in its configuration, which prefixes every message;
`handleMessage` drops messages without it. macOS and iOS additionally only
accept messages from the main frame (`WKScriptMessage.frameInfo.isMainFrame`),
and Android too (its web message listener's `isMainFrame`), which takes
Eval's results only from the main frame and the bodies of requests only
from the app's origins; WebView2's `WebMessageReceived` only hears the
top-level document. WebKitGTK exposes no frame information, so Linux
relies on the secret, as Android does on WebViews without a web message
listener, where any frame can also answer an Eval.

### Browser tabs of `mygo dev` (`devbrowser.go`)

`mygo dev` builds the development app with the `mygo_devbrowser` tag and
names a loopback address, kept for the session, in `MYGO_DEV_BROWSER`:
`App.Run` starts `startDevBrowser`, which only the tagged file sets, so
other builds link no net/http for it (`TestLinksNoHTTP`). The server
reverse-proxies the dev server (WebSocket upgrades pass through for hot
reload; the browser's `Accept-Encoding` is dropped so the transport
decompresses pages) or serves what the `mygo` scheme serves, and puts
`<script src="/__mygo/bridge.js">` right after `<head>` in HTML pages: a
classic script, so `window.mygo` exists before the page's modules run.

Each load of `bridge.js` starts a session, a tab, configured with
`endpoint: "/__mygo/"` and a fresh secret. A tab's page is a `Window` that
no native window shows, with `pageSink` set: calls, channels, sources,
cancels and held events run the code of a window's page, and `flush` hands
the `__mygo.receive([...])` batch to the tab, whose `/__mygo/events`
stream sends each array as a server-sent event. The bridge (`browser.ts`)
posts its messages with `fetchTransport`, a line each with the secret, as
on older WebKit, to `/__mygo/post`, whose lines go to `handleMessage` on
the main thread in order. The tab's context names the first window that
shows a page for `CallerWindow`, and `Emit` to it and `Broadcast` reach
the tabs through `devTabs`. Closing the event stream ends the session: the
page's context is canceled. When the stream drops as the app quits for a
rebuild, the tab polls `/__mygo/ping` and reloads once the next build
answers; the new process answers the old session's stream with 204, which
stops `EventSource` from reconnecting.

Bound methods can do anything the app can, so the server listens on
127.0.0.1, refuses a `Host` that is not loopback (DNS rebinding), and
refuses `/__mygo/` requests whose `Sec-Fetch-Site` is cross-site or
same-site, or whose `Origin` is another's; `post` must have an `Origin`.
Another site in the same browser cannot load `bridge.js` with a `<script>`
tag either. Its tests run with the tag (`go test -tags mygo_devbrowser
-run DevBrowser .`), which `TestDevBrowserTagged` runs within `go test`.

### Plugins

`Use` binds a plugin's service as an internal service named
`plugin:<name>`: calls reach it like any bound method (trust checks,
contexts, channels), but `GenerateTypeScript` skips it, since the plugin's
own npm package is its client. A call to a plugin that is not used fails
with an error naming `mygo.Use`. The official plugins in `plugins/` keep
each Go package next to its npm package, built into `dist/` by `bun run
build` like mygo-runtime and released with the same version.

- **fetch** streams a response through a `Channel`: the head first (status,
  headers, final URL), then base64 chunks of the body as Go reads them. The
  JavaScript side builds a `Response` around a pull-based `ReadableStream`
  over the channel's iterator, so the page's reading paces Go through the
  channel's flow control. Aborting, canceling the body or the page going
  away closes the channel, which cancels the request's context. Request
  headers go through a plain `Headers`, which, unlike a `Request`'s, drops
  no forbidden names.
- **websocket** is an RFC 6455 client of its own (no dependency) on top of
  `net/http`, which keeps upgrade requests on HTTP/1.1 and hands the
  connection over as the body of the 101 response, so proxies and the
  client's TLS settings apply. `Connect` streams the connection's events
  through a channel for as long as it lasts; the page sends with `Send`
  calls numbered in order, since calls run on goroutines of their own and
  would otherwise race, and Go writes them in that order. Connections are
  keyed by window and a random id the page chooses.
- **updater** is the update window, in the manner of Sparkle, built on
  `mygo.Updater` alone. A *session* is a check and what follows it (the
  release notes, the download, the offer to relaunch): a goroutine that
  sets the session's *view* (title, message, progress, release notes,
  buttons) and waits for responses, whether or not the window shows, so
  that a background check shows it only when it has something to offer and
  a "Check for Updates…" during one just shows it. The window's page, one
  embedded HTML file loaded with `LoadHTML` (an `about:blank` page, so
  trusted), watches the views through a `Channel` (`Watch`) and answers
  with `Respond`; each set of buttons has a prompt number and only the
  first answer to the current prompt counts, so a double click cannot
  answer the next view. The window is drawn in native UI
  (`nativewindow.go`), so apps of web pages need no page of the plugin's
  and Linux no WebKitGTK for it: a goroutine posts each view of the session
  to the main thread (`Window.Update`), where a signal holds it; the
  window makes its parts again in a `Dynamic` as the view changes, but for
  the progress, which a signal of its own moves, and asks for the size
  its parts take once laid out (`Bounds`). Release notes are Markdown
  parsed in Go (`internal/markdown`), which keeps all HTML as text and
  only links http(s) and mailto URLs, drawn as rich text whose links open
  in the browser. Views with release notes have a fixed size; status
  views ask for the height of their text (`Fit`). The window gets an empty
  menu of its own, so it has no menu bar on Linux and Windows.
  A window sees its session through `internal/frontend`: the session
  creates it (`NewWindow`: its size, its menu, the session canceled when
  it closes), and the window shows the views (`Current`), answers
  (`Respond`) and asks for a size (`Fit`). `updater.json` in `PathUserData` keeps the
  preferences, the skipped version and the time of the last check, and
  a change that alters them calls the functions of `OnChange` on the main
  thread, from a goroutine of its own so that no caller waits for the main
  thread; the next check is due an interval after it, or an hour after a failure, and
  is rescheduled on resume since timers stop while the computer sleeps. An
  update installed while the app runs is remembered, so that checks offer
  to relaunch instead of installing it again. The texts are `Strings` in
  the language that best matches `Options.Language` or `App.Locale`
  (`matchLanguage`: language, script, region; Chinese scripts inferred
  from regions such as TW; another variant of the language before
  English), among the plugin's translations (`translations.go`) and the
  app's, whose empty fields fall back to the plugin's, then English. The
  page gets `lang`, which picks CJK fonts, and `dir`; status texts use
  `unicode-bidi: plaintext` and the notes `dir="auto"`, as either may be
  in another language than the window. The page reports the width its
  buttons need too, as translations can be long.

- **sqlite** runs SQLite in a native module, `internal/sqlitecore`,
  whose Zig compiles SQLite's C amalgamation, which `zig/build.zig.zon`
  pins by its hash, with SQLite's symbols hidden in the library (WebKit
  loads the system SQLite globally on Linux). On iOS its Swift links the
  same SQLite from a static XCFramework (`swift/build-xcframework.sh`,
  published in the release `native-sqlitecore`), and on Android its
  Kotlin calls it through a small JNI library that CMake builds with the
  amalgamation (`kotlin/src/main/c`), each doing what the Zig does. The module's `Engine` opens
  a `Conn`, which runs one statement a call, prepared with the rest of the
  SQL compiled first so that extra SQL never runs, and returns its rows in
  one reply. An authorizer denies transaction control, ATTACH and VACUUM
  INTO outside the calls that allow it. Package sqlite's connections
  serialize operations and validate values in Go; canceling an operation,
  or closing the connection, calls `Conn.Interrupt` (`sqlite3_interrupt`,
  which the busy handler checks too) and waits for it before the next one.
  Transactions hold one connection through BEGIN IMMEDIATE, COMMIT or
  rollback: a batch, or Go's `TransactionFunc`, whose `Tx` runs the
  function's statements until it returns. The page client preserves int64 and BLOB values with tagged
  cells and confines database files to the Go-configured directory.
  Connections belong to their page and close on navigation or app quit.
  Go and native UI apps can also open connections directly.
- **watch** gives pages `mygo.WatchFiles` watches of the directories and
  files the app names, by their names (`Roots`, or `Resolve` for those
  granted while it runs). `Watch` streams a part per batch through a
  channel for as long as the watch lasts, and returns how it ended, a code
  the page turns into a `WatchError`. A page's watches count against its
  quota by `mygo.CallerPage` while their call's context is not done, as
  navigating ends the page context before the watches have stopped; they
  stop with it.

- **terminal** is a terminal for native UI: a `Terminal` runs a program in
  a pseudo-terminal and emulates it with libghostty-vt, Ghostty's terminal
  emulator, and `View` draws it with package ui and takes its input.
  - *The library* is loaded with purego (`internal/vt`): `dlopen`, or
    `LoadLibrary`, then a symbol table; functions taking structs or floats
    by value go through `purego.RegisterFunc`, the rest through `SyscallN`.
    The Go mirrors of the C structs are checked against the layouts the
    library describes in JSON (`ghostty_type_json`) as it loads, as are the
    enum values the package hardcodes, and packed cells (`GhosttyCell`) are
    read by the bit positions it reports, so that a library of another
    version fails to load. Its callbacks (writing to the pty, the title,
    the bell, the clipboard, synchronized output, device attributes, …) are
    made once and find their terminal by the userdata.
  - *Pseudo-terminals* (`internal/pty`) are opened in pure Go: `/dev/ptmx`
    with the ioctls of `grantpt`, `unlockpt` and `ptsname` (`TIOCPTYGNAME`
    on macOS, `TIOCGPTN` on Linux), the program in a session of its own
    with the slave as its controlling terminal; ConPTY on Windows
    (`CreatePseudoConsole`, a process attribute list), whose console the
    terminal closes once the program exits. The user's shell starts as a
    login shell (`-zsh`), when the first frame of a view sizes the screen
    (or after half a second without one), so that it starts at its size.
    A key the view takes tells Windows' backend to open no menu for the
    `WM_SYSCHAR` of Alt and the key.
  - *Threads.* A goroutine reads the program's output and writes it to the
    emulator under the terminal's lock, then asks the view for a frame;
    another writes what is typed, from a queue, so that a program that does
    not read cannot block the reader, which answers its queries. Callbacks
    of the app run after the lock is released. A frame takes the lock only
    to copy the emulator's state into a render state (`render_state`'s
    first phase); a second lock guards the render state, which a program's
    synchronized update (mode 2026) holds: the render hold callback copies
    the screen as the update starts, and frames show that copy until it
    ends, or for a second at most. Locks are taken in that order.
  - *Drawing.* The view sizes the grid in device pixels from the font
    (cells as wide as the widest ASCII glyph, as tall as the line) and
    rebuilds only the rows the render state marks dirty: runs of cells of
    one font and color, shaped with `ui.Shape` (through an LRU of shaped
    text, as output repeats) and placed in their cells, the glyphs of a
    cell centered there and shrunk when too wide, as emoji are; backgrounds
    and lines merge across cells. Box drawing, blocks and Powerline's
    separators are drawn, as in Ghostty, so that lines join across cells.
    Frames paint every row from these caches, the cursor (its cell's text
    again in the cursor's text color under a block), the selection (its
    text clipped to its cells and drawn again in the selected text's color
    when the theme has one), an input method's composition and a scroll
    bar.
  - *Themes.* `ghostty_themes.go` holds the themes the Ghostty it binds
    ships (iTerm2-Color-Schemes' archive that its `build.zig.zon` names),
    as 22 colors each in the generated theme data.
    `GhosttyTheme` looks for a theme file of the user's first, in
    Ghostty's themes directory, as Ghostty does.
  - *Input* comes as it happens (`OnKey`, `OnPointer`, `OnScroll` and
    the view's `TextClient`): keys are
    encoded by libghostty-vt's key encoder, set from the terminal's modes
    (legacy, modifyOtherKeys, the Kitty keyboard protocol). A key that
    types text waits for the text, which macOS and Windows send after it,
    to encode both; text that comes alone, as on Linux or from input
    methods, finds its key from US layout. Mouse reports go through the
    mouse encoder while the program asks for them; otherwise a selection
    gesture of libghostty-vt turns presses and drags into selections, with
    the clicks it counts itself. Keys meet the terminal's keybinds before
    the encoder: Ghostty's defaults for the platform with the app's over
    them, as Ghostty layers its config. A paste reads the clipboard on the
    main thread as it starts (every format for `OnPaste` or a program in
    mode 5522, else the text), and the terminal keeps a snapshot: the
    program's read (OSC 5522) is answered during `Write`, on the reader's
    goroutine under the terminal's lock, where waiting for the main
    thread could deadlock. The binding gathers the library's reply and
    hands it over in one piece, which the input queue writes in pieces
    that report their progress. Any other read of the clipboard
    (`ClipboardRead`: OSC 52's "?" and OSC 5522, unless a paste granted
    it) is queued instead: the binding holds the library's own refusal
    back, and the view, on the main thread, reads the clipboard and
    writes the answer, which the reader's lock makes safe.
  - *Shipping the library.* `native/` is a Zig package whose
    `build.zig.zon` pins Ghostty at a commit and whose `build.zig` installs
    its `ghostty-vt` artifact (`emit-lib-vt`, stripped), built like any
    native library with `build` (needing macOS 13, `"macOS": "13.0"`).
    `mygo-plugin.json` names its build for each platform, published as
    release assets with their SHA-256 and source hashes. The CLI puts them
    into apps (see the CLI's resources); other programs download theirs
    into the user's cache once, which packaged apps never do.
    `internal/themes` writes `ghostty_themes.go` from the themes archive
    the pinned Ghostty names.
- **game** has what games need beyond what apps do, opt-in, out of core
  `ui`, on its public API only. `View` is a focusable box whose loop is
  made with it, once, as the element is: its input handler gathers keys (by `PhysicalKey`),
  buttons and wheel into the `Input` of the next step, and its draw
  function asks for the next frame (`AnimationFrame`), adds the time since
  the last frame (`Painter.Now`, at most a quarter of a second) and runs
  the steps it covers before `Draw`. `Camera.Transform` is a `ui.Matrix`
  (`Painter.Transform`), snapped to device pixels when unturned.
  Its package `gamepad`, like `audio`, stands apart from windows and the
  main thread. One mutex guards the pads. `Pads` asks the platform's `scan` for
  the devices connected at most once a second, handing it the devices it
  has so that it reuses them, and a device that is gone, from a scan or
  when read, disconnects its pad. `State` reads a device on the calling
  goroutine into the standard layout (`State.Buttons` in the W3C's order,
  `Axes` with y down):
  - macOS: GameController.framework through purego's objc: `GCController`
    `controllers` with an `extendedGamepad`, each element's `value` read
    inside an autorelease pool, after `respondsToSelector:` for the buttons
    older systems lack. The framework finds controllers on the main run
    loop.
  - Linux: evdev, opened non-blocking where `EVIOCGBIT` shows `BTN_SOUTH`;
    reading drains the events waiting into key and axis arrays, with axes
    scaled by `EVIOCGABS`'s range. Xbox controllers (Microsoft's and Valve's
    vendor IDs, or the `xpad` driver) report X and Y under BTN_NORTH's and
    BTN_WEST's codes, which are swapped back, and so do the pads without a
    driver of their own, which have BTN_C: those follow Android's HID layout,
    with the right stick on `ABS_Z`/`RZ` and the triggers on
    `ABS_BRAKE`/`GAS`. 8BitDo's among them, with Nintendo's letters, have X
    on top, and are left as they come.
  - Windows: XInput's four slots, through `XInputGetStateEx` (ordinal 100)
    for the Guide button where it exists. Empty slots, slow to ask, are
    asked only by scans.
  - Browsers: `navigator.getGamepads()` by index, the standard mapping
    matching the package's order.
  Tests replace `scanDevices` with fake devices; on Linux, `TestEvdev`
  (`MYGO_UINPUT=1`) makes uinput pads in the test container, and on macOS
  `TestGameController` reads a controller from `controllerWithExtendedGamepad`.
- **glass** is Liquid Glass for native UI, as macOS 26 and later draw it:
  `glass.Glass`, a `ui.Material` (interactive glass builds with its
  element, following its press with `Animate`, and paints itself grown
  while pressed, as macOS 27's: by a fixed 1.1 DIPs left and right and
  0.45 above and below, measured from `NSGlassEffectView`), paints an
  effect (`glass.Effect`, see Effects under Native UI), whose parameters
  are a pane's material in device pixels. Its shader (`glass.metal`,
  `glass.hlsl`, `glass.glsl`, and `pixels.go` for the CPU) takes what is
  behind the pane, blurred, sampled where the curved surface refracts it:
  displaced toward the middle within the bezel by Snell's law through
  Apple's squircle profile (`lens`, along `normal`), which mirrors what is
  just inside the rim; then maps its lightness and colors (`tone`; the CPU
  keeps its curve in a table, as its power is slow there), tints it, and
  lights the rim by how its normal faces the light. The defaults follow
  macOS 27's, measured from
  `NSGlassEffectView` over test patterns; the optics follow the
  open-source reproductions of Liquid Glass. `glass.Blur`, a backdrop
  blur, is a second effect (`blurEffect`): what is behind the element,
  blurred, with its alpha (the effect samples the backdrop's texels
  itself, as the heads' `sampleBackdrop` gives no alpha), so over nothing
  it stays transparent. Masked by a `LinearGradient`, the blur varies as
  the gradient's alpha (`blurLevels`): the element paints levels in turn,
  each blurring what the levels before painted (blurs add as their
  variances do), shown where the blur wanted is above its band, by how far
  into the band, so a level's top doubles from at most 2 pixels to the
  blur's most and a pixel between two levels mixes their blurs. A level of
  a square element covers only where it shows (`blurWanted`), and so
  reads less. Bounding the levels after the first to the element, so that
  they read no unblurred content around it, measured worse against a blur
  varying per pixel than leaving them reading it: the repeated edge biases
  more than what is around. A level may tone what it shows (`blurTone`:
  saturation, an offset, an opaque color over it), which the hard style of
  `glass.ScrollEdge`, macOS's scroll edge effect, frosts with in one
  level; the soft style is a gradient of the background, as macOS 27's
  replays its window's background under a mask, with no blur (measured
  from SwiftUI's `safeAreaBar` over test patterns, its layers dumped).
  Both effects' shaders are compiled ahead of time on macOS
  (`shaders_darwin.go`) and on Windows (`shaders_windows.go`), with
  `internal/gen`. `glass.Group` paints one surface over a row of elements:
  a shader of package `ui/shader` (Kage, compiled for every renderer and
  the CPU) takes up to 8 rectangles and radii, unions them with a smooth
  minimum (so panes that nearly touch bridge), and draws the glass once
  around the union's bezel. `Glass{Native: true}` asks the window's
  surface for the system's glass: `Element.NativeGlass`, noted when the
  frame commits (`ui/nativeglass.go`), tells the surface where the glass
  is (`platform.GlassSurface.PlaceGlass`). On macOS the surface puts an
  `NSGlassEffectView` under the content and above the web views, and the
  material leaves a hole where it shows, so the glass samples a web view's
  page or the window's material, never the frame's own pixels; elsewhere,
  and with Reduce Transparency, the shader draws it. The materials read
  `ui.Painter.Preferences`: Reduce Transparency draws opaque surfaces,
  Increase Contrast lights the rim. Window-level glass takes a tint
  through `NSGlassEffectView`'s `tintColor`.
- **loading** is loading.dev's 29 indicators (`loading-dev`, React and
  CSS) for native UI, on ui's public API only. Each is a box of
  `RoleProgress` whose draw function asks for the next frame
  (`AnimationFrame`) and computes its pose from how many cycles it has
  run: since it was made (its start taken from the window's clock as the
  element is, as a CSS animation starts with its element), or held while `Paused`. Parts are staggered as
  loading-dev's negative `animation-delay`s, keyframes eased stretch by
  stretch with CSS's `cubic-bezier` (`frames`, `bezier`), and shapes built
  as `ui.Path`s in the SVG's viewBox through an affine transform (`affine`,
  `shape`), arcs as cubic Béziers, which an affine transform keeps exact:
  Atom's rings turning in 3D are ellipses, Flip's square is projected in
  perspective point by point. Round caps are `StrokePath`'s; flat ones
  fill the stroke's outline. Gradients are conic ones (Comet, Orbit), and
  Radar's radial fade is sectors of growing radii over each other, each as
  opaque as makes its band the gradient's opacity, so that no two edges
  meet inside the beam. With `ReduceMotion` an indicator draws
  loading-dev's pose for reduced motion and asks for no frames. The
  indicators were checked against loading-dev rendered by a browser at the
  same points of their cycles, with every option.

## Typed client generation (`internal/tsgen`)

`mygo generate` builds the app and runs it with `MYGO_GENERATE=<file>`;
`App.Run` then writes the client (`WriteTypeScript`) and returns before
touching the GUI. It reaches the generator through what `Bind`, `BindAs`
and `NewEvent` register (`ipc.writeClient`): an app that binds nothing
writes no client, and links neither the generator nor go/parser (375 KB).
The generator combines:

- **Reflection** for correctness: types follow json/v2 encoding (embedded
  structs are inlined with v2's conflict rules, `omitempty`/`omitzero` become
  optional fields, pointers become `T | null`, `[]byte` is a base64 string,
  `time.Time` a string, types with JSON methods `unknown`, text marshalers
  `string`, generic instantiations get names like `PageTask`).
- **Source code** for readability, when available: the entry PC of each bound
  method (`runtime.FuncForPC`) locates its file, which is parsed with
  `go/parser` to recover parameter names and doc comments (JSDoc). Named
  string/number types with constants become union types (`"all" | "done"`),
  including simple `iota` sequences. Packages not reached through a PC are
  located with `go list`. Without sources (e.g. `-trimpath` binaries) the
  client is still correct, just with `arg0` names and no docs.

The output imports `call` and `event` from `mygo-runtime` and declares the
interfaces, one object per service with camelCased methods, and an `events`
object. `WriteTypeScript` only rewrites the file when its
content changes, so dev servers don't reload needlessly.

## The language the app shows (`locale.go`)

The app shows one language, which `localeState.shown` holds with the
user's languages and regional formats: an atomic pointer the main thread
replaces (`updateLocale`), so that `App.Locale`, the menus, the catalogs'
`i18n.Locale` and native UI read it from any goroutine for nothing. The
first read works it out on the main thread. `updateLocale` reads the
backend's `PreferredLanguages`, `Region` and, once, the saved language
(`SavedLocale`, where the system keeps one, else the file `locale` in
PathUserData; `MYGO_LOCALE` over both), resolves it with `i18n.Match`
against `App.Languages()`, and, when it changed, tells: windows of native
UI (`Conn.LocaleChanged`, after which `ui` reads `Conn.Locale` and
`Conn.Region` and sets the text system's language), pages (the event, and
`Page.SetUserScripts` with a bridge configuration of the new language, for
pages loaded later), menus (`relabelMenus`: items whose label is still
their role's take `internal/l10n`'s), the backend (`SetLanguages`: the app's
language, then the user's others) and the listeners. `SetLocale` calls the
main thread may not have reached yet show the last tag only (a
generation counter). `ChosenLocale` reads the choice (`override`, after
`loadLocale`) on the main thread, behind the `SetLocale` calls queued
before it. A backend's `LocaleChanged` reports changes of the
system's languages or formats, which `updateLocale` compares.

The text engine takes a language per style and span (`text.Style.Lang`),
and one of the system for those without (`System.SetLanguage`, a new
generation of layouts): Core Text's `kCTLanguageAttributeName`,
DirectWrite's locale of text formats and of ranges
(`IDWriteTextLayout::SetLocaleName`), Pango's language attributes. Han
characters in a language that does not write them get the engine's own
choice (`langRuns`), as Chromium's `LocaleForHan` does; Core Text does so
by itself. DirectWrite's choice goes by the locale of the user's regional
formats (`GetUserDefaultLocaleName`), whose fallback for English mixes Yu
Gothic UI and Microsoft JhengHei UI in one Chinese text: where that locale
writes no Han characters, they take the first of the user's preferred
languages that does (`userHanRuns`, `userHanLanguage`), read once, the
first time a text has Han characters in no language that writes them
(`dwrite.userHan`), so that apps without them read nothing: the display
languages (`GetUserPreferredUILanguages`), else the languages of the
user's profile, which list languages without their language pack too, as
Chinese below English on English Windows (`resolveUserHanLanguage`). The
profile's are read from the registry (`HKCU\Control Panel\International\User
Profile`, value `Languages`), where Windows keeps what
`GlobalizationPreferences.Languages` returns, in microseconds and on any
thread, rather than through the Windows Runtime.

WebView2's environment takes the language through
`ICoreWebView2EnvironmentOptions`, a COM object of ours
(`webview2_options.go`) whose vtable's callbacks are made once; a runtime
that fails with it is asked for an environment without it.

## Catalogs of messages (`i18n`, `internal/i18ngen`, `internal/l10n`)

Package `i18n` is a leaf (it imports golang.org/x/text/language only):

- **CLDR data** is generated, never written by hand: `go generate ./i18n`
  runs `i18n/internal/gen`, which reads the npm tarball of cldr-core at the
  version it pins, checked against its SHA-256, and writes `tables.go`.
  Plural rules are compiled to Go, a `switch` per kind (cardinal, ordinal)
  over the distinct rule sets with a sorted table of languages, so nothing
  is built at init; an operand of more than 18 digits keeps its last 18
  plus 10^18, which keeps its remainders by powers of ten and equals no
  constant of the rules. Rules are looked up by truncation, as ICU does
  (CLDR's parent locales of plurals are empty); messages fall back along
  `Parent`, CLDR's main parent locales with its nonlikelyScript rule. The
  tests check every sample CLDR gives and ICU's categories for 200 numbers
  in every language (`scripts/plurals-golden.ts`, run with Node, whose ICU
  is upstream; Bun on macOS uses Apple's, which differs).
- **Formatting data** of CLDR's modern locales (effective coverage
  "modern", 430 locales) comes from cldr-dates-full, cldr-numbers-full and
  cldr-localenames-full, pinned like cldr-core (`format.go` of the
  generator writes `format_tables.go`). A locale's data is a record of
  slots (month, quarter and weekday names by context and width, day
  periods, eras,
  date, time and date-time patterns, the availableFormats of the
  skeletons MyGo formats, time zones' GMT formats, number symbols,
  patterns and digits of the default numbering system and of latn); each
  locale stores only the slots in which it differs from its nearest
  ancestor of the list (or from a synthetic root of the values most
  locales have), as indexes into a pool of strings. The slots come in
  two halves, each with its own entries and pool, packed with DEFLATE in
  a constant of its own: the numbers with the locales and their parents
  (`fmtPackedNumbers`, 3 KB), which every app links, as MyGo's own strings
  format numbers, and the dates with the names of languages
  (`fmtPackedDates`, 84 KB), which only apps that format dates or name
  languages link. At run time `cldr.go` inflates each once and puts a
  locale's record together on its first use (an atomic pointer per
  locale), its dates on the first date it formats (`withDates`); `keyOf` caches what a tag formats with (its data locale, by
  `Parent` and likely scripts, and its `-u-hc`, `-u-fw`, `-u-nu`). Week
  data, time data and day period rules are small tables by region.
  `dtpg.go` ports ICU's DateTimePatternGenerator (dtTypes, distances,
  the pattern map keyed by base skeleton and types in ICU's order,
  adjustFieldTypes, date and time put together with the atTime glue), and
  `date.go` V8's handling of styles and hour cycles; `number.go` writes
  decimal strings, so that rounding is decimal as ICU's. Formatters are
  kept per locale and options in maps under a read lock.
  `scripts/format-golden.ts` records Node's `Intl` (upstream ICU) for
  every locale; `TestFormatMatchesICU` compares, and `knownDifference`
  lists, with reasons, the cases that differ on purpose.
- **Relative times** (`relative.go`) use dateFields from the same pinned
  cldr-dates-full tarball, written to `relative_tables.go` in a compressed
  blob of their own: runs of slots as `recordSections` writes them, by
  style, unit, and words for offsets -2 to 2 or past/future plural form.
  Only `NewRelativeTimeFormatter` reaches it, so formatting dates or
  numbers links none of it. The formatter uses the number formatter
  (half-even, as ICU's RelativeDateTimeFormatter does), the plural form
  of its rounded number, and ICU's rounding of offsets to hundredths
  when choosing words with `Auto`. `scripts/relative-time-golden.ts`
  records Node's Intl for every formatting locale, with the full matrix
  compressed in `testdata/relative_time_icu.json.gz`; the tests name the
  CLDR/ICU data differences explicitly.
- **Lists** (`list.go`) join already formatted strings using the patterns
  of the pinned cldr-misc-full tarball, in `list_tables.go`, a compressed
  blob reached only by `NewListFormatter`. The generator checks that
  each pattern has `{0}` before `{1}`, once each; formatting expands the
  nested start/middle/end patterns in linear time, allocating only the
  result. Spanish and Hebrew endings follow ICU's contextual rules, not
  just CLDR's templates. `scripts/list-golden.ts` records Node's Intl for
  every formatting locale in `testdata/list_icu.json.gz`.
- **MessageFormat** (`message.go`, `format.go`) parses ICU's syntax as
  ICU's MessagePattern does (apostrophe mode DOUBLE_OPTIONAL, `#` only in
  a plural's own cases), and formats numbers and dates with the
  formatting above; a plural case is picked on the number as `#` writes
  it. Dates go through `timeFormat`, which `NewCatalog`,
  `NewLibraryCatalog` and `ParseMessage` set (`linkTimes`): MyGo's own
  catalog, which every app formats and which has no dates (its test
  checks), is made through `internal/i18nlink`, which does not, so an app
  that formats no date links no date formatting. `mygo-runtime/i18n` is its TypeScript twin over `Intl` (skeletons
  turned into `Intl`'s options, as V8 turns them back);
  `i18n/testdata/messages.json` holds the cases both test.
- **Catalogs** read a language's file once, on its first message
  (`sync.Once`), and cache the tags a locale looks keys up in. A library's
  catalog (`NewLibraryCatalog`) looks a key up in the registered catalogs
  of the app under `<namespace>.<key>` before its own, at each tag of the
  chain. `Register` declares the languages, which package mygo reads with
  `Languages`; `SetLocaleFunc` is how package mygo tells the language the
  app shows to `Locale`, which the generated functions read.

A catalog keeps each message formatted without arguments, by locale and
key, as of the registry's version: the controls of native UI say theirs
every frame (`l10n.In(c.Locale()).Undo()`), for a map lookup under a
read lock and no allocation. `ui`'s `context.formats` works out, once per
change of the language or the system's formats, the region the controls
follow (CLDR's for the language when the system says none) and its
`Region.FormatLocale`; `context.formatted` keeps the dates and numbers the
calendar, the date and time fields and the color picker write, so a frame
formats nothing it formatted before.

Backends say a few words of their own (the buttons of pages' alert,
confirm and prompt panels, file dialogs' titles, the about panel's
title): package mygo gives them in the app's language through
`platform.SetTexts` as the language changes, so that `internal/<os>`
does not import `internal/l10n`.

`internal/i18ngen` checks catalogs and writes their functions:
`catalog_gen.go` in the catalogs' directory (an embed, the catalog,
registered for apps, and a function and a method of `Messages` per key)
and the TypeScript module, which carries the messages with each
language's fallback chain. `mygo build` compresses the catalogs
(`cmd/mygo/catalog_zip.go`): the overlay replaces `catalog_gen.go` with
accessors that embed a deflate zip of the JSON files (`i18ngen.GoZip`),
written into the build's temporary directory, when it saves more than the
reader (`archive/zip`, about 85 KB) costs; `go build`, `go test` and
`mygo dev` embed the files as they are. `internal/l10n` is MyGo's own catalog,
generated by the same code (`go generate ./internal/l10n`, with
`i18ngen.Options.Own`), whose keys apps change as `mygo.<key>`; the CLI
checks those keys against it (`l10n.FS`, the files as written, which only
the CLI links). It embeds English only, as `messages/en.json`, which the
generator writes from `en.json` without the descriptions (7 KB of 28): each translation is a package,
`locales/<tag>`, that adds its file to the catalog as it is imported
(`i18n.Catalog.Add`), so that an app links only the languages it ships.
The generator writes those packages and `l10n.Languages`; the CLI passes
that list to `internal/i18ngen`, whose Go code imports the translations
that suit the app's languages, and package mygo tells an app that ships
one of them without the translation, as it starts. The
CLI (`cmd/mygo/i18n.go`) writes the functions before anything compiles,
in `generate`, `build` and every build of `dev`, where the catalogs'
directory is watched and the generated Go file is not, so writing it does
not trigger another build.

## Custom protocols

`protocol.Handle(scheme, http.Handler)` (package `protocol`) lets pages load
`<scheme>://localhost/…` like a web origin (fetch, ES modules, relative URLs).
Package `mygo` imports no net/http, so that apps that handle no scheme link
none of it (about 1 MB with the crypto it brings): package `protocol` keeps
the handlers and sets the hooks of `internal/schemeserve` when imported,
which hand it a request and a writer of types without net/http, and it
adapts them to `*http.Request` and `http.ResponseWriter`.
`serveSchemeRequest` runs the handler on a goroutine with a `schemeWriter`:
headers and body are buffered and handed to the main thread in 256 KiB
chunks (and on `Flush`), the content type is sniffed when missing
(`http.DetectContentType` through the hook), panics become 500 responses. Backends that
implement `platform.SchemeBodyWriter` take the body on the handler's
goroutine instead, where they may block it, and the chunk buffer is reused.
Backends turn responses into native ones:

- macOS: `WKURLSchemeHandler`; `didReceiveResponse:`/`didReceiveData:`/
  `didFinish`. A task stopped by WebKit cancels the request context and later
  writes are ignored (touching a stopped task raises an Objective-C exception).
- Linux: WebKitGTK wants a `GInputStream`, so the response body is streamed
  through a pipe (`g_unix_input_stream_new`), which WebKit reads on the main
  loop, 8 KiB at a time. The handler's goroutine writes the body into the
  pipe (`WriteBody`), waiting while it is full, so the main loop never
  blocks and a response WebKit reads slowly does not pile up in memory.
  Custom schemes are registered as secure and CORS-enabled.
- Windows: the handler's goroutine writes the body into a pipe
  (`internal/schemestream`, `WriteBody`) that holds at most 1 MiB not
  read. A body that ends within it is answered whole at `Finish`
  (`SHCreateMemStream`), as WebView2's documentation asks of a response
  whose deferral completes. A larger one is answered as the pipe fills,
  with an `IStream` of Go's (`bodyStream`, `scheme_stream.go`) whose
  `Read` waits for the handler: WebView2 reads response streams on a
  background thread of its own (one for all of them, as reported in
  WebView2Feedback#3519), and the stream is agile (`IAgileObject`, and
  the free-threaded marshaler aggregated for `IMarshal`) so that it is
  called there, not through a proxy on the UI thread. A `Read` that comes
  on the UI thread anyway waits at most a second, then breaks the response
  off. The final `Release` cancels the request's context; the window's
  closing cancels those of handlers still running. WebView2 seems to give
  a response to the page only once it read all of it, and asks open
  ranges for media, so the backend narrows `Range: bytes=X-` of media
  requests to 4 MiB (`schemestream.ClampRange`): the element asks for
  what follows (#1502).

Schemes are registered per webview at creation time, so call
`protocol.Handle` before creating windows. `protocol.FileServer(fsys)` serves
an `fs.FS` with an index.html fallback for client-side routing.

## The frontend (`frontend.go`)

Apps load their web UI with URLs without a scheme (`WindowOptions.URL: "/"`,
`LoadURL("/settings")`), which `resolveURL` resolves against the frontend,
as in Tauri:

- during `mygo dev`, the dev server: `MYGO_DEV_URL`, from `devUrl` of the
  configuration (only honored when `IsDev`);
- otherwise `mygo://localhost/`. The `mygo` scheme is registered with every
  webview and, unless the app handles it with `protocol.Handle`, serves the
  files given to `SetFrontend`, with a file server of its own without
  net/http (`frontend_files.go`): content types by extension or sniffed,
  index.html for directories and unknown paths without an extension, and a
  single byte range. `mygo build` calls `SetFrontend` from a
  generated file that embeds `frontendDist` (see CLI), so app code has no
  `//go:embed` and development builds need no built frontend. During
  `mygo dev` without a dev server it serves `MYGO_FRONTEND_DIST` from disk,
  and with nothing to serve, a page explaining how to get a frontend.

## Windows, lifecycle and quitting

- `NewWindow` validates options, waits for readiness when called off the main
  thread, builds `platform.WindowOptions` (all defaults applied, bridge and
  preload scripts, registered schemes) and registers the window.
- Called on the main thread, `NewWindow` leaves showing a window of
  native UI to the main loop's next turn (`showLater`, `settleShow`), so
  that its view first runs once `NewWindow` returned and can use the
  window kept from it (#1053): shown within `NewWindow`, a window draws
  its first frame at once on
  some systems, as AppKit may display a window it orders in, and Windows
  a window maximized as it shows (`WM_SIZE`). The frame the content asked
  for draws on that turn too, while the window is still hidden, as a
  window made `Hidden` draws its first (`drawSoon`, `drawHidden`), or as
  it shows. A method acting on the native window (`do`, `get`) shows it
  first, so that it finds the window as `NewWindow` returned it, but not
  from within a frame (`framing`), whose view may call one (`Title`): a
  frame drawn as the window shows would run inside it. `Show`,
  `ShowInactive` and `Hide` take the deferred show's place, so `Hide`
  right after `NewWindow` keeps the window from showing. Called from
  another goroutine, which `NewWindow` returns to while the main thread
  goes on, `NewWindow` shows the window before it returns, as it does a
  window of a page, whose page loads later anyway.
- A window's page API is on `Page`, a handle on the window that
  `Window.Page` returns unless the window shows native UI; the page's state
  stays in `Window`, where IPC and the backend's callbacks reach it.
- The user's close (`WindowHandler.ShouldClose`) and `Window.Close` both emit
  `OnClose`, which can be prevented. `Destroy` skips it. The backend reports
  `Closed` synchronously; the core unregisters the window, closes child
  windows, cancels the page context and, when it was the last window and no
  quit is in progress, runs `OnWindowAllClosed` listeners or quits.
- The quit sequence (`Application.prepareQuit`) is: `OnBeforeQuit` → close
  every window (any `OnClose` can cancel) → `OnWillQuit` → stop the loop →
  `App.Run` returns → `OnQuit`. It is used for `App.Quit`, Cmd+Q, quit
  Apple Events, and SIGINT/SIGTERM alike (`signal_unix.go`; a second signal
  exits immediately).
  When the OS ends the session instead (`AppHandler.Terminating`:
  `WM_ENDSESSION` on Windows, the quit Apple Event's `why?` parameter
  or `applicationWillTerminate:` on macOS), the
  loop does not stop first: `Application.endSession` calls the same
  listeners, with `QuitEvent.SessionEnding` set and what they prevent
  ignored, then `finish`; it skips them when a quit's sequence ran or is
  running (`quitting`, `stopping`). Linux has no such path: the session's
  end arrives as SIGTERM.
  After `OnQuit`, and in `App.Exit`, the backend gets
  `platform.ExitBackend.Exiting`, the last native call before the process
  exits. Windows destroys there the windows of its own classes, the hidden
  application window last, without handing their messages to the app: a
  window left alive takes its Go window procedure into `ExitProcess`, where
  a DLL that destroys a child of it while unloading (an input method's
  helper window) has Windows call the procedure on the thread already in
  the runtime's exit, and the runtime deadlocks (#1896).
- Taskbar state on Windows (`taskbar.go`) lives on the window and is
  applied when Explorer sends `TaskbarButtonCreated` (first show, Explorer
  restarts), so progress and a hidden button set before showing stick. The
  thumbnail toolbar (`thumbbar.go`) is applied the same way, added again
  from the latest PNGs kept on the window: its button count and order are
  fixed once set, and later changes update icons, tooltips and flags
  (`ThumbBarUpdateButtons`). Like the notifications' images and the menu
  icons, its code is linked when the app first sets one
  (`LinkThumbBars`), since `applyTaskbar` and the window procedure run in
  every app.
- `WindowOptions.StateKey` (`window_state.go`) remembers a window's normal
  bounds and maximized/full screen state in `window-state.json` in
  `PathUserData`, like Tauri's window-state plugin, or in the app's
  `WindowStateStore` (`App.SetWindowStateStore`), which loads all the
  states once and saves them all, on the main thread. The state is captured
  300 ms after the last move/resize/state event (transitions resize the
  window on the way, and the normal bounds only change in the normal
  state) and when the window closes; it is saved when a window closes
  and when the app quits, if it changed, and kept for the next save when
  saving fails. `App.ClearWindowStates` saves an empty map and sets
  `windowStates.cleared`, after which windows capture nothing for the rest
  of the run, so the quit's saves (as windows close, and in `finish`
  before `OnQuit`) cannot bring the states back. A saved window that would not show on any
  display keeps its size and is centered; one that would is fitted to the
  work area of the display with the most of it (`platform.FitWindow`, as
  AppKit constrains frames): no larger, its top edge inside, so that the
  title bar is not under the menu bar when that display is smaller than
  the one it was saved on. On Windows, where a window's
  position in DIPs changes with the displays' scales (`dipSpace`), and
  earlier versions' could not tell displays of different scales apart,
  the state also keeps the window's
  rectangle in pixels (`platform.WindowStateWindow`), and the backend
  creates the restored window at it, on its display
  (`platform.WindowStateBackend`, `WindowOptions.StateBounds`); a state
  without pixels is restored in DIPs where every display has the same
  scale, and centered elsewhere. `WindowOptions.Maximized` starts
  a window maximized: `zoom:` on macOS, `gtk_window_maximize` before
  mapping on Linux, `SW_SHOWMAXIMIZED` on the first show on Windows, where
  `Maximize` on a hidden window also waits for it to be shown.
  On macOS, one that starts in full screen (`WindowOptions.FullScreen`)
  goes there on the main loop's next turn after it is first ordered in
  (`enterFullScreenLater`), as `toggleFullScreen:` shows a hidden window;
  `IsFullScreen` reports it in full screen until then, for its saved
  state. `App.SetActivationPolicy` waits for a window on its way into full
  screen (`enteringFullScreen`, from `windowWillEnterFullScreen:` until it
  is there, fails or closes): AppKit leaves the window on a Space that
  does not show where the Dock icon hides meanwhile (#2642).
- Deep links (`deeplink.go`). `mygo build` and `mygo dev` link the name,
  version, identifier and `urlSchemes` of the configuration into the binary,
  and on Linux its slug (`-X …packageName=…`), which is how Linux builds
  know them (`IsPackaged`, `Name`, `Version`) and every platform knows
  which launch arguments are deep links. URLs of those schemes, and of ones registered with
  `RegisterURLScheme`, reach `OnOpenURL`: from Apple Events on macOS, from
  the launch arguments once the app is ready, and from the arguments a
  second instance forwards. `RegisterURLScheme` writes
  `HKCU\Software\Classes\<scheme>` on Windows and, on Linux, a hidden
  `<id>.url-handler.desktop` in `$XDG_DATA_HOME/applications` made the
  default in `$XDG_CONFIG_HOME/mimeapps.list` (what `xdg-mime default`
  does); on macOS it calls `LSSetDefaultHandlerForURLScheme` for a scheme
  the Info.plist declares. The Linux `.desktop` of `mygo build` also
  declares the schemes (`Exec=… %u`, `MimeType=x-scheme-handler/…`).
- Starting at login (`login.go`): `SetOpenAtLogin` registers the bundle
  with `SMAppService.mainAppService` on macOS 13+ (a launch agent running
  `open -a` on macOS 12; both need a bundle), writes an XDG autostart entry
  on Linux, and a value of `HKCU\…\CurrentVersion\Run` on Windows, where
  `OpenAtLogin` also honors Task Manager's `StartupApproved` (odd first byte:
  disabled). The Linux, Windows and launch agent commands pass
  `--mygo-opened-at-login`, which the package removes from `os.Args` at
  init and `WasOpenedAtLogin` reports; macOS login items are recognized by
  `keyAELaunchedAsLogInItem` in the launch Apple Event instead.
- `RequestSingleInstanceLock` (`single_instance.go`): the system decides
  which instance runs, with a lock on a file next to the socket (`flock`
  on Unix, `LockFileEx` on Windows, through `lockFile`), taken before the
  socket is touched, so two launches at the same moment cannot both win.
  The lock is held until the process exits and released by the system
  then, also on a crash or a kill; the file is never removed, and its
  handle is not inherited (`O_CLOEXEC`, a handle Windows does not
  inherit), so a process the app started cannot keep it. On Unix both
  files are in a folder only the user can reach, made with mode 0700:
  `mygo` in `XDG_RUNTIME_DIR` when that is the user's own and closed to
  others (it is not, say, under `sudo -E`), else `mygo-<uid>` in the
  temporary folder, then in `/tmp`. A folder that is a link, another
  user's or open to others, or in a parent others can rename it in (one
  neither sticky nor closed to them), is refused for the next one; with
  none left the app runs without the lock rather than trust one, and
  logs why. The holder takes command lines only from processes of its
  user (`SO_PEERCRED` on Linux, `getpeereid` on macOS, `LOCAL_PEERCRED`
  on FreeBSD; elsewhere the folder alone keeps others out). On Windows
  both are in the user's temporary folder, as before. An older MyGo kept
  both files (`mygo-<uid>-<hash>`) in `XDG_RUNTIME_DIR` itself, else in
  the temporary folder. Where that folder is private too, as
  `XDG_RUNTIME_DIR` and macOS's `$TMPDIR` are (not `/tmp`), a launch
  also hands its command line to that socket and holds that lock, so a
  new version waits for an old one, as after an update; and the holder
  listens on that socket too, so an old version's launch hands its
  command line over instead of waiting. The holder
  removes a stale socket and listens; the socket only carries the
  command lines of later instances (JSON), and closes on `OnQuit`. A
  launch first hands its command line to whoever answers the socket (the
  holder, or an instance of an older MyGo, which takes no lock), then
  tries the lock; while the lock is held and nobody answers (the holder
  is starting, or quit and is ending, as for `Relaunch` and updates) it
  tries both again until the lock is free, logging after
  `singleInstanceWait` (10 s): a relaunch must land however long the
  shutdown takes. On Android and iOS (`singleInstanceBySystem`), which
  start an app once and pass it later launches (Android's `singleTask`
  activity), it returns true at once: no lock, no socket, and no log
  where no folder would be private (Android's cache is mode 02771).
- `Relaunch` runs the quit sequence, then (after `OnQuit`, which closes
  the single instance socket; the new instance waits for the lock, which
  this one holds until it exits) starts the executable again with the same
  arguments, or those passed to `Relaunch` in their place
  (`relaunchArguments`), and the working directory it started in: on macOS
  through `open -n <bundle> --args …`, or, with an update staged, through
  the update's helper, which reads `open`'s arguments from the
  `relaunch` file of its work directory (a `set --` line of the shell,
  quoted), written only then, and opens the app once more when no process
  of it shows within some 3 s, as `open` sometimes starts nothing for an app
  that has just exited. A development build exits with code 75
  instead, after writing `Relaunch`'s arguments, each ended with a NUL
  byte, in the file that `MYGO_DEV_RELAUNCH` names
  (`.mygo/dev/relaunch-args`), and `mygo dev` starts the same build again
  with them, also when that happens before it was ready.
- Updates (`updater.go`, `internal/update`, `cmd/mygo/updates.go`), in pure
  Go on every platform. `mygo keygen` creates an Ed25519 key pair, and
  with `-algorithm` an ML-DSA or SLH-DSA one for `updates.publicKeys`,
  whose signatures `internal/update/pq` makes and checks; only builds with
  such keys link it (the tag `mygo_updates_pq`, `updater_pq.go`); with
  `updates` in the configuration (the public key, and a GitHub repository or a base
  URL) `mygo build` links the manifest URL of the target and the public key
  into the app, and when the private key is available
  (`MYGO_UPDATER_PRIVATE_KEY` or `updates.privateKey`) archives the app as
  installed (the bundle, else everything next to the executable) into
  `<name>-<version>-<target>.tar.gz` (Linux builds always get it, for
  `install.sh`), signs its SHA-256, and writes
  `update-<target>.json` with the `## <version>` section of CHANGELOG.md as
  notes. `Updater.Check` fetches the manifest (HTTPS only, loopback HTTP for
  tests) and compares versions semantically; `Update.Install` streams the
  archive next to the app, verifies size and signature, unpacks it (files,
  directories and relative links only) and swaps it in: the bundle is
  renamed on macOS, the entries of the app directory on Linux and Windows,
  where the running executable is renamed away and removed at the next
  launch. There the app directory holds `update.FileList` (`.mygo-files`),
  its top-level entries as installed, one per line: `mygo build` writes it
  into the app (so the archive, installer and packages have it), and
  `swapFiles` rewrites it in the update with the update's entries before
  swapping it in with them. The entries that the installed list names and
  the update lacks are renamed aside first, as replaced ones are, and
  deleted once the swap succeeds, so a failed swap puts them back; entries
  that no list names (the user's, the uninstaller) and all of an app
  without a list stay, and so does the running executable. Deltas never
  make the list from the installed one, which the updater rewrote.
  `App.Relaunch` then starts the new version from the path the app
  started from. An app running as an AppImage (`APPIMAGE`, in a build
  with `packageAppImage`) replaces the AppImage instead, whose mounted
  image cannot be written: `installAppImage` downloads the manifest's
  `appImage` next to it, checks its size and signatures (kind
  `appimage`, with `Signature2` and post-quantum `Signatures`), keeps
  the previous AppImage beside it in `previousDir` for rollback and
  renames the new one onto the file, through a link the app was started
  by; `Check` offers no release without a signed one, and `Relaunch`
  and rollback's `startRestored` start the AppImage, not the
  executable in the mount, which goes when the app exits. Development builds are never updated. Delta updates work
  as Sparkle's (`internal/update/delta.go`): `mygo build` fetches the
  published manifest of the target, downloads the archives of up to
  `updates.deltas` versions (that manifest's, and those it lists as
  `previous`, which the new manifest passes on), checks their signatures
  and writes a signed delta from each. Its index lists the tree of the new
  app, inside the bundle on macOS, with each file's size and SHA-256 and
  how to make it: a copy of a file of the old app with the same content
  (at its path, or elsewhere for moved files), else a patch of the file at
  its path or its own bytes, whichever is smaller. The stapled ticket
  (`Contents/CodeResources`) is never made from the old app: the archives'
  bundles are stapled, but the bundle a user copied from a disk image of
  an older mygo is not, as `buildDMG` stapled the app after copying it
  into the image.
  `mygo build` reads the new app once and makes up to three deltas at
  a time. It downloads each archive into the staging directory, checks
  its size and signature, then reads the old files from the tar stream.
  The deltas share the new files' compressed bytes. Compression stops
  when a patch wins and resumes if another delta needs more of the file.
  Patches follow bsdiff (`bsdiff.go`). A hash index of the 8 bytes at
  every position of the old file lets chunks of the new one match in
  parallel. The three streams are compressed apart so they can be read
  from the delta file in place. `Update.Install` takes the delta whose `from` is the
  running version, makes the new app next to the old one through
  `os.Root`s, and fails on any file that does not match, then downloads
  the archive; the delta also names the versions it updates and makes.
  The tree made is the signed one byte for byte, so bundles keep their
  code signature. `mygo build -upload` publishes to `updates.github` with
  the `gh` CLI: it creates the release `<tagPrefix><version>` as a draft
  with the changelog section as notes, uploads installers, update
  archives and deltas, then the manifests, and leaves
  publishing the draft (which makes the manifests "latest") to the
  developer once every platform is there. With a `tagPrefix` other than
  `v` the repository may hold other releases, so apps are built with a
  feed naming the manifest in the release `<tagPrefix>{version}`
  (`update.TaggedFeed`), which `update.ResolveFeed` turns into the manifest
  of the newest published, non-prerelease release with that prefix, from
  the GitHub API's list of releases, newest first. `Updater.Check` and the
  delta step resolve it in Go, and `install.sh` in sh (`latest_tag`, which
  reads the `tag_name`, `draft` and `prerelease` fields in order). Such
  drafts are made with `--latest=false`, and published the same way, so
  the repository's latest release stays the others'. While the app turns
  prereleases on (`Updater.SetPrereleases`, an `atomic.Bool` that `Check`
  reads once), `Check` resolves the feed of the latest release (with the
  prefix `v`) and tagged feeds alike with `update.ResolvePrereleaseFeed`
  instead: the manifest of the release with the highest version
  (`update.Compare`) that is not a draft, among the pages of releases up to
  the one holding the newest release that is not a prerelease. With `updates.s3` it puts the
  same files, manifests last, into a bucket of S3 or a compatible service
  (`cmd/mygo/s3.go`): one `PUT` per object, signed with AWS Signature
  Version 4 in pure Go (`crypto/hmac`), its SHA-256 payload hash checked
  by the service; the bucket goes in the host name on AWS, and in the path
  with a custom `endpoint` or a bucket name with dots, unless `pathStyle`
  says otherwise. An app with an update service of its own gives
  `Updater.SetSource` an `UpdateSource` (an `atomic.Pointer` that `Check`
  reads once): `Check` reads the manifest from its `Manifest` in place of
  the feed, and the `Update` keeps the source, whose `Open` downloads the
  archive and deltas in place of `httpGet`. The configured feed is itself
  a source (`feedSource`), so parsing, sizes, signatures, staging and the
  swap are the same either way; `Enabled` still needs a build with
  `updates`, for the public key. `httpGet` is `internal/updatehttp`'s
  `Get`, which `updater_start.go` sets in builds with updates (the tag
  `mygo_updates`) alone, so that other apps link no net/http: it requires
  HTTPS, follows the system's proxy (`netproxy`) or the client of
  `updater.SetHTTPClient` (`plugins/updater`), retries a transient failure
  and gives up on headers or a body that stop arriving.
- File associations (`fileAssociations` in the configuration) are declared by the
  packages (see the table below), filtered by each association's optional
  `platforms`, and their extensions linked into the
  binary; like deep links, files of those extensions among the launch
  arguments and those a second instance forwards reach `OnOpenFile`
  (paths relative to the working directory, and file URLs from `%U`).
  `App.SetOpenFileExtensions` adds a process-local list to these argument
  matches. Each batch uses one snapshot of the running app's list.
- Downloads (`downloads.go`): links with `download`, and responses a page
  cannot show or that are attachments, become downloads. `OnWillDownload`
  gets the URL, the suggested name and a default path in Downloads (a
  name that no file has, nor a download that still runs, whose file may
  not be there yet), which it may change or cancel; `OnDownloadDone`
  reports the result. WebKit cannot turn what a custom scheme handler
  serves into a download, and WebView2 would fetch it over the network, so
  those, links and responses alike, are canceled and the core serves the
  URL through the scheme's handler into the file (`SchemeDownload`), which
  its `Content-Disposition` or its URL names: WebKit does not tell the
  name in a link's `download`. A handler that panics there fails the
  download, as it gives a 500 to a request: the partial file is removed.
- Permissions (`permissions.go`): the backends route camera, microphone,
  location and notification requests to `WindowHandler.PermissionRequested`;
  `SetPermissionHandler` decides them, and by default trusted pages (the
  app's own, `TrustedOrigins`) are granted and others denied. WebView2 also
  asks the user before a page's second download that no click started, but
  not about trusted pages. Custom scheme
  pages are secure contexts with a real origin on every platform, which
  these APIs need. `macos.infoPlist` adds keys such as the camera and
  microphone usage descriptions macOS requires.
- Sign-in and certificates (`auth.go`): the backends route HTTP
  authentication challenges (Basic, Digest, NTLM, Negotiate, the server's
  or a proxy's) to `WindowHandler.AuthRequested`, which `SetAuthHandler`
  answers with credentials, or none to get the server's refusal; without
  a handler the answer is `Default`, the web view's own handling.
  Server certificates that do not verify go to
  `WindowHandler.CertificateError`, false unless `SetCertificateErrorHandler`
  allows them; macOS checks certificates itself
  (`SecTrustEvaluateAsyncWithError`) only while
  `HandlesCertificateErrors` is true, and Linux and Windows extract the
  certificate only then. Client certificates go to
  `WindowHandler.ClientCertificateRequested`, which
  `SetClientCertificateHandler` answers with one of the offered
  certificates or an empty response to refuse; without a handler the
  answer is `Default`, the web view's own handling. Linux lists no
  certificates to offer (WebKitGTK has none), so a handler there can
  only refuse, and a refusal ends the load as a cancellation, which
  `OnDidFailLoad` does not report. macOS lists the keychain's identities
  only while `HandlesClientCertificates` is true, for the keychain asks
  the user for them.
- Active windows (`active.go`): a window is drawn as active, the one the
  user's input goes to, while it or a flyout of it (through flyouts'
  parents) has the keyboard (`windows.focused`), always while
  `SetActiveAppearance` keeps it so, and so are panels and flyouts
  without a parent; a flyout with one is as active as its parent, and a
  window that never had the keyboard nor showed without it
  (`focusKnown`) counts as active, so that the first frame of a window
  about to take it draws active, which package `ui` assumes too. No
  backend reports it: `Focused` and `Blurred` post `updateActive` once
  (`scheduleActive`), which works out every window's state after the
  native event returns, so that a window blurred by its flyout taking
  the keyboard in the same event (AppKit's resign and become key,
  Win32's `WM_ACTIVATE`s, GTK's focus events before an idle source)
  never shows inactive for a frame. A change reaches native UI through
  `surface.Conn.Active` and `ActiveChanged`, and pages, and those of the
  window's web views, as the `mygo:window-active` event (true or
  false); pages start active, and one whose DOM is ready in an inactive
  window is told so. The bridge keeps it for mygo-runtime's
  `windowActive()`, telling listeners of changes only, and sets the
  `data-mygo-window-inactive` attribute of `<html>` while it is false.
  The system draws the materials itself: macOS's `NSVisualEffectView` of
  a window follows AppKit's active state
  (`NSVisualEffectStateFollowsWindowActiveState`), the main window's
  look, which agrees for flyouts (a panel never becomes main) and differs
  while a sheet or one of AppKit's own panels (Fonts, Colors) is key: the
  material stays active there while the content is not. Panels',
  flyouts' and those of windows `SetActiveAppearance` keeps active stay
  `NSVisualEffectStateActive`, as they did for all windows before;
  `NSGlassEffectView` has no such state and follows AppKit's. DWM draws
  Mica and Acrylic as a solid fill in a window it frames inactive: a
  window whose focusable flyout Windows activates, as a window of its
  own, keeps its frame active (`keepsActive`: `WM_NCACTIVATE` passed to
  `DefWindowProc` as active, and its drawn caption), until the
  activation leaves the flyout for another app's window
  (`ownersInactive`, `flyoutLeft`). GTK styles a window `:backdrop` by
  GDK's focus, which a focusable flyout takes from its parent: the
  window's own title bar then shows it, while its content stays active.
  In browsers, a window is active while its canvas has the focus.
- Flyouts (`flyout.go`, `internal/platform/flyout.go`): `NewFlyout`
  creates a window with `platform.WindowOptions.Flyout`, which backends
  make a borderless, transparent popup owned by its parent, and place
  with `Window.PlaceFlyout` against an anchor in the parent's content
  area. `Flyout.Place` resolves the placement in the work area of a
  display as GDK does for `gdk_window_move_to_rect` (`maybe_flip_position`,
  then slide, then resize, per axis), and `WorkAreaFor` picks the display
  as GDK's `get_monitor_for_rect`; macOS, X11 and Windows (in physical
  pixels) use it, Wayland hands the anchor to the compositor's
  positioner. The core places a window's flyouts again as it moves or
  resizes (owned windows on Windows and X11 popups do not follow), and
  as `SetAnchor` and `SetSize` change them. A focusable flyout closes
  through `WindowHandler.ShouldClose` when it loses the keyboard: as its
  panel resigns key (macOS), on a press outside it or a broken grab, or
  as the compositor dismisses the popup (GTK, as `GtkMenu`), and as
  another window is activated (Windows), whose activating click its
  owner eats (`MA_ACTIVATEANDEAT`), as menus' and WinUI's flyouts'. On
  macOS a local monitor eats a press on a panel's anchor, which only
  closes it, as `NSPopover` eats one on its positioning rect: the press
  would make the parent key, which closes the flyout before the release
  clicks the anchor and opens it again. An
  Escape the content leaves closes a flyout too: native UI reports one
  no shortcut took (`surface.Conn.Escape`), neither one of the last
  frame (`routeKeys`) nor one the frame handling the key builds, which
  takes it in the next frame (`settleKeys`): a key pressed as the view
  changes, before a frame shows the change, goes where the view now
  sends it, so an Escape typed ahead of the frame that builds a
  flyout's shortcut for it never closes the flyout. The bridge reports
  one no handler of the page cancelled (an `escape` message). `Flyout.Popover` shows one in an
  `NSPopover` (`internal/darwin/popover.go`), whose window AppKit makes
  as it shows, and whose transient behavior asks `popoverShouldClose:`.
  A closed popover flyout's `NSPopover` waits for the next one to show
  in (`takePopover`) instead of being released: on macOS 26 a released
  popover that has shown leaves its material's backdrop behind, a
  graphics surface a little larger than the popover. One still closing,
  as Hide's animation runs, waits until it tells it closed
  (`popoverDidClose:`, to `spareDelegate`). The flyout's delegate is the
  popover's, not its window's: it hears that window's occlusion from the
  notification center while it has it (`adoptPopoverWindow`), and tells
  the surface shown or hidden as that changes, as the popover shows
  (`popoverDidShow:`) and as it forgets the window
  (`tellPopoverOcclusion`), so that the frames held while it was hidden
  draw as it shows again (#2053).
  A popover flyout with a `BackgroundColor` fills it with that color, the
  arrow too: the content view reaches the popover's bounds
  (`hasFullSizeContent`, macOS 14), a layer-backed view under the content,
  and the content keeps to the safe area, which the arrow's region is out
  of. The popover's content grows by that region, measured once the popover
  shows (`fitPopoverContent`), so that the content keeps the size asked
  for.
  A menu bar that hides itself slides a tray icon's window off the top of
  the screen, where AppKit would place its popover at a side of a screen:
  the window is back on its screen while AppKit places the popover
  (`withTrayOnScreen`).
  `Flyout.Tray` anchors one to a tray icon's `Bounds` instead, without a
  parent: the panel at `NSPopUpMenuWindowLevel` or an `NSPopover` shown
  from the status item's button (macOS), a topmost unowned popup
  (Windows), and on Linux, whose panels tell no bounds, an
  undecorated utility toplevel in the middle of the work area, which a
  focusable one closes as it loses the keyboard. A press on the icon
  does not dismiss its flyout (`tray.pressed` on resigning key, the
  cursor over `Shell_NotifyIconGetRect` on Windows), so its click
  toggles it, but a popover's: AppKit eats a click on a transient
  popover's positioning view, the status item's button, whatever
  `popoverShouldClose:` answers, so the button sends no action, and the
  click closes the popover (AppKit asks on the release on macOS 26, on
  the press elsewhere: one kept open there stayed open for good, #1050).
  A global monitor of mouse downs
  closes macOS's focusable panels on clicks outside the app, which a
  panel taking the keyboard of an app that was not activated never
  hears as the key window changing. A window modal to a flyout
  (`WindowOptions.Parent`, `Modal`) is centered over it by the core
  (`overFlyout`), in its display's work area, and keeps it open: the
  flyout's dismissals skip a flyout a window is modal to (`modalChild`
  on macOS and Linux, `hasModal` on Windows, where `EnableWindow`
  disables the owner as for any modal window). macOS attaches the window
  as an AppKit child window at the flyout's level rather than a sheet,
  and a local monitor eats the flyout's mouse and key events while it
  shows (`watchModalInput`); `popoverShouldClose:` keeps a popover.
  Windows makes it topmost over a topmost flyout. On X11 the popup lets
  its grab go while the window shows and grabs again as it hides
  (`enterFlyout`, `leaveFlyout`); a tray's flyout, a toplevel, does not
  close as it loses the keyboard to it. The design follows GPUI's
  `WindowKind::AnchoredPopup` and winit's `WindowType::Popup`, which
  model xdg_positioner too.
- Panels (`WindowOptions.Panel`), the windows of launchers: the core makes
  them always on top, out of the taskbar, unable to minimize, maximize or
  go full screen, and closes them on an Escape the content leaves, as
  flyouts. macOS makes a `MyGoPanel`, an `NSPanel` with the nonactivating
  style from `initWithContentRect:` on (the window server learns that a
  window never activates its app from the style it is created with; a
  style set later needs the private `_setPreventsActivation:`, as Electron
  and tauri-nspanel found), never the main window, on every Space as a
  full-screen auxiliary, outside Mission Control and the window cycle, at
  the floating level (above it, input methods' candidate windows would
  show behind the panel); `becomesKeyOnlyIfNeeded` is off, so `Show` and
  `Focus` make it key without `activateIgnoringOtherApps:` even before a
  page's field is first responder, and take key again on the next turn if
  AppKit is still resigning active; its `cancelOperation:` does nothing
  (NSPanel's closes it past `windowShouldClose:`). The key window of a
  nonactivating panel gets the keys and the main menu its key
  equivalents, though the app is not frontmost (`NSApp.isActive` reports
  it active then). Windows makes a topmost tool window owned by the hidden
  application window (a tool window alone may get a button on other
  displays' taskbars, as PowerToys found), its corners rounded as
  Windows 11 rounds other windows'; one the app maximizes fills the work
  area (`maximizeInWorkArea`), where Windows would give a window without
  a maximize box the whole monitor, over the taskbar; the key press of a `RegisterHotKey`
  shortcut lets the process take the foreground, and hiding the panel
  gives it back. Linux makes a sticky utility window, kept above, or on
  Wayland a surface of the overlay layer (`internal/linux/layer.go`):
  `libgtk-layer-shell.so.0` is loaded with the first panel, if it is
  there (0.9 patches GTK 3's private structures and intercepts nothing
  of libwayland, so it may load after GTK), and used where
  `gtk_layer_is_supported` says the compositor speaks wlr-layer-shell, as
  Ulauncher does. `gtk_layer_init_for_window` must come before GTK
  realizes the window. A position is the top and left margins from the
  edges of the output there (`gdk_display_get_monitor_at_point`), and
  without one the compositor centers the surface; gtk-layer-shell sizes
  it by its size request, not its default size. It asks for the keyboard
  exclusively while it shows: compositors give none to an on-demand
  surface as it maps, and Sway takes it back from one that goes from
  exclusive to on demand. One that `ShowInactive` shows takes it on
  demand, which Sway gives at a press on a surface already on demand,
  but on KWin, which activates such a surface as it maps, none until the
  first press on it (`layerPressed`, KWin then activating it), as an
  exclusive one would take the keyboard from the app the user types in
  (`layerMode`). `Blur` releases a focusable layer surface's keyboard
  focus without hiding it (`layerBlurMode`): on KWin (and before
  gtk-layer-shell 0.6) it drops to none and waits for the next press; on
  other compositors an active surface drops to none until the compositor
  sends keyboard leave (`layerBlurred`), then restores on-demand mode so
  both exclusive and click-focused surfaces release focus and stay
  single-click focusable, while an inactive surface moves to on-demand.
  Neither Linux nor Windows shows the application menu in
  a panel. A frameless window that is `AlwaysOnTop` and
  `SkipTaskbar`, nobody's child (`overlayWindow`), is a surface of the
  overlay layer too where it can be (`initOverlay`), since Wayland ignores
  keep-above: its exclusive zone is -1, so that its margins count from the
  output's edges whatever the desktop's panels reserve, and it asks for
  the keyboard only on demand, on KWin after a first press when it shows
  inactive (not at all before gtk-layer-shell 0.6), as it floats over the
  app the user types in. The compositor moves and
  resizes toplevels only, so a layer surface follows the pointer itself
  (`moveLayer`), through its margins and size, as `StartDrag` or a press
  on the page's edges starts, and reports each move (`Moved`), which
  Wayland reports for no other window. It binds `zwp_relative_pointer_v1`
  lazily through `libwayland-client` so drags and west/north resizes follow
  unshifted logical deltas (clamped to the outputs' geometries at screen
  edges), avoiding both Sway's initial-origin implicit grab coordinates and
  asynchronous commit lag on compositors that rebase `wl_pointer.motion`,
  falling back to surface-local coordinates when no relative motion arrives.
  A resize stops the edges it moves
  at the work area of the surface's output (`layerResize`), as window
  managers stop a toplevel's, which under Wayland, whose compositors keep
  the work area to themselves, is the whole output. GTK draws no shadow around it
  (`useCSD`), whose edges would resize nothing. `SetContentBounds` sizes
  it as `SetBounds` does, and `SetAlwaysOnTop(false)` leaves it above:
  gtk-layer-shell turns no layer surface back into a window.
- `window.open()` and `target=_blank` go through `SetWindowOpenHandler`. By
  default http(s) URLs open in the default browser. Allowing one creates a
  window around the configuration or related view WebKit provides, with its
  own content manager so scripts and messages never leak between windows.
  On Windows the request's deferral holds the popup until the new window's
  web view is set up (its scripts, handlers and filters), which then becomes
  the popup (`put_NewWindow`) before WebView2 navigates it, so the page keeps
  its opener. On Linux the new window loads the URL as an independent page.
  `UserInitiated` says whether a user's gesture made a request, and so
  does `NavigateEvent` for navigations: on
  macOS WebKit's private `-[WKNavigationAction _isUserInitiated]` (looked
  up with `respondsToSelector:`; without it, a link or a form's
  `navigationType`), which sees a click whose handler calls
  `window.open()` or sets `location.href`; on Linux
  `webkit_navigation_action_is_user_gesture`, though WebKitGTK refuses a
  `window.open()` without one itself before asking
  (`javascript-can-open-windows-automatically` stays off), so the handler
  sees those only on macOS and Windows; on Windows the event arguments'
  `get_IsUserInitiated`, WebView2 having no pop-up blocker. Only main-frame
  navigations reach `OnWillNavigate`: on Linux the action's target frame
  says so (`webkit_navigation_action_get_target_frame_info`, 2.56+, bound
  when present); before it WebKitGTK tells no navigation's frame, and
  `mainFrameNavigation` takes all for the main frame's but `about:srcdoc`,
  which only an iframe shows.

## Menus

`Menu`/`MenuItem` are plain Go values built from templates. Roles expand into
labels, accelerators and submenus per platform (`roleDefaults`,
`roleSubmenu`); macOS-only roles are hidden elsewhere. Items get a process
unique id and are registered with weak pointers, so discarded context menus
can be collected. The core sends immutable snapshots (`platform.Menu`) to the
backend, which:

- builds native menus and tracks native items per owner (app menu, window menu
  bar, tray, popup) so `UpdateMenuItem` can change label/state in place and
  rebuilt menus release their items,
- performs edit roles natively (first responder on macOS,
  `webkit_web_view_execute_editing_command` on Linux; on Windows a page
  keeps their keys, which WebView2 performs, and the menu items run
  `document.execCommand` through DevTools, except Paste, which runs
  Chromium's paste command with the clipboard's formats, and Paste and
  Match Style, which inserts text), or sends them to a window showing
  native UI as a `SurfaceCommand`, and reports everything
  else through `WindowHandler.MenuItemClicked` for a window's menu, or
  `AppHandler.MenuItemClicked` for menus without one; the core toggles
  checkbox/radio state, performs window and view roles and calls `Click`
  with the menu's window, even while a submenu has focus instead,
- enables the edit roles' items of native UI as the content answers a
  `SurfaceCommandEnabled` (package ui's `commandEnabled`, which follows
  `editEvent`): on macOS the menus holding them validate their items
  (`autoenablesItems`), the surface answering `validateMenuItem:` and the
  menu target keeping the app's state, which a disabled role's item
  targets; Windows and Linux ask as a menu opens (`WM_INITMENUPOPUP`, a
  submenu's `map`, a popup before it shows), and again before a role's
  shortcut runs.

Item icons (`MenuItem.Icon`, made by `NewMenuIcon`) travel as a
`*platform.MenuIcon`, which the core shares between the icons of the same
PNG (interned by content, held weakly): backends tell a change by the
pointer and decode an image once (`MenuIcon.Native`), freeing what they
made with `runtime.AddCleanup` or with the menus that show it. Their code
is linked by `NewMenuIcon` (`LinkMenuIcons`), not by the backends' menus.
Backends that keep a snapshot to build menus from later (Windows' trays,
the application menu of new windows) keep it current with the updates they
get (`Menu.Apply`).

macOS gets a default menu bar (App, File, Edit, View, Window), which is what
makes Cmd+C/V/Q work; other platforms get none unless the app sets one.

A shortcut recorder of native UI (`ui.ShortcutRecorder`) takes every key
first while it records (`platform.KeyCaptureSurface`, which only its code
calls): macOS's surface adds a local monitor of key downs, made once, that
sends them to the content before `sendEvent:` runs the menus' key
equivalents; Windows' skips the app's accelerators and gives
`DefWindowProc` no key (Alt, F10, Alt+Space); Linux's capture-phase
shortcut controller and Alt/F10 reveal let the key go on; the web backend
prevents the browser's defaults and its clipboard shortcuts; phones' hosts
already give hardware keys to the content first. The recorder stops
capturing within the press it records, so Windows' and the web's surfaces
remember that press: its repeats, and on Windows its release, go nowhere
else either. The recorder refuses a
shortcut of the window's or the app's menu, which it reads as snapshots
through `surface.Conn.Menus` (a `surface.MenuShortcuts` held as an `any`,
so other apps link no method of it).

A page's own context menu (`context_menu.go`, `Page.OnContextMenu`) goes the
other way: while a listener is set (`WindowHandler.HandlesContextMenu`), the
backend describes the menu the web view is about to show as a
`platform.ContextMenu` whose items carry a `Native` number and a `Name`,
and asks `WindowHandler.ContextMenu`. The core makes a `Menu` of template
items of them (`Menu.transient`, which refreshes no installed menu), fires
the listeners, and answers `Default` when the snapshot still shows the
web view's items as they were, none when prevented, else the snapshot,
each native item at most once. A native item the app gave a `Click`
leaves the snapshot as an item of the app's. What the backend does not tell
of the target comes from the bridge's `context-menu` record of the page's
`contextmenu` event, which arrives just before the backend's request on the
same connection, and is taken only when its point, times the page's zoom,
is the menu's (a frame's click never reaches the page's document); a new
page drops it. macOS and Linux change the native menu in place; Windows
draws a changed menu itself (see [Platform
differences](#platform-differences)). Its code is linked by `OnContextMenu`.

## Clipboard and drag data (`transfer`)

`transfer.Data` is the immutable serialized model shared by clipboard writes
and native drags: ordered items with alternative byte representations, MIME
formats, file/URI lists, and lazy providers. Each clipboard write or drag
starts an independent provider cache; discovery reads no bytes, and success,
errors and recovered provider panics are cached once. Typed `Drag(value)`
remains process-local, resolved by the core's temporary drag registry; its
token is rejected by clipboard writes.

`clipboard.go` owns validation, main-thread dispatch, provider reentry guards,
and deferred, exactly-once release hooks. `platform.Clipboard` accepts a
snapshot, returns materialized reads, discovers formats without rendering,
and flushes/closes native ownership. A concealed write
(`ClipboardOptions.Concealed`) carries each platform's mark for clipboard
managers next to its data, on write and on flush, and macOS writes it for
the current host only. Clipboard providers belong to the app,
not a source window. Quit flushes them before stopping the loop, and finish
releases remaining providers. Linux requires a clipboard manager for data
to remain after exit; a failed provider prevents flushing its offer.

macOS owns NSPasteboardItemDataProvider objects until AppKit finishes them,
with eager NSPasteboardItems after flush. GTK 4 uses a content provider of the app's
(`MyGoContentProvider`), which renders each format as it is read, and the
clipboard's `changed` generation checks; clipboard-only apps bind the
clipboard without requiring a surface. Windows shares the
drag adapter's IDataObject, vtables, native conversions and reference-counted
objects with OleSetClipboard/OleFlushClipboard; foreign reads hold a Win32
clipboard lock. Callback signatures are allocated once and routed by native
object or user data. Native reads copy bytes so application data outlives
native handles. See [Clipboard and drag data](data-transfer.md) for API and
format mappings.

For promised files, `StartFileDrag` owns one `platform.FileStaging` per
gesture. A successful `Done` leaves providers available for late requests.
The last Windows data object reference or the last macOS delegate releases
the offer. Before starting the native drag, the window sends `PointerCancel`
because the system can take the button release.

On macOS, the delegate copies the URL's path before starting a goroutine.
Only the reply needs an autorelease pool on that goroutine. The writer
saves to a private directory on the destination volume, then a hard link
publishes the completed file without replacing an existing name. On
volumes without hard links, such as exFAT, an exclusive copy does this
in two steps. Cleanup never unlinks the public name, even if the copy
fails. Windows streams a temporary file. Cancellation closes the offer to
new writes. `OnRelease` waits for the gesture callback, all writers to
return and staging cleanup. On quit, the main thread
joins staging and the Windows wakeup. It can leave a blocked writer behind
so a writer waiting for the main thread cannot deadlock shutdown.

Native UI's `Context.WriteClipboardThen` writes its text with `WriteData`
and posts the error to the main thread for the next frame. A browser's
clipboard answers later: the web backend's is a `platform.LaterClipboard`,
whose `WriteTextThen` keeps the text for the page's own pastes and
answers once `navigator.clipboard.writeText` settles (it rejects without
transient user activation, and outside secure contexts there is no
`navigator.clipboard` to write).

`Clipboard.OnChanged` keeps its listeners in a `listeners[func()]` and
shares one backend watch across them, started once the app is ready. The
core coalesces notifications and defers callbacks until clipboard operations
and other change callbacks unwind; removing the last listener stops the
watch, and so does quitting. Only apps that observe the clipboard link the
watch: the first `OnChanged` hooks it into the clipboard's operations and
`App.OnQuit`.
Windows uses its hidden app window for `WM_CLIPBOARDUPDATE`, GTK reuses its
owner-change signal, and macOS installs an NSTimer only while subscribed,
with a tolerance of a tenth of its interval. Observation never reads
clipboard types or providers. Browser and unsupported backends refuse the
watch, which leaves the listeners uncalled.

## Audio (`audio`)

Package `audio` is independent of windows and the main thread: it neither
goes through `internal/platform` nor needs the app running. Players are
voices (`audio/mixer.go`) under one mutex. Each reads frames from a source,
an in-memory sound or a stream that a goroutine of its own decodes about a
second ahead into a ring (`audio/source.go`); the mixer never waits on a
stream, playing silence for one that is late. Voices resample to the
output's rate, stereo, at their rate times their speed, and ramp their
gains (a 2×2 matrix of volume and pan) over 5 ms on every change, pause
and resume. Looping happens in the source, so a loop has no gap; the
voice counts frames past it modulo the length for `Position`. A stream's
decoder sleeps until a quarter of its ring is free.

`ReadPeaks` runs a decoder independently of playback and keeps the
extrema across the played channels in fixed groups of source frames. It holds
one read buffer plus the resulting peaks. The decoded frame count gives
the exact end of the waveform even with an unknown length or partial
last group.

At 1× a voice on a source frame plays it directly if the rates match.
For different rates, voices share a table of Kaiser-windowed sinc kernels
(`audio/resample.go`), one per phase of the reduced rate ratio, up to 640
phases. The mixer advances by the whole part of the step and adds its
remainder to the phase, carrying one frame when the phase wraps.

At other speeds, or when the table cannot represent the current position
or rate ratio, the voice interpolates weights from a shared sinc kernel.
For phases that repeat every one, two or four frames, it caches up to 256
pairs of weights and the normalization factors for one buffer, checking
the exact phase before each reuse. Wider kernels are evaluated per frame.
If a kernel would exceed 512 source frames on each side, the voice caps
its reach and adjusts the cutoff. It keeps 1,024 source frames in a ring,
stored twice over so the kernel reads a contiguous slice, and reads ahead
as far as the kernel reaches. A seek clears the ring.

A player that preserves pitch (`SetPreservesPitch`) gets a stretcher
(`audio/stretch.go`) between its source and its resampler, which then
resamples at the rate alone. It is WSOLA: hops of about 16 ms, each a
Hann crossfade from the natural continuation of the last segment into a
new one, which the speed puts a hop times the speed further on and a
search within about 10 ms moves to where the waveforms match best
(normalized cross-correlation in mono, every frame of about 16 kHz, then
each frame around the best; the natural continuation itself when in reach,
so at 1× it passes the source through). Its buffers are allocated once,
the first time; it reads ahead what a step needs, skipping what fast speeds
leave out, reads silence past the source's end and fades out once the
speed puts the next segment there, and tags each
frame it gives with the source frame the speed puts it at, which the voice
keeps beside its four frames of history for `Position`. Turned off, it
passes the source through from the natural continuation, and a voice keeps
it, so that voices that never preserved pitch pay one nil check.

`Position` is where a voice is heard, not mixed. The mixer counts the
frames it mixed and, of the latest, those the device holds: as many as it
was written, up to its latency, from when it opened (`setHeld`). Each
voice marks the output's frame and its own source frame where each mix
starts and ends, and forgets the marks the output played; `Position`
interpolates them at the frame heard, which carries speed changes, a
stream waiting for its decoder, and a pause playing out. A seek or a
stop drops them, so the position is the target at once and stands there
until the output plays what it mixed since.

The output (`audio/output.go`) is a goroutine that
opens the device when a voice starts, mixes 10 to 21 ms at a time and
writes it with a call that blocks while the device holds enough, and
closes the device after five idle seconds. It opens the device at the rate
of the voice that starts it, so that a sound of 44.1 kHz is not resampled
to 48 kHz first, and opens it again when the rate changes, which drops
what it held; `Player.SetPrimary` says which voice the output follows,
and `audio.OutputRate` reports the rate it plays at. `audio.SetLatency`
chooses how
much the device holds ahead, 40 ms or 250 ms; the output opens it again
when that changes. It yields once a buffer, or the runtime would keep
waking to take back the P it holds in C, and writes without allocating:
through a `cCaller` (`audio/ccall.go`), and `syscall.SyscallN` on
Windows. Each platform gives one `openDevice`, which takes the rate to
play at and reports the rate it plays at:

- macOS: an Audio Queue of buffers of 512 frames, as many as hold that (4
  or 24), started once all hold audio; its callback is
  `dispatch_semaphore_signal`, which the output waits on. A theme change
  can keep every thread of an app waiting for up to 0.2 s, which 4
  buffers do not ride out.
- Linux: `pa_simple_write` of PulseAudio's simple API (`libpulse-simple`,
  which PipeWire serves too) with that as its target, else ALSA's
  `snd_pcm_writei` on `default`, both through purego.
- Windows: WASAPI in shared mode, event driven, with a buffer of that,
  `AUTOCONVERTPCM` and the default-quality resampler; it compares the
  default endpoint's ID every 500 ms and fails the write when it changed,
  which reopens the device. The output stays on the thread that
  initialized COM.
- Browsers: an AudioWorklet from a Blob URL that queues chunks of 1024
  frames (three, or twelve) and posts a request whenever it used one; the
  output waits for a request before mixing the next, and asks more or
  answers fewer when the latency changes. One AudioContext serves the
  page, with the `latencyHint` and the rate it began with; closing
  suspends it, and the first pointer or key input resumes it.

Where `openDevice` fails, a null device takes the frames on the wall
clock and fails after two seconds, so the output tries the device again;
`audio.Err` reports the failure. Formats register a magic prefix and a
constructor as `image` does: WAV is built in, `audio/vorbis` and
`audio/mp3` wrap pure Go decoders, and so do `audio/aac` and `audio/flac`.
A file that starts with an ID3 tag is matched by what follows it.
`audio/mp4` reads the container and leaves its packets to a codec
registered by the sample entry's type (`mp4.RegisterCodec`): ALAC, an
in-package port of Apple's decoder, `mp4a` from `audio/aac`, `fLaC` from
`audio/flac`, so that the LGPL of go-aac stays with the apps that import
`audio/aac`. It places packets from the sample table, or, of a fragmented
file, from each `moof`'s `trun` as playing reaches it, with the length
from the `sidx`; AAC's packets it places 1024 frames apart whatever their
durations say, since that is what each decodes to, and a seek decodes one
packet before the one it lands in, whose sound overlaps it.

WAV is written as well as read (`WriteWAV`): 16-bit PCM in the sound's own
rate and channels, a canonical 44-byte header of RIFF, `fmt ` and `data`
chunks, and the samples clipped to -1 and 1 rather than wrapped, which a sound
mixed past full scale would otherwise do, and which clicks. Nothing of the
mixer or the output is needed for it, so a tool that generates effects has no
app to run: an hour at 48 kHz in stereo is 691 MB, which is why `WriteWAV`
takes an `io.Writer` and converts 8 KB at a time.

## Watching files (`watch.go`)

`WatchFiles` keeps what it saw of its directory (`watch_scan.go`): for
every file and directory, by path, a `fileWatchEntry` of 40 bytes without
pointers (the identity `os.SameFile` compares, size, modification time and
mode) rather than its `os.FileInfo`, whose `syscall.Stat_t` the collector
would scan: 220 to 260 bytes an entry, with the path and its name in its
directory's set. It is read through an `os.Root` so that a path can't lead
out of it, and symlinks are not followed.
Each directory is opened as an `os.Root` of its own from the one that has
it, and what is in it is looked at by name relative to it, one call each,
as watchman and @parcel/watcher crawl with `openat` and `fstatat`: a
root opens every directory of a deeper path in turn. On Unix, reading a
directory opened in a root stats its entries already
(`fileWatchEntryInfo`). Looking at everything again lists each directory
from the one that has it. A directory replaced by a symlink, which a root
follows only within itself, is a replacement, wherever it leads.
The backend's watcher (`platform.FileWatch`) is given targets, the entries
the core enrolls, and reports notices: a target, or a child of a directory
target by name, changed. A notice says where to look, not what happened:
after the debounce, the core lists again the directories that notices
named and stats the files, and the events are the differences between what
it sees and what it saw (`fileWatchDiff`). An entry whose identity
(`os.SameFile`) moved is a rename, unless a hard link makes it ambiguous,
and what moved with a directory renamed above it says nothing more. A
file replaced at its path by another file, as an atomic save replaces it,
is a write, not a removal and a creation: apps that follow a document
would take it for deleted. The
entries are paired by looking their identity up (`fileWatchIDs`: device
and inode, or on Windows the volume and file index `os.SameFile` reads),
so a directory of n files renamed costs n lookups, not n² comparisons;
an entry whose identity can't be read is compared with every other one. When
the system lost changes (an inotify queue overflow, Windows'
`ERROR_NOTIFY_ENUM_DIR`, FSEvents' `MustScanSubDirs` or a dropped event),
the core lists every directory again rather than stopping. Enrolling is
checked against the scan: the backend opens a target
and compares its identity with what the scan saw, then the scan stats it
again, so that an entry replaced in between (an editor's atomic save) is
looked at again rather than watched in place of the other.

A watched file is watched through its directory, enrolled as `..` with
the file as `.`: the scan's `os.Root` is the directory, and notices of the
directory naming other entries are dropped. A file replaced at its path is
reported as written. `Ignore` is asked from the directory listing's
type, before an entry is enrolled, so an ignored directory is never opened;
the directories it ignored are kept per listed directory, so that the
notices of a `Subtree` target about what is in them are dropped.

A watch that polls (`Poll`, or `PollInterval` where `NewFileWatch`
returns `ErrUnsupported`) is given `pollFileWatch`, which takes every target
and says nothing, and its goroutine calls `lookAll` every `PollInterval`,
as after an overflow: the scan finds what changed against its snapshot.
`HintsOnly` has no snapshot, so it never polls.

`HintsOnly` swaps the scan for `fileWatchHints` (`watch_hints.go`), behind
the same `fileWatchLooker` the watch's goroutine drives: no snapshot, only
the directories it enrolls. A notice naming an entry hints at the
directory holding it; one naming an enrolled directory, or the directory
itself, has the next update check that it is still what was enrolled and,
if not (moved, removed, replaced), drop the targets under it; a name that
may be a new directory is enrolled with what is beneath it. An overflow
hints at `.` and enrolls the tree again. Hints under one another collapse
into the shallowest. On Linux the directories are listed with `getdents`
types (`watch_hints_linux.go`), as notify walks them, so files are never
stat'ed; elsewhere a recursive watch is the root's `Subtree` target alone.
It is opt-in because it gives up what the snapshot is for: exact events,
renames, writes told from metadata, and which file.

An entry the scan can't look at, a directory without permission or a
file Windows holds (`pagefile.sys`, a sharing violation), is left as it
was seen, if at all, and what is in it unwatched, rather than ending the
watch; only the watched directory itself must be readable.

`Next` returns a batch, the events of one update. An update doesn't run
while a batch waits for `Next` (`taken` tells the goroutine when one was
taken): notices still mark what to look at, a set that falls back to
looking at everything past `MaxEntries`, so a slow reader loses nothing
and holds one batch. A directory gone ends the watch with a `FileRemove`
of `.` and `io.EOF`, as `Close` and the watch's context do.

The watch's goroutine is the only user of its scan and of its backend's
watcher, whose methods `internal/watchdriver` runs on a goroutine of its
own: it adds and removes targets between waits for the system, which
`Wake` interrupts, and calls the core's `notice` with what the system
reports; `notice` hands it to the watch's goroutine over a channel, and a
full channel makes the watch look at everything again. Neither uses the
main thread, so watches work before the app runs and don't wait on it.

- macOS: an FSEventStream per directory target, which covers the whole
  tree beneath it, so nothing is opened per file, and a file target is
  covered by the stream of its directory. A target below a stream already
  watching its tree needs no stream of its own, which keeps a watch of a
  directory that isn't recursive at one stream. The stream names what
  changed (`kFSEventStreamCreateFlagFileEvents`) and hears of the root
  itself (`kFSEventStreamCreateFlagWatchRoot`), delivering through one
  callback created at startup, on one serial dispatch queue of the
  process, never the main thread. `Subtree` targets report paths at any
  depth; one without it drops what changes deeper than its entries. The
  stream's path is resolved with `realpath`, as FSEvents names what is
  on disk, which a path given on a case-insensitive volume may not. The
  notices are hints: `MustScanSubDirs` or a full queue makes the core look
  at everything again, as an overflow does elsewhere, and the stream's
  10 ms latency is under the core's debounce, which does the coalescing an
  app sees; with `kFSEventStreamCreateFlagNoDefer` the first event after a
  quiet period comes at once, and those that follow it within the latency
  are batched. The stream starts `SinceNow`, but fseventsd can report a
  change made just before it started; the core's snapshot is taken as
  targets are enrolled, so nothing comes of it.
- Linux and Android (`internal/inotify`): one inotify instance for the process, as fsnotify, with a watch
  per directory, which names the child that changed: watches cost watch
  descriptors, not instances, of which many systems allow 128 per user
  for all apps. A goroutine reads it through the runtime's poller and
  queues each watch's notices, which its driver's `Wait` returns. The
  same directory added twice, by one watch or several, shares a watch
  descriptor, and a removed descriptor's events still queued before its
  `IN_IGNORED` must not be taken for a new one's, so the backend keeps
  generations of targets, each its watch and ID, per descriptor; the
  last target of a descriptor removes it.
- iOS (`internal/kqueue`), which has no FSEvents: a kqueue per watch,
  with a descriptor for every file and directory, opened `O_EVTONLY` as
  fsnotify's are, and a user event that wakes `Wait`. A directory's
  `NOTE_WRITE` names no child, so its notice says only that the directory
  changed, which the core lists again; a file's is a write. A target
  deleted, renamed or revoked is lost, since its descriptor follows the
  file, and the core enrolls what is at the path now. Links, pipes and
  devices get no descriptor (opening a pipe waits for a writer): their
  directory names what happens to them.
- Windows: `ReadDirectoryChangesW` on overlapped handles, completing on a
  completion port per watch. Windows refuses to rename a directory while a
  handle is open on something beneath it, so a recursive watch is one
  `Subtree` target on its directory, which reports paths; other backends
  return `ErrUnsupported` for `Subtree` and get every directory. The
  directory's own handle says nothing when it is renamed, so the core also
  watches its parent and looks at the directory when the parent names it.
  The handles can't be given to the os package, which would tie them to the
  Go runtime's completion port. A handle closed still completes its I/O,
  which writes to its buffer, so a session lives until its completion.
  A drive's root has no parent to watch, and can't be renamed. The
  directories that `Lstat` takes for directories are watched, which leaves
  out junctions and mount points but not the placeholders of cloud files
  (OneDrive), reparse points that are no name surrogates.

Backends report a write (`FileWatchWrite`) only for content: FSEvents'
`ItemModified` on a file (its `ItemCreated`, which APFS also sets on an
`O_TRUNC` write, stays dirty and lets the core's comparison report the
change), inotify's `IN_MODIFY` and `IN_CLOSE_WRITE`, kqueue's `NOTE_WRITE` and
`NOTE_EXTEND` on a file,
and Windows without `FILE_NOTIFY_CHANGE_ATTRIBUTES`. Attribute changes are
dirty, and the core compares only size and modification time, so that
indexers and antivirus touching metadata report nothing.

## Documents (`document*.go`)

`NewDocuments` follows NSDocument and NSDocumentController for the
bookkeeping and SwiftUI's 2026 `Document` for the shape (a snapshot on the
main thread, the I/O on goroutines), with the recovery copies of VS Code
and Zed. Everything is in the core; backends only show a window's
document (`Window.SetRepresentedFile`, `SetDocumentEdited`) and replace
files (`Backend.ReplaceFile`). The menus reach documents only through the
functions the first kind registers (`linkedDocuments`), so that apps
without documents do not link them through the File menu's roles and Open
Recent (about 290 KB).

- *State.* `Document[T]` embeds `docBase`, the state that doesn't depend on
  the content's type, under one mutex: a change counter (`changes`), the
  change the file has (`savedAt`) and the recovery copy (`backedUp`), the
  edited flag, and the file's stamp (modification time and size) as last
  read or written. `docOps` is what the generic half gives the rest:
  `capture` takes the content and its change (on the main thread with a
  `Snapshot`), `markSaved` makes a written snapshot the saved one (with
  `Equal`, the document stays edited only if the content differs), so
  edits made during a write stay unsaved, as NSDocument's change count
  tokens and Zed's `did_save` keep them.
- *Writes* of a document's file and of its recovery copy hold its `io`
  mutex, which checks of the disk take too, so a watch never mistakes the
  document's own write for another app's. `writeFileSafely` writes a
  sibling, flushes it and replaces the file through the backend
  (`NSFileManager`, `ReplaceFileW`, rename with mode and owner on Linux),
  in place for hard links and folders the user can't create files in.
  Save and autosave stat the file first: a stamp other than the one known
  is a conflict.
- *Pacing.* One timer per document fires after the edits stop: the
  autosave delay for a document saved in place, a second for a recovery
  copy, shortened so that a document edited without a pause is written at
  least every 30 or 5 seconds (`dirtySince`).
- *Recovery copies* live in `PathUserData/Recovery/<kind>/<session>`, a
  session per running instance with an index of the copies, locked with
  `flock` or `LockFileEx` while the instance runs; at launch an instance
  takes the sessions whose lock it gets, reopens their documents edited
  (in conflict when the file's stamp changed), writes them into its own
  session, then removes only the old copies it restored. A copy it skips or
  cannot read, and one whose new copy cannot be written, stays for the next
  launch.
- *Watches.* One `WatchFiles` per file of open documents, shared by
  reference count, which costs the same whatever else its folder holds: a
  watch covers the folder, not each file in it. A batch
  makes the document look at the disk (`checkDisk`), as focusing its
  window does, and so does the watch once it started. A removal looks in
  the folder for the file's identity, to follow a rename.
- *Closing and quitting* never nest an event loop: `OnClose` of a
  document's window prevents a close that must save or ask, does it on a
  goroutine (dialogs are sheets on macOS), then destroys the window. The
  quit's `OnBeforeQuit` listener prevents a quit with edited documents,
  saves them in place, writes their recovery copies or asks, then calls
  `App.Quit` again (`docQuit.resolved` lets that one through), and
  windows closing during a quit no longer ask.
- *Launch.* `whenLaunched` runs once the launch arguments were delivered:
  the kinds restore their recovery copies, the files queued by
  `OnOpenFile` open, and then, with no document open, an untitled one.
- *Menus.* The document roles go to `documentRole` before the window
  roles; `refreshDocumentMenus` enables them for the focused window's
  document when focus or a document's state changes, and
  `updateRecentMenus` rebuilds the Open Recent submenus from
  `recent-documents.json` (`recent_docs.go`), which `App.AddRecentDocument`
  and `ClearRecentDocuments` write, for documents and other apps alike,
  before telling the system; in an app without documents an item goes to
  `OnOpenFile`.

## Native UI (`ui`)

A window with `WindowOptions.Content` shows a user interface MyGo draws
itself instead of a web page. The layers stay as everywhere else: the
toolkit (`ui`) is plain Go above the platform contract, a backend only
provides a surface to draw on and its input, and renderers know nothing of
either.

```
 view (Go) ──► ui: signals, layout, paint ──► internal/scene ──► internal/gpu: d3d11 | metal | gl, or internal/raster
                 ▲       └─ internal/text: DirectWrite | Core Text | Pango | canvas, glyph and mask atlases
                 │
 internal/surface.Conn ◄── content.go (package mygo) ◄── platform.Surface: darwin | linux | windows | web | fake
```

MyGo 1.0's `ui` is a retained, fine-grained reactive toolkit: the view
function (`ui.View(fn)`) runs **once** per window to build a retained tree
of elements, and updates run only the signal bindings, layout passes, and
paint subtrees affected by what changed. Components are plain `func()`
functions; constructors append elements to an implicit parent stack
(`current`, `top` in `ui/engine.go`), and `ui.Current()` returns the
window's `*ui.Context` for window services (`Theme`, `SetTheme`,
`SetThemes`, `Post`, `Now`, `After`, `Clipboard`, `OpenURL`, `Toast`,
`ShapeText`). `Element` is a checked handle (`*Context`, `nodeID`, `gen
uint32`) that stays valid for the element's lifetime and silently ignores
calls once the node is retired and recycled (`Valid()`). When a window
closes, `windowHost.detach` and `engine.close` (`ui/window.go`) dispose the
root and layer reactive owners, drop `nodes`, `texts`, `tcache`, `ext`, and
the scenes, and release the GPU and software renderers so nothing of a
closed window is retained.

- **The surface.** With `platform.WindowOptions.Surface`, a backend creates
  a view MyGo draws in place of the webview: a layer-backed NSView on
  macOS, a `MyGoWidget` in a `GtkGraphicsOffload` on Linux (frames as
  GDK textures, see "Linux"), a child window of class `MyGoSurface` on
  Windows. `platform.Surface` gives its native handles (for a swap chain,
  a layer, or the widget and the DMA-BUF presenter), size and scale, and the refresh rate of the display
  showing it (`RefreshRate`: the screen's `maximumFramesPerSecond`, GDK's
  `gdk_monitor_get_refresh_rate`, the display mode's frequency from
  `EnumDisplaySettingsW`); asks for a frame (`RequestFrame`: a
  paused `CADisplayLink`, whose ticks draw frames that follow each other
  themselves while a frame after a pause draws at once, in the same pass
  of the run loop, from the backend's queue (`drawSoon`), as does the
  first frame of a window out of sight, which the link does not tick
  for (`platform.FirstFrameSurface`): a window made hidden draws it
  while hidden, which makes it ready to show, and a resize's
  when AppKit displays the view, before macOS 14 an `NSTimer` at the
  display's rate, `gtk_widget_queue_draw` or a tick callback of GTK's
  frame clock,
  `InvalidateRect`); presents
  pixels drawn on the CPU (`PresentPixels`: a CGImage as the layer's
  contents, cairo in the `draw` signal, `SetDIBitsToDevice` in `WM_PAINT`;
  on Linux `PresentDamage` too, with what changed);
  sets the cursor; and turns the input method on and off at the caret
  (NSTextInputClient, GtkIMContext, IMM32), with the text around it, up to
  512 runes on each side (`SetTextInput`). Everything else comes through
  `WindowHandler.SurfaceEvent`, in DIPs: frames, resizes, the pointer, the
  wheel, keys, text, compositions, focus, the edit roles of menus
  (`SurfaceCommand`), files dragged and dropped, and assistive technology.
  The back and forward buttons of a mouse come as the keys `KeyBack` and
  `KeyForward`, as do the keys of keyboards that have them: buttons 3 and 4
  of `otherMouseDown:` on macOS, and `swipeWithEvent:`'s swipes, left
  going back as in Safari, which touchpads swiping between pages send and
  mice's makers' software sends for their buttons (Logi Options+), buttons 8 and 9 and `XF86Back` and
  `XF86Forward` on Linux, and `WM_XBUTTONUP` (taken, so that
  DefWindowProc sends no `WM_APPCOMMAND` as well), `VK_BROWSER_BACK` and
  `VK_BROWSER_FORWARD`, and `WM_APPCOMMAND`'s browser commands on Windows.
  A key held down repeats as `KeyPressed` with `Repeat`, which the
  shortcut that takes it tells (`shortcutReg.repeat`,
  `Context.ShortcutRepeated`): `isARepeat` on macOS (and the current
  event's, for the Edit menu's commands that reach shortcuts), bit 30 of
  `WM_KEYDOWN`'s lParam on Windows, `KeyboardEvent.repeat` in browsers.
  GdkEventKey flags none, so the Linux surface notes the hardware
  keycodes held (`keysDown`, before the input method sees the key): a
  press of one held already, with no release between, is a repeat, as X11
  with detectable auto-repeat (which GDK turns on) and GTK's own repeat on
  Wayland send them.
  A key typed while the input method composes is the input method's
  alone, as Enter choosing a candidate: on macOS `keyDown:` sends no
  `KeyPressed` while there is marked text, as GTK's input method filters
  such keys on Linux and IMM32 makes them `VK_PROCESSKEY` on Windows.
  Nor does it send Backspace while an input method is on: the Korean one
  composes without marked text, replacing the syllable before the caret
  (`insertText:replacementRange:`), and takes a jamo back with Backspace
  the same way (한 → 하). A withheld key reaches the content when the
  input method passes it on (`doCommandBySelector:`), as Backspace with
  nothing to take back, in an empty input too.
  The guarantee is these filters' (in browsers, `isComposing`): a key
  that reaches the engine passed the input method, which may have left
  it with the composition still marked (IBus in sync mode gives one up
  with Escape and never empties the preedit), so the engine acts on
  every key it gets. A `Tester`, which has no input method, keeps a key
  pressed without Ctrl or Super from the content while the focus's
  client has marked text (`Tester.composingKey`), as macOS does, and
  leaves the composition be, so that `Compose` then `Key` shows what
  users get.
  A composition an input method gives up, as with Escape, goes: the
  Microsoft Japanese IME sends `WM_IME_COMPOSITION` with neither
  `GCS_COMPSTR` nor `GCS_RESULTSTR` then, which empties the marked text
  (`InputComposition.Cancel`) before `WM_IME_ENDCOMPOSITION` unmarks it.
  A composition the content does not take (`SurfaceEvent` returns false
  for `TextComposition`) macOS gives up (`discardMarkedText`, once
  `interpretKeyEvents:` returns), as the terminal leaves the dead key ´
  of Option-E that it sent as Alt, so that the next key is not composed
  with it.
  Input methods name what text and compositions replace in the text
  around the caret (`Replace`, `From`, `To`): NSTextInputClient's
  replacement ranges, GtkIMContext's `delete-surrounding`, IMM32's
  reconversion (`IMR_CONFIRMRECONVERTSTRING`). Files dragged over the
  surface (NSDraggingDestination, a GTK drag destination, an OLE
  `IDropTarget`) are `FileDragOver` events, whose answer the drag source
  shows, and a drop a `FileDrop`; files the content does not take go to
  `OnFileDrop`. On Linux the area takes the touchscreen's touches
  (`GDK_TOUCH_MASK`, in its `event` signal, before GTK's `touch-event`
  handler makes the first finger the mouse), and on Windows the surface
  takes a finger's `WM_POINTER` messages (`GetPointerType` `PT_TOUCH`,
  `fingerMessage` in `pointer.go`), of which `DefWindowProc` would make
  the mouse. Linux gives them to `platform.TouchGesture`
  (`internal/platform/touch.go`), which turns them into what the mouse
  and a touchpad do: a tap clicks where it landed, held still half a
  second it right-clicks; a finger moving past 8 DIPs scrolls
  (`Precise`) the content under it along with it, and two fingers zoom
  (`PointerZoom`) between them and scroll as their midpoint moves.
  Windows sends them as phones and browsers do: the first finger is the
  pointer, its `PointerDown`, `PointerMove` and `PointerUp` marked
  `Touch: true`, and two zoom (`PointerZoom`), ending the first's press
  as canceled. ui follows them with its touch engine (`ui/touch.go`),
  which pans, flings and long-presses, and leaves a slider to scrub; a
  window makes it as the first finger lands (`touchOnDemand`, set in
  `ui/touch_windows.go`), so that macOS and Linux apps link none of it
  and Windows windows keep the desktop's ways until a finger comes. On
  Linux button and motion events from a touchscreen are dropped once the
  area has had touches; on Windows the taken messages make none. Windows
  leaves to `DefWindowProc` a finger landing on an embedded web view,
  which gets the mouse it makes, and one landing on a drag region of a
  title bar the content draws, whose press moves the window
  (`StartDrag`): the surface asks the content as the finger lands
  (`platform.DragRegionAt`), which answers as `pointerDown` would find a
  press there (`engine.dragRegionAt`), but no for a drag region in or of
  a scroll container that can scroll, which the finger scrolls. A
  Windows finger's `WM_POINTERCAPTURECHANGED` ends its press as
  canceled (`PointerUp` with `Canceled`, then `PointerLeave`).
- **Assistive technology.** Once it asks for a surface's content, the
  backend sends `AccessibilityOn`, and after each frame the engine
  describes the window (`ui/access.go`) as a `platform.AccessTree`: nodes
  in pre-order with roles, names, values, ranges, states, bounds and
  actions. It makes the tree in memory it keeps from frame to frame (two
  trees, in turn) and tells it under `UpdateAccessibility` only where it
  differs from the last it told (`sameAccess`): a caret blinking or a
  color changing tells nothing. The walk takes each subtree nothing
  changed in from the tree told last (`ui/access_reuse.go`): nodes marked
  anything, and those holding them, are described again, as are subtrees
  entered otherwise, showing elsewhere, holding the focus, under a node
  whose role changed or holding a node that reads more than its own
  state; `MYGO_CHECK_ACCESS=1` has every tree made whole too and
  compared. Typing above 600 cells costs a reader 18 µs a key rather
  than 190. A backend keeps the tree it is told until the next. Backends keep a
  native object per node ID and tell the system what changed between
  trees, updating the objects in place when the tree has the same nodes
  under the same parents (as typing changes only a field's value):
  subclasses of
  `NSAccessibilityElement` and AppKit's notifications on macOS; on Linux
  objects implementing `GtkAccessible`, each with its `GtkATContext`,
  which GTK bridges to AT-SPI (the names below are GTK's, and AT-SPI's
  where GTK presents them otherwise); on Windows, UI Automation
  fragments, COM objects with control patterns, answering `WM_GETOBJECT`,
  with UI Automation's events. When the surface takes keyboard focus or
  accessibility first attaches, the backend reports the focused element
  after the surface, provided the surface still has the keyboard.
    What assistive technology does comes back as `AccessAction` events,
  which the engine performs as the pointer or the keyboard would.
  On Linux, the elements are objects of three GObject types registered
  as assistive technology first asks for the content (MyGoAccessible,
  and MyGoAccessibleText and MyGoAccessibleRange implementing
  `GtkAccessibleText`, GTK 4.14, and `GtkAccessibleRange`), with
  functions written into the interfaces' structures, those of later
  GTKs only where GTK's version has them, purego's callbacks made once;
  the content's widget overrides `get_first_accessible_child` to return
  the first. An element is kept by node ID while its type, role and
  parent stay (a `GtkATContext`'s role is fixed), and only the states,
  properties and relations that changed go to GTK, through
  `gtk_accessible_update_*_value`, as purego calls no variadic function.
  Elements are linked with `gtk_accessible_set_accessible_parent`, which
  realizes their contexts (not
  `gtk_accessible_update_next_accessible_sibling`, which drops a
  reference of the parent it does not hold, up to GTK 4.24); GTK tells
  of an element added or removed as its hidden state changes, which the
  first of an added subtree turns off as it is linked and the first of a
  removed one turns on as it goes. Text changes are GTK's
  `update_contents`, read before and after the text changes, caret and
  selection moves `update_caret_position` and `update_selection_bound`;
  a range of text's place on screen comes from GTK 4.16; the focus is
  the focused platform state (`gtk_accessible_update_platform_state`,
  GTK 4.18: before, the focus moving raises no event); assistive
  technology moves a caret or a selection from GTK 4.22. GTK gives
  objects that are not widgets no AT-SPI Action, EditableText,
  Selection nor Table, so assistive technology presses, focuses and
  types through the keyboard, and the object attributes it passes on
  are its own few (`level`, `posinset`, `setsize`, `keyshortcuts`,
  `placeholder-text`, `valuetext`). GTK names no generic element, as
  ARIA prohibits, so that a group with a name is GTK's group. A web
  view's page is inside the element standing for it: its WebKitWebView
  is the element's child (`gtk_accessible_set_accessible_parent`), and
  the `GtkFixed` of web views is hidden. The tests read the tree over
  AT-SPI, from a connection of their own to the accessibility bus, as
  Orca does.
  An element may add nodes of its own inside its node
  (`Element.AccessChildren`, public: `ui.AccessChild` is a key, a role,
  a label, a value, a description and a box relative to the element),
  after its node and before the elements inside it, as the lines of a
  diff, built only with the tree: their IDs mix the element's with the
  child's key (`childAccessID`, the high bit set, as no element's), so
  actions on them do nothing. A widget keeping its own text tells it
  with `Element.AccessText` (`ui.AccessText`: value, selection in
  runes, placeholder, runs, line boxes relative to the element), which
  `ui/editor` and `ui/richtext` use too, for a large text telling a part
  of it and where that starts (`Start`), by which `clientEditor.accessEdit`
  selects and replaces in that part; both convert at the boundary to
  `platform.AccessNode`, which stays internal (it is the backends' wire
  format: parent indices, IDs, actions, web views). Inside `ui`, widgets
  describe their node with the unexported `Element.access`; the module's
  own tests reach the node through `internal/uihook` (`Access`,
  `AccessTree`), and apps' tests read `Tester.AccessAll`. A text field
  says where its lines in view are
  (`AccessNode.LineBoxes`, by their index in `Value`), from which
  `platform.RangeBounds` finds where a range of UTF-16 units shows;
  lines end after their line feeds, as `platform.LineOfUnit` and
  `LineUnits` count them for AppKit's `accessibilityLineForIndex:`,
  `accessibilityRangeForLine:` and `accessibilityFrameForRange:` (with
  `AXInsertionPointLineNumber` and `AXVisibleCharacterRange`), as the
  Windows and Linux bridges take lines from `Value`; a run of lines
  collapsed has one box (`AccessLineBox.Count`), its diff separator's or
  its fold's line. A selection moving with the text unchanged posts
  `AXSelectedTextChanged` with WebKit's `AXTextStateChangeType`,
  `AXTextSelectionDirection` and `AXTextSelectionGranularity`
  (`platform.SelectionChange` judges them from the old and new
  selection), by which VoiceOver reads the line the caret went to at
  once rather than when it next polls the field.
  An element ignoring input (`IgnoreInput`: a field of the node, as
  the flags are all taken, and of its state, which the elements inside
  it inherit at commit) adds no hits nor stop of Tab and drops the focus,
  but stays in the tree, its presses counted as any other's; it offers no
  focus, nor the increments that go through the keys. One hidden from
  assistive technology (`AccessHidden`, a field of the node and of its
  inherited state, as `IgnoreInput`; inert ones count too) paints and
  takes input, but `accessElement` skips it with what is inside it, as an
  invisible one, its text names no ancestor (`innerText`), and its
  state drops what `AccessAction` sends it.
  One only unavailable (`AccessDisabled`, ARIA's aria-disabled, a
  field of the node and of its inherited state too) keeps
  `flagDisabled` off, and so its hits, its stop of Tab and its look,
  but its node is `AccessDisabled`, which the backends already map
  (`AXEnabled`, GTK's disabled state, AT-SPI's sensitive, UI Automation's
  `IsEnabled`), still `AccessFocusable`, with no actions but the focus
  and scrolling into view, and its state drops the others; UI
  Automation's `SetFocus` reaches a disabled element that offers the
  focus, as Chromium's does one aria-disabled.
  `AccessTree.Announcements` are texts to read out once
  (`Context.Announce`, toasts, routers): `AXAnnouncementRequested` posted
  on the application with a medium priority on macOS,
  `gtk_accessible_announce` (GTK 4.14), which AT-SPI carries as
  `Object:Announcement`, on Linux, and on Windows UI Automation's native
  `Notification` event (`NotificationKind_Other`): announcements use
  `NotificationProcessing_All`; where the API is absent, Windows 10 before
  1709 uses a polite live region at the end of the tree and raises
  `LiveRegionChanged`. Alerts always use an assertive live region.
  Statuses, as toasts, are polite live regions too (`LiveSetting`).
  Widgets of an app's own set what the bases set with element methods
  (`Checked`, `Mixed`, `Expanded`, `Value`, `Range`, `Level`,
  `ActiveDescendant`, `Busy`, `Current`, `AutoComplete`,
  `PositionInSet`). `AccessSelected` is `Selected` without its accent
  background and text color: it sets the same state (`checked`, which
  is `AccessChecked`, read as selected on tabs, options, rows, cells and
  tree items), so every bridge, a table's or a grid's choice of cells
  and rows included, reads it as it reads `Selected`'s. `PositionInSet`
  (`accSet`, aria-posinset and aria-setsize, each 0 for not given) wins
  over the `setPos` and `setSize` the bases give their items, which
  count those built, but not over a List's rows, whose place among all
  its rows also places them in their table on macOS and Windows. `Busy`
  (`AccessBusy`, ARIA's aria-busy) is WebKit's `AXElementBusy`, with `AXElementBusyChanged`, on
  macOS, GTK's busy state, and `busy=true` in UI Automation's
  AriaProperties; `Current` (`AccessNode.Current`, aria-current's
  kinds) is WebKit's `AXARIACurrent`, the active state on Linux, as
  Chromium's (GTK has no attribute of its kind), and `current=page` in
  AriaProperties. Both
  bring a generic element into the tree as a group, as ARIA's global
  states do. `AutoComplete` (`AccessNode.AutoComplete`,
  aria-autocomplete's inline, list and both; none writes nothing) is
  WebKit's `AXAutocompleteValue`, answered through
  `accessibilityAttributeValue:`, GTK's autocomplete property, which
  AT-SPI shows as the supports-autocompletion state alone, and
  `autocomplete=list`
  in AriaProperties, which UI Automation has for ARIA's properties
  without one of its own: Core-AAM maps nothing in UI Automation nor in
  AX API, and Chromium nothing in UI Automation; `Combobox`,
  `Autocomplete` and a `TokenField` with suggestions or a `Query` set it
  to list.
  `RoleDescription` (`AccessNode.RoleDescription`,
  aria-roledescription) is AppKit's `accessibilityRoleDescription`,
  which elements override, GTK's role-description property (which GTK 4.24
  does not pass on) and UIA's
  LocalizedControlType; `Controls` (`AccessNode.Controls`, the IDs of
  the elements, aria-controls) is `AXLinkedUIElements`, GTK's controls
  relation, AT-SPI's `controller-for` with `controlled-by` back, and UIA's
  ControllerFor; `DescribedBy`
  (`AccessNode.DescribedBy`, aria-describedby) adds the text of the
  elements to `Description` (their Label, else the texts inside them,
  hidden or not, joined by spaces, after the element's own), and is UIA's
  DescribedBy beside FullDescription, and no relation on Linux, where GTK
  would describe the element with the descriptions of those elements
  rather than their text; AX API has no relation for it,
  only the text in `AXHelp`. `ErrorMessage` (`AccessNode.ErrorMessage`,
  aria-errormessage) is given only while the element is invalid
  (`Invalid` sets `AccessInvalid` alone, or `Error`), puts the text
  first in `Description`, as `Error` does its message, and is WebKit's
  `AXErrorMessageElements`, answered as `AXInvalid` is, GTK's
  `error-message` relation with `error-for` back, and UIA's
  ControllerFor, as Core-AAM maps it; UIA also raises
  IsDataValidForForm and FullDescription changing, as a field turns
  invalid as it blurs. `Orientation` (aria-orientation) sets
  `AccessVertical` or `AccessHorizontal` on any element: `AXOrientation`,
  GTK's orientation, AT-SPI's vertical or horizontal state, and UIA's
  Orientation, a slider and
  a separator across unless told, others without one. `Search` on a
  text input sets `AccessSearch`: `AXSearchField`, GTK's search box
  (AT-SPI's entry), UIA's Edit with
  "search box" and the searchbox AriaRole. `RoleDeletion` and
  `RoleInsertion` (ARIA's deletion and insertion) are `AXGroup` with
  `AXDeleteStyleGroup` and `AXInsertStyleGroup`, GTK's labels, as GTK has
  no roles of them, and UIA's Text named
  "deletion" and "insertion". `RoleTabPanel` (ARIA's tabpanel, the
  content a tab's `Controls` points to) is `AXGroup` with the role
  description "tab panel", GTK's tab panel (AT-SPI's panel), and UIA's
  Pane with "tab panel" and the
  tabpanel AriaRole; `HasPopup`
  (`AccessNode.HasPopup`, aria-haspopup) is `AXPopupValue`, answered as
  `AXInvalid` is, with `AXShowMenu` pressing the element, GTK's has-popup
  property (the has-popup state, of no kind), and UIA's ExpandCollapse
  with `haspopup=` in AriaProperties; `Sort` sets a header's
  `AccessSortAscending`, `AccessSortDescending` or `AccessSortOther`
  (GTK's sort property, which GTK 4.24 does not pass on, UIA's ItemStatus
  and `sort=` in AriaProperties,
  AppKit's unknown direction). A cell (`RoleCell` or a header) that
  `Checked` or `Selected` marks is `AccessSelectable`, chosen while
  `AccessChecked`, as ARIA's gridcells with aria-selected, and the
  table around it `AccessSelectable` too: `AXSelected` and the table's
  `AXSelectedCells` (with `AXSelectedCellsChanged`), GTK's selected state
  (selectable and selected) rather than checked, UIA's SelectionItem in
  the
  table's Selection. `RoleNavigation`, a landmark (`Breadcrumbs`), is
  `AXGroup` with the subrole `AXLandmarkNavigation`, GTK's navigation
  (AT-SPI's filler), and UI Automation's Group with the navigation
  LandmarkType and AriaRole. Native UI in browsers has no accessibility
  tree yet (`UpdateAccessibility` is empty in `internal/web`), so there
  is no ARIA to map them to. The other landmarks, live regions and rules
  map as WAI-ARIA's Core Accessibility API Mappings do: `RoleRegion` is
  one only with a name (a group without), `AXLandmarkRegion`, GTK's region
  (a filler), and UIA's custom LandmarkType;
  `RoleForm` is one only with a name likewise (a group without),
  `AXGroup` with `AXLandmarkForm`, GTK's form, and UIA's Group with the
  form LandmarkType;
  `RoleSearch` is `AXGroup` with `AXLandmarkSearch`, GTK's search (a
  form), and UIA's Group with the search LandmarkType;
  `RoleMain`, `RoleBanner`, `RoleContentInfo` and `RoleComplementary`
  are `AXGroup` with `AXLandmarkMain`, `AXLandmarkBanner`,
  `AXLandmarkContentInfo` and `AXLandmarkComplementary`, GTK's main and
  banner (fillers) and groups, as GTK has no roles of the other two, and
  UIA's
  Group with the main LandmarkType, or the custom one named "banner",
  "content information" and "complementary";
  `RoleArticle`, no landmark, is `AXGroup` with `AXDocumentArticle`, GTK's
  article, and UIA's Group named "article";
  `RoleLog`, `RoleTimer` and `RoleAlert` are `AXGroup` with
  `AXApplicationLog`, `AXApplicationTimer` and `AXApplicationAlert`,
  GTK's log, timer and alert, and UIA's Group named "log",
  "timer" and "alert"; `RoleSeparator` is `AXSplitter`, GTK's separator
  and UIA's Separator, vertical when taller than wide (`AccessVertical`,
  with `AXOrientation`, GTK's vertical orientation and UIA's Orientation);
  `RoleRowHeader` is `AXCell`, GTK's row header and UIA's HeaderItem,
  named by its content but keeping what is inside it, as a cell does
  (ARIA's rowheader is not children-presentational).
  Live regions (`AccessRole.Live`) say how they are read: `AXARIALive`,
  `AXARIAAtomic` and `AXARIARelevant`, answered as `AXInvalid` is; UIA's
  LiveSetting; nothing on Linux, as GTK has no attributes of live regions.
  Screen readers read
  the platforms' live regions in web content alone (WebKit's and
  Chromium's `AXLiveRegionChanged`, Orca's web scripts), so the engine
  reads them out itself (`ui/access_live.go`): it compares each frame's
  tree with the last, announces what a log that showed gained, joined
  for each log, and puts the text an alert shows that no alert showed
  in the last tree into `AccessTree.Alerts`, which interrupt:
  `AXAnnouncementRequested` with a high priority, GTK's announcements with
  a high priority, and
  an assertive live region beside the announcements' on Windows. On phones
  both are the host's `Announce`, an alert's with `Interrupt`: on iOS
  announcements of a low priority, which wait for what VoiceOver is
  reading as those of no priority do not, and of a high one, and on
  Android an alert's after `AccessibilityManager.interrupt`. Alerts
  are told apart by their text, as an element's ID shifts when others
  appear before it; the tree assistive technology first gets, and a log
  first showing, read nothing out. Menus drawn in the window are AppKit's `AXMenu`,
  `AXMenuBar` and `AXMenuItem`, whose choice shows as
  `AXMenuItemMarkChar` (answered through `accessibilityAttributeValue:`,
  as `AXInvalid` is), GTK's menu, menu bar, menu item, and menu items with
  a check box and a radio, and UI Automation's Menu, MenuBar and MenuItem,
  with
  Toggle for the items showing a choice; headings are WebKit's
  `AXHeading`, whose value is their level, GTK's heading with the `level`
  attribute, and UI Automation's Text with `HeadingLevel`. A vertical
  slider says so (`AccessVertical`: `AXOrientation`, GTK's vertical orientation,
  UI Automation's Orientation). A range's step, how far the keys move
  its value (`AccessNode.Step`), is UI Automation's SmallChange (and
  LargeChange at least as much); GTK and AppKit have none: a value set
  through GTK's `GtkAccessibleRange` moves the range a step toward it, and
  AppKit's increments go through the keys. A read-only text input is
  `AccessReadOnly`, without `ActionSetValue`; a text box of your own (`Role(RoleTextField)`
  with no editor of MyGo's) says so through `ReadOnly` and `Multiline`
  (aria-readonly, aria-multiline). `ReadOnly` is reported by the roles
  aria-readonly is for, on elements without a widget of MyGo's behind them:
  text box, combo box, check box, switch, slider, stepper, radio group,
  list box, grid and tree grid, and the cells and headers inside a grid or
  tree grid (`reportsReadOnly`, the nearest `tabular` ancestor decides; a
  table's cells do not have it). Such a node has no `ActionSetValue`,
  `ActionIncrement`, `ActionDecrement` (nor `ActionPress` on a check box
  or switch); GTK's read-only property is AT-SPI's read-only state on any
  role with `AccessReadOnly`, UI Automation's `IsReadOnly` follows the
  state, and
  AppKit's `AXValue` is not settable. AppKit finds an element's
  value settable when its class overrides the setter, whatever
  `isAccessibilitySelectorAllowed:` says, so elements answer the older
  `accessibilityIsAttributeSettable:` themselves, as AppKit would but for
  that value: `NSAccessibilityElement` has no implementation to call.
  The keys that press or focus an element (`KeyShortcuts`, ARIA's
  aria-keyshortcuts) are formatted as `ui` writes a menu's shortcuts
  (`shortcutText`) as the view builds, so that an app not giving any
  links no formatting, and reach the backends as one string
  (`AccessNode.KeyShortcuts`): WebKit's `AXKeyShortcutsValue`, answered
  through `accessibilityAttributeValue:`, GTK's key-shortcuts property,
  the `keyshortcuts` object attribute, and UI Automation's
  `AcceleratorKey`, as Chromium's.
  The rows of a `List` (list items) and a `Table` (rows) are named by
  their content and say which of all the rows they are (`PosInSet`,
  `SetSize`, the list giving its total), as only those in view are built;
  rows built beyond the view are `AccessOffscreen`, and what is in a scroll
  container scrolls into view on request (`AccessScrollIntoView`), a row
  of a list by its place, which builds it. A list choosing rows has the
  focus for them: the tree's `Focus` is the chosen row while the list has
  the keyboard focus, so the arrows are read as they move the choice, and
  focusing a row chooses it, as screen readers expect of an active
  descendant. On macOS, lists are tables (`AXTable`) of rows
  (`AXTableRow`), as AppKit's, with `AXIndex`, `AXRowCount`,
  `AXVisibleRows`, `AXSelectedRows` and `AXSelectedRowsChanged` (a
  list without a `SetSize` or `RowCount` of its own counting as many rows as its
  items' `SetSize` says, if more than it holds), and
  `AXScrollToVisible`, an action of AppKit's older API, which elements
  then answer for all their actions; on Linux, a list choosing rows is
  GTK's list box, its rows selectable and selected and carrying the
  `posinset` and `setsize` object attributes (as any item's), without
  AT-SPI's Selection nor scrolling, which GTK gives no object that is not
  a widget; on Windows, rows have `PositionInSet`,
  `SizeOfSet`, `IsOffscreen`, `SelectionItem` (raising `ElementSelected`)
  in their list's `Selection`, and `ScrollItem`. A list choosing several
  rows is `AccessMultiselectable` (GTK's multi-selectable property, UIA's
  `CanSelectMultiple`, rows then raising `ElementAddedToSelection` and
  `ElementRemovedFromSelection` unless chosen alone), and its focus is on
  the row last chosen. `RoleListBox` and `RoleOption`, a list box of an
  app's own (ARIA's `listbox` and `option`), are `RoleList` and
  `RoleListItem` with `AccessSelectable`, as a `ComboboxBase`'s popup and
  its options (`choosesItems`, `flagChoosable`) and a `SelectBase`'s
  are, so the bridges show them as the lists above, selected with
  `Checked`; unlike `flagChoosable`'s rows, they take the focus only
  when `Focusable`. A `SelectBase`'s options are selected while
  highlighted, the trigger's `ActiveDescendant` the one highlighted, as a
  native select's popup: assistive technology focusing one
  (`focusHighlights`) notes it on its state (`focusAsked`), which the
  select highlights as it builds it, rather than clicking it, which
  would choose it. Grids and tree grids (`RoleGrid`, `RoleTreeGrid`)
  are tables to the backends (`AccessRole.Tabular`), whose rows a `List`
  shown as one makes rows rather than list items; a row of an app's own
  saying whether it is chosen (`Checked`, `Selected`) is
  `AccessSelectable`, as is the table or grid holding it, which holds
  its cells' choice too. The counts and indexes an app gives a grid built only where it shows (`RowCount`,
  `ColCount`, `RowIndex`, `ColIndex`, ARIA's aria-rowcount and the like)
  go to WebKit's `AXARIARowCount` and the like, and the rows' `AXIndex`
  and the table's `AXRowCount` where `PosInSet` and `SetSize` say
  nothing; to GTK's row and column counts and indexes, which GTK 4.24 does
  not pass on to AT-SPI (it gives objects that are not widgets no Table);
  and
  to UI Automation's `Grid`, `GridItem`, `Table` and `TableItem`
  patterns of tables and their cells (`uia_grid.go`), which count from 0
  as the app gave them, else as rows say which of all they are after the
  header rows above them, else by what is built, found as a client asks;
  their `RowHeader`s are the `Table` pattern's row headers. A cell's
  `ColumnSpan` and `RowSpan` (`node.cellSpan`, from the layout's
  `gridCell`, whether or not its row is a grid) are `AccessNode.ColSpan`
  and `RowSpan` (aria-colspan, aria-rowspan): the lengths of its
  `AXColumnIndexRange` and `AXRowIndexRange` (`placeCells`, which puts
  the next cell after the columns it covers), GTK's col-span and row-span
  relations (not passed on either), and `GridItem`'s `ColumnSpan` and
  `RowSpan`,
  `Grid.GetItem` finding the cell at each place it covers.
- **The connection.** `content.go` attaches the content to its window
  through `internal/surface.Conn`, which carries the surface and, as
  functions, what the content needs of the app (the clipboard, dragging
  the window, the appearance, the room of a hidden title bar's controls,
  opening URLs, context menus), so `ui` imports neither
  `mygo` nor a backend, and an app without native UI links none of it.
  `Window.Update` and `Invalidate` coalesce redraws asked from any goroutine
  into one frame on the main thread, which `Conn.Changed` wakes the engine
  for. Page methods return `errNoPage` or do nothing.
- **Reactive core** (`internal/reactive`, `ui/reactive.go`, `ui/boundary.go`,
  `ui/resource.go`, `ui/flow.go`). State lives in a fine-grained push-pull
  signal graph used exclusively on the UI thread (off-thread callers write
  through `Context.Post`):
  - *Primitives.* `Signal[T]` (`NewSignal`, `NewSignalFunc`) holds mutable
    state and skips notification when equal (`==` or a custom comparator).
    `Memo[T]` (`NewMemo`, `NewMemoFunc`) caches derived values lazily, checks
    an epoch/version on reads, cuts off downstream propagation when its new
    value equals the old one, and is writable via `Memo.Set` (overriding the
    value until an upstream dependency changes). `Effect` runs side effects;
    `Binding[T]` (`reactive.Bind`) is a specialized effect that reads tracked
    and writes untracked only when the value changes, backing reactive element
    properties (`StringValue`, `BoolValue`, `FloatValue`, style attributes —
    plain values create no binding). `Watch[T]` (`ui.Watch`, `ui.WatchFunc`)
    splits tracking into two phases: a tracked `compute` phase with equality
    cutoff and an untracked `apply(v, prev)` phase whose owned children and
    cleanups are disposed before `apply` runs again. `Selector[K]` maintains
    per-key boolean signals updated in a depth `-1` pre-effect (so selection
    moves wake two readers instead of N, and unread keys self-delete via
    `node.unwatched`); `Set[K]` provides the same per-key tracking for
    multi-selection alongside an `all` signal for `Len` and `Keys`.
  - *Flush queue and owners.* Every memo, effect, binding, watch, and child
    scope belongs to an `Owner` (`NewOwner`, `NewRoot`). Writes mark direct
    subscribers dirty and enqueue them into a bucketed queue indexed by
    owner depth (`heads`/`tails` at `depth+1` with a `low` cursor).
    `reactive.Batch` (internal; apps have none, as in Solid 2) and
    `reactive.Handle`, which runs an event handler untracked and unowned,
    defer flushing until the outermost batch or computation completes
    (`ui.Flush` drains sooner), then
    drains buckets shallowest-first so parent scopes run before (and can
    dispose of) their children, and memos recompute in turn and notify
    downstream only if their version changed. Re-runs reuse dependency
    `link`s in order from a free list with zero allocations in steady state,
    and `maxReruns` (10,000) halts infinite effect cycles. `Owner.Dispose`
    tears down owned nodes and runs `OnCleanup` callbacks in LIFO order
    (compacting dead entries in `Owner.own`).
  - *Statuses, after SolidJS 2* (`internal/reactive/async.go`). A node has
    a `status` beside its flags: an `Async[T]` is `notReady` until its
    first `Resolve` and `errored` after a `Reject` (its error kept in
    `rt.errs`, off the node). A tracked read of such a node panics with a
    zero-size `notReadyPanic` or the `*AsyncError`: a memo recovers it and
    takes the status (clean, keeping its dependencies, so it recomputes as
    the source lands), and an effect, binding or watch recovers it in
    `catch`: not ready, it is `held` (applies nothing, keeps what it
    showed) and its nearest `Boundary.Wait` is told; an error marks it
    `failed` and goes to the nearest `Boundary.Fail`, as a panic does.
    When it next runs through, `settled` tells `Ready` or `Recover`, which
    is how `ui.Loading` reveals and `ui.Errored` heals by itself; a failed
    memo settles too once no effect reads it (`settleUnread`);
    `Node.Retry` (an Errored's reset) asks failed asyncs again
    (`OnRetry`) and reruns. The read path pays one byte test when nothing
    is pending. `IsPending(fn)` runs fn under a probe node and follows the
    `pend` signal of each async read, through memos; `ui.Async[T]`
    (`ui/async.go`, `NewAsync`, `NewAsyncFunc`) drives one from a `Watch`
    on its key, running the fetch on a goroutine with a context canceled
    on a new key or disposal, dropping superseded results by a sequence
    number, and posting them back. `NewAsyncSource` gives a `ui.Async[T]`
    the app drives itself, for a cache or a subscription: what is resolved
    before the first read never holds a reader. `Retry` collects the failed
    asyncs before it asks any again, as an `OnRetry` may resolve and flush
    at once, changing the links it walks. `Owner.SetBoundary` (`ui.Errored`,
    `ui.Loading`, in `ui/boundary.go`) and `Owner.OnError`/`Owner.Throw`
    route failures. Writes under an owned scope (a component's body, an
    effect, a memo or a binding; not a watch's apply or a handler, and
    `Untrack` does not exempt them) call `reactive.WriteInOwnedScope`
    unless the signal opted in (`Signal.OwnedWrite`, the `writable`
    status bit); reading a signal with an active owner but no observer
    (e.g., directly in a component body) calls `reactive.UntrackedRead`,
    as does the app reading a window value that is read like a signal
    (`Context.Theme`, `Preferences`, `Zoom`, `Modifiers`, `Direction`:
    `readWindowValue` in `ui/tracked.go`) there; package ui's own reads,
    as it makes its widgets, are not reported.
    Development builds' inspector and `Tester` (`Untracked`,
    `OwnedWrites`) report both with the caller's file and line, and a
    `ui.Watch` or `ui.Effect` whose first run read nothing tracked
    (`Watch.Static`, `Effect.Static`), which nothing will run again
    (`StaticEffects`); bindings of properties are not reported, as a
    function of values fixed at creation is fine there.
    Using the graph on a goroutine breaks its lists, and the panic comes
    later, in a flush or disposal that did nothing wrong. So every write,
    and every read outside a computation, asks `reactive.UsedOffMain`,
    which the inspector answers with the backend's `IsMainThread`, once a
    window shows, and logs and lists the goroutine's place. A read while a
    computation runs is not checked, to keep that path as short as it is.
    A memo disposed with its owner keeps its last value, and `mark`
    skips it, so its readers never run for it again. A read of one
    (`Memo.Get`, which takes its slow path for a disposed memo, or
    `Peek`) calls `reactive.DisposedRead`, and a memo disposed with
    readers is kept (`gone` in `internal/reactive/disposed.go`, only
    while `reactive.DisposedDepended` is set) until no `Dispose`,
    batch, flush or computation runs and any enclosing teardown (such
    as a window closing) finishes, when each reader still not going
    calls `DisposedDepended`: a teardown that took the memo and its
    readers together reports nothing. Reads in a disposal (cleanups)
    and by a reader that is disposed or playing its Exit are not
    reported. An exiting reader's surviving dependencies are checked
    again if it returns before the animation ends. `NodeFunc` gives the function
    of the memo and of the reader, whose place the reports name
    (`ui/disposedmemo.go`: `Tester.DisposedMemos`, and the
    inspector's Issues). Untagged builds without the hooks don't collect
    reports. `mygo_noinspector` compiles out the diagnostic checks.
  - *Stores* (`internal/reactive/store.go`, `reconcile.go`; aliased as
    `ui.Store`). A store is a tree of nodes, each with a version: the
    root, the `Field`s readers made (lenses, `func(*T) *E`, kept in their
    parent's `kids` and removed with their owner) and, under a store of a
    slice, `ForStore`'s view (`reactive.View`, the `StoreView` that `forStoreList`
    in `ui/each.go` is) whose rows' nodes are its elements. `Update`
    runs the draft on the live value and then diffs the nodes that exist:
    a node of a flat type (no pointer, slice, map, interface, channel or
    func, judged once per type with `reflect`, never `Type.Method`)
    compares a copy it kept with `==`; a pointer to one compares what it
    points to with a comparer built from the layout (`equalFunc`); any
    other type bumps on every Update reaching it, its `Select` memos
    cutting off. A node's own `Update` diffs its subtree and calls
    `touched` up its parents, which rediff its siblings: one may be found
    through what was written, as the item an index picks. `ForStore`'s
    view compares the slice's keys with its rows': unchanged, it diffs
    each row's node; changed, it notifies a shape signal and `ForStore`
    places the rows again, keeping the nodes of the keys that stay. Until
    it has, no Update diffs them, and a node under one tells its parent of
    an `Update` of its own even when its value is what it was told last
    (`moving`). A row made while the rows are placed may change the slice:
    they are placed as it is then, and once more. `ForStore` is `For` with kept
    rows, apart from it so that apps whose `For`s show values link none
    of the store (each `For` instantiation would otherwise grow by about
    26 KB). With
    `reactive.StoreWrittenOutside` set (inspector, `Tester.StoreWrites`),
    `Update` first checks that no node's part changed since it was told
    (a write outside `Update`).
  - *Control flow, resources, and implicit parent stack.* Structural updates
    use `kindGroup` nodes (`ui/flow.go`, invisible layout-transparent groups
    flattened by `firstKid`/`nextKid`, like CSS `display: contents`): `Show`
    (driven by `Watch`), `For` (keyed rows, each with its own `Owner` and
    group, reconciled from the end so unchanged suffixes never move), and
    `Dynamic` (a re-running effect: each run after the first builds in an
    owner and a scaffolding group of its own, kept only once it ran
    through, so a run that reads an async not ready or panics leaves what
    showed; meanwhile `engine.replacing` makes the old elements count as
    leaving for `Transition.AfterExits`). Testers and windows with
    developer tools count what each run made anew (`ui/remakes.go`: a
    `remakeLog` held by a Tester's host or the inspector, reached by
    `engine.remakeLog` behind `inspectorBuilt`, so builds without the
    inspector link none of it and other windows pay a nil test per
    boundary and per frame): `dynamic.rk` names the
    call site, `leaving` counts each child of what showed before it
    departs, as at once or playing its `Exit` by its flags after, and
    the frame's end counts what the group holds then, so the rows a
    list mounts as it lays out are the boundary's. A run of a frame
    inside another's group is marked `Inside` it, whose count holds its
    nodes. A `DynamicOn` key that changed while printing the same
    (`%#v`, on the 1st, 2nd, 4th, 8th... change of a place) is a hint
    of a key equal by identity alone. `ui.Loading` and `ui.Errored`
    make their content in one group and their fallback in the next,
    hiding the content (`flagHidden`) while the fallback shows. While
    views mount or `Children`, `Show`, `For`,
    `Dynamic`, layers, and virtual rows build, `Context.in` pushes the active
    `*Context` and target parent onto `current`/`top` (`ui/engine.go`), and
    `Context.enter` pushes it during handlers, effects, watches, timers,
    posted closures, and frames. Element constructors load `top` inline via
    `here()` and panic with the caller's name (`madeOutside`) if called
    outside a view.
- **Node store** (`ui/node.go`, `ui/engine.go`). All elements of a window live
  in a flat slice `engine.nodes []node` indexed by `nodeID` (`uint32`, `0` =
  none), linked intrusively by `parent`, `first`, `last`, `prev`, `next`
  indices with a per-slot `gen uint32`. `node` contains **no Go pointers**,
  keeping the element tree out of Go's GC scan. Data only some nodes need
  lives in parallel side tables indexed by `nodeID`: `texts []string`,
  `tcache []textCache` (cached `*text.Layout`, wrap width, `text.Style`, and
  color; `engine.shape` in `ui/text.go` calls `text.System.LayoutFrom` to
  re-break lines without reshaping when only width changes), and sparse
  `ext []*nodeExt` allocated on first use (`engine.x`) for event handlers,
  accessibility labels/roles/values, scroll and overscroll offsets, `virt`,
  `motion`, `content`, `material`, `fx`, `owner`, and widget state. Removing a
  node (`remove`/`retire`) marks `flagRemoved`, disposes any `x.owner`, runs
  `x.gone`, clears hover/focus/press, and appends it to `retired`;
  `engine.recycle` frees retired slots after the frame presents, bumping `gen`
  so stale `Element` handles cannot alias recycled nodes. A window out of sight
  draws no frame, so the first node retired outside a frame asks whether the
  window shows; if not, the host frees the retired nodes once idle
  (`engine.tidy`, from `windowHost.idle`). At idle, any window then rests its
  style table (`engine.restStyles`): it sweeps, and where over half of the
  table is free, packs the styles held low (`compactStyles`), moving the ids
  their holders keep (`engine.eachStyleID`), and cuts the free end off.
  Besides elements and their layers, the walk visits widgets, views and
  gestures implementing `styleHolder`. These keep styles such as a list's row
  styles, a toolbar's and each drag source's `DragLook`. The dragger also keeps
  the active copy's look, since the source can change its look during a drag.
  The window never rests its style table inside a frame,
  an event's handling or a remaking, nor with layers left to merge (a later
  idle rests instead), and not while the inspector keeps ids of its edits. The walk
  passes each id to `styleTable.keep`, a method, so that a frame's sweep
  allocates nothing. Ids of a slot moved kept elsewhere name no style
  after: the table takes a new serial, which a bundle's id and a binding's
  last (`restyled`) carry, and the ping-pong slots start anew where their
  element holds neither, whatever the slot's generation comes round to.
- **Moves** (`ui/reparent.go`). `Element.ReparentTo` and `ReparentBefore` unlink
  a node and insert it under another parent, or before a sibling there, keeping
  its node, state and bindings; a failed move changes nothing. They check
  everything first: one window, one top (the view or a layer) and not its root,
  no text run nor group moved (nor a text as parent), no cycle, parents alive,
  and no ancestor playing an Exit. Both parents must share the nearest
  lifetime boundary (`groupBoundary` in `node.grp`), managed container, or
  view or layer root. These checks follow the tree. Bindings created in
  another scope through `Children` still end with that scope.
  Mark subtrees whose contents can be replaced independently, such as a
  reactive Show branch, each For row and both runs of a Dynamic while the
  next is built. Static Show groups need no boundary. These bits leave owner
  disposal alone and require no nodeExt per row. Managed children
  (`groupManaged`, as in a Table, Form, virtual list or Placer) stay put
  even through transparent groups. The container itself can move as a unit.
  A container may also answer for its
  own children: `childReleaser` refuses a move out, `childAdopter` refuses one
  in or picks the place (a Toolbar keeps its overflow button last), and
  `childMoved` hears of moves of anything below it (a toolbar takes its look off
  what leaves and puts it on what comes, and drops what leaves its overflow
  menu). A focused control keeps focus while the ancestors that gained or
  lost it update their FocusWithin styles and readers, unless it is now
  in a disabled, hidden, invisible or inert element, which takes the focus off
  it; a disabled one ends a press on it too. If the pointer was on it, the next
  frame hovers the ancestors it has now (`hoverLost`). That frame lays it out
  and paints it where it now is.
- **Style attributes** (`style`, `internal/styleattr`, `ui/styleattrs.go`).
  An app styles an element with attributes of package `style` (imported
  as `s`): `s.Width(240)`, `s.Hover(…)`, `s.When(cond, …)`, bundles made
  with `s.Of`, given to `Element.Style(attrs ...s.Attr)` in order, later
  ones winning. An `s.Attr` is four words, `styleattr.Attr{op, a, b, p}`:
  an `*Op` (its name, kind, the unit and offset it writes, and its
  `Decode`, `Eval` or `Bind`) and its value, in the words or behind `p`.
  Constructors tell constants apart by a nil `*V`: they pass
  `any((*V)(nil))`, which boxes nothing, and the address of their value
  to their kind's one function (`lenOf`, `colorOf`, `number`), so that a
  constant attribute allocates nothing and each instantiation, one per
  GC shape, is a call; they name an op's `Eval` only in the cases of
  functions, signals and memos, after, which an instantiation for a
  constant leaves out, so that an app links an attribute's reactive code
  only if it gives one. Values held in the words (lengths, numbers,
  flags, enumerations, colors) decode through `styleattr.PutWords`,
  which writes as many bytes as the unit holds; the others have a
  `Decode` of their own. Kinds: a plain property
  decodes into the resolved style; a bundle (`s.Of`) is decoded once,
  where it is made, into a `styleattr.Mem`, the resolved style's layout,
  or keeps its parts when some change; a state holds a bundle of
  constants; a reactive attribute, `s.When` and `s.Dynamic` each make one
  binding, writing a layer of the app's style (`x.layers`,
  `ui/stylelayers.go`). Run again in a flush, the binding of a layer
  among others sets it and leaves the layers to merge as the flush ends
  (`engine.queueLayer`, `reactive.AfterFlush`): an element whose
  properties change together, as an animation's each frame, merges and
  restyles once, not once for each. Such a layer's value is a style of
  its own that the binding changes in place (`styleTable.own`), which
  no hash finds, rather than a style made each time it runs; a live one (`ui.LivePose`, `ui.LiveOpacity`)
  mounts on the paint path, with no binding for an animated value.
  `engine.applyStyle` decodes constants itself and hands the others to
  their op's `Bind`, which for the attributes of package `style` calls a
  method of `styleattr.Host` (`BindEval`, `BindWhen`, `BindDynamic`,
  implemented by `ui.styleHost`, the window's `Context`): the linker
  keeps a method only where a call of it is, so an app links the
  binding of a kind of attribute, and `reactive.Bind`'s instantiation
  for it, only if it makes one. Nesting that cannot work (a state in a state, a value
  that changes in a state or in `s.When`) panics where the attribute is
  made, and `mygo vet` (`internal/uivet`) reports it.
- **Interned styles** (`ui/style.go`). What attributes resolve to is the
  unexported `cstyle`: its properties, and a mask of the **units** set
  (a property, or a side of edges and a part of a pose, which set
  apart), so that zero means zero: merging copies the units set, and
  code that tells a zero set from none (gaps, the inheritance of text)
  asks `has`. `internal/styleattr/units*.go`, the table of units (an
  offset, a size and a kind each, six bytes; their names in `UnitNames`,
  which only the inspector and tests read) and the layout `Mem` shares
  with `cstyle`, is generated from `cstyle` by `go test ./ui -run
  TestStyleUnits -update`: `units.go` what every target shares,
  `units64.go` and `units32.go` the offsets on 64-bit and on 32-bit
  targets (386, arm), whose pointers are smaller, both written on any
  host from `cstyle` laid out as gc lays it out there. Each window's
  `styleTable` interns every distinct style to a `uint32` ID; a bundle keeps its id in
  `Bundle.Cache`, with the table's `serial`, so that giving an element a
  bundle looks nothing up. `node.base` holds a widget's base style,
  `node.style` merges the app's layers over it, and `node.rstyle` caches
  the resolved style with active interaction states (`Hover`, `Pressed`,
  `Focused`, `Disabled`, `Checked`) merged in `styleTable.resolved`. The
  table tells styles apart by their bytes, not field by field:
  `styleLayout` (made from `cstyle`'s type with reflect, once) knows
  where its padding is, which `canon` zeroes, and its strings, which
  compare and hash by their text; `cstyle.hash` folds the words into
  eight lanes. Pointers (states' styles, gradients, `Shadows`)
  compare by address. Styles equal field by field but whose bytes differ
  (+0 and −0, which is all) take two ids and diff to nothing. `cstyle`
  cannot be compared with `==` (a `[0]func()` field): the compiler would
  otherwise make an equality function of its 140 fields, kilobytes, for
  it and each type holding one; code compares with `cstyle.equal`.
  Applying a style mostly skips even that: `recent` holds the last four
  ids interned, which a style the same to the byte finds with one memory
  compare, and `pairs` caches by their two ids the merges of layers
  (`styleTable.merged`), the compositions of base and app styles
  (`engine.composeStyle`, cleared when the theme's spacing changes) and
  `styleDiff`'s results, so that a thousand rows given one style, or the
  same binding's value, repeat none of the work. Sweeps clear both; a
  sweep never cuts or remakes the table's arrays, which only a window at
  rest does (`restStyles`, under the node store). When a
  style or state changes, `restyle`
  diffs the old and new resolved styles (`styleDiff`) and marks only the
  required dirty bits: color/background/radius/shadow/opacity/pose changes
  mark `dirtyPaint` (updating cached text colors in place via `recolor`
  without reshaping), layout fields mark `dirtyLayout|dirtyPaint`, and font
  changes mark `dirtyText|dirtyLayout|dirtyPaint` down the subtree
  (`dirtyInherit`).
- **Dirty bits and frame lifecycle** (`ui/engine.go`, `ui/node.go`,
  `ui/window.go`). Every `node.dirty` packs its own dirty bits in the low 16
  bits (`dirtyLayout`, `dirtyText`, `dirtyPaint`, `dirtyInherit`,
  `dirtyWindow`) and the union of its subtree's bits in the high 16 bits
  (`bits << 16`). `dirtyAccess` is the window's, not a node's: marking it
  sets `engine.accessDirty`, as the accessibility tree is made anew whole,
  and a frame with nothing else to do tells the tree alone. `engine.mark`
  walks ancestors setting the high bits (and `dirtyLayout` up the chain, except at a `flagVirtual` container
  where layout invalidation converts into `dirtyWindow` so outer ancestors do
  not re-lay out) and stops at the first non-group ancestor that already has
  them. `engine.wake` requests a frame through `host.requestFrame` only when
  something is dirty; an idle window draws nothing. Each `engine.frame` ticks
  active transitions (`motion.tick`), touch physics (`touch.tick`), and
  `Painter.RepaintNext` drawings (`again`), skips layout and paint if nothing
  is dirty (`workBits`: layout, rows to place, paint), then runs incremental
  `layout`, `paint`, `host.present`,
  post-frame hooks (`framed`), `recycle`, `rehover`, accessibility
  (`accessTree`, built only while `e.access` is enabled), and
  `updateTextInput`. At frame end, `needsFrame` wakes the host for the next
  frame only if animations, flings, `again`, `restack`, or remaining dirty
  bits require one. With `MYGO_UNCAPPED=1` (`internal/pacing`), frames skip
  display-refresh pacing on desktops for latency and benchmark measurement
  (Windows live resizes still pace through `internal/gpu/d3d11/uncapped.go`).
- **Layout caches and virtual containers** (`ui/layout.go`, `ui/virtual.go`,
  `ui/heights.go`). Flexbox layout (`arrange`, `measure`) sizes and positions
  horizontal and vertical containers, grow/shrink, alignment, padding, gap,
  scroll containers, and `Absolute` children using a reusable `engine.kidsBuf`
  stack. Each node caches its last two measurements (`maxW`/`maxH` → `mw`/`mh`
  and `maxW2`/`maxH2` → `mw2`/`mh2`, stamped by layout pass `mpass`/`mpass2`)
  so flex parents measuring a child unconstrained and then constrained hit the
  cache on subsequent frames; `arrange` skips any clean subtree whose assigned
  size did not change. A container with one child to lay out whose box
  cannot change (a relayout boundary, or a row of a scroll view whose
  content keeps its height) arranges that child alone, not its siblings
  (`tryFastArrange`): a child's own `dirtyLayout` says what is in it
  changed, as a restyle that may move it among its siblings marks its
  parent's `dirtyKid` many (`reslot`). Virtual containers (`flagVirtual`, `virtualLayout` in
  `ui/virtual.go`, backing `List`, `Table`, `Tree`, and `GridView`, plus
  `Placer` in `ui/hooks.go` for `ui/editor`) materialize only the rows in view
  plus `virtualOverscan` (2), anchor their scroll position by an anchor row
  and a `float64` offset rather than a `float32` content offset, track
  measured heights in `rowHeights`, and isolate scroll and row updates under
  `dirtyWindow` so scrolling or editing a row never lays out ancestors.
- **Component theme values** (`ui/theme_key.go`). Each `ThemeKey[T]`
  has a distinct address even for two keys of the same type. A theme
  holds a pointer to an immutable table so its copies remain comparable
  even when a stored value is a slice. Only `With` copies the table.
  Deriving a theme for preferences or an inactive window shares it.
- **Paint reuse, translated replay, and layers** (`ui/paint.go`,
  `ui/layer.go`). `engine.paint` builds `cur` from `prev` (swapping them
  afterward). Each node records its slice offsets and lengths relative to its
  parent (`opA`/`opN`, `glA`/`glN`, `stA`/`stN`), its window origin (`px`/
  `py`), and `whole` (true when nothing inside was viewport-culled). When a
  node has no `dirtyPaint` bits in itself or its subtree and the scale, theme,
  corner radius, and text atlas generations match, `Painter.node` copies its
  operations, glyphs, gradient stops, and shader effects directly from `prev`
  via `Painter.copy`, rebasing glyph and stop indices (`Stats.Reused`). When a
  clean, `whole` subtree moved by whole device pixels without transforms,
  gradients, effects, or holes (such as scrolling rows in a `List` or
  `ui/editor`), `Painter.copyMoved` copies its ops and shifts their
  rectangles, shadow casts, and glyph coordinates in place (`Stats.Moved`).
  Overlays (`ui/layer.go`: popovers, dialogs, drawn menus, tooltips, toasts,
  and the inspector) are separate root trees in `engine.layers`, laid out and
  painted after the view so opening or updating an overlay reuses the view's
  entire scene. `layerFlags` govern modality (`layerModal`, blocking pointer,
  focus, shortcuts, and accessibility below it), full-window vs anchored
  placement with viewport edge flipping (`layerFill`, `Placement`), dismissal
  (`layerOutside`, `layerEscape`, `layerSwallow`), focus save/restore (`ret`),
  always-on-top ordering (`layerTop`), full-window width past the inspector
  dock (`layerWindow`), and exclusion from `Stats` (`layerUncounted`). Closed
  layers whose nodes have `Exit` transitions stay briefly as inert `ghost`
  layers (`layerNoInput`) until their exit finishes.
- **Video of the system's media framework** (`ui/video`,
  `ui/video.go`, `ui.VideoEngine`, `scene.Surface`). A `VideoEngine`, which
  package `ui` defines in `ui/video_engine.go` and `ui/video` implements,
  plays one video: AVFoundation's `AVPlayer` with an
  `AVPlayerItemVideoOutput` on macOS, Media Foundation's `IMFMediaEngine`
  in frame-server mode on Windows, GStreamer's `playbin` with an `appsink`
  on Linux, a video element in browsers, each reached without cgo
  (purego, COM vtables through `syscall`, `syscall/js`) and loaded with
  the first video opened. The engine decodes, plays the sound and keeps
  the clock; `VideoPlayer` (`videoEngine`) asks it, as each frame builds,
  for the picture due at the frame's time (`Frame`) and shows it
  in its bitmap as a `scene.Surface` (`Bitmap.showPicture`), which
  renderers sample where the decoder left it: Metal wraps a
  `CVPixelBuffer`'s IOSurface planes with a `CVMetalTextureCache` and
  retires unused native video textures after each frame. It keeps the
  `CVMetalTexture`s until the frames in flight that read them complete.
  Idle trimming drains the remaining references and the texture cache
  once the GPU finishes. Direct3D opens the engine's shared texture (an NT handle,
  BGRA, which the engine converts into on its own device) once by its
  `NativeID` and reads it under its keyed mutex (key 0) within the frame;
  Vulkan, on Linux, imports the DMA-BUFs a decoder on the GPU leaves its
  frames in (`scene.DMABUF`, GStreamer's `memory:DMABuf` in `DMA_DRM`),
  each plane of NV12 an image of the buffer's DRM format modifier, as
  mpv's libplacebo does: the engine offers the decoder the modifiers the
  device imports (`vulkan.NV12Modifiers`, which also links the importer
  in, so apps without video carry none of it), keeps each sample while
  frames in flight read it (`scene.DMABUFHolder`), and reads such a frame
  back through an `Offscreen` for the CPU renderer and captures; frames
  acquire the planes from the foreign queue family and wait for the
  decoder's write fences (`DMA_BUF_IOCTL_EXPORT_SYNC_FILE`). Without a
  decoder on the GPU, GL and Vulkan upload NV12 planes, 1.5 bytes a
  pixel, or in browsers GL the element, GPU to GPU. NV12 is converted in the shaders' YUV image class (the
  matrix in the instance's params, the chroma in texture slot 10 or 11),
  which the CPU renderer samples the same way (`raster.sampleNV12`).
  `Bitmap.UpdateYUV` shows an app's own frames so (`YUVImage.surface`):
  NV12's planes as they are, and I420's with its Cb and Cr interleaved
  into a plane of NV12's chroma that the bitmap keeps, a quarter of the
  frame's bytes, so that the renderers and their shaders know one layout
  of planes. The
  window asks for the next picture with `After` at the engine's interval,
  or an engine that knows when one comes (GStreamer's appsink, the
  element's `requestVideoFrameCallback`) wakes it (`SetWake`),
  as it does for a change of state and for the first picture, though
  `Frame` is what makes AVFoundation's ready: its goroutine wakes the
  window once the output has a picture, for nothing else may build a
  frame to take it (#1830). The interval is asked for only once
  the video loaded: AVFoundation's reads the nominal frame rate on the
  engine's goroutine once the item is ready to play, as reading an
  `AVURLAsset`'s tracks before then loads them, over the network, on the
  thread that asks (#1743). A muted video holds its engine paused
  while out of sight, under less motion, and once a frame that built the
  view did not show it (`engine.sweepVideos`); one with sound plays on.
  On Windows, arm64's doubles go through two thunks of machine code, as
  `syscall` passes and returns only integers there.
  Picture in picture (`ui/video_pip.go`) goes through the window's
  `platform.PictureInPictureSurface`. The player calls it only after the
  app calls `TogglePictureInPicture` or
  `SetPictureInPictureAutomatically`. An engine that plays with a player
  object of the system's media framework implements `NativePlayer() uintptr`
  (`videoNativePlayer`), which returns the `AVPlayer`, the `IMFMediaEngine`
  or the `playbin`, as
  `VideoPlayer.NativePlayer` gives it to apps. Where the window has such a
  surface (iOS), the player hands it that pointer with the frame of the
  element showing the video. After each frame, the
  window sends that frame again if it moved. On iOS, the Swift host
  (`PictureInPicture.swift`) attaches an `AVPlayerLayer` to the
  `AVPlayer`, puts it in a view at that frame under the surface's layer,
  behind the content, and creates an `AVPictureInPictureController` on it,
  so the system animates from and back to the video. The wire carries the
  `PictureInPicture`, `ReleasePictureInPicture`, `TogglePictureInPicture`
  and `PictureInPictureRestored` calls and the `PictureInPictureChanged`
  and `PictureInPictureRestore` events. The host keeps the system's
  restore completion until Go sends `PictureInPictureRestored`, which it
  does after the app's handler ran and the next frame showed the video.
  The host completes it by itself after a second if no frame comes. The
  AVFoundation engine treats rate changes it did not make as the system's
  plays and pauses, as picture in picture's buttons, a call or lost
  headphones make, and the player reads them each time it moves the video
  on (`videoFollower`). The engine sets the player's `defaultRate`
  to the app's rate, so the system's play button keeps it. A muted video
  keeps playing while the app is out of sight. As the app goes to the
  background, the host takes the player off each layer not in picture in
  picture, since iOS pauses a player whose layer shows, and puts it back
  as the app returns.
- **Motion and transitions** (`ui/motion.go`, `ui/transition.go`,
  `ui/content.go`). Animation lives below the view on retained node tracks
  (`nodeExt.motion`, `nodeExt.content`), stepped by `engine.motion.tick`
  before layout and paint without running any signal bindings. A pose
  (`s.Pose`, `s.X`, …) applies post-layout 2D transforms (`poseMatrix`) to paint and inverse-mapped
  pointer hit testing; `ui.Animate` (a `*ui.Transition`, held behind the
  `TransitionValue` interface so apps without transitions link none of
  `motionEngine`) animates changes to resolved styles (colors, opacity,
  radius, shadow, `Pose`, and opt-in `Position` and `Size`) with analytical
  springs (`Smooth`, `Snappy`, `Bouncy`) or easing curves. `s.Enter` and
  `s.Exit` animate presence in `Show`, `For`, `Dynamic`, and layers;
  exiting nodes remain in place flagged `flagExiting` (taking no layout room,
  input, focus, or accessibility) until their tracks finish. `Element.ContentTransition`
  crossfades or numerically rolls text changes. Reduced motion
  (`Preferences.ReduceMotion`) snaps `Pose`, `Position`, and `Size` while
  keeping non-positional fades and color transitions. `ui.LivePose` and
  `ui.LiveOpacity` (`ui/live.go`, attributes of kind `sa.KindLive`) give a node a pose and an opacity of
  its own, kept in its motion state (`motionState.live`) and put over
  what its style or tracks show (`motionState.show`, `engine.relive`
  as its style changes); `node.live` has `paintStyle` and `matrixOf`
  read them. An `*ui.Animated` bound so (`LivePose`, `Animated.paintTo`)
  writes its value into the nodes as it moves and marks them to paint
  (`repose`), running no binding and making no style; functions and
  signals run one binding that sets only the value. `engine.relive` is
  set by the first such element, so apps without link none of it.
- **Input, focus, and opt-in platform features** (`ui/input.go`,
  `ui/platform.go`, `ui/touch.go`). Hit testing walks
  `engine.layers` top-down then `engine.root` directly on the retained tree,
  skipping clean bounding boxes unless `flagOverflows` is set. Event handlers
  (`OnClick`, `OnKey`, `OnKeyUp`, `OnPointer`, `OnPress`, `OnScroll`,
  `OnHover`, `OnFocus`, `ui.Shortcut`) run between frames via `engine.handle` (batched,
  untracked, with `ui.Current()` set). Hover, press, and focus mutate
  `node.state` directly and restyle/repaint without firing app bindings.
  Opt-in features register hooks on `engine` from their constructors
  (`ui/platform.go`: `engine.on`, `afterFrame`, `pointerGesture`,
  `toucher`, `inspectorAttach`) so apps that do not use them
  link none of their code: embedded `WebView`/`NativeView`, `NativeGlass`,
  custom title bars (`TitleBar`, `DragWindow`, `MaximizeButton`), file and
  native data drops/drags (`ui/drop.go`, `ui/dragdrop.go`), multi-touch
  (`ui/touches.go`), phone scroll/fling/rubber-band physics (`ui/touch.go`,
  linked only on iOS/Android/js via `ui/touch_mobile.go`).
- **The inspector** (`ui/inspector.go`, `inspector_panel.go`,
  `inspector_style.go`, `inspector_values.go`, `inspector_overlay.go`;
  docs/ui/inspector.md), as Chrome's developer tools. A window whose
  DevTools are on (`surface.Conn.DevTools`, from `PageOptions.DevTools`)
  gets one (`inspectorAttach`), which opens for the Toggle Developer Tools
  item (`Conn.ToggleDevTools`), F12, or Alt+Cmd+I (Ctrl+Shift+I), and
  picks for Shift+Cmd+C (Ctrl+Shift+C). The engine reaches it through
  `engine.insp`, an interface (`devTools`), behind the constant
  `inspectorBuilt`: it sees events before the engine (its keys, the
  pointer while picking) and after (`handled`), frames as they start
  (`frameStart`, which docks the panel: the view and its layers lay out
  `engine.dock` narrower, `layerWidth`), once laid out (`laidOut`, which
  repaints the overlay when what it outlines moved) and once presented
  (`frameEnd`), styles as they are set (`styled`: the Styles tab's edits,
  kept by element and applied over what the view sets, so they outlast
  bindings) and resolved (`forced` states). The panel and the overlay are
  layers of the window's own engine (`layerWindow`, `layerTop`), whose
  layout and paint are left out of `Stats` (`layerUncounted`); the
  Performance tab counts the frames of the view only (a frame whose view
  and other layers had nothing to lay out or paint is the panel's), less
  the work of input to the panel. After a frame of the view, the panel
  follows it in the next: the tree (a `List` of the tags of the elements
  shown) and the element chosen (`describe`) are read anew and set only
  when they changed. The values of style properties are written as Go and
  read back from what is typed in one file, `inspector_values.go`
  (`stylePkg`, `valuePkg`), with a small parser of its own, not go/parser.
  Signals read outside any binding (`reactive.UntrackedRead`) are noted
  and logged once in windows with DevTools, and listed as issues, with
  signals used on a goroutine (`reactive.UsedOffMain`) and keys given
  twice under one parent. Production builds of `mygo build`
  leave the inspector out with the build tag `mygo_noinspector`
  (`inspector_off.go`: `inspectorBuilt` false, which removes the engine's
  calls), added to the tags of `GOFLAGS`, unless `-debug` or
  `MYGO_INSPECTOR=1`.
- **Automation.** `plugins/automation` drives the app from another
  process over a Unix domain socket, gated with the inspector. On desktops
  the plugin sets `surface.Automate` in `init` and listens at `App.WhenReady`.
  With no explicit `MYGO_AUTOMATION` it publishes a JSON record and names
  both record and socket for the PID and launch time. They share a private
  directory unless the socket needs a shorter path (`internal/automationdiscovery`).
  `mygo-automation list` and `open --pid` check the PID and launch time
  against the listener's `instance` reply, which needs no UI
  thread. An explicit socket stays out of discovery. Core gives the plugin
  one hook, `surface.Automate`. The UI's `AttachContent`
  (`windowHost.automate`, empty under
  `mygo_noinspector`) hands it each window's `surface.Conn` and a
  `surface.Automated`, which reads the last frame's access tree with
  the elements' keys (`Element.Key` / `nodeExt.key`, and row keys of `For` and virtual lists), tells
  whether a frame was asked for and has not come (`windowHost.frameAsked`),
  and in a window out of sight builds the frame that waits to build there
  (`Settle`, `windowHost.waitsOutOfSight`), which the surface may draw only
  once the window shows: the plugin settles before it reads the tree and
  after it acts or sends input, so that a press reaches the view.
  Only the plugin calls `Automated`'s methods through the interface, so
  apps that don't link it don't link them. Actions and input go to
  `Conn.Event` on the main thread, as the backend's events do; menu items
  are chosen through the backends' test hooks (`TestPerformMenuItem`,
  `TestActivateMenuItem`); captures and scripts through `Window`'s and
  `Page`'s methods. `mygo-automation` (`plugins/automation/cmd/mygo-automation`, its code
  in `internal/automationcli` so that `internal/e2e` runs it in process)
  is a client of the socket on Go's standard library alone: it prints
  trees as lines with refs (`@e7`) that a session's file maps to windows
  and element IDs, gives a number once per session so that a stale ref
  never names another element, and after `--settle` (`idle`, then
  `tree`) diffs the elements by ID against what the session saw last.
  Its guide, `SKILL.md`, is embedded in the command (`skills`), so that
  it matches the version installed.
- **Preferences.** `platform.Theme.Preferences` reads desktop settings that
  controls follow: on macOS, `controlAccentColor` and `NSWorkspace`
  accessibility display options; on Windows, DWM's `AccentColor`,
  `SPI_GETCLIENTAREAANIMATION`, `SPI_GETHIGHCONTRAST`, and `TextScaleFactor`;
  on Linux, GTK's `gtk-enable-animations` and the settings portal (or GNOME's
  settings). Pointing-device capabilities (`Pointer`, `AnyPointer`, `NoHover`,
  `NoAnyHover`) come from media queries in browsers, `gdk_seat_get_slaves` on
  Linux, `SM_MOUSEPRESENT`/`SM_DIGITIZER`/`SM_CONVERTIBLESLATEMODE` on
  Windows, and `InputDevice` on Android; iOS has a touch screen, and a mouse,
  a trackpad or a pen once one hovers over native UI, as UIKit does not tell
  before. Changes arrive through `Handler.ThemeChanged`; `ui` forwards
  `ReduceMotion`, `ReduceTransparency`, and `HighContrast` into
  `Context.Preferences` and `motion`, while `mygo` exposes
  `Theme.Preferences()` and injects `--mygo-accent` / `--mygo-text-scale` and
  `mygo:preferences` into web pages.
- **Native data drags** (`transfer`, `drag.go`, `ui/dragdrop.go`, `ui/drop.go`).
  `transfer.Data` holds immutable MIME-tagged items with lazy providers.
  `Element.DragData` promotes a pointer drag to a native drag session keyed by
  a random token (never a Go pointer) resolved by core; `Surface.StartDataDrag`,
  `CancelDataDrag`, and `SetDropFormats` bridge to AppKit pasteboard item
  providers, GTK selections, and Windows OLE `IDataObject`/`IDropSource`/
  `IDropTarget` without blocking the main thread. `Element.OnDataDrop`,
  `OnDataDragOver`, `OnFileDrop`, `OnFileDragOver`, `OnFileDragMove`, and in-window typed
  `Drag`/`OnDrop[T]`/`OnDragMove[T]` wire into `engine` via `ui/platform.go` hooks.
- **Menus, widgets, and subpackages.**
  - *Menus* (`ui/menu.go`): `Element.ContextMenu`, `Element.Menu`, and
    `MenuButton` collect a `platform.Menu` and present it through
    `surface.Conn.PopupMenu` on desktops, or draw it inside a `layer`
    (`PopoverMenu`, `PopoverMenuButton`, `SetMenuPresentation`).
  - *Text editing and IME* (`ui/textedit.go`, `ui/textinput.go`,
    `ui/textarea.go`, `ui/textclient.go`, `internal/rope`): `TextInput` and
    `TextArea` bind `*ui.Signal[string]` directly and share `TextInputClient`
    with custom editors (`ui/editor`, `ui/richtext`), translating UTF-16
    ranges, compositions, caret bounds, and edit commands to the platform's
    IME bridge (`SetTextInput`). `internal/rope` is a persistent AVL tree of
    UTF-8 chunks summarized by byte, rune, UTF-16, and newline counts.
  - *Navigation and collections* (`ui/router.go`, `ui/list.go`, `ui/table.go`,
    `ui/tree.go`, `ui/gridview.go`, `ui/sidebar.go`, `ui/tabs.go`,
    `ui/split.go`, `ui/overlay.go`, `ui/select.go`, `ui/toast.go`): `Router`
    keeps nearby history pages hidden (`Hidden`) to preserve retained state
    and restores focus per page; `List`, `Table`, `Tree`, and `GridView` build
    on `ui/virtual.go` with single (`*ui.Signal[K]`) or multi (`*ui.Set[K]`)
    selection; dialogs, popovers, selects, comboboxes, tooltips, and toasts
    build on `ui/layer.go`.
  - *Subpackages* (`ui/editor`, `ui/richtext`, `ui/markdown`, `ui/syntax`,
    `ui/chart`, `ui/command`, `ui/mobile`, `ui/video`, `ui/shader`): built on
    `ui`'s public API and minimal opt-in hooks (`Element.Measure`, `Placer`,
    `TextClient`/`TextInputClient`, `Element.AccessText`/`AccessChildren`,
    `Element.Effect`). `ui/editor` (and `internal/diff`) uses `Placer` to
    materialize only visible line rows over `internal/rope` with incremental
    `ui/syntax` highlighting and translated scroll replay; `ui/richtext` lays
    out paragraphs as rows of a `ui.List` over a persistent paragraph sequence
    with HTML/RTF/Markdown/JSON codecs; `ui/markdown` streams incremental
    cmark-gfm blocks keyed by start offset so streamed tokens update only the
    tail block; `ui/chart` draws scales and marks with `ui.Path` and
    `Painter`; `ui/command` composes a modal `Dialog` and virtual `List`;
    `ui/mobile` provides phone sheets, drawers, page views, swipe rows, and
    wheels on style poses and transitions.
- **Web views** (`webview.go`, `ui/webview.go`, `webview.go` of each
  backend). `Window.NewWebView` makes a web view of a window showing
  `Content`, whose page lives in a `Window` of its own that no list holds,
  with `host` set: calls, channels, events, `Eval`, custom schemes,
  downloads and permissions go through the code of windows' pages
  unchanged, `CallerWindow` returns the host, `CallerPage` the page, and
  the bridge has the host's id, so the window controls of the page act on
  it. Its native side (`webViewNative`) takes page methods from the
  backend's `platform.WebView` and window methods from the host's, which
  drag regions use. `ui.WebView` places it: committing a frame notes where
  each web view's element shows (`noteWebView`: its content box on whole
  pixels, clipped as its hits are, with the hole's corners and, under a
  transform that only moves and scales, the size the page lays out at,
  `WebViewPlacement.Width` and `Height`, which `Frame` shows scaled; under
  another transform, the bounds, upright), and painting it makes a hole
  (`OpHole`) through what the window painted, rounded as the border's
  inner edge and cut by the clips around it, so that what paints after
  the element paints over the page. The native web view is under the
  surface, which shows it through its transparent frames; what shows over
  it blends with it as over any pixels. After presenting a frame, the
  engine gives the surface each web view's frame and clip and the boxes
  of the hits after its own within its clip, as they show (`Covers`): the
  pointer is the page's where it shows, inside its corners (`Radii`), and
  nothing painted over it takes the pointer (`WebViewPlacement.At`), as a
  dialog's backdrop does over all of it. Backends cut the page to the
  corners and show it scaled, keeping its layout, so that it shows as its
  hole does over a transparent window too. A
  press there goes to the page and comes to the content as `WebViewPress`,
  which runs the `OnPressOutside` handlers (`pressOutside`) and moves the focus to the web
  view's element, unshown; the engine sets no cursor while the pointer is over a web view
  (`cursorUnknown`), whose page sets it. Web views the frame does not build
  hide and keep their pages. Glyphs over a hole are not on an opaque
  background (`Painter.holes`), so that subpixel ones do not color the
  page. Below full opacity a hole takes only that much of what is under
  it away (`OpHole`'s `Opacity`), so the page blends over it. The element
  is a Tab stop: focusing it gives the page the keyboard
  (`WebView.TabInto`, from its end going back), and Tab past the page's
  ends comes back as `WebViewTabOut`, from which the focus moves on. A
  key the page leaves unhandled comes as `WebViewKey`: the engine moves
  the focus to the web view's element, if it was elsewhere, and takes the
  key as from the keyboard (`webViewKey`), so that the shortcuts around
  the element and the window's see it; Tab never comes. The
  access tree has a node for each page, inside its element
  (`AccessNode.WebView`), which the backends fill with the page's own
  accessibility, as SwiftUI's `WebView` is in place. Backends:
  - macOS: the WKWebView is in a flipped clip view (`MyGoClipView`, its
    layer masking to its bounds) placed at the clip, under the surface in
    the content view, in paint order, in a pane (another) at its frame,
    whose bounds are the page's size: AppKit draws it scaled and finds the
    pointer in it as in any view of scaled bounds, and the pane's layer is
    cut to the corners (`cornerRadius`, continuous, and `maskedCorners`;
    a `CAShapeLayer` mask for corners of different radii), in the layer's
    units and orientation, which `convertPointToLayer:` tells, whatever
    AppKit does to scale it. The Metal layer is not opaque, and
    frames drawn in memory have their alpha. The surface's `hitTest:`
    returns nil where a web view takes the pointer, so AppKit finds the
    page under it. A web view's tracking areas get the mouse's moves
    wherever its frame is: `MyGoWebView` drops `mouseMoved:`,
    `mouseEntered:` and `cursorUpdate:` where the content painted over it,
    and as the pointer goes there from the page sends WebKit an exit
    outside the view, which WebKit takes as a move there, unhovering the
    page; WebKit sets its cursor only where `hitTest:` finds the web view,
    and the surface sets none over a page. `TabInto` puts the web view
    after (before) the surface in the window's key view loop and selects
    it, so WebKit focuses the page's first (last) element; as Tab leaves
    the page WebKit selects the next key view, which `MyGoWindow` turns
    into `WebViewTabOut`. The page's node lists the WKWebView, whose
    `accessibilityParent` is that node; the clip view lists none. With
    `ScrollToContainer`, `MyGoWebView`'s `scrollWheel:` gives the event to
    the surface's conversion (`scrollWheel`) instead of WebKit. WebKit
    sends a key the page did not handle again, and the WKWebView on up
    the responder chain: `MyGoClipView`'s `keyDown:` sends it to the
    surface as `WebViewKey` (`unhandledKey`), Tab aside. An Escape (or
    Cmd+.) comes as `cancelOperation:` first: WebKit sends a command its
    web process does not know up the chain and resends the key only if
    no responder took the command, and the `NSPanel` of a flyout takes
    it, so `MyGoClipView` takes `cancelOperation:` itself and sends
    `WebViewKey` with Escape (`unhandledCommand`).
  - Linux: the first web view takes the surface's widget out of its
    `GtkGraphicsOffload` and puts it in a `GtkOverlay`, over a `GtkFixed`
    holding the WebKitWebViews, each in a clip widget (a `MyGoWidget`
    with a `GtkBinLayout`) as large as the page shows (`makeLayers`). Until
    GTK lays the widget out again, the surface keeps the size it had
    (`Size`), which GTK gives it back without a resize to tell. The widget
    lets the pointer through (its `contains`) where a page shows and no
    native UI covers it (`webViewAt`), so that the pages set their cursor
    and take their presses; a press on a view tells the content. A frame
    drawn in the snapshot, as the first may be, places the views once GTK
    painted (`cbPlaceLater`): GTK forgets the size requests and redraws
    queued while it paints, and WebKit, which renders the page's next
    frame once GTK drew the last, would wait forever. WebKitGTK focuses no
    element as a view takes the focus, so `TabInto` blurs the page's,
    gives the view the keyboard and queues the Tab being handled again
    (`gdk_display_put_event`, as WebKit does the keys a page leaves),
    which the page takes; Tab past the page's ends comes to the clip's
    `focus`, which sends `WebViewTabOut`. With `ScrollToContainer`, a
    legacy controller of the view in the capture phase converts the wheel
    as the widget's does (`scrollEvent`; GDK's X11 backend gives the
    wheel's clicks no place, which is then where the pointer is) and sends
    it to the content. A scaled page's view is as large as it shows, and
    WebKit zooms it by the scale over the page's own zoom (`pageScale`),
    so that it lays out at the same width in CSS pixels; the clip's
    `snapshot` pushes a rounded clip of the page's corners. WebKitGTK
    dispatches a key the page did not handle again once its web process
    says so, which then goes up to the clip: its key controller
    (`cbWebViewKey`) sends those keys as `WebViewKey`, but Tab, modifier
    keys on their own and the shortcuts of menu items with a role, which
    go on to the menu. GTK takes a window's children apart before its
    `destroy` signal: a clip closes its web view as it is disposed, so
    that no view outlives its parent.
  - Windows: WebView2 in visual hosting, a composition controller
    (`ICoreWebView2Environment3`) whose visual is in a DirectComposition
    target of the surface's window that is not topmost (a window has one
    of each), on a device of its own without a rendering device
    (`DCompositionCreateDevice2`): the surface's frames, in the topmost
    target, are over it. The surface composes its frames from its first
    web view on, as in a window without a redirection bitmap: it sends
    `SurfaceRenew`, and the content makes its renderer again for a swap
    chain for composition, or shows frames drawn in memory through the
    compositor; GDI would draw under the web views. Each web view's
    visual is in one clipped to its clip, the page at its bounds in the
    surface's pixels, cut to its corners by a rectangle clip
    (`IDCompositionRectangleClip`, its setters taking floats through
    purego) and, scaled, at the page's size, which the visual's transform
    scales to its frame; the mouse goes to the page through the inverse.
    The surface gets the mouse everywhere and sends it on
    (`SendMouseInput`) where a web view takes the pointer, or to the one a
    press went to until the buttons are let go (with the capture), with a
    leave as the pointer goes; it sets the cursor the page asks for
    (`CursorChanged`), and a press moves the focus into the page.
    `TabInto` is `MoveFocus` (next or previous), and `MoveFocusRequested`
    becomes `WebViewTabOut`. The surface's drop target sends drags over a
    page to its composition controller (`ICoreWebView2CompositionController3`'s
    `DragEnter` and the others). With `ScrollToContainer`, `forwardMouse`
    keeps the wheel over that web view (`WM_MOUSEWHEEL`, `WM_MOUSEHWHEEL`)
    for the surface, which scrolls the content as over its own elements;
    a touchpad's pinch, the wheel by less than a notch with Ctrl held,
    still goes to the page, as pinches do on the other platforms.
    WebView2 draws no more of a view than about 16k pixels (the GPU's
    largest texture), and leaves the rest blank: a page with
    `ScrollToContainer` taller than `tallestPage` (8192 pixels) lays out
    that tall, its band, and is scrolled to the part of the view that
    shows, from the first, as the page could scroll itself. `bandScript`
    does it in the world of `keys.js` of each document of the web view:
    Go asks it for a band through the DevTools protocol, in that world,
    which it learns from what the script first tells, and the script
    tells where the page is through a binding of that world alone, once
    the page drew there, whenever the page moved, as it grew or shrank.
    The view shows the page from where it told, never from where it was
    asked to be, and no call waits on the page. As the part shown nears an
    edge of the band, the page is asked once for the band with the part
    in its middle (`nextBand`): a page too short for it stops as near as
    it can, and goes on to it as it grows, which the script looks for in
    the frame after a change of the DOM, a load, fonts, a transition or
    an animation ending, or a resize, content overflowing a body of
    `height: 100%` included. The band is in the page's pixels, which a
    transform of the content scales. Its vertical overflow is hidden, as
    a page as tall as its view has nothing to scroll: no scroll bar, and
    `keys.js` leaves the keys that scroll to the content. It goes back to
    its band when it scrolls itself, as to show the match of a find. The
    script hears of the page loading and scrolling as these events go down
    to the document, which the page cannot stop. Once the view is no
    taller than `tallestPage`, the page is put back at its top and left to
    its own overflow and scrolling, as one that never had a band.
    WebView2 tells of no key a page leaves unhandled: `keys.js`, built
    from `packages/bridge/src/keys-world.ts`, runs in an isolated world of
    each document of the web view, frames in its process included
    (`Page.addScriptToEvaluateOnNewDocument` with a `worldName`), decides
    after the page's handlers ran with the rules of `keys.ts`, and calls
    a binding of that world alone (`Runtime.addBinding` with an
    `executionContextName`, after `Runtime.enable`), which WebView2
    raises as `Runtime.bindingCalled` (`GetDevToolsProtocolEventReceiver`);
    `bindingCalled` sends `WebViewKey`. The page's scripts reach neither
    the world nor the binding, bridge or not, and their events are not
    trusted. For UI
    Automation the root also answers `IRawElementProviderHwndOverride`:
    for the window WebView2 shows a page with, it returns the page's node,
    which answers with WebView2's provider of the page
    (`get_AutomationProvider`), as WinUI 3 does. That provider has no
    children: the page's elements are under a top-level window of
    WebView2's (`Chrome_WidgetWin_1`), which
    `GetAutomationProviderForWindow` does not map to it, so UI Automation
    finds them there (seen with a runtime of October 2026).
- **Scenes** are flat lists of operations in device pixels: rounded
  rectangles with borders of a width per side, solid or dashed, filled
  with a color, a linear gradient mixed in sRGB or Oklab, a gradient of
  stops, linear, conic or radial (`Scene.Stops`, which ops point into, at
  most 32 each), or stripes, the border painted with the op's gradient where it
  says so (`BorderPaint`);
  shadows (blurred rounded rectangles, cut by the box casting them, as
  CSS's box-shadow is, or inner ones, inside the box where the hole they
  leave, blurred, does not cover it, as box-shadow: inset is); runs of
  glyphs, whose masks may take a gradient (paths drawn with one); images,
  in color or gray, blurred or not (an image's `Blur`: averaged over
  squares and blurred along rows and columns as a backdrop is, but
  transparent beyond its source rectangle, which `ui`'s `Element.Blur`
  draws its layer with); effects (`OpEffect`); holes (`OpHole`), rounded
  rectangles made transparent, what was painted there gone, for web
  views; and pushed and popped clips.
  Renderers draw the whole scene each frame and retain only textures.
  Wavy underlines are stroked paths.
- **Effects** (`scene.Effect`) are drawings that packages outside the
  renderers define, as the official plugins do (the glass plugin's Liquid
  Glass): a fragment shader for each GPU renderer, in Metal Shading
  Language, HLSL and GLSL, which the renderer puts between a head and a
  tail of its own (`effect.metal`, `effect.hlsl`, `effect.glsl`, after its
  shader's common part, with `EFFECT` defined: `EffectSource`), and a twin
  for the CPU renderer (`EffectPixels`), which must draw the same pixels.
  An effect paints its op's shape from five float4s of parameters
  (`EffectOp.Params`, which travel in the instance's slots fills use for
  colors and gradients), and from its backdrop when it reads one: what
  the operations before it painted, the area its blur reaches
  (`scene.BackdropOf`), averaged over squares of 1, 2, 4 or 8 pixels a
  side so that the blur stays a few texels wide, then blurred by a
  Gaussian along rows and along columns, each step kept in 8 bits a
  channel, as textures hold it, which the shaders sample bilinearly
  (`sampleBackdrop`, `BackdropImage.Sample`). The renderer multiplies an
  effect's color by its shape's coverage, the clip and the opacity.
  Effects carry the code compiled ahead of time from what their renderer
  makes of their shader, with its SHA-256: renderers compile the source
  when it no longer matches, as when their head or tail changed since,
  and an effect's tests fail then. Package `ui` gives packages a hook,
  `Element.Material` (a `ui.Material`, or `Element.MaterialFunc` for one
  that follows signals), and `Painter.Effect`, which only this module's
  packages can call, since effects are internal types. An effect's shape
  has continuous corners where its op does, which the renderer covers as
  such, while the effect gets positive radii and takes them as circular.
  An attached material may implement `UpdateMaterial(el Element, next
  Material) bool`. A true result keeps the instance and schedules a fresh
  paint. A false result follows the normal attachment path. The glass
  plugin keeps press and hover state on each element when its tint
  changes. Native glass updates the placement for that node and generation.
- **Shaders** (`ui/shader`) are effects an app writes, in Go's syntax:
  `internal/shader` (Ebitengine's Kage compiler, forked, with uint and
  loops that need no constant bounds) compiles one to the IR of
  `internal/shaderir`, whose backends write it as a function for the
  renderer's code to call (`Fragment` of `msl`, `hlsl` and `glsl`; only
  the platform's renderer's backend is linked), or, for Vulkan, as SPIR-V
  words spliced into the renderer's stub module in place of its function
  `effect` (`spirv.Effect`, in pure Go: the driver compiles nothing but
  SPIR-V), and whose interpreter
  (`interp`) is the CPU twin. A shader's effect (`Effect.Shader`) tells
  where the words of its uniforms go in the buffer its code reads: Metal's
  struct (buffer 2), HLSL's cbuffer (b2) or a std140 uniform block
  (binding point 0; in Vulkan, set 1's binding 0, with the images at
  bindings 1 to 4); the op carries the words and up to four images,
  bitmaps or canvases (`EffectOp.Uniforms`, `Images`), bound to textures 5
  to 8 (t6 to t9 in Direct3D). GLSL and HLSL read them as globals, so a
  shader goes between the effects' head and tail; Metal has no globals,
  so its shaders are whole libraries with a tail of their own
  (`ShaderSource`, `shader_ps`), which `ui/shader` builds, so that apps
  drawing none do not carry it. `ui` itself only has `Painter.ShaderEffect`
  and `Painter.ShaderFill`: the compiler, its package variables and
  go/parser stay out of apps that draw no shader. A shader drawing many
  quads in one call (`DrawInstances`, through `Painter.ShaderInstances`)
  makes one effect op whose `EffectOp.Instances` hold, in the frame's
  words, each quad's rectangle in pixels, its size in DIPs and its data,
  at most `scene.MaxInstanceData` floats: the builder makes an instance
  of each in one batch (`addInstances`), one instanced draw on every
  renderer, the data in the slots of an effect's parameters (`p0` to
  `p3`) and the size, 2 and the index in `p4`; the CPU renderer splits
  the op into one op a quad (`raster.instancer`), readying each alone,
  as a `Draw` of it. The shader reads them from the bridge's
  `__instance` uniform, which the backends read from a variable the
  renderer's code sets (`Options.Instance` of `glsl` and `spirv`, a static global in
  `hlsl`, a parameter of every function in `msl`) and the interpreter
  from the words `ui/shader` writes for the quad readied. A shader filling text,
  paths and icons (`ShaderFill`) turns the glyph ops its function painted,
  with grayscale masks, into effect ops whose `EffectOp.Glyphs` point at
  their mask glyphs (glyphs of color stay an op of their own): the
  builder makes one instance per glyph, as `OpGlyphs` does, with 1 in
  `Params[1]` and the corner of the box the shader fills in `Grad`, and
  the shaders' tails cover it with the mask atlas and `textCoverage`
  (above `#ifndef EFFECT`, as effects share it), the shader's color in
  place of the paint; `raster.maskedEffect` is the CPU twin. An
  element's effect (`Element.Effect`, a `ui.Effect`) renders the
  element's subtree into a canvas kept in its state, at the window's
  scale (a layer kept by `Cache` alone, or a group's, at the scale its
  transform shows it at too: `layerScale`), in the element's own space (`paintEffect`: positions shift, and
  transforms in the subtree lose the element's own, `unworld`), then
  paints the effect with the element's transform. The canvas is made in
  steps of 64 pixels (`effectLayerStep`), the content in its top left
  corner, and kept while the content fits and leaves less than two steps
  over, resized in place otherwise (`Image.Resize`): an element whose
  edges cross pixels as it moves, or whose text grows, keeps one canvas
  and one texture, rather than one a size. The effect gets the content's
  part (`Canvas.region`), so shaders read beyond it as transparent, as
  beyond a canvas of its size; what the subtree paints is clipped to that
  part, and backdrops end at its edge (`Scene.Drawn`, `Scene.BackdropOf`,
  which the painter, the builders and the CPU renderer use alike), as at a
  canvas's. The canvas is transient (`Image.Transient`), unless the
  element is kept (`Element.Cache`, `ui/cache.go`): then it paints the
  subtree into the other of two scenes and compares it with the last
  through a `scene.Differ` of its own (`layerCache`), and only a scene
  that differs, or is of another scale or part, bumps the canvas's
  version and goes in the frame's `Canvases`; one that does not stays
  the canvas's scene all the same, as the atlases hold its glyphs this
  frame. The window's `Differ` then finds the image op the same, so
  damage over the element redraws one image. A kept element alone (no
  effect, no blur) renders, rather than its box, what it paints around
  it (`keptLayer.area`: each one's box and shadows grown by 4, in its
  space, clipped by those that clip). Its code is reached only through
  the interface `Cache` stores (`layerKeeper`), so apps that never call
  it, nor fade a group (below), do not link it. `Opacity` below 1 (a transition's fade and a pose's
  `Fade` too) fades an element with children as one group, as CSS's
  group opacity (`ui/group.go`): the subtree renders into the same
  transient canvas, the area `keptLayer.area` gives within the clip,
  drawn as one image at the opacity (`paintGroup`), so every renderer
  draws it as it draws an effect's, and kept as `Cache` keeps its layer
  while what it holds is the same (`keptLayer.draw`). A layer costs a
  render pass, so a group paints flat first, its opacity multiplied into
  each op as before, and `checkFlat` looks at the ops it painted
  (`overlapping`: their bounds within the clips pairwise, at most 32 of
  them, so that what culling skips counts for nothing): when two
  overlap, it renders the layer, takes the flat ops back (`takeBack`:
  the scene's slices, its canvases and the parts drawn,
  `engine.drawn`) and paints the layer in their place. The state's
  `grouped` then has the next frames go to the layer at once, back to
  flat when it no longer overlaps, so the frames before change what a
  group costs, never what shows. Holes (web views) and effects reading
  their backdrop keep a group flat, as no layer shows what is behind
  it. Paint reaches `paintGroup` for any element faded below 1, so every
  app links it. A blurred or kept element fades its canvas at its
  opacity rather than each op in it, and paints nothing faded out.
  `ui/shader` gives an effect's entry point (`ColorEffect`,
  `DistortionEffect`, `LayerEffect`) a `Fragment` that calls it, and the bridge reads the content as image 3
  (`LayerImage`) from where the box's corner lies in it
  (`__layerInset`). A shader reading its backdrop (`backdropAt`,
  `backdropSample`) is an effect with `Backdrop`: `Painter.EffectBackdrop`
  computes the backdrop as the builder will (`scene.BackdropOf` of the
  op's bounds), the bridge maps positions to its texels
  (`__backdropRow0`, `__backdropRow1`, `__backdropArea`), and the
  renderers bind their backdrop texture as its image 2
  (`gpu.BackdropImage`); the CPU twin reads `scene.BackdropImage`. Direct3D's compiler takes from 0.1 s to more than 1 s
  for a shader's effect (the renderer's head and tail, with its coverage,
  are most of a small one's; optimization levels barely change it), so
  `ui/shader` starts it as it compiles one (`d3d11.PrecompileEffect`), on
  goroutines, as many at once as the CPUs but one. The renderers share
  the code (`compileEffectCode`), waiting for what is left, and it stays
  in `%LOCALAPPDATA%\MyGo\ShaderCache`, a file named by the SHA-256 of
  what it compiled from, one directory for the user as Windows' own
  D3DSCache is, the least recently used removed beyond 32 MB. Effects
  compiled ahead of time, and apps without shaders, do not link it. On
  macOS, `metal.PrecompileShader` does the same with the system's default
  device: Metal's library (about 85 ms the first time) and the pipeline
  for BGRA8 windows (about 60 ms), which renderers on that device retain
  (`sharedShader`) in place of making them; Metal's own disk cache keeps
  them for later launches, and wide-gamut windows make their pipeline
  from the shared library.
- **Corners.** On macOS, rounded corners are continuous, as AppKit's and
  SwiftUI's (`scene.Op.Continuous`), and drawn as Core Animation draws
  them on screen, with the function of its shaders (QuartzCore's
  `supercircle_sdf`), which differs from the Béziers of SwiftUI's paths
  by up to half a percent of the radius: a quarter circle around the
  diagonal that bends less and less toward the edges, which it meets
  1.528665 radii from the corner, a quartic of the ratio of the point's
  coordinates in the box of the curve. On sides too short for both
  corners' curves, the curves blend toward quarter circles by the side's
  clamp factor, from the side's length over its corners' mean radius, so a
  circle's corners are quarter circles; a shape is the intersection of its
  corners', so a curve may reach past the middle of a side whose other
  corner is smaller; and edges are antialiased as Core Animation does, by
  the value over the sum of its derivatives (`internal/raster/corner.go`).
  Against captures of layers on screen, every pixel is within 1/255 for
  corners that fit and for circles, and within 6/255 for pills and other
  short sides at the sizes of controls. The CPU's renderer finds where a
  curve crosses a row by regula falsi between the quarter circles of the
  radius and of the curve's extent, and keeps the rows' spans of a clip
  with continuous corners for the operations within it; a whole frame of
  `BenchmarkFrame` takes a fifth longer. Elsewhere corners are circular,
  as Windows and GTK draw them, and only the CPU's renderer and Metal's
  draw continuous ones.
- **Text.** `internal/text` lays out text with the system's own text stack,
  behind a small `engine` interface: DirectWrite on Windows
  (`IDWriteTextLayout`, with an `IDWriteTextRenderer` implemented in Go
  collecting its glyph runs), Core Text on macOS (`CTTypesetter`, with
  `NSFont` for the system font's weights) and Pango on Linux (with
  fontconfig and HarfBuzz underneath, as in GTK); in browsers, a canvas's
  2D context (`canvas_js.go`, see [Browsers](#browsers-internalweb)). They find the fonts, fall
  back to other fonts for what one lacks, shape, run the bidirectional
  algorithm and break lines; font files stay memory mapped and shared with
  every other process. A text wrapped again at another width, as in a window
  being resized, keeps its `CTTypesetter` while frames use it, and gives it up
  8 frames after the last, or as windows go idle. Core Text opens a break
  iterator for each line of text with a language attribute, so
  `languageShapes` leaves the attribute out where it changes nothing. A
  number, new in each frame on a dashboard, is put together from the glyphs
  and kerning of its characters, measured once for each font and checked
  against Core Text or DirectWrite from time to time (`numbers.go`). Latin
  text kept across widths is shaped into one line that its lines take their
  glyphs from, breaking at the spaces before plain words, checked in the same
  way (`wrap.go`): Core Text is asked for every other break, and DirectWrite,
  which shapes a whole text before breaking it, lays out a text with any other
  break, keeping the one line 8 frames after the last, or as windows go idle,
  and drawing the spaces ending a line as a run of their own, as DirectWrite
  does. Korean text
  breaks between words, as CSS's `word-break: keep-all` (`keepWordsWhole`
  takes the breaks between two letters or digits out of Unicode's): Core Text
  moves the break it suggests back to the last one left in the line; Pango
  is told not to break within the words (`pango_attr_allow_breaks_new`), and
  lays out again from a line a word longer than it overflows, without that
  word kept; DirectWrite's lines, when one ends within a word, are broken
  anew from its cluster metrics and shaped one by one; the canvas engine
  leaves those breaks out of its own. Every engine gives a line's glyphs in visual order,
  from the left, through right-to-left runs too (DirectWrite's runs, whose
  glyphs come in logical order, are reversed), so that what walks them,
  and `ui.Shape`'s callers, rely on one order. The package assembles their
  lines into layouts, with its own whitespace trimming, ellipsis,
  alignment, carets and selection, so those behave the same everywhere,
  and caches layouts by their parameters.
  A text that wraps none of its lines lays out alike at any width they
  fit in, but for where its alignment puts its lines: `LayoutFrom` lays
  it out at another width as the layout it is given (`ui` gives an
  element's last), or as the text's layout without a width, once made,
  sharing its lines, or copying those its alignment moves (`realign`), so
  that a text whose box grows or shrinks, as a transition or the window
  resizes it, is shaped once, and one measured, then laid out at the
  width it gets, too. The engines rasterize glyphs too (`IDWriteGlyphRunAnalysis`,
  `CTFontDrawGlyphs`, cairo) into a coverage atlas, color glyphs (emoji)
  into a color atlas, and subpixel glyphs, the coverage of each pixel's
  red, green and blue, into the color atlas as well. Text looks as each
  platform's own toolkit draws it, pixel for pixel, which tests against
  AppKit, Direct2D and GTK 3 labels showed (on Linux, with the options
  GTK 4 gives its labels, below):
  - *Placement.* `System.Glyph` takes a glyph's pen position and places
    it as the engine does: Core Graphics' subpixel quantization, which
    AppKit leaves on, at `min(5, ⌈100/(3·px)⌉)` positions a pixel for
    glyphs of `px` pixels an em, left of the pen; DirectWrite's six
    positions a pixel for ClearType, eight in natural, four in natural
    symmetric and two in downsampled rendering, whole pixels in GDI and
    aliased rendering, the nearest to the pen; GTK 4's four positions a
    pixel, the nearest to the pen, as GSK draws hinted glyphs, or whole
    pixels where metrics are hinted, as Pango then rounds glyph
    positions. `System.Baseline` snaps baselines likewise: down to the
    next pixel on macOS (Core Graphics floors in its y-up space),
    to the nearest on Windows and on Linux, as GSK rounds where it draws
    glyphs, but up where metrics are hinted, as GTK 3. A glyph off its line's
    baseline (`Glyph.Y`), as a mark that shaping puts above or below its
    base (OpenType's mark positioning) or a span's glyphs that
    `BaselineShift` moves, sits on a baseline of its own, snapped alike.
  - *macOS.* Core Text draws with font smoothing, as AppKit does unless
    the user turned it off (`AppleFontSmoothing`, read through
    `NSUserDefaults` as AppKit does: Core Graphics' bitmap contexts ignore
    it), which emboldens glyphs more the lighter their color is, in four
    steps of its luminance: its glyphs are rasterized for each
    `text.Shade` of the text's color. `text.Thick`, for text a
    `ui.Font` thickens (the terminal's `Font.Thicken`, as Ghostty's
    font-thicken), smooths at the strongest step whatever the color and
    the user's setting, and `text.Flat`, for text a `ui.Font` draws
    `Antialiased` (as browsers draw `-webkit-font-smoothing:
    antialiased`), does not smooth; other engines draw both as other
    text.
  - *Windows.* Glyphs take the rendering mode and grid fitting DirectWrite
    recommends for their font and size (`IDWriteFontFace3`'s, which from
    about 1.9 pixels a DIP downsamples natural symmetric rendering, as
    Direct2D draws), ClearType where the system smooths
    fonts with it (`SPI_GETFONTSMOOTHINGTYPE`, with the pixel geometry and
    ClearType level of the system's rendering parameters) and the glyph is
    on an opaque background (the root's, or that of an element around it
    holding all of it that shows, as a pane beside a sidebar over a
    material), and are aliased where the system does not
    smooth fonts. Renderers blend them as Direct2D does, with the gamma
    and enhanced contrasts of the system's rendering parameters
    (`scene.TextParams`, Windows Terminal's reproduction of Direct2D's
    shaders), and half again as much contrast for the families Direct2D
    finds too thin for antialiasing, such as Courier New.
  - *Linux.* Pango takes the font options GTK 4 gives its labels, which
    package ui reads from GTK's settings (`platform.Theme.FontRendering`,
    given to `System.SetFontRendering` with the interface font). Where
    `gtk-font-rendering` is automatic, GTK's default since 4.16, they are
    grayscale antialiasing, slight hinting and unhinted metrics with glyph
    positions left fractional, so text measures in fractions of a DIP as
    on the other platforms (#4137); where it is manual, and on GTK 4.14,
    they are the desktop's `gtk-xft-*` antialiasing, subpixel order and
    hint style, with metrics hinted to whole pixels and glyph positions
    rounded as `gtk-hint-font-metrics` says (GTK 4.14 hints them at scale
    1), as a GTK 3 label has them. Without GTK's settings (a `ui.Tester`),
    text takes the automatic options unless `TesterOptions.FontRendering`
    sets them. Subpixel antialiasing draws subpixel
    glyphs.
  - *Decorations.* `System.Decorate` places underlines and strikethroughs
    as the platform does: Core Text's own geometry for AppKit, snapped in
    points, an underline as low and thick as the fonts under it want,
    skipping the ink of descenders (but a link's, on hover:
    `SolidUnderline`), a strikethrough through the middle of
    the x-height, from the text's start to its width rounded up to a
    point; Direct2D's, an underline at the font's offset rounded to whole
    pixels from the snapped baseline, a strikethrough from the baseline as
    laid out, with edges where its eight samples across and down a pixel
    put them; GTK's, at Pango's metrics rounded to whole pixels, as GSK
    fills the rectangles PangoRenderer gives it, the underline along a
    run's ink and advances, the strikethrough along its ink; dotted
    underlines' dots on whole pixels. Plain text underlines in `ui`
    (`ui/decorate.go`) also read Pango's font underline position and
    thickness on Linux (`System.UnderlineMetrics`), so they sit on the
    same pixels as GTK 4 labels.
    `LineStyle` overrides the font: a thickness (`DecorationThickness`)
    around the line's middle, and an underline's offset
    (`UnderlineOffset`, CSS's `text-underline-offset`), its top that many
    DIPs from the baseline the engine draws on, in whole pixels, for every
    engine, the browsers' canvas included; Core Text skips the ink where
    the offset puts the underline.
  - *Joined glyphs.* Renderers blend each glyph in turn, as Core Graphics
    and Direct2D do, but cairo adds the coverage of a run's glyphs before
    blending it, which differs where antialiased edges of neighbors share
    a pixel. There, on Linux, package ui has the text system join them
    (`System.GlyphRun`): their coverage added and clamped, cached as one
    bitmap, for glyphs on one baseline.
  - *Strokes.* `TextStroke` draws each glyph's stroke as a mask of its
    own (`System.StrokeGlyph`), made in Go from the glyph's coverage for
    every engine: the coverage dilated by half the width less the
    coverage eroded by it, each edge pixel's coverage placing the edge
    within it, so the stroke is centered on the outline, round at its
    corners and as smooth as the glyph; color glyphs stroke their alpha.
    Cached with the glyphs, under a key with the width, and drawn by
    every renderer as any mask glyph, all of a text's before its glyphs
    (`paint-order: stroke fill`). The attribute `ui.TextStroke`, which a
    text or a run takes, links it, so that apps that stroke no text do
    not.
  - *Shadows.* `TextShadow`, a text's or a run's, draws each glyph's shadow
    as a mask of its own (`System.ShadowGlyph`), the glyph's coverage
    (the alpha of a color glyph) blurred in Go by a separable Gaussian
    of sigma half the blur, as CSS has it, padded by three sigmas and
    capped at 64 pixels. Cached with the glyphs, under a key with the
    sigma, and drawn as a mask glyph at the offset, all of a text's
    before its strokes and glyphs. The attribute `ui.TextShadow` links
    it, and is the only way to give one, so a shadow that paints is one
    that linked it.
  - *Tabs.* `s.TabSize` sets tab stops every that many spaces of the
    style's font, letter spacing included, from the start of each line,
    which each engine takes natively: Core Text's paragraph style (no
    tab stops but a `DefaultTabInterval`), DirectWrite's
    `SetIncrementalTabStop`, a Pango tab array of one stop, which it
    repeats, and the canvas engine's own lines, which otherwise measure a
    tab as the canvas does, as a space. The first `TabSize` links it
    (`System.UseTabSize`), as `Justify` does `UseJustify`.
  Paths drawn with
  `Painter` are masks in the coverage atlas, rasterized by `internal/vec`,
  cached by their shape relative to the pixel grid in quarters of a pixel,
  to which their points move first: a path looks the same whichever path
  of its key drew its mask first. A path too large for one mask, over
  4095 pixels a side, draws as tiles of it (`pathTiles`), each a mask of
  the whole path clipped to the tile: only the tiles that show and that
  its edges reach, and, inside a fill, tiles covered whole, which share
  one mask: those its edges wind around by its rule (`Path.FillRule`),
  which also picks the mask's (`vec.Rasterizer.MaskEvenOdd` for
  `EvenOdd`) and keys it, as it keys a path's clip. A path larger than
  a tile (511 pixels a side) draws as tiles too when the atlas has
  lately had no room for a path's mask (`pathCrowdedPaints`): such a mask takes a shelf of the atlas of its
  own, mostly empty for a long thin stroke, and a few of them, as wires
  redrawn every frame, leave no room for the frame's other paths, which
  would not show. A path whose mask finds no room draws as tiles at once,
  and the runtime's repaint (`System.MakeRoom`) draws the frame's large
  paths as tiles, which pack eight to a row of the largest atlas: the
  room made lets go of the masks of those the frame's paints drew before
  (`System.Unkeep`), which it would keep as the frame drew them, and
  which would leave the tiles no room. A mask wider or taller than the
  current atlas (including its padding pixel) does not start that lasting
  tiled mode: the atlas can grow to its dimensions, and other paths keep
  trying whole masks so their dimensions guide that growth too, without
  rasterizing bitmaps whose dimensions cannot fit yet. If the
  coverage atlas is still full before the last recovery paint, the runtime
  releases large paths' masks and switches to tiles: a tile, icon or glyph
  may have found no room, without a whole path mask failing. Cached tiles
  go too when switching to tiled mode, so their lasting shelves leave room
  for transient tiles. Already-tiled frames keep that cache for compaction;
  repeated mask requests can use lasting shelves even if their first
  allocation failed or their cached mask was released, falling back to
  transient shelves when only those have room after `MakeRoom` has run
  that frame. The first lasting miss still requests recovery, so stale
  masks cannot keep a repeated mask transient indefinitely. What the
  largest atlas still has no room for, as the links of a node editor
  under a zoom that changes every frame, whose masks take many times
  what it holds (#1841), spills (`pathSpill`): in the frame's last paint,
  and, the atlas at its largest, in the paints after one that spilled
  without asking for room (`System.TryMask`), a mask that misses is drawn
  on the CPU (`raster.Layer`) into a layer of the frame, a bitmap that
  the scene shows (`OpImage`) where the path would draw, with the paths
  after it until the scene adds anything else, so that they keep their
  order, through an atlas of the layer's own drawn into it whenever it
  fills. Glyphs cannot draw there: when the last paint comes with glyphs
  of text left out (`System.GlyphsLeftOut`), as large paths painted
  before the text keep the atlas full frame after frame, the room made
  lets go of the large paths' masks, and those paths spill at once,
  without trying the atlas, in that paint and the `pathCrowdedPaints`
  after it, so that the text gets their room. Only a mask's cells that
  are not empty are drawn, and paths drawn there whole take tiles of 128
  pixels. A tile of a dashed stroke strokes only the dashes within its
  reach (`strokeDash`), not every dash of the path, and the rasterizer
  sums each row only from the first to the last cell its edges reached
  (`vec.Rasterizer`'s spans), filling the rest, so that a long thin
  path's masks cost about what its ink does. Under a transform, as a
  layer composites masks under a pan and zoom, the CPU renderer skips
  the cells of pixels that sample none of a large mask's ink
  (`raster.inkCells`), and the pixels whose samples are empty. A layer composites what
  its paths would, within the rounding of its 8 bits, and ends with a
  part painted again by itself (`paintPart`), whose layers its next paint
  reuses. A layer draws into a bitmap of its scene's size (`spillSheet`)
  only until the scene draws anything else after it, keeps what of it
  shows, and leaves the bitmap to the next layer: a canvas of many runs of
  paths, whose layers last, keeps none. The first spill is logged once, and so is a path that still
  cannot draw (`pathLost`: wider than `pathSpanMax`, or more than
  `pathTilesMax` tiles of it showing). On the
  pixel grid tiles show the pixels of one mask; under a transform off
  it, a faint line where they meet. `Path.Contains` counts the winding
  of the path flattened at four times its scale; an element's `HitTest`,
  kept in its state, is one more test of `engine.contains`, after its
  box and its own clip. A stroke's mask is the outline of
  its center line, each edge drawn once (`strokeInto`): one side,
  turning at corners and ends as the path's joins and caps say
  (`Path.Join`, `Path.Cap`), and back along the other. Its dashes (`Path.Dash`) are cut from the center line as the mask
  is drawn, from where each polyline starts in their pattern, so that a
  trimmed path's dashes stay where they are, and its key holds that place,
  in quarters of a pixel within one pattern, with the caps, joins and
  dashes. As in Skia, a dash through the start of a closed subpath is one
  dash, and the point between a dash and a gap is in the gap. Square caps
  reach past half the stroke's width, and miter joins as far as the points
  of its corners do within the miter limit (`flatPath.reach`, from the
  points the mask draws), and the mask and its tiles reach as far.
  Opaque `Painter.StrokePolyline` on a GPU is the exception: each segment
  is a rotated fill with round ends, drawn as other fills are, without a
  mask; translucent ones, and the CPU renderer, take the mask's way, so
  that overlapping segments do not show darker. A translucent line of one
  segment overlaps nothing, and is a rotated fill too: the stripes of a
  diff's fillers are hundreds of these, whose one mask would be as wide
  and as high as the filler in view is high, rasterized again as that
  changes, and drawn that large for each stripe.
  So are icons: `internal/svg` parses SVG documents (with `encoding/xml`
  and its own small CSS cascade) into nodes of paths, paints and layers,
  and draws them on the CPU with `internal/vec`, compositing gradients,
  group opacity, clip paths and masks in layers of premultiplied pixels;
  `ui.Icon` keeps the coverage of that drawing for each size, which the
  GPU tints like a glyph, and `ui.Image` the colored pixels, as images
  whose textures it updates in place when only the text color changes.
  The cascade substitutes custom properties (`var()`) and evaluates
  `prefers-color-scheme` media queries; a document that has them is
  compiled twice, light and dark, and `ui.Image` draws the one the
  theme's `Dark` picks (`SVG.WithDark` fixes it). Text elements compile
  to runs of one style and position that `svg.Doc.Draw` lays out through
  an `svg.Fonts` it is given: ui's shapes each run with the text system
  (`System.Shape`) and rasterizes its glyphs on the CPU, at the size they
  show at, without the atlas (`System.GlyphBitmap`), into a coverage mask
  the renderer paints as any shape's, in document order; text under a
  rotation or a skew is sampled from upright glyphs. Markers compile to
  nodes at the vertices of their path. What the cascade and the compiler
  leave out, they report (`svg.Doc.Unsupported`, `SVG.Unsupported`).
  Text, markers and style sheets are linked only into apps that call
  `svg.Parse` (through `ui.ParseSVG`): ui's own icons, which every app
  with native UI parses, go through `svg.ParseBasic` (`parseIcon`),
  which reads presentation and style attributes alone, and a `Doc`
  carries the functions that compile and draw its text and markers.
  An atlas logs the rectangles that change, so renderers upload only those.
  DirectWrite methods taking floats are called through purego, which sets
  the floating point registers that `syscall` leaves alone on ARM64.
  Letter spacing and OpenType features go to each engine's own, so lines
  break with them: `IDWriteTextLayout1`'s character spacing and an
  `IDWriteTypography`, Core Text's tracking and a font copied with feature
  settings, Pango's attributes. So do the spans of rich text, which style
  ranges of runes (`text.Span`): DirectWrite's setters over a range, the
  fonts of a Core Text attributed string's ranges, Pango's attributes
  between byte indices. `Params.Spans` holds them encoded as a string, so
  `Params` stays a key of the layout cache. A span's letter spacing of 0
  is the text's unless `SpacingSet` makes it its own, which each engine
  sets over the span's range as any other (ui sets none: a run's zero
  `LetterSpacing` is the text's). Laying out reuses what shaping
  throws away: engines take the glyphs, runs and lines `shape` returns from
  a scratch each layout resets (`shapeScratch`), as the layout copies them
  into its lines, which share one allocation; Core Text keeps its buffers,
  the attributes of each font, and calls the functions of each layout
  through `SyscallN` rather than reflection. Colors, underlines and
  strikethroughs of spans only paint, by the rune each glyph starts.
  A span with an `ObjectWidth` makes its object replacement characters
  inline objects: boxes standing on the baseline, which lines break
  around and which draw no glyph (`Glyph.Object`), as a rich text
  editor's images, or the elements inside a `RichText`, which stand where
  their objects went. The line takes their height, and their descent
  (`ObjectDescent`, encoded only for objects), in the shared layout;
  each engine only gives them their width: Core Text through run delegates, whose
  callbacks return floats Go cannot, so they are leaves in assembly
  (`rundelegate_darwin_*.s`); DirectWrite through `IDWriteInlineObject`s,
  their places found by hit testing, as its glyph runs' are; Pango through
  shape attributes; the canvas engine as clusters of their width.
  A span's `BaselineShift` moves its glyphs and objects off the baseline
  in the shared layout too, as the room the line takes for them and the
  baseline its decorations are drawn from (`decoRange.shift`).
  The engines break a paragraph at one width, which is all DirectWrite's
  layouts take, so what else paragraphs need is the shared layout's
  (`paragraph.go`), alike on every engine. A first line's indent
  (`Params.Indent`) breaks that line narrower, then the rest anew from
  where it ends. Justification (`Params.Justify`) widens the spaces and
  the room after Han characters and kana of the lines the width wrapped,
  but the last of each paragraph, moving each glyph by the room the
  clusters left of it gain, so that carets and selection follow; it is
  linked in once a `TextShape` asks for it (`System.UseJustify`), as
  apps that do not justify text need none of it. The engines all break
  lines at soft hyphens (U+00AD) and draw them as they please: the layout
  hides those within lines (a glyph of no font and no advance, which
  keeps the caret's place) and draws a hyphen, the engine's glyph for
  U+002D in the soft hyphen's style, at the end of a line broken at one.
  Only Pango leaves room for it as it breaks, so a line whose hyphen does
  not fit is broken again, narrower by the hyphen, where Unicode's line
  breaking allows (else the hyphen overflows, as a long word does), and
  the rest anew (`breakLines`). The padding of a span (`text.Span.PaddingX`
  and `PaddingStart`, from the left and right of a run's `s.Padding`),
  which engines know nothing of, is the shared layout's too: `padLine`
  moves the glyphs of each line's piece of the span in, and those after
  it on, by the padding at both ends of each piece, as CSS's
  `box-decoration-break: clone`, and widens the line; a line that does
  not fit with the padding of its pieces is broken again, narrower by it,
  and the rest anew, and an ellipsis leaves room for it. A paragraph
  without an indent, a soft hyphen or a padded span is shaped once.
  `Params.Balance` (`s.Balance`) breaks a paragraph that wraps at
  narrower widths, bisecting to a quarter of a DIP, for the narrowest
  that keeps its count of lines (`System.balance`); `Params.Pretty`
  (`s.Pretty`) breaks again only its last two lines, when the last
  is a word alone, bisecting for the widest width at which the line
  before gives it a word and they stay two, at a space
  (`System.prettyLines`), which the first text or `TextShape` asking for
  it turns on (`System.UsePretty`). `Params.BreakAll`
  (`s.BreakAll`, inherited, and `TextShape.BreakAll`) breaks lines
  between any two graphemes (`Boundaries`) in one shared pass
  (`System.breakAllLines`), linked only when the first text or
  `TextShape` asks for it (`System.UseBreakAll`), slicing unbroken
  shaping on plain runs and reshaping split ligatures, mixed BiDi,
  joining scripts and tabbed lines so every engine breaks alike. The layout cache keys them with
  the other params, so a build lays it out once.
  `Params.TrimStart` and `TrimEnd` (`s.TextBoxTrim`, the element's own,
  with the edges of `s.TextBoxEdge`, inherited) trim a laid-out text's
  box as CSS's `text-box-trim` (`System.trimBox`): the first line's top
  to its over edge, the last line's bottom to its under edge, moving
  every line, baseline and glyph up by what the first loses and taking
  both from the layout's `Height`, so that carets, selections, paint and
  `s.Baseline` follow from the lines as they are. The cap height and
  x-height are the style's font's (`System.Heights`); the ideographic em
  box is that of the font setting the line's first Han character, kana
  or hangul, whichever font it fell back to, from its `BASE` table, else
  its OS/2 typographic ascender and descender where they span an em,
  else an em placed as its ascent and descent are (`ideographicOf`),
  read from the engines that read tables (`tableReader`: Core Text,
  DirectWrite, HarfBuzz under Pango). `MeasureHeight` doesn't measure a
  trimmed text. The attribute tells package `ui` as it is decoded
  (`sa.Uses.TextBoxTrim`), which turns trimming on in the window's
  system (`System.UseTextBoxTrim`): an app that trims nothing links none
  of it.
  A `RichText` is made of the elements made inside it
  (`ui/richtext_compose.go`): a `Text`, `Textf`, `Link` or `Spans` made
  there is a run (`kindRun`), a hidden node keeping its text, its style
  and its handlers, which follows its signals as any element. The
  paragraph makes its spans from its runs, in order, as it lays out after
  one of them changed, came or went (`compose`, `runChanged`), each run's
  style over its own (a background, with its corners and padding:
  `Radius`, `Padding`). Any other element takes an object replacement
  character of the text, which the inliner (`ui/inline.go`) sizes as an
  inline object as wide as the element measures, standing on the
  baseline by the element's first baseline, and places the element at.
  A run takes no hit of its own: the paragraph finds the run under the
  pointer by the boxes of its runes (`Selection`) and gives it its hover,
  its clicks, its tooltip and its menu; it keeps the focus while Tab
  walks its links, and paints their focus rings. A run's box (`absRect`)
  is around its words, for its tooltip and the `Tester`. A run with a
  pose or a blur paints apart (`ui/richtext_pose.go`): the paragraph
  paints the other runs' words, then each such run's under its pose,
  a blurred one's into a layer of its own (the run's `Element.Blur`
  state, `ui/richtext_blur.go`) drawn blurred as an element's is; the
  pointer finds a posed run's words where they show. A pose in 3D is a
  projective map (`pose3D`), under which the glyphs, or the blurred
  layer, paint as an element's do in every renderer; with
  `BackfaceHidden`, a run whose back it turns paints nothing, takes no
  pointer and reads offscreen (`backTurned`, as `visiblePart`). Assistive
  technology sees the links and the elements that are more than text as
  nodes inside the paragraph's. All of it is reached through
  `engine.inline`, which `RichText` sets, so that apps without one link
  none of it.
  Fontconfig knows no desktop's interface font, so on Linux `system-ui`
  stands for the family of GTK's `gtk-font-name` first
  (`platform.Theme.UIFont`, which package ui gives `SetUIFamily` with each
  change of the appearance).
- **Atlas lifetime.** A mask drawn for the first time goes to the
  transient zone at the bottom of the atlas, which the next frame frees,
  and moves to the lasting zone at the top once another frame draws it, so
  animated shapes never fill the atlas. When an atlas fills up during a
  frame anyway, the engine calls `MakeRoom`, which repacks what the frame
  drew, grows the atlas when that is much of it (what the frame left
  out counting once, however many times it draws it) and forgets the rest, and
  paints the frame again: no frame shows with glyphs missing. The mask
  atlas starts at 256×256, and the color atlas at one transparent texel
  until a color or subpixel glyph draws. Growth accounts for the width
  and height of missing bitmaps as well as their area, so long thin
  paths fit on the repaint too. The first glyph can grow an empty atlas
  immediately, without invalidating anything already painted.
  At idle, `System.TrimAtlases` halves each shared atlas larger than 4 MiB
  while the last 360 frames' glyphs and runs and the last frame's lasting
  masks fit in half the smaller area. A shrink changes the generation,
  so even a frame waiting to be shown paints again with the new positions.
- **Renderers.** `internal/gpu` turns a scene into instanced quads, in
  batches that share a scissor rectangle and an image, for a
  shader that computes the signed distance to rounded rectangles, Evan
  Wallace's blurred rounded box, gradients, stripes, the dashes of borders,
  atlas coverage and the innermost rounded clip; outer clips are scissor
  rectangles, and a clip reaching into an outer one's rounded corners cuts
  with that one's mask as well. The builder omits operations wholly hidden by the certainly
  opaque core of a later fill, keeping at most eight occluders and treating
  backdrop-reading effects as barriers. Its planner shares clipping rules
  with drawing, grows shadow support before transforming it, and skips
  scenes without potential opaque fills. Large shadows with a caster and
  border-only fills draw as scissored strips that leave out where their
  output is zero: inside the caster, between a border's edges, and outside
  a border's outer edge. With round corners they draw in bands of rows
  (`gpu/bands.go`), each drawing only the columns between where the outer
  edge may reach and where the inner one certainly covers, so a circle a
  pixel wide shades about its length rather than its box; the bands across
  the corners are as many as pay for their draw calls (`bandCost`). With
  continuous corners they draw around one rectangle. These scissors never
  change a clip mask's sampling coordinates. Both transformations are shared by all GPU backends.
  Large fills, shadows and images with continuous corners (negative radii,
  which only Metal gets) draw as nine-patches (`gpu/corners.go`): their
  corners' boxes as they are, and the cross between them as a twin with
  square corners, in batches whose pipeline lacks the curves' code. Away
  from the boxes the shader computes the same value either way: a fill's
  pixel area, and a blurred shadow whose samples miss the curved rows or
  whose blurred sides round to 0 and 1 (9 sigma from the curve). Each
  piece is a draw call of its own (its scissor rectangle), so a shape is
  cut only where the twin's pixels, within the shape's quad, save more than
  the pieces' calls cost (`pieceCost`): small shapes, near their corners
  everywhere, stay whole and join their neighbors' batches.
  Metal opts into three further builder capabilities: marking fills whose
  clip coverage is one, splitting opaque cores from blended edges, and
  batching by fragment class, the last of which Direct3D 11 takes too. OpenGL
  keeps the original instance flags and class-independent batching. Metal binds the instance buffer
  once a pass and draws each batch with its first instance as the base
  instance, which `[[instance_id]]` includes; a batch binds its pipeline,
  image, clip mask and scissor rectangle only when they changed, with
  selectors looked up once, and the scissor goes by pointer
  (`setScissorRects:count:`) rather than through a reflective purego
  function: messages from Go cost about half a microsecond each. An effect draws in a batch of its own, with a pipeline of
  its own, which the renderer makes the first time the effect draws; one
  reading its backdrop draws after a backdrop step (`Builder.Backdrops`):
  the renderer ends its pass, reads the backdrop's area of what it drew
  (Metal from the drawable, which is not `framebufferOnly`; Direct3D 11
  and OpenGL from a copy of the area, `CopySubresourceRegion` and
  `glCopyTexSubImage2D`, whose rows go up), averages and blurs it with two
  small pipelines (`down` and `blur`, scissored to the texels they
  compute, reading them with `Load`, `read` or `texelFetch`) into textures
  as large as the frame's largest backdrop, and goes on with the pass, the
  backdrop bound for the effect. An image drawn blurred goes through the
  same two pipelines before the frame's pass, which the builder asks for
  as it meets it (`Builder.BlurredImage`), from the image's texture into
  one of the frame's own, in BGRA8 whatever the frame's format, reading
  what lies beyond the image as transparent (`gpu.PassClear`); OpenGL
  reads canvases flipped and uploaded images not (`gpu.PassUnflipped`).
  The stops of gradients travel in a texture of 32-bit floats the
  builder fills each frame (`Builder.Stops`, two texels a stop: its
  color, then its place and its color in Oklab), bound to texture 9 (t10
  in Direct3D), from which the shaders' `stopsAt` mixes them as
  `internal/raster` does. Each renderer draws scenes offscreen for
  the tests of packages defining effects (`RenderOffscreen`,
  `NewOffscreen`).
- **Canvases** (`scene.NewCanvas`, `ui.Canvas`) are images drawn from a
  scene of their own. `Canvas.Draw` paints into its scene with a painter
  of scale 1 sharing the window's atlases, which the scene leaves for its
  own once painted (below), and lists it in the frame's
  `Scene.Canvases`, inner canvases first as they finish. Before a frame,
  each renderer draws the canvases it lists or shows whose version its
  texture does not hold (`Scene.EachCanvas`, those a canvas shows before
  it), each with a builder of its own, into a texture in the frame's
  format before effects: Metal into a BGRA8 render target in the frame's
  command buffer, Direct3D 11 into a BGRA render target view (the dynamic
  instance buffer, mapped with discard, serves all), OpenGL into a
  framebuffer object, whose rows go up, so that image instances showing
  it flip their texture coordinates (the samplers take source rectangles
  either way round). A canvas's texture lives as long as the canvas
  (`weak.Pointer`), not drawn again when shown; a transient canvas's,
  drawn anew in every frame that shows it, as an effect's, only while
  frames draw it: the renderers' sweep every 120 frames frees it, rather
  than wait for the canvas to be collected, which the little of Go's heap
  it takes may put off for minutes while its texture takes megabytes. The CPU renderer draws
  canvases into their `Pix` (`PixVersion`).
  A renderer draws a canvas from its scene whenever it has not its
  texture: one made anew, as after the GPU went away or a low-memory
  warning, Metal's after it freed its textures while the window was idle,
  another window's, or the CPU renderer for a capture. That may be long
  after the frame that painted the scene, when the atlases every window
  shares hold other bitmaps where its glyphs were (`System.MakeRoom`), and
  other masks (a mask drawn for the first time lasts for its frame
  alone). A canvas a view draws (`Canvas.Draw`), which it may do once,
  therefore gives its scene atlases of its own (`Scene.Own`), holding the
  bitmaps its glyphs show and no other, and renderers draw such a scene
  with them, in textures made for that drawing. A canvas painted again
  keeps the atlases it has while its bitmaps fit them and take a quarter
  of their height or more, so that one drawn every frame makes none in
  most. The glyphs and paths left out as the canvas was painted, the
  shared atlas having no room for them, stay left out; the paths that
  spilled stay in their layer, which the canvas's scene shows
  (`pathSpill.shown`). The layers of effects and of `Cache` keep the
  window's atlases: every frame painted whole paints their scenes again.
  Near square corners, coverage is exact, the area of a pixel
  inside the box, so lines thinner than a pixel cover as much as they
  should, as text decorations need. A fill's border widths travel in its
  texture rectangle, which fills do not use, and a glyph's gamma ratios
  and contrast in its radii. Each instance is thirteen float4s, including
  its two affine rows. The shader writes a second color, the source's alpha of each channel, and
  renderers blend with it (dual-source blending): it is the color's alpha
  but for subpixel glyphs, whose subpixels cover each channel by its own.
  OpenGL ES without `EXT_blend_func_extended` blends the mean of their
  subpixels instead. A hole is an opaque fill in a batch of its own
  (`Batch.Hole`), blended with a source factor of zero: the destination
  keeps one minus its coverage, as the CPU renderer's `erase` does. Every GPU renderer draws these instances:
  - `internal/gpu/d3d11` with a shader compiled to DXBC ahead of time
    (on Windows, with the system's `d3dcompiler_47.dll`), so apps carry no shader compiler. The
    generated file records the SHA-256 of the source it came from, line
    endings aside (`gpu.SourceSum`), as Metal's does: bytecode older than
    `shader.hlsl` falls back to compiling that with the same DLL, which
    Windows has, and its test fails. Both compilation paths enable IEEE
    strictness with optimization, avoiding a native compiler optimizer crash
    on transformed coverage sampling. Batches of a class (`gpu.Class`) draw
    with shaders of their own (`classes.hlsl`, after `shader.hlsl`, whose
    functions they share, which leaves the sources effects are compiled from
    as they are): instances of a class are not transformed, so they leave out
    the general shader's coordinates, pass on 6 to 10 values rather than 15,
    skip the clip where the vertex shader finds it holds the whole quad, and
    write one color, blended by its alpha, but for subpixel glyphs, which need
    dual-source blending. A plain fill takes 83 instruction slots rather than
    the general shader's 3,627. A set of classes draws with the first of
    `classShaders` holding them, made as first drawn: each class, the sets that
    small batches join most, and all of them, which still costs less than the
    general shader, which only transformed instances and effects need. The
    renderers of a process share one Direct3D 11 device and its immediate
    context (`shared.go`), with the shaders, input layout and states, which
    never change: a device costs the driver tens of megabytes, which a
    window each would multiply (#1517). Each keeps its swap chain and what
    its frames change. On hardware the Windows compositor borrows the
    same device, which goes with its last borrower. They draw
    on the main thread, each frame binding all it draws with; the device is
    multithread protected (`ID3D10Multithread`) all the same, so that DXGI's
    calls on a swap chain from another thread are serialized with the
    context's. The compositor or a renderer can first detect device
    removal. Renderers holding the old device fail their next frame
    (`Render`), and their windows make them again on the new one, as
    after any failed frame. A device made with WARP gives way the same way to one on the GPU
    once a renderer made can make one, as a window drawing in software
    tries from time to time. It draws
    into a flip-model swap
    chain on the surface's window, or, over a material, one for
    DirectComposition shown on it, with WARP when no hardware device
    works. At most one frame waits ahead of the screen, not DXGI's three,
    and `Present` does not block for
    it: the swap chain's frame latency object (`latency.go`) tells room
    for a frame, and a frame drawn before there is presents once there is,
    as a goroutine waiting on the object has the main thread present it
    (`SetPost`); frames paced by the display (`WM_PAINT`, but a resize's
    and `FrameNow`'s) are not built meanwhile (`Renderer.Ready`). Every
    present takes one of the object's signals, so its count stays the
    frames the screen can take. Frames that make the refresh without building
    ahead, as the last ones' cost tells (`frameCost`: the main thread's time and
    the GPU's timestamps, taken after the frame's clear, which waits for the
    window manager to give the buffer back; a frame no `Ready` started, as a
    resize's, counts none, its main thread's time not known), build once it composed the last
    (`DwmFlush`) and there is room, and present with sync interval 0, to show at
    its next composition. A frame presented with sync interval 0, including a
    pending frame presented by its waiting thread, counts only the GPU time
    after its first use of the back buffer (its first draw, or the copy reading
    it for a backdrop), capped at one refresh: the wait for the buffer before
    that is pacing, not cost. When the estimated cost reaches 45% of a known
    refresh period but stays below 75%, waiting for composition can cost
    another refresh. With a waitable swap chain these frames instead pace
    their starts a refresh apart on the renderer's wait thread. They still
    need room before building, and present with sync interval 0. A wake
    more than half a refresh late restarts the schedule. After more than two
    refreshes without a present, the next regular frame still uses sync
    interval 1. Frame cost samples are bounded by one refresh, and when the
    previous estimate fit, a single main thread stall longer than two
    refreshes contributes only its GPU time so an isolated hitch does not
    hold frames in sync interval 1 for dozens of refreshes; consecutive
    stalls count in full and recover within six light frames. Once the
    estimate reaches 75% of a refresh, frames otherwise count as fitting
    again only below 85% of that share so a marginal frame does not switch
    paths; a counted stall releases at 75% to keep the six-frame recovery.
    Heavier frames build ahead and present with sync
    interval 1, which keeps them at the display's pace a refresh later. A frame of a new size is
    presented at once (sync interval 0), not after the frame queued
    before it, and waits until DWM shows it (`DwmFlush`), so a live
    resize shows no stretched frames: the window takes its next size
    with the frame of that size. DWM may still show the window at its new
    size a refresh before that frame (#222), so the window's swap chain
    shows its frames unscaled (`DXGI_SCALING_NONE`) with the content's
    background beyond them (`SetBackgroundColor`, from
    `scene.Scene.Background`), and the window paints what it grew by
    around its surface with that background before fitting the surface
    to it (`platform.BackgroundSurface`, `fillUncovered`): what shows
    meanwhile is the background, not black. As the window shrinks, the
    surface takes the new size and presents its frame before DWM takes
    the window's, so DWM may show the window at its last size for a
    refresh, and around the surface the window's own pixels where the
    surface was, which the swap chain covered: the window paints them with
    the background too, under the surface, at each size (`fillUnder`),
    unless its frames are drawn in memory onto them. Until a frame of its
    content shows in it, the window is cloaked (`DWMWA_CLOAK`, from the
    surface's creation): shown, it would show white while the renderer
    starts and the first frame draws, a few hundred milliseconds (#905).
    Windows sends it `WM_PAINT` all the same, and uncloaks it after the
    one whose frame reached the surface (`platform.FirstFrameSurface`),
    or a second after it was shown without one (a timer, which only an
    idle main thread lets fire). A frame, presented or painted with GDI,
    reaches DWM a refresh or more after the window, which would show
    without it, so the window stays cloaked until DWM composed the frame
    (`DwmFlush` on a goroutine, within four refreshes at 60 Hz), then
    uncloaks on the main thread (#1591, #3746). A window made hidden gets
    no `WM_PAINT`: its first frame is drawn while it is hidden
    (`drawHidden`), which makes it ready to show. It uncloaks right before
    it shows, as DWM plays its open animation only for a window that is
    not cloaked then (#3634); the animation fades it in, with its frame.
    Only where the user turned window animations off does it show cloaked,
    and uncloak as above. A frame drawn in memory while the window was
    hidden, as the first is while the Direct3D device is made, is held and
    painted as the window shows (`paintHidden`). GDI refuses, without an
    error, pixels in memory that spans two reservations, as Go's heap has
    every 4 MB on Windows: the rasterizer's are outside the heap
    (`allocPixels`), and a frame GDI refuses is drawn from a DIB section
    (`setDIBits`). A present that DXGI reports occluded leaves the next
    frame to draw whole. Resizing the buffers takes DWM longer
    than a frame for a window about as large as a 4K screen, so while
    the window changes size the swap chain has three buffers a quarter
    larger than the window, until a frame a second after the last change,
    which a timer asks for, gives it two of the window's size again. The
    unscaled swap chain shows those buffers whole, from the top left
    corner, and the window clips them: showing only the window's size of
    them (`SetSourceSize`) would stretch that part over the buffers' size,
    magnifying the frame (#892), as it does for a swap chain for
    composition. A frame drawn whole fills what is beyond it in the
    buffers with the content's background (`clearWhole`), which shows
    where the window grows within them. A swap chain that stretches, where
    the unscaled one is refused, shows the window's size of the buffers.
    The swap chain flips in sequence (`FLIP_SEQUENTIAL`), so that a frame
    draws only what changed since the last, as Metal's (below): DXGI keeps
    what each buffer holds, and as a frame is presented with the
    rectangles it drew as its dirty rectangles (`Present1`), copies into
    it what the last frame changed outside them, so there is no buffer
    age to track. The frame clears the rectangles
    (`ID3D11DeviceContext1::ClearView`, which Direct3D 11.1 has, WARP too)
    and draws the batches that draw there (`gpu.Builder.BoundBatches`)
    scissored to each, uploading only their instances into the buffer it
    maps anew (`D3D11_MAP_WRITE_DISCARD`), whose rest no draw reads; a
    frame that changed nothing is not presented. With WARP, on a runner
    without a GPU, a caret blinking in a window of 1280×760 pixels took a
    tenth of the CPU's time it took drawn whole;
  - `internal/gpu/metal` with a shader in Metal Shading Language
    compiled into a Metal library ahead of time (on macOS, with
    Xcode's `metal` tools, and for iOS's devices and simulator, which
    `shaderlib_ios.go` tells apart by `SIMULATOR_DEVICE_NAME`), which
    spares a first launch the 100 to 150 ms Metal takes to compile the
    source until it has cached it; a library older than `shader.metal`
    falls back to that, and its test fails. It draws into a CAMetalLayer
    it adds to the surface view's layer. The command queue, shaders,
    sampler and placeholder texture are made on demand. A frame that
    changes the layer (its size, scale or pixel format), or shows web
    views, which move in the window's transaction, presents with the Core
    Animation transaction (`presentsWithTransaction`), so a live resize
    shows no stretched frames; the others present as soon as the GPU has
    them (`presentDrawable:`), sparing a pass of AppKit's display cycle
    and a commit of the transaction each: an animation at 120 Hz takes
    about half the main thread's time it would. A resize's frame that
    AppKit asks for (`updateLayer`) after one presented with the
    transaction, outside a live resize, draws at the display link's next
    tick, as for a window resized from its view, or right after the frame
    that took back the drawables given back when idle: drawn in AppKit's
    display of the view, presented with the transaction too, it did not
    show, and the window kept the last frame stretched to its new size
    (#1044). So does one asked for after a pause, which would otherwise
    draw from the backend's queue (`drawSoon`) in a pass of its own, and
    not show either. A display link's tick after a frame presented with
    the transaction commits it before drawing, as that frame keeps its
    drawable until then, and the next could wait a second for one. The
    main thread never waits for the display: after each frame presented
    as soon as drawn, a goroutine on a thread of its own (`present.go`)
    takes the next frame's drawable, which `nextDrawable` holds back while
    the display holds the others, most of a refresh at times. A frame that
    comes while it does is built at once, its canvases and instances
    ready, and waits (`pendingFrame`); once the goroutine has the
    drawable, it has the main thread (`SetPost`, through
    `surface.Conn.Post`) draw the frame into it and present it. Frames of the display link's ticks
    (`platform.SurfaceEvent.Paced`) are not built while one waits
    (`Renderer.Ready`, `windowHost.waitDisplay`): the next draws once it
    was presented (`platform.PacedSurface.FrameNow`), at the time its tick
    asked for it, so that what moves keeps its pace; the link keeps
    ticking meanwhile. Other frames, as a resize's, draw the waiting one
    first. Frames presented with the transaction, which change the layer,
    take their drawable on the main thread, as the first after a pause
    does, after any being taken. Building a frame before its drawable
    comes, as blocking for it did, keeps the GPU as busy: building only
    once the drawable came drew a sixth fewer frames where the GPU took
    most of each refresh. Instances use two frame slots, for
    the main target and each canvas, and a slot waits only for the command
    buffer that last used it. Updating an atlas or image texture in place
    still waits for every frame in flight. Rendering a canvas into its
    texture stays ordered on the command queue. The layer keeps three
    drawables, as Core Animation makes while a window animates: with two,
    on a ProMotion display, frames waited for one most of each refresh,
    and a fifth of the frames went undrawn. The third costs a frame of memory while a window animates.
    Waiting for a drawable remains separate from waiting for an instance
    buffer, so offscreen encode timings do not establish presentation latency.
    Opaque fill cores use an unblended pipeline in BGRA8; float16 keeps
    blending to preserve its interpolation rounding, and GPUs outside the
    Mac2 family keep to the blended one: one such GPU, an Intel Haswell
    whose driver OpenCore Legacy Patcher backported, hung in the unblended
    pipeline (#1566), and blending them costs only that GPU's tile-based
    win of writing without blending. Fragment functions are
    specialized by batch class and continuous corners, with general shaders
    as an identical fallback. Runs of small batches of different classes
    (each covering at most 128×128 pixels, as a box's shadow then its
    fill) join into one batch whose function holds just their classes'
    paths (`Batch.Joined`): a draw call costs the CPU more than those
    pixels cost the joined function. A worker compiles and warms these pipelines,
    cached per device, outside the frame path. Renderer release stops and
    joins that worker before releasing its shader library. Float16 shadows
    stay general, and fills with fractional opacity avoid the plain class,
    because specialization otherwise changes rounding. GPUs outside
    Metal's Mac2 family (`supportsFamily:`), as Intel's Haswell, draw every
    batch with the general pipeline, compiling and warming none, and keep
    their batches together: one such GPU, on a driver backported by
    OpenCore Legacy Patcher, hung while specialized pipelines compiled
    (#1566). Function constant
    indices 0 through 7 belong to the renderer; effects start their own at 8.
    Two seconds after the last frame, as the
    driver frees its own memory of frames, a timer shrinks the drawables
    to a pixel, until the next frame makes them again, and releases GPU
    instance buffers, atlas/image textures and backdrop textures: an idle
    window keeps one frame of memory. Core Animation may keep the
    drawables of the old size until it hands out one of the new, so the
    presenter's goroutine then fetches one, a pixel big, which the next
    frame lets go of unpresented. A window nothing of which shows
    (`SurfaceHidden`, which `windowHost` passes on to the renderer,
    `SetOccluded`: a background tab, minimized, on another Space or
    covered) shrinks them half a second after its last frame instead,
    the one it drew as it went out of sight, so that windows out of sight
    cost a frame each, not two or three (#2040); a frame waiting for its
    drawable, or a drawable being fetched, puts it off rather than be
    dropped or waited for. The frame shown stays, as the layer's
    contents: the Dock shows it for a minimized window, Mission Control,
    a Space sliding in and captures for the others, and a window showing
    again shows it until the window server tells that it shows, rather
    than nothing. The next frame draws whole, at the window's size.
    Lowering `maximumDrawableCount` to two out of sight would save a
    frame only for that half second after a frame drawn out of sight, as
    Core Animation makes drawables as frames need them, and the third
    keeps animations from waiting for one once the window shows. Its
    drawables are not `framebufferOnly`, as effects sample the drawable
    for their backdrops.
    A frame draws only what changed since its drawable was drawn. Core
    Animation hands the layer's drawables out in turn, and each holds the
    frame drawn into it last: the renderer keeps, by the drawable's
    texture (retained, so that no other takes its address), what changed
    in the frames since (`gpu.Ages`, as EGL's buffer age says), found by
    comparing each scene with the last (`scene.Differ`, as the CPU
    renderer does), grows it by the backdrops of the effects it meets,
    and, while that is less than half the frame, loads the drawable
    rather than clearing it, copies a texel cleared to the frame's color
    over the area (with the `down` pass, so that the GPU converts the
    color as it does clearing), and draws the batches scissored to it,
    leaving out those outside: outside where their ops draw, by the
    Differ's bounds (`gpu.Builder.BoundBatches`), not their scissor
    rectangles alone, which are mostly the window's (a frame typing into
    a field above 200 rows drew 7 batches of 400, one call each). Each
    renderer's frame builder also takes the instances of the ops the
    Differ finds unchanged from the last frame it built
    (`gpu.Builder.Differ`, `replay.go`), with what put each in its batch,
    so the frame's batches are a whole build's, joined the same and drawn
    with the same shaders, whose drivers round apart: a partial frame's
    pixels are a whole frame's on any GPU. Typing above 600 cells built
    in 69 µs rather than 130. The
    area is up to eight rectangles apart
    from each other (`gpu.Part`, from the Differ's, which `gpu.Ages`
    keeps for each drawable, those that meet or nearly do merged, and
    past eight the two whose union grows least): a spinner in one corner
    and a progress bar in the other redraw themselves, not all between,
    each batch drawing once in each rectangle it meets, so that none is
    blended twice. A backdrop an effect reads is within one rectangle,
    drawn before the effect reads it. Apple's tile-based GPUs then load and store
    only the tiles the pass draws in: a caret blinking in a window of
    3200×2000 pixels takes 0.4 ms of the GPU a frame rather than 2.4,
    and a spinner 0.4 rather than 2.9, on an M5. Copying the last frame
    forward instead (a blit) costs about what drawing it whole does, 0.34
    ms against 0.43 at 3456×2000. A frame whose scene is the last one's
    draws nothing and takes no drawable. Apple does not document that
    drawables keep what was drawn: a drawable not seen yet, the drawables
    of a new size or format, and those after the timer shrank them draw
    whole, and `MYGO_PARTIAL=0` draws every frame whole. The pixels are
    those of the frame drawn whole, byte for byte: an op that the builder
    puts under another pipeline than in the last frame (a batch
    specialized for other classes, a pipeline made meanwhile) draws a
    unit in the last place apart here and there, so its bounds count as
    changed (`pipelineDamage`), as do those of a clip that starts or stops
    holding an op drawn under a transform, which it then cuts with a mask
    (`scene.Differ`); `TestPartialFramesMatchWhole` draws random scenes
    changing frame after frame into three targets in turn and compares
    each frame with it drawn whole. Colors
    outside the sRGB gamut (`style.Oklch`, as CSS's `oklch()`) are in a
    table of the scene (`scene.Scene.Wide`), which ops and glyphs point
    into with a 16-bit index (`Op.Wide`, in room the op's other fields
    leave); their `Color`, `Color2` and `BorderColor` hold the nearest
    sRGB colors, found as CSS Color 4 does (`internal/gamut`), which the
    CPU, OpenGL, Vulkan and Direct3D renderers draw, as `gpu.Builder` does unless
    `Wide`. The window host decides when a window draws them
    (`wideHold`): on a screen showing more than sRGB
    (`platform.WideGamutSurface`, `canRepresentDisplayGamut:` on macOS),
    from a frame with some until none came for two seconds, so that a
    blinking caret does not switch formats at every blink; those frames
    are the GPU's, and a window on an sRGB screen keeps drawing the
    nearest colors on the CPU. The Metal renderer (`SetWide`) then
    switches the layer to `RGBA16Float` in the extended sRGB color space,
    which keeps components outside 0 to 1 and which the system shows in
    the display's gamut, and draws with pipelines and backdrop textures
    of that format, made the first time. A uniform of the frame (the z of
    the vertex and fragment globals) tells the shaders: Oklab gradients
    then keep what their mix has outside sRGB, and effects read it as
    `e.wide`, as the glass does to take its tint in extended sRGB
    (`ui.Painter.EffectColor`);
  - `internal/gpu/vulkan` on Linux's desktops, with the shader in GLSL
    (`shader.glsl`, and `effect.glsl` for effects) compiled to SPIR-V
    ahead of time by `go generate` with glslangValidator
    (`shaders_gen.go`, guarded by `gpu.SourceSum` as Metal's and Direct3D's
    are), so apps carry no shader compiler; the modules are not optimized,
    since drivers optimize SPIR-V as they make pipelines, and the batches'
    classes are specialization constants of one module. Vulkan is called
    through purego (`vk.go`). Renderers share one device
    (`shared.go`), with the shader modules, layouts, sampler and pipeline
    cache, as Direct3D's do; each keeps a ring of frames in flight, each
    with its command buffer, fence, descriptors and host buffers, so the
    CPU records a frame while the GPU draws the one before. Vulkan draws on
    a GPU only: where `internal/linux` finds no GPU device, the Vulkan
    loader is not loaded at all, and a device Vulkan says is a CPU
    (lavapipe) is refused, unless `MYGO_GPU=1`: lavapipe draws slower than
    `internal/raster` and costs as much memory as a driver.
    `MYGO_GPU_DEVICE` picks a device by index or by part of its name;
    otherwise the renderer takes the first GPU in Vulkan's order, as GTK's
    Vulkan renderer does, preferring one that shares a non-linear DMA-BUF
    modifier with GTK when more than one GPU is present, so that GTK
    composites frames drawn on its own GPU: on a laptop with two, a frame
    drawn on the other GPU crosses between them in the linear format,
    which NVIDIA's driver fails to import from an Intel GPU and Hyprland
    rejects for offload on NVIDIA. `createInstance` enables the same
    window-system surface extension as GTK (`VK_KHR_surface` plus
    `VK_KHR_wayland_surface` on Wayland or `VK_KHR_xlib_surface` on X11,
    when available) so Mesa's device-select layer puts the compositor's
    GPU first in both instances' lists. A window's
    frames are DMA-BUFs (`dmabuf.go`): the renderer exports a few images
    once, of a DRM format and modifier both GDK and the device take, draws
    a frame into one the toolkit released, only where it changed since
    that buffer was drawn (`gpu.Ages`), and hands it to the surface
    (`platform.DMABUFPresenter`, `PresentDMABUF`), which GTK composites,
    or the compositor scans out, without a copy. Neither the CPU nor the
    main thread waits for the GPU (`syncfile.go`): the frame signals a
    semaphore whose sync file the DMA-BUF takes as its write fence
    (`DMA_BUF_IOCTL_IMPORT_SYNC_FILE`), which GTK and the compositor wait
    on, and a frame drawing into a buffer the toolkit released waits on
    the GPU for those still reading it, the buffer's fences exported as a
    sync file (`DMA_BUF_IOCTL_EXPORT_SYNC_FILE`) into a semaphore it waits
    on. Both ioctls are Linux 6.0's; before, or with
    `MYGO_VULKAN_SYNC_FILE=0`, the renderer waits for the frame's fence
    before it presents, which took 7 ms of each frame on a Radeon 780M
    where presenting with sync files takes half a millisecond.
    Between frames the images belong to the external queue family. Where
    GDK takes no DMA-BUF the device makes, the renderer draws into an
    image of its own and copies what changed into memory the surface shows
    (`platform.DamageSurface`). Loading the driver and making the device
    take tens of milliseconds, so `Prepare` makes the device on another
    goroutine as the first content window is made, and its first frame
    draws on the CPU if the device is not ready yet. `Offscreen` and
    `Frames` draw without a window, for tests and for the render plugin's
    videos. Effects draw with their SPIR-V module (`Effect.SPIRV`):
    compiled ahead of time by the effect's package from `EffectSource`,
    or, for a shader of package `ui/shader`, translated from its
    `shaderir` program at run time by `internal/shaderir/spirv` (pure Go,
    no compiler) into the renderer's stub module (`ShaderEffectStub`),
    whose function `effect` it replaces by name. A module compiled from an
    older `shader.glsl` does not draw on the GPU: the window draws on the
    CPU, with the effect's twin. `SetWide` draws into `RGBA16Float`
    targets, which no Linux window asks for yet: GDK tells nothing of a
    screen's gamut (`WideGamut` is false), and composites in sRGB;
  - `internal/gpu/gl` with the shader in GLSL 3.30 or GLSL ES 3.00, which
    the driver compiles when the renderer starts, since these versions
    have no compiled form every driver takes, and drivers keep what they
    compiled between launches, as Mesa and NVIDIA's do. It draws in
    browsers, with WebGL 2, which is OpenGL ES 3.0 (see
    [Browsers](#browsers-internalweb)), and on Android. Linux's desktops
    draw with Vulkan, so the GL renderer draws there only in its own tests
    (`ui/gpu_linux.go` makes no GL renderer). Instances draw from per-instance attributes,
    pointed at each batch's first since OpenGL ES 3.0 has no base
    instance. A frame draws only what changed since the last
    (`Renderer.Partial`, with `scene.Differ` and `gpu.Pipelines`, as
    Metal's), into a drawing buffer that keeps what was drawn, so there is
    no buffer age to track: it clears the rectangles of the area with the
    scissor test on, which `glClear` keeps to, and draws the batches
    scissored to each. A canvas's WebGL 2 context keeps
    its drawing buffer (`preserveDrawingBuffer`), which browsers then copy
    as they composite each frame drawn; in Chrome on an M5 a caret blinking
    still took a quarter of the GPU's time it took drawn whole, and a frame
    that changed nothing leaves the canvas alone. On Mesa's llvmpipe a
    caret blink in a window of 1280×760 pixels took a sixth of the time.

  On Linux, GTK 4 composites windows with Vulkan where there is a GPU,
  the API MyGo's renderer draws with, and with Cairo where there is none
  (`gpu.go`, see [Linux](#linux-internallinux)): a GL or Vulkan driver
  loads Mesa for good, some 50 MB of libraries (LLVM, which
  distributions' Mesa links, takes 19 MB as it loads), so an app drawing
  on the CPU without a GPU loads neither, an app with one loads Vulkan's
  driver alone, and the DMA-BUF formats a GPU renderer needs are asked
  of GDK only when one asks.

  `internal/raster` draws the same scene with the same formulas on the CPU,
  solid spans inside shapes and only the edges of shadows computed, and
  blends ordinary opaque mask glyphs in integers, retaining the general
  path for gradients, corrected/subpixel text and rounded clip edges. It
  redraws only what differs from the last scene (`raster.Renderer`, with
  `scene.Differ`, which compares the operations of two scenes from both
  ends), with the effects reading their backdrops that meets and those
  backdrops, in rectangles apart from each other (`AddBackdrops`): it is
  the renderer of tests, of `MYGO_GPU=0` and of Linux where Vulkan has no
  GPU device, and the one a window falls back to when its GPU renderer
  fails. An
  area drawn goes through the operations whose bounds (those the damage is
  found from) it meets; a large one is drawn on up to eight cores, in
  bands of 64 rows that each takes in turn, as rows differ in how much
  they draw, each pixel as drawing the area whole gives it. An effect is
  readied (`EffectPixels.Begin`) before its pixels, and one reading its
  backdrop reads pixels other bands draw, so an area is drawn up to each
  effect, its backdrop computed (`backdrop.read`, its rows and columns on
  several cores too), then from the effect to the next, in bands of 16
  rows, as effects are costly and often short. The glass plugin's
  `BenchmarkGlass`, a window of 1360×720 pixels with four panes, takes
  6.4 ms drawn whole on an M5, 22 ms on one core. A whole frame
  of `BenchmarkFrame`'s view at 1844×2044 pixels, built and drawn, takes
  0.7 ms rather than 3.2 on a Ryzen 7 8745HS: memory bandwidth and the
  lower clock of all cores keep it from scaling further.

  On Linux, `RequestFrame` adds a tick callback to the surface's widget,
  which GTK's frame clock runs in its update phase, before painting: the
  frame is drawn there, and the widget's `snapshot` appends its texture.
  A frame drawn in memory is a `GdkMemoryTexture`, made by
  `GdkMemoryTextureBuilder` on GTK 4.16 with the frame's damage as its
  update region, so that GTK and the compositor redraw only what changed;
  one a GPU renderer drew is a `GdkDmabufTexture` of its buffer, with its
  damage too. A snapshot GTK asks for by itself, as a resize does, draws
  a frame there when the last is of another size. GTK neither paints a
  window that does not show nor runs its frame clock: until its first
  frame reached the surface (`platform.FirstFrameSurface`), `RequestFrame`
  of a window made hidden also adds an idle callback, which realizes the
  window, giving the widget the size it will show at, and draws that frame,
  showing it nowhere (`drawHidden`), which makes the window ready to show.
  GTK 4 paces its frame clock by the compositor's frame callbacks on
  Wayland, and by the monitor's refresh rate elsewhere: the clock runs
  only while frames are asked for.

  On Windows, `RequestFrame` invalidates the surface's window, whose
  `WM_PAINT` comes as soon as the message queue is empty, and frames drawn
  in memory show at once, through GDI or DirectComposition: nothing held
  them to the display, and a drawing asking for every frame
  (`Painter.AnimationFrame`) drew 5,000 a second on a 60 Hz display. After
  each, a goroutine waits for DWM's next composition (`DwmFlush`, through
  `platform.RefreshSurface`), for half a refresh at least, as it may
  return at once, and two at most, and paced frames (`WM_PAINT`, but a
  resize's and `FrameNow`'s) wait for it as they do for the swap chain's
  room (`refreshWaiter`, `windowHost.waitDisplay`): the next draws once it
  returns, through `FrameNow`, and the main thread handles input
  meanwhile.

  With a GPU renderer, every frame draws on the GPU, small changes too, so
  a gesture never switches renderers mid-way: on the CPU, a frame
  redrawing glass or a blur that content scrolls under takes 30 to 70 ms
  on a large window, where Metal takes 2 to 3. Every GPU renderer draws
  only what changed (above).

  Two seconds after the last frame (`frameIdle`), the host frees what a window
  out of sight removed since (`engine.tidy`), and the frame
  drawn in memory, as large as the window, which the next frame draws whole,
  and tells the surface it is idle (`platform.IdleSurface`): Linux's frees
  the spare buffers of its frames and calls glibc's `malloc_trim`. Even while
  small repaints keep presenting frames (such as a seek bar), the host still
  rests the parts that need no quiet window — the style table (`restStyles`),
  shaped text (`ReleaseShaping`) and oversized shared glyph atlases
  (`TrimAtlases`, with one retry once `KeptGlyphFrames` elapse) — once their
  own activity (node mounts/retirements, style creation or text shaping) has
  been quiet for `frameIdle`. Linux
  shows a frame drawn in memory as a `GdkMemoryTexture` of a buffer the
  surface keeps (`framePool`), whose `GBytes` tells, as GTK lets go of it,
  that it can take another frame: only what changed since the frame it
  holds is copied into it, the damage of the frames between, as EGL's
  buffer age has renderers do, two buffers while a window draws. GTK paints a window it composites with OpenGL into
  an image as large as what it repaints, the whole window for a whole
  frame, and glibc, raising its
  threshold for giving large blocks back as they are freed, kept one or two
  of them, 15 to 30 MB for half of a 4K display. These timers run on the
  main thread through `surface.Conn.Post`.

  A GPU renderer that fails (a driver reset, a GPU unplugged, sleep) is
  released and another made in the same frame (`ui/window.go`): the GPU
  may be back already, and on Windows WARP stands in, presenting through a
  swap chain, as GDI cannot show frames once a flip-model swap chain has
  drawn into a window. Without one, frames are drawn in memory, and a
  frame tries again after a wait that doubles from one second to half a
  minute; a renderer drawing in software in place of a GPU the window had
  tries for it the same way. A window without a GPU at its first frame
  draws in memory for good.
- **Tests.** `ui.Tester` (`ui/tester.go`, `ui/tester_text.go`,
  `ui/tester_platform.go`, `ui/tester_touch.go`) mounts a view once against
  an in-memory `testHost` with a virtual clock that moves only via `Advance`
  (or `Frame`, which steps 16 ms after running posted work and due timers),
  never wall-clock time. It drives pointer, keyboard, text, IME composition,
  scroll, menu, command, drag/drop, and touch events, reads `AccessAll()`, and
  renders frames on the CPU via `Image()`. Because tests check work by counts
  rather than durations, `Tester.Stats()` returns `ui.Stats` (`Frames`,
  `Made`, `Measured`, `Arranged`, `Shaped`, `Painted`, `Reused`, `Moved`,
  plus `Bindings` from `reactive.ReadStats().Effects`) for count budgets, and
  `Tester.Untracked()` reports every signal read made inside a component body
  outside a tracking scope (`reactive.UntrackedRead`). The fake backend's
  surface lets core tests drive content windows through `package mygo`.
  The GPU renderers' tests draw `gputest.Scene` and compare it with the
  CPU renderer's drawing: on Windows in a hidden window, on macOS into an
  offscreen texture, on Linux into Vulkan's offscreen images
  (`vulkan.Offscreen`, on lavapipe without a GPU) and, for the GL
  renderer, into a framebuffer of a context EGL makes without a window
  (Mesa's surfaceless platform, llvmpipe without a GPU), once with OpenGL
  3.3 and once with OpenGL ES 3.0.

A new widget composes retained elements (`ui/widgets.go`), sets a base
style of attributes with `style.Palette` tokens (`baseStyle`, or `Element.BaseStyle`
outside package `ui`), binds signals or keeps private state in `nodeExt`,
handles interaction with event handlers (`OnClick`, `OnKey`, `OnPointer`, …),
paints custom visuals in `Draw`, and gets `Tester` tests with `Stats` count
budgets and an empty `Untracked()` check. A new GPU renderer draws the
instances of `gpu.Builder` with a port of the shader, syncs atlases with
`Atlas.Changes`, is created in `ui/gpu_<os>.go` behind `gpuRenderer`, and
has a test that compares its drawing of `gputest.Scene` with the CPU
renderer's (`gputest.Compare`).

### Videos (`plugins/render`)

The render plugin makes videos of native UI (see
[the plugin's page](plugins/render.md)). Its frames come from
`ui.Recorder` (`ui/recorder.go`), which mounts the view once against a
`recordHost` with its own `text.System` and a deterministic clock starting at
`recordEpoch`. Each `Frame(at, fn)` advances the clock, runs `fn` in a
`reactive.Batch` (to update frame signals), drains posted closures and due
timers, and lays out and paints what changed (up to 8 passes until settled),
all serialized under the package-level `recording` mutex because the reactive
graph is process-global while GPU/CPU rendering runs concurrently. A
Recorder's DIPs are the frame's pixels over the scale, nudged below by a
float32 ulp (`dipsFor`) where ceiling rounding would add a pixel.

A render (`run` in `render.go`) builds frame i, then reads back frame
i−1, which the GPU drew meanwhile, and gives it to the sink, then
submits i: one frame in flight. The drawers are the renderers' frame
targets: `metal.Frames` (draws into its own texture, or into an
IOSurface, and tracks its command buffers in the renderer's ring),
`d3d11.Frames` (a hidden window's back buffer, copied into a staging
texture kept from frame to frame) and `gl.Offscreen` (EGL's
surfaceless platform), or `raster.Renderer`, which redraws only the
damage. `Auto` takes the CPU renderer where the GPU's is a software
rasterizer (llvmpipe, WARP), as it is faster there. On macOS the
AVFoundation sink is a `sceneSink`: Metal draws each frame into a
CVPixelBuffer of the pixel buffer adaptor's pool (retained: the adaptor
returns it autoreleased), which is appended once the next frame's draw
waited for it, without a copy.

The system's writers take their tracks before the first frame and
interleave the sound with the video, waiting for the sound to run ahead
of it (AVAssetWriter holds the video until the sound input has data
past it, or is finished). So `Video` builds every frame once before
drawing any (`soundtrack`), mixing what `Frame.Audio` plays into one
track, interleaved stereo 16-bit at 48 kHz, nil when nothing plays; the
sinks feed it ahead of the frames: AVFoundation up to a second ahead and
more while the video waits, marking the sound finished as soon as it
is all given; Media Foundation half a second ahead; GStreamer from a
goroutine of its own into a blocking appsrc. Sounds are decoded into
memory and resampled with a Kaiser-windowed sinc, stateless, so that a
frame mixes any part of any sound; a voice, a sound played from one
start, ramps its volume across each frame.

Colors: the frames are sRGB, tagged BT.709. VideoToolbox converts BGRA
with the output's matrix and GStreamer's videoconvert with
`colorimetry=bt709`; Media Foundation's sink writer converts RGB32 with
BT.601's, so its frames are converted to NV12 of BT.709 in Go
(`bgraToNV12`), on all cores. GStreamer's encoder is the first of the
codec's list that encodes a test frame (`probe`): hardware encoders'
elements exist without their hardware.

Motion blur (`Composition.MotionBlur`) builds each frame `Samples` times
at sub-frame times, before the frame's, earliest first, so the Recorder's
clock still only goes forward (the earliest sample of a frame comes after
the frame before, as the shutter is at most a frame), draws each, reads
it back and sums it in 16 bits on all cores (`accumulator`); the
zero-copy AVFoundation path is skipped then. `Frame.sub` carries the
fraction to the view (`Exact`, `Seconds`, `Interpolate`, `Spring`);
`soundtrack` builds whole frames.

`NewPlayer` is a `ui.VideoSeeker`: a `ui.VideoPlayer` seeks it at once,
and it builds the frames before the one it goes to without drawing
them, from a new session when it goes back.

## Native modules (`native`, `internal/nativegen`)

A native module ([the guide](native-modules.md)) is a Go package whose
interfaces Swift, Kotlin, Rust or Zig implement, each in a directory named
after the language (`swift/`, `kotlin/`, `rust/`, `zig/`), all behind one
ABI: C functions, and on Android the same calls through JNI. Three parts
make it work, and phones a fourth:

- **`internal/nativegen`** reads the package with `go/ast` alone (no type
  checking, so it is fast and needs no dependency built): the interfaces
  marked `//mygo:native` and everything they reach, structs, enums (a
  named string or integer type and its constants, read from literals and
  simple `iota` expressions) and the errors made with `native.NewError`.
  What crosses is a closed set of types (`Type.Kind`); anything else is a
  `Diag` at its line, with what to write instead. An interface the module
  returns is the platform's, one it only takes is Go's (`ByGo`). It writes
  `<package>_native.go` (constructors and proxies, `gogen.go`) and
  `<Module>.mygo.swift` (protocols, structs, enums, `<Module>Error`, the
  `@_cdecl` entry points and the glue in `support.go`), and on both sides
  the functions that encode the composite types the methods cross
  (`wire.go`: `_enc_<T>`/`_dec_<T>` in Go, `_mygoWrite_<T>`/`_mygoRead_<T>`
  in Swift, `<T>` named after the type, as `slice_map_int`, and a type of
  another module, whose struct fields name its types relative to it, as
  `<Module>_<T>`). For `rust/` and `zig/` it writes
  `src/mygo.rs` (`rustgen.go`: a trait per interface, `Send + Sync`,
  structs, enums, `<Module>Error`, `#[no_mangle] extern "C"` entry points,
  and the runtime of `rustsupport.go`: threads for calls with a context
  and for streams, `catch_unwind` at every entry) or `src/mygo.zig`
  (`ziggen.go`: a struct of a pointer and a vtable per interface, whose
  `of` checks at compile time that the implementation has each method,
  `export` entry points, an arena per call, and the runtime of
  `zigsupport.go`), the library's root, which imports the implementation
  as `impl`. Both refuse what only Swift implements (`portable`: views,
  textures, windows, other modules' interfaces, returned buffers). All
  carry `mygo:native <version> <hash>`, the hash of the
  package's type, const and error declarations with their comments, which
  `mygo build` compares (`Stale`). The generated Go names its own
  identifiers with a leading underscore (`_x`, `_ctx`, `_err`, `_r`, `_h`,
  `_fN`, `_gN`, and the packages it calls, imported as `_native`,
  `_runtime`, `_context`, `_fmt`, `_filepath`), and the parser rejects
  parameters named so, so that no parameter clashes with them; the
  signatures keep the interface's names. An argument that stands for
  memory or an object of the platform's (a buffer, a module's object, a
  view) is kept reachable until the platform is done with it: the call
  returns, or, for a stream, the stream ends. A stream's arguments are
  made as its loop starts, and the callbacks and values of Go's among
  them forgotten if it does not start (`native.Stream`'s `prepare`). The
  scaffolds of `mygo native new` and `add` are in `write.go`.
- **`native`** is the runtime the generated Go calls, imported only by
  modules, so apps without one link none of it. It loads
  `lib<Module>.dylib` as package `ffi` loads any library (`ffi.New(name,
  nil).From(dir)`: `MYGO_NATIVE_<NAME>`, the bundle's
  `Contents/Frameworks`, next to the executable, then `.mygo/native` of
  the module of the package's directory, which `runtime.Caller` of the
  generated file finds in builds without `-trimpath`, go test and go run,
  checked against the sources' times of the module's languages
  (`lib_ffi.go`); on Linux and Windows the same, Rust and Zig everywhere
  and Swift on Linux for go test only (`Module.supported`). `mygo_<m>_init`
  takes, beside the callback, the C runtime's `malloc` and `free` (libc's,
  ucrtbase's on Windows), with which every implementation allocates the
  blocks it gives Go and frees Go's, whatever its own allocator.
  Every entry point has one C signature, `(obj, args, len, call) ->
  block`: arguments go in the binary encoding (`codec.go`: integers as 8
  bytes little-endian, floats as float64, lengths before bytes and
  elements, a flag before a pointer's value, structs as their fields in
  order, an empty one as a zero byte so that every element takes one and
  a length is never more than the bytes left), from a pooled `Encoder`;
  results come back in a block `malloc`ed by the side that made it
  (status, length, bytes) and freed by the other, which Go's `Decoder`
  reads in place and frees on `Close`. Errors cross as a kind, code,
  domain, number and message, both ways. A method of numbers and bools
  that returns no error (`direct`) has a `_direct` entry point instead,
  `(obj, a0, a1 …) -> UInt64`, called with them as registers: integers as
  their bits, floats as a float64's, bools as 0 or 1. One purego callback, created once for all modules, carries
  everything the platform tells Go (`kind*` in `call.go`): results of
  asynchronous calls and values of streams, by call id; notifications and
  questions of callbacks, by the handle of a Go function; calls of methods
  of Go values, at once, or on a goroutine answered through
  `mygo_<m>_resume`, by a continuation that `status` carries, so that Go
  answers it, with an error, even where it has no method to call; and
  releases. Continuations' ids are unique in the process: their high bits
  are the module's index (`contBits`), which Go gives each module as it
  loads it (`mygo_<m>_init`). A stream is pulled: Go calls
  `mygo_<m>_next` for each value, so a lent `NativeBuffer` stays valid
  until the loop continues, and canceling the call cancels the Swift task.
  Objects are `Unmanaged` retains on the Swift side, released by `Close`
  or a `runtime.AddCleanup`; objects of the main thread are released
  there, posted through `App.WhenReady`, never waited for on the
  runtime's one goroutine of cleanups. Notifications run in order on one goroutine,
  through `mygo.RunOnMain` once the app runs. Main-thread methods run
  through `RunOnMain`, or directly on the main goroutine before `App.Run`,
  and in Swift under `MainActor.assumeIsolated`.
- **The CLI** (`cmd/mygo/native.go`) finds the app's modules among the
  packages it is built from (a package with a generated `_native.go`),
  listed once per build and target with the native libraries' packages
  (`Config.packageDirs`), so that apps without a module list nothing
  more, regenerates
  them in `generate` and `dev` or refuses stale ones in `build`, runs
  `swift build` (debug for the host, or release for the target's
  architectures, both at once for universal), copies the dylib and the
  frameworks its package brings into `Contents/Frameworks`, which
  `signNestedCode` signs from the inside out before the app, and merges the modules' `Info.plist` and
  `Entitlements.plist` (`mergePlist`) under the app's own keys, which
  settle the modules' conflicts. A module's language for a platform is
  `moduleLang` (`native_module.go`): Swift on macOS when it has `swift/`,
  else Rust, then Zig; Rust and Zig modules are libraries like those
  packages name, as resources (`nativesOf`, `Config.nativePackages` adding
  each module's library to its package's manifest, with no `build`, as
  `nativePackage.library` gives the language's per platform). `mygo dev`
  watches each language's directory and the plists, but not the
  generated files. `mygo native call` writes a small typed program
  into the module's directory that decodes the arguments into the
  method's parameters, and runs it.
- **Views.** An interface embedding `native.View` is a view of the
  platform (an `NSView` in `swift/`), its methods on the main thread; on
  platforms without an implementation its constructor returns
  `errors.ErrUnsupported`, and `ui.NativeView` of nil is a plain box.
  `native.View` has one method, `NativeView() uintptr`, the platform's
  view (0 once closed), which `ui.PlatformView` asks for, so the public
  API names no internal type. `ui.NativeView` is `ui.WebView`'s element
  around a `platformView` of the window's engine, which stands for the
  view as a `surface.WebView` and has the surface host it as it hosts an
  embedded web view, through `viewhost.Embed`, which package native sets
  as it initializes, so that only apps with a module link the hosting
  (`platform.ViewSurface`, `EmbedView`: a `window`
  whose `web` is the view, `foreign`), so placing, clipping to the
  hole's corners, stacking, hiding and the pointer's way through the
  surface are the web view's. A `platformView` holds the view by its
  handle, never its Go value, so a view the app lets go of is released;
  `native` tells the windows hosting a view as it closes or is released
  (`viewGone`, the function `Embed` was given), which drop it
  (`pruneViews`). Closing one also takes the `NSView` out of its
  superview, and a view another window took is put back as its window
  places it. Objects of the main thread close and release there.
- **Modules that use modules.** `nativegen` loads the native modules a
  module imports (`go list -find`), qualifies their types with their Swift
  modules, and makes generated declarations `public`. Generated packages
  register with `native.Register`, which loads a module's dependencies
  before it (dyld then finds their libraries loaded, by install name, when
  it links them) and wraps another module's objects by name (`Wrap`). The
  CLI builds dependencies first and passes `-I`, `-L` and `-l` to the
  dependent's `swift build`; `.mygo/native` is for editors only.
- **Textures.** `native.Texture` is `internal/texture.Texture`. `ui.Image`
  takes it through `imagesrc.Frames`, and `ui.ImageSource` is sealed by
  `imagesrc.Mark`, which `Bitmap`, `SVG` and textures embed, so that `ui`
  links no texture code. Swift presents an `IOSurface` through the
  callback (`kindPresent`, the surface retained); the texture holds the
  surface presented last, the one shown and those of frames in flight
  (`inFlight`), each in use so that pixel buffer pools never hand them
  back to be drawn on screen, and asks the windows that drew it for a
  frame, those that drew it within the last `staleAfter` presents: the
  others no longer show it, until they draw it again. A frame's `scene.Image` wraps the shown surface: GPU renderers
  ask its `GPU`, a `scene.GPUSource` the texture implements, for a
  texture of their API (`scene.Metal` on macOS, which wraps the surface
  with no copy), and draw its pixels, which `Restore` reads, where it
  gives none, as the CPU renderer does, into a texture of their own: the
  Metal renderer marks the textures a source gave (`texture.gpu`) and
  never uploads pixels into one.
- **Published implementations** (`native_swift.go`, `publishSwift` in
  `native_lib.go`): a module is a native library of its own, named as its
  Swift module and built per platform in that platform's language
  (`moduleTargets`, `moduleLibrary`), so `mygo native build` publishes its
  Rust and Zig builds as any library's, by `GOOS-GOARCH`, and its Swift as
  a universal release build packed as `.tar.gz` with its frameworks, named after its
  SHA-256, uploaded with `gh` to the module's release `native-<name>` of the
  checkout's repository unless `-release` or the library names another
  (`uploadNatives`, which never replaces a file: a name there already is
  the same bytes), recorded under `darwin-universal` of the module's
  `mygo-plugin.json` with the hash of its Swift package's sources, LF line
  endings, and those of the modules it uses (`moduleSourceHash`); it skips
  a module whose record matches, unless `-force`. `swiftBuild` takes it
  while the hash matches, in release builds and wherever Swift is missing,
  through the cache of native libraries (`fetchNative`), unpacked with no
  path or link that leads out of its directory (`untar`).
- **Phones** (`cmd/mygo/mobile_modules.go`) build a module from its
  sources with the app, never from published builds: `phoneModules`
  regenerates (debug) or checks (release) the modules of the app whose
  language there is Swift on iOS, when `Package.swift` names iOS
  (`SwiftPlatformsOf`), or Kotlin on Android, those a module uses first.
  iOS builds each Swift package with `xcodebuild -scheme <Module>` for the
  device or the simulator, the products of the modules it uses on its
  search paths, into `<Module>.framework` in the bundle's `Frameworks`,
  signed with the app, which `ffi` finds there and `native` loads as on
  macOS (`lib_ffi.go`, `lib_darwin.go`); the generated Swift builds against
  UIKit, with `NativeView`/`NativeWindow` naming the platform's types.
  Android adds each `kotlin/` as the Gradle library `:native-<package>`
  (`androidModules`, the property `mygoNativeModules`, which the host's
  `settings.gradle.kts` includes and its root `build.gradle.kts`
  configures with the host's SDK levels, NDK, ABIs and `:mygo`). There
  `native` calls `lib_android.go`'s backend instead of purego:
  `internal/nativehost` carries the calls to `internal/mobile`, whose JNI
  (`jni_android.c`) calls `dev.mygo.Native` (`Native.kt`), which finds the
  module's generated `MygoModule` by its class (`Module.Kotlin`) and
  calls its `invoke` with the same symbols and the same encoding, from
  any Go thread, attached to the JVM. Kotlin answers asynchronous calls,
  streams and calls into Go through `Native.send`, the one callback, and
  `//mygo:mainthread` calls run on the UI thread through the transport
  (`nativehost.OnUI`), as views do.

## CLI (`cmd/mygo`)

- Browsers (`web.go`): `build -platform web` (or `js/wasm`) compiles the
  app with `GOOS=js GOARCH=wasm` and the production flags into `<out>/web`,
  with a page of its own (`webPage`: a spinner, `#mygo-loading`, while the
  WebAssembly loads, which the first window to show removes)
  and the `wasm_exec.js` of the Go that compiled it, which must match.
  `dev -web` serves the page, the loader and the last build that compiled
  from memory (`webDev`), rebuilds on the watcher's changes as the desktop
  loop does, and tells pages through server-sent events (`/__mygo/events`):
  `reload` after a build, `build-error` with the compiler's output, which
  the page shows over the app until a build compiles.
- `init` renders `cmd/mygo/template`: a Go module and a TypeScript frontend
  built with Vite, side by side at the project root like the examples, draws
  a default icon at `resources/icon.png`, fetches modules, installs the
  JavaScript dependencies with Bun and generates the client. package.json
  runs the CLI from mygo-cli (`bun run dev`, `bun run build`), or with
  `go run github.com/egoist/mygo/cmd/mygo` for `-mygo <checkout>`, whose
  go.mod replaces the module with the checkout. mygo.config.ts imports
  `defineConfig` from mygo-cli, or from the checkout's `packages/cli` by a
  relative path between real locations, and sets `devUrl`, `devCommand` and
  `buildCommand` (the `dev:web` and `build:web` scripts, which run Vite and
  never mygo), `frontendDist` (Vite's `dist`) and `out` (`build`, so the two
  do not meet); `vite.config.ts` pins the dev server to the port of `devUrl`
  and does not watch the development app and builds. Names reach the
  templates escaped for their language (`json`, `printf "%q"`, `html`).
  `-template native` renders `cmd/mygo/template/native` instead (the
  frontend's is `template/web`): an app of native UI with a test of its
  view and a `mygo.json`, whose module has the CLI as a tool (`go get
  -tool`, or a `tool` line beside the `replace` of a checkout), for
  `go tool mygo dev` and `build`; no Bun. Without a frontend in the
  configuration, `bindings` stays empty and the CLI writes no client.
- Both templates install the `mygo-skills` stub embedded under
  `cmd/mygo/template/shared/.agents/skills` (its SKILL.md also in
  `.claude/skills/mygo-skills`, where Claude Code reads skills, without
  Codex's `agents/openai.yaml`), which tells agents to run the
  pinned CLI's `skills`: the guides embedded under `cmd/mygo/skills` (the
  automation one a copy of `mygo-automation`'s SKILL.md, which
  `TestAutomationSkillUpToDate` keeps the same). `install-skills [dir]`
  writes the stub in an existing directory and removes the guides earlier
  versions copied, without reading project configuration or replacing
  unrelated skills and extra custom files.
- The configuration is `mygo.config.ts`, or `mygo.json` (`config.go`,
  `config_ts.go`). For the former, Bun, else Node.js 22.6 or later (with
  `--experimental-strip-types` before 22.18 and 23.6), runs a loader that
  imports it, awaits its default export or calls it with `{ command }`, and
  writes JSON to a temporary file; either way the JSON goes through the same
  checks. The loader goes to the runtime's standard input, never its
  command line: on Windows the runtime may be a batch file (npm's
  `bun.cmd`), and cmd.exe cuts the command line at a line break. Errors name the file in use. `defineConfig` and the types of the
  configuration come from `packages/cli/index.d.ts`; `TestConfigTypes`
  keeps its interfaces in step with the `Config` struct.
- `generate` builds the app for the host and runs it in generate mode
  (`MYGO_GENERATE`; `RequestSingleInstanceLock` then returns true at once).
  Before that, with `i18n` in the configuration, it checks the catalogs
  and writes their functions (see Catalogs of messages), as `dev` and
  `build` do. `i18n check` validates the catalogs and, with `-generated`,
  compares the files to the output rendered in memory. `dev -lang` passes the
  language to the app as `MYGO_LOCALE` (in browsers, through `go.env`).
- `dev` (`dev.go`, `watch.go`) writes the client as `generate` does (the
  frontend imports it), runs `devCommand` in the project directory, waits
  for `devUrl` to answer and runs a development build, pointed at it
  with `MYGO_DEV_URL` (or at `frontendDist` on disk without `devUrl`). The
  build is packaged like a release: on macOS a bundle named
  "<name> Dev" with identifier "<id>.dev" in `.mygo/dev/<goos>-<goarch>`, so
  bundle-only features (notifications, URL schemes) work and its data stays
  apart from the production app's. Builds are assembled in a staging
  directory and renamed into place, so the running build keeps its files.
  Elsewhere the resources are synced beside the executable instead
  (`placeBuild`, `syncResources`): only files whose permissions, size or
  modification time changed are replaced, so a program the running app
  started from them, which Windows keeps from being moved, does not stop
  a rebuild unless it changed (#1905). When a changed one is in use
  (`resourceInUseError`), `placeDevBuild` stops the running build, whose
  processes `kill` waits for, and places the build again: only a file
  that something else keeps fails the build, by name.
  - Builds run with `MYGO_DEV=1`, which the core takes out of its
    environment (`dev.go`): `App.Relaunch` then exits with code 75, which
    has `mygo dev` start the same build again, with the arguments
    `Relaunch` wrote in the file of `MYGO_DEV_RELAUNCH`. Production builds ignore it.
    `-background` adds `MYGO_DEV_BACKGROUND=1`, taken out the same way:
    the app does not come to the front as it launches
    (`AppOptions.Background`, macOS), and its windows show as
    `ShowInactive` would (`backgroundShow`) until a window takes the
    focus or the app becomes active. With `AppOptions.Background`,
    `ShowInactive` orders a window in behind the active app's windows
    while another app is active, rather than over them: `orderFront:`
    in place of `orderFrontRegardless` on macOS, and on Windows the
    window goes right behind another process's foreground window
    (`behindForeground`) before and after `SW_SHOWNOACTIVATE`.
  - *Windows' frames.* Desktop builds get `MYGO_DEV_WINDOWS`, a file in
    `.mygo/dev` that mygo dev removes as a session starts, taken out of
    the environment as `MYGO_DEV` (`window_state_dev.go`). The app keeps
    in it the state of each top-level window without a `StateKey`, by
    the order it creates them in, with the frame its options asked for,
    captured as `StateKey`'s are and written as it changes; the next
    build's window of the same place, whose options ask for the same
    frame, is restored there (`restoreWindowStateFrom`). A window whose
    options changed gets them. Child windows, panels and flyouts take
    no part. Production builds ignore it.
    A build counts as started once its process is: one that crashes on
    start is reported as it exits.
  - *Reload.* A change (polling every 250 ms, debounced) rebuilds;
    when the executable, Info.plist and icon are unchanged nothing restarts.
    Otherwise the running build is sent SIGTERM (quit sequence), then
    SIGKILL after 3 s, and the new one starts once it has exited: builds
    never overlap, so the single-instance lock, the web view's profile and
    the app's files are free. Only the app gets the SIGTERM, which lets it
    end the processes it started; those left after it exits are killed. A
    build that fails to compile leaves the old one running; one that fails
    to start leaves none until the next change.
  - *Watching.* Exactly what the build reads, from `go list -deps` after
    every build: the directories of the compiled packages outside GOROOT and
    the module cache (so local `replace` modules too), embedded files,
    go.mod/go.sum, the configuration, the icon and the resources, but not
    the platform directories of other platforms. Frontend sources
    are the dev server's business and never rebuild the app. A build keeps
    the watcher's baseline unless it changed what is watched, so edits made
    during a build trigger another one. On Windows the watcher opens
    directories sharing them for deletion (`openDir`), which `os.Open`
    does not, so that deleting or renaming one it lists does not fail.
  - Quitting the app ends `mygo dev`; a crash waits for the next change.
    Ctrl+C stops the app as a change does; a second one kills it and the
    dev server at once. The watcher reports the paths that changed, which
    the rebuild names. Lines typed on the terminal are shortcuts (`r`
    restarts even an unchanged build, `c`, `q`, `h`); on Unix, mygo
    ignores SIGTTIN, so that reading them in the background fails rather
    than stopping it.
- *Output* (`console.go`), on standard error: a line per step of a
  command. On a terminal (Windows: a console that takes VT sequences once
  `enableVT` asks), the step in progress has a spinner, redrawn in place
  at 12 fps and cut to the width (`termWidth`, autowrap off besides), with
  its elapsed time and what it does: `goBuild` runs `go build -v` and
  shows the import paths it prints, and modules it downloads, keeping
  the other lines, the compiler's errors, for its error; downloads show
  their bytes. Steps nest (signing inside a build). What the programs the
  CLI runs print goes through `labeled` writers, which erase the spinner's
  line, write whole lines with a label (`web │`, `app │`) and draw it
  again; the app writes to an `os.Pipe`, not a writer of `exec.Cmd`,
  whose `Wait` would wait for the web view's processes holding it, and
  commands with writers get a `WaitDelay`. Without a terminal, each step
  has a start line and an end line, without colors unless `FORCE_COLOR`
  (`NO_COLOR` turns them off anyway). `dev` and `build` open with a
  banner whose five exclamation marks are those of MyGO!!!!!, in its
  members' colors, which light up one after the other on a terminal
  (redrawn two lines up with the cursor saved, until a line moves it).
- `build` generates the client, runs `buildCommand`, then compiles each
  target with `-trimpath -ldflags "-s -w -X …production=1"` (`-H=windowsgui`
  on Windows) and `-tags mygo_nodownload,mygo_noinspector`, which leave
  out package ffi's downloader and the inspector of native UI (unless
  `MYGO_INSPECTOR=1`), into a staging directory, so a
  failed build keeps the previous artifacts. `frontendDist` is embedded without touching the project
  (`embed.go`): `go build -overlay` adds a generated `mygo_frontend_gen.go`
  to the main package, with `//go:embed all:mygo_frontend` and a call to
  `SetFrontend`, and maps every `frontendDist` file into that virtual
  directory, so the frontend may live anywhere. The same overlay
  compresses an app's catalogs (see "Catalogs of messages"). macOS targets become `.app`
  bundles (Info.plist, `.icns` rendered in pure Go, and with `macos.icon`
  an `Assets.car`, as it is or compiled from an Icon Composer `.icon` by
  `xcrun actool`), signed with
  `macos.signingIdentity` (hardened runtime and timestamp for real
  identities, ad hoc by default). The prebuilt extensions of
  `macos.extensions` go in `Contents/PlugIns` (an `.appex`) or
  `Contents/Library/SystemExtensions` (a `.systemextension`)
  (`macos_extensions.go`) once their identifiers start with the app's,
  and keep the entitlements they were signed with, as macOS loads an app
  extension only in the App Sandbox and a system extension only with what
  its profile grants: `appCodesigning` signs each item of both folders
  with `--deep` and `--preserve-metadata=entitlements`, then the app
  without `--deep`,
  which would give them, and the code `signNestedCode` signed in
  `Contents/Frameworks`, the app's entitlements. `mygo dev` leaves them
  out (`devConfig`). `darwin/universal` combines both
  architectures with a pure-Go fat-binary writer. Linux gets a `.desktop`
  entry and icon. The production flag makes `IsDev` false, which disables
  the web inspector by default.
- *Resources* (`resources.go`), as in quickgui: the contents of the
  project's `resources/` directory, plus the files and directories listed
  in `resources` in the configuration under their base names, are copied into
  `Contents/Resources` of macOS bundles and next to the executable on
  Linux and Windows, by `build` and `dev` alike; apps find them with
  `App.Path(PathResources)` (under `go run`, `./resources`). The platform
  directories of `resources/`, named `<goos>` or `<goos>-<goarch>`
  (`platformDir`; names other tools use, such as `darwin-x64`, are
  errors), ship with the apps of that target only, their entries merged
  with the shared ones: `merger` groups what goes to one path, ignoring
  case, and only descends into directories that several sources share, so
  a whole tree from one source stays one entry. For `darwin/universal`,
  `darwin-arm64` and `darwin-amd64` are walked as pairs whose names must
  match: identical files and links ship once, an arm64 and an x86_64
  Mach-O file become a universal binary (`writeUniversal`) when copied,
  anything else fails. A name starting with a dot is skipped when it is a
  directory or a file manager's dropping (`.DS_Store`, `Thumbs.db`,
  `desktop.ini`), and at the top level of `resources/` whatever it is; a
  dotfile inside a resource directory ships (`junkName`, `hiddenName`),
  since packages read such names. So is what `resourceFilter` excludes
  from `resources/` (but not from listed paths): Go source files, which
  only builds read, and the paths there that match `resourcesExclude`
  (`path.Match` segments, `**` for any number of them), with what a
  matching directory holds; the merger's
  listings and `resource.walk`, which copies and fingerprints, apply it,
  while `mygo dev`'s watcher still sees those files, which a package may
  embed. The entries of these directories and listed paths are followed
  when they are links, links inside them are copied as links,
  permissions are kept. Installed paths must be unique ignoring case
  (listed resources never merge), and top-level names must not replace
  the packaging's own files
  (`AppIcon.icns`, `Assets.car`, the executable, the `.desktop` entry). Code
  among them, and in `Contents/Frameworks`, is signed before the app
  (`signNestedCode`), since notarization rejects unsigned code anywhere and
  the app is signed without `--deep`, which would give that code the app's
  entitlements: Mach-O files, then the bundles holding them, deepest
  first, as a bundle's signature seals what it holds (and signing its main
  executable signs the whole bundle). A real identity signs all of it in
  a production build, keeping the entitlements of each
  (`--preserve-metadata`) unless `macos.helperEntitlements` names others
  (for code among the resources only);
  ad hoc signing, and a development build under any identity, only sign
  code without an `LC_CODE_SIGNATURE`, and the bundles around it, so
  vendors' signatures stay (`keepsSignatures`: macOS 27 shows a program
  signed by an Apple Development certificate less than the same program
  signed ad hoc or by its vendor, such as other processes' sockets). Windows builds sign the PE images among the resources
  that have no certificate table, with the app's certificate or command.
  The packages of the app may name native libraries in a
  `mygo-plugin.json` (`natives.go`, the format in `internal/nativelib`),
  with how to build each from its sources (`build`: a Rust crate for
  cargo, a Zig package for zig build) and its published files, one per
  platform with its URL and SHA-256, as the terminal plugin names
  libghostty-vt: `go list -deps` of the target finds them. A library with
  `build` in a package outside the module cache and `vendor` (the app's
  own, or a module replaced by a directory) whose sources are there is
  built for the target (`nativebuild.go`), unless its published file for
  the target was built from these sources (its `sourceHash`, the
  SHA-256 of the build directory's files but `nativelib.Skipped` ones,
  with LF line endings, its `args` and `macOS`) or the tool is missing, into `.mygo/native/<goos>-<goarch>` of its module,
  cargo with `CARGO_TARGET_DIR` and zig with `--prefix` and `--cache-dir`
  under `.mygo/native` too, so that builds write nothing into the sources
  but cargo's `Cargo.lock`. cargo-zigbuild, when installed with Zig, links
  Linux (against glibc 2.28, as Zig does) and other platforms' libraries
  but macOS's, which need Apple's SDK and so a Mac, and Windows' on
  Windows (MSVC). macOS libraries get the app's minimum version or the
  library's `macOS`, the later (`MACOSX_DEPLOYMENT_TARGET`, Zig's
  `-macos.<version>` target, without which Zig asks for the latest macOS).
  The CLI empties the debug sections of the Linux libraries it builds
  (`stripELF`, as `strip --strip-debug`), as Zig can keep them even when
  `build.zig` asks to strip (libghostty-vt's). cargo's JSON messages name the crate's
  cdylib; zig's prefix is searched for the one library it installed. Both
  build incrementally, so `mygo dev` builds on every rebuild, and watches
  the sources (but `target`, `zig-out` and hidden directories). Other
  libraries are downloaded once into
  `<user cache>/mygo/natives/<sha256>/`, checking their SHA-256. Each is
  installed at the top of the resources like a listed resource, both
  architectures of a universal app combined. `mygo native build`
  (`native.go`) builds the libraries of a package for every platform (or
  `-target`'s, adding to the files already named, skipping those whose
  file was built from the sources as they are unless `-force`, and
  listing the platforms that failed at the end) into `.mygo/native/release`, named
  `<name>-<goos>-<goarch>-<sha256[:12]><ext>` so that a release never
  replaces a file a published version of the package names, copies them
  into the cache, where apps on the machine find them before they are
  published, with `-upload` puts them on a GitHub release with `gh`, not
  as the repository's latest, and then writes their entries into
  `mygo-plugin.json`. Package `ffi` (below) finds them
  at run time. The CLI and the plugins
  download into that cache with `internal/download`: a 5xx, 408 or 429
  response, or a connection that fails or breaks off, is tried again
  after 1, 2 and 4 s (GitHub's release downloads answer 502 and 504 now
  and then), and a lock on `.lock` in the file's directory (`flock`,
  `LockFileEx`) has processes that need the file at once download it
  once: the others wait, then find it. Without it each renamed its own
  copy onto the file, which Windows refuses ("Access is denied") while
  another process has it open or loaded.
  `resources/icon.png` is the default icon. Each platform's output
  directory is assembled in a staging directory that replaces it whole, so
  removed resources do not linger; development builds on Linux and Windows
  remove what the previous build placed and this one lacks.
- Packages for the other platforms. Windows gets "<name> Setup
  <version>.exe", made with NSIS (`nsis.go`): a per-user install in
  `%LOCALAPPDATA%\Programs\<name>` (`windows.installDirName` names the
  folder otherwise), where the updater can write and where the installers
  of later versions install too (`InstallDirRegKey` reads the uninstall
  entry's `InstallLocation`), in a folder of the app's own where the
  folder chosen holds other files (`nsisOwnFolder`), as the uninstaller
  removes the whole folder, a Start menu shortcut, a desktop shortcut
  that the finish page's second check box (MUI's "show readme" one)
  creates, and an uninstaller registered
  under `HKCU\…\Uninstall\<identifier>`; `/S /D=<dir>` installs
  silently, without the desktop shortcut. The uninstaller runs from a
  copy of itself that nothing waits for, so it removes the app's folder
  last: the folder is gone once the uninstall is done. It tries deleting
  each shortcut again for up to 5 s, as Explorer opens a new shortcut a
  few seconds after it appears, not sharing it for deletion, and `Delete`
  fails meanwhile. `windows.installerInclude` names a script of the
  app's own that the generated one `!include`s after MUI2.nsh and the
  languages (`nsisHooks`); its `customInit`, `customInstall` and
  `customUnInstall` macros, each inserted only under `!ifmacrodef`, run
  in `.onInit`, at the end of the install section and in the uninstall
  section before `RMDir /r "$INSTDIR"`, as electron-builder's do. The
  uninstaller's pages must be declared before the include, which follows
  the languages, so the script declares `UninstPage custom un.mygoPage
  un.mygoPageLeave` and the confirm page's `MUI_PAGE_CUSTOMFUNCTION_SHOW`
  and `_LEAVE` (`un.mygoConfirmShow`, `un.mygoConfirmLeave`) there, and
  defines those functions after the include: they insert
  `customUnPage`, `customUnPageLeave`, `customUnConfirmShow` and
  `customUnConfirmLeave` under `!ifmacrodef`, and `un.mygoPage` aborts,
  skipping its page, without `customUnPage`. Without
  `windows.installerInclude` the script is unchanged. The uninstaller
  also deletes the user's `App.SetOpenAtLogin` value, named by the
  identifier, from `HKCU\…\CurrentVersion\Run` and
  `…\Explorer\StartupApproved\Run` (`nsisLoginEntry`).
  `makensis` comes from an installation of NSIS or, on Windows, where NSIS
  is rarely installed, from the official zip of the release that
  `Release` in `internal/nsis` pins, which the CLI downloads once, checks
  against its SHA-256 and unpacks into `<user cache>/mygo`, as Tauri
  does. It tries the copies of
  the zip in `Release.URLs` in order, until one answers with the right
  SHA-256: the asset of this repository's `nsis-<version>` release, then
  SourceForge, where NSIS publishes it. SourceForge's download host has
  been down for hours at a time, and its mirrors then redirect to it, so
  it is not the only source; a host that sends no response headers within
  30 s gives way to the next. Updating NSIS means publishing the copy (see
  [Releasing](https://github.com/egoist/mygo/blob/main/docs/architecture.md#releasing)). Other systems skip the
  installer without NSIS: its zip holds Windows programs only. A signed
  app gets a signed uninstaller too, as with Tauri: `!uninstfinalize`
  (NSIS 3.08 and later) makes makensis run `mygo sign-uninstaller` on the
  uninstaller it generates, before it puts it into the installer, and the
  CLI signs it as it signs the app; an older makensis stops the build
  rather than ship an unsigned uninstaller. The executable and the Windows
  configuration reach it through the environment (`MYGO_SIGNER`,
  `MYGO_SIGN_SETTINGS`), since NSIS reads `$` in the script as its own
  syntax. Linux
  gets a Debian package written in pure Go (`deb.go`), whose maintainer
  is `linux.maintainer`, else the `author` of package.json, else the name
  of the app: the app in `/opt/<name>`, a `/usr/bin` link for each name
  of `linux.command`, the desktop entry (categories,
  comment, URL schemes; `Exec` is the app's path) and hicolor icons,
  depending on GTK 3 and WebKitGTK 4.1. It also gets an RPM package
  (`rpm.go`), built with `go.digitalxero.dev/rpm`, with the same files
  and metadata, and a `PKGBUILD`
  (`pkgbuild.go`), from which `makepkg -si` packages the archive for
  Arch Linux (`source` is its file name, with its SHA-256): its
  `package()` installs what the Debian package holds, with the same
  modes, the desktop entry written in it with `printf` as `deb.go`
  renders it, and the hicolor icons, which the build resizes as for the
  Debian package and writes next to it as more sources
  (`<name>-256x256.png`, `<name>-512x512.png`); pacman's hooks register
  them, the MIME package and the desktop entry, as the triggers of
  Debian do. `pkgver` is the version without the hyphen of a
  pre-release (`1.2.0beta.1`; vercmp sorts `1.2.0_beta.1` after
  `1.2.0`, as a remainder starting with a separator wins), `depends`
  takes per-format `deb`, `rpm` and `arch` lists, or maps a list of
  Debian dependencies through `archPackages` and `rpmPackages`, warning
  about those they lack, and `options` keeps the executable unstripped.
  The packages of the app name the Linux packages they need in the
  `linux` key of their `mygo-plugin.json` (`linux_manifest.go`), which
  the CLI reads from the packages of the app (`packageDirs`): the app
  depends on what they depend on and recommends what they recommend,
  and every app recommends the system keyring. Every
  value is quoted for the shell, and `-upload` leaves it out (`uploads`
  takes only known kinds). With `appimage` in `linux.formats`, amd64 and
  arm64 also get an AppImage (`appimage.go`): the static runtime of
  AppImage/type2-runtime, downloaded into the cache and pinned by its
  SHA-256 (`appImageRuntime`), followed by a SquashFS image written in
  pure Go (`internal/squashfs`, zstd, without fragments; tests read it
  back with `internal/squashfs/squashfstest`) of the app's directory, an
  `AppRun` script that runs the executable by its path, so that its
  WM_CLASS is the executable's, `.DirIcon` and the hicolor icons.
  It is written before the archive, whose manifest names it signed
  (`appImage`), and Linux builds of such apps get
  `packageAppImage=1`. `linux.formats` chooses which packages a build
  writes (`writeLinuxPackages`), all but the AppImage by default; the
  archive is always written. Packages hold the same files as
  the update archive; apps installed by a package manager do not update
  themselves (`Updater.Enabled` checks that the app can write where it is
  installed). Every Linux build also gets `install.sh`
  (`installscript.go`), a POSIX sh script, the same for every
  architecture, that installs the archive for the user in
  `~/.local/<name>.app` (which updates can replace), links
  `~/.local/bin/<command>` for each name of `linux.command` that no other
  program has (and removes a `~/.local/bin/<name>` link of its own, which
  earlier scripts made), and registers the app's `<name>.desktop`, with
  absolute `Exec` and `Icon` paths, and `<name>.xml`, the shared-mime-info
  package of the types it defines, under `$XDG_DATA_HOME`. It then warns
  when `ldconfig -p` lists no WebKitGTK (4.1 or 4.0, the libraries
  `internal/linux` loads), with the command that installs it on the
  distribution `/etc/os-release` names, and stays silent when it cannot
  tell (no `ldconfig`, or a cache without libc, as on NixOS or musl).
  `Update.Install` registers them again from the new version
  (`update.RefreshDesktopEntry`, the same rewrite in Go, which a test
  compares with the script's) when the user's entry runs the app it
  updated. It takes the archive it is given, else the one of its
  version next to it, else, with updates, the `url` of the target's
  manifest, read with sed from the indented JSON `mygo build` writes.
  `--uninstall` removes only what points into its install, including the
  URL handler entry the app registers.
- On a macOS host, macOS targets also get "<slug>-<version>-<arch>.dmg",
  or "<slug>-<version>.dmg" for darwin/universal
  (`dmg.go`): the CLI puts a copy of the app (`ditto --noclone`, since a
  clone of a sparse file takes fewer blocks than its copy on HFS+ will),
  the `/Applications` link, the volume icon and a `.DS_Store` written in
  pure Go (`dsstore.go`, byte-identical to dmgbuild's `ds_store` package)
  that lays out the Finder window in a folder, `hdiutil` creates a writable
  HFS+ image of it, as large as its files need (APFS where HFS+ fails, as
  on macOS 26.7.1), the CLI attaches it (again while `hdiutil` says
  "no mountable file systems" of it, as it now and then does on GitHub's
  macOS runners, or a resource is busy) and sets the volume's
  Finder flags, then `hdiutil convert` compresses it with LZMA.
  No AppleScript or Finder automation is involved, so it works headless and
  in CI. The image is signed with a real identity and, with `macos.notarize`,
  notarized with `notarytool` and stapled. Before the image is made, the
  app itself is notarized (as a zip made by `ditto`, since `notarytool`
  takes no bundles) and stapled, so that the copy users install from the
  image has its ticket.

- `keygen` writes the update signing keys (see Updates above).

Configuration lives in an optional `mygo.config.ts` or `mygo.json`
(`cmd/mygo/config.go`): app
metadata (the icon defaults to `resources/icon.png`), extra `resources`,
the frontend (`devUrl`, `devCommand`, `buildCommand`, `frontendDist`,
`bindings`) and the `macos` section (minimum system version, signing
identity, entitlements of the app and of helpers, DMG title, notarization
profile).

<!-- repository-only:start -->

## Testing

Regenerate checked UI wrappers with `go generate ./ui`, then what
`mygo migrate-ui` knows of their results (`internal/uimigrate/uiapi.go`,
which `TestUIAPI` checks) with `go test ./internal/uimigrate -update`.
Native library and shader generation commands are listed in [AGENTS.md](../AGENTS.md).

| suite | command | covers |
|---|---|---|
| core | `go test .` | lifecycle, quit, documents, IPC, channels, events, Eval, protocol, frontend URLs and serving, menus, trust, single instance, dev ready signal (fake backend); `go test -run '^$' -bench .` measures the Go side of IPC and custom schemes |
| app tests | `go test ./apptest` | `apptest`, which runs an app's own tests on the fake backend, through a tiny mail app: dialogs answered in order and canceled without an answer, with their windows; notifications in order, clicked, their actions tapped; the badge; URLs opened; windows created; `Reset`; `Install` running `App.Run` headlessly with 60 Hz frames driven over `plugins/automation` |
| generator | `go test ./internal/tsgen` | TS output, json/v2 rules, source lookup; type-checks the output with `tsc` when `bun install` was run |
| CLI | `go test ./cmd/mygo` | config, Info.plist, icons, universal binaries, template, dev launch/ready/stop (the test binary plays the app), watcher and `go list` inputs, the console's output (replayed as a terminal shows it), resources (platform directories, universal pairs, exclusions, staging, conflicts, dev placement; builds for every OS), frontend embedding (compiles an app with the overlay), `.DS_Store` against a dmgbuild golden file, a real DMG (`hdiutil`); builds and tools are skipped with `-short` |
| runtime | `bun run test` | the injected runtime, `mygo-runtime` and the plugins' packages (against a fake Go side on the real runtime, `plugins/fake-go.ts`) |
| plugins | `go test ./plugins/...` | the fetch plugin against `httptest` servers, the WebSocket client against a test server (ordering, fragments, pings, closing handshakes); the terminal's binding of libghostty-vt (layouts, rendering, encoders, selections), its pseudo-terminals, and its view through `Tester` with real shells: typing, keys as programs ask, input methods, mouse reports, selecting and copying, pasting, scrollback, exits (the library is downloaded, or named by `MYGO_GHOSTTY_VT`; `-short` skips them); the automation plugin's protocol (requests, errors, elements as JSON, input events) against a fake app, and its socket (mode, stale and taken paths); `mygo-automation` (`go test ./internal/automationcli ./plugins/automation/cmd/...`): lines, refs and their staleness, diffs, sessions, and its commands against a fake socket; `skills` printing `SKILL.md` as it is; the screen capture plugin's recordings (pixel orders, the frame rate on a clock the test moves, dropping the oldest frame, stopping), its SPA pods for PipeWire, and the bounds of windows on Windows, through the backend's DIPs on displays of different scales, and with `MYGO_SCREENCAPTURE=1` real captures |
| native UI | `go test ./ui ./internal/text ./internal/scene ./internal/raster ./internal/svg ./internal/gpu/...` | the GPU renderers against the CPU renderer (Direct3D on Windows, Metal on macOS, OpenGL on Linux); views through `Tester`: input, focus, editing, lists, overlays, frames that fill the glyph atlas; text layout and caret geometry; atlas zones and repacking; the CPU renderer against its formulas; SVG parsing and drawing, with `FuzzParse`; `go test -run '^$' -bench . ./ui` times a frame |
| GUI | `MYGO_E2E=1 go test ./internal/e2e` | the real backend: an app driven from another process through `plugins/automation`, and with `mygo-automation`'s commands, IPC, channels, protocol, Eval, geometry, capture, menus, window.open, native UI (frames, clicks, input methods replacing typed text, file drops, assistive technology reading and acting; on macOS typing, skipped while an input method is selected, and composing; on Linux, assistive technology reading over AT-SPI and setting a range's value, as GTK lets it act on nothing else); on Windows too (a GitHub Actions `windows-latest` runner has WebView2) |

Browsers run the `js` tests of the renderer, the text engine and package
ui: `GOOS=js GOARCH=wasm go test -c` builds a test binary, which a page
loads with `wasm_exec.js`, its arguments in `go.argv`, and logs to the
console. Under Node (`$(go env GOROOT)/lib/wasm/go_js_wasm_exec`), with no
page, the WebGL tests skip and text falls back to the stub engine.
CI runs them under Node with `--single-threaded`, without which Node can
hang as it exits ([nodejs/node#67596](https://github.com/nodejs/node/issues/67596)).

The XDG variables let the URL scheme test check that GLib opens the scheme
with the handler it registered; without them it writes to temporary
directories, which GLib does not see.

`internal/fake` runs its loop on the goroutine that calls `Run` and records
evaluated scripts, so tests can assert on exactly what the page would
receive. The unit tests run `App.Run` on the main goroutine from `TestMain`,
like a real program.

An app's own tests do the same through package `apptest`, which wraps
`internal/fake` rather than exporting it, so that the fake stays free to
change: its API speaks `mygo`'s types (`OpenDialogOptions`,
`MessageResult`, `NotificationOptions`, `*Window`). `apptest.Install` and
`apptest.Run` make the fake the backend through `internal/appbackend`, which
holds the `sync.Once` and the variable that `backend()` reads: `mygo` calls
nothing of `apptest`, so apps link what they linked before. Both enable
demand-driven 60 Hz frame ticking (`fake.Backend.FrameRate`) so windows of
native UI draw requested frames and settle cleanly without a display server;
`Install` leaves the app's own `App.Run` and quit behavior intact so built
binaries can run headlessly under `plugins/automation`. It answers dialogs
through the fake's `OnOpenDialog`, `OnSaveDialog` and `OnMessageBox`, and
finds a dialog's `*Window` by the order in which the fake made native
windows and `App.OnWindowCreated` reported them, as one function
(`newWindow`) does both.

Linux GUI tests run in a container, since no cgo means the test binary
cross-compiles:

```sh
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go test -c -o e2e.test ./internal/e2e
docker run --rm -v "$PWD:/work" -w /work -e MYGO_E2E=1 \
  -e XDG_DATA_HOME=/tmp/xdg-data -e XDG_CONFIG_HOME=/tmp/xdg-config \
  <image with libwebkit2gtk-4.1-0, xvfb, dbus> \
  dbus-run-session -- xvfb-run -a ./e2e.test
```

The tests of assistive technology read native UI over AT-SPI, as Orca
does, and skip without an accessibility bus: the image needs
`at-spi2-core`, whose launcher starts the bus and its registry. A
session bus of dbus-broker activates services only through systemd, so
that there `/usr/lib/at-spi2-registryd` (`/usr/libexec/` on some
distributions) is started before the tests.

`TestGlobalShortcutPortal` binds global shortcuts through the desktop portal
as on Wayland, and skips without one. KDE's portal works on X11, so an image
that adds `xdg-desktop-portal`, `xdg-desktop-portal-kde` and `kglobalacceld`
(Plasma 6; `libkf5globalaccel-bin` for Plasma 5, which D-Bus activates) runs
it for real: start `xvfb-run` outside `dbus-run-session` so the portals
D-Bus activates get `DISPLAY`, set `XDG_CURRENT_DESKTOP=KDE`, start
`/usr/lib/*/libexec/kglobalacceld` before the tests, and install
`$XDG_DATA_HOME/applications/e2e.test.desktop` so that the portal accepts
the test binary's app ID. It passes on Debian 13 (portal 1.20, Plasma 6.3)
and Debian 12 (portal 1.16, Plasma 5.27); Ubuntu 24.04 (portal 1.18, Plasma
5.27) binds no shortcuts for any app.

### Waiting in tests

A test never decides on how long something took. CI runners are slow
and loaded at random, so a test that sleeps then checks, or gives up
after a few seconds, fails now and then although the code is right, and
a longer timeout only makes that rarer. So:

- Wait for the condition or the event itself, with `internal/wait`:
  `wait.Until(t, "the window closed", w.IsDestroyed)`, `wait.For(t,
  "the reply", ch)`, `wait.Context(t)` for calls that take a context.
  Its guard, a minute, only turns a hang into a failure that says what
  never happened. It is not tuned: a wait that reaches it found a race
  that lost the event, or a condition that can't become true, and the
  fix goes there.
- Wait for what the product says it did, not for a side effect that
  comes later: the backup's state rather than its file, an identity the
  watch saw rather than a stat after it, the input queue drained rather
  than bytes counted.
- Chromium drops the clicks and keys a page at an `http` or `https` URL
  gets before its first frame, without an error. The GUI tests start
  WebView2's browser with `--allow-pre-commit-input` (`takeEarlyInput`),
  so they may click a page as soon as its script ran.
- Native UI tests move the `ui.Tester`'s clock with `Advance`; besides,
  only its frames move it, 16 ms each (`Frame`, which every input step
  ends with), never the wall clock, so animations, delays and double
  clicks don't depend on the machine.
- Performance is measured by counts (steps, allocations) in tests, by
  time only in benchmarks, which `bench.yml` tracks.
- Checks that nothing happens (`select` on `time.After` with nothing to
  fail) may wait a short while: a slow machine can only make them miss
  a bug, never fail right code.

### What tests leave behind

The GUI tests of a package share a process, and on Linux an X server,
which can outlive the process when one is reused between runs. A test
that leaves something in them can fail another much later, or in every
other run as a lock key flips, which looks like a race in a test that did
nothing wrong. `newWindow` checks after each test that used it (`watchLeftBehind`), and fails
that test by name if it left a window open or, on an X server, a key held
or Caps Lock or Num Lock changed, then puts them back so that the tests
after it are not affected. A test that changes them undoes it in a cleanup.

### Benchmarks

`.github/workflows/bench.yml` measures every push to main on GitHub's
macOS, Linux and Windows runners, and the website shows the results at
[/measures](https://mygo.egoist.dev/measures). `scripts/bench.ts`
runs them:

```sh
bun scripts/bench.ts run                 # every package's Go benchmarks, and app sizes
bun scripts/bench.ts run --e2e           # internal/e2e's too, in a desktop session
bun scripts/bench.ts run ./ui --count 3  # one package, fewer runs
```

It finds the packages with benchmarks and runs them one at a time
(`-p 1`), each benchmark six times for half a second (`-count 6
-benchtime 500ms`), and keeps the median of each metric: `ns/op`,
`B/op`, `allocs/op` and those a benchmark reports; `MB/s` follows from
`ns/op`. It also builds `examples/hello` and `examples/counter-native` as
`mygo build` builds a release, without resources, and records their size,
and with `--e2e` their memory six seconds after they start
(`go run ./internal/idlemem app...`, as many times as `--count`): an
app's process with the processes it runs, and `hello`'s own as
`hello/app`. Memory is what each platform shows: the physical footprint
on macOS, the proportional set size on Linux, the private working set on
Windows. On macOS a bare executable's WebKit processes belong to the
process responsible for it (the terminal, or the runner), so idlemem
counts those that started with the app and share its responsible
process. GitHub's runners are virtual machines with a 1024×768
display at scale 1: there, counter-native's footprint is 22 MB on macOS,
where an M5 MacBook with a Retina and a 4K display gives 37 MB, AppKit's
own allocations taking half (`footprint -p <pid>` breaks it down); on
Windows its private working set is 14 MB, of a working set of 39 MB with
the pages it shares, and 62 MB committed. Compare a series with itself.
`--out` writes the results as JSON, with the commit and the runner's CPU.
The benchmarks of `internal/e2e` time the real backend: a page calling Go
(`PageCall`, `PageCallItems`), streaming (`PageChannel`), receiving events
(`PageEvent`), fetching from the app's scheme (`PageFetch1MB`), and
windows opening until their DOM is ready or their native UI has built a
frame (`WindowOpen`, `ContentWindowOpen`).

The workflow's last job merges the results into the `benchmarks` branch
(`bun scripts/bench.ts merge`): `history/<yyyy-mm-dd>.json` keeps every
commit measured that day, a line each, and `latest.json` the last 300
commits by series, which the page fetches from raw.githubusercontent.com
when it opens, so results show without a deploy. Its commits say
`[skip ci]`, which Cloudflare's builds of the website honor too, and a
push that races another run's merges again onto it. Started by hand with a
`ref`, the workflow measures that commit with the current script, to fill
in history.

The page finds the commits that moved each series (`findSteps` in
`website/src/lib/measures.ts`): a commit whose value, and the median of
the five from it, differ from the median of the five before by more than
the series' noise, five median absolute deviations of the twenty before
(their range while fewer than fifteen; at least 5% for time, 1% for
memory and allocations, 0.2% for sizes, and 16 bytes or an allocation).
After a step, the values before it are left behind. A series that moves
needs ten values before a step and two commits after it; a steady one,
as allocations mostly are, five and none. Charts mark steps with ▲ and ▼,
the summary lists the commits shown that moved results, and a card
compares the last value with the first ones shown, so that a regression
stays in sight after later commits. GitHub's runners get one of several
CPUs from run to run (Windows' EPYC 9V74 runs some benchmarks 40% faster
than the 7763), so timings are compared only among commits measured on
the same CPU, and their charts draw the last commit's CPU as the line and
others in gray.

The Metal `BenchmarkRenderFillRate` benchmark covers nested opaque layers,
large border rings and stacked shadows at 3456×2000. It reports command
buffer GPU timestamps with the existing benchmark harness; it waits for
individual offscreen frames and does not measure display scheduling or
input latency, which `internal/inputlatency` measures (below). `MYGO_FRAME_STATS` includes instance and batch counts,
culled operations, opaque cores and Metal specialization fallbacks.
`MYGO_GPU_REQUIRED=1` makes the Metal optimization identity tests fail if
no renderer can be created. They compare raw BGRA8 and float16 output with
both disabled optimizations and the shader from upstream f2eca9f7, including
canvases and pixelated sprites.

`BenchmarkStressFrame` in `ui` times the frames of views that change all
they show every frame, in a window of 900×640 at scale 2: 600 rounded
boxes casting shadows moving and changing color (a `Dynamic` each, and
again with a function for each property that changes), 300 labels whose numbers
change, a column of 1000 rows in a clipped box moved by a translation,
a `List` of 100,000 rows scrolling 3 rows a frame, and a dashboard of 12
cards with shadows, texts and progress bars. Its host (`stressHost`)
hands the scene on rather than draw it on the CPU, so `ns/op` is the
frame built, laid out and painted. `BenchmarkStressFrameGPU` draws the
same frames with Metal (`metal.Offscreen`), its `GPU-ms` the GPU's time,
which the page shows as the GPU metric, and its `encode-ms` the CPU's
time encoding each frame (building its instances, uploading what changed
in its atlases, encoding its passes), the Encode metric, as the Metal
renderer's benchmarks report too (`BenchmarkRenderPanels`: a page of
cards taking hundreds of batches).

Benchmarks are described on the page by their doc comments, which the
site reads when it is built: start them with the benchmark's name.

### Input latency

`go run ./internal/inputlatency` measures, on macOS, how long input takes
to show on screen in native UI: from when an event arrives to when the
frame showing it reaches the display, as its drawable's presented handler
tells (`presentedTime`). Each run is a process with a window shown without
activating the app, which types into a text area, scrolls a list with the
trackpad, drags a box or draws pen strokes over 3,000 dry ones in tiled
canvases (`ink`, `-strokes`), with events at any time within a refresh, or
animates with no input (`anim`, and `heavy`, which keeps the GPU busy
most of each refresh), and prints what the latency is made of: waiting
for the main thread, handling the event, then to the frame's present
(the next tick, building, a drawable), and to the screen; and of the
frames, how long the main thread waited for drawables, and what share of
the refreshes showed a new frame. The window server settles
in a state that lasts a run and changes from run to run, so compare the
medians of several runs (`-runs`, six by default), alternating builds.

On an M5 with a 120 Hz external display (eight runs each, Oct 2026), a
key typed in a text area shows in 26.6 ms on average (99th percentile
31.9), a trackpad scroll of a list in 27.2 ms (31.4) and a drag in 27.6 ms
(31.7); on the built-in display at 60 Hz, 33, 46 and 43 ms. Of a scroll's
27 ms, 4.2 wait for the display link's next tick (half a refresh), 0.4
build and paint the frame, no time waits for a drawable, and 22.7 go from
the drawable to the screen: the window server composites the frames it
has at a refresh, and the display shows that composite two refreshes after
the refresh the frame was presented in, the third when it was presented
too late in the refresh before. A bare CAMetalLayer window takes as long. A
typed key's frame starts at once (a frame after a pause draws in the pass
of the run loop that asked for it), but handling the key takes 3.4 ms:
the text input tells the input method where the text it changed is
(`textInputAdapter.changed`), which lays its paragraph out, here 1,800
characters, which the frame then reuses.

What was measured and left as it is:

- *Drawing late in the refresh*, a deadline before the next vsync rather
  than at the tick, for frames to show later input: the window server's
  composite comes from half a millisecond before the vsync to a
  millisecond and a half after it, from run to run, and the GPU must have
  finished the frame by then. Drawing 3 ms before the vsync saved 2 ms of
  29 when frames presented at the tick missed the composite, was 11 ms
  slower in a run where they made it, and drew a fifth fewer frames.
- *Skipping a refresh when frames show a refresh late*, as the presented
  handlers tell: in a bare
  CAMetalLayer window a skip brought most runs from 25.9 to 17.5 ms, but
  MyGo's frames, which take longer from the tick to their present, stayed
  late after skips.
- *CAMetalDisplayLink* with `preferredFrameLatency` 1 or 2 took a refresh
  more than drawing at a CADisplayLink's tick (33 against 17 to 25 ms at
  120 Hz), besides keeping the layer from giving drawables outside its
  callbacks (synchronous resize frames).
- *Two drawables* or *presenting with the transaction* settled in the same
  states from run to run, with no gain that held, and with two drawables
  frames waited for them.

On Windows, frames that make the refresh without building ahead present
with sync interval 0 right after the window manager composed the last,
and heavier ones wait ahead of the screen (Direct3D 11 above). Pointer
moves posted to a window of 900×640 pixels with 300 boxes moving show in
25 ms on average (a Radeon 780M at 60 Hz, from the post to the desktop
image's `LastPresentTime`), and took 43 ms when every frame was built ahead: half a refresh waits for the next frame on average, half
a millisecond builds it, and a refresh or so goes from its present to
the screen. Linux's frames follow GTK's frame clock, which is not measured:
the containers have no display that refreshes.

### Comparison with other frameworks

`benchmarks/` holds the same small apps written with MyGo's native UI, GPUI,
GPUI Fast and egui, and `go run ./benchmarks/run`, which measures them from outside the
process: see `benchmarks/README.md`. It runs by hand on a real Mac, and
`benchmarks/results.json`, which it writes, is what the website's
[/benchmarks](https://mygo.egoist.dev/benchmarks) page shows.
`.github/workflows/comparison.yml` only checks that the apps build and run.
An app of a scene does what the others do, each the usual way of its
framework: a scene changes in all of them, or in none.

### Binary size

Go's linker keeps what `main` can reach: a function called from anywhere
reachable, every method of `platform.Backend` and of the other interfaces
a backend is used through, and the data those touch (a table read on
first use is linked whole). So a feature costs every app as soon as
something every app runs calls it, even on a path that never runs. The
rules, which took counter-native back to 8.9 MB after it had grown from
10.8 MB to 12.2 MB:

- *Opt-in features hang off their constructor.* What every app reaches
  (`App.Run`, `NewWindow`, the default menus and their roles, `init`
  functions, locale resolution) calls an opt-in feature only through
  functions the feature registers when the app first uses it: the File
  menu's document roles and Open Recent call `linkedDocuments`, which the
  first `NewDocuments` fills; `App.Run` writes the TypeScript client
  through what `Bind` and `NewEvent` register; messages format dates
  through what `i18n.NewCatalog` registers. Generic constructors are only
  linked when instantiated, so they are a good place to register.
- *No reflective method lookups on shared paths.* A reachable call of
  `reflect.Type.Method`, `reflect.Value.Method` or `MethodByName` with a
  name the compiler cannot see makes the linker keep every exported method
  of every type used through an interface: 2.5 MB of counter-native. Only
  `Bind`, `BindAs` and plugins with a service do it; MyGo's own services
  use `bindFuncs`. `text/template` and `html/template` do it too.
- *Backends stay thin.* Every method of `platform.Backend` and its
  controllers is linked into every app of that platform, used or not, so
  they translate calls and keep policy, parsing and data in the core or
  the feature's package.
- *Heavy packages and data stay where they are needed*: in a subpackage
  or a plugin (`ui/editor`, `ui/markdown`, `plugins/watch`) rather than in
  `mygo` or `ui`, and out of `init`. Importing net/http alone adds 2.3 MB:
  no package that every app imports may import it, even for a type
  (package `protocol` and `internal/updatehttp` hold MyGo's HTTP, and
  `internal/publicsuffix` is x/net's without its `cookiejar` list).
  Data read on first use is linked whole, so split a table that a shared
  path reads in part, as CLDR's numbers and dates are; embed what the
  running app reads, not what tools read (`internal/l10n` embeds its
  messages without their descriptions).

To check a change, build both apps as the benchmarks do, before and
after, on each platform it touches:

```sh
go build -trimpath -tags mygo_noinspector -ldflags "-s -w -X github.com/egoist/mygo.production=1" -o /tmp/counter-native ./examples/counter-native
GOOS=windows go build -trimpath -tags mygo_noinspector -ldflags "-s -w -H=windowsgui -X github.com/egoist/mygo.production=1" -o /tmp/hello.exe ./examples/hello
```

When an app grows, `go tool nm -size -sort size` on a build without `-s
-w` shows which symbols grew, and `go build -ldflags=-dumpdep ... 2>
deps.txt` prints every edge `a -> b` of the linker's walk: follow the
first edge to a symbol back to `main.main` to see why it is there, and
search for `<ReflectMethod>`, which marks a reflective lookup that keeps
every method.

## Releasing

The Go module, the CLI and the npm packages share one version:

```sh
bun scripts/version.ts 0.2.0   # mygo.Version, the CLI, every package.json and bun.lock
git commit -am "Release 0.2.0" && git tag v0.2.0 && git push origin main v0.2.0
```

The tag starts `.github/workflows/release.yml`. Its `check` job checks that
the tag matches the versions (`bun scripts/version.ts --check`); then two
jobs run side by side. `github` asks the Go module proxy for the tag and
creates the GitHub release with generated notes, unless the release exists
(a rerun keeps it as it is), so neither waits for npm. `publish` runs
`bun scripts/publish.ts --provenance`: it publishes mygo-runtime and the
plugins' packages while it builds the CLI's binaries, each platform package
once its binary is built, then mygo-cli once npm serves them to package
managers, skipping versions already on npm. Every release, betas too,
becomes npm's `latest` dist-tag and GitHub's latest release. npm serves a package minutes after accepting it ("Your package
is being processed"), and a package manager installs mygo-cli without a platform
package it cannot fetch; bun then keeps that package out while its lockfile
lacks it, even with `--force`. When npm is slower than publish.ts waits,
only `publish` fails: rerun it once npm serves the packages
(`gh run rerun <id> --failed`), and it skips
what is already there.

It does not run the tests again: `ci.yml` runs them on every push to main,
for every platform, GUI tests included, so tag a commit whose CI passed.
Before the tests, each job downloads what they would download into the
user's cache otherwise (`go run ./internal/prefetch`): the plugins'
native libraries for its platform, and NSIS on Windows. It keeps them in
the Actions cache, under a key of the files that pin them (the plugins'
`mygo-plugin.json` and `internal/nsis/nsis.go`), so that the tests do
not depend on the network.

The NSIS that `mygo build` downloads (`Release` in `internal/nsis/nsis.go`)
has a copy on a release of this repository, which a new version of NSIS
needs before a MyGo release that pins it. Download the official zip,
check that its SHA-256 is the one `Release` pins, and publish it,
without making the release the latest:

```sh
curl -fLO https://downloads.sourceforge.net/project/nsis/NSIS%203/3.13/nsis-3.13.zip
sha256sum nsis-3.13.zip
gh release create nsis-3.13 nsis-3.13.zip --latest=false --title "NSIS 3.13" \
  --notes "The official NSIS 3.13 zip, which mygo build downloads on Windows."
```

The tag starts no workflow, and the Go module proxy ignores it.

npm authenticates the workflow as a trusted publisher of each package
(`release.yml` of this repository), with no token. npm allows that only for
packages that exist, so a new package (a new plugin's) needs a maintainer
before its first release: publish its current version by hand from the
last tag (`npm publish --access public` in its folder, after `bun run
build`), then trust the workflow with `npm trust github <name> --file
release.yml --repo egoist/mygo --allow-publish -y` (both ask for a 2FA
code; give it as `npm_config_otp`). A package without a trusted publisher
fails the publish job with a 404, and the packages after it still go out.
`bun scripts/publish.ts --dry-run` shows what would be published.

## Adding a feature

1. **Design the public API first** in `package mygo`: typed, goroutine-safe,
   documented, with sensible zero values. Keep policy (defaults, validation,
   state machines) here.
2. **Extend `internal/platform`** with the smallest mechanism the backends
   need: main-thread only, synchronous, or with a callback that runs on the
   main thread exactly once.
3. **Implement it in every backend**: `darwin`, `linux`, `windows`, `web`,
   `fake` and `unsupported` (return `platform.ErrUnsupported`, or
   `platform.Unsupported(message)` to say it in the backend's own words, or
   a zero value).
   Create callbacks once, never per call.
4. **Wire the core**: hop with `onMain`/`onMainValue`, or `postMain` + `await`
   + `deliver` for asynchronous native results. Start with `needsApp` when
   the call needs the running app, or keep a setting until `Run` applies it
   (see the threading model).
5. **Test**: unit test through `internal/fake`, a GUI test in `internal/e2e`
   when behavior depends on the toolkit, and run the Linux GUI tests in the
   container.
6. **For native UI**, build on the 1.0 model (`docs/rfc/retained-ui.md`,
   "Native UI" above): a constructor takes no context and makes its
   element in the current parent; properties that change take a value, a
   signal, a memo or a function (`StringValue`, `BoolValue`, `s.LengthValue`),
   so that a constant makes no binding; a widget that edits a value takes
   its signal; actions are handlers (`On…`), looks are style attributes
   (states included), and window services are methods of
   `Context`. Test it with `ui.Tester`, with no untracked reads
   (`Untracked`) and its work checked by counts (`Stats`).
7. **Keep apps that don't use it the same size** (see "Binary size"):
   build `examples/counter-native` and `examples/hello` before and after.
8. **If the page runtime changes**, edit `packages/bridge` or
   `packages/runtime`, run `bun run test`, `bun run typecheck` and
   `bun run build`, and commit `internal/bridge/bridge.js`. If the generated client changes, update
   `internal/tsgen/generate.go` and its tests.
9. **Document** the behavior in the Go doc comments and platform
   differences in the README.

<!-- repository-only:end -->

## Platform differences

| feature | macOS | Linux | Windows |
|---|---|---|---|
| watching files | FSEvents, one stream per tree, no descriptor per file | inotify, per directory | `ReadDirectoryChangesW`, one for a recursive tree, and the parent to see the directory renamed |
| menu bar | application menu bar, default menu installed | per-window GTK menu bar, none by default | per-window Win32 menu bar, none by default |
| menu item icons | `NSMenuItem` image, 16 pt, template images tinted | a `GMenuItem`'s icon, a `GBytesIcon` of the PNG, whose image in the popover's `GtkModelButton` MyGo shows beside the label (`showIcons`), 16 px; none on the bar's own items; tray menus' items get `icon-data` over dbusmenu, a PNG (`dbusmenu.go`) | Windows 11: drawn by MyGo in a column after the checks' (premultiplied BGRA, `internal/menuicon`); Windows 10: `hbmpItem`, a 32-bit premultiplied DIB section freed with its menu; none on the bar's own items |
| menu item subtitles | `NSMenuItem` `subtitle` from macOS 14; before, after the title (`Label — Subtitle`) | after the label | after the label, with its ampersands escaped |
| auto-hide menu bar | ignored | the bar widget hides; `can-activate-accel` keeps its shortcuts; Alt alone or F10 show it and open its first menu until it deactivates | the menu is attached only for the `SC_KEYMENU` menu loop that Alt alone or F10 start; shortcuts come from the webview |
| tray | NSStatusItem, click events (a Control-click a right-click) | StatusNotifierItem and dbusmenu over D-Bus, served by MyGo: a menu, and activation (`Activate`) for an icon with an `OnClick` listener | notification area icon, click events |
| global shortcuts | Carbon hot keys | X11: `XGrabKey` on the root window (with Caps/Num Lock variants), key presses from a GDK filter. Wayland, and XWayland where the desktop offers it: the XDG `GlobalShortcuts` portal (see [Linux](#linux-internallinux)) | `RegisterHotKey` |
| notifications | UserNotifications, packaged apps only; `Group` is the `threadIdentifier`; `Image` a `UNNotificationAttachment` of a temporary file named for its format, which the system moves into its store; optional `Sender` uses communication notifications with the signed capability; `Level` is the `interruptionLevel` (macOS 12+), and the delegate presents a passive one in the list alone in the foreground; `Actions` are the actions of a `UNNotificationCategory` per set of them, `mygo.actions.<hash>`, which the content's `categoryIdentifier` names: before adding the first notification with a set, MyGo reads the app's categories, sets them with its own of the run (`setNotificationCategories:` replaces all), and reads them again, which waits until they are registered; the delegate reports a response whose `actionIdentifier` is not the default one as the action and removes the notification; the delegate is attached at launch, for the click or action that launched the app | org.freedesktop.Notifications over D-Bus; `&`, `<` and `>` in the subtitle and body, which are plain text, are escaped for a server whose `GetCapabilities` has `body-markup`; `Image` is the `image-data` hint, decoded by GdkPixbuf and fit to 256 pixels; `Actions` follow the click's `default` in `Notify`'s actions, keyed `mygo-action:<ID>`: `ActionInvoked` with one closes the notification and reports the action, with the activation token for a `Foreground` one; ignores `Group`, `Sender` and `Level` | notification-area balloons (toasts); `Image` is the balloon's large icon (`hBalloonIcon`, `NIIF_LARGE_ICON`), decoded by WIC, twice `SM_CXICON`; a passive `Level` only adds `NIIF_NOSOUND`, as balloons have no history-only mode (that would take toasts, with an AppUserModelID of their own); ignores `Group`, `Sender` and `Actions`, as balloons have no buttons |
| notification removal | `removeDeliveredNotificationsWithIdentifiers:`; `ClearNotifications` removes all, earlier runs' too | `CloseNotification` on the bus, for those of this run | hides the balloon, which goes away by itself anyway |
| a web view scaled and rounded with native UI (`WebViewPlacement`) | the pane's bounds scale it, its layer's corners cut it | WebKitGTK zooms the page to its view's size, which `resize`s it at the same width; `draw` clipped to the corners on whole pixels | the visual's transform scales it, a rectangle clip cuts it |
| WebViewAvailable (any goroutine, before `Run` too) | `WKWebView` is there, which macOS always has | WebKitGTK 6.0, JavaScriptCore 6.0 and libsoup 3 load, as `webKit` loads them for a window showing a page | `internal/webview2` finds a runtime, or a `WebView2Loader.dll` next to the executable exports what `createEnvironment` calls; once an environment was made, whether that worked. A runtime whose files are there but whose browser is not passes, and fails later, making the web view |
| secrets | Security.framework generic passwords in the login keychain (`SecItem*`), service and account as keytar; those of this device only or of a presence in the data protection keychain (`kSecUseDataProtectionKeychain`), with an access control (`SecAccessControlCreateWithFlags`) and the prompt's reason as an `LAContext`'s, which `errSecMissingEntitlement` makes `ErrUnsupported`; reads look there first, and in the login keychain only when it has none | libsecret's `org.freedesktop.Secret.Generic` schema (attributes `service`, `account`), loaded on first use, libsecret 0.19 or later; no libsecret, no session bus (`g_bus_get_sync`) or no Secret Service on it (`G_DBUS_ERROR_SERVICE_UNKNOWN`, `NAME_HAS_NO_OWNER`, `NO_SERVER`) is `ErrUnsupported`; a presence is `ErrUnsupported` | Credential Manager generic credentials (`CredWriteW`), target `service/account`, `CRED_PERSIST_LOCAL_MACHINE` for this device only; a presence is `ErrUnsupported` |
| vibrancy | all materials, behind pages and native UI; Liquid Glass (`NSGlassEffectView`) from macOS 26, the popover and HUD materials before, with a `tintColor` and the native UI's `Glass{Native}` placed over web views; frameless windows cut to `CornerRadius`; `SetActiveAppearance` through AppKit's private `_setForceMainAppearance:` | ignored | Windows 11 22H2 Mica, Acrylic, Tabbed, behind pages and native UI, in windows created with a material, which have no menu bar; Liquid Glass as Acrylic; frameless windows given a `CornerRadius` rounded by DWM |
| active windows | the core's state, from key windows; materials follow AppKit's (`NSVisualEffectStateFollowsWindowActiveState`), but panels', flyouts' and kept ones' (`NSVisualEffectStateActive`) | the core's state, from GDK's focus; GTK's own title bar goes `:backdrop` as a focusable flyout takes the keyboard | the core's state, from `WM_ACTIVATE`; DWM's Mica and Acrylic follow the frame, kept active while the window's focusable flyout is (`WM_NCACTIVATE`) |
| accent color and accessibility preferences | `NSColor.controlAccentColor` (10.14+), `accessibilityDisplayShouldReduceMotion` (10.12+), `accessibilityDisplayShouldReduceTransparency`, `accessibilityDisplayShouldIncreaseContrast` (10.10+), and `NSScroller.preferredScrollerStyle` (`NSScrollerStyleLegacy`), with `NSSystemColorsDidChangeNotification`, `NSPreferredScrollerStyleDidChangeNotification` and `NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification`; no text scale | GTK's `gtk-enable-animations`, `gtk-overlay-scrolling` and theme name, and the settings portal's `reduced-motion`, accent, contrast and GNOME's `enable-animations`, `overlay-scrolling` and `text-scaling-factor` (`ReadAll`, `SettingChanged`); no reduced transparency; the pointing devices from the default seat's, as they come and go | DWM's `AccentColor`, `SPI_GETCLIENTAREAANIMATION`, Personalize's `EnableTransparency`, `SPI_GETHIGHCONTRAST`, Accessibility's `TextScaleFactor` and `Control Panel\Accessibility`'s `DynamicScrollbars`, with `WM_SETTINGCHANGE`; the pointing devices from `SM_MOUSEPRESENT`, `SM_DIGITIZER` and tablet mode, not followed as they are plugged in |
| preferred languages | the global `AppleLanguages` (`CFPreferencesCopyValue`), not the app's | `LANGUAGE`, then `LC_ALL`, `LC_MESSAGES`, `LANG`; read when asked, no changes reported | `GetUserPreferredUILanguages`, `WM_SETTINGCHANGE` "intl" |
| regional formats | `autoupdatingCurrentLocale`, its calendar's first weekday, the hour of the skeleton "j"; `NSCurrentLocaleDidChangeNotification` and System Settings' distributed notifications | glibc's `nl_langinfo_l` of `LC_TIME` (`_NL_TIME_FIRST_WEEKDAY`, `T_FMT`), else by region | `GetLocaleInfoEx` of the user's default: `LOCALE_IFIRSTDAYOFWEEK`, `LOCALE_STIMEFORMAT` |
| the app's language kept | `AppleLanguages` of the app's defaults | the file `locale` in PathUserData | the file `locale` in PathUserData, and the process's preferred UI languages |
| web views' language | from the app's `AppleLanguages`, next launch | `webkit_web_context_set_preferred_languages`, live | the environment's `Language`, as it is created |
| `Theme.SetSource` | `NSApp`'s appearance (Aqua, DarkAqua, or none) | `gtk-application-prefer-dark-theme`; light also puts a theme named for its dark variant (Yaru-dark) in place of its light one (Yaru), which GTK and WebKitGTK otherwise take for dark, and the other sources reset the theme. Without a source, or with system, the setting follows the settings portal's `color-scheme` (GNOME's and KDE's dark style, which GTK 3 does not read) from `Init` on: dark where the portal prefers dark, else the desktop's own GTK settings | the title bars, menus and native UI, and pages through the DevTools protocol's emulated `prefers-color-scheme` |
| `Theme.SetGTKCSS` | nothing | a `GtkCssProvider` for the default screen at `GTK_STYLE_PROVIDER_PRIORITY_USER`, replaced by the next sheet that parses | nothing |
| a press the system cancels in native UI (`InputEvent.Canceled`, `PressCanceled`) | a context menu shown while a button is down, whose loop takes the release | `GDK_GRAB_BROKEN` of the pointer, as a menu or another window takes the grab; a touch's `GDK_TOUCH_CANCEL` taps nothing | a finger's canceled `WM_POINTERUP` or `WM_POINTERCAPTURECHANGED` taps nothing; `WM_CAPTURECHANGED` (and so `WM_CANCELMODE`) while a button is down; `WM_POINTERUP` with `POINTER_MESSAGE_FLAG_CANCELED` |
| pointer device, pressure, time and pen angles of native UI (`InputEvent.Pointer`, `Pressure`, `Time`, `TiltX`, `TiltY`, `Twist`) | a mouse event's `subtype`: a tablet's pen (`NSEventSubtypeTabletPoint`, with `pressure`, `tilt`, whose y is turned over, and `rotation`, or `TabletProximity`) or a touch; `tabletPoint:` events, a pen pressing or leaning otherwise between moves, are moves where the pointer is; `NSEvent.timestamp` | the event's source device (`gdk_event_get_source_device`): a pen or eraser, or a touchscreen, its pressure, tilt and rotation axes (`gdk_event_get_axis`); the area's own touches are fingers; `gdk_event_get_time` | a pen's `WM_POINTER` messages, left to `DefWindowProc` to make mouse messages of, give its samples (`GetPointerPenInfo`), with those Windows merged into one (`GetPointerPenInfoHistory`). Its moves go to the content once `DefWindowProc` had the message, but those after a press or a release wait (`surface.pen`) for its mouse message, which comes late, a press after several moves: `GetMessageExtraInfo` (`MI_WP_SIGNATURE`) tells a pen's or a finger's. A finger's the surface takes, with its pressure (`GetPointerTouchInfo`), but for one landing on an embedded web view or a drag region, whose mouse messages tell a finger's. The time is `PerformanceCount`, or a mouse's `GetMessageTime` |
| a touchpad's and a wheel's scrolling in native UI (`ScrollEvent`) | the event's `scrollingDeltaX/Y`, precise for a touchpad, lines of 40 DIPs for a wheel; the phases and the momentum after the lift (`momentumPhase`) are the system's | on Wayland a touchpad's deltas, in the surface's pixels (`GDK_SCROLL_UNIT_SURFACE`), scroll 2.5 times as far, and after the fingers lift (`axis_stop`, GDK's scroll that stops) the backend coasts on in `Momentum` scrolls from the speed of their last 150 ms, slowing as exp(-4t), from the tick callback, until it rests, nothing takes it, or another scroll, a press or a touch comes (`kinetic.go`): GTK's `GtkScrolledWindow` numbers, as Wayland leaves coasting to the client. A wheel's notch is 50 DIPs, gliding; X11 gives a touchpad's deltas in the wheel's unit, 50 DIPs each, with no phase and no coasting, as GTK has none there | a precision touchpad's through DirectManipulation, which follows the fingers and adds the system's inertia as `Momentum`; a wheel's `WHEEL_DELTA` by the system's lines (`SPI_GETWHEELSCROLLLINES`) of 33 DIPs |
| cursors of native UI without a system cursor | `CursorWait`, `CursorHelp`, `CursorZoomIn`, `CursorZoomOut`, `CursorAllScroll` and `CursorCell` from AppKit's private class methods (`_waitCursor`, `_helpCursor`, …, looked up with `respondsToSelector:`), `CursorProgress` its `busyButClickableCursor`, else the nearest public cursor or the arrow | the CSS names from the cursor theme, then GDK's X cursors, then the nearest (`cursorFallbacks`) | `CursorZoomIn`, `CursorZoomOut` and `CursorCell` drawn (`CreateCursor`, `cursorMasks`), the others `IDC_APPSTARTING`, `IDC_WAIT`, `IDC_HELP`, `IDC_SIZEALL`, `IDC_NO` |
| traffic lights, Dock | yes | ignored | ignored |
| hidden title bar | AppKit's traffic lights over a full-size content view | GTK's title buttons in header bars over the page, per `gtk-decoration-layout`; none where a tiling Wayland compositor decorates windows | caption buttons drawn in a layered child window, through DirectComposition over a material, light or dark per window (`SetWindowButtonsTheme`); snap layouts; a top edge that resizes |
| progress bar | Dock tile content view (NSBoxes: NSProgressIndicator does not draw there), app-wide | Unity launcher API over D-Bus (`com.canonical.Unity.LauncherEntry`), app-wide | `ITaskbarList3`, per window |
| file icons | `NSWorkspace iconForFile:` drawn into an sRGB `NSBitmapImageRep` at the size | GIO's `standard::icon`, or a desktop entry's `GAppInfo` icon, through `gtk_icon_theme_lookup_by_gicon` | `IShellItemImageFactory::GetImage` (`SIIGBF_ICONONLY`), a DIB with straight alpha |
| icons of file types (`TypeIcon`) | `UTType typeWithFilenameExtension:` → `NSWorkspace iconForContentType:` (`iconForFileType:` before macOS 11), drawn as file icons | `g_content_type_guess` of a name with the extension → `g_content_type_get_icon`, through the icon theme | the image factory of a simple ID list (`SHSimpleIDListFromPath`), which needs no file, as file icons |
| installed apps | `.app` bundles of the Applications folders, `NSFileManager displayNameAtPath:` and `NSBundle`, off the main thread; launched with `openURL:` | `g_app_info_get_all` filtered by `g_app_info_should_show`; launched with `g_app_info_launch` and GDK's launch context | `FOLDERID_AppsFolder` enumerated in an STA of its own; launched with `ShellExecute` of `shell:AppsFolder\<ID>` |
| new processes (launch options) | `os/exec` on the executable or the bundle's `NSBundle.executablePath`, in a new session | `os/exec` in a new session and a systemd scope where available, executable paths only | `os/exec` on an explicit `.exe` with `CREATE_NO_WINDOW` |
| badge count | Dock tile label | Unity launcher API count | each window's button's overlay icon (`ITaskbarList3::SetOverlayIcon`, again on `TaskbarButtonCreated` and `WM_DPICHANGED`): the text, a count past 99 as 99+, in white semibold Segoe UI on a red disc drawn with GDI, a small icon at the window's DPI; the whole text is its description |
| skip taskbar | ignored | skip-taskbar hint | `ITaskbarList::DeleteTab` (the window style is untouched) |
| FlashFrame | informational Dock bounce | urgency hint | `FlashWindowEx` until focused |
| visible on all workspaces | `NSWindowCollectionBehaviorCanJoinAllSpaces` | `gtk_window_stick` | ignored |
| window icon | ignored | `_NET_WM_ICON` on X11, `gdk_toplevel_set_icon_list` on Wayland | `WM_SETICON` at the window's DPI |
| URL schemes | Info.plist (`urlSchemes`); `RegisterURLScheme` makes the app the default handler | desktop entry + `mimeapps.list` | `HKCU\Software\Classes` |
| downloads | `shouldPerformDownload`, non-displayable or attachment responses, and the context menu's (private `_webView:contextMenuDidCreateDownload:`; an App Store build takes its items out) → `WKDownload` delegate | `download-started` / `decide-destination` on the web context; response policy for attachments | `DownloadStarting` (`ICoreWebView2_4`), replacing WebView2's download UI |
| download controls (`ControlDownload`, linked by the first call: `LinkDownloadControls`) | progress by KVO of the `WKDownload`'s `progress`, held (retained) from then on; `cancel:`, whose end the backend reports; no pause (`ErrUnsupported`) | progress from `notify::estimated-progress`, received bytes of the response's content length; `webkit_download_cancel`; no pause | the `ICoreWebView2DownloadOperation` kept from then on: `BytesReceivedChanged`, `Pause` (interrupted as user-paused), `Resume`, `Cancel` |
| Cookies | the session's `WKWebsiteDataStore`'s `WKHTTPCookieStore`, URLs matched in Go (`platform.CookieMatchesURL`), `Set` through `NSHTTPCookie`'s parser with a stand-in name and value; `Clear` with `removeDataOfTypes:` | the session's `WebKitNetworkSession`'s `WebKitCookieManager` (`get_cookies` for a URL), kept in `cookies.sqlite` of the user data directory, or of a persistent session's directory (`set_persistent_storage`, as WebKitGTK keeps them in memory otherwise); libsoup 3; `Clear` with `webkit_website_data_manager_clear` | `ICoreWebView2CookieManager` (`ICoreWebView2_2`) of a web view of the session's profile showing a page, a window's or one in native UI, or while there is none of a hidden web view of the profile in the app window, closed once one shows a page, once an ephemeral session's store closes, or once no call needed it for 5 s and closing it loses no cookie (a `GetCookies` finds no session cookie, nor any of an InPrivate profile, which go with WebView2's processes); a window's first navigation waits for the calls under way; `ClearBrowsingData` goes the same way; changes are polled with `GetCookies` until they show, failing after 2 s; `GetCookies(uri)`, `DeleteAllCookies`; `put_Expires` called with `comCallFloat` |
| content rules | the default `WKContentRuleListStore`, which keeps compiled lists under an identifier of the id and a hash of the rules (looked up first, the id's others removed), on each window's `WKUserContentController`; the store's reason for a failure is in `NSHelpAnchorErrorKey` | a `WebKitUserContentFilterStore` in `content-rules` of the user data directory (2.24+), on each window's `WebKitUserContentManager` | matched in Go (`internal/contentrules`, indexed by the domains of `url-filter`s and four bytes of their literals) from `WebResourceRequested` with a `*` filter, blocked pages answered with an empty 403 and other blocked requests with a redirect to `data:`, which Chromium fails as a network error; WebSocket handshakes never reach it; `css-display-none` rules as a style sheet a document-creation script adopts, kept when the page sets `adoptedStyleSheets`; parsed on a goroutine, nothing kept |
| `FitContent` | the bridge, as elsewhere; WebKit's private `_setSizeToContentAutoSizeMaximumSize:` is not used; native UI measures itself (`ui/fit.go`) | the bridge; native UI measures itself | the bridge; native UI measures itself |
| `Page.ThemeColor` | the bridge, as elsewhere; WKWebView's `themeColor` (macOS 12+) is not used | the bridge | the bridge |
| `Page.OnConsoleMessage` | the console script (`internal/bridge/console.js`), as elsewhere | the console script | the console script; the DevTools protocol's `Runtime.consoleAPICalled` and `Runtime.exceptionThrown` are not used. The core maps the `http://*.localhost` URLs of the message's place and stack back to the app's schemes (`appURL`, `appURLs`) |
| `Page.ProcessID` | the web content process, `-[WKWebView _webProcessIdentifier]` (private, looked up with `respondsToSelector:`) | 0: WebKitGTK has no API for it | the browser process the app's web views share, `ICoreWebView2::get_BrowserProcessId` |
| `Page.GPUProcessID` | WebKit's GPU process, which plays the page's sound, `-[WKWebView _gpuProcessIdentifier]` (private, looked up with `respondsToSelector:`); 0 until WebKit starts it | 0: WebKitGTK has no API for it | the GPU process of the environment, the `COREWEBVIEW2_PROCESS_KIND_GPU` entry of `ICoreWebView2Environment8`'s `GetProcessInfos`, queried for each call; 0 on runtimes without it |
| a page's sound (`IsAudible`, `SetAudioMuted`) | private `-[WKWebView _isPlayingAudio]`, key-value observed, and `_mediaMutedState` / `_setPageMuted:` with the `_WKMediaAudioMuted` bit, the capture bits kept; looked up with `respondsToSelector:`, not audible and not muted where WebKit doesn't answer | `webkit_web_view_is_playing_audio` and `notify::is-playing-audio`; `webkit_web_view_set_is_muted` / `get_is_muted` (2.30+, bound when present) | `ICoreWebView2_8`'s `IsDocumentPlayingAudio`, `IsDocumentPlayingAudioChanged` and `IsMuted`, queried for each call; a mute set before the web view is made is put in `setUp`, before its first navigation |
| `BackgroundThrottling: ThrottlingOff` | `inactiveSchedulingPolicy` `WKInactiveSchedulingPolicyNone` (macOS 14+) and the private `_hiddenPageDOMTimerThrottlingEnabled`, `_hiddenPageCSSAnimationSuspensionEnabled`, `_pageVisibilityBasedProcessSuppressionEnabled` off, on a copy of the preferences when `window.open()` handed over the opener's; the private `-[WKWebView _setWindowOcclusionDetectionEnabled:NO]`; all looked up with `respondsToSelector:` | the web view's settings' `HiddenPageDOMTimerThrottling` and `HiddenPageCSSAnimationSuspension` features off (`webkit_settings_set_feature_enabled`, 2.42+, bound on first use); hidden and minimized pages still stop drawing | `--disable-background-timer-throttling --disable-renderer-backgrounding --disable-backgrounding-occluded-windows` in the environment options' `AdditionalBrowserArguments` when the page that starts the environment asks (later ones are logged); an embedded web view's controller still goes invisible with its host, which takes its page off the desktop |
| `PageOptions.HighRefreshRate` | disables WebKit's `PreferPageRenderingUpdatesNear60FPSEnabled` on `WKPreferences` before creating the `WKWebView`, through the private `+[WKPreferences _features]` / `-[WKPreferences _setEnabled:forFeature:]` (or `_experimentalFeatures` on older macOS), looked up with `respondsToSelector:` and omitted in `mygo_appstore` builds; copied on `window.open()` so children don't mutate the opener's preferences, and never called unless a page opts in | disables WebKitGTK's `PreferPageRenderingUpdatesNear60FPS` feature (`webkit_settings_set_feature_enabled`, 2.42+, bound on first use) | none: WebView2 already follows the display's refresh rate |
| a page's capture (`CaptureState`, `SetCaptureState`) | `WKWebView`'s `cameraCaptureState` and `microphoneCaptureState` (macOS 12+) and private `_displayCaptureState` (macOS 13+), key-value observed, and their setters `set…CaptureState:completionHandler:` (nil handler), looked up with `respondsToSelector:`; `SetAudioMuted`'s `_setPageMuted:` has one bit for the camera and the microphone, so with only one of them muted the other is unmuted again after it | `webkit_web_view_get_camera_capture_state` and its microphone and display siblings with their `notify::` signals and setters (2.34+, bound when present); `webkit_web_view_set_is_muted` drops the capture mutes, which `SetAudioMuted` sets again | none: `CaptureNone`, setting does nothing |
| `Autoplay: AutoplayAllow` | `WKWebViewConfiguration`'s `mediaTypesRequiringUserActionForPlayback` `WKAudiovisualMediaTypeNone`; a `window.open()` window that doesn't ask gets the default of a new configuration back on the opener's copy | `webkit_policy_decision_use_with_policies` on every main-frame navigation, with `webkit_website_policies_new_with_policies` `autoplay` `WEBKIT_AUTOPLAY_ALLOW` (2.30+, bound when present; its variadic name/value pairs bound for one pair, as `g_object_set`): WebKitGTK decides autoplay from the navigation's policies, `WEBKIT_AUTOPLAY_ALLOW_WITHOUT_SOUND` by default, which `media-playback-requires-user-gesture` (off by default) does not lift | `--autoplay-policy=no-user-gesture-required` in the environment options' `AdditionalBrowserArguments` when the page that starts the environment asks (later ones are logged); then every page plays without a gesture |
| idle pages (`SetMemoryTarget`, `Suspend`, `Resume`) | none: the target does nothing, `Suspend` reports `ErrUnsupported` | none, as on macOS | `ICoreWebView2_19`'s `put_MemoryUsageTargetLevel`, applied once the web view is made; `ICoreWebView2_3`'s `TrySuspend`, `Resume` and `get_IsSuspended`, queried for each call (`ErrUnsupported` on older runtimes). `TrySuspend` needs an invisible controller, which a window's page keeps even hidden: `Suspend` makes it invisible while the window (or a web view's host) is hidden, and `WM_SHOWWINDOW`, `Resume` or a failed suspension make it visible again, which resumes the page |
| picture in picture (`PageOptions.PictureInPicture`) | private `-[WKPreferences _setAllowsPictureInPictureMediaPlayback:]`; `-[WKWebView _canTogglePictureInPicture]`, `_togglePictureInPicture` and `_isPictureInPictureActive`, looked up with `respondsToSelector:`; a main-frame navigation leaving with a video out turns `_setUsesPageCache:` off until one leaves without, as WebKit restores such a page believing its video still out | none: `TogglePictureInPicture` does nothing, `IsPictureInPictureActive` is false | Chromium's, on whatever the option; `TogglePictureInPicture` runs `requestPictureInPicture()` (or `exitPictureInPicture()`) through the DevTools protocol's `Runtime.evaluate` with `userGesture`, `IsPictureInPictureActive` evaluates `document.pictureInPictureElement` |
| a page's session state (`SessionState`) | `WKWebView`'s `interactionState` (macOS 12+, looked up with `respondsToSelector:`), NSData of WebKit's `_sessionStateData`; restored when the back/forward list then has a current item; WebKit puts a page that scrolled before its window first showed on screen back at the top as the window does, so a page restored before then gets a script in the default client world, as it loads, that puts it back at the private `_scrollPosition` of the current item when it next scrolls to the top before any input | `webkit_web_view_get_session_state` / `_session_state_serialize`, `_session_state_new` / `restore_session_state`, then `go_to_back_forward_list_item` of the current item (2.12+, bound on first use) | none: the core keeps the URL alone and loads it |
| ClearBrowsingData, `Session.ClearData` | the session's `WKWebsiteDataStore`, `allWebsiteDataTypes` or the `WKWebsiteDataType`s of the kinds the system's WebKit exports | the session's web context's website data manager, `WEBKIT_WEBSITE_DATA_ALL` or the kinds' types | the WebView2 profile's `ClearBrowsingDataAll`, or `ClearBrowsingData` of the kinds' `COREWEBVIEW2_BROWSING_DATA_KINDS` (`ICoreWebView2Profile2`, through the web view cookie calls use) |
| sessions (`PageOptions.Session`) | a `WKWebsiteDataStore` set on each web view's configuration: `dataStoreForIdentifier:` of a UUID made of the name (macOS 14+; before, `nonPersistentDataStore` kept until the app quits), `nonPersistentDataStore` for an ephemeral one, released when its last page closes; `window.open` hands the opener's configuration over | a `WebKitWebContext` per session, made with `webkit_web_context_new_with_website_data_manager` of a manager with base data and cache directories in `Sessions/<UUID>` of the user data and cache directories, or `webkit_website_data_manager_new_ephemeral`; web views made with `g_object_new` and `web-context`, which keeps a reference to it; custom schemes, languages and downloads set up on each context; unreferenced when an ephemeral one's last page closes | a WebView2 profile per session (`ICoreWebView2Environment10`'s controller options: `put_ProfileName` `mygo-<UUID>`, or `mygo-private-<n>` with `put_IsInPrivateModeEnabled` for an ephemeral one, a new name for each of its stores); windows, web views in native UI and the cookie calls' hidden web views made with those options |
| HTTP sign-in (`SetAuthHandler`) | `webView:didReceiveAuthenticationChallenge:completionHandler:`, `NSURLCredential` for the session; none: no prompt, the 401 page; empty answer: `RejectProtectionSpace` | `WebKitWebView::authenticate`, `webkit_credential_new` for the session; none: WebKitGTK's dialog; empty answer: authenticates without credentials | `ICoreWebView2_10`'s `BasicAuthenticationRequested`, scheme and realm parsed from its challenge, no proxy flag; none: WebView2's dialog; empty answer: `Cancel` |
| certificate errors (`SetCertificateErrorHandler`) | the server trust challenge of every connection, checked with `SecTrustEvaluateAsyncWithError` while a handler is set, allowed with `credentialForTrust:` for that connection | `load-failed-with-tls-errors`, the main frame only; allowed with `webkit_web_context_allow_tls_certificate_for_host` (app-wide) and loaded again | `ICoreWebView2_14`'s `ServerCertificateErrorDetected`, every request, after `NavigationCompleted` failed; allowed with `ALWAYS_ALLOW` (app-wide) |
| client certificates (`SetClientCertificateHandler`) | the client certificate challenge, identities of the keychain (`SecItemCopyMatching`, `kSecClassIdentity`), which the keychain asks the user for, answered with `credentialWithIdentity:certificates:persistence:`; none: WebKit never asks; empty answer: reject | scheme `CLIENT_CERTIFICATE_REQUESTED` on `WebKitWebView::authenticate`; WebKitGTK lists no certificates, so none are offered and a handler can only cancel (`webkit_authentication_request_cancel`), which ends the load as a cancellation `OnDidFailLoad` does not report; none: WebKitGTK's certificate chooser | `ICoreWebView2_5`'s `ClientCertificateRequested`, the mutually trusted certificates; none: WebView2's dialog; empty answer: the challenge is canceled, as a user's dismissal of the dialog is; a runtime without `_5` never asks |
| a page's context menu (`OnContextMenu`) | `-[NSView willOpenMenu:withEvent:]` of `MyGoWebView`, on a menu with an item of `forwardContextMenuAction:` or a `WKMenuItemIdentifier*`: items named by their identifier, else WebKit's tag or AppKit's action, emptied and filled again in place; the target from the bridge alone, matched by the event's point; the app's items are `buildItem`'s, sent to `mygoContextItemClicked:` and the menu's window | `WebKitWebView::context-menu`: items named by their stock action, labels from their `GtkAction`, state from their `GAction`; the hit test tells all but the selection; renamed stock items are new ones of the same action; the app's items wrap a `GSimpleAction` (`webkit_context_menu_item_new_from_gaction`) | `ICoreWebView2_11`'s `ContextMenuRequested`, with the whole target (`Complete`); a changed menu is `Handled`, built by `buildMenu` and tracked after a deferral, and a WebView2 item chosen is its `SelectedCommandId`; a runtime without `_11` never asks |
| file choosers (`OnFileChooser`) | `WKUIDelegate`'s `webView:runOpenPanelWithParameters:initiatedByFrame:completionHandler:`: `SetFiles` passes `NSURL`s synchronously to the completion handler, `Cancel` passes `nil` (fires DOM `cancel`), `Default` runs `NSOpenPanel` (`jsFileInput`); linked on first use (`LinkFileChoosers`) | `WebKitWebView::run-file-chooser` (`webkit_file_chooser_request_*` bound on first use): `SetFiles` calls `select_files`, `Cancel` calls `cancel`, `Default` returns `false` for WebKitGTK's GTK chooser; `AllowsDirectories` is always `false` | DevTools `Page.setInterceptFileChooserDialog` toggled via `FileChooserPage` on the main session (main document and same-process iframes; OOPIFs are not intercepted); `DOM.describeNode` reads `webkitdirectory` and `accept`; `SetFiles` calls `DOM.setFileInputFiles`; `Default` posts MyGo's `ShowOpenDialog` off WebView2's COM stack and writes back if still on the same document; `Cancel` leaves the input untouched without firing DOM `cancel`; disabling never calls `Page.disable` |
| permissions | `WKUIDelegate` media capture (camera, microphone) | `permission-request` (camera, microphone, geolocation, notifications) | `PermissionRequested` (the same four; WebView2 asks about others) |
| user agent | `customUserAgent`; `UserAgentSuffix` is the configuration's `applicationNameForUserAgent`, which a `window.open()` window does not inherit | `WebKitSettings:user-agent`; `UserAgentSuffix` appends application details, split at the first "/" | `ICoreWebView2Settings2`'s user agent, and a suffix appended to the settings' own user agent; a runtime without `Settings2` ignores both |
| swipes and pinches (`SwipeNavigation`, `PinchZoom`) | `allowsBackForwardNavigationGestures` and `allowsMagnification` of the `WKWebView`, both off unless asked for | `WebKitSettings:enable-back-forward-navigation-gestures`; WebKitGTK has no setting for pinches, so the web view's `GtkGestureZoom`, which it keeps in its data as `wk-view-zoom-gesture` (2.38+), is given `GTK_PHASE_NONE` unless `PinchZoom`: it then sees neither a touchpad's pinch nor a touchscreen's | `ICoreWebView2Settings6`'s `IsSwipeNavigationEnabled` and `ICoreWebView2Settings5`'s `IsPinchZoomEnabled`, both on in WebView2 and put to the options' values in `setUp`, before the first navigation |
| the user's zoom (`ZoomControl`) | none in `WKWebView` | none in WebKitGTK | `ICoreWebView2Settings`'s `IsZoomControlEnabled` (Ctrl+wheel, and Ctrl+Plus and Ctrl+Minus with the browser's keys), on in WebView2 and put to the option's value in `setUp`; the controller's `ZoomFactorChanged` keeps `zoom` (on ARM64 the CSS zoom over the controller's, `userZoom`) and calls `WindowHandler.ZoomChanged` when it is not `SetZoom`'s |
| the browser's keys (reload, print, find, zoom) | none | none | WebView2's (F5, Ctrl+R, Ctrl+P, Ctrl+F, Ctrl+Plus, ...) only with the inspector (`ICoreWebView2Settings3`'s `AreBrowserAcceleratorKeysEnabled`); `AcceleratorKeyPressed` still gives the menus every key |
| a page's form history | none | none | `ICoreWebView2Settings4`'s `IsGeneralAutofillEnabled` off in `setUp`, before the first navigation; the value is the profile's, so every web view of a session shares it; a runtime without Settings4 (before 1.0.902.49) keeps WebView2's own, which is on. Password autosave stays at WebView2's default, off |
| file associations | `CFBundleDocumentTypes` for associations targeting `darwin` or with no filter; files arrive with `application:openURLs:` | desktop entry `MimeType` (`%U`), a shared-mime-info package in the .deb and .rpm for associations targeting `linux` or with no filter and defining a type (`x-`) | ProgIDs and `OpenWithProgids` written by the installer for associations targeting `windows` or with no filter |
| document windows | `representedURL` (proxy icon, Command-click folder menu) and `setDocumentEdited:` (the dot), then the traffic lights are laid out again | the core puts `*` before the title | the core puts `*` before the title |
| replacing a document's file | `-[NSFileManager replaceItemAtURL:withItemAtURL:…]` (permissions, dates, extended attributes, ACLs, identity) | rename after `chmod` and `lchown` to the target's | `ReplaceFileW`, retried on sharing violations; when it stops halfway, having removed the target, the replacement is renamed into place |
| recent documents | `noteNewRecentDocumentURL:` / `clearRecentDocuments:` of the shared `NSDocumentController` (the Dock menu) | `gtk_recent_manager_add_item`, removing the items of `g_get_application_name()` | `SHAddToRecentDocs` (`SHARD_PATHW`), `IApplicationDestinations::RemoveAllDestinations`; the process keeps the AppUserModelID the shell derives from its path, which the installer's shortcuts have too |
| jump list | ignored | ignored | `ICustomDestinationList`, committed whole from what `App.JumpList` keeps: the Recent category, `AddUserTasks` with an `IShellLinkW` per task (`PKEY_Title`, description, working directory, arguments quoted with `syscall.EscapeArg`), `CommitList` |
| share sheet (`Window.Share`, through `platform.Sharer`, which only it asserts) | `NSSharingServicePicker` of NSStrings and NSURLs, shown from the anchor in the content view | none: `ErrUnsupported` | `IDataTransferManagerInterop` of the window: `ShowShareUIForWindow`, with an agile `DataRequested` delegate that fills the `DataPackage` (title, `SetText`, `SetWebLink`, `SetStorageItemsReadOnly` of an `IIterable<IStorageItem>` MyGo implements, of StorageFiles and StorageFolders made on an MTA thread first) |
| Dock menu | `applicationDockMenu:` | ignored | ignored |
| PrintToPDF | `printOperationWithPrintInfo:` save job (`NSJobSavingURL`), fit to width; the core rewrites the radicals the text names to the ideographs the fonts draw (`pdf_text.go`) | `WebKitPrintOperation` to GTK's "Print to File" | DevTools `Page.printToPDF` |
| power events | NSWorkspace sleep/wake, `com.apple.screenIsLocked` distributed notifications | logind `PrepareForSleep` (system bus), screen saver `ActiveChanged` (GNOME, freedesktop) | `WM_POWERBROADCAST`, `WM_WTSSESSION_CHANGE` |
| Now Playing and media keys | `MPNowPlayingInfoCenter` (its `nowPlayingInfo` and `playbackState`; artwork as an `MPMediaItemArtwork` decoding the bytes it holds when asked) and the targets of `MPRemoteCommandCenter`'s commands, enabled as the info offers them; MediaPlayer.framework loads with the first `Set` | an MPRIS player (`org.mpris.MediaPlayer2` and `.Player` at `/org/mpris/MediaPlayer2`, exported with `g_dbus_connection_register_object`), whose bus name `org.mpris.MediaPlayer2.<app>.instance<pid>` is owned only while it shows something; `PropertiesChanged` on each change, `Seeked` when the position jumps; `xesam:artist` lists `Artists`; the artwork goes to a file in `$XDG_RUNTIME_DIR` for `mpris:artUrl`; `Raise` reaches the core as `platform.MediaRaise`, which shows and focuses the window that had the keyboard last | the `SystemMediaTransportControls` of the application window (`ISystemMediaTransportControlsInterop::GetForWindow`), with agile event handlers, a `RandomAccessStreamReference` over a memory stream for the thumbnail, and the timeline properties for position and seeking |
| KeepAwake | `NSProcessInfo` activity (shows in `pmset -g assertions`) | XDG portal `Inhibit`, else `org.freedesktop.ScreenSaver.Inhibit` | `PowerCreateRequest` |
| KeepRunning | `NSProcessInfo` activity `NSActivityUserInitiatedAllowingIdleSystemSleep`: no App Nap, idle sleep allowed (not in `pmset -g assertions`) | nothing: desktops don't slow apps out of sight | `SetProcessInformation`'s `ProcessPowerThrottling`: execution speed opted out until the last release, which puts back the policy read before (usually the system's to decide) |
| IsOnBattery, IdleTime | IOKit power sources, `CGEventSourceSecondsSinceLastEventType` | `/sys/class/power_supply`; Mutter idle monitor or `GetSessionIdleTime` | `GetSystemPowerStatus`, `GetLastInputInfo` |
| network status | `nw_path_monitor` on a queue of its own, the first `Status` waiting (up to a second) for its first path; online when the path is satisfied, metered when it is expensive or constrained | `GNetworkMonitor`, `network-available` (a default route) and `network-metered` | `GetNetworkConnectivityHint`, `NotifyNetworkConnectivityHintChange`; online from local access up (not none or hidden), metered for a fixed or variable cost, roaming, over or near the data limit |
| window position | honored | ignored by Wayland compositors | honored |
| resize borders without a title bar | the window's own | the outer 5 px of the page | invisible, outside the window; along the top of a frameless window or a hidden title bar, a child window |
| content protection | yes | ignored | yes |
| click-through (`SetIgnoreMouseEvents`) | `ignoresMouseEvents` | an empty input shape | layered, `WS_EX_TRANSPARENT` |
| input region (`SetInputRegion`) | `ignoresMouseEvents` switched as the pointer comes into the region or leaves it, from a global and a local monitor of its moves and releases, while a window has one, and a tracking area active always (`input_region.go`) | the input shape, after GTK's own, on size-allocate (`gdk_window_input_shape_combine_region`) | layered, `WS_EX_TRANSPARENT` switched as a timer at each tick of the system's clock (15.6 ms) finds the cursor in the region or out of it (`input_region.go`) |
| panels | `NSPanel` with the nonactivating style, floating, on all Spaces as a full-screen auxiliary | sticky utility window, kept above, out of the taskbar and the pager; a gtk-layer-shell overlay surface on Wayland where it can be | topmost `WS_EX_TOOLWINDOW` owned by the hidden application window, rounded |
| flyouts | borderless nonactivating `NSPanel` child window, or an `NSPopover`; placed in the visible frame | `GTK_WINDOW_POPUP` (override-redirect, placed in the work area, on X11; `xdg_popup` with `gdk_window_move_to_rect` on Wayland); focusable ones grab the seat | owned `WS_POPUP` + `WS_EX_TOOLWINDOW`, `WS_EX_NOACTIVATE` unless focusable, `CS_DROPSHADOW` for a shadow, with corners rounded by DWM on Windows 11 |
| custom scheme origin | `<scheme>://<host>` | `<scheme>://<host>` | `http://<scheme>.localhost`, or `http://<host>.<scheme>.localhost` for another host (the page's `location`) |
| `LoadHTML` documents | a reload loads the base URL (`about:blank` without one), so the core cancels it (`Navigation.Reload`) and loads the HTML again; not in the history | as macOS | as macOS, but in the history: going back to one with a base URL loads that URL |
| window.open | keeps the opener | independent window | keeps the opener: the new window's web view, set up, becomes the popup (`put_NewWindow`, under a deferral) |
| keys held (`Context.KeyDown`) | `keyDown:` and `keyUp:`; a local monitor of key ups hands the surface those let go of while Command is held, which `sendEvent:` keeps from the key window; resigning first responder or key window lets go of all | key presses and releases, and a release the input method filters (`HeldKeys.Lift`): IBus and Fcitx hand back those they leave, which `HeldKeys` keeps from the content | `WM_KEYUP` and `WM_SYSKEYUP`; a `VK_PROCESSKEY` release lets go of the key at its scancode; `WM_ENTERMENULOOP` lets go of all (`HeldKeys.LiftAll`), whose releases the menu's loop takes; `WM_KILLFOCUS` all |
| native UI surface | layer-backed NSView, frames from `CADisplayLink` (a timer at the display's rate before macOS 14), input methods through NSTextInputClient | `MyGoWidget` (a `GtkWidget` subclass) in a `GtkGraphicsOffload`, frames from its tick callback, GtkIMMulticontext | `MyGoSurface` child window, IMM32 |
| native UI data drags | NSDraggingSession, NSPasteboardItemDataProvider, NSDraggingDestination | GTK drag contexts, MIME selections, text/uri-list | OLE IDataObject, IDropSource, IDropTarget, Shell drag images |
| concealed clipboard writes (`ClipboardOptions.Concealed`) | `org.nspasteboard.ConcealedType` on every item, `prepareForNewContentsWithOptions:` with `NSPasteboardContentsCurrentHostOnly` | the `x-kde-passwordManagerHint` target, `secret` (X11 only: GDK offers MIME types alone) | the `ExcludeClipboardContentFromMonitorProcessing` format |
| native UI accessibility | `NSAccessibilityElement` subclasses | none yet (GTK 4's `GtkAccessible` to come) | UI Automation fragments (COM objects; assembly thunks for the methods taking doubles) |
| native UI rendering | Metal, into a CAMetalLayer presenting as soon as drawn, or with the Core Animation transaction for frames that resize it or show web views | on the CPU, shown as a `GdkMemoryTexture` (its update region on GTK 4.16); a GPU renderer's DMA-BUFs as `GdkDmabufTexture`s (`platform.DMABUFPresenter`) | Direct3D 11 (WARP without a GPU), flip-model swap chain presenting dirty rectangles |
| web views in native UI | WKWebView in a clip view under the surface; `hitTest:` lets the pointer through | WebKitWebView in a clip widget in a `GtkFixed` under the surface's widget in a `GtkOverlay`; the widget's `contains` lets the pointer through | WebView2 composition controller in a DirectComposition target under the frames'; the surface sends it the mouse |
| audio output | Audio Queue on the default output | PulseAudio simple API (PipeWire too), else ALSA `default` | WASAPI shared mode, reopened when the default output changes |
| gamepads | GameController.framework, extended gamepad profile | evdev, the kernel's gamepad layout, Xbox's X and Y swapped back | XInput, four slots, Guide by `XInputGetStateEx` |
