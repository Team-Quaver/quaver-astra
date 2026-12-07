import { createServerFn } from "@tanstack/react-start"
import { staticFunctionMiddleware } from "@tanstack/start-static-server-functions"

import { loadHome } from "@/lib/home.server"

/** The code windows of the home page's rows. */
export type SnippetId =
  | "counter"
  | "test"
  | "service"
  | "page"
  | "channel"
  | "events"
  | "menu"
  | "tray"
  | "dialogs"
  | "config"
  | "updates"
  | "build"
  | "phones"
  | "web"
  | "skills"
  | "automation"

export interface HomeData {
  /** Each snippet's code, highlighted as HTML. */
  snippets: Record<SnippetId, string>
}

export const getHome = createServerFn({ method: "GET" })
  .middleware([staticFunctionMiddleware])
  .handler(() => loadHome())
