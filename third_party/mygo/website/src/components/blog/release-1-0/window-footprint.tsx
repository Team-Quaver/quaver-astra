import { useT } from "@/lib/i18n"

/**
 * Proportional area visualization of the 37× retained Go heap reduction
 * (10.3 MB → 0.28 MB) paired with three clean startup and binary bars.
 */
export function WindowFootprint() {
  const t = useT()
  // Exact 2D area proportion: sqrt(0.28 / 10.3) = 0.1649 (~16.5% of side length).
  // In a 220×132 rectangle (area 29,040), 2.718% area = 789 → 28×28 square!
  const metrics = [
    { label: "First frame", sub: "1,000 labels", before: "1.43 ms", after: "0.66 ms", pct: (0.66 / 1.43) * 100, note: "2.2× faster" },
    { label: "Allocations", sub: "1,000 labels", before: "5.5 MB", after: "0.96 MB", pct: (0.96 / 5.5) * 100, note: "5.7× less" },
    { label: "Release binary", sub: "Counter · macOS", before: "10.2 MB", after: "9.4 MB", pct: (9.4 / 10.2) * 100, note: "−0.8 MB" },
  ]

  return (
    <figure className="viz-frame grid divide-y sm:grid-cols-[minmax(0,1fr)_minmax(0,1.05fr)] sm:divide-x sm:divide-y-0" aria-label="Window startup, retained heap, and binary size in MyGo 0.11 vs 1.0">
      {/* Left: Exact proportional 2D area comparison (10.3 MB vs 0.28 MB) */}
      <div className="flex flex-col justify-between p-5">
        <div className="flex items-baseline justify-between gap-2">
          <span className="text-sm font-medium text-foreground">{t("Retained Go heap")}</span>
          <span className="font-mono text-xs font-semibold text-gopher-ink tabular-nums">{t("37× smaller")}</span>
        </div>

        <div className="my-4">
          <svg
            viewBox="0 0 240 144"
            className="block h-auto w-full select-none"
            role="img"
            aria-label="Proportional area: 10.3 megabytes in 0.11 versus 0.28 megabytes in 1.0"
          >
            {/* 0.11 outer area: 220 × 132 = 29,040 px² */}
            <rect
              x={10}
              y={6}
              width={220}
              height={132}
              rx={5}
              className="fill-foreground/[0.06] stroke-foreground/20"
              strokeWidth={1}
            />
            <text x={220} y={24} textAnchor="end" className="fill-muted-foreground font-mono text-[11px] tabular-nums">
              0.11 · 10.3 MB
            </text>

            {/* 1.0 inner area: 28 × 28 = 784 px² (2.70% of outer area, exact to scale) */}
            <rect x={18} y={102} width={28} height={28} rx={3} className="fill-gopher" />
            <text x={54} y={114} className="fill-gopher-ink font-mono text-[11.5px] font-semibold tabular-nums">
              1.0 · 0.28 MB
            </text>
            <text x={54} y={128} className="fill-muted-foreground font-mono text-[10px]">
              {t("2.7% of previous heap")}
            </text>
          </svg>
        </div>

        <p className="font-mono text-[11px] text-muted-foreground">{t("Areas drawn to exact scale · 1,000 labels")}</p>
      </div>

      {/* Right: Three clean before → after rows */}
      <div className="flex flex-col justify-center gap-5 p-5">
        {metrics.map((m) => (
          <div key={m.label} className="space-y-1.5">
            <div className="flex items-baseline justify-between gap-2">
              <span className="text-[13.5px] font-medium text-foreground">
                {t(m.label)} <span className="font-normal text-xs text-muted-foreground">· {t(m.sub)}</span>
              </span>
              <span className="font-mono text-xs font-medium text-gopher-ink tabular-nums">{t(m.note)}</span>
            </div>
            <div className="relative h-2 w-full overflow-hidden rounded-full bg-foreground/12">
              <div className="h-full rounded-full bg-gopher" style={{ width: `${m.pct}%` }} />
            </div>
            <div className="flex items-center justify-between font-mono text-[11px] text-muted-foreground tabular-nums">
              <span>0.11: {m.before}</span>
              <span className="font-medium text-foreground">1.0: {m.after}</span>
            </div>
          </div>
        ))}
      </div>
    </figure>
  )
}
