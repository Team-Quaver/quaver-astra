import { createFileRoute, useNavigate } from "@tanstack/react-router"
import { ChevronRightIcon, MaximizeIcon, MinimizeIcon, PauseIcon, PlayIcon, XIcon } from "lucide-react"
import * as React from "react"

import { Galaxy, withAlpha, type Hover, type Mode } from "@/components/contributors/galaxy"
import {
  areasOf,
  authorsOf,
  avatarOf,
  buildModel,
  compact,
  dataFile,
  dataUrl,
  formatNumber,
  kinds,
  scriptFile,
  type Area,
  type History,
  type Model,
  type Person,
  type Stat,
} from "@/lib/contributors"
import { translate, useLanguage, useT } from "@/lib/i18n"
import { langOfMatches, tagOf } from "@/lib/locale"
import { cn } from "@/lib/utils"

const title = "Contributors · MyGo"
const description = "Who builds MyGo, and where: the repository as a galaxy of its files, each area with the people who write it, from the first commit to the last."
const link = "font-medium underline decoration-gopher/45 underline-offset-[5px] hover:decoration-gopher"

type Search = { area?: string; person?: string }

export const Route = createFileRoute("/{-$lang}/contributors")({
  validateSearch: (search: Record<string, unknown>): Search => ({
    area: typeof search.area === "string" && search.area ? search.area : undefined,
    person: typeof search.person === "string" && search.person ? search.person : undefined,
  }),
  head: ({ matches }) => {
    const lang = langOfMatches(matches)
    return {
      meta: [
        { title: translate(lang, title) },
        { name: "description", content: translate(lang, description) },
        { property: "og:title", content: translate(lang, title) },
        { property: "og:description", content: translate(lang, description) },
      ],
    }
  },
  component: Contributors,
})

type State = { model: Model } | { error: true } | null

function useModel(): State {
  const [state, setState] = React.useState<State>(null)
  React.useEffect(() => {
    const controller = new AbortController()
    fetch(dataUrl, { signal: controller.signal })
      .then((response) => {
        if (!response.ok) throw new Error(`${response.status}`)
        return response.json() as Promise<History>
      })
      .then((history) => setState({ model: buildModel(history) }))
      .catch(() => controller.signal.aborted || setState({ error: true }))
    return () => controller.abort()
  }, [])
  return state
}

/** A person's key in the URL: their login, else their name. */
const keyOf = (p: Person) => p.login ?? p.name

function Contributors() {
  const t = useT()
  const state = useModel()
  const model = state && "model" in state ? state.model : null
  const search = Route.useSearch()
  const navigate = useNavigate({ from: Route.fullPath })
  const area = (model && search.area !== undefined && model.areas.get(search.area)) || null
  const person = (model && search.person && model.people.find((p) => keyOf(p) === search.person)) || null
  const galaxy = React.useRef<HTMLDivElement>(null)

  const select = React.useCallback(
    (next: Search, scroll = false) => {
      navigate({ search: next, replace: true, resetScroll: false })
      if (scroll) galaxy.current?.scrollIntoView({ behavior: "smooth", block: "start" })
    },
    [navigate]
  )
  const selectArea = React.useCallback((a: Area | null, scroll?: boolean) => select(a && a.depth > 0 ? { area: a.path } : {}, scroll), [select])
  const selectPerson = React.useCallback((p: Person | null, scroll?: boolean) => select(p ? { person: keyOf(p) } : {}, scroll), [select])

  return (
    <main className="flex-1">
      <section className="border-b px-4 pt-16 pb-12 sm:px-10 md:pt-20">
        <p className="label">{t("Contributors")}</p>
        <h1 className="mt-5 text-3xl leading-[1.1] font-semibold tracking-[-0.035em] sm:text-4xl">{t("Who builds MyGo, and where.")}</h1>
        <p className="mt-5 max-w-2xl text-base leading-7 text-muted-foreground">
          {t(
            "Every file of the repository is a star, around the directory it is in, colored by its language or by who wrote the most of it. Pick an area to see who writes it, or a person to see where they work."
          )}
        </p>
        {model && <Totals model={model} />}
        <p className="mt-6 flex flex-wrap items-center gap-x-6 gap-y-2 text-sm">
          <a href={dataFile} className={link}>
            {t("The data")}
          </a>
          <a href={scriptFile} className={link}>
            {t("How it is made")}
          </a>
        </p>
      </section>

      <div ref={galaxy} className="scroll-mt-14">
        {state && "error" in state ? (
          <p className="border-b px-4 py-10 text-sm text-muted-foreground sm:px-10">
            {t("The history could not be loaded. See it in")}{" "}
            <a href={dataFile} className="font-mono text-[13px] text-foreground underline underline-offset-4">
              contributors.json
            </a>
          </p>
        ) : model ? (
          <Atlas model={model} area={area} person={person} onArea={selectArea} onPerson={selectPerson} />
        ) : (
          <div className="h-[min(78vh,760px)] min-h-[480px] animate-pulse border-b bg-[#04050c]" aria-busy />
        )}
      </div>

      {model && <Everyone model={model} selected={person} onPerson={(p) => selectPerson(p, true)} />}
    </main>
  )
}

