import { execFile, execFileSync } from "node:child_process"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import tailwindcss from "@tailwindcss/vite"
import { tanstackStart } from "@tanstack/react-start/plugin/vite"
import viteReact from "@vitejs/plugin-react"
import { defineConfig, type UserConfig } from "vite"
import { docsDemo } from "./docs-demo.ts"
import { llmsDocs } from "./llms.ts"
import { showcase } from "./showcase.ts"
import { fetchLatestMygoVersion, readLocalMygoVersion } from "./version.ts"

const root = path.resolve(import.meta.dirname, "..")
const repo = (file: string) => new URL(`../${file}`, import.meta.url)

// The pages of the repository's docs, plugins/fetch.md at /docs/plugins/fetch,
// and a directory's README at the directory, ui/README.md at /docs/ui. /docs
// itself, like every route without parameters, is found without being
// listed.
const docs = fs
  .readdirSync(repo("docs"), { recursive: true, encoding: "utf8" })
  .filter((file) => file.endsWith(".md") && file !== "README.md")
  .map((file) => `/docs/${file.slice(0, -3).split(path.sep).join("/").replace(/\/README$/, "")}`)
  // The docs in Chinese, under /zh, have the same pages.
  .flatMap((page) => [page, `/zh${page}`])

const fallbackVersion = readLocalMygoVersion(root)
const goVersion = /^go (\S+)/m.exec(fs.readFileSync(repo("go.mod"), "utf8"))?.[1]
// TanStack Start loads vite.config.ts multiple times in the same process during a build;
// share one fetch across those loads so every environment sees the same version.
const versionCache = globalThis as { [key: symbol]: Promise<string> | undefined }
const versionCacheKey = Symbol.for("mygo.website.latestVersion")

export default defineConfig(async (): Promise<UserConfig> => {
  const version = await (versionCache[versionCacheKey] ??= fetchLatestMygoVersion({ fallback: fallbackVersion }))
  return {
    define: {
      __MYGO_VERSION__: JSON.stringify(version),
      __GO_VERSION__: JSON.stringify(goVersion),
    },
    resolve: { tsconfigPaths: true },
    plugins: [
      // /api/showcase, which the Worker serves in production, during `vite dev`.
      {
        name: "showcase",
        configureServer(server) {
          server.middlewares.use(async (req, res, next) => {
            const response = await showcase(new Request(`http://localhost${req.url}`, { method: req.method }), { waitUntil() {} })
            if (!response) return next()
            res.statusCode = response.status
            response.headers.forEach((value, name) => res.setHeader(name, value))
            res.end(Buffer.from(await response.arrayBuffer()))
          })
        },
      },
      // /api/contributors.json, the history the /contributors page draws,
      // during `vite dev`: this checkout's, as scripts/contributors.ts writes
      // it, once for each commit checked out. Production fetches the one
      // .github/workflows/contributors.yml publishes.
      {
        name: "contributors",
        configureServer(server) {
          let cached: { head: string; json: Promise<Buffer> } | null = null
          server.middlewares.use((req, res, next) => {
            if (req.url?.split("?")[0] !== "/api/contributors.json") return next()
            const head = execFileSync("git", ["rev-parse", "HEAD"], { cwd: root, encoding: "utf8" }).trim()
            if (cached?.head !== head) cached = { head, json: contributors(root) }
            cached.json.then(
              (body) => {
                res.setHeader("Content-Type", "application/json")
                res.end(body)
              },
              (err: Error) => {
                cached = null
                res.statusCode = 500
                res.end(err.message)
              }
            )
          })
        },
      },
      llmsDocs(root, version),
      docsDemo(root),
      tailwindcss(),
      tanstackStart({
        // A static site: every page is rendered to HTML at build time.
        // /docs-demo is not a page but files of docs-demo.ts, which previews
        // link to.
        prerender: { enabled: true, crawlLinks: true, filter: ({ path }) => !path.includes("#") && !path.startsWith("/docs-demo") },
        pages: [
          // The pages in Chinese are reached from /zh, the others from /.
          { path: "/zh" },
          ...docs.map((path) => ({ path })),
          { path: "/docs/search.json" },
          { path: "/zh/docs/search.json" },
          // The blog's feeds, which pages link to only from their <head>.
          { path: "/blog/rss.xml" },
          { path: "/zh/blog/rss.xml" },
          // Served by Cloudflare for any path that has no page.
          { path: "/404", prerender: { enabled: true, outputPath: "/404.html" } },
        ],
      }),
      viteReact(),
    ],
  }
})

/** The history scripts/contributors.ts writes of the repository at root. */
function contributors(root: string): Promise<Buffer> {
  const out = path.join(fs.mkdtempSync(path.join(os.tmpdir(), "mygo-contributors-")), "contributors.json")
  return new Promise((resolve, reject) => {
    execFile("bun", ["scripts/contributors.ts", "--out", out], { cwd: root }, (err, _stdout, stderr) => {
      if (err) return reject(new Error(`scripts/contributors.ts: ${stderr || err.message}`))
      resolve(fs.readFileSync(out))
      fs.rmSync(path.dirname(out), { recursive: true, force: true })
    })
  })
}
