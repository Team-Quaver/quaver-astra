// The latest MyGo release version, fetched from GitHub at build time so the
// website shows the current release regardless of mygo.go in the branch being
// built. Falls back to mygo.go when GitHub cannot be reached.

import fs from "node:fs"
import path from "node:path"

const defaultRepo = "egoist/mygo"
const semver = /^v?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]*[0-9A-Za-z])?)$/
const releaseTag = /\/releases\/tag\/([^/?#]+)$/

export interface FetchVersionOptions {
  /** Repository in "owner/name" form. Defaults to "egoist/mygo". */
  repo?: string
  /** Version to use if GitHub cannot be reached. */
  fallback?: string
  /** Per-request timeout in milliseconds. Defaults to 5000. */
  timeoutMs?: number
  /** Environment variables checked for GITHUB_TOKEN / GH_TOKEN. */
  env?: Record<string, string | undefined>
  /** Custom fetch implementation, for tests. */
  fetch?: (input: string, init?: RequestInit) => Promise<Response>
  /** Warning logger when falling back, for tests. */
  warn?: (message: string) => void
}

/** Reads `const Version = "..."` from mygo.go in repoDir. */
export function readLocalMygoVersion(repoDir: string): string | undefined {
  const source = fs.readFileSync(path.join(repoDir, "mygo.go"), "utf8")
  return /const Version = "([^"]+)"/.exec(source)?.[1]
}

/** Extracts a bare semver string (without a leading "v") from a tag or version. */
export function parseVersion(raw: unknown): string | undefined {
  if (typeof raw !== "string") return undefined
  return semver.exec(raw.trim())?.[1]
}

/**
 * Fetches the latest MyGo release version from GitHub. Tries the Releases API
 * first, then the /releases/latest redirect (which has no API rate limit), and
 * falls back to `options.fallback` if both fail.
 */
export async function fetchLatestMygoVersion(options: FetchVersionOptions = {}): Promise<string> {
  const repo = options.repo ?? defaultRepo
  const timeoutMs = options.timeoutMs ?? 5_000
  const env = options.env ?? process.env
  const doFetch = options.fetch ?? globalThis.fetch
  const warn = options.warn ?? ((message: string) => console.warn(message))

  const errors: string[] = []

  // 1. GitHub Releases API (official endpoint; uses a token when available).
  try {
    const headers: Record<string, string> = {
      Accept: "application/vnd.github+json",
      "User-Agent": "mygo-website",
    }
    const token = env.GITHUB_TOKEN || env.GH_TOKEN
    if (token) headers.Authorization = `Bearer ${token}`

    const res = await doFetch(`https://api.github.com/repos/${repo}/releases/latest`, {
      headers,
      signal: AbortSignal.timeout(timeoutMs),
    })
    if (res.ok) {
      const data = (await res.json()) as { tag_name?: unknown }
      const version = parseVersion(data.tag_name)
      if (version) return version
      errors.push(`GitHub API returned unexpected tag_name: ${JSON.stringify(data.tag_name)}`)
    } else {
      errors.push(`GitHub API returned ${res.status}`)
    }
  } catch (err) {
    errors.push(`GitHub API failed: ${err instanceof Error ? err.message : String(err)}`)
  }

  // 2. /releases/latest redirect (avoids unauthenticated API rate limits on shared runners).
  try {
    const res = await doFetch(`https://github.com/${repo}/releases/latest`, {
      redirect: "manual",
      headers: { "User-Agent": "mygo-website" },
      signal: AbortSignal.timeout(timeoutMs),
    })
    const target = res.headers.get("location") ?? res.url
    const tag = target ? releaseTag.exec(target)?.[1] : undefined
    const version = parseVersion(tag ? decodeURIComponent(tag) : undefined)
    if (version) return version
    errors.push(`GitHub redirect returned ${res.status} without a release tag`)
  } catch (err) {
    errors.push(`GitHub redirect failed: ${err instanceof Error ? err.message : String(err)}`)
  }

  if (options.fallback) {
    warn(`Failed to fetch latest MyGo version (${errors.join("; ")}); falling back to ${options.fallback}`)
    return options.fallback
  }
  throw new Error(`Failed to fetch latest MyGo version: ${errors.join("; ")}`)
}
