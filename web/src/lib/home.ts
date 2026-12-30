import type { CampaignProgress, CampaignReceipt, CampaignStep, MyAssignment } from "@/api/types"
import { courseHref } from "./course"
import { day } from "./format"

/**
 * The Course a Campaign is at for the person: the first one it opens that they have not passed, else the
 * last one it opens, to review; none while it opens none they may see.
 */
export function campaignAt(a: Pick<MyAssignment, "steps">) {
  const open = (a.steps ?? []).filter((s) => !s.locked && s.slug)
  return open.find((s) => s.status !== "passed") ?? open.at(-1)
}

/**
 * Where a member stands in a Campaign, for staff, from the same progress their Home shows them:
 * finished, its window closed or not open yet with Courses left, waiting on a result, or the Course they open next
 * (at, with the version their evidence is of). A closed window and unfinished work are told apart.
 */
export function campaignNext(c: Pick<CampaignProgress, "steps" | "stepsDone" | "status" | "waiting" | "opensLater" | "receipt">, w: { open: boolean; opensOn: string; closesOn: string }):
  { label: string; tone: "ok" | "warn" | "bad" | "dim"; text: string; at?: CampaignStep } {
  const n = c.steps.length
  const at = campaignAt(c)
  if (c.receipt) return { label: "Finished", tone: "ok", text: `${completedText(c.receipt)}.`, at }
  if (c.status === "passed") return { label: "Finished", tone: "ok", text: `All ${n} Courses count.`, at }
  if (c.opensLater) return { label: `Opens ${day(w.opensOn)}`, tone: "dim", text: c.waiting || "Its window has not opened yet.", at }
  if (!w.open) return { label: "Window closed", tone: "bad", text: `Closed on ${day(w.closesOn)} with ${n - c.stepsDone} of ${n} Courses left. ${c.waiting || "This Campaign no longer allows launches."}`, at }
  if (c.waiting) return { label: "Waiting", tone: "warn", text: c.waiting, at }
  const started = c.stepsDone > 0 || c.steps.some((s) => s.status && s.status !== "not_started")
  const label = started ? "In progress" : "Not started"
  const tone = started ? "warn" : "dim"
  if (!at) return { label, tone, text: "No Course is open to them yet.", at }
  return { label, tone, text: `Next: ${at.status === "passed" ? "review" : "open"} ${at.title} (Course ${at.position}${at.version ? `, v${at.version}` : ""})`, at }
}

/**
 * A Campaign's completion receipt in words: the local day it was completed and the version of each Course,
 * as Home and staff both say it.
 */
export function completedText(r: CampaignReceipt) {
  return `Completed ${day(r.completedAt)} on ${r.versions.map((v, i) => `Course ${i + 1} v${v}`).join(", ")}`
}

/** What opens the locked Course at position: passing those before it, from the first the person has not passed. */
export function unlocks(steps: CampaignStep[], position: number) {
  const from = Math.min(steps.find((s) => s.status !== "passed")?.position ?? 1, position - 1)
  return from === position - 1 ? `Opens once you pass Course ${from}` : `Opens once you pass Courses ${from} to ${position - 1}`
}

/** The Campaign that a Course on Home belongs to, with its place in it: "Shared folders, Course 3 of 5". */
export function campaignOf(assigned: MyAssignment[], slug: string) {
  for (const a of assigned) {
    const s = a.receipt || !a.open ? undefined : a.steps?.find((x) => x.slug === slug && !x.locked)
    if (s) return { id: a.id, title: a.title, place: `Course ${s.position} of ${a.steps!.length}` }
  }
}

/** Where an Assignment's Course or Blueprint is opened; a Campaign has a page of its own. */
export function hrefOf(a: Pick<MyAssignment, "id" | "kind" | "slug"> & { style?: string }) {
  return a.kind === "campaign" ? `/campaigns/${a.id}` : a.kind === "blueprint" ? `/ranges?launch=${a.slug}` : courseHref(a.slug, a.style)
}

/**
 * Home's Assigned list, one entry per Course or Blueprint: every grant of it together, the open ones first,
 * in the order the list came. An Exam's sittings stay apart, as each is its own sitting.
 */
export function byCourse(assigned: MyAssignment[]): MyAssignment[][] {
  const out = new Map<string, MyAssignment[]>()
  for (const a of assigned) {
    // An Exam's sittings and each Campaign stay apart, as each is its own.
    const k = a.kind === "campaign" ? `campaign:${a.id}` : a.style === "exam" ? `exam:${a.id}` : `${a.kind}:${a.release ?? a.slug}`
    out.set(k, [...(out.get(k) ?? []), a])
  }
  return [...out.values()].map((g) => [...g.filter((a) => a.open), ...g.filter((a) => !a.open)])
}

/**
 * The grants of one entry as they count together, however many Classes ask for it: with the earliest due date still ahead
 * alone, and past due only once none is ahead. One that has closed goes while another is open or opens later.
 */
