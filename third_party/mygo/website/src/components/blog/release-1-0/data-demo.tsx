import { Loader2Icon, RotateCwIcon } from "lucide-react"
import * as React from "react"

import { useT } from "@/lib/i18n"
import { cn } from "@/lib/utils"

type Name = "Ada" | "Grace" | "Alan"

const NAMES: Name[] = ["Ada", "Grace", "Alan"]

const PROFILES: Record<Name, string> = {
  Ada: "Wrote the first program, for the Analytical Engine.",
  Grace: "Made the first compiler, and found the first bug.",
  Alan: "Asked whether machines can think.",
}

const FETCH_MS = 700

type Status = "loading" | "ready" | "pending" | "errored"

/**
 * Interactive React version of docs-demo/data.go demonstrating ui.NewAsync,
 * ui.Loading, ui.Errored, and ui.IsPending (stale-while-revalidate + cancellation).
 */
export function DataDemo() {
  const t = useT()
  const [selected, setSelected] = React.useState<Name>("Ada")
  const [failing, setFailing] = React.useState(false)
  const [shown, setShown] = React.useState<Name | null>("Ada")
  const [status, setStatus] = React.useState<Status>("ready")
  const [error, setError] = React.useState<string | null>(null)
  const [canceledCount, setCanceledCount] = React.useState(0)

  const timerRef = React.useRef<number | undefined>(undefined)
  const inFlightRef = React.useRef(false)
  const requestIdRef = React.useRef(0)

  const runFetch = React.useCallback(
    (name: Name, shouldFail: boolean, clearCurrent: boolean) => {
      if (inFlightRef.current) {
        window.clearTimeout(timerRef.current)
        setCanceledCount((c) => c + 1)
      }
      inFlightRef.current = true
      const id = ++requestIdRef.current

      if (clearCurrent) {
        setShown(null)
        setError(null)
        setStatus("loading")
      } else {
        setError(null)
        setStatus("pending")
      }

      timerRef.current = window.setTimeout(() => {
        if (requestIdRef.current !== id) return
        inFlightRef.current = false
        if (shouldFail) {
          setShown(null)
          setError("The server did not answer.")
          setStatus("errored")
        } else {
          setShown(name)
          setError(null)
          setStatus("ready")
        }
      }, FETCH_MS)
    },
    []
  )

  React.useEffect(() => () => window.clearTimeout(timerRef.current), [])

  const pickName = (name: Name) => {
    setSelected(name)
    runFetch(name, failing, shown === null)
  }

  const toggleFail = (nextFail: boolean) => {
    setFailing(nextFail)
    runFetch(selected, nextFail, shown === null)
  }

  const reload = () => {
    runFetch(selected, failing, false)
  }

  const retry = () => {
    runFetch(selected, failing, true)
  }

  const boundaryBadge =
    status === "errored"
      ? { label: "ui.Errored", cls: "text-worse" }
      : status === "loading"
        ? { label: "ui.Loading", cls: "text-muted-foreground" }
        : status === "pending"
          ? { label: "ui.IsPending", cls: "text-gopher-ink" }
          : { label: "ui.NewAsync", cls: "text-better" }

  return (
    <figure className="viz-frame" aria-label="Interactive demo of ui.NewAsync, ui.Loading, ui.Errored, and ui.IsPending">
      {/* Controls bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-3">
        <div className="flex flex-wrap items-center gap-1.5">
          {NAMES.map((name) => {
            const active = selected === name
            return (
              <button
                key={name}
                type="button"
                onClick={() => pickName(name)}
                aria-pressed={active}
                className={cn(
                  "rounded-md border px-2.5 py-1 text-xs font-medium transition-colors active:scale-[0.98]",
                  active
                    ? "border-foreground bg-foreground text-background"
                    : "border-border bg-background text-foreground hover:bg-muted"
                )}
              >
                {name}
              </button>
            )
          })}

          <label className="ml-2 inline-flex cursor-pointer items-center gap-1.5 text-xs text-muted-foreground select-none hover:text-foreground">
            <input
              type="checkbox"
              checked={failing}
              onChange={(e) => toggleFail(e.target.checked)}
              className="size-3.5 rounded accent-gopher"
            />
            <span>{t("Fail fetches")}</span>
          </label>
        </div>

        <span className={cn("font-mono text-[11px] font-medium", boundaryBadge.cls)}>{boundaryBadge.label}</span>
      </div>

      {/* Fixed-min-height body so state transitions never shift surrounding prose */}
      <div className="flex min-h-[144px] flex-col justify-center px-5 py-5">
        {status === "errored" && error ? (
          <div className="max-w-sm space-y-3 rounded-lg border border-worse/35 bg-worse/[0.04] p-4">
            <p className="text-sm font-medium text-worse">{t(error)}</p>
            <button
              type="button"
              onClick={retry}
              className="rounded-md border bg-background px-2.5 py-1 text-xs font-medium text-foreground transition-colors hover:bg-muted active:scale-[0.98]"
            >
              {t("Try again")}
            </button>
          </div>
        ) : status === "loading" || shown === null ? (
          <div className="flex max-w-sm items-center gap-2.5 rounded-lg border p-4 text-sm text-muted-foreground">
            <Loader2Icon className="size-4 animate-spin text-gopher-ink" />
            <span>{t("Loading the profile…")}</span>
          </div>
        ) : (
          <div className="max-w-sm space-y-2 rounded-lg border p-4">
            <div className="flex items-center justify-between gap-2">
              <span className="text-sm font-semibold text-foreground">{shown}</span>
              <span
                className={cn(
                  "inline-flex items-center gap-1 font-mono text-[11px] text-gopher-ink transition-opacity",
                  status === "pending" ? "opacity-100" : "opacity-0"
                )}
                aria-live="polite"
              >
                <Loader2Icon className="size-3 animate-spin" />
                {t("Updating…")}
              </span>
            </div>
            <p className="text-[13.5px] leading-5 text-muted-foreground">{t(PROFILES[shown])}</p>
            <div className="flex items-center justify-between pt-1">
              <button
                type="button"
                onClick={reload}
                className="inline-flex items-center gap-1.5 rounded-md border bg-background px-2.5 py-1 text-xs font-medium text-foreground transition-colors hover:bg-muted active:scale-[0.98]"
              >
                <RotateCwIcon className="size-3 text-muted-foreground" />
                {t("Reload")}
              </button>
              {canceledCount > 0 && (
                <span className="font-mono text-[10.5px] text-muted-foreground tabular-nums">
                  {t("{n} canceled", { n: canceledCount })}
                </span>
              )}
            </div>
          </div>
        )}
      </div>
    </figure>
  )
}