function Totals({ model }: { model: Model }) {
  const t = useT()
  const days = model.days.length
  const items = [
    [formatNumber(model.stat.commits), t("commits")],
    [formatNumber(model.people.length), t("contributors")],
    [formatNumber(model.stars.length), t("files")],
    [`+${compact(model.stat.added)}`, t("lines added")],
    [formatNumber(days), t("days")],
  ] as const
  return (
    <dl className="mt-8 flex flex-wrap gap-x-10 gap-y-4">
      {items.map(([value, label]) => (
        <div key={label}>
          <dt className="sr-only">{label}</dt>
          <dd className="text-2xl font-semibold tracking-tight tabular-nums">{value}</dd>
          <dd className="mt-0.5 text-xs text-muted-foreground">{label}</dd>
        </div>
      ))}
    </dl>
  )
}

type AtlasProps = {
  model: Model
  area: Area | null
  person: Person | null
  onArea: (a: Area | null) => void
  onPerson: (p: Person | null) => void
}

/** The galaxy, its controls, and the panel of what is selected. */
function Atlas({ model, area, person, onArea, onPerson }: AtlasProps) {
  const t = useT()
  const [mode, setMode] = React.useState<Mode>("kinds")
  const [hover, setHover] = React.useState<Hover>(null)
  const time = React.useRef(model.end)
  const wide = useWide()
  const [nudge, setNudge] = React.useState(0)
  React.useEffect(() => {
    if (!nudge) return
    const timer = setTimeout(() => setNudge(0), 1400)
    return () => clearTimeout(timer)
  }, [nudge])
  const section = React.useRef<HTMLElement>(null)
  const full = useFullscreen(section)

  return (
    <section
      ref={section}
      className={cn(
        "relative flex flex-col border-b bg-[#04050c] text-white lg:block lg:h-[min(80vh,800px)] lg:min-h-[560px]",
        // Full screen, the galaxy fills it, with the panel beside it where there is room.
        full.on && "block h-full border-0"
      )}
    >
      <div className={cn("relative h-[62vh] min-h-[420px] overflow-hidden lg:absolute lg:inset-0 lg:h-auto", full.on && "absolute inset-0 h-auto min-h-0")}>
        <Galaxy model={model} mode={mode} area={area} person={person} time={time} inset={wide ? 372 : 0} onHover={setHover} onSelect={(a) => onArea(a)} onScroll={() => setNudge(Date.now())} />
        <div className="pointer-events-none absolute inset-x-0 top-0 flex items-start justify-between gap-3 p-3 sm:p-4">
          <div className="pointer-events-auto flex rounded-lg border border-white/10 bg-black/40 p-0.5 text-xs backdrop-blur">
            {(["kinds", "owners"] as const).map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => setMode(m)}
                className={cn("rounded-md px-2.5 py-1 font-medium transition-colors", mode === m ? "bg-white/15 text-white" : "text-white/60 hover:text-white")}
              >
                {m === "kinds" ? t("Languages") : t("Owners")}
              </button>
            ))}
          </div>
          {full.can && (
            <button
              type="button"
              onClick={full.toggle}
              aria-label={full.on ? t("Exit full screen") : t("Full screen")}
              title={full.on ? t("Exit full screen") : t("Full screen")}
              className="pointer-events-auto mr-auto flex size-[30px] items-center justify-center rounded-lg border border-white/10 bg-black/40 text-white/70 backdrop-blur hover:text-white"
            >
              {full.on ? <MinimizeIcon className="size-3.5" /> : <MaximizeIcon className="size-3.5" />}
            </button>
          )}
        </div>
        <Hint wide={wide} nudge={nudge !== 0} />
        <Legend model={model} mode={mode} />
        <Timeline model={model} time={time} inset={wide ? 372 : 0} />
        {hover && <Tooltip model={model} hover={hover} />}
      </div>
      <aside className={cn(full.on && !wide && "hidden", "relative border-t border-white/10 bg-[#070915] lg:absolute lg:top-3 lg:right-3 lg:bottom-3 lg:w-[360px] lg:overflow-y-auto lg:rounded-xl lg:border lg:bg-black/45 lg:backdrop-blur-xl")}>
        {person ? (
          <PersonPanel model={model} person={person} onArea={onArea} onClose={() => onPerson(null)} />
        ) : area ? (
          <AreaPanel model={model} area={area} onArea={onArea} onPerson={onPerson} />
        ) : (
          <Overview model={model} onArea={onArea} onPerson={onPerson} />
        )}
      </aside>
      <p className="sr-only">{t("Pick a star or an area to see who writes it.")}</p>
    </section>
  )
}

