import type { Continue, LearnUnit } from "@/api/types"

export const LEARN_LINE = "Courses you may take. Each Range Unit launches a Range of your own."
export const ARENA_LINE = "CTFs: solve them on Ranges of your own, and climb their Scoreboards."

export const RANKS = ["E", "D", "C", "B", "A", "S", "S+"]
/** The hardest of these Ranks, which stands for them all; empty when there is none. */
export const topRank = (ranks: (string | undefined)[]) => RANKS.filter((r) => ranks.includes(r)).at(-1) ?? ""

/** The id of a publisher AU's row on its Course page, which Continue scrolls to: its launch opens a window. */
export const auRow = (au: number) => `au-${au}`

/** Where a Course is taken: a CTF in the Arena, any other in Learn. An address of the other site leads to the right one. */
export const courseHref = (slug: string, style?: string) => `${style === "ctf" ? "/arena" : "/courses"}/${encodeURIComponent(slug)}`

/**
 * Where Continue, or a unit of the outline, leads: every unit to its own page, and a publisher's AU to its row on the
 * Course page, whose Open (or Review) launches it into a window of its own: the row's id, or its Review's. A Range Unit
 * shows its cost there before Launch; any other activity opens at once, so its link carries the version it was made for
 * (version, else the Continue's own), and the page opens nothing of another. review opens it in Review.
 */
export function unitHref(course: string | { slug: string; style: string }, u: Pick<Continue, "kind" | "au"> & { unit?: string; key?: string; version?: number }, review = false, version = u.version) {
  const key = u.unit ?? u.key ?? ""
  const at = typeof course === "string" ? courseHref(course) : courseHref(course.slug, course.style)
  const q = new URLSearchParams()
  if (u.kind === "publisher") {
    if (version && key) { q.set("v", String(version)); q.set("unit", key) }
    return `${at}${q.size ? `?${q}` : ""}#${auRow(u.au ?? 0)}${review ? "-review" : ""}`
  }
  if (u.kind !== "range" && review) q.set("mode", "Review")
  if (u.kind !== "range" && version) q.set("v", String(version))
  return `${at}/${encodeURIComponent(key)}${q.size ? `?${q}` : ""}`
}

/** What a unit of a Course is, in words. */
export const KIND_WORD: Record<string, string> = { page: "Page", knowledge_check: "Knowledge check", quiz: "Quiz", flashcards: "Flashcards", range: "Range Unit", publisher: "Publisher activity", block: "Block" }

/** The units of a Course's outline: its Range Units and the AUs the Course player or a publisher's site plays, in order. */
export const outlineUnits = (us: LearnUnit[]) => us.filter((u) => u.kind === "range" || u.au !== undefined)

/** One stretch of a Course page in authored order: a page to read, or consecutive outline units of one block. */
export type Segment<T> = { page: T } | { block: string; blockId: string; units: T[] }

/**
 * A Course's units in authored order as the page shows them: each page to read where it was written, and
 * between them the outline's units, grouped while they sit in the same block (by its ID: two blocks of one title are
 * two blocks).
 */
export function segments<T extends Pick<LearnUnit, "kind" | "au" | "block" | "blockId">>(us: T[]): Segment<T>[] {
  const out: Segment<T>[] = []
  for (const u of us) {
    if (u.kind !== "range" && u.au === undefined) {
      if (u.kind === "page") out.push({ page: u })
      continue
    }
    const id = u.blockId ?? u.block ?? ""
    const last = out[out.length - 1]
    if (last && "units" in last && last.blockId === id) last.units.push(u)
    else out.push({ block: u.block ?? "", blockId: id, units: [u] })
  }
  return out
}

const VERB: Record<string, string> = { Passed: "pass", Completed: "complete", CompletedAndPassed: "complete and pass", CompletedOrPassed: "complete or pass" }

const thisOne = (style: string) => (style === "exam" ? "this Exam" : style === "ctf" ? "this CTF" : "this Course")

/** "a", "a and b", "a, b and c". */
export function listOf(xs: string[]) {
  return xs.length < 2 ? (xs[0] ?? "") : `${xs.slice(0, -1).join(", ")} and ${xs[xs.length - 1]}`
}

/**
 * What passes a Course, in words, from its units' own rules (moveOn): each counted unit with what it takes, in order;
 * "" when nothing counts. A Range Unit passes on its Checks.
 */
