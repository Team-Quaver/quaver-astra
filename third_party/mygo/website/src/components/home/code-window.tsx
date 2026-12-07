import { CheckIcon, CopyIcon, FileCodeIcon, TerminalIcon } from "lucide-react"
import * as React from "react"

import { useCopy } from "@/lib/copy"
import { useT } from "@/lib/i18n"
import { cn } from "@/lib/utils"

/**
 * Code in a window of an editor: the file's name and a copy button over its
 * lines, numbered but for a terminal's. html is Shiki's.
 */
export function CodeWindow({ file, html, terminal = false, className }: { file: string; html: string; terminal?: boolean; className?: string }) {
  const t = useT()
  const body = React.useRef<HTMLDivElement>(null)
  const [copied, copy] = useCopy()
  const Icon = terminal ? TerminalIcon : FileCodeIcon
  return (
    <figure className={cn("code-window", className)}>
      <figcaption className="code-window-header">
        <Icon aria-hidden className="size-3.5 shrink-0" />
        <span className="min-w-0 truncate">{file}</span>
        <button
          type="button"
          aria-label={t("Copy code")}
          data-copied={copied ? "" : undefined}
          onClick={() => void copy(body.current?.querySelector("pre")?.textContent ?? "")}
          className="copy-button"
        >
          <CopyIcon aria-hidden className="icon-copy" />
          <CheckIcon aria-hidden className="icon-check" />
        </button>
      </figcaption>
      <div ref={body} className={cn("code-window-body", !terminal && "numbered")} dangerouslySetInnerHTML={{ __html: html }} />
    </figure>
  )
}
