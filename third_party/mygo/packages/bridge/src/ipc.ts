// Posting to Go with fetch, through the web view's handler of MyGo's URL
// schemes, rather than through WebKit's script message handler.
//
// WebKit before 622 (Safari 26, which older macOS gets with Safari's
// updates) turns the body of every script message into an Objective-C
// object with JavaScriptCore on the app's main thread, which registers
// that thread with the garbage collector of a VM in the app's process. The collector scans the stacks of the threads it knows
// from threads of its own, and the main thread of a Go app runs Go code on
// goroutine stacks, outside the stack the collector expects: when a
// collection catches it there, the app dies (#3131). A request to a scheme
// handler reaches Go as bytes, with no JavaScriptCore in the app's process.

import type { IPCConfig } from "./types";

/** Posts the bridge's messages, which must hold no newline. */
export interface IPCTransport {
  /** Posts a message in order with the others. Urgent messages, which
   * tell of the user's input that Go acts on before the web view goes on
   * (a context menu, a drag, a drop), are posted at once instead, out of
   * order with the messages waiting. */
  post(message: string, urgent?: boolean): void;
}

/** The URL a page at location posts its messages to: the path on its own
 * origin when MyGo serves its scheme, else the path on MyGo's frontend
 * origin; null for pages that keep the script message handler. */
export function ipcURL(cfg: IPCConfig, location: { protocol: string; origin: string }): string | null {
  const scheme = location.protocol.replace(/:$/, "").toLowerCase();
  if (cfg.schemes.includes(scheme) && location.origin && location.origin !== "null") {
    return location.origin + cfg.path;
  }
  // A page of another origin, as a dev server's, reaches the frontend's
  // scheme (no-cors: Go reads the body, and the page needs no answer).
  // Pages of secure sites cannot load an insecure scheme's URLs: they keep
  // the script message handler.
  if (scheme === "http" || scheme === "about" || scheme === "file") return cfg.origin + cfg.path;
  return null;
}

/**
 * Posts messages with fetch to url, one request at a time, so that Go gets
 * them in order: the messages posted while a request is under way go
 * together in the next one, a line each. When fetch fails, as when the
 * page's Content Security Policy does not allow url, the messages go to
 * fallback, which then takes all of them.
 */
export function fetchTransport(
  url: string,
  fallback: (message: string) => void,
  doFetch: (url: string, init: RequestInit) => Promise<unknown> = (u, i) => fetch(u, i),
): IPCTransport & { /** The page is left: post at once. */ hide(): void; /** The page shows again. */ show(): void } {
  let queue: string[] = [];
  let busy = false;
  let failed = false;
  let hidden = false;

  const request = (messages: string[]) =>
    doFetch(url, {
      method: "POST",
      body: messages.join("\n"),
      mode: "no-cors",
      credentials: "omit",
      cache: "no-store",
    });

  const fail = (messages: string[]) => {
    failed = true;
    const rest = queue;
    queue = [];
    for (const m of [...messages, ...rest]) {
      try {
        fallback(m);
      } catch {
        // The page is being torn down.
      }
    }
  };

  const send = () => {
    if (busy || failed || queue.length === 0) return;
    const batch = queue;
    queue = [];
    busy = true;
    request(batch).then(
      () => {
        busy = false;
        send();
      },
      () => {
        busy = false;
        // A page being left may have had its request canceled after Go got
        // it: posting it again could deliver it twice.
        if (!hidden) fail(batch);
      },
    );
  };

  // Messages posted at once, out of the queue, fall back on their own.
  const now = (messages: string[]) => {
    request(messages).catch(() => {
      if (!hidden && !failed) fail(messages);
    });
  };

  return {
    post(message, urgent) {
      if (failed) return fallback(message);
      // A page being left may not get the answer of the request under way:
      // what it posts now goes at once, with what waits.
      if (urgent || hidden) {
        const waiting = hidden ? queue.splice(0) : [];
        now([...waiting, message]);
        return;
      }
      queue.push(message);
      send();
    },
    hide() {
      hidden = true;
      if (queue.length > 0 && !failed) now(queue.splice(0));
    },
    show() {
      hidden = false;
      send();
    },
  };
}
