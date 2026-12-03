// Writes the history the website's /contributors page draws: every commit
// of the repository, oldest first, with the files it added, changed and
// deleted, the lines it added and removed in each, and who made it, as
// GitHub knows them. .github/workflows/contributors.yml runs it every day
// and publishes the file on the contributors branch, which the page fetches:
//
//   bun scripts/contributors.ts [--ref HEAD] [--github egoist/mygo] [--out contributors.json]
//
// It needs the whole history (a clone with fetch-depth: 0). GitHub's API
// names the account behind each commit's email; it is asked with
// GITHUB_TOKEN, or gh's token, or without one, which GitHub allows 60 times
// an hour. Commits it doesn't know take their login from GitHub's noreply
// emails, or keep their author's name alone.
//
// The file: { repo, ref, authors: [{ name, login?, avatar?,
// bot? }], paths: [path], commits: [[time, author, subject, [path << 2 |
// op], [lines added], [lines removed]]] }, op 0 for a file added, 1 changed
// and 2 deleted. A rename deletes the old path and adds the new one, its
// lines counting for the new path.
import { spawnSync } from "node:child_process";
import { writeFileSync } from "node:fs";
import { parseArgs } from "node:util";

const { values: args } = parseArgs({
  options: {
    ref: { type: "string", default: "HEAD" },
    github: { type: "string", default: "egoist/mygo" },
    out: { type: "string", default: "contributors.json" },
  },
});

function git(...a: string[]): string {
  const r = spawnSync("git", a, { encoding: "utf8", maxBuffer: 1 << 30 });
  if (r.status !== 0) throw new Error(`git ${a.join(" ")}: ${r.stderr}`);
  return r.stdout;
}

/** The header of a record of git log -z, and what follows it. */
function split(rec: string): [string, string] {
  const z = rec.indexOf("\0");
  if (z < 0) return [rec.trim(), ""];
  return [rec.slice(0, z), rec.slice(z + 1).replace(/^\n/, "")];
}

const opAdd = 0;
const opChange = 1;
const opDelete = 2;

type Change = { path: string; op: number; added: number; removed: number };
type Commit = { sha: string; time: number; name: string; email: string; subject: string; changes: Change[] };

const sha = git("rev-parse", args.ref!).trim();
if (git("rev-parse", "--is-shallow-repository").trim() === "true") {
  throw new Error("a shallow clone has no history: fetch it whole (fetch-depth: 0)");
}

// What each commit did to which files, without merges: what a merge
// brings in, the commits before it did. -z keeps paths as they are.
const commits: Commit[] = [];
const bySha = new Map<string, Commit>();
for (const rec of git("log", "--reverse", "--no-merges", "-M", "-z", "--name-status", "--format=%x1e%H%x1f%at%x1f%aN%x1f%aE%x1f%s", sha)
  .split("\x1e")
  .slice(1)) {
  // -z ends the header with a NUL, and a newline comes before the files.
  const [header, body] = split(rec);
  const head = header.split("\x1f");
  const c: Commit = { sha: head[0]!, time: +head[1]!, name: head[2]!, email: head[3]!, subject: head[4]!, changes: [] };
  const parts = body.split("\0");
  for (let i = 0; i < parts.length; ) {
    const status = parts[i++]!.trim();
    if (!status) continue;
    const change = (path: string, op: number) => c.changes.push({ path, op, added: 0, removed: 0 });
    switch (status[0]) {
      case "R":
        change(parts[i++]!, opDelete);
        change(parts[i++]!, opAdd);
        break;
      case "C":
        i++;
        change(parts[i++]!, opAdd);
        break;
      default:
        change(parts[i++]!, status[0] === "A" ? opAdd : status[0] === "D" ? opDelete : opChange);
    }
  }
  commits.push(c);
  bySha.set(c.sha, c);
}