/** The keys the galaxy takes, in the corner, and in the middle for a moment when a scroll scrolls the page instead of zooming. */
function Hint({ wide, nudge }: { wide: boolean; nudge: boolean }) {
  const t = useT()
  const [mac, setMac] = React.useState(false)
  React.useEffect(() => setMac(/Mac|iPhone|iPad/.test(navigator.platform)), [])
  const key = mac ? "⌘" : "Ctrl"
  const zoom = t("Hold {key} and scroll to zoom", { key })
  return (
    <>
      <p
        className="pointer-events-none absolute top-3 hidden rounded-lg border border-white/10 bg-black/40 px-2.5 py-1.5 text-[11px] text-white/60 backdrop-blur sm:top-4 sm:block"
        style={{ right: wide ? 384 : 16 }}
      >
        {zoom} · {t("Drag to move")}
      </p>
      <p
        className={cn(
          "pointer-events-none absolute inset-0 flex items-center justify-center bg-black/35 text-sm font-medium text-white transition-opacity duration-300",
          nudge ? "opacity-100" : "opacity-0"
        )}
        style={{ right: wide ? 372 : 0 }}
        aria-hidden
      >
        {zoom}
      </p>
    </>
  )
}

/** Whether an element is full screen, whether it can be, and a toggle of it. */
function useFullscreen(ref: React.RefObject<HTMLElement | null>) {
  const [on, setOn] = React.useState(false)
  const [can, setCan] = React.useState(false)
  React.useEffect(() => {
    setCan(document.fullscreenEnabled)
    const update = () => setOn(document.fullscreenElement !== null && document.fullscreenElement === ref.current)
    document.addEventListener("fullscreenchange", update)
    return () => document.removeEventListener("fullscreenchange", update)
  }, [ref])
  const toggle = React.useCallback(() => {
    if (document.fullscreenElement) void document.exitFullscreen()
    else void ref.current?.requestFullscreen()
  }, [ref])
  return { on, can, toggle }
}

