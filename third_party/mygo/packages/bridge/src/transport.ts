import { fetchTransport, ipcURL } from "./ipc";
import type { IPCConfig } from "./types";

/** How a page posts to Go: WebKit's message handler, Android's, or WebView2's. */
export interface Transport {
  /** Posts a message; an urgent one may overtake those waiting (ipc.ts). */
  post(message: string, urgent?: boolean): void;
  /** Posts File objects along with a message (WebView2). */
  postWithFiles?(message: string, files: FileList): void;
  /** The page is left, or shows again from the back-forward cache. */
  hide?(): void;
  show?(): void;
}

/** Where a browser tab of `mygo dev` finds its transport (browser-tab.ts),
 * which the bridge takes when its configuration names an endpoint. */
export const BROWSER_TRANSPORT = Symbol.for("mygo.browser");

/** The page's way to Go, or null outside a MyGo window. With ipc, WebKit's
 * messages go with fetch (ipc.ts), as the bridge's do on older WebKit. */
export function transport(w: any, ipc?: IPCConfig): Transport | null {
  const handler = w.webkit?.messageHandlers?.mygo;
  if (handler) {
    const post = (m: string) => handler.postMessage(m);
    const url = ipc && typeof fetch === "function" ? ipcURL(ipc, w.location) : null;
    return url ? fetchTransport(url, post) : { post };
  }
  // Android's web view: the host's JavaScript interface.
  const android = w.mygoAndroid;
  if (android) return { post: (m) => android.postMessage(m) };
  const webview = w.chrome?.webview;
  if (!webview) return null;
  return {
    post: (m) => webview.postMessage(m),
    postWithFiles: webview.postMessageWithAdditionalObjects
      ? (m, files) => webview.postMessageWithAdditionalObjects(m, files)
      : undefined,
  };
}