// The lines each commit added and removed in each file: "added\tremoved\t
// path", or for a rename "added\tremoved\t" then the old and the new path.
// Binary files count none.
for (const rec of git("log", "--no-merges", "-M", "-z", "--numstat", "--format=%x1e%H", sha).split("\x1e").slice(1)) {
  const [header, body] = split(rec);
  const c = bySha.get(header);
  if (!c) continue;
  const parts = body.split("\0");
  for (let i = 0; i < parts.length; i++) {
    const m = /^(-|\d+)\t(-|\d+)\t(.*)$/s.exec(parts[i]!);
    if (!m) continue;
    let path = m[3]!;
    if (path === "") {
      i += 2;
      path = parts[i]!;
    }
    const ch = c.changes.find((x) => x.path === path && x.op !== opDelete) ?? c.changes.find((x) => x.path === path);
    if (ch) {
      ch.added += m[1] === "-" ? 0 : +m[1]!;
      ch.removed += m[2] === "-" ? 0 : +m[2]!;
    }
  }
}

// GitHub's names for the commits' authors.
type GitHubAuthor = { login: string; avatar: string; bot: boolean };
const github = new Map<string, GitHubAuthor>();
if (args.github) {
  let token = process.env.GITHUB_TOKEN ?? "";
  if (!token) {
    const r = spawnSync("gh", ["auth", "token"], { encoding: "utf8" });
    if (r.status === 0) token = r.stdout.trim();
  }
  try {
    for (let page = 1; ; page++) {
      const res = await fetch(`https://api.github.com/repos/${args.github}/commits?sha=${sha}&per_page=100&page=${page}`, {
        headers: { Accept: "application/vnd.github+json", ...(token ? { Authorization: `Bearer ${token}` } : {}) },
      });
      if (!res.ok) throw new Error(`GitHub: ${res.status} ${res.statusText}`);
      const list = (await res.json()) as { sha: string; author: { login: string; avatar_url: string; type: string } | null }[];
      if (list.length === 0) break;
      for (const c of list) {
        if (c.author?.login) {
          github.set(c.sha, { login: c.author.login, avatar: c.author.avatar_url.replace(/[?&]v=4$/, ""), bot: c.author.type === "Bot" });
        }
      }
    }
  } catch (e) {
    console.warn(`${e}: logins from noreply emails alone`);
  }
}

// One author for each login, else each email: the commits of an email
// GitHub knows elsewhere join that login.
const noreply = /^(?:\d+\+)?([^@]+)@users\.noreply\.github\.com$/;
const emailLogin = new Map<string, GitHubAuthor>();
for (const c of commits) {
  const g = github.get(c.sha);
  if (g) emailLogin.set(c.email.toLowerCase(), g);
}

type Author = { name: string; login?: string; avatar?: string; bot?: boolean };
const authors: Author[] = [];
const authorIndex = new Map<string, number>();
function authorOf(c: Commit): number {
  const email = c.email.toLowerCase();
  let g = github.get(c.sha) ?? emailLogin.get(email);
  if (!g) {
    const m = noreply.exec(email);
    if (m) g = { login: m[1]!, avatar: `https://avatars.githubusercontent.com/${m[1]}`, bot: m[1]!.endsWith("[bot]") };
  }
  const key = g ? `login:${g.login.toLowerCase()}` : `email:${email}`;
  let i = authorIndex.get(key);
  if (i === undefined) {
    i = authors.length;
    authorIndex.set(key, i);
    const bot = !!g && (g.bot || g.login.endsWith("[bot]"));
    authors.push({ name: bot ? g!.login.replace(/\[bot\]$/, "") : c.name, login: g?.login, avatar: g?.avatar, bot: bot || undefined });
  }
  return i;
}

const paths: string[] = [];
const pathIndex = new Map<string, number>();
const history = {
  repo: args.github,
  ref: sha,
  authors,
  paths,
  commits: commits.map((c) => {
    const files: number[] = [];
    const added: number[] = [];
    const removed: number[] = [];
    for (const ch of c.changes) {
      let p = pathIndex.get(ch.path);
      if (p === undefined) {
        p = paths.length;
        pathIndex.set(ch.path, p);
        paths.push(ch.path);
      }
      files.push((p << 2) | ch.op);
      added.push(ch.added);
      removed.push(ch.removed);
    }
    // "fix(ui): … (#2135)" reads "fix(ui): … #2135".
    return [c.time, authorOf(c), c.subject.replace(/\s*\(#(\d+)\)$/, " #$1"), files, added, removed];
  }),
};

const json = JSON.stringify(history);
writeFileSync(args.out!, json);
console.log(`${args.out}: ${history.commits.length} commits by ${authors.length} authors, ${paths.length} paths, ${Math.round(json.length / 1024)} KB`);