/** Whether the panel stands beside the galaxy rather than under it. */
function useWide() {
  const [wide, setWide] = React.useState(false)
  React.useEffect(() => {
    const q = matchMedia("(min-width: 1024px)")
    const update = () => setWide(q.matches)
    update()
    q.addEventListener("change", update)
    return () => q.removeEventListener("change", update)
  }, [])
  return wide
}

function Legend({ model, mode }: { model: Model; mode: Mode }) {
  const t = useT()
  const items = React.useMemo(() => {
    if (mode === "kinds") {
      const counts = kinds.map((_, i) => model.root.kinds[i] ?? 0)
      return kinds
        .map((k, i) => ({ key: k.name, label: t(k.name), color: k.color, n: counts[i]! }))
        .filter((k) => k.n > 0)
        .sort((a, b) => b.n - a.n)
        .slice(0, 8)
    }
    return model.people
      .filter((p) => p.owns > 0)
      .sort((a, b) => b.owns - a.owns)
      .slice(0, 8)
      .map((p) => ({ key: keyOf(p), label: p.name, color: p.color, n: p.owns }))
  }, [model, mode, t])
  return (
    <div className="pointer-events-none absolute bottom-16 left-3 hidden flex-col gap-1 rounded-lg border border-white/10 bg-black/40 px-3 py-2.5 text-[11px] backdrop-blur sm:flex sm:left-4">
      <p className="mb-1 font-medium text-white/50">{mode === "kinds" ? t("Files by language") : t("Files by who wrote the most of them")}</p>
      {items.map((i) => (
        <p key={i.key} className="flex items-center gap-2">
          <span className="size-2 shrink-0 rounded-full" style={{ background: i.color, boxShadow: `0 0 8px ${withAlpha(i.color, 0.8)}` }} />
          <span className="max-w-[140px] truncate text-white/80">{i.label}</span>
          <span className="ml-auto pl-3 text-white/45 tabular-nums">{formatNumber(i.n)}</span>
        </p>
      ))}
    </div>
  )
}

/** The history replayed: the stars as they were added, day by day. */
function Timeline({ model, time, inset }: { model: Model; time: React.RefObject<number>; inset: number }) {
  const t = useT()
  const lang = useLanguage()
  const [now, setNow] = React.useState(model.end)
  const [playing, setPlaying] = React.useState(false)
  React.useEffect(() => {
    time.current = now
  }, [now, time])
  React.useEffect(() => {
    if (!playing) return
    let frame = 0
    let last = performance.now()
    const span = model.end - model.start
    const step = (at: number) => {
      const dt = (at - last) / 1000
      last = at
      setNow((n) => {
        const next = Math.min(model.end, n + (span / 16) * dt)
        if (next >= model.end) setPlaying(false)
        return next
      })
      frame = requestAnimationFrame(step)
    }
    frame = requestAnimationFrame(step)
    return () => cancelAnimationFrame(frame)
  }, [playing, model])
  const date = new Date(now * 1000).toLocaleDateString(tagOf(lang), { year: "numeric", month: "short", day: "numeric" })
  const max = Math.max(...model.days)
  const position = (now - model.start) / (model.end - model.start)
  return (
    <div className="absolute bottom-0 left-0 flex items-center gap-3 p-3 sm:p-4" style={{ right: inset }}>
      <button
        type="button"
        aria-label={playing ? t("Pause") : t("Replay the history")}
        onClick={() => {
          if (!playing && now >= model.end) setNow(model.start)
          setPlaying(!playing)
        }}
        className="flex size-9 shrink-0 items-center justify-center rounded-full border border-white/15 bg-black/40 text-white backdrop-blur hover:bg-white/10"
      >
        {playing ? <PauseIcon className="size-4" /> : <PlayIcon className="size-4" />}
      </button>
      <div className="relative h-9 flex-1">
        <div className="absolute inset-x-0 bottom-3 flex h-5 items-end gap-px" aria-hidden>
          {model.days.map((n, i) => (
            <span
              key={i}
              className={cn("flex-1 rounded-t-[1px]", i / model.days.length <= position ? "bg-cyan-300/70" : "bg-white/15")}
              style={{ height: `${Math.max(6, (n / max) * 100)}%` }}
            />
          ))}
        </div>
        <input
          type="range"
          min={model.start}
          max={model.end}
          step={3600}
          value={now}
          aria-label={t("Date")}
          onChange={(e) => {
            setPlaying(false)
            setNow(+e.currentTarget.value)
          }}
          className="absolute inset-x-0 bottom-0 h-9 w-full cursor-pointer appearance-none bg-transparent opacity-0"
        />
        <div className="pointer-events-none absolute bottom-1.5 h-7 w-px bg-white shadow-[0_0_8px_rgba(120,220,255,0.9)]" style={{ left: `${position * 100}%` }} />
      </div>
      <span className="w-24 shrink-0 text-right text-xs text-white/70 tabular-nums">{date}</span>
    </div>
  )
}

