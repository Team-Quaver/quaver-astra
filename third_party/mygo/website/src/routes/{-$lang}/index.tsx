import { Link, createFileRoute } from "@tanstack/react-router"
import { ArrowRightIcon, PlusIcon } from "lucide-react"

import { CodeWindow } from "@/components/home/code-window"
import { PageNav } from "@/components/home/page-nav"
import { InstallCommand } from "@/components/install-command"
import { SponsorBanner } from "@/components/sponsor-banner"
import { getHome, type SnippetId } from "@/lib/home"
import { useLangParams, useLanguage, useT } from "@/lib/i18n"
import { site } from "@/lib/site"
import { cn } from "@/lib/utils"
import { sponsors } from "@/sponsors"

export const Route = createFileRoute("/{-$lang}/")({
  loader: () => getHome(),
  component: Home,
})

// From the architecture guide, on macOS: a hello-world app, its memory with
// the processes WKWebView runs for it, and a small window of native UI.
const stats = [
  { value: "~7", unit: "MB", label: "Binary" },
  { value: "~44", unit: "MB", label: "Memory, native UI" },
  { value: "~62", unit: "MB", label: "Memory, webview included" },
  { value: "0", unit: "%", label: "CPU at idle" },
]

// What MyGo has, by area, each a page of the docs.
const index = [
  {
    title: "Interfaces",
    items: [
      { title: "Native UI", text: "Views in Go, drawn on the GPU, with no webview at all.", slug: "ui" },
      { title: "Web frontends", text: "Any web stack, in the webview the OS already has.", slug: "frontend" },
      { title: "Typed IPC", text: "Bound services, channels and events, with a generated client.", slug: "bindings" },
      { title: "Plugins", text: "SQLite, fetch, WebSockets, Liquid Glass, a terminal and more.", slug: "plugins" },
    ],
  },
  {
    title: "The desktop",
    items: [
      { title: "Windows", text: "Pages or native UI, in panels, flyouts, child and modal windows.", slug: "windows" },
      { title: "Menus and tray", text: "Menu bars, context menus, the Dock's menu and tray icons.", slug: "menus" },
      { title: "Desktop APIs", text: "Dialogs, notifications, the clipboard, global shortcuts, power and more.", slug: "native" },
      { title: "Documents", text: "Document-based apps, with autosave and recovery, on every platform.", slug: "documents" },
    ],
  },
  {
    title: "The toolkit",
    items: [
      { title: "Layout", text: "Rows, columns, flexbox and grids, from left or right.", slug: "ui/layout" },
      { title: "Text input", text: "Text fields and editors, with input methods and on-screen keyboards.", slug: "ui/text-input" },
      { title: "Accessibility", text: "VoiceOver, Narrator, NVDA and Orca read and act on native UI.", slug: "ui/accessibility" },
      { title: "Testing", text: "Views run without a window, as fast as a unit test.", slug: "ui/testing" },
    ],
  },
  {
    title: "Shipping",
    items: [
      { title: "Distribution", text: "App bundles, disk images, installers, Debian and RPM packages.", slug: "distribution" },
      { title: "Updates", text: "Signed auto-updates, delta updates and an update window.", slug: "updates" },
      { title: "GitHub Actions", text: "Build, sign and release every platform when you push a tag.", slug: "github-actions" },
      { title: "Languages", text: "Catalogs of messages, a typed function each, with plural forms.", slug: "i18n" },
    ],
  },
]

interface Row {
  title: string
  text: string
  docs: { label: string; slug: string; hash?: string }
  snippet: SnippetId
  file: string
  terminal?: boolean
}

interface Section {
  id: string
  /** In the page's navigation. */
  label: string
  title: string
  text: string
  rows: Row[]
}

