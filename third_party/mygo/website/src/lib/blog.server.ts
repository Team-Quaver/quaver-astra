// The posts of the blog (website/blog), read and rendered on the server. The
// site is prerendered, so this runs at build time only. A post is
// `<slug>.md`, with its Chinese in `<slug>.zh.md`; a post without one is
// shown in English under /zh too.

import fs from "node:fs/promises"
import path from "node:path"
import { parse as parseYaml } from "yaml"

import type { Post, PostSummary } from "@/lib/blog"
import type { Language } from "@/lib/locale"
import { renderMarkdown } from "@/lib/markdown.server"
import { site } from "@/lib/site"

// Vite runs in website/, next to the posts and the repository's docs.
const blogDir = path.resolve(process.cwd(), "blog")
const repoDir = path.resolve(process.cwd(), "..")

interface FrontMatter {
  title: string
  description: string
  date: string
  category: string
  cover?: string
  author: { name: string; github?: string }
}

const frontMatter = /^---\n([\s\S]*?)\n---\n/

async function slugs() {
  const files = await fs.readdir(blogDir).catch(() => [] as string[])
  return files.filter((f) => f.endsWith(".md") && !f.endsWith(".zh.md")).map((f) => f.slice(0, -3))
}

/** The file of a post in a language: the translation, else the English. */
async function fileOf(slug: string, lang: Language) {
  if (!/^[a-z0-9-]+$/.test(slug)) return undefined
  const names = lang === "zh" ? [`${slug}.zh.md`, `${slug}.md`] : [`${slug}.md`]
  for (const name of names) {
    const file = path.join(blogDir, name)
    if (await fs.stat(file).then((s) => s.isFile(), () => false)) return { file, name }
  }
  return undefined
}

// Posts are rendered once per build; in development, on every request.
const cache = new Map<string, Promise<Post | undefined>>()

export function loadPost(slug: string, lang: Language = "en"): Promise<Post | undefined> {
  const key = `${lang}/${slug}`
  let post = cache.get(key)
  if (!post) {
    post = render(slug, lang)
    if (!import.meta.env.DEV) cache.set(key, post)
  }
  return post
}

async function render(slug: string, lang: Language): Promise<Post | undefined> {
  const source = await fileOf(slug, lang)
  if (!source) return undefined
  const text = await fs.readFile(source.file, "utf8")
  const m = frontMatter.exec(text)
  if (!m) throw new Error(`blog/${source.name}: no front matter`)
  const meta = parseYaml(m[1]!) as FrontMatter
  for (const field of ["title", "description", "date", "category", "author"] as const) {
    if (!meta[field]) throw new Error(`blog/${source.name}: no ${field} in its front matter`)
  }
  const body = text.slice(m[0].length)
  // Relative links to the docs (../../docs/ui/README.md) become pages of the
  // site, in the reader's language; other files of the repository, GitHub.
  const page = await renderMarkdown(body, source.file, {
    docsDir: path.join(repoDir, "docs"),
    repoDir,
    repoUrl: site.repo,
    basePath: lang === "zh" ? "/zh/docs" : "/docs",
  })
  return {
    slug,
    lang: source.name.endsWith(".zh.md") ? "zh" : "en",
    title: meta.title,
    description: meta.description,
    // YAML reads an unquoted 2026-12-04 as a Date.
    date: new Date(meta.date).toISOString().slice(0, 10),
    category: meta.category,
    cover: meta.cover === undefined ? undefined : String(meta.cover),
    author: {
      name: meta.author.name,
      url: meta.author.github ? `https://github.com/${meta.author.github}` : undefined,
      avatar: meta.author.github ? `https://github.com/${meta.author.github}.png?size=96` : undefined,
    },
    minutes: readingMinutes(body, lang),
    html: page.html,
    toc: page.toc.filter((h) => h.depth === 2),
    editUrl: `${site.repo}/edit/main/website/blog/${source.name}`,
  }
}

/** About 230 words a minute in English, 400 characters in Chinese; code counts as prose. */
function readingMinutes(markdown: string, lang: Language) {
  const text = markdown.replace(/<!--[\s\S]*?-->/g, "")
  const units = lang === "zh" ? (text.match(/[一-鿿]/g)?.length ?? 0) / 400 + countWords(text.replace(/[一-鿿]/g, " ")) / 230 : countWords(text) / 230
  return Math.max(1, Math.round(units))
}

const countWords = (text: string) => text.split(/\s+/).filter(Boolean).length

/** Every post, newest first, without their bodies. */
export async function loadPosts(lang: Language = "en"): Promise<PostSummary[]> {
  const posts = await Promise.all((await slugs()).map((slug) => loadPost(slug, lang)))
  return posts
    .filter((p): p is Post => p !== undefined)
    .map(({ html: _html, toc: _toc, editUrl: _edit, ...summary }) => summary)
    .sort((a, b) => b.date.localeCompare(a.date) || a.title.localeCompare(b.title))
}
