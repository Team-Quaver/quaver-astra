import { useT } from "@/lib/i18n"

const MEMORY_ROWS = [
  { label: "Native UI counter at rest", gtk3: 56.5, gtk4: 47.7 },
  { label: "Gallery at rest", gtk3: 95.9, gtk4: 60.9 },
  { label: "Web page, with WebKit", gtk3: 195.7, gtk4: 116.0 },
]

const MAX_MEM = 200
const MAX_OPEN_MS = 20
const VSYNC_60HZ_MS = 16.67

/**
 * Clean comparison of GTK 3 vs GTK 4 + Vulkan on Radeon 780M (4K @ 60 Hz):
 * shared-scale memory bars, window-open time against a 16.67 ms frame,
 * and 60 fps animation CPU range.
 */
export function LinuxVulkan() {
  const t = useT()

  return (
    <figure className="viz-frame p-5" aria-label="Linux GTK 3 vs GTK 4 and Vulkan benchmarks on Radeon 780M">
      {/* Minimal legend */}
      <div className="flex flex-wrap items-center justify-between gap-2 pb-4 text-xs text-muted-foreground">
        <div className="flex items-center gap-4">
          <span className="flex items-center gap-1.5">
            <span className="inline-block h-2 w-3.5 rounded-[2px] bg-foreground/15" />
            GTK 3
          </span>
          <span className="flex items-center gap-1.5 font-medium text-foreground">
            <span className="inline-block h-2 w-3.5 rounded-[2px] bg-gopher" />
            GTK 4 + Vulkan
          </span>
        </div>
        <span className="font-mono text-[11px]">Radeon 780M · 4K 60 Hz</span>
      </div>

      {/* Idle memory on shared 0–200 MB scale */}
      <div className="space-y-3.5">
        {MEMORY_ROWS.map((row) => {
          const pctSaved = Math.round(((row.gtk3 - row.gtk4) / row.gtk3) * 100)
          return (
            <div key={row.label} className="space-y-1.5">
              <div className="flex items-baseline justify-between gap-2 text-[13.5px]">
                <span className="text-foreground/90">{t(row.label)}</span>
                <span className="font-mono text-xs whitespace-nowrap tabular-nums">
                  <span className="text-muted-foreground">{row.gtk3.toFixed(1)} → </span>
                  <span className="font-semibold text-foreground">{row.gtk4.toFixed(1)} MB</span>
                  <span className="ml-2 text-better">−{pctSaved}%</span>
                </span>
              </div>
              <div className="relative h-2.5 w-full rounded-full bg-muted/50">
                <div
                  className="absolute inset-y-0 left-0 rounded-full bg-foreground/15"
                  style={{ width: `${(row.gtk3 / MAX_MEM) * 100}%` }}
                />
                <div
                  className="absolute inset-y-0 left-0 rounded-full bg-gopher"
                  style={{ width: `${(row.gtk4 / MAX_MEM) * 100}%` }}
                />
              </div>
            </div>
          )
        })}
      </div>

      {/* Divider + Speed & CPU */}
      <div className="mt-6 grid gap-6 border-t pt-5 sm:grid-cols-2">
        {/* Opening a window vs 16.67 ms 60 Hz frame */}
        <div className="space-y-2">
          <div className="flex items-baseline justify-between gap-2">
            <span className="text-[13.5px] font-medium text-foreground">{t("Opening a native UI window")}</span>
            <span className="font-mono text-xs font-semibold text-gopher-ink tabular-nums">{t("5.7× faster")}</span>
          </div>
          <div className="relative pt-4">
            <div
              aria-hidden="true"
              className="pointer-events-none absolute top-0 bottom-0 border-l border-dashed border-worse/70"
              style={{ left: `${(VSYNC_60HZ_MS / MAX_OPEN_MS) * 100}%` }}
            >
              <span className="absolute -top-0.5 right-1.5 font-mono text-[10px] whitespace-nowrap text-worse">
                {t("16.67 ms (1 frame)")}
              </span>
            </div>
            <div className="space-y-2">
              <div className="h-2.5 w-full overflow-hidden rounded-full bg-muted/50">
                <div className="h-full rounded-full bg-worse/45" style={{ width: `${(17.7 / MAX_OPEN_MS) * 100}%` }} />
              </div>
              <div className="h-2.5 w-full overflow-hidden rounded-full bg-muted/50">
                <div className="h-full rounded-full bg-gopher" style={{ width: `${(3.1 / MAX_OPEN_MS) * 100}%` }} />
              </div>
            </div>
          </div>
          <div className="flex justify-between font-mono text-[11px] text-muted-foreground tabular-nums">
            <span>GTK 3: 17.7 ms</span>
            <span className="font-medium text-foreground">GTK 4 + Vulkan: 3.1 ms</span>
          </div>
        </div>

        {/* CPU during 60 fps animation */}
        <div className="space-y-2">
          <div className="flex items-baseline justify-between gap-2">
            <span className="text-[13.5px] font-medium text-foreground">{t("CPU during 60 fps animation")}</span>
            <span className="font-mono text-xs font-semibold text-better tabular-nums">{t("~2× lower")}</span>
          </div>
          <div className="space-y-2 pt-4">
            {/* GTK 3: 11–17% range on 0–20% scale */}
            <div className="relative h-2.5 w-full overflow-hidden rounded-full bg-muted/50">
              <div className="absolute inset-y-0 left-0 bg-foreground/8" style={{ width: `${(11 / 20) * 100}%` }} />
              <div
                className="absolute inset-y-0 rounded-full bg-foreground/30"
                style={{ left: `${(11 / 20) * 100}%`, width: `${((17 - 11) / 20) * 100}%` }}
              />
            </div>
            {/* GTK 4 + Vulkan: ~7% */}
            <div className="h-2.5 w-full overflow-hidden rounded-full bg-muted/50">
              <div className="h-full rounded-full bg-gopher" style={{ width: `${(7 / 20) * 100}%` }} />
            </div>
          </div>
          <div className="flex justify-between font-mono text-[11px] text-muted-foreground tabular-nums">
            <span>GTK 3: 11–17%</span>
            <span className="font-medium text-foreground">{t("GTK 4 + Vulkan: ~7%")}</span>
          </div>
        </div>
      </div>
    </figure>
  )
}