const sections: Section[] = [
  {
    id: "native-ui",
    label: "Native UI",
    title: "Native UI, drawn by MyGo.",
    text: "Interfaces written in Go alone, drawn on the GPU with Metal, Direct3D or Vulkan. No HTML, no JavaScript and no webview, so windows open at once and take little memory.",
    rows: [
      {
        title: "Views in Go alone.",
        text: "A view runs once and follows the app's state in signals. Flexbox and grid layout, widgets, text editing, animations and screen reader support.",
        docs: { label: "Native UI docs", slug: "ui" },
        snippet: "counter",
        file: "main.go",
      },
      {
        title: "Tested without a window.",
        text: "Click, type and read a view in a plain go test, with what screen readers see and announce.",
        docs: { label: "Testing docs", slug: "ui/testing" },
        snippet: "test",
        file: "counter_test.go",
      },
    ],
  },
  {
    id: "web",
    label: "Web frontends",
    title: "Any web frontend, typed end to end.",
    text: "Build pages with any web tools, in the webview the OS already has: WKWebView, WebKitGTK, WebView2. No browser bundled, and no API to write: pages call your Go.",
    rows: [
      {
        title: "Bind a Go service.",
        text: "Bind a value, and pages call its exported methods, with their errors and cancellation.",
        docs: { label: "Bindings docs", slug: "bindings" },
        snippet: "service",
        file: "main.go",
      },
      {
        title: "A client generated from your Go.",
        text: "The TypeScript client has the types of your structs and the docs of your methods, and follows your Go as you change it.",
        docs: { label: "Frontend docs", slug: "frontend" },
        snippet: "page",
        file: "src/main.ts",
      },
      {
        title: "Stream values through channels.",
        text: "A method sends values as it works, and the page reads them with for await. Typed events reach one window or all of them.",
        docs: { label: "Channels docs", slug: "bindings", hash: "channels" },
        snippet: "channel",
        file: "shell.go",
      },
      {
        title: "Typed on the page too.",
        text: "Channels are async iterables, and events are typed from the Go struct they carry.",
        docs: { label: "Events docs", slug: "bindings", hash: "events" },
        snippet: "events",
        file: "src/shell.ts",
      },
    ],
  },
  {
    id: "desktop",
    label: "The desktop",
    title: "The desktop, from Go.",
    text: "Windows, menus, tray icons, dialogs, notifications, global shortcuts, deep links and file associations, for windows of both kinds, and safe to call from any goroutine.",
    rows: [
      {
        title: "Menus as plain values.",
        text: "Menu bars, context menus and the Dock's, with roles for the standard items, accelerators, checkboxes and radio groups.",
        docs: { label: "Menus docs", slug: "menus" },
        snippet: "menu",
        file: "menu.go",
      },
      {
        title: "Tray icons.",
        text: "An icon in the menu bar or the notification area, with a menu and a title, tinted to match the menu bar on macOS.",
        docs: { label: "Tray docs", slug: "menus", hash: "tray-icons" },
        snippet: "tray",
        file: "tray.go",
      },
      {
        title: "Dialogs and notifications.",
        text: "The system's open and save panels, message boxes with destructive buttons, and notifications that bring the app back when clicked.",
        docs: { label: "Desktop API docs", slug: "native" },
        snippet: "dialogs",
        file: "notes.go",
      },
    ],
  },
  {
    id: "ship",
    label: "Shipping",
    title: "Ready to ship.",
    text: "App bundles and disk images, Windows installers, Debian and RPM packages and PKGBUILDs, signed and notarized, with signed auto-updates.",
    rows: [
      {
        title: "One config, every platform.",
        text: "Name, identifier, version, signing, notarization and updates, typed, in mygo.config.ts.",
        docs: { label: "Distribution docs", slug: "distribution" },
        snippet: "config",
        file: "mygo.config.ts",
      },
      {
        title: "Signed auto-updates.",
        text: "Updates signed with your key, from GitHub Releases, S3 or any server, with delta updates. Ask in your own UI, or show Sparkle's window.",
        docs: { label: "Updates docs", slug: "updates" },
        snippet: "updates",
        file: "updates.go",
      },
      {
        title: "Pure Go, no cgo.",
        text: "Build for every desktop from any machine, or let a GitHub Actions workflow build, sign and release them when you push a tag.",
        docs: { label: "GitHub Actions docs", slug: "github-actions" },
        snippet: "build",
        file: "Terminal",
        terminal: true,
      },
    ],
  },
  {
    id: "everywhere",
    label: "Phones and browsers",
    title: "Phones and browsers too.",
    text: "The same app runs on iPhones, iPads and Android, with its Go code, its bound services and its events unchanged, and its native UI runs in browsers.",
    rows: [
      {
        title: "iOS and Android.",
        text: "Pages in the system's web view, native UI on the GPU, live reload on a simulator, an emulator or a device, and builds for the App Store and Google Play.",
        docs: { label: "Phones docs", slug: "mobile" },
        snippet: "phones",
        file: "Terminal",
        terminal: true,
      },
      {
        title: "Native UI in the browser.",
        text: "Compiled to WebAssembly and drawn with WebGL 2 by the same renderer, with nothing changed in the app.",
        docs: { label: "Browsers docs", slug: "ui/browsers" },
        snippet: "web",
        file: "Terminal",
        terminal: true,
      },
    ],
  },
  {
    id: "agents",
    label: "Coding agents",
    title: "Built for coding agents.",
    text: "New projects come with skills that teach agents MyGo's practices, and agents can drive the running app to see what they changed.",
    rows: [
      {
        title: "Skills in every project.",
        text: "mygo init adds one skill that loads them from the CLI the app pins, with mygo skills, so they follow your upgrades.",
        docs: { label: "CLI docs", slug: "cli" },
        snippet: "skills",
        file: "my-app",
        terminal: true,
      },
      {
        title: "Agents drive the app.",
        text: "mygo-automation reads a window's elements and acts on them in short commands, printing what changed.",
        docs: { label: "Automation docs", slug: "plugins/automation" },
        snippet: "automation",
        file: "Terminal",
        terminal: true,
      },
    ],
  },
]

