import { Link } from "@tanstack/react-router"
import * as React from "react"

import { formatValue, frameworks as allFrameworks, results, type Format, type Series } from "@/lib/benchmarks"
import { useLangParams, useT } from "@/lib/i18n"
import { cn } from "@/lib/utils"

const frameworks = allFrameworks.filter((f) => f.id !== "rune")
type FrameworkId = (typeof frameworks)[number]["id"]
type SceneTab = "grid" | "document" | "list" | "counter"

const TABS: { id: SceneTab; label: string; caption: string }[] = [
  { id: "grid", label: "Live dashboard", caption: "600 cells updating every frame · lower is better" },
  { id: "document", label: "Resizing document", caption: "20,000 characters wrapping every frame · lower is better" },
  { id: "list", label: "100k-row list", caption: "100,000 virtualized rows scrolling · lower is better" },
  { id: "counter", label: "Startup & rest", caption: "Counter app at launch and after 5 seconds idle · lower is better" },
]

function getSeries(fw: FrameworkId, scene: SceneTab, measure: string): Series | undefined {
  return results.frameworks[fw]?.scenes[scene]?.[measure]
}

function flatSeries(value: number | undefined): Series | undefined {
  return value === undefined ? undefined : { median: value, low: value, high: value }
}

function scaleSeries(s: Series | undefined, scale = 1): Series | undefined {
  return s ? { median: s.median * scale, low: s.low * scale, high: s.high * scale } : undefined
}

/**
 * Clean tabbed comparison of MyGo, GPUI, nsh, and zgui backed directly
 * by benchmarks/results.json.
 */
export function FrameworkComparison() {
  const t = useT()
  const [scene, setScene] = React.useState<SceneTab>("grid")
  const lp = useLangParams()
  const activeTab = TABS.find((tab) => tab.id === scene) ?? TABS[0]!

  return (
    <figure className="viz-frame" aria-label="Comparison of MyGo, GPUI, nsh, and zgui on Apple M5">
      {/* Simple underline tabs */}
      <div className="flex flex-wrap items-center gap-x-5 gap-y-1 border-b px-5" role="tablist" aria-label="Benchmark scene">
        {TABS.map((tab) => {
          const active = tab.id === scene
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => setScene(tab.id)}
              className={cn(
                "-mb-px border-b-2 py-3 text-[13px] transition-colors",
                active
                  ? "border-gopher font-medium text-foreground"
                  : "border-transparent text-muted-foreground hover:text-foreground"
              )}
            >
              {t(tab.label)}
            </button>
          )
        })}
      </div>

      <div className="p-5">
        <p className="mb-5 text-xs text-muted-foreground">{t(activeTab.caption)}</p>

        {scene === "counter" ? (
          <div className="grid gap-x-8 gap-y-6 sm:grid-cols-2">
            <BarGroup
              title="Memory at rest"
              format="bytes"
              values={frameworks.map((f) => ({ id: f.id, series: getSeries(f.id, "counter", "idleMemory") }))}
            />
            <BarGroup
              title="CPU at rest"
              format="percent"
              values={frameworks.map((f) => ({ id: f.id, series: scaleSeries(getSeries(f.id, "counter", "idleCpuMsPerSec"), 0.1) }))}
            />
            <BarGroup
              title="Startup"
              format="ms"
              values={frameworks.map((f) => ({ id: f.id, series: getSeries(f.id, "counter", "startupMs") }))}
            />
            <BarGroup
              title="Binary size"
              format="bytes"
              values={frameworks.map((f) => ({ id: f.id, series: flatSeries(results.frameworks[f.id]?.size) }))}
            />
          </div>
        ) : (
          <div className="grid gap-x-8 gap-y-6 sm:grid-cols-2">
            <BarGroup
              title="CPU per frame"
              format="ms"
              showRatioVsMyGo
              deadline={scene === "grid" ? { value: 16.67, label: "16.67 ms (60 Hz)" } : undefined}
              values={frameworks.map((f) => ({ id: f.id, series: getSeries(f.id, scene, "cpuMsPerFrame") }))}
            />
            <BarGroup
              title="Peak memory"
              format="bytes"
              values={frameworks.map((f) => ({ id: f.id, series: getSeries(f.id, scene, "peakMemory") }))}
            />
          </div>
        )}

        <div className="mt-6 flex flex-wrap items-center justify-between gap-2 border-t pt-3 font-mono text-[11px] text-muted-foreground">
          <span>{t("{cpu} · median of {runs} runs", { cpu: results.machine.cpu, runs: results.runs })}</span>
          <Link
            to="/{-$lang}/benchmarks"
            params={lp}
            className="text-foreground underline decoration-gopher/45 underline-offset-4 hover:decoration-gopher"
          >
            {t("Full benchmarks →")}
          </Link>
        </div>
      </div>
    </figure>
  )
}

