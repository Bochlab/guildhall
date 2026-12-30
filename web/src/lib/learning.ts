import type { Continue, DueCards, Home, HomeCourse, MyAssignment, Range, Simulation } from "@/api/types"
import { courseHref, unitHref } from "./course"
import { kindOf } from "./format"
import { byCourse, campaignAt, hrefOf, soonestFirst } from "./home"

export type Work = {
  key: string; title: string; kind: string; state: string; href: string
  grants: MyAssignment[]; independent?: boolean; next?: Continue; course?: HomeCourse
  run?: Simulation; range?: Range; cards?: DueCards
}

export function ready(s: Simulation) {
  return s.state === "live" && !!s.seats[0]?.rangeId && s.seats[0].state === "deployed"
}

export function runState(s: Simulation) {
  if (s.cancelled) return "Cancelled"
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
      state: runState(run), href: `/simulations#simulation-${run.id}` })
  }
  for (const grants of soonestFirst(byCourse(home.assigned), home.today)) {
    const a = grants[0]
    if (a.portfolio && a.portfolio !== "released") {
      const state = a.portfolio === "review" ? "Waiting for review" : a.portfolio === "feedback" ? "Feedback shared" : "Submission due"
      work.push({ key: `portfolio-${a.id}`, grants, title: a.title, kind: "Portfolio", state, href: hrefOf(a) + "#campaign-assessment" })
    }
    if (a.receipt || a.status === "passed" || ["passed", "failed"].includes(a.examState ?? "")) continue
    const course = a.style !== "exam" && a.release ? courses.get(a.release) : undefined
    const next = a.next ?? course?.next
    const state = a.examState === "review" ? "Waiting for review" : a.examState === "scheduled" || !a.open && grants.some(g => g.opensOn > home.today) ? "Scheduled"
      : !a.open ? "Closed" : a.activeSitting || a.status === "in_progress" ? "In progress" : "Open"
    work.push({ key: a.kind === "course" && a.style !== "exam" && a.release ? `course-${a.release}` : `grant-${a.id}`,
      kind: kindOf(a), title: a.title, grants, state, next, course, independent: course?.independent,
      href: next ? unitHref(a, next) : hrefOf(a) })
    if (course) courses.delete(course.id)
  }
  for (const course of courses.values()) {
    if (course.status === "passed" || (!course.order && !course.independent && course.status !== "in_progress")) continue
    const campaign = work.find(w => w.kind === "Campaign" && campaignAt(w.grants[0])?.slug === course.slug)
    if (campaign && !course.independent) {
      campaign.course = course
      campaign.next = course.next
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
    if (range.simulation || work.some(w => w.range?.id === range.id)) continue
    const linked = range.release && work.find(w => !w.range && (w.course?.id === range.release || w.grants[0]?.release === range.release) && (!w.next || w.next.unit === range.unit))
    if (linked) linked.range = range
    else work.push({ key: `range-${range.id}`, kind: "Practice", title: range.unitTitle || range.blueprint, range,
      state: range.state, grants: [], independent: true, href: `/ranges?range=${range.id}` })
  }
  return work
}
