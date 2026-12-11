import { describe, expect, test } from "bun:test";
import { CallError, createRuntime } from "./runtime";
import type { Outgoing } from "./types";

type CallMsg = Extract<Outgoing, { t: "call" }>;

function setup() {
  const sent: Outgoing[] = [];
  const rt = createRuntime(
    { platform: "darwin", windowId: 7, version: "0.0.0-test", secret: "s", locale: "en", dir: "ltr" },
    (m) => sent.push(JSON.parse(m)),
  );
  return { sent, ...rt };
}

describe("call", () => {
  test("resolves with the reply for the current page", async () => {
    const { sent, runtime, internal } = setup();
    const p = runtime.call("Greeter.Greet", "bun", 1);
    const msg = sent[0] as CallMsg;
    expect(msg).toMatchObject({ t: "call", id: 1, m: "Greeter.Greet", a: ["bun", 1] });

    // A reply addressed to another page (stale token) is ignored.
    internal.receive({ t: "reply", id: 1, k: "stale", ok: true, v: "wrong" });
    internal.receive({ t: "reply", id: 1, k: msg.k, ok: true, v: "hello bun" });
    expect(await p).toBe("hello bun");
  });

  test("rejects with a CallError", async () => {
    const { sent, runtime, internal } = setup();
    const p = runtime.call("Files.Read", "/nope");
    const { id, k } = sent[0] as CallMsg;
    internal.receive([{ t: "reply", id, k, ok: false, e: "file not found" }]);
    const err = (await p.catch((e) => e)) as CallError;
    expect(err).toBeInstanceOf(CallError);
    expect(err.message).toBe("file not found");
    expect(err.method).toBe("Files.Read");
  });

  test("concurrent calls resolve independently", async () => {
    const { sent, runtime, internal } = setup();
    const a = runtime.call("A.Do");
    const b = runtime.call("B.Do");
    const [ma, mb] = sent as CallMsg[];
    internal.receive([
      { t: "reply", id: mb!.id, k: mb!.k, ok: true, v: "b" },
      { t: "reply", id: ma!.id, k: ma!.k, ok: true, v: "a" },
    ]);
    expect(await Promise.all([a, b])).toEqual(["a", "b"]);
  });

  test("window controls call built-in methods", () => {
    const { sent, runtime } = setup();
    runtime.window.minimize();
    runtime.window.setTitle("Hi");
    expect(sent.map((m) => (m as CallMsg).m)).toEqual(["mygo:window.Minimize", "mygo:window.SetTitle"]);
    expect((sent[1] as CallMsg).a).toEqual(["Hi"]);
  });

  test("window controls pass their arguments", () => {
    const { sent, runtime } = setup();
    runtime.window.setSize(800, 600);
    runtime.window.setPosition(10, 20);
    runtime.window.setFullScreen(true);
    runtime.window.setAlwaysOnTop(false);
    expect(sent.map((m) => [(m as CallMsg).m, (m as CallMsg).a])).toEqual([
      ["mygo:window.SetSize", [800, 600]],
      ["mygo:window.SetPosition", [10, 20]],
      ["mygo:window.SetFullScreen", [true]],
      ["mygo:window.SetAlwaysOnTop", [false]],
    ]);
  });

  test("a length of no whole DIP is rounded", () => {
    // A window's lengths are ints in Go, and a page that measures its own
    // title bar divides numbers: it gets the nearest whole DIP.
    const { sent, runtime } = setup();
    runtime.window.setSize(600.5, 400.4);
    runtime.window.setPosition(10.6, -20.5);
    expect(sent.map((m) => (m as CallMsg).a)).toEqual([
      [601, 400],
      [11, -20],
    ]);
  });

  test("a length that is not a finite number is refused", async () => {
    // JSON sends NaN and Infinity as null, which Go decodes as 0: a window
    // 0 wide. The bridge refuses them instead of sending anything.
    const { sent, runtime } = setup();
    await expect(runtime.window.setSize(Number.NaN, 400)).rejects.toThrow(TypeError);
    await expect(runtime.window.setSize(600, Number.POSITIVE_INFINITY)).rejects.toThrow(TypeError);
    await expect(runtime.window.setPosition("10" as unknown as number, 20)).rejects.toThrow(TypeError);
    await expect(runtime.window.setPosition(10, undefined as unknown as number)).rejects.toThrow(TypeError);
    expect(sent).toEqual([]);
  });

  test("bounds are read back as they are", () => {
    const { sent, runtime } = setup();
    runtime.window.getBounds();
    expect((sent[0] as CallMsg).m).toBe("mygo:window.GetBounds");
    expect((sent[0] as CallMsg).a).toEqual([]);
  });
});

