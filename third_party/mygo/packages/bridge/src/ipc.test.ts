import { describe, expect, test } from "bun:test";
import { fetchTransport, ipcURL } from "./ipc";

const cfg = { schemes: ["app", "mygo"], path: "/__mygo/ipc", origin: "mygo://localhost" };

describe("ipcURL", () => {
  test("a page of a scheme MyGo serves posts to its own origin", () => {
    expect(ipcURL(cfg, { protocol: "app:", origin: "app://localhost" })).toBe("app://localhost/__mygo/ipc");
    expect(ipcURL(cfg, { protocol: "mygo:", origin: "mygo://localhost" })).toBe("mygo://localhost/__mygo/ipc");
  });
  test("a dev server's page, a loaded string and a file post to the frontend's origin", () => {
    expect(ipcURL(cfg, { protocol: "http:", origin: "http://localhost:5173" })).toBe("mygo://localhost/__mygo/ipc");
    expect(ipcURL(cfg, { protocol: "about:", origin: "null" })).toBe("mygo://localhost/__mygo/ipc");
    expect(ipcURL(cfg, { protocol: "file:", origin: "null" })).toBe("mygo://localhost/__mygo/ipc");
  });
  test("a secure site's page keeps the script message handler", () => {
    expect(ipcURL(cfg, { protocol: "https:", origin: "https://example.com" })).toBeNull();
  });
});

/** A fetch whose requests the test settles one by one. */
function fakeFetch() {
  const requests: { url: string; body: string; keepalive: boolean; settle: (ok: boolean) => void }[] = [];
  const doFetch = (url: string, init: RequestInit) =>
    new Promise<unknown>((resolve, reject) => {
      requests.push({
        url,
        body: String(init.body),
        keepalive: init.keepalive === true,
        settle: (ok) => (ok ? resolve(undefined) : reject(new TypeError("blocked"))),
      });
    });
  return { requests, doFetch };
}

const tick = () => new Promise((r) => setTimeout(r, 0));

describe("fetchTransport", () => {
  test("sends one request at a time, the messages posted meanwhile together, in order", async () => {
    const { requests, doFetch } = fakeFetch();
    const fallback: string[] = [];
    const t = fetchTransport("app://localhost/__mygo/ipc", (m) => fallback.push(m), doFetch);
    t.post("a");
    t.post("b");
    t.post("c");
    expect(requests.map((r) => r.body)).toEqual(["a"]);
    requests[0]!.settle(true);
    await tick();
    expect(requests.map((r) => r.body)).toEqual(["a", "b\nc"]);
    expect(requests[1]!.url).toBe("app://localhost/__mygo/ipc");
    requests[1]!.settle(true);
    await tick();
    expect(requests.length).toBe(2);
    expect(fallback).toEqual([]);
  });

  test("urgent messages go at once, ahead of those waiting", () => {
    const { requests, doFetch } = fakeFetch();
    const t = fetchTransport("u", () => {}, doFetch);
    t.post("a");
    t.post("b");
    t.post("menu", true);
    expect(requests.map((r) => r.body)).toEqual(["a", "menu"]);
  });

  test("a failed request falls back, in order, for good", async () => {
    const { requests, doFetch } = fakeFetch();
    const fallback: string[] = [];
    const t = fetchTransport("u", (m) => fallback.push(m), doFetch);
    t.post("a");
    t.post("b");
    requests[0]!.settle(false);
    await tick();
    expect(fallback).toEqual(["a", "b"]);
    t.post("c");
    expect(fallback).toEqual(["a", "b", "c"]);
    expect(requests.length).toBe(1);
  });

  test("a page being left posts at once and does not post twice", async () => {
    const { requests, doFetch } = fakeFetch();
    const fallback: string[] = [];
    const t = fetchTransport("u", (m) => fallback.push(m), doFetch);
    t.post("a");
    t.post("b");
    t.hide();
    expect(requests.map((r) => r.body)).toEqual(["a", "b"]);
    t.post("c");
    expect(requests.map((r) => r.body)).toEqual(["a", "b", "c"]);
    // Requests canceled as the page goes may have reached Go.
    for (const r of requests) r.settle(false);
    await tick();
    expect(fallback).toEqual([]);
    // Back from the back-forward cache, it queues again.
    t.show();
    t.post("d");
    t.post("e");
    expect(requests.map((r) => r.body)).toEqual(["a", "b", "c", "d"]);
    // WebKit takes only requests with keepalive from a page being left.
    expect(requests.map((r) => r.keepalive)).toEqual([false, true, true, false]);
  });

  test("what a page being left posts beyond the 64 KB of keepalive falls back", () => {
    const { requests, doFetch } = fakeFetch();
    const fallback: string[] = [];
    const t = fetchTransport("u", (m) => fallback.push(m), doFetch);
    t.hide();
    const half = "é".repeat(16 << 10); // 32 KB in UTF-8
    t.post(half);
    t.post(half + "!");
    t.post(half);
    expect(requests.map((r) => r.body)).toEqual([half, half]);
    expect(fallback).toEqual([half + "!"]);
    t.show();
    t.hide();
    t.post(half);
    expect(requests.length).toBe(3);
    expect(fallback.length).toBe(1);
  });

  test("posts with the browser's fetch, whatever the page puts in its place", () => {
    const { requests, doFetch } = fakeFetch();
    const own = globalThis.fetch;
    let wrapped = 0;
    try {
      globalThis.fetch = doFetch as typeof fetch;
      const t = fetchTransport("u", () => {});
      globalThis.fetch = (() => {
        wrapped++;
        return new Promise(() => {});
      }) as unknown as typeof fetch;
      t.post("a");
    } finally {
      globalThis.fetch = own;
    }
    expect(requests.map((r) => r.body)).toEqual(["a"]);
    expect(wrapped).toBe(0);
  });
});
