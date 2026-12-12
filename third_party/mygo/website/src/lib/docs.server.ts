// The docs of the repository (../docs), and their Chinese (../docs-zh), read
// and rendered on the server. The site is prerendered, so this runs at build
// time only. A page without a Chinese translation is shown in English.

import fs from "node:fs/promises"
import path from "node:path"

import { bookOf, type Book, type Doc, type Navs, type NavItem, type NavSection, type SearchEntry } from "@/lib/docs"
import { pageFile, publishedSlugs, readmeSections } from "@/lib/docs-pages"
import type { Language } from "@/lib/locale"
import { renderMarkdown, type RenderedMarkdown } from "@/lib/markdown.server"
import { rewriteCliVersion } from "@/lib/markdown-source"
import { site } from "@/lib/site"

// Vite runs in website/, next to the repository's docs.
const repoDir = path.resolve(process.cwd(), "..")
const docsDir = path.join(repoDir, "docs")
const docsZhDir = path.join(repoDir, "docs-zh")
const blogDir = path.join(repoDir, "website", "blog")

/** The directory of a language's docs: ../docs, or ../docs-zh, whose pages are the same. */
const treeOf = (lang: Language) => {
  const dir = lang === "zh" ? docsZhDir : docsDir
  return { dir, name: path.basename(dir), basePath: lang === "zh" ? "/zh/docs" : "/docs" }
}

/**
 * The file of a page in a language. Chinese reads ../docs-zh first, then the
 * English page for a page not translated yet.
 */
async function fileOf(slug: string, lang: Language) {
  const trees = lang === "zh" ? [treeOf("zh"), treeOf("en")] : [treeOf("en")]
  const source = await pageFile(trees.map((t) => t.dir), slug)
  const tree = trees.find((t) => t.dir === source?.dir)
  return source && tree ? { ...tree, file: source.file } : undefined
}

// The pages the site publishes, once per build; in development, on every request.
const published = new Map<Language, Promise<Set<string>>>()

/** The pages the site publishes in a language: those the READMEs list, and those a published page links to. */
function publishedSlugsOf(lang: Language) {
  let slugs = published.get(lang)
  if (!slugs) {
    slugs = publishedSlugs(lang === "zh" ? [docsZhDir, docsDir] : [docsDir], blogDir)
    if (!import.meta.env.DEV) published.set(lang, slugs)
  }
  return slugs
}

const isPublished = async (slug: string, lang: Language) => (await publishedSlugsOf(lang)).has(slug)

// Pages are rendered once per build; in development, on every request.
const cache = new Map<string, Promise<RenderedMarkdown | undefined>>()

function render(slug: string, lang: Language) {
  const key = `${lang}/${slug}`
  let page = cache.get(key)
  if (!page) {
    page = fileOf(slug, lang).then((source) => {
      if (!source) return undefined
      return fs.readFile(path.join(source.dir, source.file), "utf8").then(
        // Links stay in the reader's language, even where a page falls back to English.
        (text) =>
          renderMarkdown(rewriteCliVersion(text, __MYGO_VERSION__), path.join(source.dir, source.file), {
            docsDir: source.dir,
            repoDir,
            repoUrl: site.repo,
            basePath: lang === "zh" ? "/zh/docs" : "/docs",
          }),
        () => undefined
      )
    })
    if (!import.meta.env.DEV) cache.set(key, page)
  }
  return page
}

/**
 * The sidebars: the docs', and native UI's, which has its own. Each takes the
 * lists of its README, in their order, under their headings.
 */
export async function loadNav(lang: Language = "en"): Promise<Navs> {
  const [docs, ui] = await Promise.all([
    bookNav("README.md", { title: "Overview", item: { slug: "", title: "Introduction" } }, lang),
    bookNav("ui/README.md", { title: "Native UI", item: { slug: "ui", title: "Overview" } }, lang),
  ])
  return { docs, ui }
}

async function bookNav(readmeFile: string, overview: { title: string; item: NavItem }, lang: Language): Promise<NavSection[]> {
  const tree = treeOf(lang)
  const english = treeOf("en")
  const readme = await fs
    .readFile(path.join(tree.dir, readmeFile), "utf8")
    .catch(() => fs.readFile(path.join(english.dir, readmeFile), "utf8"))
  return [{ title: overview.title, items: [overview.item] }, ...readmeSections(readme, path.dirname(readmeFile))]
}

export async function loadDoc(slug: string, lang: Language = "en"): Promise<Doc | undefined> {
  if (!(await isPublished(slug, lang))) return undefined
  const [page, nav, source] = await Promise.all([render(slug, lang), loadNav(lang), fileOf(slug, lang)])
  if (!page || !source) return undefined
  const book: Book = bookOf(slug)
  const sections = nav[book]
  const order = sections.flatMap((s) => s.items).filter((i) => i.slug !== undefined)
  const index = order.findIndex((i) => i.slug === slug)
  const item = order[index]
  const link = (i: NavItem | undefined) => (i?.slug === undefined ? undefined : { slug: i.slug, title: i.title })
  return {
    slug,
    lang,
    title: page.title,
    description: item?.description || page.lead,
    summary: item?.description,
    section: sections.find((s) => s.items.includes(item!))?.title,
    html: page.html,
    toc: page.toc,
    prev: index > 0 ? link(order[index - 1]) : undefined,
    next: index >= 0 ? link(order[index + 1]) : undefined,
    markdown: (source.basePath + (slug ? `/${slug}` : "")) + ".md",
    editUrl: `${site.repo}/edit/main/${source.name}/${source.file}`,
  }
}

/**
 * Every heading of every page of a language, with its text, for the search
 * of the site: the pages of the sidebars, in their order, then those only
 * linked to.
 */
export async function loadSearchIndex(lang: Language = "en"): Promise<SearchEntry[]> {
  const nav = await loadNav(lang)
  const slugs = new Set([...nav.docs, ...nav.ui].flatMap((s) => s.items.flatMap((i) => (i.slug === undefined ? [] : [i.slug]))))
  for (const slug of await publishedSlugsOf(lang)) slugs.add(slug)
  const entries: SearchEntry[] = []
  for (const slug of slugs) {
    const page = await render(slug, lang)
    if (!page) continue
    for (const section of page.sections) {
      entries.push({ slug, page: page.title, id: section.id, heading: section.heading, text: section.text })
    }
  }
  return entries
}
