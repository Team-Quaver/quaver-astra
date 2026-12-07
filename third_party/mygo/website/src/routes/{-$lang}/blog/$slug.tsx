import { Link, createFileRoute } from "@tanstack/react-router"
import { ArrowLeftIcon, CheckIcon, LinkIcon } from "lucide-react"
import * as React from "react"

import { release10Embeds } from "@/components/blog/release-1-0"
import { useActiveHeading } from "@/components/docs/toc"
import { DocContent } from "@/components/docs/doc-content"
import { XIcon } from "@/components/icons"
import { NotFound } from "@/components/not-found"
import { formatDate, getPost, type Post } from "@/lib/blog"
import { copiedFor, copyText } from "@/lib/copy"
import { useLangParams, useLanguage, useT } from "@/lib/i18n"
import { languageOf, localePath } from "@/lib/locale"
import { site } from "@/lib/site"
import { cn } from "@/lib/utils"

export const Route = createFileRoute("/{-$lang}/blog/$slug")({
  // null for a slug without a post, which the page shows as not found, as the docs do.
  loader: ({ params }) => getPost({ data: { slug: params.slug, lang: languageOf(params.lang) } }),
  head: ({ loaderData: post }) => {
    if (!post) return {}
    const title = `${post.title} · MyGo`
    return {
      meta: [
        { title },
        { name: "description", content: post.description },
        { property: "og:type", content: "article" },
        { property: "og:title", content: title },
        { property: "og:description", content: post.description },
        { property: "article:published_time", content: post.date },
        { name: "author", content: post.author.name },
      ],
      links: [{ rel: "alternate", type: "application/rss+xml", title: "MyGo blog", href: post.lang === "zh" ? "/zh/blog/rss.xml" : "/blog/rss.xml" }],
    }
  },
  component: PostRoute,
})

function PostRoute() {
  const post = Route.useLoaderData()
  return post ? <PostPage post={post} /> : <NotFound />
}

const gutter = "px-4 sm:px-10"

function PostPage({ post }: { post: Post }) {
  const t = useT()
  const lang = useLanguage()
  const lp = useLangParams()

  return (
    <main className="flex-1">
      <header className={cn(gutter, "border-b pt-16 pb-12 sm:pt-24")}>
        <nav aria-label={t("Breadcrumb")} className="flex items-center gap-2 text-sm text-muted-foreground">
          <Link to="/{-$lang}/blog" params={lp} className="transition-colors hover:text-foreground">
            {t("Blog")}
          </Link>
          <span aria-hidden="true">/</span>
          <span className="text-foreground">{t(post.category)}</span>
        </nav>
        <h1 className={cn("mt-8 max-w-3xl font-medium tracking-[-0.035em] text-balance", lang === "zh" ? "text-[28px] leading-[1.3] sm:text-[36px]" : "text-[32px] leading-[1.15] sm:text-[42px]")}>
          {post.title}
        </h1>
        <p className="mt-5 max-w-2xl text-[17px] leading-[1.55] font-medium tracking-[-0.01em] text-pretty">{post.description}</p>
        <dl className="mt-12 flex flex-wrap gap-x-12 gap-y-5 text-sm">
          <Meta label={t("Published")}>
            <time dateTime={post.date}>{formatDate(post.date, lang)}</time>
          </Meta>
          <Meta label={t("Category")}>{t(post.category)}</Meta>
          <Meta label={t("Read time")}>{t("{n} min", { n: post.minutes })}</Meta>
          <Meta label={t("Author")}>
            {post.author.url ? (
              <a href={post.author.url} className="transition-colors hover:text-foreground">
                {post.author.name}
              </a>
            ) : (
              post.author.name
            )}
          </Meta>
        </dl>
      </header>

      <div className="lg:grid lg:grid-cols-[minmax(0,1fr)_20rem] xl:grid-cols-[minmax(0,1fr)_22rem]">
        <article className={cn(gutter, "min-w-0 pt-12 pb-20 lg:border-r")}>
          <div className="max-w-[46rem]">
            {post.lang !== lang && <p className="mb-8 rounded-md border bg-muted/50 px-4 py-3 text-sm text-muted-foreground">{t("This post has not been translated yet.")}</p>}
            <DocContent html={post.html} className="prose-blog" embeds={release10Embeds} />
            <footer className="mt-16 flex flex-wrap items-center justify-between gap-4 border-t pt-6 text-sm">
              <Link to="/{-$lang}/blog" params={lp} className="flex items-center gap-1.5 text-muted-foreground transition-colors hover:text-foreground">
                <ArrowLeftIcon className="size-3.5" /> {t("All posts")}
              </Link>
              <a href={post.editUrl} className="text-muted-foreground transition-colors hover:text-foreground">
                {t("Edit this post on GitHub")}
              </a>
            </footer>
          </div>
        </article>

        <aside className="hidden lg:block">
          <div className="sticky top-14 flex max-h-[calc(100svh-3.5rem)] flex-col overflow-y-auto text-sm">
            {post.toc.length > 0 && <OnThisPage post={post} />}
            <section className="border-b border-dashed px-8 py-6">
              <h2 className="font-medium">{t("Written by")}</h2>
              <div className="mt-4 flex items-center gap-3">
                {post.author.avatar && <img src={post.author.avatar} alt="" width={40} height={40} className="size-10 rounded-full bg-muted" />}
                <span>{post.author.name}</span>
              </div>
            </section>
            <Share post={post} />
          </div>
        </aside>
      </div>
    </main>
  )
}