const faq = [
  {
    q: "Do I need to know JavaScript?",
    a: "No. Windows of native UI are written in Go alone, and an app of native UI alone needs only Go to build. A web frontend is there when you want one, built with any web tools.",
  },
  {
    q: "Does MyGo use cgo?",
    a: "Not on desktops or in browsers: MyGo calls the system's libraries without cgo, so every desktop builds from any machine. iOS and Android link with Xcode's and the NDK's clang, as Go needs for them.",
  },
  {
    q: "Which Go version does MyGo need?",
    a: "Go 1.27.3 or later. A project with a web frontend also uses Bun to run its tools; no app needs it to run.",
  },
  {
    q: "Which platforms does it run on?",
    a: "macOS, Windows and Linux, with web pages in the webview each has or native UI on the GPU. The same app runs on iOS and Android, and its native UI in browsers.",
  },
  {
    q: "How small is an app?",
    a: "A hello world is about 7 MB on macOS. With native UI it takes about 44 MB of memory, or 62 MB with a webview's processes. An app pays only for the features it uses.",
  },
  {
    q: "Can one app have both web pages and native UI?",
    a: "Yes. Each window shows one or the other, and native UI can show web pages inside it, under the menus and dialogs it shows over them.",
  },
  {
    q: "Is MyGo open source?",
    a: "Yes, under the MIT license.",
  },
]

const nav = [
  { id: "features", label: "The framework" },
  ...sections.map((s) => ({ id: s.id, label: s.label })),
  { id: "faq", label: "FAQ" },
]

// The page's gutter, which the navigation's bar steps over.
const gutter = "px-4 sm:px-10"