function Tooltip({ model, hover }: { model: Model; hover: NonNullable<Hover> }) {
  const t = useT()
  const star = hover.star
  const area = hover.area
  const owner = star && star.owner >= 0 ? model.byId[star.owner]! : null
  const top = area ? authorsOf(area).slice(0, 3) : []
  return (
    <div
      className="pointer-events-none absolute z-10 max-w-[280px] rounded-lg border border-white/10 bg-black/75 px-3 py-2 text-xs shadow-xl backdrop-blur"
      style={{ left: hover.x + 14, top: hover.y + 14 }}
    >
      {star && (
        <>
          <p className="font-mono text-[11px] break-all text-white/90">{star.path}</p>
          <p className="mt-1 flex items-center gap-1.5 text-white/60">
            <span className="size-2 rounded-full" style={{ background: kinds[star.kind]!.color }} />
            {t(kinds[star.kind]!.name)}
          </p>
          {owner && (
            <p className="mt-1.5 flex items-center gap-1.5 text-white/80">
              <Avatar person={owner} size={16} />
              {t("Mostly by {name}", { name: owner.name })}
            </p>
          )}
        </>
      )}
      {area && (
        <>
          <p className="font-mono text-[11px] text-white/90">{area.path || model.root.name}/</p>
          <p className="mt-1 text-white/60">{t("{files} files · {commits} commits", { files: formatNumber(area.count), commits: formatNumber(area.stat.commits) })}</p>
          <div className="mt-1.5 flex -space-x-1.5">
            {top.map(([id]) => (
              <Avatar key={id} person={model.byId[id]!} size={18} ring />
            ))}
          </div>
        </>
      )}
    </div>
  )
}

function Avatar({ person, size, ring }: { person: Person; size: number; ring?: boolean }) {
  const src = avatarOf(person, size * 2)
  return src ? (
    <img src={src} alt="" width={size} height={size} loading="lazy" className={cn("shrink-0 rounded-full bg-white/10", ring && "ring-2 ring-[#04050c]")} style={{ width: size, height: size }} />
  ) : (
    <span
      className={cn("flex shrink-0 items-center justify-center rounded-full text-[10px] font-semibold text-black/70", ring && "ring-2 ring-[#04050c]")}
      style={{ width: size, height: size, background: person.color }}
    >
      {(person.name[0] ?? "?").toUpperCase()}
    </span>
  )
}