function Meta({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <dt className="font-medium">{label}</dt>
      <dd className="mt-1 text-muted-foreground">{children}</dd>
    </div>
  )
}

function OnThisPage({ post }: { post: Post }) {
  const t = useT()
  const active = useActiveHeading(post.toc)
  return (
    <nav aria-label={t("On this page")} className="border-b border-dashed py-6">
      <h2 className="px-8 font-medium">{t("On this page")}</h2>
      <ul className="mt-3">
        {post.toc.map((h) => (
          <li key={h.id}>
            <a
              href={`#${h.id}`}
              data-active={active === h.id || undefined}
              className="-ml-px block border-l-2 border-transparent px-8 py-1.5 leading-5 text-muted-foreground transition-colors hover:text-foreground data-active:border-foreground data-active:text-foreground"
            >
              {h.text}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  )
}

const shareButton = "flex size-8 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"

function Share({ post }: { post: Post }) {
  const t = useT()
  const lang = useLanguage()
  const [copied, setCopied] = React.useState(false)
  const url = site.url + localePath(lang, `/blog/${post.slug}`)
  return (
    <section className="px-8 py-6">
      <h2 className="font-medium">{t("Share this post")}</h2>
      <div className="mt-3 -ml-2 flex gap-1">
        <a href={`https://x.com/intent/post?text=${encodeURIComponent(post.title)}&url=${encodeURIComponent(url)}`} aria-label={t("Share on X")} className={shareButton}>
          <XIcon className="size-3.5" />
        </a>
        <a href={`https://news.ycombinator.com/submitlink?u=${encodeURIComponent(url)}&t=${encodeURIComponent(post.title)}`} aria-label={t("Share on Hacker News")} className={shareButton}>
          <span className="font-mono text-[13px] font-semibold">Y</span>
        </a>
        <button
          type="button"
          aria-label={t("Copy link")}
          className={shareButton}
          onClick={() =>
            void copyText(url).then((ok) => {
              if (!ok) return
              setCopied(true)
              setTimeout(() => setCopied(false), copiedFor)
            })
          }
        >
          {copied ? <CheckIcon className="size-3.5 text-gopher-ink" /> : <LinkIcon className="size-3.5" />}
        </button>
      </div>
    </section>
  )
}