function BarGroup({
  title,
  format,
  showRatioVsMyGo,
  deadline,
  values,
}: {
  title: string
  format: Format
  showRatioVsMyGo?: boolean
  deadline?: { value: number; label: string }
  values: { id: FrameworkId; series?: Series }[]
}) {
  const t = useT()
  const maxVal = Math.max(
    deadline?.value ?? 0,
    ...values.map((v) => v.series?.median ?? 0),
    0.0001
  )
  const mygoMedian = values.find((v) => v.id === "mygo")?.series?.median

  const ordered = [...frameworks].sort((a, b) => {
    const va = values.find((v) => v.id === a.id)?.series?.median ?? Infinity
    const vb = values.find((v) => v.id === b.id)?.series?.median ?? Infinity
    return va - vb
  })

  return (
    <div>
      <div className="mb-3 flex items-baseline justify-between gap-2">
        <p className="text-[13px] font-medium text-foreground">{t(title)}</p>
        {deadline && <span className="font-mono text-[10.5px] text-worse">{t(deadline.label)}</span>}
      </div>

      <ul className="space-y-2">
        {ordered.map((f) => {
          const s = values.find((v) => v.id === f.id)?.series
          if (!s) return null
          const pct = Math.max((s.median / maxVal) * 100, 1.5)
          const isMyGo = f.id === "mygo"
          const ratio = showRatioVsMyGo && !isMyGo && mygoMedian ? s.median / mygoMedian : null

          return (
            <li
              key={f.id}
              title={
                s.low !== s.high
                  ? `${f.label}: ${formatValue(s.low, format)} to ${formatValue(s.high, format)}`
                  : `${f.label}: ${formatValue(s.median, format)}`
              }
              className={cn(
                "grid items-center gap-3",
                showRatioVsMyGo ? "grid-cols-[3.4rem_1fr_6.6rem]" : "grid-cols-[3.4rem_1fr_4.8rem]"
              )}
            >
              <span className={cn("text-xs", isMyGo ? "font-semibold text-foreground" : "text-muted-foreground")}>
                {f.label}
              </span>

              <div className="relative h-2.5 w-full rounded-full bg-muted/60">
                <div
                  className="h-full rounded-full transition-all duration-300"
                  style={{ width: `${pct}%`, background: f.color }}
                />
                {deadline && (
                  <span
                    aria-hidden="true"
                    className="pointer-events-none absolute -top-1 -bottom-1 border-l border-dashed border-worse/65"
                    style={{ left: `${(deadline.value / maxVal) * 100}%` }}
                  />
                )}
              </div>

              <div className="flex items-baseline justify-end gap-1.5 font-mono text-xs whitespace-nowrap tabular-nums">
                <span className={isMyGo ? "font-semibold text-foreground" : "text-muted-foreground"}>
                  {formatValue(s.median, format)}
                </span>
                {ratio !== null && ratio >= 1.15 && (
                  <span className="text-[10.5px] text-muted-foreground/75">{ratio.toFixed(1)}×</span>
                )}
              </div>
            </li>
          )
        })}
      </ul>
    </div>
  )
}
