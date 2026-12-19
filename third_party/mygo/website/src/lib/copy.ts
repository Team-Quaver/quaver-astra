import * as React from "react"

/** How long a copy button shows its check mark. */
export const copiedFor = 1500

/**
 * Copies text to the clipboard, and says whether it did: with the Clipboard
 * API, or else as a selection, for pages the API is not given to, such as
 * those served over plain HTTP from another machine.
 */
export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {}
  const area = document.createElement("textarea")
  area.value = text
  area.setAttribute("readonly", "")
  area.style.cssText = "position:fixed;top:0;left:0;opacity:0;pointer-events:none"
  document.body.append(area)
  area.select()
  try {
    return document.execCommand("copy")
  } catch {
    return false
  } finally {
    area.remove()
  }
}

/**
 * Marks an element copied, by its data-copied attribute, for copiedFor
 * after its last copy.
 */
export function markCopied(el: HTMLElement) {
  window.clearTimeout(timers.get(el))
  el.dataset.copied = ""
  timers.set(
    el,
    window.setTimeout(() => delete el.dataset.copied, copiedFor)
  )
}

const timers = new WeakMap<HTMLElement, number>()

/** Whether a button just copied, and the function that copies: true for copiedFor after the last copy. */
export function useCopy() {
  const [copied, setCopied] = React.useState(false)
  const timer = React.useRef<number | undefined>(undefined)
  React.useEffect(() => () => window.clearTimeout(timer.current), [])
  const copy = React.useCallback(async (text: string) => {
    if (!(await copyText(text))) return
    setCopied(true)
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => setCopied(false), copiedFor)
  }, [])
  return [copied, copy] as const
}
