// Publish the same docs as plain Markdown, without a server in production.
import fs from "node:fs/promises"
import path from "node:path"
import type { Root } from "mdast"
import { toString } from "mdast-util-to-string"
import remarkGfm from "remark-gfm"
import remarkParse from "remark-parse"
import remarkStringify from "remark-stringify"
import { unified } from "unified"
import { visit } from "unist-util-visit"
import type { Plugin } from "vite"

import { pageFile, publishedSlugs } from "./src/lib/docs-pages.ts"
import { omitRepositoryOnly, rewriteCliVersion, rewriteHref, slugOf, type LinkOptions } from "./src/lib/markdown-source.ts"
import { site } from "./src/lib/site.ts"

/** A tree of the docs: the English pages and their Chinese, at ../docs-zh. */
const trees = (repoDir: string) => [
  { dir: path.join(repoDir, "docs"), basePath: "/docs", index: true },
  { dir: path.join(repoDir, "docs-zh"), basePath: "/zh/docs", index: false },
]

/** All downloads, keyed by their site path, for the build and dev server. */
export async function docsAssets(repoDir: string, version?: string): Promise<Map<string, string>> {
  const assets = new Map<string, string>()
  const books = { docs: [] as string[], ui: [] as string[] }
  const full: string[] = [`# ${site.name} documentation`, site.description]
  const english = path.join(repoDir, "docs")
  for (const tree of trees(repoDir)) {
    // A tree not translated yet, as in a checkout of the English docs alone.
    if (!(await fs.stat(tree.dir).catch(() => null))) continue
    // The pages the site publishes, as docs-pages.ts finds them: other
    // Markdown of the docs stays on GitHub. A page not translated is in
    // English, as on the site.
    const dirs = tree.dir === english ? [english] : [tree.dir, english]
    const pages = []
    for (const slug of await publishedSlugs(dirs, path.join(repoDir, "website", "blog"))) {
      const page = await pageFile(dirs, slug)
      if (page) pages.push(page)
    }
    await markdownAssets(repoDir, pages, tree.basePath, tree.index, assets, books, full, version)
  }
  assets.set("/llms.txt", [
    `# ${site.name}`,
    `> ${site.description}`,
    `Individual Markdown pages are listed below. All documentation is also available at ${site.url}/llms-full.txt.`,
    "## Documentation\n\n" + books.docs.join("\n"),
    "## Native UI\n\n" + books.ui.join("\n"),
  ].join("\n\n") + "\n")
  assets.set("/llms-full.txt", full.join("\n\n") + "\n")
  return assets
}

/** The Markdown of the pages of a language, each a file of a tree of docs; the English pages also make llms.txt and llms-full.txt. */
async function markdownAssets(
  repoDir: string,
  pages: { dir: string; file: string }[],
  basePath: string,
  listed: boolean,
  assets: Map<string, string>,
  books: { docs: string[]; ui: string[] },
  full: string[],
  version?: string
) {
  const processor = unified().use(remarkParse).use(remarkGfm).use(remarkStringify, { fences: true })
  // Each book's introduction comes before its pages.
  const key = (file: string) => file.replace(/(^|[\\/])README\.md$/, "$1")
  for (const { dir, file } of pages.sort((a, b) => key(a.file).localeCompare(key(b.file), "en"))) {
    const links: LinkOptions = { docsDir: dir, repoDir, repoUrl: site.repo, basePath }
    const abs = path.join(dir, file)
    const tree = processor.parse(rewriteCliVersion(await fs.readFile(abs, "utf8"), version)) as Root
    omitRepositoryOnly(tree)
    visit(tree, (node) => {
      if (node.type !== "link" && node.type !== "definition" && node.type !== "image") return
      const href = rewriteHref(node.url, abs, links, true)
      // Absolute URLs also work when the page is in llms-full.txt.
      node.url = href.startsWith("/") && !href.startsWith("//") ? new URL(href, site.url).href : href
    })
    const slug = slugOf(file)
    const pathname = basePath + (slug ? `/${slug}` : "") + ".md"
    if (assets.has(pathname)) throw new Error(`Duplicate Markdown page: ${pathname}`)
    const url = site.url + pathname
    const title = tree.children.find((node) => node.type === "heading" && node.depth === 1)
    const lead = tree.children.find((node) => node.type === "paragraph")
    const name = title ? toString(title) : slug
    const description = lead ? toString(lead).replace(/\s+/g, " ") : ""
    const source = processor.stringify(tree)
    assets.set(pathname, source)
    if (!listed) continue
    const book = slug === "ui" || slug.startsWith("ui/") ? "ui" : "docs"
    const label = name.replace(/[\[\]\\]/g, "\\$&")
    books[book].push(`- [${label}](${url})${description ? `: ${description}` : ""}`)
    full.push(`---\n\nSource: ${url}\n\n${source.trimEnd()}`)
  }
}

export function llmsDocs(repoDir: string, version?: string): Plugin {
  return {
    name: "mygo-markdown-docs",
    applyToEnvironment: (environment) => environment.name === "client",
    async generateBundle() {
      for (const [pathname, source] of await docsAssets(repoDir, version)) {
        this.emitFile({ type: "asset", fileName: pathname.slice(1), source })
      }
    },
    configureServer(server) {
      server.middlewares.use(async (req, res, next) => {
        const pathname = req.url?.split("?", 1)[0] ?? ""
        if (pathname !== "/llms.txt" && pathname !== "/llms-full.txt" && !/^(?:\/zh)?\/docs(?:\/.*)?\.md$/.test(pathname)) return next()
        try {
          const source = (await docsAssets(repoDir, version)).get(pathname)
          if (source === undefined) return next()
          res.setHeader("Content-Type", `${pathname.endsWith(".md") ? "text/markdown" : "text/plain"}; charset=utf-8`)
          res.end(source)
        } catch (error) {
          next(error)
        }
      })
    },
  }
}