/** The repository's own panel: its biggest areas and its most prolific people. */
function Overview({ model, onArea, onPerson }: { model: Model; onArea: (a: Area) => void; onPerson: (p: Person) => void }) {
  const t = useT()
  const areas = [...model.root.children].sort((a, b) => b.stat.commits - a.stat.commits).slice(0, 10)
  const most = areas[0]?.stat.commits ?? 1
  return (
    <div className="p-4 sm:p-5">
      <h2 className="text-sm font-semibold">{model.repo}</h2>
      <p className="mt-1 text-xs leading-5 text-white/55">{t("Pick an area of the galaxy, or a person, to see who writes what.")}</p>
      <PanelHeading>{t("Areas")}</PanelHeading>
      <ul className="space-y-0.5">
        {areas.map((a) => (
          <li key={a.path}>
            <button type="button" onClick={() => onArea(a)} className="group w-full rounded-md px-2 py-1.5 text-left hover:bg-white/5">
              <span className="flex items-center gap-2 text-xs">
                <span className="font-mono text-white/90">{a.name}/</span>
                <span className="ml-auto text-white/45 tabular-nums">{t("{n} commits", { n: formatNumber(a.stat.commits) })}</span>
              </span>
              <Shares model={model} area={a} width={a.stat.commits / most} />
            </button>
          </li>
        ))}
      </ul>
      <PanelHeading>{t("Most commits")}</PanelHeading>
      <People model={model} rows={model.people.slice(0, 10).map((p) => [p, p.stat])} total={model.stat.commits} onPerson={onPerson} />
    </div>
  )
}

/** Who wrote an area, as a bar of their shares of its commits. */
function Shares({ model, area, width }: { model: Model; area: Area; width: number }) {
  const top = authorsOf(area).slice(0, 6)
  const total = area.stat.commits || 1
  return (
    <span className="mt-1.5 flex h-1.5 overflow-hidden rounded-full bg-white/5" style={{ width: `${Math.max(8, width * 100)}%` }}>
      {top.map(([id, s]) => (
        <span key={id} style={{ width: `${(s.commits / total) * 100}%`, background: model.byId[id]!.color }} />
      ))}
    </span>
  )
}

function People({ model, rows, total, onPerson }: { model: Model; rows: [Person, Stat][]; total: number; onPerson: (p: Person) => void }) {
  const t = useT()
  const most = rows[0]?.[1].commits ?? 1
  return (
    <ul className="space-y-0.5">
      {rows.map(([p, s]) => (
        <li key={p.id}>
          <button type="button" onClick={() => onPerson(p)} className="flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-left hover:bg-white/5">
            <Avatar person={p} size={24} />
            <span className="min-w-0 flex-1">
              <span className="flex items-baseline gap-2 text-xs">
                <span className="truncate font-medium text-white/90">{p.name}</span>
                <span className="ml-auto shrink-0 text-white/45 tabular-nums" title={t("{n}% of the commits", { n: Math.round((s.commits / total) * 100) })}>
                  {formatNumber(s.commits)}
                </span>
              </span>
              <span className="mt-1 block h-1 rounded-full bg-white/5">
                <span className="block h-full rounded-full" style={{ width: `${(s.commits / most) * 100}%`, background: p.color }} />
              </span>
            </span>
          </button>
        </li>
      ))}
      {rows.length === 0 && <li className="px-2 text-xs text-white/45">{model.repo}</li>}
    </ul>
  )
}

function PanelHeading({ children }: { children: React.ReactNode }) {
  return <h3 className="mt-6 mb-2 text-[11px] font-medium tracking-wide text-white/45 uppercase">{children}</h3>
}

function Stats({ items }: { items: [string, string][] }) {
  return (
    <dl className="mt-4 grid grid-cols-3 gap-x-3 gap-y-3">
      {items.map(([value, label]) => (
        <div key={label}>
          <dd className="text-base font-semibold tabular-nums">{value}</dd>
          <dt className="text-[11px] text-white/50">{label}</dt>
        </div>
      ))}
    </dl>
  )
}

function useDate() {
  const lang = useLanguage()
  return React.useCallback((s: number) => new Date(s * 1000).toLocaleDateString(tagOf(lang), { year: "numeric", month: "short", day: "numeric" }), [lang])
}

