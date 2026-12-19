import * as React from "react"

import { useT } from "@/lib/i18n"

interface TreeNode {
  id: string
  label: string
  x: number
  y: number
  w: number
  depth: number
  parent?: string
  reactive?: boolean
}

const NODES: TreeNode[] = [
  { id: "win", label: "Window", x: 140, y: 46, w: 66, depth: 0 },
  { id: "bar", label: "Header", x: 56, y: 94, w: 58, depth: 1, parent: "win" },
  { id: "col", label: "Counter", x: 140, y: 94, w: 64, depth: 1, parent: "win" },
  { id: "list", label: "List", x: 224, y: 94, w: 50, depth: 1, parent: "win" },
  { id: "text", label: "Text(n)", x: 106, y: 142, w: 56, depth: 2, parent: "col", reactive: true },
  { id: "reset", label: "Reset", x: 174, y: 142, w: 52, depth: 2, parent: "col", reactive: true },
]

const NODE_MAP = new Map(NODES.map((n) => [n.id, n]))

/**
 * Side-by-side diagram showing what runs when state `n` changes:
 * 0.11 runs `view(ctx)` top-down across every node; 1.0 updates only the
 * two properties bound to `n`. One-shot ripple on click, never looping.
 */
export function EngineComparison() {
  const t = useT()
  const [count, setCount] = React.useState(1)
  const [pulseId, setPulseId] = React.useState(0)

  const increment = () => {
    setCount((c) => c + 1)
    setPulseId((id) => id + 1)
  }

  return (
    <figure className="viz-frame" aria-label="MyGo 0.11 immediate mode versus MyGo 1.0 signals when n changes">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b px-5 py-3">
        <span className="text-sm font-medium text-foreground">{t("When n changes")}</span>
        <button
          type="button"
          onClick={increment}
          className="rounded-md bg-foreground px-2.5 py-1 font-mono text-xs font-medium text-background transition-opacity hover:opacity-90 active:scale-[0.98]"
        >
          {t("Increment n ({count})", { count })}
        </button>
      </div>

      <div className="grid divide-y sm:grid-cols-2 sm:divide-x sm:divide-y-0">
        <div className="px-5 py-5">
          <div className="flex items-baseline justify-between text-xs">
            <span className="font-medium text-foreground">{t("0.11 · Immediate")}</span>
            <span className="font-mono text-amber-600 dark:text-amber-400">{t("6 / 6 nodes rebuild")}</span>
          </div>
          <TreeSvg mode="0.11" count={count} pulseId={pulseId} />
        </div>

        <div className="px-5 py-5">
          <div className="flex items-baseline justify-between text-xs">
            <span className="font-medium text-foreground">{t("1.0 · Signals")}</span>
            <span className="font-mono text-gopher-ink">{t("2 properties update")}</span>
          </div>
          <TreeSvg mode="1.0" count={count} pulseId={pulseId} />
        </div>
      </div>
    </figure>
  )
}

function TreeSvg({
  mode,
  count,
  pulseId,
}: {
  mode: "0.11" | "1.0"
  count: number
  pulseId: number
}) {
  const isImmediate = mode === "0.11"
  const sigX = 140
  const sigY = 180

  return (
    <svg viewBox="0 0 280 194" className="mx-auto mt-2 block h-auto w-full max-w-[300px] select-none" aria-hidden="true">
      {/* 0.11: top-down entry call view(ctx) */}
      {isImmediate && (
        <g>
          <text
            x={140}
            y={12}
            textAnchor="middle"
            dominantBaseline="central"
            className="fill-amber-600 font-mono text-[10px] font-medium dark:fill-amber-400"
          >
            view(ctx) ↓
          </text>
          <line
            x1={140}
            y1={20}
            x2={140}
            y2={34}
            strokeDasharray="3 3"
            className="stroke-amber-500/80 dark:stroke-amber-400/75"
            strokeWidth={1.4}
          />
        </g>
      )}

      {/* Structural tree edges */}
      {NODES.map((node) => {
        if (!node.parent) return null
        const p = NODE_MAP.get(node.parent)!
        return (
          <path
            key={`${p.id}-${node.id}`}
            d={`M ${p.x} ${p.y + 12} C ${p.x} ${(p.y + node.y) / 2}, ${node.x} ${(p.y + node.y) / 2}, ${node.x} ${node.y - 12}`}
            fill="none"
            strokeDasharray={isImmediate ? "3 3" : undefined}
            className={isImmediate ? "stroke-amber-500/75 dark:stroke-amber-400/70" : "stroke-border"}
            strokeWidth={isImmediate ? 1.4 : 1.15}
          />
        )
      })}

      {/* 1.0: signal(n) routing directly to bound leaves */}
      {!isImmediate && (
        <g>
          {NODES.filter((n) => n.reactive).map((target) => (
            <path
              key={`sig-${target.id}`}
              d={`M ${sigX} ${sigY - 10} C ${sigX} ${sigY - 22}, ${target.x} ${target.y + 22}, ${target.x} ${target.y + 12}`}
              fill="none"
              strokeDasharray="3 3"
              className="stroke-gopher"
              strokeWidth={1.4}
            />
          ))}
          <text
            x={sigX}
            y={sigY}
            textAnchor="middle"
            dominantBaseline="central"
            className="fill-gopher-ink font-mono text-[10px] font-medium"
          >
            signal n = {count}
          </text>
        </g>
      )}

      {/* Nodes */}
      {NODES.map((node) => {
        const hitSignal = !isImmediate && node.reactive
        const label = node.id === "text" ? `Text(${count})` : node.label
        return (
          <g key={node.id} transform={`translate(${node.x}, ${node.y})`}>
            {/* One-shot click ripple */}
            {pulseId > 0 && (isImmediate || hitSignal) && (
              <rect
                key={`pulse-${pulseId}`}
                x={-node.w / 2 - 3}
                y={-15}
                width={node.w + 6}
                height={30}
                rx={7}
                fill="none"
                className={isImmediate ? "stroke-amber-500 dark:stroke-amber-400" : "stroke-gopher"}
                strokeWidth={1.5}
                style={{
                  animation: "viz-pulse 0.65s ease-out forwards",
                  animationDelay: isImmediate ? `${node.depth * 80}ms` : "0ms",
                }}
              />
            )}
            <rect
              x={-node.w / 2}
              y={-12}
              width={node.w}
              height={24}
              rx={5}
              className={
                hitSignal
                  ? "fill-gopher/14 stroke-gopher"
                  : isImmediate
                    ? "fill-amber-500/12 stroke-amber-500/80 dark:fill-amber-400/12 dark:stroke-amber-400/75"
                    : "fill-background stroke-border"
              }
              strokeWidth={isImmediate || hitSignal ? 1.3 : 1.1}
            />
            <text
              x={0}
              y={0.5}
              textAnchor="middle"
              dominantBaseline="central"
              className={
                hitSignal
                  ? "fill-gopher-ink font-mono text-[10px] font-semibold"
                  : isImmediate
                    ? "fill-amber-700 font-mono text-[10px] font-medium dark:fill-amber-300"
                    : "fill-muted-foreground/70 font-mono text-[10px]"
              }
            >
              {label}
            </text>
          </g>
        )
      })}
    </svg>
  )
}
