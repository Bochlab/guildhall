import type { FileChange, Project, ProjectDetail, ProjectProgress, Release } from "@/api/types"
import { lineDiff } from "./lineDiff"

/** The one path of a project, in order. */
export const STEPS = ["Draft", "Check", "Test run", "Review", "Published"] as const
export type Step = 0 | 1 | 2 | 3 | 4

const OPEN = ["testing", "review", "approved"]
/** Whether a release is still on its way: tested, reviewed, or approved and not live yet. */
export const isOpen = (r: Pick<Release, "state">) => OPEN.includes(r.state)

/** Where a project is on its path. Without a release on its way it is a draft, unless its newest revision is the one
 * published. */
export function stepOf(p: Pick<Project, "state" | "revision" | "releaseRevision">): Step {
  if (p.state === "testing") return 2
  if (p.state === "review" || p.state === "approved") return 3
  return (p.state === "published" || p.state === "retired") && p.releaseRevision === p.revision ? 4 : 0
}

/** A release's state in words, with the tone of its badge. */
export const STATE: Record<string, [string, "ok" | "warn" | "bad" | "info" | "dim"]> = {
  testing: ["Testing", "info"], review: ["In review", "warn"], approved: ["Approved, not live yet", "warn"],
  published: ["Published", "ok"], returned: ["Sent back", "bad"], replaced: ["Replaced", "dim"],
  past: ["Was live", "dim"], retired: ["Retired", "dim"],
}

/** Whether a project's page shows what the server has now. */
export function isNewest(d: ProjectDetail, now: ProjectProgress) {
  const of = (x: ProjectProgress) => JSON.stringify([x.project, x.commentChanges, x.problem, x.tests.map((t) => [t.unit, t.at, t.state, t.rangeId])])
  const r = d.releases.find((r) => r.id === d.project.releaseId)
  return of({ project: d.project, commentChanges: d.commentChanges, problem: r?.problem ?? "", tests: r?.tests ?? [] }) === of(now)
}

/** The Range Units of a Course's release: those with a test run, and those the server says have no passed one. */
export function unitsOf(r: Pick<Release, "tests" | "untested">): string[] {
  const missing = /have no passed test run: (.+)$/.exec(r.untested)?.[1].split(", ") ?? []
  return [...new Set([...r.tests.map((t) => t.unit), ...missing])].sort()
}

/** Whether a file of a Range design is code that runs on the Ludus host: a role, a collection or a template. */
export const runsOnHost = (kind: string, path: string) =>
  kind === "design" && (/(^|\/)(roles|collections|templates)\//.test(path) || /(^|\/)requirements\.ya?ml$/.test(path))

/** The changed files as a reviewer reads them: what runs on the Ludus host first. */
export const reviewOrder = (kind: string, changes: FileChange[]) =>
  [...changes].sort((a, b) => Number(runsOnHost(kind, b.path)) - Number(runsOnHost(kind, a.path)) || a.path.localeCompare(b.path))

export const fileUrl = (project: number, revision: number, path: string) =>
  `/api/forge/projects/${project}/files/${revision}/${path.split("/").map(encodeURIComponent).join("/")}`

/** The largest file the page shows and edits. */
export const MAX_TEXT = 256 << 10

/** A file's bytes as text; undefined when they are not text. A byte order mark stays, so saving keeps it. */
export function textOf(b: ArrayBuffer): string | undefined {
  try {
    const t = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(b)
    return t.includes("\0") ? undefined : t
  } catch {
    return undefined
  }
}

/** Each line with how it ends; the last one has no end. */
const linesOf = (s: string) => s.split("\n").map((l, i, all): { text: string; end?: string } =>
  i === all.length - 1 ? { text: l } : l.endsWith("\r") ? { text: l.slice(0, -1), end: "\r\n" } : { text: l, end: "\n" })

/** The text of a field, which only has \n, with the line ends of was, the file as stored. A line that stays or moves
 * keeps its own end; a changed one takes that of the line it replaces, and a new one that of the line above. */
export function withEndings(text: string, was: string) {
  if (!was.includes("\r\n")) return text
  const old = linesOf(was)
  const out: { text: string; end?: string; was?: string }[] = []
  // The ends of the lines that did not stay where they were, by their text.
  const moved = new Map<string, string[]>()
  let at = 0, added: typeof out = [], removed: typeof old = []
  const pair = () => {
    added.forEach((l, i) => { l.was = removed[i]?.end })
    added = []
    removed = []
  }
  for (const d of lineDiff(old.map((l) => l.text).join("\n") + "\n", text + "\n", 1e6)) { // at each key: less work than a diff to look at
    if (d.op === "+") { added.push({ text: d.text }); out.push(added.at(-1)!); continue }
    const line = old[at++]
    if (d.op === " ") { pair(); out.push(line); continue }
    removed.push(line)
    if (line.end) moved.set(line.text, [...(moved.get(line.text) ?? []), line.end])
  }
  pair()
  let above = old[0].end
  return out.map((l, i) => {
    if (i === out.length - 1) return l.text
    above = l.end ?? moved.get(l.text)?.shift() ?? l.was ?? above
    return l.text + above
  }).join("")
}

/** Text as the API takes a file: UTF-8 in base64. */
export function fileOf(text: string) {
  let s = ""
  for (const b of new TextEncoder().encode(text)) s += String.fromCharCode(b)
  return btoa(s)
}

/** A release that is tested, reviewed, approved and not live, or sent back: not finished. */
export const unfinished = (p: Pick<Project, "state">) => p.state === "returned" || OPEN.includes(p.state)

/** The step of a project's path where its unfinished release is worked on. */
export const releaseStep = (p: Pick<Project, "state">) => (p.state === "testing" ? "test-run" : "review")

export const KIND: Record<string, string> = { course: "Course", design: "Range design" }

export const projectPath = (id: number) => `/forge/projects/${id}`

/** Where a project is on its path, in words. */
export const stateOf = (p: Project) => (p.state === "approved" || p.state === "retired" ? STATE[p.state][0] : STEPS[stepOf(p)])

/** Words as lower-case letters and digits joined by dashes, without accents: for a key, a short name or a file name. */
export const plain = (words: string) => words.normalize("NFKD").replace(/\p{M}/gu, "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "")