export function requirements(us: Pick<LearnUnit, "kind" | "au" | "title" | "moveOn" | "satisfied">[], style: string) {
  const what = thisOne(style)
  const counted = us.filter((u) => u.satisfied !== undefined && (u.kind === "range" || u.au !== undefined))
  if (counted.length === 0) return ""
  const verbs = counted.map((u) => (u.kind === "range" ? "pass" : VERB[u.moveOn ?? ""] ?? "pass"))
  if (verbs.every((v) => v === verbs[0])) return `To pass ${what}, ${verbs[0]} ${listOf(counted.map((u) => u.title))}.`
  return `To pass ${what}: ${listOf(counted.map((u, i) => `${verbs[i]} ${u.title}`))}.`
}

/**
 * Why a unit that counts toward nothing is there, in words, for its player: practice in an Exam, a CTF or a Course,
 * and what does count when only Range Units do.
 */
export function practiceLine(style: string, us: Pick<LearnUnit, "kind" | "au" | "satisfied">[]) {
  const what = thisOne(style)
  const counted = us.filter((u) => u.satisfied !== undefined && (u.kind === "range" || u.au !== undefined))
  if (counted.length > 0 && counted.every((u) => u.kind === "range")) return `It counts toward nothing in ${what}: only its Range ${counted.length === 1 ? "Unit counts" : "Units count"}.`
  return `It counts toward nothing in ${what}.`
}

/** The fewest points a Range Unit passes at, as the grader decides it (Reaches in internal/catalog/activity.go): their share
 * reaches the pass mark, as it is or rounded to the whole percent. A mark of 1 takes them all. */
export function passAt(passMark = 1, total: number) {
  if (passMark >= 1) return total
  const reaches = (n: number) => Math.max((100 * n) / total, Math.round((100 * n) / total)) >= passMark * 100 - 1e-9
  let n = Math.max(1, Math.ceil(passMark * total - 1e-9))
  while (n > 1 && reaches(n - 1)) n--
  return n
}

/** One line on what a Range Unit asks: its own summary, else the first plain paragraph of its instructions, else its Blueprint's description. */
export function summaryOf(u: LearnUnit) {
  if (u.summary) return u.summary
  const para = (u.text ?? "")
    .split(/\n\s*\n/)
    .map((p) => p.trim())
    .find((p) => p && !/^(#|[-*+>|] |\d+\. |```|!\[|[=-]{3,}$|<)/.test(p) && !/\n[=-]{3,}$/.test(p))
  const plain = para
    ?.replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/(\*\*|__|\*|_|`)(\S(?:.*?\S)?)\1/g, "$2")
    .replace(/\s+/g, " ")
  const line = plain || u.blueprint?.description || "Launch the Range and follow the instructions."
  return line.length > 200 ? line.slice(0, 199).trimEnd() + "…" : line
}

/** A Course's Range Units, in order: its units of kind range, whatever else has a key. */
export const rangeUnits = (us: LearnUnit[]) => us.filter((u) => u.kind === "range")

/** Minutes as people say them: 45 min, 1 h 30 min. */
export function duration(m: number) {
  return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h${m % 60 ? ` ${m % 60} min` : ""}`
}

export const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? "" : "s"}`

type Tone = "ok" | "warn" | "bad" | "dim" | "info"

/** A Course's style as its badge writes it, with the badge's tone. */
export function styleBadge(style: string): [string, Tone] {
  return style === "ctf" ? ["CTF", "ok"] : style === "exam" ? ["Exam", "warn"] : ["Course", "dim"]
}

/** Where a person's sitting of an Exam stands, in words, with its tone. */
export function examState(state: string): [string, Tone] {
  return state === "scheduled" ? ["Scheduled", "dim"] : state === "review" ? ["Waiting for review", "warn"]
    : state === "passed" ? ["Passed", "ok"] : state === "failed" ? ["Failed", "bad"] : ["Open", "info"]
}

/** Where a person stands in a Course, in words, with its tone. */
export const STANDING: Record<string, [string, "ok" | "warn" | "dim"]> = {
  passed: ["Passed", "ok"], in_progress: ["In progress", "warn"], not_started: ["Not started", "dim"],
}

/** How many Submits a Range Unit of an Exam has left. */
export function submitsLeft(u: Pick<LearnUnit, "submits" | "submitsUsed">) {
  return Math.max(0, (u.submits ?? 1) - (u.submitsUsed ?? 0))
}

/** What a learner may report a unit as. */
export const REPORT: Record<string, string> = { unclear: "It is unclear", wrong: "It is wrong", outdated: "It is out of date" }
