/**
 * The site's text in Simplified Chinese, by its English: a text without an
 * entry is shown in English, so the docs' pages, written in English, stay so.
 */
export const zh: Record<string, string> = {
  // Header, footer and the controls of every page.
  Docs: "文档",
  Examples: "示例",
  Benchmarks: "基准测试",
  Showcase: "作品展示",
  Blog: "博客",
  Sponsors: "赞助商",
  Releases: "发布版本",
  "MIT License": "MIT 许可证",
  "Navigation menu": "导航菜单",
  Language: "语言",
  Auto: "自动",
  Theme: "主题",
  Light: "浅色",
  Dark: "深色",
  System: "系统",
  Close: "关闭",
  Copy: "复制",
  "Copy code": "复制代码",
  "Search docs…": "搜索文档…",
  "Search docs": "搜索文档",
  "Search the docs": "搜索文档",
  "Search the docs…": "搜索文档…",
  "Find a page or a section of the docs.": "查找文档中的页面或章节。",
  "The search index could not be loaded.": "无法加载搜索索引。",
  "Loading…": "加载中…",
  "No results for “{query}”": "没有找到与“{query}”相关的结果",

  // The docs' pages, and the titles of their sections.
  Menu: "菜单",
  Documentation: "文档",
  "Native UI": "原生 UI",
  Overview: "概览",
  Introduction: "简介",
  More: "更多",
  Previous: "上一页",
  Next: "下一页",
  "Edit this page on GitHub": "在 GitHub 上编辑此页",

  // Pages that do not exist.
  "Page not found": "找不到页面",
  "This page does not exist": "页面不存在",
  "It may have moved. The docs, or their search, will have what you are looking for.":
    "页面可能换了位置。你可以浏览或搜索文档，查找所需内容。",
  "Read the docs": "阅读文档",
  Home: "首页",

  // The home page.
  "MyGo — Desktop apps in Go, with native UI or a web frontend":
    "MyGo — 用 Go 构建桌面应用，支持原生 UI 或 Web 前端",
  "Desktop apps in Go.": "用 Go 构建桌面应用。",
  "Tiny, fast, fully typed.": "小巧、快速、一应俱全",
  "A Go framework for desktop apps, with native UI or a web frontend.":
    "用 Go 构建桌面应用的框架，界面可选原生 UI 或 Web 前端。",
  "One small binary for macOS, Windows and Linux, with typed IPC, installers and signed auto-updates built in, and the same app on iOS and Android.":
    "在 macOS、Windows 和 Linux 上都只需一个小巧的可执行文件，内置类型安全的 IPC、安装包和带签名的自动更新，同一个应用还能运行在 iOS 和 Android 上。",
  "Get started": "开始使用",
  "Sponsored by": "赞助商",
  "Become a sponsor": "成为赞助商",
  Binary: "二进制文件",
  "Memory, native UI": "内存（原生 UI）",
  "Memory, webview included": "内存（含 webview）",
  "CPU at idle": "空闲时 CPU 占用",
  "The framework": "框架概览",
  "Coding agents": "编程智能体",
  "Phones and browsers": "手机与浏览器",
  FAQ: "常见问题",

  // The home page's index of features.
  "Everything a desktop app needs.": "桌面应用所需，一应俱全。",
  "Windows of native UI or web pages, the desktop's APIs, and all it takes to ship, in one Go module with no cgo.":
    "原生 UI 或网页窗口、桌面 API，以及发布所需的一切，都在一个无需 cgo 的 Go 模块中。",
  Interfaces: "界面",
  "Views in Go, drawn on the GPU, with no webview at all.":
    "用 Go 编写视图，由 GPU 绘制，完全不需要 webview。",
  "Web frontends": "Web 前端",
  "Web frontend": "Web 前端",
  "Any web stack, in the webview the OS already has.":
    "前端技术栈不限，运行在系统自带的 webview 中。",
  "Typed IPC": "类型安全的 IPC",
  "Bound services, channels and events, with a generated client.":
    "绑定服务、通道和事件，客户端自动生成。",
  Plugins: "插件",
  "SQLite, fetch, WebSockets, Liquid Glass, a terminal and more.":
    "SQLite、fetch、WebSocket、Liquid Glass、终端等。",
  "The desktop": "桌面",
  Windows: "窗口",
  "Pages or native UI, in panels, flyouts, child and modal windows.":
    "网页或原生 UI，可放在面板、浮出窗口、子窗口和模态窗口中。",
  "Menus and tray": "菜单与托盘",
  "Menu bars, context menus, the Dock's menu and tray icons.":
    "菜单栏、右键菜单、Dock 菜单和托盘图标。",
  "Desktop APIs": "桌面 API",
  "Dialogs, notifications, the clipboard, global shortcuts, power and more.":
    "对话框、通知、剪贴板、全局快捷键、电源管理等。",
  Documents: "文档",
  "Document-based apps, with autosave and recovery, on every platform.":
    "在各平台上构建基于文档的应用，支持自动保存和恢复。",
  "The toolkit": "UI 工具包",
  Layout: "布局",
  "Rows, columns, flexbox and grids, from left or right.":
    "行、列、flexbox 和网格，支持从左到右或从右到左。",
  "Text input": "文本输入",
  "Text fields and editors, with input methods and on-screen keyboards.":
    "文本框和编辑器，支持输入法和屏幕键盘。",
  Accessibility: "无障碍",
  "VoiceOver, Narrator, NVDA and Orca read and act on native UI.":
    "VoiceOver、讲述人、NVDA 和 Orca 都能朗读并操作原生 UI。",
  Testing: "测试",
  "Views run without a window, as fast as a unit test.": "视图无需窗口即可运行，和单元测试一样快。",
  Shipping: "发布",
  Distribution: "打包分发",
  "App bundles, disk images, installers, Debian and RPM packages.":
    "应用包、磁盘映像、安装程序，以及 Debian 和 RPM 软件包。",
  Updates: "更新",
  "Signed auto-updates, delta updates and an update window.":
    "带签名的自动更新、增量更新和更新窗口。",
  "GitHub Actions": "GitHub Actions",
  "Build, sign and release every platform when you push a tag.":
    "推送标签时，为各平台构建、签名并发布。",
  "Catalogs of messages, a typed function each, with plural forms.":
    "消息目录，每条消息生成一个类型化函数，支持复数形式。",

  // The home page's sections.
  "Native UI, drawn by MyGo.": "原生 UI，由 MyGo 绘制。",
  "Interfaces written in Go alone, drawn on the GPU with Metal, Direct3D or Vulkan. No HTML, no JavaScript and no webview, so windows open at once and take little memory.":
    "仅用 Go 编写界面，通过 Metal、Direct3D 或 Vulkan 在 GPU 上绘制。无需 HTML、JavaScript 或 webview，窗口即开即显，内存占用很小。",
  "Views in Go alone.": "纯 Go 编写的视图。",
  "A view runs once and follows the app's state in signals. Flexbox and grid layout, widgets, text editing, animations and screen reader support.":
    "视图只运行一次，通过 signal 跟随应用状态更新。支持 flexbox 和网格布局、控件、文本编辑、动画与屏幕阅读器。",
  "Native UI docs": "原生 UI 文档",
  "Tested without a window.": "无需窗口即可测试。",
  "Click, type and read a view in a plain go test, with what screen readers see and announce.":
    "在普通的 go test 中点击、输入并读取视图，还能检查屏幕阅读器看到和播报的内容。",
  "Testing docs": "测试文档",
  "Any web frontend, typed end to end.": "任意 Web 前端，端到端类型安全。",
  "Build pages with any web tools, in the webview the OS already has: WKWebView, WebKitGTK, WebView2. No browser bundled, and no API to write: pages call your Go.":
    "用任意 Web 工具构建页面，运行在系统自带的 webview 中：WKWebView、WebKitGTK、WebView2。无需打包浏览器，也无需编写 API：页面直接调用你的 Go 代码。",
  "Bind a Go service.": "绑定 Go 服务。",
  "Bind a value, and pages call its exported methods, with their errors and cancellation.":
    "绑定一个值，页面即可调用它的导出方法，并获得错误信息和取消能力。",
  "Bindings docs": "绑定文档",
  "A client generated from your Go.": "从 Go 代码生成的客户端。",
  "The TypeScript client has the types of your structs and the docs of your methods, and follows your Go as you change it.":
    "TypeScript 客户端包含你的结构体类型和方法文档，并随 Go 代码的修改同步更新。",
  "Frontend docs": "前端文档",
  "Stream values through channels.": "通过通道流式传输数据。",
  "A method sends values as it works, and the page reads them with for await. Typed events reach one window or all of them.":
    "方法在运行时持续发送数据，页面用 for await 读取。带类型的事件可以发给单个窗口或所有窗口。",
  "Channels docs": "通道文档",
  "Typed on the page too.": "页面端同样类型安全。",
  "Channels are async iterables, and events are typed from the Go struct they carry.":
    "通道是异步可迭代对象，事件的类型来自它所携带的 Go 结构体。",
  "Events docs": "事件文档",
  "The desktop, from Go.": "用 Go 掌控桌面。",
  "Windows, menus, tray icons, dialogs, notifications, global shortcuts, deep links and file associations, for windows of both kinds, and safe to call from any goroutine.":
    "窗口、菜单、托盘图标、对话框、通知、全局快捷键、深度链接和文件关联，两种窗口都能使用，并且可以在任意 goroutine 中安全调用。",
  "Menus as plain values.": "菜单就是普通的值。",
  "Menu bars, context menus and the Dock's, with roles for the standard items, accelerators, checkboxes and radio groups.":
    "菜单栏、右键菜单和 Dock 菜单，支持标准菜单项角色、快捷键、复选框和单选组。",
  "Menus docs": "菜单文档",
  "Tray icons.": "托盘图标。",
  "An icon in the menu bar or the notification area, with a menu and a title, tinted to match the menu bar on macOS.":
    "菜单栏或通知区域中的图标，可带菜单和标题，在 macOS 上自动着色以匹配菜单栏。",
  "Tray docs": "托盘文档",
  "Dialogs and notifications.": "对话框与通知。",
  "The system's open and save panels, message boxes with destructive buttons, and notifications that bring the app back when clicked.":
    "系统的打开和保存面板、带破坏性按钮的消息框，以及点击后能唤回应用的通知。",
  "Desktop API docs": "桌面 API 文档",
  "Ready to ship.": "随时可以发布。",
  "App bundles and disk images, Windows installers, Debian and RPM packages and PKGBUILDs, signed and notarized, with signed auto-updates.":
    "应用包和磁盘映像、Windows 安装程序、Debian 和 RPM 软件包以及 PKGBUILD，均可签名和公证，并支持带签名的自动更新。",
  "One config, every platform.": "一份配置，覆盖所有平台。",
  "Name, identifier, version, signing, notarization and updates, typed, in mygo.config.ts.":
    "名称、标识符、版本、签名、公证和更新，都在带类型的 mygo.config.ts 中配置。",
  "Distribution docs": "打包分发文档",
  "Signed auto-updates.": "带签名的自动更新。",
  "Updates signed with your key, from GitHub Releases, S3 or any server, with delta updates. Ask in your own UI, or show Sparkle's window.":
    "更新用你的密钥签名，可来自 GitHub Releases、S3 或任意服务器，并支持增量更新。可以用自己的界面提示，也可以显示 Sparkle 风格的更新窗口。",
  "Updates docs": "更新文档",
  "Pure Go, no cgo.": "纯 Go，无 cgo。",
  "Build for every desktop from any machine, or let a GitHub Actions workflow build, sign and release them when you push a tag.":
    "在任意机器上为各桌面平台构建，或在推送标签时让 GitHub Actions 工作流完成构建、签名和发布。",
  "GitHub Actions docs": "GitHub Actions 文档",
  "Phones and browsers too.": "手机和浏览器也能运行。",
  "The same app runs on iPhones, iPads and Android, with its Go code, its bound services and its events unchanged, and its native UI runs in browsers.":
    "同一个应用可以运行在 iPhone、iPad 和 Android 上，Go 代码、绑定服务和事件都无需改动；它的原生 UI 还能在浏览器中运行。",
  "iOS and Android.": "iOS 和 Android。",
  "Pages in the system's web view, native UI on the GPU, live reload on a simulator, an emulator or a device, and builds for the App Store and Google Play.":
    "页面运行在系统的 web view 中，原生 UI 由 GPU 绘制；可在模拟器或真机上实时重载，并构建用于 App Store 和 Google Play 的安装包。",
  "Phones docs": "手机文档",
  "Native UI in the browser.": "浏览器中的原生 UI。",
  "Compiled to WebAssembly and drawn with WebGL 2 by the same renderer, with nothing changed in the app.":
    "编译为 WebAssembly，由同一个渲染器通过 WebGL 2 绘制，应用无需任何改动。",
  "Browsers docs": "浏览器文档",
  "Built for coding agents.": "为编程智能体而设计。",
  "New projects come with skills that teach agents MyGo's practices, and agents can drive the running app to see what they changed.":
    "新项目自带技能，让智能体了解 MyGo 的最佳实践；智能体还能操作运行中的应用，查看自己改动的效果。",
  "Skills in every project.": "每个项目都带有技能。",
  "mygo init adds one skill that loads them from the CLI the app pins, with mygo skills, so they follow your upgrades.":
    "mygo init 会添加一个技能，用 mygo skills 从应用固定版本的 CLI 加载它们，所以它们随升级更新。",
  "CLI docs": "CLI 文档",
  "Agents drive the app.": "智能体操作应用。",
  "mygo-automation reads a window's elements and acts on them in short commands, printing what changed.":
    "mygo-automation 用简短的命令读取并操作窗口中的元素，并打印发生的变化。",
  "Automation docs": "自动化文档",

  // The home page's questions, and its end.
  "Questions and answers.": "常见问题。",
  "Do I need to know JavaScript?": "我需要会 JavaScript 吗？",
  "No. Windows of native UI are written in Go alone, and an app of native UI alone needs only Go to build. A web frontend is there when you want one, built with any web tools.":
    "不需要。原生 UI 窗口完全用 Go 编写，纯原生 UI 应用只需 Go 即可构建。需要时也可以使用 Web 前端，用任意 Web 工具构建。",
  "Does MyGo use cgo?": "MyGo 使用 cgo 吗？",
  "Not on desktops or in browsers: MyGo calls the system's libraries without cgo, so every desktop builds from any machine. iOS and Android link with Xcode's and the NDK's clang, as Go needs for them.":
    "桌面和浏览器上不使用：MyGo 不借助 cgo 调用系统库，因此在任意机器上都能构建各桌面平台的应用。iOS 和 Android 按 Go 的要求，分别用 Xcode 和 NDK 的 clang 链接。",
  "Which Go version does MyGo need?": "MyGo 需要哪个 Go 版本？",
  "Go 1.27.3 or later. A project with a web frontend also uses Bun to run its tools; no app needs it to run.":
    "Go 1.27.3 或更高版本。带 Web 前端的项目还会用 Bun 运行工具，但应用运行时并不需要它。",
  "Which platforms does it run on?": "支持哪些平台？",
  "macOS, Windows and Linux, with web pages in the webview each has or native UI on the GPU. The same app runs on iOS and Android, and its native UI in browsers.":
    "macOS、Windows 和 Linux：网页运行在各平台自带的 webview 中，原生 UI 由 GPU 绘制。同一个应用还能运行在 iOS 和 Android 上，原生 UI 也能在浏览器中运行。",
  "How small is an app?": "应用有多小？",
  "A hello world is about 7 MB on macOS. With native UI it takes about 44 MB of memory, or 62 MB with a webview's processes. An app pays only for the features it uses.":
    "在 macOS 上，hello world 约 7 MB。使用原生 UI 时内存约 44 MB，算上 webview 的进程约 62 MB。应用只为用到的功能付出体积。",
  "Can one app have both web pages and native UI?": "一个应用能同时使用网页和原生 UI 吗？",
  "Yes. Each window shows one or the other, and native UI can show web pages inside it, under the menus and dialogs it shows over them.":
    "可以。每个窗口显示其中一种，原生 UI 中也可以嵌入网页，并在网页上方显示菜单和对话框。",
  "Is MyGo open source?": "MyGo 开源吗？",
  "Yes, under the MIT license.": "是的，采用 MIT 许可证。",
  "Start building with MyGo.": "开始用 MyGo 构建应用。",
  "Create a project with one command, and open its first window in minutes.":
    "一条命令创建项目，几分钟内打开第一个窗口。",
  "Or native UI, with Go alone:": "或者只用 Go 创建原生 UI 项目：",

  // /benchmarks.
  "Benchmarks · MyGo": "基准测试 · MyGo",
  "The same apps, in five frameworks.": "同一批应用，五种框架。",
  "The same small apps written with MyGo's native UI, GPUI, nsh, zgui and Rune, each the usual way of its framework, showing the same text in windows of the same size, and measured on the same Mac.":
    "用 MyGo 的原生 UI、GPUI、nsh、zgui 和 Rune 分别编写的同一批小应用。每个应用都采用其框架的常规写法，在相同尺寸的窗口中显示相同的文本，并在同一台 Mac 上测量。",
  "The apps": "应用源码",
  "How they are measured": "测量方法",
  "The data": "数据",
  "Reading the results": "如何解读结果",
  "Shorter bars are better, but for frame rate. Each bar is the median of the runs: hover it for the lowest and the highest.":
    "帧率越高越好，其余指标都是条形越短越好。图中显示多次运行的中位数，将鼠标悬停在条形上可查看最小值和最大值。",
  "Frame rate stops at the display's refresh rate: an app below it missed frames. Time between frames is taken as each frame starts, not as it reaches the screen.":
    "帧率上限取决于显示器刷新率，低于这一上限说明应用出现了掉帧。帧间隔按相邻两帧开始绘制的时间计算，而不是实际显示到屏幕上的时间。",
  "CPU time leaves out what the GPU does: two apps taking the same CPU may not cost the same to draw.":
    "CPU 时间不包含 GPU 的工作耗时：即使两个应用的 CPU 耗时相同，实际绘制开销也可能不同。",
  "The Mac was in ordinary use during the runs. The frameworks took turns, so that this weighs on them alike.":
    "测试期间，这台 Mac 仍在正常使用。各框架交替运行，以尽量均衡日常使用带来的干扰。",
  "CPU per frame has moved by as much as a third between full runs of the same build, more than the range of one run shows: read small gaps as ties.":
    "即使使用同一个构建版本，不同轮完整测试的每帧 CPU 时间也可能相差三分之一，比单轮测试显示的波动范围更大。因此，细微差距应视为没有明显差别。",
  "MyGo, nsh and Rune measure list rows, which may differ in height, where GPUI's uniform_list and zgui's VirtualList take one fixed height for all rows.":
    "MyGo、nsh 和 Rune 的列表会测量每一行，行高可能各不相同；而 GPUI 的 uniform_list 和 zgui 的 VirtualList 则让所有行采用统一的固定行高。",
  "nsh runs in pure Rust (without QuickJS) on its native macOS AppKit/CoreText backend. MyGo, GPUI, zgui and Rune render into Metal/wgpu surfaces.":
    "nsh 以纯 Rust（不含 QuickJS）运行在其原生 macOS AppKit/CoreText 后端上；MyGo、GPUI、zgui 和 Rune 则渲染到 Metal/wgpu 表面。",
  "MyGo, GPUI, nsh and zgui draw text with system fonts; Rune bundles Inter by default. GPUI and Rune's core crates come without widgets, so their buttons are styled elements, and GPUI's list has no scroll bar.":
    "MyGo、GPUI、nsh 和 zgui 使用系统字体渲染文本，Rune 默认内置 Inter 字体。GPUI 与 Rune 的核心 crate 不自带控件，因此测试中的按钮由普通元素设置样式实现，GPUI 的列表也没有滚动条。",
  "higher is better": "越高越好",
  "{label}: {low} to {high} over {runs} runs": "{label}：{low} 至 {high}，共 {runs} 次运行",
  Measured: "测量时间",
  Machine: "测试设备",
  "{cpu}, {cpus} CPUs, {memory} GB of memory, {display}":
    "{cpu}，{cpus} 个 CPU，{memory} GB 内存，{display}",
  Frameworks: "框架",
  Compilers: "编译器",
  Runs: "测试次数",
  "{runs} of each scene, {frames} frames each, frameworks taking turns":
    "每个场景 {runs} 次，每次 {frames} 帧，各框架轮流运行",
  "Starting and resting": "启动与空闲",
  "A number and three buttons, then nothing to do: what an app costs before it does anything.":
    "界面只有一个数字和三个按钮，显示后保持空闲，用来测量应用尚未执行实际工作时的基础开销。",
  "App size": "应用体积",
  "A release build, with its symbols stripped.": "发布构建，已去除符号信息。",
  Startup: "启动时间",
  "From starting the process until its first frame is drawn and its window is on screen.":
    "从进程启动，到绘制出第一帧且窗口显示在屏幕上为止。",
  "Memory at rest": "空闲时内存占用",
  "The physical footprint of the process 5 seconds after its first frame.":
    "首帧之后 5 秒时进程的物理内存占用。",
  "CPU at rest": "空闲时 CPU 占用",
  "The share of a core the process takes over the next 5 seconds, drawing nothing.":
    "随后 5 秒内进程的 CPU 占用率，以单个核心为基准，期间不进行绘制。",
  "Scrolling a long list": "滚动长列表",
  "A log viewer: 100,000 virtualized rows of three texts each, scrolling 8 DIPs every frame.":
    "日志查看器：10 万行虚拟化列表，每行三段文本，每帧滚动 8 个 DIP。",
  "A live dashboard": "实时仪表盘",
  "600 cells, each with its own background and a number that changes every frame.":
    "600 个单元格，每个都有独立背景，显示的数字每帧更新。",
  "Resizing a document": "调整文档大小",
  "40 paragraphs, about 20,000 characters, wrapped again to a width that changes every frame.":
    "40 个段落，约 20,000 个字符，每帧都按变化的宽度重新换行。",
  "CPU per frame": "每帧 CPU 时间",
  "The time the whole process spent on the CPU, its threads and the graphics driver's, for each frame.":
    "绘制每帧时整个进程消耗的 CPU 时间，包括应用线程和图形驱动线程的耗时。",
  "Frame rate": "帧率",
  "Frames a second. It stops at the display's refresh rate.": "每秒帧数，以显示器的刷新率为上限。",
  "Slowest frames": "最慢的帧",
  "The 99th percentile of the time between frames: what the worst 1% of frames look like.":
    "帧间隔的第 99 百分位数，用于反映最慢 1% 帧的耗时。",
  "Peak memory": "峰值内存",
  "The highest physical footprint of the process, as Activity Monitor shows it.":
    "进程的最高物理内存占用，与“活动监视器”显示的一致。",

  // /showcase.
  "Showcase · MyGo": "作品展示 · MyGo",
  "Built with MyGo.": "使用 MyGo 构建的应用。",
  "Apps the community has made with MyGo, drawing native UI or showing a web frontend.":
    "社区使用 MyGo 开发的应用，既有原生 UI，也有 Web 前端。",
  "Add your app": "添加你的应用",
  "Built something with MyGo? Open a pull request that adds it to":
    "用 MyGo 做了应用？请提交一个 Pull Request，将它添加到",
  "in egoist/mygo-showcase": "（位于 egoist/mygo-showcase 仓库）",
  "The apps could not be loaded. See them in": "应用列表加载失败，可以在这里查看：",
  ", with its name, a short description, a link, and whether it draws native UI or shows a web frontend. A screenshot is optional.":
    "，并注明应用名称、简短介绍、链接，以及使用的是原生 UI 还是 Web 前端，也可以附上截图。",
  "By {author}": "作者：{author}",

  // /sponsors.
  "Sponsors · MyGo": "赞助商 · MyGo",
  "Sponsor MyGo.": "赞助 MyGo。",
  "MyGo is free and open source. Sponsors support its development, and their banner is shown in the README and on this website.":
    "MyGo 免费且开源。你的赞助将支持项目持续开发，赞助横幅会展示在 README 和本网站上。",
  "per month": "每月",
  Benefits: "权益",
  "Banner in the README": "README 中的横幅",
  "Your banner in the Sponsored by section at the top of the README.":
    "你的横幅将显示在 README 顶部的“赞助商”部分。",
  "Banner on the website": "网站上的横幅",
  "Your banner in the Sponsors section of the home page, and on this page.":
    "你的横幅将显示在首页的“赞助商”部分以及本页面。",
  "Current sponsors": "当前赞助商",
  "To sponsor MyGo at $500 per month, email": "如需每月赞助 MyGo 500 美元，请发送邮件至",

  // The descriptions of the pages, which their heads give to search engines.
  "Build desktop apps in Go. Windows draw native UI that MyGo paints on the GPU, written in Go alone with package ui, or show a web frontend in the system webview that calls Go through a TypeScript client generated from your code. Pure Go with no cgo, and a few megabytes per app.":
    "用 Go 构建桌面应用：使用 ui 包以纯 Go 编写原生 UI，由 MyGo 在 GPU 上绘制；或选择 Web 前端，在系统 webview 中运行，通过自动生成的 TypeScript 客户端调用 Go 代码。无需 cgo，每个应用仅几 MB。",
  "MyGo's native UI, GPUI, nsh, zgui and Rune on the same apps: startup, memory, scrolling a long list, a live dashboard and wrapping text, measured on the same machine.":
    "MyGo 的原生 UI、GPUI、nsh、zgui 和 Rune 运行同一批应用的对比：启动、内存、滚动长列表、实时仪表盘与文本换行，均在同一台机器上测量。",
  "Apps built with MyGo by the community, with native UI or a web frontend.":
    "社区使用 MyGo 构建的应用，包括原生 UI 应用和 Web 前端应用。",
  "Sponsor MyGo for $500 per month: your banner in the README and on the website.":
    "每月 500 美元赞助 MyGo：你的横幅将显示在 README 和网站上。",

  // The contributors page.
  Contributors: "贡献者",
  "Contributors · MyGo": "贡献者 · MyGo",
  "Who builds MyGo, and where: the repository as a galaxy of its files, each area with the people who write it, from the first commit to the last.":
    "谁在构建 MyGo，又在哪里：把仓库画成一片由文件组成的星系，每个区域都标出编写它的人，从第一次提交到最近一次。",
  "Who builds MyGo, and where.": "谁在构建 MyGo，又在哪里。",
  "Every file of the repository is a star, around the directory it is in, colored by its language or by who wrote the most of it. Pick an area to see who writes it, or a person to see where they work.":
    "仓库里的每个文件都是一颗星，环绕在它所在的目录周围，按语言或写得最多的人着色。选一个区域，看看是谁在写它；选一个人，看看他们在哪里工作。",
  "How it is made": "如何生成",
  "The history could not be loaded. See it in": "无法加载提交历史。可在此查看：",
  commits: "次提交",
  contributors: "位贡献者",
  files: "个文件",
  "lines added": "行新增",
  "lines removed": "行删除",
  days: "天",
  since: "始于",
  "days active": "天有提交",
  "files mostly theirs": "个文件主要由其编写",
  Languages: "语言",
  Owners: "作者",
  "Pick a star or an area to see who writes it.": "选择一颗星或一个区域，查看是谁在编写它。",
  "Files by language": "按语言划分的文件",
  "Files by who wrote the most of them": "按主要作者划分的文件",
  Shaders: "着色器",
  Web: "网页",
  Data: "数据",
  Images: "图片与字体",
  Other: "其他",
  Pause: "暂停",
  "Replay the history": "重播历史",
  Date: "日期",
  "Mostly by {name}": "主要由 {name} 编写",
  "{files} files · {commits} commits": "{files} 个文件 · {commits} 次提交",
  "Pick an area of the galaxy, or a person, to see who writes what.":
    "在星系中选一个区域或一个人，看看谁写了什么。",
  Areas: "区域",
  "{n} commits": "{n} 次提交",
  "Most commits": "提交最多",
  "{n}% of the commits": "占全部提交的 {n}%",
  "Who writes it": "谁在编写",
  Inside: "其中",
  "{n} files": "{n} 个文件",
  "Made of": "构成",
  "Where they work": "在哪里工作",
  Everyone: "所有人",
  "Hold {key} and scroll to zoom": "按住 {key} 并滚动以缩放",
  "Drag to move": "拖动以移动",
  "Full screen": "全屏",
  "Exit full screen": "退出全屏",
  "{n} people have committed to MyGo, the most commits first.":
    "共有 {n} 人向 MyGo 提交过代码，按提交数从多到少排列。",

  // The blog.
  "Blog · MyGo": "博客 · MyGo",
  "MyGo blog": "MyGo 博客",
  "Releases, engineering notes and news from MyGo.": "MyGo 的版本发布、工程笔记与动态。",
  Categories: "分类",
  "All posts": "全部文章",
  "Featured posts": "精选文章",
  "No posts yet.": "还没有文章。",
  "Read the post": "阅读全文",
  "{n} min": "{n} 分钟",
  Breadcrumb: "面包屑导航",
  Published: "发布于",
  Category: "分类",
  "Read time": "阅读时间",
  Author: "作者",
  "Written by": "作者",
  "On this page": "本页内容",
  "Share this post": "分享这篇文章",
  "Share on X": "分享到 X",
  "Share on Hacker News": "分享到 Hacker News",
  "Copy link": "复制链接",
  "Edit this post on GitHub": "在 GitHub 上编辑这篇文章",
  "This post has not been translated yet.": "这篇文章还没有中文翻译。",
  Engineering: "工程",
  News: "动态",

  // 1.0 blog post visualizations.
  "When n changes": "当 n 变化时",
  "Increment n ({count})": "增加 n（{count}）",
  "0.11 · Immediate": "0.11 · 立即模式",
  "6 / 6 nodes rebuild": "6 / 6 个节点全部重建",
  "1.0 · Signals": "1.0 · 信号",
  "2 properties update": "仅更新 2 个属性",
  "· Apple M5, median of 6 runs": "· Apple M5，6 次运行中位数",
  Relative: "相对比例",
  "Log scale": "对数刻度",
  "50 KB Markdown reply at rest": "50 KB Markdown 回复，空闲",
  "1,000 labels, none changed": "1,000 个标签，均未变化",
  "Column of 1,000 rows moving": "1,000 行列容器移动",
  "100,000-line code editor, scrolling": "10 万行代码编辑器，滚动",
  "List of 100,000 rows scrolling": "10 万行列表，滚动",
  "Diff viewer, scrolling": "差异视图，滚动",
  "Dashboard updating live": "实时更新的仪表盘",
  "1,000 labels, one changed": "1,000 个标签，1 个变化",
  "50 KB Markdown reply streaming": "50 KB Markdown 回复，流式输入",
  "100,000-line code editor, typing": "10 万行代码编辑器，输入",
  "Rich text editor, typing": "富文本编辑器，输入",
  "300 labels, all changing": "300 个标签，全部变化",
  "Chart of 15,000 points streaming": "15,000 点图表，流式更新",
  "Rich text editor, scrolling": "富文本编辑器，滚动",
  "Retained Go heap": "常驻 Go 堆内存",
  "37× smaller": "缩小 37 倍",
  "2.7% of previous heap": "仅为旧版本的 2.7%",
  "Areas drawn to exact scale · 1,000 labels": "面积按实际比例绘制 · 1,000 个标签",
  "First frame": "首帧耗时",
  Allocations: "首帧内存分配",
  "Release binary": "发布版二进制文件",
  "1,000 labels": "1,000 个标签",
  "Counter · macOS": "计数器 · macOS",
  "2.2× faster": "快 2.2 倍",
  "5.7× less": "减少 5.7 倍",
  "Live dashboard": "实时仪表盘",
  "100k-row list": "10 万行列表",
  "Startup & rest": "启动与空闲",
  "600 cells updating every frame · lower is better": "600 个单元格每帧更新 · 越低越好",
  "20,000 characters wrapping every frame · lower is better":
    "20,000 个字符每帧重新换行 · 越低越好",
  "100,000 virtualized rows scrolling · lower is better": "100,000 行虚拟化列表滚动 · 越低越好",
  "Counter app at launch and after 5 seconds idle · lower is better":
    "计数器应用启动时与空闲 5 秒后 · 越低越好",
  "Binary size": "二进制体积",
  "16.67 ms (60 Hz)": "16.67 ms（60 Hz）",
  "{cpu} · median of {runs} runs": "{cpu} · {runs} 次运行中位数",
  "Full benchmarks →": "完整基准测试 →",
  "Native UI counter at rest": "原生 UI 计数器空闲内存",
  "Gallery at rest": "控件展廊空闲内存",
  "Web page, with WebKit": "网页内存（含 WebKit 进程）",
  "Opening a native UI window": "打开原生 UI 窗口",
  "5.7× faster": "快 5.7 倍",
  "16.67 ms (1 frame)": "16.67 ms（1 帧）",
  "CPU during 60 fps animation": "60 fps 动画时的 CPU 占用",
  "~2× lower": "降低约 2 倍",
  "GTK 4 + Vulkan: ~7%": "GTK 4 + Vulkan：约 7%",
  "Fail fetches": "模拟请求失败",
  "The server did not answer.": "服务器没有响应。",
  "Try again": "重试",
  "Loading the profile…": "正在加载资料…",
  "Updating…": "更新中…",
  Reload: "重新加载",
  "{n} canceled": "已取消 {n} 次旧请求",
  "Wrote the first program, for the Analytical Engine.": "为分析机编写了世界上第一个程序。",
  "Made the first compiler, and found the first bug.": "制作了第一个编译器，并发现了第一个 bug。",
  "Asked whether machines can think.": "提出了“机器能否思考”的问题。",
};
