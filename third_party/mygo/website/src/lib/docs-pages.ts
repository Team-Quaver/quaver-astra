// Which pages of the docs the site publishes: those the READMEs list, in
// their sidebars, and those a published page or a post of the blog links to.
// Other Markdown of ../docs, as the RFCs in docs/rfc, stays on GitHub. The
// build (vite.config.ts), the Markdown downloads (llms.ts) and the pages
// (docs.server.ts) share this list. It runs at build time, in Node.

import fs from "node:fs/promises"
import path from "node:path"
import type { List, Root } from "mdast"
import { toString } from "mdast-util-to-string"
import remarkParse from "remark-parse"
import { unified } from "unified"
import { visit } from "unist-util-visit"

import type { NavItem, NavSection } from "./nav.ts"
import { omitRepositoryOnly, slugOf } from "./markdown-source.ts"

/** The books of the docs: their README, and the slug of its page. */
export const books = [
  { readme: "README.md", slug: "" },
  { readme: "ui/README.md", slug: "ui" },
] as const

/** The sections of a README: its lists of pages, under their headings. */
export function readmeSections(readme: string, base: string): NavSection[] {
  const parsed = unified().use(remarkParse).parse(readme) as Root
  const sections: NavSection[] = []
  let heading = ""
  for (const node of parsed.children) {
    if (node.type === "heading" && node.depth === 2) heading = toString(node)
    if (node.type !== "list" || !heading) continue
    // A list of prose, as the bullets of "The model", links no page.
    const items = navItems(node, base)
    if (items.length) sections.push({ title: heading, items })
  }
  return sections
}

function navItems(list: List, base: string): NavItem[] {
  return list.children.flatMap((item): NavItem[] => {
    const paragraph = item.children[0]
    if (paragraph?.type !== "paragraph") return []
    const [first, ...rest] = paragraph.children
    const description = sentence(rest.map((n) => toString(n)).join(""))
    if (first?.type === "link" && first.url.endsWith(".md") && !/^[a-z]+:/.test(first.url)) {
      return [{ slug: slugOf(path.join(base, first.url)), title: toString(first), description }]
    }
    // "The Go API: `go doc -all <package>`, …": the package on pkg.go.dev.
    const pkg = rest[0]?.type === "inlineCode" ? /^go doc (?:-all )?(\S+)$/.exec(rest[0].value)?.[1] : undefined
    if (first?.type === "text" && pkg) {
      return [{ href: `https://pkg.go.dev/${pkg}`, title: first.value.split(":")[0]!.replace(/^The /, "") }]
    }
    return []
  })
}

/** "`: install the tools, then …`" → "Install the tools, then …", and "：推送…" → "推送…". */
function sentence(text: string) {
  const s = text.replace(/^[\s:：]+/, "").replace(/\s+/g, " ").trim()
  return s.charAt(0).toUpperCase() + s.slice(1)
}

const isFile = (file: string) => fs.stat(file).then((s) => s.isFile(), () => false)

/** The file of a page in the first of dirs that has it: x.md, else x/README.md. */
export async function pageFile(dirs: string[], slug: string) {
  if (slug !== "" && !/^[a-z0-9-]+(\/[a-z0-9-]+)*$/.test(slug)) return undefined
  const files = slug === "" ? ["README.md"] : [`${slug}.md`, `${slug}/README.md`]
  for (const dir of dirs) {
    for (const file of files) if (await isFile(path.join(dir, file))) return { dir, file }
  }
  return undefined
}

/** The pages of the docs that the Markdown at file links to, relative to the docs at dir. */
async function linkedSlugs(file: string, dir: string) {
  const tree = unified().use(remarkParse).parse(await fs.readFile(file, "utf8")) as Root
  omitRepositoryOnly(tree)
  const slugs: string[] = []
  visit(tree, (node) => {
    if (node.type !== "link" && node.type !== "definition") return
    if (/^[a-z][a-z0-9+.-]*:|^\/\/|^#|^\//i.test(node.url)) return
    const target = decodeURIComponent(node.url.replace(/[?#].*$/, ""))
    const rel = path.relative(dir, path.resolve(path.dirname(file), target))
    if (rel.endsWith(".md") && !rel.startsWith("..") && !path.isAbsolute(rel)) slugs.push(slugOf(rel))
  })
  return slugs
}

/**
 * The slugs of the pages published from dirs, the docs of a language and
 * those it falls back to (../docs-zh, then ../docs), with the posts of the
 * blog at blogDir.
 */
export async function publishedSlugs(dirs: string[], blogDir: string): Promise<Set<string>> {
  const slugs = new Set<string>()
  const queue: string[] = []
  const add = (slug: string) => {
    if (slugs.has(slug)) return
    slugs.add(slug)
    queue.push(slug)
  }
  for (const book of books) {
    add(book.slug)
    const readme = await pageFile(dirs, book.slug)
    if (!readme) continue
    const text = await fs.readFile(path.join(readme.dir, readme.file), "utf8")
    for (const section of readmeSections(text, path.dirname(book.readme))) {
      for (const item of section.items) if (item.slug !== undefined) add(item.slug)
    }
  }
  // Posts link to the English docs, ../../docs/ui/README.md, in either language.
  const english = dirs[dirs.length - 1]!
  const posts = await fs.readdir(blogDir).catch(() => [] as string[])
  for (const post of posts.filter((f) => f.endsWith(".md"))) {
    for (const slug of await linkedSlugs(path.join(blogDir, post), english)) add(slug)
  }
  while (queue.length) {
    const source = await pageFile(dirs, queue.shift()!)
    if (!source) continue
    for (const slug of await linkedSlugs(path.join(source.dir, source.file), source.dir)) add(slug)
  }
  // A link to a page that is not there is not a page.
  for (const slug of slugs) if (!(await pageFile(dirs, slug))) slugs.delete(slug)
  return slugs
}
