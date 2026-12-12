// The sidebar's types, in a module of no imports: docs-pages.ts, which
// llms.ts and so the repository's own typecheck reach, needs them without
// docs.ts and its "@/" paths, which only the website resolves.

/** A page of the docs (`slug`, "" for the introduction) or an external link (`href`). */
export interface NavItem {
  slug?: string
  href?: string
  title: string
  description?: string
}

export interface NavSection {
  title: string
  items: NavItem[]
}