describe("canceling a call", () => {
  type CancelMsg = Extract<Outgoing, { t: "cancel" }>;

  test("a signal tells Go that the call may be canceled", async () => {
    const { sent, runtime, internal } = setup();
    const ac = new AbortController();
    const p = runtime.callWith("Greeter.Greet", ["bun"], { signal: ac.signal });
    const msg = sent[0] as CallMsg;
    expect(msg).toMatchObject({ t: "call", id: 1, m: "Greeter.Greet", a: ["bun"], cancel: true });

    internal.receive({ t: "reply", id: msg.id, k: msg.k, ok: true, v: "hello bun" });
    expect(await p).toBe("hello bun");
    // A call without a signal is not canceled.
    runtime.call("Greeter.Greet", "bun");
    expect((sent[1] as CallMsg).cancel).toBeUndefined();
  });

  test("aborting tells Go to cancel the call and rejects with the reason", async () => {
    const { sent, runtime, internal } = setup();
    const ac = new AbortController();
    const p = runtime.callWith("Greeter.Greet", ["bun"], { signal: ac.signal });
    const msg = sent[0] as CallMsg;

    ac.abort("no time");
    const cancel = sent[1] as CancelMsg;
    expect(cancel).toMatchObject({ t: "cancel", id: msg.id, k: msg.k });
    expect(await p.catch((e) => e)).toBe("no time");

    // The reply of a canceled call is of no use.
    internal.receive({ t: "reply", id: msg.id, k: msg.k, ok: true, v: "hello bun" });
  });

  test("aborting ends pending channel reads", async () => {
    const { sent, runtime, internal } = setup();
    const ac = new AbortController();
    const ch = runtime.channel<string>();
    const iterator = ch[Symbol.asyncIterator]();
    const call = runtime.callWith("Logs.Tail", [ch], { signal: ac.signal }).catch((error) => error);
    const msg = sent[0] as CallMsg;
    const first = iterator.next();
    internal.receive({ t: "chan", k: msg.k, c: msg.a[0] as number, p: "started" });
    expect(await first).toEqual({ value: "started", done: false });
    const next = iterator.next();

    ac.abort("stopped");
    expect(await call).toBe("stopped");
    expect(ch.closed).toBe(true);
    expect(await next).toEqual({ value: undefined, done: true });
  });

  test("a signal that is aborted already rejects without calling Go", async () => {
    const { sent, runtime } = setup();
    const ac = new AbortController();
    ac.abort();
    await expect(runtime.callWith("Greeter.Greet", ["bun"], { signal: ac.signal })).rejects.toBeDefined();
    expect(sent.length).toBe(0);
  });
});

describe("events", () => {
  test("on / once / unsubscribe", () => {
    const { runtime, internal } = setup();
    const seen: unknown[] = [];
    const off = runtime.on("tick", (v) => seen.push(["on", v]));
    runtime.once("tick", (v) => seen.push(["once", v]));

    internal.receive({ t: "event", n: "tick", p: 1 });
    internal.receive({ t: "event", n: "tick", p: 2 });
    expect(seen).toEqual([
      ["on", 1],
      ["once", 1],
      ["on", 2],
    ]);

    off();
    internal.receive({ t: "event", n: "tick", p: 3 });
    expect(seen.length).toBe(3);
  });

  test("the same listener can subscribe twice", () => {
    const { runtime, internal } = setup();
    let n = 0;
    const fn = () => n++;
    const off1 = runtime.on("x", fn);
    runtime.on("x", fn);
    internal.receive({ t: "event", n: "x" });
    off1();
    internal.receive({ t: "event", n: "x" });
    expect(n).toBe(3);
  });
});

