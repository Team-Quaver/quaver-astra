import { expect, test } from "bun:test"
import path from "node:path"
import { rewriteCliVersion } from "../website/src/lib/markdown-source"
import { fetchLatestMygoVersion, parseVersion, readLocalMygoVersion } from "../website/version"

const repoRoot = path.resolve(import.meta.dir, "..")

test("fetches the latest version from the GitHub Releases API", async () => {
  const requests: { url: string; headers: HeadersInit | undefined }[] = []
  const version = await fetchLatestMygoVersion({
    fallback: "0.0.1",
    env: { GITHUB_TOKEN: "secret-token" },
    fetch: async (url, init) => {
      requests.push({ url, headers: init?.headers })
      return new Response(JSON.stringify({ tag_name: "v1.2.3-beta.4" }), { status: 200 })
    },
  })
  expect(version).toBe("1.2.3-beta.4")
  expect(requests).toHaveLength(1)
  expect(requests[0]?.url).toBe("https://api.github.com/repos/egoist/mygo/releases/latest")
  expect((requests[0]?.headers as Record<string, string>)?.Authorization).toBe("Bearer secret-token")
})

test("falls back to the /releases/latest redirect when the API fails or rate-limits", async () => {
  const urls: string[] = []
  const version = await fetchLatestMygoVersion({
    fallback: "0.0.1",
    env: {},
    fetch: async (url, init) => {
      urls.push(url)
      if (url.startsWith("https://api.github.com/")) {
        return new Response("rate limit exceeded", { status: 403 })
      }
      expect(init?.redirect).toBe("manual")
      return new Response(null, {
        status: 302,
        headers: { Location: "https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.5" },
      })
    },
  })
  expect(version).toBe("1.0.0-beta.5")
  expect(urls).toEqual([
    "https://api.github.com/repos/egoist/mygo/releases/latest",
    "https://github.com/egoist/mygo/releases/latest",
  ])
})

test("ignores non-semver release tags and falls back to the local version when GitHub fails", async () => {
  const warnings: string[] = []
  const version = await fetchLatestMygoVersion({
    fallback: "1.0.0-beta.4",
    env: {},
    warn: (message) => warnings.push(message),
    fetch: async (url) => {
      if (url.startsWith("https://api.github.com/")) {
        return new Response(JSON.stringify({ tag_name: "native-libraries" }), { status: 200 })
      }
      throw new Error("network down")
    },
  })
  expect(version).toBe("1.0.0-beta.4")
  expect(warnings).toHaveLength(1)
  expect(warnings[0]).toContain("falling back to 1.0.0-beta.4")
})

test("throws when GitHub fails and no fallback is provided", async () => {
  await expect(
    fetchLatestMygoVersion({
      env: {},
      fetch: async () => {
        throw new Error("offline")
      },
    })
  ).rejects.toThrow("Failed to fetch latest MyGo version")
})

test("reads the local version from mygo.go and parses semver tags", () => {
  const local = readLocalMygoVersion(repoRoot)
  expect(local).toBeDefined()
  expect(parseVersion(`v${local}`)).toBe(local)
  expect(parseVersion("1.0.0")).toBe("1.0.0")
  expect(parseVersion("native-libraries")).toBeUndefined()
  expect(parseVersion(null)).toBeUndefined()
})

test("rewrites pinned cmd/mygo CLI versions in docs", () => {
  const input = [
    "go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.4 init my-app",
    "go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.4",
    "go get github.com/egoist/mygo@v1.0.0-beta.1",
  ].join("\n")
  expect(rewriteCliVersion(input, "1.0.0-beta.5")).toBe(
    [
      "go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.5 init my-app",
      "go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.5",
      "go get github.com/egoist/mygo@v1.0.0-beta.1",
    ].join("\n")
  )
  expect(rewriteCliVersion(input)).toBe(input)
})