function AreaPanel({ model, area, onArea, onPerson }: { model: Model; area: Area; onArea: (a: Area | null) => void; onPerson: (p: Person) => void }) {
  const t = useT()
  const date = useDate()
  const crumbs: Area[] = []
  for (let a: Area | null = area; a; a = a.parent) crumbs.unshift(a)
  const authors = authorsOf(area)
  const children = [...area.children].sort((a, b) => b.count - a.count)
  const made = kinds.map((k, i) => ({ k, n: area.kinds[i] ?? 0 })).filter((x) => x.n > 0).sort((a, b) => b.n - a.n)
  return (
    <div className="p-4 sm:p-5">
      <div className="flex items-start gap-2">
        <nav className="flex min-w-0 flex-1 flex-wrap items-center gap-0.5 font-mono text-xs">
          {crumbs.map((a, i) => (
            <React.Fragment key={a.path}>
              {i > 0 && <ChevronRightIcon className="size-3 text-white/30" />}
              <button type="button" onClick={() => onArea(a.depth === 0 ? null : a)} className={cn("hover:underline", a === area ? "font-semibold text-white" : "text-white/55")}>
                {a.depth === 0 ? model.root.name : a.name}
              </button>
            </React.Fragment>
          ))}
        </nav>
        <CloseButton onClick={() => onArea(null)} />
      </div>
      <Stats
        items={[
          [formatNumber(area.count), t("files")],
          [formatNumber(area.stat.commits), t("commits")],
          [formatNumber(authors.length), t("contributors")],
          [`+${compact(area.stat.added)}`, t("lines added")],
          [`−${compact(area.stat.removed)}`, t("lines removed")],
          [date(area.first), t("since")],
        ]}
      />
      <PanelHeading>{t("Who writes it")}</PanelHeading>
      <People model={model} rows={authors.slice(0, 12).map(([id, s]) => [model.byId[id]!, s])} total={area.stat.commits} onPerson={onPerson} />
      {children.length > 0 && (
        <>
          <PanelHeading>{t("Inside")}</PanelHeading>
          <ul className="space-y-0.5">
            {children.slice(0, 14).map((c) => {
              const owner = authorsOf(c)[0]
              return (
                <li key={c.path}>
                  <button type="button" onClick={() => onArea(c)} className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs hover:bg-white/5">
                    <span className="truncate font-mono text-white/85">{c.name}/</span>
                    <span className="ml-auto shrink-0 text-white/45 tabular-nums">{t("{n} files", { n: formatNumber(c.count) })}</span>
                    {owner && <Avatar person={model.byId[owner[0]]!} size={18} />}
                  </button>
                </li>
              )
            })}
          </ul>
        </>
      )}
      <PanelHeading>{t("Made of")}</PanelHeading>
      <div className="flex h-2 overflow-hidden rounded-full">
        {made.map(({ k, n }) => (
          <span key={k.name} style={{ width: `${(n / area.count) * 100}%`, background: k.color }} />
        ))}
      </div>
      <ul className="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-[11px] text-white/60">
        {made.slice(0, 6).map(({ k, n }) => (
          <li key={k.name} className="flex items-center gap-1.5">
            <span className="size-1.5 rounded-full" style={{ background: k.color }} />
            {t(k.name)} <span className="text-white/40 tabular-nums">{Math.round((n / area.count) * 100)}%</span>
          </li>
        ))}
      </ul>
    </div>
  )
}