describe("channels", () => {
  type AckMsg = Extract<Outgoing, { t: "chan-ack" }>;
  type CloseMsg = Extract<Outgoing, { t: "chan-close" }>;

  test("stream values to onmessage, in order, until Go closes them", async () => {
    const { sent, runtime, internal } = setup();
    const got: unknown[] = [];
    let closed = 0;
    const ch = runtime.channel<number>((v) => got.push(v));
    ch.onclose = () => closed++;
    const p = runtime.call("Svc.Stream", "x", ch);
    const { id, k, a } = sent[0] as CallMsg;
    expect(a).toEqual(["x", 1]); // the channel goes as its id

    internal.receive([
      { t: "chan", c: 1, k, p: 1 },
      { t: "chan", c: 1, k: "stale", p: 99 },
      { t: "chan", c: 1, k, p: 2, a: 1 },
    ]);
    expect(got).toEqual([1, 2]);
    expect(sent[1]).toEqual({ t: "chan-ack", c: 1, k, n: 2 } satisfies AckMsg);

    internal.receive([
      { t: "chan", c: 1, k, end: true },
      { t: "reply", id, k, ok: true },
    ]);
    await p;
    expect(ch.closed).toBe(true);
    expect(closed).toBe(1);
    internal.receive({ t: "chan", c: 1, k, p: 3 }); // after the end
    expect(got).toEqual([1, 2]);
  });

  test("iterate values, including those that arrived first", async () => {
    const { sent, runtime, internal } = setup();
    const ch = runtime.channel<string>();
    runtime.call("Svc.Stream", ch);
    const { k } = sent[0] as CallMsg;
    internal.receive([
      { t: "chan", c: 1, k, p: "a" },
      { t: "chan", c: 1, k, p: "b", a: 1 },
    ]);
    expect(sent.length).toBe(1); // not taken yet: no acknowledgment
    const got: string[] = [];
    const loop = (async () => {
      for await (const v of ch) got.push(v);
    })();
    await Promise.resolve();
    expect(sent[1]).toMatchObject({ t: "chan-ack", n: 2 });
    internal.receive([
      { t: "chan", c: 1, k, p: "c" },
      { t: "chan", c: 1, k, end: true },
    ]);
    await loop;
    expect(got).toEqual(["a", "b", "c"]);
  });

  test("leaving the loop closes the channel", async () => {
    const { sent, runtime, internal } = setup();
    const ch = runtime.channel<number>();
    runtime.call("Svc.Stream", ch);
    const { k } = sent[0] as CallMsg;
    internal.receive([
      { t: "chan", c: 1, k, p: 1 },
      { t: "chan", c: 1, k, p: 2 },
    ]);
    for await (const v of ch) {
      if (v === 1) break;
    }
    expect(ch.closed).toBe(true);
    expect(sent[1]).toEqual({ t: "chan-close", c: 1, k } satisfies CloseMsg);
    // A closed channel can not be passed again.
    await expect(runtime.call("Svc.Stream", ch)).rejects.toThrow("one call");
  });

  test("onmessage and a waiting iterator both get their due", async () => {
    const { sent, runtime, internal } = setup();
    const ch = runtime.channel<number>();
    runtime.call("Svc.Stream", ch);
    const { k } = sent[0] as CallMsg;
    const it = ch[Symbol.asyncIterator]();
    const next = it.next();
    internal.receive({ t: "chan", c: 1, k, p: 1 });
    expect(await next).toEqual({ value: 1, done: false });
    const got: number[] = [];
    ch.onmessage = (v) => got.push(v);
    const pending = it.next();
    internal.receive([
      { t: "chan", c: 1, k, p: 2 },
      { t: "chan", c: 1, k, end: true },
    ]);
    expect(got).toEqual([2]);
    expect(await pending).toEqual({ value: undefined, done: true });
  });

  for (const failure of ["duplicate", "serialization"]) {
    test(`a channel can be used after ${failure} rejects before sending`, async () => {
      const { sent, runtime, internal } = setup();
      const got: unknown[] = [];
      const ch = runtime.channel((value) => got.push(value));
      const bad = failure === "duplicate"
        ? runtime.call("Svc.Stream", ch, ch)
        : runtime.call("Svc.Stream", ch, 1n);
      await expect(bad).rejects.toThrow();
      expect(sent).toHaveLength(0);
      expect(ch.closed).toBe(false);

      const pending = runtime.call("Svc.Stream", ch);
      const reply = pending.catch((err) => err);
      expect(sent).toHaveLength(1);
      const { id, k, a } = sent[0] as CallMsg;
      const channelID = a[0] as number;
      internal.receive([
        { t: "chan", c: channelID, k, p: "value" },
        { t: "chan", c: channelID, k, end: true },
        { t: "reply", id, k, ok: true },
      ]);
      expect(await reply).toBeUndefined();
      expect(got).toEqual(["value"]);
      expect(ch.closed).toBe(true);
    });
  }

  test("a failed call ends its channels", async () => {
    const { sent, runtime, internal } = setup();
    const ch = runtime.channel();
    const p = runtime.call("Svc.Missing", ch);
    const { id, k } = sent[0] as CallMsg;
    const done = (async () => {
      for await (const _ of ch);
    })();
    internal.receive({ t: "reply", id, k, ok: false, e: "method Svc.Missing is not bound" });
    await expect(p).rejects.toThrow("not bound");
    await done;
    expect(ch.closed).toBe(true);
  });
});

