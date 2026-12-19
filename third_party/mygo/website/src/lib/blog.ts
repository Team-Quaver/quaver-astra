import { createServerFn } from "@tanstack/react-start"
import { staticFunctionMiddleware } from "@tanstack/start-static-server-functions"

import { loadPost, loadPosts } from "@/lib/blog.server"
import type { TocItem } from "@/lib/docs"
import type { Language } from "@/lib/locale"

export interface PostSummary {
  slug: string
  /** The language of the post's text: English where it has no translation. */
  lang: Language
  title: string
  /** The sentence under the title, and the post's summary for search engines and feeds. */
  description: string
  /** YYYY-MM-DD. */
  date: string
  category: string
  /** A few characters set large on the post's cover, "1.0" or "β"; the category without one. */
  cover?: string
  author: { name: string; url?: string; avatar?: string }
  /** Reading time, in minutes. */
  minutes: number
}

export interface Post extends PostSummary {
  html: string
  /** The post's sections: its h2s. */
  toc: TocItem[]
  editUrl: string
}

/** "2026-12-04" as "Dec 4, 2026", or "2026年12月4日". */
export function formatDate(date: string, lang: Language) {
  return new Intl.DateTimeFormat(lang === "zh" ? "zh-Hans" : "en-US", { year: "numeric", month: "short", day: "numeric", timeZone: "UTC" }).format(
    new Date(`${date}T00:00:00Z`)
  )
}

// Server functions run while the site is prerendered; the static middleware
// saves their results as JSON files, which client-side navigation fetches.

export const getPosts = createServerFn({ method: "GET" })
  .middleware([staticFunctionMiddleware])
  .validator((data: { lang: Language }) => data)
  .handler(async ({ data }) => loadPosts(data.lang))

export const getPost = createServerFn({ method: "GET" })
  .middleware([staticFunctionMiddleware])
  .validator((data: { slug: string; lang: Language }) => data)
  .handler(async ({ data }) => (await loadPost(data.slug, data.lang)) ?? null)
