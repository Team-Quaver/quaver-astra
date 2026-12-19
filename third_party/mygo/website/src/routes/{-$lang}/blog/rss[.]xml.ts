import { createFileRoute } from "@tanstack/react-router"

import { loadPosts } from "@/lib/blog.server"
import { translate } from "@/lib/i18n"
import { langOf, localePath } from "@/lib/locale"
import { site } from "@/lib/site"

// Prerendered to /blog/rss.xml and /zh/blog/rss.xml: the posts, newest first,
// each with its summary, in RSS 2.0.
export const Route = createFileRoute("/{-$lang}/blog/rss.xml")({
  server: {
    handlers: {
      GET: async ({ request }) => {
        const lang = langOf(new URL(request.url).pathname)
        const posts = await loadPosts(lang)
        const blog = site.url + localePath(lang, "/blog")
        const items = posts.map((post) => {
          const url = site.url + localePath(lang, `/blog/${post.slug}`)
          return [
            "<item>",
            `<title>${escape(post.title)}</title>`,
            `<link>${url}</link>`,
            `<guid isPermaLink="true">${url}</guid>`,
            `<description>${escape(post.description)}</description>`,
            `<category>${escape(translate(lang, post.category))}</category>`,
            `<pubDate>${new Date(`${post.date}T00:00:00Z`).toUTCString()}</pubDate>`,
            "</item>",
          ].join("")
        })
        const xml = [
          '<?xml version="1.0" encoding="UTF-8"?>',
          '<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom"><channel>',
          `<title>${escape(translate(lang, "MyGo blog"))}</title>`,
          `<link>${blog}</link>`,
          `<description>${escape(translate(lang, "Releases, engineering notes and news from MyGo."))}</description>`,
          `<language>${lang === "zh" ? "zh-Hans" : "en"}</language>`,
          `<atom:link href="${blog}/rss.xml" rel="self" type="application/rss+xml"/>`,
          ...items,
          "</channel></rss>",
        ].join("\n")
        return new Response(xml, { headers: { "Content-Type": "application/rss+xml; charset=utf-8" } })
      },
    },
  },
})

function escape(text: string) {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;")
}
