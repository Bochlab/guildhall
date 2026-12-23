import { describe, expect, it } from "vitest"
import type { MyAssignment } from "@/api/types"
import { day, kindOf } from "./format"
import { campaignNext, comingUp, completedText, byCourse, hrefOf, soonestFirst } from "./home"

const asg = (o: Partial<MyAssignment>): MyAssignment =>
  ({ id: 1, kind: "course", slug: "c", title: "C", style: "course", units: [], opensOn: "", closesOn: "", dueOn: "", open: true, createdBy: "", unitsPassed: 0, unitsTotal: 0, pastDue: false, ...o })

describe("soonestFirst", () => {
  it("orders what is assigned by the first day that still counts: missed, due, closing, opening, none", () => {
    const groups = [
      [asg({ id: 1, opensOn: "2026-11-28", closesOn: "2026-12-05" })],
      [asg({ id: 2, opensOn: "2026-11-20", closesOn: "2026-11-27" }), asg({ id: 6, dueOn: "2026-11-26" })],
      [asg({ id: 3 })],
      [asg({ id: 4, dueOn: "2026-11-24", kind: "blueprint", pastDue: true })],
      [asg({ id: 5, dueOn: "2026-11-20", kind: "blueprint" })],
    ]
    expect(soonestFirst(groups, "2026-11-25").map((g) => g[0].id)).toEqual([4, 2, 1, 3, 5])
  })
})

describe("comingUp", () => {
  it("says a title once a day, with all that happens to it then", () => {
    const groups = [
      [asg({ title: "Flags", dueOn: "2026-11-28", closesOn: "2026-11-28" }), asg({ title: "Flags", closesOn: "2026-11-28" }), asg({ title: "Flags", closesOn: "2026-11-30" })],
      [asg({ title: "Logs", dueOn: "2026-11-27" })],
    ]
    expect(comingUp(groups, "2026-11-25")).toEqual([
      { day: "2026-11-27", title: "Logs", what: "due" }, { day: "2026-11-28", title: "Flags", what: "due and closes" }, { day: "2026-11-30", title: "Flags", what: "closes" },
    ])
  })
})

describe("kindOf", () => {
  it("names what an Assignment gives", () => {
    expect([asg({}), asg({ style: "ctf" }), asg({ style: "exam" }), asg({ kind: "blueprint", style: "" })].map(kindOf)).toEqual(["Course", "CTF", "Exam", "Range design"])
    expect(kindOf(asg({ kind: "campaign", slug: "", style: "" }))).toBe("Campaign")
  })
})

describe("a Campaign on Home", () => {
  const campaign = (id: number, steps: MyAssignment["steps"]) => asg({ id, kind: "campaign", slug: "", style: "", title: `Campaign ${id}`, goal: "Learn.", steps })
  it("is its own row, apart from every other Campaign and from its Courses' own Assignments", () => {
    const rows = byCourse([campaign(1, []), campaign(2, []), asg({ id: 3, slug: "file-basics" })])
    expect(rows.map((g) => g.map((a) => a.id))).toEqual([[1], [2], [3]])
  })
  it("opens the first Course it opens, by slug, and never a locked one", () => {
    expect(hrefOf(campaign(1, [{ position: 1, slug: "file-basics", title: "File basics", locked: false }, { position: 2, locked: true }]))).toBe("/courses/file-basics")
    expect(hrefOf(campaign(1, [{ position: 1, locked: true }, { position: 2, slug: "shared", title: "Shared", locked: true }]))).toBe("/")
    // Past a passed Course to the one it opens next; the last one opened once every one is passed.
    const passed = { position: 1, slug: "file-basics", title: "File basics", locked: false, status: "passed" }
    expect(hrefOf(campaign(1, [passed, { position: 2, slug: "shared", title: "Shared", locked: false, status: "not_started" }, { position: 3, locked: true }]))).toBe("/courses/shared")
    expect(hrefOf(campaign(1, [passed, { position: 2, slug: "shared", title: "Shared", locked: false, status: "passed" }]))).toBe("/courses/shared")
  })
})

describe("byCourse", () => {
  const a = (id: number, slug: string, open: boolean, style = "course") => ({ id, kind: "course", slug, open, style }) as unknown as MyAssignment
  it("puts every grant of one Course together, the open ones first, and keeps Exam sittings apart", () => {
    const got = byCourse([a(1, "geo", false), a(2, "acts", true), a(3, "geo", true), a(4, "final", true, "exam"), a(5, "final", true, "exam")])
    expect(got.map((g) => g.map((x) => x.id))).toEqual([[3, 1], [2], [4], [5]])
  })
})

describe("campaignNext", () => {
  const open = { open: true, opensOn: "", closesOn: "" }
  const steps = [
    { position: 1, slug: "a", title: "File basics", locked: false, status: "passed", version: 2 },
    { position: 2, slug: "b", title: "Shared folders", locked: false, status: "in_progress", version: 1 },
  ]
  it("says the Course a member opens next, as their Home does, with its version", () => {
    const n = campaignNext({ stepsDone: 1, steps }, open)
    expect([n.label, n.text, n.at?.slug, n.at?.version]).toEqual(["In progress", "Next: open Shared folders (Course 2, v1)", "b", 1])
    expect(campaignNext({ stepsDone: 0, steps: [{ ...steps[0], status: "not_started" }, { ...steps[1], locked: true, status: "not_started" }] }, open).label).toBe("Not started")
  })
  it("tells a finished Campaign, a closed window, one not open yet and a wait apart", () => {
    expect(campaignNext({ stepsDone: 2, status: "passed", steps }, { ...open, open: false, closesOn: "2026-12-01" }).label).toBe("Finished")
    // A kept receipt stays finished, with its day and versions, whatever its Courses read since.
    const receipt = { completedAt: "2026-12-20T10:00:00Z", versions: [1, 3] }
    const kept = campaignNext({ stepsDone: 1, steps, receipt, waiting: "Course 1 has a new version since it counted for you." }, { ...open, open: false, closesOn: "2026-12-01" })
    expect([kept.label, kept.tone, kept.text]).toEqual(["Finished", "ok", `${completedText(receipt)}.`])
    expect(completedText(receipt)).toBe(`Completed ${day(receipt.completedAt)} on Course 1 v1, Course 2 v3`)
    const closed = campaignNext({ stepsDone: 1, steps }, { open: false, opensOn: "", closesOn: "2026-12-01" })
    expect([closed.label, closed.tone, closed.text]).toEqual(["Window closed", "bad", `Closed on ${day("2026-12-01")} with 1 of 2 Courses left. This Campaign no longer allows launches.`])
    const pending = { stepsDone: 0, steps, waiting: "Course 1 needs staff." }
    const future = campaignNext({ ...pending, opensLater: true }, { open: false, opensOn: "2026-12-21", closesOn: "" })
    expect(future.label).toBe(`Opens ${day("2026-12-21")}`)
    expect(future.text).toContain(pending.waiting)
    expect(campaignNext(pending, { open: false, opensOn: "", closesOn: "2026-12-01" }).text).toContain(pending.waiting)
    const waiting = campaignNext({ stepsDone: 0, waiting: "Course 1's latest results are not confirmed yet.", steps }, open)
    expect([waiting.label, waiting.text]).toEqual(["Waiting", "Course 1's latest results are not confirmed yet."])
  })
})
