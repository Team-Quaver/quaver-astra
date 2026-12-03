// The repository's history, which scripts/contributors.ts writes and
// .github/workflows/contributors.yml publishes on the contributors branch,
// and what the /contributors page makes of it: the tree of the repository's
// directories, its areas, with who wrote what in each, and where each file
// and area sits in the galaxy the page draws.

// `vite dev` serves the history of the checkout at /api/contributors.json.
export const dataUrl: string = import.meta.env.DEV ? "/api/contributors.json" : "https://raw.githubusercontent.com/egoist/mygo/contributors/contributors.json"
export const dataFile = "https://github.com/egoist/mygo/blob/contributors/contributors.json"
export const scriptFile = "https://github.com/egoist/mygo/blob/main/scripts/contributors.ts"

export type Author = { name: string; login?: string; avatar?: string; bot?: boolean }

/** A commit: [time, author, subject, [path << 2 | op], [lines added], [lines removed]]. */
export type RawCommit = [number, number, string, number[], number[], number[]]

export type History = { repo: string; ref: string; authors: Author[]; paths: string[]; commits: RawCommit[] }

const opAdd = 0
const opDelete = 2

/** A kind of file, by its extension, and the color its stars shine in. */
export type Kind = { name: string; color: string; exts: string[] }

export const kinds: Kind[] = [
  { name: "Go", color: "#22d3ee", exts: [".go", ".mod", ".sum"] },
  { name: "Markdown", color: "#e2e8f0", exts: [".md", ".mdx", ".txt"] },
  { name: "TypeScript", color: "#60a5fa", exts: [".ts", ".tsx", ".mts", ".cts"] },
  { name: "JavaScript", color: "#fde047", exts: [".js", ".mjs", ".cjs", ".jsx"] },
  { name: "Swift", color: "#fb923c", exts: [".swift", ".m", ".h", ".plist", ".pbxproj", ".xcconfig"] },
  { name: "Kotlin", color: "#a78bfa", exts: [".kt", ".kts", ".gradle", ".java", ".xml"] },
  { name: "Shaders", color: "#f472b6", exts: [".kage", ".metal", ".hlsl", ".glsl", ".wgsl", ".frag", ".vert"] },
  { name: "Rust & Zig", color: "#f59e0b", exts: [".rs", ".zig", ".toml", ".zon", ".c", ".cpp", ".cc"] },
  { name: "Web", color: "#f87171", exts: [".html", ".css", ".vue", ".svelte", ".astro"] },
  { name: "Data", color: "#86efac", exts: [".json", ".yml", ".yaml", ".lock", ".csv", ".bin"] },
  { name: "Images", color: "#fda4af", exts: [".png", ".svg", ".jpg", ".jpeg", ".gif", ".ico", ".icns", ".webp", ".ttf", ".otf"] },
  { name: "Other", color: "#94a3b8", exts: [] },
]

const kindByExt = new Map(kinds.flatMap((k, i) => k.exts.map((e) => [e, i] as const)))

function kindOf(path: string): number {
  const name = path.slice(path.lastIndexOf("/") + 1)
  const dot = name.lastIndexOf(".")
  const kind = dot > 0 ? kindByExt.get(name.slice(dot).toLowerCase()) : undefined
  return kind ?? kinds.length - 1
}

/** What someone did somewhere: commits, and the lines they added and removed. */
export type Stat = { commits: number; added: number; removed: number }

const zero = (): Stat => ({ commits: 0, added: 0, removed: 0 })

/** A directory of the repository as it is now: an area of the galaxy, a node its files circle. */
export type Area = {
  path: string
  name: string
  depth: number
  parent: Area | null
  children: Area[]
  files: Star[]
  /** The files under it now, its own and its directories'. */
  count: number
  /** The commits that touched it, and its files' lines, the deleted ones' too. */
  stat: Stat
  /** The same, by author. */
  authors: Map<number, Stat>
  /** The files under it, by kind. */
  kinds: number[]
  first: number
  last: number
  /** When its first file still here was added. */
  born: number
  x: number
  y: number
  angle: number
}

/** A file of the repository as it is now: a star. */
export type Star = {
  path: string
  name: string
  kind: number
  area: Area
  /** The lines each author added and removed in it, at least one a commit. */
  authors: Map<number, number>
  /** Who wrote the most of it. */
  owner: number
  /** When it was added, the last time if it was deleted before. */
  born: number
  x: number
  y: number
}

