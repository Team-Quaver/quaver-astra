// Publishes the npm packages of a release: mygo-runtime, the official
// plugins' packages (@mygo-plugins/*), the platform
// packages of mygo-cli with freshly built binaries, then mygo-cli, which
// depends on them, once npm serves them. Versions already on npm are
// skipped, so a release that failed halfway can run again. Every release,
// betas too, becomes the latest dist-tag. Arguments go to npm publish, e.g. --dry-run or
// --provenance.
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { buildBinary, dir as cliDir, platformDir, version, writeManifests } from "../packages/cli/build.ts";
import { platforms } from "../packages/cli/index.js";
import { pluginPackages } from "./version.ts";

const root = join(import.meta.dir, "..");
const flags = process.argv.slice(2);

export interface ReleasePublisher {
  runtimeDir: string;
  pluginDirs: string[];
  cliDir: string;
  platforms: readonly string[];
  platformDir: (platform: string) => string;
  dryRun: boolean;
  version: () => Promise<string>;
  writeManifests: (v: string) => Promise<void>;
  buildBinary: (platform: string) => Promise<void>;
  publish: (pkg: string) => Promise<boolean>;
  waitUntilServed: (pkg: string) => Promise<void>;
}

/**
 * Publishes a release's npm packages. mygo-cli waits only on mygo-runtime and
 * its platform packages (what mygo-cli and mygo init depend on), so a plugin
 * package failing to publish does not hold back mygo-cli; returns false if any
 * package failed.
 */
export async function publishRelease(p: ReleasePublisher): Promise<boolean> {
  // npm serves a package minutes after accepting it (one to five for 0.2.11),
  // so each package goes out as soon as it can, alongside the others: the
  // runtime and the plugins while the binaries build, and each platform
  // package once its binary is built.
  await p.writeManifests(await p.version());
  const runtimePub = p.publish(p.runtimeDir);
  const pluginPubs = p.pluginDirs.map((dir) => p.publish(dir));
  const platformDirs: string[] = [];
  const platformPubs: Promise<boolean>[] = [];
  for (const platform of p.platforms) {
    await p.buildBinary(platform);
    const dir = p.platformDir(platform);
    platformDirs.push(dir);
    platformPubs.push(p.publish(dir));
  }
  const coreOk = (await Promise.all([runtimePub, ...platformPubs])).every(Boolean);
  let cliOk = false;
  if (coreOk) {
    // A package manager installs mygo-cli without the platform packages it
    // cannot fetch: bun then keeps them out of later installs while its lockfile
    // lacks them. The projects mygo init creates depend on mygo-runtime too.
    if (!p.dryRun) {
      for (const pkg of [p.runtimeDir, ...platformDirs]) await p.waitUntilServed(pkg);
    }
    cliOk = await p.publish(p.cliDir);
  }
  const pluginsOk = (await Promise.all(pluginPubs)).every(Boolean);
  return coreOk && cliOk && pluginsOk;
}

if (import.meta.main) {
  const ok = await publishRelease({
    runtimeDir: join(root, "packages", "runtime"),
    pluginDirs: pluginPackages.map((p) => join(root, p)),
    cliDir,
    platforms,
    platformDir,
    dryRun: flags.includes("--dry-run"),
    version,
    writeManifests,
    buildBinary,
    publish,
    waitUntilServed: async (pkg) => waitUntilServed(await manifest(pkg)),
  });
  if (!ok) process.exit(1);
}

async function manifest(pkg: string): Promise<{ name: string; version: string }> {
  return JSON.parse(await readFile(join(pkg, "package.json"), "utf8"));
}

/**
 * Publishes a package unless npm has its version, and reports whether that
 * went well. It prints npm's output once done, so that packages published
 * together don't mix theirs.
 */
async function publish(pkg: string): Promise<boolean> {
  const { name, version } = await manifest(pkg);
  const view = Bun.spawn(["npm", "view", `${name}@${version}`, "version"], { stderr: "ignore" });
  if ((await new Response(view.stdout).text()).trim() === version) {
    console.log(`${name}@${version} is already published`);
    return true;
  }
  const npm = Bun.spawn(["npm", "publish", "--access", "public", "--tag", "latest", ...flags], {
    cwd: pkg,
    stdout: "pipe",
    stderr: "pipe",
  });
  const [stdout, stderr, code] = await Promise.all([
    new Response(npm.stdout).text(),
    new Response(npm.stderr).text(),
    npm.exited,
  ]);
  process.stdout.write(stderr + stdout);
  if (code !== 0) console.error(`publishing ${name}@${version} failed`);
  return code === 0;
}

/** Waits until npm serves name@version to package managers. */
async function waitUntilServed({ name, version }: { name: string; version: string }): Promise<void> {
  const deadline = Date.now() + 10 * 60_000;
  for (;;) {
    try {
      const res = await fetch(`https://registry.npmjs.org/${name.replace("/", "%2f")}`, {
        // The abbreviated metadata package managers install from.
        headers: { accept: "application/vnd.npm.install-v1+json; q=1.0, application/json; q=0.8, */*" },
      });
      const doc = res.ok ? ((await res.json()) as { versions?: Record<string, unknown> }) : {};
      if (doc.versions?.[version]) return;
    } catch {}
    if (Date.now() > deadline) {
      console.error(`npm does not serve ${name}@${version}: run the release again later`);
      process.exit(1);
    }
    console.log(`waiting for npm to serve ${name}@${version}`);
    await Bun.sleep(10_000);
  }
}