export function asOne(g: MyAssignment[], today: string): MyAssignment[] {
  const lives = (a: MyAssignment) => a.open || a.opensOn > today
  const ahead = g.map((a) => a.dueOn).filter((d) => d >= today).sort()[0]
  const due = ahead ?? g.filter((a) => a.pastDue).map((a) => a.dueOn).sort().at(-1)
  return g.filter((a) => lives(a) || !g.some(lives)).map((a) => a.dueOn === due ? a : { ...a, dueOn: "", pastDue: false })
}

/** The days that count for an Assignment still to be done: when it opens, else when it is due and when it closes. */
function datesOf(a: Pick<MyAssignment, "opensOn" | "dueOn" | "closesOn" | "pastDue">, today: string) {
  if (a.opensOn > today) return [{ day: a.opensOn, what: "opens" }]
  return [
    ...(a.dueOn && (a.dueOn >= today || a.pastDue) ? [{ day: a.dueOn, what: a.pastDue ? "was due" : "due" }] : []),
    ...(a.closesOn && a.closesOn >= today ? [{ day: a.closesOn, what: "closes" }] : []),
  ]
}

/** Home's Coming up: each day of the groups, the first one first. What happens on one day to one title is one entry, "due and closes". */
export function comingUp(groups: MyAssignment[][], today: string) {
  const out = new Map<string, { day: string; title: string; what: string }>()
  for (const g of groups) for (const { day, what } of asOne(g, today).flatMap((a) => datesOf(a, today))) {
    const title = g[0].title, at = JSON.stringify([day, title]), had = out.get(at)
    if (!had) out.set(at, { day, title, what })
    else if (!had.what.split(" and ").includes(what)) had.what += ` and ${what}`
  }
  return [...out.values()].sort((a, b) => a.day.localeCompare(b.day))
}

/** Puts what has the nearest day first, and what has none last, in the order it came. */
export function soonestFirst(groups: MyAssignment[][], today: string) {
  const at = (g: MyAssignment[]) => asOne(g, today).flatMap((a) => datesOf(a, today)).map((d) => d.day).sort()[0] ?? "9999"
  return [...groups].sort((x, y) => at(x).localeCompare(at(y)))
}

export function assignmentFinished(a: MyAssignment) {
  return a.status === "passed" || !!a.receipt || ["review", "passed", "failed"].includes(a.examState ?? "")
}

const DATE_KINDS = { opens: "opensOn", due: "dueOn", closes: "closesOn" } as const
type DateKind = keyof typeof DATE_KINDS
export type AssignmentDate = { day: string; assignment: MyAssignment; kinds: DateKind[] }

/** The actual calendar, including dates that no longer affect launch or the assignment's current badge. */
export function assignmentDates(groups: MyAssignment[][]): AssignmentDate[] {
  return groups.flatMap(([assignment, ...otherGrants]) => {
    const dates = new Map<string, AssignmentDate>()
    for (const kind of Object.keys(DATE_KINDS) as DateKind[]) {
      for (const grant of [assignment, ...otherGrants]) {
        const day = grant[DATE_KINDS[kind]]
        if (!day) continue
        const event = dates.get(day)
        if (!event) dates.set(day, { day, assignment, kinds: [kind] })
        else if (!event.kinds.includes(kind)) event.kinds.push(kind)
      }
    }
    return [...dates.values()]
  }).sort((a, b) => a.day.localeCompare(b.day))
}

export function calendarAgenda(dates: AssignmentDate[], today: string, month: string, selected?: string, wholeMonth = false) {
  if (selected) return dates.filter((event) => event.day === selected)
  if (wholeMonth || month !== today.slice(0, 7)) return dates.filter((event) => event.day.startsWith(month))
  return dates.filter((event) => event.day >= today && !assignmentFinished(event.assignment))
}

/** These are calendar dates supplied by Guildhall. UTC arithmetic keeps them fixed across browser zones and DST. */
export function shiftMonth(month: string, offset: number) {
  const first = new Date(`${month}-01T00:00:00Z`)
  first.setUTCMonth(first.getUTCMonth() + offset)
  return first.toISOString().slice(0, 7)
}

export function monthDays(month: string) {
  const first = new Date(`${month}-01T00:00:00Z`)
  const leading = (first.getUTCDay() + 6) % 7
  const last = new Date(first)
  last.setUTCMonth(last.getUTCMonth() + 1, 0)
  const size = last.getUTCDate()
  return Array.from({ length: Math.ceil((leading + size) / 7) * 7 }, (_, i) => {
    const day = i - leading + 1
    return day <= 0 || day > size ? null : `${month}-${String(day).padStart(2, "0")}`
  })
}

/** Where staff read one person's evidence in a Course, or who takes it, with no person. */
export const evidenceOf = (slug: string, person?: number, version?: number) =>
  `/teach/courses/${encodeURIComponent(slug)}/people${person ? `/${person}` : ""}${version ? `?v=${version}` : ""}`

export const peopleWord = (n: number) => `${n} ${n === 1 ? "person" : "people"}`
