// The public types are those of the mygo-runtime package.
import type { Direction, Platform } from "../../runtime/src/types";
import type { ContextTarget } from "./context-menu";
import type { FitLimits } from "./fit-content";

export type {
  CallOptions,
  Channel,
  Direction,
  LocaleChange,
  Platform,
  Runtime,
  Source,
  ThemePreferences,
  WindowControls,
} from "../../runtime/src/types";

/** Configuration injected by the Go side in front of the bridge. */
export interface BridgeConfig {
  platform: Platform;
  windowId: number;
  version: string;
  /** Prefixes every message, so Go can tell ours from other frames'. */
  secret: string;
  /** Property of window for the public runtime. Defaults to "mygo". */
  runtimeName?: string;
  /** The language the app shows, e.g. "zh-Hans", and its direction. */
  locale: string;
  dir: Direction;
  /** The limits of a window that takes its content's size (FitContent), in
   * CSS pixels; absent for other windows. */
  fit?: FitLimits;
  /** Where the bridge posts its messages with fetch (ipc.ts), on macOS
   * with WebKit before 622; absent where it posts them to the script message
   * handler. */
  ipc?: IPCConfig;
  /**
   * Where the app serves a browser tab of `mygo dev`, such as "/__mygo/":
   * the page runs in a regular browser rather than in a window.
   */
  endpoint?: string;
}

/** Posting with fetch to the web view's handler of MyGo's schemes. */
export interface IPCConfig {
  /** The schemes MyGo serves in the window: a page on one posts to path
   * on its own origin. */
  schemes: string[];
  /** The path messages are posted to. */
  path: string;
  /** The origin pages of other schemes post to, MyGo's frontend's. */
  origin: string;
}

/** Messages posted from the page to Go. */
export type Outgoing =
  /** A call of the method m, whose reply has the id; cancel tells that
   * the page may cancel it with a signal. */
  | { t: "call"; id: number; k: string; m: string; a: unknown[]; cancel?: boolean }
  /** The page cancels the call with the id. */
  | { t: "cancel"; id: number; k: string }
  /** Channel c took the values up to the n-th. */
  | { t: "chan-ack"; c: number; k: string; n: number }
  | { t: "chan-close"; c: number; k: string }
  /** A value p of source c, which the method receives. */
  | { t: "src-push"; c: number; k: string; p: unknown }
  /** The page ended source c: no more values. */
  | { t: "src-end"; c: number; k: string }
  | { t: "dom-ready" }
  /** The page's theme color changed: #rrggbbaa, or "" for none. */
  | { t: "theme-color"; v: string }
  /** The size of the content of a window that takes it (FitContent), in CSS
   * pixels, scrollbars included. */
  | { t: "content-size"; w: number; h: number; sw: number; sh: number }
  | { t: "drag" }
  | { t: "dblclick" }
  /** A context menu opens at x, y, in CSS pixels of the viewport, on what
   * the rest tells (ContextTarget). */
  | ({ t: "context-menu"; x: number; y: number } & ContextTarget);

/** Messages delivered from Go to the page. */
export type Incoming =
  | { t: "event"; n: string; p?: unknown }
  | { t: "reply"; id: number; k: string; ok: boolean; v?: unknown; e?: string }
  /** A value p of channel c, which asks for an acknowledgment with a, or its end. */
  | { t: "chan"; c: number; k: string; p?: unknown; a?: 1; end?: true }
  /** The method took the values of source c up to the n-th. */
  | { t: "src-ack"; c: number; k: string; n: number }
  /** The method closed source c: send rejects from then on. */
  | { t: "src-close"; c: number; k: string };
