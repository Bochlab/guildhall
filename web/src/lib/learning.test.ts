import { expect, it } from "vitest"
import type { Home, MyAssignment, Simulation } from "@/api/types"
import { currentWork } from "./learning"

const grant = (id: number, extra: Partial<MyAssignment> = {}): MyAssignment => ({
  id, kind: "course", title: "Recovery", slug: "recovery", release: 8, style: "course", open: true, opensOn: "", closesOn: "", dueOn: "", createdBy: "", units: [], unitsPassed: 1, unitsTotal: 2, pastDue: false, ...extra,
})
const home: Home = { today: "2026-10-01", assigned: [grant(1), grant(2), grant(3, { release: 9 }), grant(4, { style: "exam" }), grant(5, { style: "exam", examState: "review" }),
  grant(6, { kind: "campaign", status: "passed", portfolio: "submission", receipt: { versions: [1, 2], completedAt: "2026-09-30" } })],
  courses: [{ id: 8, slug: "recovery", title: "Recovery", status: "in_progress", independent: true }] }
const run = (id: number): Simulation => ({ id, scenarioId: 1, state: "live", name: "Recovery", description: "", startsAt: "2026-10-01T01:00:00Z", seats: [{ rangeId: id, state: "deployed" }] })

it("keeps one registration with both grants, two sittings, two runs, another release and a submission after completion", () => {
  const work = currentWork(home, [run(1), run(2)], [])
  expect(work).toHaveLength(7)
  expect(work.find(w => w.course?.id === 8)?.grants).toHaveLength(2)
  expect(work.filter(w => w.kind === "Exam")).toHaveLength(2)
  expect(work.find(w => w.kind === "Portfolio")?.state).toBe("Submission due")
  expect(new Set(work.map(w => w.key)).size).toBe(7)
})
