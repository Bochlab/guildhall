import { expect, it } from "vitest"
import type { Home, MyAssignment, Range, Simulation } from "@/api/types"
import { currentWork, priorities, ready, runState, target } from "./learning"

const grant = (id: number, extra: Partial<MyAssignment> = {}): MyAssignment => ({
  id, kind: "course", title: "Recovery", slug: "recovery", release: 8, style: "course", open: true, opensOn: "", closesOn: "", dueOn: "", createdBy: "", units: [], unitsPassed: 1, unitsTotal: 2, pastDue: false, ...extra,
})
const home: Home = { today: "2026-10-01", assigned: [grant(1), grant(2), grant(3, { release: 9 }), grant(4, { style: "exam" }), grant(5, { style: "exam", examState: "review" }),
  grant(6, { kind: "campaign", status: "passed", portfolio: "submission", receipt: { versions: [1, 2], completedAt: "2026-09-30" } })],
  courses: [{ id: 8, slug: "recovery", title: "Recovery", status: "in_progress", independent: true }] }
const run = (id: number): Simulation => ({ id, scenarioId: 1, state: "live", name: "Recovery", description: "", startsAt: "2026-10-01T01:00:00Z", seats: [{ rangeId: id, state: "deployed", access: "open" }] })

it("keeps one registration with both grants, two sittings, two runs, another release and a submission after completion", () => {
  const work = currentWork(home, [run(1), run(2)], [])
  expect(work).toHaveLength(7)
  expect(work.find(w => w.course?.id === 8)?.grants).toHaveLength(2)
  expect(work.filter(w => w.kind === "Exam")).toHaveLength(2)
  expect(work.find(w => w.kind === "Campaign submission")?.state).toBe("Submission due")
  expect(new Set(work.map(w => w.key)).size).toBe(7)
})

it("leads with an active sitting, then the earliest expiry among ready runs, then a real close, never a reminder", () => {
  const today = home.today
  const data = { today, assigned: [grant(1, { dueOn: today }), grant(2, { release: 9, closesOn: today }), grant(3, { release: 10, style: "exam", activeSitting: true, examState: "open" }), grant(4, { style: "exam", examState: "review" })] }
  const runs = [run(1), run(2), run(3), run(4), run(5)]
  for (const r of runs.slice(3)) r.seats[0].state = "failed"
  const rows = currentWork(data, runs, [])
  rows[1].range = { id: 2, endsAt: "2026-10-01T12:00:00Z" } as Range
  rows[0].range = { id: 1, endsAt: "2026-10-01T13:00:00Z" } as Range
  const ordered = priorities(rows, today)
  expect(ordered.map(w => w.key)).toEqual(["grant-3", "run-2", "run-1", "run-3", "course-9", "course-8"])
  expect(priorities(rows, today, target(rows[0]))[0].key).toBe("run-1")
  expect(priorities(rows, today, target(rows[4]))[0].key).toBe("grant-3")
})

it("keeps a Campaign destination even when the server offers a Unit", () => {
  const course = "first"
  const next = { course, version: 2, title: "Read", courseTitle: "First", kind: "page", unit: "read", xp: 0, started: false, rank: "" }
  const a = grant(3, { kind: "campaign", style: "", slug: "", release: undefined, steps: [{ position: 1, slug: course, locked: false }] })
  const [campaign] = currentWork({ today: home.today, assigned: [a], continue: next }, [], [])
  expect(campaign.href).toBe("/campaigns/3")
  expect(campaign.next).toBe(next)
})

it("keeps closed work and pending grades out of all launch links", () => {
  const a = grant(4, { style: "exam", examState: "review", next: { course: "recovery", version: 8, title: "Check", courseTitle: "Recovery", kind: "range", unit: "check", xp: 0, started: true, rank: "" } })
  const [review] = currentWork({ today: home.today, assigned: [a], continue: a.next }, [], [])
  expect(review.href).toBe("/courses/recovery")
  expect(review.next).toBeUndefined()
})

it("a paused place is not ready, whatever its Range says", () => {
  const s = run(1)
  expect(runState(s)).toBe("Ready")
  s.seats[0].access = "suspended"
  expect([runState(s), ready(s)]).toEqual(["Paused", false])
})