test("a page shown again fails the calls it left unanswered, and ends their channels", async () => {
  const { sent, runtime, internal, restored } = setup();
  const ch = runtime.channel();
  const abort = new AbortController();
  const a = runtime.call("Svc.Slow", ch);
  const b = runtime.callWith("Svc.Slow", [], { signal: abort.signal });
  const [ma, mb] = sent as CallMsg[];
  restored();
  const err = (await a.catch((e) => e)) as CallError;
  expect(err).toBeInstanceOf(CallError);
  expect(err.method).toBe("Svc.Slow");
  await expect(b).rejects.toThrow("the page was left");
  expect(ch.closed).toBe(true);

  // Their late replies, and a signal that aborts, are of no use.
  internal.receive([
    { t: "reply", id: ma!.id, k: ma!.k, ok: true, v: "late" },
    { t: "reply", id: mb!.id, k: mb!.k, ok: true, v: "late" },
  ]);
  abort.abort();
  expect(sent.length).toBe(2);

  // The page calls again as before.
  const c = runtime.call("Svc.Fast");
  const mc = sent[2] as CallMsg;
  expect(mc.id).toBe(3);
  internal.receive({ t: "reply", id: mc.id, k: mc.k, ok: true, v: "ok" });
  expect(await c).toBe("ok");
});

test("runtime object is frozen", () => {
  const { runtime } = setup();
  expect(runtime.platform).toBe("darwin");
  expect(runtime.windowId).toBe(7);
  expect(Object.isFrozen(runtime)).toBe(true);
  expect(Object.isFrozen(runtime.window)).toBe(true);
});

test("preferences are the latest Go told, before listeners hear them", () => {
  const { runtime, internal } = setup();
  expect(runtime.preferences).toEqual({
    accent: null,
    reduceMotion: false,
    reduceTransparency: false,
    highContrast: false,
    textScale: 1,
  });
  const p = { accent: "#ff8000", reduceMotion: true, reduceTransparency: true, highContrast: false, textScale: 1.5 };
  let seen: unknown;
  runtime.on("mygo:preferences", () => (seen = runtime.preferences));
  internal.receive({ t: "event", n: "mygo:preferences", p });
  expect(runtime.preferences).toEqual(p);
  expect(seen).toEqual(p);
});