/** An author, with what they did. */
export type Person = Author & {
  id: number
  color: string
  stat: Stat
  first: number
  last: number
  /** The days, from the first commit's, on which they committed. */
  days: Set<number>
  /** What they did in each area they touched, and in the areas around those: a commit counts once in each. */
  areas: Map<Area, Stat>
  /** The files they wrote the most of. */
  owns: number
}

export type Model = {
  repo: string
  ref: string
  root: Area
  areas: Map<string, Area>
  stars: Star[]
  /** Everyone, the most commits first. */
  people: Person[]
  byId: Person[]
  /** Commits by day, from the first commit's day (UTC). */
  days: number[]
  start: number
  end: number
  stat: Stat
}

const day = 86400

function hashHue(s: string) {
  let h = 2166136261
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619)
  return (h >>> 0) % 360
}

/** An author's color, bright on the dark of the galaxy. */
export function colorOf(a: Author) {
  return `hsl(${hashHue((a.login ?? a.name).toLowerCase())} 85% 66%)`
}

/** Their picture on GitHub, at a size. */
export function avatarOf(a: Author, size: number) {
  return a.avatar ? `${a.avatar}${a.avatar.includes("?") ? "&" : "?"}s=${size}` : undefined
}

export function buildModel(h: History): Model {
  const start = Math.floor((h.commits[0]?.[0] ?? 0) / day) * day
  const end = h.commits.at(-1)?.[0] ?? start

  // The files there are now, and when each was added.
  const alive = new Map<number, number>()
  for (const [time, , , files] of h.commits) {
    for (const code of files) {
      const p = code >> 2
      if ((code & 3) === opDelete) alive.delete(p)
      else if ((code & 3) === opAdd || !alive.has(p)) alive.set(p, time)
    }
  }

  const root: Area = newArea("", h.repo.split("/").pop() ?? "", null)
  const areas = new Map<string, Area>([["", root]])
  function areaAt(path: string): Area {
    const found = areas.get(path)
    if (found) return found
    const slash = path.lastIndexOf("/")
    const parent = areaAt(slash < 0 ? "" : path.slice(0, slash))
    const a = newArea(path, path.slice(slash + 1), parent)
    parent.children.push(a)
    areas.set(path, a)
    return a
  }
  const stars: Star[] = []
  const starOf = new Map<number, Star>()
  for (const [p, born] of alive) {
    const path = h.paths[p]!
    const slash = path.lastIndexOf("/")
    const area = areaAt(slash < 0 ? "" : path.slice(0, slash))
    const star: Star = { path, name: path.slice(slash + 1), kind: kindOf(path), area, authors: new Map(), owner: -1, born, x: 0, y: 0 }
    area.files.push(star)
    stars.push(star)
    starOf.set(p, star)
    for (let a: Area | null = area; a; a = a.parent) {
      a.count++
      a.kinds[star.kind]!++
      a.born = Math.min(a.born, born)
    }
  }

  // A path's area: its directory, or the nearest one still here.
  const areaOfPath = new Map<number, Area>()
  function areaOf(p: number): Area {
    let a = areaOfPath.get(p)
    if (a) return a
    let dir = h.paths[p]!
    do {
      const slash = dir.lastIndexOf("/")
      dir = slash < 0 ? "" : dir.slice(0, slash)
      a = areas.get(dir)
    } while (!a)
    areaOfPath.set(p, a)
    return a
  }

  const byId: Person[] = h.authors.map((a, id) => ({
    ...a,
    id,
    color: colorOf(a),
    stat: zero(),
    first: Infinity,
    last: 0,
    days: new Set(),
    areas: new Map(),
    owns: 0,
  }))
  const days: number[] = []
  const total = zero()
  for (const [time, author, , files, added, removed] of h.commits) {
    const person = byId[author]!
    person.stat.commits++
    person.first = Math.min(person.first, time)
    person.last = Math.max(person.last, time)
    const d = Math.floor((time - start) / day)
    person.days.add(d)
    days[d] = (days[d] ?? 0) + 1
    total.commits++
    const touched = new Set<Area>()
    files.forEach((code, i) => {
      const p = code >> 2
      const add = added[i] ?? 0
      const del = removed[i] ?? 0
      total.added += add
      total.removed += del
      person.stat.added += add
      person.stat.removed += del
      for (let a: Area | null = areaOf(p); a; a = a.parent) {
        touched.add(a)
        a.stat.added += add
        a.stat.removed += del
        const s = statOf(a.authors, author)
        s.added += add
        s.removed += del
        const mine = statOf(person.areas, a)
        mine.added += add
        mine.removed += del
      }
      const star = starOf.get(p)
      if (star) star.authors.set(author, (star.authors.get(author) ?? 0) + Math.max(1, add + del))
    })
    for (const a of touched) {
      a.stat.commits++
      statOf(a.authors, author).commits++
      statOf(person.areas, a).commits++
      a.first = Math.min(a.first, time)
      a.last = Math.max(a.last, time)
    }
  }
  for (let i = 0; i < days.length; i++) days[i] ??= 0

  for (const star of stars) {
    let best = -1
    let most = 0
    for (const [a, n] of star.authors) {
      if (n > most) {
        best = a
        most = n
      }
    }
    star.owner = best
    if (best >= 0) byId[best]!.owns++
  }

  const people = byId.filter((p) => p.stat.commits > 0).sort((a, b) => b.stat.commits - a.stat.commits || a.id - b.id)
  layout(root)
  return { repo: h.repo, ref: h.ref, root, areas, stars, people, byId, days, start, end, stat: total }
}

