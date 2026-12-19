import * as React from "react"

import { useT } from "@/lib/i18n"
import { cn } from "@/lib/utils"

/**
 * The sections of the page, beside them on wide screens: the one being
 * read is marked, by a bar on the page's left edge.
 */
export function PageNav({ sections }: { sections: readonly { id: string; label: string }[] }) {
  const t = useT()
  const [active, setActive] = React.useState(sections[0]?.id)

  React.useEffect(() => {
    const elements = sections.map((s) => document.getElementById(s.id)).filter((e): e is HTMLElement => e !== null)
    // A section is being read once its top passes a third of the way down
    // the screen, until the next one does.
    const visible = new Set<string>()
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) visible.add(entry.target.id)
          else visible.delete(entry.target.id)
        }
        const first = sections.find((s) => visible.has(s.id))
        if (first) setActive(first.id)
      },
      { rootMargin: "-30% 0px -65% 0px" }
    )
    elements.forEach((e) => observer.observe(e))
    return () => observer.disconnect()
  }, [sections])

  return (
    <nav aria-label={t("On this page")} className="sticky top-24">
      <ul className="flex flex-col gap-4">
        {sections.map((s) => (
          <li key={s.id}>
            <a
              href={`#${s.id}`}
              aria-current={active === s.id ? "location" : undefined}
              className={cn(
                "relative block text-sm leading-5 font-medium tracking-[-0.01em] text-muted-foreground transition-colors hover:text-foreground",
                // The bar covers the frame's left hairline, 1px past the column's padding.
                "before:absolute before:inset-y-0 before:-left-[calc(2rem+1px)] before:w-[3px] before:bg-foreground before:opacity-0 before:transition-opacity",
                "aria-[current]:text-foreground aria-[current]:before:opacity-100"
              )}
            >
              {t(s.label)}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  )
}
