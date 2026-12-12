import type * as React from "react"

import { DataDemo } from "./data-demo"
import { EngineComparison } from "./engine-comparison"
import { FrameBenchmarks } from "./frame-benchmarks"
import { FrameworkComparison } from "./framework-comparison"
import { LinuxVulkan } from "./linux-vulkan"
import { WindowFootprint } from "./window-footprint"

/** Interactive visualizations embedded in the MyGo 1.0 beta release post. */
export const release10Embeds: Record<string, React.ReactNode> = {
  "engine-comparison": <EngineComparison />,
  "data-demo": <DataDemo />,
  "perf-1-0": <FrameBenchmarks />,
  "footprint-1-0": <WindowFootprint />,
  "frameworks-1-0": <FrameworkComparison />,
  "linux-vulkan-1-0": <LinuxVulkan />,
}
