import fs from "node:fs/promises"
import path from "node:path"
import type { Code, Root } from "mdast"
import remarkParse from "remark-parse"
import { unified } from "unified"

import type { HomeData, SnippetId } from "@/lib/home"
import { highlightCode } from "@/lib/markdown.server"

/**
 * The code of the home page's rows, highlighted. The first three come from
 * the examples at the top of the docs (a Go service, the page calling it,
 * then a window of native UI), so the two stay the same; the others are
 * excerpts of the guides.
 */
export async function loadHome(): Promise<HomeData> {
  const readme = await fs.readFile(path.resolve(process.cwd(), "../docs/README.md"), "utf8")
  const tree = unified().use(remarkParse).parse(readme) as Root
  const blocks = tree.children.filter((n): n is Code => n.type === "code")
  const [service, native] = blocks.filter((b) => b.lang === "go")
  const page = blocks.find((b) => b.lang === "ts")
  if (!service || !page || !native) throw new Error("docs/README.md: expected a go and a ts example, then a go example of native UI")

  const code: Record<SnippetId, [lang: string, code: string]> = {
    counter: ["go", native.value],
    service: ["go", service.value],
    page: ["ts", page.value],
    ...excerpts,
  }
  const entries = await Promise.all(
    Object.entries(code).map(async ([id, [lang, src]]) => [id, await highlightCode(src.replace(/^\n+/, "").trimEnd(), lang)] as const)
  )
  return { snippets: Object.fromEntries(entries) as Record<SnippetId, string> }
}

/** Go is indented with tabs: two spaces at the start of a line, here, are one. */
function go(code: string): ["go", string] {
  return ["go", code.replace(/^(?: {2})+/gm, (indent) => "\t".repeat(indent.length / 2))]
}

