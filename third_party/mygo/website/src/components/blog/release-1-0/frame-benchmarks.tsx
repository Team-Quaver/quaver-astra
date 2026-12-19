import * as React from "react"

import { useT } from "@/lib/i18n"
import { cn } from "@/lib/utils"

type ScaleMode = "relative" | "log"

interface Scene {
  id: string
  label: string
  v011: number
  v10: number
  v011Text: string
  v10Text: string
  speedup: number
  speedupText: string
}

// Sorted from largest speedup to smallest so the visual drop reads in one glance.
const SCENES: Scene[] = [
  { id: "markdown-rest", label: "50 KB Markdown reply at rest", v011: 1080, v10: 2.1, v011Text: "1,080 µs", v10Text: "2.1 µs", speedup: 514, speedupText: "514×" },
  { id: "labels-rest", label: "1,000 labels, none changed", v011: 239, v10: 2.0, v011Text: "239 µs", v10Text: "2.0 µs", speedup: 117, speedupText: "117×" },
  { id: "column-move", label: "Column of 1,000 rows moving", v011: 703, v10: 21, v011Text: "703 µs", v10Text: "21 µs", speedup: 33, speedupText: "33×" },
  { id: "code-scroll", label: "100,000-line code editor, scrolling", v011: 511, v10: 44, v011Text: "511 µs", v10Text: "44 µs", speedup: 12, speedupText: "12×" },
  { id: "list-scroll", label: "List of 100,000 rows scrolling", v011: 146, v10: 16, v011Text: "146 µs", v10Text: "16 µs", speedup: 9.3, speedupText: "9.3×" },
  { id: "diff-scroll", label: "Diff viewer, scrolling", v011: 812, v10: 109, v011Text: "812 µs", v10Text: "109 µs", speedup: 7.5, speedupText: "7.5×" },
  { id: "dashboard-live", label: "Dashboard updating live", v011: 161, v10: 35, v011Text: "161 µs", v10Text: "35 µs", speedup: 4.6, speedupText: "4.6×" },
  { id: "labels-one", label: "1,000 labels, one changed", v011: 308, v10: 86, v011Text: "308 µs", v10Text: "86 µs", speedup: 3.6, speedupText: "3.6×" },
  { id: "markdown-stream", label: "50 KB Markdown reply streaming", v011: 626, v10: 195, v011Text: "626 µs", v10Text: "195 µs", speedup: 3.2, speedupText: "3.2×" },
  { id: "code-type", label: "100,000-line code editor, typing", v011: 573, v10: 285, v011Text: "573 µs", v10Text: "285 µs", speedup: 2.0, speedupText: "2.0×" },
  { id: "richtext-type", label: "Rich text editor, typing", v011: 803, v10: 399, v011Text: "803 µs", v10Text: "399 µs", speedup: 2.0, speedupText: "2.0×" },
  { id: "labels-all", label: "300 labels, all changing", v011: 298, v10: 189, v011Text: "298 µs", v10Text: "189 µs", speedup: 1.6, speedupText: "1.6×" },
  { id: "chart-stream", label: "Chart of 15,000 points streaming", v011: 2000, v10: 1330, v011Text: "2.00 ms", v10Text: "1.33 ms", speedup: 1.5, speedupText: "1.5×" },
  { id: "richtext-scroll", label: "Rich text editor, scrolling", v011: 465, v10: 428, v011Text: "465 µs", v10Text: "428 µs", speedup: 1.1, speedupText: "1.1×" },
]

const LOG_MIN = Math.log10(1.5)
const LOG_MAX = Math.log10(2400)
const LOG_TICKS = [
  { value: 2, label: "2 µs" },
  { value: 10, label: "10 µs" },
  { value: 100, label: "100 µs" },
  { value: 1000, label: "1 ms" },
]

function logPct(us: number) {
  return ((Math.log10(Math.max(1.5, Math.min(2400, us))) - LOG_MIN) / (LOG_MAX - LOG_MIN)) * 100
}

/**
 * Clean comparative bar chart of MyGo 0.11 vs 1.0 frame times across 14 scenes,
 * with a single toggle between relative shrinkage and a shared logarithmic axis.
 */
