import type { Runtime } from "./types";

/** Older bridges and test doubles expose only window.mygo. */
export function pageRuntime(): Runtime | undefined {
  const page = globalThis as { __mygo?: { runtime?: Runtime }; mygo?: Runtime };
  return page.__mygo?.runtime ?? page.mygo;
}
