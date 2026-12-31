import type { Continue, DueCards, Home, HomeCourse, MyAssignment, Range, Simulation } from "@/api/types"
import { courseHref, unitHref } from "./course"
import { kindOf, minute } from "./format"
import { byCourse, campaignAt, hrefOf, soonestFirst } from "./home"

// Older Portfolio grades have no release timestamp. Keep that unknown on both pages.
export const resultDate = (at: string, format: (t: string) => string = minute) =>
  at.startsWith("0001-") ? "Date unavailable" : format(at)

export type Work = {
  key: string; title: string; kind: string; state: string; href: string
  grants: MyAssignment[]; independent?: boolean; next?: Continue; course?: HomeCourse
  run?: Simulation; range?: Range; cards?: DueCards
}

export function ready(s: Simulation) {
  return !s.cancelled && s.state === "live" && !paused(s) && !!s.seats[0]?.rangeId && s.seats[0].state === "deployed"
}

/** Whether whoever runs it keeps this person out for now. */
export const paused = (s: Simulation) => s.seats[0]?.access === "suspended"

export function runState(s: Simulation) {
  if (s.cancelled) return "Cancelled"
  if (paused(s)) return "Paused"
  if (s.state !== "live") return "Upcoming"
  if (ready(s)) return "Ready"
  const seat = s.seats[0]
  if (!seat?.rangeId) return "Missing Range"
  if (seat.state === "failed") return "Failed"
  if (["deploying", "launching", "queued", "snapshotting", "resetting"].includes(seat.state)) return "Preparing"
  return "Unavailable"
}

export function currentWork(home: Home, simulations: Simulation[], ranges: Range[]) {
  const work: Work[] = []
  const courses = new Map(home.courses?.map(c => [c.id, c]))
  const equipment = new Map(ranges.map(r => [r.id, r]))
  for (const run of simulations) {
    if (run.cancelled) continue
    const range = equipment.get(run.seats[0]?.rangeId ?? 0)
    work.push({ key: `run-${run.id}`, kind: "Simulation", title: run.name, run, range, grants: [],
      state: runState(run), href: `/simulations/${run.id}` })
  }
  for (const grants of soonestFirst(byCourse(home.assigned), home.today)) {
    let a = grants[0]
    if (a.portfolio && a.portfolio !== "released") {
      const state = a.portfolio === "review" ? "Waiting for review" : a.portfolio === "feedback" ? "Feedback shared" : "Submission due"
      work.push({ key: `portfolio-${a.id}`, grants, title: a.title, kind: "Campaign submission", state, href: hrefOf(a) + "#campaign-assessment" })
    }
    if (a.kind === "campaign" && home.continue && campaignAt(a)?.slug === home.continue.course && !a.receipt) a = { ...a, next: home.continue }
    if (a.receipt || a.status === "passed" || ["passed", "failed"].includes(a.examState ?? "")) continue
    const course = a.style !== "exam" && a.release ? courses.get(a.release) : undefined
    const next = !a.open || a.examState && a.examState !== "open" ? undefined :
      a.next ?? course?.next ?? (a.style !== "exam" && a.release && home.continue?.version === a.release ? home.continue : undefined)
    const state = a.examState === "review" ? "Waiting for review" : a.examState === "scheduled" || !a.open && grants.some(g => g.opensOn > home.today) ? "Scheduled"
      : !a.open ? "Closed" : a.activeSitting || a.status === "in_progress" ? "In progress" : "Open"
    work.push({ key: a.kind === "course" && a.style !== "exam" && a.release ? `course-${a.release}` : `grant-${a.id}`,
      kind: kindOf(a), title: a.title, grants, state, next, course, independent: course?.independent,
      href: next && a.kind === "course" ? unitHref(a, next) : hrefOf(a) })
    if (course) courses.delete(course.id)
  }
  const campaigns = new Map(work.filter(w => w.kind === "Campaign" && w.grants[0].open)
    .map(w => [campaignAt(w.grants[0])?.slug, w]))
  for (const course of courses.values()) {
    if (course.status === "passed" || course.open === false || (!course.order && !course.independent && course.status !== "in_progress")) continue
    const campaign = campaigns.get(course.slug)
    if (campaign) {
      campaign.independent = course.independent
      campaign.course = course
      campaign.next ??= course.next
      continue
    }
    const next = course.next
    work.push({ key: `course-${course.id}`, title: course.title, kind: course.style === "ctf" ? "CTF" : "Course",
      state: "In progress", course, next, grants: [], independent: true,
      href: next ? unitHref({ slug: course.slug, style: course.style ?? "course" }, next) : courseHref(course.slug, course.style) })
  }
  for (const cards of home.cards ?? []) {
    work.push({ key: `cards-${cards.version}-${cards.unit}`, kind: "Flashcards", title: cards.title, state: "Practice due", cards,
      grants: home.assigned.filter(a => a.release === cards.version), href: unitHref({ slug: cards.course, style: cards.style }, { ...cards, kind: "flashcards" }) })
  }
  for (const range of ranges) {
    if (range.courseClosed || range.simulation || work.some(w => w.range?.id === range.id)) continue
    const linked = range.release && work.find(w => !w.range && !w.cards && w.kind !== "Campaign submission"
      && (w.course?.id === range.release || w.grants[0]?.release === range.release || w.next?.version === range.release)
      && (!w.next || w.next.unit === range.unit))
    if (linked) linked.range = range
    else work.push({ key: `range-${range.id}`, kind: "Practice", title: range.unitTitle || range.blueprint, range,
      state: range.state, grants: [], independent: true, href: `/ranges?range=${range.id}` })
  }
  return work
}

export const runHref = (s: Simulation) => "/simulations/" + s.id

export function closing(w: Work, today: string) {
  return w.grants.filter(a => a.open && a.closesOn === today).sort((a,b) => (a.closesAt ?? "").localeCompare(b.closesAt ?? ""))[0]
}

// Only an eligible target can keep focus. A new priority never redirects a
// keyboard activation to another release, sitting or piece of equipment.
export function target(w: Work) {
  return [w.key, w.href, w.next?.version, w.next?.unit, w.run?.seats[0]?.rangeId].join("/")
}

export function priorities(rows: Work[], today: string, focused?: string) {
  const candidates = rows.flatMap(w => {
    if (w.run && !ready(w.run) || ["Waiting for review", "Scheduled", "Closed"].includes(w.state)) return []
    if (w.kind === "Practice" && w.range?.state !== "deployed") return []
    const sitting = w.grants.find(a => a.activeSitting)
    const cutoff = closing(w, today)
    const end = sitting?.closesAt ?? cutoff?.closesAt ?? w.range?.endsAt ?? w.grants.filter(g => g.open && g.closesAt).map(g => g.closesAt!).sort()[0]
    const order = w.course?.order ?? Infinity
    const rank = target(w) === focused ? -1 : sitting ? 0 : w.run ? 1 : cutoff ? 2 :
      w.next && (isFinite(order) || w.next.started) ? 3 : w.cards || w.kind === "Practice" ? 5 : 4
    return [{ w, rank, order, end: end ? Date.parse(end) : Infinity, start: w.run ? Date.parse(w.run.startsAt) : Infinity }]
  })
  return candidates.sort((a,b) => a.rank - b.rank || (a.rank === 3 ? a.order - b.order : a.end - b.end) || a.order - b.order || a.start - b.start || a.w.key.localeCompare(b.w.key)).map(c => c.w)
}