export function FrameBenchmarks() {
  const t = useT()
  const [scale, setScale] = React.useState<ScaleMode>("relative")

  return (
    <figure className="viz-frame px-5 py-5" aria-label="MyGo 0.11 vs 1.0 frame time benchmarks on Apple M5">
      {/* Minimal header: legend + single scale toggle */}
      <div className="flex flex-wrap items-center justify-between gap-3 pb-4">
        <div className="flex items-center gap-4 text-xs text-muted-foreground">
          <span className="flex items-center gap-1.5">
            <span className="inline-block h-2 w-3.5 rounded-[2px] bg-foreground/15" />
            0.11
          </span>
          <span className="flex items-center gap-1.5 font-medium text-foreground">
            <span className="inline-block h-2 w-3.5 rounded-[2px] bg-gopher" />
            1.0
          </span>
          <span className="hidden font-mono text-[11px] sm:inline">{t("· Apple M5, median of 6 runs")}</span>
        </div>

        <div className="inline-flex rounded-md border p-0.5 font-mono text-[11px]">
          <button
            type="button"
            onClick={() => setScale("relative")}
            className={cn(
              "rounded-[4px] px-2 py-0.5 transition-colors",
              scale === "relative" ? "bg-muted font-medium text-foreground" : "text-muted-foreground hover:text-foreground"
            )}
          >
            {t("Relative")}
          </button>
          <button
            type="button"
            onClick={() => setScale("log")}
            className={cn(
              "rounded-[4px] px-2 py-0.5 transition-colors",
              scale === "log" ? "bg-muted font-medium text-foreground" : "text-muted-foreground hover:text-foreground"
            )}
          >
            {t("Log scale")}
          </button>
        </div>
      </div>

      {/* Log axis labels */}
      {scale === "log" && (
        <div className="mb-2 hidden grid-cols-[minmax(0,1fr)_minmax(9rem,13rem)_10.5rem] items-center gap-4 sm:grid">
          <span />
          <div className="relative h-3.5">
            {LOG_TICKS.map((t) => (
              <span
                key={t.value}
                style={{ left: `${logPct(t.value)}%` }}
                className="absolute top-0 -translate-x-1/2 font-mono text-[10px] text-muted-foreground tabular-nums"
              >
                {t.label}
              </span>
            ))}
          </div>
          <span />
        </div>
      )}

      {/* Clean rows */}
      <ul className="space-y-3">
        {SCENES.map((s) => {
          const pct = Math.max((s.v10 / s.v011) * 100, 0.8)
          return (
            <li
              key={s.id}
              className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1.5 sm:grid-cols-[minmax(0,1fr)_minmax(9rem,13rem)_10.5rem]"
            >
              <span className="truncate text-[13.5px] text-foreground/90">{t(s.label)}</span>

              {/* Visual bar / dumbbell */}
              <div className="col-span-2 flex h-4 items-center sm:order-2 sm:col-span-1">
                {scale === "relative" ? (
                  <div className="relative h-2 w-full overflow-hidden rounded-full bg-foreground/12">
                    <div
                      className="h-full rounded-full bg-gopher transition-all duration-500"
                      style={{ width: `${pct}%`, minWidth: "3px" }}
                    />
                  </div>
                ) : (
                  <div className="relative h-4 w-full">
                    {LOG_TICKS.map((t) => (
                      <span
                        key={t.value}
                        aria-hidden="true"
                        style={{ left: `${logPct(t.value)}%` }}
                        className="absolute inset-y-0 w-px bg-border/60"
                      />
                    ))}
                    <span
                      aria-hidden="true"
                      className="absolute top-1/2 h-[2px] -translate-y-1/2 bg-gopher/55"
                      style={{
                        left: `${logPct(s.v10)}%`,
                        width: `${Math.max(logPct(s.v011) - logPct(s.v10), 0.5)}%`,
                      }}
                    />
                    <span
                      aria-hidden="true"
                      className="absolute top-1/2 size-2 -translate-x-1/2 -translate-y-1/2 rounded-full bg-foreground/25"
                      style={{ left: `${logPct(s.v011)}%` }}
                    />
                    <span
                      aria-hidden="true"
                      className="absolute top-1/2 size-2.5 -translate-x-1/2 -translate-y-1/2 rounded-full bg-gopher"
                      style={{ left: `${logPct(s.v10)}%` }}
                    />
                  </div>
                )}
              </div>

              {/* Exact values & speedup */}
              <div className="flex items-baseline justify-end gap-2.5 font-mono text-xs whitespace-nowrap tabular-nums sm:order-3">
                <span className="text-[11px] text-muted-foreground">
                  {s.v011Text} → <span className="text-foreground">{s.v10Text}</span>
                </span>
                <span
                  className={cn(
                    "w-9 text-right font-semibold",
                    s.speedup >= 10 ? "text-gopher-ink" : "text-foreground/75"
                  )}
                >
                  {s.speedupText}
                </span>
              </div>
            </li>
          )
        })}
      </ul>
    </figure>
  )
}