// From docs/ui/testing.md, docs/bindings.md, docs/menus.md, docs/native.md,
// docs/distribution.md, docs/updates.md, docs/mobile/README.md,
// docs/ui/browsers.md and docs/plugins/automation.md.
const excerpts = {
  test: go(`
func TestCounter(t *testing.T) {
  count := ui.NewSignal(0)
  tt := ui.NewTester(func() {
    ui.Column().Children(func() {
      ui.Textf("%d", count)
      ui.Button("Increment").OnClick(func() {
        count.Update(func(n int) int { return n + 1 })
      })
    })
  }, 320, 240)
  if err := tt.Click("Increment"); err != nil {
    t.Fatal(err)
  }
  if count.Peek() != 1 || !tt.HasText("1") {
    t.Errorf("count %d, texts %q", count.Peek(), tt.Texts())
  }
}`),

  channel: go(`
// Tail runs a command and sends the lines it prints.
func (Shell) Tail(ctx context.Context, command string, lines *mygo.Channel[string]) error {
  cmd := exec.CommandContext(ctx, "sh", "-c", command)
  out, err := cmd.StdoutPipe()
  if err != nil {
    return err
  }
  if err := cmd.Start(); err != nil {
    return err
  }
  scanner := bufio.NewScanner(out)
  for scanner.Scan() {
    if err := lines.Send(scanner.Text()); err != nil {
      return err // the page stopped listening
    }
  }
  return cmd.Wait()
}`),

  events: ["ts", `
import { Channel } from "mygo-runtime";
import { Shell, events } from "./mygo";

const lines = new Channel<string>();
const done = Shell.tail("ping -c 3 example.com", lines);
for await (const line of lines) output.append(line + "\\n");
await done; // rejects if Tail returned an error

// mygo.NewEvent[ExportProgress]("progress"), in Go
events.progress.on(({ done, total }) => {
  bar.value = done / total;
});`],

  menu: go(`
menu := mygo.NewMenu([]*mygo.MenuItem{
  {Role: mygo.RoleAppMenu},
  {Label: "File", Submenu: []*mygo.MenuItem{
    {Label: "New Note", Accelerator: "CmdOrCtrl+N", Click: func(item *mygo.MenuItem, win *mygo.Window) {
      newNote()
    }},
    {Label: "Export…", Accelerator: "CmdOrCtrl+E", Click: exportNotes},
    mygo.Separator(),
    {Role: mygo.RoleClose},
  }},
  {Role: mygo.RoleEditMenu},
  {Label: "View", Submenu: []*mygo.MenuItem{
    {ID: "sidebar", Label: "Show Sidebar", Type: mygo.MenuItemCheckbox, Checked: true, Click: toggleSidebar},
    {Role: mygo.RoleToggleFullScreen},
  }},
  {Role: mygo.RoleWindowMenu},
})
mygo.App.SetMenu(menu)`),

  tray: go(`
//go:embed resources/tray.png
var trayIcon []byte

mygo.App.WhenReady(func() {
  tray, err := mygo.NewTray(mygo.TrayOptions{
    Icon:           trayIcon,
    IconIsTemplate: true, // macOS tints it to match the menu bar
    ToolTip:        "Notes",
    Menu: mygo.NewMenu([]*mygo.MenuItem{
      {Label: "Open Notes", Click: func(*mygo.MenuItem, *mygo.Window) { openMainWindow() }},
      mygo.Separator(),
      {Role: mygo.RoleQuit},
    }),
  })
  if err != nil {
    log.Println("tray:", err)
    return
  }
  tray.SetTitle("3 new")
})`),

  dialogs: go(`
res, err := mygo.Dialog.Message(mygo.MessageOptions{
  Parent:             win,
  Type:               mygo.MessageWarning,
  Message:            "Delete 3 notes?",
  Detail:             "You cannot undo this.",
  Buttons:            []string{"Cancel", "Delete"},
  DestructiveButtons: []int{1},
})
if res.Button == 1 { /* Delete */ }

n := mygo.NewNotification(mygo.NotificationOptions{
  Title: "Export finished",
  Body:  "notes.json was saved to Documents.",
})
n.OnClick(func() { mainWindow().Focus() })
if err := n.Show(); err != nil {
  log.Println(err)
}`),

  config: ["ts", `
import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "My App",
  identifier: "com.example.myapp",
  version: "1.2.0",
  macos: {
    signingIdentity: "Developer ID Application: Jane Doe (TEAMID)",
    notarize: { keychainProfile: "notary" },
  },
  updates: {
    publicKey: "…the contents of mygo-update.pub…",
    github: "you/my-app",
  },
});`],

  updates: go(`
func checkForUpdates(ctx context.Context) {
  up, err := mygo.Updater.Check(ctx)
  if err != nil || up == nil {
    return // offline, or up to date
  }
  res, _ := mygo.Dialog.Message(mygo.MessageOptions{
    Message: "Version " + up.Version + " is available.",
    Detail:  up.Notes, // Markdown
    Buttons: []string{"Install and Restart", "Later"},
  })
  if res.Button != 0 {
    return
  }
  err = up.Install(ctx, func(downloaded, total int64) {
    progress.Set(float64(downloaded) / float64(total))
  })
  if err == nil {
    mygo.App.Relaunch()
  }
}

// Or Sparkle's update window, drawn in native UI:
mygo.Use(updater.Plugin)`),

  build: ["sh", `
bun run build        # mygo build, in a project with a web frontend
go tool mygo build   # in a project of native UI

mygo build -platform darwin/universal,windows/amd64,windows/arm64,linux/amd64,linux/arm64`],

  phones: ["sh", `
mygo doctor                    # what is there, and what is missing
mygo dev -platform ios         # the booted iOS simulator
mygo dev -platform android     # the device or emulator adb reaches
mygo build -platform ios       # a signed .ipa
mygo build -platform android   # an .apk and an .aab
mygo publish -platform ios     # the .ipa to App Store Connect
mygo publish -platform android # the .aab to a track of Google Play`],

  web: ["sh", `
mygo dev -web              # WebAssembly at http://localhost:5174, rebuilt as you edit
mygo build -platform web   # a static site: index.html, wasm_exec.js and the app`],

  skills: ["text", `
my-app/
├── .agents/skills/
│   └── mygo-skills/
├── .claude/skills/
│   └── mygo-skills/
├── src/
├── index.html
├── main.go
├── mygo.config.ts
└── package.json`],

  automation: ["sh", `
mygo-automation open --socket /tmp/app.sock
mygo-automation snapshot -i
# @e2 [button] "Add" key=add
# @e3 [textField] "Name" key=name
mygo-automation press @e2 --settle
# - @e1 [text] "Count: 0"
# + @e1 [text] "Count: 1"
mygo-automation fill @e3 "Ada" --settle
mygo-automation screenshot /tmp/app.png`],
} satisfies Record<string, [string, string]>