describe("sources", () => {
  type PushMsg = Extract<Outgoing, { t: "src-push" }>;
  type EndMsg = Extract<Outgoing, { t: "src-end" }>;

  test("send values in order, close ends the sending, the reply closes the source", async () => {
    const { sent, runtime, internal } = setup();
    const src = runtime.source<number>();
    const p = runtime.call("Svc.Upload", "x", src);
    const { id, k, a } = sent[0] as CallMsg;
    expect(a).toEqual(["x", 1]); // the source goes as its id

    await src.send(1);
    await src.send(2);
    expect(sent[1]).toEqual({ t: "src-push", c: 1, k, p: 1 } satisfies PushMsg);
    expect(sent[2]).toEqual({ t: "src-push", c: 1, k, p: 2 } satisfies PushMsg);
    src.close();
    expect(sent[3]).toEqual({ t: "src-end", c: 1, k } satisfies EndMsg);
    expect(src.closed).toBe(true);
    await expect(src.send(3)).rejects.toThrow("closed");

    internal.receive({ t: "reply", id, k, ok: true, v: "saved" });
    expect(await p).toBe("saved");
    // A closed source can not be passed again.
    await expect(runtime.call("Svc.Upload", src)).rejects.toThrow("one call");
  });

  test("send before the call rejects", async () => {
    const { runtime } = setup();
    const src = runtime.source<number>();
    await expect(src.send(1)).rejects.toThrow("pass the source to a call");
  });

  test("a source serves one call", async () => {
    const { runtime } = setup();
    const src = runtime.source<number>();
    runtime.call("Svc.Upload", src);
    await expect(runtime.call("Svc.Upload", src)).rejects.toThrow("one call");
  });

  test("send waits while the method is behind, acknowledgments give room", async () => {
    const { sent, runtime, internal } = setup();
    const src = runtime.source<string>();
    const p = runtime.call("Svc.Upload", src);
    const { id, k } = sent[0] as CallMsg;
    const big = "x".repeat(700 << 10);
    await src.send(big);
    await src.send(big);
    let third = false;
    const t = src.send(big).then(() => {
      third = true;
    });
    await Promise.resolve();
    expect(third).toBe(false); // over a MiB unacknowledged
    expect(sent.filter((m) => m.t === "src-push").length).toBe(2);
    internal.receive({ t: "src-ack", c: 1, k: "stale", n: 2 });
    await Promise.resolve();
    expect(third).toBe(false);
    internal.receive({ t: "src-ack", c: 1, k, n: 2 });
    await t;
    expect(third).toBe(true);
    expect(sent.filter((m) => m.t === "src-push").length).toBe(3);
    src.close();
    internal.receive({ t: "reply", id, k, ok: true });
    await p;
  });

  test("short values count their envelope, not the messages around them", async () => {
    // Each value counts its text and 64, as Go counts it: a window holds
    // about 16,000 values of one character, not 350,000, and a page that
    // counted its whole messages would stall before Go acknowledged.
    const { sent, runtime, internal } = setup();
    const src = runtime.source<string>();
    runtime.call("Svc.Upload", src);
    const { k } = sent[0] as CallMsg;
    const pushes = () => sent.filter((m) => m.t === "src-push").length;
    const size = JSON.stringify("x").length + 64;
    const window = 1 << 20;
    const sends: Promise<void>[] = [];
    for (let i = 0; i < 30_000; i++) sends.push(src.send("x"));
    const first = Math.ceil(window / size);
    expect(pushes()).toBe(first);
    // Go acknowledges once it took half a window by the same count.
    const half = Math.ceil(window / 2 / size);
    internal.receive({ t: "src-ack", c: 1, k, n: half });
    expect(pushes()).toBe(first + half);
    internal.receive({ t: "src-ack", c: 1, k, n: 30_000 });
    expect(pushes()).toBe(30_000);
    for (const s of sends) await s;
  });

  test("Go closing the source rejects waiting sends", async () => {
    const { sent, runtime, internal } = setup();
    const src = runtime.source<string>();
    const p = runtime.call("Svc.Upload", src);
    const { id, k } = sent[0] as CallMsg;
    const big = "x".repeat(700 << 10);
    await src.send(big);
    await src.send(big);
    const t = src.send(big);
    internal.receive({ t: "src-close", c: 1, k });
    await expect(t).rejects.toThrow("closed");
    expect(src.closed).toBe(true);
    internal.receive({ t: "reply", id, k, ok: true });
    await p;
  });

  test("aborting the call rejects sends waiting for room", async () => {
    const { runtime } = setup();
    const src = runtime.source<string>();
    const controller = new AbortController();
    const p = runtime.callWith("Svc.Upload", [src], { signal: controller.signal });
    const big = "x".repeat(700 << 10);
    await src.send(big);
    await src.send(big);
    const t = src.send(big);
    controller.abort();
    await expect(t).rejects.toThrow("closed");
    await expect(p).rejects.toThrow();
    expect(src.closed).toBe(true);
  });

  test("close ends the sending after the values waiting for room", async () => {
    const { sent, runtime, internal } = setup();
    const src = runtime.source<string>();
    const p = runtime.call("Svc.Upload", src);
    const { id, k } = sent[0] as CallMsg;
    const sends = ["a", "b", "c", "d"].map((v) => src.send(v.repeat(700 << 10)));
    src.close();
    expect(src.closed).toBe(true);
    await expect(src.send("late")).rejects.toThrow("closed");

    // What Go was told: each value by its first letter, and the end.
    const told = () => sent.slice(1).map((m) => (m.t === "src-push" ? (m.p as string)[0] : m.t));
    expect(told()).toEqual(["a", "b"]);
    internal.receive({ t: "src-ack", c: 1, k, n: 1 });
    expect(told()).toEqual(["a", "b", "c"]);
    internal.receive({ t: "src-ack", c: 1, k, n: 2 });
    expect(told()).toEqual(["a", "b", "c", "d", "src-end"]);
    await Promise.all(sends);

    // Acknowledgments of the last values do not end it again.
    internal.receive({ t: "src-ack", c: 1, k, n: 4 });
    expect(told()).toEqual(["a", "b", "c", "d", "src-end"]);
    internal.receive({ t: "reply", id, k, ok: true });
    await p;
  });

  for (const over of ["src-close", "reply", "abort"] as const) {
    test(`values waiting after close are rejected by ${over}`, async () => {
      const { sent, runtime, internal } = setup();
      const src = runtime.source<string>();
      const controller = new AbortController();
      const p = runtime.callWith("Svc.Upload", [src], { signal: controller.signal });
      p.catch(() => {});
      const { id, k } = sent[0] as CallMsg;
      const big = "x".repeat(700 << 10);
      await src.send(big);
      await src.send(big);
      const t = src.send(big);
      let rejected: unknown;
      t.catch((e) => (rejected = e));
      src.close();
      await Promise.resolve();
      expect(rejected).toBeUndefined(); // still waiting for room

      if (over === "src-close") internal.receive({ t: "src-close", c: 1, k });
      else if (over === "reply") internal.receive({ t: "reply", id, k, ok: true });
      else controller.abort();
      await expect(t).rejects.toThrow("closed");
      // A late acknowledgment sends neither the value nor an end.
      internal.receive({ t: "src-ack", c: 1, k, n: 2 });
      expect(sent.filter((m) => m.t === "src-push").length).toBe(2);
      expect(sent.some((m) => m.t === "src-end")).toBe(false);
    });
  }
});

