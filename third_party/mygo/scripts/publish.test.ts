import { expect, test } from "bun:test";
import { publishRelease, type ReleasePublisher } from "./publish.ts";

function makePublisher(overrides: Partial<ReleasePublisher> = {}) {
  const published: string[] = [];
  const waited: string[] = [];
  const built: string[] = [];
  let wroteVersion = "";
  const publisher: ReleasePublisher = {
    runtimeDir: "/repo/packages/runtime",
    pluginDirs: ["/repo/plugins/fetch", "/repo/plugins/sqlite"],
    cliDir: "/repo/packages/cli",
    platforms: ["darwin-arm64", "linux-x64"],
    platformDir: (p) => `/repo/packages/cli/npm/${p}`,
    dryRun: false,
    version: async () => "1.0.0-beta.14",
    writeManifests: async (v) => {
      wroteVersion = v;
    },
    buildBinary: async (p) => {
      built.push(p);
    },
    publish: async (pkg) => {
      published.push(pkg);
      return true;
    },
    waitUntilServed: async (pkg) => {
      waited.push(pkg);
    },
    ...overrides,
  };
  return { publisher, published, waited, built, getWroteVersion: () => wroteVersion };
}

test("publishes mygo-cli even when an optional plugin package fails", async () => {
  const { publisher, published, waited } = makePublisher({
    publish: async (pkg) => {
      published.push(pkg);
      return pkg !== "/repo/plugins/sqlite";
    },
  });

  const ok = await publishRelease(publisher);

  expect(ok).toBe(false);
  expect(published).toContain("/repo/packages/cli");
  expect(waited).toEqual([
    "/repo/packages/runtime",
    "/repo/packages/cli/npm/darwin-arm64",
    "/repo/packages/cli/npm/linux-x64",
  ]);
});

test("holds back mygo-cli when a platform package or mygo-runtime fails", async () => {
  for (const failing of ["/repo/packages/runtime", "/repo/packages/cli/npm/linux-x64"]) {
    const { publisher, published, waited } = makePublisher({
      publish: async (pkg) => {
        published.push(pkg);
        return pkg !== failing;
      },
    });

    const ok = await publishRelease(publisher);

    expect(ok).toBe(false);
    expect(published).not.toContain("/repo/packages/cli");
    expect(waited).toEqual([]);
  }
});

test("publishes everything and waits for runtime and platform packages before mygo-cli", async () => {
  const events: string[] = [];
  const { publisher, getWroteVersion } = makePublisher({
    publish: async (pkg) => {
      events.push(`publish:${pkg}`);
      return true;
    },
    waitUntilServed: async (pkg) => {
      events.push(`wait:${pkg}`);
    },
  });

  const ok = await publishRelease(publisher);

  expect(ok).toBe(true);
  expect(getWroteVersion()).toBe("1.0.0-beta.14");
  const cliIndex = events.indexOf("publish:/repo/packages/cli");
  expect(cliIndex).toBeGreaterThan(events.indexOf("wait:/repo/packages/runtime"));
  expect(cliIndex).toBeGreaterThan(events.indexOf("wait:/repo/packages/cli/npm/darwin-arm64"));
  expect(cliIndex).toBeGreaterThan(events.indexOf("wait:/repo/packages/cli/npm/linux-x64"));
});

test("skips waitUntilServed on dry runs", async () => {
  const { publisher, published, waited } = makePublisher({ dryRun: true });

  const ok = await publishRelease(publisher);

  expect(ok).toBe(true);
  expect(waited).toEqual([]);
  expect(published).toContain("/repo/packages/cli");
});