function newArea(path: string, name: string, parent: Area | null): Area {
  return {
    path,
    name,
    depth: parent ? parent.depth + 1 : 0,
    parent,
    children: [],
    files: [],
    count: 0,
    stat: zero(),
    authors: new Map(),
    kinds: kinds.map(() => 0),
    first: Infinity,
    last: 0,
    born: Infinity,
    x: 0,
    y: 0,
    angle: 0,
  }
}

function statOf<K>(m: Map<K, Stat>, id: K) {
  let s = m.get(id)
  if (!s) m.set(id, (s = zero()))
  return s
}

/** The authors of an area, the most commits first. */
export function authorsOf(area: Area): [number, Stat][] {
  return [...area.authors].sort((a, b) => b[1].commits - a[1].commits || b[1].added - a[1].added)
}

/** The areas under `parent` a person worked in, the most commits first. */
export function areasOf(person: Person, parent: Area): [Area, Stat][] {
  return parent.children
    .flatMap((a): [Area, Stat][] => {
      const s = person.areas.get(a)
      return s ? [[a, s]] : []
    })
    .sort((a, b) => b[1].commits - a[1].commits || b[1].added - a[1].added)
}

// The galaxy's geometry, in its own units.
const spacing = 4.6
const edge = 46
const golden = 2.399963229728653

function disc(n: number) {
  return n === 0 ? 0 : spacing * Math.sqrt(n)
}

/**
 * Lays the galaxy out, as the history video of examples does: each area's
 * files in a sunflower's disc around it, the oldest in the middle, and its
 * areas fanned out away from its parent, each a share of the fan by the
 * files under it, far enough out for its disc to fit its share.
 */
function layout(root: Area) {
  const place = (a: Area, angle: number, span: number) => {
    a.angle = angle
    a.files.sort((x, y) => x.born - y.born || (x.name < y.name ? -1 : 1))
    a.files.forEach((f, i) => {
      const r = spacing * Math.sqrt(i + 0.5) + 3
      f.x = a.x + Math.cos(angle + i * golden) * r
      f.y = a.y + Math.sin(angle + i * golden) * r
    })
    if (a.children.length === 0) return
    a.children.sort((x, y) => (x.name < y.name ? -1 : 1))
    const weight = (c: Area) => Math.sqrt(c.count) + 1.2
    const total = a.children.reduce((s, c) => s + weight(c), 0)
    let fan = span
    if (a.depth > 0) fan = a.children.length === 1 ? 0.3 : Math.max(0.5, Math.min(span, 2.3))
    const own = disc(a.files.length)
    let at = a.depth === 0 ? angle : angle - fan / 2
    for (const c of a.children) {
      const share = (fan * weight(c)) / total
      const mid = at + share / 2
      at += share
      const child = disc(c.files.length) + 4
      let length = edge * Math.pow(0.8, a.depth) + own * 0.8 + child * 0.8
      if (share < Math.PI) length = Math.max(length, (child / Math.sin(share / 2)) * 0.85)
      length = Math.min(length, 520)
      c.x = a.x + Math.cos(mid) * length
      c.y = a.y + Math.sin(mid) * length
      place(c, mid, share)
    }
  }
  place(root, -Math.PI / 2, 2 * Math.PI)
}

/** The areas under an area, itself first. */
export function* subtree(a: Area): Generator<Area> {
  yield a
  for (const c of a.children) yield* subtree(c)
}

export function formatNumber(n: number) {
  return n.toLocaleString("en-US")
}

/** 970123 as "970k", 1234567 as "1.2M". */
export function compact(n: number) {
  if (n >= 1e6) return `${(n / 1e6).toFixed(1).replace(/\.0$/, "")}M`
  if (n >= 1e4) return `${Math.round(n / 1e3)}k`
  return formatNumber(n)
}
