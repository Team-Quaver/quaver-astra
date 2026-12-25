// The transport of a browser tab that `mygo dev` serves the app to
// (devbrowser.go in package mygo): the tab posts its messages with fetch,
// as the bridge does on older WebKit (ipc.ts), and hears Go's as
// server-sent events, each the array of messages a window's page gets in
// __mygo.receive.

import { fetchTransport } from "./ipc";
import type { Transport } from "./transport";

/** What the transport needs from the browser, which tests replace. */
export interface BrowserDeps {
  fetch: (url: string, init: RequestInit) => Promise<{ ok: boolean }>;
  EventSource: new (url: string) => EventSourceLike;
  receive: (messages: unknown[]) => void;
  reload: () => void;
  setTimeout: (fn: () => void, ms: number) => unknown;
}

export interface EventSourceLike {
  onmessage: ((e: { data: string }) => void) | null;
  onerror: (() => void) | null;
  close(): void;
}

/** How often a tab whose app went away checks whether it is back. */
export const RETRY_MS = 500;

/**
 * Connects a tab to the app at endpoint (such as "/__mygo/") as session,
 * and returns its transport. When the app goes away, as `mygo dev`
 * rebuilds it, the tab reloads once it is back: the new process knows
 * nothing of this page.
 */
export function browserTransport(endpoint: string, session: string, deps: BrowserDeps): Transport {
  const q = `?s=${encodeURIComponent(session)}`;
  let gone = false;
  const events = new deps.EventSource(`${endpoint}events${q}`);
  events.onmessage = (e) => deps.receive(JSON.parse(e.data));
  events.onerror = () => {
    if (gone) return;
    gone = true;
    events.close();
    console.info("[mygo] lost the app; this page reloads once it is back");
    const retry = () =>
      deps
        .fetch(`${endpoint}ping`, { method: "GET", cache: "no-store" })
        .then((r) => (r.ok ? deps.reload() : deps.setTimeout(retry, RETRY_MS)))
        .catch(() => deps.setTimeout(retry, RETRY_MS));
    deps.setTimeout(retry, RETRY_MS);
  };
  // What fails to post is lost with the app, which the tab reloads for.
  const post = fetchTransport(`${endpoint}post${q}`, () => {}, deps.fetch);
  return {
    post: (m, urgent) => {
      if (!gone) post.post(m, urgent);
    },
    hide: post.hide,
    show: post.show,
  };
}