function PersonPanel({ model, person, onArea, onClose }: { model: Model; person: Person; onArea: (a: Area) => void; onClose: () => void }) {
  const t = useT()
  const date = useDate()
  const areas = areasOf(person, model.root).slice(0, 8)
  const most = areas[0]?.[1].commits ?? 1
  return (
    <div className="p-4 sm:p-5">
      <div className="flex items-start gap-3">
        <Avatar person={person} size={44} />
        <div className="min-w-0 flex-1">
          <h2 className="truncate text-sm font-semibold">{person.name}</h2>
          {person.login && (
            <a href={`https://github.com/${person.login}`} className="text-xs text-white/55 hover:text-white hover:underline">
              @{person.login}
            </a>
          )}
        </div>
        <CloseButton onClick={onClose} />
      </div>
      <Stats
        items={[
          [formatNumber(person.stat.commits), t("commits")],
          [`+${compact(person.stat.added)}`, t("lines added")],
          [`−${compact(person.stat.removed)}`, t("lines removed")],
          [formatNumber(person.days.size), t("days active")],
          [formatNumber(person.owns), t("files mostly theirs")],
          [date(person.first), t("since")],
        ]}
      />
      <PanelHeading>{t("Where they work")}</PanelHeading>
      <ul className="space-y-1">
        {areas.map(([a, s]) => {
          const inner = areasOf(person, a).slice(0, 3)
          return (
            <li key={a.path}>
              <button type="button" onClick={() => onArea(a)} className="w-full rounded-md px-2 py-1.5 text-left hover:bg-white/5">
                <span className="flex items-center gap-2 text-xs">
                  <span className="font-mono text-white/90">{a.name}/</span>
                  <span className="ml-auto text-white/45 tabular-nums">{t("{n} commits", { n: formatNumber(s.commits) })}</span>
                </span>
                <span className="mt-1 block h-1 rounded-full bg-white/5">
                  <span className="block h-full rounded-full" style={{ width: `${(s.commits / most) * 100}%`, background: person.color }} />
                </span>
              </button>
              {inner.length > 0 && (
                <p className="flex flex-wrap gap-1 px-2 pb-1">
                  {inner.map(([c, cs]) => (
                    <button
                      key={c.path}
                      type="button"
                      onClick={() => onArea(c)}
                      className="rounded border border-white/10 px-1.5 py-0.5 font-mono text-[10px] text-white/60 hover:border-white/25 hover:text-white"
                    >
                      {c.name}/ <span className="text-white/35">{formatNumber(cs.commits)}</span>
                    </button>
                  ))}
                </p>
              )}
            </li>
          )
        })}
      </ul>
    </div>
  )
}

function CloseButton({ onClick }: { onClick: () => void }) {
  const t = useT()
  return (
    <button type="button" onClick={onClick} aria-label={t("Close")} className="-m-1 rounded-md p-1 text-white/50 hover:bg-white/10 hover:text-white">
      <XIcon className="size-4" />
    </button>
  )
}

/** Everyone who committed, the most commits first. */
function Everyone({ model, selected, onPerson }: { model: Model; selected: Person | null; onPerson: (p: Person) => void }) {
  const t = useT()
  return (
    <section className="px-4 py-10 sm:px-10">
      <h2 className="text-xl font-semibold tracking-tight">{t("Everyone")}</h2>
      <p className="mt-2 text-sm text-muted-foreground">{t("{n} people have committed to MyGo, the most commits first.", { n: formatNumber(model.people.length) })}</p>
      <ul className="mt-6 grid grid-cols-[repeat(auto-fill,minmax(200px,1fr))] gap-2">
        {model.people.map((p) => {
          const top = areasOf(p, model.root)[0]
          return (
            <li key={p.id}>
              <button
                type="button"
                onClick={() => onPerson(p)}
                className={cn("flex w-full items-center gap-3 rounded-lg border px-3 py-2 text-left transition-colors hover:bg-muted", selected === p && "border-gopher bg-muted")}
              >
                <AvatarLight person={p} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-medium">{p.name}</span>
                  <span className="block truncate text-xs text-muted-foreground">
                    {t("{n} commits", { n: formatNumber(p.stat.commits) })}
                    {top && <span className="font-mono"> · {top[0].name}/</span>}
                  </span>
                </span>
              </button>
            </li>
          )
        })}
      </ul>
    </section>
  )
}

function AvatarLight({ person }: { person: Person }) {
  const src = avatarOf(person, 64)
  return src ? (
    <img src={src} alt="" width={32} height={32} loading="lazy" className="size-8 shrink-0 rounded-full bg-muted" />
  ) : (
    <span className="flex size-8 shrink-0 items-center justify-center rounded-full text-xs font-semibold text-black/70" style={{ background: person.color }}>
      {(person.name[0] ?? "?").toUpperCase()}
    </span>
  )
}
