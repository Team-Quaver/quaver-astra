import { describe, expect, test } from "bun:test";
import { type BrowserDeps, browserTransport, type EventSourceLike, RETRY_MS } from "./browser";

/** A browser whose requests, event stream and timers the test drives. */
function fakeBrowser() {
  const requests: { url: string; init: RequestInit; settle: (ok: boolean) => void }[] = [];
  const sources: (EventSourceLike & { url: string; closed: boolean })[] = [];
  const received: unknown[][] = [];
  const timers: (() => void)[] = [];
  let reloads = 0;
  const deps: BrowserDeps = {
    fetch: (url, init) =>
      new Promise((resolve, reject) => {
        requests.push({ url, init, settle: (ok) => (ok ? resolve({ ok: true }) : reject(new TypeError("refused"))) });
      }),
    EventSource: class {
      onmessage: ((e: { data: string }) => void) | null = null;
      onerror: (() => void) | null = null;
      closed = false;
      constructor(readonly url: string) {
        sources.push(this);
      }
      close() {
        this.closed = true;
      }
    },
    receive: (m) => received.push(m),
    reload: () => reloads++,
    setTimeout: (fn, ms) => {
      expect(ms).toBe(RETRY_MS);
      timers.push(fn);
    },
  };
  return { deps, requests, sources, received, timers, reloads: () => reloads };
}

const tick = () => new Promise((r) => setTimeout(r, 0));

describe("browserTransport", () => {
  test("posts messages in order, a request at a time, a line each", async () => {
    const b = fakeBrowser();
    const t = browserTransport("/__mygo/", "s1", b.deps);
    t.post("a");
    t.post("b");
    t.post("c");
    expect(b.requests.map((r) => [r.url, r.init.body])).toEqual([["/__mygo/post?s=s1", "a"]]);
    b.requests[0]?.settle(true);
    await tick();
    expect(b.requests.map((r) => r.init.body)).toEqual(["a", "b\nc"]);
  });

  test("delivers the batches the app sends", () => {
    const b = fakeBrowser();
    browserTransport("/__mygo/", "s1", b.deps);
    expect(b.sources[0]?.url).toBe("/__mygo/events?s=s1");
    b.sources[0]?.onmessage?.({ data: '[{"t":"event","n":"x","p":1}]' });
    expect(b.received).toEqual([[{ t: "event", n: "x", p: 1 }]]);
  });

  test("reloads once the app is back", async () => {
    const b = fakeBrowser();
    const t = browserTransport("/__mygo/", "s1", b.deps);
    b.sources[0]?.onerror?.();
    b.sources[0]?.onerror?.(); // once
    expect(b.sources[0]?.closed).toBe(true);
    t.post("lost"); // the app is gone
    expect(b.requests).toHaveLength(0);
    expect(b.timers).toHaveLength(1);
    b.timers.shift()?.();
    expect(b.requests[0]?.url).toBe("/__mygo/ping");
    b.requests[0]?.settle(false); // not yet
    await tick();
    expect(b.reloads()).toBe(0);
    b.timers.shift()?.();
    b.requests[1]?.settle(true);
    await tick();
    expect(b.reloads()).toBe(1);
  });
});