function Home() {
  const t = useT()
  const lang = useLanguage()
  const lp = useLangParams()
  const { snippets } = Route.useLoaderData()

  return (
    <main>
      <section aria-labelledby="hero-title" className={cn(gutter, "pt-20 pb-12 sm:pt-28 sm:pb-16 lg:pt-36")}>
        <a href={`${site.repo}/releases/tag/v${__MYGO_VERSION__}`} className="label inline-flex items-center gap-2 hover:text-foreground">
          <span className="size-1.5 rounded-full bg-gopher" />v{__MYGO_VERSION__} · macOS, Linux, Windows
        </a>
        <h1
          id="hero-title"
          className={cn(
            "mt-6 font-medium tracking-[-0.03em] text-pretty",
            lang === "zh" ? "text-[28px] leading-[1.3] sm:text-[36px]" : "text-[32px] leading-[1.15] sm:text-[44px]"
          )}
        >
          {t("Desktop apps in Go.")} <span className="text-muted-foreground">{t("Tiny, fast, fully typed.")}</span>
        </h1>
        <p className="mt-6 max-w-2xl text-[17px] leading-[1.55] font-medium tracking-[-0.01em] text-pretty text-muted-foreground">
          <strong className="font-medium text-foreground">{t("A Go framework for desktop apps, with native UI or a web frontend.")}</strong>{" "}
          {t("One small binary for macOS, Windows and Linux, with typed IPC, installers and signed auto-updates built in, and the same app on iOS and Android.")}
        </p>
        <div className="mt-10 flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between">
          <GetStarted />
          <InstallCommand className="max-sm:w-full" />
        </div>
      </section>

      <Stats />

      <section aria-labelledby="sponsors-title" className={cn(gutter, "flex flex-col gap-4 border-t py-8")}>
        <div className="flex flex-wrap items-center justify-between gap-4">
          <h2 id="sponsors-title" className="label">
            {t("Sponsored by")}
          </h2>
          <Link to="/{-$lang}/sponsors" params={lp} className="text-sm font-medium text-muted-foreground hover:text-foreground">
            {t("Become a sponsor")} <ArrowRightIcon className="inline size-3.5" />
          </Link>
        </div>
        <ul className="grid gap-4">
          {sponsors.map((sponsor) => (
            <li key={sponsor.url}>
              <SponsorBanner sponsor={sponsor} />
            </li>
          ))}
        </ul>
      </section>

      <div className="border-t xl:grid xl:grid-cols-[14rem_minmax(0,1fr)]">
        <div className="hidden px-8 py-20 xl:block xl:border-r">
          <PageNav sections={nav} />
        </div>

        <div className="min-w-0 [&>section]:scroll-mt-14 [&>section+section]:border-t">
          <section id="features" aria-labelledby="features-title" className={cn(gutter, "flex flex-col gap-12 pt-16 lg:pt-20")}>
            <h2 id="features-title" className="max-w-3xl text-[28px] leading-[1.2] font-medium tracking-[-0.03em] text-pretty sm:text-[32px]">
              {t("Everything a desktop app needs.")}{" "}
              <span className="text-muted-foreground">
                {t("Windows of native UI or web pages, the desktop's APIs, and all it takes to ship, in one Go module with no cgo.")}
              </span>
            </h2>
            <div className="-mx-4 divide-y border-t sm:-mx-10">
              {index.map((group) => (
                <div key={group.title} className={cn(gutter, "grid gap-6 py-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,3fr)] lg:gap-10 lg:py-10")}>
                  <h3 className="text-sm leading-6 font-medium">{t(group.title)}</h3>
                  <ul className="grid gap-x-10 gap-y-6 sm:grid-cols-2">
                    {group.items.map((item) => (
                      <li key={item.title} className="flex flex-col gap-1">
                        <Link
                          to="/{-$lang}/docs/$"
                          params={{ ...lp, _splat: item.slug }}
                          className="w-fit text-[15px] leading-6 font-medium tracking-[-0.01em] underline decoration-transparent underline-offset-4 transition-colors hover:decoration-gopher"
                        >
                          {t(item.title)}
                        </Link>
                        <p className="text-sm leading-5 text-pretty text-muted-foreground">{t(item.text)}</p>
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          </section>

          {sections.map((section) => (
            <section key={section.id} id={section.id} aria-labelledby={`${section.id}-title`} className={cn(gutter, "flex flex-col gap-12 py-16 lg:py-20")}>
              <SectionHeading id={`${section.id}-title`} title={t(section.title)} text={t(section.text)} />
              <hr className="-mx-4 sm:-mx-10" />
              <ul className="flex flex-col gap-12 lg:gap-16">
                {section.rows.map((row) => (
                  <li key={row.title} className="grid min-w-0 gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)] lg:gap-12">
                    <div className="flex flex-col gap-2">
                      <h3 className="text-lg leading-[1.4] font-medium tracking-[-0.02em] text-pretty">{t(row.title)}</h3>
                      <p className="max-w-sm text-[15px] leading-[1.55] text-pretty text-muted-foreground">{t(row.text)}</p>
                      <Link
                        to="/{-$lang}/docs/$"
                        params={{ ...lp, _splat: row.docs.slug }}
                        hash={row.docs.hash}
                        className="group mt-2 inline-flex w-fit items-center gap-1 text-sm font-medium text-gopher-ink hover:text-foreground"
                      >
                        {t(row.docs.label)}
                        <ArrowRightIcon className="size-3.5 transition-transform group-hover:translate-x-0.5" />
                      </Link>
                    </div>
                    <CodeWindow file={row.file} html={snippets[row.snippet]} terminal={row.terminal} />
                  </li>
                ))}
              </ul>
            </section>
          ))}

          <section id="faq" aria-labelledby="faq-title" className={cn(gutter, "flex flex-col gap-8 py-16 lg:py-20")}>
            <h2 id="faq-title" className="text-2xl leading-[1.3] font-medium tracking-[-0.02em]">
              {t("Questions and answers.")}
            </h2>
            <ul className="border-t">
              {faq.map((item) => (
                <li key={item.q} className="border-b">
                  <details className="group">
                    <summary className="flex cursor-pointer list-none items-center justify-between gap-6 py-4 text-base font-medium tracking-[-0.01em] [&::-webkit-details-marker]:hidden">
                      {t(item.q)}
                      <PlusIcon aria-hidden className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-45" />
                    </summary>
                    <p className="pb-6 text-[15px] leading-[1.55] text-pretty text-muted-foreground md:w-2/3">{t(item.a)}</p>
                  </details>
                </li>
              ))}
            </ul>
          </section>

          <section aria-labelledby="start-title" className={cn(gutter, "flex flex-col gap-10 py-16 lg:py-20 lg:pb-28")}>
            <div className="flex max-w-3xl flex-col gap-4">
              <h2 id="start-title" className="text-[28px] leading-[1.2] font-medium tracking-[-0.03em] sm:text-[32px]">
                {t("Start building with MyGo.")}
              </h2>
              <p className="max-w-xl text-[17px] leading-[1.5] tracking-[-0.01em] text-pretty text-muted-foreground">
                {t("Create a project with one command, and open its first window in minutes.")}
              </p>
            </div>
            <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center">
              <GetStarted />
              <InstallCommand className="max-sm:w-full" />
            </div>
            <p className="text-sm leading-6 text-muted-foreground">
              {t("Or native UI, with Go alone:")}{" "}
              <code className="font-mono text-[13px] break-all text-foreground">{`go run github.com/egoist/mygo/cmd/mygo@v${__MYGO_VERSION__} init -template native my-app`}</code>
            </p>
          </section>
        </div>
      </div>
    </main>
  )
}

function GetStarted() {
  const t = useT()
  const lp = useLangParams()
  return (
    <Link
      to="/{-$lang}/docs/$"
      params={{ ...lp, _splat: "getting-started" }}
      className="group inline-flex h-11 items-center justify-center gap-2 rounded-sm bg-primary px-5 text-sm font-medium tracking-[-0.01em] text-primary-foreground transition-colors hover:bg-primary/85 max-sm:w-full"
    >
      {t("Get started")}
      <ArrowRightIcon className="size-4 transition-transform group-hover:translate-x-0.5" />
    </Link>
  )
}

function SectionHeading({ id, title, text }: { id: string; title: string; text: string }) {
  return (
    <div className="flex max-w-3xl flex-col gap-2">
      <h2 id={id} className="text-2xl leading-[1.3] font-medium tracking-[-0.02em] text-pretty">
        {title}
      </h2>
      <p className="max-w-[37rem] text-[17px] leading-[1.5] tracking-[-0.01em] text-pretty text-muted-foreground">{text}</p>
    </div>
  )
}

/** What an app costs, in a row of figures under the hero. */
function Stats() {
  const t = useT()
  return (
    <dl className="grid grid-cols-2 border-t md:grid-cols-4">
      {stats.map((stat, i) => (
        <div
          key={stat.label}
          className={cn(
            "flex flex-col-reverse justify-end gap-2 px-4 py-8 sm:px-10 sm:py-10",
            i % 2 === 1 && "border-l",
            i >= 2 && "max-md:border-t",
            i === 2 && "md:border-l"
          )}
        >
          <dt className="text-sm leading-5 font-medium text-muted-foreground">{t(stat.label)}</dt>
          <dd className="text-[32px] leading-none font-medium tracking-[-0.03em] tabular-nums sm:text-[40px]">
            {stat.value}
            <span className="ml-1 text-base font-normal tracking-normal text-muted-foreground">{stat.unit}</span>
          </dd>
        </div>
      ))}
    </dl>
  )
}