describe("locale", () => {
  test("comes from the configuration, then from the event", () => {
    const { runtime, internal } = setup();
    expect(runtime.locale).toBe("en");
    expect(runtime.dir).toBe("ltr");
    const seen: unknown[] = [];
    runtime.on("mygo:locale", (p) => seen.push(p));
    internal.receive({ t: "event", n: "mygo:locale", p: { locale: "ar", dir: "rtl" } });
    expect(seen).toEqual([{ locale: "ar", dir: "rtl" }]);
    expect(runtime.locale).toBe("ar");
    expect(runtime.dir).toBe("rtl");
    // A payload that is no language changes nothing.
    internal.receive({ t: "event", n: "mygo:locale", p: 7 });
    expect(runtime.locale).toBe("ar");
    expect(seen.length).toBe(1);
  });

  test("the language the page has tells no listener", () => {
    const { runtime, internal } = setup();
    const seen: string[] = [];
    runtime.on<{ locale: string }>("mygo:locale", (p) => seen.push(p.locale));
    // As the page loads, Go tells it the language its configuration has.
    internal.receive({ t: "event", n: "mygo:locale", p: { locale: "en", dir: "ltr" } });
    expect(seen).toEqual([]);
    internal.receive({ t: "event", n: "mygo:locale", p: { locale: "ja", dir: "ltr" } });
    internal.receive({ t: "event", n: "mygo:locale", p: { locale: "ja", dir: "ltr" } });
    expect(seen).toEqual(["ja"]);
  });
});
